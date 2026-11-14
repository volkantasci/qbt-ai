//go:build integration

package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSchemaAndVersionNeedNoServer(t *testing.T) {
	bare := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "XDG_CONFIG_HOME=" + t.TempDir()}
	doc := qEnv(t, bare, "schema").ok()
	if len(doc["commands"].([]any)) != len(env.paths) {
		t.Errorf("the binary's schema lists %d commands, the committed schema %d: regenerate schema/qbt-ai.schema.json",
			len(doc["commands"].([]any)), len(env.paths))
	}
	qEnv(t, bare, "schema", "--summary").okAs("SchemaSummary")
	qEnv(t, bare, "schema", "torrent", "add").ok()
	qEnv(t, bare, "version").ok()
	qEnv(t, bare, "config", "path").ok()
	qEnv(t, bare, "config", "show").ok()
	qEnv(t, bare, "status").fails("config_error", 3)
}

func TestStatus(t *testing.T) {
	doc := q(t, "status").ok()
	if doc["app_version"] != env.version.String() || doc["url"] != env.url {
		t.Errorf("status: %v", doc)
	}
	wantAuth := "password"
	if env.apiKey != "" {
		wantAuth = "api_key"
	}
	if doc["auth_method"] != wantAuth {
		t.Errorf("auth_method = %v, want %s", doc["auth_method"], wantAuth)
	}
	if doc["dht_nodes"].(float64) != 0 {
		t.Errorf("DHT must be off in the test instance, dht_nodes = %v", doc["dht_nodes"])
	}
	if free, _ := doc["free_space"].(float64); free <= 0 {
		t.Errorf("free_space = %v", doc["free_space"])
	}
	if atLeast("5.3.0") && doc["session_paused"] != false {
		t.Errorf("session_paused = %v", doc["session_paused"])
	}
}

func TestAuthenticationModes(t *testing.T) {
	base := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "XDG_CONFIG_HOME=" + t.TempDir(), "QBT_AI_URL=" + env.url}

	// Password login works on every version, and logs out again.
	r := qEnv(t, append(base, "QBT_AI_USERNAME="+username, "QBT_AI_PASSWORD="+password), "--verbose", "status")
	if doc := r.ok(); doc["auth_method"] != "password" {
		t.Errorf("auth_method = %v", doc["auth_method"])
	}
	if !strings.Contains(r.stderr, "auth/login") || !strings.Contains(r.stderr, "auth/logout") {
		t.Errorf("a password session must be opened and closed within the invocation:\n%s", r.stderr)
	}

	e := qEnv(t, append(base, "QBT_AI_USERNAME="+username, "QBT_AI_PASSWORD=wrong-password"), "status").fails("auth_failed", 5)
	if strings.Contains(e["message"].(string)+e["hint"].(string), "wrong-password") {
		t.Error("the rejected password is echoed in the error")
	}

	// No credentials: the server demands them, which is a configuration gap.
	qEnv(t, base, "status").fails("config_error", 3)

	if env.apiKey != "" {
		qEnv(t, append(base, "QBT_AI_API_KEY=qbt_0000000000000000000000000000"), "status").fails("auth_failed", 5)
		keyFile := filepath.Join(t.TempDir(), "key")
		if err := os.WriteFile(keyFile, []byte(env.apiKey+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if doc := qEnv(t, append(base, "QBT_AI_API_KEY_FILE="+keyFile), "status").ok(); doc["auth_method"] != "api_key" {
			t.Errorf("api key from file: %v", doc)
		}
	}

	qEnv(t, []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "XDG_CONFIG_HOME=" + t.TempDir(), "QBT_AI_URL=http://127.0.0.1:9", "QBT_AI_API_KEY=x"}, "status").fails("unreachable", 4)
}

func TestProfiles(t *testing.T) {
	home, xdg := t.TempDir(), t.TempDir()
	base := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "XDG_CONFIG_HOME=" + xdg}
	pwFile := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(pwFile, []byte(password), 0o600); err != nil {
		t.Fatal(err)
	}
	qEnv(t, base, "config", "set", "main", "--url", env.url+"/", "--username", username, "--password-file", pwFile).ok()
	qEnv(t, base, "config", "set", "broken", "--url", "http://127.0.0.1:9", "--api-key", "nope").ok()

	show := qEnv(t, base, "config", "show").ok()
	if show["default_profile"] != "main" || len(show["profiles"].([]any)) != 2 {
		t.Errorf("config show: %v", show)
	}
	if doc := qEnv(t, base, "status").ok(); doc["profile"] != "main" || doc["auth_method"] != "password" {
		t.Errorf("status through the default profile: %v", doc)
	}
	qEnv(t, base, "status", "--profile", "broken").fails("unreachable", 4)
	qEnv(t, base, "status", "--profile", "missing").fails("config_error", 3)

	qEnv(t, base, "config", "use", "broken").ok()
	qEnv(t, base, "status").fails("unreachable", 4)
	qEnv(t, base, "config", "remove", "broken").fails("confirmation_required", 10)
	qEnv(t, base, "config", "remove", "broken", "--yes").ok()
	// One profile left: it is used even though no default is set.
	qEnv(t, base, "status").ok()
}
