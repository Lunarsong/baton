package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// PersonMayUndo says person a may make Finished's undo of a coordinator's
// move of ticket key of workspace ws (BAT-D54 C), as the move's Authorize
// judges a person: restore, the move to to (restore_to); reopen, the move
// the web's reopenMove picks from next_transitions (one labelled reopen,
// else the first to a state neither done nor closed), an edge out of the
// ticket's state that personMayMove lets a make. A ticket not there is no
// one's.
func PersonMayUndo(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, key, undo, to string) (bool, error) {
	_, number, ok := core.SplitTicketKey(key)
	if !ok || a == nil || a.Kind != core.KindHuman {
		return false, nil
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return false, err
	}
	tk, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+" FROM ticket t WHERE t.workspace_id = ? AND t.number = ?", ws, number))
	if store.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	sp.withArc(tk.Type)
	cfg := &sp.Config
	var edge *workflow.Transition
	switch {
	case undo == "restore" && to != "":
		edge = cfg.Edge(tk.State, to)
	case undo == "reopen":
		edge = reopenEdge(cfg, tk.State)
	}
	if edge == nil {
		return false, nil
	}
	return personMayMove(ctx, q, ws, a, cfg, tk, edge)
}

// personMayMove says the Authorize of ticket.transition would let person a
// move ticket tk along edge of cfg, its type's workflow: a member who
// writes, holding one of the edge's allowed_roles when it names any, in a
// web session when the edge is people-only; an arc's move that needs edit
// (arcMove) is made in a web session too, by an admin or a member whose
// arcs permission is edit. A move Finished offers never closes an
// approval, so weigh_in_only is not among its refusals: a done or closed
// state opens none, and a send back approves nothing.
func personMayMove(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, cfg *workflow.Config, tk *row, edge *workflow.Transition) (bool, error) {
	if a == nil || a.Kind != core.KindHuman {
		return false, nil
	}
	var access, arcs, labels string
	err := q.QueryRowContext(ctx, "SELECT access, arcs, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&access, &arcs, &labels)
	if store.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if access != "admin" && access != "member" {
		return false, nil
	}
	arcEdit := cfg.ArcMoveNeedsEdit(tk.Type, tk.State, edge.To)
	if (edge.Guards.HumanOnly || arcEdit) && a.Cred != core.CredWebSession {
		return false, nil
	}
	if roles := edge.Guards.AllowedRoles; len(roles) > 0 && !guardAllowedRoles.Off() {
		var held []string
		if err := json.Unmarshal([]byte(labels), &held); err != nil {
			return false, fmt.Errorf("membership role_labels: %w", err)
		}
		if !slices.ContainsFunc(roles, func(r string) bool { return slices.Contains(held, r) }) {
			return false, nil
		}
	}
	if arcEdit && access != "admin" && arcs != core.ArcsEdit {
		return false, nil
	}
	return true, nil
}

// sendBackEdge is the move that sends a ticket back from where approval
// rec moved it, as the workflow's rule names it (workflow.SendBackEdge):
// people-only, to where the approved state's reject leads. nil when there
// is none, or it leads to a state done or closed. A move is judged by the
// first edge between its two states, so that one is returned.
func sendBackEdge(cfg *workflow.Config, rec *approvalRec) *workflow.Transition {
	e, ok := workflow.SendBackEdge(cfg.Workflow, rec.from)
	if !ok {
		return nil
	}
	if to, _ := cfg.StateByName(e.To); finished(to) {
		return nil
	}
	return cfg.Edge(rec.to, e.To)
}

// reopenEdge is the move the web's reopenMove picks out of state, in
// next_transitions' order (one per target): the first labelled reopen,
// else the first to a state neither done nor closed; nil when none.
func reopenEdge(cfg *workflow.Config, state string) *workflow.Transition {
	var first *workflow.Transition
	seen := map[string]bool{}
	for i := range cfg.Workflow.Transitions {
		e := &cfg.Workflow.Transitions[i]
		if seen[e.To] || !contains(e.From, state) {
			continue
		}
		seen[e.To] = true
		if to, _ := cfg.StateByName(e.To); finished(to) {
			continue
		}
		if strings.Contains(strings.ToLower(e.Label), "reopen") {
			return e
		}
		if first == nil {
			first = e
		}
	}
	return first
}
