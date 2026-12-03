package identity_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Tests for the independent review of slice 1.

// startedWith reads the started_with member of a session's session.started
// event.
func startedWith(t *testing.T, w *apitest.World, session string) map[string]any {
	t.Helper()
	raw := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'session.started' AND object_id = ?", session)
	var p map[string]any
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	sw, _ := p["started_with"].(map[string]any)
	return sw
}

// TestSessionStartedNamesItsCredential: a session.started event's actor is
// the new session; its payload names the credential that started it (the
// connection token, the personal token, the setup link, or a password), so a
// session can be traced from the events alone to what started it (guard
// started_with; finding semantics-session-started-misattributes-credential).
func TestSessionStartedNamesItsCredential(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		connectionToken := one[string](t, w, "SELECT id FROM credential WHERE kind = 'connection_token' AND connection_id = ?", a.ConnectionID)
		if sw := startedWith(t, w, a.SessionID); sw["credential"] != core.CredConnectionToken || sw["credential_id"] != connectionToken {
			t.Errorf("the agent's session: started_with %v; want the connection token %s", sw, connectionToken)
		}
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, tokID := personalToken(t, dev, []string{apitest.PA})
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", map[string]string{apitest.PA: "implementer"})
		if sw := startedWith(t, w, cli.SessionID); sw["credential"] != core.CredPersonalToken || sw["credential_id"] != tokID {
			t.Errorf("the human CLI session: started_with %v; want the personal token %s", sw, tokID)
		}
		lead := one[string](t, w, `SELECT s.id FROM session s JOIN actor p ON p.id = s.actor_id
			WHERE p.handle = ? AND s.kind = 'web' ORDER BY s.started_at LIMIT 1`, apitest.LeadHandle)
		if sw := startedWith(t, w, lead); sw["credential"] != core.CredSetupLink || sw["credential_id"] == nil {
			t.Errorf("lead's first web session: started_with %v; want the setup link", sw)
		}
		login(w, apitest.LeadHandle, w.Lead().Password).WantStatus(t, http.StatusOK)
		latest := one[string](t, w, `SELECT s.id FROM session s JOIN actor p ON p.id = s.actor_id
			WHERE p.handle = ? AND s.kind = 'web' ORDER BY s.started_at DESC, s.id DESC LIMIT 1`, apitest.LeadHandle)
		if sw := startedWith(t, w, latest); sw["credential"] != "password" || sw["credential_id"] != nil {
			t.Errorf("a sign-in's session: started_with %v; want password", sw)
		}
	})
}

// TestConnectionListUnknownResponsible: connection.list?responsible= answers a
// handle that names no actor exactly as one the caller shares nothing
// with: 200 with no connections, so the filter tells no handle apart (guard
// responsible_unknown_404; finding security-connection-list-handle-oracle).
func TestConnectionListUnknownResponsible(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.Human("adm-b", apitest.Admin, apitest.PB)
		known := dev.Call("connection.list", apitest.P{"responsible": "adm-b"}, nil).WantStatus(t, http.StatusOK)
		unknown := dev.Call("connection.list", apitest.P{"responsible": "nobody-zz"}, nil).WantStatus(t, http.StatusOK)
		if string(known.Body) != string(unknown.Body) || string(known.Body) != `{"connections":[],"total":0}` {
			t.Errorf("a handle in PB only: %s; an unknown handle: %s", known.Body, unknown.Body)
		}
	})
}

// TestRevokeRechecksWaitingWrite: a write that was identified before a
// revocation, and waited for the lock while it committed, is refused under
// the lock by the real identifier's recheck, with nothing written: after
// connection.revoke, session.revoke and disabling the actor (core's guard
// credential_recheck; finding tests-real-recheck-write-path-untested).
func TestRevokeRechecksWaitingWrite(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Bool
		var paused, release chan struct{}
		var mu sync.Mutex
		hooks := &core.Hooks{BeforeLock: func(op string) {
			if op != "ticket.update" || !armed.Load() {
				return
			}
			mu.Lock()
			p, r := paused, release
			mu.Unlock()
			close(p)
			select {
			case <-r:
			case <-time.After(10 * time.Second):
			}
		}}
		w := realWorld(t, engine, apitest.WithHooks(hooks))
		for i, c := range []struct {
			host, reason string
			revoke       func(a *apitest.Client) *apitest.Response
		}{
			{"box-a", "connection_revoked", func(a *apitest.Client) *apitest.Response {
				return w.Lead().Call("connection.revoke", apitest.P{"id": a.ConnectionID}, body{"reason": "Connection retired"})
			}},
			{"box-b", "revoked", func(a *apitest.Client) *apitest.Response {
				return w.Lead().Call("session.revoke", apitest.P{"id": a.SessionID}, body{"reason": "Left running"})
			}},
			{"box-c", "actor_disabled", func(a *apitest.Client) *apitest.Response {
				v := one[int64](t, w, "SELECT version FROM actor WHERE handle = ?", a.Handle)
				return w.Lead().Call("agent.update", apitest.P{"handle": a.Handle}, body{"expected_version": v, "disabled": true})
			}},
		} {
			a := w.Agent("impl-"+c.host, c.host, "implementer")
			key := createTicket(t, a, apitest.PA, "PA:recheck:"+c.host)
			mu.Lock()
			paused, release = make(chan struct{}), make(chan struct{})
			p, r := paused, release
			mu.Unlock()
			armed.Store(true)
			update := make(chan *apitest.Response, 1)
			go func() {
				update <- a.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": 1, "title": "Checkout flow: written after the revocation"})
			}()
			select {
			case <-p:
			case <-time.After(5 * time.Second):
				t.Fatalf("%d: the update never reached the lock", i)
			}
			armed.Store(false)
			c.revoke(a).WantStatus(t, http.StatusOK)
			close(r)
			u := <-update
			got := u.WantProblem(t, http.StatusUnauthorized, "session_ended")
			if got.Extra["end_reason"] != c.reason {
				t.Errorf("%s: end_reason %v; want %s", c.host, got.Extra["end_reason"], c.reason)
			}
			if n := count(t, w, "event WHERE type = 'ticket.updated' AND workspace_id = ?", w.WS(apitest.PA)); n != 0 {
				t.Fatalf("%s: %d ticket.updated events after the revocation", c.host, n)
			}
		}
	})
}

// TestLinksNameTheirHandle: an invitation or reset link names, after its
// token and still after "#", the handle it signs in as, so the page can say
// it and a password manager can save it with the new password; the token
// alone is the credential (guard link_names_handle; finding ux-12).
func TestLinksNameTheirHandle(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		var created api.PersonCreateOut
		w.Lead().Call("person.create", nil, body{"handle": "dev-1"}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		var reset api.PersonResetLinkOut
		w.Lead().Call("person.reset_link", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &reset)
		for _, link := range []string{created.InvitationLink, reset.ResetLink} {
			if !strings.HasSuffix(link, "&handle=dev-1") || !strings.Contains(link, "#bt_") {
				t.Errorf("link %q does not name its handle after the token", link)
			}
		}
		w.Anonymous().WithToken(apitest.LinkToken(reset.ResetLink)).Call("password.link_accept", nil, body{"password": newPassword()}).
			WantStatus(t, http.StatusOK)
	})
}

// TestResetCanEndTokens: accepting a reset link ends the account's web
// sessions (guard reset_ends_sessions); with end_tokens it also revokes the
// account's personal tokens and ends the CLI sessions they started, so a
// reset after a suspected compromise leaves no stolen token working; without
// it, tokens are kept (guard reset_end_tokens; finding
// security-reset-keeps-sessions).
func TestResetCanEndTokens(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, tokID := personalToken(t, dev, []string{apitest.PA})
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", map[string]string{apitest.PA: "implementer"})
		reset := func(endTokens bool) {
			t.Helper()
			var out api.PersonResetLinkOut
			w.Lead().Call("person.reset_link", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
			w.Anonymous().WithToken(apitest.LinkToken(out.ResetLink)).Call("password.link_accept", nil,
				body{"password": newPassword(), "end_tokens": endTokens}).WantStatus(t, http.StatusOK)
		}
		reset(false)
		if revoked(t, w, tokID) || sessionEnd(t, w, cli.SessionID) != "" {
			t.Fatal("a reset without end_tokens revoked the personal token or ended its CLI session")
		}
		reset(true)
		if !revoked(t, w, tokID) || sessionEnd(t, w, cli.SessionID) != "token_revoked" {
			t.Errorf("a reset with end_tokens: token revoked %v, CLI session ended %q; want revoked, token_revoked", revoked(t, w, tokID),
				sessionEnd(t, w, cli.SessionID))
		}
		cli.Call("ticket.list", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, http.StatusUnauthorized, "session_ended")
		w.Check(t)
	})
}
