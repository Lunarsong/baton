package identity_test

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

// picked lists agent.list's rows as c, filtered by q, one line each:
// handle, hosts and workspaces.
func picked(t testing.TB, c *apitest.Client, q string) string {
	t.Helper()
	var out api.AgentListOut
	c.CallQuery("agent.list", nil, url.Values{"q": {q}, "limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	var lines []string
	for _, a := range out.Agents {
		lines = append(lines, fmt.Sprintf("%s %v %v", a.Handle, a.Hosts, a.Workspaces))
	}
	return strings.Join(lines, "; ")
}

// TestAgentListFindsByHandleOrHost (BAT-60): the Add agent picker reads
// one list. q keeps the agents whose handle, or a live connection's host
// label, contains it, ignoring case, with LIKE's wildcards taken as text.
// Each row carries its hosts and workspaces: an operator sees every one;
// dana, an admin of PA only, sees only PA among coord-1's workspaces
// (R109e), and no host of a connection holding none she administers,
// which q does not match either.
func TestAgentListFindsByHandleOrHost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		w.Agent("impl-2", "win-1", "implementer")
		w.Agent("rev-4", "hidden-h", "reviewer", apitest.OnWorkspaces(apitest.PB))
		lead.Call("member.add", apitest.P{"ws": apitest.PA}, body{"handle": "rev-4", "access": "agent"}).WantStatus(t, http.StatusCreated)
		dana := w.Human("dana", apitest.Admin, apitest.PA)

		for _, c := range []struct {
			who  *apitest.Client
			q    string
			want string
		}{
			{lead, "", "coord-1 [mac-2] [PA PB]; impl-2 [win-1] [PA]; rev-4 [hidden-h] [PA PB]"},
			{lead, "WIN", "impl-2 [win-1] [PA]"},
			{lead, "coord", "coord-1 [mac-2] [PA PB]"},
			{lead, "hidden", "rev-4 [hidden-h] [PA PB]"},
			{lead, "%", ""},
			{lead, "_", ""},
			{dana, "", "coord-1 [mac-2] [PA]; impl-2 [win-1] [PA]; rev-4 [] [PA]"},
			{dana, "mac", "coord-1 [mac-2] [PA]"},
			{dana, "hidden", ""},
		} {
			if got := picked(t, c.who, c.q); got != c.want {
				t.Errorf("%s, q %q: %s; want %s", c.who.Handle, c.q, got, c.want)
			}
		}
	})
}

// atlas makes the workspace AT, lead its admin, as a person does before
// adding an agent that already works elsewhere.
func atlas(t testing.TB, lead *apitest.Client) {
	t.Helper()
	lead.Call("workspace.create", nil, body{"key": "AT", "name": "Atlas", "admin": "lead"}).WantStatus(t, http.StatusCreated)
}

// addWorkspace gives connection id the workspace AT as c, with the role
// coordinator, at version v.
func addWorkspace(c *apitest.Client, id string, v int64, confirm ...string) *apitest.Response {
	b := body{"expected_version": v, "workspace": "AT", "roles": []string{"coordinator"}}
	if confirm != nil {
		b["confirm"] = confirm
	}
	return c.Call("connection.add_workspace", apitest.P{"handle": "coord-1", "id": id}, b)
}

// TestAddWorkspaceExtendsConnection (BAT-60, R214 D64): the connection an
// agent already has gains a workspace, with the agent's membership there,
// in one command. Every power it holds is confirmed first (422 naming
// them, nothing changed). Its live token gains the workspace, so the agent
// starts a session there with no new enrolment, and connection.updated
// records the workspace and the role under added and roles for the agent's
// notice (R215). A session already running keeps the workspaces it started
// with until a fresh one, and is told so (403 workspace_not_in_session,
// R224). A second add is refused, as is a stale version.
func TestAddWorkspaceExtendsConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		atlas(t, lead)
		a := w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA, apitest.PB),
			apitest.WithScopes("read", "write", "decide", "propose"))
		running := startSession(t, w, a, map[string]string{"PA": "coordinator", "PB": "coordinator"})
		v, _ := connectionVersion(t, lead, a.ConnectionID)
		before := one[string](t, w, "SELECT workspaces FROM connection WHERE id = ?", a.ConnectionID)

		p := addWorkspace(lead, a.ConnectionID, v, "decide").WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "propose" {
			t.Errorf("refusal: needed %v, want propose", p.Extra["needed"])
		}
		if after := one[string](t, w, "SELECT workspaces FROM connection WHERE id = ?", a.ConnectionID); after != before ||
			count(t, w, "membership WHERE workspace_id = ? AND actor_id = ?", w.WS("AT"), w.ActorID("coord-1")) != 0 {
			t.Fatalf("a refused add changed the connection (%s) or made the membership", after)
		}

		var out api.ConnectionAddWorkspaceOut
		addWorkspace(lead, a.ConnectionID, v, "decide", "propose").WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Connection.Version != v+1 || strings.Join(out.Workspaces, ",") != "AT,PA,PB" {
			t.Errorf("added: %+v", out)
		}
		if n := count(t, w, "membership WHERE workspace_id = ? AND actor_id = ? AND access = 'agent' AND role_labels = ?",
			w.WS("AT"), w.ActorID("coord-1"), `["coordinator"]`); n != 1 {
			t.Errorf("%d agent memberships of coord-1 in AT with its role, want 1", n)
		}
		if n := count(t, w, "credential WHERE connection_id = ? AND kind = 'connection_token' AND revoked_at IS NULL AND workspaces LIKE ?",
			a.ConnectionID, "%"+itoa(int(w.WS("AT")))+"]"); n != 1 {
			t.Errorf("the live token does not hold AT")
		}
		ev := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'connection.updated' AND object_id = ?", a.ConnectionID)
		if !strings.Contains(ev, `"added":["AT"]`) || !strings.Contains(ev, `"roles":{"AT":["coordinator"]}`) ||
			!strings.Contains(ev, `"was":{"workspaces":["PA","PB"]}`) {
			t.Errorf("connection.updated %s", ev)
		}
		running.Call("ticket.create", apitest.P{"ws": "AT"}, body{"title": "Not yet", "idempotency_key": "k-running"}).WantProblem(t, http.StatusForbidden, "workspace_not_in_session")
		startSession(t, w, a, map[string]string{"AT": "coordinator"})

		addWorkspace(lead, a.ConnectionID, v+1, "decide", "propose").WantProblem(t, http.StatusBadRequest, "validation_failed")
		addWorkspace(lead, a.ConnectionID, v, "decide", "propose").WantProblem(t, http.StatusConflict, "version_conflict")
		w.Check(t)
	})
}

// TestAddWorkspaceAtAnArcsLevel (B2-G28): a connection at an arcs level
// gains a workspace with the level listed in confirm, as its other powers
// are, and is refused 422 naming it without. The level then applies in the
// workspace too, so only an admin of it gives it (arcs_grant_admin): lead,
// an operator and not an admin of AT, is refused 403, as connection.add
// refuses it; ann, AT's admin and PA's, extends it.
func TestAddWorkspaceAtAnArcsLevel(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		ann := w.Human("ann", apitest.Admin, apitest.PA)
		lead.Call("workspace.create", nil, body{"key": "AT", "name": "Atlas", "admin": "ann"}).WantStatus(t, http.StatusCreated)
		a := w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA), apitest.WithScopes("read", "write", "arcs"))
		v, _ := connectionVersion(t, lead, a.ConnectionID)

		p := addWorkspace(ann, a.ConnectionID, v).WantProblem(t, http.StatusUnprocessableEntity, "confirmation_required")
		if needed, _ := p.Extra["needed"].([]any); len(needed) != 1 || needed[0] != "arcs" {
			t.Errorf("unconfirmed: needed %v, want [arcs]", p.Extra["needed"])
		}
		if r := addWorkspace(lead, a.ConnectionID, v, "arcs"); r.Status != http.StatusForbidden || !strings.Contains(string(r.Body), "access_required") {
			t.Errorf("lead, an operator not an admin of AT: %d %s; want 403 access_required", r.Status, r.Body)
		}
		r := addWorkspace(ann, a.ConnectionID, v, "arcs")
		if r.Status != http.StatusOK {
			t.Fatalf("ann, confirmed: %d %s; want 200", r.Status, r.Body)
		}
		var out api.ConnectionAddWorkspaceOut
		r.JSON(t, &out)
		if _, scopes := connectionVersion(t, lead, a.ConnectionID); strings.Join(out.Workspaces, ",") != "AT,PA" || strings.Join(scopes, ",") != "arcs,read,write" {
			t.Errorf("extended: workspaces %v, scopes %v", out.Workspaces, scopes)
		}
		w.Check(t)
	})
}

// TestAddWorkspaceWhoMay (the coordinator's "who may"): with no request
// from the host, the person widening a connection answers for the agent
// elsewhere. dana, an admin of AT and PA, adds coord-1, whose connection
// holds PA and PB; erin, an admin of AT and only a member of PA, is
// refused 403 naming who can, as she is for a connection that does not
// exist; the agent itself is refused (a person's operation); an operator
// may, and learns a missing connection is missing.
func TestAddWorkspaceWhoMay(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		atlas(t, lead)
		a := w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		dana := w.Human("dana", apitest.Admin, apitest.PA)
		erin := w.Human("erin", apitest.Member, apitest.PA)
		for _, h := range []string{"dana", "erin"} {
			lead.Call("member.add", apitest.P{"ws": "AT"}, body{"handle": h, "access": "admin"}).WantStatus(t, http.StatusCreated)
		}
		v, _ := connectionVersion(t, lead, a.ConnectionID)

		p := addWorkspace(erin, a.ConnectionID, v).WantProblem(t, http.StatusForbidden, "access_required")
		if !strings.Contains(p.Detail, "an admin of AT who also administers a workspace the connection already holds") {
			t.Errorf("refusal: %q", p.Detail)
		}
		missing := "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"
		addWorkspace(erin, missing, v).WantProblem(t, http.StatusForbidden, "access_required")
		addWorkspace(a, a.ConnectionID, v).WantStatus(t, http.StatusForbidden)
		if n := count(t, w, "membership WHERE workspace_id = ? AND actor_id = ?", w.WS("AT"), w.ActorID("coord-1")); n != 0 {
			t.Fatalf("a refused add made the membership")
		}

		addWorkspace(dana, a.ConnectionID, v).WantStatus(t, http.StatusOK)
		addWorkspace(lead, missing, v).WantProblem(t, http.StatusNotFound, "not_found")
		w.Check(t)
	})
}

// TestAddWorkspaceRefusesClosedConnections (review round 1): a revoked, an
// expired and a not-yet-enrolled connection gain no workspace. Each is
// refused 400 saying why, and nothing changes: its version and workspaces,
// the agent's memberships, and no connection.updated.
func TestAddWorkspaceRefusesClosedConnections(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		atlas(t, lead)
		expired := w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		revoked := w.Agent("impl-2", "win-1", "implementer")
		lead.Call("connection.revoke", apitest.P{"id": revoked.ConnectionID}, body{"reason": "Connection retired"}).WantStatus(t, http.StatusOK)
		exec(t, w, "UPDATE connection SET expires_at = ? WHERE id = ?", w.Clock.NowMs()-1, expired.ConnectionID)
		pending := addConnection(t, lead, "coord-1", "box-n", []string{apitest.PA}, "lead", nil).Connection.ID

		for _, c := range []struct{ handle, id, says string }{
			{"impl-2", revoked.ConnectionID, "is revoked"},
			{"coord-1", expired.ConnectionID, "has expired"},
			{"coord-1", pending, "has not been enrolled yet"},
		} {
			v, _ := connectionVersion(t, lead, c.id)
			before := one[string](t, w, "SELECT workspaces FROM connection WHERE id = ?", c.id)
			r := lead.Call("connection.add_workspace", apitest.P{"handle": c.handle, "id": c.id},
				body{"expected_version": v, "workspace": "AT", "roles": []string{"coordinator"}})
			r.WantProblem(t, http.StatusBadRequest, "validation_failed")
			if !strings.Contains(string(r.Body), c.says) {
				t.Errorf("%s: %s; want it to say %q", c.id, r.Body, c.says)
			}
			after, _ := connectionVersion(t, lead, c.id)
			if ws := one[string](t, w, "SELECT workspaces FROM connection WHERE id = ?", c.id); ws != before || after != v ||
				count(t, w, "membership WHERE workspace_id = ? AND actor_id = ?", w.WS("AT"), w.ActorID(c.handle)) != 0 ||
				count(t, w, "event WHERE type = 'connection.updated' AND object_id = ?", c.id) != 0 {
				t.Errorf("%s: a refused add changed something (workspaces %s, version %d from %d)", c.id, ws, after, v)
			}
		}
	})
}

// TestAddWorkspaceEventRolesMerged (review round 1): an agent already a
// member of the workspace keeps its roles and gains the one asked for;
// connection.updated's roles say what the membership holds after.
func TestAddWorkspaceEventRolesMerged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		atlas(t, lead)
		a := w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		lead.Call("member.add", apitest.P{"ws": "AT"}, body{"handle": "coord-1", "access": "agent", "roles": []string{"reviewer"}}).WantStatus(t, http.StatusCreated)
		v, _ := connectionVersion(t, lead, a.ConnectionID)
		addWorkspace(lead, a.ConnectionID, v).WantStatus(t, http.StatusOK)
		if got := one[string](t, w, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", w.WS("AT"), w.ActorID("coord-1")); got != `["reviewer","coordinator"]` {
			t.Errorf("membership roles %s", got)
		}
		ev := one[string](t, w, "SELECT payload FROM event WHERE workspace_id = 0 AND type = 'connection.updated' AND object_id = ?", a.ConnectionID)
		if !strings.Contains(ev, `"roles":{"AT":["reviewer","coordinator"]}`) {
			t.Errorf("connection.updated %s", ev)
		}
		w.Check(t)
	})
}

// listed reads agent.list's rows as c with the query v.
func listed(t testing.TB, c *apitest.Client, v url.Values) map[string]api.AgentView {
	t.Helper()
	var out api.AgentListOut
	c.CallQuery("agent.list", nil, v, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	rows := map[string]api.AgentView{}
	for _, a := range out.Agents {
		rows[a.Handle] = a
	}
	return rows
}

// TestAgentListRowCutAndInWorkspace (review round 1): agent.list cuts a
// row to core.RowBudget, its workspaces to the first that fit by key and
// then its hosts to the first by label, at least one each, with each
// list's count when cut. coord-1 is in 27 workspaces, so its row keeps
// fewer, and its three hosts whole; impl-2's twelve long host labels
// are cut, its one workspace kept whole with no count. With in, each row
// says whether the agent is a member of that workspace, whatever the cut:
// coord-1 is in ZZLAST, last by key and cut from its row. in is read as
// the workspace filter is: an admin of PA may not ask about PB.
func TestAgentListRowCutAndInWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("coord-1", "mac-2", "coordinator", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		w.Agent("impl-2", "win-1", "implementer")
		dana := w.Human("dana", apitest.Admin, apitest.PA)
		keys := []string{apitest.PA, apitest.PB}
		for i := 1; i <= 25; i++ {
			k := fmt.Sprintf("WSPACE%04d", i)
			if i == 25 {
				k = "ZZLAST"
			}
			keys = append(keys, k)
			lead.Call("workspace.create", nil, body{"key": k, "name": "Space " + k, "admin": "lead"}).WantStatus(t, http.StatusCreated)
			lead.Call("member.add", apitest.P{"ws": k}, body{"handle": "coord-1", "access": "agent", "roles": []string{"coordinator"}}).WantStatus(t, http.StatusCreated)
		}
		coordHosts := []string{"host-a-for-coord", "host-b-for-coord", "mac-2"}
		for _, h := range coordHosts[:2] {
			addConnection(t, lead, "coord-1", h, []string{apitest.PA}, "lead", nil)
		}
		implHosts := []string{"win-1"}
		for i := 1; i <= 12; i++ {
			h := fmt.Sprintf("build-host-%02d-with-a-long-label", i)
			implHosts = append(implHosts, h)
			addConnection(t, lead, "impl-2", h, []string{apitest.PA}, "lead", nil)
		}
		sort.Strings(implHosts)
		prefix := func(got, all []string) bool {
			return len(got) <= len(all) && strings.Join(got, ",") == strings.Join(all[:len(got)], ",")
		}

		rows := listed(t, lead, url.Values{"limit": {"200"}, "in": {"ZZLAST"}})
		coord, impl := rows["coord-1"], rows["impl-2"]
		if coord.WorkspacesCount != 27 || len(coord.Workspaces) < 1 || len(coord.Workspaces) >= 27 || !prefix(coord.Workspaces, keys) {
			t.Errorf("coord-1's workspaces %v, count %d; want the first that fit of %d", coord.Workspaces, coord.WorkspacesCount, len(keys))
		}
		if coord.HostsCount != 0 || strings.Join(coord.Hosts, ",") != strings.Join(coordHosts, ",") {
			t.Errorf("coord-1's hosts %v, count %d; want %v whole, the workspaces cut first", coord.Hosts, coord.HostsCount, coordHosts)
		}
		if impl.HostsCount != 13 || len(impl.Hosts) < 1 || len(impl.Hosts) >= 13 || !prefix(impl.Hosts, implHosts) ||
			strings.Join(impl.Workspaces, ",") != apitest.PA || impl.WorkspacesCount != 0 {
			t.Errorf("impl-2's row: hosts %v (count %d), workspaces %v (count %d)", impl.Hosts, impl.HostsCount, impl.Workspaces, impl.WorkspacesCount)
		}
		for h, a := range rows {
			if n := core.EncodedLen(a); n > core.RowBudget {
				t.Errorf("%s's row is %d bytes, over %d", h, n, core.RowBudget)
			}
		}
		if coord.InWorkspace == nil || !*coord.InWorkspace || impl.InWorkspace == nil || *impl.InWorkspace {
			t.Errorf("in ZZLAST: coord-1 %v, impl-2 %v; want true and false", coord.InWorkspace, impl.InWorkspace)
		}
		if a := listed(t, lead, url.Values{"q": {"coord-1"}})["coord-1"]; a.InWorkspace != nil {
			t.Errorf("without in, in_workspace is %v", *a.InWorkspace)
		}
		if a := listed(t, dana, url.Values{"in": {apitest.PA}})["impl-2"]; a.InWorkspace == nil || !*a.InWorkspace {
			t.Errorf("dana, in PA: impl-2's in_workspace %v", a.InWorkspace)
		}
		dana.CallQuery("agent.list", nil, url.Values{"in": {apitest.PB}}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		lead.CallQuery("agent.list", nil, url.Values{"in": {"NOPE"}}, nil).WantProblem(t, http.StatusNotFound, "not_found")
		w.Check(t)
	})
}

// TestAgentListMatchBounded (review round 1): q reads at most 500 live
// connections' host labels; when more match, q is refused 400, naming no
// count, so a non-operator learns nothing of how many connections exist,
// and narrower text is answered.
func TestAgentListMatchBounded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		w.Agent("impl-2", "win-1", "implementer")
		now, by := w.Clock.NowMs(), w.ActorID(apitest.LeadHandle)
		for i := 0; i < 501; i++ {
			exec(t, w, `INSERT INTO connection (id, agent_id, host_label, responsible_human, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, clock.NewID(clock.ConnectionPrefix), w.ActorID("impl-2"), fmt.Sprintf("bulk-%03d", i), by, now, now)
		}
		r := lead.CallQuery("agent.list", nil, url.Values{"q": {"bulk"}}, nil)
		p := r.WantProblem(t, http.StatusBadRequest, "validation_failed")
		if p.Field != "q" || !strings.Contains(p.Detail, "type more of a handle or host label") || strings.ContainsAny(p.Detail+p.Fix, "0123456789") {
			t.Errorf("refusal names a count or no way on: field %q, detail %q, fix %q", p.Field, p.Detail, p.Fix)
		}
		if got := picked(t, lead, "bulk-00"); !strings.HasPrefix(got, "impl-2 [bulk-000 bulk-001") {
			t.Errorf("q bulk-00: %s", got)
		}
	})
}
