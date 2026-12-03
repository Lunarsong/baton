package identity_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSetupLinkSingleUseAnd404After: the server writes a setup link to
// <data>/setup-link, owner-read-only, while no operator exists, and renews
// it before it expires; the link makes the first operator, admin with role
// owner of the workspace without an admin, and signs them in; it works once;
// once an operator exists every other setup link gets 404 and the file is
// gone (guards setup_once, link_single_use, link_expiry).
func TestSetupLinkSingleUseAnd404After(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewBare(t, engine)
		file := filepath.Join(w.DataDir(), "setup-link")
		st, err := os.Stat(file)
		if err != nil {
			t.Fatalf("no setup-link file: %v", err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Errorf("setup-link file mode %v, want 0600", st.Mode().Perm())
		}
		first := w.SetupLink()
		if !bytes.Contains([]byte(first), []byte(w.URL+"/setup#bt_su_")) {
			t.Fatalf("setup link %q", first)
		}
		// The renewal job leaves a link with more than two minutes left,
		// and makes a new one once it has less.
		w.RunJob(t, "identity.setup_link")
		if w.SetupLink() != first {
			t.Fatal("the renewal replaced a fresh link")
		}
		w.Clock.Idle(59 * time.Minute)
		w.RunJob(t, "identity.setup_link")
		second := w.SetupLink()
		if second == first {
			t.Fatal("the renewal made no new link 1 minute before the old one expires")
		}
		setup := func(link, handle, pw string) *apitest.Response {
			return w.Anonymous().WithToken(apitest.LinkToken(link)).Call("setup.complete", nil, body{"handle": handle, "password": pw, "workspace_key": "BASIC", "workspace_name": "Basic"})
		}
		setup(first, "lead", "short").WantProblem(t, 400, "validation_failed")
		setup(first, "lead", "lead").WantProblem(t, 400, "validation_failed")

		pw := newPassword()
		r := setup(first, "lead", pw).WantStatus(t, http.StatusCreated)
		var in api.SignedIn
		r.JSON(t, &in)
		if !in.Person.Operator || in.Person.Handle != "lead" || in.CSRFToken == "" || len(in.Memberships) != 1 ||
			in.Memberships[0].Workspace != "BASIC" || in.Memberships[0].Access != "admin" || in.Memberships[0].Roles[0] != "owner" {
			t.Errorf("setup.complete: %+v", in)
		}
		if ck := r.Header.Get("Set-Cookie"); !bytes.Contains([]byte(ck), []byte("baton_session=bt_w_")) || !bytes.Contains([]byte(ck), []byte("HttpOnly")) {
			t.Errorf("Set-Cookie %q", ck)
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("the setup-link file remains once an operator exists: %v", err)
		}
		for _, typ := range []string{"setup.completed", "person.created", "session.started"} {
			if n := count(t, w, "event WHERE workspace_id = 0 AND type = ?", typ); n != 1 {
				t.Errorf("%d %s events, want 1", n, typ)
			}
		}
		if n := count(t, w, "event e JOIN workspace ws ON ws.id = e.workspace_id WHERE ws.key = 'BASIC' AND e.type = 'member.added'"); n != 1 {
			t.Errorf("%d member.added events in BASIC, want 1", n)
		}

		// Single use, and 404 for any other link once an operator exists.
		setup(first, "lead-2", newPassword()).WantProblem(t, 401, "unauthenticated")
		p := setup(second, "lead-2", newPassword()).WantProblem(t, 404, "not_found")
		if p.Fix == "" {
			t.Error("the 404 has no fix")
		}
		if n := count(t, w, "actor WHERE operator = 1"); n != 1 {
			t.Errorf("%d operators, want 1", n)
		}
		w.RunJob(t, "identity.setup_link")
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("the renewal wrote a link once an operator exists: %v", err)
		}
	})
}

// TestSetupLinkExpires: a setup link is valid for one hour (guard
// link_expiry).
func TestSetupLinkExpires(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewBare(t, engine)
		link := w.SetupLink()
		w.Clock.Idle(time.Hour)
		w.Anonymous().WithToken(apitest.LinkToken(link)).Call("setup.complete", nil, body{"handle": "lead", "password": newPassword(), "workspace_key": "BASIC", "workspace_name": "Basic"}).
			WantProblem(t, 401, "unauthenticated")
		w.RunJob(t, "identity.setup_link")
		fresh := w.SetupLink()
		if fresh == link {
			t.Fatal("no new link after the old one expired")
		}
		w.Anonymous().WithToken(apitest.LinkToken(fresh)).Call("setup.complete", nil, body{"handle": "lead", "password": newPassword(), "workspace_key": "BASIC", "workspace_name": "Basic"}).
			WantStatus(t, http.StatusCreated)
	})
}

// TestLoginBackOff: a wrong handle and a wrong password get the same 401;
// after 5 failures for an account or from an address each further attempt
// waits, doubling from 1 s, with 429 rate_limited and Retry-After, even
// with the right password; each failure is recorded with the handle tried
// (guard login_throttle).
func TestLoginBackOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		pw := w.Lead().Password
		// Each attempt on lead's account comes from its own address, so
		// that only the account's throttle counts them.
		addrs := 0
		as := func(handle, pw string) *apitest.Response {
			addrs++
			return w.Anonymous().From("192.0.2."+strconv.Itoa(addrs)).Call("auth.login", nil, body{"handle": handle, "password": pw})
		}
		as("lead", pw).WantStatus(t, http.StatusOK)

		wrongPw := as("lead", "not the password")
		wrongPw.WantProblem(t, 401, "unauthenticated")
		wrongHandle := as("nobody", "not the password")
		wrongHandle.WantProblem(t, 401, "unauthenticated")
		if !bytes.Equal(wrongPw.Body, wrongHandle.Body) {
			t.Errorf("a wrong handle and a wrong password differ:\n%s\n%s", wrongPw.Body, wrongHandle.Body)
		}
		// An agent has no password, and gets the same 401.
		w.Agent("impl-1", "box-a", "implementer")
		if r := as("impl-1", "not the password"); !bytes.Equal(r.Body, wrongPw.Body) {
			t.Errorf("an agent's sign-in: %s", r.Body)
		}
		// lead has failed once; four more are free, the sixth sets a wait.
		for i := 0; i < 5; i++ {
			as("lead", "not the password").WantProblem(t, 401, "unauthenticated")
		}
		r := as("lead", pw)
		p := r.WantProblem(t, 429, "rate_limited")
		if p.RetryAfterMs != 1000 || r.Header.Get("Retry-After") != "1" {
			t.Errorf("first wait: retry_after_ms %d, Retry-After %q; want 1000 and 1", p.RetryAfterMs, r.Header.Get("Retry-After"))
		}
		w.Clock.Advance(time.Second)
		as("lead", "not the password").WantProblem(t, 401, "unauthenticated")
		p = as("lead", pw).WantProblem(t, 429, "rate_limited")
		if p.RetryAfterMs != 2000 {
			t.Errorf("second wait %d ms, want 2000", p.RetryAfterMs)
		}
		w.Clock.Advance(2 * time.Second)
		as("lead", pw).WantStatus(t, http.StatusOK)

		// The address is throttled across accounts.
		from := w.Anonymous().From("198.51.100.7")
		for i := 0; i < 6; i++ {
			from.Call("auth.login", nil, body{"handle": "nobody-" + strconv.Itoa(i), "password": "not the password"}).
				WantProblem(t, 401, "unauthenticated")
		}
		from.Call("auth.login", nil, body{"handle": "lead", "password": pw}).WantProblem(t, 429, "rate_limited")
		w.Anonymous().From("198.51.100.8").Call("auth.login", nil, body{"handle": "lead", "password": pw}).WantStatus(t, http.StatusOK)

		w.RunJob(t, "secevent.flush")
		if n := one[int64](t, w, "SELECT COALESCE(SUM(count), 0) FROM security_event WHERE code = 'unauthenticated' AND bucket LIKE ?",
			"%|handle:lead|%"); n < 7 {
			t.Errorf("%d failed sign-ins recorded for lead, want at least 7", n)
		}
	})
}

// TestSessionCarriesArcsLevel (R257, arcs B2-G1): auth.session's memberships
// each carry the person's arcs level there: an admin's edit, a member's
// stored level, and none absent.
func TestSessionCarriesArcsLevel(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		dev := w.Human("dev-1", apitest.Member, apitest.PA, apitest.PB)
		lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev-1"}, body{"expected_version": 1, "arcs": "propose"}).
			WantStatus(t, http.StatusOK)
		levels := func(c *apitest.Client) string {
			var got []string
			for _, m := range me(t, c).Memberships {
				got = append(got, m.Workspace+":"+m.Arcs)
			}
			return strings.Join(got, " ")
		}
		if got := levels(dev); got != "PA:propose PB:" {
			t.Errorf("dev-1's memberships: %s; want PA:propose PB:", got)
		}
		if got := levels(lead); !strings.Contains(got, "PA:edit PB:edit") {
			t.Errorf("lead's memberships: %s; want PA:edit PB:edit, an admin's", got)
		}
		w.Check(t)
	})
}

// TestCookieWriteNeedsCSRFToken: a cookie-authenticated write needs the
// session's CSRF token: none, or another session's, gets 403 csrf_failed and
// changes nothing; after a reload auth.session returns the same token and a
// write succeeds; a second tab's write succeeds; a GET needs none (guard
// csrf_token).
func TestCookieWriteNeedsCSRFToken(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		token := lead.CSRF()
		if token == "" || token == dev.CSRF() {
			t.Fatalf("CSRF tokens lead %q, dev-1 %q", token, dev.CSRF())
		}
		update := func(c *apitest.Client, theme string) *apitest.Response {
			v := me(t, lead).Person.Version
			return c.Call("me.update", nil, body{"expected_version": v, "theme": theme})
		}
		before := head(t, w, 0)
		update(lead.WithCSRF(""), "light").WantProblem(t, 403, "csrf_failed")
		update(lead.WithCSRF(dev.CSRF()), "light").WantProblem(t, 403, "csrf_failed")
		last := "A"
		if strings.HasSuffix(token, "A") {
			last = "B"
		}
		update(lead.WithCSRF(token[:len(token)-1]+last), "light").WantProblem(t, 403, "csrf_failed")
		if got := head(t, w, 0); got != before {
			t.Errorf("refused writes recorded events: head %d, want %d", got, before)
		}
		if me(t, lead.WithCSRF("")).Person.Theme != "dark" {
			t.Error("a refused write changed the theme")
		}
		// A reload: auth.session computes the same token from the cookie.
		reload := lead.Tab()
		if got := reload.CSRF(); got != token {
			t.Errorf("after a reload the token is %q, want %q", got, token)
		}
		update(reload, "light").WantStatus(t, http.StatusOK)
		// A second tab of the same session.
		update(lead.Tab(), "dark").WantStatus(t, http.StatusOK)
		update(lead, "light").WantStatus(t, http.StatusOK)
		if me(t, lead).Person.Theme != "light" {
			t.Error("the theme did not change")
		}
	})
}

// TestWebSessionIdleLimit: a web session unseen for 12 hours ends
// (session_ended, unseen); the sweep records it (guard web_idle).
func TestWebSessionIdleLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.Clock.Idle(12*time.Hour - time.Minute)
		me(t, dev) // seen
		w.Clock.Idle(12*time.Hour - time.Minute)
		me(t, dev)
		w.Clock.Idle(12 * time.Hour)
		p := dev.Call("auth.session", nil, nil).WantProblem(t, 401, "session_ended")
		if p.Extra["end_reason"] != "unseen" {
			t.Errorf("end_reason %v, want unseen", p.Extra["end_reason"])
		}
		w.RunJob(t, "identity.session_sweep")
		if got := sessionEnd(t, w, dev.SessionID); got != "unseen" {
			t.Errorf("after the sweep the session's end is %q, want unseen", got)
		}
		if !revoked(t, w, dev.CredentialID) {
			t.Error("the ended session's credential is live")
		}
		w.Check(t)
	})
}

// TestWebSessionAbsoluteLimit: a web session ends 30 days after sign-in,
// however often it is seen (guard web_absolute).
func TestWebSessionAbsoluteLimit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		for i := 0; i < 29; i++ {
			w.Clock.Advance(24 * time.Hour)
			me(t, dev)
		}
		w.Clock.Advance(24*time.Hour - time.Minute)
		me(t, dev)
		w.Clock.Advance(time.Minute)
		p := dev.Call("auth.session", nil, nil).WantProblem(t, 401, "session_ended")
		if p.Extra["end_reason"] != "expired" {
			t.Errorf("end_reason %v, want expired", p.Extra["end_reason"])
		}
		w.RunJob(t, "identity.session_sweep")
		if got := sessionEnd(t, w, dev.SessionID); got != "expired" {
			t.Errorf("after the sweep the session's end is %q, want expired", got)
		}
	})
}

// TestPasswordLinkSingleUse: an invitation link and a reset link each set
// a password and sign in once; a second use gets 401 (guard
// link_single_use).
func TestPasswordLinkSingleUse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		tok := invite(t, w, "dev-1")
		accept := func(tok, pw string) *apitest.Response {
			return w.Anonymous().WithToken(tok).Call("password.link_accept", nil, body{"password": pw, "display_name": "Dev One"})
		}
		accept(tok, "short").WantProblem(t, 400, "validation_failed")
		pw := newPassword()
		var in api.SignedIn
		accept(tok, pw).WantStatus(t, http.StatusOK).JSON(t, &in)
		if in.Person.Handle != "dev-1" || in.Person.DisplayName != "Dev One" || in.Person.Operator {
			t.Errorf("accepted: %+v", in.Person)
		}
		accept(tok, newPassword()).WantProblem(t, 401, "unauthenticated")
		login(w, "dev-1", pw).WantStatus(t, http.StatusOK)

		var reset api.PersonResetLinkOut
		w.Lead().Call("person.reset_link", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &reset)
		rtok := apitest.LinkToken(reset.ResetLink)
		pw2 := newPassword()
		accept(rtok, pw2).WantStatus(t, http.StatusOK)
		accept(rtok, newPassword()).WantProblem(t, 401, "unauthenticated")
		login(w, "dev-1", pw).WantProblem(t, 401, "unauthenticated")
		login(w, "dev-1", pw2).WantStatus(t, http.StatusOK)
		// A link is a credential only for its own operation.
		w.Anonymous().WithToken(rtok).Call("auth.session", nil, nil).WantProblem(t, 401, "unauthenticated")
		w.Check(t)
	})
}

// TestPasswordLinkExpiresAfter24Hours: an invitation link works for 24
// hours, not after (guard link_expiry).
func TestPasswordLinkExpiresAfter24Hours(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		early, late := invite(t, w, "dev-1"), invite(t, w, "dev-2")
		w.Clock.Idle(24*time.Hour - time.Minute)
		w.Anonymous().WithToken(early).Call("password.link_accept", nil, body{"password": newPassword()}).WantStatus(t, http.StatusOK)
		w.Clock.Idle(time.Minute)
		w.Anonymous().WithToken(late).Call("password.link_accept", nil, body{"password": newPassword()}).WantProblem(t, 401, "unauthenticated")
	})
}

// TestResetLinkVoidsEarlierLinks: a new reset link voids the actor's
// earlier invitation and reset links (guard link_void_earlier).
func TestResetLinkVoidsEarlierLinks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		inv := invite(t, w, "dev-1")
		reset := func() string {
			var out api.PersonResetLinkOut
			w.Lead().Call("person.reset_link", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
			if out.ResetLinkExpiresAt != w.Clock.NowMs()+24*3600*1000 {
				t.Errorf("reset link expires at %d", out.ResetLinkExpiresAt)
			}
			return apitest.LinkToken(out.ResetLink)
		}
		r1 := reset()
		r2 := reset()
		accept := func(tok string) *apitest.Response {
			return w.Anonymous().WithToken(tok).Call("password.link_accept", nil, body{"password": newPassword()})
		}
		accept(inv).WantProblem(t, 401, "unauthenticated")
		accept(r1).WantProblem(t, 401, "unauthenticated")
		accept(r2).WantStatus(t, http.StatusOK)
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'credential.revoked'"); n != 2 {
			t.Errorf("%d credential.revoked events, want 2 (the invitation, then the first reset link)", n)
		}
		// An agent has no password to reset: person.reset_link answers its
		// handle as an unknown one.
		w.Agent("impl-1", "box-a", "implementer")
		w.Lead().Call("person.reset_link", apitest.P{"handle": "impl-1"}, nil).WantProblem(t, 404, "not_found")
		w.Lead().Call("person.reset_link", apitest.P{"handle": "nobody"}, nil).WantProblem(t, 404, "not_found")
	})
}

// TestPasswordChange: me.password_change needs the current password, ends
// the human's other web sessions and keeps the one it came from.
func TestPasswordChange(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		other := w.Human("dev-1", apitest.Member)
		dev.Call("me.password_change", nil, body{"current_password": "wrong", "new_password": newPassword()}).
			WantProblem(t, 400, "validation_failed")
		pw := newPassword()
		var out api.MePasswordChangeOut
		dev.Call("me.password_change", nil, body{"current_password": dev.Password, "new_password": pw}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.SessionsEnded != 1 {
			t.Errorf("sessions ended %d, want 1", out.SessionsEnded)
		}
		me(t, dev)
		other.Call("auth.session", nil, nil).WantProblem(t, 401, "session_ended")
		login(w, "dev-1", dev.Password).WantProblem(t, 401, "unauthenticated")
		login(w, "dev-1", pw).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestMeUpdateAndLogout: me.update needs expected_version and changes the
// display name and theme; auth.logout ends the web session and clears the
// cookie.
func TestMeUpdateAndLogout(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		v := me(t, dev).Person.Version
		dev.Call("me.update", nil, body{"theme": "light"}).WantProblem(t, 428, "version_required")
		dev.Call("me.update", nil, body{"expected_version": v + 1, "theme": "light"}).WantProblem(t, 409, "version_conflict")
		dev.Call("me.update", nil, body{"expected_version": v, "theme": "light", "display_name": "Dev One"}).WantStatus(t, http.StatusOK)
		got := me(t, dev).Person
		if got.Theme != "light" || got.DisplayName != "Dev One" || got.Version != v+1 {
			t.Errorf("after me.update: %+v", got)
		}
		r := dev.Call("auth.logout", nil, nil).WantStatus(t, http.StatusOK)
		if ck := r.Header.Get("Set-Cookie"); !bytes.Contains([]byte(ck), []byte("Max-Age=0")) {
			t.Errorf("logout's Set-Cookie %q does not clear the cookie", ck)
		}
		p := dev.Call("auth.session", nil, nil).WantProblem(t, 401, "session_ended")
		if p.Extra["end_reason"] != "ended" {
			t.Errorf("end_reason %v", p.Extra["end_reason"])
		}
		w.Check(t)
	})
}

// TestMeUpdateSettings (look step plan, sections 2.2, 2.3 and 7): a new
// person reads the Slate palette with single-key shortcuts on. me.update
// sets the palette and the shortcuts switch, each alone, together and with
// the theme, leaving what it does not name as it was; each change raises
// the version by one and records one person.updated whose changes name
// exactly what the body named. auth.session, a sign-in, person.get and the
// person's person.list row return both. A palette the API does not ship,
// and a switch that is not a boolean, are refused as validation problems
// and change nothing. A new agent's row holds slate and 1, and its view
// carries neither (guards me_update_palette, me_update_shortcuts).
func TestMeUpdateSettings(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		if got := me(t, dev).Person; got.Palette != "slate" || !got.Shortcuts || got.Theme != "dark" {
			t.Fatalf("a new person reads %+v, want the dark theme in slate, with shortcuts on", got)
		}

		// changesOf reads the changes of the newest person.updated.
		changesOf := func() map[string]any {
			t.Helper()
			var p struct {
				Changes map[string]any `json:"changes"`
			}
			raw := one[string](t, w, `SELECT payload FROM event WHERE workspace_id = 0 AND type = 'person.updated'
				ORDER BY seq DESC LIMIT 1`)
			if err := json.Unmarshal([]byte(raw), &p); err != nil {
				t.Fatalf("person.updated's payload %s: %v", raw, err)
			}
			return p.Changes
		}
		for _, c := range []struct {
			body      body
			theme     string
			palette   string
			shortcuts bool
		}{
			{body{"palette": "graphite"}, "dark", "graphite", true},
			{body{"shortcuts": false}, "dark", "graphite", false},
			{body{"palette": "slate", "theme": "light"}, "light", "slate", false},
			{body{"shortcuts": true, "theme": "dark"}, "dark", "slate", true},
			{body{"palette": "graphite", "shortcuts": false}, "dark", "graphite", false},
			{body{"palette": "slate", "shortcuts": true, "theme": "light", "display_name": "Dev One"}, "light", "slate", true},
			{body{"palette": "graphite", "shortcuts": false, "theme": "dark"}, "dark", "graphite", false},
		} {
			v := me(t, dev).Person.Version
			events := count(t, w, "event WHERE workspace_id = 0 AND type = 'person.updated'")
			b := body{"expected_version": v}
			for k, val := range c.body {
				b[k] = val
			}
			var out api.MeUpdateOut
			dev.Call("me.update", nil, b).WantStatus(t, http.StatusOK).JSON(t, &out)
			got := me(t, dev).Person
			if got.Theme != c.theme || got.Palette != c.palette || got.Shortcuts != c.shortcuts {
				t.Errorf("me.update %v: auth.session reads theme %s, palette %s, shortcuts %v; want %s, %s, %v", c.body, got.Theme,
					got.Palette, got.Shortcuts, c.theme, c.palette, c.shortcuts)
			}
			if out.Person.Version != v+1 || got.Version != v+1 {
				t.Errorf("me.update %v: version %d, then auth.session reads %d; want %d", c.body, out.Person.Version, got.Version, v+1)
			}
			if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'person.updated'") - events; n != 1 {
				t.Errorf("me.update %v: %d person.updated events, want 1", c.body, n)
			}
			if ch := changesOf(); !reflect.DeepEqual(ch, map[string]any(c.body)) {
				t.Errorf("me.update %v: person.updated's changes are %v", c.body, ch)
			}
		}

		// Every read of the person returns both: a sign-in, person.get and
		// their person.list row.
		var in api.SignedIn
		login(w, "dev-1", dev.Password).WantStatus(t, http.StatusOK).JSON(t, &in)
		var got api.PersonGetOut
		lead.Call("person.get", apitest.P{"handle": "dev-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		var list api.PersonListOut
		lead.CallQuery("person.list", nil, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		var row *api.PersonView
		for i := range list.People {
			if list.People[i].Handle == "dev-1" {
				row = &list.People[i]
			}
		}
		if row == nil {
			t.Fatal("person.list does not list dev-1")
		}
		for what, p := range map[string]api.PersonView{"auth.login": in.Person, "person.get": got.Person, "person.list": *row} {
			if p.Palette != "graphite" || p.Shortcuts {
				t.Errorf("%s: palette %s, shortcuts %v; want graphite with shortcuts off", what, p.Palette, p.Shortcuts)
			}
		}
		if p := me(t, lead).Person; p.Palette != "slate" || !p.Shortcuts {
			t.Errorf("lead reads palette %s, shortcuts %v after dev-1's changes; want slate with shortcuts on", p.Palette, p.Shortcuts)
		}

		// A palette the API does not ship, and a switch that is not a
		// boolean: refused by the schema, nothing changed.
		v := me(t, dev).Person.Version
		events := count(t, w, "event WHERE workspace_id = 0 AND type = 'person.updated'")
		for _, b := range []body{{"palette": "sepia"}, {"palette": "Slate"}, {"palette": ""}, {"shortcuts": "off"}, {"shortcuts": nil}} {
			b["expected_version"] = v
			dev.Call("me.update", nil, b).WantProblem(t, http.StatusBadRequest, "validation_failed")
		}
		if p := me(t, dev).Person; p.Version != v || p.Palette != "graphite" || p.Shortcuts {
			t.Errorf("after the refusals: %+v", p)
		}
		if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'person.updated'"); n != events {
			t.Errorf("the refusals recorded %d person.updated events", n-events)
		}

		// A new agent's row carries the defaults unused; its view neither.
		w.Agent("impl-1", "box-a", "implementer")
		if p, s := one[string](t, w, "SELECT palette FROM actor WHERE handle = 'impl-1'"), one[int64](t, w,
			"SELECT shortcuts FROM actor WHERE handle = 'impl-1'"); p != "slate" || s != 1 {
			t.Errorf("a new agent's row holds palette %s and shortcuts %d, want slate and 1", p, s)
		}
		r := lead.Call("agent.get", apitest.P{"handle": "impl-1"}, nil).WantStatus(t, http.StatusOK)
		if bytes.Contains(r.Body, []byte(`"palette"`)) || bytes.Contains(r.Body, []byte(`"shortcuts"`)) {
			t.Errorf("agent.get carries a person's settings: %s", r.Body)
		}
		w.Check(t)
	})
}
