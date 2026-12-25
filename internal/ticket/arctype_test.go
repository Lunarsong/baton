package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcWorkflowOnEveryRead (R221): a read over many tickets judges an
// arc by the arc workflow. An arc in To shape, a ready state the config's
// workflow does not have, is listed by ticket.list's type=arc with
// category=ready, and is ready for an agent through ready_for=me, its edge
// into Shaping naming no role. Only for an agent that may shape it, at
// the arcs permission's propose or higher (R222): an agent below has it
// left out.
func TestArcWorkflowOnEveryRead(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, arc, "to-shape", nil)
		if keys, _ := w.list(w.lead, apitest.PA, url.Values{"type": {"arc"}, "category": {"ready"}}); len(keys) != 1 || keys[0] != arc {
			t.Errorf("type=arc&category=ready lists %v; want [%s]", keys, arc)
		}
		plain := w.Agent("impl-1", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		if keys := w.readyKeys(plain); slices.Contains(keys, arc) {
			t.Errorf("ready_for=me of an agent below propose lists %s: %v", arc, keys)
		}
		shaper := w.Agent("shaper-1", "box-s", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		var out api.TicketListOut
		shaper.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		var why []string
		for _, r := range out.Tickets {
			if r.Key == arc {
				why = append(why, r.Why)
			}
		}
		if len(why) != 1 || !strings.HasPrefix(why[0], "ready, unassigned") {
			t.Errorf("ready_for=me: %s's why %q; want one row, ready, unassigned", arc, why)
		}
	})
}

// TestArcMovesInArcWorkflow (arcs plan, sections 2 and 3; ruling 9): a
// ticket of type arc, a type of its own apart from the config's list,
// starts in the arc workflow's first state and moves along its edges;
// ticket.get offers the arc workflow's moves. A type change into or out of
// the arc type is refused (arcs B1-G11).
func TestArcMovesInArcWorkflow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		got := w.get(w.lead, arc, nil)
		if got.Ticket.State != "idea" || len(got.NextTransitions) == 0 || got.NextTransitions[0].To != "to-shape" {
			t.Fatalf("a new arc: state %q, next %+v; want idea, then to-shape", got.Ticket.State, got.NextTransitions)
		}
		w.lead.Call("ticket.transition", apitest.P{"key": arc}, body{"to": "to-shape", "expected_version": 1}).WantStatus(t, http.StatusOK)
		w.lead.Call("ticket.transition", apitest.P{"key": arc}, body{"to": "ready", "expected_version": 2}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)

		bug := w.create(w.lead, apitest.PA, nil)
		for _, c := range []struct{ key, to string }{{bug, "arc"}, {arc, "bug"}} {
			p := w.lead.Call("ticket.update", apitest.P{"key": c.key}, body{"type": c.to, "expected_version": w.get(w.lead, c.key, nil).Ticket.Version}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if p.Field != "type" {
				t.Errorf("%s to %s: refused on %q, want type", c.key, c.to, p.Field)
			}
		}
	})
}

// TestArcNotOnBoard (guard board_leaves_arcs): arcs never reach the board, even
// in a state whose name a column shares.
func TestArcNotOnBoard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		bug := w.create(w.lead, apitest.PA, nil)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'done' WHERE workspace_id = ? AND type = 'arc'",
			w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		var b api.BoardGetOut
		w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
		seen := map[string]bool{}
		for _, col := range b.Columns {
			for _, c := range col.Cards {
				seen[c.Key] = true
			}
		}
		if seen[arc] || !seen[bug] {
			t.Errorf("board cards %v: want %s and not the arc %s", seen, bug, arc)
		}
	})
}

// TestCheckingNeedsNoOpenChild (arcs plan, section 3; guard
// children_open): an arc in Building moves to Checking only once its
// direct children are closed, each judged by its own workflow: a smaller
// arc in Dropped is closed. While one is open the move is 409
// children_open, naming that child alone, with a fix_call listing the
// arc's children.
func TestCheckingNeedsNoOpenChild(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx, ws := context.Background(), w.WS(apitest.PA)
		set := func(key, state string) {
			t.Helper()
			n, _ := strconv.Atoi(strings.TrimPrefix(key, apitest.PA+"-"))
			if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?",
				state, ws, n); err != nil {
				t.Fatal(err)
			}
		}
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		set(arc, "building")
		open := w.create(w.lead, apitest.PA, body{"parent": arc})
		set(w.create(w.lead, apitest.PA, body{"parent": arc}), "wont-fix")
		set(w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Refunds", "parent": arc}), "dropped")
		p := w.try(w.lead, arc, "checking", nil).WantProblem(t, http.StatusConflict, problem.CodeChildrenOpen)
		if !strings.HasPrefix(p.Detail, "Moving "+arc+" to Checking needs ") {
			t.Errorf("children_open: %q; want the state named by its label", p.Detail)
		}
		if kids, _ := p.Extra["children"].([]any); len(kids) != 1 || kids[0] != open || p.FixCall == nil ||
			p.FixCall.Path != "/v1/workspaces/"+apitest.PA+"/tickets?parent="+arc {
			t.Errorf("children_open: children %v, fix_call %+v; want [%s] and the arc's children", p.Extra["children"], p.FixCall, open)
		}
		set(open, "done")
		w.move(w.lead, arc, "checking", nil)
	})
}
