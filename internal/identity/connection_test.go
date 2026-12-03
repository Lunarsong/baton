package identity_test

import (
	"net/http"
	"slices"
	"strconv"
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

// addConnection adds a connection for an agent as c and returns the reply.
func addConnection(t testing.TB, c *apitest.Client, agent, host string, workspaces []string, responsible string, extra body) api.ConnectionAddOut {
	t.Helper()
	b := body{"host_label": host, "workspaces": workspaces, "scopes": []string{"read", "write"}, "responsible": responsible}
	for k, v := range extra {
		b[k] = v
	}
	var out api.ConnectionAddOut
	c.Call("connection.add", apitest.P{"handle": agent}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
	if !strings.HasPrefix(out.EnrolmentCode, "bt_e_cr_") || !strings.Contains(out.EnrollCommand, "--code "+out.EnrolmentCode) ||
		!strings.Contains(out.EnrollCommand, "--host-label "+host) || out.CodeExpiresAt == 0 {
		t.Fatalf("connection.add: %+v", out)
	}
	return out
}

// enroll posts an enrolment code from addr.
func enroll(w *apitest.World, code, addr, install, host string) *apitest.Response {
	return w.Token(code).From(addr).Call("connection.enroll", nil, body{"install_id": install, "host_label": host, "client_version": "1.0.0"})
}

// TestEnrolmentCodeSingleUse: a code enrols its connection once; a second use
// gets 401 and changes nothing; the connection token it issues is shown once
// and starts sessions (guard code_single_use).
func TestEnrolmentCodeSingleUse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		added := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		install := newInstall()
		var out api.ConnectionEnrollOut
		enroll(w, added.EnrolmentCode, "10.20.0.1", install, "box-b").WantStatus(t, http.StatusCreated).JSON(t, &out)
		if !strings.HasPrefix(out.ConnectionToken, "bt_c_") || out.Connection.ID != added.Connection.ID || out.Connection.HostLabel != "box-b" ||
			out.Connection.Agent != "impl-1" || out.Connection.Responsible != "lead" || !slices.Equal(out.Connection.Workspaces, []string{apitest.PA}) {
			t.Fatalf("connection.enroll: %+v", out)
		}
		before := head(t, w, 0)
		for _, inst := range []string{newInstall(), install} {
			r := enroll(w, added.EnrolmentCode, "10.20.0.1", inst, "box-b")
			// A reuse is refused by the code check, never left to the
			// database's unique index on live connection tokens, which would
			// answer 500 (that index is defence in depth).
			if r.Status >= 500 {
				w.AllowInternal()
				t.Fatalf("a reused code reached the database and got %d: %s", r.Status, r.Body)
			}
			r.WantProblem(t, 401, "unauthenticated")
		}
		if got := head(t, w, 0); got != before {
			t.Errorf("a reused code recorded events: head %d, want %d", got, before)
		}
		if got := one[string](t, w, "SELECT install_id FROM connection WHERE id = ?", added.Connection.ID); got != install {
			t.Errorf("install id %q, want %q", got, install)
		}
		if n := count(t, w, "credential WHERE connection_id = ? AND kind = 'connection_token'", added.Connection.ID); n != 1 {
			t.Errorf("%d connection tokens, want 1", n)
		}
		w.Token(out.ConnectionToken).From("10.20.0.1").Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": install, "host_label": "box-b", "client_version": "1.0.0"}).WantStatus(t, http.StatusCreated)
		// The code was the credential for enrolment only.
		w.Token(added.EnrolmentCode).Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 401, "unauthenticated")
		w.Check(t)
	})
}

// TestEnrolmentCodeExpires: a code is valid for 15 minutes (guard
// code_expiry); connection.reissue_code voids the old code and issues a new
// one before enrolment.
func TestEnrolmentCodeExpires(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		early := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		late := addConnection(t, w.Lead(), "impl-1", "box-c", []string{apitest.PA}, "lead", nil)
		if late.CodeExpiresAt != w.Clock.NowMs()+15*60*1000 {
			t.Errorf("code expires at %d, want 15 minutes on", late.CodeExpiresAt)
		}
		w.Clock.Advance(15*time.Minute - time.Second)
		enroll(w, early.EnrolmentCode, "10.20.0.1", newInstall(), "box-b").WantStatus(t, http.StatusCreated)
		w.Clock.Advance(time.Second)
		enroll(w, late.EnrolmentCode, "10.21.0.1", newInstall(), "box-c").WantProblem(t, 401, "unauthenticated")

		var re api.ConnectionReissueCodeOut
		w.Lead().Call("connection.reissue_code", apitest.P{"id": late.Connection.ID}, nil).WantStatus(t, http.StatusCreated).JSON(t, &re)
		if re.EnrolmentCode == late.EnrolmentCode || re.CodeExpiresAt != w.Clock.NowMs()+15*60*1000 {
			t.Fatalf("connection.reissue_code: %+v", re)
		}
		enroll(w, re.EnrolmentCode, "10.21.0.1", newInstall(), "box-c").WantStatus(t, http.StatusCreated)
		// After enrolment no code is issued.
		w.Lead().Call("connection.reissue_code", apitest.P{"id": late.Connection.ID}, nil).WantProblem(t, 400, "validation_failed")
		w.Check(t)
	})
}

// TestReissueVoidsTheOldCode: a reissued code voids the one before it.
func TestReissueVoidsTheOldCode(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		added := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		var re api.ConnectionReissueCodeOut
		w.Lead().Call("connection.reissue_code", apitest.P{"id": added.Connection.ID}, nil).WantStatus(t, http.StatusCreated).JSON(t, &re)
		enroll(w, added.EnrolmentCode, "10.20.0.1", newInstall(), "box-b").WantProblem(t, 401, "unauthenticated")
		enroll(w, re.EnrolmentCode, "10.20.0.1", newInstall(), "box-b").WantStatus(t, http.StatusCreated)
	})
}

// TestEnrolmentCodeVoidAfterFiveFailures: the code names its credential, so
// a wrong secret counts against it; after 5 the right code is refused too
// (guard code_attempts). Unknown or malformed codes are throttled per
// address.
func TestEnrolmentCodeVoidAfterFiveFailures(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		added := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		code := added.EnrolmentCode
		i := strings.LastIndexByte(code, '_')
		wrong := code[:i+1] + strings.Repeat("0", len(code)-i-1)
		if wrong == code {
			wrong = code[:i+1] + strings.Repeat("1", len(code)-i-1)
		}
		for n := 1; n <= 5; n++ {
			// Each from its own address, so the address throttle stays out.
			enroll(w, wrong, "10.30."+strconv.Itoa(n)+".1", newInstall(), "box-b").WantProblem(t, 401, "unauthenticated")
		}
		if got := one[int64](t, w, "SELECT failed_attempts FROM credential WHERE connection_id = ? AND kind = 'enrolment_code'", added.Connection.ID); got != 5 {
			t.Errorf("failed_attempts %d, want 5", got)
		}
		p := enroll(w, code, "10.30.9.1", newInstall(), "box-b").WantProblem(t, 401, "unauthenticated")
		if !strings.Contains(p.Detail, "void") {
			t.Errorf("the voided code's refusal: %s", p.Detail)
		}
		// Unknown and malformed codes from one address are throttled there.
		from := "10.31.0.1"
		for n := 0; n < 6; n++ {
			enroll(w, "bt_e_cr_01M4JVAXRYCJ1RH6NRFDETK71N_"+strings.Repeat("A", 26), from, newInstall(), "box-b").
				WantProblem(t, 401, "unauthenticated")
		}
		enroll(w, "bt_e_nonsense", from, newInstall(), "box-b").WantProblem(t, 429, "rate_limited")
	})
}

// TestEnrolHostLabelMustMatch: a code pasted on a connection whose host label
// differs from the admin's gets 403 connection_mismatch naming the expected
// label, and stays usable on the right connection (guard host_label_match).
// One configuration directory enrols one live connection of an agent.
func TestEnrolHostLabelMustMatch(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		added := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		p := enroll(w, added.EnrolmentCode, "10.20.0.1", newInstall(), "box-c").WantProblem(t, 403, "connection_mismatch")
		if !strings.Contains(p.Detail, "box-b") || !strings.Contains(p.Fix, "--host-label box-b") {
			t.Errorf("mismatch: %s / %s", p.Detail, p.Fix)
		}
		if p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("who_can %+v does not name the responsible human", p.WhoCan)
		}
		// box-a's configuration directory cannot enrol box-b too.
		enroll(w, added.EnrolmentCode, "10.20.0.1", a.InstallID, "box-b").WantProblem(t, 403, "connection_mismatch")
		enroll(w, added.EnrolmentCode, "10.20.0.1", newInstall(), "box-b").WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestOnlyResponsibleHumanConfirms: connection.confirm is for the named
// responsible human alone: lead, an operator and admin, gets 403 naming
// them; they confirm with expected_version (guard confirm_responsible).
func TestOnlyResponsibleHumanConfirms(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		added := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "dev-1", nil)
		p := w.Lead().Call("connection.confirm", apitest.P{"id": added.Connection.ID}, body{"expected_version": 1}).WantProblem(t, 403, "access_required")
		if !slices.Equal(p.WhoCan.Actors, []string{"dev-1"}) {
			t.Errorf("who_can %+v, want dev-1", p.WhoCan)
		}
		var mine api.ConnectionListOut
		dev.Call("connection.list", apitest.P{"responsible": "me"}, nil).WantStatus(t, http.StatusOK).JSON(t, &mine)
		if len(mine.Connections) != 1 || mine.Connections[0].ID != added.Connection.ID || mine.Connections[0].ResponsibleConfirmedAt != 0 {
			t.Fatalf("dev-1's connections: %+v", mine.Connections)
		}
		dev.Call("connection.confirm", apitest.P{"id": added.Connection.ID}, body{}).WantProblem(t, 428, "version_required")
		dev.Call("connection.confirm", apitest.P{"id": added.Connection.ID}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		dev.Call("connection.list", apitest.P{"responsible": "me"}, nil).WantStatus(t, http.StatusOK).JSON(t, &mine)
		if mine.Connections[0].ResponsibleConfirmedAt != w.Clock.NowMs() || mine.Connections[0].LastUsedAt != 0 {
			t.Errorf("after confirming: %+v (last use shows only to admins and operators)", mine.Connections[0])
		}
		// Another human, who is not responsible, sees nothing to confirm.
		other := w.Human("dev-2", apitest.Member, apitest.PA)
		other.Call("connection.confirm", apitest.P{"id": added.Connection.ID}, body{"expected_version": 2}).WantProblem(t, 404, "not_found")
		w.Check(t)
	})
}

// TestConnectionTokenTwoAddresses: a connection token used from a second address
// within a minute of its last use, compared under its binding, gets 403
// connection_mismatch; the same subnet passes, and so does a minute later
// (guard two_address).
func TestConnectionTokenTwoAddresses(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		m := a.Connection()
		read := func(addr string) *apitest.Response {
			return m.From(addr).Call("workspace.get", apitest.P{"ws": apitest.PA}, nil)
		}
		read(m.Addr).WantStatus(t, http.StatusOK)
		same := strings.TrimSuffix(m.Addr, ".10") + ".99"
		read(same).WantStatus(t, http.StatusOK)
		p := read("10.99.0.10").WantProblem(t, 403, "connection_mismatch")
		if p.WhoCan == nil || !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("who_can %+v does not name the responsible human", p.WhoCan)
		}
		w.Clock.Advance(59 * time.Second)
		read("10.99.0.10").WantProblem(t, 403, "connection_mismatch")
		w.Clock.Advance(time.Second)
		read("10.99.0.10").WantStatus(t, http.StatusOK)
		read(m.Addr).WantProblem(t, 403, "connection_mismatch")

		// With binding off, any address passes.
		off := w.Agent("impl-2", "box-z", "implementer", apitest.WithBinding("off")).Connection()
		off.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		off.From("10.98.0.1").Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)

		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'connection_mismatch' AND credential_id = ?", m.CredentialID); n == 0 {
			t.Error("the connection mismatch was not recorded")
		}
	})
}

// longPoll opens event.read with a wait on ws after the stream's head, in
// the background, and returns a channel for its answer and when it came.
func longPoll(t testing.TB, w *apitest.World, c *apitest.Client, ws string) <-chan polled {
	t.Helper()
	after := head(t, w, w.WS(ws))
	ch := make(chan polled, 1)
	go func() {
		r := c.Call("event.read", apitest.P{"ws": ws, "after": strconv.FormatInt(after, 10), "wait": "30"}, nil)
		ch <- polled{r, time.Now()}
	}()
	return ch
}

type polled struct {
	r  *apitest.Response
	at time.Time
}

// settle gives a long-poll started in the background time to reach its
// wait. The checks after it hold either way: a poll that arrives after a
// revocation is refused at stage 1.
func settle() { time.Sleep(200 * time.Millisecond) }

// TestRevokeConnectionEndsSessionsAndPolls: revoking a connection revokes its
// token and ends every session on it in one command, recorded; an open
// long-poll of one of them gets 401 session_ended within 1 s; its token
// gets 401 token_revoked; the agent's other connection works on (guard
// revoke_cascade).
func TestRevokeConnectionEndsSessionsAndPolls(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-1", "box-b", "implementer")
		b2 := startSession(t, w, b, map[string]string{apitest.PA: "implementer"})
		poll := longPoll(t, w, b, apitest.PA)
		settle()

		var out api.ConnectionRevokeOut
		w.Lead().Call("connection.revoke", apitest.P{"id": b.ConnectionID}, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		revokedAt := time.Now()
		if !out.Connection.Revoked || out.SessionsEnded != 2 || out.Connection.WorkspacesRemoved != 1 {
			t.Errorf("connection.revoke: %+v", out)
		}
		select {
		case got := <-poll:
			p := got.r.WantProblem(t, 401, "session_ended")
			if p.Extra["end_reason"] != "connection_revoked" {
				t.Errorf("the long-poll's end_reason %v", p.Extra["end_reason"])
			}
			if d := got.at.Sub(revokedAt); d > time.Second {
				t.Errorf("the long-poll closed %v after the revocation, want within 1 s", d)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the long-poll is still open 5 s after the revocation")
		}
		for _, s := range []*apitest.Client{b, b2} {
			if got := sessionEnd(t, w, s.SessionID); got != "connection_revoked" {
				t.Errorf("session %s ended %q, want connection_revoked", s.SessionID, got)
			}
			p := s.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 401, "session_ended")
			if p.Extra["end_reason"] != "connection_revoked" {
				t.Errorf("end_reason %v", p.Extra["end_reason"])
			}
		}
		if !revoked(t, w, b.Connection().CredentialID) {
			t.Error("the connection token is not revoked")
		}
		b.Connection().Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"}, "install_id": b.InstallID,
			"host_label": "box-b", "client_version": "1.0.0"}).WantProblem(t, 401, "token_revoked")
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		for typ, want := range map[string]int{"connection.revoked": 1, "session.ended": 2} {
			if n := count(t, w, "event WHERE workspace_id = 0 AND type = ?", typ); n != want {
				t.Errorf("%d %s events, want %d", n, typ, want)
			}
		}
		// A repeat returns the revoked state.
		w.Lead().Call("connection.revoke", apitest.P{"id": b.ConnectionID}, body{"reason": "again"}).WantStatus(t, http.StatusOK)
		// The same configuration directory may enrol a new connection.
		again := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		enroll(w, again.EnrolmentCode, b.Addr, b.InstallID, "box-b").WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestRevokeWaitsForInFlightWrite: connection.revoke locks the workspaces its
// sessions act in after the instance, so a write one of them has in flight
// commits before session.ended, never after (guard end_lock_order). On
// SQLite every write is serialised anyway.
func TestRevokeWaitsForInFlightWrite(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Bool
		paused, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		hooks := &core.Hooks{AfterRecheck: func(op string) {
			if op == "ticket.update" && armed.Load() {
				once.Do(func() {
					close(paused)
					select {
					case <-release:
					case <-time.After(10 * time.Second):
					}
				})
			}
		}}
		w := realWorld(t, engine, apitest.WithHooks(hooks))
		b := w.Agent("impl-1", "box-b", "implementer")
		key := createTicket(t, b, apitest.PA, "PA:revoke:1")

		armed.Store(true)
		update := make(chan *apitest.Response, 1)
		go func() {
			update <- b.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": 1, "title": "Checkout flow: wrong total, again"})
		}()
		select {
		case <-paused:
		case <-time.After(5 * time.Second):
			t.Fatal("the update never reached its recheck")
		}
		revoke := make(chan *apitest.Response, 1)
		go func() {
			revoke <- w.Lead().Call("connection.revoke", apitest.P{"id": b.ConnectionID}, body{"reason": "Connection retired"})
		}()
		var early bool
		select {
		case <-revoke:
			early = true
		case <-time.After(500 * time.Millisecond):
		}
		close(release)
		u := <-update
		if early {
			t.Fatalf("connection.revoke committed while the session's update was in flight; the update then answered %d", u.Status)
		}
		r := <-revoke
		r.WantStatus(t, http.StatusOK)
		u.WantStatus(t, http.StatusOK)
		updated := one[int64](t, w, "SELECT MAX(at) FROM event WHERE type = 'ticket.updated'")
		ended := one[int64](t, w, "SELECT MAX(at) FROM event WHERE type = 'session.ended'")
		if updated > ended {
			t.Errorf("the update is recorded at %d, after session.ended at %d", updated, ended)
		}
	})
}

// TestAdminRevokeRemovesOnlyOwnWorkspaces: an admin of PA alone revoking a
// connection that also lists PB removes only PA from the connection, its token
// and its sessions' acting roles; the token and sessions live on for PB
// (guard admin_revoke_scope).
func TestAdminRevokeRemovesOnlyOwnWorkspaces(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		dev := w.Human("dev-1", apitest.Admin, apitest.PA)
		var out api.ConnectionRevokeOut
		dev.Call("connection.revoke", apitest.P{"id": a.ConnectionID}, body{"reason": "Leaving PA"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Connection.Revoked || out.Connection.WorkspacesRemoved != 1 || out.SessionsEnded != 0 {
			t.Errorf("connection.revoke by an admin of PA alone: %+v", out)
		}
		pb := strconv.FormatInt(w.WS(apitest.PB), 10)
		if got := one[string](t, w, "SELECT workspaces FROM connection WHERE id = ?", a.ConnectionID); got != "["+pb+"]" {
			t.Errorf("connection workspaces %s, want [%s]", got, pb)
		}
		if got := one[string](t, w, "SELECT workspaces FROM credential WHERE id = ?", a.Connection().CredentialID); got != "["+pb+"]" {
			t.Errorf("connection token workspaces %s", got)
		}
		if got := one[string](t, w, "SELECT acting_roles FROM session WHERE id = ?", a.SessionID); got != `{"`+pb+`":"implementer"}` {
			t.Errorf("session acting roles %s", got)
		}
		if sessionEnd(t, w, a.SessionID) != "" || revoked(t, w, a.Connection().CredentialID) {
			t.Error("the session or the token ended")
		}
		a.Call("workspace.get", apitest.P{"ws": apitest.PB}, nil).WantStatus(t, http.StatusOK)
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, 404, "not_found")
		createTicket(t, a, apitest.PB, "PB:scope:1")
		a.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Checkout flow", "idempotency_key": "PA:scope:1"}).
			WantProblem(t, 404, "not_found")
		// An admin of PA alone cannot reissue a code or revoke a session
		// that spans PB: 403 access_required, naming the operators, and a
		// fix that names what acts on PA alone.
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		pending := addConnection(t, w.Lead(), "rev-1", "box-d", []string{apitest.PA, apitest.PB}, "lead", nil)
		p := dev.Call("connection.reissue_code", apitest.P{"id": pending.Connection.ID}, nil).WantProblem(t, 403, "access_required")
		if !slices.Contains(p.WhoCan.Actors, "lead") {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		p = dev.Call("session.revoke", apitest.P{"id": rev.SessionID}, body{"reason": "Left running"}).WantProblem(t, 403, "access_required")
		if !strings.Contains(p.Fix, "member.remove") || !strings.Contains(p.Fix, "connection.revoke") {
			t.Errorf("session.revoke's fix %q names neither member.remove nor connection.revoke", p.Fix)
		}
		if sessionEnd(t, w, rev.SessionID) != "" {
			t.Error("the refused session.revoke ended the session")
		}
		// An operator, and the admin of every workspace, may.
		w.Lead().Call("session.revoke", apitest.P{"id": rev.SessionID}, body{"reason": "Left running"}).WantStatus(t, http.StatusOK)
		if got := sessionEnd(t, w, rev.SessionID); got != "revoked" {
			t.Errorf("session ended %q, want revoked", got)
		}
		w.Check(t)
	})
}

// TestConnectionPathOwnsID (R115a, ruling 4): a connection's
// path names its agent, /v1/agents/{handle}/connections/{id}. Another
// agent's handle with impl-1's connection id gets the 404 an unknown id
// gets, for get, update, revoke, confirm and reissue, and changes nothing;
// the connection's own agent's handle reaches it (guard
// connection_handle).
func TestConnectionPathOwnsID(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		w.Agent("rev-1", "box-r", "reviewer")
		added := addConnection(t, lead, "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		id := added.Connection.ID
		before := head(t, w, 0)
		wrong := apitest.P{"handle": "rev-1", "id": id}
		unknown := lead.Call("connection.get", apitest.P{"handle": "impl-1", "id": "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"}, nil).WantProblem(t, 404, "not_found")
		for _, c := range []struct {
			op string
			b  body
		}{
			{"connection.get", nil},
			{"connection.update", body{"expected_version": added.Connection.Version, "scopes": []string{"read"}}},
			{"connection.revoke", body{"reason": "wrong agent"}},
			{"connection.confirm", body{"expected_version": added.Connection.Version}},
			{"connection.reissue_code", nil},
		} {
			p := lead.Call(c.op, wrong, c.b).WantProblem(t, 404, "not_found")
			if strings.ReplaceAll(p.Detail, id, "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y") != unknown.Detail {
				t.Errorf("%s under rev-1: %q, want the unknown id's %q", c.op, p.Detail, unknown.Detail)
			}
		}
		if got := head(t, w, 0); got != before {
			t.Errorf("the refused calls recorded events: head %d, want %d", got, before)
		}
		var got api.ConnectionGetOut
		lead.Call("connection.get", apitest.P{"handle": "impl-1", "id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Connection.ID != id || got.Connection.Agent != "impl-1" || got.Connection.Version != added.Connection.Version ||
			!slices.Equal(got.Connection.Scopes, []string{"read", "write"}) || got.Connection.RevokedAt != 0 {
			t.Errorf("impl-1's connection after the refused calls: %+v", got.Connection)
		}
		w.Check(t)
	})
}

// TestEnrollNeedsClientVersion (R115a, ruling 12): on a
// database whose minimum client version is 0.2.0-dev, an enrolment that
// sends no client_version is refused by the schema, and one at 0.1.0-dev
// gets 426 client_too_old naming the minimum; neither spends the code,
// enrols the connection or records an event, so the same code then enrols
// it from a current client (guard enroll_client_version).
func TestEnrollNeedsClientVersion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		exec(t, w, "UPDATE instance SET min_client_version = '0.2.0-dev' WHERE id = 1")
		added := addConnection(t, w.Lead(), "impl-1", "box-b", []string{apitest.PA}, "lead", nil)
		codeID := one[string](t, w, "SELECT id FROM credential WHERE connection_id = ? AND kind = 'enrolment_code'", added.Connection.ID)
		unspent := func(what string) {
			t.Helper()
			if used := one[int](t, w, "SELECT COUNT(*) FROM credential WHERE id = ? AND used_at IS NULL AND revoked_at IS NULL", codeID); used != 1 {
				t.Errorf("%s: the enrolment code is spent or revoked", what)
			}
			if n := count(t, w, "connection WHERE id = ? AND enrolled_at IS NULL AND install_id IS NULL", added.Connection.ID); n != 1 {
				t.Errorf("%s: the connection is enrolled", what)
			}
		}
		before := head(t, w, 0)
		install := newInstall()
		w.Token(added.EnrolmentCode).From("10.20.0.1").Call("connection.enroll", nil, body{"install_id": install, "host_label": "box-b"}).
			WantProblem(t, http.StatusBadRequest, "validation_failed")
		unspent("without client_version")
		p := w.Token(added.EnrolmentCode).From("10.20.0.1").Call("connection.enroll", nil, body{"install_id": install, "host_label": "box-b",
			"client_version": "0.1.0-dev"}).WantProblem(t, http.StatusUpgradeRequired, "client_too_old")
		if p.Extra["min_client_version"] != "0.2.0-dev" {
			t.Errorf("client_too_old names the minimum %v, want 0.2.0-dev", p.Extra["min_client_version"])
		}
		unspent("at 0.1.0-dev")
		if got := head(t, w, 0); got != before {
			t.Errorf("the refused enrolments recorded events: head %d, want %d", got, before)
		}
		var out api.ConnectionEnrollOut
		w.Token(added.EnrolmentCode).From("10.20.0.1").Call("connection.enroll", nil, body{"install_id": install, "host_label": "box-b",
			"client_version": "0.2.0-dev"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if out.Connection.ID != added.Connection.ID || !strings.HasPrefix(out.ConnectionToken, "bt_c_") {
			t.Errorf("connection.enroll at the minimum: %+v", out)
		}
		w.Check(t)
	})
}
