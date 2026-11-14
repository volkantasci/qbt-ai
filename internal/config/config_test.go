package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/output"
)

func clearEnv(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"PROFILE", "URL", "API_KEY", "API_KEY_FILE", "USERNAME", "PASSWORD", "PASSWORD_FILE", "TIMEOUT", "INSECURE", "CONFIG"} {
		t.Setenv(EnvPrefix+name, "")
		os.Unsetenv(EnvPrefix + name)
	}
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir) // where the config lives on Windows
	return filepath.Join(dir, "qbt-ai", "config.toml")
}

func writeConfig(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantCode(t *testing.T, err error, code output.Code) *output.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("want %s error, got nil", code)
	}
	e := output.AsError(err)
	if e.Code != code {
		t.Fatalf("want %s, got %s: %s", code, e.Code, e.Message)
	}
	if e.Hint == "" {
		t.Errorf("%s error has no hint", code)
	}
	return e
}

func TestPrecedenceFlagOverEnvOverProfile(t *testing.T) {
	path := clearEnv(t)
	writeConfig(t, path, `
default_profile = "home"
[profiles.home]
url = "http://profile:8080"
api_key = "profile-key"
timeout = 11
`)
	r, err := Resolve(Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if r.URL != "http://profile:8080" || r.APIKey != "profile-key" || r.Profile != "home" || r.Timeout.Seconds() != 11 {
		t.Errorf("profile values not used: %+v", r)
	}
	if r.Sources["url"] != "profile" || r.Sources["timeout"] != "profile" {
		t.Errorf("sources: %v", r.Sources)
	}

	t.Setenv("QBT_AI_URL", "http://env:8080")
	t.Setenv("QBT_AI_API_KEY", "env-key")
	t.Setenv("QBT_AI_TIMEOUT", "22")
	r, err = Resolve(Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if r.URL != "http://env:8080" || r.APIKey != "env-key" || r.Timeout.Seconds() != 22 || r.Sources["url"] != "env" {
		t.Errorf("env must override the profile: %+v", r)
	}

	r, err = Resolve(Overrides{URL: "http://flag:8080", APIKey: "flag-key", Timeout: 33})
	if err != nil {
		t.Fatal(err)
	}
	if r.URL != "http://flag:8080" || r.APIKey != "flag-key" || r.Timeout.Seconds() != 33 || r.Sources["url"] != "flag" {
		t.Errorf("flags must override env: %+v", r)
	}
}

func TestMissingURLIsConfigErrorNotAPrompt(t *testing.T) {
	clearEnv(t)
	_, err := Resolve(Overrides{})
	e := wantCode(t, err, output.CodeConfigError)
	if !strings.Contains(e.Hint, "QBT_AI_URL") {
		t.Errorf("hint should name QBT_AI_URL: %s", e.Hint)
	}
}

func TestSingleProfileIsUsedWithoutDefault(t *testing.T) {
	path := clearEnv(t)
	writeConfig(t, path, "[profiles.only]\nurl = \"http://only:8080\"\n")
	r, err := Resolve(Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Profile != "only" || r.AuthMethod != AuthNone {
		t.Errorf("unexpected: %+v", r)
	}
}

func TestSeveralProfilesWithoutDefaultNeedAChoice(t *testing.T) {
	path := clearEnv(t)
	writeConfig(t, path, "[profiles.a]\nurl = \"http://a\"\n[profiles.b]\nurl = \"http://b\"\n")
	_, err := Resolve(Overrides{})
	e := wantCode(t, err, output.CodeConfigError)
	if !strings.Contains(e.Hint, "a, b") {
		t.Errorf("hint should list the profiles: %s", e.Hint)
	}
	r, err := Resolve(Overrides{Profile: "b"})
	if err != nil || r.URL != "http://b" {
		t.Errorf("--profile b: %+v, %v", r, err)
	}
}

func TestUnknownProfileListsExistingOnes(t *testing.T) {
	path := clearEnv(t)
	writeConfig(t, path, "[profiles.home]\nurl = \"http://a\"\n")
	_, err := Resolve(Overrides{Profile: "hone"})
	e := wantCode(t, err, output.CodeConfigError)
	if !strings.Contains(e.Hint, "home") {
		t.Errorf("hint should list existing profiles: %s", e.Hint)
	}
}

func TestAPIKeyWinsOverPasswordAtSameLevel(t *testing.T) {
	path := clearEnv(t)
	writeConfig(t, path, "[profiles.p]\nurl = \"http://a\"\napi_key = \"k\"\nusername = \"u\"\npassword = \"p\"\n")
	r, err := Resolve(Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if r.AuthMethod != AuthAPIKey || r.Username != "" || r.Password != "" {
		t.Errorf("the API key must win and the password must not be carried along: %+v", r)
	}
	// A username given at a higher level is an explicit request for
	// password login.
	r, err = Resolve(Overrides{Username: "u2"})
	if err != nil {
		t.Fatal(err)
	}
	if r.AuthMethod != AuthPassword || r.Username != "u2" || r.Password != "p" || r.APIKey != "" {
		t.Errorf("--username over a profile API key: %+v", r)
	}
}

func TestSecretFiles(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "key")
	if err := os.WriteFile(keyFile, []byte("  file-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Resolve(Overrides{URL: "http://a", APIKeyFile: keyFile})
	if err != nil {
		t.Fatal(err)
	}
	if r.APIKey != "file-key" {
		t.Errorf("API key from file = %q, want it trimmed", r.APIKey)
	}
	_, err = Resolve(Overrides{URL: "http://a", APIKeyFile: filepath.Join(dir, "missing")})
	wantCode(t, err, output.CodeConfigError)
	empty := filepath.Join(dir, "empty")
	os.WriteFile(empty, []byte("\n"), 0o600)
	_, err = Resolve(Overrides{URL: "http://a", APIKeyFile: empty})
	wantCode(t, err, output.CodeConfigError)
}

func TestIncompleteCredentials(t *testing.T) {
	clearEnv(t)
	_, err := Resolve(Overrides{URL: "http://a", Username: "admin"})
	e := wantCode(t, err, output.CodeConfigError)
	if !strings.Contains(e.Hint, "QBT_AI_PASSWORD") {
		t.Errorf("hint: %s", e.Hint)
	}
	_, err = Resolve(Overrides{URL: "http://a", Password: "secret"})
	e = wantCode(t, err, output.CodeConfigError)
	if strings.Contains(e.Message+e.Hint, "secret") {
		t.Error("the password leaked into an error message")
	}
}

func TestNormalizeURL(t *testing.T) {
	good := [][2]string{
		{"http://localhost:8080", "http://localhost:8080"},
		{"http://localhost:8080/", "http://localhost:8080"},
		{"http://localhost:8080/api/v2", "http://localhost:8080"},
		{"http://localhost:8080/api/v2/", "http://localhost:8080"},
		{"https://box.example/qbt/", "https://box.example/qbt"},
		{"https://box.example/qbt/api/v2", "https://box.example/qbt"},
		{" http://localhost:8080?x=1#frag ", "http://localhost:8080"},
	}
	for _, c := range good {
		in, want := c[0], c[1]
		got, err := NormalizeURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"localhost:8080", "ftp://host", "http://", "http://user:pw@host:8080", "not a url"} {
		_, err := NormalizeURL(bad)
		e := wantCode(t, err, output.CodeConfigError)
		if strings.Contains(e.Message, "pw") && bad == "http://user:pw@host:8080" {
			// The message quotes the raw input; make sure the hint tells the
			// user where credentials belong instead.
			if !strings.Contains(e.Message, "credentials in the URL are not supported") {
				t.Errorf("unexpected message: %s", e.Message)
			}
		}
	}
}

func TestBadEnvValues(t *testing.T) {
	clearEnv(t)
	t.Setenv("QBT_AI_TIMEOUT", "soon")
	_, err := Resolve(Overrides{URL: "http://a"})
	wantCode(t, err, output.CodeConfigError)
	t.Setenv("QBT_AI_TIMEOUT", "")
	t.Setenv("QBT_AI_INSECURE", "maybe")
	_, err = Resolve(Overrides{URL: "http://a"})
	wantCode(t, err, output.CodeConfigError)
}

func TestInvalidAndUnknownTOML(t *testing.T) {
	path := clearEnv(t)
	writeConfig(t, path, "this is = = not toml")
	_, err := Resolve(Overrides{})
	wantCode(t, err, output.CodeConfigError)
	writeConfig(t, path, "[profiles.p]\nurl = \"http://a\"\napikey = \"typo\"\n")
	_, err = Resolve(Overrides{})
	e := wantCode(t, err, output.CodeConfigError)
	if !strings.Contains(e.Message, "apikey") {
		t.Errorf("a misspelled key must be reported, not ignored: %s", e.Message)
	}
}

func TestSaveWritesMode0600AndRoundTrips(t *testing.T) {
	path := clearEnv(t)
	f := &File{DefaultProfile: "home", Profiles: map[string]Profile{
		"home": {URL: "http://a:8080", APIKeyFile: "/run/secrets/key", Timeout: 5},
	}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("config file mode = %04o, want 0600", info.Mode().Perm())
		}
		if CheckPermissions(path) != "" {
			t.Error("a 0600 file must not produce a warning")
		}
		os.Chmod(path, 0o644)
		if CheckPermissions(path) == "" {
			t.Error("a world-readable config file must produce a warning")
		}
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultProfile != "home" || got.Profiles["home"] != f.Profiles["home"] {
		t.Errorf("round trip lost data: %+v", got)
	}
}
