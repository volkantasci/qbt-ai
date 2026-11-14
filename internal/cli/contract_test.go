package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/qbttest"
)

// Hashes of the standard fixture. Two of them share the prefix "aaaa" so
// that ambiguity can be tested.
const (
	hAlpha = "a1a41cacedfc747413aef3620c62702622e61673" // finished, category linux, tags iso+test
	hBeta  = "b790c946aa6321c91dbcc8833c794ab7cb7d4e0e" // downloading
	hGamma = "c0ffee0000000000000000000000000000000001" // stopped download, category movies
	hDelta = "d00d000000000000000000000000000000000002" // errored
	hTwin1 = "aaaa000000000000000000000000000000000001" // finished, category movies
	hTwin2 = "aaaa000000000000000000000000000000000002" // finished, tag old
)

// fixture returns a fake server with the standard torrents.
func fixture(t *testing.T) *qbttest.Server {
	t.Helper()
	s := qbttest.New()
	t.Cleanup(s.Close)
	s.AddTorrent(qbttest.NewTorrent(hAlpha, "alpha", map[string]any{"category": "linux", "tags": "iso, test", "added_on": 1794613585}))
	beta := qbttest.Downloading()
	beta["added_on"] = 1794613600
	s.AddTorrent(qbttest.NewTorrent(hBeta, "beta", beta))
	s.AddTorrent(qbttest.NewTorrent(hGamma, "Gamma Movie", map[string]any{
		"state": "stoppedDL", "progress": 0.25, "category": "movies", "completion_on": -1,
		"amount_left": 150000, "size": 4294967296, "total_size": 4294967296, "added_on": 1794613700,
	}))
	s.AddTorrent(qbttest.NewTorrent(hDelta, "delta", map[string]any{"state": "error", "progress": 0.1, "completion_on": -1, "added_on": 1794613800}))
	s.AddTorrent(qbttest.NewTorrent(hTwin1, "twin one", map[string]any{"category": "movies", "size": 1073741824, "added_on": 1794613900}))
	s.AddTorrent(qbttest.NewTorrent(hTwin2, "twin two", map[string]any{"tags": "old", "added_on": 1794614000}))
	return s
}

// contractCase is one invocation whose success document is validated
// against the committed schema.
type contractCase struct {
	args []string
	// setup prepares server state or files; it may return extra arguments.
	setup func(t *testing.T, s *qbttest.Server) []string
	// def overrides the definition to validate against (default: the
	// command's declared output).
	def string
	// partialKey/partialDef validate each element of the array at
	// partialKey as a subset of partialDef (for --fields output).
	partialKey, partialDef string
}

// contractCases maps a command path to its invocations. Every command must
// have at least one: TestEveryCommandHasAContractCase enforces it.
var contractCases = map[string][]contractCase{}

func cases(path string, cs ...contractCase) bool {
	contractCases[path] = append(contractCases[path], cs...)
	return true
}

var _ = cases("schema", contractCase{args: []string{}}, contractCase{args: []string{"torrent", "list"}}, contractCase{args: []string{"--summary"}, def: "SchemaSummary"})
var _ = cases("version", contractCase{})
var _ = cases("status", contractCase{})
var _ = cases("config path", contractCase{})
var _ = cases("config show", contractCase{})
var _ = cases("config set", contractCase{args: []string{"home", "--url", "http://localhost:8080", "--api-key", "k"}}, contractCase{args: []string{"home", "--url", "http://localhost:8080", "--dry-run"}})
var _ = cases("config remove", contractCase{args: []string{"home", "--yes"}, setup: seedProfile})
var _ = cases("config use", contractCase{args: []string{"home"}, setup: seedProfile})
var _ = cases("torrent list",
	contractCase{},
	contractCase{args: []string{"--filter", "downloading", "--sort", "dl_speed", "--reverse", "--limit", "2"}},
	contractCase{args: []string{"--fields", "hash,name,state,progress,eta_seconds,tags"}, def: "skip", partialKey: "torrents", partialDef: "Torrent"},
)
var _ = cases("torrent count", contractCase{}, contractCase{args: []string{"--filter", "completed"}})
var _ = cases("torrent show", contractCase{args: []string{hAlpha}}, contractCase{args: []string{"--category", "movies"}})

func seedProfile(t *testing.T, s *qbttest.Server) []string {
	t.Helper()
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "qbt-ai")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := "default_profile = \"other\"\n[profiles.home]\nurl = \"http://localhost:8080\"\n[profiles.other]\nurl = \"http://localhost:9090\"\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return nil
}

func TestEveryCommandHasAContractCase(t *testing.T) {
	var missing []string
	for _, spec := range allSpecs() {
		if len(contractCases[spec.Path]) == 0 {
			missing = append(missing, spec.Path)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("these commands have no contract case, so nothing checks their output against the schema:\n  %s", strings.Join(missing, "\n  "))
	}
	known := map[string]bool{}
	for _, spec := range allSpecs() {
		known[spec.Path] = true
	}
	for path := range contractCases {
		if !known[path] {
			t.Errorf("contract cases exist for %q, which is not a command", path)
		}
	}
}

// TestContract runs every case and validates stdout against the committed
// schema. A command that emits a field the schema does not declare, omits a
// required one, or changes a type fails here.
func TestContract(t *testing.T) {
	paths := make([]string, 0, len(contractCases))
	for p := range contractCases {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	v := validator(t)
	for _, path := range paths {
		for i, tc := range contractCases[path] {
			name := path
			if len(tc.args) > 0 {
				name += " " + strings.Join(tc.args, " ")
			}
			t.Run(strings.ReplaceAll(name, " ", "_")+"#"+itoa(i), func(t *testing.T) {
				srv := fixture(t)
				isolate(t)
				args := append(strings.Fields(path), tc.args...)
				if tc.setup != nil {
					args = append(args, tc.setup(t, srv)...)
				}
				r := run(t, srv, args...)
				doc := r.ok()
				def := tc.def
				if def == "" {
					var err error
					if def, err = v.OutputRef(path); err != nil {
						t.Fatal(err)
					}
				}
				if def != "skip" {
					if err := v.Validate(def, []byte(r.stdout)); err != nil {
						t.Errorf("%v\noutput: %s", err, clip(r.stdout))
					}
				}
				if tc.partialKey != "" {
					items, _ := doc[tc.partialKey].([]any)
					if len(items) == 0 {
						t.Fatalf("no elements under %q to validate", tc.partialKey)
					}
					for _, item := range items {
						raw, _ := json.Marshal(item)
						if err := v.ValidatePartial(tc.partialDef, raw); err != nil {
							t.Errorf("%v\nelement: %s", err, raw)
						}
					}
				}
				if r.stderr != "" {
					t.Errorf("unexpected stderr output: %s", r.stderr)
				}
			})
		}
	}
}

func clip(s string) string {
	if len(s) > 1500 {
		return s[:1500] + "..."
	}
	return s
}
