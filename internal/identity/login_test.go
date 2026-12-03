package identity_test

import (
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestLoginHoldsNoWriteLock: auth.login checks the password before the
// write lock, so failed sign-ins in flight never hold it. While three wrong
// sign-ins are stopped inside their password check, an agent's ticket.update
// and an operator's connection.revoke each answer within a second; then the
// sign-ins answer 401 (guard prepare_unlocked; on PostgreSQL a ticket write
// takes only its workspace's lock, so there the revocation is what waits).
func TestLoginHoldsNoWriteLock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var armed atomic.Bool
		entered := make(chan struct{}, 16)
		release := make(chan struct{})
		hooks := &core.Hooks{BeforePrepare: func(op string) {
			if op != "auth.login" || !armed.Load() {
				return
			}
			entered <- struct{}{}
			select {
			case <-release:
			case <-time.After(20 * time.Second):
			}
		}}
		w := realWorld(t, engine, apitest.WithHooks(hooks))
		a := w.Agent("impl-1", "box-a", "implementer")
		key := createTicket(t, a, apitest.PA, "PA:login-lock:1")

		armed.Store(true)
		const n = 3
		logins := make(chan *apitest.Response, n)
		for i := 0; i < n; i++ {
			go func(i int) {
				logins <- w.Anonymous().From("203.0.113."+strconv.Itoa(10+i)).
					Call("auth.login", nil, body{"handle": "lead", "password": "not the password"})
			}(i)
		}
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("no sign-in reached its password check")
		}
		time.Sleep(100 * time.Millisecond) // let the others arrive

		timed := func(what string, call func() *apitest.Response) *apitest.Response {
			done := make(chan *apitest.Response, 1)
			start := time.Now()
			go func() { done <- call() }()
			select {
			case r := <-done:
				if d := time.Since(start); d > time.Second {
					t.Errorf("%s took %s while sign-ins were checking passwords", what, d.Round(time.Millisecond))
				}
				return r
			case <-time.After(time.Second):
				t.Errorf("%s did not answer within 1 s while sign-ins were checking passwords", what)
				return <-done
			}
		}
		u := timed("an agent's ticket.update", func() *apitest.Response {
			return a.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": 1, "title": "Checkout flow: wrong total, again"})
		})
		r := timed("an operator's connection.revoke", func() *apitest.Response {
			return w.Lead().Call("connection.revoke", apitest.P{"id": a.ConnectionID}, body{"reason": "Connection retired"})
		})
		close(release)
		u.WantStatus(t, http.StatusOK)
		r.WantStatus(t, http.StatusOK)
		for i := 0; i < n; i++ {
			(<-logins).WantProblem(t, 401, "unauthenticated")
		}
	})
}

// TestLoginKnownAddressPassesAccountBackOff: a third party's failed
// sign-ins, from addresses of its own, start the account's back-off, but the
// owner still signs in from an address that signed in to the account
// before; a new address with the right password is still held off (guard
// login_known_address).
func TestLoginKnownAddressPassesAccountBackOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		pw := w.Lead().Password
		home := w.Anonymous().From("192.0.2.10")
		home.Call("auth.login", nil, body{"handle": "lead", "password": pw}).WantStatus(t, http.StatusOK)
		for i := 0; i < 8; i++ {
			r := w.Anonymous().From("198.51.100."+strconv.Itoa(20+i)).
				Call("auth.login", nil, body{"handle": "lead", "password": "not the password"})
			if r.Status != 401 && r.Status != 429 {
				t.Fatalf("a third party's failed sign-in answered %d: %s", r.Status, r.Body)
			}
		}
		w.Anonymous().From("203.0.113.99").Call("auth.login", nil, body{"handle": "lead", "password": pw}).WantProblem(t, 429, "rate_limited")
		home.Call("auth.login", nil, body{"handle": "lead", "password": pw}).WantStatus(t, http.StatusOK)
	})
}

// TestLoginThrottlesIPv6By64: the address throttle counts an IPv6 client by
// its /64, so failures spread over one /64 hold off the next address in it,
// while another /64 is unaffected (guard throttle_v6_prefix).
func TestLoginThrottlesIPv6By64(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		pw := w.Lead().Password
		for i := 0; i < 6; i++ {
			w.Anonymous().From("2001:db8:1:2::"+strconv.Itoa(100+i)).
				Call("auth.login", nil, body{"handle": "nobody-" + strconv.Itoa(i), "password": "not the password"}).
				WantProblem(t, 401, "unauthenticated")
		}
		w.Anonymous().From("2001:db8:1:2::ffff").Call("auth.login", nil, body{"handle": "lead", "password": pw}).WantProblem(t, 429, "rate_limited")
		w.Anonymous().From("2001:db8:1:3::1").Call("auth.login", nil, body{"handle": "lead", "password": pw}).WantStatus(t, http.StatusOK)
	})
}

// TestFailedLoginStoresNoUnknownHandle: a failed sign-in records the handle
// it tried only when that names an actor; text that names none, often a
// password typed in the wrong field, is recorded as "(unknown)" and never
// stored. A value that is not a handle at all is refused by the schema
// (guard attempted_handle_known).
func TestFailedLoginStoresNoUnknownHandle(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		login(w, "lead", "not the password").WantProblem(t, 401, "unauthenticated")
		login(w, "tr0ub4dor.and.3.cats", "not the password").WantProblem(t, 401, "unauthenticated")
		login(w, "Tr0ub4dor and 3 cats", "not the password").WantProblem(t, 400, "validation_failed")
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE bucket LIKE ?", "%tr0ub4dor%"); n != 0 {
			t.Errorf("%d security events hold the text typed as a handle", n)
		}
		if n := count(t, w, "security_event WHERE bucket LIKE ?", "%|handle:(unknown)|%"); n != 1 {
			t.Errorf("%d security events for an unknown handle, want 1", n)
		}
		if n := count(t, w, "security_event WHERE bucket LIKE ?", "%|handle:lead|%"); n != 1 {
			t.Errorf("%d security events for lead, want 1", n)
		}
	})
}

// TestResetLinkEndsWebSessions: accepting a reset link ends the account's
// live web sessions in the same command, so a stolen cookie does not
// outlive the recovery; the new session it starts is live (guard
// reset_ends_sessions).
func TestResetLinkEndsWebSessions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		other := w.SignedIn(login(w, "dev-1", dev.Password).WantStatus(t, http.StatusOK), "dev-1", dev.Password)
		me(t, dev)
		me(t, other)
		var reset api.PersonResetLinkOut
		w.Lead().Call("person.reset_link", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &reset)
		var in api.SignedIn
		w.Anonymous().WithToken(apitest.LinkToken(reset.ResetLink)).Call("password.link_accept", nil, body{"password": newPassword()}).
			WantStatus(t, http.StatusOK).JSON(t, &in)
		for _, c := range []*apitest.Client{dev, other} {
			p := c.Call("auth.session", nil, nil).WantProblem(t, 401, "session_ended")
			if p.Extra["end_reason"] != "revoked" {
				t.Errorf("an old web session after the reset: end_reason %v, want revoked", p.Extra["end_reason"])
			}
		}
		if got := sessionEnd(t, w, in.Session.ID); got != "" {
			t.Errorf("the reset's own session ended: %s", got)
		}
		if n := count(t, w, "session WHERE actor_id = ? AND kind = 'web' AND ended_at IS NULL", w.ActorID("dev-1")); n != 1 {
			t.Errorf("%d live web sessions for dev-1 after the reset, want 1", n)
		}
		w.Check(t)
	})
}
