package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/model"
	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbttest"
)

const feedURL = "http://feeds.invalid/linux.xml"

func withFeed(t *testing.T, s *qbttest.Server) []string {
	s.AddFeed("Linux", feedURL)
	return nil
}

func withRule(t *testing.T, s *qbttest.Server) []string {
	withFeed(t, s)
	s.Lock()
	rules, _ := s.State["rules"].(map[string]map[string]any)
	if rules == nil {
		rules = map[string]map[string]any{}
		s.State["rules"] = rules
	}
	rules["ubuntu"] = map[string]any{
		"enabled": true, "mustContain": "Ubuntu", "mustNotContain": "", "useRegex": false, "episodeFilter": "",
		"smartFilter": false, "affectedFeeds": []any{feedURL}, "ignoreDays": 0, "lastMatch": "13 Nov 2026 10:00:00 +0000",
		"addPaused": nil, "assignedCategory": "linux", "savePath": "", "priority": 0, "previouslyMatchedEpisodes": []any{},
		"torrentParams": map[string]any{"category": "linux", "save_path": "", "tags": []any{"rss"}},
	}
	s.Unlock()
	return nil
}

func withPlugin(t *testing.T, s *qbttest.Server) []string {
	s.AddPlugin("testengine", true)
	return nil
}

func withJob(t *testing.T, s *qbttest.Server) []string {
	withPlugin(t, s)
	s.Lock()
	s.Unlock()
	r := run(t, s, "search", "start", "debian")
	return []string{itoa(int(r.ok()["jobs"].([]any)[0].(map[string]any)["id"].(float64)))}
}

func withTask(t *testing.T, s *qbttest.Server) []string {
	r := run(t, s, "creator", "add", "/downloads/alpha")
	return []string{r.ok()["result"].(map[string]any)["task_id"].(string)}
}

func rulesFile(t *testing.T, s *qbttest.Server) []string {
	withRule(t, s)
	p := filepath.Join(t.TempDir(), "rules.json")
	os.WriteFile(p, []byte(`{"ubuntu":{"enabled":true,"mustContain":"Ubuntu LTS"},"fresh":{"enabled":false,"mustContain":"x"}}`), 0o600)
	return []string{"--file", p}
}

var _ = cases("rss list", contractCase{}, contractCase{args: []string{"--with-articles"}, setup: func(t *testing.T, s *qbttest.Server) []string {
	withFeed(t, s)
	run(t, s, "rss", "folder", "add", "Shows").ok()
	return nil
}})
var _ = cases("rss feed add", contractCase{args: []string{feedURL, "--path", "Linux", "--refresh-interval", "600"}})
var _ = cases("rss feed set-url", contractCase{args: []string{"Linux", "http://feeds.invalid/new.xml"}, setup: withFeed})
var _ = cases("rss feed set-interval", contractCase{args: []string{"Linux", "900"}, setup: withFeed})
var _ = cases("rss folder add", contractCase{args: []string{"Shows"}})
var _ = cases("rss move", contractCase{args: []string{"Linux", "Distros"}, setup: withFeed})
var _ = cases("rss remove", contractCase{args: []string{"Linux", "--yes"}, setup: withFeed})
var _ = cases("rss refresh", contractCase{args: []string{"Linux"}, setup: withFeed})
var _ = cases("rss mark-read", contractCase{args: []string{"Linux", "--article", "guid-1"}, setup: withFeed})
var _ = cases("rss rule list", contractCase{}, contractCase{setup: withRule})
var _ = cases("rss rule set", contractCase{args: []string{"debian", "--must-contain", "Debian", "--feed", "Linux", "--category", "linux", "--tags", "a,b", "--add-stopped", "true"}, setup: withFeed})
var _ = cases("rss rule rename", contractCase{args: []string{"ubuntu", "ubuntu-lts"}, setup: withRule})
var _ = cases("rss rule clone", contractCase{args: []string{"ubuntu", "ubuntu-copy"}, setup: withRule})
var _ = cases("rss rule remove", contractCase{args: []string{"ubuntu", "--yes"}, setup: withRule})
var _ = cases("rss rule matches", contractCase{args: []string{"ubuntu"}, setup: withRule})
var _ = cases("rss rule export", contractCase{setup: func(t *testing.T, s *qbttest.Server) []string {
	withRule(t, s)
	return []string{"--output", filepath.Join(t.TempDir(), "rules.json")}
}})
var _ = cases("rss rule import", contractCase{args: []string{"--yes"}, setup: rulesFile})
var _ = cases("search run", contractCase{args: []string{"ubuntu"}, setup: withPlugin})
var _ = cases("search start", contractCase{args: []string{"ubuntu"}, setup: withPlugin})
var _ = cases("search status", contractCase{}, contractCase{setup: withJob})
var _ = cases("search results", contractCase{setup: withJob})
var _ = cases("search stop", contractCase{setup: withJob})
var _ = cases("search delete", contractCase{setup: withJob})
var _ = cases("search download", contractCase{args: []string{"http://site.invalid/details/1", "--plugin", "testengine"}, setup: withPlugin})
var _ = cases("search plugin list", contractCase{}, contractCase{setup: withPlugin})
var _ = cases("search plugin install", contractCase{args: []string{"https://plugins.invalid/example.py"}})
var _ = cases("search plugin uninstall", contractCase{args: []string{"testengine", "--yes"}, setup: withPlugin})
var _ = cases("search plugin enable", contractCase{args: []string{"testengine"}, setup: withPlugin})
var _ = cases("search plugin disable", contractCase{args: []string{"testengine"}, setup: withPlugin})
var _ = cases("search plugin update", contractCase{})
var _ = cases("log main", contractCase{}, contractCase{args: []string{"--levels", "warning,critical", "--since-id", "1"}})
var _ = cases("log peers", contractCase{})
var _ = cases("sync maindata", contractCase{})
var _ = cases("sync peers", contractCase{args: []string{hAlpha}})
var _ = cases("creator add", contractCase{args: []string{"/downloads/alpha", "--private", "--tracker", "http://t.invalid/announce", "--comment", "c"}})
var _ = cases("creator status", contractCase{}, contractCase{setup: withTask})
var _ = cases("creator download", contractCase{setup: func(t *testing.T, s *qbttest.Server) []string {
	return append(withTask(t, s), "--output", filepath.Join(t.TempDir(), "c.torrent"))
}})
var _ = cases("creator delete", contractCase{setup: withTask})

func TestRSSTreeIsFlattenedWithPaths(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "rss", "folder", "add", "Shows").ok()
	run(t, srv, "rss", "feed", "add", feedURL, "--path", `Shows\Linux`).ok()
	run(t, srv, "rss", "feed", "add", "http://feeds.invalid/other.xml").ok()

	doc := run(t, srv, "rss", "list").ok()
	items := doc["items"].([]any)
	var paths []string
	for _, it := range items {
		paths = append(paths, it.(map[string]any)["path"].(string)+":"+it.(map[string]any)["type"].(string))
	}
	if !eq(paths, []string{"Shows:folder", `Shows\Linux:feed`, "http://feeds.invalid/other.xml:feed"}) {
		t.Errorf("flattened tree: %v", paths)
	}
	if doc["processing_enabled"] != false || doc["auto_downloading_enabled"] != false {
		t.Errorf("the RSS switches from the preferences must be reported: %v", doc)
	}
	feed := items[1].(map[string]any)
	if feed["url"] != feedURL || feed["articles"] != nil || feed["article_count"] != nil {
		t.Errorf("without --with-articles a feed carries no article data: %v", feed)
	}

	doc = run(t, srv, "rss", "list", "--with-articles").ok()
	feed = doc["items"].([]any)[1].(map[string]any)
	arts := feed["articles"].([]any)
	a0, a1 := arts[0].(map[string]any), arts[1].(map[string]any)
	if feed["article_count"].(float64) != 2 || feed["unread_count"].(float64) != 2 || feed["has_error"] != false || feed["title"] != "Test Feed" {
		t.Errorf("feed: %v", feed)
	}
	if a0["published_at"] != "2026-11-13T10:00:00Z" || a0["torrent_url"] != feedURL+"/a.torrent" || a0["is_read"] != false {
		t.Errorf("article dates must be RFC 3339: %v", a0)
	}
	if a1["link"] != nil || !strings.HasPrefix(a1["torrent_url"].(string), "magnet:") {
		t.Errorf("article without a link: %v", a1)
	}

	run(t, srv, "rss", "mark-read", `Shows\Linux`, "--article", "guid-1").ok()
	feed = run(t, srv, "rss", "list", "--with-articles").ok()["items"].([]any)[1].(map[string]any)
	if feed["unread_count"].(float64) != 1 || feed["articles"].([]any)[0].(map[string]any)["is_read"] != true {
		t.Errorf("after mark-read: %v", feed)
	}
}

func TestRSSCommandsValidatePathsTheAPIIgnores(t *testing.T) {
	srv := fixture(t)
	withFeed(t, srv)
	// refreshItem and markAsRead answer 200 for a path that does not exist.
	for _, cmd := range [][]string{{"rss", "refresh", "Linx"}, {"rss", "mark-read", "Linx"}, {"rss", "remove", "Linx", "--yes"}, {"rss", "move", "Linx", "X"}} {
		e := run(t, srv, cmd...).fails(output.CodeNotFound)
		if !eq(strs(details(e)["paths"]), []string{"Linux"}) {
			t.Errorf("%v: details.paths = %v", cmd, details(e)["paths"])
		}
	}
	noMutations(t, srv, "RSS commands on an unknown path")
	run(t, srv, "rss", "folder", "add", "Shows").ok()
	run(t, srv, "rss", "feed", "set-url", "Shows", "http://x.invalid/f").fails(output.CodeInvalidArgument)

	e := run(t, srv, "rss", "feed", "add", feedURL, "--path", "Again").fails(output.CodeConflict)
	if !strings.Contains(e["message"].(string), "already exists") {
		t.Errorf("the server's specific reason must be the message: %v", e["message"])
	}
	run(t, srv, "rss", "feed", "add", "ftp://x/feed").fails(output.CodeInvalidArgument)
	run(t, srv, "rss", "feed", "add", "http://z.invalid/f", "--path", `NoSuchFolder\Feed`).fails(output.CodeConflict)

	// Removing a folder lists everything inside it.
	run(t, srv, "rss", "move", "Linux", `Shows\Linux`).ok()
	e = run(t, srv, "rss", "remove", "Shows").fails(output.CodeConfirmationRequired)
	if !eq(strs(details(e)["items"]), []string{"Shows", `Shows\Linux`}) {
		t.Errorf("a folder removal must list its contents: %v", details(e))
	}
	run(t, srv, "rss", "remove", "Shows", "--yes").ok()
	if n := run(t, srv, "rss", "list").ok()["count"].(float64); n != 0 {
		t.Errorf("%v items left", n)
	}

	srv.AppVersion = "v5.1.4"
	withFeed(t, srv)
	run(t, srv, "rss", "feed", "set-interval", "Linux", "600").fails(output.CodeUnsupported)
	run(t, srv, "rss", "feed", "add", "http://y.invalid/f", "--refresh-interval", "600").fails(output.CodeUnsupported)
	run(t, srv, "rss", "rule", "export", "--output", filepath.Join(t.TempDir(), "r.json")).fails(output.CodeUnsupported)
}

func TestRSSRuleSetCreatesAndMerges(t *testing.T) {
	srv := fixture(t)
	withFeed(t, srv)
	run(t, srv, "rss", "rule", "set", "ubuntu").fails(output.CodeInvalidArgument)
	e := run(t, srv, "rss", "rule", "set", "ubuntu", "--must-contain", "Ubuntu").fails(output.CodeInvalidArgument)
	if !strings.Contains(e["message"].(string), "never match") {
		t.Errorf("a new rule without feeds must be refused with the reason: %v", e["message"])
	}
	e = run(t, srv, "rss", "rule", "set", "ubuntu", "--must-contain", "Ubuntu", "--feed", "Linx").fails(output.CodeNotFound)
	if !eq(strs(details(e)["feeds"]), []string{"Linux"}) {
		t.Errorf("details.feeds: %v", details(e))
	}
	noMutations(t, srv, "an invalid rule")

	doc := run(t, srv, "rss", "rule", "set", "ubuntu", "--must-contain", "Ubuntu*amd64", "--feed", "Linux", "--category", "linux", "--tags", "rss,auto", "--add-stopped", "true", "--save-path", "/downloads/linux").ok()
	if doc["params"].(map[string]any)["created"] != true {
		t.Errorf("params: %v", doc["params"])
	}
	var def map[string]any
	json.Unmarshal([]byte(srv.Calls("rss/setRule")[0].Params.Get("ruleDef")), &def)
	tp := def["torrentParams"].(map[string]any)
	if def["mustContain"] != "Ubuntu*amd64" || def["enabled"] != true || def["affectedFeeds"].([]any)[0] != feedURL ||
		def["assignedCategory"] != "linux" || tp["category"] != "linux" || tp["stopped"] != true || def["addPaused"] != true ||
		tp["save_path"] != "/downloads/linux" || tp["use_auto_tmm"] != false || len(tp["tags"].([]any)) != 2 {
		t.Errorf("rule definition sent: %v", def)
	}

	// Changing one property keeps the rest.
	doc = run(t, srv, "rss", "rule", "set", "ubuntu", "--enabled", "false").ok()
	if doc["params"].(map[string]any)["created"] != false {
		t.Errorf("params: %v", doc["params"])
	}
	rule := run(t, srv, "rss", "rule", "list").ok()["rules"].([]any)[0].(map[string]any)
	if rule["enabled"] != false || rule["must_contain"] != "Ubuntu*amd64" || rule["category"] != "linux" || rule["add_stopped"] != true ||
		!eq(strs(rule["affected_feeds"]), []string{feedURL}) || !eq(strs(rule["tags"]), []string{"rss", "auto"}) || rule["save_path"] != "/downloads/linux" {
		t.Errorf("rule after a partial update: %v", rule)
	}

	matches := run(t, srv, "rss", "rule", "matches", "ubuntu").ok()
	if matches["count"].(float64) != 1 || matches["feeds"].([]any)[0].(map[string]any)["feed"] != "Linux" {
		t.Errorf("matches: %v", matches)
	}
}

func TestRSSRuleNamesAreValidated(t *testing.T) {
	srv := fixture(t)
	withRule(t, srv)
	// renameRule, cloneRule and removeRule answer 200 for unknown names.
	for _, cmd := range [][]string{
		{"rss", "rule", "rename", "ubunto", "x"}, {"rss", "rule", "clone", "ubunto", "x"},
		{"rss", "rule", "remove", "ubunto", "--yes"}, {"rss", "rule", "matches", "ubunto"},
	} {
		e := run(t, srv, cmd...).fails(output.CodeNotFound)
		if !eq(strs(details(e)["rules"]), []string{"ubuntu"}) {
			t.Errorf("%v: details.rules = %v", cmd, details(e)["rules"])
		}
	}
	noMutations(t, srv, "rule commands on an unknown rule")
	run(t, srv, "rss", "rule", "clone", "ubuntu", "copy").ok()
	run(t, srv, "rss", "rule", "rename", "copy", "ubuntu").fails(output.CodeConflict)
	run(t, srv, "rss", "rule", "remove", "ubuntu").fails(output.CodeConfirmationRequired)

	// Import shows which rules it would overwrite.
	args := rulesFile(t, srv)
	e := run(t, srv, append([]string{"rss", "rule", "import"}, args...)...).fails(output.CodeConfirmationRequired)
	if !eq(strs(details(e)["items"]), []string{"fresh", "ubuntu"}) || !eq(strs(details(e)["params"].(map[string]any)["overwritten"]), []string{"ubuntu"}) {
		t.Errorf("import confirmation: %v", details(e))
	}
	run(t, srv, append([]string{"rss", "rule", "import", "--yes"}, args...)...).ok()
	if len(srv.Calls("rss/importRules")[0].Files) != 1 {
		t.Error("the rules must be uploaded as one file part")
	}
	out := filepath.Join(t.TempDir(), "exp.json")
	run(t, srv, "rss", "rule", "export", "--output", out).ok()
	data, _ := os.ReadFile(out)
	var exported map[string]any
	if err := json.Unmarshal(data, &exported); err != nil || exported["fresh"] == nil {
		t.Errorf("exported rules: %v %s", err, data)
	}
}

func TestSearchRunWaitsSortsAndCleansUp(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	withPlugin(t, srv)
	srv.Lock()
	srv.State["search_polls"] = 3 // finishes on the 4th poll
	srv.Unlock()
	doc := run(t, srv, "search", "run", "ubuntu", "--limit", "3").ok()
	results := doc["results"].([]any)
	r0 := results[0].(map[string]any)
	if doc["status"] != "stopped" || doc["total"].(float64) != 4 || doc["count"].(float64) != 3 || doc["id"] != nil {
		t.Errorf("result envelope: %v", doc)
	}
	if r0["seeders"].(float64) != 20 || r0["name"] != "ubuntu result 2" || r0["size"].(float64) != 3000 || r0["published_at"] != "2026-11-13T20:00:00Z" {
		t.Errorf("results must be sorted by seeders, best first: %v", r0)
	}
	if len(srv.Calls("search/results")) < 4 {
		t.Error("search run should have polled until the job stopped")
	}
	if len(srv.Calls("search/delete")) != 1 {
		t.Error("search run must delete its job")
	}
	if jobs := run(t, srv, "search", "status").ok(); jobs["count"].(float64) != 0 {
		t.Errorf("jobs left behind: %v", jobs)
	}

	// Unknown values become null, not -1.
	all := run(t, srv, "search", "run", "ubuntu", "--limit", "0", "--sort", "name").ok()["results"].([]any)
	last := all[len(all)-1].(map[string]any)
	if last["size"] != nil || last["seeders"] != nil || last["published_at"] != nil || last["description_url"] != nil {
		t.Errorf("unknown size, seeders and date must be null: %v", last)
	}
	if got := srv.Calls("search/start")[0].Params; got.Get("plugins") != "enabled" || got.Get("category") != "all" {
		t.Errorf("start request: %v", got)
	}
}

func TestSearchRunTimeoutCarriesPartialResults(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	withPlugin(t, srv)
	srv.Lock()
	srv.State["search_polls"] = -1 // never finishes
	srv.Unlock()
	e := run(t, srv, "search", "run", "ubuntu", "--timeout", "3").fails(output.CodeTimeout)
	if len(details(e)["results"].([]any)) != 4 {
		t.Errorf("the partial results must be in details: %v", details(e))
	}
	if len(srv.Calls("search/stop")) != 1 || len(srv.Calls("search/delete")) != 1 {
		t.Error("a timed-out search must be stopped and deleted")
	}
}

func TestSearchWithoutPluginsExplainsItself(t *testing.T) {
	srv := fixture(t)
	e := run(t, srv, "search", "run", "ubuntu").fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "search plugin install") {
		t.Errorf("hint: %v", e["hint"])
	}
	if len(srv.Calls("search/start")) != 0 {
		t.Error("no search should be started without plugins")
	}
	srv.AddPlugin("testengine", false)
	e = run(t, srv, "search", "run", "ubuntu").fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "search plugin enable") {
		t.Errorf("hint: %v", e["hint"])
	}
	run(t, srv, "search", "run", "ubuntu", "--plugins", "all").ok()
	run(t, srv, "search", "run", "ubuntu", "--plugins", "nosuch").fails(output.CodeNotFound)
	run(t, srv, "search", "run", "   ").fails(output.CodeInvalidArgument)
	run(t, srv, "search", "run", "x", "--sort", "luck").fails(output.CodeInvalidArgument)
}

func TestSearchJobAndPluginCommands(t *testing.T) {
	srv := fixture(t)
	withPlugin(t, srv)
	id := itoa(int(run(t, srv, "search", "start", "debian").ok()["jobs"].([]any)[0].(map[string]any)["id"].(float64)))
	page := run(t, srv, "search", "results", id, "--limit", "1", "--offset", "1").ok()
	if page["count"].(float64) != 1 || page["offset"].(float64) != 1 || page["total"].(float64) != 4 || page["id"].(float64) != 1 {
		t.Errorf("page: %v", page)
	}
	run(t, srv, "search", "results", id, "--offset", "99").fails(output.CodeConflict)
	run(t, srv, "search", "results", "abc").fails(output.CodeInvalidArgument)
	run(t, srv, "search", "stop", id).ok()
	run(t, srv, "search", "delete", id).ok()
	e := run(t, srv, "search", "delete", id).fails(output.CodeNotFound)
	if !strings.Contains(e["hint"].(string), "search status") {
		t.Errorf("hint: %v", e["hint"])
	}
	run(t, srv, "search", "status", "77").fails(output.CodeNotFound)

	run(t, srv, "search", "download", "http://x.invalid/1").fails(output.CodeInvalidArgument)
	run(t, srv, "search", "download", "http://x.invalid/1", "--plugin", "nosuch").fails(output.CodeNotFound)
	run(t, srv, "search", "plugin", "disable", "testengine").ok()
	if c := srv.Calls("search/enablePlugin")[0].Params; c.Get("names") != "testengine" || c.Get("enable") != "false" {
		t.Errorf("enablePlugin: %v", c)
	}
	if p := run(t, srv, "search", "plugin", "list").ok()["plugins"].([]any)[0].(map[string]any); p["enabled"] != false || p["full_name"] != "testengine engine" || len(p["categories"].([]any)) != 2 {
		t.Errorf("plugin: %v", p)
	}
	run(t, srv, "search", "plugin", "enable", "nosuch").fails(output.CodeNotFound)
	run(t, srv, "search", "plugin", "uninstall", "testengine").fails(output.CodeConfirmationRequired)
	run(t, srv, "search", "plugin", "uninstall", "testengine", "--yes").ok()
	if n := run(t, srv, "search", "plugin", "list").ok()["count"].(float64); n != 0 {
		t.Errorf("%v plugins left", n)
	}
}

func TestLogFilters(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "log", "main").ok()
	entries := doc["entries"].([]any)
	if doc["count"].(float64) != 4 || doc["last_id"].(float64) != 4 || entries[0].(map[string]any)["level"] != "normal" ||
		entries[3].(map[string]any)["level"] != "critical" || entries[0].(map[string]any)["at"] != "2026-11-13T23:38:17Z" {
		t.Errorf("log: %v", doc)
	}
	doc = run(t, srv, "log", "main", "--levels", "warning,critical").ok()
	if doc["count"].(float64) != 2 {
		t.Errorf("--levels: %v", doc)
	}
	p := srv.Calls("log/main")[1].Params
	if p.Get("normal") != "false" || p.Get("info") != "false" || p.Get("warning") != "true" || p.Get("critical") != "true" {
		t.Errorf("level parameters: %v", p)
	}
	doc = run(t, srv, "log", "main", "--since-id", "3").ok()
	if doc["count"].(float64) != 1 || doc["entries"].([]any)[0].(map[string]any)["id"].(float64) != 4 {
		t.Errorf("--since-id: %v", doc)
	}
	doc = run(t, srv, "log", "main", "--limit", "1").ok()
	if doc["count"].(float64) != 1 || doc["entries"].([]any)[0].(map[string]any)["id"].(float64) != 4 {
		t.Errorf("--limit keeps the newest entries: %v", doc)
	}
	if doc := run(t, srv, "log", "main", "--since-id", "99").ok(); doc["last_id"] != nil || doc["count"].(float64) != 0 {
		t.Errorf("an empty log: %v", doc)
	}
	run(t, srv, "log", "main", "--levels", "loud").fails(output.CodeInvalidArgument)
	if pl := run(t, srv, "log", "peers").ok(); pl["entries"].([]any)[0].(map[string]any)["blocked"] != true {
		t.Errorf("peer log: %v", pl)
	}
}

func TestSyncMaindataDeltasUseOutputNames(t *testing.T) {
	srv := fixture(t)
	full := run(t, srv, "sync", "maindata").ok()
	if full["full_update"] != true || len(full["torrents"].(map[string]any)) != 6 {
		t.Fatalf("full snapshot: %v", full["full_update"])
	}
	alpha := full["torrents"].(map[string]any)[hAlpha].(map[string]any)
	if alpha["added_at"] != "2026-11-13T23:46:25Z" || alpha["eta_seconds"] != nil || alpha["ratio_limit_mode"] != "global" || alpha["dl_speed"].(float64) != 0 {
		t.Errorf("a full snapshot uses the Torrent definition's names and units: %v", alpha)
	}
	if _, raw := alpha["dlspeed"]; raw {
		t.Error("raw API names leaked into the output")
	}
	state := full["server_state"].(map[string]any)
	if state["free_space"].(float64) != 12065460224 || state["dl_limit"] != nil || state["global_ratio"].(float64) != 1.71 || state["alt_speed_enabled"] != false {
		t.Errorf("server_state: %v", state)
	}

	// Change a few things, then ask for the delta.
	srv.Lock()
	beta := srv.Torrent(hBeta)
	beta["dlspeed"], beta["eta"], beta["progress"], beta["ratio_limit"] = 99000, 8640000, 0.75, 1.5
	srv.Torrents = srv.Torrents[:5] // twin two disappears
	srv.Prefs["dl_limit"] = 5000
	srv.Unlock()
	rid := itoa(int(full["rid"].(float64)))
	delta := run(t, srv, "sync", "maindata", "--rid", rid).ok()
	if delta["full_update"] != false {
		t.Fatalf("want a delta: %v", delta)
	}
	changed := delta["torrents"].(map[string]any)
	if len(changed) != 1 {
		t.Fatalf("only the changed torrent belongs in a delta, got %d", len(changed))
	}
	b := changed[hBeta].(map[string]any)
	want := map[string]any{"dl_speed": 99000.0, "eta_seconds": nil, "progress": 0.75, "ratio_limit": 1.5, "ratio_limit_mode": "custom"}
	if len(b) != len(want) {
		t.Errorf("a delta must carry only the properties that changed: %v", b)
	}
	for k, v := range want {
		if got, ok := b[k]; !ok || got != v {
			t.Errorf("delta %s = %v (present %v), want %v", k, got, ok, v)
		}
	}
	if !eq(strs(delta["torrents_removed"]), []string{hTwin2}) {
		t.Errorf("torrents_removed: %v", delta["torrents_removed"])
	}
	if st := delta["server_state"].(map[string]any); len(st) != 1 || st["dl_limit"].(float64) != 5000 {
		t.Errorf("server_state delta: %v", st)
	}
	// Arrays are present even when nothing was removed.
	if delta["tags_removed"] == nil || delta["categories_removed"] == nil {
		t.Errorf("removed lists must be arrays, never null: %v", delta)
	}
	run(t, srv, "sync", "maindata", "--rid", "-1").fails(output.CodeInvalidArgument)
}

func TestPartialTorrentOnlyEmitsDerivableFields(t *testing.T) {
	got := model.PartialTorrent("abc", json.RawMessage(`{"state":"stalledUP","seeding_time_limit":90,"tags":"a, b","category":"x"}`))
	want := map[string]any{"state": "stalledUP", "seeding_time_limit_seconds": 5400.0, "seeding_time_limit_mode": "custom", "category": "x"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if tags, _ := got["tags"].([]any); len(tags) != 2 {
		t.Errorf("tags = %v", got["tags"])
	}
	if len(got) != 5 {
		t.Errorf("unexpected extra fields: %v", got)
	}
}

func TestCreatorTasks(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "creator", "add", "relative/path").fails(output.CodeInvalidArgument)
	doc := run(t, srv, "creator", "add", "/downloads/alpha", "--format", "v2", "--tracker", "http://a.invalid/x", "--tracker", "http://b.invalid/x", "--start-seeding", "true", "--piece-size", "65536").ok()
	id := doc["result"].(map[string]any)["task_id"].(string)
	p := srv.Calls("torrentcreator/addTask")[0].Params
	if p.Get("sourcePath") != "/downloads/alpha" || p.Get("format") != "v2" || p.Get("trackers") != "http://a.invalid/x|http://b.invalid/x" || p.Get("startSeeding") != "true" || p.Get("pieceSize") != "65536" {
		t.Errorf("addTask: %v", p)
	}
	task := run(t, srv, "creator", "status", id).ok()["tasks"].([]any)[0].(map[string]any)
	if task["status"] != "finished" || task["format"] != "v2" || task["finished_at"] != "2026-11-13T23:38:22Z" || task["error"] != nil || len(task["web_seeds"].([]any)) != 0 {
		t.Errorf("task: %v", task)
	}
	bad := run(t, srv, "creator", "add", "/downloads/missing").ok()["result"].(map[string]any)["task_id"].(string)
	failed := run(t, srv, "creator", "status", bad).ok()["tasks"].([]any)[0].(map[string]any)
	if failed["status"] != "failed" || failed["error"] == nil || failed["finished_at"] != nil {
		t.Errorf("failed task: %v", failed)
	}
	e := run(t, srv, "creator", "download", bad, "--output", filepath.Join(t.TempDir(), "x.torrent")).fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "creator status") {
		t.Errorf("hint: %v", e["hint"])
	}
	run(t, srv, "creator", "status", "nope").fails(output.CodeNotFound)
	run(t, srv, "creator", "delete", "nope").fails(output.CodeNotFound)
	run(t, srv, "creator", "add", "/downloads/c").ok()
	e = run(t, srv, "creator", "add", "/downloads/d").fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "creator delete") {
		t.Errorf("hint: %v", e["hint"])
	}
	run(t, srv, "creator", "delete", id).ok()
}

// passwordEnv switches the test to username/password authentication.
func passwordEnv(t *testing.T, srv *qbttest.Server) {
	t.Helper()
	srv.Lock()
	srv.APIKey, srv.Username, srv.Password = "", "admin", "pw"
	srv.Unlock()
	isolate(t)
	t.Setenv("QBT_AI_URL", srv.URL)
	t.Setenv("QBT_AI_USERNAME", "admin")
	t.Setenv("QBT_AI_PASSWORD", "pw")
}

// qBittorrent keeps some state per login session. qbt-ai is stateless with
// password login (it logs in and out within each invocation), so that state
// does not survive between commands. These tests pin down what the tool does
// about it.
func TestStepByStepSearchNeedsAPersistentSession(t *testing.T) {
	srv := fixture(t)
	withPlugin(t, srv)
	passwordEnv(t, srv)

	// Before 5.3 the job would be gone when the command ends: refuse, and
	// point at the command that works.
	srv.AppVersion = "v5.2.4"
	e := runRaw(t, "search", "start", "debian").fails(output.CodeUnsupported)
	if !strings.Contains(e["hint"].(string), "search run") || details(e)["auth_method"] != "password" {
		t.Errorf("error: %v", e)
	}
	if len(srv.Calls("search/start")) != 0 {
		t.Error("the job must not be started when it cannot be followed up")
	}
	// `search run` is one invocation and works everywhere.
	if doc := runRaw(t, "search", "run", "debian").ok(); doc["total"].(float64) != 4 {
		t.Errorf("search run with password login on 5.2: %v", doc)
	}

	// From 5.3 on jobs are shared between sessions.
	srv.AppVersion = "v5.3.0"
	id := itoa(int(runRaw(t, "search", "start", "debian").ok()["jobs"].([]any)[0].(map[string]any)["id"].(float64)))
	runRaw(t, "search", "results", id).ok()
	runRaw(t, "search", "delete", id).ok()
}

func TestStepByStepSearchWorksWithAPIKeyOnOlderServers(t *testing.T) {
	srv := fixture(t)
	withPlugin(t, srv)
	srv.AppVersion = "v5.2.4"
	id := itoa(int(run(t, srv, "search", "start", "debian").ok()["jobs"].([]any)[0].(map[string]any)["id"].(float64)))
	run(t, srv, "search", "status", id).ok()
	run(t, srv, "search", "results", id).ok()
}

func TestSyncDeltasNeedAPIKeyAndSaySo(t *testing.T) {
	srv := fixture(t)
	passwordEnv(t, srv)
	first := runRaw(t, "sync", "maindata")
	if first.stderr != "" {
		t.Errorf("a full snapshot request needs no warning: %s", first.stderr)
	}
	rid := itoa(int(first.ok()["rid"].(float64)))
	second := runRaw(t, "sync", "maindata", "--rid", rid)
	doc := second.ok()
	if doc["full_update"] != true || len(doc["torrents"].(map[string]any)) != 6 {
		t.Errorf("with password login every answer is a complete, correct snapshot: full_update=%v", doc["full_update"])
	}
	if !strings.Contains(second.stderr, "API-key") {
		t.Errorf("the reason must be given on stderr, got %q", second.stderr)
	}
	if err := validator(t).Validate("SyncMainData", []byte(second.stdout)); err != nil {
		t.Error(err)
	}
	peers := runRaw(t, "sync", "peers", hAlpha, "--rid", "3")
	peers.ok()
	if !strings.Contains(peers.stderr, "API-key") {
		t.Errorf("sync peers must warn too: %q", peers.stderr)
	}
}

func TestCreatorTimesOnOlderServers(t *testing.T) {
	srv := fixture(t)
	srv.AppVersion = "v5.2.4"
	id := run(t, srv, "creator", "add", "/downloads/alpha").ok()["result"].(map[string]any)["task_id"].(string)
	task := run(t, srv, "creator", "status", id).ok()["tasks"].([]any)[0].(map[string]any)
	if task["status"] != "finished" || task["added_at"] != nil || task["finished_at"] != nil {
		t.Errorf("zone-less text dates cannot be converted and must be null: %v", task)
	}
}
