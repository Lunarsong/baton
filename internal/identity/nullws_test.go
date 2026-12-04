package identity_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// outcome is what a call came back with: its status and any problem code.
func outcome(t *testing.T, r *apitest.Response) string {
	t.Helper()
	var p struct {
		Code string `json:"code"`
	}
	if r.Status >= 400 {
		_ = json.Unmarshal(r.Body, &p)
	}
	return http.StatusText(r.Status) + " " + p.Code
}

// TestNullWorkspacesReachNone (BAT-250): a session, connection or personal
// token whose stored workspace list is JSON null reaches no workspace, as an
// empty list does. A session or connection token's workspace.get in PA is
// refused as with [], and workspace.list, an instance-level read, still
// answers and lists none. A personal token, which only starts sessions, is
// refused a session acting in PA as with [] (a pin: that check was never
// open).
func TestNullWorkspacesReachNone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, tid := personalToken(t, dev, []string{apitest.PA})
		get := func(c *apitest.Client) func() *apitest.Response {
			return func() *apitest.Response { return c.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil) }
		}
		start := func() *apitest.Response {
			return w.Token(tok).From("192.0.2.10").Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"},
				"install_id": newInstall(), "host_label": "box-d", "client_version": "1.0.0"})
		}
		for _, k := range []struct {
			kind, where, arg string
			op               func() *apitest.Response
			list             *apitest.Client
		}{
			{"session_token", "connection_id = ? AND kind = 'session_token'", agent.ConnectionID, get(agent), agent},
			{"connection_token", "connection_id = ? AND kind = 'connection_token'", agent.ConnectionID, get(agent.Connection()), agent.Connection()},
			{"personal_token", "id = ?", tid, start, nil},
		} {
			var was string
			if err := w.Store().W.QueryRowContext(context.Background(), "SELECT workspaces FROM credential WHERE "+k.where, k.arg).Scan(&was); err != nil {
				t.Fatal(err)
			}
			k.op().WantSuccess(t)
			got := map[string]string{}
			for _, list := range []string{"[]", "null"} {
				exec(t, w, "UPDATE credential SET workspaces = ? WHERE "+k.where, list, k.arg)
				r := k.op()
				if r.Status < 400 {
					t.Errorf("%s with workspaces %s: its call in PA is %d, want a refusal", k.kind, list, r.Status)
				}
				got[list] = outcome(t, r)
				if k.list == nil {
					continue
				}
				var out api.WorkspaceListOut
				k.list.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
				if len(out.Workspaces) != 0 {
					t.Errorf("%s with workspaces %s: workspace.list lists %d workspaces, want none", k.kind, list, len(out.Workspaces))
				}
			}
			if got["null"] != got["[]"] {
				t.Errorf("%s: its call with null is %q, with [] %q", k.kind, got["null"], got["[]"])
			}
			exec(t, w, "UPDATE credential SET workspaces = ? WHERE "+k.where, was, k.arg)
		}
		w.Check(t)
	})
}

// TestNullWorkspacesEnrolment (BAT-250): a connection whose stored
// workspace list is null enrols into a connection token that reaches no
// workspace. A pin: the code's own list is never read, and the token's list
// is written as [] from the null, so this was never red.
func TestNullWorkspacesEnrolment(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		w.Agent("impl-1", "box-a", "implementer")
		added := addConnection(t, w.Lead(), "impl-1", "box-n", []string{apitest.PA}, "lead", nil)
		exec(t, w, "UPDATE connection SET workspaces = 'null' WHERE id = ?", added.Connection.ID)
		exec(t, w, "UPDATE credential SET workspaces = 'null' WHERE connection_id = ? AND kind = 'enrolment_code'", added.Connection.ID)
		var out api.ConnectionEnrollOut
		enroll(w, added.EnrolmentCode, "10.20.0.9", newInstall(), "box-n").WantStatus(t, http.StatusCreated).JSON(t, &out)
		c := w.Token(out.ConnectionToken).From("10.20.0.9")
		if r := c.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil); r.Status < 400 {
			t.Errorf("the enrolled token with a null list: workspace.get in PA is %d, want a refusal", r.Status)
		}
		var list api.WorkspaceListOut
		c.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Workspaces) != 0 {
			t.Errorf("the enrolled token with a null list lists %d workspaces, want none", len(list.Workspaces))
		}
		exec(t, w, "UPDATE connection SET workspaces = '[]' WHERE id = ?", added.Connection.ID)
		exec(t, w, "UPDATE credential SET workspaces = '[]' WHERE connection_id = ? AND kind = 'enrolment_code'", added.Connection.ID)
		w.Check(t)
	})
}

// TestNullScopesHoldNone (BAT-250): a session, connection or personal token
// whose stored scopes list is JSON null holds no scope, as an empty list
// does, never every scope: a write (ticket.create in PA, or a personal
// token's session.start) is refused, and a read (workspace.get) answers as
// it does with [].
func TestNullScopesHoldNone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		dev := w.HumanWithRoles("dev-1", apitest.Member, []string{"implementer"}, apitest.PA)
		tok, tid := personalToken(t, dev, []string{apitest.PA})
		n := 0
		create := func(c *apitest.Client) func() *apitest.Response {
			return func() *apitest.Response {
				n++
				return c.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Null scopes", "idempotency_key": fmt.Sprintf("PA:t:null-%d", n)})
			}
		}
		get := func(c *apitest.Client) func() *apitest.Response {
			return func() *apitest.Response { return c.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil) }
		}
		start := func() *apitest.Response {
			return w.Token(tok).From("192.0.2.10").Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: "implementer"},
				"install_id": newInstall(), "host_label": "box-d", "client_version": "1.0.0"})
		}
		for _, k := range []struct {
			kind, where, arg string
			write, read      func() *apitest.Response
		}{
			{"session_token", "connection_id = ? AND kind = 'session_token'", agent.ConnectionID, create(agent), get(agent)},
			{"connection_token", "connection_id = ? AND kind = 'connection_token'", agent.ConnectionID, create(agent.Connection()), get(agent.Connection())},
			{"personal_token", "id = ?", tid, start, nil},
		} {
			var was string
			if err := w.Store().W.QueryRowContext(context.Background(), "SELECT scopes FROM credential WHERE "+k.where, k.arg).Scan(&was); err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, list := range []string{"[]", "null"} {
				exec(t, w, "UPDATE credential SET scopes = ? WHERE "+k.where, list, k.arg)
				r := k.write()
				if r.Status < 400 {
					t.Errorf("%s with scopes %s: its write is %d, want a refusal", k.kind, list, r.Status)
				}
				got[list] = outcome(t, r)
				if k.read != nil {
					got[list] += " / " + outcome(t, k.read())
				}
			}
			if got["null"] != got["[]"] {
				t.Errorf("%s: with null scopes %q, with [] %q", k.kind, got["null"], got["[]"])
			}
			exec(t, w, "UPDATE credential SET scopes = ? WHERE "+k.where, was, k.arg)
		}
		w.Check(t)
	})
}
