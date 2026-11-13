package model

// VersionInfo is the output of `version`.
type VersionInfo struct {
	Tool            string `json:"tool"`
	Version         string `json:"version"`
	ContractVersion int    `json:"contract_version"`
	GoVersion       string `json:"go_version"`
	OS              string `json:"os"`
	Arch            string `json:"arch"`
	MinServer       string `json:"min_server_version" desc:"Oldest qBittorrent release supported."`
}

// Status is the output of `status`: one call that tells an agent whether the
// server is usable and what it is doing.
type Status struct {
	Reachable        bool    `json:"reachable" desc:"Always true in a success document; failures are reported as errors."`
	Authenticated    bool    `json:"authenticated" desc:"Always true in a success document."`
	Profile          *string `json:"profile" desc:"Config profile in use; null when the connection came from flags or environment only."`
	URL              string  `json:"url"`
	AuthMethod       string  `json:"auth_method" enum:"api_key,password,none"`
	AppVersion       string  `json:"app_version" desc:"qBittorrent version, for example 5.3.0."`
	WebAPIVersion    string  `json:"webapi_version"`
	ConnectionStatus string  `json:"connection_status" enum:"connected,firewalled,disconnected" desc:"firewalled means no incoming connections; downloads still work but more slowly."`
	DHTNodes         int     `json:"dht_nodes"`
	DLSpeed          int64   `json:"dl_speed" desc:"Bytes per second."`
	UPSpeed          int64   `json:"up_speed" desc:"Bytes per second."`
	DLLimit          *int64  `json:"dl_limit" desc:"Global download limit currently in force, bytes per second; null means unlimited."`
	UPLimit          *int64  `json:"up_limit" desc:"Global upload limit currently in force, bytes per second; null means unlimited."`
	AltSpeedEnabled  bool    `json:"alt_speed_enabled"`
	SessionPaused    *bool   `json:"session_paused" desc:"null on servers older than 5.3."`
	QueueingEnabled  bool    `json:"queueing_enabled"`
	FreeSpace        int64   `json:"free_space" desc:"Bytes free on the default save path's disk."`
	TorrentCount     int     `json:"torrent_count"`
}

// ProfileInfo is one profile in `config show`, with secrets redacted.
type ProfileInfo struct {
	Name           string  `json:"name"`
	URL            string  `json:"url"`
	AuthMethod     string  `json:"auth_method" enum:"api_key,password,none"`
	Username       *string `json:"username"`
	APIKey         *string `json:"api_key" desc:"Always \"<redacted>\" when set; null when not set."`
	APIKeyFile     *string `json:"api_key_file"`
	Password       *string `json:"password" desc:"Always \"<redacted>\" when set; null when not set."`
	PasswordFile   *string `json:"password_file"`
	Insecure       bool    `json:"insecure"`
	TimeoutSeconds *int    `json:"timeout_seconds" desc:"null means the default of 30."`
	Default        bool    `json:"default"`
}

// EffectiveConfig is the connection that the current flags, environment, and
// config file resolve to.
type EffectiveConfig struct {
	Profile        *string           `json:"profile"`
	URL            string            `json:"url"`
	AuthMethod     string            `json:"auth_method" enum:"api_key,password,none"`
	Username       *string           `json:"username"`
	Insecure       bool              `json:"insecure"`
	TimeoutSeconds int               `json:"timeout_seconds"`
	Sources        map[string]string `json:"sources" desc:"Where each setting came from: flag, env, profile, or default."`
}

// ConfigInfo is the output of `config show` and `config path`.
type ConfigInfo struct {
	ConfigPath     string           `json:"config_path"`
	ConfigExists   bool             `json:"config_exists"`
	DefaultProfile *string          `json:"default_profile"`
	Profiles       []ProfileInfo    `json:"profiles"`
	Effective      *EffectiveConfig `json:"effective" desc:"null when the configuration is incomplete; problem then says why."`
	Problem        *string          `json:"problem" desc:"Why no connection can be made with the current configuration; null when it is complete."`
	ProblemHint    *string          `json:"problem_hint"`
}

// ConfigPath is the output of `config path`.
type ConfigPath struct {
	ConfigPath   string `json:"config_path"`
	ConfigExists bool   `json:"config_exists"`
}
