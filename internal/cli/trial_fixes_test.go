package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/volkantasci/qbt-ai/internal/output"
)

// These tests cover behaviour that was changed after an agent that had only
// the skill tried the tool on a real server and reported where it stumbled.

func TestWaitRemovedAcceptsTorrentsThatAreAlreadyGone(t *testing.T) {
	fastWait(t)
	srv := fixture(t)
	srv.Lock()
	srv.Torrents = srv.Torrents[1:] // alpha has already been removed
	srv.Unlock()

	// The usual sequence is: remove, then wait for the removal. By then the
	// torrent no longer resolves, which must read as "removed", not as an
	// unknown hash.
	doc := run(t, srv, "wait", hAlpha, "--until", "removed", "--timeout", "30").ok()
	tor := doc["torrents"].([]any)[0].(map[string]any)
	if tor["hash"] != hAlpha || tor["state"] != "removed" || tor["satisfied"] != true {
		t.Errorf("result: %v", doc)
	}

	// Mixed: one already gone, one that disappears while waiting.
	go func() {
		time.Sleep(3 * waitUnit)
		srv.Lock()
		srv.Torrents = srv.Torrents[1:] // beta goes too
		srv.Unlock()
	}()
	run(t, srv, "wait", hAlpha, hBeta, "--until", "removed", "--timeout", "500", "--interval", "1").ok()

	// An abbreviated hash cannot be told apart from a typo once the torrent
	// is gone; the error says what to do instead.
	e := run(t, srv, "wait", hAlpha[:8], "--until", "removed", "--timeout", "0").fails(output.CodeNotFound)
	if !strings.Contains(e["hint"].(string), "full hash") {
		t.Errorf("hint: %v", e["hint"])
	}
	// For every other condition a missing torrent is still an error.
	run(t, srv, "wait", hAlpha, "--until", "completed", "--timeout", "0").fails(output.CodeNotFound)
}

func TestTorrentWithoutMetadataHasNoSizes(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "torrent", "add", "magnet:?xt=urn:btih:6666666666666666666666666666666666666666&dn=unresolved").ok()
	r := run(t, srv, "torrent", "show", "6666666666666666666666666666666666666666")
	tor := r.ok()["torrents"].([]any)[0].(map[string]any)
	if tor["has_metadata"] != false || tor["total_size"] != nil || tor["size"] != nil || tor["amount_left"] != nil {
		t.Errorf("the sizes of a magnet that has not resolved are unknown and must be null: total_size=%v size=%v amount_left=%v",
			tor["total_size"], tor["size"], tor["amount_left"])
	}
	if strings.Contains(r.stdout, ":-1") {
		t.Errorf("a sentinel leaked into the output: %s", clip(r.stdout))
	}
	// A torrent with metadata keeps its numbers.
	known := run(t, srv, "torrent", "list", hBeta).ok()["torrents"].([]any)[0].(map[string]any)
	if known["total_size"].(float64) != 200000 || known["amount_left"].(float64) != 100000 {
		t.Errorf("sizes of a torrent with metadata: %v / %v", known["total_size"], known["amount_left"])
	}
}

func TestWaitReportsSavePath(t *testing.T) {
	doc := run(t, fixture(t), "wait", hAlpha, "--until", "completed", "--timeout", "0").ok()
	tor := doc["torrents"].([]any)[0].(map[string]any)
	if tor["save_path"] != "/downloads" || tor["content_path"] != "/downloads/alpha" {
		t.Errorf("wait must say where the data is: %v", tor)
	}
}

func TestSetExamplesUseTheAssigningFlag(t *testing.T) {
	doc := run(t, nil, "schema", "torrent", "set").ok()
	cmd := doc["commands"].([]any)[0].(map[string]any)
	for _, ex := range strs(cmd["examples"]) {
		// `--category X` alone selects; it never assigns.
		if strings.Contains(ex, "8c2127 --category") {
			t.Errorf("example %q would select by category instead of assigning one", ex)
		}
	}
	if !strings.Contains(cmd["description"].(string), "--set-category") {
		t.Error("the description must name --set-category")
	}
}

func TestSchemaBriefDropsDefinitions(t *testing.T) {
	full := run(t, nil, "schema", "torrent", "show")
	brief := run(t, nil, "schema", "torrent", "show", "--brief")
	doc := brief.ok()
	cmd := doc["commands"].([]any)[0].(map[string]any)
	if len(doc["definitions"].(map[string]any)) != 0 {
		t.Error("--brief must leave out the output definitions")
	}
	if cmd["description"] == "" || len(cmd["examples"].([]any)) == 0 || cmd["output"].(map[string]any)["$ref"] != "#/definitions/TorrentDetails" {
		t.Errorf("--brief keeps what is needed to call the command and names the output type: %v", cmd)
	}
	if len(brief.stdout)*3 > len(full.stdout) {
		t.Errorf("--brief is %d bytes against %d: not much of a saving", len(brief.stdout), len(full.stdout))
	}
	run(t, nil, "schema", "--brief").fails(output.CodeInvalidArgument)
}

func TestRuleSetShowsOldAndNewValues(t *testing.T) {
	srv := fixture(t)
	withRule(t, srv)
	dry := run(t, srv, "rss", "rule", "set", "ubuntu", "--must-contain", "Ubuntu LTS", "--save-path", "/downloads/linux", "--dry-run").ok()
	changes := map[string]map[string]any{}
	for _, c := range dry["changes"].([]any) {
		changes[c.(map[string]any)["key"].(string)] = c.(map[string]any)
	}
	if changes["must_contain"]["from"] != "Ubuntu" || changes["must_contain"]["to"] != "Ubuntu LTS" || changes["save_path"]["to"] != "/downloads/linux" {
		t.Errorf("a rule change must show each property's old and new value: %v", dry["changes"])
	}
	if dry["count"].(float64) != 1 || !eq(strs(dry["items"]), []string{"ubuntu"}) {
		t.Errorf("the item affected is the rule: %v", dry)
	}
	noMutations(t, srv, "rss rule set --dry-run")
}
