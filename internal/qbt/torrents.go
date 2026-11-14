package qbt

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// Torrent mirrors one element of torrents/info. Fields added after
// qBittorrent 5.0 are pointers so that their absence is distinguishable.
type Torrent struct {
	Hash                     string  `json:"hash"`
	InfohashV1               string  `json:"infohash_v1"`
	InfohashV2               string  `json:"infohash_v2"`
	Name                     string  `json:"name"`
	MagnetURI                string  `json:"magnet_uri"`
	Size                     int64   `json:"size"`
	Progress                 float64 `json:"progress"`
	DLSpeed                  int64   `json:"dlspeed"`
	UPSpeed                  int64   `json:"upspeed"`
	Priority                 int     `json:"priority"`
	NumSeeds                 int     `json:"num_seeds"`
	NumComplete              int     `json:"num_complete"`
	NumLeechs                int     `json:"num_leechs"`
	NumIncomplete            int     `json:"num_incomplete"`
	Ratio                    float64 `json:"ratio"`
	Popularity               float64 `json:"popularity"`
	ETA                      int64   `json:"eta"`
	State                    string  `json:"state"`
	SeqDL                    bool    `json:"seq_dl"`
	FLPiecePrio              bool    `json:"f_l_piece_prio"`
	Category                 string  `json:"category"`
	Tags                     string  `json:"tags"`
	SuperSeeding             bool    `json:"super_seeding"`
	ForceStart               bool    `json:"force_start"`
	SavePath                 string  `json:"save_path"`
	DownloadPath             string  `json:"download_path"`
	ContentPath              string  `json:"content_path"`
	RootPath                 string  `json:"root_path"`
	AddedOn                  int64   `json:"added_on"`
	CompletionOn             int64   `json:"completion_on"`
	Tracker                  string  `json:"tracker"`
	TrackersCount            int     `json:"trackers_count"`
	DLLimit                  int64   `json:"dl_limit"`
	UPLimit                  int64   `json:"up_limit"`
	Downloaded               int64   `json:"downloaded"`
	Uploaded                 int64   `json:"uploaded"`
	DownloadedSession        int64   `json:"downloaded_session"`
	UploadedSession          int64   `json:"uploaded_session"`
	AmountLeft               int64   `json:"amount_left"`
	Completed                int64   `json:"completed"`
	MaxRatio                 float64 `json:"max_ratio"`
	MaxSeedingTime           int64   `json:"max_seeding_time"`
	MaxInactiveSeedingTime   int64   `json:"max_inactive_seeding_time"`
	RatioLimit               float64 `json:"ratio_limit"`
	SeedingTimeLimit         int64   `json:"seeding_time_limit"`
	InactiveSeedingTimeLimit int64   `json:"inactive_seeding_time_limit"`
	ShareLimitsMode          *string `json:"share_limits_mode"`
	ShareLimitAction         *string `json:"share_limit_action"`
	SeenComplete             int64   `json:"seen_complete"`
	LastActivity             int64   `json:"last_activity"`
	TotalSize                int64   `json:"total_size"`
	AutoTMM                  bool    `json:"auto_tmm"`
	TimeActive               int64   `json:"time_active"`
	SeedingTime              int64   `json:"seeding_time"`
	Availability             float64 `json:"availability"`
	Reannounce               int64   `json:"reannounce"`
	Comment                  string  `json:"comment"`
	Private                  *bool   `json:"private"`
	HasMetadata              *bool   `json:"has_metadata"`
	ConnectionsCount         *int    `json:"connections_count"`
	ConnectionsLimit         *int    `json:"connections_limit"`
	TotalWasted              *int64  `json:"total_wasted"`
	PiecesNum                *int    `json:"pieces_num"`
	PieceSize                *int64  `json:"piece_size"`
	PiecesHave               *int    `json:"pieces_have"`
	CreatedBy                *string `json:"created_by"`
	CreationDate             *int64  `json:"creation_date"`
}

// Properties mirrors torrents/properties. Only the fields that torrents/info
// does not already provide on every supported version are declared.
type Properties struct {
	DLSpeedAvg       int64  `json:"dl_speed_avg"`
	UPSpeedAvg       int64  `json:"up_speed_avg"`
	Seeds            int    `json:"seeds"`
	SeedsTotal       int    `json:"seeds_total"`
	Peers            int    `json:"peers"`
	PeersTotal       int    `json:"peers_total"`
	NbConnections    int    `json:"nb_connections"`
	NbConnectionsLim int    `json:"nb_connections_limit"`
	TotalWasted      int64  `json:"total_wasted"`
	PiecesNum        int    `json:"pieces_num"`
	PieceSize        int64  `json:"piece_size"`
	PiecesHave       int    `json:"pieces_have"`
	CreatedBy        string `json:"created_by"`
	CreationDate     int64  `json:"creation_date"`
	TimeElapsed      int64  `json:"time_elapsed"`
}

// Tracker mirrors one element of torrents/trackers.
type Tracker struct {
	URL           string `json:"url"`
	Status        int    `json:"status"`
	Tier          int    `json:"tier"`
	Msg           string `json:"msg"`
	NumPeers      int    `json:"num_peers"`
	NumSeeds      int    `json:"num_seeds"`
	NumLeeches    int    `json:"num_leeches"`
	NumDownloaded int    `json:"num_downloaded"`
	NextAnnounce  *int64 `json:"next_announce"`
	MinAnnounce   *int64 `json:"min_announce"`
}

// TorrentFile mirrors one element of torrents/files.
type TorrentFile struct {
	Index        int     `json:"index"`
	Name         string  `json:"name"`
	Size         int64   `json:"size"`
	Progress     float64 `json:"progress"`
	Priority     int     `json:"priority"`
	IsSeed       *bool   `json:"is_seed"`
	PieceRange   []int   `json:"piece_range"`
	Availability float64 `json:"availability"`
}

// WebSeed mirrors one element of torrents/webseeds.
type WebSeed struct {
	URL string `json:"url"`
}

// ListOptions are the parameters of torrents/info.
type ListOptions struct {
	Filter   string
	Category *string // nil: any; "": uncategorized
	Tag      *string // nil: any; "": untagged
	Sort     string
	Reverse  bool
	Limit    int
	Offset   int
	Hashes   []string
	Private  *bool
}

// Torrents calls torrents/info.
func (c *Client) Torrents(ctx context.Context, o ListOptions) ([]Torrent, error) {
	q := url.Values{}
	if o.Filter != "" {
		q.Set("filter", o.Filter)
	}
	if o.Category != nil {
		q.Set("category", *o.Category)
	}
	if o.Tag != nil {
		q.Set("tag", *o.Tag)
	}
	if o.Sort != "" {
		q.Set("sort", o.Sort)
	}
	if o.Reverse {
		q.Set("reverse", "true")
	}
	if o.Limit > 0 {
		q.Set("limit", strconv.Itoa(o.Limit))
	}
	if o.Offset != 0 {
		q.Set("offset", strconv.Itoa(o.Offset))
	}
	if len(o.Hashes) > 0 {
		q.Set("hashes", strings.Join(o.Hashes, "|"))
	}
	if o.Private != nil {
		q.Set("private", strconv.FormatBool(*o.Private))
	}
	var out []Torrent
	if err := c.GetJSON(ctx, "torrents/info", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// TorrentCount calls torrents/count.
func (c *Client) TorrentCount(ctx context.Context) (int, error) {
	body, err := c.Get(ctx, "torrents/count", nil)
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(body)))
	if err != nil {
		return 0, decode("torrents/count", body, new(int))
	}
	return n, nil
}

// TorrentProperties calls torrents/properties.
func (c *Client) TorrentProperties(ctx context.Context, hash string) (*Properties, error) {
	var out Properties
	if err := c.GetJSON(ctx, "torrents/properties", url.Values{"hash": {hash}}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TorrentTrackers calls torrents/trackers.
func (c *Client) TorrentTrackers(ctx context.Context, hash string) ([]Tracker, error) {
	var out []Tracker
	if err := c.GetJSON(ctx, "torrents/trackers", url.Values{"hash": {hash}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// TorrentFiles calls torrents/files.
func (c *Client) TorrentFiles(ctx context.Context, hash string, indexes []int) ([]TorrentFile, error) {
	q := url.Values{"hash": {hash}}
	if len(indexes) > 0 {
		parts := make([]string, len(indexes))
		for i, n := range indexes {
			parts[i] = strconv.Itoa(n)
		}
		q.Set("indexes", strings.Join(parts, "|"))
	}
	var out []TorrentFile
	if err := c.GetJSON(ctx, "torrents/files", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// TorrentWebSeeds calls torrents/webseeds.
func (c *Client) TorrentWebSeeds(ctx context.Context, hash string) ([]WebSeed, error) {
	var out []WebSeed
	if err := c.GetJSON(ctx, "torrents/webseeds", url.Values{"hash": {hash}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Category mirrors one value of torrents/categories.
type Category struct {
	Name         string `json:"name"`
	SavePath     string `json:"savePath"`
	DownloadPath any    `json:"download_path"` // string, false, or absent
}

// Categories calls torrents/categories.
func (c *Client) Categories(ctx context.Context) (map[string]Category, error) {
	out := map[string]Category{}
	if err := c.GetJSON(ctx, "torrents/categories", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Tags calls torrents/tags.
func (c *Client) Tags(ctx context.Context) ([]string, error) {
	out := []string{}
	if err := c.GetJSON(ctx, "torrents/tags", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// HashesParam joins hashes the way the API expects.
func HashesParam(hashes []string) string { return strings.Join(hashes, "|") }

// TorrentsPost sends a POST to torrents/<action> for the given hashes with
// extra form fields. Most torrent mutations have exactly this shape.
func (c *Client) TorrentsPost(ctx context.Context, action string, hashes []string, extra url.Values) error {
	form := url.Values{"hashes": {HashesParam(hashes)}}
	for k, v := range extra {
		form[k] = v
	}
	_, err := c.Post(ctx, "torrents/"+action, form)
	return err
}

// AddResponse mirrors the JSON that torrents/add returns on qBittorrent 5.2
// and later. Older releases answer "Ok." or "Fails.".
type AddResponse struct {
	AddedTorrentIDs []string `json:"added_torrent_ids"`
	SuccessCount    int      `json:"success_count"`
	FailureCount    int      `json:"failure_count"`
	PendingCount    int      `json:"pending_count"`
	// Legacy is true when the server answered with the pre-5.2 text reply.
	Legacy bool `json:"-"`
}

// AddTorrent calls torrents/add with either a URL/magnet or file content.
func (c *Client) AddTorrent(ctx context.Context, link string, file *Upload, opts url.Values) (*AddResponse, error) {
	fields := url.Values{}
	for k, v := range opts {
		fields[k] = v
	}
	var files []Upload
	if file != nil {
		files = []Upload{*file}
	} else {
		fields.Set("urls", link)
	}
	body, err := c.PostMultipart(ctx, "torrents/add", fields, files)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(body))
	if text == "Fails." {
		return nil, c.classify("torrents/add", 409, nil)
	}
	out := &AddResponse{}
	if !strings.HasPrefix(text, "{") {
		out.Legacy = true
		return out, nil
	}
	if err := decode("torrents/add", body, out); err != nil {
		return nil, err
	}
	return out, nil
}
