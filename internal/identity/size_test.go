package identity_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/identity"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The golden sizes of the identity operations (appendix C2, plan section
// 9), at the write limits (slice 1 ruling R14): handles, host labels and
// role labels of 40 characters; display names, workspace names, token
// labels, models and harnesses of 80 and reasons of 200 in the script; a
// harness version of 40; 20 role labels on a membership; a connection, a
// token and a session spanning 50 workspaces; a human in 50 workspaces.

// script is the text a golden-size world fills its free text with: Latin,
// a three-byte script, and characters JSON escapes.
type script struct{ name, fill string }

var scripts = []script{
	{"latin", "x"},
	{"three-byte", "漢"},
	{"escaped", "\"\\<&\x01"},
}

// text returns n characters: tag, then the script's fill.
func (s script) text(tag string, n int) string {
	r, f := []rune(tag), []rune(s.fill)
	for i := 0; len(r) < n; i++ {
		r = append(r, f[i%len(f)])
	}
	return string(r[:n])
}

// called is text for a workspace's name, which holds no control character: a
// quote stands in for each.
func (s script) called(tag string, n int) string {
	return strings.ReplaceAll(s.text(tag, n), "\x01", "\"")
}

// long is a 40-character handle, host label or role label: their patterns
// are Latin.
func long(tag string) string { return tag + strings.Repeat("x", 40-len(tag)) }

// The budgets (appendix C2; plan section 9): a write's acknowledgement is
// at most 200 bytes, or 1 KB when it carries a secret, a command or a new
// session; a list row is at most 360 bytes, a connection.list row
// api.ConnectionRowMax (R181), and a page 8 KB. session.start's arc_guide,
// outside its acknowledgement, is at most 1 KB (R408), as TestArcGuide
// holds workflow.ArcGuide.
const (
	ackBudget      = 200
	secretBudget   = 1024
	rowBudget      = 360
	pageBudget     = 8 * 1024
	arcGuideBudget = 1024
)

// rows returns the entries of a list response's member.
func rows(t *testing.T, r *apitest.Response, member string) []json.RawMessage {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(r.Body, &doc); err != nil {
		t.Fatalf("%s: %v", r.Op, err)
	}
	var out []json.RawMessage
	if err := json.Unmarshal(doc[member], &out); err != nil {
		t.Fatalf("%s.%s: %v", r.Op, member, err)
	}
	return out
}

// limits is the world every script shares: fifty workspaces, the last 48
// of them with 80-character names in the three scripts in turn; a human
// (owner) and an agent with 40-character handles in all fifty, with 20
// role labels of 40 characters in each.
type limits struct {
	w       *apitest.World
	keys    []string
	roles   []string
	owner   string
	ownerPW string
	agent   string
	agents  map[string]bool
	ids     map[string]map[string]bool // ids each list should hold
}

func newLimits(t *testing.T, w *apitest.World) *limits {
	g := &limits{w: w, keys: []string{apitest.PA, apitest.PB}, owner: long("owner-"), agent: long("impl-"),
		agents: map[string]bool{}, ids: map[string]map[string]bool{"token.list": {}, "session.list": {}, "connection.list": {}}}
	for i := 0; i < 20; i++ {
		g.roles = append(g.roles, long(fmt.Sprintf("r%02d-", i)))
	}
	lead := w.Lead()
	for i := 0; i < 48; i++ {
		key := fmt.Sprintf("WS%08d", i)
		lead.Call("workspace.create", nil, body{"key": key, "name": scripts[i%3].called(fmt.Sprintf("n%02d", i), 80), "admin": "lead"}).
			WantStatus(t, http.StatusCreated)
		g.keys = append(g.keys, key)
	}
	var created api.PersonCreateOut
	lead.Call("person.create", nil, body{"handle": g.owner}).WantStatus(t, http.StatusCreated).JSON(t, &created)
	g.ownerPW = newPassword()
	w.Anonymous().WithToken(apitest.LinkToken(created.InvitationLink)).Call("password.link_accept", nil, body{"password": g.ownerPW}).
		WantStatus(t, http.StatusOK)
	lead.Call("agent.create", nil, body{"handle": g.agent}).WantStatus(t, http.StatusCreated)
	for _, key := range g.keys {
		lead.Call("member.add", apitest.P{"ws": key}, body{"handle": g.owner, "access": "admin", "roles": g.roles}).WantStatus(t, http.StatusCreated)
		lead.Call("member.add", apitest.P{"ws": key}, body{"handle": g.agent, "access": "agent", "roles": g.roles}).WantStatus(t, http.StatusCreated)
	}
	return g
}

// TestGoldenSizes: at the write limits, in Latin, a three-byte script and
// text JSON escapes, every identity write's acknowledgement is within its
// budget, 200 bytes, or 1 KB for those that carry a secret, a command or a
// new session; every identity list row within 360 bytes, a connection.list
// row within api.ConnectionRowMax, its widest row among them; and every page of
// up to 200 rows within 8 KB, its cursor reaching every row once (finding
// tests-identity-golden-sizes-missing; slice 1 ruling R14, which removed
// the pinned exceptions this test once had). What a row or an answer cut
// is counted, and the get operation its contract names returns it whole.
// Guards identity_row_fit, answer_fit, page_bytes.
func TestGoldenSizes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		g := newLimits(t, realWorld(t, engine))
		for _, s := range scripts {
			t.Run(s.name, func(t *testing.T) { identitySizes(t, g, s) })
		}
		t.Run("pages", func(t *testing.T) { identityPages(t, g) })
		t.Run("refusals", func(t *testing.T) { identityRefusals(t, g) })
	})
}

// refusalBudget is the refusal envelope (appendix C2): 1.5 KB.
const refusalBudget = 1536

// identityRefusals: the identity writes whose rules break once per
// workspace named refuse within the 1.5 KB envelope at the schema's 50
// workspaces, with one violation per rule that names the workspaces that
// fit and counts the rest, nothing left out, and a fix whose pointer lists
// them all (slice 1 ruling R14; finding budgets-01). Guard grouped_refusal,
// and with core's violations_fit, the envelope itself.
func identityRefusals(t *testing.T, g *limits) {
	w, lead := g.w, g.w.Lead()
	// A human and an agent with 40-character handles, members of no
	// workspace.
	nobodyH, loneA := long("nobody-"), long("lone-agent-")
	var created api.PersonCreateOut
	lead.Call("person.create", nil, body{"handle": nobodyH}).WantStatus(t, http.StatusCreated).JSON(t, &created)
	pw := newPassword()
	w.Anonymous().WithToken(apitest.LinkToken(created.InvitationLink)).Call("password.link_accept", nil, body{"password": pw}).
		WantStatus(t, http.StatusOK)
	lead.Call("agent.create", nil, body{"handle": loneA}).WantStatus(t, http.StatusCreated)
	nobody := w.SignedIn(login(w, nobodyH, pw).WantSuccess(t), nobodyH, pw)
	unknown := make([]string, 50)
	for i := range unknown {
		unknown[i] = fmt.Sprintf("ZZ%08d", i)
	}

	// check measures a refusal and returns it: within the envelope, with
	// nothing omitted, each violation's detail counting n workspaces.
	check := func(name string, r *apitest.Response, code string, n int, violations int) *problem.Problem {
		t.Helper()
		p := r.WantProblem(t, http.StatusUnprocessableEntity, code)
		if len(r.Body) > refusalBudget {
			t.Errorf("%s: the refusal is %d bytes, over the %d-byte envelope", name, len(r.Body), refusalBudget)
		}
		if p.Extra["omitted"] != nil || len(p.Violations) != violations {
			t.Errorf("%s: %d violations, omitted %v; want %d, one per rule, nothing left out", name, len(p.Violations), p.Extra["omitted"], violations)
		}
		t.Logf("refusal %-46s %4d bytes, %d violations", name, len(r.Body), len(p.Violations))
		counts := regexp.MustCompile(fmt.Sprintf(`\b%d\b`, n))
		for _, v := range p.Violations {
			if !counts.MatchString(v.Detail) || !strings.Contains(v.Detail, " more.") {
				t.Errorf("%s: violation %q does not count the %d workspaces and say how many it leaves unnamed", name, v.Detail, n)
			}
		}
		return p
	}
	// outside follows a pointer that lists the workspaces an actor is
	// in: the named keys it does not hold.
	outside := func(named []string, in map[string]bool) int {
		n := 0
		for _, k := range named {
			if !in[k] {
				n++
			}
		}
		return n
	}

	// token.create naming 50 workspaces that do not exist, then 50 the
	// caller is no member of: the fix names auth.session, which lists every
	// membership.
	for _, c := range []struct {
		name   string
		caller *apitest.Client
		keys   []string
	}{{"token.create of unknown workspaces", lead, unknown}, {"token.create outside the caller's workspaces", nobody, g.keys}} {
		r := c.caller.Call("token.create", nil, body{"label": "x", "workspaces": c.keys, "scopes": []string{"read"}, "expires_in_days": 30})
		p := check(c.name, r, problem.CodeInvalidReference, 50, 1)
		if !strings.Contains(p.Fix, "auth.session (GET /v1/auth/session)") {
			t.Errorf("%s: fix %q names no operation listing every membership", c.name, p.Fix)
		}
		in := map[string]bool{}
		for _, m := range me(t, c.caller).Memberships {
			in[m.Workspace] = true
		}
		if got := outside(c.keys, in); got != 50 {
			t.Errorf("%s: auth.session leaves %d of the named workspaces outside the memberships, want the 50 refused", c.name, got)
		}
	}

	// connection.add naming 50 existing workspaces where neither the agent
	// nor the responsible human is a member: the fix names member.list,
	// which lists each workspace's members.
	r := lead.Call("connection.add", apitest.P{"handle": loneA}, body{"host_label": long("host-"), "workspaces": g.keys, "scopes": []string{"read", "write"},
		"responsible": nobodyH})
	p := check("connection.add outside the members", r, problem.CodeInvalidReference, 50, 2)
	if !strings.Contains(p.Fix, "member.list (GET /v1/workspaces/{ws}/members)") {
		t.Errorf("connection.add: fix %q names no operation listing each workspace's members", p.Fix)
	}
	agentIn, ownerIn := map[string]bool{}, map[string]bool{}
	for _, key := range g.keys {
		var list api.MemberListOut
		lead.CallQuery("member.list", apitest.P{"ws": key}, url.Values{"limit": {"200"}}, nil).WantSuccess(t).JSON(t, &list)
		for _, m := range list.Members {
			agentIn[key] = agentIn[key] || m.Handle == loneA && m.Access == "agent"
			ownerIn[key] = ownerIn[key] || m.Handle == nobodyH
		}
		if list.NextCursor != "" {
			t.Fatalf("member.list of %s has a second page; follow it", key)
		}
	}
	if a, o := outside(g.keys, agentIn), outside(g.keys, ownerIn); a != 50 || o != 50 {
		t.Errorf("connection.add: member.list shows the agent outside %d and the human outside %d of the 50, want 50 and 50", a, o)
	}
	// And naming 50 that do not exist, as an operator: workspace.list
	// lists every workspace an operator can see.
	r = lead.Call("connection.add", apitest.P{"handle": g.agent}, body{"host_label": long("host-"), "workspaces": unknown, "scopes": []string{"read"},
		"responsible": g.owner})
	check("connection.add of unknown workspaces", r, problem.CodeInvalidReference, 50, 1)
	// And 25 of each: three groups.
	r = lead.Call("connection.add", apitest.P{"handle": loneA}, body{"host_label": long("host-"), "workspaces": append(unknown[:25:25], g.keys[:25]...),
		"scopes": []string{"read"}, "responsible": nobodyH})
	check("connection.add, three groups", r, problem.CodeInvalidReference, 25, 3)

	// Disabling the only human admin of 50 workspaces, which also leaves
	// each with no human who can answer the owner's decision kinds (slice
	// 2b plan, ruling 11): one violation per rule.
	var keys []string
	for i := 0; i < 50; i++ {
		key := fmt.Sprintf("LA%08d", i)
		lead.Call("workspace.create", nil, body{"key": key, "name": key, "admin": nobodyH}).WantStatus(t, http.StatusCreated)
		keys = append(keys, key)
	}
	var pv api.PersonGetOut
	lead.Call("person.get", apitest.P{"handle": nobodyH}, nil).WantSuccess(t).JSON(t, &pv)
	r = lead.Call("person.update", apitest.P{"handle": nobodyH}, body{"expected_version": pv.Person.Version, "disabled": true})
	check("person.update disabling a last admin", r, problem.CodeLastAdmin, 50, 2)
}

func identitySizes(t *testing.T, g *limits, s script) {
	w, lead := g.w, g.w.Lead()
	acks := map[string]*apitest.Response{}
	secret := map[string]*apitest.Response{}
	lists := map[string][]json.RawMessage{}
	tag := s.name[:1]

	// A person with a 40-character handle and an 80-character display
	// name, for person.list, and twenty agents with 80-character display
	// names, for agent.list.
	humanH := long("human-" + tag + "-")
	r := lead.Call("person.create", nil, body{"idempotency_key": strings.Repeat("k", 127) + tag, "handle": humanH,
		"display_name": s.text("d", 80)}).WantSuccess(t)
	secret["person.create"] = r
	for i := 0; i < 20; i++ {
		h := long(fmt.Sprintf("a%s%02d-", tag, i))
		acks["agent.create"] = lead.Call("agent.create", nil, body{"handle": h, "display_name": s.text(fmt.Sprintf("a%02d", i), 80)}).WantSuccess(t)
		g.agents[h] = true
	}
	r = lead.Call("person.reset_link", apitest.P{"handle": humanH}, nil).WantSuccess(t)
	secret["person.reset_link"] = r

	// The owner, in fifty workspaces with 20 role labels in each, takes a
	// reset link and signs in: each answer lists the memberships that fit.
	r = lead.Call("person.reset_link", apitest.P{"handle": g.owner}, nil).WantSuccess(t)
	var reset api.PersonResetLinkOut
	r.JSON(t, &reset)
	g.ownerPW = newPassword()
	r = w.Anonymous().WithToken(apitest.LinkToken(reset.ResetLink)).Call("password.link_accept", nil,
		body{"password": g.ownerPW, "display_name": s.text("D", 80)}).WantSuccess(t)
	secret["password.link_accept"] = r
	r = login(w, g.owner, g.ownerPW).WantSuccess(t)
	secret["auth.login"] = r
	for _, op := range []string{"password.link_accept", "auth.login"} {
		var in api.SignedIn
		secret[op].JSON(t, &in)
		if !in.Truncated || in.MembershipsCount != len(g.keys) || len(in.Memberships) >= len(g.keys) {
			t.Errorf("%s: truncated %v, %d of memberships_count %d memberships", op, in.Truncated, len(in.Memberships), in.MembershipsCount)
		}
	}
	owner := w.SignedIn(r, g.owner, g.ownerPW)
	if got := me(t, owner); len(got.Memberships) != len(g.keys) {
		t.Errorf("auth.session lists %d memberships, want all %d", len(got.Memberships), len(g.keys))
	}
	var v struct {
		Person struct{ Version int64 } `json:"person"`
	}
	owner.Call("auth.session", nil, nil).WantSuccess(t).JSON(t, &v)
	// The owner's settings take their longest values (look step plan,
	// section 6): the palette graphite, the shortcuts off, the Dashboard grouped by
	// project and fold_steps all_but_active, in their person.list row and
	// in a sign-in's answer.
	acks["me.update"] = owner.Call("me.update", nil, body{"idempotency_key": strings.Repeat("m", 127) + tag, "expected_version": v.Person.Version,
		"display_name": s.text("E", 80), "theme": "light", "palette": "graphite", "shortcuts": false,
		"needs_group": "project", "fold_steps": "all_but_active"}).WantSuccess(t)
	secret["auth.login (graphite, shortcuts off)"] = login(w, g.owner, g.ownerPW).WantSuccess(t)
	var settled api.SignedIn
	secret["auth.login (graphite, shortcuts off)"].JSON(t, &settled)
	if p := settled.Person; p.Palette != "graphite" || p.Shortcuts || p.Theme != "light" || !settled.Truncated ||
		settled.MembershipsCount != len(g.keys) || len(settled.Memberships) >= len(g.keys) {
		t.Errorf("auth.login after me.update: palette %s, shortcuts %v, theme %s; truncated %v, %d of memberships_count %d memberships",
			p.Palette, p.Shortcuts, p.Theme, settled.Truncated, len(settled.Memberships), settled.MembershipsCount)
	}

	// Ten personal tokens with 80-character labels, for all fifty
	// workspaces.
	var tokens []api.TokenCreateOut
	for i := 0; i < 10; i++ {
		b := body{"label": s.text(fmt.Sprintf("L%02d", i), 80), "workspaces": g.keys, "scopes": []string{"read", "write"}, "expires_in_days": 365}
		if i == 0 {
			b["idempotency_key"] = strings.Repeat("t", 127) + tag
		}
		r = owner.Call("token.create", nil, b).WantSuccess(t)
		if i == 0 {
			secret["token.create"] = r
		}
		var tok api.TokenCreateOut
		r.JSON(t, &tok)
		tokens = append(tokens, tok)
		g.ids["token.list"][tok.Token.ID] = true
	}
	if tk := tokens[0].Token; tk.Truncated != (tk.Label != s.text("L00", 80) || tk.WorkspacesCount > 0) ||
		tk.WorkspacesCount > 0 && (tk.WorkspacesCount != len(g.keys) || len(tk.Workspaces) >= len(g.keys)) {
		t.Errorf("token.create's answer: truncated %v, label %q, %d of workspaces_count %d", tk.Truncated, tk.Label, len(tk.Workspaces), tk.WorkspacesCount)
	}

	// Ten connections of the agent, with 40-character host labels, for all
	// fifty workspaces, enrolled and confirmed by the owner; a session on
	// each, acting in all fifty, with an 80-character model and harness;
	// a second on the first.
	type box struct {
		added   api.ConnectionAddOut
		token   string
		addr    string
		install string
		host    string
	}
	var boxes []box
	start := func(b box) (*apitest.Response, api.SessionStartOut) {
		t.Helper()
		acting := map[string]string{}
		for i, key := range g.keys {
			acting[key] = g.roles[i%20]
		}
		r := w.Token(b.token).From(b.addr).Call("session.start", nil, body{"acting_roles": acting, "install_id": b.install, "host_label": b.host,
			"client_version": "1.0.0", "model": s.text("M", 80), "harness": s.text("H", 80), "harness_version": s.text("V", 40)}).WantSuccess(t)
		var out api.SessionStartOut
		r.JSON(t, &out)
		g.ids["session.list"][out.Session.ID] = true
		return r, out
	}
	var first api.SessionStartOut
	for i := 0; i < 10; i++ {
		b := box{host: long(fmt.Sprintf("box-%s%02d-", tag, i)), addr: fmt.Sprintf("10.%d.%d.1", 70+strings.Index("lte", tag), i), install: newInstall()}
		add := body{"host_label": b.host, "workspaces": g.keys, "scopes": []string{"read", "write"}, "responsible": g.owner,
			"expires_in_days": 3650}
		if i == 0 {
			add["idempotency_key"] = strings.Repeat("a", 127) + tag
		}
		r = lead.Call("connection.add", apitest.P{"handle": g.agent}, add).WantSuccess(t)
		r.JSON(t, &b.added)
		g.ids["connection.list"][b.added.Connection.ID] = true
		code := b.added.EnrolmentCode
		if i == 0 {
			secret["connection.add"] = r
			r = lead.Call("connection.reissue_code", apitest.P{"id": b.added.Connection.ID}, nil).WantSuccess(t)
			secret["connection.reissue_code"] = r
			var reissued api.ConnectionReissueCodeOut
			r.JSON(t, &reissued)
			code = reissued.EnrolmentCode
		}
		r = enroll(w, code, b.addr, b.install, b.host).WantSuccess(t)
		var enrolled api.ConnectionEnrollOut
		r.JSON(t, &enrolled)
		b.token = enrolled.ConnectionToken
		r2 := owner.Call("connection.confirm", apitest.P{"id": b.added.Connection.ID}, body{"expected_version": enrolled.Connection.Version}).
			WantStatus(t, http.StatusOK)
		if i == 0 {
			secret["connection.enroll"] = r
			acks["connection.confirm"] = r2
			if m := enrolled.Connection; m.Truncated != (m.WorkspacesCount > 0) || len(m.Workspaces)+max(0, m.WorkspacesCount-len(m.Workspaces)) != len(g.keys) {
				t.Errorf("connection.enroll's answer: truncated %v, %d of workspaces_count %d", m.Truncated, len(m.Workspaces), m.WorkspacesCount)
			}
		}
		boxes = append(boxes, b)
		var out api.SessionStartOut
		r, out = start(b)
		if i == 0 {
			secret["session.start"] = r
			first = out
			if v := out.Session; !v.Truncated || v.ActingRolesCount != len(g.keys) || len(v.ActingRoles) >= len(g.keys) {
				t.Errorf("session.start's answer: truncated %v, %d of acting_roles_count %d", v.Truncated, len(v.ActingRoles), v.ActingRolesCount)
			}
			// Fifty workspaces' seeded rules do not fit 8,192 bytes: every
			// one is listed, by key, whole or cut with its fix (R298, R299).
			cut := 0
			for j, a := range out.AgentRules {
				if j > 0 && a.Workspace <= out.AgentRules[j-1].Workspace {
					t.Errorf("session.start's agent_rules: %s after %s, want key order", a.Workspace, out.AgentRules[j-1].Workspace)
				}
				if a.Cut {
					cut++
					if a.Rules != "" || !strings.Contains(a.Fix, "config.get ws="+a.Workspace) {
						t.Errorf("session.start's agent_rules: %s cut with rules %q, fix %q", a.Workspace, a.Rules, a.Fix)
					}
				}
			}
			if len(out.AgentRules) != len(g.keys) || cut == 0 || cut == len(g.keys) {
				t.Errorf("session.start's agent_rules: %d workspaces listed, %d cut, want all %d, some cut", len(out.AgentRules), cut, len(g.keys))
			}
		}
	}
	_, second := start(boxes[0])

	// The widest connection row (R181): all seven permissions, claim among
	// them (R85c), and an arcs level, arcs_propose, as wide as arcs_approve
	// (CMA-G7), a 10-character workspace key first, 40-character names,
	// enrolled and confirmed; revoked below with a 200-character reason.
	all := []string{"read", "write", "claim", "attach", "decide", "propose", "provision", "arcs_propose"}
	noProvision := []string{"read", "write", "claim", "attach", "decide", "propose", "arcs_propose"}
	wide := box{host: long("wide-" + tag + "-"), addr: fmt.Sprintf("10.%d.99.1", 70+strings.Index("lte", tag)), install: newInstall()}
	r = lead.Call("connection.add", apitest.P{"handle": g.agent}, body{"host_label": wide.host, "workspaces": g.keys[2:],
		"scopes": all, "confirm": []string{"decide", "propose", "provision", "arcs_propose"},
		"responsible": g.owner, "expires_in_days": 3650}).WantSuccess(t)
	r.JSON(t, &wide.added)
	g.ids["connection.list"][wide.added.Connection.ID] = true
	var wideIn api.ConnectionEnrollOut
	enroll(w, wide.added.EnrolmentCode, wide.addr, wide.install, wide.host).WantSuccess(t).JSON(t, &wideIn)
	owner.Call("connection.confirm", apitest.P{"id": wide.added.Connection.ID}, body{"expected_version": wideIn.Connection.Version}).
		WantStatus(t, http.StatusOK)
	// Its version past 9 through real updates, provision taken away and
	// given back, ending with all eight (R182): the budget adds the four
	// bytes that take this two-digit version to six digits.
	for i := 0; ; i++ {
		v, held := connectionVersion(t, lead, wide.added.Connection.ID)
		if v > 9 && len(held) == len(all) {
			break
		}
		if i == 20 {
			t.Fatalf("connection.update: version %d after %d updates", v, i)
		}
		b := body{"expected_version": v, "scopes": all, "confirm": []string{"provision"}}
		if len(held) == len(all) {
			b = body{"expected_version": v, "scopes": noProvision}
		}
		lead.Call("connection.update", apitest.P{"id": wide.added.Connection.ID}, b).WantStatus(t, http.StatusOK)
	}

	// The rows, at these limits: the lists as each caller sees them.
	lists["person.list"] = rows(t, lead.CallQuery("person.list", nil, url.Values{"limit": {"200"}}, nil).WantSuccess(t), "people")
	listed := false
	for _, row := range lists["person.list"] {
		if strings.Contains(string(row), `"handle":"`+g.owner+`"`) {
			listed = true
			t.Logf("person.list: the owner's row, in graphite with shortcuts off, is %d bytes", len(row))
			if !strings.Contains(string(row), `"palette":"graphite"`) || !strings.Contains(string(row), `"shortcuts":false`) ||
				!strings.Contains(string(row), `"fold_steps":"all_but_active"`) {
				t.Errorf("person.list: the owner's row does not carry graphite with shortcuts off: %s", row)
			}
		}
	}
	if !listed {
		t.Errorf("person.list does not list %s", g.owner)
	}
	lists["agent.list"] = rows(t, lead.CallQuery("agent.list", nil, url.Values{"limit": {"200"}}, nil).WantSuccess(t), "agents")
	lists["token.list"] = rows(t, owner.Call("token.list", nil, nil).WantSuccess(t), "tokens")
	lists["session.list"] = rows(t, lead.CallQuery("session.list", nil, url.Values{"limit": {"200"}}, nil).WantSuccess(t), "sessions")
	lists["connection.list (live)"] = rows(t, lead.CallQuery("connection.list", nil, url.Values{"limit": {"200"}}, nil).WantSuccess(t), "connections")

	// The acknowledgements that end things, and the rows after them: a
	// connection revoked with a 200-character reason.
	sess := w.Token(second.SessionToken).From(boxes[0].addr)
	acks["session.end"] = sess.Call("session.end", apitest.P{"id": second.Session.ID}, body{}).WantSuccess(t)
	acks["session.revoke"] = lead.Call("session.revoke", apitest.P{"id": first.Session.ID}, body{"reason": s.text("R", 200)}).WantSuccess(t)
	acks["token.revoke"] = owner.Call("token.revoke", apitest.P{"id": tokens[1].Token.ID}, body{"reason": s.text("R", 200)}).WantSuccess(t)
	acks["connection.revoke"] = lead.Call("connection.revoke", apitest.P{"id": boxes[1].added.Connection.ID}, body{"reason": s.text("R", 200)}).WantSuccess(t)
	lead.Call("connection.revoke", apitest.P{"id": wide.added.Connection.ID}, body{"reason": s.text("R", 200)}).WantSuccess(t)
	pv := one[int64](t, w, "SELECT version FROM actor WHERE handle = ?", humanH)
	acks["person.update"] = lead.Call("person.update", apitest.P{"handle": humanH}, body{"expected_version": pv, "display_name": s.text("P", 80)}).
		WantStatus(t, http.StatusOK)
	av := one[int64](t, w, "SELECT version FROM actor WHERE handle = ?", long("a"+tag+"01-"))
	acks["agent.update"] = lead.Call("agent.update", apitest.P{"handle": long("a" + tag + "01-")}, body{"expected_version": av,
		"display_name": s.text("Q", 80)}).WantStatus(t, http.StatusOK)
	pw2 := newPassword()
	acks["me.password_change"] = owner.Call("me.password_change", nil, body{"current_password": g.ownerPW, "new_password": pw2}).
		WantStatus(t, http.StatusOK)
	g.ownerPW = pw2
	lists["connection.list (ended)"] = rows(t, lead.CallQuery("connection.list", nil, url.Values{"limit": {"200"}}, nil).WantSuccess(t), "connections")
	lists["session.list (ended)"] = rows(t, lead.CallQuery("session.list", nil, url.Values{"limit": {"200"}}, nil).WantSuccess(t), "sessions")
	lists["token.list (revoked)"] = rows(t, owner.Call("token.list", nil, nil).WantSuccess(t), "tokens")
	acks["auth.logout"] = owner.Call("auth.logout", nil, nil).WantSuccess(t)

	// session.start answers 1 KB plus the digest, which has its own 6,144
	// bytes (slice 2d plan, section 5), and an agent's agent_rules, which
	// have their own 8,192 (R298).
	size := func(op string, body []byte) int {
		var reply map[string]json.RawMessage
		if op != "session.start" || json.Unmarshal(body, &reply) != nil {
			return len(body)
		}
		n := len(body)
		if d := reply["digest"]; d != nil {
			if len(d) > identity.DigestBudget {
				t.Errorf("session.start: a %d-byte digest, over %d", len(d), identity.DigestBudget)
			}
			n -= len(`"digest":,`) + len(d)
		}
		if a := reply["agent_rules"]; a != nil {
			if len(a) > api.AgentRulesBudget {
				t.Errorf("session.start: a %d-byte agent_rules list, over %d", len(a), api.AgentRulesBudget)
			}
			n -= len(`"agent_rules":,`) + len(a)
		}
		// How arcs work rides beside the agent rules and outside them
		// (R408); on its own it fits 1 KB.
		if g := reply["arc_guide"]; g != nil {
			if len(g) > arcGuideBudget {
				t.Errorf("session.start: a %d-byte arc_guide, over %d", len(g), arcGuideBudget)
			}
			n -= len(`"arc_guide":,`) + len(g)
		}
		return n
	}
	for _, op := range sortedKeys(acks) {
		n := size(op, acks[op].Body)
		if n > ackBudget {
			t.Errorf("%s: a %d-byte acknowledgement, over %d: %s", op, n, ackBudget, acks[op].Body)
		}
	}
	for _, op := range sortedKeys(secret) {
		if n := size(op, secret[op].Body); n > secretBudget {
			t.Errorf("%s: a %d-byte acknowledgement, over %d: %.400s", op, n, secretBudget, secret[op].Body)
		}
	}
	for _, op := range sortedKeys(lists) {
		if len(lists[op]) == 0 {
			t.Errorf("%s listed nothing", op)
		}
		budget, widest := rowBudget, 0
		if strings.HasPrefix(op, "connection.list") {
			budget = api.ConnectionRowMax
		}
		for i, row := range lists[op] {
			widest = max(widest, len(row))
			if len(row) > budget {
				t.Errorf("%s: row %d is %d bytes, over %d: %s", op, i, len(row), budget, row)
			}
		}
		t.Logf("%s: the widest row is %d bytes, of %d", op, widest, budget)
	}

	// What a row or an answer cut, the get operation returns whole.
	var ag api.AgentGetOut
	lead.Call("agent.get", apitest.P{"handle": long("a" + tag + "00-")}, nil).WantStatus(t, http.StatusOK).JSON(t, &ag)
	if ag.Agent.DisplayName != s.text("a00", 80) || ag.Agent.Truncated {
		t.Errorf("agent.get: display name %q, truncated %v", ag.Agent.DisplayName, ag.Agent.Truncated)
	}
	owner = w.SignedIn(login(w, g.owner, g.ownerPW).WantSuccess(t), g.owner, g.ownerPW)
	var tg api.TokenGetOut
	owner.Call("token.get", apitest.P{"id": tokens[0].Token.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &tg)
	if tg.Token.Label != s.text("L00", 80) || len(tg.Token.Workspaces) != len(g.keys) || tg.Token.Truncated {
		t.Errorf("token.get: label %q, %d workspaces, truncated %v", tg.Token.Label, len(tg.Token.Workspaces), tg.Token.Truncated)
	}
	var sg api.SessionGetOut
	lead.Call("session.get", apitest.P{"id": first.Session.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &sg)
	if v := sg.Session; v.Model != s.text("M", 80) || v.Harness != s.text("H", 80) || v.HarnessVersion != s.text("V", 40) ||
		len(v.ActingRoles) != len(g.keys) || v.Truncated {
		t.Errorf("session.get: model %q, harness %q, %d acting roles, truncated %v", v.Model, v.Harness, len(v.ActingRoles), v.Truncated)
	}
	// session.get also carries the permissions behind the session (R178),
	// and no budget names it: measured with two permissions its connection
	// holds and it does not.
	cv, _ := connectionVersion(t, lead, boxes[0].added.Connection.ID)
	lead.Call("connection.update", apitest.P{"id": boxes[0].added.Connection.ID}, body{"expected_version": cv,
		"scopes": []string{"read", "write", "decide", "attach"}, "confirm": []string{"decide"}}).WantStatus(t, http.StatusOK)
	exec(t, w, `UPDATE credential SET scopes = '["read","write"]' WHERE session_id = ? AND kind = 'session_token'`, first.Session.ID)
	sessionGet := lead.Call("session.get", apitest.P{"id": first.Session.ID}, nil).WantStatus(t, http.StatusOK)
	sessionGet.JSON(t, &sg)
	if strings.Join(sg.Session.Scopes, ",") != "attach,decide,read,write" || strings.Join(sg.Session.SessionScopes, ",") != "read,write" {
		t.Errorf("session.get: scopes %v, session_scopes %v", sg.Session.Scopes, sg.Session.SessionScopes)
	}
	var mg api.ConnectionGetOut
	lead.Call("connection.get", apitest.P{"id": boxes[1].added.Connection.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
	if m := mg.Connection; len(m.Workspaces) != len(g.keys) || m.RevokeReason != s.text("R", 200) || m.Agent != g.agent {
		t.Errorf("connection.get: %d workspaces, reason %q", len(m.Workspaces), m.RevokeReason)
	}
	lead.Call("connection.get", apitest.P{"id": boxes[2].added.Connection.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &mg)
	if m := mg.Connection; m.LiveSessions != 1 || m.LatestSession == nil || m.LatestSession.Model != s.text("M", 80) {
		t.Errorf("connection.get: %d live sessions, latest %+v", m.LiveSessions, m.LatestSession)
	}

	if testing.Verbose() {
		for _, op := range sortedKeys(acks) {
			t.Logf("ack %-22s %4d bytes", op, len(acks[op].Body))
		}
		for _, op := range sortedKeys(secret) {
			t.Logf("ack (1 KB) %-22s %4d bytes", op, len(secret[op].Body))
		}
		for _, op := range sortedKeys(lists) {
			largest := 0
			for _, row := range lists[op] {
				largest = max(largest, len(row))
			}
			t.Logf("rows %-22s largest %4d bytes", op, largest)
		}
		t.Logf("get session.get %4d bytes", len(sessionGet.Body))
	}
}

// identityPages pages through every identity list, with all three scripts'
// rows in it, 200 rows a page: every page within 8 KB, every row once and
// within its budget (the rows past a script's first page among them).
func identityPages(t *testing.T, g *limits) {
	w := g.w
	owner := w.SignedIn(login(w, g.owner, g.ownerPW).WantSuccess(t), g.owner, g.ownerPW)
	lead := w.Lead()
	for _, l := range []struct {
		op, member, id string
		c              *apitest.Client
		want           map[string]bool
	}{
		{"agent.list", "agents", "handle", lead, g.agents},
		{"token.list", "tokens", "id", owner, g.ids["token.list"]},
		{"session.list", "sessions", "id", lead, g.ids["session.list"]},
		{"connection.list", "connections", "id", lead, g.ids["connection.list"]},
	} {
		seen := map[string]bool{}
		cursor, pages := "", 0
		budget, widest := rowBudget, 0
		if l.op == "connection.list" {
			budget = api.ConnectionRowMax
		}
		for {
			q := url.Values{"limit": {"200"}}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			r := l.c.CallQuery(l.op, nil, q, nil).WantSuccess(t)
			pages++
			if len(r.Body) > pageBudget {
				t.Errorf("%s: page %d is %d bytes, over %d", l.op, pages, len(r.Body), pageBudget)
			}
			var page struct {
				Next string `json:"next_cursor"`
			}
			r.JSON(t, &page)
			list := rows(t, r, l.member)
			if len(list) == 0 {
				t.Fatalf("%s: page %d is empty", l.op, pages)
			}
			for _, row := range list {
				widest = max(widest, len(row))
				if len(row) > budget {
					t.Errorf("%s: a row on page %d is %d bytes, over %d: %s", l.op, pages, len(row), budget, row)
				}
				var x map[string]any
				if err := json.Unmarshal(row, &x); err != nil {
					t.Fatal(err)
				}
				id, _ := x[l.id].(string)
				if seen[id] {
					t.Errorf("%s: %s listed twice", l.op, id)
				}
				seen[id] = true
			}
			if page.Next == "" || pages > 50 {
				break
			}
			cursor = page.Next
		}
		if pages < 2 {
			t.Errorf("%s: every row came in one page; the test needs more than 8 KB of them", l.op)
		}
		t.Logf("%s, every page: the widest row is %d bytes, of %d", l.op, widest, budget)
		for id := range l.want {
			if !seen[id] {
				t.Errorf("%s: paging never reached %s", l.op, id)
			}
		}
	}
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
