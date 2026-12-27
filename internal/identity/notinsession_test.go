package identity_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWorkspaceNotInSession (R224, BAT-71): an agent that is a member of a
// workspace its connection holds, in a session that does not act there,
// gets 403 workspace_not_in_session, on a stream's workspace, on
// lint.check's and on an event.list cursor's (R235): the detail names the session's workspaces, and the fix
// starts the session again with its role and one in the workspace. Every
// other case keeps the 404 of an unknown workspace word for word: a
// workspace outside the connection, one the agent is not a member of, and
// a web session's. Guard workspace_not_in_session.
func TestWorkspaceNotInSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		both := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		var out api.SessionStartOut
		both.Connection().Call("session.start", nil, body{"acting_roles": body{apitest.PA: "implementer"}, "install_id": both.InstallID,
			"host_label": both.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		inPA := both.WithToken(out.SessionToken)

		// session.get names the connection's other workspaces, which the
		// session does not act in (guard session_get_other_workspaces).
		var got api.SessionGetOut
		inPA.Call("session.get", apitest.P{"id": out.Session.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if strings.Join(got.Session.OtherWorkspaces, ",") != apitest.PB {
			t.Errorf("session.get other_workspaces %v; want [PB]", got.Session.OtherWorkspaces)
		}

		lists := func(c *apitest.Client, ws string) *apitest.Response {
			return c.Call("ticket.list", apitest.P{"ws": ws}, nil)
		}
		// event.list's cursors (R235): one names a workspace the session
		// acts in, the other one it does not.
		polls := func(c *apitest.Client, after string) *apitest.Response {
			return c.Call("event.list", apitest.P{"after": after, "wait": "1"}, nil)
		}
		for _, r := range []*apitest.Response{lists(inPA, apitest.PB), polls(inPA, apitest.PA+":0,"+apitest.PB+":0"),
			inPA.Call("lint.check", nil, body{"workspace": apitest.PB, "text": "Totals follow the decided order."})} {
			p := r.WantProblem(t, http.StatusForbidden, "workspace_not_in_session")
			if p.Detail != "impl-1's session acts in PA, not in PB." {
				t.Errorf("%s: detail %q; want the session's workspaces named", r.Op, p.Detail)
			}
			if want := "Start a session that also acts in PB: baton session start --replace --role PA=implementer --role PB=implementer."; p.Fix != want {
				t.Errorf("%s: fix %q; want %q", r.Op, p.Fix, want)
			}
			if acts, _ := p.Extra["session_workspaces"].([]any); len(acts) != 1 || acts[0] != apitest.PA {
				t.Errorf("%s: session_workspaces %v; want [PA]", r.Op, p.Extra["session_workspaces"])
			}
			if p.WhoCan.Credential != "connection_token" || len(p.WhoCan.Actors) != 1 || p.WhoCan.Actors[0] != "impl-1" {
				t.Errorf("%s: who_can %+v; want impl-1 on its connection token", r.Op, p.WhoCan)
			}
		}

		// Every other case: the unknown workspace's 404, word for word.
		other := w.Agent("impl-1", "box-b", "implementer") // a member of PB, on a connection that holds PA alone
		stranger := w.Agent("rev-1", "box-c", "reviewer")  // a member of PA alone
		pat := w.Human("pat", apitest.Member, apitest.PA)  // a web session, a member of PA alone
		for name, c := range map[string]*apitest.Client{"outside the connection": other, "not a member": stranger, "a web session": pat} {
			unknown := lists(c, "QZ")
			unknown.WantProblem(t, http.StatusNotFound, "not_found")
			got := lists(c, apitest.PB)
			got.WantProblem(t, http.StatusNotFound, "not_found")
			if want := strings.ReplaceAll(string(unknown.Body), "QZ", apitest.PB); string(got.Body) != want {
				t.Errorf("%s: %s; want the unknown workspace's 404, %s", name, got.Body, want)
			}
			unknown = polls(c, "QZ:0")
			if p := unknown.WantProblem(t, http.StatusNotFound, "not_found"); p.Extra["workspace"] != "QZ" {
				t.Errorf("%s: event.list's 404 names workspace %v; want QZ", name, p.Extra["workspace"])
			}
			got = polls(c, apitest.PB+":0")
			got.WantProblem(t, http.StatusNotFound, "not_found")
			if want := strings.ReplaceAll(string(unknown.Body), "QZ", apitest.PB); string(got.Body) != want {
				t.Errorf("%s: event.list %s; want the unknown workspace's 404, %s", name, got.Body, want)
			}
		}
		// The session's own cursors: an unknown workspace keeps its 404,
		// and the workspace it acts in reads.
		polls(inPA, apitest.PA+":0,QZ:0").WantProblem(t, http.StatusNotFound, "not_found")
		polls(inPA, apitest.PA+":0").WantStatus(t, http.StatusOK)
	})
}

// TestSessionStartNamesTheWorkspaceGone: a start that names a workspace
// unknown, archived or left, or a role not held there, says which in its
// refusal's workspace member, so the agent starts in the others (BAT-303).
// Guard session_start_gone.
func TestSessionStartNamesTheWorkspaceGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		c := w.Agent("impl-1", "box-a", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB)).Connection()
		role := "implementer"
		refused := func(what, key string, status int, code string) {
			t.Helper()
			r := c.Call("session.start", nil, startBody(c, map[string]string{apitest.PA: "implementer", key: role}))
			if p := r.WantProblem(t, status, code); p.Extra["workspace"] != key {
				t.Errorf("%s: the refusal names workspace %v; want %s", what, p.Extra["workspace"], key)
			}
		}
		refused("unknown", "ZZ", http.StatusNotFound, "not_found")
		role = "reviewer"
		refused("a role not held", apitest.PB, http.StatusForbidden, "role_not_held")
		role = "implementer"
		exec(t, w, "UPDATE workspace SET archived_at = 1 WHERE key = ?", apitest.PB)
		refused("archived", apitest.PB, http.StatusConflict, "workspace_archived")
		exec(t, w, "UPDATE workspace SET archived_at = NULL WHERE key = ?", apitest.PB)
		exec(t, w, "DELETE FROM membership WHERE workspace_id = (SELECT id FROM workspace WHERE key = ?) AND actor_id = (SELECT id FROM actor WHERE handle = 'impl-1')", apitest.PB)
		refused("left", apitest.PB, http.StatusNotFound, "not_found")
		c.Call("session.start", nil, startBody(c, implementerInPA)).WantStatus(t, http.StatusCreated)
	})
}
