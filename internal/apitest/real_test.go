package apitest_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNewRealBuildsTheWorld checks that NewReal builds New's world through
// the real operations on each engine (plan section 9): lead made by
// setup.complete is an operator and admin with role owner of PA and PB; an
// agent on two connections and another person join through agent.create,
// person.create, member.add, connection.add, connection.enroll,
// connection.confirm, session.start and password.link_accept; every check holds, the identity, member and
// config checks included; and each client works.
func TestNewRealBuildsTheWorld(t *testing.T) {
	requireWired(t)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		if !w.Real() {
			t.Fatal("NewReal's world says it is not real")
		}
		ctx := context.Background()
		q := w.Store().R
		lead := w.ActorID(apitest.LeadHandle)
		var operator int64
		if err := q.QueryRowContext(ctx, "SELECT operator FROM actor WHERE id = ?", lead).Scan(&operator); err != nil || operator != 1 {
			t.Errorf("lead is not an operator: %d %v", operator, err)
		}
		for _, key := range []string{apitest.PA, apitest.PB} {
			var access, roles string
			if err := q.QueryRowContext(ctx, "SELECT access, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?",
				w.WS(key), lead).Scan(&access, &roles); err != nil || access != "admin" || roles != `["owner"]` {
				t.Errorf("lead in %s: %s %s %v", key, access, roles, err)
			}
		}
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-1", "box-b", "implementer")
		if a.SessionID == b.SessionID || a.ConnectionID == b.ConnectionID || a.InstallID == b.InstallID || a.Addr == b.Addr {
			t.Errorf("two connections share an id or an address: %+v %+v", a, b)
		}
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		w.Agent("rev-1", "box-c", "reviewer", apitest.OnWorkspaces(apitest.PA, apitest.PB))

		for _, c := range []*apitest.Client{w.Lead(), dev, a, b} {
			c.Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		}
		a.Connection().Call("workspace.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
		var n int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE workspace_id = 0 AND type = 'session.started'").Scan(&n); err != nil || n != 5 {
			t.Errorf("%d session.started events on the instance stream, want 5 (lead, dev-1, three agent sessions): %v", n, err)
		}
		w.Check(t)
	})
}

// TestClientVersionIsTheCLIs: the world's agents send the CLI's own
// version, so a database whose minimum is the CLI's accepts them.
func TestClientVersionIsTheCLIs(t *testing.T) {
	if apitest.ClientVersion != cli.Version {
		t.Fatalf("apitest.ClientVersion is %s; the CLI's version is %s", apitest.ClientVersion, cli.Version)
	}
}
