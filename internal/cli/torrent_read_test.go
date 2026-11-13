package cli

import (
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/output"
)

func hashesOf(doc map[string]any) []string {
	var out []string
	for _, t := range doc["torrents"].([]any) {
		out = append(out, t.(map[string]any)["hash"].(string))
	}
	return out
}

func eq(a, b []string) bool {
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

func TestListNormalizesUnitsAndSentinels(t *testing.T) {
	doc := run(t, fixture(t), "torrent", "list", hAlpha).ok()
	tor := doc["torrents"].([]any)[0].(map[string]any)
	if tor["added_at"] != "2026-11-13T23:46:25Z" {
		t.Errorf("added_at must be RFC 3339 UTC, got %v", tor["added_at"])
	}
	if tor["eta_seconds"] != nil {
		t.Errorf("eta 8640000 means unknown and must be null, got %v", tor["eta_seconds"])
	}
	if got := strs(tor["tags"]); !eq(got, []string{"iso", "test"}) {
		t.Errorf("tags must be an array, got %v", tor["tags"])
	}
	if tor["ratio_limit"] != nil || tor["ratio_limit_mode"] != "global" {
		t.Errorf("ratio_limit -2 must become null + mode global: %v / %v", tor["ratio_limit"], tor["ratio_limit_mode"])
	}
	if tor["dl_limit"] != nil || tor["seen_complete_at"] != nil || tor["availability"] != nil || tor["download_path"] != nil {
		t.Errorf("sentinels must be null: dl_limit=%v seen_complete_at=%v availability=%v download_path=%v",
			tor["dl_limit"], tor["seen_complete_at"], tor["availability"], tor["download_path"])
	}
	if tor["queue_position"] != nil {
		t.Errorf("priority 0 means not queued: %v", tor["queue_position"])
	}
	for _, sentinel := range []string{"8640000", ":-1", ":-2"} {
		if r := run(t, fixture(t), "torrent", "list"); strings.Contains(r.stdout, sentinel) {
			t.Errorf("the output contains the sentinel %q", sentinel)
		}
	}

	doc = run(t, fixture(t), "torrent", "list", hBeta).ok()
	tor = doc["torrents"].([]any)[0].(map[string]any)
	if tor["eta_seconds"].(float64) != 2 || tor["completed_at"] != nil || tor["queue_position"].(float64) != 1 || tor["availability"].(float64) != 1.5 {
		t.Errorf("downloading torrent: %v", tor)
	}
}

func TestListCustomShareLimitsAreConvertedToSeconds(t *testing.T) {
	srv := fixture(t)
	srv.Lock()
	tor := srv.Torrent(hAlpha)
	tor["ratio_limit"], tor["seeding_time_limit"], tor["inactive_seeding_time_limit"] = 2.5, 90, -1
	tor["max_ratio"], tor["max_seeding_time"] = 2.5, 90
	tor["share_limit_action"] = "RemoveWithContent"
	srv.Unlock()
	got := run(t, srv, "torrent", "list", hAlpha).ok()["torrents"].([]any)[0].(map[string]any)
	if got["ratio_limit"].(float64) != 2.5 || got["ratio_limit_mode"] != "custom" {
		t.Errorf("ratio: %v %v", got["ratio_limit"], got["ratio_limit_mode"])
	}
	if got["seeding_time_limit_seconds"].(float64) != 5400 || got["seeding_time_limit_mode"] != "custom" {
		t.Errorf("the API reports minutes; 90 minutes must become 5400 seconds: %v", got["seeding_time_limit_seconds"])
	}
	if got["inactive_seeding_time_limit_seconds"] != nil || got["inactive_seeding_time_limit_mode"] != "unlimited" {
		t.Errorf("inactive: %v %v", got["inactive_seeding_time_limit_seconds"], got["inactive_seeding_time_limit_mode"])
	}
	if got["effective_seeding_time_limit_seconds"].(float64) != 5400 || got["share_limit_action"] != "remove_with_content" {
		t.Errorf("effective/action: %v %v", got["effective_seeding_time_limit_seconds"], got["share_limit_action"])
	}
}

func TestListPaginationReportsTotal(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "torrent", "list", "--limit", "2", "--fields", "hash").ok()
	if doc["total"].(float64) != 6 || doc["count"].(float64) != 2 || doc["offset"].(float64) != 0 || doc["limit"].(float64) != 2 {
		t.Errorf("page 1: %v", doc)
	}
	page1 := hashesOf(doc)
	doc = run(t, srv, "torrent", "list", "--limit", "2", "--offset", "2", "--fields", "hash").ok()
	page2 := hashesOf(doc)
	doc = run(t, srv, "torrent", "list", "--limit", "2", "--offset", "4", "--fields", "hash").ok()
	page3 := hashesOf(doc)
	all := append(append(page1, page2...), page3...)
	// Default order is added_at ascending, which is the fixture order.
	if !eq(all, []string{hAlpha, hBeta, hGamma, hDelta, hTwin1, hTwin2}) {
		t.Errorf("pages do not cover the list in order: %v", all)
	}
	doc = run(t, srv, "torrent", "list", "--offset", "99").ok()
	if doc["count"].(float64) != 0 || doc["total"].(float64) != 6 || len(doc["torrents"].([]any)) != 0 {
		t.Errorf("an offset past the end is an empty page, not an error: %v", doc)
	}
	doc = run(t, srv, "torrent", "list", "--limit", "0", "--fields", "hash").ok()
	if doc["limit"] != nil || doc["count"].(float64) != 6 {
		t.Errorf("--limit 0 means no limit: %v", doc)
	}
}

func TestListSortAndReverse(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "torrent", "list", "--sort", "name", "--fields", "hash").ok()
	if got := hashesOf(doc); !eq(got, []string{hAlpha, hBeta, hDelta, hGamma, hTwin1, hTwin2}) {
		t.Errorf("--sort name must be case-insensitive: %v", got)
	}
	doc = run(t, srv, "torrent", "list", "--sort", "size", "--reverse", "--limit", "2", "--fields", "hash,size").ok()
	if got := hashesOf(doc); !eq(got, []string{hGamma, hTwin1}) {
		t.Errorf("--sort size --reverse: %v", got)
	}
	doc = run(t, srv, "torrent", "list", "--sort", "added_at", "--reverse", "--limit", "1", "--fields", "hash").ok()
	if got := hashesOf(doc); !eq(got, []string{hTwin2}) {
		t.Errorf("newest first: %v", got)
	}
}

func TestListFieldsKeepRequestedOrder(t *testing.T) {
	r := run(t, fixture(t), "torrent", "list", hAlpha, "--fields", "state,name,hash")
	r.ok()
	if !strings.Contains(r.stdout, `{"state":"stalledUP","name":"alpha","hash":"`+hAlpha+`"}`) {
		t.Errorf("fields must appear in the requested order and nothing else: %s", r.stdout)
	}
}

func TestSelectors(t *testing.T) {
	srv := fixture(t)
	list := func(args ...string) []string {
		return hashesOf(run(t, srv, append([]string{"torrent", "list", "--fields", "hash"}, args...)...).ok())
	}
	if got := list("--category", "movies"); !eq(got, []string{hGamma, hTwin1}) {
		t.Errorf("--category movies: %v", got)
	}
	if got := list("--category", ""); !eq(got, []string{hBeta, hDelta, hTwin2}) {
		t.Errorf("--category \"\" selects uncategorized: %v", got)
	}
	if got := list("--tag", "iso"); !eq(got, []string{hAlpha}) {
		t.Errorf("--tag iso: %v", got)
	}
	if got := list("--tag", ""); !eq(got, []string{hBeta, hGamma, hDelta, hTwin1}) {
		t.Errorf("--tag \"\" selects untagged: %v", got)
	}
	if got := list("--filter", "errored"); !eq(got, []string{hDelta}) {
		t.Errorf("--filter errored: %v", got)
	}
	if got := list("--name", "TWIN"); !eq(got, []string{hTwin1, hTwin2}) {
		t.Errorf("--name is a case-insensitive substring: %v", got)
	}
	if got := list("--category", "movies", "--filter", "completed"); !eq(got, []string{hTwin1}) {
		t.Errorf("selectors combine with AND: %v", got)
	}
	if got := list("b790", "A1A4"); !eq(got, []string{hAlpha, hBeta}) {
		t.Errorf("hash prefixes, any case: %v", got)
	}
	if got := list("--category", "linux", "--filter", "errored"); len(got) != 0 {
		t.Errorf("a filter that matches nothing is an empty success: %v", got)
	}
}

func TestSelectorErrors(t *testing.T) {
	srv := fixture(t)
	e := run(t, srv, "torrent", "show", "aaaa").fails(output.CodeAmbiguousSelector)
	cands := details(e)["candidates"].([]any)
	if len(cands) != 2 || cands[0].(map[string]any)["hash"] != hTwin1 || cands[0].(map[string]any)["name"] != "twin one" {
		t.Errorf("candidates must list hash and name: %v", cands)
	}
	run(t, srv, "torrent", "show", "ffff").fails(output.CodeNotFound)

	e = run(t, srv, "torrent", "list", "--category", "Movies").fails(output.CodeNotFound)
	if !strings.Contains(e["hint"].(string), "movies") || !eq(strs(details(e)["categories"]), []string{"linux", "movies"}) {
		t.Errorf("a category typo must list the real categories: %v", e)
	}
	e = run(t, srv, "torrent", "list", "--tag", "isos").fails(output.CodeNotFound)
	if !eq(strs(details(e)["tags"]), []string{"iso", "old", "test"}) {
		t.Errorf("a tag typo must list the real tags: %v", details(e))
	}
	// A hash that exists but is excluded by the other selectors.
	e = run(t, srv, "torrent", "show", hAlpha, "--category", "movies").fails(output.CodeNotFound)
	if !strings.Contains(e["message"].(string), "other selectors") {
		t.Errorf("message should explain why the hash did not match: %v", e["message"])
	}
}

func TestShowMergesPropertiesAndTrackers(t *testing.T) {
	srv := fixture(t)
	srv.Lock()
	srv.Torrent(hDelta)["_trackers"] = []map[string]any{
		{"url": "http://tracker.invalid/announce", "status": 4, "tier": 0, "msg": "unregistered torrent", "num_peers": 0, "num_seeds": 0, "num_leeches": 0, "num_downloaded": -1, "next_announce": 1794614000},
	}
	srv.Unlock()
	doc := run(t, srv, "torrent", "show", hDelta).ok()
	tor := doc["torrents"].([]any)[0].(map[string]any)
	if tor["seeds_total"].(float64) != 3 || tor["dl_speed_avg"].(float64) != 1000 || tor["state"] != "error" {
		t.Errorf("properties were not merged: %v", tor)
	}
	trackers := tor["trackers"].([]any)
	if len(trackers) != 4 {
		t.Fatalf("want DHT, PeX, LSD and one tracker, got %d", len(trackers))
	}
	dht, real := trackers[0].(map[string]any), trackers[3].(map[string]any)
	if dht["status"] != "disabled" || dht["tier"] != nil {
		t.Errorf("DHT pseudo-tracker: %v", dht)
	}
	if real["status"] != "not_working" || real["message"] != "unregistered torrent" || real["tier"].(float64) != 0 ||
		real["num_downloaded"] != nil || real["next_announce_at"] != "2026-11-13T23:53:20Z" {
		t.Errorf("tracker: %v", real)
	}
}

func TestCountWithSelectors(t *testing.T) {
	srv := fixture(t)
	if n := run(t, srv, "torrent", "count").ok()["count"].(float64); n != 6 {
		t.Errorf("count = %v", n)
	}
	if len(srv.Calls("torrents/info")) != 0 {
		t.Error("an unfiltered count should use torrents/count, not download the whole list")
	}
	if n := run(t, srv, "torrent", "count", "--category", "movies").ok()["count"].(float64); n != 2 {
		t.Errorf("count --category movies = %v", n)
	}
}
