package cli_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
)

// TestSessionShowAsksTheServer (ruling R178; BAT-37): session show reads the
// held session from its server with the session's own token (session.get)
// and prints the permissions behind it: the connection's now, and the
// session's own while the two differ. With the server gone, it shows the
// copy session.json holds and says so. It never prints the token.
func TestSessionShowAsksTheServer(t *testing.T) {
	srv := newFake(t)
	cfg := newConfigDir(t)
	mustRun(t, "--config-dir", cfg, "enroll", "--server", srv.URL, "--code", "bt_e_x_CODE", "--host-label", "box-a")
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")

	var shown struct {
		Session  api.SessionDetail `json:"session"`
		FromFile string            `json:"from_file"`
	}
	r := mustRun(t, "--config-dir", cfg, "session", "show")
	decode(t, r.stdout, &shown)
	if got := srv.last(t); got.Method != http.MethodGet || got.Path != "/v1/sessions/"+shown.Session.ID || got.Auth != "Bearer bt_s_session2" {
		t.Fatalf("session show sent %s %s with %q", got.Method, got.Path, got.Auth)
	}
	if strings.Join(shown.Session.Scopes, ",") != "decide,read,write" || strings.Join(shown.Session.SessionScopes, ",") != "read,write" ||
		shown.FromFile != "" || strings.Contains(r.stdout, "bt_s_") {
		t.Fatalf("session show printed %s", r.stdout)
	}
	r = mustRun(t, "--config-dir", cfg, "--json=false", "session", "show")
	if !strings.Contains(r.stdout, "\nPermissions: decide, read, write. This session holds read, write; the next session holds them all.\n") {
		t.Errorf("session show printed %s", r.stdout)
	}
	// R224: the connection's other workspaces, which the session does not
	// act in, and how to act there too.
	if want := "\nIts connection also holds PB, QA, where this session does not act; to act there too: baton session start --replace, with a --role WS=ROLE for each workspace.\n"; !strings.Contains(r.stdout, want) ||
		strings.Join(shown.Session.OtherWorkspaces, ",") != "PB,QA" {
		t.Errorf("session show printed %s; want %q", r.stdout, want)
	}

	srv.Close()
	shown.Session, shown.FromFile = api.SessionDetail{}, ""
	r = mustRun(t, "--config-dir", cfg, "session", "show")
	decode(t, r.stdout, &shown)
	if shown.Session.ID == "" || shown.Session.Scopes != nil || !strings.HasPrefix(shown.FromFile, srv.URL+" was not reached (") ||
		strings.Contains(r.stdout, "bt_s_") {
		t.Fatalf("session show with its server gone printed %s", r.stdout)
	}
	r = mustRun(t, "--config-dir", cfg, "--json=false", "session", "show")
	if !strings.Contains(r.stdout, "session.json holds, without its permissions: "+srv.URL+" was not reached (") || strings.Contains(r.stdout, "Permissions:") {
		t.Errorf("session show with its server gone printed %s", r.stdout)
	}
}
