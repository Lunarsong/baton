package identity_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/auth"
	"baton/internal/check"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The enrolment requests' tests (follow-up plan, section 4's floor and
// request-risk rows). A device asks from an address the world has never
// seen (10.200.N.10); the cast's web sessions come from loopback.

// device is a connection asking to enrol: its address, install id and host
// label, and what its request answered.
type device struct {
	addr, install, host string
	// proof is the connection token the device's directory holds, sent
	// with its request (R202).
	proof string
	out   api.EnrolmentRequestOut
}

// newDevice is a device at 10.200.n.10 with its own install id.
func newDevice(n int, host string) *device {
	return &device{addr: "10.200." + itoa(n) + ".10", install: newInstall(), host: host}
}

func itoa(n int) string { return strconv.Itoa(n) }

// askBody is a request's body: for agent, in the workspaces with their
// roles, with scopes.
func askBody(d *device, agent string, newAgent bool, ws map[string]string, scopes ...string) body {
	if len(scopes) == 0 {
		scopes = []string{"read", "write"}
	}
	var list []map[string]string
	for _, k := range []string{apitest.PA, apitest.PB} {
		if r, ok := ws[k]; ok {
			list = append(list, map[string]string{"workspace": k, "role": r})
		}
	}
	b := body{"install_id": d.install, "host_label": d.host, "client_version": "1.0.0", "agent": agent, "new_agent": newAgent,
		"workspaces": list, "scopes": scopes}
	if d.proof != "" {
		b["proof"] = d.proof
	}
	return b
}

// ask posts the device's request, which must be taken.
func ask(t testing.TB, w *apitest.World, d *device, b body) *device {
	t.Helper()
	w.Anonymous().From(d.addr).Call("enrolment.request", nil, b).WantStatus(t, http.StatusCreated).JSON(t, &d.out)
	return d
}

// card reads a request's card as c.
func card(t testing.TB, c *apitest.Client, id string) api.EnrolmentRequestView {
	t.Helper()
	var out api.EnrolmentGetOut
	c.Call("enrolment.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Request
}

// approve approves the device's request as c, at its current version, with
// the device's code, the connection its card shows extended, and extra in
// the body.
func approve(t testing.TB, c *apitest.Client, d *device, extra body) *apitest.Response {
	t.Helper()
	v := card(t, c, d.out.Request.ID)
	b := body{"expected_version": v.Version, "user_code": d.out.UserCode}
	if v.Extends != nil {
		b["extends"] = v.Extends.ID
	}
	for k, x := range extra {
		b[k] = x
	}
	return c.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, b)
}

// allTicks are the ticks a card from an unseen address for a new agent
// shows.
var newTicks = []string{"new_address", "new_agent"}

// poll polls the device's request.
func poll(w *apitest.World, d *device) *apitest.Response {
	return w.Token(d.out.RequestCode).From(d.addr).Call("enrolment.status", nil, nil)
}

// pickup exchanges the device's request code for its connection token.
func pickup(w *apitest.World, d *device) *apitest.Response {
	return w.Token(d.out.RequestCode).From(d.addr).Call("connection.enroll", nil, body{"install_id": d.install, "host_label": d.host, "client_version": "1.0.0"})
}

// TestPendingGrantsNothing: a request writes one row and one inert
// credential, and nothing else: no actor, member, connection or token,
// and only enrolment.requested. Its code is refused on every operation
// but its own two, and connection.enroll refuses it as pending, with no
// connection to enrol (guard request_inert). Handles are not checked, so
// asking for an agent that exists and one that does not look alike.
func TestPendingGrantsNothing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		counts := func() map[string]int {
			return map[string]int{"actor": count(t, w, "actor"), "membership": count(t, w, "membership"), "connection": count(t, w, "connection"),
				"credential": count(t, w, "credential WHERE kind <> 'enrolment_request'"), "session": count(t, w, "session")}
		}
		before, seq := counts(), head(t, w, 0)
		k := newDevice(1, "box-k")
		ask(t, w, k, askBody(k, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		d := newDevice(2, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}, "read", "write", "decide"))
		if after := counts(); len(after) != len(before) || after["actor"] != before["actor"] || after["membership"] != before["membership"] ||
			after["connection"] != before["connection"] || after["credential"] != before["credential"] || after["session"] != before["session"] {
			t.Errorf("a request changed rows: %v became %v", before, after)
		}
		if n := count(t, w, "actor WHERE handle = 'coord-1'"); n != 0 {
			t.Errorf("the request created coord-1")
		}
		if n := count(t, w, "credential WHERE kind = 'enrolment_request' AND actor_id IS NULL AND connection_id IS NULL"); n != 2 {
			t.Errorf("%d inert request credentials, want 2", n)
		}
		if n := count(t, w, "event WHERE workspace_id = 0 AND seq > ? AND type <> 'enrolment.requested'", seq); n != 0 {
			t.Errorf("%d events other than enrolment.requested", n)
		}
		if d.out.Interval != 5 || d.out.ExpiresAt != w.Clock.NowMs()+10*60*1000 || !strings.HasPrefix(d.out.RequestCode, "bt_r_cr_") ||
			len(d.out.UserCode) != 9 || d.out.VerificationURI != w.URL+"/approve" ||
			d.out.VerificationURIComplete != w.URL+"/approve?code="+url.QueryEscape(d.out.UserCode) {
			t.Errorf("enrolment.request answered %+v", d.out)
		}
		// The code is refused everywhere but its own operations.
		code := w.Token(d.out.RequestCode).From(d.addr)
		code.Call("ticket.list", apitest.P{"ws": apitest.PA}, nil).WantProblem(t, http.StatusUnauthorized, "unauthenticated")
		code.Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "coordinator"}, "install_id": d.install,
			"host_label": d.host, "client_version": "1.0.0"}).WantProblem(t, http.StatusUnauthorized, "unauthenticated")
		var st api.EnrolmentStatusOut
		poll(w, d).WantStatus(t, http.StatusOK).JSON(t, &st)
		if st.State != "pending" || st.Connection != "" {
			t.Errorf("status %+v", st)
		}
		p := pickup(w, d).WantProblem(t, http.StatusConflict, "request_closed")
		if p.Extra["state"] != "pending" {
			t.Errorf("pickup of a pending request: %+v", p)
		}
		if after := counts(); after["credential"] != before["credential"] || after["connection"] != before["connection"] {
			t.Errorf("a pending pickup changed rows: %v became %v", before, after)
		}
		w.Check(t)
	})
}

// TestApproveNeedsCreatorsAuthority: an approval needs the authority of
// what it creates (guard approve_authority). An admin of PA alone cannot
// approve a request for PA and PB as asked, but may narrow it to PA; a
// non-operator cannot approve a new agent, which an operator can. A
// member sees no request at all.
func TestApproveNeedsCreatorsAuthority(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		dev := w.Human("dev-1", apitest.Admin, apitest.PA)
		mem := w.Human("dev-2", apitest.Member, apitest.PA)
		both := map[string]string{apitest.PA: "implementer", apitest.PB: "implementer"}
		d := newDevice(3, "box-c")
		ask(t, w, d, askBody(d, "impl-1", false, both))
		mem.Call("enrolment.get", apitest.P{"id": d.out.Request.ID}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		// lead, a member of both, is responsible: only dev-1's authority
		// stands in the way.
		ticks := body{"confirm": []string{"new_address", "existing_agent"}, "responsible": "lead"}
		approve(t, dev, d, ticks).WantProblem(t, http.StatusForbidden, "access_required")
		if n := count(t, w, "connection WHERE host_label = 'box-c'"); n != 0 {
			t.Fatalf("a refused approval added %d connections", n)
		}
		narrowed := body{"confirm": []string{"new_address", "existing_agent"}, "workspaces": []map[string]string{{"workspace": apitest.PA, "role": "implementer"}},
			"responsible": "dev-1"}
		approve(t, dev, d, narrowed).WantStatus(t, http.StatusOK)

		// A new agent needs an operator.
		n := newDevice(4, "box-n")
		ask(t, w, n, askBody(n, "impl-9", true, map[string]string{apitest.PA: "implementer"}))
		newTick := body{"confirm": []string{"new_address", "new_agent"}, "responsible": "dev-1"}
		approve(t, dev, n, newTick).WantProblem(t, http.StatusForbidden, "access_required")
		if c := count(t, w, "actor WHERE handle = 'impl-9'"); c != 0 {
			t.Fatalf("a refused approval created impl-9")
		}
		var out api.EnrolmentApproveOut
		approve(t, w.Lead(), n, body{"confirm": []string{"new_address", "new_agent"}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.AgentCreated || out.MembersAdded != 1 {
			t.Errorf("the operator's approval: %+v", out)
		}
		w.Check(t)
	})
}

// TestNoTokenBeforePickup: an approval makes the agent, its membership and
// the connection in the approver's name, and no token, code or secret
// (guard token_at_pickup): its answer holds none, and the connection has no
// credential but the request's code, which names it from then on. The
// device's poll then says approved; its pickup, from where it asked,
// mints the connection token, which starts a session, and connection.enrolled
// names the request.
func TestNoTokenBeforePickup(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(5, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		r := approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		if strings.Contains(string(r.Body), "bt_") || len(r.Body) > 200 {
			t.Errorf("the approval's answer (%d bytes) %s", len(r.Body), r.Body)
		}
		var out api.EnrolmentApproveOut
		r.JSON(t, &out)
		mid := out.Connection.ID
		if n := count(t, w, "credential WHERE connection_id = ? AND kind <> 'enrolment_request'", mid); n != 0 {
			t.Fatalf("the approval issued %d credentials for the connection", n)
		}
		if n := count(t, w, "credential WHERE connection_id = ? AND kind = 'enrolment_request' AND actor_id = ?", mid, one[string](t, w, "SELECT id FROM actor WHERE handle = 'coord-1'")); n != 1 {
			t.Fatalf("the request's code does not name the connection and agent")
		}
		if got := one[string](t, w, "SELECT created_by FROM connection WHERE id = ?", mid); got != w.ActorID("lead") {
			t.Errorf("the connection was made by %s, not the approver", got)
		}
		var st api.EnrolmentStatusOut
		w.Clock.Advance(6 * time.Second)
		raw := poll(w, d).WantStatus(t, http.StatusOK)
		raw.JSON(t, &st)
		if st.State != "approved" || st.Connection != mid || len(raw.Body) > 200 {
			t.Errorf("status after approval: %s", raw.Body)
		}
		var enrolled api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &enrolled)
		if !strings.HasPrefix(enrolled.ConnectionToken, "bt_c_") || enrolled.Connection.ID != mid || enrolled.Connection.Agent != "coord-1" {
			t.Fatalf("pickup: %+v", enrolled)
		}
		evs := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'connection.enrolled' AND object_id = ?", mid)
		if !strings.Contains(evs, `"request":"`+d.out.Request.ID+`"`) {
			t.Errorf("connection.enrolled %s does not name the request", evs)
		}
		w.Token(enrolled.ConnectionToken).From(d.addr).Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "coordinator"},
			"install_id": d.install, "host_label": d.host, "client_version": "1.0.0"}).WantStatus(t, http.StatusCreated)
		if v := card(t, lead, d.out.Request.ID); v.State != "approved" || v.CollectedAt == 0 || v.Connection != mid || v.Granted == nil ||
			v.Granted.Responsible != "lead" || v.Decided == nil || v.Decided.By.Handle != "lead" {
			t.Errorf("card after pickup: %+v", v)
		}
		w.Check(t)
	})
}

// hooks counts the commands of an operation that reach the write lock.
type lockCounter struct{ n atomic.Int64 }

func (l *lockCounter) hooks(op string) *core.Hooks {
	return &core.Hooks{BeforeLock: func(o string) {
		if o == op {
			l.n.Add(1)
		}
	}}
}

// TestRequestThrottle: one address prefix gets 5 requests every 10
// minutes, then 429 rate_limited until the oldest leaves the window,
// recorded in the security-event stream (guard request_throttle); another
// prefix is not held back. A flood past the limit never reaches the write
// lock or SQLite's writer gate: the throttle runs before both (ruling
// R57).
func TestRequestThrottle(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var locks lockCounter
		w := realWorld(t, engine, apitest.WithHooks(locks.hooks("enrolment.request")))
		lead := w.Lead()
		send := func(addr string) *apitest.Response {
			d := &device{addr: addr, install: newInstall(), host: "box-t"}
			return w.Anonymous().From(addr).Call("enrolment.request", nil, askBody(d, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		}
		deny := func(r *apitest.Response) {
			var out api.EnrolmentRequestOut
			r.WantStatus(t, http.StatusCreated).JSON(t, &out)
			lead.Call("enrolment.deny", apitest.P{"id": out.Request.ID}, body{"reason": "Not one of ours"}).WantStatus(t, http.StatusOK)
		}
		// A decided request gives its place back (BAT-14), so the window
		// fills with three left pending and two the pending cap refuses
		// after the window took them.
		for i := 0; i < 3; i++ {
			send("10.201.0."+itoa(10+i)).WantStatus(t, http.StatusCreated)
		}
		for i := 3; i < 5; i++ {
			if p := send("10.201.0."+itoa(10+i)).WantProblem(t, http.StatusTooManyRequests, "rate_limited"); !strings.Contains(p.Detail, "already waiting") {
				t.Fatalf("the pending cap's refusal: %q", p.Detail)
			}
		}
		before := locks.n.Load()
		for i := 0; i < 20; i++ {
			r := send("10.201.0.99")
			p := r.WantProblem(t, http.StatusTooManyRequests, "rate_limited")
			if p.RetryAfterMs <= 0 || p.RetryAfterMs > 10*60*1000 {
				t.Fatalf("retry_after_ms %d", p.RetryAfterMs)
			}
			// When to ask again: Retry-After, and in words (R198).
			if got, want := r.Header.Get("Retry-After"), strconv.FormatInt((p.RetryAfterMs+999)/1000, 10); got != want {
				t.Fatalf("Retry-After %q, want %q", got, want)
			}
			at := time.UnixMilli(w.Clock.NowMs() + p.RetryAfterMs).UTC().Format("15:04:05")
			if want := "Ask again in 10 minutes, at " + at + " UTC."; !strings.Contains(p.Detail, "At most 5 enrolment requests") || p.Fix != want {
				t.Fatalf("the window's refusal: %q, fix %q, want %q", p.Detail, p.Fix, want)
			}
		}
		if n := locks.n.Load() - before; n != 0 {
			t.Errorf("%d throttled requests reached the write lock", n)
		}
		deny(send("10.202.0.10")) // another prefix
		w.Clock.Advance(10*time.Minute + time.Second)
		deny(send("10.201.0.11"))
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'rate_limited' AND address = '10.201.0.99'"); n == 0 {
			t.Errorf("the throttled requests were not recorded")
		}
		w.Check(t)
	})
}

// allTicks ticks every warning a card may show, so that a test refuses
// only on what it checks.
var allTicks = []string{"new_address", "label_in_use", "new_agent", "existing_agent", "binding_off", "decide", "propose", "provision"}

// TestApproveNeedsTicks (follow-up plan, ruling 4; R82e; finding r-05):
// decide, propose and provision each need their own tick to be granted,
// whatever the device asked for: an approval of read, write, decide,
// propose and provision with only the request's other ticks is 422
// confirmation_required needing the three; narrowed to read and write it
// needs none of them; with every tick, all five are granted. Guard
// scope_ticks.
func TestApproveNeedsTicks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		all := []string{"read", "write", "decide", "propose", "provision"}
		d := newDevice(82, "box-q")
		ask(t, w, d, askBody(d, "coord-8", true, map[string]string{apitest.PA: "coordinator"}, all...))
		p := approve(t, lead, d, body{"confirm": newTicks}).WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 3 || needed[0] != "decide" || needed[1] != "propose" || needed[2] != "provision" {
			t.Fatalf("needed %v, want [decide propose provision]", p.Extra["needed"])
		}
		for _, sc := range []string{"decide", "propose", "provision"} {
			p := approve(t, lead, d, body{"confirm": newTicks, "scopes": []string{"read", sc}}).
				WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
			if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != sc {
				t.Errorf("granting %s: needed %v", sc, p.Extra["needed"])
			}
		}
		approve(t, lead, d, body{"confirm": append(append([]string(nil), newTicks...), "decide", "propose", "provision")}).WantStatus(t, http.StatusOK)
		if v := card(t, lead, d.out.Request.ID); v.Granted == nil || strings.Join(v.Granted.Scopes, ",") != "decide,propose,provision,read,write" {
			t.Fatalf("granted %+v", v.Granted)
		}
		narrow := newDevice(83, "box-r")
		ask(t, w, narrow, askBody(narrow, "coord-9", true, map[string]string{apitest.PA: "coordinator"}, all...))
		approve(t, lead, narrow, body{"confirm": newTicks, "scopes": []string{"read", "write"}}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// flushed runs the security-event flush and counts the rows of code for
// the credential.
func flushed(t testing.TB, w *apitest.World, code, credential string) int {
	t.Helper()
	w.RunJob(t, "secevent.flush")
	return count(t, w, "security_event WHERE code = ? AND credential_id = ?", code, credential)
}

// requestCred is the credential id a device's request code names.
func requestCred(d *device) string {
	id, _ := auth.RequestCredentialID(d.out.RequestCode)
	return id
}

// TestPickupBound: an approved request's code is exchanged only from the
// install id and the address that asked (guard pickup_bound). A pickup from
// another install id, or from another /24 under the subnet binding, is 403
// connection_mismatch, recorded, and voids the code at once, so that the
// device's own pickup then gets 401 and no token is ever minted.
func TestPickupBound(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		tokens := func(d *device) int {
			return count(t, w, "credential c JOIN enrolment_request r ON r.connection_id = c.connection_id WHERE r.id = ? AND c.kind = 'connection_token'",
				d.out.Request.ID)
		}
		other := newDevice(10, "box-k")
		ask(t, w, other, askBody(other, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, other, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		w.Token(other.out.RequestCode).From(other.addr).Call("connection.enroll", nil, body{"install_id": newInstall(), "host_label": other.host, "client_version": "1.0.0"}).
			WantProblem(t, http.StatusForbidden, "connection_mismatch")
		pickup(w, other).WantProblem(t, http.StatusUnauthorized, "unauthenticated")
		if n := tokens(other); n != 0 {
			t.Errorf("a pickup from another install id minted %d connection tokens", n)
		}
		if n := flushed(t, w, "connection_mismatch", requestCred(other)); n == 0 {
			t.Errorf("the pickup from another install id was not recorded")
		}

		far := newDevice(11, "box-f")
		ask(t, w, far, askBody(far, "impl-7", true, map[string]string{apitest.PA: "implementer"}))
		approve(t, lead, far, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		w.Token(far.out.RequestCode).From("10.250.0.10").Call("connection.enroll", nil, body{"install_id": far.install, "host_label": far.host, "client_version": "1.0.0"}).
			WantProblem(t, http.StatusForbidden, "connection_mismatch")
		pickup(w, far).WantProblem(t, http.StatusUnauthorized, "unauthenticated")
		if n := tokens(far); n != 0 {
			t.Errorf("a pickup from another address minted %d connection tokens", n)
		}

		// From where it asked, a third request's pickup succeeds, from an
		// address next to its own under the subnet binding.
		near := newDevice(12, "box-n")
		ask(t, w, near, askBody(near, "impl-8", true, map[string]string{apitest.PA: "implementer"}))
		approve(t, lead, near, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		w.Token(near.out.RequestCode).From("10.200.12.77").Call("connection.enroll", nil, body{"install_id": near.install, "host_label": near.host, "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestApproveNeedsTheCode: an approval needs the code the device shows,
// typed (guard user_code_confirm): without it, or with another request's,
// it is 422 confirmation_required naming user_code, recorded, and changes
// nothing. The code finds its request through enrolment.list, case and
// hyphen ignored; a code naming no request is the 404 of an unknown one,
// and after 10 misses a web session is backed off.
func TestApproveNeedsTheCode(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d, e := newDevice(20, "box-k"), newDevice(21, "box-e")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		ask(t, w, e, askBody(e, "coord-2", true, map[string]string{apitest.PA: "coordinator"}))
		v := card(t, lead, d.out.Request.ID)
		without := lead.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, body{"expected_version": v.Version, "confirm": allTicks})
		p := without.WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "user_code" {
			t.Errorf("without the code: needed %v, want [user_code]", p.Extra["needed"])
		}
		lead.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, body{"expected_version": v.Version, "confirm": allTicks,
			"user_code": e.out.UserCode}).WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if n := count(t, w, "actor WHERE handle = 'coord-1'") + count(t, w, "connection WHERE host_label = 'box-k'"); n != 0 {
			t.Fatalf("a refused approval made %d rows", n)
		}
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'confirmation_required'"); n == 0 {
			t.Errorf("the approvals without the code were not recorded")
		}

		// The code finds the request, typed in lower case without the
		// hyphen; the list never shows a user code.
		typed := strings.ToLower(strings.ReplaceAll(d.out.UserCode, "-", ""))
		var found api.EnrolmentListOut
		r := lead.CallQuery("enrolment.list", nil, url.Values{"user_code": {typed}}, nil).WantStatus(t, http.StatusOK)
		r.JSON(t, &found)
		if len(found.Requests) != 1 || found.Requests[0].ID != d.out.Request.ID || strings.Contains(string(r.Body), d.out.UserCode[:4]) {
			t.Errorf("enrolment.list?user_code=%s: %s", typed, r.Body)
		}
		// Ten misses are free, then the session is backed off; the wrong
		// code sent to enrolment.approve above was the first (finding r-31).
		for i := 0; i < 9; i++ {
			lead.CallQuery("enrolment.list", nil, url.Values{"user_code": {"BBBB-BBBB"}}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		}
		lead.CallQuery("enrolment.list", nil, url.Values{"user_code": {typed}}, nil).WantProblem(t, http.StatusTooManyRequests, "rate_limited")
		w.Clock.Advance(2 * time.Second)

		var out api.EnrolmentApproveOut
		approve(t, lead, d, body{"confirm": newTicks, "user_code": typed}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if !out.AgentCreated || out.Connection.ID == "" {
			t.Errorf("the approval with the typed code: %+v", out)
		}
		w.Check(t)
	})
}

// TestLabelInUseFlagged: a host label a live connection already uses is
// flagged on the card and needs the label_in_use tick (guard
// label_in_use); a fresh label is not flagged.
func TestLabelInUseFlagged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		d := newDevice(30, "box-a")
		ask(t, w, d, askBody(d, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		if v := card(t, lead, d.out.Request.ID); !v.LabelInUse || v.HostLabel != "box-a" {
			t.Errorf("the card of a request labelled box-a: label_in_use %v", v.LabelInUse)
		}
		p := approve(t, lead, d, body{"confirm": []string{"new_address", "existing_agent"}}).
			WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "label_in_use" {
			t.Errorf("needed %v, want [label_in_use]", p.Extra["needed"])
		}
		approve(t, lead, d, body{"confirm": []string{"new_address", "existing_agent", "label_in_use"}}).WantStatus(t, http.StatusOK)

		fresh := newDevice(31, "box-z")
		ask(t, w, fresh, askBody(fresh, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		if v := card(t, lead, fresh.out.Request.ID); v.LabelInUse {
			t.Errorf("box-z is flagged as in use")
		}
		approve(t, lead, fresh, body{"confirm": []string{"new_address", "existing_agent"}}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestNewAddressNeedsTick: a request from an address prefix never seen
// before (no connection's or session's use, no recent sign-in) says so on its
// card and needs the new_address tick (guard new_address); one from the
// /24 an agent's connection works from does not.
func TestNewAddressNeedsTick(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		seen := &device{addr: strings.TrimSuffix(a.Addr, ".10") + ".77", install: newInstall(), host: "box-s"}
		ask(t, w, seen, askBody(seen, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		if v := card(t, lead, seen.out.Request.ID); !v.AddressSeen || v.ClientAddress != seen.addr {
			t.Errorf("a request from %s, next to the agent's %s: address_seen %v, client_address %s", seen.addr, a.Addr, v.AddressSeen, v.ClientAddress)
		}
		approve(t, lead, seen, body{"confirm": []string{"existing_agent"}}).WantStatus(t, http.StatusOK)

		unseen := newDevice(40, "box-u")
		ask(t, w, unseen, askBody(unseen, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		if v := card(t, lead, unseen.out.Request.ID); v.AddressSeen {
			t.Errorf("a request from the unseen %s is marked seen", unseen.addr)
		}
		p := approve(t, lead, unseen, body{"confirm": []string{"existing_agent"}}).WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "new_address" {
			t.Errorf("needed %v, want [new_address]", p.Extra["needed"])
		}
		approve(t, lead, unseen, body{"confirm": []string{"existing_agent", "new_address"}}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestPendingCap: at most 3 requests from one address prefix wait for a
// human at once, and 50 from every address together, the last 10 of them
// kept for addresses seen before (finding r-10); past any, 429
// rate_limited until one is decided or expires (guards pending_cap and
// pending_reserve).
func TestPendingCap(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		send := func(addr string) *apitest.Response {
			d := &device{addr: addr, install: newInstall(), host: "box-p"}
			return w.Anonymous().From(addr).Call("enrolment.request", nil, askBody(d, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		}
		var first api.EnrolmentRequestOut
		send("10.220.0.10").WantStatus(t, http.StatusCreated).JSON(t, &first)
		send("10.220.0.11").WantStatus(t, http.StatusCreated)
		send("10.220.0.12").WantStatus(t, http.StatusCreated)
		p := send("10.220.0.13").WantProblem(t, http.StatusTooManyRequests, "rate_limited")
		if p.RetryAfterMs <= 0 || p.RetryAfterMs > 10*60*1000 {
			t.Errorf("retry_after_ms %d", p.RetryAfterMs)
		}
		lead.Call("enrolment.deny", apitest.P{"id": first.Request.ID}, body{"reason": "Not one of ours"}).WantStatus(t, http.StatusOK)
		send("10.220.0.14").WantStatus(t, http.StatusCreated)
		// 37 more, one from each of 37 unseen prefixes, make 40 waiting: the
		// last 10 places are kept for addresses seen before.
		for i := 0; i < 37; i++ {
			send("10.221."+strconv.Itoa(i)+".10").WantStatus(t, http.StatusCreated)
		}
		p = send("10.222.0.10").WantProblem(t, http.StatusTooManyRequests, "rate_limited")
		if !strings.Contains(p.Detail, "kept for addresses seen before") {
			t.Errorf("the 41st, unseen: %q", p.Detail)
		}
		// Four agents' connections make their /24s seen; 10 requests from
		// them make 50 waiting, and the 51st is refused.
		var seen []string
		for i, h := range []string{"impl-1", "impl-2", "impl-3", "impl-4"} {
			a := w.Agent(h, "box-s"+strconv.Itoa(i), "implementer")
			a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
			seen = append(seen, strings.TrimSuffix(a.Addr, ".10"))
		}
		for i := 0; i < 10; i++ {
			send(seen[i/3]+"."+strconv.Itoa(70+i)).WantStatus(t, http.StatusCreated)
		}
		p = send(seen[3]+".99").WantProblem(t, http.StatusTooManyRequests, "rate_limited")
		if !strings.Contains(p.Detail, "at most 50 may wait") {
			t.Errorf("the 51st: %q", p.Detail)
		}
		if n := count(t, w, "enrolment_request WHERE state = 'pending'"); n != 50 {
			t.Errorf("%d requests pending, want 50", n)
		}
		// Once they expire, a request is taken again.
		w.Clock.Advance(10*time.Minute + time.Second)
		send("10.222.0.10").WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestPollInterval: a request is polled once per interval; an early poll
// is 429 rate_limited, recorded, and makes the interval 5 s longer for
// every later poll (RFC 8628's slow_down; guard poll_interval).
func TestPollInterval(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		d := newDevice(50, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		var st api.EnrolmentStatusOut
		r := poll(w, d).WantStatus(t, http.StatusOK)
		r.JSON(t, &st)
		if st.State != "pending" || st.Interval != 5 || len(r.Body) > 100 {
			t.Errorf("the first poll: %s", r.Body)
		}
		w.Clock.Advance(time.Second)
		if p := poll(w, d).WantProblem(t, http.StatusTooManyRequests, "rate_limited"); p.RetryAfterMs != 10000 {
			t.Errorf("an early poll: retry_after_ms %d, want 10000", p.RetryAfterMs)
		}
		w.Clock.Advance(10 * time.Second)
		poll(w, d).WantStatus(t, http.StatusOK).JSON(t, &st)
		if st.Interval != 10 {
			t.Errorf("the interval after an early poll is %d s, want 10", st.Interval)
		}
		w.Clock.Advance(6 * time.Second)
		poll(w, d).WantProblem(t, http.StatusTooManyRequests, "rate_limited")
		if n := flushed(t, w, "rate_limited", requestCred(d)); n == 0 {
			t.Errorf("the early polls were not recorded")
		}
	})
}

// TestRequestCodeSingleUse: a request code is exchanged for its connection
// token once (guard request_single_use): afterwards both the pickup and a
// poll get 401, and its user code names no request.
func TestRequestCodeSingleUse(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(60, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		approve(t, lead, d, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		pickup(w, d).WantStatus(t, http.StatusCreated)
		pickup(w, d).WantProblem(t, http.StatusUnauthorized, "unauthenticated")
		w.Clock.Advance(6 * time.Second)
		poll(w, d).WantProblem(t, http.StatusUnauthorized, "unauthenticated")
		lead.CallQuery("enrolment.list", nil, url.Values{"user_code": {d.out.UserCode}}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		if n := count(t, w, "credential c JOIN enrolment_request r ON r.connection_id = c.connection_id WHERE r.id = ? AND c.kind = 'connection_token'",
			d.out.Request.ID); n != 1 {
			t.Errorf("%d connection tokens for the request's connection, want 1", n)
		}
		w.Check(t)
	})
}

// TestApproveOnce: a request is decided once (guard approve_once): a
// second approval of an approved request, and a denial of it, are 409
// request_closed, as is approving a denied one; one connection names it.
func TestApproveOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		d := newDevice(70, "box-k")
		ask(t, w, d, askBody(d, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		ticks := body{"confirm": []string{"new_address", "existing_agent"}}
		approve(t, lead, d, ticks).WantStatus(t, http.StatusOK)
		if p := approve(t, lead, d, ticks).WantProblem(t, http.StatusConflict, "request_closed"); p.Extra["state"] != "approved" {
			t.Errorf("approving again: state %v", p.Extra["state"])
		}
		lead.Call("enrolment.deny", apitest.P{"id": d.out.Request.ID}, body{"reason": "Changed my mind"}).
			WantProblem(t, http.StatusConflict, "request_closed")
		if n := count(t, w, "connection WHERE request_id = ?", d.out.Request.ID); n != 1 {
			t.Errorf("%d connections name the request, want 1", n)
		}
		denied := newDevice(71, "box-d")
		ask(t, w, denied, askBody(denied, "impl-1", false, map[string]string{apitest.PA: "implementer"}))
		lead.Call("enrolment.deny", apitest.P{"id": denied.out.Request.ID}, body{"reason": "Not one of ours"}).WantStatus(t, http.StatusOK)
		if p := approve(t, lead, denied, ticks).WantProblem(t, http.StatusConflict, "request_closed"); p.Extra["state"] != "denied" {
			t.Errorf("approving a denied request: state %v", p.Extra["state"])
		}
		w.Clock.Advance(6 * time.Second)
		p := poll(w, denied).WantProblem(t, http.StatusForbidden, "enrolment_denied")
		// The device is told the reason, and that a human denied it, never
		// which (finding r-27).
		if p.Extra["reason"] != "Not one of ours" || p.WhoCan == nil || len(p.WhoCan.Actors) != 0 || strings.Contains(p.Detail, "lead") {
			t.Errorf("the denied request's poll: %+v", p)
		}
		w.Check(t)
	})
}

// TestRequestExpires: a request is open 10 minutes by the server's clock
// (guard request_expiry): then its poll, its approval and its pickup are
// 409 request_closed, and it lists as expired. An approved request's code
// is exchanged until the later of its expiry and 2 minutes after the
// approval.
func TestRequestExpires(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(80, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		w.Clock.Advance(10 * time.Minute)
		if p := poll(w, d).WantProblem(t, http.StatusConflict, "request_closed"); p.Extra["state"] != "expired" {
			t.Errorf("an expired request's poll: state %v", p.Extra["state"])
		}
		approve(t, lead, d, body{"confirm": newTicks}).WantProblem(t, http.StatusConflict, "request_closed")
		pickup(w, d).WantProblem(t, http.StatusConflict, "request_closed")
		if v := card(t, lead, d.out.Request.ID); v.State != "expired" {
			t.Errorf("the card says %s", v.State)
		}
		var list api.EnrolmentListOut
		lead.Call("enrolment.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 0 {
			t.Errorf("%d pending requests listed, want 0", list.Total)
		}
		lead.CallQuery("enrolment.list", nil, url.Values{"state": {"expired"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 1 || list.Requests[0].ID != d.out.Request.ID || list.Requests[0].State != "expired" {
			t.Errorf("expired requests: %+v", list)
		}

		// Approved a minute before its expiry, a request's code is picked
		// up until 2 minutes after the approval.
		late := newDevice(81, "box-l")
		ask(t, w, late, askBody(late, "coord-2", true, map[string]string{apitest.PA: "coordinator"}))
		w.Clock.Advance(9 * time.Minute)
		approve(t, lead, late, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		w.Clock.Advance(2*time.Minute + time.Second)
		pickup(w, late).WantProblem(t, http.StatusConflict, "request_closed")
		poll(w, late).WantProblem(t, http.StatusConflict, "request_closed")

		inTime := newDevice(82, "box-t")
		ask(t, w, inTime, askBody(inTime, "coord-3", true, map[string]string{apitest.PA: "coordinator"}))
		w.Clock.Advance(9 * time.Minute)
		approve(t, lead, inTime, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		w.Clock.Advance(119 * time.Second)
		pickup(w, inTime).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestApproveOnlyNarrows: an approval may only narrow what was asked
// (guard not_narrowing): another workspace, another scope or a looser
// binding is 422 not_narrowing, recorded; fewer scopes, a tighter binding
// and another role are taken, and the connection and membership have them.
func TestApproveOnlyNarrows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(90, "box-k")
		ask(t, w, d, askBody(d, "coord-1", true, map[string]string{apitest.PA: "implementer"}))
		for _, c := range []struct {
			field string
			extra body
		}{
			{"workspaces", body{"workspaces": []map[string]string{{"workspace": apitest.PA, "role": "implementer"}, {"workspace": apitest.PB, "role": "implementer"}}}},
			{"scopes", body{"scopes": []string{"read", "write", "decide"}}},
			{"address_binding", body{"address_binding": "off"}},
		} {
			b := body{"confirm": allTicks}
			for k, v := range c.extra {
				b[k] = v
			}
			p := approve(t, lead, d, b).WantProblem(t, http.StatusUnprocessableEntity, "not_narrowing")
			if p.Field != c.field {
				t.Errorf("widening %s: field %q", c.field, p.Field)
			}
		}
		if n := count(t, w, "actor WHERE handle = 'coord-1'"); n != 0 {
			t.Fatalf("a widening approval created coord-1")
		}
		var out api.EnrolmentApproveOut
		approve(t, lead, d, body{"confirm": newTicks, "scopes": []string{"read"}, "address_binding": "exact",
			"workspaces": []map[string]string{{"workspace": apitest.PA, "role": "reviewer"}}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if got := one[string](t, w, "SELECT scopes FROM connection WHERE id = ?", out.Connection.ID); got != `["read"]` {
			t.Errorf("the connection's scopes are %s", got)
		}
		if got := one[string](t, w, "SELECT address_binding FROM connection WHERE id = ?", out.Connection.ID); got != "exact" {
			t.Errorf("the connection's binding is %s", got)
		}
		if got := one[string](t, w, "SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id WHERE p.handle = 'coord-1'"); got != `["reviewer"]` {
			t.Errorf("coord-1's roles are %s", got)
		}
		w.RunJob(t, "secevent.flush")
		if n := count(t, w, "security_event WHERE code = 'not_narrowing'"); n == 0 {
			t.Errorf("the widening approvals were not recorded")
		}
		w.Check(t)
	})
}

// TestRequestNewFlagMismatch: a request's new-agent flag must agree with
// what exists when it is approved (ruling R54; guard request_new_flag).
// The card says which case applies; a new agent whose handle is taken is
// 409 agent_exists, and an existing agent that does not exist the 404 of
// an unknown one, never resolved silently.
func TestRequestNewFlagMismatch(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		taken := newDevice(100, "box-k")
		ask(t, w, taken, askBody(taken, "impl-1", true, map[string]string{apitest.PA: "implementer"}))
		if v := card(t, lead, taken.out.Request.ID); !v.NewAgent || !v.AgentExists {
			t.Errorf("the card of a new impl-1: new_agent %v, agent_exists %v", v.NewAgent, v.AgentExists)
		}
		approve(t, lead, taken, body{"confirm": allTicks}).WantProblem(t, http.StatusConflict, "agent_exists")
		if n := count(t, w, "connection WHERE host_label = 'box-k'"); n != 0 {
			t.Errorf("approving a new impl-1 added a connection to the existing one")
		}

		missing := newDevice(101, "box-g")
		ask(t, w, missing, askBody(missing, "ghost-1", false, map[string]string{apitest.PA: "implementer"}))
		if v := card(t, lead, missing.out.Request.ID); v.NewAgent || v.AgentExists {
			t.Errorf("the card of an existing ghost-1: new_agent %v, agent_exists %v", v.NewAgent, v.AgentExists)
		}
		approve(t, lead, missing, body{"confirm": allTicks}).WantProblem(t, http.StatusNotFound, "not_found")
		if n := count(t, w, "actor WHERE handle = 'ghost-1'"); n != 0 {
			t.Errorf("approving an existing ghost-1 created it")
		}
		w.Check(t)
	})
}

// TestEnrolmentChecksCatchRows: the enrolment requests' rows-against-events
// checks (follow-up plan, section 3) hold on requests made, approved and
// denied through the operations, and fail on a row written behind their
// back: a request without enrolment.requested, a decision without its
// event, and an approved request whose connection does not name it.
func TestEnrolmentChecksCatchRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		ok, no, open, open2 := newDevice(120, "box-o"), newDevice(121, "box-n"), newDevice(122, "box-p"), newDevice(123, "box-q")
		ask(t, w, ok, askBody(ok, "coord-1", true, map[string]string{apitest.PA: "coordinator"}))
		ask(t, w, no, askBody(no, "coord-2", true, map[string]string{apitest.PA: "coordinator"}))
		ask(t, w, open, askBody(open, "coord-3", true, map[string]string{apitest.PA: "coordinator"}))
		ask(t, w, open2, askBody(open2, "coord-4", true, map[string]string{apitest.PA: "coordinator"}))
		var out api.EnrolmentApproveOut
		approve(t, lead, ok, body{"confirm": newTicks}).WantStatus(t, http.StatusOK).JSON(t, &out)
		lead.Call("enrolment.deny", apitest.P{"id": no.out.Request.ID}, body{"reason": "Not one of ours"}).WantStatus(t, http.StatusOK)
		var checks []check.Check
		for _, m := range w.App.Modules {
			if m.Name == "identity" {
				checks = m.Checks
			}
		}
		ctx := context.Background()
		for _, c := range checks {
			if err := c.Run(ctx, w.Store().R); err != nil {
				t.Fatalf("check %q fails on the real world: %v", c.Name, err)
			}
		}
		// A copy of a request under a new id, with no event; a request
		// approved and another denied without theirs; and the approved
		// request's connection no longer naming it.
		exec(t, w, `INSERT INTO enrolment_request (id, user_code, credential_id, install_id, host_label, client_address, client_version,
			requested, state, expires_at, created_at, created_by, updated_at, updated_by)
			SELECT ?, 'BBBBBBBB', credential_id, install_id, host_label, client_address, client_version, requested, state, expires_at,
			created_at, created_by, updated_at, updated_by FROM enrolment_request WHERE id = ?`, clock.NewID("er"), open.out.Request.ID)
		exec(t, w, "UPDATE enrolment_request SET state = 'approved' WHERE id = ?", open.out.Request.ID)
		exec(t, w, "UPDATE enrolment_request SET state = 'denied' WHERE id = ?", open2.out.Request.ID)
		exec(t, w, "UPDATE connection SET request_id = NULL WHERE id = ?", out.Connection.ID)
		want := map[string]bool{
			"an enrolment request without its enrolment.requested":            true,
			"an approved enrolment request without its enrolment.approved":    true,
			"a denied enrolment request without its enrolment.denied":         true,
			"an approved enrolment request whose connection does not name it": true,
		}
		for _, c := range checks {
			if want[c.Name] && c.Run(ctx, w.Store().R) == nil {
				t.Errorf("check %q passes a row written without its event", c.Name)
			}
			delete(want, c.Name)
		}
		for name := range want {
			t.Errorf("no check %q", name)
		}
	})
}
