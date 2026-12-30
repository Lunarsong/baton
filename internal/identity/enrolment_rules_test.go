package identity_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/config"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRequestShape (findings r-25, r-26): a request naming a workspace
// twice, or whose note holds a control character or a bidi override, is
// 400 validation_failed, and stores nothing; tabs and newlines are plain
// text. An approval naming a workspace twice is refused the same way.
// Guard request_shape.
func TestRequestShape(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(83, "box-d")
		twice := askBody(d, "dup-1", true, nil)
		twice["workspaces"] = []map[string]string{{"workspace": apitest.PA, "role": "implementer"}, {"workspace": apitest.PA, "role": "reviewer"}}
		p := w.Anonymous().From(d.addr).Call("enrolment.request", nil, twice).WantProblem(t, http.StatusBadRequest, "validation_failed")
		if p.Field != "workspaces" {
			t.Errorf("field %q", p.Field)
		}
		for i, note := range []string{"Approve me \u202egnp.exe\u202c", "Ring \u0007", "Next line \u0085", "Isolate \u2066x\u2069"} {
			b := askBody(newDevice(84+i, "box-e"), "bidi-1", true, map[string]string{apitest.PA: "implementer"})
			b["note"] = note
			p := w.Anonymous().From("10.200."+itoa(84+i)+".10").Call("enrolment.request", nil, b).WantProblem(t, http.StatusBadRequest, "validation_failed")
			if p.Field != "note" {
				t.Errorf("note %q: field %q", note, p.Field)
			}
		}
		if n := count(t, w, "enrolment_request"); n != 0 {
			t.Fatalf("%d requests stored", n)
		}
		ok := newDevice(90, "box-f")
		b := askBody(ok, "plain-1", true, map[string]string{apitest.PA: "implementer"})
		b["note"] = "Line one\n\tand an indented line two."
		ask(t, w, ok, b)
		if v := card(t, lead, ok.out.Request.ID); v.Note != "Line one\n\tand an indented line two." {
			t.Errorf("the note reads %q", v.Note)
		}
		approve(t, lead, ok, body{"confirm": newTicks, "workspaces": []map[string]string{{"workspace": apitest.PA, "role": "implementer"},
			{"workspace": apitest.PA, "role": "reviewer"}}}).WantProblem(t, http.StatusBadRequest, "validation_failed")
		w.Check(t)
	})
}

// TestDenialNamesNoAdmin (finding r-27): a denied request's device, which
// holds no credential, is told a human denied it, never which: the
// detail names no admin and who_can lists no actor. Guard
// denier_unnamed.
func TestDenialNamesNoAdmin(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(85, "box-g")
		ask(t, w, d, askBody(d, "deny-1", true, map[string]string{apitest.PA: "implementer"}))
		lead.Call("enrolment.deny", apitest.P{"id": d.out.Request.ID}, body{"reason": "Not one of ours"}).WantStatus(t, http.StatusOK)
		w.Advance(6 * time.Second) // past the poll interval
		p := poll(w, d).WantProblem(t, http.StatusForbidden, "enrolment_denied")
		if strings.Contains(p.Detail, apitest.LeadHandle) || !strings.HasPrefix(p.Detail, "A human denied") || p.WhoCan == nil || len(p.WhoCan.Actors) != 0 {
			t.Errorf("the denial: %q, who_can %+v", p.Detail, p.WhoCan)
		}
		w.Check(t)
	})
}

// TestPickupBindingOff (finding r-28): a request approved with the binding
// off frees the connection's token from any address, not the pickup: the
// request code is exchanged only from the subnet that asked. From another
// /24 it is 403 connection_mismatch and void; from the same /24 it is taken.
// Guard pickup_subnet.
func TestPickupBindingOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		ticks := append(append([]string(nil), newTicks...), "binding_off")
		far := newDevice(86, "box-h")
		b := askBody(far, "off-1", true, map[string]string{apitest.PA: "implementer"})
		b["address_binding"] = "off"
		ask(t, w, far, b)
		approve(t, lead, far, body{"confirm": ticks}).WantStatus(t, http.StatusOK)
		w.Token(far.out.RequestCode).From("172.16.99.10").Call("connection.enroll", nil, body{"install_id": far.install, "host_label": far.host, "client_version": "1.0.0"}).
			WantProblem(t, http.StatusForbidden, "connection_mismatch")

		near := newDevice(87, "box-i")
		b = askBody(near, "off-2", true, map[string]string{apitest.PA: "implementer"})
		b["address_binding"] = "off"
		ask(t, w, near, b)
		approve(t, lead, near, body{"confirm": ticks}).WantStatus(t, http.StatusOK)
		w.Token(near.out.RequestCode).From("10.200.87.99").Call("connection.enroll", nil, body{"install_id": near.install, "host_label": near.host, "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestWrongCodeCountsBesideAClear: a poll with a wrong code that comes while
// the database file is cleared after a redaction, for longer than a read may
// take, is refused after it as at any other time, and counts.
func TestWrongCodeCountsBesideAClear(t *testing.T) {
	t.Run(string(store.SQLite), func(t *testing.T) {
		const limit, hold = time.Second, 2500 * time.Millisecond
		w := realWorld(t, store.SQLite, apitest.WithConfig(func(c *config.Config) { c.ReadTimeout = limit }))
		d := newDevice(89, "box-k")
		ask(t, w, d, askBody(d, "wrong-1", true, map[string]string{apitest.PA: "implementer"}))
		held, cleared := make(chan struct{}), make(chan error, 1)
		go func() {
			_, err := w.Store().Clear(t.Context(), false, func(context.Context, store.Queryer) error {
				close(held)
				time.Sleep(hold)
				return nil
			})
			cleared <- err
		}()
		<-held
		i := strings.LastIndexByte(d.out.RequestCode, '_') + 1
		wrong := d.out.RequestCode[:i] + strings.Repeat("0", len(d.out.RequestCode)-i)
		w.Token(wrong).From(d.addr).Call("enrolment.status", nil, nil).WantProblem(t, http.StatusUnauthorized, "unauthenticated")
		if err := <-cleared; err != nil {
			t.Fatal(err)
		}
		if n := count(t, w, "credential WHERE failed_attempts = 1"); n != 1 {
			t.Errorf("%d codes count a wrong secret, want 1", n)
		}
	})
}

// TestApproveVoidRequest (finding r-29): a request whose code is void
// (wrong secrets past the limit) can never be picked up, so approving it
// is 409 request_closed (state void), with no connection added. Guard
// approve_void.
func TestApproveVoidRequest(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(88, "box-j")
		ask(t, w, d, askBody(d, "void-1", true, map[string]string{apitest.PA: "implementer"}))
		real := d.out.RequestCode
		wrong := real[:len(real)-4] + "zzzz"
		if wrong == real {
			wrong = real[:len(real)-4] + "yyyy"
		}
		for i := 0; i < 6; i++ {
			w.Token(wrong).From(d.addr).Call("enrolment.status", nil, nil)
		}
		p := approve(t, lead, d, body{"confirm": newTicks}).WantProblem(t, http.StatusConflict, "request_closed")
		if p.Extra["state"] != "void" {
			t.Errorf("state %v", p.Extra["state"])
		}
		if n := count(t, w, "connection WHERE request_id = ?", d.out.Request.ID); n != 0 {
			t.Errorf("%d connections", n)
		}
		w.Check(t)
	})
}

// TestApproveCountsWrongCodes (finding r-31): a wrong user code sent to
// enrolment.approve counts against the web session, as a miss on
// enrolment.get does: after 10, the session is backed off (429
// rate_limited) even with the right code. Guard approve_code_miss.
func TestApproveCountsWrongCodes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(89, "box-k")
		ask(t, w, d, askBody(d, "miss-1", true, map[string]string{apitest.PA: "implementer"}))
		v := card(t, lead, d.out.Request.ID)
		wrong := "BBBB-BBBB"
		if wrong == d.out.UserCode {
			wrong = "CCCC-CCCC"
		}
		for i := 0; i < 10; i++ {
			lead.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, body{"expected_version": v.Version, "user_code": wrong, "confirm": newTicks}).
				WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		}
		lead.Call("enrolment.approve", apitest.P{"id": d.out.Request.ID}, body{"expected_version": v.Version, "user_code": d.out.UserCode, "confirm": newTicks}).
			WantProblem(t, http.StatusTooManyRequests, "rate_limited")
	})
}

// TestCardScope (finding r-13): a request's card tells an admin only what
// it may see. bob, admin of PB alone, reads the same card for a request
// naming impl-1 (an agent of PA only, on box-a) as for one naming a handle
// nobody holds: agent_exists false, agent_unknown true, no connections, and
// box-a's label not in use. An operator sees the agent and its connection. An
// agent of PA and PB shows bob its PB connection and counts the PA one. A
// human's handle never reads as an existing agent. Guard card_scope.
func TestCardScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-1", "box-a", "implementer")
		w.Agent("impl-2", "box-q", "implementer") // PA only
		w.Agent("impl-2", "box-p", "implementer", apitest.OnWorkspaces(apitest.PB))
		bob := w.Human("bob", apitest.Admin, apitest.PB)
		req := func(n int, host, agent string) string {
			d := newDevice(n, host)
			ask(t, w, d, askBody(d, agent, false, map[string]string{apitest.PB: "implementer"}))
			return d.out.Request.ID
		}
		hidden, nobody := req(91, "box-a", "impl-1"), req(92, "box-a", "nobody-here")
		for _, id := range []string{hidden, nobody} {
			v := card(t, bob, id)
			if v.AgentExists || !v.AgentUnknown || len(v.AgentConnections) != 0 || v.AgentConnectionsCount != 0 || v.LabelInUse {
				t.Errorf("bob's card of %s: exists %v, unknown %v, connections %+v (%d), label_in_use %v", v.Agent, v.AgentExists, v.AgentUnknown,
					v.AgentConnections, v.AgentConnectionsCount, v.LabelInUse)
			}
		}
		if v := card(t, lead, hidden); !v.AgentExists || v.AgentUnknown || len(v.AgentConnections) != 1 || !v.LabelInUse {
			t.Errorf("the operator's card: %+v", v)
		}
		both := card(t, bob, req(93, "box-z", "impl-2"))
		if !both.AgentExists || len(both.AgentConnections) != 1 || both.AgentConnections[0].HostLabel != "box-p" || both.AgentConnectionsCount != 2 {
			t.Errorf("bob's card of impl-2: connections %+v, count %d", both.AgentConnections, both.AgentConnectionsCount)
		}
		if v := card(t, lead, req(94, "box-y", "lead")); v.AgentExists {
			t.Errorf("a human's handle reads as an existing agent")
		}
		w.Check(t)
	})
}

// TestForwardedAddressMarked (finding r-11): served with the default
// loopback trust (no --trusted-proxy), a request whose address a local
// process names in X-Forwarded-For is marked: the card gives the peer that
// named it (client_address_via) and reads the address as unseen, even one
// in a /24 an agent's connection works from, so approving needs the
// new_address tick. Its throttles count the peer, not the addresses it
// names: rotating them is no way past the window. Guard mark_via (the HTTP
// layer's).
func TestForwardedAddressMarked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine, apitest.ImplicitProxyTrust())
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		a.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		spoof := &device{addr: strings.TrimSuffix(a.Addr, ".10") + ".99", install: newInstall(), host: "box-s"}
		ask(t, w, spoof, askBody(spoof, "spy-1", true, map[string]string{apitest.PA: "implementer"}))
		v := card(t, lead, spoof.out.Request.ID)
		if v.ClientAddress != spoof.addr || v.ClientAddressVia == "" || v.AddressSeen {
			t.Errorf("the card: client_address %s via %q, address_seen %v", v.ClientAddress, v.ClientAddressVia, v.AddressSeen)
		}
		p := approve(t, lead, spoof, body{"confirm": []string{"new_agent"}}).WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "new_address" {
			t.Errorf("needed %v, want [new_address]", p.Extra["needed"])
		}
		// Four more from four other /24s fill the peer's window of five.
		for i := 0; i < 4; i++ {
			d := newDevice(100+i, "box-r")
			r := w.Anonymous().From(d.addr).Call("enrolment.request", nil, askBody(d, "spy-2", true, map[string]string{apitest.PA: "implementer"}))
			if r.Status != http.StatusCreated && r.Status != http.StatusTooManyRequests {
				t.Fatalf("request %d: %d %s", i, r.Status, r.Body)
			}
		}
		d := newDevice(110, "box-r")
		w.Anonymous().From(d.addr).Call("enrolment.request", nil, askBody(d, "spy-3", true, map[string]string{apitest.PA: "implementer"})).
			WantProblem(t, http.StatusTooManyRequests, "rate_limited")
	})
}

// TestRequestThrottleIPv6 (finding r-10): the enrolment throttles count an
// IPv6 address by its /48, so one client cannot rotate through the /64s it
// holds past the window. Guard throttle_48.
func TestRequestThrottleIPv6(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		send := func(addr string) *apitest.Response {
			d := &device{addr: addr, install: newInstall(), host: "box-6"}
			return w.Anonymous().From(addr).Call("enrolment.request", nil, askBody(d, "impl-6", false, map[string]string{apitest.PA: "implementer"}))
		}
		// Three left waiting, then two the pending cap refuses, each from
		// another /64 of one /48, fill the window: a decided request would
		// give its place back (BAT-14).
		for i := 0; i < 5; i++ {
			r := send("2001:db8:77:" + itoa(i+1) + "::10")
			if i < 3 {
				r.WantStatus(t, http.StatusCreated)
			} else if p := r.WantProblem(t, http.StatusTooManyRequests, "rate_limited"); !strings.Contains(p.Detail, "already waiting") {
				t.Fatalf("the pending cap's refusal: %q", p.Detail)
			}
		}
		if p := send("2001:db8:77:99::10").WantProblem(t, http.StatusTooManyRequests, "rate_limited"); !strings.Contains(p.Detail, "At most 5") {
			t.Fatalf("the window's refusal: %q", p.Detail)
		}
		send("2001:db8:78:1::10").WantStatus(t, http.StatusCreated) // another /48
	})
}

// TestRequestSweep (finding r-12): an anonymous request's note stays out of
// the chained enrolment.requested; a request that expired undecided is
// still listed as expired for a day, then the sweep deletes it and its
// request code, as bookkeeping, and every check still passes. A denied
// request, a human's record, stays. enrolment.list pages the rest. Guard
// request_sweep.
func TestRequestSweep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		d := newDevice(120, "box-n")
		b := askBody(d, "note-1", true, map[string]string{apitest.PA: "implementer"})
		b["note"] = "Anonymous words, kept out of the chain."
		ask(t, w, d, b)
		ev := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'enrolment.requested' AND object_id = ?", d.out.Request.ID)
		if strings.Contains(ev, "Anonymous words") {
			t.Errorf("enrolment.requested holds the note: %s", ev)
		}
		kept := newDevice(121, "box-o")
		ask(t, w, kept, askBody(kept, "note-2", true, map[string]string{apitest.PA: "implementer"}))
		lead.Call("enrolment.deny", apitest.P{"id": kept.out.Request.ID}, body{"reason": "Not ours"}).WantStatus(t, http.StatusOK)
		for i := 0; i < 3; i++ {
			e := newDevice(122+i, "box-p")
			ask(t, w, e, askBody(e, "note-3", true, map[string]string{apitest.PA: "implementer"}))
		}
		w.Clock.Advance(11 * time.Minute)
		var l struct {
			Requests   []struct{ ID string } `json:"requests"`
			NextCursor string                `json:"next_cursor"`
			Total      int                   `json:"total"`
		}
		lead.CallQuery("enrolment.list", nil, map[string][]string{"state": {"expired"}, "limit": {"2"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &l)
		first := l.Requests
		if l.Total != 4 || len(first) != 2 || l.NextCursor == "" {
			t.Fatalf("the first page of expired: %+v", l)
		}
		cur := l.NextCursor
		l.NextCursor, l.Requests = "", nil
		lead.CallQuery("enrolment.list", nil, map[string][]string{"state": {"expired"}, "limit": {"2"}, "cursor": {cur}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &l)
		if l.Total != 4 || len(l.Requests) != 2 || l.NextCursor != "" || l.Requests[0].ID == first[0].ID || l.Requests[0].ID == first[1].ID {
			t.Fatalf("the second page of expired: %+v", l)
		}
		w.RunJob(t, "identity.request_sweep")
		if n := count(t, w, "enrolment_request"); n != 5 {
			t.Fatalf("%d requests before their day is up, want 5", n)
		}
		w.Clock.Advance(25 * time.Hour)
		w.RunJob(t, "identity.request_sweep")
		if n := count(t, w, "enrolment_request"); n != 1 {
			t.Errorf("%d requests after the sweep, want the denied one", n)
		}
		if n := count(t, w, "credential WHERE kind = 'enrolment_request'"); n != 1 {
			t.Errorf("%d request codes after the sweep, want the denied one's", n)
		}
		w.Check(t)
	})
}

// TestPickupExpired (finding r-20): an approved request's card says until
// when its device may pick the token up (pickup_by); once that passes
// unpicked, it reads pickup_expired, and the pickup is refused. Picked up
// in time, it stays approved. Guard pickup_expired.
func TestPickupExpired(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		late := newDevice(130, "box-l")
		ask(t, w, late, askBody(late, "late-1", true, map[string]string{apitest.PA: "implementer"}))
		approve(t, lead, late, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		v := card(t, lead, late.out.Request.ID)
		if v.State != "approved" || v.PickupBy == 0 {
			t.Fatalf("approved: state %s, pickup_by %d", v.State, v.PickupBy)
		}
		on := newDevice(131, "box-m")
		ask(t, w, on, askBody(on, "late-2", true, map[string]string{apitest.PA: "implementer"}))
		approve(t, lead, on, body{"confirm": newTicks}).WantStatus(t, http.StatusOK)
		pickup(w, on).WantStatus(t, http.StatusCreated)
		w.Clock.Advance(11 * time.Minute)
		if v := card(t, lead, late.out.Request.ID); v.State != "pickup_expired" || v.CollectedAt != 0 {
			t.Errorf("past the deadline: state %s, collected_at %d", v.State, v.CollectedAt)
		}
		pickup(w, late).WantProblem(t, http.StatusConflict, "request_closed")
		if v := card(t, lead, on.out.Request.ID); v.State != "approved" || v.CollectedAt == 0 {
			t.Errorf("picked up in time: state %s, collected_at %d", v.State, v.CollectedAt)
		}
		w.Check(t)
	})
}

// TestUseAnswersHandlesAlike (finding r-24): a grant's use refuses a
// handle the grant does not cover in the same words whether it names
// nobody, a human or another agent, so the grantee learns nothing of the
// instance's handles; a new agent's handle that is taken is refused
// without saying whose. Guard handles_alike.
func TestUseAnswersHandlesAlike(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		w.Agent("impl-9", "box-9", "implementer")
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(body{"new_agents": true}))
		for _, h := range []string{"nobody-x", "lead", "impl-9"} {
			for _, r := range []*apitest.Response{provMember(coord, g, h, false, nil), provConnection(coord, g, h, "box-h", nil)} {
				p := wantLimits(t, r, "agent")
				if !strings.HasPrefix(p.Violations[0].Detail, h+" is none of ") {
					t.Errorf("%s: %q", h, p.Violations[0].Detail)
				}
			}
		}
		p := provMember(coord, g, "lead", true, nil).WantProblem(t, http.StatusUnprocessableEntity, "invalid_reference")
		if strings.Contains(p.Detail, "human") || strings.Contains(p.Detail, "person") {
			t.Errorf("a taken handle: %q", p.Detail)
		}
	})
}

// TestProvisionedConnectionExpiry (finding r-30): a connection made under a grant
// expires at the latest 90 days after the grant does, which is also when
// it expires by default; asking for later is a broken limit. Guard
// provision_expiry.
func TestProvisionedConnectionExpiry(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coord := coordinator(w)
		setGrants(t, lead, apitest.PA, true)
		g := newGrant(t, lead, grantBody(nil)) // a day
		var out struct {
			Connection struct {
				ID string `json:"id"`
			} `json:"connection"`
		}
		provConnection(coord, g, "coord-1", "box-n", nil).WantStatus(t, http.StatusCreated).JSON(t, &out)
		grantEnds := one[int64](t, w, "SELECT expires_at FROM provisioning_grant WHERE id = ?", g)
		if got := one[int64](t, w, "SELECT COALESCE(expires_at, 0) FROM connection WHERE id = ?", out.Connection.ID); got != grantEnds+90*24*3600*1000 {
			t.Errorf("the connection expires at %d; want the grant's %d plus 90 days", got, grantEnds)
		}
		wantLimits(t, provConnection(coord, g, "coord-1", "box-o", body{"expires_in_days": 3650}), "expires_in_days")
		provConnection(coord, g, "coord-1", "box-p", body{"expires_in_days": 30}).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}
