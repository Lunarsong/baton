package identity_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestGetScope: agent.get, person.get, connection.get, session.get and token.get, the
// operations a cut row names for the whole of it (slice 1 ruling R14), show
// each caller exactly what its list shows it; anything else is the 404 of
// an unknown id. Guard get_scope.
func TestGetScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		adminA := w.Human("adm-a", apitest.Admin, apitest.PA)
		adminB := w.Human("adm-b", apitest.Admin, apitest.PB)
		member := w.Human("dev-1", apitest.Member, apitest.PA)
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PB))
		_, tokenA := personalToken(t, adminA, []string{apitest.PA})

		ok := func(c *apitest.Client, op string, p apitest.P) {
			t.Helper()
			c.Call(op, p, nil).WantStatus(t, http.StatusOK)
		}
		unknown := func(c *apitest.Client, op string, p apitest.P) {
			t.Helper()
			c.Call(op, p, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		}

		// agent.get and person.get: an operator any; an admin those in
		// its workspaces; anyone else is refused, as the lists refuse. A
		// handle of the other kind is an unknown one.
		ok(lead, "agent.get", apitest.P{"handle": "impl-2"})
		ok(adminA, "agent.get", apitest.P{"handle": "impl-1"})
		unknown(adminA, "agent.get", apitest.P{"handle": "impl-2"})
		unknown(adminA, "agent.get", apitest.P{"handle": "nobody-zz"})
		unknown(lead, "agent.get", apitest.P{"handle": "dev-1"})
		member.Call("agent.get", apitest.P{"handle": "impl-1"}, nil).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		ok(lead, "person.get", apitest.P{"handle": "adm-b"})
		ok(adminA, "person.get", apitest.P{"handle": "dev-1"})
		unknown(adminA, "person.get", apitest.P{"handle": "adm-b"})
		unknown(lead, "person.get", apitest.P{"handle": "impl-1"})
		member.Call("person.get", apitest.P{"handle": "dev-1"}, nil).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)

		// connection.get: an operator any; an admin those listing its
		// workspaces; a human those it is responsible for.
		ok(lead, "connection.get", apitest.P{"id": b.ConnectionID})
		ok(adminA, "connection.get", apitest.P{"id": a.ConnectionID})
		unknown(adminA, "connection.get", apitest.P{"id": b.ConnectionID})
		unknown(member, "connection.get", apitest.P{"id": a.ConnectionID})

		// session.get: a session token its own actor's; an admin those
		// of actors in its workspaces; an operator any.
		ok(lead, "session.get", apitest.P{"id": b.SessionID})
		ok(adminA, "session.get", apitest.P{"id": a.SessionID})
		unknown(adminA, "session.get", apitest.P{"id": b.SessionID})
		ok(a, "session.get", apitest.P{"id": a.SessionID})
		unknown(a, "session.get", apitest.P{"id": b.SessionID})

		// token.get: the owner's own only.
		ok(adminA, "token.get", apitest.P{"id": tokenA})
		unknown(adminB, "token.get", apitest.P{"id": tokenA})
		unknown(lead, "token.get", apitest.P{"id": tokenA})
	})
}
