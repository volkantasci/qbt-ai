package qbt

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

// WebAPIVersion calls app/webapiVersion.
func (c *Client) WebAPIVersion(ctx context.Context) (string, error) {
	body, err := c.Get(ctx, "app/webapiVersion", nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body)), nil
}

// ServerState mirrors the server_state object of sync/maindata.
type ServerState struct {
	AlltimeDL           int64  `json:"alltime_dl"`
	AlltimeUL           int64  `json:"alltime_ul"`
	ConnectionStatus    string `json:"connection_status"`
	DHTNodes            int    `json:"dht_nodes"`
	DLInfoData          int64  `json:"dl_info_data"`
	DLInfoSpeed         int64  `json:"dl_info_speed"`
	DLRateLimit         int64  `json:"dl_rate_limit"`
	UPInfoData          int64  `json:"up_info_data"`
	UPInfoSpeed         int64  `json:"up_info_speed"`
	UPRateLimit         int64  `json:"up_rate_limit"`
	FreeSpaceOnDisk     int64  `json:"free_space_on_disk"`
	GlobalRatio         string `json:"global_ratio"`
	Queueing            bool   `json:"queueing"`
	UseAltSpeedLimits   bool   `json:"use_alt_speed_limits"`
	SessionPaused       *bool  `json:"session_state"`
	TotalPeerConns      int    `json:"total_peer_connections"`
	TotalWastedSession  int64  `json:"total_wasted_session"`
	LastExternalAddrV4  string `json:"last_external_address_v4"`
	LastExternalAddrV6  string `json:"last_external_address_v6"`
	RefreshIntervalMsec int    `json:"refresh_interval"`
}

// MainData mirrors sync/maindata. Torrents hold partial objects on
// incremental updates, so they stay raw.
type MainData struct {
	RID               int64                      `json:"rid"`
	FullUpdate        bool                       `json:"full_update"`
	Torrents          map[string]json.RawMessage `json:"torrents"`
	TorrentsRemoved   []string                   `json:"torrents_removed"`
	Categories        map[string]json.RawMessage `json:"categories"`
	CategoriesRemoved []string                   `json:"categories_removed"`
	Tags              []string                   `json:"tags"`
	TagsRemoved       []string                   `json:"tags_removed"`
	Trackers          map[string][]string        `json:"trackers"`
	TrackersRemoved   []string                   `json:"trackers_removed"`
	ServerState       json.RawMessage            `json:"server_state"`
}

// SyncMainData calls sync/maindata.
func (c *Client) SyncMainData(ctx context.Context, rid int64) (*MainData, error) {
	var out MainData
	if err := c.GetJSON(ctx, "sync/maindata", url.Values{"rid": {strconv.FormatInt(rid, 10)}}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
