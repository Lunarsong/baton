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

// Undoer judges the undos Finished offers person Actor (BAT-D54 C), each
// workspace's membership read once, so a row more costs no statement more.
type Undoer struct {
	Actor   *core.Actor
	members map[int64]*membership
}

// NewUndoer judges for person a; an agent may undo nothing.
func NewUndoer(a *core.Actor) *Undoer {
	return &Undoer{Actor: a, members: map[int64]*membership{}}
}

// May says the person may make Finished's undo of a coordinator's move of
// ticket t of workspace ws, as the move's Authorize judges a person:
// restore, the move to to (restore_to); reopen, the move the web's
// reopenMove picks from next_transitions (one labelled reopen, else the
// first to a state neither done nor closed), an edge out of the ticket's
// state that personMayMove lets them make. A ticket not there is no one's.
func (u *Undoer) May(ctx context.Context, q store.Queryer, ws int64, t *ActTicket, undo, to string) (bool, error) {
	if t == nil || u.Actor == nil || u.Actor.Kind != core.KindHuman {
		return false, nil
	}
	var edge *workflow.Transition
	switch {
	case undo == "restore" && to != "":
		edge = t.cfg.Edge(t.State, to)
	case undo == "reopen":
		edge = reopenEdge(t.cfg, t.State)
	}
	if edge == nil {
		return false, nil
	}
	m, ok := u.members[ws]
	if !ok {
		var err error
		if m, err = membershipOf(ctx, q, ws, u.Actor.ID); err != nil {
			return false, err
		}
		u.members[ws] = m
	}
	return m.mayMove(u.Actor, t.cfg, t.row, edge)
}

// membership is what a workspace's member may do, as a move's Authorize
// asks it: their access, their arcs permission and the roles they hold.
type membership struct {
	access, arcs string
	held         []string
}

// membershipOf reads actor's membership of workspace ws; nil when they are
// no member.
func membershipOf(ctx context.Context, q store.Queryer, ws int64, actor string) (*membership, error) {
	var m membership
	var labels string
	err := q.QueryRowContext(ctx, "SELECT access, arcs, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, actor).Scan(&m.access, &m.arcs, &labels)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(labels), &m.held); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	return &m, nil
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
	m, err := membershipOf(ctx, q, ws, a.ID)
	if err != nil {
		return false, err
	}
	return m.mayMove(a, cfg, tk, edge)
}

// mayMove is personMayMove for person a's membership m, nil when they have
// none.
func (m *membership) mayMove(a *core.Actor, cfg *workflow.Config, tk *row, edge *workflow.Transition) (bool, error) {
	if m == nil || m.access != "admin" && m.access != "member" {
		return false, nil
	}
	arcEdit := cfg.ArcMoveNeedsEdit(tk.Type, tk.State, edge.To)
	if (edge.Guards.HumanOnly || arcEdit) && a.Cred != core.CredWebSession {
		return false, nil
	}
	if roles := edge.Guards.AllowedRoles; len(roles) > 0 && !guardAllowedRoles.Off() {
		if !slices.ContainsFunc(roles, func(r string) bool { return slices.Contains(m.held, r) }) {
			return false, nil
		}
	}
	if arcEdit && m.access != "admin" && m.arcs != core.ArcsEdit {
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
