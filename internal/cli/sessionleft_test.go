package cli_test

import (
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"

	"baton/internal/api"
)

// leftWords is what the CLI says of a session left live with no record
// here: when it ends by itself, from the server's own limits, and how its
// human or an admin ends it sooner (BAT-116).
func leftWords() string {
	return fmt.Sprintf("it ends once unseen for %d minutes, unless it holds a live claim, and at %d hours at the latest; its human or an admin can end it sooner with session.revoke",
		int(api.SessionUnseen.Minutes()), int(api.SessionLife.Hours()))
}

// A start whose token cannot be stored, and whose end then fails, says
// when the session it left live ends (BAT-116). TestEdgeMessages pins the
// same words after a start whose answer was an edge's page.
func TestUnstoredSessionLeftWords(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a directory its owner cannot write")
	}
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	const id = "s_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
	srv.mu.Lock()
	srv.answer = func(w http.ResponseWriter, r seen) {
		if r.Method == http.MethodPost && r.Path == "/v1/sessions" {
			writeJSON(w, 201, api.SessionStartOut{SessionToken: "bt_s_left", Session: api.SessionView{ID: id}})
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	srv.mu.Unlock()
	if err := os.Chmod(cfg, 0o500); err != nil {
		t.Fatal(err)
	}
	r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	_ = os.Chmod(cfg, 0o700)
	if r.code == 0 || !strings.Contains(r.stderr, "ending session "+id+", just started, failed too (") ||
		!strings.HasSuffix(strings.TrimSpace(r.stderr), "): it stays live with no local record: "+leftWords()) {
		t.Fatalf("a start that could neither store nor end its session: exit %d: %s\nwant it to end: %s", r.code, r.stderr, leftWords())
	}
}

// A start lost in transport, its request sent and no answer back, may have
// started a session, so it says what a lost answer says (R318).
func TestLostStartSessionLeftWords(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	srv.mu.Lock()
	srv.answer = func(w http.ResponseWriter, r seen) {
		if r.Method == http.MethodPost && r.Path == "/v1/sessions" {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close() // the request arrived; its answer never leaves
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}
	srv.mu.Unlock()
	r := run(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	if r.code == 0 || !strings.Contains(r.stderr, "starting a session at "+srv.URL+": ") ||
		!strings.HasSuffix(strings.TrimSpace(r.stderr), "; a session may have started with no record here: "+leftWords()) {
		t.Fatalf("a start lost in transport: exit %d: %s\nwant it to end: a session may have started with no record here: %s", r.code, r.stderr, leftWords())
	}
}
