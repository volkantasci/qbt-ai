// Package qbttest is an in-memory fake of the qBittorrent WebUI API for
// tests. It keeps enough state (torrents, categories, tags, preferences) for
// commands to observe the effect of their own requests, records every call
// so tests can assert exactly what was sent, and answers like a real server
// where behaviour matters: authentication, HTTP statuses, and error bodies
// were copied from qBittorrent 5.3.0.
package qbttest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Call is one recorded API request.
type Call struct {
	Method   string
	Endpoint string
	// Params holds the query parameters of a GET or the form fields of a POST.
	Params url.Values
	// Files holds uploaded file parts by field name.
	Files map[string][][]byte
	// Session identifies the login session the request belongs to: the API
	// key's (which persists), a cookie session, or a one-off for a request
	// without credentials.
	Session string
}

// Handler answers one endpoint. The returned body is sent as text when it is
// a string or []byte and as JSON otherwise.
type Handler func(s *Server, c *Call) (status int, body any)

// Server is the fake. Fields may be changed before or between requests;
// handlers hold the lock while they run.
type Server struct {
	*httptest.Server

	mu sync.Mutex

	AppVersion    string
	WebAPIVersion string
	// APIKey, Username, and Password configure authentication. When all are
	// empty the server accepts every request, like a qBittorrent instance
	// with authentication bypassed for the client's subnet.
	APIKey   string
	Username string
	Password string
	// Banned makes every login answer 403, as after too many failures.
	Banned bool

	Torrents   []map[string]any
	Categories map[string]map[string]any
	Tags       []string
	Prefs      map[string]any
	// State is free-form storage for handlers of the less common scopes.
	State map[string]any

	calls    []Call
	handlers map[string]Handler
	// Missing lists endpoints that answer like a server too old to have them.
	Missing  map[string]bool
	sessions map[string]bool
	logins   int
	anon     int
}

// New starts a fake server that mimics qBittorrent 5.3.0 with one API key.
func New() *Server {
	s := &Server{
		AppVersion:    "v5.3.0",
		WebAPIVersion: "2.16.2",
		APIKey:        "qbt_testkey",
		Categories:    map[string]map[string]any{},
		Tags:          []string{},
		Prefs:         defaultPrefs(),
		State:         map[string]any{},
		handlers:      map[string]Handler{},
		Missing:       map[string]bool{},
		sessions:      map[string]bool{},
	}
	registerDefaults(s)
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Handle installs or replaces the handler of an endpoint such as
// "torrents/info".
func (s *Server) Handle(endpoint string, h Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[endpoint] = h
}

// Calls returns the recorded calls to an endpoint, or all calls when the
// endpoint is empty.
func (s *Server) Calls(endpoint string) []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Call
	for _, c := range s.calls {
		if endpoint == "" || c.Endpoint == endpoint {
			out = append(out, c)
		}
	}
	return out
}

// Mutations returns the recorded POST calls other than auth/*.
func (s *Server) Mutations() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Call
	for _, c := range s.calls {
		if c.Method == http.MethodPost && !strings.HasPrefix(c.Endpoint, "auth/") {
			out = append(out, c)
		}
	}
	return out
}

// ResetCalls forgets the recorded calls.
func (s *Server) ResetCalls() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = nil
}

// Lock gives a test exclusive access to the state.
func (s *Server) Lock()   { s.mu.Lock() }
func (s *Server) Unlock() { s.mu.Unlock() }

// postOnly lists the endpoints that reject GET with 405, as the real server
// does for every state-changing action.
func isPostOnly(endpoint string) bool {
	scope, action, _ := strings.Cut(endpoint, "/")
	switch scope {
	case "auth":
		return true
	case "app":
		return strings.HasPrefix(action, "set") || action == "shutdown" || action == "rotateAPIKey" || action == "deleteAPIKey" || action == "sendTestEmail"
	case "transfer":
		return strings.HasPrefix(action, "set") || action == "banPeers" || action == "pauseSession" || action == "resumeSession" || action == "toggleSpeedLimitsMode"
	case "torrents":
		reads := map[string]bool{
			"count": true, "info": true, "properties": true, "trackers": true, "webseeds": true,
			"files": true, "pieceHashes": true, "pieceStates": true, "pieceAvailability": true,
			"categories": true, "tags": true, "uploadLimit": true, "downloadLimit": true,
			"export": true, "SSLParameters": true, "saveMetadata": true, "downloadFile": true,
		}
		return !reads[action]
	case "rss":
		reads := map[string]bool{"items": true, "rules": true, "matchingArticles": true, "exportRules": true}
		return !reads[action]
	case "search":
		reads := map[string]bool{"status": true, "results": true, "plugins": true}
		return !reads[action]
	case "torrentcreator":
		return action == "addTask" || action == "deleteTask"
	case "clientdata":
		return action == "store"
	}
	return false
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	const prefix = "/api/v2/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	}
	endpoint := strings.TrimPrefix(r.URL.Path, prefix)
	call := Call{Method: r.Method, Endpoint: endpoint, Params: url.Values{}, Files: map[string][][]byte{}}
	switch {
	case r.Method == http.MethodGet:
		call.Params = r.URL.Query()
	case strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data"):
		if err := r.ParseMultipartForm(32 << 20); err == nil {
			for k, v := range r.MultipartForm.Value {
				call.Params[k] = v
			}
			for k, fhs := range r.MultipartForm.File {
				for _, fh := range fhs {
					f, err := fh.Open()
					if err != nil {
						continue
					}
					data, _ := io.ReadAll(f)
					_ = f.Close()
					call.Files[k] = append(call.Files[k], data)
				}
			}
		}
	default:
		_ = r.ParseForm()
		call.Params = r.PostForm
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)

	bearer := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		bearer = strings.TrimPrefix(h, "Bearer ")
	}

	if endpoint == "auth/login" {
		if bearer != "" {
			text(w, http.StatusForbidden, "Forbidden")
			return
		}
		if r.Method != http.MethodPost {
			text(w, http.StatusMethodNotAllowed, "Method Not Allowed")
			return
		}
		switch {
		case s.Banned:
			text(w, http.StatusForbidden, "Your IP address has been banned after too many failed authentication attempts.")
		case s.Username != "" && call.Params.Get("username") == s.Username && call.Params.Get("password") == s.Password:
			s.logins++
			sid := "sid-" + strconv.Itoa(s.logins)
			s.sessions[sid] = true
			http.SetCookie(w, &http.Cookie{Name: "QBT_SID_8080", Value: sid, Path: "/", HttpOnly: true})
			w.WriteHeader(http.StatusNoContent)
		default:
			text(w, http.StatusUnauthorized, "Unauthorized")
		}
		return
	}

	authed := s.APIKey == "" && s.Username == ""
	if bearer != "" && s.APIKey != "" && bearer == s.APIKey {
		authed = true
	}
	var sid string
	for _, ck := range r.Cookies() {
		if strings.HasPrefix(ck.Name, "QBT_SID") && s.sessions[ck.Value] {
			authed = true
			sid = ck.Value
		}
	}
	if !authed {
		text(w, http.StatusForbidden, "Forbidden")
		return
	}
	switch {
	case bearer != "":
		call.Session = "apikey"
	case sid != "":
		call.Session = sid
	default:
		s.anon++
		call.Session = "anon-" + strconv.Itoa(s.anon)
	}
	if endpoint == "auth/logout" {
		delete(s.sessions, sid)
		// Everything the server kept for the session goes with it.
		for k := range s.State {
			if strings.HasSuffix(k, "@"+sid) {
				delete(s.State, k)
			}
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	h, ok := s.handlers[endpoint]
	if !ok || s.Missing[endpoint] || !s.hasEndpoint(endpoint) {
		text(w, http.StatusNotFound, "Endpoint does not exist")
		return
	}
	if isPostOnly(endpoint) && r.Method != http.MethodPost {
		text(w, http.StatusMethodNotAllowed, "Method Not Allowed")
		return
	}
	status, body := h(s, &call)
	switch b := body.(type) {
	case nil:
		w.WriteHeader(status)
	case string:
		text(w, status, b)
	case []byte:
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(status)
		_, _ = w.Write(b)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(b)
	}
}

func text(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// Sessions reports how many password sessions are open.
func (s *Server) Sessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sessions)
}

// Torrent returns the stored torrent with the given hash, or nil.
func (s *Server) Torrent(hash string) map[string]any {
	for _, t := range s.Torrents {
		if t["hash"] == hash {
			return t
		}
	}
	return nil
}

// AddTorrent stores a torrent built with NewTorrent.
func (s *Server) AddTorrent(t map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Torrents = append(s.Torrents, t)
	if cat, _ := t["category"].(string); cat != "" {
		if _, ok := s.Categories[cat]; !ok {
			s.Categories[cat] = newCategory(cat, "")
		}
	}
	for _, tag := range splitTags(t["tags"]) {
		if !containsStr(s.Tags, tag) {
			s.Tags = append(s.Tags, tag)
		}
	}
}

func splitTags(v any) []string {
	s, _ := v.(string)
	var out []string
	for _, t := range strings.Split(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func joinTags(tags []string) string {
	sort.Strings(tags)
	return strings.Join(tags, ", ")
}

func containsStr(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

func newCategory(name, savePath string) map[string]any {
	return map[string]any{
		"name": name, "savePath": savePath, "download_path": nil,
		"ratio_limit": -2, "seeding_time_limit": -2, "inactive_seeding_time_limit": -2,
		"share_limit_action": "Default", "share_limits_mode": "Default",
	}
}

// NewTorrent returns a torrent object with every field a 5.3.0 server sends,
// in the state of a finished, idle upload. Overrides replace fields.
func NewTorrent(hash, name string, overrides map[string]any) map[string]any {
	t := map[string]any{
		"added_on": 1794613585, "amount_left": 0, "auto_tmm": false, "availability": -1,
		"category": "", "comment": "", "completed": 200000, "completion_on": 1794613590,
		"connections_count": 0, "connections_limit": 100, "content_path": "/downloads/" + name,
		"created_by": "qbt-ai test builder", "creation_date": -1, "dl_limit": 0, "dlspeed": 0,
		"download_path": "", "downloaded": 200000, "downloaded_session": 0, "eta": 8640000,
		"f_l_piece_prio": false, "force_start": false, "has_metadata": true, "hash": hash,
		"inactive_seeding_time_limit": -2, "infohash_v1": hash, "infohash_v2": "",
		"last_activity": 1794613590, "magnet_uri": "magnet:?xt=urn:btih:" + hash + "&dn=" + url.QueryEscape(name),
		"max_inactive_seeding_time": -1, "max_ratio": -1, "max_seeding_time": -1, "name": name,
		"num_complete": 0, "num_incomplete": 1, "num_leechs": 0, "num_seeds": 0, "piece_size": 16384,
		"pieces_have": 13, "pieces_num": 13, "popularity": 0, "priority": 0, "private": false,
		"progress": 1.0, "ratio": 0.5, "ratio_limit": -2, "reannounce": 0,
		"root_path": "/downloads/" + name, "save_path": "/downloads", "seeding_time": 34,
		"seeding_time_limit": -2, "seen_complete": -1, "seq_dl": false,
		"share_limit_action": "Default", "share_limits_mode": "Default", "size": 200000,
		"state": "stalledUP", "super_seeding": false, "tags": "", "time_active": 34,
		"total_size": 200000, "total_wasted": 0, "tracker": "", "trackers_count": 0,
		"up_limit": 0, "uploaded": 100000, "uploaded_session": 0, "upspeed": 0,
	}
	for k, v := range overrides {
		t[k] = v
	}
	return t
}

// Downloading returns overrides for a torrent that is half downloaded.
func Downloading() map[string]any {
	return map[string]any{
		"state": "downloading", "progress": 0.5, "amount_left": 100000, "completed": 100000,
		"downloaded": 100000, "completion_on": -1, "dlspeed": 50000, "eta": 2, "availability": 1.5,
		"num_seeds": 2, "num_complete": 5, "priority": 1, "pieces_have": 6, "seeding_time": 0,
	}
}

func defaultPrefs() map[string]any {
	return map[string]any{
		"save_path": "/downloads", "temp_path": "/downloads/temp", "temp_path_enabled": false,
		"dl_limit": 0, "up_limit": 0, "alt_dl_limit": 10240, "alt_up_limit": 10240,
		"max_connec": 500, "queueing_enabled": true, "max_active_downloads": 3,
		"dht": false, "pex": false, "lsd": false, "listen_port": 6881,
		"web_ui_username": "admin", "web_ui_api_key": "qbt_testkey", "proxy_password": "proxysecret",
		"mail_notification_password": "", "dyndns_password": "", "proxy_username": "",
		"rss_processing_enabled": false, "rss_auto_downloading_enabled": false,
		"max_ratio_enabled": false, "max_ratio": -1, "scan_dirs": map[string]any{}, "banned_IPs": "",
	}
}
