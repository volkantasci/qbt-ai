package cli

import (
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbt"
	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

var contentLayouts = map[string]string{"original": "Original", "subfolder": "Subfolder", "no_subfolder": "NoSubfolder"}
var stopConditions = map[string]string{"none": "None", "metadata_received": "MetadataReceived", "files_checked": "FilesChecked"}

var _ = register(func() []*Spec {
	return []*Spec{{
		Path:    "torrent add",
		Summary: "Add torrents from magnet links, URLs, or .torrent files",
		Long: "Each source is a magnet link, an http(s) URL of a .torrent file, a path to a local .torrent file, or a bare " +
			"40-character info hash. The result lists one entry per source with its hash, so the hash can go straight " +
			"into `qbt-ai wait <hash> --until completed`. A source that is already in qBittorrent is reported as " +
			"`duplicate` and left untouched. Hashes are computed locally for magnets and files; for a plain URL the " +
			"hash comes from the server, and `pending` means the server has not finished fetching the file yet. " +
			"If every source fails the command fails; if only some fail, check `failed_count`.",
		Args:      []Arg{{Name: "source", Required: true, Repeatable: true, Desc: "Magnet link, .torrent URL, local .torrent path, or info hash"}},
		Mutating:  true,
		Endpoints: []string{"torrents/add", "torrents/info"},
		Output:    model.TorrentAdd{},
		Examples: []string{
			`qbt-ai torrent add "magnet:?xt=urn:btih:8c212779b4abde7c6bc608063a0d008b7e40ce32" --category linux --tags iso,debian`,
			"qbt-ai torrent add ./file.torrent --save-path /downloads/linux --stopped",
			"qbt-ai torrent add https://example.org/file.torrent --dry-run",
		},
		Flags: func(fs *pflag.FlagSet) {
			fs.String("category", "", "Category to assign (created if it does not exist)")
			fs.StringSlice("tags", nil, "Comma-separated tags to assign")
			fs.String("save-path", "", "Directory on the server to save into (default: the category's or the global save path)")
			fs.String("download-path", "", "Directory on the server for incomplete data")
			fs.Bool("stopped", false, "Add without starting")
			fs.Bool("skip-checking", false, "Skip the hash check and trust existing data (dangerous if the data is not complete)")
			fs.Bool("sequential", false, "Download pieces in order")
			fs.Bool("first-last-piece", false, "Prioritize the first and last pieces")
			fs.Bool("force-start", false, "Ignore queue limits for this torrent (qBittorrent 5.1+)")
			fs.Bool("add-to-top", false, "Put the torrent at the top of the queue")
			fs.String("rename", "", "Name to show for the torrent")
			fs.String("up-limit", "", "Upload limit in bytes per second, or `unlimited`")
			fs.String("dl-limit", "", "Download limit in bytes per second, or `unlimited`")
			fs.String("ratio-limit", "", "Ratio limit: a number, `global`, or `unlimited`")
			fs.String("seeding-time-limit", "", "Seeding time limit in seconds, `global`, or `unlimited`")
			fs.String("inactive-seeding-time-limit", "", "Inactive seeding time limit in seconds, `global`, or `unlimited`")
			fs.String("share-limit-action", "", "What to do when a share limit is reached")
			fs.String("auto-tmm", "", "Automatic torrent management: true lets the category decide the save path")
			fs.String("content-layout", "", "How to lay out the content: original, subfolder, no_subfolder")
			fs.String("stop-condition", "", "Stop automatically after: none, metadata_received, files_checked")
		},
		Enums: map[string][]string{
			"auto-tmm":           {"true", "false"},
			"content-layout":     {"original", "subfolder", "no_subfolder"},
			"stop-condition":     {"none", "metadata_received", "files_checked"},
			"share-limit-action": shareLimitActions,
		},
		Run: runTorrentAdd,
	}}
})

type addSource struct {
	raw  string
	link string            // magnet or URL; empty for files
	file *qbt.Upload       // local .torrent content
	info *torrentfile.Info // nil when the hash cannot be known locally
}

func parseAddSource(raw string) (*addSource, error) {
	s := strings.TrimSpace(raw)
	lower := strings.ToLower(s)
	switch {
	case torrentfile.IsMagnet(s):
		info, err := torrentfile.ParseMagnet(s)
		if err != nil {
			return nil, output.Errorf(output.CodeInvalidArgument, "invalid magnet link %q: %v", clipText(s, 80), err).
				WithHint("A magnet link needs an xt=urn:btih:<40 hex or 32 base32 characters> parameter. Quote the link so the shell does not split it at `&`.")
		}
		return &addSource{raw: raw, link: s, info: info}, nil
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://"):
		if _, err := url.Parse(s); err != nil {
			return nil, output.Errorf(output.CodeInvalidArgument, "invalid URL %q: %v", clipText(s, 80), err).
				WithHint("Pass the full URL of a .torrent file.")
		}
		return &addSource{raw: raw, link: s}, nil
	case (len(s) == 40 || len(s) == 64) && isHex(lower):
		if _, err := os.Stat(s); err != nil {
			link := "magnet:?xt=urn:btih:" + lower
			if len(s) == 64 {
				link = "magnet:?xt=urn:btmh:1220" + lower
			}
			info, _ := torrentfile.ParseMagnet(link)
			return &addSource{raw: raw, link: link, info: info}, nil
		}
	}
	data, err := os.ReadFile(s)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, output.Errorf(output.CodeNotFound, "%q is not a magnet link or URL, and no such file exists", clipText(s, 80)).
				WithHint("Pass a magnet link (quoted), an http(s) URL, or the path of an existing .torrent file on this machine.")
		}
		return nil, output.Errorf(output.CodeInvalidArgument, "cannot read %q: %v", s, err).
			WithHint("Check the file's permissions.")
	}
	info, err := torrentfile.Parse(data)
	if err != nil {
		return nil, output.Errorf(output.CodeInvalidArgument, "%s: %v", s, err).
			WithHint("The file must be a .torrent file. To add a download from a web page, pass its magnet link or .torrent URL instead.")
	}
	return &addSource{raw: raw, file: &qbt.Upload{Field: "torrents", Filename: filepath.Base(s), Data: data}, info: info}, nil
}

func clipText(s string, n int) string {
	if len(s) > n {
		return s[:n] + "..."
	}
	return s
}

// addOptions builds the form fields of torrents/add and their description
// for the result document.
func addOptions(c *Ctx) (url.Values, map[string]any, error) {
	f := url.Values{}
	p := map[string]any{}
	setStr := func(flag, key, param string) {
		if c.Changed(flag) {
			f.Set(param, c.String(flag))
			p[key] = c.String(flag)
		}
	}
	setBool := func(flag, key string, params ...string) {
		if c.Bool(flag) {
			for _, param := range params {
				f.Set(param, "true")
			}
			p[key] = true
		}
	}
	setStr("category", "category", "category")
	setStr("save-path", "save_path", "savepath")
	setStr("rename", "rename", "rename")
	if c.Changed("download-path") {
		f.Set("downloadPath", c.String("download-path"))
		f.Set("useDownloadPath", "true")
		p["download_path"] = c.String("download-path")
	}
	if tags := c.Strings("tags"); len(tags) > 0 {
		f.Set("tags", strings.Join(tags, ","))
		p["tags"] = tags
	}
	setBool("stopped", "stopped", "stopped")
	// 5.0-5.2 call it skip_checking, 5.3 seedMode; an unknown name is ignored.
	setBool("skip-checking", "skip_checking", "skip_checking", "seedMode")
	setBool("sequential", "sequential", "sequentialDownload")
	setBool("first-last-piece", "first_last_piece", "firstLastPiecePrio")
	setBool("force-start", "force_start", "forced")
	setBool("add-to-top", "add_to_top", "addToTopOfQueue")
	if c.Changed("save-path") && !c.Changed("auto-tmm") {
		// An explicit path would be ignored while automatic management is on.
		f.Set("autoTMM", "false")
	}
	if c.Changed("auto-tmm") {
		f.Set("autoTMM", c.String("auto-tmm"))
		p["auto_tmm"] = c.String("auto-tmm") == "true"
	}
	if c.Changed("content-layout") {
		f.Set("contentLayout", contentLayouts[c.String("content-layout")])
		p["content_layout"] = c.String("content-layout")
	}
	if c.Changed("stop-condition") {
		f.Set("stopCondition", stopConditions[c.String("stop-condition")])
		p["stop_condition"] = c.String("stop-condition")
	}
	for _, lim := range []struct{ flag, key, param string }{{"up-limit", "up_limit", "upLimit"}, {"dl-limit", "dl_limit", "dlLimit"}} {
		if c.Changed(lim.flag) {
			n, err := parseSpeedLimit(lim.flag, c.String(lim.flag))
			if err != nil {
				return nil, nil, err
			}
			f.Set(lim.param, strconv.FormatInt(n, 10))
			p[lim.key] = positive(n)
		}
	}
	if c.Changed("ratio-limit") {
		v, err := parseRatioLimit("ratio-limit", c.String("ratio-limit"))
		if err != nil {
			return nil, nil, err
		}
		f.Set("ratioLimit", formatFloat(v))
		p["ratio_limit"] = c.String("ratio-limit")
	}
	for _, lim := range []struct{ flag, key, param string }{
		{"seeding-time-limit", "seeding_time_limit", "seedingTimeLimit"},
		{"inactive-seeding-time-limit", "inactive_seeding_time_limit", "inactiveSeedingTimeLimit"},
	} {
		if c.Changed(lim.flag) {
			v, err := parseTimeLimit(lim.flag, c.String(lim.flag))
			if err != nil {
				return nil, nil, err
			}
			f.Set(lim.param, strconv.FormatInt(v, 10))
			p[lim.key] = c.String(lim.flag)
		}
	}
	if c.Changed("share-limit-action") {
		f.Set("shareLimitAction", shareLimitActionAPI(c.String("share-limit-action")))
		p["share_limit_action"] = c.String("share-limit-action")
	}
	return f, p, nil
}

func runTorrentAdd(c *Ctx) (any, error) {
	sources := make([]*addSource, 0, len(c.Args))
	for _, a := range c.Args {
		src, err := parseAddSource(a)
		if err != nil {
			return nil, err
		}
		sources = append(sources, src)
	}
	fields, params, err := addOptions(c)
	if err != nil {
		return nil, err
	}
	client, err := c.Client()
	if err != nil {
		return nil, err
	}

	before, err := client.Torrents(c, qbt.ListOptions{})
	if err != nil {
		return nil, err
	}
	existing := map[string]bool{}
	for _, t := range before {
		existing[t.Hash] = true
	}

	res := &model.TorrentAdd{Action: "torrent.add", Hashes: []string{}, Added: make([]model.AddedTorrent, len(sources))}
	if len(params) > 0 {
		res.Params = params
	}
	seen := map[string]bool{}
	for i, src := range sources {
		entry := model.AddedTorrent{Source: src.raw, Status: "would_add"}
		if src.info != nil {
			entry.Hash = strOrNil(src.info.ID)
			entry.Name = strOrNil(src.info.Name)
			if existing[src.info.ID] || seen[src.info.ID] {
				entry.Status = "duplicate"
			}
			seen[src.info.ID] = true
		}
		res.Added[i] = entry
	}
	tally := func() {
		res.Count, res.DuplicateCount, res.FailedCount, res.PendingCount = 0, 0, 0, 0
		res.Hashes = []string{}
		for _, e := range res.Added {
			switch e.Status {
			case "added":
				res.Count++
				res.Hashes = append(res.Hashes, *e.Hash)
			case "duplicate":
				res.DuplicateCount++
			case "failed":
				res.FailedCount++
			case "pending":
				res.PendingCount++
			}
		}
	}
	tally()
	if doc, err, stop := c.gate(res, false); stop {
		return doc, err
	}

	var firstErr *output.Error
	var unresolved []int // sources the server accepted without telling us the hash
	for i, src := range sources {
		entry := &res.Added[i]
		if entry.Status == "duplicate" {
			continue
		}
		resp, err := client.AddTorrent(c, src.link, src.file, fields)
		if err != nil {
			e := output.AsError(err)
			// Transport and authentication problems affect every source;
			// stop instead of repeating them.
			if e.Code != output.CodeConflict && e.Code != output.CodeInvalidArgument {
				return nil, err
			}
			msg := e.Message
			if e.Code == output.CodeConflict {
				msg = "qBittorrent refused the torrent (it may already exist, or the source is not a valid torrent)"
			}
			entry.Status, entry.Error = "failed", &msg
			if firstErr == nil {
				firstErr = e
			}
			continue
		}
		switch {
		case entry.Hash != nil:
			entry.Status = "added"
		case len(resp.AddedTorrentIDs) > 0:
			entry.Hash = &resp.AddedTorrentIDs[0]
			entry.Status = "added"
		default:
			entry.Status = "pending"
			unresolved = append(unresolved, i)
		}
	}

	// Make the promise in the documentation true: every hash we return is
	// visible to the next command. The server registers torrents
	// asynchronously, so poll briefly. Sources whose hash only the server
	// knows are matched against torrents that appeared since `before`.
	deadline := time.Now().Add(8 * time.Second)
	for {
		want := 0
		for _, e := range res.Added {
			if e.Status == "added" || e.Status == "pending" {
				want++
			}
		}
		if want == 0 {
			break
		}
		now, err := client.Torrents(c, qbt.ListOptions{})
		if err != nil {
			return nil, err
		}
		present := map[string]qbt.Torrent{}
		var fresh []qbt.Torrent
		claimed := map[string]bool{}
		for _, e := range res.Added {
			if e.Hash != nil {
				claimed[*e.Hash] = true
			}
		}
		for _, t := range now {
			present[t.Hash] = t
			if !existing[t.Hash] && !claimed[t.Hash] {
				fresh = append(fresh, t)
			}
		}
		for n, i := range unresolved {
			if res.Added[i].Status == "pending" && n < len(fresh) && len(fresh) == countPending(res.Added) {
				h, name := fresh[n].Hash, fresh[n].Name
				res.Added[i].Hash, res.Added[i].Name, res.Added[i].Status = &h, &name, "added"
			}
		}
		missing := 0
		for i := range res.Added {
			e := &res.Added[i]
			if e.Status == "added" {
				if t, ok := present[*e.Hash]; ok {
					if e.Name == nil {
						e.Name = strOrNil(t.Name)
					}
				} else {
					missing++
				}
			}
			if e.Status == "pending" {
				missing++
			}
		}
		if missing == 0 || time.Now().After(deadline) {
			break
		}
		select {
		case <-c.Done():
			return nil, output.Errorf(output.CodeTimeout, "interrupted while confirming the added torrents")
		case <-time.After(300 * time.Millisecond):
		}
	}
	tally()

	if res.Count == 0 && res.PendingCount == 0 && res.FailedCount > 0 {
		e := output.Errorf(firstErr.Code, "none of the %d source(s) could be added: %s", len(sources), *firstFailure(res.Added)).
			WithHint("Check that each source is a valid magnet link, .torrent URL, or .torrent file. details.added lists every source with its error.")
		e.Details = map[string]any{"added": res.Added}
		return nil, e
	}
	return res, nil
}

func countPending(list []model.AddedTorrent) int {
	n := 0
	for _, e := range list {
		if e.Status == "pending" {
			n++
		}
	}
	return n
}

func firstFailure(list []model.AddedTorrent) *string {
	for _, e := range list {
		if e.Status == "failed" && e.Error != nil {
			return e.Error
		}
	}
	s := "unknown error"
	return &s
}
