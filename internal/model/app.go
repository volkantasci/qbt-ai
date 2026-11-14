package model

import "time"

// TransferInfo is the output of `transfer info`.
type TransferInfo struct {
	ConnectionStatus  string  `json:"connection_status" enum:"connected,firewalled,disconnected"`
	DHTNodes          int     `json:"dht_nodes"`
	DLSpeed           int64   `json:"dl_speed" desc:"Bytes per second."`
	UPSpeed           int64   `json:"up_speed" desc:"Bytes per second."`
	SessionDownloaded int64   `json:"session_downloaded" desc:"Bytes downloaded since qBittorrent started."`
	SessionUploaded   int64   `json:"session_uploaded" desc:"Bytes uploaded since qBittorrent started."`
	DLLimit           *int64  `json:"dl_limit" desc:"Download limit in force right now (the alternative one when alt_speed_enabled); null means unlimited."`
	UPLimit           *int64  `json:"up_limit" desc:"Upload limit in force right now; null means unlimited."`
	AltSpeedEnabled   bool    `json:"alt_speed_enabled"`
	ExternalAddressV4 *string `json:"external_address_v4" desc:"Last detected public IPv4 address; null when unknown."`
	ExternalAddressV6 *string `json:"external_address_v6"`
}

// SpeedLimits is the output of `transfer limits get`.
type SpeedLimits struct {
	DLLimit         *int64 `json:"dl_limit" desc:"Regular global download limit, bytes per second; null means unlimited."`
	UPLimit         *int64 `json:"up_limit" desc:"Regular global upload limit, bytes per second; null means unlimited."`
	AltDLLimit      *int64 `json:"alt_dl_limit" desc:"Alternative download limit, used while alt_speed_enabled; null means unlimited."`
	AltUPLimit      *int64 `json:"alt_up_limit" desc:"Alternative upload limit; null means unlimited."`
	AltSpeedEnabled bool   `json:"alt_speed_enabled" desc:"Whether the alternative limits are the ones in force."`
}

// AltSpeed is the output of `transfer alt-speed get`.
type AltSpeed struct {
	AltSpeedEnabled bool `json:"alt_speed_enabled"`
}

// BuildInfo describes the libraries qBittorrent was built with.
type BuildInfo struct {
	Qt         string  `json:"qt"`
	Libtorrent string  `json:"libtorrent"`
	Boost      string  `json:"boost"`
	OpenSSL    string  `json:"openssl"`
	Zlib       string  `json:"zlib"`
	Bitness    int     `json:"bitness"`
	Platform   *string `json:"platform" desc:"null on servers that do not report it."`
}

// AppInfo is the output of `app info`.
type AppInfo struct {
	AppVersion      string     `json:"app_version"`
	WebAPIVersion   string     `json:"webapi_version"`
	Build           BuildInfo  `json:"build"`
	LaunchedAt      *time.Time `json:"launched_at" desc:"When qBittorrent started; null on servers older than 5.2."`
	DefaultSavePath string     `json:"default_save_path"`
}

// Preferences is the output of `app prefs get`.
type Preferences struct {
	Count       int            `json:"count"`
	Preferences map[string]any `json:"preferences" desc:"qBittorrent's own preference names and values, unmodified except for redaction."`
	Redacted    []string       `json:"redacted" desc:"Keys whose values were replaced with \"<redacted>\" because they are secrets."`
}

// Cookie is one cookie qBittorrent sends when it downloads .torrent files
// and RSS feeds.
type Cookie struct {
	Name      string     `json:"name"`
	Domain    string     `json:"domain"`
	Path      string     `json:"path"`
	Value     string     `json:"value" desc:"\"<redacted>\" unless --show-secrets is given."`
	ExpiresAt *time.Time `json:"expires_at" desc:"null for a cookie without expiry."`
}

// CookieList is the output of `app cookies list`.
type CookieList struct {
	Count   int      `json:"count"`
	Cookies []Cookie `json:"cookies"`
}

// NetInterface is one network interface of the server.
type NetInterface struct {
	Name string `json:"name" desc:"Human-readable name."`
	ID   string `json:"id" desc:"System name, the value to use for the current_network_interface preference."`
}

// InterfaceList is the output of `app interfaces`.
type InterfaceList struct {
	Count      int            `json:"count"`
	Interfaces []NetInterface `json:"interfaces"`
	Addresses  *[]string      `json:"addresses" desc:"With --addresses: the IP addresses of that interface. null otherwise."`
}

// DirEntry is one entry of a server directory.
type DirEntry struct {
	Path string `json:"path" desc:"Absolute path on the server."`
	Name string `json:"name"`
	Type string `json:"type" enum:"dir,file"`
}

// DirListing is the output of `app ls`.
type DirListing struct {
	Path    string     `json:"path"`
	Count   int        `json:"count"`
	Entries []DirEntry `json:"entries"`
}

// FreeSpace is the output of `app free-space`.
type FreeSpace struct {
	Path      string `json:"path"`
	FreeSpace int64  `json:"free_space" desc:"Bytes free on the disk that holds the path."`
}

// ClientData is the output of `app clientdata get`.
type ClientData struct {
	Count int            `json:"count"`
	Data  map[string]any `json:"data"`
}
