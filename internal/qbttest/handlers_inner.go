package qbttest

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

// files returns the stored file list of a torrent, creating a two-file
// default on first use.
func filesOf(t map[string]any) []map[string]any {
	if f, ok := t["_files"].([]map[string]any); ok {
		return f
	}
	name := t["name"].(string)
	done := num(t["progress"])
	f := []map[string]any{
		{"index": 0, "name": name + "/a.bin", "size": 120000, "progress": done, "priority": 1, "piece_range": []int{0, 7}, "availability": -1},
		{"index": 1, "name": name + "/sub/b.bin", "size": 80000, "progress": done, "priority": 1, "piece_range": []int{7, 12}, "availability": -1},
	}
	t["_files"] = f
	return f
}

func trackersOf(t map[string]any) []map[string]any {
	tr, _ := t["_trackers"].([]map[string]any)
	return tr
}

func stringsOf(t map[string]any, key string) []string {
	v, _ := t[key].([]string)
	return v
}

func hasMetadata(t map[string]any) bool {
	has, _ := t["has_metadata"].(bool)
	return has
}

func registerInnerHandlers(s *Server) {
	h := s.handlers
	one := func(fn func(s *Server, c *Call, t map[string]any) (int, any)) Handler {
		return func(s *Server, c *Call) (int, any) {
			if !c.Params.Has("hash") {
				return http.StatusBadRequest, "Missing required parameters"
			}
			t := s.Torrent(c.Params.Get("hash"))
			if t == nil {
				return http.StatusNotFound, "Not Found"
			}
			return fn(s, c, t)
		}
	}
	h["torrents/files"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		if !hasMetadata(t) {
			return http.StatusConflict, "Conflict"
		}
		files := filesOf(t)
		if idx := c.Params.Get("indexes"); idx != "" {
			want := map[string]bool{}
			for _, i := range strings.Split(idx, "|") {
				want[i] = true
			}
			var out []map[string]any
			for _, f := range files {
				if want[strconv.Itoa(f["index"].(int))] {
					out = append(out, f)
				}
			}
			return 200, out
		}
		return 200, files
	})
	h["torrents/filePrio"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		prio, err := strconv.Atoi(c.Params.Get("priority"))
		if err != nil || (prio != 0 && prio != 1 && prio != 6 && prio != 7) {
			return http.StatusBadRequest, "Priority is not valid"
		}
		if !hasMetadata(t) {
			return http.StatusConflict, "Torrent's metadata has not yet downloaded"
		}
		files := filesOf(t)
		for _, id := range strings.Split(c.Params.Get("id"), "|") {
			n, err := strconv.Atoi(id)
			if err != nil {
				return http.StatusBadRequest, "File IDs must be integers"
			}
			if n < 0 || n >= len(files) {
				return http.StatusConflict, "File ID is not valid"
			}
			files[n]["priority"] = prio
		}
		return 200, ""
	})
	rename := func(folder bool) Handler {
		return one(func(s *Server, c *Call, t map[string]any) (int, any) {
			from, to := c.Params.Get("oldPath"), c.Params.Get("newPath")
			found := false
			for _, f := range filesOf(t) {
				name := f["name"].(string)
				switch {
				case !folder && name == from:
					f["name"], found = to, true
				case folder && strings.HasPrefix(name, from+"/"):
					f["name"], found = to+strings.TrimPrefix(name, from), true
				}
			}
			if !found {
				return http.StatusConflict, "No such file: '" + from + "'."
			}
			return 200, ""
		})
	}
	h["torrents/renameFile"] = rename(false)
	h["torrents/renameFolder"] = rename(true)
	h["torrents/downloadFile"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		files := filesOf(t)
		n, err := strconv.Atoi(c.Params.Get("file"))
		if err != nil || n < 0 || n >= len(files) {
			return http.StatusConflict, "File index is out of bounds"
		}
		if num(files[n]["progress"]) < 1 {
			return http.StatusConflict, "File not fully downloaded"
		}
		return 200, []byte("content of " + files[n]["name"].(string))
	})
	h["torrents/addTrackers"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		tr := trackersOf(t)
		for _, u := range strings.Split(c.Params.Get("urls"), "\n") {
			if u = strings.TrimSpace(u); u != "" {
				tr = append(tr, map[string]any{"url": u, "status": 1, "tier": 0, "msg": "", "num_peers": -1, "num_seeds": -1, "num_leeches": -1, "num_downloaded": -1})
			}
		}
		t["_trackers"] = tr
		return 200, ""
	})
	h["torrents/editTracker"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		old := c.Params.Get("url")
		if !s.versionAtLeast(5, 2) {
			old = c.Params.Get("origUrl")
		}
		if !c.Params.Has("newUrl") && !c.Params.Has("tier") {
			return http.StatusBadRequest, "Must specify at least one of [newUrl, tier]"
		}
		tr := trackersOf(t)
		for _, x := range tr {
			if c.Params.Has("newUrl") && x["url"] == c.Params.Get("newUrl") {
				return http.StatusConflict, "New tracker URL already exists"
			}
		}
		for _, x := range tr {
			if x["url"] == old {
				if c.Params.Has("newUrl") {
					x["url"] = c.Params.Get("newUrl")
				}
				if c.Params.Has("tier") {
					x["tier"] = asInt(c.Params.Get("tier"))
				}
				return 200, ""
			}
		}
		return http.StatusConflict, "Tracker not found"
	})
	h["torrents/removeTrackers"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		gone := map[string]bool{}
		for _, u := range strings.Split(c.Params.Get("urls"), "|") {
			gone[u] = true
		}
		var kept []map[string]any
		for _, x := range trackersOf(t) {
			if !gone[x["url"].(string)] {
				kept = append(kept, x)
			}
		}
		t["_trackers"] = kept
		return 200, ""
	})
	h["torrents/webseeds"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		out := []map[string]any{}
		for _, u := range stringsOf(t, "_webseeds") {
			out = append(out, map[string]any{"url": u})
		}
		return 200, out
	})
	unescapeAll := func(raw string) []string {
		var out []string
		for _, u := range strings.Split(raw, "|") {
			if d, err := url.QueryUnescape(u); err == nil && d != "" {
				out = append(out, d)
			}
		}
		return out
	}
	h["torrents/addWebSeeds"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		t["_webseeds"] = append(stringsOf(t, "_webseeds"), unescapeAll(c.Params.Get("urls"))...)
		return 200, ""
	})
	h["torrents/removeWebSeeds"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		gone := unescapeAll(c.Params.Get("urls"))
		var kept []string
		for _, u := range stringsOf(t, "_webseeds") {
			if !containsStr(gone, u) {
				kept = append(kept, u)
			}
		}
		t["_webseeds"] = kept
		return 200, ""
	})
	h["torrents/editWebSeed"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		seeds := stringsOf(t, "_webseeds")
		for i, u := range seeds {
			if u == c.Params.Get("origUrl") {
				seeds[i] = c.Params.Get("newUrl")
				return 200, ""
			}
		}
		return http.StatusConflict, "Web seed not found"
	})
	h["sync/torrentPeers"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		peers, _ := t["_peers"].(map[string]any)
		if peers == nil {
			peers = map[string]any{}
		}
		return 200, map[string]any{"full_update": true, "rid": 1, "show_flags": true, "peers": peers}
	})
	h["torrents/addPeers"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("hashes") || !c.Params.Has("peers") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		n := len(strings.Split(c.Params.Get("peers"), "|"))
		out := map[string]any{}
		for _, t := range s.selected(c, "hashes") {
			out[t["hash"].(string)] = map[string]any{"added": n, "failed": 0}
		}
		return 200, out
	}
	h["torrents/pieceStates"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		total := int(num(t["pieces_num"]))
		have := int(num(t["pieces_have"]))
		out := make([]int, total)
		for i := range out {
			switch {
			case i < have:
				out[i] = 2
			case i == have && t["state"] == "downloading":
				out[i] = 1
			}
		}
		return 200, out
	})
	h["torrents/pieceHashes"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		out := make([]string, int(num(t["pieces_num"])))
		for i := range out {
			out[i] = strings.Repeat(strconv.FormatInt(int64(i%16), 16), 40)
		}
		return 200, out
	})
	h["torrents/pieceAvailability"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		return 200, make([]int, int(num(t["pieces_num"])))
	})
	h["torrents/SSLParameters"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		ssl, _ := t["_ssl"].(map[string]any)
		if ssl == nil {
			ssl = map[string]any{"ssl_certificate": "", "ssl_private_key": "", "ssl_dh_params": ""}
		}
		return 200, ssl
	})
	h["torrents/setSSLParameters"] = one(func(s *Server, c *Call, t map[string]any) (int, any) {
		for _, p := range []string{"ssl_certificate", "ssl_private_key", "ssl_dh_params"} {
			if !c.Params.Has(p) {
				return http.StatusBadRequest, "Missing required parameters"
			}
		}
		if !strings.Contains(c.Params.Get("ssl_certificate"), "BEGIN CERTIFICATE") {
			return http.StatusUnsupportedMediaType, "Unsupported Media Type"
		}
		t["_ssl"] = map[string]any{
			"ssl_certificate": c.Params.Get("ssl_certificate"), "ssl_private_key": c.Params.Get("ssl_private_key"),
			"ssl_dh_params": c.Params.Get("ssl_dh_params"),
		}
		return 200, ""
	})

	metadata := func(hash, name string) map[string]any {
		return map[string]any{
			"hash": hash, "infohash_v1": hash, "infohash_v2": "",
			"info": map[string]any{
				"files":  []map[string]any{{"path": name + "/a.bin", "length": 120000}, {"path": name + "/sub/b.bin", "length": 80000}},
				"length": 200000, "name": name, "piece_length": 16384, "pieces_num": 13, "private": false,
			},
			"trackers": []any{}, "webseeds": []any{}, "created_by": "qbt-ai test builder", "creation_date": -1, "comment": "",
		}
	}
	h["torrents/fetchMetadata"] = func(s *Server, c *Call) (int, any) {
		src, _ := url.QueryUnescape(c.Params.Get("source"))
		m := magnetHash.FindStringSubmatch(src)
		hash := ""
		switch {
		case m != nil:
			hash = strings.ToLower(m[1])
		case len(src) == 40:
			hash = strings.ToLower(src)
		default:
			return http.StatusBadRequest, "Unable to parse '" + src + "'"
		}
		if t := s.Torrent(hash); t != nil && hasMetadata(t) {
			return 200, metadata(hash, t["name"].(string))
		}
		// Unknown hashes become ready on the Nth request, N from State.
		need, _ := s.State["metadata_after"].(int)
		seen, _ := s.State["metadata_seen:"+hash].(int)
		s.State["metadata_seen:"+hash] = seen + 1
		if need > 0 && seen+1 >= need {
			s.State["metadata_ready:"+hash] = true
			return 200, metadata(hash, "fetched")
		}
		return http.StatusAccepted, map[string]any{"hash": hash, "infohash_v1": hash, "infohash_v2": ""}
	}
	h["torrents/parseMetadata"] = func(s *Server, c *Call) (int, any) {
		out := []map[string]any{}
		for _, parts := range c.Files {
			for _, data := range parts {
				info, err := torrentfile.Parse(data)
				if err != nil {
					return http.StatusUnsupportedMediaType, "'file' is not a valid torrent file."
				}
				out = append(out, metadata(info.ID, info.Name))
			}
		}
		if len(out) == 0 {
			return http.StatusBadRequest, "Must specify torrent file(s)"
		}
		return 200, out
	}
	h["torrents/saveMetadata"] = func(s *Server, c *Call) (int, any) {
		src, _ := url.QueryUnescape(c.Params.Get("source"))
		hash := strings.ToLower(src)
		if m := magnetHash.FindStringSubmatch(src); m != nil {
			hash = strings.ToLower(m[1])
		}
		if len(hash) != 40 {
			return http.StatusNotFound, "Not Found"
		}
		if ready, _ := s.State["metadata_ready:"+hash].(bool); !ready {
			return http.StatusConflict, "Metadata is not yet available"
		}
		data, _ := torrentfile.Build("fetched", []torrentfile.File{{Path: []string{"fetched"}, Data: []byte("x")}}, 0, nil, false)
		return 200, data
	}

	h["torrents/createCategory"] = func(s *Server, c *Call) (int, any) {
		name := c.Params.Get("category")
		switch {
		case name == "":
			return http.StatusBadRequest, "Category cannot be empty"
		case strings.Contains(name, "\\") || strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.Contains(name, "//"):
			return http.StatusConflict, "Incorrect category name"
		}
		if _, ok := s.Categories[name]; ok {
			return http.StatusConflict, "Unable to create category"
		}
		cat := newCategory(name, c.Params.Get("savePath"))
		if c.Params.Get("downloadPathEnabled") == "true" {
			cat["download_path"] = c.Params.Get("downloadPath")
		}
		s.Categories[name] = cat
		return 200, ""
	}
	h["torrents/editCategory"] = func(s *Server, c *Call) (int, any) {
		cat, ok := s.Categories[c.Params.Get("category")]
		if !ok {
			return http.StatusNotFound, "Category does not exist"
		}
		if !s.versionAtLeast(5, 3) && !c.Params.Has("savePath") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		if c.Params.Has("savePath") {
			cat["savePath"] = c.Params.Get("savePath")
		}
		if c.Params.Has("downloadPathEnabled") {
			switch c.Params.Get("downloadPathEnabled") {
			case "true":
				cat["download_path"] = c.Params.Get("downloadPath")
			case "false":
				cat["download_path"] = false
			default:
				cat["download_path"] = nil
			}
		}
		return 200, ""
	}
	h["torrents/removeCategories"] = func(s *Server, c *Call) (int, any) {
		for _, name := range strings.Split(c.Params.Get("categories"), "\n") {
			delete(s.Categories, name)
			for _, t := range s.Torrents {
				if t["category"] == name {
					t["category"] = ""
				}
			}
		}
		return 200, ""
	}
	h["torrents/createTags"] = func(s *Server, c *Call) (int, any) {
		for _, tag := range splitTags(c.Params.Get("tags")) {
			if !containsStr(s.Tags, tag) {
				s.Tags = append(s.Tags, tag)
			}
		}
		return 200, ""
	}
	h["torrents/deleteTags"] = func(s *Server, c *Call) (int, any) {
		gone := splitTags(c.Params.Get("tags"))
		var kept []string
		for _, tag := range s.Tags {
			if !containsStr(gone, tag) {
				kept = append(kept, tag)
			}
		}
		s.Tags = kept
		if s.Tags == nil {
			s.Tags = []string{}
		}
		for _, t := range s.Torrents {
			var left []string
			for _, tag := range splitTags(t["tags"]) {
				if !containsStr(gone, tag) {
					left = append(left, tag)
				}
			}
			t["tags"] = joinTags(left)
		}
		return 200, ""
	}
}
