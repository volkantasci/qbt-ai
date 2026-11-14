package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbttest"
)

func tmpOut(name string) func(t *testing.T, s *qbttest.Server) []string {
	return func(t *testing.T, s *qbttest.Server) []string {
		return []string{"--output", filepath.Join(t.TempDir(), name)}
	}
}

func withTracker(t *testing.T, s *qbttest.Server) []string {
	s.Lock()
	s.Torrent(hAlpha)["_trackers"] = []map[string]any{
		{"url": "http://one.invalid/announce", "status": 2, "tier": 0, "msg": "", "num_peers": 3, "num_seeds": 2, "num_leeches": 1, "num_downloaded": 9},
	}
	s.Torrent(hAlpha)["_webseeds"] = []string{"http://seed.invalid/f"}
	s.Unlock()
	return nil
}

func metadataReady(t *testing.T, s *qbttest.Server) []string {
	s.Lock()
	s.State["metadata_after"] = 1
	s.Unlock()
	return nil
}

const magnet9 = "magnet:?xt=urn:btih:9999999999999999999999999999999999999999&dn=nine"

var _ = cases("torrent files list", contractCase{args: []string{hAlpha}}, contractCase{args: []string{hBeta, "--index", "1"}})
var _ = cases("torrent files set-priority", contractCase{args: []string{hBeta, "--index", "1", "--priority", "skip"}}, contractCase{args: []string{hBeta, "--all-files", "--priority", "high", "--dry-run"}})
var _ = cases("torrent files rename", contractCase{args: []string{hAlpha, "--from", "alpha/a.bin", "--to", "alpha/z.bin"}})
var _ = cases("torrent files download", contractCase{args: []string{hAlpha, "--file", "0"}, setup: tmpOut("a.bin")})
var _ = cases("torrent trackers list", contractCase{args: []string{hAlpha}, setup: withTracker})
var _ = cases("torrent trackers add", contractCase{args: []string{hAlpha, "http://new.invalid/announce"}})
var _ = cases("torrent trackers edit", contractCase{args: []string{hAlpha, "--url", "http://one.invalid/announce", "--new-url", "http://two.invalid/announce", "--tier", "1"}, setup: withTracker})
var _ = cases("torrent trackers remove", contractCase{args: []string{hAlpha, "http://one.invalid/announce"}, setup: withTracker})
var _ = cases("torrent webseeds list", contractCase{args: []string{hAlpha}, setup: withTracker})
var _ = cases("torrent webseeds add", contractCase{args: []string{hAlpha, "http://mirror.invalid/a b.iso"}})
var _ = cases("torrent webseeds edit", contractCase{args: []string{hAlpha, "--url", "http://seed.invalid/f", "--new-url", "http://seed2.invalid/f"}, setup: withTracker})
var _ = cases("torrent webseeds remove", contractCase{args: []string{hAlpha, "http://seed.invalid/f"}, setup: withTracker})
var _ = cases("torrent peers list", contractCase{args: []string{hAlpha}}, contractCase{args: []string{hBeta}, setup: func(t *testing.T, s *qbttest.Server) []string {
	s.Lock()
	s.Torrent(hBeta)["_peers"] = map[string]any{"10.0.0.5:6881": map[string]any{
		"ip": "10.0.0.5", "port": 6881, "client": "qBittorrent/5.3.0", "connection": "BT", "country_code": "",
		"flags": "D", "flags_desc": "D = interested(local) and unchoked(peer)", "progress": 1.0, "dl_speed": 50000,
		"up_speed": 0, "downloaded": 100000, "uploaded": 0, "relevance": 1.0, "contribution": 0.5, "files": "beta/a.bin",
	}}
	s.Unlock()
	return nil
}})
var _ = cases("torrent peers add", contractCase{args: []string{hAlpha, "--peer", "10.0.0.5:6881"}})
var _ = cases("torrent pieces", contractCase{args: []string{hBeta}}, contractCase{args: []string{hBeta, "--states", "--hashes", "--availability"}})
var _ = cases("torrent ssl get", contractCase{args: []string{hAlpha}})
var _ = cases("torrent ssl set", contractCase{args: []string{hAlpha}, setup: func(t *testing.T, s *qbttest.Server) []string {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "c.pem"), []byte("-----BEGIN CERTIFICATE-----\nx\n-----END CERTIFICATE-----\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "k.pem"), []byte("-----BEGIN PRIVATE KEY-----\nsecretkey\n-----END PRIVATE KEY-----\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "d.pem"), []byte("-----BEGIN DH PARAMETERS-----\nx\n-----END DH PARAMETERS-----\n"), 0o600)
	return []string{"--certificate-file", filepath.Join(dir, "c.pem"), "--private-key-file", filepath.Join(dir, "k.pem"), "--dh-params-file", filepath.Join(dir, "d.pem")}
}})
var _ = cases("torrent metadata fetch", contractCase{args: []string{magnet9}}, contractCase{args: []string{hAlpha}})
var _ = cases("torrent metadata parse", contractCase{setup: func(t *testing.T, s *qbttest.Server) []string {
	p, _ := writeTorrent(t, "parse-me.bin")
	return []string{p}
}})
var _ = cases("torrent metadata save", contractCase{args: []string{magnet9}, setup: func(t *testing.T, s *qbttest.Server) []string {
	s.Lock()
	s.State["metadata_ready:9999999999999999999999999999999999999999"] = true
	s.Unlock()
	return []string{"--output", filepath.Join(t.TempDir(), "m.torrent")}
}})
var _ = cases("category list", contractCase{})
var _ = cases("category create", contractCase{args: []string{"books", "--save-path", "/downloads/books", "--download-path", "/tmp/books"}})
var _ = cases("category edit", contractCase{args: []string{"movies", "--save-path", "/mnt/movies"}})
var _ = cases("category remove", contractCase{args: []string{"movies", "--yes"}}, contractCase{args: []string{"movies", "linux", "--dry-run"}})
var _ = cases("tag list", contractCase{})
var _ = cases("tag create", contractCase{args: []string{"keep", "archive"}})
var _ = cases("tag delete", contractCase{args: []string{"old", "--yes"}})

func TestFilesListAndPriorities(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "torrent", "files", "list", hBeta).ok()
	files := doc["files"].([]any)
	f0 := files[0].(map[string]any)
	if doc["count"].(float64) != 2 || f0["path"] != "beta/a.bin" || f0["priority"] != "normal" || f0["availability"] != nil || f0["index"].(float64) != 0 {
		t.Errorf("files: %v", doc)
	}
	run(t, srv, "torrent", "files", "set-priority", hBeta, "--index", "1", "--priority", "skip").ok()
	call := srv.Calls("torrents/filePrio")[0]
	if call.Params.Get("id") != "1" || call.Params.Get("priority") != "0" || call.Params.Get("hash") != hBeta {
		t.Errorf("request: %v", call.Params)
	}
	got := run(t, srv, "torrent", "files", "list", hBeta, "--index", "1").ok()["files"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["priority"] != "skip" {
		t.Errorf("after skip: %v", got)
	}
	run(t, srv, "torrent", "files", "set-priority", hBeta, "--all-files", "--priority", "maximum").ok()
	if c := srv.Calls("torrents/filePrio"); c[len(c)-1].Params.Get("id") != "0|1" || c[len(c)-1].Params.Get("priority") != "7" {
		t.Errorf("--all-files request: %v", c[len(c)-1].Params)
	}

	for _, bad := range [][]string{
		{hBeta, "--priority", "skip"},                                // no files chosen
		{hBeta, "--index", "0", "--all-files", "--priority", "skip"}, // both
		{hBeta, "--index", "0"},                                      // no priority
		{hBeta, "--index", "0", "--priority", "urgent"},
		{hBeta, "--index", "x", "--priority", "skip"},
	} {
		run(t, srv, append([]string{"torrent", "files", "set-priority"}, bad...)...).fails(output.CodeInvalidArgument)
	}
	e := run(t, srv, "torrent", "files", "set-priority", hBeta, "--index", "9", "--priority", "high").fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "torrent files list") {
		t.Errorf("hint: %v", e["hint"])
	}

	srv.Lock()
	srv.Torrent(hGamma)["has_metadata"] = false
	srv.Unlock()
	e = run(t, srv, "torrent", "files", "list", hGamma).fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "--until metadata") {
		t.Errorf("a torrent without metadata should point at `wait --until metadata`: %v", e["hint"])
	}
}

func TestFilesRenameAndDownload(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "files", "rename", hAlpha, "--from", "alpha/sub", "--to", "alpha/moved", "--folder").ok()
	if c := srv.Calls("torrents/renameFolder"); len(c) != 1 || c[0].Params.Get("oldPath") != "alpha/sub" || c[0].Params.Get("newPath") != "alpha/moved" {
		t.Errorf("renameFolder: %+v", c)
	}
	if p := run(t, srv, "torrent", "files", "list", hAlpha).ok()["files"].([]any)[1].(map[string]any)["path"]; p != "alpha/moved/b.bin" {
		t.Errorf("path after folder rename: %v", p)
	}
	run(t, srv, "torrent", "files", "rename", hAlpha, "--from", "alpha/nope", "--to", "alpha/x").fails(output.CodeConflict)
	run(t, srv, "torrent", "files", "rename", hAlpha, "--from", "alpha/a.bin").fails(output.CodeInvalidArgument)

	out := filepath.Join(t.TempDir(), "a.bin")
	doc := run(t, srv, "torrent", "files", "download", hAlpha, "--file", "0", "--output", out).ok()
	data, _ := os.ReadFile(out)
	if string(data) != "content of alpha/a.bin" || int(doc["size"].(float64)) != len(data) {
		t.Errorf("downloaded %q, doc %v", data, doc)
	}
	if strings.Contains(run(t, srv, "torrent", "files", "download", hAlpha, "--file", "0", "--output", out, "--overwrite").stdout, "content of") {
		t.Error("file content must never be printed to stdout")
	}
	run(t, srv, "torrent", "files", "download", hBeta, "--file", "0", "--output", filepath.Join(t.TempDir(), "b")).fails(output.CodeConflict)
	srv.AppVersion = "v5.2.4"
	e := run(t, srv, "torrent", "files", "download", hAlpha, "--file", "0", "--output", filepath.Join(t.TempDir(), "c")).fails(output.CodeUnsupported)
	if details(e)["required_version"] != "5.3.0" {
		t.Errorf("details: %v", details(e))
	}
}

func TestTrackerCommands(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "trackers", "add", hAlpha, "http://one.invalid/announce", "http://two.invalid/announce").ok()
	if got := srv.Calls("torrents/addTrackers")[0].Params.Get("urls"); got != "http://one.invalid/announce\nhttp://two.invalid/announce" {
		t.Errorf("urls must be newline-separated: %q", got)
	}
	list := run(t, srv, "torrent", "trackers", "list", hAlpha).ok()
	if list["count"].(float64) != 5 {
		t.Errorf("want 3 pseudo-trackers + 2, got %v", list["count"])
	}
	run(t, srv, "torrent", "trackers", "edit", hAlpha, "--url", "http://one.invalid/announce", "--tier", "3").ok()
	call := srv.Calls("torrents/editTracker")[0]
	if call.Params.Get("url") != "http://one.invalid/announce" || call.Params.Get("origUrl") != "http://one.invalid/announce" || call.Params.Get("tier") != "3" || call.Params.Has("newUrl") {
		t.Errorf("editTracker: %v", call.Params)
	}
	run(t, srv, "torrent", "trackers", "edit", hAlpha, "--url", "http://one.invalid/announce").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "trackers", "edit", hAlpha, "--url", "http://one.invalid/announce", "--tier", "999").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "trackers", "edit", hAlpha, "--url", "http://gone.invalid/", "--new-url", "http://x.invalid/").fails(output.CodeConflict)

	// The API ignores unknown URLs silently; the tool must not.
	srv.ResetCalls()
	e := run(t, srv, "torrent", "trackers", "remove", hAlpha, "http://typo.invalid/announce").fails(output.CodeNotFound)
	if !eq(strs(details(e)["trackers"]), []string{"http://one.invalid/announce", "http://two.invalid/announce"}) {
		t.Errorf("details.trackers: %v", details(e))
	}
	noMutations(t, srv, "removing an unknown tracker")
	run(t, srv, "torrent", "trackers", "remove", hAlpha, "http://one.invalid/announce", "http://two.invalid/announce").ok()
	if got := srv.Calls("torrents/removeTrackers")[0].Params.Get("urls"); got != "http://one.invalid/announce|http://two.invalid/announce" {
		t.Errorf("urls must be pipe-separated: %q", got)
	}

	// 5.0 names the parameter origUrl and has no tier.
	srv.AppVersion = "v5.0.5"
	run(t, srv, "torrent", "trackers", "add", hBeta, "http://old.invalid/a").ok()
	run(t, srv, "torrent", "trackers", "edit", hBeta, "--url", "http://old.invalid/a", "--new-url", "http://new.invalid/a").ok()
	run(t, srv, "torrent", "trackers", "edit", hBeta, "--url", "http://new.invalid/a", "--tier", "1").fails(output.CodeUnsupported)
}

func TestWebSeedCommands(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "webseeds", "add", hAlpha, "http://a.invalid/x y.iso", "http://b.invalid/f").ok()
	seeds := run(t, srv, "torrent", "webseeds", "list", hAlpha).ok()["webseeds"].([]any)
	if len(seeds) != 2 || seeds[0].(map[string]any)["url"] != "http://a.invalid/x y.iso" {
		t.Errorf("a URL with a space must survive the pipe-separated encoding: %v", seeds)
	}
	run(t, srv, "torrent", "webseeds", "edit", hAlpha, "--url", "http://b.invalid/f", "--new-url", "http://c.invalid/f").ok()
	run(t, srv, "torrent", "webseeds", "remove", hAlpha, "http://a.invalid/x y.iso").ok()
	seeds = run(t, srv, "torrent", "webseeds", "list", hAlpha).ok()["webseeds"].([]any)
	if len(seeds) != 1 || seeds[0].(map[string]any)["url"] != "http://c.invalid/f" {
		t.Errorf("after edit and remove: %v", seeds)
	}
	srv.AppVersion = "v5.0.5"
	run(t, srv, "torrent", "webseeds", "add", hAlpha, "http://z.invalid/f").fails(output.CodeUnsupported)
	run(t, srv, "torrent", "webseeds", "list", hAlpha).ok()
}

func TestPeersAddUsesFlagAndSelectors(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "peers", "add", hAlpha).fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "peers", "add", hAlpha, "--peer", "not-an-address").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "peers", "add", "--category", "movies", "--peer", "10.0.0.5:6881").fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed bulk peers add")
	doc := run(t, srv, "torrent", "peers", "add", "--category", "movies", "--peer", "10.0.0.5:6881", "--peer", "[2001:db8::1]:6881", "--yes").ok()
	call := srv.Calls("torrents/addPeers")[0]
	if call.Params.Get("peers") != "10.0.0.5:6881|[2001:db8::1]:6881" || call.Params.Get("hashes") != hGamma+"|"+hTwin1 {
		t.Errorf("request: %v", call.Params)
	}
	results := doc["params"].(map[string]any)["results"].(map[string]any)
	if results[hGamma].(map[string]any)["added"].(float64) != 2 {
		t.Errorf("per-torrent results: %v", results)
	}
}

func TestPiecesSummaryByDefault(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "torrent", "pieces", hBeta).ok()
	if doc["pieces_num"].(float64) != 13 || doc["have"].(float64) != 6 || doc["downloading"].(float64) != 1 || doc["missing"].(float64) != 6 {
		t.Errorf("summary: %v", doc)
	}
	if doc["states"] != nil || doc["hashes"] != nil || doc["availability"] != nil {
		t.Error("the per-piece arrays must be opt-in: they can be very large")
	}
	if len(srv.Calls("torrents/pieceHashes")) != 0 {
		t.Error("piece hashes were requested without --hashes")
	}
	doc = run(t, srv, "torrent", "pieces", hBeta, "--states", "--hashes", "--availability").ok()
	states := strs(doc["states"])
	if len(states) != 13 || states[0] != "have" || states[6] != "downloading" || states[12] != "missing" || len(doc["hashes"].([]any)) != 13 || len(doc["availability"].([]any)) != 13 {
		t.Errorf("arrays: %v", doc)
	}
	srv.AppVersion = "v5.1.4"
	run(t, srv, "torrent", "pieces", hBeta, "--availability").fails(output.CodeUnsupported)
}

func TestSSLPrivateKeyIsRedacted(t *testing.T) {
	srv := fixture(t)
	srv.Lock()
	srv.Torrent(hAlpha)["_ssl"] = map[string]any{"ssl_certificate": "CERT", "ssl_private_key": "VERY-SECRET-KEY", "ssl_dh_params": "DH"}
	srv.Unlock()
	r := run(t, srv, "torrent", "ssl", "get", hAlpha)
	doc := r.ok()
	if strings.Contains(r.stdout, "VERY-SECRET-KEY") || doc["private_key"] != "<redacted>" || doc["certificate"] != "CERT" {
		t.Errorf("the private key must be redacted by default: %s", r.stdout)
	}
	if got := run(t, srv, "torrent", "ssl", "get", hAlpha, "--show-secrets").ok()["private_key"]; got != "VERY-SECRET-KEY" {
		t.Errorf("--show-secrets: %v", got)
	}
	if got := run(t, srv, "torrent", "ssl", "get", hBeta).ok(); got["private_key"] != nil || got["certificate"] != nil {
		t.Errorf("no SSL parameters: %v", got)
	}
	bad := filepath.Join(t.TempDir(), "bad.pem")
	os.WriteFile(bad, []byte("nope"), 0o600)
	r = run(t, srv, "torrent", "ssl", "set", hAlpha, "--certificate-file", bad, "--private-key-file", bad, "--dh-params-file", bad)
	r.fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "ssl", "set", hAlpha, "--certificate-file", bad).fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "ssl", "set", hAlpha, "--certificate-file", "/no/such", "--private-key-file", bad, "--dh-params-file", bad).fails(output.CodeNotFound)
}

func TestMetadataFetchPollsUntilReady(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	doc := run(t, srv, "torrent", "metadata", "fetch", magnet9).ok()
	tor := doc["torrents"].([]any)[0].(map[string]any)
	if tor["status"] != "pending" || tor["hash"] != "9999999999999999999999999999999999999999" || tor["name"] != nil || len(tor["files"].([]any)) != 0 {
		t.Errorf("pending metadata: %v", tor)
	}
	// The server percent-decodes `source`, so the magnet must arrive encoded.
	if got := srv.Calls("torrents/fetchMetadata")[0].Params.Get("source"); !strings.HasPrefix(got, "magnet%3A%3Fxt%3Durn%3Abtih%3A9999") {
		t.Errorf("source = %q, want it percent-encoded", got)
	}
	e := run(t, srv, "torrent", "metadata", "fetch", magnet9, "--timeout", "3").fails(output.CodeTimeout)
	if details(e)["hash"] != "9999999999999999999999999999999999999999" {
		t.Errorf("details: %v", details(e))
	}
	out := filepath.Join(t.TempDir(), "m.torrent")
	e = run(t, srv, "torrent", "metadata", "save", magnet9, "--output", out).fails(output.CodeConflict)
	if !strings.Contains(e["hint"].(string), "metadata fetch") {
		t.Errorf("hint: %v", e["hint"])
	}

	srv.Lock()
	srv.State["metadata_after"] = 8 // ready on a later request
	srv.Unlock()
	doc = run(t, srv, "torrent", "metadata", "fetch", magnet9, "--timeout", "500").ok()
	tor = doc["torrents"].([]any)[0].(map[string]any)
	if tor["status"] != "ready" || tor["name"] != "fetched" || tor["total_size"].(float64) != 200000 || len(tor["files"].([]any)) != 2 {
		t.Errorf("ready metadata: %v", tor)
	}
	run(t, srv, "torrent", "metadata", "save", magnet9, "--output", out).ok()
	if _, err := os.Stat(out); err != nil {
		t.Errorf("metadata save wrote nothing: %v", err)
	}

	run(t, srv, "torrent", "metadata", "fetch", "nonsense").fails(output.CodeInvalidArgument)
	run(t, srv, "torrent", "metadata", "parse", "/no/such.torrent").fails(output.CodeNotFound)
	srv.AppVersion = "v5.1.4"
	run(t, srv, "torrent", "metadata", "fetch", magnet9).fails(output.CodeUnsupported)
}

func TestCategoryCommands(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "category", "list").ok()
	cats := map[string]map[string]any{}
	for _, c := range doc["categories"].([]any) {
		cats[c.(map[string]any)["name"].(string)] = c.(map[string]any)
	}
	if doc["count"].(float64) != 2 || cats["movies"]["torrent_count"].(float64) != 2 || cats["linux"]["torrent_count"].(float64) != 1 {
		t.Errorf("list: %v", doc)
	}
	if cats["movies"]["save_path"] != nil || cats["movies"]["download_path_mode"] != "default" {
		t.Errorf("an empty save path means default and must be null: %v", cats["movies"])
	}

	run(t, srv, "category", "create", "books", "--save-path", "/downloads/books").ok()
	e := run(t, srv, "category", "create", "books").fails(output.CodeConflict)
	if !strings.Contains(e["message"].(string), "already exists") {
		t.Errorf("message: %v", e["message"])
	}
	e = run(t, srv, "category", "create", "/bad/").fails(output.CodeConflict)
	if !strings.Contains(e["message"].(string), "rejected the category name") {
		t.Errorf("message: %v", e["message"])
	}

	run(t, srv, "category", "edit", "books").fails(output.CodeInvalidArgument)
	run(t, srv, "category", "edit", "nope", "--save-path", "/x").fails(output.CodeNotFound)
	edit := run(t, srv, "category", "edit", "books", "--download-path", "/tmp/books").ok()
	call := srv.Calls("torrents/editCategory")[0]
	if call.Params.Get("savePath") != "/downloads/books" || call.Params.Get("downloadPathEnabled") != "true" || call.Params.Get("downloadPath") != "/tmp/books" {
		t.Errorf("an edit that does not mention the save path must resend the current one: %v", call.Params)
	}
	if edit["changes"].([]any)[0].(map[string]any)["key"] != "download_path" {
		t.Errorf("changes: %v", edit["changes"])
	}
	run(t, srv, "category", "edit", "books", "--download-path-mode", "disabled").ok()
	for _, c := range run(t, srv, "category", "list").ok()["categories"].([]any) {
		if cm := c.(map[string]any); cm["name"] == "books" && (cm["download_path_mode"] != "disabled" || cm["download_path"] != nil || cm["save_path"] != "/downloads/books") {
			t.Errorf("books after edits: %v", cm)
		}
	}
	run(t, srv, "category", "edit", "books", "--download-path", "/x", "--download-path-mode", "disabled").fails(output.CodeInvalidArgument)

	// Remove: always confirmed, and the confirmation says what happens to
	// the torrents.
	srv.ResetCalls()
	e = run(t, srv, "category", "remove", "movies").fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed category remove")
	d := details(e)
	if !eq(strs(d["items"]), []string{"movies"}) || d["params"].(map[string]any)["torrents_uncategorized"].(float64) != 2 {
		t.Errorf("confirmation details: %v", d)
	}
	if !strings.Contains(e["message"].(string), "no torrent or data is deleted") {
		t.Errorf("message should say that nothing is deleted: %v", e["message"])
	}
	run(t, srv, "category", "remove", "movies", "nope", "--yes").fails(output.CodeNotFound)
	noMutations(t, srv, "a remove that names an unknown category")
	run(t, srv, "category", "remove", "movies", "books", "--yes").ok()
	if got := srv.Calls("torrents/removeCategories")[0].Params.Get("categories"); got != "movies\nbooks" {
		t.Errorf("categories must be newline-separated: %q", got)
	}
	if n := run(t, srv, "torrent", "count").ok()["count"].(float64); n != 6 {
		t.Errorf("removing a category must not remove torrents; %v left", n)
	}
}

func TestTagCommands(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "tag", "list").ok()
	tags := doc["tags"].([]any)
	if doc["count"].(float64) != 3 || tags[0].(map[string]any)["name"] != "iso" || tags[0].(map[string]any)["torrent_count"].(float64) != 1 {
		t.Errorf("tag list must be sorted and counted: %v", doc)
	}
	run(t, srv, "tag", "create", "keep", "archive").ok()
	run(t, srv, "tag", "create", "a,b").fails(output.CodeInvalidArgument)
	if n := run(t, srv, "tag", "list").ok()["count"].(float64); n != 5 {
		t.Errorf("tags after create: %v", n)
	}
	srv.ResetCalls()
	e := run(t, srv, "tag", "delete", "iso").fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed tag delete")
	if details(e)["params"].(map[string]any)["torrents_per_tag"].(map[string]any)["iso"].(float64) != 1 {
		t.Errorf("details: %v", details(e))
	}
	e = run(t, srv, "tag", "delete", "isos", "--yes").fails(output.CodeNotFound)
	if !strings.Contains(e["hint"].(string), "iso") {
		t.Errorf("hint: %v", e["hint"])
	}
	run(t, srv, "tag", "delete", "iso", "old", "--yes").ok()
	if got := strs(run(t, srv, "torrent", "list", hAlpha, "--fields", "tags").ok()["torrents"].([]any)[0].(map[string]any)["tags"]); !eq(got, []string{"test"}) {
		t.Errorf("alpha's tags after deleting iso: %v", got)
	}
}
