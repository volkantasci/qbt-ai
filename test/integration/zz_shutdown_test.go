//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"
)

// TestShutdown must stay the last test in the package (the file name sorts
// last): it stops the server.
func TestShutdown(t *testing.T) {
	q(t, "app", "shutdown").fails("confirmation_required", 10)
	q(t, "app", "shutdown", "--dry-run").ok()
	q(t, "status").ok() // still running

	q(t, "app", "shutdown", "--yes").ok()
	// A server that is shutting down may still accept a connection without
	// ever answering it, so every probe needs its own timeout.
	probe := &http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(60 * time.Second)
	for {
		resp, err := probe.Get(env.url + "/api/v2/app/version")
		if err != nil {
			break
		}
		resp.Body.Close()
		if time.Now().After(deadline) {
			t.Fatal("qBittorrent is still answering 60 seconds after `app shutdown --yes`")
		}
		time.Sleep(300 * time.Millisecond)
	}
	qEnv(t, with(qbtEnv(t), "QBT_AI_TIMEOUT=5"), "status").fails("unreachable", 4)
}
