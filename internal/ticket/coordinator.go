package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The coordinators setting at the move's sites (BAT-D39 C, D41, D47).
var (
	guardCoordArcLevel = guard.Declare("coord_arc_level",
		"a coordinator makes an arc's people-only move without the arcs permission at edit")
	guardCoordMoveFields = guard.Declare("coord_move_fields",
		"a coordinator's opened move sets any people-only field, not only those its target requires or its own")
	guardCoordGuardRecord = guard.Declare("coord_guard_record",
		"a coordinator confirms past every guard once it holds the power for any one of them")
	guardCoordRoles = guard.Declare("coord_roles",
		"a coordinator passes a move's allowed_roles whatever pass_roles says")
)

// coordinatorMoves says a coordinator makes the people-only move of tk to
// to for people: the power workflow's EdgePower names for it is on and,
// for an arc, its connection holds the arcs permission at edit, or edit
// and approve, as agentShapes asks. Otherwise the move's refusal is
// today's, word for word.
func coordinatorMoves(c *core.Cmd, cfg *workflow.Config, tk *row, to string) bool {
	if tk.Type == cfg.ArcType() && !coordinatorArcEdit(c.Actor) {
		return false
	}
	return c.ActsForPeople(cfg, workflow.EdgePower(cfg.ForType(tk.Type).Workflow, tk.State, to))
}

// coordinatorArcEdit says a's connection holds the arcs permission at
// edit, or edit and approve.
func coordinatorArcEdit(a *core.Actor) bool {
	return guardCoordArcLevel.Off() || slices.Contains(a.Scopes, registry.Arcs.String()) || slices.Contains(a.Scopes, registry.ArcsApprove.String())
}

// CoordinatorArcLevel says coordinator a's connection holds the level of
// the arcs permission the move of a ticket of type typ from from to to
// needs, as the move's Authorize asks it: edit for an arc's people-only
// move (coordinatorMoves), and approve for one that approves the arc
// (approvalForward) or that agents make out of a state the arcs approvers
// approve (arcMove). Any other move needs none. own says the people-only
// move is a's own to make (agentShapes), which needs no power.
func CoordinatorArcLevel(cfg *workflow.Config, a *core.Actor, typ, from, to string, peopleOnly bool) (held, own bool) {
	if typ != cfg.ArcType() {
		return true, false
	}
	tk := &row{Type: typ, State: from}
	if peopleOnly && !coordinatorArcEdit(a) {
		return false, false
	}
	return arcMoveHeld(cfg.ForType(typ), a, from, false) || peopleOnly && !approvalForward(cfg, tk, to), agentShapes(a, cfg, tk, to)
}

// approvalForward says an arc's move approves it: it leaves a state the
// arcs approvers approve for a later state that is not closed. No power
// opens that, so a coordinator's opened move there keeps arcMove's
// refusal and needs the arcs permission at approve, whatever the edge's
// power; a send back to an earlier state and a drop stay opened.
func approvalForward(cfg *workflow.Config, tk *row, to string) bool {
	if tk.Type != cfg.ArcType() {
		return false
	}
	states := cfg.ForType(tk.Type).Workflow.States
	fi := slices.IndexFunc(states, func(s workflow.State) bool { return s.Name == tk.State })
	ti := slices.IndexFunc(states, func(s workflow.State) bool { return s.Name == to })
	return fi >= 0 && ti > fi && states[fi].Approvers == workflow.ApproversArcs && states[ti].Category != workflow.CategoryClosed
}

// coordinatorField says a coordinator's opened move may set the
// people-only field name: one the target state requires, such as
// wont_fix_reason, or approval_comment on an approve or send back.
func coordinatorField(cfg *workflow.Config, tk *row, to, name string, opened bool) bool {
	if !opened {
		return false
	}
	if guardCoordMoveFields.Off() {
		return true
	}
	w := cfg.ForType(tk.Type)
	if s, ok := w.StateByName(to); ok && slices.Contains(s.RequiredFields, name) {
		return true
	}
	return name == "approval_comment" && workflow.EdgePower(w.Workflow, tk.State, to) == workflow.PowerReviewMoves
}

// coordinatorPasses are the guards the caller, a coordinator, may confirm
// past, each by its own power.
func coordinatorPasses(c *core.Cmd, cfg *workflow.Config) []string {
	return passesFor(c.Actor, c.WS, cfg)
}

// passesFor is coordinatorPasses for actor a in workspace ws, read without
// a command (ApproveCheck's Admits): with coord_guard_record off, any one
// pass power confirms past every guard.
func passesFor(a *core.Actor, ws int64, cfg *workflow.Config) []string {
	var out []string
	any := false
	for _, p := range []string{workflow.PowerPassWaits, workflow.PowerPassWIP, workflow.PowerPassReview} {
		if core.MayActFor(a, ws, cfg, p) {
			out = append(out, p)
			any = true
		}
	}
	if any && guardCoordGuardRecord.Off() {
		return []string{workflow.PowerPassWaits, workflow.PowerPassWIP, workflow.PowerPassReview}
	}
	return out
}

// coordinatorConfirms says a coordinator confirms past a guard by power;
// the act is marked for people when the move records the pass (used).
func coordinatorConfirms(c *core.Cmd, cfg *workflow.Config, power string, used bool) bool {
	if !c.MayActForPeople(cfg, power) && !(guardCoordGuardRecord.Off() && len(coordinatorPasses(c, cfg)) > 0) {
		return false
	}
	if used {
		c.ActsForPeople(cfg, power)
	}
	return true
}

// coordinatorRoles says a coordinator passes a move's allowed_roles it
// holds none of (pass_roles).
func coordinatorRoles(c *core.Cmd, cfg *workflow.Config) bool {
	if guardCoordRoles.Off() {
		return c.MayActForPeople(cfg, workflow.PowerOtherMoves) || c.MayActForPeople(cfg, workflow.PowerPassRoles)
	}
	return c.ActsForPeople(cfg, workflow.PowerPassRoles)
}

// guardCoordOwnTicket is own_work's ticket half (D44 B; the L2 rulings).
var guardCoordOwnTicket = guard.Declare("coord_own_ticket",
	"a coordinator approves or sends back a ticket it held or moved into review while the workspace's own_work power is off")

// coordinatorOwnWork refuses a coordinator's opened approve or send back
// of tk (an edge whose power is review_moves) when it worked on tk
// (WorkedOn) and the workspace's own_work power is off: 403 own_work. With
// own_work on, the act is marked for it too.
func coordinatorOwnWork(c *core.Cmd, cfg *workflow.Config, tk *row, to string) error {
	if guardCoordOwnTicket.Off() || workflow.EdgePower(cfg.ForType(tk.Type).Workflow, tk.State, to) != workflow.PowerReviewMoves {
		return nil
	}
	worked, err := WorkedOn(c.Ctx, c.Q, c.WS, cfg, tk.ID, c.Actor.ID)
	if err != nil || !worked || c.ActsForPeople(cfg, workflow.PowerOwnWork) {
		return err
	}
	p := problem.New(problem.CodeOwnWork, fmt.Sprintf("%s held %s or moved it into review, and the workspace's own_work power is off, so a coordinator does not approve or send back its own work.",
		c.Actor.Handle, tk.key(c.WSKey)), "")
	who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin", "member"}})
	p.WhoCan = &who
	return c.Refuse(p)
}

// WorkedOn says actor worked on the ticket since it last entered a ready
// state: it held a claim on it then, live or ended at or after then, or
// moved it into a review state from a state that is not one. A ticket
// that never entered a ready state counts from its start.
func WorkedOn(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ticketID, actor string) (bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT at, actor_id, payload FROM event
		WHERE workspace_id = ? AND object_id = ? AND type || '' = ? ORDER BY seq DESC`, ws, ticketID, EventTransitioned)
	if err != nil {
		return false, err
	}
	is := func(state, category string) bool {
		s, ok := cfg.StateByName(state)
		return ok && s.Category == category
	}
	var since int64
	moved := false
	for rows.Next() {
		var at int64
		var by, payload string
		if err := rows.Scan(&at, &by, &payload); err != nil {
			rows.Close()
			return false, err
		}
		var p struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		if json.Unmarshal([]byte(payload), &p) != nil {
			continue
		}
		if is(p.To, workflow.CategoryReady) {
			since = at
			break
		}
		if by == actor && is(p.To, workflow.CategoryReview) && !is(p.From, workflow.CategoryReview) {
			moved = true
		}
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if moved {
		return true, nil
	}
	var n int
	err = q.QueryRowContext(ctx, `SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?
		AND (ended_at IS NULL OR ended_at >= ?)`, ws, ticketID, actor, since).Scan(&n)
	return n > 0, err
}

// CoordinatorMayApprove says agent a would approve ticket key of workspace
// ws for people, read without recording: CoordinatorApproveCheck's
// Admits. A ticket not there is none.
func CoordinatorMayApprove(ctx context.Context, q store.Queryer, a *core.Actor, ws int64, key string) (bool, error) {
	if a == nil || a.Kind != core.KindAgent {
		return false, nil
	}
	k, err := CoordinatorApproveCheck(ctx, q, ws, key)
	if err != nil || k == nil {
		return false, err
	}
	return k.Admits(ctx, q, a)
}

// ApproveCheck is a ticket's approve as the move's Authorize judges a
// coordinator's, read once for every coordinator: the forward move
// ForwardApproval names (a send back is not an approve), its power, and
// the powers its confirmations need now: pass_waits past open waits that
// stop it, pass_wip into a column at its limit, pass_review without a
// review by someone else, as Evaluate refuses each.
type ApproveCheck struct {
	ws    int64
	cfg   *workflow.Config
	tk    *row
	edge  workflow.Transition
	power string
	needs []string
	// weighIn are the actors the approval asks only to weigh in, whom the
	// move refuses 403 weigh_in_only (ApprovalWeighIn).
	weighIn []string
}

// CoordinatorApproveCheck reads ticket key of workspace ws's approve for
// Admits; nil when no coordinator's approve could commit: a ticket not
// there, a state with no forward move, an arc (its approve needs the arcs
// permission a token holds, and approvalForward refuses a coordinator's),
// or facts it cannot read for want of a source.
func CoordinatorApproveCheck(ctx context.Context, q store.Queryer, ws int64, key string) (*ApproveCheck, error) {
	_, number, ok := core.SplitTicketKey(key)
	if !ok {
		return nil, nil
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	tk, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+" FROM ticket t WHERE t.workspace_id = ? AND t.number = ?", ws, number))
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sp.withArc(tk.Type)
	cfg := &sp.Config
	if tk.Type == cfg.ArcType() {
		return nil, nil
	}
	wc := sp.forType(tk.Type)
	fwd, ok := wc.ForwardApproval(tk.State)
	if !ok {
		return nil, nil
	}
	sum, err := loadSummary(ctx, q, ws, tk.ID)
	if err != nil {
		return nil, err
	}
	f, _, err := facts(ctx, q, ws, cfg, tk, sum)
	if errors.Is(err, errNoEntrySource) || errors.Is(err, errNoWaitSource) || errors.Is(err, errNoItemSource) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	res := workflow.Evaluate(*cfg, evalTicketWith(sp.Key, tk, sum), workflow.Move{To: fwd.To}, workflow.Mover{Kind: core.KindAgent}, f)
	k := &ApproveCheck{ws: ws, cfg: cfg, tk: tk, edge: fwd, power: workflow.EdgePower(wc.Workflow, tk.State, fwd.To)}
	if len(res.Blocked) > 0 {
		k.needs = append(k.needs, workflow.PowerPassWaits)
	}
	if res.WIP != nil {
		k.needs = append(k.needs, workflow.PowerPassWIP)
	}
	if slices.ContainsFunc(res.Violations, func(v problem.Violation) bool { return v.Code == problem.CodeReviewRequired }) {
		k.needs = append(k.needs, workflow.PowerPassReview)
	}
	if wi, ok := Waits().(ApprovalWeighIn); ok {
		if k.weighIn, err = wi.WeighInOnlyActors(ctx, q, ws, tk.ID, tk.State, fwd.To); err != nil {
			return nil, err
		}
	}
	return k, nil
}

// Admits says agent a's approve would pass the move's Authorize: a
// people-only approve with its power on (coordinatorMoves), allowed_roles
// holding a's role or else pass_roles on (coordinatorRoles), for an
// approve out of review of a ticket a worked on own_work on
// (coordinatorOwnWork), each confirmation's power (coordinatorConfirms,
// passesFor), and an approval that asks a more than to weigh in
// (ApprovalWeighIn). as are a's connections, one agent with one role: one
// of them that holds the move's scope is enough.
func (k *ApproveCheck) Admits(ctx context.Context, q store.Queryer, as ...*core.Actor) (bool, error) {
	if k == nil {
		return false, nil
	}
	e, ws, cfg := k.edge, k.ws, k.cfg
	i := slices.IndexFunc(as, func(a *core.Actor) bool {
		return a != nil && a.Kind == core.KindAgent && core.Reaches(a, ws, api.ScopeOf("ticket.transition"))
	})
	if i < 0 {
		return false, nil
	}
	a := as[i]
	if e.Guards.HumanOnly && !core.MayActFor(a, ws, cfg, k.power) {
		return false, nil
	}
	if len(e.Guards.AllowedRoles) > 0 && !slices.Contains(e.Guards.AllowedRoles, a.Roles[ws]) && !guardAllowedRoles.Off() &&
		!core.MayActFor(a, ws, cfg, workflow.PowerPassRoles) {
		return false, nil
	}
	passes := passesFor(a, ws, cfg)
	for _, p := range k.needs {
		if !slices.Contains(passes, p) {
			return false, nil
		}
	}
	if slices.Contains(k.weighIn, a.ID) {
		return false, nil
	}
	if e.Guards.HumanOnly && k.power == workflow.PowerReviewMoves && !guardCoordOwnTicket.Off() && !core.MayActFor(a, ws, cfg, workflow.PowerOwnWork) {
		worked, err := WorkedOn(ctx, q, ws, cfg, k.tk.ID, a.ID)
		if err != nil || worked {
			return false, err
		}
	}
	return true, nil
}
