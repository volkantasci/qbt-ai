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
	deadline := time.Now().Add(30 * time.Second)
	for {
		resp, err := http.Get(env.url + "/api/v2/app/version")
		if err != nil {
			break
		}
		resp.Body.Close()
		if time.Now().After(deadline) {
			t.Fatal("qBittorrent is still answering 30 seconds after `app shutdown --yes`")
		}
		time.Sleep(300 * time.Millisecond)
	}
	q(t, "status").fails("unreachable", 4)
}
