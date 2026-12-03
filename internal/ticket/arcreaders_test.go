package ticket_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcReadersUseArcWorkflow (R222): the readers outside ticket judge an
// arc's state by the arc workflow. Dropped, closed there and unknown to
// the config's workflow, leaves workspace.list's open count and makes an
// open wait (I17) and an open item (F1) on the arc a violation; Shaping,
// active there, makes a session's unhanded claim on the arc refuse
// session.end with handoff_required.
func TestArcReadersUseArcWorkflow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx := context.Background()
		setState := func(arc, state string) {
			t.Helper()
			n, _ := strconv.Atoi(strings.TrimPrefix(arc, apitest.PA+"-"))
			if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?",
				state, w.WS(apitest.PA), n); err != nil {
				t.Fatal(err)
			}
		}
		open := func() int {
			t.Helper()
			var out api.WorkspaceListOut
			w.lead.Call("workspace.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, s := range out.Workspaces {
				if s.Key == apitest.PA {
					return s.OpenTickets
				}
			}
			t.Fatal("PA is not listed")
			return 0
		}
		w.Human("dev-1", apitest.Member, apitest.PA)
		before := open()
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		w.lead.Call("wait.add", apitest.P{"key": arc}, body{"idempotency_key": "arc-wait", "kind": "actor",
			"target": "dev-1"}).WantStatus(t, http.StatusCreated)
		w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "Name the children"}).WantStatus(t, http.StatusCreated)
		setState(arc, "dropped")
		if n := open(); n != before {
			t.Errorf("a dropped arc: workspace.list counts %d open tickets, want %d", n, before)
		}
		for _, name := range []string{"an open wait on a done or closed ticket (I17)", "an open item on a done or closed ticket (F1)"} {
			found := false
			for _, c := range w.App.Checks() {
				if c.Name == name {
					found = true
					if err := c.Run(ctx, w.Store().R); err == nil {
						t.Errorf("check %q passes with the open one on a dropped arc", name)
					}
				}
			}
			if !found {
				t.Errorf("no check %q", name)
			}
		}

		shaped := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Search rewrite"})
		setState(shaped, "shaping")
		planner := w.Agent("planner-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		planner.Call("claim.take", apitest.P{"key": shaped}, body{}).WantSuccess(t)
		p := planner.Call("session.end", apitest.P{"id": planner.SessionID}, body{}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		if !strings.Contains(p.Detail, shaped) && (len(p.Violations) == 0 || !strings.Contains(p.Violations[0].Detail, shaped)) {
			t.Errorf("handoff_required %+v, want it naming %s", p, shaped)
		}
	})
}
