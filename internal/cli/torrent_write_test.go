package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbttest"
	"github.com/volkantasci/qbt-ai/internal/torrentfile"
)

// writeTorrent creates a small .torrent file and returns its path and hash.
func writeTorrent(t *testing.T, name string) (path, hash string) {
	t.Helper()
	data, err := torrentfile.Build(name, []torrentfile.File{{Path: []string{name}, Data: []byte("content of " + name)}}, 0, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	info, err := torrentfile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), name+".torrent")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path, info.ID
}

var _ = cases("torrent add",
	contractCase{setup: func(t *testing.T, s *qbttest.Server) []string {
		p, _ := writeTorrent(t, "new.bin")
		return []string{p, "magnet:?xt=urn:btih:1111111111111111111111111111111111111111&dn=ghost", "--category", "linux", "--tags", "a,b", "--stopped", "--dl-limit", "1048576"}
	}},
	contractCase{args: []string{"magnet:?xt=urn:btih:" + hAlpha, "--dry-run"}},
	contractCase{args: []string{"https://example.org/x.torrent"}},
)
var _ = cases("torrent start", contractCase{args: []string{hGamma}}, contractCase{args: []string{"--filter", "stopped", "--dry-run"}})
var _ = cases("torrent stop", contractCase{args: []string{hAlpha, hBeta}})
var _ = cases("torrent recheck", contractCase{args: []string{hAlpha}})
var _ = cases("torrent reannounce", contractCase{args: []string{hAlpha}}, contractCase{args: []string{hAlpha, "--tracker", "http://t.invalid/announce"}})
var _ = cases("torrent delete", contractCase{args: []string{hAlpha, "--yes"}}, contractCase{args: []string{"--category", "movies", "--delete-files", "--dry-run"}})
var _ = cases("torrent move", contractCase{args: []string{hAlpha, "--to", "/downloads/archive"}})
var _ = cases("torrent rename", contractCase{args: []string{hAlpha, "Alpha Renamed"}})
var _ = cases("torrent set", contractCase{args: []string{hAlpha, "--set-category", "movies", "--dl-limit", "1048576", "--ratio-limit", "2", "--sequential", "true"}})
var _ = cases("torrent queue top", contractCase{args: []string{hBeta}})
var _ = cases("torrent queue bottom", contractCase{args: []string{hBeta}})
var _ = cases("torrent queue up", contractCase{args: []string{hBeta}})
var _ = cases("torrent queue down", contractCase{args: []string{hBeta}})
var _ = cases("torrent tag add", contractCase{args: []string{hAlpha, "--tags", "keep"}})
var _ = cases("torrent tag remove", contractCase{args: []string{hAlpha, "--tags", "iso"}})
var _ = cases("torrent tag set", contractCase{args: []string{hAlpha, "--tags", "only"}})
var _ = cases("torrent export", contractCase{setup: func(t *testing.T, s *qbttest.Server) []string {
	return []string{hAlpha, "--output", filepath.Join(t.TempDir(), "out.torrent")}
}})
var _ = cases("wait", contractCase{args: []string{hAlpha, "--until", "completed"}}, contractCase{args: []string{hAlpha, hBeta, "--until", "state:downloading", "--any"}})

func noMutations(t *testing.T, srv *qbttest.Server, what string) {
	t.Helper()
	if m := srv.Mutations(); len(m) != 0 {
		t.Errorf("%s must not send anything to the server, but it sent %s", what, m[0].Endpoint)
	}
}

func TestDeleteAlwaysNeedsYesAndListsTargets(t *testing.T) {
	srv := fixture(t)
	// Even a single torrent named by its full hash needs --yes.
	e := run(t, srv, "torrent", "delete", hAlpha).fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed delete")
	d := details(e)
	if d["action"] != "torrent.delete" || d["count"].(float64) != 1 {
		t.Errorf("details: %v", d)
	}
	target := d["targets"].([]any)[0].(map[string]any)
	if target["hash"] != hAlpha || target["name"] != "alpha" || target["size"].(float64) != 200000 || target["content_path"] != "/downloads/alpha" {
		t.Errorf("a target must show what would be lost: %v", target)
	}
	if !strings.Contains(e["message"].(string), "keep their files") {
		t.Errorf("message should say the files stay: %v", e["message"])
	}

	e = run(t, srv, "torrent", "delete", "--category", "movies", "--delete-files").fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed delete")
	d = details(e)
	if d["count"].(float64) != 2 || d["total_size"].(float64) != 4294967296+1073741824 {
		t.Errorf("details must total the bytes at stake: %v", d)
	}
	if !strings.Contains(e["message"].(string), "permanently delete their files (5368709120 bytes)") {
		t.Errorf("message: %v", e["message"])
	}
	if d["params"].(map[string]any)["delete_files"] != true {
		t.Errorf("params: %v", d["params"])
	}

	dry := run(t, srv, "torrent", "delete", "--category", "movies", "--delete-files", "--dry-run").ok()
	noMutations(t, srv, "--dry-run")
	if dry["dry_run"] != true || dry["count"].(float64) != 2 || len(dry["targets"].([]any)) != 2 {
		t.Errorf("dry run: %v", dry)
	}

	doc := run(t, srv, "torrent", "delete", "--category", "movies", "--delete-files", "--yes").ok()
	if !eq(strs(doc["hashes"]), []string{hGamma, hTwin1}) || doc["dry_run"] != false {
		t.Errorf("result: %v", doc)
	}
	if _, has := doc["targets"]; has {
		t.Error("targets belong to previews, not to the result of a real run")
	}
	calls := srv.Calls("torrents/delete")
	if len(calls) != 1 || calls[0].Params.Get("hashes") != hGamma+"|"+hTwin1 || calls[0].Params.Get("deleteFiles") != "true" {
		t.Errorf("request: %+v", calls)
	}
	if n := run(t, srv, "torrent", "count").ok()["count"].(float64); n != 4 {
		t.Errorf("%v torrents left, want 4", n)
	}
}

func TestBulkNeedsYesButHashesDoNot(t *testing.T) {
	for _, cmd := range [][]string{
		{"torrent", "stop"}, {"torrent", "start"}, {"torrent", "recheck"}, {"torrent", "reannounce"},
		{"torrent", "move", "--to", "/downloads/x"}, {"torrent", "set", "--dl-limit", "1000"},
		{"torrent", "queue", "top"}, {"torrent", "tag", "add", "--tags", "x"},
	} {
		srv := fixture(t)
		for _, selector := range [][]string{{"--all"}, {"--filter", "completed"}, {"--category", "movies"}, {"--tag", "iso"}, {"--name", "twin"}} {
			e := run(t, srv, append(append([]string{}, cmd...), selector...)...).fails(output.CodeConfirmationRequired)
			if len(details(e)["targets"].([]any)) == 0 {
				t.Errorf("%v %v: confirmation must list the targets", cmd, selector)
			}
		}
		noMutations(t, srv, strings.Join(cmd, " ")+" without --yes")
		run(t, srv, append(append([]string{}, cmd...), hAlpha, hBeta)...).ok()
		if len(srv.Mutations()) == 0 {
			t.Errorf("%v with explicit hashes must run without --yes", cmd)
		}
		srv.ResetCalls()
		run(t, srv, append(append([]string{}, cmd...), "--category", "movies", "--yes")...).ok()
		if len(srv.Mutations()) == 0 {
			t.Errorf("%v --yes must run", cmd)
		}
	}
}

func TestMutationNeedsASelector(t *testing.T) {
	srv := fixture(t)
	for _, cmd := range [][]string{{"torrent", "stop"}, {"torrent", "delete", "--yes"}, {"torrent", "delete", "--yes", "--delete-files"}} {
		e := run(t, srv, cmd...).fails(output.CodeInvalidArgument)
		if !strings.Contains(e["hint"].(string), "--all") {
			t.Errorf("%v: hint should list the selectors: %v", cmd, e["hint"])
		}
	}
	noMutations(t, srv, "a command without a selector")
}

func TestEmptySelectionIsSuccessWithCountZero(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "torrent", "stop", "--category", "linux", "--filter", "errored", "--yes").ok()
	if doc["count"].(float64) != 0 || len(doc["hashes"].([]any)) != 0 {
		t.Errorf("want count 0 and an empty hashes array: %v", doc)
	}
	noMutations(t, srv, "an empty selection")
}

func TestStartStopChangeState(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "stop", hAlpha, hBeta).ok()
	doc := run(t, srv, "torrent", "list", hAlpha, hBeta, "--fields", "hash,state").ok()
	states := map[string]any{}
	for _, tor := range doc["torrents"].([]any) {
		states[tor.(map[string]any)["hash"].(string)] = tor.(map[string]any)["state"]
	}
	if states[hAlpha] != "stoppedUP" || states[hBeta] != "stoppedDL" {
		t.Errorf("states after stop: %v", states)
	}
	run(t, srv, "torrent", "start", "--filter", "stopped", "--yes").ok()
	if n := run(t, srv, "torrent", "count", "--filter", "stopped").ok()["count"].(float64); n != 0 {
		t.Errorf("%v torrents still stopped", n)
	}
}

func TestAddReportsHashesAndStatuses(t *testing.T) {
	srv := fixture(t)
	path, hash := writeTorrent(t, "fresh.bin")
	magnet := "magnet:?xt=urn:btih:2222222222222222222222222222222222222222&dn=two"
	doc := run(t, srv, "torrent", "add", path, magnet, "magnet:?xt=urn:btih:"+strings.ToUpper(hAlpha), "--category", "new-cat", "--tags", "x,y", "--save-path", "/downloads/z").ok()
	if doc["count"].(float64) != 2 || doc["duplicate_count"].(float64) != 1 || doc["failed_count"].(float64) != 0 {
		t.Errorf("counts: %v", doc)
	}
	if !eq(strs(doc["hashes"]), []string{hash, "2222222222222222222222222222222222222222"}) {
		t.Errorf("hashes must list exactly the torrents this call added: %v", doc["hashes"])
	}
	added := doc["added"].([]any)
	first, third := added[0].(map[string]any), added[2].(map[string]any)
	if first["status"] != "added" || first["hash"] != hash || first["name"] != "fresh.bin" || first["source"] != path {
		t.Errorf("file entry: %v", first)
	}
	if third["status"] != "duplicate" || third["hash"] != hAlpha {
		t.Errorf("an existing torrent must be reported as duplicate with its hash: %v", third)
	}
	calls := srv.Calls("torrents/add")
	if len(calls) != 2 {
		t.Fatalf("want one request per new source and none for the duplicate, got %d", len(calls))
	}
	if len(calls[0].Files["torrents"]) != 1 || calls[0].Params.Get("category") != "new-cat" || calls[0].Params.Get("tags") != "x,y" ||
		calls[0].Params.Get("savepath") != "/downloads/z" || calls[0].Params.Get("autoTMM") != "false" {
		t.Errorf("file request: %v", calls[0].Params)
	}
	if calls[1].Params.Get("urls") != magnet {
		t.Errorf("magnet request: %v", calls[1].Params)
	}
	// The returned hash is immediately usable.
	run(t, srv, "torrent", "show", hash).ok()
}

func TestAddOptionsAreTranslated(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "add", "magnet:?xt=urn:btih:3333333333333333333333333333333333333333",
		"--stopped", "--skip-checking", "--sequential", "--first-last-piece", "--force-start", "--add-to-top",
		"--rename", "Nice", "--up-limit", "2048", "--dl-limit", "unlimited", "--ratio-limit", "1.5",
		"--seeding-time-limit", "90", "--inactive-seeding-time-limit", "unlimited", "--share-limit-action", "remove_with_content",
		"--auto-tmm", "true", "--content-layout", "no_subfolder", "--stop-condition", "metadata_received", "--download-path", "/tmp/inc").ok()
	p := srv.Calls("torrents/add")[0].Params
	want := map[string]string{
		"stopped": "true", "skip_checking": "true", "seedMode": "true", "sequentialDownload": "true",
		"firstLastPiecePrio": "true", "forced": "true", "addToTopOfQueue": "true", "rename": "Nice",
		"upLimit": "2048", "dlLimit": "0", "ratioLimit": "1.5", "seedingTimeLimit": "2",
		"inactiveSeedingTimeLimit": "-1", "shareLimitAction": "RemoveWithContent", "autoTMM": "true",
		"contentLayout": "NoSubfolder", "stopCondition": "MetadataReceived", "downloadPath": "/tmp/inc", "useDownloadPath": "true",
	}
	for k, v := range want {
		if got := p.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestAddURLResolvesHashFromServer(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "torrent", "add", "https://example.org/some.torrent").ok()
	entry := doc["added"].([]any)[0].(map[string]any)
	if entry["status"] != "added" || entry["hash"] != "eeee000000000000000000000000000000000001" || entry["name"] != "from-url" {
		t.Errorf("a URL source must end up with the hash the server assigned: %v", entry)
	}
	if !eq(strs(doc["hashes"]), []string{"eeee000000000000000000000000000000000001"}) {
		t.Errorf("hashes: %v", doc["hashes"])
	}
}

func TestAddOnOlderServerWithoutJSONReply(t *testing.T) {
	srv := fixture(t)
	srv.AppVersion = "v5.0.5"
	path, hash := writeTorrent(t, "old-server.bin")
	doc := run(t, srv, "torrent", "add", path, "https://example.org/a.torrent").ok()
	if !eq(strs(doc["hashes"]), []string{hash, "eeee000000000000000000000000000000000001"}) {
		t.Errorf("hashes on a server that only answers \"Ok.\": %v", doc["hashes"])
	}
}

func TestAddFailures(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "add").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "add", "magnet:?dn=nohash").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "add", "/no/such/file.torrent").fails(output.CodeNotFound)
	notTorrent := filepath.Join(t.TempDir(), "x.torrent")
	os.WriteFile(notTorrent, []byte("hello"), 0o644)
	run(t, srv, "torrent", "add", notTorrent).fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "add", "magnet:?xt=urn:btih:"+hBeta, "--up-limit", "1M").fails(output.CodeInvalidArgument)
	noMutations(t, srv, "an add with invalid arguments")

	// Every source rejected by the server: the command fails and says why.
	e := run(t, srv, "torrent", "add", "https://example.org/invalid.torrent").fails(output.CodeConflict)
	if details(e)["added"].([]any)[0].(map[string]any)["status"] != "failed" {
		t.Errorf("details.added must list the failed source: %v", details(e))
	}
	// Some rejected: success, with the failure counted and explained.
	doc := run(t, srv, "torrent", "add", "https://example.org/invalid.torrent", "magnet:?xt=urn:btih:4444444444444444444444444444444444444444").ok()
	if doc["count"].(float64) != 1 || doc["failed_count"].(float64) != 1 {
		t.Errorf("partial failure: %v", doc)
	}
	if doc["added"].([]any)[0].(map[string]any)["error"] == nil {
		t.Error("a failed source must carry an error text")
	}
}

func TestAddDryRunSendsNothing(t *testing.T) {
	srv := fixture(t)
	path, hash := writeTorrent(t, "dry.bin")
	doc := run(t, srv, "torrent", "add", path, "magnet:?xt=urn:btih:"+hAlpha, "--dry-run").ok()
	noMutations(t, srv, "torrent add --dry-run")
	added := doc["added"].([]any)
	if doc["dry_run"] != true || added[0].(map[string]any)["status"] != "would_add" || added[0].(map[string]any)["hash"] != hash ||
		added[1].(map[string]any)["status"] != "duplicate" {
		t.Errorf("dry run: %v", doc)
	}
}

func TestBareHashIsTreatedAsMagnet(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "torrent", "add", "5555555555555555555555555555555555555555").ok()
	if !eq(strs(doc["hashes"]), []string{"5555555555555555555555555555555555555555"}) {
		t.Errorf("hashes: %v", doc["hashes"])
	}
	if got := srv.Calls("torrents/add")[0].Params.Get("urls"); got != "magnet:?xt=urn:btih:5555555555555555555555555555555555555555" {
		t.Errorf("urls = %q", got)
	}
}

func TestSetIsIdempotentForToggles(t *testing.T) {
	srv := fixture(t)
	srv.Lock()
	srv.Torrent(hAlpha)["seq_dl"] = true
	srv.Unlock()
	run(t, srv, "torrent", "set", hAlpha, hBeta, "--sequential", "true").ok()
	calls := srv.Calls("torrents/toggleSequentialDownload")
	if len(calls) != 1 || calls[0].Params.Get("hashes") != hBeta {
		t.Fatalf("only the torrent whose value differs may be toggled: %+v", calls)
	}
	srv.ResetCalls()
	run(t, srv, "torrent", "set", hAlpha, hBeta, "--sequential", "true").ok()
	if n := len(srv.Calls("torrents/toggleSequentialDownload")); n != 0 {
		t.Errorf("repeating the command toggled again (%d calls); the API toggle must not be exposed as-is", n)
	}
}

func TestSetShareLimitsKeepsUnspecifiedValues(t *testing.T) {
	srv := fixture(t)
	srv.Lock()
	tor := srv.Torrent(hAlpha)
	tor["ratio_limit"], tor["seeding_time_limit"], tor["share_limit_action"] = 3.0, 120, "Stop"
	srv.Unlock()
	run(t, srv, "torrent", "set", hAlpha, hBeta, "--inactive-seeding-time-limit", "600").ok()
	calls := srv.Calls("torrents/setShareLimits")
	if len(calls) != 2 {
		t.Fatalf("torrents with different current limits need separate requests, got %d", len(calls))
	}
	var alpha, beta map[string]string
	for _, c := range calls {
		m := map[string]string{}
		for k := range c.Params {
			m[k] = c.Params.Get(k)
		}
		if m["hashes"] == hAlpha {
			alpha = m
		} else {
			beta = m
		}
	}
	if alpha["ratioLimit"] != "3" || alpha["seedingTimeLimit"] != "120" || alpha["shareLimitAction"] != "Stop" || alpha["inactiveSeedingTimeLimit"] != "10" || alpha["shareLimitsMode"] != "Default" {
		t.Errorf("alpha lost its other limits: %v", alpha)
	}
	if beta["ratioLimit"] != "-2" || beta["seedingTimeLimit"] != "-2" || beta["inactiveSeedingTimeLimit"] != "10" {
		t.Errorf("beta: %v", beta)
	}
}

func TestSetValidationAndErrors(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "set", hAlpha).fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "set", hAlpha, "--auto-tmm", "yes").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "set", hAlpha, "--dl-limit", "fast").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "set", hAlpha, "--ratio-limit", "-5").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "set", hAlpha, "--share-limit-action", "explode").fails(output.CodeInvalidArgument)
	noMutations(t, srv, "an invalid `torrent set`")

	e := run(t, srv, "torrent", "set", hAlpha, "--set-category", "nope").fails(output.CodeNotFound)
	if !strings.Contains(e["hint"].(string), "category create nope") || !eq(strs(details(e)["categories"]), []string{"linux", "movies"}) {
		t.Errorf("an unknown category must say how to create it and list the existing ones: %v", e)
	}
	e = run(t, srv, "torrent", "set", hAlpha, "--auto-tmm", "false", "--save-path", "/readonly/x").fails(output.CodeForbidden)
	if details(e)["failed_property"] != "save_path" {
		t.Errorf("details should name the property that failed: %v", details(e))
	}

	srv.AppVersion = "v5.0.5"
	e = run(t, srv, "torrent", "set", hAlpha, "--comment", "x").fails(output.CodeUnsupported)
	if details(e)["required_version"] != "5.2.0" {
		t.Errorf("details: %v", details(e))
	}
	if len(srv.Calls("torrents/setComment")) != 0 {
		t.Error("an unsupported feature must not be attempted")
	}
}

func TestSetCategoryAndRemoveCategory(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "set", "--category", "movies", "--set-category", "linux", "--yes").ok()
	if n := run(t, srv, "torrent", "count", "--category", "linux").ok()["count"].(float64); n != 3 {
		t.Errorf("linux now has %v torrents, want 3", n)
	}
	run(t, srv, "torrent", "set", hAlpha, "--set-category", "").ok()
	if c := srv.Calls("torrents/setCategory"); c[len(c)-1].Params.Get("category") != "" {
		t.Error("an empty --set-category must be sent as an empty category")
	}
}

func TestTagSetFallsBackOnServersWithoutSetTags(t *testing.T) {
	srv := fixture(t)
	srv.AppVersion = "v5.0.5"
	srv.Missing["torrents/setTags"] = true
	run(t, srv, "torrent", "tag", "set", hAlpha, "--tags", "only,this").ok()
	got := strs(run(t, srv, "torrent", "list", hAlpha, "--fields", "tags").ok()["torrents"].([]any)[0].(map[string]any)["tags"])
	if !eq(got, []string{"only", "this"}) {
		t.Errorf("tags after `tag set` on 5.0: %v", got)
	}
	run(t, srv, "torrent", "tag", "add", hAlpha).fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "tag", "set", hAlpha, "--tags", "").ok()
}

func TestQueueNeedsQueueing(t *testing.T) {
	srv := fixture(t)
	srv.Lock()
	srv.Prefs["queueing_enabled"] = false
	srv.Unlock()
	e := run(t, srv, "torrent", "queue", "top", hBeta).fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "queueing_enabled=true") {
		t.Errorf("hint should say how to enable queueing: %v", e["hint"])
	}
}

func TestMoveAndPathErrors(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "move", hAlpha).fails(output.CodeInvalidArgument)
	e := run(t, srv, "torrent", "move", hAlpha, "--to", "/proc/x").fails(output.CodeConflict)
	if details(e)["path"] != "/proc/x" || !strings.Contains(e["hint"].(string), "app ls") {
		t.Errorf("a bad path must be named and the hint must point at `app ls`: %v", e)
	}
	run(t, srv, "torrent", "move", hAlpha, "--to", "/downloads/archive").ok()
	if got := run(t, srv, "torrent", "list", hAlpha, "--fields", "save_path,auto_tmm").ok()["torrents"].([]any)[0].(map[string]any); got["save_path"] != "/downloads/archive" {
		t.Errorf("after move: %v", got)
	}
}

func TestExportWritesFileAndRefusesToOverwrite(t *testing.T) {
	srv := fixture(t)
	out := filepath.Join(t.TempDir(), "a.torrent")
	doc := run(t, srv, "torrent", "export", hAlpha, "--output", out).ok()
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if doc["path"] != out || int(doc["size"].(float64)) != len(data) || doc["hash"] != hAlpha {
		t.Errorf("result: %v", doc)
	}
	if _, err := torrentfile.Parse(data); err != nil {
		t.Errorf("the exported file is not a torrent: %v", err)
	}
	run(t, srv, "torrent", "export", hAlpha, "--output", out).fails(output.CodeConflict)
	run(t, srv, "torrent", "export", hAlpha, "--output", out, "--overwrite").ok()
	run(t, srv, "torrent", "export", hAlpha).fails(output.CodeInvalidArgument)

	srv.Lock()
	srv.Torrent(hBeta)["has_metadata"] = false
	srv.Unlock()
	missing := filepath.Join(t.TempDir(), "b.torrent")
	e := run(t, srv, "torrent", "export", hBeta, "--output", missing).fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "--until metadata") {
		t.Errorf("hint: %v", e["hint"])
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("a failed export must not leave a file behind")
	}
	entries, _ := os.ReadDir(filepath.Dir(missing))
	if len(entries) != 0 {
		t.Errorf("temporary files were left behind: %v", entries)
	}
}

// fastWait makes one --timeout/--interval "second" last 20 ms.
func fastWait(t *testing.T) {
	t.Helper()
	old := waitUnit
	waitUnit = 20 * time.Millisecond
	t.Cleanup(func() { waitUnit = old })
}

func TestWaitReturnsWhenConditionIsReached(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	go func() {
		time.Sleep(60 * time.Millisecond)
		srv.Lock()
		tor := srv.Torrent(hBeta)
		tor["state"], tor["progress"] = "stalledUP", 1.0
		srv.Unlock()
	}()
	doc := run(t, srv, "wait", hBeta, "--until", "completed", "--timeout", "100", "--interval", "1").ok()
	tor := doc["torrents"].([]any)[0].(map[string]any)
	if doc["reached"] != true || tor["state"] != "stalledUP" || tor["satisfied"] != true || tor["content_path"] != "/downloads/beta" {
		t.Errorf("result: %v", doc)
	}
	if len(srv.Calls("torrents/info")) < 2 {
		t.Error("wait should have polled more than once")
	}
}

func TestWaitTimeoutCarriesLastState(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	e := run(t, srv, "wait", hBeta, "--until", "completed", "--timeout", "3", "--interval", "1").fails(output.CodeTimeout)
	d := details(e)
	if !eq(strs(d["pending"]), []string{hBeta}) || d["condition"] != "completed" {
		t.Errorf("details: %v", d)
	}
	tor := d["torrents"].([]any)[0].(map[string]any)
	if tor["state"] != "downloading" || tor["progress"].(float64) != 0.5 || tor["satisfied"] != false {
		t.Errorf("the last observed state must be in details.torrents: %v", tor)
	}
	// --timeout 0 checks exactly once.
	srv.ResetCalls()
	run(t, srv, "wait", hBeta, "--until", "completed", "--timeout", "0").fails(output.CodeTimeout)
	if n := len(srv.Calls("torrents/info")); n != 1 {
		t.Errorf("--timeout 0 made %d list requests, want 1", n)
	}
	run(t, srv, "wait", hAlpha, "--until", "completed", "--timeout", "0").ok()
}

func TestWaitFailsFastOnHopelessStates(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	start := time.Now()
	e := run(t, srv, "wait", hDelta, "--until", "completed", "--timeout", "500").fails(output.CodeWaitFailed)
	if time.Since(start) > 2*time.Second {
		t.Error("an errored torrent must fail immediately, not after the timeout")
	}
	if !strings.Contains(e["hint"].(string), "torrent show") {
		t.Errorf("hint should name the diagnostic command: %v", e["hint"])
	}
	failed := details(e)["failed"].([]any)[0].(map[string]any)
	if failed["hash"] != hDelta || failed["state"] != "error" {
		t.Errorf("details.failed: %v", failed)
	}

	// A stopped download cannot complete: say so and say how to fix it,
	// well before the timeout.
	start = time.Now()
	e = run(t, srv, "wait", hGamma, "--until", "completed", "--timeout", "500", "--interval", "1").fails(output.CodeWaitFailed)
	if !strings.Contains(e["hint"].(string), "torrent start") {
		t.Errorf("hint: %v", e["hint"])
	}
	if took := time.Since(start); took > 100*waitUnit {
		t.Errorf("a stopped torrent took %s to be reported", took)
	}
	// When the deadline comes before the grace period ends, the stopped
	// state is still the more useful thing to report than a bare timeout.
	run(t, srv, "wait", hGamma, "--until", "completed", "--timeout", "2", "--interval", "1").fails(output.CodeWaitFailed)
	run(t, srv, "wait", hGamma, "--until", "completed", "--timeout", "0").fails(output.CodeWaitFailed)

	// ... but qBittorrent reports state changes with a delay, so a torrent
	// that was started a moment ago still reads as stopped for several
	// checks. That must not be reported as a failure.
	go func() {
		time.Sleep(3 * waitUnit)
		srv.Lock()
		srv.Torrent(hGamma)["state"] = "stalledUP"
		srv.Unlock()
	}()
	run(t, srv, "wait", hGamma, "--until", "completed", "--timeout", "500", "--interval", "1").ok()

	// Removal while waiting for something else.
	go func() {
		time.Sleep(30 * time.Millisecond)
		srv.Lock()
		srv.Torrents = srv.Torrents[:1]
		srv.Unlock()
	}()
	e = run(t, srv, "wait", hBeta, "--until", "completed", "--timeout", "500", "--interval", "1").fails(output.CodeWaitFailed)
	if details(e)["torrents"].([]any)[0].(map[string]any)["state"] != "removed" {
		t.Errorf("details: %v", details(e))
	}
}

func TestWaitConditions(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	run(t, srv, "wait", hAlpha, "--until", "seeding", "--timeout", "0").ok()
	run(t, srv, "wait", hAlpha, "--until", "metadata", "--timeout", "0").ok()
	run(t, srv, "wait", hGamma, "--until", "stopped", "--timeout", "0").ok()
	run(t, srv, "wait", hDelta, "--until", "state:error", "--timeout", "0").ok()
	run(t, srv, "wait", hAlpha, hBeta, "--until", "completed", "--timeout", "0").fails(output.CodeTimeout)
	doc := run(t, srv, "wait", hAlpha, hBeta, "--until", "completed", "--timeout", "0", "--any").ok()
	sat := map[string]any{}
	for _, tor := range doc["torrents"].([]any) {
		sat[tor.(map[string]any)["hash"].(string)] = tor.(map[string]any)["satisfied"]
	}
	if sat[hAlpha] != true || sat[hBeta] != false {
		t.Errorf("--any must still report each torrent's own status: %v", sat)
	}

	go func() {
		time.Sleep(30 * time.Millisecond)
		srv.Lock()
		srv.Torrents = srv.Torrents[1:]
		srv.Unlock()
	}()
	doc = run(t, srv, "wait", hAlpha, "--until", "removed", "--timeout", "500", "--interval", "1").ok()
	if doc["torrents"].([]any)[0].(map[string]any)["state"] != "removed" {
		t.Errorf("removed: %v", doc)
	}

	run(t, srv, "wait", hBeta).fails(output.CodeInvalidArgument)
	run(t, srv, "wait", hBeta, "--until", "done").fails(output.CodeInvalidArgument)
	run(t, srv, "wait", hBeta, "--until", "state:flying").fails(output.CodeInvalidArgument)
	run(t, srv, "wait", "--until", "completed").fails(output.CodeInvalidArgument)
	run(t, srv, "wait", "--category", "linux", "--filter", "errored", "--until", "completed").fails(output.CodeNotFound)
	run(t, srv, "wait", hBeta, "--until", "completed", "--interval", "0").fails(output.CodeInvalidArgument)
}

// Further invocations so that every endpoint a command declares is requested
// by a tested invocation (see TestEndpointsAreActuallyCalled).
var _ = cases("torrent set",
	contractCase{args: []string{hBeta, "--auto-tmm", "false", "--force-start", "true", "--super-seeding", "true", "--first-last-piece", "true",
		"--up-limit", "2048", "--comment", "note", "--save-path", "/downloads/x", "--download-path", "/downloads/incomplete",
		"--seeding-time-limit", "3600", "--share-limit-action", "stop"}},
)
var _ = cases("torrent files rename", contractCase{args: []string{hAlpha, "--from", "alpha/sub", "--to", "alpha/dir", "--folder"}})
var _ = cases("transfer limits set", contractCase{args: []string{"--up", "4096", "--dl", "8192", "--yes"}})
