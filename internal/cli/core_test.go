package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbttest"
)

func TestUsageErrorsAreJSONWithExit2(t *testing.T) {
	srv := fixture(t)
	for _, args := range [][]string{
		{},
		{"nonsense"},
		{"torrent"},
		{"torrent", "nonsense"},
		{"torrent", "list", "--bogus"},
		{"torrent", "list", "--limit", "many"},
		{"torrent", "list", "--limit", "-1"},
		{"torrent", "list", "--sort", "nonsense"},
		{"torrent", "list", "--fields", "hash,nonsense"},
		{"torrent", "list", "--filter", "nonsense"},
		{"torrent", "list", "--private", "maybe"},
		{"torrent", "show"},
		{"torrent", "show", "not-hex"},
		{"torrent", "show", "--all", hAlpha},
		{"version", "extra"},
		{"config", "set"},
	} {
		e := run(t, srv, args...).fails(output.CodeInvalidArgument)
		if !strings.Contains(e["hint"].(string), "qbt-ai") && !strings.Contains(e["hint"].(string), "Use ") && !strings.Contains(e["hint"].(string), "Valid ") {
			t.Errorf("%v: the hint should say what to run or use next: %v", args, e["hint"])
		}
	}
}

func TestUnknownFieldHintListsValidFields(t *testing.T) {
	e := run(t, fixture(t), "torrent", "list", "--fields", "hash,speed").fails(output.CodeInvalidArgument)
	if !strings.Contains(e["hint"].(string), "dl_speed") {
		t.Errorf("hint should list valid field names: %v", e["hint"])
	}
}

func TestHelpIsTextAndExitsZero(t *testing.T) {
	r := run(t, nil, "--help")
	if r.exit != 0 || !strings.Contains(r.stdout, "qbt-ai schema") {
		t.Errorf("--help: exit %d\n%s", r.exit, r.stdout)
	}
	r = run(t, nil, "torrent", "list", "--help")
	if r.exit != 0 || !strings.Contains(r.stdout, "--fields") {
		t.Errorf("torrent list --help: exit %d\n%s", r.exit, r.stdout)
	}
}

func TestStatus(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "status").ok()
	if doc["app_version"] != "5.3.0" || doc["webapi_version"] != "2.16.2" || doc["auth_method"] != "api_key" {
		t.Errorf("unexpected status: %v", doc)
	}
	if doc["torrent_count"].(float64) != 6 || doc["url"] != srv.URL {
		t.Errorf("unexpected status: %v", doc)
	}
	if doc["dl_limit"] != nil {
		t.Errorf("a limit of 0 means unlimited and must be null, got %v", doc["dl_limit"])
	}
	if doc["session_paused"] != false {
		t.Errorf("session_paused = %v", doc["session_paused"])
	}

	srv.AppVersion = "v5.0.5"
	doc = run(t, srv, "status").ok()
	if doc["session_paused"] != nil {
		t.Errorf("session_paused must be null on servers without the field, got %v", doc["session_paused"])
	}

	srv.AppVersion = "v4.6.7"
	e := run(t, srv, "status").fails(output.CodeUnsupported)
	if !strings.Contains(e["message"].(string), "4.6.7") {
		t.Errorf("message should name the server version: %v", e["message"])
	}
}

func TestStatusFailureModes(t *testing.T) {
	isolate(t)
	run(t, nil, "status").fails(output.CodeConfigError)

	srv := fixture(t)
	t.Setenv("QBT_AI_URL", srv.URL)
	t.Setenv("QBT_AI_API_KEY", "qbt_definitely_wrong")
	r := runRaw(t, "status")
	r.fails(output.CodeAuthFailed)
	if strings.Contains(r.stdout+r.stderr, "qbt_definitely_wrong") {
		t.Errorf("the API key appears in the output: %s %s", r.stdout, r.stderr)
	}

	t.Setenv("QBT_AI_URL", "http://127.0.0.1:1")
	runRaw(t, "status").fails(output.CodeUnreachable)
}

func TestPasswordProfileLogsInAndOutPerInvocation(t *testing.T) {
	srv := fixture(t)
	srv.APIKey, srv.Username, srv.Password = "", "admin", "pw-s3cret"
	isolate(t)
	t.Setenv("QBT_AI_URL", srv.URL)
	t.Setenv("QBT_AI_USERNAME", "admin")
	t.Setenv("QBT_AI_PASSWORD", "pw-s3cret")
	r := runRaw(t, "--verbose", "torrent", "count")
	if r.ok()["count"].(float64) != 6 {
		t.Errorf("count: %s", r.stdout)
	}
	if srv.Sessions() != 0 {
		t.Errorf("the session must be closed when the command ends, %d open", srv.Sessions())
	}
	if !strings.Contains(r.stderr, "auth/login") || strings.Contains(r.stderr+r.stdout, "pw-s3cret") {
		t.Errorf("verbose log must name endpoints and never the password:\n%s", r.stderr)
	}
}

func TestConfigCommandsNeverPrintSecrets(t *testing.T) {
	isolate(t)
	keyFile := filepath.Join(t.TempDir(), "key")
	os.WriteFile(keyFile, []byte("qbt_file_secret\n"), 0o600)

	r := runRaw(t, "config", "set", "home", "--url", "http://localhost:8080/", "--api-key", "qbt_inline_secret")
	doc := r.ok()
	if doc["action"] != "config.set" || strs(doc["items"])[0] != "home" {
		t.Errorf("unexpected: %s", r.stdout)
	}
	if strings.Contains(r.stdout, "qbt_inline_secret") {
		t.Errorf("config set printed the key: %s", r.stdout)
	}
	runRaw(t, "config", "set", "box", "--url", "https://box.example/qbt/api/v2", "--username", "admin", "--password", "pw-secret").ok()
	runRaw(t, "config", "set", "filed", "--url", "http://f:1", "--api-key-file", keyFile).ok()

	r = runRaw(t, "config", "show")
	doc = r.ok()
	for _, secret := range []string{"qbt_inline_secret", "pw-secret", "qbt_file_secret"} {
		if strings.Contains(r.stdout, secret) {
			t.Errorf("config show printed %q: %s", secret, r.stdout)
		}
	}
	if doc["default_profile"] != "home" {
		t.Errorf("the first profile must become the default: %v", doc["default_profile"])
	}
	profiles := doc["profiles"].([]any)
	if len(profiles) != 3 {
		t.Fatalf("want 3 profiles, got %d", len(profiles))
	}
	byName := map[string]map[string]any{}
	for _, p := range profiles {
		byName[p.(map[string]any)["name"].(string)] = p.(map[string]any)
	}
	if byName["home"]["api_key"] != "<redacted>" || byName["home"]["url"] != "http://localhost:8080" {
		t.Errorf("home: %v", byName["home"])
	}
	if byName["box"]["password"] != "<redacted>" || byName["box"]["url"] != "https://box.example/qbt" || byName["box"]["auth_method"] != "password" {
		t.Errorf("box: %v", byName["box"])
	}
	if byName["filed"]["api_key_file"] != keyFile || byName["filed"]["api_key"] != nil {
		t.Errorf("filed: %v", byName["filed"])
	}
	eff := doc["effective"].(map[string]any)
	if eff["profile"] != "home" || eff["auth_method"] != "api_key" {
		t.Errorf("effective: %v", eff)
	}

	// The file itself must be private.
	path := runRaw(t, "config", "path").ok()["config_path"].(string)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("config file mode %04o, want 0600", info.Mode().Perm())
	}

	// use / remove.
	runRaw(t, "config", "use", "nope").fails(output.CodeNotFound)
	runRaw(t, "config", "use", "box").ok()
	if got := runRaw(t, "config", "show").ok()["default_profile"]; got != "box" {
		t.Errorf("default_profile = %v", got)
	}
	e := runRaw(t, "config", "remove", "box").fails(output.CodeConfirmationRequired)
	if details(e)["action"] != "config.remove" {
		t.Errorf("details: %v", details(e))
	}
	if n := len(runRaw(t, "config", "show").ok()["profiles"].([]any)); n != 3 {
		t.Errorf("a refused remove must not delete anything, %d profiles left", n)
	}
	if dry := runRaw(t, "config", "remove", "box", "--dry-run").ok(); dry["dry_run"] != true {
		t.Errorf("dry run: %v", dry)
	}
	runRaw(t, "config", "remove", "box", "--yes").ok()
	doc = runRaw(t, "config", "show").ok()
	if len(doc["profiles"].([]any)) != 2 || doc["default_profile"] != nil {
		t.Errorf("after remove: %v", doc)
	}
	if doc["problem"] == nil || doc["effective"] != nil {
		t.Errorf("two profiles and no default must be reported as a problem: %v", doc)
	}
}

func TestConfigShowWorksWithNothingConfigured(t *testing.T) {
	isolate(t)
	doc := runRaw(t, "config", "show").ok()
	if doc["config_exists"] != false || doc["effective"] != nil || doc["problem"] == nil || doc["problem_hint"] == nil {
		t.Errorf("unexpected: %v", doc)
	}
}

func TestProfileFlagSelectsServer(t *testing.T) {
	a, b := fixture(t), qbttest.New()
	t.Cleanup(b.Close)
	isolate(t)
	runRaw(t, "config", "set", "a", "--url", a.URL, "--api-key", a.APIKey).ok()
	runRaw(t, "config", "set", "b", "--url", b.URL, "--api-key", b.APIKey).ok()
	if n := runRaw(t, "torrent", "count").ok()["count"].(float64); n != 6 {
		t.Errorf("default profile a: count %v", n)
	}
	if n := runRaw(t, "torrent", "count", "--profile", "b").ok()["count"].(float64); n != 0 {
		t.Errorf("--profile b: count %v", n)
	}
	t.Setenv("QBT_AI_PROFILE", "b")
	if doc := runRaw(t, "status").ok(); doc["profile"] != "b" || doc["url"] != b.URL {
		t.Errorf("QBT_AI_PROFILE=b: %v", doc)
	}
}

func TestHumanOutput(t *testing.T) {
	srv := fixture(t)
	r := run(t, srv, "torrent", "list", "--human")
	if r.exit != 0 || !strings.Contains(r.stdout, "HASH") || !strings.Contains(r.stdout, "alpha") || !strings.Contains(r.stdout, "50.0%") {
		t.Errorf("table output:\n%s", r.stdout)
	}
	if strings.HasPrefix(strings.TrimSpace(r.stdout), "{") {
		t.Error("--human must not print JSON")
	}
	r = run(t, srv, "torrent", "show", "ffff", "--human")
	if r.exit != output.ExitCode(output.CodeNotFound) || r.stdout != "" || !strings.Contains(r.stderr, "error [not_found]") || !strings.Contains(r.stderr, "hint:") {
		t.Errorf("--human errors go to stderr as text: exit %d stdout %q stderr %q", r.exit, r.stdout, r.stderr)
	}
}
