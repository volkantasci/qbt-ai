package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
)

var logLevelNames = []string{"normal", "info", "warning", "critical"}

var _ = register(func() []*Spec {
	return []*Spec{
		{
			Path:    "log main",
			Summary: "Read qBittorrent's log",
			Long: "Returns the newest --limit entries (default 100), oldest first. This is where tracker failures, disk " +
				"errors, RSS fetch errors, and failed .torrent downloads are explained. Narrow it with " +
				"--levels warning,critical. To follow the log, pass the previous `last_id` as --since-id.",
			Endpoints: []string{"log/main"},
			Output:    model.LogEntries{},
			Examples:  []string{"qbt-ai log main --levels warning,critical", "qbt-ai log main --since-id 120"},
			Flags: func(fs *pflag.FlagSet) {
				fs.StringSlice("levels", nil, "Comma-separated levels to include: normal, info, warning, critical (default: all)")
				fs.Int("since-id", -1, "Only entries with an id greater than this")
				fs.Int("limit", 100, "Maximum number of entries, counted from the newest; 0 means all")
			},
			Enums:   map[string][]string{"levels": logLevelNames},
			Columns: []string{"id", "at", "level", "message"},
			Run: func(c *Ctx) (any, error) {
				if c.Int("limit") < 0 {
					return nil, c.invalid("--limit must not be negative")
				}
				levels := c.Strings("levels")
				q := url.Values{"last_known_id": {strconv.Itoa(c.Int("since-id"))}}
				for _, l := range logLevelNames {
					q.Set(l, strconv.FormatBool(len(levels) == 0 || contains(levels, l)))
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				var raw []struct {
					ID        int    `json:"id"`
					Message   string `json:"message"`
					Timestamp int64  `json:"timestamp"`
					Type      int    `json:"type"`
				}
				if err := client.GetJSON(c, "log/main", q, &raw); err != nil {
					return nil, err
				}
				if limit := c.Int("limit"); limit > 0 && len(raw) > limit {
					raw = raw[len(raw)-limit:]
				}
				out := model.LogEntries{Count: len(raw), Entries: make([]model.LogEntry, len(raw))}
				for i, r := range raw {
					level, ok := model.LogLevels[r.Type]
					if !ok {
						level = "normal"
					}
					out.Entries[i] = model.LogEntry{ID: r.ID, Level: level, Message: r.Message, At: logTime(r.Timestamp)}
				}
				if len(raw) > 0 {
					out.LastID = &raw[len(raw)-1].ID
				}
				return out, nil
			},
		},
		{
			Path:      "log peers",
			Summary:   "Read the log of blocked and banned peers",
			Endpoints: []string{"log/peers"},
			Output:    model.PeerLogEntries{},
			Examples:  []string{"qbt-ai log peers"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Int("since-id", -1, "Only entries with an id greater than this")
				fs.Int("limit", 100, "Maximum number of entries, counted from the newest; 0 means all")
			},
			Run: func(c *Ctx) (any, error) {
				if c.Int("limit") < 0 {
					return nil, c.invalid("--limit must not be negative")
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				var raw []struct {
					ID        int    `json:"id"`
					IP        string `json:"ip"`
					Blocked   bool   `json:"blocked"`
					Reason    string `json:"reason"`
					Timestamp int64  `json:"timestamp"`
				}
				if err := client.GetJSON(c, "log/peers", url.Values{"last_known_id": {strconv.Itoa(c.Int("since-id"))}}, &raw); err != nil {
					return nil, err
				}
				if limit := c.Int("limit"); limit > 0 && len(raw) > limit {
					raw = raw[len(raw)-limit:]
				}
				out := model.PeerLogEntries{Count: len(raw), Entries: make([]model.PeerLogEntry, len(raw))}
				for i, r := range raw {
					out.Entries[i] = model.PeerLogEntry{ID: r.ID, IP: r.IP, Blocked: r.Blocked, Reason: r.Reason, At: logTime(r.Timestamp)}
				}
				if len(raw) > 0 {
					out.LastID = &raw[len(raw)-1].ID
				}
				return out, nil
			},
		},
		{
			Path:    "sync maindata",
			Summary: "Get the complete state once, then only what changed since the previous call",
			Long: "For a program that keeps a local copy of the server's state. Call it without --rid (or with 0) for a " +
				"full snapshot, then pass the `rid` of each response to the next call: the answer contains only torrents " +
				"and properties that changed, plus lists of what was removed. `full_update` true means the server sent a " +
				"complete snapshot again and the local copy must be replaced. For one-off questions use `torrent list` " +
				"and `status`, which need no state.\n\n" +
				"Deltas need API-key authentication (qBittorrent 5.2+): the server remembers what it last sent per login " +
				"session, and with password login every command is a new session, so every answer is a full snapshot " +
				"(`full_update` true). The output is still correct, only not incremental.",
			Endpoints: []string{"sync/maindata"},
			Output:    model.SyncMainData{},
			Examples:  []string{"qbt-ai sync maindata", "qbt-ai sync maindata --rid 12"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Int64("rid", 0, "Response id from the previous call; 0 asks for a full snapshot")
			},
			Run: func(c *Ctx) (any, error) {
				if c.Int64("rid") < 0 {
					return nil, c.invalid("--rid must not be negative")
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				warnSessionBoundSync(c, client.AuthMethod())
				md, err := client.SyncMainData(c, c.Int64("rid"))
				if err != nil {
					return nil, err
				}
				out := model.SyncMainData{
					RID: md.RID, FullUpdate: md.FullUpdate,
					Torrents: map[string]map[string]any{}, TorrentsRemoved: orEmpty(md.TorrentsRemoved),
					Categories: map[string]map[string]any{}, CategoriesRemoved: orEmpty(md.CategoriesRemoved),
					Tags: orEmpty(md.Tags), TagsRemoved: orEmpty(md.TagsRemoved),
					ServerState: model.ServerStateFromAPI(md.ServerState),
				}
				for hash, raw := range md.Torrents {
					out.Torrents[hash] = model.PartialTorrent(hash, raw)
				}
				for name, raw := range md.Categories {
					var cat map[string]any
					_ = json.Unmarshal(raw, &cat)
					entry := map[string]any{}
					if sp, ok := cat["savePath"].(string); ok {
						entry["save_path"] = strOrNil(sp)
					}
					out.Categories[name] = entry
				}
				return out, nil
			},
		},
		{
			Path:      "sync peers",
			Summary:   "Get a torrent's peers once, then only the changes",
			Long:      "The incremental counterpart of `torrent peers list`, used like `sync maindata`: pass each response's `rid` to the next call. As with `sync maindata`, deltas need API-key authentication; otherwise every answer is the full list.",
			Args:      []Arg{hashArg},
			Endpoints: []string{"torrents/info", "sync/torrentPeers"},
			Output:    model.SyncPeers{},
			Examples:  []string{"qbt-ai sync peers 8c2127", "qbt-ai sync peers 8c2127 --rid 4"},
			Flags: func(fs *pflag.FlagSet) {
				fs.Int64("rid", 0, "Response id from the previous call; 0 asks for the full list")
			},
			Run: func(c *Ctx) (any, error) {
				t, client, err := c.one()
				if err != nil {
					return nil, err
				}
				var resp struct {
					RID          int64                     `json:"rid"`
					FullUpdate   bool                      `json:"full_update"`
					Peers        map[string]map[string]any `json:"peers"`
					PeersRemoved []string                  `json:"peers_removed"`
				}
				warnSessionBoundSync(c, client.AuthMethod())
				q := url.Values{"hash": {t.Hash}, "rid": {strconv.FormatInt(c.Int64("rid"), 10)}}
				if err := client.GetJSON(c, "sync/torrentPeers", q, &resp); err != nil {
					return nil, err
				}
				out := model.SyncPeers{RID: resp.RID, FullUpdate: resp.FullUpdate, Hash: t.Hash, Peers: map[string]map[string]any{}, PeersRemoved: orEmpty(resp.PeersRemoved)}
				for addr, p := range resp.Peers {
					peer := map[string]any{}
					for k, v := range p {
						switch k {
						case "country", "files", "host_name", "peer_id_client":
							// Not part of the Peer definition.
						case "country_code":
							if s, _ := v.(string); s == "" {
								peer[k] = nil
							} else {
								peer[k] = v
							}
						default:
							peer[k] = v
						}
					}
					out.Peers[addr] = peer
				}
				return out, nil
			},
		},
	}
})

// warnSessionBoundSync tells the caller, on stderr, why a delta request will
// come back as a full snapshot.
func warnSessionBoundSync(c *Ctx, authMethod string) {
	if c.Int64("rid") > 0 && authMethod != "api_key" {
		fmt.Fprintln(c.Stderr, "warning: --rid needs API-key authentication to get a delta; without it every command is a new login session and the server answers with a full snapshot")
	}
}

// logTime converts a log timestamp. qBittorrent 5.x reports seconds; a value
// too large to be seconds is taken as milliseconds.
func logTime(ts int64) time.Time {
	if ts > 1e11 {
		return time.UnixMilli(ts).UTC()
	}
	return time.Unix(ts, 0).UTC()
}

// orEmpty returns the non-blank elements of s, never nil.
func orEmpty(s []string) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		if strings.TrimSpace(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

var creatorFormats = []string{"v1", "v2", "hybrid"}

type apiCreatorTask struct {
	TaskID          string   `json:"taskID"`
	SourcePath      string   `json:"sourcePath"`
	PieceSize       int64    `json:"pieceSize"`
	Private         bool     `json:"private"`
	TimeAdded       flexTime `json:"timeAdded"`
	TimeStarted     flexTime `json:"timeStarted"`
	TimeFinished    flexTime `json:"timeFinished"`
	Format          string   `json:"format"`
	Status          string   `json:"status"`
	Comment         string   `json:"comment"`
	TorrentFilePath string   `json:"torrentFilePath"`
	Trackers        []string `json:"trackers"`
	URLSeeds        []string `json:"urlSeeds"`
	ErrorMessage    string   `json:"errorMessage"`
	Progress        *float64 `json:"progress"`
}

// flexTime is a Unix timestamp that qBittorrent before 5.3 sends as locale
// text without a time zone. Such text cannot be converted to a point in time
// reliably, so it decodes to zero, which the output reports as null.
type flexTime int64

func (f *flexTime) UnmarshalJSON(data []byte) error {
	var n int64
	if err := json.Unmarshal(data, &n); err == nil {
		*f = flexTime(n)
	}
	return nil
}

func timeOrNil(ts flexTime) *time.Time {
	if ts <= 0 {
		return nil
	}
	t := time.Unix(int64(ts), 0).UTC()
	return &t
}

func creatorTaskNotFound(err error, id string) error {
	e := output.AsError(err)
	if e != nil && e.Code == output.CodeNotFound {
		e.Message = "there is no torrent creation task with id " + quote(id)
		return e.WithHint("List the tasks with `qbt-ai creator status`. Tasks are lost when qBittorrent restarts.")
	}
	return err
}

var _ = register(func() []*Spec {
	taskArg := Arg{Name: "task-id", Required: true, Desc: "Task id from `creator add` or `creator status`"}
	return []*Spec{
		{
			Path:    "creator add",
			Summary: "Start creating a .torrent file from a file or folder on the server",
			Long: "Returns the task id in `result.task_id`. Creation runs in the background: poll `creator status <id>` " +
				"until the status is `finished`, then fetch the file with `creator download <id> --output FILE`. " +
				"With --torrent-file-path the server also saves the .torrent itself. By default the new torrent is not " +
				"added to qBittorrent; pass --start-seeding true to add it and seed the data.",
			Args:      []Arg{{Name: "source-path", Required: true, Desc: "Absolute path of a file or folder on the server"}},
			Mutating:  true,
			Endpoints: []string{"torrentcreator/addTask"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai creator add /downloads/my-release --tracker https://tracker.example/announce --private"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("torrent-file-path", "", "Path on the server where the .torrent is saved")
				fs.Bool("private", false, "Mark the torrent private (no DHT, PeX, or LSD)")
				fs.String("format", "", "Torrent format: v1, v2, or hybrid (default: the server's)")
				fs.Int64("piece-size", 0, "Piece size in bytes; 0 chooses automatically")
				fs.String("comment", "", "Comment stored in the torrent")
				fs.String("source", "", "Source tag stored in the torrent (used by private trackers)")
				fs.StringArray("tracker", nil, "Tracker announce URL (repeatable)")
				fs.StringArray("web-seed", nil, "Web seed URL (repeatable)")
				fs.String("start-seeding", "false", "Add the new torrent to qBittorrent and seed it: true or false")
			},
			Enums: map[string][]string{"format": creatorFormats, "start-seeding": boolValues},
			Run: func(c *Ctx) (any, error) {
				src := c.Args[0]
				if !strings.HasPrefix(src, "/") && !(len(src) > 2 && src[1] == ':') {
					return nil, c.invalid("the source path must be an absolute path on the server, got %q", src).
						WithHint("Find it with `qbt-ai app ls /downloads`.")
				}
				form := url.Values{"sourcePath": {src}, "startSeeding": {c.String("start-seeding")}}
				params := map[string]any{"start_seeding": c.String("start-seeding") == "true"}
				for _, s := range []struct{ flag, param, key string }{
					{"torrent-file-path", "torrentFilePath", "torrent_file_path"}, {"format", "format", "format"},
					{"comment", "comment", "comment"}, {"source", "source", "source"},
				} {
					if c.Changed(s.flag) {
						form.Set(s.param, c.String(s.flag))
						params[s.key] = c.String(s.flag)
					}
				}
				if c.Bool("private") {
					form.Set("private", "true")
					params["private"] = true
				}
				if c.Changed("piece-size") {
					if c.Int64("piece-size") < 0 {
						return nil, c.invalid("--piece-size must not be negative")
					}
					form.Set("pieceSize", strconv.FormatInt(c.Int64("piece-size"), 10))
					params["piece_size"] = c.Int64("piece-size")
				}
				if tr := c.StringArray("tracker"); len(tr) > 0 {
					form.Set("trackers", strings.Join(tr, "|"))
					params["trackers"] = tr
				}
				if ws := c.StringArray("web-seed"); len(ws) > 0 {
					form.Set("urlSeeds", strings.Join(ws, "|"))
					params["web_seeds"] = ws
				}
				act := model.NewAction("creator.add", src).WithParams(params)
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				var resp struct {
					TaskID string `json:"taskID"`
				}
				if err := client.PostJSON(c, "torrentcreator/addTask", form, &resp); err != nil {
					e := output.AsError(err)
					if e.Code == output.CodeConflict {
						e.Message = "qBittorrent has too many torrent creation tasks"
						return nil, e.WithHint("Remove finished tasks with `qbt-ai creator delete ID` (list them with `qbt-ai creator status`), then retry.")
					}
					return nil, err
				}
				act.Result = map[string]any{"task_id": resp.TaskID}
				return act, nil
			},
		},
		{
			Path:      "creator status",
			Summary:   "List torrent creation tasks, or show one",
			Long:      "A task that fails (for example because the source path does not exist) has status `failed` and the reason in `error`.",
			Args:      []Arg{{Name: "task-id", Desc: "Task id (default: all tasks)"}},
			Endpoints: []string{"torrentcreator/status"},
			Output:    model.CreatorTaskList{},
			Examples:  []string{"qbt-ai creator status", "qbt-ai creator status 3f2a"},
			Columns:   []string{"id", "status", "progress", "source_path", "error"},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				q := url.Values{}
				id := ""
				if len(c.Args) > 0 {
					id = c.Args[0]
					q.Set("taskID", id)
				}
				var raw []apiCreatorTask
				if err := client.GetJSON(c, "torrentcreator/status", q, &raw); err != nil {
					return nil, creatorTaskNotFound(err, id)
				}
				out := model.CreatorTaskList{Count: len(raw), Tasks: make([]model.CreatorTask, len(raw))}
				for i, r := range raw {
					out.Tasks[i] = model.CreatorTask{
						ID: r.TaskID, Status: strings.ToLower(r.Status), Progress: r.Progress, SourcePath: r.SourcePath,
						TorrentFilePath: strOrNil(r.TorrentFilePath), Format: strOrNil(strings.ToLower(r.Format)), PieceSize: r.PieceSize, Private: r.Private,
						Comment: strOrNil(r.Comment), Trackers: orEmpty(r.Trackers), WebSeeds: orEmpty(r.URLSeeds),
						AddedAt: timeOrNil(r.TimeAdded), StartedAt: timeOrNil(r.TimeStarted), FinishedAt: timeOrNil(r.TimeFinished),
						Error: strOrNil(r.ErrorMessage),
					}
					if out.Tasks[i].Progress != nil && *out.Tasks[i].Progress > 1 {
						// The API reports percent.
						p := *out.Tasks[i].Progress / 100
						out.Tasks[i].Progress = &p
					}
				}
				return out, nil
			},
		},
		{
			Path:      "creator download",
			Summary:   "Save the .torrent file of a finished creation task to a local path",
			Args:      []Arg{taskArg},
			Endpoints: []string{"torrentcreator/torrentFile"},
			Output:    model.FileWritten{},
			Examples:  []string{"qbt-ai creator download 3f2a --output ./my-release.torrent"},
			Flags: func(fs *pflag.FlagSet) {
				fs.String("output", "", "Local file to write (required)")
				fs.Bool("overwrite", false, "Replace the file if it already exists")
			},
			Run: func(c *Ctx) (any, error) {
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				id := c.Args[0]
				return downloadToFile(c, "creator.download", "torrentcreator/torrentFile", url.Values{"taskID": {id}}, nil, nil,
					func(e *output.Error) *output.Error {
						switch e.Code {
						case output.CodeNotFound:
							return output.AsError(creatorTaskNotFound(e, id))
						case output.CodeConflict:
							return e.WithHint("The task is not finished, or it failed. Check it with `qbt-ai creator status %s`.", id)
						}
						return e
					}, client)
			},
		},
		{
			Path:      "creator delete",
			Summary:   "Remove a torrent creation task",
			Long:      "Removes the task from the list. Files on the server, including a saved .torrent, are kept.",
			Args:      []Arg{taskArg},
			Mutating:  true,
			Endpoints: []string{"torrentcreator/deleteTask"},
			Output:    model.Action{},
			Examples:  []string{"qbt-ai creator delete 3f2a"},
			Run: func(c *Ctx) (any, error) {
				act := model.NewAction("creator.delete", c.Args[0])
				if doc, err, stop := c.gate(act, false); stop {
					return doc, err
				}
				client, err := c.Client()
				if err != nil {
					return nil, err
				}
				if _, err := client.Post(c, "torrentcreator/deleteTask", url.Values{"taskID": {c.Args[0]}}); err != nil {
					return nil, creatorTaskNotFound(err, c.Args[0])
				}
				return act, nil
			},
		},
	}
})
