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
// else the first to a state neither done nor closed). The move is an edge
// out of the ticket's state; a is a member who writes, in a web session
// when the edge is people-only, holding one of its allowed_roles when it
// names any; on an arc, a move that needs edit is an admin's or a member's
// whose arcs permission is edit. A ticket not there is no one's.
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
	var access, arcs, labels string
	err = q.QueryRowContext(ctx, "SELECT access, arcs, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&access, &arcs, &labels)
	if store.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if access != "admin" && access != "member" {
		return false, nil
	}
	if edge.Guards.HumanOnly && a.Cred != core.CredWebSession {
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
	if tk.Type == cfg.ArcType() && cfg.ArcMoveNeedsEdit(tk.Type, tk.State, edge.To) && access != "admin" && arcs != core.ArcsEdit {
		return false, nil
	}
	return true, nil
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
		if to, _ := cfg.StateByName(e.To); to.Category == workflow.CategoryDone || to.Category == workflow.CategoryClosed {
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
