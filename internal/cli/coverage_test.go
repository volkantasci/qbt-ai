package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const coveragePath = "../../docs/coverage.md"

var scopeTitles = map[string]string{
	"app": "Application", "auth": "Authentication", "transfer": "Transfer", "torrents": "Torrents",
	"sync": "Sync", "log": "Log", "rss": "RSS", "search": "Search",
	"torrentcreator": "Torrent creator", "clientdata": "Client data",
}

var scopeOrder = []string{"app", "auth", "transfer", "torrents", "sync", "log", "rss", "search", "torrentcreator", "clientdata"}

// TestEveryEndpointIsAccountedFor is the completeness check behind the
// coverage table: an endpoint is either called by a command or deliberately
// excluded with a stated reason, and commands only name real endpoints.
func TestEveryEndpointIsAccountedFor(t *testing.T) {
	known := map[string]bool{}
	for _, e := range apiEndpoints {
		if known[e.Path] {
			t.Errorf("endpoint %s is listed twice", e.Path)
		}
		known[e.Path] = true
	}
	if len(apiEndpoints) != 132 {
		t.Errorf("qBittorrent 5.3.0 has 132 endpoints; the list has %d", len(apiEndpoints))
	}
	used := map[string]bool{}
	for _, spec := range allSpecs() {
		for _, e := range spec.Endpoints {
			if !known[e] {
				t.Errorf("`%s` names the endpoint %q, which qBittorrent does not have", spec.Path, e)
			}
			used[e] = true
		}
	}
	for _, e := range apiEndpoints {
		_, excused := uncoveredEndpoints[e.Path]
		switch {
		case used[e.Path] && excused:
			t.Errorf("%s is both used by a command and listed as uncovered", e.Path)
		case !used[e.Path] && !excused:
			t.Errorf("%s is not called by any command and has no entry in uncoveredEndpoints", e.Path)
		}
	}
	for path := range uncoveredEndpoints {
		if !known[path] {
			t.Errorf("uncoveredEndpoints names %q, which is not an endpoint", path)
		}
	}
}

// TestEndpointsAreActuallyCalled checks the other direction with the
// contract cases: an endpoint a command claims to use must really be
// requested by at least one of the tested invocations.
func TestEndpointsAreActuallyCalled(t *testing.T) {
	called := map[string]bool{}
	paths := make([]string, 0, len(contractCases))
	for p := range contractCases {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, path := range paths {
		for _, tc := range contractCases[path] {
			for _, version := range []string{"v5.3.0", "v5.0.5"} {
				srv := fixture(t)
				isolate(t)
				srv.AppVersion = version
				args := append(strings.Fields(path), tc.args...)
				if tc.setup != nil {
					args = append(args, tc.setup(t, srv)...)
				}
				run(t, srv, args...)
				for _, c := range srv.Calls("") {
					called[c.Endpoint] = true
				}
			}
		}
	}
	// These are requested only in situations the contract cases do not set
	// up; each has its own test.
	elsewhere := map[string]string{
		"torrents/removeTags": "TestTagSetFallsBackOnServersWithoutSetTags",
	}
	for _, spec := range allSpecs() {
		for _, e := range spec.Endpoints {
			if !called[e] && elsewhere[e] == "" {
				t.Errorf("`%s` lists %s, but no tested invocation requests it", spec.Path, e)
			}
		}
	}
}

// generateCoverage renders docs/coverage.md from the command specs.
func generateCoverage() []byte {
	commandsFor := map[string][]string{}
	for _, spec := range allSpecs() {
		for _, e := range spec.Endpoints {
			commandsFor[e] = append(commandsFor[e], spec.Path)
		}
	}
	// An endpoint that many commands call only to resolve selectors or to
	// validate names is described by the commands that exist for it.
	primary := map[string][]string{
		"torrents/info":            {"torrent list", "torrent show", "torrent count"},
		"torrents/categories":      {"category list"},
		"torrents/tags":            {"tag list"},
		"app/preferences":          {"app prefs get"},
		"app/version":              {"status", "app info"},
		"app/webapiVersion":        {"status", "app info"},
		"sync/maindata":            {"sync maindata", "status"},
		"sync/torrentPeers":        {"torrent peers list", "sync peers"},
		"rss/items":                {"rss list"},
		"rss/rules":                {"rss rule list"},
		"search/plugins":           {"search plugin list"},
		"torrents/files":           {"torrent files list"},
		"torrents/trackers":        {"torrent trackers list", "torrent show"},
		"torrents/properties":      {"torrent show"},
		"app/setPreferences":       {"app prefs set"},
		"app/cookies":              {"app cookies list"},
		"search/results":           {"search run", "search results"},
		"search/start":             {"search run", "search start"},
		"search/stop":              {"search stop", "search run"},
		"search/delete":            {"search delete", "search run"},
		"transfer/speedLimitsMode": {"transfer alt-speed get"},
	}
	notes := map[string]string{
		"torrents/info":                     "Also resolves the selectors of every targeting command, and is what `wait` polls.",
		"torrents/add":                      "Always returns the hashes it added.",
		"torrents/setTags":                  "Emulated with removeTags and addTags on 5.0.",
		"torrents/toggleSequentialDownload": "Made idempotent: only torrents whose value differs are toggled.",
		"torrents/toggleFirstLastPiecePrio": "Made idempotent: only torrents whose value differs are toggled.",
		"transfer/getSpeedLimits":           "Before 5.3 the same data comes from the per-direction endpoints and the preferences.",
		"transfer/setSpeedLimits":           "Before 5.3 the per-direction endpoints and the preferences are used.",
		"sync/maindata":                     "Deltas need API-key authentication; see `sync maindata`.",
		"search/start":                      "`search run` starts, waits, returns the results, and deletes the job.",
		"app/rotateAPIKey":                  "The new key is saved to the profile (`--save`) or printed only with `--reveal`.",
		"app/preferences":                   "Secret values are redacted unless `--show-secrets` is given.",
		"app/cookies":                       "Cookie values are redacted unless `--show-secrets` is given.",
	}

	var b bytes.Buffer
	counts := map[string]int{}
	since := map[string]int{}
	for _, e := range apiEndpoints {
		since[e.Since]++
	}
	fmt.Fprintf(&b, `# API coverage

Every WebUI API endpoint of qBittorrent 5.3.0 (WebAPI 2.16.2) and the `+"`qbt-ai`"+`
command that covers it.

This file is generated from the command definitions and checked by the tests:
regenerate it with `+"`go test ./internal/cli -run TestCoverageDocument -update`"+`.

The endpoint list was extracted from the qBittorrent source
(`+"`src/webui/api/*controller.h`"+` and the method table in
`+"`src/webui/webapplication.h`"+`) at the tags `+"`release-5.0.0`"+`, `+"`release-5.1.0`"+`,
`+"`release-5.2.0`"+`, and `+"`release-5.3.0`"+`, not from the wiki, which lags behind.

| qBittorrent | WebAPI | Endpoints |
|---|---|---|
| 5.0.0 | 2.11.2 | %d |
| 5.1.0 | 2.11.4 | %d |
| 5.2.0 | 2.15.1 | %d |
| 5.3.0 | 2.16.2 | %d |

**Status** is one of:

- `+"`done`"+`: implemented, unit tested, and run against a real qbittorrent-nox
- `+"`internal`"+`: used by the client itself, deliberately not exposed as a command
- `+"`covered by a field`"+`: the same data is part of another command's output
- `+"`out of scope`"+`: deliberately not covered; the note says why

**Since** is the first qBittorrent 5.x release that has the endpoint. A command
that needs an endpoint the server does not have fails with the `+"`unsupported`"+`
error code and names the required version.
`, since["5.0"], since["5.0"]+since["5.1"], since["5.0"]+since["5.1"]+since["5.2"], len(apiEndpoints))

	for _, scope := range scopeOrder {
		fmt.Fprintf(&b, "\n## %s (`%s/*`)\n\n| Endpoint | Since | Command | Status | Notes |\n|---|---|---|---|---|\n", scopeTitles[scope], scope)
		for _, e := range apiEndpoints {
			if strings.SplitN(e.Path, "/", 2)[0] != scope {
				continue
			}
			status, note, cmds := "done", notes[e.Path], primary[e.Path]
			if ex, ok := uncoveredEndpoints[e.Path]; ok {
				status, note = ex[0], ex[1]
			} else if cmds == nil {
				cmds = commandsFor[e.Path]
			}
			counts[status]++
			quoted := make([]string, len(cmds))
			for i, c := range cmds {
				quoted[i] = "`" + c + "`"
			}
			cmdText := strings.Join(quoted, ", ")
			if cmdText == "" {
				cmdText = "(none)"
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s |\n", e.Path, e.Since, cmdText, status, note)
		}
	}

	b.WriteString("\n## Summary\n\n| Status | Endpoints |\n|---|---|\n")
	statuses := make([]string, 0, len(counts))
	for s := range counts {
		statuses = append(statuses, s)
	}
	sort.Strings(statuses)
	for _, s := range statuses {
		fmt.Fprintf(&b, "| %s | %d |\n", s, counts[s])
	}
	fmt.Fprintf(&b, "| **total** | **%d** |\n", len(apiEndpoints))

	b.WriteString("\n## Commands with no endpoint of their own\n\n| Command | What it does |\n|---|---|\n")
	for _, spec := range allSpecs() {
		if spec.Offline {
			fmt.Fprintf(&b, "| `%s` | %s. No network access. |\n", spec.Path, spec.Summary)
		}
	}
	b.WriteString("| `wait` | Polls `torrents/info` until the selected torrents reach a condition or the timeout expires. |\n")
	b.WriteString("| `status` | One call that combines `app/version`, `app/webapiVersion`, and `sync/maindata`. |\n")
	return b.Bytes()
}

func TestCoverageDocument(t *testing.T) {
	got := generateCoverage()
	path := filepath.FromSlash(coveragePath)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want = normalizeNewlines(want)
	if !bytes.Equal(got, want) {
		t.Fatalf("docs/coverage.md is out of date.\nRegenerate it with: go test ./internal/cli -run TestCoverageDocument -update\n%s", firstDiff(want, got))
	}
}
