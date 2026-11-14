package model

import (
	"encoding/json"
	"time"

	"github.com/volkantasci/qbt-ai/internal/qbt"
)

// PluginCategory is a search category that a plugin supports.
type PluginCategory struct {
	ID   string `json:"id" desc:"Value for --category."`
	Name string `json:"name"`
}

// SearchPlugin is one installed search plugin.
type SearchPlugin struct {
	Name       string           `json:"name" desc:"Identifier used by --plugins and the plugin commands."`
	FullName   string           `json:"full_name"`
	Version    string           `json:"version"`
	URL        string           `json:"url"`
	Enabled    bool             `json:"enabled"`
	Categories []PluginCategory `json:"categories"`
}

// SearchPluginList is the output of `search plugin list`.
type SearchPluginList struct {
	Count   int            `json:"count"`
	Plugins []SearchPlugin `json:"plugins"`
}

// SearchJob is one search job on the server.
type SearchJob struct {
	ID     int    `json:"id"`
	Status string `json:"status" enum:"running,finished" desc:"finished: the search has ended, on its own or through search stop."`
	Total  int    `json:"total" desc:"Results found so far."`
}

// SearchJobList is the output of `search status` and `search start`.
type SearchJobList struct {
	Count int         `json:"count"`
	Jobs  []SearchJob `json:"jobs"`
}

// SearchResult is one search hit.
type SearchResult struct {
	Name           string     `json:"name"`
	URL            string     `json:"url" desc:"Magnet link or .torrent URL; pass it to torrent add, or to search download when the site needs the plugin to fetch it."`
	Size           *int64     `json:"size" desc:"Bytes; null when the site does not say."`
	Seeders        *int       `json:"seeders" desc:"null when unknown."`
	Leechers       *int       `json:"leechers" desc:"null when unknown."`
	Plugin         string     `json:"plugin" desc:"Name of the plugin that found it."`
	SiteURL        string     `json:"site_url"`
	DescriptionURL *string    `json:"description_url"`
	PublishedAt    *time.Time `json:"published_at"`
}

// SearchResults is the output of `search run` and `search results`.
type SearchResults struct {
	ID      *int           `json:"id" desc:"Job id; null for search run, which deletes its job when done."`
	Status  string         `json:"status" enum:"running,finished" desc:"finished: the search has ended and no more results will arrive."`
	Total   int            `json:"total" desc:"Results the job has found in total."`
	Offset  int            `json:"offset"`
	Count   int            `json:"count" desc:"Results in this document."`
	Results []SearchResult `json:"results"`
}

// APISearchResult mirrors one element of search/results.
type APISearchResult struct {
	FileName   string `json:"fileName"`
	FileURL    string `json:"fileUrl"`
	FileSize   int64  `json:"fileSize"`
	NbSeeders  int    `json:"nbSeeders"`
	NbLeechers int    `json:"nbLeechers"`
	EngineName string `json:"engineName"`
	SiteURL    string `json:"siteUrl"`
	DescrLink  string `json:"descrLink"`
	PubDate    int64  `json:"pubDate"`
}

// SearchResultsFromAPI converts search results.
func SearchResultsFromAPI(raw []APISearchResult) []SearchResult {
	out := make([]SearchResult, len(raw))
	for i, r := range raw {
		s := SearchResult{
			Name: r.FileName, URL: r.FileURL, Plugin: r.EngineName, SiteURL: r.SiteURL,
			DescriptionURL: strPtr(r.DescrLink), PublishedAt: timePtr(r.PubDate),
			Seeders: nonNegInt(r.NbSeeders), Leechers: nonNegInt(r.NbLeechers),
		}
		if r.FileSize >= 0 {
			size := r.FileSize
			s.Size = &size
		}
		out[i] = s
	}
	return out
}

// LogEntry is one line of qBittorrent's main log.
type LogEntry struct {
	ID      int       `json:"id" desc:"Increasing id; pass the last one as --since-id to read only newer entries."`
	Level   string    `json:"level" enum:"normal,info,warning,critical"`
	Message string    `json:"message"`
	At      time.Time `json:"at"`
}

// LogEntries is the output of `log main`.
type LogEntries struct {
	Count   int        `json:"count"`
	LastID  *int       `json:"last_id" desc:"Id of the newest entry returned; null when there are none. Use it as the next --since-id."`
	Entries []LogEntry `json:"entries"`
}

// PeerLogEntry is one line of the peer log (bans and blocks).
type PeerLogEntry struct {
	ID      int       `json:"id"`
	IP      string    `json:"ip"`
	Blocked bool      `json:"blocked" desc:"True when the peer was blocked, false when it was banned."`
	Reason  string    `json:"reason"`
	At      time.Time `json:"at"`
}

// PeerLogEntries is the output of `log peers`.
type PeerLogEntries struct {
	Count   int            `json:"count"`
	LastID  *int           `json:"last_id"`
	Entries []PeerLogEntry `json:"entries"`
}

// LogLevels maps the API's bit values to level names.
var LogLevels = map[int]string{1: "normal", 2: "info", 4: "warning", 8: "critical"}

// CreatorTask is one torrent creation task.
type CreatorTask struct {
	ID              string     `json:"id"`
	Status          string     `json:"status" enum:"queued,running,finished,failed"`
	Progress        *float64   `json:"progress" desc:"0 to 1 while running; null otherwise."`
	SourcePath      string     `json:"source_path" desc:"File or folder on the server that the torrent is made from."`
	TorrentFilePath *string    `json:"torrent_file_path" desc:"Where the server saves the .torrent; null when it is only kept for download."`
	Format          *string    `json:"format" enum:"v1,v2,hybrid" desc:"null when the server does not report it (builds with libtorrent 1.x only make v1 torrents)."`
	PieceSize       int64      `json:"piece_size" desc:"Bytes; 0 means automatic until the task finishes."`
	Private         bool       `json:"private"`
	Comment         *string    `json:"comment"`
	Trackers        []string   `json:"trackers"`
	WebSeeds        []string   `json:"web_seeds"`
	AddedAt         *time.Time `json:"added_at" desc:"null on servers older than 5.3, which report task times without a time zone."`
	StartedAt       *time.Time `json:"started_at" desc:"null until the task starts, and on servers older than 5.3."`
	FinishedAt      *time.Time `json:"finished_at" desc:"null until the task ends, and on servers older than 5.3."`
	Error           *string    `json:"error" desc:"Why the task failed; null otherwise."`
}

// CreatorTaskList is the output of `creator status`.
type CreatorTaskList struct {
	Count int           `json:"count"`
	Tasks []CreatorTask `json:"tasks"`
}

// SyncMainData is the output of `sync maindata`.
type SyncMainData struct {
	RID               int64                     `json:"rid" desc:"Response id. Pass it as --rid next time to receive only what changed since."`
	FullUpdate        bool                      `json:"full_update" desc:"True when this is a complete snapshot, false when it is a delta to apply on top of the previous one."`
	Torrents          map[string]map[string]any `json:"torrents" desc:"Hash to Torrent. In a delta only changed torrents appear, each with only the properties that changed; property names and units are those of the Torrent definition."`
	TorrentsRemoved   []string                  `json:"torrents_removed"`
	Categories        map[string]map[string]any `json:"categories" desc:"Category name to its changed properties (save_path)."`
	CategoriesRemoved []string                  `json:"categories_removed"`
	Tags              []string                  `json:"tags" desc:"Tags added since the last response (all tags in a full update)."`
	TagsRemoved       []string                  `json:"tags_removed"`
	ServerState       map[string]any            `json:"server_state" desc:"Changed global state: connection_status, dht_nodes, dl_speed, up_speed, dl_limit, up_limit, alt_speed_enabled, session_paused, queueing_enabled, free_space, alltime_downloaded, alltime_uploaded, session_downloaded, session_uploaded, global_ratio, total_peer_connections. Same units as the status command."`
}

// SyncPeers is the output of `sync peers`.
type SyncPeers struct {
	RID          int64                     `json:"rid"`
	FullUpdate   bool                      `json:"full_update"`
	Hash         string                    `json:"hash"`
	Peers        map[string]map[string]any `json:"peers" desc:"ip:port to the peer's properties (only the changed ones in a delta), named as in the Peer definition."`
	PeersRemoved []string                  `json:"peers_removed"`
}

// PartialTorrent converts a possibly partial torrent object from
// sync/maindata into output properties. Only properties that can be derived
// from the keys present in the delta are emitted.
func PartialTorrent(hash string, raw json.RawMessage) map[string]any {
	var present map[string]json.RawMessage
	if err := json.Unmarshal(raw, &present); err != nil {
		return map[string]any{}
	}
	var t qbt.Torrent
	_ = json.Unmarshal(raw, &t)
	t.Hash = hash
	full, _ := json.Marshal(FromAPI(t))
	var all map[string]any
	_ = json.Unmarshal(full, &all)

	out := map[string]any{}
	for apiKey := range present {
		fields, ok := apiToOutput[apiKey]
		if !ok {
			if _, same := all[apiKey]; same {
				fields = []string{apiKey}
			}
		}
		for _, f := range fields {
			out[f] = all[f]
		}
	}
	return out
}

// apiToOutput maps torrents/info keys to the output properties derived from
// them, where the names differ or one key feeds several properties.
var apiToOutput = map[string][]string{
	"dlspeed": {"dl_speed"}, "upspeed": {"up_speed"}, "eta": {"eta_seconds"},
	"added_on": {"added_at"}, "completion_on": {"completed_at"}, "last_activity": {"last_activity_at"},
	"seen_complete": {"seen_complete_at"}, "seq_dl": {"sequential_download"},
	"f_l_piece_prio": {"first_last_piece_priority"}, "priority": {"queue_position"},
	"ratio_limit":                 {"ratio_limit", "ratio_limit_mode"},
	"seeding_time_limit":          {"seeding_time_limit_seconds", "seeding_time_limit_mode"},
	"inactive_seeding_time_limit": {"inactive_seeding_time_limit_seconds", "inactive_seeding_time_limit_mode"},
	"max_ratio":                   {"effective_ratio_limit"}, "max_seeding_time": {"effective_seeding_time_limit_seconds"},
	"max_inactive_seeding_time": {"effective_inactive_seeding_time_limit_seconds"},
	"time_active":               {"time_active_seconds"}, "seeding_time": {"seeding_time_seconds"},
	"reannounce": {"reannounce_in_seconds"}, "state": {"state"},
}

// ServerStateFromAPI converts a possibly partial server_state object.
func ServerStateFromAPI(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	var m map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return out
	}
	limit := func(v any) any {
		if n, ok := v.(float64); ok && n > 0 {
			return int64(n)
		}
		return nil
	}
	rename := map[string]string{
		"connection_status": "connection_status", "dht_nodes": "dht_nodes", "dl_info_speed": "dl_speed",
		"up_info_speed": "up_speed", "use_alt_speed_limits": "alt_speed_enabled", "session_state": "session_paused",
		"queueing": "queueing_enabled", "free_space_on_disk": "free_space", "alltime_dl": "alltime_downloaded",
		"alltime_ul": "alltime_uploaded", "dl_info_data": "session_downloaded", "up_info_data": "session_uploaded",
		"total_peer_connections": "total_peer_connections",
	}
	for k, v := range m {
		switch k {
		case "dl_rate_limit":
			out["dl_limit"] = limit(v)
		case "up_rate_limit":
			out["up_limit"] = limit(v)
		case "global_ratio":
			// The API sends the ratio as text; "-" or "∞" when undefined.
			out["global_ratio"] = nil
			if s, ok := v.(string); ok {
				var f float64
				if json.Unmarshal([]byte(s), &f) == nil {
					out["global_ratio"] = f
				}
			}
		default:
			if name, ok := rename[k]; ok {
				out[name] = v
			}
		}
	}
	return out
}
