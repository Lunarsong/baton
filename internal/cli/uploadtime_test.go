package cli_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"baton/internal/cli"
	"baton/internal/config"
	"baton/internal/httpapi"
)

// TestUploadsWaitTheirTime (BAT-256): baton attach and baton doc import
// wait for as long as the server may take a body and then write it, past
// the minute other commands wait, so a file sent over a slow link is not
// given up by its sender. Each stops at that limit and names it.
func TestUploadsWaitTheirTime(t *testing.T) {
	if server := httpapi.UploadTimeout + config.Default().WriteTimeout; cli.UploadTimeout() < server {
		t.Errorf("baton attach waits %s; the server may take %s", cli.UploadTimeout(), server)
	}
	cli.SetUploadTimeout(t, 300*time.Millisecond)
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	defer srv.Close()
	defer close(stop)
	cfg := waitConfig(t, srv.URL, "bst_0123456789abcdefghijklmnopqrstuvwxyzABCDEFG", "")
	work := t.TempDir()
	os.WriteFile(filepath.Join(work, "build.log"), []byte("ok\n"), 0o600)
	os.WriteFile(filepath.Join(work, "notes.md"), []byte("# Notes\n\nWords.\n"), 0o600)
	for _, args := range [][]string{{"attach", "PA-1", "build.log"}, {"doc", "import", "notes.md", "--workspace", "PA"}} {
		start := time.Now()
		r := inDir(t, work, append([]string{"--config-dir", cfg}, args...)...)
		if r.code != cli.ExitTimeout || !strings.Contains(r.stderr, "timed out after 300ms") || time.Since(start) > 20*time.Second {
			t.Errorf("%v: exit %d after %s: %s", args, r.code, time.Since(start), r.stderr)
		}
	}
}
