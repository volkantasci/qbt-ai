package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/output"
)

// generatedSchema returns `qbt-ai schema` with the build-specific version
// replaced, pretty-printed the way the committed file is.
func generatedSchema(t *testing.T) []byte {
	t.Helper()
	r := run(t, nil, "schema")
	doc := r.ok()
	doc["version"] = "0.0.0"
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestSchemaGolden is the guard on the output contract and the command
// interface. Any change to a command, flag, or output type changes the
// generated schema and fails this test until schema/qbt-ai.schema.json is
// regenerated on purpose with -update, which makes the change visible in
// review.
func TestSchemaGolden(t *testing.T) {
	got := generatedSchema(t)
	path := filepath.FromSlash(schemaPath)
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("cannot read %s: %v\nRun: go test ./internal/cli -run TestSchemaGolden -update", schemaPath, err)
	}
	want = normalizeNewlines(want)
	if !bytes.Equal(got, want) {
		t.Fatalf("the generated schema differs from %s.\n"+
			"If the interface or output change is intended, regenerate the file with\n"+
			"  go test ./internal/cli -run TestSchemaGolden -update\n"+
			"and review the diff: renamed or removed fields break the output contract.\n%s",
			schemaPath, firstDiff(want, got))
	}
}

// normalizeNewlines undoes a CRLF checkout, so that the comparison is about
// content and not about how Git was configured on the machine.
func normalizeNewlines(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

func firstDiff(want, got []byte) string {
	wl, gl := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := 0; i < len(wl) && i < len(gl); i++ {
		if wl[i] != gl[i] {
			return "first difference at line " + itoa(i+1) + ":\n  committed: " + wl[i] + "\n  generated: " + gl[i]
		}
	}
	return "the files differ in length"
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestSchemaDescribesEveryCommandCompletely(t *testing.T) {
	doc := run(t, nil, "schema").ok()
	cmds := doc["commands"].([]any)
	if len(cmds) != len(allSpecs()) {
		t.Fatalf("schema lists %d commands, the tree has %d", len(cmds), len(allSpecs()))
	}
	defs := doc["definitions"].(map[string]any)
	for _, c := range cmds {
		cmd := c.(map[string]any)
		path := cmd["path"].(string)
		if strings.TrimSpace(cmd["summary"].(string)) == "" {
			t.Errorf("%s: empty summary", path)
		}
		if len(cmd["examples"].([]any)) == 0 {
			t.Errorf("%s: no examples", path)
		}
		for _, ex := range strs(cmd["examples"]) {
			if !strings.HasPrefix(ex, "qbt-ai "+path) {
				t.Errorf("%s: example %q does not invoke the command", path, ex)
			}
		}
		ref, _ := cmd["output"].(map[string]any)["$ref"].(string)
		name := strings.TrimPrefix(ref, "#/definitions/")
		if _, ok := defs[name]; !ok {
			t.Errorf("%s: output definition %q is missing", path, name)
		}
		offline := cmd["offline"].(bool)
		if endpoints := cmd["endpoints"].([]any); !offline && len(endpoints) == 0 {
			t.Errorf("%s: contacts the server but lists no endpoints", path)
		}
		mutating := cmd["mutating"].(bool)
		if conf := cmd["confirmation"].(string); conf != "never" && !mutating {
			t.Errorf("%s: confirmation %q on a non-mutating command", path, conf)
		}
		hasYes := false
		for _, f := range cmd["flags"].([]any) {
			if f.(map[string]any)["name"] == "--yes" {
				hasYes = true
			}
			if strings.TrimSpace(f.(map[string]any)["description"].(string)) == "" {
				t.Errorf("%s: flag %v has no description", path, f.(map[string]any)["name"])
			}
		}
		if hasYes != mutating {
			t.Errorf("%s: mutating=%v but --yes present=%v", path, mutating, hasYes)
		}
	}
}

func TestSchemaErrorCodesMatchExitCodes(t *testing.T) {
	doc := run(t, nil, "schema").ok()
	seen := map[int]bool{}
	for i, c := range doc["error_codes"].([]any) {
		ec := c.(map[string]any)
		exit := int(ec["exit_code"].(float64))
		if exit != i+1 {
			t.Errorf("error code %v has exit code %d, want %d: exit codes are positional and must never be renumbered", ec["code"], exit, i+1)
		}
		if seen[exit] {
			t.Errorf("exit code %d is used twice", exit)
		}
		seen[exit] = true
		if output.ExitCode(output.Code(ec["code"].(string))) != exit {
			t.Errorf("ExitCode(%v) disagrees with the schema", ec["code"])
		}
	}
}

func TestSchemaSingleCommandIsSmallAndSelfContained(t *testing.T) {
	full := run(t, nil, "schema")
	one := run(t, nil, "schema", "torrent", "list")
	doc := one.ok()
	cmds := doc["commands"].([]any)
	if len(cmds) != 1 || cmds[0].(map[string]any)["path"] != "torrent list" {
		t.Fatalf("want exactly the `torrent list` command, got %d commands", len(cmds))
	}
	defs := doc["definitions"].(map[string]any)
	if len(defs) != 2 || defs["TorrentList"] == nil || defs["Torrent"] == nil {
		t.Errorf("want exactly the definitions the command references (TorrentList, Torrent), got %d", len(defs))
	}
	// The global sections are in the full schema only: an agent looks up
	// single commands often and should not pay for the preamble each time.
	for _, global := range []string{"conventions", "global_flags", "error_codes", "error_schema"} {
		if _, present := doc[global]; present {
			t.Errorf("the narrowed schema repeats the global section %q", global)
		}
	}
	if len(doc["selectors"].([]any)) != 6 {
		t.Error("a command that takes selectors needs the selector list with it")
	}
	if !strings.Contains(doc["note"].(string), "qbt-ai schema") {
		t.Errorf("the note must say where the rest is: %v", doc["note"])
	}
	if len(one.stdout) >= len(full.stdout)/10 {
		t.Errorf("single-command schema is %d bytes, full schema %d: pruning is not working", len(one.stdout), len(full.stdout))
	}
	if noSel := run(t, nil, "schema", "status").ok(); noSel["selectors"] != nil {
		t.Error("a command without selectors should not carry the selector list")
	}
}

func TestSchemaSummaryAndGroups(t *testing.T) {
	sum := run(t, nil, "schema", "--summary").ok()
	if got := len(sum["commands"].([]any)); got != len(allSpecs()) {
		t.Errorf("summary lists %d commands, want %d", got, len(allSpecs()))
	}
	if err := validator(t).Validate("SchemaSummary", []byte(run(t, nil, "schema", "--summary").stdout)); err != nil {
		t.Error(err)
	}
	group := run(t, nil, "schema", "config").ok()
	for _, c := range group["commands"].([]any) {
		if p := c.(map[string]any)["path"].(string); !strings.HasPrefix(p, "config ") {
			t.Errorf("`schema config` returned %q", p)
		}
	}
	e := run(t, nil, "schema", "nonsense").fails(output.CodeInvalidArgument)
	if !strings.Contains(e["hint"].(string), "schema --summary") {
		t.Errorf("hint should point at `schema --summary`: %v", e["hint"])
	}
}
