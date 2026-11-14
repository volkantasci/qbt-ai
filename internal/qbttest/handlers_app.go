package qbttest

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// endpointSince records the qBittorrent release that introduced each
// endpoint that is newer than 5.0. The fake answers "Endpoint does not
// exist" for them when AppVersion is older, exactly like a real old server,
// so tests catch a command that calls an endpoint its server lacks.
var endpointSince = map[string][2]int{
	"app/cookies": {5, 1}, "app/setCookies": {5, 1}, "torrents/addWebSeeds": {5, 1},
	"torrents/editWebSeed": {5, 1}, "torrents/removeWebSeeds": {5, 1}, "torrents/setTags": {5, 1},

	"app/deleteAPIKey": {5, 2}, "app/processInfo": {5, 2}, "app/rotateAPIKey": {5, 2},
	"clientdata/load": {5, 2}, "clientdata/store": {5, 2}, "rss/setFeedRefreshInterval": {5, 2},
	"torrents/fetchMetadata": {5, 2}, "torrents/parseMetadata": {5, 2}, "torrents/pieceAvailability": {5, 2},
	"torrents/saveMetadata": {5, 2}, "torrents/setComment": {5, 2},

	"app/getFreeSpaceAtPath": {5, 3}, "rss/cloneRule": {5, 3}, "rss/exportRules": {5, 3},
	"rss/importRules": {5, 3}, "torrents/downloadFile": {5, 3}, "transfer/getSpeedLimits": {5, 3},
	"transfer/pauseSession": {5, 3}, "transfer/resumeSession": {5, 3}, "transfer/setSpeedLimits": {5, 3},
}

func (s *Server) hasEndpoint(endpoint string) bool {
	if since, ok := endpointSince[endpoint]; ok {
		return s.versionAtLeast(since[0], since[1])
	}
	return true
}

func registerAppHandlers(s *Server) {
	h := s.handlers
	h["app/buildInfo"] = func(s *Server, c *Call) (int, any) {
		return 200, map[string]any{"bitness": 64, "boost": "1.92.0", "libtorrent": "2.1.2.0", "openssl": "3.5.9", "platform": "linux", "qt": "6.11.1", "zlib": "1.3.2"}
	}
	h["app/processInfo"] = func(s *Server, c *Call) (int, any) { return 200, map[string]any{"launch_time": 1794613097} }
	h["app/defaultSavePath"] = func(s *Server, c *Call) (int, any) { return 200, s.Prefs["save_path"] }
	h["app/shutdown"] = func(s *Server, c *Call) (int, any) {
		s.State["shutdown"] = true
		return 200, ""
	}
	h["app/sendTestEmail"] = func(s *Server, c *Call) (int, any) { return 200, "" }
	h["app/preferences"] = func(s *Server, c *Call) (int, any) { return 200, s.Prefs }
	h["app/setPreferences"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("json") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		var given map[string]any
		if err := json.Unmarshal([]byte(c.Params.Get("json")), &given); err != nil {
			return http.StatusBadRequest, "json is not valid"
		}
		for k, v := range given {
			// Like the real server: unknown keys are ignored without error.
			if _, known := s.Prefs[k]; known || k == "web_ui_password" {
				s.Prefs[k] = v
			}
		}
		return 200, ""
	}
	h["app/cookies"] = func(s *Server, c *Call) (int, any) {
		cookies, _ := s.State["cookies"].([]any)
		if cookies == nil {
			cookies = []any{}
		}
		return 200, cookies
	}
	h["app/setCookies"] = func(s *Server, c *Call) (int, any) {
		var cookies []any
		if err := json.Unmarshal([]byte(c.Params.Get("cookies")), &cookies); err != nil {
			return http.StatusBadRequest, "cookies must be array"
		}
		s.State["cookies"] = cookies
		return 200, ""
	}
	h["app/rotateAPIKey"] = func(s *Server, c *Call) (int, any) {
		n, _ := s.State["rotations"].(int)
		s.State["rotations"] = n + 1
		s.APIKey = "qbt_rotated" + strconv.Itoa(n+1)
		s.Prefs["web_ui_api_key"] = s.APIKey
		return 200, map[string]any{"apiKey": s.APIKey}
	}
	h["app/deleteAPIKey"] = func(s *Server, c *Call) (int, any) {
		s.State["api_key_deleted"] = true
		s.Prefs["web_ui_api_key"] = ""
		return 200, ""
	}
	h["app/networkInterfaceList"] = func(s *Server, c *Call) (int, any) {
		return 200, []map[string]any{{"name": "lo", "value": "lo"}, {"name": "Ethernet", "value": "eth0"}}
	}
	h["app/networkInterfaceAddressList"] = func(s *Server, c *Call) (int, any) {
		if c.Params.Get("iface") == "lo" {
			return 200, []string{"127.0.0.1", "::1"}
		}
		return 200, []string{"192.0.2.10"}
	}
	h["app/getDirectoryContent"] = func(s *Server, c *Call) (int, any) {
		dir := c.Params.Get("dirPath")
		switch {
		case dir == "" || !strings.HasPrefix(dir, "/"):
			return http.StatusBadRequest, "Invalid directory path"
		case !strings.HasPrefix(dir, "/downloads"):
			return http.StatusNotFound, "Directory does not exist"
		}
		dir = strings.TrimRight(dir, "/")
		switch c.Params.Get("mode") {
		case "dirs":
			return 200, []string{dir + "/movies", dir + "/linux"}
		case "files":
			return 200, []string{dir + "/readme.txt"}
		case "all", "":
			return 200, []string{dir + "/movies", dir + "/linux", dir + "/readme.txt"}
		}
		return http.StatusBadRequest, "Invalid mode, allowed values: all, dirs, files"
	}
	h["app/getFreeSpaceAtPath"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("path") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		return 200, "12065460224"
	}
	h["clientdata/load"] = func(s *Server, c *Call) (int, any) {
		data, _ := s.State["clientdata"].(map[string]any)
		if data == nil {
			data = map[string]any{}
		}
		if raw := c.Params.Get("keys"); raw != "" {
			var keys []string
			if err := json.Unmarshal([]byte(raw), &keys); err != nil {
				return http.StatusBadRequest, "`keys` must be an array"
			}
			out := map[string]any{}
			for _, k := range keys {
				if v, ok := data[k]; ok {
					out[k] = v
				}
			}
			return 200, out
		}
		return 200, data
	}
	h["clientdata/store"] = func(s *Server, c *Call) (int, any) {
		var given map[string]any
		if err := json.Unmarshal([]byte(c.Params.Get("data")), &given); err != nil {
			return http.StatusBadRequest, "`data` must be an object"
		}
		data, _ := s.State["clientdata"].(map[string]any)
		if data == nil {
			data = map[string]any{}
		}
		for k, v := range given {
			if v == nil {
				delete(data, k)
			} else {
				data[k] = v
			}
		}
		s.State["clientdata"] = data
		return 200, ""
	}

	alt := func(s *Server) bool { on, _ := s.State["alt_speed"].(bool); return on }
	inForce := func(s *Server, regular, alternative string) float64 {
		if alt(s) {
			return num(s.Prefs[alternative])
		}
		return num(s.Prefs[regular])
	}
	h["transfer/info"] = func(s *Server, c *Call) (int, any) {
		return 200, map[string]any{
			"connection_status": "connected", "dht_nodes": 0, "dl_info_data": 1000, "dl_info_speed": 50000,
			"dl_rate_limit": inForce(s, "dl_limit", "alt_dl_limit"), "up_info_data": 2000, "up_info_speed": 100,
			"up_rate_limit": inForce(s, "up_limit", "alt_up_limit"), "last_external_address_v4": "192.0.2.1", "last_external_address_v6": "",
		}
	}
	h["transfer/speedLimitsMode"] = func(s *Server, c *Call) (int, any) {
		if alt(s) {
			return 200, "1"
		}
		return 200, "0"
	}
	h["transfer/setSpeedLimitsMode"] = func(s *Server, c *Call) (int, any) {
		mode, err := strconv.Atoi(c.Params.Get("mode"))
		if err != nil {
			return http.StatusBadRequest, "'mode': invalid argument"
		}
		s.State["alt_speed"] = mode != 0
		return 200, ""
	}
	h["transfer/toggleSpeedLimitsMode"] = func(s *Server, c *Call) (int, any) {
		s.State["alt_speed"] = !alt(s)
		return 200, ""
	}
	h["transfer/getSpeedLimits"] = func(s *Server, c *Call) (int, any) {
		return 200, map[string]any{"dl_limit": s.Prefs["dl_limit"], "up_limit": s.Prefs["up_limit"], "alt_dl_limit": s.Prefs["alt_dl_limit"], "alt_up_limit": s.Prefs["alt_up_limit"]}
	}
	h["transfer/setSpeedLimits"] = func(s *Server, c *Call) (int, any) {
		for _, k := range []string{"dl_limit", "up_limit", "alt_dl_limit", "alt_up_limit"} {
			if !c.Params.Has(k) {
				return http.StatusBadRequest, "Missing required parameters"
			}
		}
		for _, k := range []string{"dl_limit", "up_limit", "alt_dl_limit", "alt_up_limit"} {
			s.Prefs[k] = asInt(c.Params.Get(k))
		}
		return 200, ""
	}
	h["transfer/downloadLimit"] = func(s *Server, c *Call) (int, any) { return 200, strconv.Itoa(int(num(s.Prefs["dl_limit"]))) }
	h["transfer/uploadLimit"] = func(s *Server, c *Call) (int, any) { return 200, strconv.Itoa(int(num(s.Prefs["up_limit"]))) }
	h["transfer/setDownloadLimit"] = func(s *Server, c *Call) (int, any) {
		s.Prefs["dl_limit"] = asInt(c.Params.Get("limit"))
		return 200, ""
	}
	h["transfer/setUploadLimit"] = func(s *Server, c *Call) (int, any) {
		s.Prefs["up_limit"] = asInt(c.Params.Get("limit"))
		return 200, ""
	}
	h["transfer/pauseSession"] = func(s *Server, c *Call) (int, any) {
		s.State["session_paused"] = true
		return 200, ""
	}
	h["transfer/resumeSession"] = func(s *Server, c *Call) (int, any) {
		s.State["session_paused"] = false
		return 200, ""
	}
	h["transfer/banPeers"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("peers") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		banned, _ := s.Prefs["banned_IPs"].(string)
		for _, p := range strings.Split(c.Params.Get("peers"), "|") {
			ip := p[:strings.LastIndex(p, ":")]
			banned = strings.TrimSpace(banned + "\n" + ip)
		}
		s.Prefs["banned_IPs"] = banned
		return 200, ""
	}
}
