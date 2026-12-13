package decision_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// coordWorld adds lead-coord (role planner) and proc-coord (role
// coordinator), agents at decide that PA's config may name coordinators.
type coordWorld struct {
	*world
	lc, pc *apitest.Client
}

func newCoordWorld(t *testing.T, engine store.Engine) *coordWorld {
	t.Helper()
	w := newWorld(t, engine)
	decide := apitest.WithScopes("read", "write", "decide")
	return &coordWorld{world: w, lc: w.Agent("lead-coord", "box-k", "planner", decide), pc: w.Agent("proc-coord", "box-m", "coordinator", decide)}
}

// name names lead-coord and proc-coord PA's coordinators with powers (nil:
// every default).
func (w *coordWorld) name(powers map[string]bool) {
	w.t.Helper()
	var got api.ConfigGetOut
	w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &got)
	got.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord", "proc-coord"}, Powers: powers}
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": got.ConfigVersion, "config": got.Config}).
		WantStatus(w.t, http.StatusOK)
}

// marked says the workspace's last decision.answered carries
// as_coordinator.
func (w *coordWorld) marked() bool {
	w.t.Helper()
	var p string
	err := w.Store().R.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq DESC LIMIT 1",
		w.WS(apitest.PA), "decision.answered").Scan(&p)
	if err != nil {
		w.t.Fatal(err)
	}
	var pl struct {
		AsCoordinator bool `json:"as_coordinator"`
	}
	if err := json.Unmarshal([]byte(p), &pl); err != nil {
		w.t.Fatal(err)
	}
	return pl.AsCoordinator
}

// refused is the 403 r carries, whatever its code.
func refused(t *testing.T, r *apitest.Response) problem.Problem {
	t.Helper()
	var p problem.Problem
	if err := json.Unmarshal(r.Body, &p); err != nil || r.Status != http.StatusForbidden {
		t.Fatalf("%s: %d %s, want a 403", r.Op, r.Status, r.Body)
	}
	return p
}

// TestCoordinatorDecisions (the decisions and pass_roles-for-kinds keys of
// TestCoordinatorPowers): a decision kept for a person is refused to a
// coordinator while decisions is off, word for word as before any
// coordinator is named; on, the coordinator answers it, marked. A kind
// naming a role it does not hold needs pass_roles too.
func TestCoordinatorDecisions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		scope := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		owner := w.raise(w.impl, w.request("reversal", "lead", nil, nil)).Decision.Key
		pick := body{"kind": "option", "option": "A"}
		dark := refused(t, w.answer(w.lc, scope, body{"kind": "option", "option": "A"}))
		darkOwner := refused(t, w.answer(w.lc, owner, body{"kind": "option", "option": "A"}))
		w.name(map[string]bool{"decisions": false})
		if p := refused(t, w.answer(w.lc, scope, body{"kind": "option", "option": "A"})); p.Code != dark.Code || p.Detail != dark.Detail {
			t.Fatalf("decisions off: %s %s, want today's %s %s", p.Code, p.Detail, dark.Code, dark.Detail)
		}
		w.name(nil)
		w.answered(w.lc, scope, pick)
		if !w.marked() {
			t.Fatalf("%s's answer by a coordinator carries no as_coordinator mark", scope)
		}
		// The kind names owner, which lead-coord does not hold.
		if p := refused(t, w.answer(w.lc, owner, body{"kind": "option", "option": "A"})); p.Code != darkOwner.Code || p.Detail != darkOwner.Detail {
			t.Fatalf("pass_roles off: %s %s, want today's %s %s", p.Code, p.Detail, darkOwner.Code, darkOwner.Detail)
		}
		w.name(map[string]bool{"pass_roles": true})
		w.answered(w.lc, owner, body{"kind": "option", "option": "A"})
	})
}

// TestCoordinatorAnswerMarked (BAT-D55 A): decision.get marks an answer a
// coordinator gave for people, which the web draws with the coordinator
// chip, and leaves a person's answer unmarked.
func TestCoordinatorAnswerMarked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.name(nil)
		scope := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		w.answered(w.lc, scope, body{"kind": "option", "option": "A"})
		mine := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		w.answered(w.lead, mine, body{"kind": "option", "option": "A"})
		for key, want := range map[string]bool{scope: true, mine: false} {
			var got api.DecisionGetOut
			w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			if n := len(got.Decision.Answers); n != 1 || got.Decision.Answers[0].Coordinator != want {
				t.Fatalf("%s: answers %+v, want one with coordinator %v", key, got.Decision.Answers, want)
			}
		}
	})
}

// TestCoordinatorNeverOwnDecision (D44 B): a coordinator never answers a
// decision it raised, whatever its powers.
func TestCoordinatorNeverOwnDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.name(map[string]bool{"pass_roles": true})
		own := w.raise(w.lc, w.request("scope", "lead", nil, nil)).Decision.Key
		w.answer(w.lc, own, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeSelfAnswer)
	})
}

// TestCoordinatorWithoutTheWeb (D42 B): a coordinator's answer to a kind
// that needs a person's ratification waits for one; ratifying stays a
// person's.
func TestCoordinatorWithoutTheWeb(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.name(nil)
		key := w.raise(w.impl, w.request("process", "lead", nil, nil)).Decision.Key
		w.answered(w.pc, key, body{"kind": "option", "option": "A"})
		if v := w.get(w.lead, key); v.Ratification != api.RatificationPending {
			t.Fatalf("%s after a coordinator's answer: ratification %q, want %q", key, v.Ratification, api.RatificationPending)
		}
		w.answer(w.pc, key, body{"kind": "ratify"}).WantStatus(t, http.StatusForbidden)
	})
}

// decides says c's needs.get Decide section lists key.
func decides(t *testing.T, c *apitest.Client, key string) bool {
	t.Helper()
	var out api.NeedsGetOut
	c.Call("needs.get", apitest.P{"section": api.SectionDecide}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	for _, s := range out.Sections {
		for _, r := range s.Rows {
			if s.Section == api.SectionDecide && r.Object == key {
				return true
			}
		}
	}
	return false
}

// TestCoordinatorNeedsDecide (design section 5, needs.get): a
// coordinator's Decide lists the decisions kept for people that it may
// answer: none while no coordinator is named or decisions is off; a
// kind naming a role it holds none of only under pass_roles; never a
// decision it raised.
func TestCoordinatorNeedsDecide(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		scope := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		owner := w.raise(w.impl, w.request("reversal", "lead", nil, nil)).Decision.Key
		own := w.raise(w.lc, w.request("scope", "lead", nil, nil)).Decision.Key
		if decides(t, w.lc, scope) {
			t.Fatalf("an agent named nowhere lists %s in Decide", scope)
		}
		w.name(map[string]bool{"decisions": false})
		if decides(t, w.lc, scope) {
			t.Fatalf("a coordinator lists %s in Decide while decisions is off", scope)
		}
		w.name(nil)
		if !decides(t, w.lc, scope) || decides(t, w.lc, owner) || decides(t, w.lc, own) {
			t.Fatalf("decisions on: Decide lists %s %v, %s %v (a kind's role it lacks), its own %s %v; want true, false, false",
				scope, decides(t, w.lc, scope), owner, decides(t, w.lc, owner), own, decides(t, w.lc, own))
		}
		w.name(map[string]bool{"pass_roles": true})
		if !decides(t, w.lc, owner) || decides(t, w.lc, own) {
			t.Fatalf("pass_roles on: Decide lists %s %v, its own %s %v; want true, false", owner, decides(t, w.lc, owner), own, decides(t, w.lc, own))
		}
	})
}

// TestCoordinatorNeedsWeighIn: a decision shared only to weigh in with a
// role a coordinator acts in is no coordinator's row in its Decide, as its
// answer would be refused weigh_in_only: the row says lean, and once it
// has leaned the decision leaves its Decide. Before the share it lists
// there to answer.
func TestCoordinatorNeedsWeighIn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.name(nil)
		key := w.raise(w.impl, w.request("scope", "lead", nil, nil)).Decision.Key
		if rows, _ := w.decideRows(w.lc, key); len(rows) != 1 || rows[0].Lean {
			t.Fatalf("decisions on: lead-coord's Decide lists %+v for %s, want one row to answer", rows, key)
		}
		w.share(w.lead, key, "weigh_in", false, "role:planner").WantStatus(t, http.StatusOK)
		if rows, _ := w.decideRows(w.lc, key); len(rows) != 1 || !rows[0].Lean {
			t.Fatalf("shared with lead-coord's role to weigh in: its Decide lists %+v for %s, want one row to lean on", rows, key)
		}
		w.lean(w.lc, key, "B", "Smaller change.").WantStatus(t, http.StatusOK)
		if rows, _ := w.decideRows(w.lc, key); len(rows) != 0 {
			t.Fatalf("leaned, asked only to weigh in: lead-coord's Decide still lists %+v for %s", rows, key)
		}
	})
}
