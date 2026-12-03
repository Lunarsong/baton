package identity_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestPersonalTokenSession: a personal token only starts human CLI
// sessions, as baton session start --token-file does: the session writes a
// ticket as the human, recorded with the host label marked reported, and
// gets 403 human_only on every floor operation, as an agent session does;
// the personal token itself is refused on a write with 403 access_required.
func TestPersonalTokenSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, _ := personalToken(t, dev, []string{apitest.PA})
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", map[string]string{apitest.PA: "implementer"})
		agent := w.Agent("impl-1", "box-a", "implementer")

		key := createTicket(t, cli, apitest.PA, "PA:cli:1")
		var actor map[string]any
		raw := one[string](t, w, `SELECT e.actor FROM event e JOIN ticket tk ON tk.id = e.object_id
			WHERE e.type = 'ticket.created' AND tk.number = ?`, strings.TrimPrefix(key, "PA-"))
		if err := json.Unmarshal([]byte(raw), &actor); err != nil {
			t.Fatal(err)
		}
		if actor["handle"] != "dev-1" || actor["kind"] != "human" || actor["credential"] != "session_token" ||
			actor["host_label"] != "box-d" || actor["host_label_reported"] != true || actor["session"] != cli.SessionID {
			t.Errorf("the CLI session's ticket was created by %s", raw)
		}
		w.Token(tok).Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Checkout flow", "idempotency_key": "PA:cli:2"}).
			WantProblem(t, 403, "access_required")

		floor := 0
		for _, spec := range w.Registry().Specs() {
			if !spec.IsFloor() && spec.Creds&^registry.None != registry.Web {
				continue
			}
			floor++
			params, b := apitest.Example(spec)
			for _, c := range []*apitest.Client{cli, agent} {
				p := c.Call(spec.Name, params, b).WantProblem(t, 403, "human_only")
				if p.WhoCan.Credential != "web_session" || p.WhoCan.Kind != "human" {
					t.Errorf("%s by %s: who_can %+v", spec.Name, c.Handle, p.WhoCan)
				}
			}
		}
		if floor < 20 {
			t.Errorf("only %d floor operations were tried", floor)
		}
	})
}

// TestRevokedPersonalTokenRefused: token.revoke ends the CLI sessions the
// token started and refuses the token from then on (401 token_revoked);
// only its owner or an operator may revoke it (guard token_revoke).
func TestRevokedPersonalTokenRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, id := personalToken(t, dev, []string{apitest.PA})
		roles := map[string]string{apitest.PA: "implementer"}
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", roles)
		other := w.Human("dev-2", apitest.Member, apitest.PA)
		other.Call("token.revoke", apitest.P{"id": id}, body{}).WantProblem(t, 404, "not_found")

		var out api.TokenRevokeOut
		dev.Call("token.revoke", apitest.P{"id": id}, body{"reason": "Laptop lost"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.Token.Revoked || out.SessionsEnded != 1 {
			t.Errorf("token.revoke: %+v", out)
		}
		w.Token(tok).From("192.0.2.10").Call("session.start", nil, body{"acting_roles": roles, "install_id": newInstall(),
			"host_label": "box-d", "client_version": "1.0.0"}).WantProblem(t, 401, "token_revoked")
		p := cli.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 401, "session_ended")
		if p.Extra["end_reason"] != "token_revoked" {
			t.Errorf("end_reason %v", p.Extra["end_reason"])
		}
		var list api.TokenListOut
		dev.Call("token.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Tokens) != 1 || list.Tokens[0].RevokedAt == 0 {
			t.Errorf("token.list: %+v", list.Tokens)
		}
		// An operator may revoke anyone's; a repeat returns the revoked state.
		tok2, id2 := personalToken(t, dev, []string{apitest.PA}, "read")
		w.Lead().Call("token.revoke", apitest.P{"id": id2}, body{}).WantStatus(t, http.StatusOK)
		w.Lead().Call("token.revoke", apitest.P{"id": id2}, body{}).WantStatus(t, http.StatusOK)
		w.Token(tok2).Call("session.start", nil, body{"acting_roles": roles, "install_id": newInstall(), "host_label": "box-d",
			"client_version": "1.0.0"}).WantProblem(t, 401, "token_revoked")
		w.Check(t)
	})
}

// TestTokenCreateLimits: a personal token names only workspaces its human
// belongs to, its scopes, and an expiry of at most a year; a read-only
// token's session reads but does not write; a token expires.
func TestTokenCreateLimits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		create := func(b body) *apitest.Response { return dev.Call("token.create", nil, b) }
		create(body{"label": "x", "workspaces": []string{apitest.PB}, "scopes": []string{"read"}, "expires_in_days": 30}).
			WantProblem(t, 422, "invalid_reference")
		create(body{"label": "x", "workspaces": []string{"ZZ"}, "scopes": []string{"read"}, "expires_in_days": 30}).
			WantProblem(t, 422, "invalid_reference")
		create(body{"label": "x", "workspaces": []string{apitest.PA}, "scopes": []string{"read"}, "expires_in_days": 366}).
			WantProblem(t, 400, "validation_failed")
		tok, _ := personalToken(t, dev, []string{apitest.PA}, "read")
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", map[string]string{apitest.PA: "implementer"})
		cli.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		cli.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Checkout flow", "idempotency_key": "PA:ro:1"}).
			WantProblem(t, 403, "scope_missing")
		// A token naming PA does not reach PB, even for a member of both.
		lead := w.Lead()
		ltok, _ := personalToken(t, lead, []string{apitest.PA})
		w.Token(ltok).Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PB: "owner"}, "install_id": newInstall(),
			"host_label": "box-e", "client_version": "1.0.0"}).WantProblem(t, 404, "not_found")
		// It expires after its days.
		short, _ := func() (string, string) {
			var out api.TokenCreateOut
			create(body{"label": "short", "workspaces": []string{apitest.PA}, "scopes": []string{"read"}, "expires_in_days": 1}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.PersonalToken, out.Token.ID
		}()
		w.Clock.Advance(24 * time.Hour)
		w.Token(short).Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"}, "install_id": newInstall(),
			"host_label": "box-d", "client_version": "1.0.0"}).WantProblem(t, 401, "token_revoked")
	})
}

// TestTokenLastUseRecorded: token.list shows when, from where and with
// which install id a personal token was last used, its CLI sessions' uses
// included, before the touch tables are flushed and after; connection.list
// shows a connection's last use to admins (guard last_use).
func TestTokenLastUseRecorded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, id := personalToken(t, dev, []string{apitest.PA})
		lastUse := func() *api.LastUse {
			var list api.TokenListOut
			dev.Call("token.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			if len(list.Tokens) != 1 || list.Tokens[0].ID != id {
				t.Fatalf("token.list: %+v", list.Tokens)
			}
			return list.Tokens[0].LastUse
		}
		if u := lastUse(); u != nil {
			t.Fatalf("an unused token shows a last use: %+v", u)
		}
		install := newInstall()
		started := w.Clock.NowMs()
		var out api.SessionStartOut
		w.Token(tok).From("192.0.2.10").Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": install, "host_label": "box-d", "client_version": "1.0.0"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		u := lastUse()
		if u == nil || u.At != started || u.Address != "192.0.2.10" || u.InstallID != install {
			t.Fatalf("before the flush: %+v; want at %d from 192.0.2.10 with install %s", u, started, install)
		}
		if n := count(t, w, "credential_use WHERE credential_id = ?", id); n != 0 {
			t.Fatalf("the use reached credential_use before the flush")
		}
		w.RunJob(t, "auth.touch_flush")
		if got := one[string](t, w, "SELECT address FROM credential_use WHERE credential_id = ?", id); got != "192.0.2.10" {
			t.Errorf("credential_use address %q", got)
		}
		// The CLI session's use counts as the token's.
		w.Clock.Advance(time.Minute)
		w.Token(out.SessionToken).From("192.0.2.11").Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		u = lastUse()
		if u == nil || u.At != w.Clock.NowMs() || u.Address != "192.0.2.11" || u.InstallID != install {
			t.Errorf("after the session's use: %+v", u)
		}
		w.RunJob(t, "auth.touch_flush")
		if got := one[int64](t, w, "SELECT last_used_at FROM credential_use WHERE credential_id = ?", id); got != w.Clock.NowMs() {
			t.Errorf("credential_use last_used_at %d, want %d", got, w.Clock.NowMs())
		}
		// connection.list shows when the connection token was last used to an
		// admin, and connection.get from where too.
		a := w.Agent("impl-1", "box-a", "implementer")
		a.Connection().Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		var ml api.ConnectionListOut
		w.Lead().Call("connection.list", apitest.P{"workspace": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		i := slices.IndexFunc(ml.Connections, func(m api.ConnectionRow) bool { return m.ID == a.ConnectionID })
		if i < 0 || ml.Connections[i].LastUsedAt != w.Clock.NowMs() || ml.Connections[i].EnrolledAt == 0 || ml.Connections[i].LiveSessions != 1 ||
			ml.Connections[i].LatestSession == nil || ml.Connections[i].LatestSession.ID != a.SessionID {
			t.Errorf("connection.list: %+v", ml.Connections)
		}
		var mg api.ConnectionGetOut
		w.Lead().Call("connection.get", apitest.P{"id": a.ConnectionID}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
		if m := mg.Connection; m.LastUse == nil || m.LastUse.Address != a.Addr || m.LiveSessions != 1 || m.LatestSession == nil || m.LatestSession.ID != a.SessionID {
			t.Errorf("connection.get: %+v", mg.Connection)
		}
	})
}

// TestTouchesFlushedAtShutdown: a credential's last use and a session's
// last sighting still in memory when the server stops are written before
// the store closes (appendix E2: only a crash loses the last interval).
func TestTouchesFlushedAtShutdown(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		w.RunJob(t, "auth.touch_flush")
		w.Clock.Idle(10 * time.Minute)
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		seen := w.Clock.NowMs()
		dsn := w.Store().DSN()
		if err := w.App.Close(); err != nil {
			t.Fatal(err)
		}
		st, err := store.Open(context.Background(), store.Options{Engine: engine, DSN: dsn, ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var last, used int64
		if err := st.R.QueryRowContext(context.Background(), "SELECT last_seen_at FROM session_seen WHERE session_id = ?", a.SessionID).Scan(&last); err != nil || last != seen {
			t.Errorf("session_seen after shutdown: %d %v, want %d", last, err, seen)
		}
		if err := st.R.QueryRowContext(context.Background(), "SELECT last_used_at FROM credential_use WHERE credential_id = ?", a.Connection().CredentialID).Scan(&used); err != nil || used != seen {
			t.Errorf("the connection token's use after shutdown: %d %v, want %d (a session's use counts as its token's)", used, err, seen)
		}
	})
}
