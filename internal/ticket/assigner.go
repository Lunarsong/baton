package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/template"
	"baton/internal/workflow"
)

// Assigner is automatic assignment's pick (BAT-225): assign auto on
// ticket.create and fields.assign auto on a question. internal/assign
// implements it and app wires it, since ticket imports no assign.
type Assigner interface {
	// Prepare ranks a create's assign auto outside the lock, as the find
	// check's Prepare does; nil when the body does not ask for it.
	Prepare(p *core.Pre, in *api.TicketCreateIn) (any, error)
	// Pick re-checks the prepared pick under the lock, for a new ticket of
	// type typ filed in state, and returns the pick or why there is none;
	// nil when there was nothing to pick.
	Pick(c *core.Cmd, prepared any, typ, state string) (*api.AssignedView, error)
	// QuestionPrepare ranks a question's assign auto on the ticket key
	// outside the lock, as Prepare ranks a create's; nil when it ranked
	// nothing.
	QuestionPrepare(p *core.Pre, key string) (any, error)
	// Question resolves a question's assign auto on ref, asked by the
	// command's actor, under the lock: the ticket's own people first, then
	// the board's pick judged on what QuestionPrepare ranked; To is empty
	// when nobody fits.
	Question(c *core.Cmd, ref *Ref, prepared any) (*api.AssignedView, error)
}

var assigner Assigner

// UseAssigner registers the assigner.
func UseAssigner(a Assigner) { assigner = a }

// AssignerHook is the registered assigner, nil until app wires it.
func AssignerHook() Assigner { return assigner }

// createPrepared is ticket.create's Prepare: the find check's ranking and
// assign auto's, each nil when it did not run.
type createPrepared struct {
	find   *findPrepared
	assign any
}

// createPrepare runs the find check's Prepare and assign auto's, both
// outside the lock.
func createPrepare(p *core.Pre, in *api.TicketCreateIn) (any, error) {
	f, err := findPrepare(p, in)
	if err != nil {
		return nil, err
	}
	cp := &createPrepared{}
	cp.find, _ = f.(*findPrepared)
	if assigner != nil && in.Body.Assign == api.AssignAuto {
		if cp.assign, err = assigner.Prepare(p, in); err != nil {
			return nil, err
		}
	}
	return cp, nil
}

// findOf hands the find check what its Prepare ranked: c.Prepared becomes
// the find check's own, as findRules reads it.
func findOf(c *core.Cmd) *createPrepared {
	cp, _ := c.Prepared.(*createPrepared)
	if cp != nil {
		if cp.find != nil {
			c.Prepared = cp.find
		} else {
			c.Prepared = nil
		}
	}
	return cp
}

// autoState is assign auto's: the pick or why there is none, the state the
// ticket files in, and the member ids its record names.
type autoState struct {
	view  *api.AssignedView
	state string
	// notReady names the ready state the ticket could not file in, and
	// why the guard that kept it out.
	notReady, why string
	toID, bestID  string
}

// autoRules is assign auto at stage 10, after createRules settled the
// type: assign auto names no assignees; the ticket files in its
// workflow's first ready state when that state's required fields are met
// and its creator may make the move there (mayEnter), else in the initial
// state with auto_not_ready; an agent's pick is
// not applied when human_only_fields keeps assignees for people; and the
// prepared pick is judged again under the lock.
func autoRules(c *core.Cmd, in *api.TicketCreateIn, t *target, cp *createPrepared, r *rules) {
	b, cfg := &in.Body, &t.sp.Config
	if b.Assign != api.AssignAuto {
		return
	}
	if len(b.Assignees) > 0 {
		if !guardAssignAlone.Off() {
			p := problem.Validation("assign", "assign auto picks the assignee; name none.")
			p.Fix = "Send assign auto with no assignees, or name the assignees without assign."
			r.add(p)
		}
		return
	}
	a := &autoState{}
	t.auto = a
	var err error
	if a.state, a.notReady, a.why, err = autoFiles(c, t); err != nil {
		r.add(problem.Internal(err.Error()))
		return
	}
	if c.Actor.Kind == core.KindAgent && contains(cfg.HumanOnlyFields, "assignees") && !guardAssignHumanOnly.Off() {
		a.view = &api.AssignedView{Reason: api.AssignHumanOnly}
		return
	}
	if assigner == nil || cp == nil {
		return
	}
	// The pick is judged for Ready, where its assignee takes it, even when
	// the ticket files in the initial state for now.
	offered := a.state
	if a.notReady != "" {
		offered = a.notReady
	}
	v, err := assigner.Pick(c, cp.assign, t.typ, offered)
	if pv, ok := cp.assign.(interface{ View() *api.AssignedView }); ok && guardAssignRecheck.Off() {
		v, err = pv.View(), nil
	}
	if err != nil {
		r.add(problem.Internal(err.Error()))
		return
	}
	if a.view = v; v == nil {
		return
	}
	var handles []string
	for _, h := range []string{v.To, v.Best} {
		if h != "" {
			handles = append(handles, h)
		}
	}
	found, err := members(c.Ctx, c.Q, t.sp.ID, handles)
	if err != nil {
		r.add(problem.Internal(err.Error()))
		return
	}
	a.toID, a.bestID = found[v.To].ID, found[v.Best].ID
	if v.Sure && v.To != "" {
		t.assignees = []assignee{found[v.To]}
	}
}

// autoFiles is where assign auto files a new ticket: its workflow's first
// ready state when the creator may move it there from the initial state
// (mayEnter), else the initial state, with the ready state it could not
// enter and why.
func autoFiles(c *core.Cmd, t *target) (state, notReady, why string, err error) {
	cfg := &t.sp.Config
	state = cfg.Workflow.Initial
	ready, ok := firstReady(cfg)
	if !ok || ready.Name == cfg.Workflow.Initial || guardAssignReady.Off() {
		return state, "", "", nil
	}
	if why, err = mayEnter(c, t, ready); err != nil || why != "" {
		return state, ready.Name, why, err
	}
	return ready.Name, "", "", nil
}

// AutoFilesIn is autoFiles for a draft that assignee.suggest reads: where
// ticket.create's assign auto would file it for actor, and, in the initial
// state, why the first ready state keeps it out. The draft's type is its
// template's target, else the config's first, when absent; its template's
// fields join the config, as a create's do. Nil for no actor.
func AutoFilesIn(ctx context.Context, q store.Queryer, actor *core.Actor, ws int64, wsKey string, d api.AssigneeSuggestBody) (*api.AutoFiling, error) {
	if actor == nil {
		return nil, nil
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	t := &target{sp: sp, typ: d.Type, fields: d.Fields}
	if d.Template != "" {
		v, p, err := template.ForCreate(ctx, q, ws, wsKey, d.Template, api.TemplateTicket, "template")
		if err != nil {
			return nil, err
		}
		if p == nil && v != nil {
			sp.withTemplate(v)
			if t.typ == "" {
				t.typ = v.Target
			}
		}
	}
	if t.typ == "" && len(sp.Config.Types) > 0 {
		t.typ = sp.Config.Types[0]
	}
	// An arc's draft is judged in the arc workflow, as its create is.
	sp.withArc(t.typ)
	if t.fields == nil {
		t.fields = map[string]any{}
	}
	t.sumCh, _ = summaryPayload(d.Summary)
	c := &core.Cmd{Ctx: ctx, Q: q, Actor: actor, WS: ws, WSKey: wsKey}
	state, notReady, why, err := autoFiles(c, t)
	if err != nil {
		return nil, err
	}
	if cut, ok := cutBytes(why, api.AutoFilingWhyMax-3); ok {
		why = cut + "…"
	}
	return &api.AutoFiling{State: state, NotReady: notReady, Why: why}, nil
}

// firstReady is the workflow's first state in the ready category.
func firstReady(cfg *workflow.Config) (workflow.State, bool) {
	for _, s := range cfg.Workflow.States {
		if s.Category == workflow.CategoryReady {
			return s, true
		}
	}
	return workflow.State{}, false
}

// mayEnter judges the create's move from the initial state into ready as
// ticket.transition judges it for the creator, and says which guard would
// refuse it; "" when the move would go through. The state's required
// fields and sets come first, then stage 7's guards (the edge's
// human_only, which an agent's Shape this passes where agents_may_shape
// lets it, and allowed_roles; an arc's move that needs the arcs
// permission), then requires_reason and requires_claim, which a create
// cannot meet, then the evaluator's other guards, a full column among
// them. Nothing is confirmed past: a create sends no confirmation.
func mayEnter(c *core.Cmd, t *target, ready workflow.State) (string, error) {
	cfg := &t.sp.Config
	if !readyMet(cfg, ready, t) {
		return problem.CodeRequiredFieldsMissing + ": " + cfg.StateLabel(ready.Name) + "'s required fields are not all filled", nil
	}
	edge := cfg.Edge(cfg.Workflow.Initial, ready.Name)
	if edge == nil {
		return problem.CodeTransitionNotAllowed + ": no move leads from " + cfg.StateLabel(cfg.Workflow.Initial) + " to " + cfg.StateLabel(ready.Name), nil
	}
	if guardAssignReadyMove.Off() {
		return "", nil
	}
	m, err := mover(c.Ctx, c.Q, c.Actor, c.WS)
	if err != nil {
		return "", err
	}
	tk := &row{Type: t.typ, State: cfg.Workflow.Initial}
	humanOnly := edge.Guards.HumanOnly && !agentShapes(c.Actor, cfg, tk, ready.Name)
	if humanOnly && !guardFloorEdge.Off() && !m.Web {
		return problem.CodeHumanOnly + ": the move is a person's, on the web", nil
	}
	if rs := edge.Guards.AllowedRoles; len(rs) > 0 && !guardAllowedRoles.Off() && !c.Actor.IsSystem() && !holdsOne(m.Roles, rs) {
		return problem.CodeRoleNotHeld + ": the move needs " + rolesWords(rs), nil
	}
	if t.typ == cfg.ArcType() && !guardArcsAgentApprove.Off() {
		from, _ := cfg.StateByName(cfg.Workflow.Initial)
		if c.Actor.Kind != core.KindHuman && !humanOnly && from.Approvers == workflow.ApproversArcs &&
			!contains(c.Actor.Scopes, registry.ArcsApprove.String()) {
			return problem.CodeArcsPermissionRequired + ": the move needs the arcs permission at edit and approve", nil
		}
		if c.Actor.Kind == core.KindHuman && cfg.ArcMoveNeedsEdit(t.typ, cfg.Workflow.Initial, ready.Name) {
			if ok, err := arcsAtEdit(c); err != nil || !ok {
				return problem.CodeArcsPermissionRequired + ": the move needs the arcs permission at edit", err
			}
		}
	}
	if edge.Guards.RequiresReason {
		return "requires_reason: the move needs a reason, which a create does not give", nil
	}
	if edge.Guards.RequiresClaim {
		return "requires_claim: the move needs a claim, which a new ticket does not have", nil
	}
	in, err := inState(c.Ctx, c.Q, c.WS, cfg)
	if err != nil {
		return "", err
	}
	f := workflow.Facts{InState: in, EditsSummary: t.sumCh.changed()}
	res := workflow.Evaluate(*cfg, workflow.Ticket{Key: "it", State: cfg.Workflow.Initial, Type: t.typ, Fields: t.fields,
		Summary: t.sumCh.next.texts()}, workflow.Move{To: ready.Name}, m, f)
	if res.OK() {
		return "", nil
	}
	v := res.Violations[0]
	if v.Detail == "" {
		return v.Code + ": " + v.Field, nil
	}
	return v.Code + ": " + strings.TrimSuffix(v.Detail, "."), nil
}

// holdsOne says held has one of roles.
func holdsOne(held, roles []string) bool {
	for _, r := range roles {
		if contains(held, r) {
			return true
		}
	}
	return false
}

// rolesWords names the roles a move needs, at most three of an edge's
// twenty.
func rolesWords(rs []string) string {
	if len(rs) == 1 {
		return "the role " + rs[0]
	}
	if len(rs) > 3 {
		return fmt.Sprintf("one of the roles %s and %d more", strings.Join(rs[:3], ", "), len(rs)-3)
	}
	return "one of the roles " + strings.Join(rs, ", ")
}

// readyMet says a new ticket meets st's required fields and sets: the
// summary's from the create's summary, the rest from its fields.
func readyMet(cfg *workflow.Config, st workflow.State, t *target) bool {
	texts := t.sumCh.next.texts()
	var plain []string
	for _, name := range st.RequiredFields {
		if workflow.IsSummaryField(name) {
			if workflow.SummaryRequired() && workflow.Blank(texts[name[len(workflow.SummaryPrefix):]]) {
				return false
			}
			continue
		}
		plain = append(plain, name)
	}
	if len(missingFields(cfg, plain, t.fields)) > 0 {
		return false
	}
	return len(setViolations(cfg, st, t.fields, func(name string) bool { return contains(st.RequiredFields, name) })) == 0
}

// autoApply records assign auto's pick with the new ticket, in the
// create's transaction, and puts it in the reply.
func autoApply(c *core.Cmd, t *target, id string, out *api.TicketCreateOut) error {
	a := t.auto
	if a == nil {
		return nil
	}
	if a.notReady != "" {
		who := "Its assignee"
		if a.view != nil && a.view.Sure && a.view.To != "" {
			who = a.view.To
		}
		out.Warnings = append(out.Warnings, problem.Violation{Code: api.WarnAutoNotReady, Field: "assign",
			Detail: fmt.Sprintf("Filed in %s: it could not enter %s on creation (%s). %s sees it once it is in %s.",
				t.sp.Config.StateLabel(a.state), t.sp.Config.StateLabel(a.notReady), a.why, who, t.sp.Config.StateLabel(a.notReady))})
	}
	if a.view == nil {
		return nil
	}
	out.Assigned = a.view
	ids := []string{}
	for _, k := range a.view.Tickets {
		ref, err := LoadRef(c, k)
		if err != nil {
			return err
		}
		ids = append(ids, ref.ID)
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO ticket_auto_assign (ticket_id, workspace_id, to_actor_id, best_actor_id, reason, detail,
		ticket_ids, n, picked_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, c.WS, orNull(a.toID), orNull(a.bestID), a.view.Reason, orNull(a.view.Detail), string(raw), a.view.N, c.Now)
	if err != nil {
		return err
	}
	return requestApply(c, t, &Ref{ID: id, Key: out.Ticket.Key, WS: c.WS, Version: 1}, out)
}

// orNull is s, or NULL when it is empty.
func orNull(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// clearAuto clears a ticket's automatic record when someone changes its
// assignees, and returns the handle it had picked, for ticket.updated's
// auto_replaced; "" when there was no sure pick.
func clearAuto(c *core.Cmd, ticketID string) (string, error) {
	var to string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(x.handle, '') FROM ticket_auto_assign r LEFT JOIN actor x ON x.id = r.to_actor_id
		WHERE r.workspace_id = ? AND r.ticket_id = ? AND r.cleared_at IS NULL`, c.WS, ticketID).Scan(&to)
	if store.IsNoRows(err) {
		return "", nil
	}
	if err != nil || guardAssignClears.Off() {
		return to, err
	}
	_, err = c.Q.ExecContext(c.Ctx, `UPDATE ticket_auto_assign SET cleared_at = ?, cleared_by = ? WHERE workspace_id = ? AND ticket_id = ?
		AND cleared_at IS NULL`, c.Now, c.Actor.ID, c.WS, ticketID)
	return to, err
}
