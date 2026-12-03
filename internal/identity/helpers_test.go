package identity_test

import (
	"context"
	"database/sql"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/store"
)

// body is a request body.
type body = map[string]any

// newPassword is a password for a test human.
func newPassword() string { return "pw-" + clock.Secret(10) }

// newInstall is a new install id, as baton enroll makes one.
func newInstall() string { return clock.Secret(16) }

// one reads a single value, failing the test on error.
func one[T any](t testing.TB, w *apitest.World, q string, args ...any) T {
	t.Helper()
	var v T
	if err := w.Store().R.QueryRowContext(context.Background(), q, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v
}

// count counts rows.
func count(t testing.TB, w *apitest.World, q string, args ...any) int {
	t.Helper()
	return one[int](t, w, "SELECT COUNT(*) FROM "+q, args...)
}

// exec runs one statement on the writer pool.
func exec(t testing.TB, w *apitest.World, q string, args ...any) {
	t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// sessionEnd returns a session's end reason, or "" while it is live.
func sessionEnd(t testing.TB, w *apitest.World, id string) string {
	t.Helper()
	var ended sql.NullInt64
	var reason sql.NullString
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT ended_at, end_reason FROM session WHERE id = ?", id).
		Scan(&ended, &reason); err != nil {
		t.Fatalf("session %s: %v", id, err)
	}
	if !ended.Valid {
		return ""
	}
	return reason.String
}

// revoked reports whether a credential is revoked.
func revoked(t testing.TB, w *apitest.World, id string) bool {
	t.Helper()
	var at sql.NullInt64
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT revoked_at FROM credential WHERE id = ?", id).Scan(&at); err != nil {
		t.Fatalf("credential %s: %v", id, err)
	}
	return at.Valid
}

// head returns a stream's event_seq: 0 is the instance stream.
func head(t testing.TB, w *apitest.World, ws int64) int64 {
	t.Helper()
	if ws == 0 {
		return one[int64](t, w, "SELECT event_seq FROM instance WHERE id = 1")
	}
	return one[int64](t, w, "SELECT event_seq FROM workspace WHERE id = ?", ws)
}

// me reads a web client's own account through auth.session.
func me(t testing.TB, c *apitest.Client) api.AuthSessionOut {
	t.Helper()
	var out api.AuthSessionOut
	c.Call("auth.session", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out
}

// invite creates a person with person.create as lead and returns the
// invitation link's token.
func invite(t testing.TB, w *apitest.World, handle string) string {
	t.Helper()
	var out api.PersonCreateOut
	w.Lead().Call("person.create", nil, body{"handle": handle}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	if out.InvitationLink == "" || out.InvitationExpiresAt != w.Clock.NowMs()+24*3600*1000 {
		t.Fatalf("person.create: invitation %q expiring at %d", out.InvitationLink, out.InvitationExpiresAt)
	}
	return apitest.LinkToken(out.InvitationLink)
}

// login signs a human in and returns the response.
func login(w *apitest.World, handle, pw string) *apitest.Response {
	return w.Anonymous().Call("auth.login", nil, body{"handle": handle, "password": pw})
}

// personalToken creates a personal token for a web client and returns it
// and its id.
func personalToken(t testing.TB, c *apitest.Client, workspaces []string, scopes ...string) (string, string) {
	t.Helper()
	if len(scopes) == 0 {
		scopes = []string{"read", "write"}
	}
	var out api.TokenCreateOut
	c.Call("token.create", nil, body{"label": "laptop CLI", "workspaces": workspaces, "scopes": scopes, "expires_in_days": 30}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.PersonalToken, out.Token.ID
}

// cliSession starts a human CLI session with a personal token from addr,
// as baton session start --token-file does, and returns its client.
func cliSession(t testing.TB, w *apitest.World, handle, token, addr, host string, roles map[string]string) *apitest.Client {
	t.Helper()
	var out api.SessionStartOut
	w.Token(token).From(addr).Call("session.start", nil, body{"acting_roles": roles, "install_id": newInstall(), "host_label": host,
		"client_version": "1.0.0"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	if out.Session.Kind != "human_cli" || !out.Session.HostLabelReported || out.Session.HostLabel != host {
		t.Fatalf("session.start with a personal token: %+v", out.Session)
	}
	c := w.Token(out.SessionToken).From(addr)
	c.Handle, c.Kind, c.SessionID, c.HostLabel = handle, "human", out.Session.ID, host
	return c
}

// startSession starts another session with an agent's connection token, from
// the connection's own address, install id and host label, and returns its
// client.
func startSession(t testing.TB, w *apitest.World, a *apitest.Client, roles map[string]string) *apitest.Client {
	t.Helper()
	m := a.Connection()
	var out api.SessionStartOut
	m.Call("session.start", nil, body{"acting_roles": roles, "install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	c := w.Token(out.SessionToken).From(m.Addr)
	c.Handle, c.Kind, c.SessionID, c.ConnectionID, c.HostLabel = a.Handle, "agent", out.Session.ID, m.ConnectionID, m.HostLabel
	return c
}

// createTicket creates a ticket in ws as c and returns its key.
func createTicket(t testing.TB, c *apitest.Client, ws, key string) string {
	t.Helper()
	var out api.TicketCreateOut
	c.Call("ticket.create", apitest.P{"ws": ws}, body{"title": apitest.NextTitle(t), "idempotency_key": key}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Ticket.Key
}

// realWorld builds the world through the real operations, as P3's tests
// must (plan section 9).
func realWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *apitest.World {
	t.Helper()
	return apitest.NewReal(t, engine, opts...)
}
