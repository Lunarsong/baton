package ticket

import (
	"context"
	"slices"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/template"
	"baton/internal/workflow"
)

// CoordinatorMoveCheck says which coordinators could make the move of
// ticket ticketID of workspace ws to to, setting fields, as the move's own
// checks judge them past the powers, the roles, the arcs level and the
// restore, read without a command and once for them all: a proposal of the
// move is offered to no other. A coordinator passes where
//   - the claim rule lets it (claimLets);
//   - it may set each people-only field the move changes (coordinatorField);
//   - the ticket's approval, where the move is along one of its approving
//     edges, asks it more than to weigh in (ApprovalWeighIn);
//   - each confirmation the move needs now has its power (confirmsNow).
//
// cfg is the workspace's stored config, which it leaves as it is.
func CoordinatorMoveCheck(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID, to string, fields map[string]any) (func(*core.Actor) bool, error) {
	var tpl string
	tk, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+", COALESCE(t.template_version_id, '') FROM ticket t WHERE t.workspace_id = ? AND t.id = ?", ws, ticketID), &tpl)
	if err != nil {
		return nil, err
	}
	sp := &space{ID: ws, Config: *cfg}
	sp.withArc(tk.Type)
	if tpl != "" && len(fields) > 0 {
		v, err := template.ByID(ctx, q, ws, tpl)
		if err != nil {
			return nil, err
		}
		sp.withTemplate(v)
	}
	own := &sp.Config
	edge := own.Edge(tk.State, to)
	// opened is the target's: the edge is people-only and no agent's own.
	opened := func(a *core.Actor) bool {
		return edge != nil && edge.Guards.HumanOnly && !agentShapes(a, own, tk, to)
	}
	lets, err := claimLets(ctx, q, sp, tk, to)
	if err != nil {
		return nil, err
	}
	var floor []string
	for _, name := range sortedKeys(fields) {
		if !guardFloorField.Off() && humanOnlyField(own, name) && !sameValue(tk.Fields[name], fields[name]) {
			floor = append(floor, name)
		}
	}
	var weighIn []string
	if wi, ok := Waits().(ApprovalWeighIn); ok && slices.ContainsFunc(own.ApprovingEdges(tk.State), func(e workflow.Transition) bool { return e.To == to }) {
		if weighIn, err = wi.WeighInOnlyActors(ctx, q, ws, tk.ID, tk.State, to); err != nil {
			return nil, err
		}
	}
	needs, err := confirmsNow(ctx, q, sp, tk, to)
	if err != nil {
		return nil, err
	}
	return func(a *core.Actor) bool {
		o, passes := opened(a), passesFor(a, ws, own)
		return lets(a, o) && !slices.Contains(weighIn, a.ID) &&
			!slices.ContainsFunc(needs, func(p string) bool { return !slices.Contains(passes, p) }) &&
			!slices.ContainsFunc(floor, func(name string) bool { return !coordinatorField(own, tk, to, name, o) })
	}, nil
}

// claimLets is the claim rule of tk's move to to (the lease and
// requires_claim) for an agent, opened when it makes the move for people:
// its session holds the ticket's live claim, or no one does and the move
// needs none, as one out of a done or closed state it opens needs none
// (openedUnclaimed). An arc's approval asks no claim (arcApproval). An
// actor with no session, as a connection read to say who may act, holds
// the claim one of its connection's sessions does.
func claimLets(ctx context.Context, q store.Queryer, sp *space, tk *row, to string) (func(a *core.Actor, opened bool) bool, error) {
	src := Claims()
	if src == nil {
		return func(*core.Actor, bool) bool { return false }, nil
	}
	if arcApproval(&sp.Config, tk) {
		return func(*core.Actor, bool) bool { return true }, nil
	}
	h, err := src.Live(ctx, q, sp.ID, tk.ID)
	if err != nil {
		return nil, err
	}
	if h != nil {
		return func(a *core.Actor, _ bool) bool {
			if a.SessionID != "" {
				return h.Session == a.SessionID
			}
			return h.Actor == a.ID && h.Connection == a.ConnectionID
		}, nil
	}
	res := workflow.Evaluate(sp.Config, evalTicket(sp.Key, tk), workflow.Move{To: to}, workflow.Mover{Kind: core.KindAgent}, workflow.Facts{})
	needs := slices.ContainsFunc(res.Violations, func(v problem.Violation) bool { return v.Code == problem.CodeClaimRequired })
	return func(_ *core.Actor, opened bool) bool {
		return !needs || openedUnclaimed(&target{sp: sp, tk: tk, opened: opened})
	}, nil
}

// confirmsNow are the powers a coordinator's move of tk to to needs now,
// as ApproveCheck's needs are an approve's: pass_waits past open waits that
// stop it, pass_wip into a column at its limit. A power that is on is
// every coordinator's, so what it passes is not read.
func confirmsNow(ctx context.Context, q store.Queryer, sp *space, tk *row, to string) (needs []string, err error) {
	cfg, f := &sp.Config, workflow.Facts{}
	if w := Waits(); w != nil && !cfg.PowerOn(workflow.PowerPassWaits) {
		if f.OpenWaits, err = w.Open(ctx, q, sp.ID, tk.ID); err != nil {
			return nil, err
		}
	}
	if cfg.Columns[to].WIP > 0 && !cfg.PowerOn(workflow.PowerPassWIP) {
		if f.InState, err = inState(ctx, q, sp.ID, cfg); err != nil {
			return nil, err
		}
	}
	res := workflow.Evaluate(*cfg, evalTicket(sp.Key, tk), workflow.Move{To: to}, workflow.Mover{Kind: core.KindAgent}, f)
	if len(res.Blocked) > 0 {
		needs = append(needs, workflow.PowerPassWaits)
	}
	if res.WIP != nil {
		needs = append(needs, workflow.PowerPassWIP)
	}
	return needs, nil
}
