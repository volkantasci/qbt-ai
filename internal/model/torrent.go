package model

import (
	"strings"
	"time"

	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// etaUnknown is qBittorrent's sentinel for "no estimate".
const etaUnknown = 8640000

// Limit modes used wherever qBittorrent overloads -2 and -1.
const (
	LimitGlobal    = "global"
	LimitUnlimited = "unlimited"
	LimitCustom    = "custom"
)

// Torrent is one torrent as reported by `torrent list` and `torrent show`.
type Torrent struct {
	Hash       string  `json:"hash" desc:"Torrent identifier used by every command: the v1 info hash, or the truncated v2 hash for v2-only torrents."`
	InfohashV1 *string `json:"infohash_v1"`
	InfohashV2 *string `json:"infohash_v2"`
	Name       string  `json:"name"`
	State      string  `json:"state" desc:"qBittorrent state name: error, missingFiles, uploading, stoppedUP, queuedUP, stalledUP, checkingUP, forcedUP, downloading, metaDL, forcedMetaDL, stoppedDL, queuedDL, stalledDL, checkingDL, forcedDL, checkingResumeData, moving, unknown."`
	Progress   float64 `json:"progress" desc:"0 to 1."`

	Size              *int64 `json:"size" desc:"Bytes selected for download; null until the metadata is available."`
	TotalSize         *int64 `json:"total_size" desc:"Bytes of all files, including skipped ones; null until the metadata is available."`
	Downloaded        int64  `json:"downloaded" desc:"Bytes."`
	Uploaded          int64  `json:"uploaded" desc:"Bytes."`
	DownloadedSession int64  `json:"downloaded_session" desc:"Bytes."`
	UploadedSession   int64  `json:"uploaded_session" desc:"Bytes."`
	AmountLeft        *int64 `json:"amount_left" desc:"Bytes still to download; null until the metadata is available."`
	Completed         int64  `json:"completed" desc:"Bytes completed."`

	DLSpeed    int64    `json:"dl_speed" desc:"Bytes per second."`
	UPSpeed    int64    `json:"up_speed" desc:"Bytes per second."`
	ETASeconds *int64   `json:"eta_seconds" desc:"null when there is no estimate (not downloading, or stalled)."`
	Ratio      *float64 `json:"ratio" desc:"Uploaded divided by downloaded; null when undefined."`
	Popularity float64  `json:"popularity"`

	Category     string   `json:"category" desc:"Empty string when uncategorized."`
	Tags         []string `json:"tags"`
	SavePath     string   `json:"save_path"`
	DownloadPath *string  `json:"download_path" desc:"Separate path for incomplete data; null when not used."`
	ContentPath  string   `json:"content_path" desc:"Path of the torrent's file or root folder."`
	RootPath     *string  `json:"root_path" desc:"Root folder for multi-file torrents; null for single-file torrents."`

	AddedAt        time.Time  `json:"added_at"`
	CompletedAt    *time.Time `json:"completed_at" desc:"null while incomplete."`
	LastActivityAt *time.Time `json:"last_activity_at" desc:"Last time a chunk was transferred."`
	SeenCompleteAt *time.Time `json:"seen_complete_at" desc:"Last time a complete copy was seen in the swarm; null if never."`

	Tracker       *string  `json:"tracker" desc:"First working tracker; null when none is working."`
	TrackersCount int      `json:"trackers_count"`
	NumSeeds      int      `json:"num_seeds" desc:"Seeds connected."`
	NumLeechs     int      `json:"num_leechs" desc:"Leechers connected."`
	NumComplete   *int     `json:"num_complete" desc:"Seeds in the swarm as reported by trackers; null when unknown."`
	NumIncomplete *int     `json:"num_incomplete" desc:"Leechers in the swarm as reported by trackers; null when unknown."`
	Availability  *float64 `json:"availability" desc:"Copies of the torrent available among connected peers; below 1 means nobody connected has all of it. null when qBittorrent reports none, which happens for complete torrents and for some torrents without peers: read null like 0 for an incomplete torrent."`

	DLLimit *int64 `json:"dl_limit" desc:"Per-torrent download limit in bytes per second; null means unlimited."`
	UPLimit *int64 `json:"up_limit" desc:"Per-torrent upload limit in bytes per second; null means unlimited."`

	RatioLimit                      *float64 `json:"ratio_limit" desc:"Custom ratio limit; null unless ratio_limit_mode is custom."`
	RatioLimitMode                  string   `json:"ratio_limit_mode" enum:"global,unlimited,custom"`
	SeedingTimeLimitSeconds         *int64   `json:"seeding_time_limit_seconds" desc:"Custom seeding time limit; null unless seeding_time_limit_mode is custom."`
	SeedingTimeLimitMode            string   `json:"seeding_time_limit_mode" enum:"global,unlimited,custom"`
	InactiveSeedingTimeLimitSeconds *int64   `json:"inactive_seeding_time_limit_seconds" desc:"Custom inactive seeding time limit; null unless the mode is custom."`
	InactiveSeedingTimeLimitMode    string   `json:"inactive_seeding_time_limit_mode" enum:"global,unlimited,custom"`
	EffectiveRatioLimit             *float64 `json:"effective_ratio_limit" desc:"Ratio limit in force after applying global settings; null means none."`
	EffectiveSeedingTimeLimitSecs   *int64   `json:"effective_seeding_time_limit_seconds" desc:"Seeding time limit in force; null means none."`
	EffectiveInactiveSeedingLimSecs *int64   `json:"effective_inactive_seeding_time_limit_seconds" desc:"Inactive seeding time limit in force; null means none."`
	ShareLimitAction                *string  `json:"share_limit_action" desc:"What happens when a share limit is reached: default, stop, remove, remove_with_content, enable_super_seeding. null on servers older than 5.2."`

	TimeActiveSeconds   int64  `json:"time_active_seconds"`
	SeedingTimeSeconds  int64  `json:"seeding_time_seconds"`
	ReannounceInSeconds *int64 `json:"reannounce_in_seconds" desc:"Time until the next tracker announce; null when none is scheduled."`

	AutoTMM                bool  `json:"auto_tmm" desc:"Automatic torrent management: the category decides the save path."`
	ForceStart             bool  `json:"force_start"`
	SequentialDownload     bool  `json:"sequential_download"`
	FirstLastPiecePriority bool  `json:"first_last_piece_priority"`
	SuperSeeding           bool  `json:"super_seeding"`
	Private                *bool `json:"private" desc:"null until metadata is available."`
	HasMetadata            bool  `json:"has_metadata" desc:"False while a magnet link is still resolving."`
	QueuePosition          *int  `json:"queue_position" desc:"Order among incomplete torrents, starting at 1; null for complete ones. It only limits anything while queueing is enabled (queueing_enabled in status)."`

	MagnetURI string `json:"magnet_uri"`
	Comment   string `json:"comment"`
}

// TorrentFields lists the Torrent field names accepted by --fields and
// --sort, in output order.
var TorrentFields = torrentFieldNames()

// sortKeys maps output field names to the API's sort keys where they differ.
var sortKeys = map[string]string{
	"dl_speed":                             "dlspeed",
	"up_speed":                             "upspeed",
	"eta_seconds":                          "eta",
	"added_at":                             "added_on",
	"completed_at":                         "completion_on",
	"last_activity_at":                     "last_activity",
	"seen_complete_at":                     "seen_complete",
	"seeding_time_limit_seconds":           "seeding_time_limit",
	"inactive_seeding_time_limit_seconds":  "inactive_seeding_time_limit",
	"effective_ratio_limit":                "max_ratio",
	"effective_seeding_time_limit_seconds": "max_seeding_time",
	"effective_inactive_seeding_time_limit_seconds": "max_inactive_seeding_time",
	"time_active_seconds":                           "time_active",
	"seeding_time_seconds":                          "seeding_time",
	"reannounce_in_seconds":                         "reannounce",
	"sequential_download":                           "seq_dl",
	"first_last_piece_priority":                     "f_l_piece_prio",
	"queue_position":                                "priority",
	"ratio_limit_mode":                              "ratio_limit",
	"seeding_time_limit_mode":                       "seeding_time_limit",
	"inactive_seeding_time_limit_mode":              "inactive_seeding_time_limit",
}

// SortKey translates an output field name into the API's sort parameter.
// ok is false when the field cannot be sorted on.
func SortKey(field string) (key string, ok bool) {
	for _, f := range TorrentFields {
		if f == field {
			if k, mapped := sortKeys[field]; mapped {
				return k, true
			}
			return field, true
		}
	}
	return "", false
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func timePtr(unix int64) *time.Time {
	if unix <= 0 {
		return nil
	}
	t := time.Unix(unix, 0).UTC()
	return &t
}

func nonNegInt(n int) *int {
	if n < 0 {
		return nil
	}
	return &n
}

func positiveInt64(n int64) *int64 {
	if n <= 0 {
		return nil
	}
	return &n
}

// limitMode decodes qBittorrent's -2 (use global) / -1 (unlimited) scheme.
func limitMode(v float64) string {
	switch {
	case v == -2:
		return LimitGlobal
	case v < 0:
		return LimitUnlimited
	default:
		return LimitCustom
	}
}

// ShareLimitActionName converts the API's action name to the output form.
func ShareLimitActionName(api string) string {
	switch api {
	case "Default":
		return "default"
	case "Stop":
		return "stop"
	case "Remove":
		return "remove"
	case "RemoveWithContent":
		return "remove_with_content"
	case "EnableSuperSeeding":
		return "enable_super_seeding"
	default:
		return strings.ToLower(api)
	}
}

// SplitTags turns the API's "a, b" tag string into a list.
func SplitTags(s string) []string {
	out := []string{}
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// FromAPI converts a torrents/info element.
func FromAPI(t qbt.Torrent) Torrent {
	out := Torrent{
		Hash:       t.Hash,
		InfohashV1: strPtr(t.InfohashV1),
		InfohashV2: strPtr(t.InfohashV2),
		Name:       t.Name,
		State:      t.State,
		Progress:   t.Progress,

		Downloaded:        t.Downloaded,
		Uploaded:          t.Uploaded,
		DownloadedSession: t.DownloadedSession,
		UploadedSession:   t.UploadedSession,
		Completed:         t.Completed,

		DLSpeed:    t.DLSpeed,
		UPSpeed:    t.UPSpeed,
		Popularity: t.Popularity,

		Category:     t.Category,
		Tags:         SplitTags(t.Tags),
		SavePath:     t.SavePath,
		DownloadPath: strPtr(t.DownloadPath),
		ContentPath:  t.ContentPath,
		RootPath:     strPtr(t.RootPath),

		AddedAt:        time.Unix(t.AddedOn, 0).UTC(),
		CompletedAt:    timePtr(t.CompletionOn),
		LastActivityAt: timePtr(t.LastActivity),
		SeenCompleteAt: timePtr(t.SeenComplete),

		Tracker:       strPtr(t.Tracker),
		TrackersCount: t.TrackersCount,
		NumSeeds:      t.NumSeeds,
		NumLeechs:     t.NumLeechs,
		NumComplete:   nonNegInt(t.NumComplete),
		NumIncomplete: nonNegInt(t.NumIncomplete),

		DLLimit: positiveInt64(t.DLLimit),
		UPLimit: positiveInt64(t.UPLimit),

		RatioLimitMode:               limitMode(t.RatioLimit),
		SeedingTimeLimitMode:         limitMode(float64(t.SeedingTimeLimit)),
		InactiveSeedingTimeLimitMode: limitMode(float64(t.InactiveSeedingTimeLimit)),

		TimeActiveSeconds:  t.TimeActive,
		SeedingTimeSeconds: t.SeedingTime,

		AutoTMM:                t.AutoTMM,
		ForceStart:             t.ForceStart,
		SequentialDownload:     t.SeqDL,
		FirstLastPiecePriority: t.FLPiecePrio,
		SuperSeeding:           t.SuperSeeding,
		Private:                t.Private,

		MagnetURI: t.MagnetURI,
		Comment:   t.Comment,
	}
	// A magnet that has not resolved yet has no sizes: the API reports
	// total_size -1 and zeros for the rest, which would read as "nothing to
	// download". Unknown is null.
	noMetadata := t.TotalSize < 0 || (t.HasMetadata != nil && !*t.HasMetadata)
	if !noMetadata {
		size, total, left := t.Size, t.TotalSize, t.AmountLeft
		out.Size, out.TotalSize, out.AmountLeft = &size, &total, &left
	}
	if t.ETA >= 0 && t.ETA < etaUnknown {
		eta := t.ETA
		out.ETASeconds = &eta
	}
	if t.Ratio >= 0 {
		r := t.Ratio
		out.Ratio = &r
	}
	if t.Availability >= 0 {
		a := t.Availability
		out.Availability = &a
	}
	if out.RatioLimitMode == LimitCustom {
		v := t.RatioLimit
		out.RatioLimit = &v
	}
	// The API reports time limits in minutes.
	if out.SeedingTimeLimitMode == LimitCustom {
		v := t.SeedingTimeLimit * 60
		out.SeedingTimeLimitSeconds = &v
	}
	if out.InactiveSeedingTimeLimitMode == LimitCustom {
		v := t.InactiveSeedingTimeLimit * 60
		out.InactiveSeedingTimeLimitSeconds = &v
	}
	if t.MaxRatio >= 0 {
		v := t.MaxRatio
		out.EffectiveRatioLimit = &v
	}
	if t.MaxSeedingTime >= 0 {
		v := t.MaxSeedingTime * 60
		out.EffectiveSeedingTimeLimitSecs = &v
	}
	if t.MaxInactiveSeedingTime >= 0 {
		v := t.MaxInactiveSeedingTime * 60
		out.EffectiveInactiveSeedingLimSecs = &v
	}
	if t.ShareLimitAction != nil {
		a := ShareLimitActionName(*t.ShareLimitAction)
		out.ShareLimitAction = &a
	}
	if t.Reannounce > 0 {
		v := t.Reannounce
		out.ReannounceInSeconds = &v
	}
	if t.HasMetadata != nil {
		out.HasMetadata = *t.HasMetadata
	} else {
		out.HasMetadata = t.State != "metaDL" && t.State != "forcedMetaDL" && t.TotalSize > 0
	}
	if t.Priority > 0 {
		p := t.Priority
		out.QueuePosition = &p
	}
	return out
}

// Target summarizes a torrent for previews and confirmations.
func Target(t qbt.Torrent) TorrentTarget {
	return TorrentTarget{
		Hash:        t.Hash,
		Name:        t.Name,
		Size:        t.Size,
		State:       t.State,
		Category:    t.Category,
		ContentPath: t.ContentPath,
	}
}

// Targets summarizes a list of torrents.
func Targets(ts []qbt.Torrent) []TorrentTarget {
	out := make([]TorrentTarget, len(ts))
	for i, t := range ts {
		out[i] = Target(t)
	}
	return out
}

// Tracker is one tracker of a torrent.
type Tracker struct {
	URL            string     `json:"url" desc:"Tracker URL, or one of the pseudo-trackers ** [DHT] **, ** [PeX] **, ** [LSD] **."`
	Status         string     `json:"status" enum:"disabled,not_contacted,working,updating,not_working,tracker_error,unreachable,unknown"`
	Tier           *int       `json:"tier" desc:"null for DHT, PeX, and LSD."`
	Message        string     `json:"message" desc:"Message from the tracker; this is where tracker-side errors appear."`
	NumPeers       *int       `json:"num_peers" desc:"Peers the tracker returned; null when unknown."`
	NumSeeds       *int       `json:"num_seeds" desc:"null when unknown."`
	NumLeeches     *int       `json:"num_leeches" desc:"null when unknown."`
	NumDownloaded  *int       `json:"num_downloaded" desc:"Completed downloads the tracker reports; null when unknown."`
	NextAnnounceAt *time.Time `json:"next_announce_at" desc:"null when not scheduled or on servers older than 5.1."`
}

var trackerStatus = map[int]string{
	0: "disabled", 1: "not_contacted", 2: "working", 3: "updating",
	4: "not_working", 5: "tracker_error", 6: "unreachable",
}

// TrackerFromAPI converts a torrents/trackers element.
func TrackerFromAPI(t qbt.Tracker) Tracker {
	out := Tracker{
		URL:           t.URL,
		Status:        "unknown",
		Tier:          nonNegInt(t.Tier),
		Message:       t.Msg,
		NumPeers:      nonNegInt(t.NumPeers),
		NumSeeds:      nonNegInt(t.NumSeeds),
		NumLeeches:    nonNegInt(t.NumLeeches),
		NumDownloaded: nonNegInt(t.NumDownloaded),
	}
	if s, ok := trackerStatus[t.Status]; ok {
		out.Status = s
	}
	if t.NextAnnounce != nil {
		out.NextAnnounceAt = timePtr(*t.NextAnnounce)
	}
	return out
}

// TrackersFromAPI converts a tracker list.
func TrackersFromAPI(ts []qbt.Tracker) []Tracker {
	out := make([]Tracker, len(ts))
	for i, t := range ts {
		out[i] = TrackerFromAPI(t)
	}
	return out
}

// TorrentDetail is a torrent with the extra data `torrent show` adds.
type TorrentDetail struct {
	Torrent
	DLSpeedAvg       int64      `json:"dl_speed_avg" desc:"Average download speed in bytes per second."`
	UPSpeedAvg       int64      `json:"up_speed_avg" desc:"Average upload speed in bytes per second."`
	SeedsTotal       int        `json:"seeds_total" desc:"Seeds known in the swarm."`
	PeersTotal       int        `json:"peers_total" desc:"Leechers known in the swarm."`
	ConnectionsCount int        `json:"connections_count"`
	ConnectionsLimit *int       `json:"connections_limit" desc:"null means unlimited."`
	TotalWasted      int64      `json:"total_wasted" desc:"Bytes discarded (failed hash checks and duplicates)."`
	PiecesNum        int        `json:"pieces_num"`
	PiecesHave       int        `json:"pieces_have"`
	PieceSize        int64      `json:"piece_size" desc:"Bytes."`
	CreatedBy        *string    `json:"created_by"`
	CreatedAt        *time.Time `json:"created_at" desc:"Creation date stored in the torrent; null when absent."`
	Trackers         []Tracker  `json:"trackers"`
}

// DetailFromAPI merges torrents/info, torrents/properties, and
// torrents/trackers into one record.
func DetailFromAPI(t qbt.Torrent, p *qbt.Properties, trackers []qbt.Tracker) TorrentDetail {
	d := TorrentDetail{
		Torrent:          FromAPI(t),
		DLSpeedAvg:       max64(p.DLSpeedAvg, 0),
		UPSpeedAvg:       max64(p.UPSpeedAvg, 0),
		SeedsTotal:       maxInt(p.SeedsTotal, 0),
		PeersTotal:       maxInt(p.PeersTotal, 0),
		ConnectionsCount: p.NbConnections,
		ConnectionsLimit: nil,
		TotalWasted:      p.TotalWasted,
		PiecesNum:        maxInt(p.PiecesNum, 0),
		PiecesHave:       maxInt(p.PiecesHave, 0),
		PieceSize:        max64(p.PieceSize, 0),
		CreatedBy:        strPtr(p.CreatedBy),
		CreatedAt:        timePtr(p.CreationDate),
		Trackers:         TrackersFromAPI(trackers),
	}
	if p.NbConnectionsLim > 0 {
		v := p.NbConnectionsLim
		d.ConnectionsLimit = &v
	}
	return d
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
