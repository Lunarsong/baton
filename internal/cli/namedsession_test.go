package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"baton/internal/cli"
)

// heldIn is the session id and token a session file holds, or "" for none.
func heldIn(t *testing.T, cfg, file string) (id, token string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg, file))
	if os.IsNotExist(err) {
		return "", ""
	}
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
		SessionToken string `json:"session_token"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return s.Session.ID, s.SessionToken
}

// TestNamedSessionBesideTheFirst: baton session start --name review keeps a
// second session in session-review.json while session.json's stays live;
// --session review acts as it; start and --replace under the name touch only
// it; session end --name ends it; a name outside the pattern is refused
// before anything is sent (R305).
func TestNamedSessionBesideTheFirst(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	start := []string{"--config-dir", cfg, "session", "start", "--role", "PA=implementer"}
	mustRun(t, start...)
	firstID, firstToken := heldIn(t, cfg, "session.json")

	n := len(srv.requests())
	mustRun(t, append(start, "--name", "review")...)
	reviewID, reviewToken := heldIn(t, cfg, "session-review.json")
	if got, want := sentSince(srv, n), []string{"POST /v1/sessions (bt_c_conn1)"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("start --name review sent %v; want %v", got, want)
	}
	if id, _ := heldIn(t, cfg, "session.json"); id != firstID || reviewID == "" || reviewID == firstID {
		t.Fatalf("session.json holds %q (want %s), session-review.json %q", id, firstID, reviewID)
	}

	// --session review acts as the review session; without it, the first.
	n = len(srv.requests())
	mustRun(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--session", "review")
	mustRun(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7")
	if got, want := sentSince(srv, n), []string{"GET /v1/tickets/PA-7 (" + reviewToken + ")", "GET /v1/tickets/PA-7 (" + firstToken + ")"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the calls sent %v; want %v", got, want)
	}

	// A second start under the name is refused while its session is live;
	// --replace ends that session only.
	r := run(t, append(start, "--name", "review")...)
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, reviewID) {
		t.Fatalf("a second start --name review: exit %d: %s", r.code, r.stderr)
	}
	n = len(srv.requests())
	mustRun(t, append(start, "--name", "review", "--replace")...)
	ended := false
	for _, s := range sentSince(srv, n) {
		if strings.Contains(s, "/end") {
			ended = true
			if s != "POST /v1/sessions/"+reviewID+"/end ("+reviewToken+")" {
				t.Fatalf("start --name review --replace ended %s", s)
			}
		}
	}
	replacedID, _ := heldIn(t, cfg, "session-review.json")
	if id, _ := heldIn(t, cfg, "session.json"); !ended || id != firstID || replacedID == reviewID {
		t.Fatalf("--replace under review: ended %v; session.json %q (want %s); session-review.json %q", ended, id, firstID, replacedID)
	}

	// session end --name review ends it and leaves the first.
	mustRun(t, "--config-dir", cfg, "session", "end", "--name", "review")
	if id, _ := heldIn(t, cfg, "session-review.json"); id != "" {
		t.Fatalf("session-review.json still holds %s", id)
	}
	if id, _ := heldIn(t, cfg, "session.json"); id != firstID {
		t.Fatalf("session end --name review left session.json holding %q, want %s", id, firstID)
	}

	// A name outside [a-z0-9-]{1,32} is refused, and nothing is sent.
	n = len(srv.requests())
	for _, bad := range []string{"Review", "../x", "review.json", strings.Repeat("a", 33)} {
		if r := run(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7", "--session", bad); r.code == 0 || !strings.Contains(r.stderr, "--session") {
			t.Errorf("--session %q: exit %d: %s", bad, r.code, r.stderr)
		}
	}
	if got := sentSince(srv, n); len(got) != 0 {
		t.Fatalf("a refused name sent %v", got)
	}
}
