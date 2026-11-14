package cli

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/config"
	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
)

var hashArg = Arg{Name: "hash", Required: true, Desc: "Torrent hash or unique prefix"}

var filePriorities = []string{"skip", "normal", "high", "maximum"}

// one resolves the single <hash> argument of a sub-resource command.
func (c *Ctx) one() (qbt.Torrent, *qbt.Client, error) {
	t, err := c.resolveOne(c.Args[0])
	if err != nil {
		return qbt.Torrent{}, nil, err
	}
	client, err := c.Client()
	return t, client, err
}

// oneAction is the result document of a change to one named torrent.
func oneAction(action string, t qbt.Torrent, params map[string]any) *model.TorrentAction {
	return model.NewTorrentAction(action, model.Targets([]qbt.Torrent{t}), params)
}

// needsMetadata turns the API's conflict on a torrent without metadata into
// an actionable error.
func needsMetadata(err error, t qbt.Torrent) error {
	e := output.AsError(err)
	if e != nil && e.Code == output.CodeConflict && t.HasMetadata != nil && !*t.HasMetadata {
		e.Message = "the torrent has no metadata yet, so its files are not known"
		return e.WithHint("Wait for the magnet to resolve with `qbt-ai wait %s --until metadata`, then retry.", short(t.Hash))
	}
	return err
}

func parseIndexes(c *Ctx, flag string) ([]int, error) {
	raw := c.Strings(flag)
	out := make([]int, 0, len(raw))
	for _, r := range raw {
		n, err := strconv.Atoi(r)
		if err != nil || n < 0 {
			return nil, c.invalid("--%s takes file indexes such as 0,2,5; %q is not one", flag, r).
				WithHint("File indexes come from `qbt-ai torrent files list <hash>` (the `index` field).")
		}
		out = append(out, n)
	}
	return out, nil
}

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:      "torrent files list",
			Summary:   "List the files of a torrent with size, progress, and priority",
			Long:      "Fails with `conflict` while a magnet has not resolved its metadata. `index` identifies a file in the other `torrent files` commands.",
			Args:      []Arg{hashArg},
			Endpoints: []string{"torrents/info", "torrents/files"},
			Output:    model.TorrentFiles{},
			Examples:  []string{"qbt-ai torrent files list 8c2127", "qbt-ai torrent files list 8c2127 --index 0,3"},
			Flags: func(fs *pflag.FlagSet) {
				fs.StringSlice("index", nil, "Only these file indexes (comma-separated)")
			},
			Columns: []string{"index", "path", "size", "progress", "priority"},
			Run: func(c *Ctx) (any, error) {
				idx, err := parseIndexes(c, "index")
				if err != nil {
					return nil, err
				}
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				files, err := client.TorrentFiles(c, t.Hash, idx)
				if err != nil {
					return nil, needsMetadata(err, t)
				}
				return model.TorrentFiles{Hash: t.Hash, Name: t.Name, Count: len(files), Files: model.FilesFromAPI(files)}, nil
			},
		},
		{
			Path:    "torrent files set-priority",
			Summary: "Set the download priority of files, or skip them",
			Long: "Priority `skip` excludes a file from the download; `normal`, `high`, and `maximum` include it. " +
				"Select files with --index (from `torrent files list`) or --all-files.",
			Args:      []Arg{hashArg},
			Mutating:  true,
			Endpoints: []string{"torrents/info", "torrents/files", "torrents/filePrio"},
			Output:    model.TorrentAction{},
			Examples: []string{
				"qbt-ai torrent files set-priority 8c2127 --index 1,2 --priority skip",
				"qbt-ai torrent files set-priority 8c2127 --all-files --priority normal",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.StringSlice("index", nil, "File indexes to change (comma-separated)")
				fs.Bool("all-files", false, "Change every file of the torrent")
				fs.String("priority", "", "New priority (required)")
			},
			Enums: map[string][]string{"priority": filePriorities},
			Run: func(c *Ctx) (any, error) {
				prio, ok := model.FilePriorityValue(c.String("priority"))
				if !ok {
					return nil, c.invalid("`torrent files set-priority` needs --priority").
						WithHint("Use --priority with one of: %s.", strings.Join(filePriorities, ", "))
				}
				idx, err := parseIndexes(c, "index")
				if err != nil {
					return nil, err
				}
				all := c.Bool("all-files")
				if (len(idx) == 0) == !all {
					return nil, c.invalid("choose the files with either --index or --all-files").
						WithHint("List the files and their indexes with `qbt-ai torrent files list <hash>`.")
				}
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				if all {
					files, err := client.TorrentFiles(c, t.Hash, nil)
					if err != nil {
						return nil, needsMetadata(err, t)
					}
					for _, f := range files {
						idx = append(idx, f.Index)
					}
				}
				act := oneAction("torrent.files.set_priority", t, map[string]any{"indexes": idx, "priority": c.String("priority")})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				ids := make([]string, len(idx))
				for i, n := range idx {
					ids[i] = strconv.Itoa(n)
				}
				_, err = client.Post(c, "torrents/filePrio", url.Values{"hash": {t.Hash}, "id": {strings.Join(ids, "|")}, "priority": {strconv.Itoa(prio)}})
				if err != nil {
					if e := output.AsError(needsMetadata(err, t)); e.Code == output.CodeConflict && !strings.Contains(e.Message, "metadata") {
						e.Message = "one of the file indexes does not exist in this torrent"
						return nil, e.WithHint("Valid indexes are listed by `qbt-ai torrent files list %s`.", short(t.Hash))
					} else {
						return nil, e
					}
				}
				return act, nil
			},
		},
		{
			Path:    "torrent files rename",
			Summary: "Rename a file or folder inside a torrent",
			Long: "Paths are relative to the torrent's save path, exactly as `torrent files list` prints them. " +
				"With --folder, --from and --to name a folder and every file under it moves.",
			Args:      []Arg{hashArg},
			Mutating:  true,
			Endpoints: []string{"torrents/info", "torrents/renameFile", "torrents/renameFolder"},
			Output:    model.TorrentAction{},
			Examples: []string{
				`qbt-ai torrent files rename 8c2127 --from "debian/old name.iso" --to "debian/new name.iso"`,
				"qbt-ai torrent files rename 8c2127 --from debian --to debian-13 --folder",
			},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("from", "", "Current path of the file or folder (required)")
				fs.String("to", "", "New path (required)")
				fs.Bool("folder", false, "Rename a folder instead of a file")
			},
			Run: func(c *Ctx) (any, error) {
				from, to := c.String("from"), c.String("to")
				if from == "" || to == "" {
					return nil, c.invalid("`torrent files rename` needs --from and --to").
						WithHint("Copy the current path from `qbt-ai torrent files list <hash>`.")
				}
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				endpoint := "torrents/renameFile"
				if c.Bool("folder") {
					endpoint = "torrents/renameFolder"
				}
				act := oneAction("torrent.files.rename", t, map[string]any{"from": from, "to": to, "folder": c.Bool("folder")})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, endpoint, url.Values{"hash": {t.Hash}, "oldPath": {from}, "newPath": {to}}); err != nil {
					e := output.AsError(err)
					if e.Code == output.CodeConflict {
						return nil, e.WithHint("Check that --from matches a path from `qbt-ai torrent files list %s` exactly and that --to is not already taken.", short(t.Hash))
					}
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:    "torrent files download",
			Summary: "Download one fully downloaded file of a torrent from the server to a local path",
			Long: "Streams the file's content to --output; nothing is printed to stdout but the result document. " +
				"The file must be complete (`progress` 1 in `torrent files list`).",
			Args:       []Arg{hashArg},
			MinVersion: "5.3.0",
			Endpoints:  []string{"torrents/info", "torrents/downloadFile"},
			Output:     model.FileWritten{},
			Examples:   []string{"qbt-ai torrent files download 8c2127 --file 0 --output ./debian.iso"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("file", "", "File index or path inside the torrent (required)")
				fs.String("output", "", "Local file to write (required)")
				fs.Bool("overwrite", false, "Replace the local file if it already exists")
			},
			Run: func(c *Ctx) (any, error) {
				file := c.String("file")
				if file == "" {
					return nil, c.invalid("`torrent files download` needs --file").
						WithHint("Pass --file with an index or path from `qbt-ai torrent files list <hash>`.")
				}
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.3.0", "`torrent files download`"); err != nil {
					return nil, err
				}
				return downloadToFile(c, "torrent.files.download", "torrents/downloadFile", url.Values{"hash": {t.Hash}, "file": {file}}, &t.Hash, &t.Name,
					func(e *output.Error) *output.Error {
						switch e.Code {
						case output.CodeConflict:
							return e.WithHint("The file must exist in the torrent and be fully downloaded. Check `index` and `progress` with `qbt-ai torrent files list %s`.", short(t.Hash))
						case output.CodeAPIError:
							return e.WithHint("qBittorrent could not open the file on its disk. It may be in the middle of a rename or move: retry in a few seconds. If it persists, the data is missing: run `qbt-ai torrent recheck %s`.", short(t.Hash))
						}
						return e
					}, client)
			},
		},
		{
			Path:      "torrent trackers list",
			Summary:   "List the trackers of a torrent with their status and messages",
			Long:      "The first three entries are the DHT, PeX, and LSD pseudo-trackers. A real tracker's `message` holds the tracker's own error text.",
			Args:      []Arg{hashArg},
			Endpoints: []string{"torrents/info", "torrents/trackers"},
			Output:    model.TorrentTrackers{},
			Examples:  []string{"qbt-ai torrent trackers list 8c2127"},
			Columns:   []string{"url", "status", "tier", "num_seeds", "num_leeches", "message"},
			Run: func(c *Ctx) (any, error) {
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				trackers, err := client.TorrentTrackers(c, t.Hash)
				if err != nil {
					return nil, err
				}
				return model.TorrentTrackers{Hash: t.Hash, Name: t.Name, Count: len(trackers), Trackers: model.TrackersFromAPI(trackers)}, nil
			},
		},
		{
			Path:      "torrent trackers add",
			Summary:   "Add trackers to a torrent",
			Args:      []Arg{hashArg, {Name: "url", Required: true, Repeatable: true, Desc: "Tracker announce URL"}},
			Mutating:  true,
			Endpoints: []string{"torrents/info", "torrents/addTrackers"},
			Output:    model.TorrentAction{},
			Examples:  []string{"qbt-ai torrent trackers add 8c2127 https://tracker.example/announce"},
			Run: func(c *Ctx) (any, error) {
				urls := c.Args[1:]
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				act := oneAction("torrent.trackers.add", t, map[string]any{"urls": urls})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/addTrackers", url.Values{"hash": {t.Hash}, "urls": {strings.Join(urls, "\n")}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "torrent trackers edit",
			Summary:   "Change a tracker's URL or tier",
			Long:      "--url names the existing tracker. Give --new-url, --tier (qBittorrent 5.2+), or both.",
			Args:      []Arg{hashArg},
			Mutating:  true,
			Endpoints: []string{"torrents/info", "torrents/editTracker"},
			Output:    model.TorrentAction{},
			Examples:  []string{"qbt-ai torrent trackers edit 8c2127 --url http://old.example/announce --new-url https://new.example/announce"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("url", "", "Current tracker URL (required)")
				fs.String("new-url", "", "Replacement URL")
				fs.Int("tier", 0, "New tier, 0 to 255 (qBittorrent 5.2+)")
			},
			Run: func(c *Ctx) (any, error) {
				old := c.String("url")
				if old == "" || (!c.Changed("new-url") && !c.Changed("tier")) {
					return nil, c.invalid("`torrent trackers edit` needs --url and at least one of --new-url, --tier").
						WithHint("Copy the current URL from `qbt-ai torrent trackers list <hash>`.")
				}
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				// 5.0 and 5.1 name the current URL origUrl; newer releases
				// name it url. Sending both works everywhere.
				form := url.Values{"hash": {t.Hash}, "url": {old}, "origUrl": {old}}
				params := map[string]any{"url": old}
				if c.Changed("new-url") {
					form.Set("newUrl", c.String("new-url"))
					params["new_url"] = c.String("new-url")
				}
				if c.Changed("tier") {
					if err := client.Require(c, "5.2.0", "`torrent trackers edit --tier`"); err != nil {
						return nil, err
					}
					if tier := c.Int("tier"); tier < 0 || tier > 255 {
						return nil, c.invalid("--tier must be between 0 and 255, got %d", tier)
					}
					form.Set("tier", strconv.Itoa(c.Int("tier")))
					params["tier"] = c.Int("tier")
				}
				act := oneAction("torrent.trackers.edit", t, params)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/editTracker", form); err != nil {
					e := output.AsError(err)
					if e.Code == output.CodeConflict {
						return nil, e.WithHint("Either the torrent has no tracker with that --url, or --new-url is already one of its trackers. See `qbt-ai torrent trackers list %s`.", short(t.Hash))
					}
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "torrent trackers remove",
			Summary:   "Remove trackers from a torrent",
			Args:      []Arg{hashArg, {Name: "url", Required: true, Repeatable: true, Desc: "Tracker URL to remove"}},
			Mutating:  true,
			Endpoints: []string{"torrents/info", "torrents/trackers", "torrents/removeTrackers"},
			Output:    model.TorrentAction{},
			Examples:  []string{"qbt-ai torrent trackers remove 8c2127 http://dead.example/announce"},
			Run: func(c *Ctx) (any, error) {
				urls := c.Args[1:]
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				// The API silently ignores unknown URLs; check first so that a
				// typo is reported instead of looking like success.
				current, err := client.TorrentTrackers(c, t.Hash)
				if err != nil {
					return nil, err
				}
				have := map[string]bool{}
				var names []string
				for _, tr := range current {
					have[tr.URL] = true
					if !strings.HasPrefix(tr.URL, "** [") {
						names = append(names, tr.URL)
					}
				}
				for _, u := range urls {
					if !have[u] {
						return nil, output.Errorf(output.CodeNotFound, "the torrent has no tracker %q", u).
							WithDetail("trackers", names).
							WithHint("Its trackers are: %s.", listOrNone(names))
					}
				}
				act := oneAction("torrent.trackers.remove", t, map[string]any{"urls": urls})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/removeTrackers", url.Values{"hash": {t.Hash}, "urls": {strings.Join(urls, "|")}}); err != nil {
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "torrent webseeds list",
			Summary:   "List the web seeds (HTTP sources) of a torrent",
			Args:      []Arg{hashArg},
			Endpoints: []string{"torrents/info", "torrents/webseeds"},
			Output:    model.TorrentWebSeeds{},
			Examples:  []string{"qbt-ai torrent webseeds list 8c2127"},
			Run: func(c *Ctx) (any, error) {
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				seeds, err := client.TorrentWebSeeds(c, t.Hash)
				if err != nil {
					return nil, err
				}
				out := model.TorrentWebSeeds{Hash: t.Hash, Name: t.Name, Count: len(seeds), WebSeeds: make([]model.WebSeed, len(seeds))}
				for i, s := range seeds {
					out.WebSeeds[i] = model.WebSeed{URL: s.URL}
				}
				return out, nil
			},
		},
		webseedSpec("add", "Add web seeds to a torrent", "addWebSeeds", true),
		webseedSpec("remove", "Remove web seeds from a torrent", "removeWebSeeds", true),
		{
			Path:       "torrent webseeds edit",
			Summary:    "Replace a web seed URL",
			Args:       []Arg{hashArg},
			Mutating:   true,
			MinVersion: "5.1.0",
			Endpoints:  []string{"torrents/info", "torrents/editWebSeed"},
			Output:     model.TorrentAction{},
			Examples:   []string{"qbt-ai torrent webseeds edit 8c2127 --url http://old.example/f --new-url https://new.example/f"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("url", "", "Current web seed URL (required)")
				fs.String("new-url", "", "Replacement URL (required)")
			},
			Run: func(c *Ctx) (any, error) {
				if c.String("url") == "" || c.String("new-url") == "" {
					return nil, c.invalid("`torrent webseeds edit` needs --url and --new-url")
				}
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.1.0", "`torrent webseeds edit`"); err != nil {
					return nil, err
				}
				act := oneAction("torrent.webseeds.edit", t, map[string]any{"url": c.String("url"), "new_url": c.String("new-url")})
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/editWebSeed", url.Values{"hash": {t.Hash}, "origUrl": {c.String("url")}, "newUrl": {c.String("new-url")}}); err != nil {
					e := output.AsError(err)
					if e.Code == output.CodeConflict {
						return nil, e.WithHint("Either the torrent has no web seed with that --url, or --new-url is already one. See `qbt-ai torrent webseeds list %s`.", short(t.Hash))
					}
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:      "torrent peers list",
			Summary:   "List the peers a torrent is connected to",
			Args:      []Arg{hashArg},
			Endpoints: []string{"torrents/info", "sync/torrentPeers"},
			Output:    model.TorrentPeers{},
			Examples:  []string{"qbt-ai torrent peers list 8c2127"},
			Columns:   []string{"address", "client", "progress", "dl_speed", "up_speed", "flags"},
			Run: func(c *Ctx) (any, error) {
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				var resp struct {
					Peers map[string]model.APIPeer `json:"peers"`
				}
				if err := client.GetJSON(c, "sync/torrentPeers", url.Values{"hash": {t.Hash}, "rid": {"0"}}, &resp); err != nil {
					return nil, err
				}
				peers := model.PeersFromAPI(resp.Peers)
				return model.TorrentPeers{Hash: t.Hash, Name: t.Name, Count: len(peers), Peers: peers}, nil
			},
		},
		{
			Path:    "torrent peers add",
			Summary: "Tell torrents to connect to specific peers",
			Long: "Useful when no tracker or DHT is available, or to connect two known clients directly. " +
				"`params.results` reports per torrent how many peers were accepted.",
			Selectors: true,
			Mutating:  true,
			Confirm:   ConfirmBulk,
			Endpoints: []string{"torrents/info", "torrents/addPeers"},
			Output:    model.TorrentAction{},
			Examples:  []string{"qbt-ai torrent peers add 8c2127 --peer 10.0.0.5:6881 --peer 10.0.0.6:6881"},
			Flags: func(fs *pflag.FlagSet) {
				fs.StringArray("peer", nil, "Peer address as ip:port (repeatable, required)")
			},
			Run: func(c *Ctx) (any, error) {
				peers := c.StringArray("peer")
				if len(peers) == 0 {
					return nil, c.invalid("`torrent peers add` needs at least one --peer ip:port")
				}
				for _, p := range peers {
					if !validPeer(p) {
						return nil, c.invalid("%q is not a peer address", p).
							WithHint("Use ip:port, for example 10.0.0.5:6881 or [2001:db8::1]:6881.")
					}
				}
				sel, err := c.resolve(true)
				if err != nil {
					return nil, err
				}
				params := map[string]any{"peers": peers}
				act := model.NewTorrentAction("torrent.peers.add", model.Targets(sel.torrents), params).
					WithMessage("`torrent peers add` would add %d peer(s) to %d torrent(s)", len(peers), len(sel.torrents))
				if doc, err, stop := c.gate(act, sel.bulk); stop {
					return doc, err
				}
				if act.Count == 0 {
					return act, nil
				}
				client, _ := c.Client()
				var results map[string]struct {
					Added  int `json:"added"`
					Failed int `json:"failed"`
				}
				if err := client.PostJSON(c, "torrents/addPeers", url.Values{"hashes": {qbt.HashesParam(act.Hashes)}, "peers": {strings.Join(peers, "|")}}, &results); err != nil {
					return nil, err
				}
				per := map[string]any{}
				for h, r := range results {
					per[h] = map[string]any{"added": r.Added, "failed": r.Failed}
				}
				params["results"] = per
				return act, nil
			},
		},
		{
			Path:    "torrent pieces",
			Summary: "Summarize which pieces of a torrent are downloaded",
			Long: "By default only the counts are returned. The per-piece arrays can be very large; ask for them " +
				"explicitly with --states, --hashes, or --availability (qBittorrent 5.2+).",
			Args:      []Arg{hashArg},
			Endpoints: []string{"torrents/info", "torrents/pieceStates", "torrents/pieceHashes", "torrents/pieceAvailability"},
			Output:    model.TorrentPieces{},
			Examples:  []string{"qbt-ai torrent pieces 8c2127", "qbt-ai torrent pieces 8c2127 --states"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("states", false, "Include the state of every piece")
				fs.Bool("hashes", false, "Include the hash of every piece")
				fs.Bool("availability", false, "Include how many peers have each piece (qBittorrent 5.2+)")
			},
			Run: runTorrentPieces,
		},
		{
			Path:      "torrent ssl get",
			Summary:   "Show the SSL parameters of an SSL torrent",
			Long:      "The private key is redacted unless --show-secrets is given.",
			Args:      []Arg{hashArg},
			Endpoints: []string{"torrents/info", "torrents/SSLParameters"},
			Output:    model.SSLParameters{},
			Examples:  []string{"qbt-ai torrent ssl get 8c2127"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Bool("show-secrets", false, "Print the private key instead of redacting it")
			},
			Run: func(c *Ctx) (any, error) {
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				var resp struct {
					Certificate string `json:"ssl_certificate"`
					PrivateKey  string `json:"ssl_private_key"`
					DHParams    string `json:"ssl_dh_params"`
				}
				if err := client.GetJSON(c, "torrents/SSLParameters", url.Values{"hash": {t.Hash}}, &resp); err != nil {
					return nil, err
				}
				out := model.SSLParameters{Hash: t.Hash, Certificate: strOrNil(resp.Certificate), DHParams: strOrNil(resp.DHParams)}
				if resp.PrivateKey != "" {
					key := config.Redacted
					if c.Bool("show-secrets") {
						key = resp.PrivateKey
					}
					out.PrivateKey = &key
				}
				return out, nil
			},
		},
		{
			Path:      "torrent ssl set",
			Summary:   "Set the SSL parameters of an SSL torrent from PEM files",
			Args:      []Arg{hashArg},
			Mutating:  true,
			Endpoints: []string{"torrents/info", "torrents/setSSLParameters"},
			Output:    model.TorrentAction{},
			Examples:  []string{"qbt-ai torrent ssl set 8c2127 --certificate-file cert.pem --private-key-file key.pem --dh-params-file dh.pem"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("certificate-file", "", "PEM certificate file (required)")
				fs.String("private-key-file", "", "PEM private key file (required)")
				fs.String("dh-params-file", "", "PEM Diffie-Hellman parameters file (required)")
			},
			Run: func(c *Ctx) (any, error) {
				form := url.Values{}
				for flag, param := range map[string]string{"certificate-file": "ssl_certificate", "private-key-file": "ssl_private_key", "dh-params-file": "ssl_dh_params"} {
					path := c.String(flag)
					if path == "" {
						return nil, c.invalid("`torrent ssl set` needs --certificate-file, --private-key-file, and --dh-params-file")
					}
					data, err := os.ReadFile(path)
					if err != nil {
						return nil, output.Errorf(output.CodeNotFound, "cannot read --%s %s: %v", flag, path, err).
							WithHint("Pass the path of an existing PEM file.")
					}
					form.Set(param, string(data))
				}
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				form.Set("hash", t.Hash)
				act := oneAction("torrent.ssl.set", t, nil)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				if _, err := client.Post(c, "torrents/setSSLParameters", form); err != nil {
					e := output.AsError(err)
					if e.Code == output.CodeInvalidArgument {
						e.Message = "qBittorrent rejected the SSL parameters as invalid"
						return nil, e.WithHint("The three files must be a matching PEM certificate, private key, and DH parameters.")
					}
					return nil, err
				}
				return act, nil
			},
		},
		{
			Path:    "torrent metadata fetch",
			Summary: "Look inside a magnet link, info hash, or .torrent URL without adding it",
			Long: "Returns the name, total size, and file list, which is what is needed to decide whether to add a torrent " +
				"and which files to skip. qBittorrent fetches the metadata in the background: `status` is `pending` until " +
				"it has it. With --timeout the command keeps asking until it is `ready` and fails with `timeout` otherwise.",
			Args:       []Arg{{Name: "source", Required: true, Desc: "Magnet link, info hash, or http(s) URL of a .torrent file"}},
			MinVersion: "5.2.0",
			Endpoints:  []string{"torrents/fetchMetadata"},
			Output:     model.MetadataResult{},
			Examples:   []string{`qbt-ai torrent metadata fetch "magnet:?xt=urn:btih:8c212779b4abde7c6bc608063a0d008b7e40ce32" --timeout 60`},
			Flags: func(fs *pflag.FlagSet) {
				fs.Int("timeout", 0, "Seconds to keep asking until the metadata is ready; 0 asks once")
			},
			Run: runMetadataFetch,
		},
		{
			Path:       "torrent metadata parse",
			Summary:    "Show the contents of local .torrent files without adding them",
			Args:       []Arg{{Name: "file", Required: true, Repeatable: true, Desc: "Local .torrent file"}},
			MinVersion: "5.2.0",
			Endpoints:  []string{"torrents/parseMetadata"},
			Output:     model.MetadataResult{},
			Examples:   []string{"qbt-ai torrent metadata parse ./debian.torrent"},
			Run: func(c *Ctx) (any, error) {
				var uploads []qbt.Upload
				for _, path := range c.Args {
					data, err := os.ReadFile(path)
					if err != nil {
						return nil, output.Errorf(output.CodeNotFound, "cannot read %s: %v", path, err).
							WithHint("Pass the path of an existing .torrent file on this machine.")
					}
					uploads = append(uploads, qbt.Upload{Field: filepath.Base(path), Filename: filepath.Base(path), Data: data})
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.2.0", "`torrent metadata parse`"); err != nil {
					return nil, err
				}
				body, err := client.PostMultipart(c, "torrents/parseMetadata", nil, uploads)
				if err != nil {
					return nil, err
				}
				var raw []model.APIMetadata
				if err := jsonDecode("torrents/parseMetadata", body, &raw); err != nil {
					return nil, err
				}
				out := model.MetadataResult{Count: len(raw), Torrents: make([]model.TorrentMetadata, len(raw))}
				for i, m := range raw {
					out.Torrents[i] = model.MetadataFromAPI(m)
				}
				return out, nil
			},
		},
		{
			Path:       "torrent metadata save",
			Summary:    "Save fetched metadata as a .torrent file",
			Long:       "Works for a source whose `torrent metadata fetch` status is `ready`.",
			Args:       []Arg{{Name: "source", Required: true, Desc: "The magnet link, info hash, or URL given to `torrent metadata fetch`"}},
			MinVersion: "5.2.0",
			Endpoints:  []string{"torrents/saveMetadata"},
			Output:     model.FileWritten{},
			Examples:   []string{`qbt-ai torrent metadata save "magnet:?xt=urn:btih:8c212779b4abde7c6bc608063a0d008b7e40ce32" --output ./debian.torrent`},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("output", "", "Local file to write (required)")
				fs.Bool("overwrite", false, "Replace the file if it already exists")
			},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if err := client.Require(c, "5.2.0", "`torrent metadata save`"); err != nil {
					return nil, err
				}
				src := metadataSource(c.Args[0])
				return downloadToFile(c, "torrent.metadata.save", "torrents/saveMetadata", url.Values{"source": {src}}, nil, nil,
					func(e *output.Error) *output.Error {
						switch e.Code {
						case output.CodeConflict, output.CodeNotFound:
							return e.WithHint("The metadata is not available yet. Run `qbt-ai torrent metadata fetch <source> --timeout 60` first and retry once its status is `ready`.")
						}
						return e
					}, client)
			},
		},
	}
})

func webseedSpec(verb, summary, endpoint string, _ bool) *Spec {
	return &Spec{
		Path:       "torrent webseeds " + verb,
		Summary:    summary,
		Args:       []Arg{hashArg, {Name: "url", Required: true, Repeatable: true, Desc: "Web seed URL"}},
		Mutating:   true,
		MinVersion: "5.1.0",
		Endpoints:  []string{"torrents/info", "torrents/" + endpoint},
		Output:     model.TorrentAction{},
		Examples:   []string{"qbt-ai torrent webseeds " + verb + " 8c2127 https://mirror.example/file.iso"},
		Run: func(c *Ctx) (any, error) {
			urls := c.Args[1:]
			t, client, err := c.one()
			if err != nil {
				return nil, err
			}
			if err := client.Require(c, "5.1.0", "`torrent webseeds "+verb+"`"); err != nil {
				return nil, err
			}
			act := oneAction("torrent.webseeds."+verb, t, map[string]any{"urls": urls})
			if doc, err, stop := c.gate(act, false); stop {
				return doc, err
			}
			escaped := make([]string, len(urls))
			for i, u := range urls {
				escaped[i] = url.QueryEscape(u)
			}
			if _, err := client.Post(c, "torrents/"+endpoint, url.Values{"hash": {t.Hash}, "urls": {strings.Join(escaped, "|")}}); err != nil {
				return nil, err
			}
			return act, nil
		},
	}
}

func validPeer(p string) bool {
	i := strings.LastIndex(p, ":")
	if i <= 0 || i == len(p)-1 {
		return false
	}
	port, err := strconv.Atoi(p[i+1:])
	return err == nil && port > 0 && port < 65536
}

func runTorrentPieces(c *Ctx) (any, error) {
	t, client, err := c.one()
	if err != nil {
		return nil, err
	}
	var states []int
	if err := client.GetJSON(c, "torrents/pieceStates", url.Values{"hash": {t.Hash}}, &states); err != nil {
		return nil, err
	}
	out := model.TorrentPieces{Hash: t.Hash, Name: t.Name, PiecesNum: len(states)}
	names := make([]string, len(states))
	for i, s := range states {
		switch s {
		case 2:
			out.Have++
			names[i] = "have"
		case 1:
			out.Downloading++
			names[i] = "downloading"
		default:
			out.Missing++
			names[i] = "missing"
		}
	}
	if c.Bool("states") {
		out.States = &names
	}
	if c.Bool("hashes") {
		hashes := []string{}
		if err := client.GetJSON(c, "torrents/pieceHashes", url.Values{"hash": {t.Hash}}, &hashes); err != nil {
			return nil, err
		}
		out.Hashes = &hashes
	}
	if c.Bool("availability") {
		if err := client.Require(c, "5.2.0", "`torrent pieces --availability`"); err != nil {
			return nil, err
		}
		avail := []int{}
		if err := client.GetJSON(c, "torrents/pieceAvailability", url.Values{"hash": {t.Hash}}, &avail); err != nil {
			return nil, err
		}
		out.Availability = &avail
	}
	return out, nil
}

// metadataSource prepares the `source` parameter: the server percent-decodes
// it, so it must be encoded once more than a normal form value.
func metadataSource(s string) string {
	s = strings.TrimSpace(s)
	return url.QueryEscape(s)
}

func runMetadataFetch(c *Ctx) (any, error) {
	timeout := c.Int("timeout")
	if timeout < 0 {
		return nil, c.invalid("--timeout must not be negative")
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	if err := client.Require(c, "5.2.0", "`torrent metadata fetch`"); err != nil {
		return nil, err
	}
	form := url.Values{"source": {metadataSource(c.Args[0])}}
	start := time.Now()
	for {
		body, err := client.Post(c, "torrents/fetchMetadata", form)
		if err != nil {
			e := output.AsError(err)
			if e.Code == output.CodeInvalidArgument {
				return nil, e.WithHint("The source must be a magnet link, a 40-character info hash, or an http(s) URL of a .torrent file. Quote magnet links so the shell keeps them whole.")
			}
			return nil, err
		}
		var raw model.APIMetadata
		if err := jsonDecode("torrents/fetchMetadata", body, &raw); err != nil {
			return nil, err
		}
		meta := model.MetadataFromAPI(raw)
		if meta.Status == "ready" || timeout == 0 {
			return model.MetadataResult{Count: 1, Torrents: []model.TorrentMetadata{meta}}, nil
		}
		if time.Since(start) >= time.Duration(timeout)*waitUnit {
			e := output.Errorf(output.CodeTimeout, "the metadata was not available within %d seconds", timeout).
				WithHint("No peer supplied the metadata yet. Retry with a larger --timeout; if it never arrives, the torrent has no reachable peers.")
			e.Details = map[string]any{"hash": meta.Hash, "elapsed_seconds": int64(time.Since(start) / waitUnit)}
			return nil, e
		}
		select {
		case <-c.Done():
			return nil, output.Errorf(output.CodeTimeout, "interrupted while waiting for the metadata").WithHint("Run the command again.")
		case <-time.After(waitUnit):
		}
	}
}
