package identity_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// startBody is a session.start body for a connection client.
func startBody(m *apitest.Client, roles map[string]string) body {
	return body{"acting_roles": roles, "install_id": m.InstallID, "host_label": m.HostLabel, "client_version": "1.0.0"}
}

var implementerInPA = map[string]string{apitest.PA: "implementer"}

// TestSessionStartInstallIDMismatch: with a connection token, session.start's
// install id and host label must match the connection record (guard
// install_binding).
func TestSessionStartInstallIDMismatch(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		m := w.Agent("impl-1", "box-a", "implementer").Connection()
		b := startBody(m, implementerInPA)
		b["install_id"] = newInstall()
		p := m.Call("session.start", nil, b).WantProblem(t, 403, "connection_mismatch")
		if !strings.Contains(p.Detail, "box-a") || p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("install id mismatch: %s, who_can %+v", p.Detail, p.WhoCan)
		}
		b = startBody(m, implementerInPA)
		b["host_label"] = "box-z"
		m.Call("session.start", nil, b).WantProblem(t, 403, "connection_mismatch")
		var out api.SessionStartOut
		m.Call("session.start", nil, startBody(m, implementerInPA)).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Session.Kind != "agent_run" || out.Session.HostLabel != "box-a" || out.Session.HostLabelReported ||
			out.Session.Responsible != "lead" || out.Session.ActingRoles[apitest.PA] != "implementer" ||
			out.Session.ExpiresAt != w.Clock.NowMs()+24*3600*1000 || !strings.HasPrefix(out.SessionToken, "bt_s_") {
			t.Errorf("session.start: %+v", out)
		}
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'connection_mismatch' AND credential_id = ?", m.CredentialID); n == 0 {
			t.Error("the mismatch was not recorded")
		}
		w.Check(t)
	})
}

// TestSessionStartRoleNotHeld: each acting role must be one the actor
// holds in that workspace: 403 role_not_held with who_can naming the admins;
// a workspace outside the connection is the 404 of an unknown one (guard
// acting_role).
func TestSessionStartRoleNotHeld(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		m := w.Agent("impl-1", "box-a", "implementer").Connection()
		p := m.Call("session.start", nil, startBody(m, map[string]string{apitest.PA: "reviewer"})).WantProblem(t, 403, "role_not_held")
		if !slices.Equal(p.WhoCan.Actors, []string{"lead"}) || !strings.Contains(p.Detail, "implementer") {
			t.Errorf("role_not_held: %s, who_can %+v", p.Detail, p.WhoCan)
		}
		// The words name the roles it holds and where an admin gives one (BAT-180).
		if want := "impl-1 does not hold the role reviewer in PA; impl-1 holds the role implementer there."; p.Detail != want {
			t.Errorf("role_not_held detail %q, want %q", p.Detail, want)
		}
		if want := "Start the session in a role impl-1 holds, or have an admin of PA give impl-1 the role reviewer on Team (its row's Edit, Roles); ask lead."; p.Fix != want {
			t.Errorf("role_not_held fix %q, want %q", p.Fix, want)
		}
		m.Call("session.start", nil, startBody(m, map[string]string{apitest.PB: "implementer"})).WantProblem(t, 404, "not_found")
		m.Call("session.start", nil, startBody(m, map[string]string{"ZZ": "implementer"})).WantProblem(t, 404, "not_found")
		m.Call("session.start", nil, startBody(m, implementerInPA)).WantStatus(t, http.StatusCreated)
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'role_not_held'"); n != 1 {
			t.Errorf("%d role_not_held rows, want 1", n)
		}
	})
}

// TestSessionStartClientTooOld: a client below the server's minimum
// version gets 426 client_too_old (guard client_version).
func TestSessionStartClientTooOld(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		m := w.Agent("impl-1", "box-a", "implementer").Connection()
		exec(t, w, "UPDATE instance SET min_client_version = '1.2.0' WHERE id = 1")
		for _, v := range []string{"1.1.9", "0.9", "1.2.0-rc1", "1.1"} {
			b := startBody(m, implementerInPA)
			b["client_version"] = v
			p := m.Call("session.start", nil, b).WantProblem(t, 426, "client_too_old")
			if p.Extra["min_client_version"] != "1.2.0" {
				t.Errorf("%s: %+v", v, p.Extra)
			}
		}
		for _, v := range []string{"1.2.0", "1.10.0", "2.0.0+build.7"} {
			b := startBody(m, implementerInPA)
			b["client_version"] = v
			m.Call("session.start", nil, b).WantStatus(t, http.StatusCreated)
		}
	})
}

// TestSessionTokenAddressBinding: a session token is bound to the address
// it started from, compared under the connection's binding: subnet (the same
// /24), exact, or off; another address gets 403 connection_mismatch whose fix
// is to start a new session (guard address_binding).
func TestSessionTokenAddressBinding(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		read := func(c *apitest.Client) *apitest.Response {
			return c.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil)
		}
		neighbour := func(addr string) string { return strings.TrimSuffix(addr, ".10") + ".11" }

		subnet := w.Agent("impl-1", "box-a", "implementer")
		read(subnet).WantStatus(t, http.StatusOK)
		read(subnet.From(neighbour(subnet.Addr))).WantStatus(t, http.StatusOK)
		p := read(subnet.From("10.99.0.10")).WantProblem(t, 403, "connection_mismatch")
		if !strings.Contains(p.Fix, "session start") {
			t.Errorf("fix %q", p.Fix)
		}

		exact := w.Agent("impl-2", "box-b", "implementer", apitest.WithBinding("exact"))
		read(exact).WantStatus(t, http.StatusOK)
		read(exact.From(neighbour(exact.Addr))).WantProblem(t, 403, "connection_mismatch")

		off := w.Agent("impl-3", "box-c", "implementer", apitest.WithBinding("off"))
		read(off).WantStatus(t, http.StatusOK)
		read(off.From("10.99.0.10")).WantStatus(t, http.StatusOK)

		// A human CLI session is bound under subnet.
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"reviewer"}, apitest.PA)
		tok, _ := personalToken(t, dev, []string{apitest.PA})
		cli := cliSession(t, w, "dev-1", tok, "192.0.2.10", "box-d", map[string]string{apitest.PA: "reviewer"})
		read(cli).WantStatus(t, http.StatusOK)
		read(cli.From("192.0.2.99")).WantStatus(t, http.StatusOK)
		read(cli.From("198.51.100.10")).WantProblem(t, 403, "connection_mismatch")
	})
}

// TestSessionEndFromAnyAddress: an agent whose address changed ends its own
// session from the new address, since session.end only lowers what the
// token can do; everything else from there is still refused, and the
// refusal's fix says so. It cannot end another session (finding
// cli-address-change-strands; appendix A3). Guard end_any_address.
func TestSessionEndFromAnyAddress(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("exact"))
		other := startSession(t, w, a, implementerInPA)
		moved := a.From("10.99.0.10")
		p := moved.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 403, "connection_mismatch")
		if !strings.Contains(p.Fix, "session.end") || !strings.Contains(p.Fix, "baton session start --replace") {
			t.Errorf("the address refusal's fix %q does not say that session.end is sent from any address", p.Fix)
		}
		moved.Call("session.end", apitest.P{"id": other.SessionID}, body{}).WantProblem(t, 404, "not_found")
		var out api.SessionEndOut
		moved.Call("session.end", apitest.P{"id": a.SessionID}, body{"reason": "address changed"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Session.EndReason != "ended" || sessionEnd(t, w, a.SessionID) != "ended" {
			t.Errorf("session.end from the new address: %+v, recorded %q", out, sessionEnd(t, w, a.SessionID))
		}
		if sessionEnd(t, w, other.SessionID) != "" {
			t.Error("the connection's other session ended too")
		}
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 401, "session_ended")
	})
}

// TestSessionEndsAt24Hours: a session token's session ends 24 hours after
// it started, however often it is seen; the sweep records it (guard
// session_expiry).
func TestSessionEndsAt24Hours(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		read := func() *apitest.Response { return a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil) }
		for i := 0; i < 47; i++ {
			w.Clock.Advance(30 * time.Minute)
			read().WantStatus(t, http.StatusOK)
		}
		w.Clock.Advance(30*time.Minute - time.Second)
		read().WantStatus(t, http.StatusOK)
		w.Clock.Advance(time.Second)
		p := read().WantProblem(t, 401, "session_ended")
		if p.Extra["end_reason"] != "expired" {
			t.Errorf("end_reason %v, want expired", p.Extra["end_reason"])
		}
		w.RunJob(t, "identity.session_sweep")
		if got := sessionEnd(t, w, a.SessionID); got != "expired" {
			t.Errorf("after the sweep: %q", got)
		}
		if !revoked(t, w, a.CredentialID) {
			t.Error("the expired session's token is live")
		}
		// The connection token starts a new one.
		startSession(t, w, a, implementerInPA).Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestUnseenSessionEndsAfter30Minutes: the sweep ends a session token's
// session unseen for 30 minutes, records session.ended and revokes its
// token; one seen within them lives on (guard unseen_sweep).
func TestUnseenSessionEndsAfter30Minutes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-1", "box-b", "implementer")
		w.Clock.Idle(29 * time.Minute)
		b.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		w.RunJob(t, "auth.touch_flush")
		w.Clock.Idle(time.Minute)
		w.RunJob(t, "identity.session_sweep")
		if got := sessionEnd(t, w, a.SessionID); got != "unseen" {
			t.Errorf("box-a's session, unseen 30 minutes, ended %q; want unseen", got)
		}
		if !revoked(t, w, a.CredentialID) {
			t.Error("the unseen session's token is live")
		}
		if got := sessionEnd(t, w, b.SessionID); got != "" {
			t.Errorf("box-b's session, seen a minute ago, ended %q", got)
		}
		p := a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 401, "session_ended")
		if p.Extra["end_reason"] != "unseen" {
			t.Errorf("end_reason %v", p.Extra["end_reason"])
		}
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'session.ended' AND object_id = ?", a.SessionID); n != 1 {
			t.Errorf("%d session.ended events for box-a's session, want 1", n)
		}
		if actor := one[string](t, w, "SELECT actor FROM event WHERE type = 'session.ended' AND object_id = ?", a.SessionID); !strings.Contains(actor, `"kind":"system"`) {
			t.Errorf("the sweep's event actor %s is not the system", actor)
		}
		w.Check(t)
	})
}

// TestConcurrentSessionsOnOneConnection: one connection holds two live sessions
// at once, each writing as itself, and a third after one ends (plan section
// 3: one live connection token and code per connection, any number of session
// tokens).
func TestConcurrentSessionsOnOneConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		a2 := startSession(t, w, a, implementerInPA)
		k1 := createTicket(t, a, apitest.PA, "PA:two:1")
		k2 := createTicket(t, a2, apitest.PA, "PA:two:2")
		for key, s := range map[string]*apitest.Client{k1: a, k2: a2} {
			actor := one[string](t, w, `SELECT e.actor_session_id FROM event e JOIN ticket tk ON tk.id = e.object_id
				WHERE e.type = 'ticket.created' AND tk.number = ?`, strings.TrimPrefix(key, "PA-"))
			if actor != s.SessionID {
				t.Errorf("%s was created by session %s, want %s", key, actor, s.SessionID)
			}
		}
		var ended api.SessionEndOut
		a.Call("session.end", apitest.P{"id": a.SessionID}, body{}).WantStatus(t, http.StatusOK).JSON(t, &ended)
		if ended.Session.EndReason != "ended" {
			t.Errorf("session.end: %+v", ended)
		}
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 401, "session_ended")
		// A session ends only itself.
		a2.Call("session.end", apitest.P{"id": a.SessionID}, body{}).WantProblem(t, 404, "not_found")
		a3 := startSession(t, w, a, implementerInPA)
		createTicket(t, a3, apitest.PA, "PA:two:3")
		createTicket(t, a2, apitest.PA, "PA:two:4")
		if n := count(t, w, "session WHERE connection_id = ? AND ended_at IS NULL", a.ConnectionID); n != 2 {
			t.Errorf("%d live sessions on the connection, want 2", n)
		}
		var list api.SessionListOut
		a2.Call("session.list", apitest.P{"live": "true"}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 2 {
			t.Errorf("session.list live: %d sessions, want 2", list.Total)
		}
		w.Lead().Call("session.list", apitest.P{"connection": a.ConnectionID}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 3 {
			t.Errorf("session.list connection: %d sessions, want 3", list.Total)
		}
		w.Check(t)
	})
}

// TestListenLapseToldOnce: a live agent session that listened, holding
// event.read with wait as baton wait does, and then stopped for 20
// minutes is told to its responsible person once, as notification.list's
// agent_not_listening, however often the sweep runs during the lapse;
// listening again ends the lapse, and the next is told again. A session
// that never listened has no lapse. session.get and session.list read
// listened_at. Guards listen_lapse and listen_lapse_once.
func TestListenLapseToldOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		w.Agent("impl-2", "box-b", "implementer")
		listen := func() {
			a.Call("event.read", apitest.P{"ws": apitest.PA, "after": "0", "wait": "30"}, nil).WantStatus(t, http.StatusOK)
		}
		lapses := func() []api.Notification {
			var out api.NotificationListOut
			w.Lead().Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var got []api.Notification
			for _, n := range out.Notifications {
				if n.Kind == "agent_not_listening" {
					got = append(got, n)
				}
			}
			return got
		}
		told := func() int64 {
			return one[int64](t, w, "SELECT lapse_told_at FROM session_seen WHERE session_id = ?", a.SessionID)
		}
		listen()
		heard := w.Clock.NowMs()
		var v api.SessionGetOut
		a.Call("session.get", apitest.P{"id": a.SessionID}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
		if v.Session.ListenedAt != heard {
			t.Fatalf("session.get listened_at = %d, want %d", v.Session.ListenedAt, heard)
		}
		w.Clock.Idle(19 * time.Minute)
		w.RunJob(t, "identity.session_sweep")
		if got := lapses(); len(got) != 0 {
			t.Fatalf("told of a lapse after 19 minutes: %+v", got)
		}
		w.Clock.Idle(time.Minute)
		w.RunJob(t, "identity.session_sweep")
		got := lapses()
		if len(got) != 1 || got[0].Actor != "impl-1" || !got[0].New || !strings.Contains(got[0].Text, "impl-1's session on box-a has not listened") {
			t.Fatalf("after 20 minutes not listening, the lead's lapse rows are %+v; want one, new, for impl-1 on box-a", got)
		}
		first := told()
		w.Clock.Idle(5 * time.Minute)
		w.RunJob(t, "auth.touch_flush")
		w.RunJob(t, "identity.session_sweep")
		if again := told(); again != first || len(lapses()) != 1 {
			t.Fatalf("one lapse told again: lapse_told_at %d then %d, %d rows", first, again, len(lapses()))
		}
		// Listening again ends the lapse; the next 20 minutes are told anew.
		listen()
		w.RunJob(t, "auth.touch_flush")
		if got := lapses(); len(got) != 0 {
			t.Fatalf("the lapse is still told after the session listened again: %+v", got)
		}
		w.Clock.Idle(20 * time.Minute)
		w.RunJob(t, "identity.session_sweep")
		if got := lapses(); len(got) != 1 || told() <= first {
			t.Fatalf("a second lapse: %d rows, lapse_told_at %d after %d", len(got), told(), first)
		}
		w.Check(t)
	})
}
