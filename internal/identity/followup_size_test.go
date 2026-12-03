package identity_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The golden sizes of the slice 2b follow-up's identity operations
// (follow-up plan, section 5), at the write limits (slice 1 ruling R14), in
// Latin, a three-byte script and text JSON escapes: a request for an agent
// with a 40-character handle in all 50 workspaces, each with a 40-character
// role, every scope, a 40-character host label and client version and a
// 300-character note; the agent with 12 live connections.

// Section 5's budgets beyond the ones size_test.go names.
const (
	statusBudget        = 200
	statusPendingBudget = 100
	cardBudget          = 4 * 1024
)

// TestGoldenSizesFollowup: enrolment.request's reply is within 1 KB (it
// shows a secret), enrolment.status within 200 bytes and a pending one
// within 100, the approval's and the denial's acknowledgements within 200,
// each row within 360 bytes and a page within 8 KB, and a request's card
// within 4 KB, cutting only the note and counting the lists it caps, never
// the label, the address and its facts, the agent, the roles, the scopes or
// the times. A refusal stays within the 1.5 KB envelope. Guard
// followup_fit.
func TestGoldenSizesFollowup(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		g := newLimits(t, realWorld(t, engine))
		lead := g.w.Lead()
		for i := 0; i < 12; i++ {
			lead.Call("connection.add", apitest.P{"handle": g.agent}, body{"host_label": long(fmt.Sprintf("m%02d-", i)), "workspaces": []string{apitest.PA},
				"scopes": []string{"read"}, "responsible": "lead"}).WantStatus(t, http.StatusCreated)
		}
		for i, s := range scripts {
			t.Run(s.name, func(t *testing.T) { requestSizes(t, g, s, i) })
		}
		t.Run("grants", func(t *testing.T) { grantSizes(t, g) })
	})
}

// grantSizes: a grant at the limits (50 workspaces, 20 roles and 20
// agents of 40 characters, every scope a grant gives): grant.create's and
// grant.revoke's acknowledgements within 200 bytes, provision.member_add's
// within 200 and provision.connection_add's within 1 KB (a secret), each
// grant row within 360 bytes and a page within 8 KB, and a use breaking
// every limit refused within the 1.5 KB envelope, listing each limit.
func grantSizes(t *testing.T, g *limits) {
	w, lead := g.w, g.w.Lead()
	for _, k := range g.keys {
		setGrants(t, lead, k, true)
	}
	grantee := w.Agent(long("grantee-"), long("gbox-"), "coordinator", apitest.WithScopes("read", "write", "provision"))
	var agents []string
	for i := 0; i < 20; i++ {
		h := long(fmt.Sprintf("named%02d-", i))
		lead.Call("agent.create", nil, body{"handle": h}).WantStatus(t, http.StatusCreated)
		agents = append(agents, h)
	}
	full := body{"idempotency_key": strings.Repeat("g", 128), "grantee": grantee.Handle, "workspaces": g.keys,
		"scopes": []string{"read", "write", "decide"}, "roles": g.roles, "agents": agents, "new_agents": true, "binding": "exact",
		"max_count": 50, "expires_in_days": 30}
	r := lead.Call("grant.create", nil, full).WantStatus(t, http.StatusCreated)
	if len(r.Body) > ackBudget {
		t.Errorf("grant.create: %d bytes, over %d", len(r.Body), ackBudget)
	}
	var created api.GrantCreateOut
	r.JSON(t, &created)
	narrow := newGrant(t, lead, body{"grantee": grantee.Handle, "workspaces": []string{apitest.PA}, "scopes": []string{"read"}, "binding": "exact",
		"max_count": 1, "expires_in_days": 1})

	page := lead.CallQuery("grant.list", nil, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK)
	if len(page.Body) > pageBudget {
		t.Errorf("grant.list: a page of %d bytes, over %d", len(page.Body), pageBudget)
	}
	for _, raw := range rows(t, page, "grants") {
		var row api.GrantRow
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		if len(raw) > rowBudget {
			t.Errorf("grant.list row: %d bytes, over %d: %s", len(raw), rowBudget, raw)
		}
		if row.ID == created.Grant.ID && (!row.Truncated || row.WorkspacesCount != len(g.keys)) {
			t.Errorf("the row of a grant over 50 workspaces: truncated %v, %d listed of %d", row.Truncated, len(row.Workspaces), row.WorkspacesCount)
		}
	}

	made, key := long("made-"), g.keys[len(g.keys)-1]
	r = grantee.Call("provision.member_add", nil, body{"idempotency_key": strings.Repeat("m", 128), "grant": created.Grant.ID, "agent": made,
		"new_agent": true, "workspace": key, "roles": g.roles})
	r.WantStatus(t, http.StatusCreated)
	if len(r.Body) > ackBudget {
		t.Errorf("provision.member_add: %d bytes, over %d: %s", len(r.Body), ackBudget, r.Body)
	}
	var member api.ProvisionMemberAddOut
	r.JSON(t, &member)
	if !member.Truncated || !strings.HasPrefix(made, strings.TrimSuffix(member.Member.Handle, "…")) || !member.AgentCreated {
		t.Errorf("provision.member_add at the limits: %s", r.Body)
	}
	r = grantee.Call("provision.connection_add", nil, body{"idempotency_key": strings.Repeat("a", 128), "grant": created.Grant.ID, "agent": made,
		"host_label": long("made-box-"), "workspaces": []string{key}, "scopes": []string{"read", "write", "decide"}})
	r.WantStatus(t, http.StatusCreated)
	if len(r.Body) > secretBudget {
		t.Errorf("provision.connection_add: %d bytes, over %d", len(r.Body), secretBudget)
	}

	// Every limit broken at once: 49 workspaces outside the grant, scopes
	// beyond it and unnamed, a looser binding, and an agent it neither
	// made nor names.
	r = grantee.Call("provision.connection_add", nil, body{"idempotency_key": "PA:sizes:exceeded", "grant": narrow, "agent": g.agent,
		"host_label": long("x-"), "workspaces": g.keys, "scopes": []string{"read", "write", "decide"}, "address_binding": "subnet"})
	p := r.WantProblem(t, http.StatusForbidden, "grant_exceeded")
	if len(r.Body) > refusalBudget || len(p.Violations) != 5 || p.Extra["omitted"] != nil {
		t.Errorf("grant_exceeded: %d bytes, %d violations, omitted %v: %s", len(r.Body), len(p.Violations), p.Extra["omitted"], r.Body)
	}
	t.Logf("grant_exceeded %4d bytes, %d violations", len(r.Body), len(p.Violations))

	// Each use grant.get lists is within a row's 360 bytes.
	var view api.GrantGetOut
	lead.Call("grant.get", apitest.P{"id": created.Grant.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &view)
	if len(view.Grant.Uses) != 2 {
		t.Fatalf("grant.get lists %d uses, want 2", len(view.Grant.Uses))
	}
	for _, u := range view.Grant.Uses {
		if b, _ := json.Marshal(u); len(b) > rowBudget {
			t.Errorf("a use: %d bytes, over %d: %s", len(b), rowBudget, b)
		}
	}

	r = lead.Call("grant.revoke", apitest.P{"id": created.Grant.ID}, body{"idempotency_key": strings.Repeat("r", 128),
		"reason": strings.Repeat("x", 200), "cascade": true}).WantStatus(t, http.StatusOK)
	if len(r.Body) > ackBudget {
		t.Errorf("grant.revoke: %d bytes, over %d", len(r.Body), ackBudget)
	}
}

func requestSizes(t *testing.T, g *limits, s script, n int) {
	w, lead := g.w, g.w.Lead()
	tag := s.name[:1]
	role := g.roles[0]
	var asked []map[string]string
	for _, k := range g.keys {
		asked = append(asked, map[string]string{"workspace": k, "role": role})
	}
	newAsk := func(i int) *device {
		d := &device{addr: fmt.Sprintf("10.231.%d.%d", n, 10+i), install: newInstall(), host: long("host-" + tag + strconv.Itoa(i) + "-")}
		r := w.Anonymous().From(d.addr).Call("enrolment.request", nil, body{"install_id": d.install, "host_label": d.host,
			"client_version": strings.Repeat("9", 40), "agent": g.agent, "workspaces": asked,
			"scopes": []string{"read", "write", "decide", "propose", "provision"}, "address_binding": "exact", "note": noteText(s.text("N", 300))})
		r.WantStatus(t, http.StatusCreated).JSON(t, &d.out)
		if len(r.Body) > secretBudget {
			t.Errorf("enrolment.request: %d bytes, over %d", len(r.Body), secretBudget)
		}
		t.Logf("enrolment.request %4d bytes", len(r.Body))
		return d
	}
	d, other := newAsk(0), newAsk(1)

	r := poll(w, d).WantStatus(t, http.StatusOK)
	if len(r.Body) > statusPendingBudget {
		t.Errorf("enrolment.status, pending: %d bytes, over %d: %s", len(r.Body), statusPendingBudget, r.Body)
	}

	// The rows, and pages of up to 200 rows.
	page := lead.CallQuery("enrolment.list", nil, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK)
	if len(page.Body) > pageBudget {
		t.Errorf("enrolment.list: a page of %d bytes, over %d", len(page.Body), pageBudget)
	}
	rs := rows(t, page, "requests")
	if len(rs) == 0 {
		t.Fatal("enrolment.list lists no request")
	}
	for _, raw := range rs {
		var row api.EnrolmentRequestRow
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		if len(raw) > rowBudget {
			t.Errorf("enrolment.list row: %d bytes, over %d: %s", len(raw), rowBudget, raw)
		}
		if row.ID == d.out.Request.ID && (!row.Truncated || row.WorkspacesCount != len(g.keys) || len(row.Workspaces) == 0) {
			t.Errorf("enrolment.list row of 50 workspaces: truncated %v, %d listed of %d", row.Truncated, len(row.Workspaces), row.WorkspacesCount)
		}
	}

	// The card: within 4 KB, its facts whole, its lists capped and counted,
	// the note last.
	cardOf := func(id string) (api.EnrolmentRequestView, int) {
		raw := lead.Call("enrolment.get", apitest.P{"id": id}, nil).WantStatus(t, http.StatusOK)
		var out api.EnrolmentGetOut
		raw.JSON(t, &out)
		return out.Request, len(raw.Body)
	}
	v, size := cardOf(d.out.Request.ID)
	if size > cardBudget {
		t.Errorf("enrolment.get: %d bytes, over %d", size, cardBudget)
	}
	t.Logf("enrolment.get    %4d bytes, note %d of 300 characters", size, len([]rune(v.Note)))
	if v.HostLabel != d.host || v.ClientAddress != d.addr || v.Agent != g.agent || !v.AgentExists || len(v.Scopes) != 5 ||
		v.AddressBinding != "exact" || v.RequestedAt == 0 || v.ExpiresAt == 0 || v.ClientVersion != strings.Repeat("9", 40) || v.InstallID != d.install {
		t.Errorf("the card cut a fact it never cuts: %+v", v)
	}
	if !v.Truncated || len(v.Workspaces) != 10 || v.WorkspacesCount != len(g.keys) || v.Workspaces[0].Role != role {
		t.Errorf("the card's workspaces: %d listed, count %d, truncated %v", len(v.Workspaces), v.WorkspacesCount, v.Truncated)
	}
	// 12 connections, and one more for each script approved before this one.
	if len(v.AgentConnections) > 10 || v.AgentConnectionsCount != 12+n {
		t.Errorf("the card's connections: %d listed, count %d, want at most 10 of %d", len(v.AgentConnections), v.AgentConnectionsCount, 12+n)
	}

	// Widening to 50 workspaces not asked for is refused within the
	// envelope.
	narrow := &device{addr: fmt.Sprintf("10.232.%d.10", n), install: newInstall(), host: long("narrow-" + tag + "-")}
	w.Anonymous().From(narrow.addr).Call("enrolment.request", nil, body{"install_id": narrow.install, "host_label": narrow.host,
		"client_version": "1.0.0", "agent": g.agent, "workspaces": asked[:1], "scopes": []string{"read"}}).
		WantStatus(t, http.StatusCreated).JSON(t, &narrow.out)
	wide := approve(t, lead, narrow, body{"confirm": allTicks, "workspaces": asked})
	wide.WantProblem(t, http.StatusUnprocessableEntity, "not_narrowing")
	if len(wide.Body) > refusalBudget {
		t.Errorf("enrolment.approve's not_narrowing: %d bytes, over %d", len(wide.Body), refusalBudget)
	}

	// The approval, as asked: its acknowledgement, the approved status and
	// the approved card.
	a := approve(t, lead, d, body{"confirm": allTicks, "idempotency_key": strings.Repeat("a", 127) + tag, "responsible": g.owner})
	a.WantStatus(t, http.StatusOK)
	if len(a.Body) > ackBudget {
		t.Errorf("enrolment.approve: %d bytes, over %d: %s", len(a.Body), ackBudget, a.Body)
	}
	w.Clock.Advance(15 * time.Second)
	r = poll(w, d).WantStatus(t, http.StatusOK)
	if len(r.Body) > statusBudget {
		t.Errorf("enrolment.status, approved: %d bytes, over %d", len(r.Body), statusBudget)
	}
	v, size = cardOf(d.out.Request.ID)
	if size > cardBudget || v.Granted == nil || len(v.Granted.Workspaces) > 10 {
		t.Errorf("the approved card: %d bytes, granted %+v", size, v.Granted)
	}
	r = pickup(w, d).WantStatus(t, http.StatusCreated)
	if len(r.Body) > secretBudget {
		t.Errorf("connection.enroll with a request's code: %d bytes, over %d", len(r.Body), secretBudget)
	}

	// The denial, with a 300-character reason.
	dn := lead.Call("enrolment.deny", apitest.P{"id": other.out.Request.ID}, body{"reason": s.text("R", 300),
		"idempotency_key": strings.Repeat("d", 127) + tag}).WantStatus(t, http.StatusOK)
	if len(dn.Body) > ackBudget {
		t.Errorf("enrolment.deny: %d bytes, over %d", len(dn.Body), ackBudget)
	}
	v, size = cardOf(other.out.Request.ID)
	if size > cardBudget || v.DenyReason == "" {
		t.Errorf("the denied card: %d bytes, deny reason %q", size, v.DenyReason)
	}
	w.Clock.Advance(15 * time.Second)
	r = poll(w, other)
	r.WantProblem(t, http.StatusForbidden, "enrolment_denied")
	if len(r.Body) > refusalBudget {
		t.Errorf("enrolment.status, denied: %d bytes, over %d", len(r.Body), refusalBudget)
	}
}

// noteText is a note as a request may send it: the escaped script's
// control character, which a note refuses (finding r-26), becomes "<",
// which the API's JSON escapes as long.
func noteText(s string) string { return strings.ReplaceAll(s, "\x01", "<") }
