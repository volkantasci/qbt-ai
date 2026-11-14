package qbttest

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// The RSS tree is kept flat: path -> feed object, or nil for a folder.
func (s *Server) rss() map[string]map[string]any {
	tree, _ := s.State["rss"].(map[string]map[string]any)
	if tree == nil {
		tree = map[string]map[string]any{}
		s.State["rss"] = tree
	}
	return tree
}

func (s *Server) rules() map[string]map[string]any {
	rules, _ := s.State["rules"].(map[string]map[string]any)
	if rules == nil {
		rules = map[string]map[string]any{}
		s.State["rules"] = rules
	}
	return rules
}

// AddFeed stores a feed with two articles, as if it had been fetched.
func (s *Server) AddFeed(path, url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rss()[path] = newFeed(url)
}

func newFeed(url string) map[string]any {
	return map[string]any{
		"uid": "{uid-" + url + "}", "url": url, "title": "Test Feed", "hasError": false, "isLoading": false, "lastBuildDate": "",
		"articles": []any{
			map[string]any{"id": "guid-1", "title": "Ubuntu 26.04 Desktop amd64", "date": "13 Nov 2026 10:00:00 +0000", "link": url + "/a", "torrentURL": url + "/a.torrent"},
			map[string]any{"id": "guid-2", "title": "Debian 13.1 netinst", "date": "13 Nov 2026 11:00:00 +0000", "torrentURL": "magnet:?xt=urn:btih:3333333333333333333333333333333333333333"},
		},
	}
}

func registerOtherHandlers(s *Server) {
	h := s.handlers
	const sep = `\`
	h["rss/items"] = func(s *Server, c *Call) (int, any) {
		withData := c.Params.Get("withData") == "true"
		root := map[string]any{}
		tree := s.rss()
		paths := make([]string, 0, len(tree))
		for p := range tree {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			node := root
			parts := strings.Split(p, sep)
			for _, part := range parts[:len(parts)-1] {
				next, _ := node[part].(map[string]any)
				if next == nil {
					next = map[string]any{}
					node[part] = next
				}
				node = next
			}
			leaf := parts[len(parts)-1]
			feed := tree[p]
			switch {
			case feed == nil:
				if _, ok := node[leaf]; !ok {
					node[leaf] = map[string]any{}
				}
			case withData:
				node[leaf] = feed
			default:
				node[leaf] = map[string]any{"uid": feed["uid"], "url": feed["url"]}
			}
		}
		return 200, root
	}
	parentExists := func(s *Server, path string) bool {
		i := strings.LastIndex(path, sep)
		if i < 0 {
			return true
		}
		feed, ok := s.rss()[path[:i]]
		return ok && feed == nil
	}
	h["rss/addFolder"] = func(s *Server, c *Call) (int, any) {
		path := c.Params.Get("path")
		if _, exists := s.rss()[path]; exists || path == "" {
			return http.StatusConflict, "RSS item with given path already exists: " + path + "."
		}
		if !parentExists(s, path) {
			return http.StatusConflict, "Parent folder doesn't exist: " + path + "."
		}
		s.rss()[path] = nil
		return 200, ""
	}
	h["rss/addFeed"] = func(s *Server, c *Call) (int, any) {
		u, path := c.Params.Get("url"), c.Params.Get("path")
		if path == "" {
			path = u
		}
		for _, feed := range s.rss() {
			if feed != nil && feed["url"] == u {
				return http.StatusConflict, "RSS feed with given URL already exists: " + u + "."
			}
		}
		if _, exists := s.rss()[path]; exists {
			return http.StatusConflict, "RSS item with given path already exists: " + path + "."
		}
		if !parentExists(s, path) {
			return http.StatusConflict, "Parent folder doesn't exist: " + path + "."
		}
		feed := newFeed(u)
		if c.Params.Has("refreshInterval") {
			feed["refreshInterval"] = asInt(c.Params.Get("refreshInterval"))
		}
		s.rss()[path] = feed
		return 200, ""
	}
	feedAt := func(s *Server, path string) map[string]any { return s.rss()[path] }
	h["rss/setFeedURL"] = func(s *Server, c *Call) (int, any) {
		feed := feedAt(s, c.Params.Get("path"))
		if feed == nil {
			return http.StatusConflict, "Feed doesn't exist: " + c.Params.Get("path") + "."
		}
		feed["url"] = c.Params.Get("url")
		return 200, ""
	}
	h["rss/setFeedRefreshInterval"] = func(s *Server, c *Call) (int, any) {
		feed := feedAt(s, c.Params.Get("path"))
		if feed == nil {
			return http.StatusConflict, "Feed doesn't exist: " + c.Params.Get("path") + "."
		}
		feed["refreshInterval"] = asInt(c.Params.Get("refreshInterval"))
		return 200, ""
	}
	h["rss/removeItem"] = func(s *Server, c *Call) (int, any) {
		path := c.Params.Get("path")
		if _, ok := s.rss()[path]; !ok {
			return http.StatusConflict, "Item doesn't exist: " + path + "."
		}
		for p := range s.rss() {
			if p == path || strings.HasPrefix(p, path+sep) {
				delete(s.rss(), p)
			}
		}
		return 200, ""
	}
	h["rss/moveItem"] = func(s *Server, c *Call) (int, any) {
		from, to := c.Params.Get("itemPath"), c.Params.Get("destPath")
		if _, ok := s.rss()[from]; !ok {
			return http.StatusConflict, "Item doesn't exist: " + from + "."
		}
		if _, taken := s.rss()[to]; taken || !parentExists(s, to) {
			return http.StatusConflict, "RSS item with given path already exists: " + to + "."
		}
		for p, feed := range s.rss() {
			if p == from || strings.HasPrefix(p, from+sep) {
				delete(s.rss(), p)
				s.rss()[to+strings.TrimPrefix(p, from)] = feed
			}
		}
		return 200, ""
	}
	// Like the real server, these two ignore unknown paths without error.
	h["rss/refreshItem"] = func(s *Server, c *Call) (int, any) { return 200, "" }
	h["rss/markAsRead"] = func(s *Server, c *Call) (int, any) {
		feed := feedAt(s, c.Params.Get("itemPath"))
		if feed == nil {
			return 200, ""
		}
		for _, a := range feed["articles"].([]any) {
			art := a.(map[string]any)
			if !c.Params.Has("articleId") || art["id"] == c.Params.Get("articleId") {
				art["isRead"] = true
			}
		}
		return 200, ""
	}
	h["rss/rules"] = func(s *Server, c *Call) (int, any) { return 200, s.rules() }
	h["rss/setRule"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("ruleName") || !c.Params.Has("ruleDef") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		def := map[string]any{}
		_ = json.Unmarshal([]byte(c.Params.Get("ruleDef")), &def)
		// The real server normalizes a rule to its full form.
		full := map[string]any{
			"addPaused": nil, "affectedFeeds": []any{}, "assignedCategory": "", "enabled": false, "episodeFilter": "",
			"ignoreDays": 0, "lastMatch": "", "mustContain": "", "mustNotContain": "", "previouslyMatchedEpisodes": []any{},
			"priority": 0, "savePath": "", "smartFilter": false, "torrentContentLayout": nil, "useRegex": false,
			"torrentParams": map[string]any{"category": "", "save_path": "", "tags": []any{}},
		}
		for k, v := range def {
			full[k] = v
		}
		s.rules()[c.Params.Get("ruleName")] = full
		return 200, ""
	}
	// Like the real server, rename, clone and remove ignore unknown names.
	h["rss/renameRule"] = func(s *Server, c *Call) (int, any) {
		if def, ok := s.rules()[c.Params.Get("ruleName")]; ok {
			delete(s.rules(), c.Params.Get("ruleName"))
			s.rules()[c.Params.Get("newRuleName")] = def
		}
		return 200, ""
	}
	h["rss/cloneRule"] = func(s *Server, c *Call) (int, any) {
		if def, ok := s.rules()[c.Params.Get("sourceName")]; ok {
			s.rules()[c.Params.Get("cloneName")] = def
		}
		return 200, ""
	}
	h["rss/removeRule"] = func(s *Server, c *Call) (int, any) {
		delete(s.rules(), c.Params.Get("ruleName"))
		return 200, ""
	}
	h["rss/matchingArticles"] = func(s *Server, c *Call) (int, any) {
		rule := s.rules()[c.Params.Get("ruleName")]
		out := map[string][]string{}
		if rule == nil {
			return 200, out
		}
		needle, _ := rule["mustContain"].(string)
		feeds, _ := rule["affectedFeeds"].([]any)
		for path, feed := range s.rss() {
			if feed == nil {
				continue
			}
			watched := false
			for _, f := range feeds {
				watched = watched || f == feed["url"]
			}
			if !watched {
				continue
			}
			for _, a := range feed["articles"].([]any) {
				title := a.(map[string]any)["title"].(string)
				if wildcardMatch(title, needle) {
					name := path[strings.LastIndex(path, sep)+1:]
					out[name] = append(out[name], title)
				}
			}
		}
		return 200, out
	}
	h["rss/exportRules"] = func(s *Server, c *Call) (int, any) {
		data, _ := json.MarshalIndent(s.rules(), "", "    ")
		return 200, data
	}
	h["rss/importRules"] = func(s *Server, c *Call) (int, any) {
		n := 0
		for _, parts := range c.Files {
			for _, data := range parts {
				n++
				incoming := map[string]map[string]any{}
				if err := json.Unmarshal(data, &incoming); err != nil {
					return http.StatusBadRequest, "Invalid data format"
				}
				for name, def := range incoming {
					s.rules()[name] = def
				}
			}
		}
		if n != 1 {
			return http.StatusBadRequest, "Exactly one rules file is required"
		}
		return 200, ""
	}

	// Search.
	plugins := func(s *Server) []map[string]any {
		p, _ := s.State["plugins"].([]map[string]any)
		return p
	}
	type job struct {
		status  string
		results []map[string]any
		polls   int
	}
	// Before 5.3 search jobs belong to the login session; from 5.3 on they
	// are shared by all sessions.
	var current *Call
	jobs := func(s *Server) map[int]*job {
		key := "jobs"
		if !s.versionAtLeast(5, 3) && current != nil {
			key = "jobs@" + current.Session
		}
		j, _ := s.State[key].(map[int]*job)
		if j == nil {
			j = map[int]*job{}
			s.State[key] = j
		}
		return j
	}
	scoped := func(h Handler) Handler {
		return func(s *Server, c *Call) (int, any) {
			current = c
			defer func() { current = nil }()
			return h(s, c)
		}
	}
	defer func() {
		for _, e := range []string{"search/start", "search/status", "search/results", "search/stop", "search/delete"} {
			h[e] = scoped(h[e])
		}
	}()
	h["search/plugins"] = func(s *Server, c *Call) (int, any) {
		p := plugins(s)
		if p == nil {
			p = []map[string]any{}
		}
		return 200, p
	}
	h["search/installPlugin"] = func(s *Server, c *Call) (int, any) {
		// Like the real server: always 200, and a source that cannot be
		// fetched or is not a plugin is dropped without a word.
		for _, src := range strings.Split(c.Params.Get("sources"), "|") {
			name := strings.TrimSuffix(src[strings.LastIndex(src, "/")+1:], ".py")
			if strings.Contains(name, "nosuch") {
				continue
			}
			var kept []map[string]any
			for _, p := range plugins(s) {
				if p["name"] != name {
					kept = append(kept, p)
				}
			}
			s.State["plugins"] = append(kept, NewPlugin(name, true))
		}
		return 200, ""
	}
	h["search/uninstallPlugin"] = func(s *Server, c *Call) (int, any) {
		gone := strings.Split(c.Params.Get("names"), "|")
		var kept []map[string]any
		for _, p := range plugins(s) {
			if !containsStr(gone, p["name"].(string)) {
				kept = append(kept, p)
			}
		}
		s.State["plugins"] = kept
		return 200, ""
	}
	h["search/enablePlugin"] = func(s *Server, c *Call) (int, any) {
		names := strings.Split(c.Params.Get("names"), "|")
		for _, p := range plugins(s) {
			if containsStr(names, p["name"].(string)) {
				p["enabled"] = c.Params.Get("enable") == "true"
			}
		}
		return 200, ""
	}
	h["search/updatePlugins"] = func(s *Server, c *Call) (int, any) { return 200, "" }
	h["search/start"] = func(s *Server, c *Call) (int, any) {
		for _, p := range []string{"pattern", "category", "plugins"} {
			if !c.Params.Has(p) {
				return http.StatusBadRequest, "Missing required parameters"
			}
		}
		if len(jobs(s)) >= 5 {
			return http.StatusConflict, "Unable to create more than 5 concurrent searches."
		}
		n, _ := s.State["job_seq"].(int)
		n++
		s.State["job_seq"] = n
		j := &job{status: "Running"}
		pattern := c.Params.Get("pattern")
		for i := 0; i < 3; i++ {
			j.results = append(j.results, map[string]any{
				"fileName": pattern + " result " + strconv.Itoa(i), "fileUrl": "magnet:?xt=urn:btih:" + strings.Repeat(strconv.Itoa(i+1), 40),
				"fileSize": 1000 * (i + 1), "nbSeeders": i * 10, "nbLeechers": i, "engineName": "testengine",
				"siteUrl": "http://site.invalid", "descrLink": "http://site.invalid/d/" + strconv.Itoa(i), "pubDate": 1794600000,
			})
		}
		// A site that does not report size or peers.
		j.results = append(j.results, map[string]any{
			"fileName": pattern + " unknown", "fileUrl": "http://site.invalid/x.torrent", "fileSize": -1, "nbSeeders": -1,
			"nbLeechers": -1, "engineName": "testengine", "siteUrl": "http://site.invalid", "descrLink": "", "pubDate": -1,
		})
		jobs(s)[n] = j
		return 200, map[string]any{"id": n}
	}
	h["search/status"] = func(s *Server, c *Call) (int, any) {
		out := []map[string]any{}
		if c.Params.Has("id") {
			id := asInt(c.Params.Get("id")).(int)
			j, ok := jobs(s)[id]
			if !ok {
				return http.StatusNotFound, "Not Found"
			}
			return 200, []map[string]any{{"id": id, "status": j.status, "total": len(j.results)}}
		}
		ids := make([]int, 0, len(jobs(s)))
		for id := range jobs(s) {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		for _, id := range ids {
			out = append(out, map[string]any{"id": id, "status": jobs(s)[id].status, "total": len(jobs(s)[id].results)})
		}
		return 200, out
	}
	h["search/results"] = func(s *Server, c *Call) (int, any) {
		id := asInt(c.Params.Get("id")).(int)
		j, ok := jobs(s)[id]
		if !ok {
			return http.StatusNotFound, "Not Found"
		}
		// The job finishes after a configurable number of polls.
		j.polls++
		need, _ := s.State["search_polls"].(int)
		if j.polls > need && need >= 0 {
			j.status = "Stopped"
		}
		limit, offset := asInt(c.Params.Get("limit")).(int), asInt(c.Params.Get("offset")).(int)
		if offset > len(j.results) || offset < 0 {
			return http.StatusConflict, "Offset is out of range"
		}
		res := j.results[offset:]
		if limit > 0 && limit < len(res) {
			res = res[:limit]
		}
		return 200, map[string]any{"results": res, "status": j.status, "total": len(j.results)}
	}
	jobAction := func(fn func(s *Server, id int, j *job)) Handler {
		return func(s *Server, c *Call) (int, any) {
			id := asInt(c.Params.Get("id")).(int)
			j, ok := jobs(s)[id]
			if !ok {
				return http.StatusNotFound, "Not Found"
			}
			fn(s, id, j)
			return 200, ""
		}
	}
	h["search/stop"] = jobAction(func(s *Server, id int, j *job) { j.status = "Stopped" })
	h["search/delete"] = jobAction(func(s *Server, id int, j *job) { delete(jobs(s), id) })
	h["search/downloadTorrent"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("torrentUrl") || !c.Params.Has("pluginName") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		return 200, ""
	}

	// Logs.
	h["log/main"] = func(s *Server, c *Call) (int, any) {
		all := []map[string]any{
			{"id": 1, "message": "qBittorrent v5.3.0 started", "timestamp": 1794613097, "type": 1},
			{"id": 2, "message": "Using config directory: /config", "timestamp": 1794613098, "type": 2},
			{"id": 3, "message": "Failed to download RSS feed at 'http://x.invalid/feed'. Reason: Host not found", "timestamp": 1794613099, "type": 4},
			{"id": 4, "message": "An I/O error occurred for torrent 'delta'. Reason: No space left on device", "timestamp": 1794613100, "type": 8},
		}
		names := map[int]string{1: "normal", 2: "info", 4: "warning", 8: "critical"}
		last := asInt(c.Params.Get("last_known_id")).(int)
		if !c.Params.Has("last_known_id") {
			last = -1
		}
		out := []map[string]any{}
		for _, e := range all {
			if e["id"].(int) > last && c.Params.Get(names[e["type"].(int)]) != "false" {
				out = append(out, e)
			}
		}
		return 200, out
	}
	h["log/peers"] = func(s *Server, c *Call) (int, any) {
		return 200, []map[string]any{{"id": 1, "ip": "203.0.113.7", "blocked": true, "reason": "banned", "timestamp": 1794613100}}
	}

	// Torrent creator.
	tasks := func(s *Server) map[string]map[string]any {
		t, _ := s.State["tasks"].(map[string]map[string]any)
		if t == nil {
			t = map[string]map[string]any{}
			s.State["tasks"] = t
		}
		return t
	}
	h["torrentcreator/addTask"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("sourcePath") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		if len(tasks(s)) >= 3 {
			return http.StatusConflict, "Too many active tasks"
		}
		id := "task-" + strconv.Itoa(len(tasks(s))+1)
		task := map[string]any{
			"taskID": id, "sourcePath": c.Params.Get("sourcePath"), "pieceSize": 16384, "private": c.Params.Get("private") == "true",
			"timeAdded": 1794613100, "timeStarted": 1794613101, "timeFinished": 1794613102, "format": "hybrid",
			"status": "Finished", "optimizeAlignment": true, "paddedFileSizeLimit": -1, "ignoreDotfiles": true,
		}
		if !s.versionAtLeast(5, 3) {
			// Before 5.3 the task times are locale text without a zone.
			task["timeAdded"], task["timeStarted"], task["timeFinished"] = "Sat Nov 14 01:08:50 2026", "Sat Nov 14 01:08:50 2026", "Sat Nov 14 01:08:51 2026"
		}
		if strings.Contains(c.Params.Get("sourcePath"), "missing") {
			task["status"], task["errorMessage"] = "Failed", "Create new torrent file failed. Reason: Path does not exist."
			delete(task, "timeFinished")
		}
		if v := c.Params.Get("format"); v != "" {
			task["format"] = v
		}
		if v := c.Params.Get("comment"); v != "" {
			task["comment"] = v
		}
		if v := c.Params.Get("trackers"); v != "" {
			task["trackers"] = strings.Split(v, "|")
		}
		if v := c.Params.Get("torrentFilePath"); v != "" {
			task["torrentFilePath"] = v
		}
		tasks(s)[id] = task
		return 200, map[string]any{"taskID": id}
	}
	h["torrentcreator/status"] = func(s *Server, c *Call) (int, any) {
		if id := c.Params.Get("taskID"); id != "" {
			t, ok := tasks(s)[id]
			if !ok {
				return http.StatusNotFound, "Not Found"
			}
			return 200, []map[string]any{t}
		}
		out := []map[string]any{}
		ids := make([]string, 0, len(tasks(s)))
		for id := range tasks(s) {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			out = append(out, tasks(s)[id])
		}
		return 200, out
	}
	h["torrentcreator/torrentFile"] = func(s *Server, c *Call) (int, any) {
		t, ok := tasks(s)[c.Params.Get("taskID")]
		if !ok {
			return http.StatusNotFound, "Not Found"
		}
		if t["status"] != "Finished" {
			return http.StatusConflict, "Torrent creation failed."
		}
		return 200, []byte("d4:infod4:name1:a6:lengthi1e12:piece lengthi16384e6:pieces20:aaaaaaaaaaaaaaaaaaaaee")
	}
	h["torrentcreator/deleteTask"] = func(s *Server, c *Call) (int, any) {
		if _, ok := tasks(s)[c.Params.Get("taskID")]; !ok {
			return http.StatusNotFound, "Not Found"
		}
		delete(tasks(s), c.Params.Get("taskID"))
		return 200, ""
	}
}

// NewPlugin returns a search plugin object.
func NewPlugin(name string, enabled bool) map[string]any {
	return map[string]any{
		"name": name, "fullName": name + " engine", "version": "1.0", "url": "http://site.invalid", "enabled": enabled,
		"supportedCategories": []map[string]any{{"id": "all", "name": "All categories"}, {"id": "software", "name": "Software"}},
	}
}

// AddPlugin installs a search plugin.
func (s *Server) AddPlugin(name string, enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, _ := s.State["plugins"].([]map[string]any)
	s.State["plugins"] = append(p, NewPlugin(name, enabled))
}

// wildcardMatch reports whether every *-separated part of pattern occurs in
// title, in order and ignoring case. It covers the subset of qBittorrent's
// rule syntax that the tests use.
func wildcardMatch(title, pattern string) bool {
	rest := strings.ToLower(title)
	for _, part := range strings.Split(strings.ToLower(pattern), "*") {
		if part == "" {
			continue
		}
		i := strings.Index(rest, part)
		if i < 0 {
			return false
		}
		rest = rest[i+len(part):]
	}
	return true
}
