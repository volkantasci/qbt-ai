//go:build integration

package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppInfoAndServerFilesystem(t *testing.T) {
	info := q(t, "app", "info").ok()
	if info["app_version"] != env.version.String() || info["default_save_path"] != "/downloads" {
		t.Errorf("app info: %v", info)
	}
	if atLeast("5.2.0") == (info["launched_at"] == nil) {
		t.Errorf("launched_at = %v on %s", info["launched_at"], env.version)
	}
	if lt, _ := info["build"].(map[string]any)["libtorrent"].(string); lt == "" {
		t.Errorf("build info: %v", info["build"])
	}

	// The server's view of the mounted download directory.
	marker := uniq("marker")
	if err := os.MkdirAll(filepath.Join(env.downloads, marker, "inner"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.downloads, marker, "file.txt"), []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.Join(env.downloads, marker)) })
	ls := q(t, "app", "ls", "/downloads/"+marker).ok()
	entries := ls["entries"].([]any)
	if ls["count"].(float64) != 2 || entries[0].(map[string]any)["type"] != "dir" || entries[0].(map[string]any)["name"] != "inner" ||
		entries[1].(map[string]any)["type"] != "file" || entries[1].(map[string]any)["path"] != "/downloads/"+marker+"/file.txt" {
		t.Errorf("app ls: %v", ls)
	}
	if only := q(t, "app", "ls", "/downloads/"+marker, "--mode", "files").ok(); only["count"].(float64) != 1 {
		t.Errorf("--mode files: %v", only)
	}
	q(t, "app", "ls", "/downloads/"+marker+"/missing").fails("not_found", 7)
	q(t, "app", "ls", "not/absolute").fails("invalid_argument", 2)

	if atLeast("5.3.0") {
		if free := q(t, "app", "free-space", "/downloads").ok(); free["free_space"].(float64) <= 0 {
			t.Errorf("free-space: %v", free)
		}
	} else {
		q(t, "app", "free-space", "/downloads").fails("unsupported", 13)
	}

	ifaces := q(t, "app", "interfaces").ok()
	hasLo := false
	for _, i := range ifaces["interfaces"].([]any) {
		hasLo = hasLo || i.(map[string]any)["id"] == "lo"
	}
	if !hasLo {
		t.Fatalf("no loopback interface: %v", ifaces)
	}
	withAddrs := q(t, "app", "interfaces", "--addresses", "lo").ok()
	if addrs := strs(withAddrs["addresses"]); len(addrs) == 0 || !strings.Contains(strings.Join(addrs, " "), "127.0.0.1") {
		t.Errorf("addresses of lo: %v", withAddrs["addresses"])
	}
	q(t, "app", "interfaces", "--addresses", "nosuch9").fails("not_found", 7)
	// Point the mail settings at the container itself first, so that the
	// test email is never sent anywhere.
	smtp := q(t, "app", "prefs", "get", "mail_notification_smtp").ok()["preferences"].(map[string]any)["mail_notification_smtp"].(string)
	t.Cleanup(func() { q(t, "app", "prefs", "set", "mail_notification_smtp="+smtp, "--yes") })
	q(t, "app", "prefs", "set", "mail_notification_smtp=127.0.0.1", "--yes").ok()
	q(t, "app", "test-email").ok()
}

func TestPreferences(t *testing.T) {
	all := q(t, "app", "prefs", "get").ok()
	if all["count"].(float64) < 100 {
		t.Errorf("expected the full preference set, got %v keys", all["count"])
	}
	one := q(t, "app", "prefs", "get", "max_active_downloads", "save_path", "dht").ok()["preferences"].(map[string]any)
	if one["save_path"] != "/downloads" || one["dht"] != false {
		t.Errorf("prefs: %v", one)
	}
	before := one["max_active_downloads"].(float64)
	t.Cleanup(func() { q(t, "app", "prefs", "set", "max_active_downloads="+itoa(int(before)), "--yes") })

	q(t, "app", "prefs", "get", "no_such_preference").fails("not_found", 7)
	q(t, "app", "prefs", "set", "no_such_preference=1", "--yes").fails("not_found", 7)
	q(t, "app", "prefs", "set", "dht=perhaps", "--yes").fails("invalid_argument", 2)

	e := q(t, "app", "prefs", "set", "max_active_downloads=11").fails("confirmation_required", 10)
	ch := e["details"].(map[string]any)["changes"].([]any)[0].(map[string]any)
	if ch["from"].(float64) != before || ch["to"].(float64) != 11 {
		t.Errorf("confirmation change: %v", ch)
	}
	q(t, "app", "prefs", "set", "max_active_downloads=11", "--dry-run").ok()
	if got := q(t, "app", "prefs", "get", "max_active_downloads").ok()["preferences"].(map[string]any)["max_active_downloads"]; got.(float64) != before {
		t.Errorf("neither a refused nor a dry run may change the value; it is now %v", got)
	}
	q(t, "app", "prefs", "set", "max_active_downloads=11", "max_active_uploads=12", "--yes").ok()
	after := q(t, "app", "prefs", "get", "max_active_downloads", "max_active_uploads").ok()["preferences"].(map[string]any)
	if after["max_active_downloads"].(float64) != 11 || after["max_active_uploads"].(float64) != 12 {
		t.Errorf("after set: %v", after)
	}

	// Secrets: set one, and make sure it never comes back unless asked for.
	q(t, "app", "prefs", "set", "proxy_password=integration-proxy-secret", "--yes").ok()
	t.Cleanup(func() { q(t, "app", "prefs", "set", "proxy_password=", "--yes") })
	r := q(t, "app", "prefs", "get")
	doc := r.ok()
	if strings.Contains(r.stdout, "integration-proxy-secret") || doc["preferences"].(map[string]any)["proxy_password"] != "<redacted>" {
		t.Error("proxy_password is not redacted")
	}
	if got := q(t, "app", "prefs", "get", "proxy_password", "--show-secrets").ok()["preferences"].(map[string]any)["proxy_password"]; got != "integration-proxy-secret" {
		t.Errorf("--show-secrets: %v", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func TestCookies(t *testing.T) {
	if !atLeast("5.1.0") {
		q(t, "app", "cookies", "list").fails("unsupported", 13)
		return
	}
	file := filepath.Join(t.TempDir(), "cookies.json")
	content := `[{"name":"session","domain":"tracker.invalid","path":"/","value":"integration-cookie-secret","expires_at":"2031-01-01T00:00:00Z"}]`
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q(t, "app", "cookies", "set", "--clear", "--yes") })
	q(t, "app", "cookies", "set", "--file", file).fails("confirmation_required", 10)
	q(t, "app", "cookies", "set", "--file", file, "--yes").ok()
	r := q(t, "app", "cookies", "list")
	list := r.ok()
	ck := list["cookies"].([]any)[0].(map[string]any)
	if strings.Contains(r.stdout, "integration-cookie-secret") || ck["value"] != "<redacted>" {
		t.Error("the cookie value is not redacted")
	}
	if ck["name"] != "session" || ck["domain"] != "tracker.invalid" || ck["expires_at"] != "2031-01-01T00:00:00Z" {
		t.Errorf("cookie: %v", ck)
	}
	if got := q(t, "app", "cookies", "list", "--show-secrets").ok()["cookies"].([]any)[0].(map[string]any)["value"]; got != "integration-cookie-secret" {
		t.Errorf("--show-secrets: %v", got)
	}
	q(t, "app", "cookies", "set", "--clear", "--yes").ok()
	if n := q(t, "app", "cookies", "list").ok()["count"].(float64); n != 0 {
		t.Errorf("%v cookies left after --clear", n)
	}
}

func TestClientData(t *testing.T) {
	if !atLeast("5.2.0") {
		q(t, "app", "clientdata", "get").fails("unsupported", 13)
		return
	}
	key := uniq("key")
	q(t, "app", "clientdata", "set", key+`={"n":1,"s":"x"}`, key+"-plain=hello").ok()
	got := q(t, "app", "clientdata", "get", key, key+"-plain").ok()["data"].(map[string]any)
	if got[key].(map[string]any)["n"].(float64) != 1 || got[key+"-plain"] != "hello" {
		t.Errorf("client data: %v", got)
	}
	q(t, "app", "clientdata", "get").ok()
	q(t, "app", "clientdata", "set", key+"=null", key+"-plain=null").ok()
	if left := q(t, "app", "clientdata", "get", key).ok(); left["count"].(float64) != 0 {
		t.Errorf("null must delete the key: %v", left)
	}
}

func TestTransferLimitsAndModes(t *testing.T) {
	info := q(t, "transfer", "info").ok()
	if info["dl_limit"] != nil || info["dht_nodes"].(float64) != 0 {
		t.Errorf("transfer info: %v", info)
	}
	t.Cleanup(func() {
		q(t, "transfer", "limits", "set", "--dl", "unlimited", "--up", "unlimited", "--alt-dl", "10240", "--alt-up", "10240", "--yes")
		q(t, "transfer", "alt-speed", "set", "off", "--yes")
	})

	q(t, "transfer", "limits", "set", "--dl", "3145728").fails("confirmation_required", 10)
	q(t, "transfer", "limits", "set", "--dl", "3145728", "--up", "262144", "--alt-dl", "65536", "--yes").ok()
	lim := q(t, "transfer", "limits", "get").ok()
	if lim["dl_limit"].(float64) != 3145728 || lim["up_limit"].(float64) != 262144 || lim["alt_dl_limit"].(float64) != 65536 || lim["alt_speed_enabled"] != false {
		t.Errorf("limits: %v", lim)
	}
	altUp := lim["alt_up_limit"]
	// Changing one limit must leave the other three alone.
	q(t, "transfer", "limits", "set", "--up", "unlimited", "--yes").ok()
	lim = q(t, "transfer", "limits", "get").ok()
	if lim["dl_limit"].(float64) != 3145728 || lim["up_limit"] != nil || lim["alt_dl_limit"].(float64) != 65536 || lim["alt_up_limit"] != altUp {
		t.Errorf("after changing only --up: %v", lim)
	}
	if got := q(t, "transfer", "info").ok(); got["dl_limit"].(float64) != 3145728 || got["up_limit"] != nil {
		t.Errorf("transfer info must show the limits in force: %v", got)
	}

	q(t, "transfer", "alt-speed", "set", "on").fails("confirmation_required", 10)
	q(t, "transfer", "alt-speed", "set", "on", "--yes").ok()
	q(t, "transfer", "alt-speed", "set", "on", "--yes").ok() // idempotent
	if q(t, "transfer", "alt-speed", "get").ok()["alt_speed_enabled"] != true {
		t.Error("alternative speed mode is not on")
	}
	if got := q(t, "transfer", "info").ok(); got["dl_limit"].(float64) != 65536 || got["alt_speed_enabled"] != true {
		t.Errorf("with alt speed on, the alternative limit is the one in force: %v", got)
	}
	if st := q(t, "status").ok(); st["alt_speed_enabled"] != true {
		t.Errorf("status: %v", st["alt_speed_enabled"])
	}
	q(t, "transfer", "alt-speed", "set", "off", "--yes").ok()

	if atLeast("5.3.0") {
		q(t, "transfer", "pause").fails("confirmation_required", 10)
		q(t, "transfer", "pause", "--yes").ok()
		eventually(t, "status to report the paused session", func() bool { return q(t, "status").ok()["session_paused"] == true })
		q(t, "transfer", "resume").ok()
		eventually(t, "status to report the resumed session", func() bool { return q(t, "status").ok()["session_paused"] == false })
	} else {
		q(t, "transfer", "pause", "--yes").fails("unsupported", 13)
		q(t, "transfer", "resume").fails("unsupported", 13)
	}

	// Banning uses TEST-NET addresses, which are never routed.
	t.Cleanup(func() { q(t, "app", "prefs", "set", "banned_IPs=", "--yes") })
	q(t, "transfer", "ban-peers", "203.0.113.7:51413").fails("confirmation_required", 10)
	q(t, "transfer", "ban-peers", "203.0.113.7:51413", "--yes").ok()
	if banned := q(t, "app", "prefs", "get", "banned_IPs").ok()["preferences"].(map[string]any)["banned_IPs"]; !strings.Contains(banned.(string), "203.0.113.7") {
		t.Errorf("banned_IPs = %v", banned)
	}
}

func TestAPIKeyManagement(t *testing.T) {
	if !atLeast("5.2.0") {
		q(t, "app", "api-key", "rotate", "--reveal", "--yes").fails("unsupported", 13)
		q(t, "app", "api-key", "delete", "--yes").fails("unsupported", 13)
		return
	}
	q(t, "app", "api-key", "rotate", "--yes").fails("invalid_argument", 2)
	q(t, "app", "api-key", "rotate", "--reveal").fails("confirmation_required", 10)
	q(t, "status").ok() // the refused rotations left the key alone

	oldKey := env.apiKey
	rot := q(t, "app", "api-key", "rotate", "--reveal", "--yes").ok()
	newKey, _ := rot["result"].(map[string]any)["api_key"].(string)
	if !strings.HasPrefix(newKey, "qbt_") || newKey == oldKey {
		t.Fatalf("rotate --reveal returned %q", newKey)
	}
	env.apiKey = newKey
	base := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "XDG_CONFIG_HOME=" + t.TempDir(), "QBT_AI_URL=" + env.url}
	qEnv(t, append(base, "QBT_AI_API_KEY="+oldKey), "status").fails("auth_failed", 5)
	q(t, "status").ok()

	// --save: the key goes into the profile and never onto stdout.
	prof := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "XDG_CONFIG_HOME=" + t.TempDir()}
	keyFile := filepath.Join(t.TempDir(), "api.key")
	if err := os.WriteFile(keyFile, []byte(env.apiKey), 0o600); err != nil {
		t.Fatal(err)
	}
	qEnv(t, prof, "config", "set", "it", "--url", env.url, "--api-key-file", keyFile).ok()
	saved := qEnv(t, prof, "app", "api-key", "rotate", "--save", "--yes")
	if doc := saved.ok(); doc["result"].(map[string]any)["saved_to"] != keyFile {
		t.Errorf("rotate --save: %v", doc)
	}
	data, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	env.apiKey = strings.TrimSpace(string(data))
	if strings.Contains(saved.stdout, env.apiKey) {
		t.Error("rotate --save printed the new key")
	}
	qEnv(t, prof, "status").ok()

	// Delete the key, then restore one through password login so that the
	// rest of the suite keeps using API-key authentication.
	q(t, "app", "api-key", "delete").fails("confirmation_required", 10)
	q(t, "app", "api-key", "delete", "--yes").ok()
	dead := env.apiKey
	pw := append(base, "QBT_AI_USERNAME="+username, "QBT_AI_PASSWORD="+password)
	qEnv(t, append(base, "QBT_AI_API_KEY="+dead), "status").fails("auth_failed", 5)
	restored := qEnv(t, pw, "app", "api-key", "rotate", "--reveal", "--yes").ok()
	env.apiKey = restored["result"].(map[string]any)["api_key"].(string)
	q(t, "status").ok()
}
