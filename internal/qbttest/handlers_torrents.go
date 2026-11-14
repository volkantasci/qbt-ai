package qbttest

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

// selected returns the stored torrents named by a pipe-separated parameter.
func (s *Server) selected(c *Call, param string) []map[string]any {
	raw := c.Params.Get(param)
	if raw == "all" {
		return s.Torrents
	}
	var out []map[string]any
	for _, h := range strings.Split(raw, "|") {
		if t := s.Torrent(h); t != nil {
			out = append(out, t)
		}
	}
	return out
}

// setField returns a handler that copies a form value into a torrent field.
func setField(param, field string, conv func(string) any) Handler {
	return func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("hashes") || !c.Params.Has(param) {
			return http.StatusBadRequest, "Missing required parameters"
		}
		for _, t := range s.selected(c, "hashes") {
			t[field] = conv(c.Params.Get(param))
		}
		return 200, ""
	}
}

func asBool(v string) any { return v == "true" }

func asInt(v string) any {
	n := 0
	neg := strings.HasPrefix(v, "-")
	for _, r := range strings.TrimPrefix(v, "-") {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	if neg {
		n = -n
	}
	return n
}

func asFloat(v string) any {
	whole, frac, _ := strings.Cut(v, ".")
	f := float64(asInt(whole).(int))
	scale := 0.1
	for _, r := range frac {
		if r < '0' || r > '9' {
			break
		}
		d := float64(r-'0') * scale
		if strings.HasPrefix(v, "-") {
			d = -d
		}
		f += d
		scale /= 10
	}
	return f
}

func asString(v string) any { return v }

var magnetHash = regexp.MustCompile(`(?i)urn:btih:([0-9a-f]{40})`)

func registerTorrentHandlers(s *Server) {
	registerInnerHandlers(s)
	h := s.handlers
	noop := func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("hashes") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		return 200, ""
	}
	h["torrents/add"] = handleAdd
	h["torrents/start"] = func(s *Server, c *Call) (int, any) {
		for _, t := range s.selected(c, "hashes") {
			if t["state"] == "stoppedUP" {
				t["state"] = "stalledUP"
			} else if t["state"] == "stoppedDL" {
				t["state"] = "downloading"
			}
		}
		return 200, ""
	}
	h["torrents/stop"] = func(s *Server, c *Call) (int, any) {
		for _, t := range s.selected(c, "hashes") {
			if num(t["progress"]) >= 1 {
				t["state"] = "stoppedUP"
			} else {
				t["state"] = "stoppedDL"
			}
		}
		return 200, ""
	}
	h["torrents/delete"] = func(s *Server, c *Call) (int, any) {
		if !c.Params.Has("hashes") || !c.Params.Has("deleteFiles") {
			return http.StatusBadRequest, "Missing required parameters"
		}
		gone := map[string]bool{}
		for _, t := range s.selected(c, "hashes") {
			gone[t["hash"].(string)] = true
		}
		kept := s.Torrents[:0]
		for _, t := range s.Torrents {
			if !gone[t["hash"].(string)] {
				kept = append(kept, t)
			}
		}
		s.Torrents = kept
		return 200, ""
	}
	h["torrents/recheck"] = noop
	h["torrents/reannounce"] = noop
	for _, prio := range []string{"topPrio", "bottomPrio", "increasePrio", "decreasePrio"} {
		h["torrents/"+prio] = func(s *Server, c *Call) (int, any) {
			if on, _ := s.Prefs["queueing_enabled"].(bool); !on {
				return http.StatusConflict, "Torrent queueing must be enabled"
			}
			return 200, ""
		}
	}
	h["torrents/setLocation"] = func(s *Server, c *Call) (int, any) {
		loc := strings.TrimSpace(c.Params.Get("location"))
		switch {
		case loc == "":
			return http.StatusBadRequest, "Save path cannot be empty"
		case strings.HasPrefix(loc, "/proc"):
			return http.StatusConflict, "Cannot make save path"
		}
		for _, t := range s.selected(c, "hashes") {
			t["save_path"], t["auto_tmm"] = loc, false
		}
		return 200, ""
	}
	pathHandler := func(field string, allowEmpty bool) Handler {
		return func(s *Server, c *Call) (int, any) {
			if !c.Params.Has("id") || !c.Params.Has("path") {
				return http.StatusBadRequest, "Missing required parameters"
			}
			p := c.Params.Get("path")
			switch {
			case p == "" && !allowEmpty:
				return http.StatusBadRequest, "Save path cannot be empty"
			case strings.HasPrefix(p, "/proc"):
				return http.StatusConflict, "Cannot create target directory"
			case strings.HasPrefix(p, "/readonly"):
				return http.StatusForbidden, "Cannot write to directory"
			}
			for _, t := range s.selected(c, "id") {
				if auto, _ := t["auto_tmm"].(bool); !auto {
					t[field] = p
				}
			}
			return 200, ""
		}
	}
	h["torrents/setSavePath"] = pathHandler("save_path", false)
	h["torrents/setDownloadPath"] = pathHandler("download_path", true)
	h["torrents/rename"] = func(s *Server, c *Call) (int, any) {
		t := s.Torrent(c.Params.Get("hash"))
		switch {
		case strings.TrimSpace(c.Params.Get("name")) == "":
			return http.StatusConflict, "Incorrect torrent name"
		case t == nil:
			return http.StatusNotFound, "Not Found"
		}
		t["name"] = c.Params.Get("name")
		return 200, ""
	}
	h["torrents/setCategory"] = func(s *Server, c *Call) (int, any) {
		cat := c.Params.Get("category")
		if _, ok := s.Categories[cat]; cat != "" && !ok {
			return http.StatusConflict, "Incorrect category name"
		}
		for _, t := range s.selected(c, "hashes") {
			t["category"] = cat
		}
		return 200, ""
	}
	h["torrents/setAutoManagement"] = setField("enable", "auto_tmm", asBool)
	h["torrents/setForceStart"] = setField("value", "force_start", asBool)
	h["torrents/setSuperSeeding"] = setField("value", "super_seeding", asBool)
	h["torrents/setUploadLimit"] = setField("limit", "up_limit", asInt)
	h["torrents/setDownloadLimit"] = setField("limit", "dl_limit", asInt)
	h["torrents/setComment"] = setField("comment", "comment", asString)
	toggle := func(field string) Handler {
		return func(s *Server, c *Call) (int, any) {
			for _, t := range s.selected(c, "hashes") {
				cur, _ := t[field].(bool)
				t[field] = !cur
			}
			return 200, ""
		}
	}
	h["torrents/toggleSequentialDownload"] = toggle("seq_dl")
	h["torrents/toggleFirstLastPiecePrio"] = toggle("f_l_piece_prio")
	h["torrents/setShareLimits"] = func(s *Server, c *Call) (int, any) {
		required := []string{"hashes", "ratioLimit", "seedingTimeLimit", "inactiveSeedingTimeLimit"}
		if s.versionAtLeast(5, 2) {
			required = append(required, "shareLimitAction")
		}
		if s.versionAtLeast(5, 3) {
			required = append(required, "shareLimitsMode")
		}
		for _, p := range required {
			if !c.Params.Has(p) {
				return http.StatusBadRequest, "Missing required parameters"
			}
		}
		for _, t := range s.selected(c, "hashes") {
			t["ratio_limit"] = asFloat(c.Params.Get("ratioLimit"))
			t["seeding_time_limit"] = asInt(c.Params.Get("seedingTimeLimit"))
			t["inactive_seeding_time_limit"] = asInt(c.Params.Get("inactiveSeedingTimeLimit"))
			if c.Params.Has("shareLimitAction") {
				t["share_limit_action"] = c.Params.Get("shareLimitAction")
			}
		}
		return 200, ""
	}
	tagHandler := func(mode string) Handler {
		return func(s *Server, c *Call) (int, any) {
			given := splitTags(c.Params.Get("tags"))
			for _, t := range s.selected(c, "hashes") {
				cur := splitTags(t["tags"])
				switch mode {
				case "add":
					for _, g := range given {
						if !containsStr(cur, g) {
							cur = append(cur, g)
						}
					}
				case "set":
					cur = append([]string{}, given...)
				case "remove":
					if len(given) == 0 {
						cur = nil
					}
					kept := cur[:0]
					for _, x := range cur {
						if !containsStr(given, x) {
							kept = append(kept, x)
						}
					}
					cur = kept
				}
				t["tags"] = joinTags(cur)
			}
			if mode != "remove" {
				for _, g := range given {
					if !containsStr(s.Tags, g) {
						s.Tags = append(s.Tags, g)
					}
				}
			}
			return 200, ""
		}
	}
	h["torrents/addTags"] = tagHandler("add")
	h["torrents/removeTags"] = tagHandler("remove")
	h["torrents/setTags"] = tagHandler("set")
	h["torrents/export"] = func(s *Server, c *Call) (int, any) {
		t := s.Torrent(c.Params.Get("hash"))
		if t == nil {
			return http.StatusNotFound, "Not Found"
		}
		if has, _ := t["has_metadata"].(bool); !has {
			return http.StatusConflict, "Unable to export torrent file. Error: Missing metadata"
		}
		data, _ := torrentfile.Build(t["name"].(string), []torrentfile.File{{Path: []string{t["name"].(string)}, Data: []byte("data")}}, 0, nil, false)
		return 200, data
	}
}

// handleAdd mimics torrents/add: JSON on 5.2+, "Ok."/"Fails." before.
func handleAdd(s *Server, c *Call) (int, any) {
	var ids []string
	failures, pending := 0, 0
	add := func(hash, name string, hasMeta bool) {
		if s.Torrent(hash) != nil {
			failures++
			return
		}
		over := map[string]any{
			"state": "downloading", "progress": 0.0, "completion_on": -1, "amount_left": 200000,
			"category": c.Params.Get("category"), "tags": joinTags(splitTags(c.Params.Get("tags"))),
			"has_metadata": hasMeta,
		}
		if !hasMeta {
			over["state"], over["total_size"], over["size"], over["private"] = "metaDL", -1, 0, nil
			over["amount_left"] = 0
		}
		if c.Params.Get("stopped") == "true" {
			over["state"] = "stoppedDL"
		}
		if sp := c.Params.Get("savepath"); sp != "" {
			over["save_path"] = sp
		}
		if n := c.Params.Get("rename"); n != "" {
			name = n
		}
		t := NewTorrent(hash, name, over)
		s.Torrents = append(s.Torrents, t)
		if cat := c.Params.Get("category"); cat != "" {
			if _, ok := s.Categories[cat]; !ok {
				s.Categories[cat] = newCategory(cat, "")
			}
		}
		for _, tag := range splitTags(c.Params.Get("tags")) {
			if !containsStr(s.Tags, tag) {
				s.Tags = append(s.Tags, tag)
			}
		}
		ids = append(ids, hash)
	}
	for _, link := range strings.Split(c.Params.Get("urls"), "\n") {
		link = strings.TrimSpace(link)
		switch {
		case link == "":
		case strings.HasPrefix(strings.ToLower(link), "magnet:"):
			m := magnetHash.FindStringSubmatch(link)
			if m == nil {
				failures++
				continue
			}
			name := "magnet-" + m[1][:8]
			if i := strings.Index(link, "dn="); i >= 0 {
				name = strings.SplitN(link[i+3:], "&", 2)[0]
			}
			add(strings.ToLower(m[1]), name, false)
		case strings.Contains(link, "invalid"):
			failures++
		default:
			// A URL: the real server downloads the file in the background
			// and reports it as pending. The torrent shows up afterwards.
			hash, _ := s.State["url_hash"].(string)
			if hash == "" {
				hash = "eeee000000000000000000000000000000000001"
			}
			before := len(ids)
			add(hash, "from-url", true)
			if len(ids) > before {
				ids = ids[:before]
				pending++
			}
		}
	}
	for _, data := range c.Files["torrents"] {
		info, err := torrentfile.Parse(data)
		if err != nil {
			return http.StatusUnsupportedMediaType, "Error: 'file' is not a valid torrent file."
		}
		add(info.ID, info.Name, true)
	}
	if len(ids) == 0 && pending == 0 {
		if !s.versionAtLeast(5, 2) {
			return 200, "Fails."
		}
		return http.StatusConflict, "Conflict"
	}
	if !s.versionAtLeast(5, 2) {
		return 200, "Ok."
	}
	if ids == nil {
		ids = []string{}
	}
	status := 200
	if pending > 0 {
		status = http.StatusAccepted
	}
	return status, map[string]any{"added_torrent_ids": ids, "success_count": len(ids), "failure_count": failures, "pending_count": pending}
}
