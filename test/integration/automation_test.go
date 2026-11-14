//go:build integration

package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

var wwwOnce sync.Once

// www starts a web server inside the qBittorrent container that serves the
// directory /downloads/www, and returns the host path of that directory and
// the URL qBittorrent can reach it at. RSS feeds, .torrent files, and search
// plugins for the tests come from here, so qBittorrent never needs to reach
// anything outside its own container.
func www(t *testing.T) (dir, base string) {
	t.Helper()
	dir = filepath.Join(env.downloads, "www")
	wwwOnce.Do(func() {
		if err := os.MkdirAll(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		_ = os.Chmod(dir, 0o777)
		start := exec.Command(env.runtime, "exec", "-d", env.container, "python3", "-m", "http.server", "8000", "--bind", "127.0.0.1", "--directory", "/downloads/www")
		if out, err := start.CombinedOutput(); err != nil {
			t.Fatalf("cannot start the in-container web server: %v\n%s", err, out)
		}
		deadline := time.Now().Add(20 * time.Second)
		for {
			probe := exec.Command(env.runtime, "exec", env.container, "python3", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8000/', timeout=2)")
			if probe.Run() == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the in-container web server did not come up")
			}
			time.Sleep(300 * time.Millisecond)
		}
	})
	return dir, "http://127.0.0.1:8000"
}

func writeWWW(t *testing.T, name, content string) {
	t.Helper()
	dir, _ := www(t)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o666); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(filepath.Join(dir, name), 0o666)
}

func setPref(t *testing.T, assignments ...string) {
	t.Helper()
	q(t, append(append([]string{"app", "prefs", "set"}, assignments...), "--yes")...).ok()
}

// TestRSSAutomationEndToEnd is the whole workflow an agent would set up:
// subscribe to a feed, write a rule, and let qBittorrent download a matching
// release on its own, all inside the container.
func TestRSSAutomationEndToEnd(t *testing.T) {
	_, base := www(t)
	wanted := newTorrent(t, uniq("rss-wanted"), true)
	data, err := os.ReadFile(wanted.path)
	if err != nil {
		t.Fatal(err)
	}
	writeWWW(t, wanted.name+".torrent", string(data))
	feedFile := uniq("feed") + ".xml"
	writeWWW(t, feedFile, fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Integration Feed</title><link>%[1]s/</link><description>test</description>
<item><title>Wanted Release %[2]s 1080p</title><guid>wanted-%[2]s</guid><pubDate>Fri, 13 Nov 2026 10:00:00 +0000</pubDate>
<enclosure url="%[1]s/%[2]s.torrent" type="application/x-bittorrent" length="%[3]d"/></item>
<item><title>Something Else 720p</title><guid>other-%[2]s</guid><pubDate>Fri, 13 Nov 2026 11:00:00 +0000</pubDate>
<link>magnet:?xt=urn:btih:00000000000000000000000000000000000000ee</link></item>
</channel></rss>`, base, wanted.name, len(data)))
	feedURL := base + "/" + feedFile
	folder, feed, rule, cat := uniq("Folder"), uniq("Feed"), uniq("rule"), uniq("rsscat")
	feedPath := folder + `\` + feed

	prefs := q(t, "app", "prefs", "get", "rss_processing_enabled", "rss_auto_downloading_enabled").ok()["preferences"].(map[string]any)
	t.Cleanup(func() {
		q(t, "rss", "rule", "remove", rule, "--yes")
		q(t, "rss", "remove", folder, "--yes")
		q(t, "category", "remove", cat, "--yes")
		setPref(t, fmt.Sprintf("rss_processing_enabled=%v", prefs["rss_processing_enabled"]), fmt.Sprintf("rss_auto_downloading_enabled=%v", prefs["rss_auto_downloading_enabled"]))
	})
	setPref(t, "rss_processing_enabled=true", "rss_auto_downloading_enabled=true")
	if l := q(t, "rss", "list").ok(); l["processing_enabled"] != true || l["auto_downloading_enabled"] != true {
		t.Fatalf("rss list must reflect the two RSS preferences: %v", l)
	}

	// Feed management.
	q(t, "rss", "folder", "add", folder).ok()
	q(t, "rss", "folder", "add", folder).fails("conflict", 9)
	q(t, "rss", "feed", "add", feedURL, "--path", feed).ok()
	q(t, "rss", "feed", "add", feedURL, "--path", feed+"-again").fails("conflict", 9)
	q(t, "rss", "move", feed, feedPath).ok()
	q(t, "rss", "refresh", feedPath).ok()
	q(t, "rss", "refresh", feedPath+"-typo").fails("not_found", 7)
	var item map[string]any
	eventually(t, "the feed to be fetched and parsed", func() bool {
		for _, it := range q(t, "rss", "list", "--with-articles").ok()["items"].([]any) {
			if m := it.(map[string]any); m["path"] == feedPath {
				item = m
				if m["is_loading"] == true {
					return false // a fetch is in flight; let it finish
				}
				if m["article_count"] == 2.0 && m["has_error"] == false {
					return true
				}
			}
		}
		// The very first fetch can race with the web server; ask again.
		q(t, "rss", "refresh", feedPath)
		return false
	})
	if item["type"] != "feed" || item["url"] != feedURL || item["title"] != "Integration Feed" || item["has_error"] != false || item["unread_count"] != 2.0 {
		t.Fatalf("feed after fetch: %v", item)
	}
	arts := item["articles"].([]any)
	var wantedArticle map[string]any
	for _, a := range arts {
		if m := a.(map[string]any); strings.HasPrefix(m["title"].(string), "Wanted Release") {
			wantedArticle = m
		}
	}
	if wantedArticle == nil || wantedArticle["published_at"] != "2026-11-13T10:00:00Z" || wantedArticle["torrent_url"] != base+"/"+wanted.name+".torrent" {
		t.Fatalf("articles: %v", arts)
	}
	q(t, "rss", "mark-read", feedPath, "--article", "other-"+wanted.name).ok()
	if atLeast("5.2.0") {
		q(t, "rss", "feed", "set-interval", feedPath, "3600").ok()
	}

	// The rule. It must match one of the two articles.
	q(t, "category", "create", cat).ok()
	q(t, "rss", "rule", "set", rule, "--must-contain", "Wanted*1080p").fails("invalid_argument", 2)
	q(t, "rss", "rule", "set", rule, "--must-contain", "Wanted*1080p", "--feed", feedPath+"-typo").fails("not_found", 7)
	q(t, "rss", "rule", "set", rule, "--must-contain", "Wanted*1080p", "--must-not-contain", "720p", "--feed", feedPath, "--category", cat, "--tags", "from-rss").ok()
	var got map[string]any
	for _, r := range q(t, "rss", "rule", "list").ok()["rules"].([]any) {
		if m := r.(map[string]any); m["name"] == rule {
			got = m
		}
	}
	if got == nil || got["enabled"] != true || got["must_contain"] != "Wanted*1080p" || got["category"] != cat || !eqs(strs(got["affected_feeds"]), []string{feedURL}) {
		t.Fatalf("rule as stored: %v", got)
	}
	matches := q(t, "rss", "rule", "matches", rule).ok()
	if matches["count"] != 1.0 || !strings.HasPrefix(matches["feeds"].([]any)[0].(map[string]any)["articles"].([]any)[0].(string), "Wanted Release") {
		t.Errorf("rule matches: %v", matches)
	}

	// qBittorrent now downloads the matching release by itself.
	q(t, "rss", "refresh", feedPath).ok()
	eventually(t, "the auto-downloader to add the matching torrent", func() bool {
		return q(t, "torrent", "list", wanted.hash).exit == 0
	})
	done := q(t, "wait", wanted.hash, "--until", "completed", "--timeout", "60").ok()
	if done["torrents"].([]any)[0].(map[string]any)["progress"] != 1.0 {
		t.Errorf("the auto-downloaded torrent did not complete: %v", done)
	}
	added := torrents(q(t, "torrent", "list", wanted.hash).ok())[0]
	if added["category"] != cat || !eqs(strs(added["tags"]), []string{"from-rss"}) {
		t.Errorf("the rule's category and tags were not applied: category=%v tags=%v", added["category"], added["tags"])
	}
	other := q(t, "torrent", "show", "00000000000000000000000000000000000000ee")
	if other.exit == 0 {
		t.Error("the article that the rule excludes was downloaded too")
	}

	// Rule housekeeping.
	q(t, "rss", "rule", "set", rule, "--enabled", "false").ok()
	q(t, "rss", "rule", "rename", rule, rule+"-renamed").ok()
	q(t, "rss", "rule", "rename", rule, "x").fails("not_found", 7)
	q(t, "rss", "rule", "rename", rule+"-renamed", rule).ok()
	if atLeast("5.3.0") {
		q(t, "rss", "rule", "clone", rule, rule+"-copy").ok()
		q(t, "rss", "rule", "clone", rule, rule+"-copy").fails("conflict", 9)
		out := filepath.Join(t.TempDir(), "rules.json")
		q(t, "rss", "rule", "export", "--output", out).ok()
		q(t, "rss", "rule", "remove", rule+"-copy", "--yes").ok()
		imp := q(t, "rss", "rule", "import", "--file", out).fails("confirmation_required", 10)
		if !eqs(strs(imp["details"].(map[string]any)["params"].(map[string]any)["overwritten"]), []string{rule}) {
			t.Errorf("import confirmation: %v", imp["details"])
		}
		q(t, "rss", "rule", "import", "--file", out, "--yes").ok()
		q(t, "rss", "rule", "remove", rule+"-copy", "--yes").ok() // the import brought it back
	} else {
		q(t, "rss", "rule", "clone", rule, rule+"-copy").fails("unsupported", 13)
	}
	q(t, "rss", "feed", "set-url", feedPath, feedURL+"?v=2").ok()
	q(t, "rss", "rule", "remove", rule).fails("confirmation_required", 10)
	q(t, "rss", "rule", "remove", rule, "--yes").ok()
	rm := q(t, "rss", "remove", folder).fails("confirmation_required", 10)
	if !eqs(strs(rm["details"].(map[string]any)["items"]), []string{folder, feedPath}) {
		t.Errorf("removing a folder must list what is inside: %v", rm["details"])
	}
	q(t, "rss", "remove", folder, "--yes").ok()
}

const testPlugin = `# VERSION: 1.00
# AUTHORS: qbt-ai integration tests
from novaprinter import prettyPrinter


class %[1]s(object):
    url = 'http://127.0.0.1:8000'
    name = 'qbt-ai test engine'
    supported_categories = {'all': '0', 'software': '1'}

    def __init__(self):
        pass

    def search(self, what, cat='all'):
        for i in range(3):
            prettyPrinter({
                'link': 'magnet:?xt=urn:btih:%%038d%%02d' %% (%[2]d, i + 1),
                'name': 'Result %%d for %%s' %% (i, what),
                'size': str(1000 * (i + 1)),
                'seeds': i * 10,
                'leech': i,
                'engine_url': self.url,
                'desc_link': self.url + '/d/%%d' %% i,
                'pub_date': 1794600000,
            })
`

func TestSearchWithALocalPlugin(t *testing.T) {
	// With nothing installed, a search explains itself instead of coming
	// back empty.
	if q(t, "search", "plugin", "list").ok()["count"] == 0.0 {
		q(t, "search", "run", "anything").fails("conflict", 9)
	}

	name := strings.ReplaceAll(uniq("qbtaitest"), "-", "")
	seed := int(time.Now().Unix() % 100000)
	writeWWW(t, name+".py", fmt.Sprintf(testPlugin, name, seed))
	t.Cleanup(func() { q(t, "search", "plugin", "uninstall", name, "--yes") })
	// The command itself waits until qBittorrent has loaded the plugin.
	inst := q(t, "search", "plugin", "install", "/downloads/www/"+name+".py").ok()
	if inst["result"].(map[string]any)["installed"].(map[string]any)[name] == nil {
		t.Fatalf("install must confirm the plugin: %v", inst)
	}
	var plugin map[string]any
	for _, p := range q(t, "search", "plugin", "list").ok()["plugins"].([]any) {
		if m := p.(map[string]any); m["name"] == name {
			plugin = m
		}
	}
	if plugin == nil {
		t.Fatal("the plugin is not in the list although install reported it")
	}
	// qBittorrent accepts a source it cannot install without any error;
	// the command notices that the plugin never appears.
	bad := q(t, "search", "plugin", "install", "/downloads/www/"+name+"-missing.py", "--timeout", "4").fails("timeout", 11)
	if !eqs(strs(bad["details"].(map[string]any)["missing"]), []string{name + "-missing"}) {
		t.Errorf("details.missing: %v", bad["details"])
	}
	q(t, "search", "plugin", "install", "--official", "no-such-official-plugin").fails("not_found", 7)
	if plugin["enabled"] != true || plugin["full_name"] != "qbt-ai test engine" || len(plugin["categories"].([]any)) != 2 {
		t.Errorf("plugin: %v", plugin)
	}

	// One call: start, wait, sorted results, cleanup.
	res := q(t, "search", "run", "ubuntu", "--plugins", name, "--timeout", "30").ok()
	results := res["results"].([]any)
	if res["status"] != "finished" || res["total"] != 3.0 || len(results) != 3 {
		t.Fatalf("search run: %v", res)
	}
	best := results[0].(map[string]any)
	if best["seeders"] != 20.0 || best["size"] != 3000.0 || best["plugin"] != name || best["published_at"] != "2026-11-13T20:00:00Z" ||
		!strings.HasPrefix(best["url"].(string), "magnet:?xt=urn:btih:") {
		t.Errorf("the best result must come first: %v", best)
	}
	if q(t, "search", "run", "ubuntu", "--plugins", name, "--limit", "1", "--sort", "name").ok()["count"] != 1.0 {
		t.Error("--limit was not applied")
	}
	if jobs := q(t, "search", "status").ok(); jobs["count"] != 0.0 {
		t.Errorf("search run left jobs behind: %v", jobs)
	}
	q(t, "search", "run", "ubuntu", "--plugins", "no-such-plugin").fails("not_found", 7)

	// The same, step by step. Before 5.3 a job belongs to the login
	// session, so it can only be followed up with an API key.
	if persistentJobs() {
		job := q(t, "search", "start", "debian", "--plugins", name).ok()["jobs"].([]any)[0].(map[string]any)
		id := fmt.Sprintf("%d", int(job["id"].(float64)))
		eventually(t, "the search job to finish", func() bool {
			return q(t, "search", "status", id).ok()["jobs"].([]any)[0].(map[string]any)["status"] == "finished"
		})
		page := q(t, "search", "results", id, "--limit", "2", "--offset", "1").ok()
		if page["count"] != 2.0 || page["total"] != 3.0 || page["offset"] != 1.0 {
			t.Errorf("results page: %v", page)
		}
		q(t, "search", "results", id, "--offset", "50").fails("conflict", 9)
		q(t, "search", "stop", id).ok()
		q(t, "search", "delete", id).ok()
		q(t, "search", "delete", id).fails("not_found", 7)
		q(t, "search", "results", id).fails("not_found", 7)
	} else {
		e := q(t, "search", "start", "debian", "--plugins", name).fails("unsupported", 13)
		if !strings.Contains(e["hint"].(string), "search run") {
			t.Errorf("the hint must name the command that works: %v", e["hint"])
		}
		q(t, "search", "status").ok()
		q(t, "search", "results", "1").fails("not_found", 7)
	}

	// Adding a result through the plugin.
	link := best["url"].(string)
	hash := link[len("magnet:?xt=urn:btih:"):]
	t.Cleanup(func() { q(t, "torrent", "delete", hash, "--yes") })
	q(t, "search", "download", link, "--plugin", name).ok()
	eventually(t, "the torrent added through the plugin to appear", func() bool {
		return q(t, "torrent", "list", hash).exit == 0
	})

	// Enable, disable, uninstall.
	q(t, "search", "plugin", "disable", name).ok()
	eventually(t, "the plugin to read as disabled", func() bool {
		for _, p := range q(t, "search", "plugin", "list").ok()["plugins"].([]any) {
			if m := p.(map[string]any); m["name"] == name {
				return m["enabled"] == false
			}
		}
		return false
	})
	q(t, "search", "plugin", "enable", name).ok()
	q(t, "search", "plugin", "enable", "no-such-plugin").fails("not_found", 7)
	q(t, "search", "plugin", "uninstall", name).fails("confirmation_required", 10)
	q(t, "search", "plugin", "uninstall", name, "--yes").ok()
}

func TestLogsAndIncrementalSync(t *testing.T) {
	log := q(t, "log", "main", "--limit", "0").ok()
	if log["count"].(float64) < 1 || log["last_id"] == nil {
		t.Fatalf("the log of a running server cannot be empty: %v", log)
	}
	first := log["entries"].([]any)[0].(map[string]any)
	if !strings.HasSuffix(first["at"].(string), "Z") || first["message"] == "" {
		t.Errorf("log entry: %v", first)
	}
	last := int(log["last_id"].(float64))
	if newer := q(t, "log", "main", "--since-id", fmt.Sprint(last)).ok(); newer["count"] != 0.0 && int(newer["entries"].([]any)[0].(map[string]any)["id"].(float64)) <= last {
		t.Errorf("--since-id returned an old entry: %v", newer)
	}
	q(t, "log", "main", "--levels", "warning,critical", "--limit", "5").ok()
	q(t, "log", "peers").ok()

	// Incremental state.
	tor := newTorrent(t, uniq("sync"), true)
	q(t, "torrent", "add", tor.path).ok()
	q(t, "wait", tor.hash, "--until", "completed", "--timeout", "60").ok()
	full := q(t, "sync", "maindata").ok()
	snap, ok := full["torrents"].(map[string]any)[tor.hash].(map[string]any)
	if full["full_update"] != true || !ok {
		t.Fatalf("the full snapshot must contain the torrent: %v", full["full_update"])
	}
	if snap["progress"] != 1.0 || snap["name"] != tor.name || !strings.HasSuffix(snap["added_at"].(string), "Z") || snap["eta_seconds"] != nil {
		t.Errorf("snapshot torrent: %v", snap)
	}
	if st := full["server_state"].(map[string]any); st["free_space"].(float64) <= 0 || st["connection_status"] == nil {
		t.Errorf("server_state: %v", st)
	}
	rid := fmt.Sprint(int(full["rid"].(float64)))

	q(t, "torrent", "stop", tor.hash).ok()
	q(t, "wait", tor.hash, "--until", "stopped", "--timeout", "30").ok()
	if env.apiKey == "" {
		// Password login: every command is a new session, so the server
		// can only answer with full snapshots. The tool says why.
		r := q(t, "sync", "maindata", "--rid", rid)
		again := r.ok()
		if again["full_update"] != true || again["torrents"].(map[string]any)[tor.hash].(map[string]any)["state"] != "stoppedUP" {
			t.Errorf("without an API key the answer must be a correct full snapshot: %v", again["full_update"])
		}
		if !strings.Contains(r.stderr, "API-key") {
			t.Errorf("stderr must explain the full snapshot: %q", r.stderr)
		}
		return
	}
	delta := q(t, "sync", "maindata", "--rid", rid).ok()
	if delta["full_update"] != false {
		t.Fatalf("with --rid the answer must be a delta: %v", delta)
	}
	ch, ok := delta["torrents"].(map[string]any)[tor.hash].(map[string]any)
	if !ok || ch["state"] != "stoppedUP" {
		t.Errorf("the delta must report the state change: %v", delta["torrents"])
	}
	if _, has := ch["name"]; has {
		t.Errorf("a delta must not repeat unchanged properties: %v", ch)
	}
	rid = fmt.Sprint(int(delta["rid"].(float64)))
	q(t, "torrent", "delete", tor.hash, "--yes").ok()
	eventually(t, "the removal to show up in a delta", func() bool {
		d := q(t, "sync", "maindata", "--rid", rid).ok()
		rid = fmt.Sprint(int(d["rid"].(float64)))
		for _, h := range strs(d["torrents_removed"]) {
			if h == tor.hash {
				return true
			}
		}
		return false
	})
}

func TestSyncPeers(t *testing.T) {
	tor := newTorrent(t, uniq("peers"), true)
	q(t, "torrent", "add", tor.path).ok()
	q(t, "wait", tor.hash, "--until", "completed", "--timeout", "60").ok()
	p := q(t, "sync", "peers", tor.hash).ok()
	if p["hash"] != tor.hash || p["full_update"] != true || len(p["peers"].(map[string]any)) != 0 {
		t.Errorf("sync peers: %v", p)
	}
	q(t, "sync", "peers", tor.hash, "--rid", fmt.Sprint(int(p["rid"].(float64)))).ok()
}

func TestTorrentCreator(t *testing.T) {
	src := uniq("create-me")
	dir := filepath.Join(env.downloads, src)
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(dir, 0o777)
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, "payload.bin"), []byte(strings.Repeat("qbt-ai ", 5000)), 0o666); err != nil {
		t.Fatal(err)
	}

	q(t, "creator", "add", "relative/path").fails("invalid_argument", 2)
	added := q(t, "creator", "add", "/downloads/"+src, "--format", "v1", "--comment", "made by the integration test", "--tracker", "http://tracker.invalid/announce", "--private").ok()
	id := added["result"].(map[string]any)["task_id"].(string)
	t.Cleanup(func() { q(t, "creator", "delete", id) })
	var task map[string]any
	eventually(t, "the creation task to finish", func() bool {
		task = q(t, "creator", "status", id).ok()["tasks"].([]any)[0].(map[string]any)
		return task["status"] == "finished" || task["status"] == "failed"
	})
	if task["status"] != "finished" || task["source_path"] != "/downloads/"+src || task["private"] != true || (task["format"] != nil && task["format"] != "v1") ||
		!eqs(strs(task["trackers"]), []string{"http://tracker.invalid/announce"}) || task["error"] != nil {
		t.Fatalf("task: %v", task)
	}
	// Task times are only convertible from 5.3 on.
	if atLeast("5.3.0") == (task["finished_at"] == nil) {
		t.Errorf("finished_at = %v on %s", task["finished_at"], env.version)
	}
	out := filepath.Join(t.TempDir(), "created.torrent")
	q(t, "creator", "download", id, "--output", out).ok()
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	info, err := torrentfile.Parse(data)
	if err != nil || info.Name != src || len(info.V1) != 40 {
		t.Errorf("the created file must be a v1 torrent named %s: %+v %v", src, info, err)
	}
	if n := q(t, "creator", "status").ok()["count"].(float64); n < 1 {
		t.Errorf("the task list is empty")
	}

	// A task for a path that does not exist fails, and says why.
	bad := q(t, "creator", "add", "/downloads/"+src+"-missing").ok()["result"].(map[string]any)["task_id"].(string)
	eventually(t, "the impossible task to fail", func() bool {
		task = q(t, "creator", "status", bad).ok()["tasks"].([]any)[0].(map[string]any)
		return task["status"] == "failed"
	})
	if task["error"] == nil {
		t.Errorf("a failed task must carry its error: %v", task)
	}
	q(t, "creator", "download", bad, "--output", filepath.Join(t.TempDir(), "bad.torrent")).fails("conflict", 9)
	q(t, "creator", "delete", bad).ok()
	q(t, "creator", "delete", id).ok()
	q(t, "creator", "delete", id).fails("not_found", 7)
	q(t, "creator", "status", id).fails("not_found", 7)
}

// persistentJobs reports whether a search job outlives one command: always
// from 5.3 on, and before that only with an API key.
func persistentJobs() bool { return env.apiKey != "" || atLeast("5.3.0") }
