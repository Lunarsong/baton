package cli_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestConnectionReadNote: baton wait and baton call that send the
// connection token to event.list or event.read, while the configuration
// directory holds a named session that is live by its own record, say on
// standard error, once, that the read keeps no session seen and name
// --session NAME. A session held under the name used, a named session
// that ended or expired, or another operation gives no note (BAT-28).
func TestConnectionReadNote(t *testing.T) {
	f := newWaitFake(t)
	f.answer = func(w http.ResponseWriter, r *http.Request, n int) bool {
		listPage(w, 41, 1, false)
		return true
	}
	cfg := newConfigDir(t)
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	put := func(file string, v any) {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		writePrivate(t, filepath.Join(cfg, file), string(b))
	}
	session := func(id string, expires, ended int64) map[string]any {
		return map[string]any{"server": f.URL, "credential": "connection_token", "session_token": "bt_s_" + id,
			"session": map[string]any{"id": id, "kind": "agent_run", "actor": "impl-1", "acting_roles": map[string]string{"PA": "implementer"},
				"started_at": 1, "expires_at": expires, "ended_at": ended}}
	}
	later := time.Now().Add(time.Hour).UnixMilli()
	put("credentials.json", map[string]any{"server": f.URL, "install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "connection_token": "bt_c_conn1"})
	put("session-old.json", session("s_old", 2, 0))
	put("session-done.json", session("s_done", later, 1))

	note := "keeps no session seen"
	notes := func(stderr string) int { return strings.Count(stderr, note) }
	check := func(what string, want string, args ...string) {
		t.Helper()
		r := run(t, append([]string{"--config-dir", cfg}, args...)...)
		switch {
		case want == "" && notes(r.stderr) != 0:
			t.Errorf("%s: a note with no named live session to name:\n%s", what, r.stderr)
		case want != "" && (notes(r.stderr) != 1 || !strings.Contains(r.stderr, want+": it sends the connection token, which "+note) ||
			!strings.Contains(r.stderr, "--session review")):
			t.Errorf("%s: want one note from %s naming --session review; exit %d\nstderr: %s", what, want, r.code, r.stderr)
		case strings.Contains(r.stderr, "--session old") || strings.Contains(r.stderr, "--session done"):
			t.Errorf("%s: the note names a session that expired or ended:\n%s", what, r.stderr)
		}
		if want != "" && strings.Count(r.stdout, "\n") != 1 {
			t.Errorf("%s: standard output changed: %q", what, r.stdout)
		}
	}

	check("no named live session, wait", "", "wait", "--timeout", "5s")
	check("no named live session, call", "", "call", "event.list")

	put("session-review.json", session("s_review", later, 0))
	check("wait with the connection token", "baton wait", "wait", "--timeout", "5s")
	check("call event.list with the connection token", "baton call", "call", "event.list")
	check("call event.read with the connection token", "baton call", "call", "event.read", "ws=PA")
	check("wait as the named session", "", "wait", "--timeout", "5s", "--session", "review")
	check("call event.list as the named session", "", "call", "event.list", "--session", "review")

	r := run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7")
	if notes(r.stderr) != 0 {
		t.Errorf("ticket.get: a note for an operation other than event.list and event.read:\n%s", r.stderr)
	}

	put("session-build.json", session("s_build", later, 0))
	r = run(t, "--config-dir", cfg, "call", "event.list")
	if notes(r.stderr) != 1 || !strings.Contains(r.stderr, "holds the named sessions build, review: add --session NAME, such as --session build,") {
		t.Errorf("two named live sessions: want one note naming both:\n%s", r.stderr)
	}

	put("session.json", session("s_default", later, 0))
	check("wait as the session held under no name", "", "wait", "--timeout", "5s")
}
