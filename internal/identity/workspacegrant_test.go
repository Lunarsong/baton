package identity_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The workspace grants' tests (BAT-4, BAT-D134 A): an operator lets
// coord-1, over one connection that holds provision, make a few workspaces.

// connectionOf is an agent's one connection on host.
func connectionOf(t testing.TB, w *apitest.World, handle, host string) string {
	t.Helper()
	return one[string](t, w, "SELECT id FROM connection WHERE agent_id = ? AND host_label = ?", w.ActorID(handle), host)
}

// wgBody is a workspace grant to connection: 3 workspaces, a week, joined as
// implementer; more replaces or adds fields, and a nil one leaves it out.
func wgBody(connection string, more body) body {
	b := body{"connection": connection, "max_count": 3, "expires_in_days": 7, "join": body{"roles": []string{"implementer"}}}
	for k, v := range more {
		if b[k] = v; v == nil {
			delete(b, k)
		}
	}
	return b
}

func giveWG(t testing.TB, by *apitest.Client, b body) api.WorkspaceGrantCreateOut {
	t.Helper()
	var out api.WorkspaceGrantCreateOut
	by.Call("workspace_grant.create", nil, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out
}

func listWG(t testing.TB, c *apitest.Client, p apitest.P) api.WorkspaceGrantListOut {
	t.Helper()
	var out api.WorkspaceGrantListOut
	c.Call("workspace_grant.list", p, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	return out
}

// secondOperator is dev-9, whom lead lets run the server too.
func secondOperator(t testing.TB, w *apitest.World) *apitest.Client {
	t.Helper()
	c := w.Human("dev-9", apitest.Admin, apitest.PA)
	setPerson(t, w.Lead(), "dev-9", body{"operator": true})
	return c
}

func setPerson(t testing.TB, by *apitest.Client, handle string, change body) {
	t.Helper()
	var p api.PersonGetOut
	by.Call("person.get", apitest.P{"handle": handle}, nil).WantStatus(t, http.StatusOK).JSON(t, &p)
	change["expected_version"] = p.Person.Version
	by.Call("person.update", apitest.P{"handle": handle}, change).WantStatus(t, http.StatusOK)
}

// TestWorkspaceGrantGiven: an operator gives a grant and reads it back
// whole; no one else gives, ends or proposes one, and an agent reads its own
// alone (guard workspace_grant_seen).
func TestWorkspaceGrantGiven(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, admin := w.Lead(), w.Human("dev-1", apitest.Admin, apitest.PA)
		coord := coordinator(w, "read", "write", "propose", "provision")
		other := w.Agent("impl-1", "box-i", "implementer", apitest.WithScopes("read", "write", "provision"))
		w.Agent("impl-2", "box-j", "implementer")
		conn := connectionOf(t, w, "coord-1", "box-c")

		form := listWG(t, lead, apitest.P{"connections": "true"})
		var offered []string
		for _, c := range form.Connections {
			offered = append(offered, c.Agent+" "+c.HostLabel+" "+strings.Join(c.Scopes, ",")+c.Grant)
		}
		if want := []string{"coord-1 box-c propose,provision,read,write", "impl-1 box-i provision,read,write"}; !slices.Equal(offered, want) || form.ConnectionsTotal != 2 {
			t.Errorf("the form offers %q (%d), want %q", offered, form.ConnectionsTotal, want)
		}

		g := giveWG(t, lead, wgBody(conn, body{"key_prefix": "X", "join": body{"roles": []string{"implementer"}, "scopes": form.Connections[0].Scopes}}))
		if g.Agent != "coord-1" || !slices.Equal(g.Scopes, form.Connections[0].Scopes) || g.ExpiresAt != w.Clock.NowMs()+7*24*3600*1000 {
			t.Errorf("the grant given: %+v", g)
		}
		list := listWG(t, lead, apitest.P{"connections": "true"})
		if len(list.Grants) != 1 || list.Connections[0].Grant != g.Grant.ID {
			t.Fatalf("lead reads %+v", list)
		}
		r := list.Grants[0]
		if r.State != "live" || r.Agent != "coord-1" || r.HostLabel != "box-c" || r.Giver != "lead" || r.MaxCount != 3 || r.UsedCount != 0 || r.KeyPrefix != "X" ||
			fmt.Sprint(r.JoinRoles) != "[implementer]" || !slices.Equal(r.JoinScopes, g.Scopes) || r.JoinChanged || r.ExpiresAt != g.ExpiresAt || r.EndedAt != 0 {
			t.Errorf("lead reads %+v", r)
		}
		own := listWG(t, coord, apitest.P{"connections": "true"})
		if len(own.Grants) != 1 || own.Grants[0].ID != g.Grant.ID || own.Connections != nil {
			t.Errorf("coord-1 reads %+v, want its grant and no connection", own)
		}
		for who, c := range map[string]*apitest.Client{"impl-1": other, "dev-1, no operator": admin} {
			if l := listWG(t, c, apitest.P{"connections": "true"}); l.Total != 0 || len(l.Grants) != 0 || l.Connections != nil {
				t.Errorf("%s reads %+v", who, l)
			}
		}

		end := apitest.P{"id": g.Grant.ID}
		coord.Call("workspace_grant.create", nil, wgBody(conn, body{"idempotency_key": useKey()})).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		coord.Call("workspace_grant.end", end, body{"idempotency_key": useKey()}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		admin.Call("workspace_grant.create", nil, wgBody(conn, nil)).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		admin.Call("workspace_grant.end", end, body{}).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		for _, op := range []string{"workspace_grant.create", "workspace_grant.end"} {
			coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": useKey(), "operation": op, "params": body{}, "body": body{}}).
				WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		}

		lead.Call("workspace_grant.end", end, body{}).WantStatus(t, http.StatusOK)
		lead.Call("workspace_grant.end", end, body{}).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		if r := listWG(t, lead, nil).Grants[0]; r.State != "ended" || r.EndReason != "ended" || r.EndedBy != "lead" || r.EndedAt == 0 || r.Version != 2 {
			t.Errorf("once ended: %+v", r)
		}
		w.Check(t)
	})
}

// TestWorkspaceGrantRefused: what no grant is given for: too many
// workspaces or days, a connection that can't use one (guard
// workspace_grant_provision), one that has one (guard workspace_grant_one),
// a role that is more than a label (guard workspace_join_roles), and
// permissions other than the giver was shown.
func TestWorkspaceGrantRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coordinator(w)
		w.Agent("impl-2", "box-j", "implementer")
		conn := connectionOf(t, w, "coord-1", "box-c")
		refused := func(what string, b body, field string) {
			t.Helper()
			r := lead.Call("workspace_grant.create", nil, b)
			if (r.Status != http.StatusBadRequest && r.Status != http.StatusUnprocessableEntity) || !strings.Contains(string(r.Body), `"field":"`+field+`"`) {
				t.Errorf("%s: %d %s, want a refusal naming %s", what, r.Status, r.Body, field)
			}
		}
		refused("6 workspaces", wgBody(conn, body{"max_count": 6}), "max_count")
		refused("31 days", wgBody(conn, body{"expires_in_days": 31}), "expires_in_days")
		refused("a connection without provision", wgBody(connectionOf(t, w, "impl-2", "box-j"), body{"join": nil}), "connection")
		refused("no connection", wgBody("c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", nil), "connection")
		for _, role := range []string{"admin", "Owner", "co-ordinator", "0perator"} {
			refused("role "+role, wgBody(conn, body{"join": body{"roles": []string{"implementer", role}}}), "join.roles")
		}
		refused("other permissions", wgBody(conn, body{"join": body{"roles": []string{"implementer"}, "scopes": []string{"read", "provision"}}}), "join.scopes")

		first := giveWG(t, lead, wgBody(conn, nil))
		refused("a second one", wgBody(conn, nil), "connection")
		lead.Call("workspace_grant.end", apitest.P{"id": first.Grant.ID}, body{}).WantStatus(t, http.StatusOK)
		second := giveWG(t, lead, wgBody(conn, nil))
		// One that is over, though no one ended it, is no hindrance.
		exec(t, w, "UPDATE workspace_grant SET expires_at = ? WHERE id = ?", w.Clock.NowMs(), second.Grant.ID)
		lead.Call("workspace_grant.end", apitest.P{"id": second.Grant.ID}, body{}).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		giveWG(t, lead, wgBody(conn, body{"join": nil}))
		if n := count(t, w, "workspace_grant"); n != 3 {
			t.Errorf("%d grants, want 3", n)
		}
		// Those over are listed after the live one, for 30 days.
		states := func() string {
			var out []string
			for _, g := range listWG(t, lead, nil).Grants {
				out = append(out, g.State)
			}
			return strings.Join(out, " ")
		}
		if got := states(); got != "live expired ended" && got != "live ended expired" {
			t.Errorf("listed: %s", got)
		}
		const day = 24 * 3600 * 1000
		exec(t, w, "UPDATE workspace_grant SET ended_at = ? WHERE id = ?", w.Clock.NowMs()-30*day, first.Grant.ID)
		exec(t, w, "UPDATE workspace_grant SET expires_at = ? WHERE id = ?", w.Clock.NowMs()-29*day, second.Grant.ID)
		if got := states(); got != "live expired" {
			t.Errorf("a month on, listed: %s", got)
		}
	})
}

// TestWorkspaceGrantEnds: a grant ends for good once its giver no longer
// runs the server or is disabled, its agent is disabled, or its connection
// is revoked or gets another token (guard workspace_grant_ends).
func TestWorkspaceGrantEnds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead, giver := w.Lead(), secondOperator(t, w)
		coord := coordinator(w)
		conn := connectionOf(t, w, "coord-1", "box-c")
		ended := func(g api.WorkspaceGrantCreateOut, reason, by string) {
			t.Helper()
			l := listWG(t, lead, nil)
			i := slices.IndexFunc(l.Grants, func(r api.WorkspaceGrantRow) bool { return r.ID == g.Grant.ID })
			if r := l.Grants[i]; r.State != "ended" || r.EndReason != reason || r.EndedBy != by || r.EndedAt == 0 {
				t.Errorf("%s: %+v", reason, r)
			}
			if n := count(t, w, "event WHERE workspace_id = 0 AND type = 'workspace_grant.ended' AND object_id = ?", g.Grant.ID); n != 1 {
				t.Errorf("%s: %d workspace_grant.ended", reason, n)
			}
		}

		// The giver's right, taken and given back.
		g := giveWG(t, giver, wgBody(conn, nil))
		setPerson(t, lead, "dev-9", body{"display_name": "Dev Nine"})
		if r := listWG(t, lead, nil).Grants[0]; r.State != "live" {
			t.Errorf("after another name: %+v", r)
		}
		setPerson(t, lead, "dev-9", body{"operator": false})
		setPerson(t, lead, "dev-9", body{"operator": true})
		ended(g, "giver", "lead")
		w.Audit(t)

		// The connection's token, replaced.
		d := newDevice(4, "box-f")
		b := askBody(d, "coord-4", true, map[string]string{apitest.PA: "coordinator"})
		ask(t, w, d, b)
		approve(t, lead, d, body{"confirm": []string{"new_address", "new_agent"}}).WantStatus(t, http.StatusOK)
		var held api.ConnectionEnrollOut
		pickup(w, d).WantStatus(t, http.StatusCreated).JSON(t, &held)
		exec(t, w, `UPDATE connection SET scopes = '["read","write","provision"]' WHERE id = ?`, held.Connection.ID)
		g = giveWG(t, lead, wgBody(held.Connection.ID, nil))
		e := &device{addr: d.addr, install: d.install, host: "box-f", proof: held.ConnectionToken}
		ask(t, w, e, askBody(e, "coord-4", false, map[string]string{apitest.PB: "implementer"}))
		approve(t, lead, e, body{"confirm": []string{"existing_agent", "provision"}}).WantStatus(t, http.StatusOK)
		w.Token(e.out.RequestCode).From(e.addr).Call("connection.enroll", nil, body{"install_id": e.install, "host_label": e.host,
			"client_version": "1.0.0", "replace": true, "proof": held.ConnectionToken}).WantStatus(t, http.StatusCreated)
		ended(g, "connection_replaced", "coord-4")

		// The connection, then the agent, then the giver's account.
		g = giveWG(t, lead, wgBody(held.Connection.ID, nil))
		lead.Call("connection.revoke", apitest.P{"handle": "coord-4", "id": held.Connection.ID}, body{"reason": "The host is gone"}).WantStatus(t, http.StatusOK)
		ended(g, "connection_revoked", "lead")
		// By an admin who runs no server, from a connection that lives on in
		// a workspace its agent made.
		g = giveWG(t, lead, wgBody(conn, body{"max_count": 2}))
		makeWS(coord, g.Grant.ID, "XA", nil).WantStatus(t, http.StatusCreated)
		var gone api.ConnectionRevokeOut
		w.Human("dev-7", apitest.Admin, apitest.PA).Call("connection.revoke", apitest.P{"handle": "coord-1", "id": conn}, body{"reason": "Not here"}).
			WantStatus(t, http.StatusOK).JSON(t, &gone)
		if gone.Connection.Revoked {
			t.Fatalf("an admin of PA alone revoked the whole connection: %+v", gone)
		}
		ended(g, "connection_revoked", "dev-7")
		makeWS(coord, g.Grant.ID, "XB", nil).WantProblem(t, http.StatusForbidden, "grant_exceeded")
		g = giveWG(t, lead, wgBody(conn, nil))
		setAgent := func(disabled bool) {
			var a api.AgentGetOut
			lead.Call("agent.get", apitest.P{"handle": "coord-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &a)
			lead.Call("agent.update", apitest.P{"handle": "coord-1"}, body{"expected_version": a.Agent.Version, "disabled": disabled}).WantStatus(t, http.StatusOK)
		}
		setAgent(true)
		setAgent(false)
		ended(g, "agent", "lead")
		g = giveWG(t, giver, wgBody(conn, nil))
		setPerson(t, lead, "dev-9", body{"disabled": true})
		setPerson(t, lead, "dev-9", body{"disabled": false})
		ended(g, "giver", "lead")
	})
}

// TestWorkspaceGrantRowFits: the widest grant's row is within the bytes the
// reference states, and a page of them within 8 KB, paged without a gap.
func TestWorkspaceGrantRowFits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		coordinator(w)
		conn := connectionOf(t, w, "coord-1", "box-c")
		long := strings.Repeat("x", 39)
		var roles []string
		for i := range 5 {
			roles = append(roles, fmt.Sprintf("%s%d", long, i))
		}
		scopes := `["read","write","claim","decide","propose","provision","attach","arcs_propose","arcs","arcs_approve"]`
		exec(t, w, "UPDATE connection SET scopes = ?, host_label = ? WHERE id = ?", scopes, long+"h", conn)
		exec(t, w, "UPDATE actor SET handle = ? WHERE handle = 'coord-1'", long+"a")
		const grants = 9
		for i := range grants {
			g := giveWG(t, lead, wgBody(conn, body{"max_count": 5, "key_prefix": "XXXXXXXXX", "join": body{"roles": roles}}))
			lead.Call("workspace_grant.end", apitest.P{"id": g.Grant.ID}, body{}).WantStatus(t, http.StatusOK)
			exec(t, w, "UPDATE workspace_grant SET created_at = created_at + ? WHERE id = ?", i, g.Grant.ID)
		}
		seen := map[string]bool{}
		for p := (apitest.P{}); ; {
			r := lead.Call("workspace_grant.list", p, nil).WantStatus(t, http.StatusOK)
			var l api.WorkspaceGrantListOut
			if err := json.Unmarshal(r.Body, &l); err != nil {
				t.Fatal(err)
			}
			if len(r.Body) > core.PageBudget+1 {
				t.Errorf("a page of %d bytes", len(r.Body))
			}
			for _, g := range l.Grants {
				seen[g.ID] = true
				for i := range 5 {
					g.Made = append(g.Made, api.WorkspaceGrantMade{Workspace: fmt.Sprintf("XXXXXXXXX%d", i), At: g.CreatedAt})
				}
				g.EndedBy, g.EndReason, g.State = long+"b", "connection_replaced", "used_up"
				if n := core.EncodedLen(&g); n > api.WorkspaceGrantRowMax {
					t.Errorf("a row of %d bytes, want at most %d", n, api.WorkspaceGrantRowMax)
				}
			}
			if l.NextCursor == "" {
				break
			}
			p = apitest.P{"cursor": l.NextCursor}
		}
		if len(seen) != grants {
			t.Errorf("the pages hold %d grants, want %d", len(seen), grants)
		}
	})
}
