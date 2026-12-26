package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// Approve by review (BAT-249): while the workspace's setting is on, a
// READY review by an agent or person that worked on no part of a ticket
// approves it, as the system, along the move out of its approving state
// labelled approve. The move names the review and its reviewer, and the
// approval wait it closes is satisfied, not cancelled.

// ViaApproveByReview is the via a move approved by review records.
const ViaApproveByReview = "approve_by_review"

// The reasons a READY review did not approve its ticket, after "no: ".
const (
	ABRSettingOff     = "setting_off"
	ABROutOfScope     = "out_of_scope"
	ABRStale          = "stale"
	ABRNotIndependent = "not_independent"
	ABRReviewerRole   = "reviewer_role"
	ABRNotReady       = "not_ready"
	ABRBlockerOpen    = "blocker_open"
	ABRWaitsOpen      = "waits_open"
)

var (
	guardABROff = guard.Declare("approve_by_review_off",
		"a READY review approves a ticket only while the workspace's approve_by_review is on")
	guardABRIndependent = guard.Declare("approve_by_review_independent",
		"a READY review approves a ticket only when its author never worked it since its creation: held no claim on it and never moved it into review")
	guardABRScope = guard.Declare("approve_by_review_scope",
		"a READY review approves a ticket only of a type and priority the setting covers and with no label it excludes")
	guardABRScopeHistory = guard.Declare("approve_by_review_scope_history",
		"a ticket that ever carried an uncovered type or priority, or an excluded label, since its creation is never approved by review")
	guardABRStale = guard.Declare("approve_by_review_stale",
		"a READY review approves a ticket only while the ticket's head_revision is the one it reviewed")
	guardABRLaterVerdict = guard.Declare("approve_by_review_later_verdict",
		"a READY review approves a ticket only while it is the ticket's newest review")
	guardABREdgeGuards = guard.Declare("approve_by_review_edge_guards",
		"the approve move's allowed_roles and the setting's reviewer_roles hold of the reviewer")
	guardABRSendBack = guard.Declare("approve_by_review_send_back",
		"a review written before the ticket was sent back or rejected never approves it")
	guardABRArcs = guard.Declare("approve_by_review_arcs",
		"an arc or a document is never approved by review")
	guardABRBlocker = guard.Declare("approve_by_review_blocker",
		"a finding leaving open approves its ticket by a review the blocker held back, in that command")
	guardABRWaits = guard.Declare("approve_by_review_waits",
		"a wait other than the approval's closing approves its ticket by a review the wait held back, in that command")
)

// ApproveByReviewOnFinding is ApproveByReview after one of the ticket's
// findings left open: a blocker resolved, declined, withdrawn or
// superseded may have been all that held a qualifying review back.
func ApproveByReviewOnFinding(c *core.Cmd, key string) error {
	if guardABRBlocker.Off() {
		return nil
	}
	_, err := ApproveByReview(c, key)
	return err
}

// ApproveByReviewOnWait is ApproveByReview after one of the ticket's
// waits closed; the wait package never calls it for the approval wait
// itself, which the approve move closes.
func ApproveByReviewOnWait(c *core.Cmd, key string) error {
	if guardABRWaits.Off() {
		return nil
	}
	_, err := ApproveByReview(c, key)
	return err
}

// Reviewer is who wrote the review a move approved by review names.
type Reviewer struct {
	Handle  string `json:"handle"`
	Kind    string `json:"kind"`
	Session string `json:"session,omitempty"`
}

// byReview is the review an approval by review passes on, and the
// config version that allowed it.
type byReview struct {
	review     string
	reviewer   Reviewer
	settingVer int64
}

// ApproveByReview approves the ticket key by its review where the
// workspace's setting lets it, in command c: called after a READY review,
// a move into an approving state, a blocker finding's resolution, and a
// wait's close. It answers "now", "no: <reason>", or "" while the setting
// is off or the ticket is not waiting on an approval its review can give.
func ApproveByReview(c *core.Cmd, key string) (string, error) {
	s, _, err := approveByReview(c, key)
	return s, err
}

// approveByReview is ApproveByReview, with the review that approved the
// ticket when it answers "now".
func approveByReview(c *core.Cmd, key string) (string, *byReview, error) {
	t, err := loadTarget(c, key)
	if err != nil {
		return "", nil, err
	}
	cfg := &t.sp.Config
	if !cfg.ApprovesByReview() && !guardABROff.Off() {
		return "", nil, nil
	}
	if (t.tk.Type == cfg.ArcType() || t.tk.Type == cfg.DesignType()) && !guardABRArcs.Off() {
		return "", nil, nil
	}
	wc := cfg.ForType(t.tk.Type)
	w := wc.Workflow
	st, ok := wc.StateByName(t.tk.State)
	if !ok || !st.OpensApproval() {
		return "", nil, nil
	}
	edge, ok := workflow.ApproveEdge(w, st.Name)
	if !ok {
		return "", nil, nil
	}
	rv, why, err := qualifying(c, cfg, t.tk, *wc, edge)
	if err != nil || why != "" {
		return no(why), nil, err
	}
	if rv == nil {
		return "", nil, nil
	}
	if err := approveMove(c, key, edge.To, t.tk.Version, rv); err != nil {
		var p *problem.Problem
		if !errors.As(err, &p) {
			return "", nil, err
		}
		for _, v := range p.Violations {
			if strings.Contains(v.Code, "wait") || strings.Contains(v.Field, "wait") {
				return no(ABRWaitsOpen), nil, nil
			}
		}
		return no(ABRBlockerOpen), nil, nil
	}
	return "now", rv, nil
}

func no(why string) string {
	if why == "" {
		return ""
	}
	return "no: " + why
}

// approveMove makes the approve move as the system, through the
// transition's own load, version, rules and apply; the edge's authority
// guards were judged of the reviewer (qualifying). A refusal writes
// nothing.
func approveMove(c *core.Cmd, key, to string, version int64, rv *byReview) error {
	saved := c.Actor
	c.Actor = core.System("")
	defer func() { c.Actor = saved }()
	h := transitionWith(nil, false)
	load := h.Load
	h.Load = func(c *core.Cmd, in *api.TicketTransitionIn) (*target, error) {
		t, err := load(c, in)
		if t != nil {
			t.byReview = rv
		}
		return t, err
	}
	h.Authorize = nil
	h.Prepare = nil
	in := &api.TicketTransitionIn{Key: key, Body: api.TicketTransitionBody{ExpectedVersion: &version, To: to}}
	p, err := core.LoadPart(c, h, in)
	if err != nil {
		return err
	}
	_, err = p.Run()
	return err
}

// qualifying finds the review that approves tk, or the reason none does
// ("" with a nil review when no review is in the window).
func qualifying(c *core.Cmd, cfg *workflow.Config, tk *row, w workflow.Config, edge workflow.Transition) (*byReview, string, error) {
	ctx, q := c.Ctx, c.Q
	b, err := workBegan(ctx, q, c.WS, cfg, tk.ID)
	if err != nil {
		return nil, "", err
	}
	from := b.seq
	if !guardABRSendBack.Off() {
		cut, err := sentBackSince(c, tk.ID, b.seq, tk.State, edge.To, w)
		if err != nil {
			return nil, "", err
		}
		from = max(from, cut)
	}
	rows, err := q.QueryContext(ctx, `SELECT id, author_id, author_session_id, fields FROM entry
		WHERE workspace_id = ? AND ticket_id = ? AND type = ? AND created_seq > ? ORDER BY created_seq DESC`,
		c.WS, tk.ID, api.EntryReview, from)
	if err != nil {
		return nil, "", err
	}
	type review struct {
		id, author, session string
		f                   struct {
			Verdict  string `json:"verdict"`
			Revision string `json:"reviewed_revision"`
		}
	}
	var list []review
	for rows.Next() {
		var r review
		var fields string
		if err := rows.Scan(&r.id, &r.author, &r.session, &fields); err != nil {
			rows.Close()
			return nil, "", err
		}
		_ = json.Unmarshal([]byte(fields), &r.f)
		list = append(list, r)
	}
	if err := rows.Close(); err != nil {
		return nil, "", err
	}
	if len(list) == 0 {
		return nil, "", nil
	}
	r := list[0]
	if r.f.Verdict != verdictReady {
		if !guardABRLaterVerdict.Off() {
			return nil, ABRNotReady, nil
		}
		i := slices.IndexFunc(list, func(x review) bool { return x.f.Verdict == verdictReady })
		if i < 0 {
			return nil, ABRNotReady, nil
		}
		r = list[i]
	}
	if head, _ := tk.Fields["head_revision"].(string); head != r.f.Revision && !guardABRStale.Off() {
		return nil, ABRStale, nil
	}
	if r.author == core.System("").ID {
		return nil, ABRNotIndependent, nil
	}
	if !guardABRIndependent.Off() {
		worked, err := workedTicket(c, w, tk.ID, r.author)
		if err != nil {
			return nil, "", err
		}
		if worked {
			return nil, ABRNotIndependent, nil
		}
	}
	s := cfg.ApproveByReviewSettings()
	if !guardABRScope.Off() {
		if ok, _ := s.Covers(tk.Type, tk.Priority, tk.Labels); !ok {
			return nil, ABROutOfScope, nil
		}
		if !guardABRScopeHistory.Off() {
			ok, err := scopeHeld(c, tk.ID, 0, s)
			if err != nil || !ok {
				return nil, ABROutOfScope, err
			}
		}
	}
	rv := &byReview{review: r.id, reviewer: Reviewer{Session: r.session}}
	var roleJSON string
	err = q.QueryRowContext(ctx, `SELECT a.handle, a.kind, COALESCE(m.role_labels, '[]') FROM actor a
		LEFT JOIN membership m ON m.actor_id = a.id AND m.workspace_id = ? WHERE a.id = ?`, c.WS, r.author).Scan(&rv.reviewer.Handle, &rv.reviewer.Kind, &roleJSON)
	if store.IsNoRows(err) {
		return nil, ABRNotIndependent, nil
	}
	if err != nil {
		return nil, "", err
	}
	var roles []string
	_ = json.Unmarshal([]byte(roleJSON), &roles)
	holds := func(want []string) bool {
		return len(want) == 0 || slices.ContainsFunc(roles, func(r string) bool { return slices.Contains(want, r) })
	}
	if (!holds(s.ReviewerRoles) || !holds(edge.Guards.AllowedRoles)) && !guardABREdgeGuards.Off() {
		return nil, ABRReviewerRole, nil
	}
	if err := q.QueryRowContext(ctx, "SELECT config_version FROM workspace WHERE id = ?", c.WS).Scan(&rv.settingVer); err != nil {
		return nil, "", err
	}
	return rv, "", nil
}

// sentBackSince is the last move, after seq, that undoes an approval of tk
// (approvalJudge), read by itself: a reject, a reopen, or a move back over
// the approving step state from past it (pastApproval), whose approve move
// leads to approved. 0 when none. Whether an approval stood then is not
// asked: a READY from before a detour past the step is written anew, or a
// person approves.
func sentBackSince(c *core.Cmd, ticketID string, seq int64, state, approved string, w workflow.Config) (int64, error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT seq, payload FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ? AND seq > ?
		ORDER BY seq DESC`, c.WS, ticketID, EventTransitioned, seq)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var s int64
		var payload string
		if err := rows.Scan(&s, &payload); err != nil {
			return 0, err
		}
		var p struct{ From, To string }
		if json.Unmarshal([]byte(payload), &p) != nil {
			continue
		}
		j := approvalJudge{wc: &w}
		if _, ends := j.read(p.From, p.To); ends || j.wentBack(state) && pastApproval(&w, p.From, state, approved) {
			return s, nil
		}
	}
	return 0, rows.Err()
}

// workedTicket says whether actor ever worked the ticket, since its
// creation: held a claim on it, or moved it into a review state from a
// state that is not one (submitted the work, or took it straight to
// review). A move within review, as a reject or a send back, is not work.
func workedTicket(c *core.Cmd, w workflow.Config, ticketID, actor string) (bool, error) {
	var n int
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?",
		c.WS, ticketID, actor).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT payload FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ? AND actor_id = ?",
		c.WS, ticketID, EventTransitioned, actor)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	review := func(state string) bool {
		s, ok := w.StateByName(state)
		return ok && s.Category == workflow.CategoryReview
	}
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return false, err
		}
		var p struct{ From, To string }
		if json.Unmarshal([]byte(payload), &p) == nil && review(p.To) && !review(p.From) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// scopeHeld says every type, priority and label set the ticket carried
// since seq, by its ticket.updated events' was and set, is in scope.
func scopeHeld(c *core.Cmd, ticketID string, seq int64, s workflow.ApproveByReview) (bool, error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT payload FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ? AND seq > ?`,
		c.WS, ticketID, EventUpdated, seq)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var payload string
		if err := rows.Scan(&payload); err != nil {
			return false, err
		}
		var p struct{ Set, Was scopeValues }
		if json.Unmarshal([]byte(payload), &p) != nil {
			continue
		}
		for _, v := range []scopeValues{p.Set, p.Was} {
			if v.Type != nil && len(s.Types) > 0 && !slices.Contains(s.Types, *v.Type) {
				return false, nil
			}
			if v.Priority != nil && len(s.Priorities) > 0 && !slices.Contains(s.Priorities, *v.Priority) {
				return false, nil
			}
			if slices.ContainsFunc(v.Labels, func(l string) bool { return slices.Contains(s.ExcludeLabels, l) }) {
				return false, nil
			}
		}
	}
	return true, rows.Err()
}

// scopeValues are the scope's attributes a ticket.updated changed.
type scopeValues struct {
	Type     *string  `json:"type"`
	Priority *string  `json:"priority"`
	Labels   []string `json:"labels"`
}

// HeadRevision is the ticket's head_revision field, "" when unset: the
// revision a review records it reviewed.
func HeadRevision(c *core.Cmd, ticketID string) (string, error) {
	var fields string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT fields FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, ticketID).Scan(&fields); err != nil {
		return "", err
	}
	var f map[string]any
	_ = json.Unmarshal([]byte(fields), &f)
	h, _ := f["head_revision"].(string)
	return h, nil
}

// approvalRec is the approve move a ticket stands on.
type approvalRec struct {
	at, seq               int64
	from, to, via, review string
	byAgent               bool // an agent made the move
	reviewer              *Reviewer
}

// lastApproval is the approve move the ticket stands on (approvalJudge), or
// nil when there is none.
func lastApproval(ctx context.Context, q store.Queryer, ws int64, ticketID string, wc *workflow.Config) (*approvalRec, error) {
	rows, err := q.QueryContext(ctx, `SELECT seq, at, actor_kind, payload FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ?
		ORDER BY seq DESC`, ws, ticketID, EventTransitioned)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	j := approvalJudge{wc: wc}
	for rows.Next() {
		var rec approvalRec
		var kind, payload string
		if err := rows.Scan(&rec.seq, &rec.at, &kind, &payload); err != nil {
			return nil, err
		}
		rec.byAgent = kind == core.KindAgent
		var p struct {
			From, To, Via, Review string
			Reviewer              *Reviewer
		}
		if json.Unmarshal([]byte(payload), &p) != nil {
			continue
		}
		approves, ends := j.read(p.From, p.To)
		if approves {
			rec.from, rec.to, rec.via, rec.review, rec.reviewer = p.From, p.To, p.Via, p.Review, p.Reviewer
			return &rec, nil
		}
		if ends {
			return nil, nil
		}
	}
	return nil, rows.Err()
}

// approvalJudge reads a ticket's moves newest first for the approval it
// stands on: the newest move that approves (approvingMove), unless a later
// one undid it. What undoes it is a reject, out of a state that waits for
// an approval elsewhere than its approving move leads; a reopen, out of done
// or closed; and a move back over the approving step, to an open state at or
// before it in the workflow's order. A move forward undoes nothing, but a
// project asks anew: entering its Checking ends its plan's approval.
type approvalJudge struct {
	wc *workflow.Config
	// result reads for an approval of the result (ofTheResult): one that
	// leads into work is a move as any other.
	result bool
	// back is the earliest open state a move read so far led to, by its
	// place in the workflow's order counted from 1; 0 before there is one.
	back int
}

// read judges the next older move: approves says the ticket stands on it,
// ends that it stands on none. Neither: read on.
func (j *approvalJudge) read(from, to string) (approves, ends bool) {
	if e, ok := approvingMove(j.wc, from); ok && (!j.result || e.To != to || ofTheResult(j.wc, to)) {
		approves = e.To == to && !j.wentBack(from)
		return approves, !approves
	}
	fs, _ := j.wc.StateByName(from)
	ts, known := j.wc.StateByName(to)
	if finished(ts) {
		return false, false
	}
	if finished(fs) || ts.Approvers == workflow.ApproversArcs {
		return false, true
	}
	if at := statePlace(j.wc, to); known && (j.back == 0 || at < j.back) {
		j.back = at
	}
	return false, false
}

// wentBack says a move read so far led back over the approving step step.
func (j *approvalJudge) wentBack(step string) bool {
	return j.back > 0 && j.back <= statePlace(j.wc, step)
}

// pastApproval says a ticket in state stands past the approving step, whose
// approve move leads to into: there, in an open state after the step, or in
// one the workflow no longer has.
func pastApproval(wc *workflow.Config, state, step, into string) bool {
	s, known := wc.StateByName(state)
	return state == into || !known || !finished(s) && statePlace(wc, step) < statePlace(wc, state)
}

// statePlace is where a state comes in the workflow's order, from 1; 0 for
// one it does not have.
func statePlace(wc *workflow.Config, name string) int {
	return 1 + slices.IndexFunc(wc.Workflow.States, func(s workflow.State) bool { return s.Name == name })
}

// approvingMove is the move that approves out of a state that waits for an
// approval: the one labelled approve or, where a workspace calls it
// otherwise, the one the Approve button makes (ForwardApproval), when it
// leads to review or done. A person's answer that sends a ticket back into
// work approves nothing; a project's plan is approved into work.
func approvingMove(wc *workflow.Config, state string) (workflow.Transition, bool) {
	s, _ := wc.StateByName(state)
	if !s.OpensApproval() {
		return workflow.Transition{}, false
	}
	if e, ok := workflow.ApproveEdge(wc.Workflow, state); ok {
		return e, true
	}
	e, ok := wc.ForwardApproval(state)
	return e, ok && (s.Approvers == workflow.ApproversArcs || ofTheResult(wc, e.To))
}

// ofTheResult says an approval that leads to state is one of the result, not
// of a plan or an answer: the state's category is review or done.
func ofTheResult(wc *workflow.Config, state string) bool {
	s, _ := wc.StateByName(state)
	return s.Category == workflow.CategoryReview || s.Category == workflow.CategoryDone
}

func finished(s workflow.State) bool {
	return s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed
}

// sendsBackReview is the review a move from to sends back: where the ticket
// stands on an approval by review and the move undoes it (approvalJudge),
// from where it led or an open state past it; "" otherwise. A reopen of a
// ticket that went on to done is no send back.
func sendsBackReview(c *core.Cmd, ticketID, from, to string, wc *workflow.Config) (string, error) {
	if ts, _ := wc.StateByName(to); finished(ts) {
		return "", nil
	}
	j := approvalJudge{wc: wc}
	_, ends := j.read(from, to)
	undoes := func(step, into string) bool {
		return pastApproval(wc, from, step, into) && (ends || j.wentBack(step))
	}
	// Most moves can undo none: they read nothing.
	if !slices.ContainsFunc(wc.Workflow.States, func(s workflow.State) bool {
		e, ok := approvingMove(wc, s.Name)
		return ok && undoes(s.Name, e.To)
	}) {
		return "", nil
	}
	rec, err := lastApproval(c.Ctx, c.Q, c.WS, ticketID, wc)
	if err != nil || rec == nil || rec.via != ViaApproveByReview || !undoes(rec.from, rec.to) {
		return "", err
	}
	return rec.review, nil
}

// approvalView is ticket.get's approval: the approve move the ticket
// stands on, and whether the reader, a person, may send it back now, and
// to where: the people-only move back out of the state approved
// (sendBackEdge), which the web sends, when the move itself would let them
// make it (personMayMove).
func approvalView(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, wc *workflow.Config, tk *row) (*api.TicketApproval, error) {
	rec, err := lastApproval(ctx, q, ws, tk.ID, wc)
	if err != nil || rec == nil {
		return nil, err
	}
	out := &api.TicketApproval{By: api.ApprovalByPerson, At: rec.at}
	if rec.byAgent {
		out.By = api.ApprovalByAgent
	}
	if rec.via == ViaApproveByReview {
		out.By, out.Review = api.ApprovalByReview, rec.review
		if rv := rec.reviewer; rv != nil {
			out.Reviewer = &api.ApprovalReviewer{Handle: rv.Handle, Kind: rv.Kind, Session: rv.Session}
		}
	}
	if a.Kind == core.KindHuman && tk.State == rec.to {
		if e := sendBackEdge(wc, rec); e != nil {
			if out.SendBack, err = personMayMove(ctx, q, ws, a, wc, tk, e); err != nil {
				return nil, err
			}
			if out.SendBack {
				out.SendBackTo = e.To
			}
		}
	}
	return out, nil
}

// FinishedOf is the Finished row (BAT-249) of the ticket ticketID in
// workspace ws, for reader a, while it stands on the approval by review
// that names review: nil once a send back, a reject or a reopen undid it.
// It offers a Send back, or once done a Reopen, that a may make.
// The row's id and at are its caller's.
func FinishedOf(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, ticketID, review string) (*api.FinishedRow, error) {
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	tk, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+" FROM ticket t WHERE t.workspace_id = ? AND t.id = ?", ws, ticketID))
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sp.withArc(tk.Type)
	wc := sp.forType(tk.Type)
	ap, err := approvalView(ctx, q, ws, a, wc, tk)
	if err != nil || ap == nil || ap.By != api.ApprovalByReview || ap.Review != review {
		return nil, err
	}
	out := &api.FinishedRow{Workspace: sp.Key, Ticket: fmt.Sprintf("%s-%d", sp.Key, tk.Number), Title: tk.Title, State: tk.State, Version: tk.Version,
		Review: review, Reviewer: ap.Reviewer, SendBack: ap.SendBack, SendBackTo: ap.SendBackTo}
	if st, _ := wc.StateByName(tk.State); st.Category == workflow.CategoryDone {
		if e := reopenEdge(wc, tk.State); e != nil {
			if out.Reopen, err = personMayMove(ctx, q, ws, a, wc, tk, e); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// ActTicket is a ticket as a Finished row of a coordinator's act reads it
// (BAT-D54 C): its key, title, state now and version, the category of
// that state, and on an arc in a closed state where Restore takes it.
type ActTicket struct {
	Key, Title, State, Category, RestoreTo string
	Version                                int64
	// row and cfg are the ticket as read and its type's workflow, for
	// Undoer.
	row *row
	cfg *workflow.Config
}

// ActTicketOf reads ticket ticketID of workspace ws for a coordinator's
// act's Finished row; nil when it is gone.
func ActTicketOf(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*ActTicket, error) {
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	r, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+" FROM ticket t WHERE t.workspace_id = ? AND t.id = ?", ws, ticketID))
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sp.withArc(r.Type)
	wc := sp.forType(r.Type)
	back, err := restoreTo(ctx, q, ws, wc, r)
	if err != nil {
		return nil, err
	}
	st, _ := wc.StateByName(r.State)
	return &ActTicket{Key: fmt.Sprintf("%s-%d", sp.Key, r.Number), Title: r.Title, State: r.State, Category: st.Category, RestoreTo: back, Version: r.Version, row: r, cfg: wc}, nil
}
