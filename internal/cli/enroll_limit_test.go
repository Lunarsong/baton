package cli_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/clock"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestEnrollRequestHeldBack (BAT-14, R198): a host past the enrolment
// window, against a test server, is told when it may ask again: baton
// enroll --request prints the refusal's time in words and exits 6, and
// sends nothing more.
func TestEnrollRequestHeldBack(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		// From the CLI's own address: three left waiting, then two the
		// pending cap refuses after the window took them.
		for i := 0; i < 5; i++ {
			r := w.Anonymous().Call("enrolment.request", nil, map[string]any{"install_id": clock.Secret(16), "host_label": "box-h",
				"client_version": "1.0.0", "agent": "coord-1", "new_agent": true, "workspaces": []map[string]string{{"workspace": apitest.PA, "role": "coordinator"}},
				"scopes": []string{"read"}})
			if want := map[bool]int{true: http.StatusCreated, false: http.StatusTooManyRequests}[i < 3]; r.Status != want {
				t.Fatalf("request %d: %d, want %d: %s", i+1, r.Status, want, r.Body)
			}
		}
		at := time.UnixMilli(w.Clock.NowMs() + 10*60*1000).UTC().Format("15:04:05")
		r := run(t, "--config-dir", newConfigDir(t), "enroll", "--request", "--server", w.URL, "--host-label", "box-k", "--agent", "coord-1",
			"--new-agent", "--role", "PA=coordinator", "--scope", "read")
		if r.code != cli.ExitRetryable || !strings.Contains(r.stderr, "429 rate_limited") || !strings.Contains(r.stderr, "Ask again in 10 minutes, at "+at+" UTC.") {
			t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.code, cli.ExitRetryable, r.stdout, r.stderr)
		}
	})
}
