package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// shapingState is the arc seed's Shaping: a restore into it, as into Idea
// or To shape, places the arc nowhere, as entering it does (arcPlace).
const shapingState = "shaping"

// restoreTo is where Restore takes an arc out of a closed state (BAT-D45
// A; design section 4): the state the move into it left, read from that
// move's event at the arc's state_entered_seq. A state with an approval,
// or one done or closed, gives the nearest open state listed before it
// without one (Plan review gives Shaping, Checking gives Building), so a
// project is never restored into an approval nobody asked for. When that
// event is not a move into the arc's state, or names no state of the arc
// workflow, it is the workflow's initial state. Empty for a ticket that is
// not an arc, or an arc in a state that is not closed: a ticket's closed
// states keep their own moves out (reopen). Empty too where the arc
// workflow in force has no move from the closed state to that state (a
// stored arc_workflow without Restore), so such a workflow's moves out,
// or its lack of any, are as they were.
func restoreTo(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, tk *row) (string, error) {
	if tk.Type != cfg.ArcType() {
		return "", nil
	}
	if cur, ok := cfg.StateByName(tk.State); !ok || cur.Category != workflow.CategoryClosed {
		return "", nil
	}
	var typ, raw string
	err := q.QueryRowContext(ctx, "SELECT type, payload FROM event WHERE workspace_id = ? AND seq = ?", ws, tk.StateEnteredSeq).Scan(&typ, &raw)
	if err != nil && !store.IsNoRows(err) {
		return "", err
	}
	var p transitionedPayload
	from := ""
	if err == nil && typ == EventTransitioned && json.Unmarshal([]byte(raw), &p) == nil && p.To == tk.State {
		from = p.From
	}
	back := cfg.Workflow.Initial
	states := cfg.Workflow.States
	i := len(states) - 1
	for ; i >= 0 && states[i].Name != from; i-- {
	}
	for ; i >= 0; i-- {
		s := states[i]
		if !s.OpensApproval() && s.Category != workflow.CategoryDone && s.Category != workflow.CategoryClosed {
			back = s.Name
			break
		}
	}
	// A stored arc workflow with no move there keeps its own moves out.
	if cfg.Edge(tk.State, back) == nil {
		return "", nil
	}
	return back, nil
}

// openedUnclaimed says the claim rule does not bind the move: a
// coordinator's opened move out of a done or closed state, as Restore out
// of Dropped and reopen out of Done (guard claim_opened_closed). claim.take
// refuses a closed ticket, so no claim could be held for it; the ticket
// lands unclaimed, as after a person's move. Every other move keeps the
// rule.
func openedUnclaimed(t *target) bool {
	return t.opened && (closedCategory(t.sp.category(t.tk.State)) || guardClaimOpenedClosed.Off())
}

// coordinatorOpens says ticket.get's caller would make the move to x on tk
// for people, as coordinatorMoves opens it, read without recording: a
// people-only edge, an agent the workspace names a coordinator with the
// edge's power on, and on an arc the arcs permission.
func coordinatorOpens(cfg *workflow.Config, a *core.Actor, ws int64, tk *row, x workflow.Target) bool {
	if a == nil || a.Kind != core.KindAgent || !x.HumanOnly || !cfg.Coordinator(a.Handle, a.Roles[ws]) {
		return false
	}
	if tk.Type == cfg.ArcType() && !slices.Contains(a.Scopes, registry.Arcs.String()) && !slices.Contains(a.Scopes, registry.ArcsApprove.String()) {
		return false
	}
	return cfg.PowerOn(workflow.EdgePower(cfg.ForType(tk.Type).Workflow, tk.State, x.To))
}

// restoresElsewhere is restoreRefusal's rule: back is restoreTo of an arc
// in state, and a coordinator's opened move goes to some other state, to.
func restoresElsewhere(back, state, to string) bool {
	return back != "" && to != back && to != state && !guardRestoreTarget.Off()
}

// RestoreRefused says restoreRefusal refuses a coordinator's opened move to
// to of a ticket of type typ, which entered state at event entered, read
// without a command: a proposal of that move names no coordinator.
func RestoreRefused(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, typ, state, to string, entered int64) (bool, error) {
	back, err := restoreTo(ctx, q, ws, cfg.ForType(typ), &row{Type: typ, State: state, StateEnteredSeq: entered})
	return err == nil && restoresElsewhere(back, state, to), err
}

// restoreRefusal refuses a coordinator's opened move out of an arc's
// closed state to any state but restoreTo (guard restore_target): a
// restore from Idea straight to Building would skip the plan's approval.
// A person's move out keeps every edge. Nil for any other move.
func restoreRefusal(c *core.Cmd, t *target, to string) *problem.Problem {
	if !restoresElsewhere(t.restoreTo, t.tk.State, to) {
		return nil
	}
	cfg, key := &t.sp.Config, t.tk.key(c.WSKey)
	allowed := []workflow.Target{}
	for _, x := range t.res.Allowed {
		if x.To == t.restoreTo {
			allowed = append(allowed, x)
		}
	}
	p := problem.TransitionNotAllowed(fmt.Sprintf("%s goes back only to where it was dropped from: %s (restore_to), not %s.",
		key, cfg.StateLabel(t.restoreTo), cfg.StateLabel(to)), t.tk.State, to, allowed)
	p.Extra["restore_to"] = t.restoreTo
	p.Fix = fmt.Sprintf("Restore %s to %s with a reason; ticket.get (GET /v1/tickets/%s) names it in restore_to.", key, t.restoreTo, key)
	return p
}
