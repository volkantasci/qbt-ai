//go:build integration

package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

func TestTorrentLifecycle(t *testing.T) {
	tor := newTorrent(t, uniq("seeded"), true)
	cat := uniq("cat")

	// Add, then wait: the data is already on disk, so the torrent completes
	// as soon as qBittorrent has verified it.
	added := q(t, "torrent", "add", tor.path, "--category", cat, "--tags", "it-a,it-b").ok()
	if !eqs(strs(added["hashes"]), []string{tor.hash}) {
		t.Fatalf("add returned %v, want the locally computed hash %s", added["hashes"], tor.hash)
	}
	entry := added["added"].([]any)[0].(map[string]any)
	if entry["status"] != "added" || entry["name"] != tor.name {
		t.Errorf("added entry: %v", entry)
	}
	waited := q(t, "wait", tor.hash, "--until", "completed", "--timeout", "60").ok()
	wt := waited["torrents"].([]any)[0].(map[string]any)
	if wt["progress"].(float64) != 1 || wt["content_path"] != "/downloads/"+tor.name || wt["save_path"] != "/downloads" {
		t.Errorf("after wait: %v", wt)
	}
	q(t, "wait", tor.hash, "--until", "seeding", "--timeout", "30").ok()
	q(t, "wait", tor.hash, "--until", "metadata", "--timeout", "0").ok()

	// Adding it again is a no-op that says so.
	again := q(t, "torrent", "add", tor.path).ok()
	if again["duplicate_count"].(float64) != 1 || again["count"].(float64) != 0 {
		t.Errorf("second add: %v", again)
	}

	// Read commands, with the real server's field values.
	list := q(t, "torrent", "list", tor.hash[:10]).ok()
	got := torrents(list)[0]
	if got["hash"] != tor.hash || got["category"] != cat || !eqs(strs(got["tags"]), []string{"it-a", "it-b"}) {
		t.Errorf("list: %v", got)
	}
	if got["total_size"].(float64) != 96*1024 || got["amount_left"].(float64) != 0 || got["completed_at"] == nil || got["eta_seconds"] != nil {
		t.Errorf("list: %v", got)
	}
	if !strings.HasSuffix(got["added_at"].(string), "Z") {
		t.Errorf("added_at must be UTC RFC 3339: %v", got["added_at"])
	}
	q(t, "torrent", "list", "--category", cat, "--fields", "hash,name,state,progress").okAs("partial:Torrent")
	q(t, "torrent", "list", "--tag", "it-a", "--sort", "name", "--reverse", "--limit", "5").ok()
	q(t, "torrent", "list", "--filter", "completed", "--name", strings.ToUpper(tor.name)).ok()
	if n := q(t, "torrent", "count", "--category", cat).ok()["count"].(float64); n != 1 {
		t.Errorf("count --category = %v", n)
	}
	q(t, "torrent", "count").ok()
	detail := torrents(q(t, "torrent", "show", tor.hash).ok())[0]
	if detail["pieces_num"].(float64) != 6 || detail["pieces_have"].(float64) != 6 || detail["piece_size"].(float64) != 16384 {
		t.Errorf("show: pieces %v/%v size %v", detail["pieces_have"], detail["pieces_num"], detail["piece_size"])
	}
	if len(detail["trackers"].([]any)) < 3 {
		t.Errorf("show must list at least the DHT, PeX and LSD pseudo-trackers: %v", detail["trackers"])
	}

	// Selector errors.
	q(t, "torrent", "show", "ffffffffffffffff").fails("not_found", 7)
	q(t, "torrent", "list", "--category", cat+"-typo").fails("not_found", 7)
	q(t, "torrent", "list", "--tag", "it-typo").fails("not_found", 7)

	// Stop and start.
	q(t, "torrent", "stop", tor.hash).ok()
	q(t, "wait", tor.hash, "--until", "stopped", "--timeout", "30").ok()
	q(t, "wait", tor.hash, "--until", "state:stoppedUP", "--timeout", "0").ok()
	q(t, "torrent", "start", "--category", cat).fails("confirmation_required", 10)
	q(t, "torrent", "start", "--category", cat, "--dry-run").ok()
	q(t, "wait", tor.hash, "--until", "stopped", "--timeout", "0").ok() // the dry run changed nothing
	q(t, "torrent", "start", "--category", cat, "--yes").ok()
	q(t, "wait", tor.hash, "--until", "seeding", "--timeout", "30").ok()

	// Properties.
	q(t, "torrent", "set", tor.hash, "--dl-limit", "1048576", "--up-limit", "524288", "--ratio-limit", "2.5",
		"--seeding-time-limit", "7200", "--sequential", "true", "--first-last-piece", "true",
		"--force-start", "true", "--super-seeding", "true", "--auto-tmm", "false").ok()
	if atLeast("5.2.0") {
		q(t, "torrent", "set", tor.hash, "--share-limit-action", "stop").ok()
	} else {
		q(t, "torrent", "set", tor.hash, "--share-limit-action", "stop").fails("unsupported", 13)
	}
	after := torrents(q(t, "torrent", "list", tor.hash).ok())[0]
	checks := map[string]any{
		"dl_limit": 1048576.0, "up_limit": 524288.0, "ratio_limit": 2.5, "ratio_limit_mode": "custom",
		"seeding_time_limit_seconds": 7200.0, "seeding_time_limit_mode": "custom",
		"inactive_seeding_time_limit_mode": "global", "sequential_download": true,
		"first_last_piece_priority": true, "force_start": true, "super_seeding": true, "auto_tmm": false,
	}
	if atLeast("5.2.0") {
		checks["share_limit_action"] = "stop"
	}
	eventually(t, "the properties given to `torrent set` to be reported back", func() bool {
		after = torrents(q(t, "torrent", "list", tor.hash).ok())[0]
		for k, want := range checks {
			if after[k] != want {
				return false
			}
		}
		return true
	})
	for k, want := range checks {
		if after[k] != want {
			t.Errorf("after set: %s = %v, want %v", k, after[k], want)
		}
	}
	// Repeating a toggle-backed property must not flip it back, and a
	// partial share-limit change must keep the other limits.
	q(t, "torrent", "set", tor.hash, "--sequential", "true", "--inactive-seeding-time-limit", "600").ok()
	after = torrents(q(t, "torrent", "list", tor.hash).ok())[0]
	if after["sequential_download"] != true || after["ratio_limit"] != 2.5 || after["seeding_time_limit_seconds"].(float64) != 7200 ||
		after["inactive_seeding_time_limit_seconds"].(float64) != 600 {
		t.Errorf("after the second set: seq=%v ratio=%v seeding=%v inactive=%v", after["sequential_download"], after["ratio_limit"],
			after["seeding_time_limit_seconds"], after["inactive_seeding_time_limit_seconds"])
	}
	q(t, "torrent", "set", tor.hash, "--dl-limit", "unlimited", "--ratio-limit", "global", "--seeding-time-limit", "unlimited").ok()
	after = torrents(q(t, "torrent", "list", tor.hash).ok())[0]
	if after["dl_limit"] != nil || after["ratio_limit_mode"] != "global" || after["seeding_time_limit_mode"] != "unlimited" || after["seeding_time_limit_seconds"] != nil {
		t.Errorf("after resetting limits: %v %v %v", after["dl_limit"], after["ratio_limit_mode"], after["seeding_time_limit_mode"])
	}
	if atLeast("5.2.0") {
		q(t, "torrent", "set", tor.hash, "--comment", "integration comment").ok()
		if c := torrents(q(t, "torrent", "list", tor.hash, "--fields", "comment").okAs("partial:Torrent"))[0]["comment"]; c != "integration comment" {
			t.Errorf("comment = %v", c)
		}
	} else {
		q(t, "torrent", "set", tor.hash, "--comment", "x").fails("unsupported", 13)
	}
	q(t, "torrent", "set", tor.hash, "--set-category", "no-such-category").fails("not_found", 7)
	q(t, "torrent", "set", tor.hash, "--set-category", "").ok()
	if c := torrents(q(t, "torrent", "list", tor.hash, "--fields", "category").okAs("partial:Torrent"))[0]["category"]; c != "" {
		t.Errorf("category after removing it = %v", c)
	}
	q(t, "torrent", "set", tor.hash, "--set-category", cat).ok()

	// Tags.
	q(t, "torrent", "tag", "add", tor.hash, "--tags", "it-c").ok()
	q(t, "torrent", "tag", "remove", tor.hash, "--tags", "it-a").ok()
	if tags := strs(torrents(q(t, "torrent", "list", tor.hash).ok())[0]["tags"]); !eqs(tags, []string{"it-b", "it-c"}) {
		t.Errorf("tags after add/remove: %v", tags)
	}
	q(t, "torrent", "tag", "set", tor.hash, "--tags", "it-only").ok()
	if tags := strs(torrents(q(t, "torrent", "list", tor.hash).ok())[0]["tags"]); !eqs(tags, []string{"it-only"}) {
		t.Errorf("tags after set: %v", tags)
	}

	// Rename, export, queue, recheck, reannounce.
	q(t, "torrent", "rename", tor.hash, "Renamed "+tor.name).ok()
	if n := torrents(q(t, "torrent", "list", "--name", "renamed "+tor.name).ok()); len(n) != 1 {
		t.Errorf("the renamed torrent is not found by --name: %v", n)
	}
	out := filepath.Join(t.TempDir(), "exported.torrent")
	exp := q(t, "torrent", "export", tor.hash, "--output", out).ok()
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := torrentfile.Parse(data); err != nil || info.ID != tor.hash || int(exp["size"].(float64)) != len(data) {
		t.Errorf("the exported file must be the same torrent: %v %v", info, err)
	}
	q(t, "torrent", "export", tor.hash, "--output", out).fails("conflict", 9)
	for _, dir := range []string{"top", "bottom", "up", "down"} {
		q(t, "torrent", "queue", dir, tor.hash).ok()
	}
	q(t, "torrent", "reannounce", tor.hash).ok()
	if atLeast("5.2.0") {
		q(t, "torrent", "reannounce", tor.hash, "--tracker", "http://tracker.invalid/announce").ok()
	}
	q(t, "torrent", "recheck", tor.hash).ok()
	q(t, "wait", tor.hash, "--until", "completed", "--timeout", "60").ok()

	// Move: the data follows and the torrent stays complete.
	dest := "/downloads/moved-" + tor.name
	q(t, "torrent", "move", tor.hash, "--to", dest).ok()
	q(t, "wait", tor.hash, "--until", "completed", "--timeout", "60").ok()
	moved := torrents(q(t, "torrent", "list", tor.hash).ok())[0]
	if moved["save_path"] != dest {
		t.Errorf("save_path after move = %v, want %s", moved["save_path"], dest)
	}
	if _, err := os.Stat(filepath.Join(env.downloads, "moved-"+tor.name, tor.name, "first.bin")); err != nil {
		t.Errorf("the data was not moved on disk: %v", err)
	}
	q(t, "torrent", "move", tor.hash, "--to", "/proc/qbt-ai-no-such/dir").fails("conflict", 9)

	// Delete: refused without --yes, previewed with --dry-run, then real.
	e := q(t, "torrent", "delete", tor.hash, "--delete-files").fails("confirmation_required", 10)
	target := e["details"].(map[string]any)["targets"].([]any)[0].(map[string]any)
	if target["hash"] != tor.hash || target["size"].(float64) != 96*1024 {
		t.Errorf("confirmation target: %v", target)
	}
	q(t, "torrent", "delete", tor.hash, "--delete-files", "--dry-run").ok()
	q(t, "torrent", "show", tor.hash).ok() // still there
	q(t, "torrent", "delete", tor.hash, "--delete-files", "--yes").ok()
	// Whether or not the removal has already taken effect, this succeeds.
	if gone := q(t, "wait", tor.hash, "--until", "removed", "--timeout", "30").ok(); gone["torrents"].([]any)[0].(map[string]any)["state"] != "removed" {
		t.Errorf("wait --until removed after the torrent is gone: %v", gone)
	}
	q(t, "torrent", "show", tor.hash).fails("not_found", 7)
}

func TestWaitOnTorrentsThatCannotFinish(t *testing.T) {
	// No data on disk and no peers anywhere: this torrent can never finish.
	tor := newTorrent(t, uniq("unseeded"), false)
	q(t, "torrent", "add", tor.path, "--stopped").ok()

	e := q(t, "wait", tor.hash, "--until", "completed", "--timeout", "20").fails("wait_failed", 12)
	if !strings.Contains(e["hint"].(string), "torrent start") {
		t.Errorf("hint for a stopped torrent: %v", e["hint"])
	}
	q(t, "torrent", "start", tor.hash).ok()
	e = q(t, "wait", tor.hash, "--until", "completed", "--timeout", "4", "--interval", "1").fails("timeout", 11)
	last := e["details"].(map[string]any)["torrents"].([]any)[0].(map[string]any)
	if last["hash"] != tor.hash || last["progress"].(float64) != 0 || last["satisfied"] != false {
		t.Errorf("the timeout must carry the last observed state: %v", last)
	}

	// `removed` is reached when another actor deletes the torrent.
	done := make(chan result, 1)
	go func() { done <- q(t, "wait", tor.hash, "--until", "removed", "--timeout", "30", "--interval", "1") }()
	q(t, "torrent", "delete", tor.hash, "--yes").ok()
	r := <-done
	if doc := r.ok(); doc["torrents"].([]any)[0].(map[string]any)["state"] != "removed" {
		t.Errorf("wait --until removed: %v", doc)
	}
}

func TestMagnetWithoutPeersNeverGetsMetadata(t *testing.T) {
	hash := "00000000000000000000000000000000000000" + uniq("")[1:3]
	magnet := "magnet:?xt=urn:btih:" + hash + "&dn=no-such-swarm"
	t.Cleanup(func() { q(t, "torrent", "delete", hash, "--yes") })
	added := q(t, "torrent", "add", magnet).ok()
	if !eqs(strs(added["hashes"]), []string{hash}) {
		t.Fatalf("add magnet: %v", added)
	}
	got := torrents(q(t, "torrent", "list", hash).ok())[0]
	if got["has_metadata"] != false || got["private"] != nil || got["total_size"] != nil || got["size"] != nil || got["amount_left"] != nil {
		t.Errorf("a magnet without metadata: has_metadata=%v private=%v total_size=%v size=%v amount_left=%v",
			got["has_metadata"], got["private"], got["total_size"], got["size"], got["amount_left"])
	}
	q(t, "wait", hash, "--until", "metadata", "--timeout", "3", "--interval", "1").fails("timeout", 11)
	out := filepath.Join(t.TempDir(), "x.torrent")
	q(t, "torrent", "export", hash, "--output", out).fails("conflict", 9)
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed export left a file behind")
	}
	// Dry run of an add reports what would happen without adding.
	dry := q(t, "torrent", "add", magnet, "--dry-run").ok()
	if dry["added"].([]any)[0].(map[string]any)["status"] != "duplicate" {
		t.Errorf("dry run for an existing torrent: %v", dry)
	}
}

func TestAddRejectsBadInput(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.torrent")
	if err := os.WriteFile(bad, []byte("this is not bencode"), 0o644); err != nil {
		t.Fatal(err)
	}
	q(t, "torrent", "add", bad).fails("invalid_argument", 2)
	q(t, "torrent", "add", "/no/such/file.torrent").fails("not_found", 7)
	q(t, "torrent", "add", "magnet:?dn=missing-hash").fails("invalid_argument", 2)
	q(t, "torrent", "delete", "--all").fails("confirmation_required", 10)
	q(t, "torrent", "stop").fails("invalid_argument", 2)
}

func eqs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
