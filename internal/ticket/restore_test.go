package ticket_test

import (
	"context"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// restoreRead is ticket.get's restore_to and next_transitions' targets on
// key, read by the lead from the raw reply.
func (w *world) restoreRead(key string) (string, []string) {
	w.t.Helper()
	return w.restoreReadAs(w.lead, key)
}

// restoreReadAs is restoreRead by c, its targets sorted.
func (w *world) restoreReadAs(c *apitest.Client, key string) (string, []string) {
	w.t.Helper()
	var out struct {
		RestoreTo string `json:"restore_to"`
		Next      []struct {
			To string `json:"to"`
		} `json:"next_transitions"`
	}
	c.CallQuery("ticket.get", apitest.P{"key": key}, nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	to := []string{}
	for _, x := range out.Next {
		to = append(to, x.To)
	}
	sort.Strings(to)
	return out.RestoreTo, to
}

// restoreMoves are the arc seed's moves out of Dropped, sorted.
var restoreMoves = []string{"building", "idea", "shaping", "to-shape"}

// countOn counts key's rows of table in state.
func (w *world) countOn(table, key, state string) int {
	w.t.Helper()
	var n int
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM "+table+" WHERE ticket_id = ? AND state = ?",
		w.ticketID(key), state).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// TestRestoreTo (BAT-D45 A; design section 4; guards restore_target,
// restore_place and claim_opened_closed): a coordinator's restore of a
// dropped project goes back only to the state it was dropped from, Plan
// review to Shaping and Checking to Building, and to Idea when its drop's
// event cannot be read. ticket.get names it in restore_to and offers the
// coordinator only that move; any other is refused 422
// transition_not_allowed naming it. The restore needs no claim and lands
// unclaimed. A restore into Building lands at the top of Next; one into
// Idea, To shape or Shaping places nowhere. Claims and waits the drop
// ended stay ended.
func TestRestoreTo(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		planner := w.Agent("planner-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"planner-1"}}
		})
		drop, back := body{"reason": "No budget this quarter."}, body{"reason": "Budget came back."}
		for _, c := range []struct{ from, want string }{
			{"idea", "idea"}, {"to-shape", "to-shape"}, {"shaping", "shaping"}, {"plan-review", "shaping"},
			{"building", "building"}, {"checking", "building"},
		} {
			arc := w.arcIn(c.from, "From "+c.from)
			w.move(w.lead, arc, "dropped", drop)
			got, next := w.restoreReadAs(planner, arc)
			if got != c.want || !reflect.DeepEqual(next, []string{c.want}) {
				t.Fatalf("dropped from %s: restore_to %q, next_transitions %v; want %q alone", c.from, got, next, c.want)
			}
			for _, other := range []string{"idea", "to-shape", "shaping", "building"} {
				if other == c.want {
					continue
				}
				r := w.try(planner, arc, other, back)
				r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
				if !strings.Contains(string(r.Body), `"restore_to":"`+c.want+`"`) {
					t.Fatalf("dropped from %s, restored to %s: %s, want it naming restore_to %s", c.from, other, r.Body, c.want)
				}
			}
			w.move(planner, arc, c.want, back)
			if n := w.countOn("claim", arc, "active"); n != 0 {
				t.Fatalf("restored to %s: %d live claims, want none", c.want, n)
			}
			inNext := false
			for _, a := range arcsOf(w.focus().Next) {
				inNext = inNext || a == arc
			}
			if inNext != (c.want == "building") {
				t.Fatalf("restored to %s: in Next %v, want %v", c.want, inNext, c.want == "building")
			}
			if got, _ := w.restoreReadAs(planner, arc); got != "" {
				t.Fatalf("restored to %s, restore_to still reads %q", c.want, got)
			}
		}

		// A drop no event recorded goes back to Idea.
		unread := w.arcIn("dropped", "Set by hand")
		if got, _ := w.restoreRead(unread); got != "idea" {
			t.Fatalf("a drop with no event: restore_to %q, want idea", got)
		}

		// Claims and waits the drop ended stay ended.
		arc := w.arcIn("shaping", "Claimed and waited on")
		planner.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		w.lead.Call("wait.add", apitest.P{"key": arc}, body{"idempotency_key": "restore-wait", "kind": "actor",
			"target": "dev-1"}).WantStatus(t, http.StatusCreated)
		if w.countOn("claim", arc, "active") != 1 || w.countOn("wait", arc, "open") != 1 {
			t.Fatal("the arc's claim and wait are not live before the drop")
		}
		w.move(w.lead, arc, "dropped", drop)
		w.move(w.lead, arc, "shaping", back)
		if c, n := w.countOn("claim", arc, "active"), w.countOn("wait", arc, "open"); c != 0 || n != 0 {
			t.Fatalf("after the restore: %d live claims, %d open waits; want none", c, n)
		}
	})
}

// TestRestoreOpened (BAT-D45 A; design section 4): Restore is a person's
// move, opened to a coordinator with arcs edit while reopen is on, and
// marked as a coordinator's. An agent that is not named is refused
// human_only. Into Shaping and Building, active states, it needs no claim
// (guard claim_opened_closed): claim.take refuses a dropped arc. The arc
// lands unclaimed.
func TestRestoreOpened(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		other := w.Agent("impl-9", "box-m", "builder", apitest.WithScopes("read", "write", "arcs"))
		name := func(powers map[string]bool) {
			w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
				cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: powers}
			})
		}
		back := body{"reason": "Budget came back."}
		arc := w.arcIn("to-shape", "Billing revamp")
		w.move(w.lead, arc, "dropped", body{"reason": "No budget this quarter."})
		w.try(other, arc, "to-shape", back).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.try(coord, arc, "to-shape", back).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(map[string]bool{workflow.PowerReopen: false})
		w.try(coord, arc, "to-shape", back).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		name(nil)
		w.try(other, arc, "to-shape", back).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.move(coord, arc, "to-shape", back)
		if e := w.lastEvent(arc); e.Type != "ticket.transitioned" || e.Payload["as_coordinator"] != true {
			t.Fatalf("the restore's event %s is not marked as_coordinator: %v", e.Type, e.Payload)
		}
		for _, to := range []string{"shaping", "building"} {
			arc := w.arcIn(to, "Restored to "+to)
			w.move(w.lead, arc, "dropped", body{"reason": "No budget this quarter."})
			w.try(other, arc, to, back).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			w.move(coord, arc, to, back)
			if e := w.lastEvent(arc); e.Payload["as_coordinator"] != true || w.countOn("claim", arc, "active") != 0 {
				t.Fatalf("restored to %s: as_coordinator %v, %d live claims; want marked and unclaimed", to, e.Payload["as_coordinator"],
					w.countOn("claim", arc, "active"))
			}
		}
	})
}

// TestReopenOpened (L1b Restore rulings): a coordinator reopens a done arc
// into Building, an active state, without a claim, which claim.take
// refuses on a done arc (guard claim_opened_closed). The arc lands
// unclaimed and the move is marked as a coordinator's.
func TestReopenOpened(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		})
		arc := w.arcIn("done", "Search revamp")
		coord.Call("claim.take", apitest.P{"key": arc}, body{}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed)
		w.move(coord, arc, "building", body{"reason": "The fix did not hold."})
		if e := w.lastEvent(arc); e.Payload["as_coordinator"] != true || w.countOn("claim", arc, "active") != 0 {
			t.Fatalf("reopened: as_coordinator %v, %d live claims; want marked and unclaimed", e.Payload["as_coordinator"],
				w.countOn("claim", arc, "active"))
		}
	})
}

// TestOpenedClaimBinds (L1b Restore rulings; guard claim_opened_closed):
// the claim rule still binds a coordinator's opened move between open
// states. On a stored arc workflow whose To shape to Shaping is
// people-only, the coordinator's move into Shaping is refused 409
// claim_required until it claims the arc, then made for people.
func TestOpenedClaimBinds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		own := workflow.ArcWorkflowSeed()
		for i, e := range own.Transitions {
			if e.To == "shaping" && reflect.DeepEqual(e.From, []string{"to-shape"}) {
				own.Transitions[i].Guards.HumanOnly = true
			}
		}
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.ArcWorkflow = &own
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}, Powers: map[string]bool{workflow.PowerOtherMoves: true}}
		})
		arc := w.arcIn("to-shape", "Billing revamp")
		// The raw call: try claims first.
		coord.Call("ticket.transition", apitest.P{"key": arc}, body{"expected_version": w.version(arc), "to": "shaping"}).
			WantProblem(t, http.StatusConflict, problem.CodeClaimRequired)
		coord.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		w.move(coord, arc, "shaping", nil)
		if e := w.lastEvent(arc); e.Payload["as_coordinator"] != true {
			t.Fatalf("the claimed move into Shaping is not marked as_coordinator: %v", e.Payload)
		}
	})
}

// TestRestorePeople (L1b Restore rulings): restore_to and the narrowed
// next_transitions bind only a coordinator's opened move. A person keeps
// every move out of Dropped, on the seed and on a stored arc workflow:
// next_transitions lists each and each is made, while restore_to still
// names where the arc was dropped from.
func TestRestorePeople(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		drop, back := body{"reason": "Superseded."}, body{"reason": "Back."}
		arc := w.arcIn("to-shape", "Billing revamp")
		w.move(w.lead, arc, "dropped", drop)
		if got, next := w.restoreRead(arc); got != "to-shape" || !reflect.DeepEqual(next, restoreMoves) {
			t.Fatalf("a person on the seed: restore_to %q, next %v; want to-shape and %v", got, next, restoreMoves)
		}
		w.move(w.lead, arc, "building", back)

		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		own := workflow.ArcWorkflowSeed()
		kept := own.Transitions[:0]
		for _, e := range own.Transitions {
			if !reflect.DeepEqual(e.From, []string{"dropped"}) || e.To != "to-shape" {
				kept = append(kept, e)
			}
		}
		own.Transitions = kept
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.ArcWorkflow = &own
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord"}}
		})
		stored := []string{"building", "idea", "shaping"}
		for _, to := range stored {
			arc := w.arcIn("building", "Stored to "+to)
			w.move(w.lead, arc, "dropped", drop)
			if got, next := w.restoreRead(arc); got != "building" || !reflect.DeepEqual(next, stored) {
				t.Fatalf("a person on a stored arc workflow: restore_to %q, next %v; want building and %v", got, next, stored)
			}
			if to != "building" {
				w.try(coord, arc, to, back).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
			}
			w.move(w.lead, arc, to, back)
		}
	})
}

// TestRestoreStoredArcWorkflow (BAT-D45 A): a workspace that stores its
// own arc_workflow keeps it: no Restore edges are added, a dropped arc
// reads no restore_to and no move, and a move out of Dropped is refused as
// before; its own move out of Dropped is not held to restore_to unless it
// goes there.
func TestRestoreStoredArcWorkflow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		own := workflow.ArcWorkflowSeed()
		kept := own.Transitions[:0]
		for _, e := range own.Transitions {
			if !reflect.DeepEqual(e.From, []string{"dropped"}) {
				kept = append(kept, e)
			}
		}
		own.Transitions = kept
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) { cfg.ArcWorkflow = &own })
		arc := w.arcIn("shaping", "Search revamp")
		w.move(w.lead, arc, "dropped", body{"reason": "Superseded."})
		if got, next := w.restoreRead(arc); got != "" || len(next) != 0 {
			t.Fatalf("a stored arc workflow with no move out of Dropped: restore_to %q, next %v; want neither", got, next)
		}
		w.try(w.lead, arc, "shaping", body{"reason": "Back."}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)

		// Its own move out, to Idea only: an arc dropped from Shaping
		// still takes it.
		own.Transitions = append(own.Transitions, workflow.Transition{From: []string{"dropped"}, To: "idea", Label: "revive",
			Guards: workflow.Guards{HumanOnly: true, RequiresReason: true}})
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) { cfg.ArcWorkflow = &own })
		if got, next := w.restoreRead(arc); got != "" || !reflect.DeepEqual(next, []string{"idea"}) {
			t.Fatalf("a stored move out of Dropped to Idea: restore_to %q, next %v; want none and idea", got, next)
		}
		w.move(w.lead, arc, "idea", body{"reason": "Back."})
	})
}

// restoreNeeds is ticket.get's next_transitions on key, read by c: each
// target's needs, by target.
func (w *world) restoreNeeds(c *apitest.Client, key string) map[string][]string {
	w.t.Helper()
	var out struct {
		Next []struct {
			To    string   `json:"to"`
			Needs []string `json:"needs"`
		} `json:"next_transitions"`
	}
	c.CallQuery("ticket.get", apitest.P{"key": key}, nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	m := map[string][]string{}
	for _, x := range out.Next {
		m[x.To] = x.Needs
	}
	return m
}

// TestRestoreReadOpened (L1b Restore rulings; guards restore_target and
// claim_opened_closed): ticket.get reads a coordinator the moves it may
// make. Where its move out of a dropped or done arc is opened, the move
// needs no claim, which claim.take could never give a closed arc, and out
// of Dropped only restore_to is listed. Where nothing opens it, without
// the arcs permission or with reopen off, it reads every move out, as any
// agent does.
func TestRestoreReadOpened(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		noArcs := w.Agent("side-coord", "box-m", "coordinator", apitest.WithScopes("read", "write"))
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord", "side-coord"}}
		})
		arc := w.arcIn("building", "Search revamp")
		w.move(w.lead, arc, "dropped", body{"reason": "No budget this quarter."})
		done := w.arcIn("done", "Billing revamp")
		want := map[string][]string{"building": {"reason"}}
		if got := w.restoreNeeds(coord, arc); !reflect.DeepEqual(got, want) {
			t.Fatalf("a coordinator on a dropped arc reads %v; want %v", got, want)
		}
		if got := w.restoreNeeds(coord, done); !reflect.DeepEqual(got, want) {
			t.Fatalf("a coordinator on a done arc reads %v; want %v", got, want)
		}
		if _, next := w.restoreReadAs(noArcs, arc); !reflect.DeepEqual(next, restoreMoves) {
			t.Fatalf("a coordinator without arcs reads %v out of Dropped; want %v", next, restoreMoves)
		}
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Coordinators.Powers = map[string]bool{workflow.PowerReopen: false}
		})
		if _, next := w.restoreReadAs(coord, arc); !reflect.DeepEqual(next, restoreMoves) {
			t.Fatalf("a coordinator with reopen off reads %v out of Dropped; want %v", next, restoreMoves)
		}
	})
}

// TestClaimBindsUnopened (L1b Restore rulings; guard claim_opened_closed):
// only an opened move out of a closed state goes unclaimed. On a workflow
// whose Done has a move into In progress that is anyone's, an agent's move
// opens nothing and needs its claim: 409 claim_required.
func TestClaimBindsUnopened(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Workflow.Transitions = append(cfg.Workflow.Transitions, workflow.Transition{From: []string{"done"}, To: "in-progress"})
		})
		key := w.create(w.lead, apitest.PA, nil)
		w.setState(key, "done")
		impl.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": w.version(key), "to": "in-progress"}).
			WantProblem(t, http.StatusConflict, problem.CodeClaimRequired)
	})
}
