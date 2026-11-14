package model

// AddedTorrent is the outcome for one source given to `torrent add`.
type AddedTorrent struct {
	Source string  `json:"source" desc:"The magnet link, URL, or file path as given."`
	Hash   *string `json:"hash" desc:"Torrent hash; null only when status is pending or failed and the hash could not be determined."`
	Name   *string `json:"name" desc:"Name from the .torrent file or the magnet link's dn parameter; null when unknown."`
	Status string  `json:"status" enum:"added,duplicate,failed,pending,would_add" desc:"added: now in qBittorrent. duplicate: was already there, nothing changed. failed: qBittorrent rejected it. pending: qBittorrent accepted a URL and is still fetching the .torrent file. would_add: dry run."`
	Error  *string `json:"error" desc:"Why the source failed; null otherwise."`
}

// TorrentAdd is the output of `torrent add`.
type TorrentAdd struct {
	Action         string         `json:"action"`
	DryRun         bool           `json:"dry_run"`
	Count          int            `json:"count" desc:"Number of torrents added by this call."`
	Hashes         []string       `json:"hashes" desc:"Hashes of the torrents added by this call, ready to pass to wait."`
	DuplicateCount int            `json:"duplicate_count"`
	FailedCount    int            `json:"failed_count"`
	PendingCount   int            `json:"pending_count"`
	Added          []AddedTorrent `json:"added" desc:"One entry per source, in the order given."`
	Params         map[string]any `json:"params,omitempty" desc:"Options applied to the added torrents."`
}

// ConfirmMessage implements the confirmation preview.
func (a *TorrentAdd) ConfirmMessage() string { return "torrent add would add torrents" }

// ConfirmDetails implements the confirmation preview.
func (a *TorrentAdd) ConfirmDetails() map[string]any {
	return map[string]any{"action": a.Action, "count": len(a.Added), "added": a.Added}
}

// Finalize implements the confirmation preview.
func (a *TorrentAdd) Finalize(dryRun bool) { a.DryRun = dryRun }

// WaitTorrent is the state of one torrent when `wait` returns.
type WaitTorrent struct {
	Hash        string  `json:"hash"`
	Name        string  `json:"name"`
	State       string  `json:"state" desc:"qBittorrent state name, or \"removed\" when the torrent no longer exists."`
	Progress    float64 `json:"progress"`
	DLSpeed     int64   `json:"dl_speed" desc:"Bytes per second."`
	ETASeconds  *int64  `json:"eta_seconds"`
	NumSeeds    int     `json:"num_seeds"`
	HasMetadata bool    `json:"has_metadata"`
	SavePath    string  `json:"save_path" desc:"Directory the torrent is saved in."`
	ContentPath string  `json:"content_path" desc:"The torrent's root folder, or its file when it has a single file."`
	Satisfied   bool    `json:"satisfied" desc:"Whether this torrent meets the condition."`
}

// WaitResult is the output of `wait`.
type WaitResult struct {
	Condition      string        `json:"condition"`
	Reached        bool          `json:"reached" desc:"Always true in a success document; a wait that does not reach its condition fails with timeout or wait_failed."`
	ElapsedSeconds int64         `json:"elapsed_seconds"`
	Torrents       []WaitTorrent `json:"torrents"`
}

// FileWritten is the output of commands that save a file locally.
type FileWritten struct {
	Action string  `json:"action"`
	Hash   *string `json:"hash" desc:"Torrent the file belongs to; null when not applicable."`
	Name   *string `json:"name"`
	Path   string  `json:"path" desc:"Absolute path of the file that was written."`
	Size   int64   `json:"size" desc:"Bytes written."`
}
