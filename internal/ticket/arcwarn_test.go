package ticket_test

import (
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/focus"
	"baton/internal/store"
	"baton/internal/testenv"
)

// warnings is focus.validate's warnings for b as lead: each code with its
// field.
func (w *world) warnings(b body) []string {
	w.t.Helper()
	var out api.FocusValidateOut
	w.lead.Call("focus.validate", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var got []string
	for _, v := range out.Warnings {
		got = append(got, v.Code+" "+v.Field)
	}
	return got
}

// TestNoReadyWorkWarns (arcs plan, section 2's warnings): an arc in Now
// with no ticket an agent could take now is warned arc_no_ready_work at
// its row, never refused; once a ticket under it is ready, the warning
// goes. A ready ticket deeper under the arc counts for it.
func TestNoReadyWorkWarns(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		w.setState(w.child(w.child(a, "Totals"), "Fix the total"), "ready")
		task := w.child(b, "Index the titles")
		f := body{"now": []body{{"arc": a}, {"arc": b}}}
		if got := w.warnings(f); !slices.Equal(got, []string{focus.WarningNoReadyWork + " now[1].arc"}) {
			t.Errorf("warnings %v; want %s on now[1].arc alone", got, focus.WarningNoReadyWork)
		}
		w.setState(task, "ready")
		if got := w.warnings(f); len(got) != 0 {
			t.Errorf("warnings %v once %s is ready; want none", got, task)
		}
	})
}

// TestPlannerCountsUnderArc (R229): a planner's claim on an arc in Now is
// work on that arc. The arc's row shows the agent, its at least is met,
// and it is not warned arc_no_ready_work while the planner holds it,
// though its only child waits in backlog.
func TestPlannerCountsUnderArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("shaping", "Checkout")
		w.child(arc, "Fix the total")
		w.changeFocus(body{"now": []body{{"arc": arc}}})
		f := body{"now": []body{{"arc": arc, "at_least": 1}}}
		row := func(agents, waiting int, warned []string) {
			t.Helper()
			g := w.focus()
			if g.Now[0].Agents != agents || g.MinimumsWaiting != waiting {
				t.Errorf("%s's row shows %d agents, minimums_waiting %d; want %d and %d", arc, g.Now[0].Agents, g.MinimumsWaiting, agents, waiting)
			}
			if got := w.warnings(f); !slices.Equal(got, warned) {
				t.Errorf("warnings %v; want %v", got, warned)
			}
		}
		row(0, 1, []string{focus.WarningNoReadyWork + " now[0].arc"})
		planner := w.Agent("planner-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		planner.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		row(1, 0, nil)
	})
}

// TestCapacityWarningCountsAgents (R227; arcs plan, section 2):
// capacity_below_held counts agents' claims only. With a person's claim
// and two agents', Capacity 2 warns nothing and Capacity 1 warns.
func TestCapacityWarningCountsAgents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 3} })
		arc := w.arcIn("building", "Checkout")
		var tasks []string
		for _, title := range []string{"Fix the total", "Fix the tax", "Fix the rounding"} {
			tasks = append(tasks, w.child(arc, title))
		}
		w.setState(w.child(arc, "Fix the currency"), "ready")
		w.Human("dev-1", apitest.Member, apitest.PA).Call("claim.take", apitest.P{"key": tasks[0]}, body{}).WantSuccess(t)
		w.Agent("impl-1", "box-k", "implementer").Call("claim.take", apitest.P{"key": tasks[1]}, body{}).WantSuccess(t)
		w.Agent("impl-2", "box-l", "implementer").Call("claim.take", apitest.P{"key": tasks[2]}, body{}).WantSuccess(t)
		f := body{"now": []body{{"arc": arc}}}
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 2} })
		if got := w.warnings(f); len(got) != 0 {
			t.Errorf("Capacity 2 under two agents' claims and a person's: warnings %v; want none", got)
		}
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 1} })
		if got := w.warnings(f); !slices.Equal(got, []string{focus.WarningCapacityBelowHeld + " capacity"}) {
			t.Errorf("Capacity 1 under two agents' claims: warnings %v; want %s", got, focus.WarningCapacityBelowHeld)
		}
		// The body's focus is walked as set: pausing the arc tells its two
		// agents and the person, though the person's claim is not counted
		// (R237).
		var out api.FocusValidateOut
		w.lead.Call("focus.validate", apitest.P{"ws": apitest.PA}, body{"paused": []body{{"arc": arc}}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Effects.HoldersTold != 3 {
			t.Errorf("pausing %s tells %d holders; want 3", arc, out.Effects.HoldersTold)
		}
	})
}
