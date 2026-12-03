package cli_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSessionEndAbandon (appendix A2): an end the server refuses with
// handoff_required is reported with its code and keeps the session held;
// --abandon sends abandon, and the ended session is forgotten.
func TestSessionEndAbandon(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	held := filepath.Join(cfg, "session.json")

	srv.answer = func(w http.ResponseWriter, _ seen) {
		writeProblem(w, http.StatusUnprocessableEntity, map[string]any{"code": "handoff_required",
			"detail": "Your session holds PA-1 in in-progress, an active state, with no hand-off under its claim."})
	}
	r := run(t, "--config-dir", cfg, "session", "end")
	if r.code == 0 || !strings.Contains(r.stdout+r.stderr, "handoff_required") {
		t.Fatalf("a refused end: exit %d, %s%s", r.code, r.stdout, r.stderr)
	}
	if strings.Contains(string(srv.last(t).Body), "abandon") {
		t.Fatalf("session end sent %s, with no --abandon", srv.last(t).Body)
	}
	if _, err := os.Stat(held); err != nil {
		t.Fatalf("a refused end forgot the session: %v", err)
	}

	srv.answer = nil
	mustRun(t, "--config-dir", cfg, "session", "end", "--abandon")
	if got := srv.last(t); !strings.Contains(string(got.Body), `"abandon":true`) {
		t.Fatalf("session end --abandon sent %s", got.Body)
	}
	if _, err := os.Stat(held); err == nil {
		t.Fatal("the abandoned session is still held")
	}
}
