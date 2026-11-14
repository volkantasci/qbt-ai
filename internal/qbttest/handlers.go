package qbttest

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

func registerDefaults(s *Server) {
	h := s.handlers
	h["app/version"] = func(s *Server, c *Call) (int, any) { return 200, s.AppVersion }
	h["app/webapiVersion"] = func(s *Server, c *Call) (int, any) { return 200, s.WebAPIVersion }
	h["sync/maindata"] = handleMainData
	h["torrents/info"] = handleTorrentsInfo
	h["torrents/count"] = func(s *Server, c *Call) (int, any) { return 200, strconv.Itoa(len(s.Torrents)) }
	h["torrents/properties"] = handleProperties
	h["torrents/trackers"] = handleTrackers
	h["torrents/categories"] = func(s *Server, c *Call) (int, any) { return 200, s.Categories }
	h["torrents/tags"] = func(s *Server, c *Call) (int, any) { return 200, s.Tags }
	registerTorrentHandlers(s)
	registerAppHandlers(s)
	registerOtherHandlers(s)
}

// StateMatches reports whether a qBittorrent state name belongs to a
// torrents/info filter group, following TorrentFilter in the server source.
func StateMatches(filter, state string, speed float64) bool {
	up := strings.HasSuffix(state, "UP") || state == "uploading"
	stopped := state == "stoppedDL" || state == "stoppedUP"
	switch filter {
	case "", "all":
		return true
	case "downloading":
		return !up && state != "error" && state != "missingFiles" && state != "moving" && state != "checkingResumeData"
	case "seeding":
		return up && state != "stoppedUP"
	case "completed":
		return up
	case "stopped":
		return stopped
	case "running":
		return !stopped
	case "active":
		return speed > 0
	case "inactive":
		return speed == 0
	case "stalled":
		return state == "stalledUP" || state == "stalledDL"
	case "stalled_uploading":
		return state == "stalledUP"
	case "stalled_downloading":
		return state == "stalledDL"
	case "checking":
		return strings.HasPrefix(state, "checking")
	case "moving":
		return state == "moving"
	case "errored":
		return state == "error" || state == "missingFiles"
	}
	return false
}

func num(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}

func handleTorrentsInfo(s *Server, c *Call) (int, any) {
	filter := c.Params.Get("filter")
	hashes := map[string]bool{}
	for _, h := range strings.Split(c.Params.Get("hashes"), "|") {
		if h != "" {
			hashes[h] = true
		}
	}
	out := []map[string]any{}
	for _, t := range s.Torrents {
		state, _ := t["state"].(string)
		if !StateMatches(filter, state, num(t["dlspeed"])+num(t["upspeed"])) {
			continue
		}
		if c.Params.Has("category") && t["category"] != c.Params.Get("category") {
			continue
		}
		if c.Params.Has("tag") {
			tags := splitTags(t["tags"])
			want := c.Params.Get("tag")
			if (want == "" && len(tags) > 0) || (want != "" && !containsStr(tags, want)) {
				continue
			}
		}
		if len(hashes) > 0 && !hashes[t["hash"].(string)] {
			continue
		}
		out = append(out, t)
	}
	return 200, out
}

func handleMainData(s *Server, c *Call) (int, any) {
	// Snapshot the torrents as plain JSON so that later changes to the live
	// objects can be diffed against it.
	current := map[string]map[string]any{}
	for _, t := range s.Torrents {
		raw, _ := json.Marshal(t)
		var copyOf map[string]any
		_ = json.Unmarshal(raw, &copyOf)
		for k := range copyOf {
			if strings.HasPrefix(k, "_") {
				delete(copyOf, k)
			}
		}
		current[t["hash"].(string)] = copyOf
	}
	paused, _ := s.State["session_paused"].(bool)
	alt, _ := s.State["alt_speed"].(bool)
	state := map[string]any{
		"alltime_dl": 7075, "alltime_ul": 12099, "connection_status": "connected", "dht_nodes": 0,
		"dl_info_data": 0, "dl_info_speed": 0, "dl_rate_limit": num(s.Prefs["dl_limit"]),
		"free_space_on_disk": 12065460224, "global_ratio": "1.71", "queueing": true,
		"refresh_interval": 1500, "session_state": paused, "total_peer_connections": 0,
		"total_wasted_session": 0, "up_info_data": 0, "up_info_speed": 0,
		"up_rate_limit": num(s.Prefs["up_limit"]), "use_alt_speed_limits": alt,
		"last_external_address_v4": "", "last_external_address_v6": "",
	}
	if !s.versionAtLeast(5, 3) {
		delete(state, "session_state")
	}

	// What was last sent is remembered per login session, as in the real
	// server: a new session always gets a full snapshot.
	key := "@" + c.Session
	previous, _ := s.State["md_snapshot"+key].(map[string]map[string]any)
	prevState, _ := s.State["md_state"+key].(map[string]any)
	prevTags, _ := s.State["md_tags"+key].([]string)
	lastRID, _ := s.State["md_rid"+key].(int)
	rid := asInt(c.Params.Get("rid")).(int)
	delta := previous != nil && rid > 0 && rid == lastRID
	lastRID++
	s.State["md_rid"+key] = lastRID
	s.State["md_snapshot"+key], s.State["md_state"+key] = current, state
	s.State["md_tags"+key] = append([]string{}, s.Tags...)

	if !delta {
		return 200, map[string]any{
			"rid": lastRID, "full_update": true, "torrents": current,
			"categories": s.Categories, "tags": s.Tags, "server_state": state,
		}
	}
	out := map[string]any{"rid": lastRID}
	changed := map[string]map[string]any{}
	for hash, now := range current {
		before, existed := previous[hash]
		if !existed {
			changed[hash] = now
			continue
		}
		diff := map[string]any{}
		for k, v := range now {
			a, _ := json.Marshal(v)
			b, _ := json.Marshal(before[k])
			if string(a) != string(b) {
				diff[k] = v
			}
		}
		if len(diff) > 0 {
			changed[hash] = diff
		}
	}
	if len(changed) > 0 {
		out["torrents"] = changed
	}
	var removed []string
	for hash := range previous {
		if _, still := current[hash]; !still {
			removed = append(removed, hash)
		}
	}
	if len(removed) > 0 {
		sort.Strings(removed)
		out["torrents_removed"] = removed
	}
	var addedTags, removedTags []string
	for _, t := range s.Tags {
		if !containsStr(prevTags, t) {
			addedTags = append(addedTags, t)
		}
	}
	for _, t := range prevTags {
		if !containsStr(s.Tags, t) {
			removedTags = append(removedTags, t)
		}
	}
	if len(addedTags) > 0 {
		out["tags"] = addedTags
	}
	if len(removedTags) > 0 {
		out["tags_removed"] = removedTags
	}
	stateDiff := map[string]any{}
	for k, v := range state {
		a, _ := json.Marshal(v)
		b, _ := json.Marshal(prevState[k])
		if string(a) != string(b) {
			stateDiff[k] = v
		}
	}
	if len(stateDiff) > 0 {
		out["server_state"] = stateDiff
	}
	return 200, out
}

func (s *Server) versionAtLeast(major, minor int) bool {
	v := strings.TrimPrefix(s.AppVersion, "v")
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return true
	}
	ma, _ := strconv.Atoi(parts[0])
	mi, _ := strconv.Atoi(parts[1])
	return ma > major || (ma == major && mi >= minor)
}

func handleProperties(s *Server, c *Call) (int, any) {
	t := s.Torrent(c.Params.Get("hash"))
	if t == nil {
		return http.StatusNotFound, "Not Found"
	}
	return 200, map[string]any{
		"addition_date": t["added_on"], "completion_date": t["completion_on"], "created_by": t["created_by"],
		"creation_date": t["creation_date"], "dl_limit": -1, "dl_speed": t["dlspeed"], "dl_speed_avg": 1000,
		"eta": t["eta"], "nb_connections": 0, "nb_connections_limit": 100, "peers": 0, "peers_total": 1,
		"piece_size": t["piece_size"], "pieces_have": t["pieces_have"], "pieces_num": t["pieces_num"],
		"save_path": t["save_path"], "seeding_time": t["seeding_time"], "seeds": 0, "seeds_total": 3,
		"share_ratio": t["ratio"], "time_elapsed": t["time_active"], "total_downloaded": t["downloaded"],
		"total_size": t["total_size"], "total_uploaded": t["uploaded"], "total_wasted": 0, "up_limit": -1,
		"up_speed": t["upspeed"], "up_speed_avg": 500, "comment": t["comment"], "hash": t["hash"], "name": t["name"],
	}
}

func handleTrackers(s *Server, c *Call) (int, any) {
	t := s.Torrent(c.Params.Get("hash"))
	if t == nil {
		return http.StatusNotFound, "Not Found"
	}
	out := []map[string]any{
		{"msg": "", "num_downloaded": 0, "num_leeches": 0, "num_peers": 0, "num_seeds": 0, "status": 0, "tier": -1, "url": "** [DHT] **"},
		{"msg": "", "num_downloaded": 0, "num_leeches": 0, "num_peers": 0, "num_seeds": 0, "status": 0, "tier": -1, "url": "** [PeX] **"},
		{"msg": "", "num_downloaded": 0, "num_leeches": 0, "num_peers": 0, "num_seeds": 0, "status": 0, "tier": -1, "url": "** [LSD] **"},
	}
	if extra, ok := t["_trackers"].([]map[string]any); ok {
		out = append(out, extra...)
	}
	return 200, out
}
