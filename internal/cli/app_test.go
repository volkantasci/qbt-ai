package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/volkantasci/qbt-ai/internal/output"
	"github.com/volkantasci/qbt-ai/internal/qbttest"
)

func cookieFile(t *testing.T, s *qbttest.Server) []string {
	p := filepath.Join(t.TempDir(), "cookies.json")
	os.WriteFile(p, []byte(`[{"name":"sid","domain":"tracker.invalid","value":"c00kie-secret","expires_at":"2030-01-01T00:00:00Z"}]`), 0o600)
	return []string{"--file", p}
}

var _ = cases("app info", contractCase{})
var _ = cases("app shutdown", contractCase{args: []string{"--yes"}}, contractCase{args: []string{"--dry-run"}})
var _ = cases("app prefs get", contractCase{}, contractCase{args: []string{"save_path", "dht"}})
var _ = cases("app prefs set", contractCase{args: []string{"max_active_downloads=5", "dht=true", "--yes"}}, contractCase{args: []string{"save_path=/x", "--dry-run"}})
var _ = cases("app cookies list", contractCase{}, contractCase{args: []string{"--show-secrets"}, setup: func(t *testing.T, s *qbttest.Server) []string {
	s.Lock()
	s.State["cookies"] = []any{map[string]any{"name": "sid", "domain": "t.invalid", "path": "/", "value": "v", "expirationDate": 1893456000}}
	s.Unlock()
	return nil
}})
var _ = cases("app cookies set", contractCase{args: []string{"--yes"}, setup: cookieFile}, contractCase{args: []string{"--clear", "--dry-run"}})
var _ = cases("app api-key rotate", contractCase{args: []string{"--reveal", "--yes"}})
var _ = cases("app api-key delete", contractCase{args: []string{"--yes"}})
var _ = cases("app interfaces", contractCase{}, contractCase{args: []string{"--addresses", "lo"}})
var _ = cases("app ls", contractCase{args: []string{"/downloads"}}, contractCase{args: []string{"/downloads", "--mode", "dirs"}})
var _ = cases("app free-space", contractCase{args: []string{"/downloads"}})
var _ = cases("app test-email", contractCase{})
var _ = cases("app clientdata get", contractCase{}, contractCase{args: []string{"k"}})
var _ = cases("app clientdata set", contractCase{args: []string{`k={"a":1}`, "plain=text"}})
var _ = cases("transfer info", contractCase{})
var _ = cases("transfer limits get", contractCase{})
var _ = cases("transfer limits set", contractCase{args: []string{"--dl", "1048576", "--alt-up", "unlimited", "--yes"}})
var _ = cases("transfer alt-speed get", contractCase{})
var _ = cases("transfer alt-speed set", contractCase{args: []string{"on", "--yes"}})
var _ = cases("transfer pause", contractCase{args: []string{"--yes"}})
var _ = cases("transfer resume", contractCase{})
var _ = cases("transfer ban-peers", contractCase{args: []string{"203.0.113.7:51413", "--yes"}})

func TestPrefsGetRedactsSecrets(t *testing.T) {
	srv := fixture(t)
	r := run(t, srv, "app", "prefs", "get")
	doc := r.ok()
	prefs := doc["preferences"].(map[string]any)
	if strings.Contains(r.stdout, "proxysecret") || strings.Contains(r.stdout, "qbt_testkey") {
		t.Errorf("secrets appear in the output: %s", clip(r.stdout))
	}
	if prefs["proxy_password"] != "<redacted>" || prefs["web_ui_api_key"] != "<redacted>" {
		t.Errorf("secret values must be replaced: %v / %v", prefs["proxy_password"], prefs["web_ui_api_key"])
	}
	if prefs["mail_notification_password"] != "" {
		t.Errorf("an unset secret is not a secret and should read as empty, got %v", prefs["mail_notification_password"])
	}
	if !eq(strs(doc["redacted"]), []string{"proxy_password", "web_ui_api_key"}) {
		t.Errorf("redacted: %v", doc["redacted"])
	}
	if got := run(t, srv, "app", "prefs", "get", "proxy_password", "--show-secrets").ok()["preferences"].(map[string]any)["proxy_password"]; got != "proxysecret" {
		t.Errorf("--show-secrets: %v", got)
	}
	// Integers must survive exactly.
	if !strings.Contains(run(t, srv, "app", "prefs", "get", "listen_port").stdout, `"listen_port":6881`) {
		t.Error("numbers must not be reformatted")
	}
	e := run(t, srv, "app", "prefs", "get", "max_active").fails(output.CodeNotFound)
	if !strings.Contains(e["hint"].(string), "max_active_downloads") {
		t.Errorf("an unknown key should suggest similar ones: %v", e["hint"])
	}
}

func TestPrefsSetValidatesBeforeSending(t *testing.T) {
	srv := fixture(t)
	// qBittorrent ignores unknown keys silently; the tool must not.
	run(t, srv, "app", "prefs", "set", "max_downlods=5", "--yes").fails(output.CodeNotFound)
	e := run(t, srv, "app", "prefs", "set", "dht=maybe", "--yes").fails(output.CodeInvalidArgument)
	if details(e)["expected_type"] != "boolean" {
		t.Errorf("details: %v", details(e))
	}
	run(t, srv, "app", "prefs", "set", "max_active_downloads=many", "--yes").fails(output.CodeInvalidArgument)
	run(t, srv, "app", "prefs", "set", "no-equals-sign", "--yes").fails(output.CodeInvalidArgument)
	noMutations(t, srv, "an invalid `app prefs set`")

	e = run(t, srv, "app", "prefs", "set", "max_active_downloads=9", "save_path=/data dir", "proxy_password=newsecret").fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed `app prefs set`")
	changes := details(e)["changes"].([]any)
	c0, c1, c2 := changes[0].(map[string]any), changes[1].(map[string]any), changes[2].(map[string]any)
	if c0["key"] != "max_active_downloads" || c0["from"].(float64) != 3 || c0["to"].(float64) != 9 {
		t.Errorf("change 0: %v", c0)
	}
	if c1["from"] != "/downloads" || c1["to"] != "/data dir" {
		t.Errorf("change 1: %v", c1)
	}
	if c2["from"] != "<redacted>" || c2["to"] != "<redacted>" {
		t.Errorf("a secret must be redacted in both the old and the new value: %v", c2)
	}

	r := run(t, srv, "app", "prefs", "set", "max_active_downloads=9", "save_path=/data dir", "proxy_password=newsecret", "temp_path_enabled=true", "--yes")
	r.ok()
	if strings.Contains(r.stdout, "newsecret") {
		t.Error("the new secret was echoed")
	}
	sent := srv.Calls("app/setPreferences")[0].Params.Get("json")
	for _, want := range []string{`"max_active_downloads":9`, `"save_path":"/data dir"`, `"temp_path_enabled":true`, `"proxy_password":"newsecret"`} {
		if !strings.Contains(sent, want) {
			t.Errorf("the request must carry typed JSON values; %s is missing from %s", want, sent)
		}
	}
	// Write-only keys are accepted although `prefs get` never returns them.
	run(t, srv, "app", "prefs", "set", "web_ui_password=hunter2", "--dry-run").ok()
}

func TestCookiesAreRedactedAndReplaced(t *testing.T) {
	srv := fixture(t)
	args := cookieFile(t, srv)
	e := run(t, srv, append([]string{"app", "cookies", "set"}, args...)...).fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed cookies set")
	if !eq(strs(details(e)["items"]), []string{"tracker.invalid/ sid"}) {
		t.Errorf("details: %v", details(e))
	}
	r := run(t, srv, append([]string{"app", "cookies", "set", "--yes"}, args...)...)
	r.ok()
	if strings.Contains(r.stdout, "c00kie-secret") {
		t.Error("cookies set echoed the cookie value")
	}
	sent := srv.Calls("app/setCookies")[0].Params.Get("cookies")
	if !strings.Contains(sent, `"expirationDate":1893456000`) || !strings.Contains(sent, `"path":"/"`) || !strings.Contains(sent, `"value":"c00kie-secret"`) {
		t.Errorf("request: %s", sent)
	}
	r = run(t, srv, "app", "cookies", "list")
	ck := r.ok()["cookies"].([]any)[0].(map[string]any)
	if strings.Contains(r.stdout, "c00kie-secret") || ck["value"] != "<redacted>" || ck["expires_at"] != "2030-01-01T00:00:00Z" {
		t.Errorf("cookies list: %s", r.stdout)
	}
	dry := run(t, srv, "app", "cookies", "set", "--clear", "--dry-run").ok()
	if !eq(strs(dry["params"].(map[string]any)["replaced"]), []string{"tracker.invalid/ sid"}) {
		t.Errorf("a clear must list what it would remove: %v", dry)
	}
	run(t, srv, "app", "cookies", "set", "--yes").fails(output.CodeInvalidArgument)
	bad := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(bad, []byte(`{"not":"an array"}`), 0o600)
	run(t, srv, "app", "cookies", "set", "--file", bad, "--yes").fails(output.CodeInvalidArgument)
	srv.AppVersion = "v5.0.5"
	run(t, srv, "app", "cookies", "list").fails(output.CodeUnsupported)
}

func TestAPIKeyRotate(t *testing.T) {
	srv := fixture(t)
	// Neither flag: refuse, because the new key would be lost.
	run(t, srv, "app", "api-key", "rotate", "--yes").fails(output.CodeInvalidArgument)
	run(t, srv, "app", "api-key", "rotate", "--save", "--reveal", "--yes").fails(output.CodeInvalidArgument)
	// --save without a profile has nowhere to put the key.
	e := run(t, srv, "app", "api-key", "rotate", "--save", "--yes").fails(output.CodeConfigError)
	if !strings.Contains(e["hint"].(string), "config set") {
		t.Errorf("hint: %v", e["hint"])
	}
	run(t, srv, "app", "api-key", "rotate", "--reveal").fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "refused rotations")

	doc := run(t, srv, "app", "api-key", "rotate", "--reveal", "--yes").ok()
	if doc["result"].(map[string]any)["api_key"] != "qbt_rotated1" {
		t.Errorf("--reveal must return the new key: %v", doc)
	}
}

func TestAPIKeyRotateSaveUpdatesProfileWithoutPrintingTheKey(t *testing.T) {
	srv := fixture(t)
	isolate(t)
	runRaw(t, "config", "set", "main", "--url", srv.URL, "--api-key", srv.APIKey).ok()
	r := runRaw(t, "app", "api-key", "rotate", "--save", "--yes")
	doc := r.ok()
	if strings.Contains(r.stdout, "qbt_rotated1") {
		t.Errorf("--save must not print the key: %s", r.stdout)
	}
	if !strings.Contains(doc["result"].(map[string]any)["saved_to"].(string), "profile main") {
		t.Errorf("result: %v", doc["result"])
	}
	// The profile now holds the new key: the next command authenticates.
	if n := runRaw(t, "torrent", "count").ok()["count"].(float64); n != 6 {
		t.Errorf("count after rotation: %v", n)
	}

	// A profile that reads its key from a file gets the file updated.
	keyFile := filepath.Join(t.TempDir(), "key")
	os.WriteFile(keyFile, []byte(srv.APIKey), 0o600)
	runRaw(t, "config", "set", "filed", "--url", srv.URL, "--api-key-file", keyFile).ok()
	doc = runRaw(t, "app", "api-key", "rotate", "--save", "--yes", "--profile", "filed").ok()
	if doc["result"].(map[string]any)["saved_to"] != keyFile {
		t.Errorf("saved_to: %v", doc["result"])
	}
	if data, _ := os.ReadFile(keyFile); strings.TrimSpace(string(data)) != "qbt_rotated2" {
		t.Errorf("the key file holds %q", data)
	}
	runRaw(t, "torrent", "count", "--profile", "filed").ok()
	srv.AppVersion = "v5.1.4"
	runRaw(t, "app", "api-key", "rotate", "--reveal", "--yes", "--profile", "filed").fails(output.CodeUnsupported)
}

func TestAppLsAndInterfaces(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "app", "ls", "/downloads").ok()
	entries := doc["entries"].([]any)
	if doc["count"].(float64) != 3 || entries[0].(map[string]any)["type"] != "dir" || entries[2].(map[string]any)["type"] != "file" || entries[2].(map[string]any)["name"] != "readme.txt" {
		t.Errorf("ls: %v", doc)
	}
	e := run(t, srv, "app", "ls", "/data/missing").fails(output.CodeNotFound)
	if !strings.Contains(e["hint"].(string), "app ls /data") {
		t.Errorf("the hint should point at the parent directory: %v", e["hint"])
	}
	run(t, srv, "app", "ls", "relative/path").fails(output.CodeInvalidArgument)
	run(t, srv, "app", "ls", "/downloads", "--mode", "everything").fails(output.CodeInvalidArgument)
	run(t, srv, "app", "ls").fails(output.CodeInvalidArgument)

	if got := run(t, srv, "app", "interfaces").ok(); got["addresses"] != nil || got["count"].(float64) != 2 {
		t.Errorf("interfaces: %v", got)
	}
	if got := strs(run(t, srv, "app", "interfaces", "--addresses", "lo").ok()["addresses"]); !eq(got, []string{"127.0.0.1", "::1"}) {
		t.Errorf("addresses: %v", got)
	}
	run(t, srv, "app", "interfaces", "--addresses", "wg9").fails(output.CodeNotFound)
}

func TestAppInfoOnOldServer(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "app", "info").ok()
	if doc["launched_at"] != "2026-11-13T23:38:17Z" || doc["default_save_path"] != "/downloads" || doc["build"].(map[string]any)["libtorrent"] != "2.1.2.0" {
		t.Errorf("app info: %v", doc)
	}
	srv.AppVersion = "v5.0.5"
	doc = run(t, srv, "app", "info").ok()
	if doc["launched_at"] != nil {
		t.Errorf("launched_at must be null on servers without processInfo, got %v", doc["launched_at"])
	}
	run(t, srv, "app", "free-space", "/downloads").fails(output.CodeUnsupported)
	run(t, srv, "app", "clientdata", "get").fails(output.CodeUnsupported)
}

func TestShutdownNeedsYes(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "app", "shutdown").fails(output.CodeConfirmationRequired)
	run(t, srv, "app", "shutdown", "--dry-run").ok()
	noMutations(t, srv, "an unconfirmed shutdown")
	run(t, srv, "app", "shutdown", "--yes").ok()
	if len(srv.Calls("app/shutdown")) != 1 {
		t.Error("shutdown was not sent")
	}
}

func TestTransferLimits(t *testing.T) {
	srv := fixture(t)
	doc := run(t, srv, "transfer", "limits", "get").ok()
	if doc["dl_limit"] != nil || doc["alt_dl_limit"].(float64) != 10240 || doc["alt_speed_enabled"] != false {
		t.Errorf("limits: %v", doc)
	}
	run(t, srv, "transfer", "limits", "set", "--yes").fails(output.CodeInvalidArgument)
	run(t, srv, "transfer", "limits", "set", "--dl", "10M", "--yes").fails(output.CodeInvalidArgument)
	e := run(t, srv, "transfer", "limits", "set", "--dl", "2097152").fails(output.CodeConfirmationRequired)
	noMutations(t, srv, "an unconfirmed limits set")
	ch := details(e)["changes"].([]any)[0].(map[string]any)
	if ch["key"] != "dl_limit" || ch["from"] != nil || ch["to"].(float64) != 2097152 {
		t.Errorf("change: %v", ch)
	}

	// 5.3: one request that must carry all four values, including the
	// ones that were not mentioned.
	run(t, srv, "transfer", "limits", "set", "--dl", "2097152", "--yes").ok()
	p := srv.Calls("transfer/setSpeedLimits")[0].Params
	if p.Get("dl_limit") != "2097152" || p.Get("up_limit") != "0" || p.Get("alt_dl_limit") != "10240" || p.Get("alt_up_limit") != "10240" {
		t.Errorf("setSpeedLimits must keep the unmentioned limits: %v", p)
	}

	// Older servers: per-direction endpoints, alternative limits through
	// the preferences, and never the 5.3 endpoints.
	srv.AppVersion = "v5.0.5"
	srv.ResetCalls()
	run(t, srv, "transfer", "limits", "set", "--up", "4096", "--alt-dl", "unlimited", "--yes").ok()
	if c := srv.Calls("transfer/setUploadLimit"); len(c) != 1 || c[0].Params.Get("limit") != "4096" {
		t.Errorf("setUploadLimit: %+v", c)
	}
	if len(srv.Calls("transfer/setDownloadLimit")) != 0 {
		t.Error("the download limit was not mentioned and must not be sent")
	}
	if c := srv.Calls("app/setPreferences"); len(c) != 1 || c[0].Params.Get("json") != `{"alt_dl_limit":0}` {
		t.Errorf("setPreferences: %+v", c)
	}
	if len(srv.Calls("transfer/setSpeedLimits"))+len(srv.Calls("transfer/getSpeedLimits")) != 0 {
		t.Error("5.3-only endpoints were called on a 5.0 server")
	}
	doc = run(t, srv, "transfer", "limits", "get").ok()
	if doc["dl_limit"].(float64) != 2097152 || doc["up_limit"].(float64) != 4096 || doc["alt_dl_limit"] != nil || doc["alt_up_limit"].(float64) != 10240 {
		t.Errorf("limits on 5.0: %v", doc)
	}
}

func TestAltSpeedIsSetNotToggled(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "transfer", "alt-speed", "set", "maybe", "--yes").fails(output.CodeInvalidArgument)
	e := run(t, srv, "transfer", "alt-speed", "set", "on").fails(output.CodeConfirmationRequired)
	if !strings.Contains(e["message"].(string), "currently off") {
		t.Errorf("message: %v", e["message"])
	}
	run(t, srv, "transfer", "alt-speed", "set", "on", "--yes").ok()
	run(t, srv, "transfer", "alt-speed", "set", "on", "--yes").ok()
	if got := run(t, srv, "transfer", "alt-speed", "get").ok()["alt_speed_enabled"]; got != true {
		t.Errorf("repeating `set on` must leave it on, got %v", got)
	}
	if len(srv.Calls("transfer/toggleSpeedLimitsMode")) != 0 {
		t.Error("the toggle endpoint must not be used: it is not idempotent")
	}
	info := run(t, srv, "transfer", "info").ok()
	if info["dl_limit"].(float64) != 10240 || info["alt_speed_enabled"] != true {
		t.Errorf("transfer info must report the limit in force: %v", info)
	}
}

func TestSessionPauseAndBan(t *testing.T) {
	srv := fixture(t)
	run(t, srv, "transfer", "pause").fails(output.CodeConfirmationRequired)
	run(t, srv, "transfer", "pause", "--yes").ok()
	if got := run(t, srv, "status").ok()["session_paused"]; got != true {
		t.Errorf("session_paused = %v", got)
	}
	run(t, srv, "transfer", "resume").ok()
	run(t, srv, "transfer", "ban-peers", "203.0.113.7:51413").fails(output.CodeConfirmationRequired)
	run(t, srv, "transfer", "ban-peers", "not-a-peer", "--yes").fails(output.CodeInvalidArgument)
	run(t, srv, "transfer", "ban-peers", "203.0.113.7:51413", "198.51.100.2:6881", "--yes").ok()
	if got := srv.Calls("transfer/banPeers")[0].Params.Get("peers"); got != "203.0.113.7:51413|198.51.100.2:6881" {
		t.Errorf("peers: %q", got)
	}
	srv.AppVersion = "v5.2.4"
	run(t, srv, "transfer", "pause", "--yes").fails(output.CodeUnsupported)
}
