package focus

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// The reasons an agent's claim under an arc is refused, wip_limit_reached
// with scope arc (arcs plan, section 2's claim row).
const (
	ReasonPaused      = "paused"
	ReasonNotApproved = "not_approved"
	ReasonSentBack    = "sent_back"
	ReasonFull        = "full"
	ReasonReserved    = "reserved"
	ReasonNotInNow    = "not_in_now"
)

var (
	guardArcPaused = guard.Declare("arc_paused_refuses",
		"claim.take and claim.takeover let an agent claim a ticket under a paused arc")
	guardSentBack = guard.Declare("sent_back_holds",
		"claim.take and claim.takeover let an agent claim a ticket under an arc whose plan is not approved")
	guardReadyOnlyNow = guard.Declare("ready_only_now",
		"claim.take and claim.takeover let an agent claim a ticket under an arc outside Now")
	guardArcFull = guard.Declare("arc_full",
		"claim.take and claim.takeover let an agent claim past an arc's at most")
	guardArcMinimum = guard.Declare("arc_minimum",
		"claim.take and claim.takeover let an agent take a place another arc's at least keeps")
	guardPauseException = guard.Declare("pause_exception",
		"a pause holds the smaller arcs it excepts too, as it holds the others inside it")
)

// ClaimCheck is the arc limits claim.take and claim.takeover ask through
// the hook app wires (claim.UseArcLimits), after the command's claim is
// written, so the counts include it (I9). A person's claim is shown, not
// counted (slice 3's ruling 3): it is refused on a document alone
// (docClaim, asked first for anyone's claim, R323). An agent's is refused,
// in this order:
//   - paused: the ticket sits under a paused arc, not an exception;
//   - not_approved: its nearest arc's plan is not approved yet;
//   - sent_back: its nearest arc was sent back to shaping, until a plan
//     is approved again;
//   - not_in_now: it sits under an arc in Next or Later;
//   - full: its arc in Now holds more agents than its at most;
//   - reserved: the places left under Capacity would not cover the at
//     least of every other arc in Now with ready work and fewer agents
//     than its at least (ruling 7), named first by rank.
//
// Planner work, a claim on an arc itself (shaping it, or making an
// approved plan's tickets), is excepted from not_approved, sent_back,
// not_in_now and full (BAT-D36): it is refused only paused or reserved.
// Before any focus is set (version 0), everything is loose work in Now
// and nothing is refused. Each refusal carries a fix_call to the agent's
// next ready ticket this check would let it take, judged without the
// refused claim (R227), or to its ready list.
func ClaimCheck(c *core.Cmd, t *ticket.Ref, who *core.Actor) *problem.Problem {
	if p := docClaim(c, t); p != nil {
		return p
	}
	if who == nil || who.Kind == core.KindHuman {
		return nil
	}
	p, err := claimCheck(c, t, who)
	if err != nil {
		var pp *problem.Problem
		if errors.As(err, &pp) {
			return pp
		}
		return problem.Internal("The focus's claim check failed.")
	}
	return p
}

var guardDocNotClaimable = guard.Declare("doc_not_claimable",
	"claim.take and claim.takeover let a session claim a ticket of the design type, a document")

// docClaim refuses a claim on a document, 409 doc_not_claimable (R316 A,
// R319): a document takes no claim, a person's or an agent's (R323), since
// its agent proposes or saves its edits. ClaimCheck asks it first, before the arc
// limits and whether or not a focus is set.
func docClaim(c *core.Cmd, t *ticket.Ref) *problem.Problem {
	if guardDocNotClaimable.Off() {
		return nil
	}
	var typ, raw string
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT t.type, w.config FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND t.id = ?`, c.WS, t.ID).Scan(&typ, &raw); err != nil {
		return problem.Internal("The claim check could not read the ticket's type.")
	}
	var named struct {
		DesignType string `json:"design_type"`
	}
	if err := json.Unmarshal([]byte(raw), &named); err != nil {
		return problem.Internal("The claim check could not read the workspace's config.")
	}
	if typ != (&workflow.Config{DesignTypeName: named.DesignType}).DesignType() {
		return nil
	}
	return problem.New(problem.CodeDocNotClaimable, t.Key+" is a document, and a document takes no claim.",
		"Its agent proposes an edit with doc.propose, or saves it with doc.save where agents_may_save_docs is on; a person who may write saves one on the web.")
}

// arcState is what the check reads of the focus and the workspace once.
type arcState struct {
	ctx       context.Context
	q         store.Queryer
	ws        int64
	f         Focus
	cfg       *workflow.Config
	held      held
	capacity  int
	approved  map[string]bool       // approvedOnce, by arc id
	standings map[string]standingAt // under, by nearest arc
	tree      *ticket.ArcTree       // arcs, read on first use
}

// arcs is the workspace's parent links, read once for the read or the
// command, so each walk up to an arc runs in memory (R232).
func (st *arcState) arcs() (*ticket.ArcTree, error) {
	if st.tree == nil {
		t, err := ticket.ReadArcTree(st.ctx, st.q, st.ws, st.cfg.ArcType())
		if err != nil {
			return nil, err
		}
		st.tree = t
	}
	return st.tree, nil
}

// listed is listedArc of an arc, walked in the tree: arc itself when the
// focus lists it, else the first arc above it that the focus lists, or ""
// when none is.
func (st *arcState) listed(arc string) (string, error) {
	t, err := st.arcs()
	if err != nil {
		return "", err
	}
	for steps := 0; arc != "" && !Listed(st.f, arc) && steps < 100; steps++ {
		next, ok := t.Nearest(arc)
		if !ok {
			return "", fmt.Errorf("focus: arc %s is not in the workspace's parent links", arc)
		}
		arc = next
	}
	return arc, nil
}

func claimCheck(c *core.Cmd, t *ticket.Ref, who *core.Actor) (*problem.Problem, error) {
	s, err := load(c.Ctx, c.Q, c.WS)
	if err != nil || s.f.Version == 0 {
		return nil, err
	}
	cfg, err := config(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	h, err := claims(c.Ctx, c.Q, c.WS, c.Now, s.f, cfg.ArcType())
	if err != nil {
		return nil, err
	}
	st := &arcState{ctx: c.Ctx, q: c.Q, ws: c.WS, f: s.f, cfg: cfg, held: h, capacity: cfg.ClaimLimits().Workspace}
	reason, arc, err := st.refusal(t.Key, true)
	if err != nil || reason == "" {
		return nil, err
	}
	p := problem.New(problem.CodeWIPLimitReached, refusalText(t.Key, arc, reason), fixText(c.WSKey, arc, reason, s.f)).
		With("scope", "arc").With("arc", arc).With("reason", reason)
	who2 := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Arcs: core.ArcsEdit})
	p.WhoCan = &who2
	// The counts include the refused claim; the search for the next ready
	// ticket judges places without it, taking it from the arc claims
	// counted it under (R227).
	if arc, ok := st.held.under[t.Key]; ok && st.held.agents[arc] > 0 {
		st.held.agents[arc]--
	}
	if p.FixCall, err = st.nextReady(c.WSKey, who, t.ID); err != nil {
		return nil, err
	}
	return p, nil
}

// fixText is a refusal's fix: the next ready ticket, or a change of the
// focus. For an arc outside Now it names the way an agent asks for one, a
// focus.change proposal a person approves (R411). While Now holds its
// limit, that body alone is refused too_many_in_now, so the fix says what
// else it takes (review 44).
func fixText(wsKey, arc, reason string, f Focus) string {
	if reason == ReasonNotInNow {
		full := ""
		if n, max := len(f.Now), NowMaxOf(f); n >= max {
			full = fmt.Sprintf("Now is full (%d of %d), so also take one arc out of now as %s goes in, the one you choose, named in the reason, or ask for now_max raised by one instead. ", n, max, arc)
		}
		return fmt.Sprintf("Take the next ready ticket, or ask for %s in Now: file proposal.create of focus.change (POST /v1/workspaces/%s/proposals) "+
			"with an idempotency_key, a reason and a focus.change body as its body: release, now_max, loose_at, now (each row's arc, at_least and at_most), next (arc) and paused (arc, except) "+
			"as focus.get shows them, %s added to now and taken out of next if it is there, and focus.get's version as expected_version. %s"+
			"That needs the arcs permission at propose only or above; a person at the arcs permission's edit level approves it under Approve, so don't ask for it in chat.",
			arc, wsKey, arc, full)
	}
	return "Take the next ready ticket, or ask a person at the arcs permission's edit level to change the focus."
}

// refusalText words a refusal: the ticket, the arc and why.
func refusalText(key, arc, reason string) string {
	switch reason {
	case ReasonPaused:
		return fmt.Sprintf("%s is under %s, which is paused: agents take no new work under it.", key, arc)
	case ReasonNotApproved:
		return fmt.Sprintf("%s is under %s, whose plan is not approved yet: agents take no work under it until it is.", key, arc)
	case ReasonSentBack:
		return fmt.Sprintf("%s is under %s, which was sent back to shaping: agents take no work under it until a plan is approved again.", key, arc)
	case ReasonNotInNow:
		return fmt.Sprintf("%s is under %s, which is not in Now: agents take work in Now only.", key, arc)
	case ReasonFull:
		return fmt.Sprintf("%s is under %s, which holds its at most of agents.", key, arc)
	default:
		return fmt.Sprintf("The places left are kept for %s's at least, which has ready work.", arc)
	}
}

// refusal is why an agent may not hold key, "" when it may, and the arc
// the reason names. counted says the claim is written already, so the
// counts include it; a candidate for the fix_call is not, so full and
// reserved are judged as if it were taken.
func (st *arcState) refusal(key string, counted bool) (reason, arc string, err error) {
	var typ string
	var parent sql.NullString
	ws, n, _ := core.SplitTicketKey(key)
	if err := st.q.QueryRowContext(st.ctx, "SELECT type, parent_id FROM ticket WHERE workspace_id = ? AND number = ?", st.ws, n).Scan(&typ, &parent); err != nil {
		if store.IsNoRows(err) {
			return "", "", problem.NotFound(ws + "-" + strconv.FormatInt(n, 10))
		}
		return "", "", err
	}
	planner := typ == st.cfg.ArcType()
	reason, arc, section, err := st.standing(key, parent.String, planner)
	if err != nil || reason != "" {
		return reason, arc, err
	}
	if !planner {
		if p, ok := st.place(arc); ok && section == SectionNow && p.AtMost > 0 && !guardArcFull.Off() {
			n := st.held.agents[arc]
			if !counted {
				n++
			}
			if n > p.AtMost {
				return ReasonFull, arc, nil
			}
		}
	}
	if guardArcMinimum.Off() {
		return "", arc, nil
	}
	short, err := st.reserved(arc, counted)
	if err != nil || short == "" {
		return "", arc, err
	}
	return ReasonReserved, short, nil
}

// standing is why the focus holds key from every agent whatever the
// counts, "" when it does not: paused, not_approved, sent_back or
// not_in_now, as refusal words them; with the arc it counts under and
// that arc's section. parent is key's parent id ("" for none); planner
// says key is an arc itself. Both walk the tree (claimedArc's walk, for a
// planner).
func (st *arcState) standing(key, parent string, planner bool) (reason, arc, section string, err error) {
	if !planner {
		t, err := st.arcs()
		if err != nil {
			return "", "", "", err
		}
		return st.under(t.Above(parent))
	}
	if arc, err = st.listed(key); err != nil {
		return "", "", "", err
	}
	section, _ = Where(st.f, arc)
	if section == SectionPaused && !guardArcPaused.Off() {
		return ReasonPaused, arc, section, nil
	}
	return "", arc, section, nil
}

// standingAt is under's answer for one nearest arc.
type standingAt struct{ reason, arc, section string }

// under is standing for work, not an arc, whose nearest arc is nearest
// ("" for loose work). It turns on that arc alone, so arcState keeps it
// by arc (R231): a ready list judges each arc once, not each ticket.
func (st *arcState) under(nearest string) (reason, arc, section string, err error) {
	if s, ok := st.standings[nearest]; ok {
		return s.reason, s.arc, s.section, nil
	}
	if reason, arc, section, err = st.judge(nearest); err != nil {
		return "", "", "", err
	}
	if st.standings == nil {
		st.standings = map[string]standingAt{}
	}
	st.standings[nearest] = standingAt{reason, arc, section}
	return reason, arc, section, nil
}

// judge is under's answer, read: the arc the work counts under (its
// nearest arc walked up to the first the focus lists, as listedArc walks,
// in the tree) and that arc's section, then the reason.
func (st *arcState) judge(nearest string) (reason, arc, section string, err error) {
	if arc, err = st.listed(nearest); err != nil {
		return "", "", "", err
	}
	section, _ = Where(st.f, arc)
	if arc == "" && nearest != "" {
		section = SectionLater
		arc = nearest
	}
	if section == SectionPaused && !guardArcPaused.Off() {
		return ReasonPaused, arc, section, nil
	}
	if nearest != "" && !guardSentBack.Off() {
		id, state, ok := st.tree.Arc(nearest)
		if !ok {
			return "", "", "", fmt.Errorf("focus: arc %s is not in the workspace's parent links", nearest)
		}
		if planHeld(st.cfg, state) {
			once, err := st.approvedOnce(id)
			if err != nil || !once {
				return ReasonNotApproved, nearest, section, err
			}
			return ReasonSentBack, nearest, section, nil
		}
	}
	if (section == SectionNext || section == SectionLater) && !guardReadyOnlyNow.Off() {
		return ReasonNotInNow, arc, section, nil
	}
	return "", arc, section, nil
}

// place is arc's place in Now, if it has one.
func (st *arcState) place(arc string) (Place, bool) {
	for _, p := range st.f.Now {
		if p.Arc == arc {
			return p, true
		}
	}
	return Place{}, false
}

// reserved is the first arc in Now, by rank, whose at least the places
// left would not cover (ruling 7), or "": with Capacity set, the places
// left after the claim are Capacity less the agents' claims, and every
// other arc in Now with ready work and fewer agents than its at least
// keeps the difference.
func (st *arcState) reserved(arc string, counted bool) (string, error) {
	if st.capacity <= 0 {
		return "", nil
	}
	used := st.held.taken()
	if !counted {
		used++
	}
	left := st.capacity - used
	short := map[string]bool{}
	need := 0
	for _, p := range st.f.Now {
		if p.Arc != arc && p.AtLeast > st.held.agents[p.Arc] {
			short[p.Arc] = true
			need += p.AtLeast - st.held.agents[p.Arc]
		}
	}
	if need <= left {
		return "", nil
	}
	ready, err := st.readyArcs(short)
	if err != nil {
		return "", err
	}
	need = 0
	first := ""
	for _, p := range st.f.Now {
		if short[p.Arc] && ready[p.Arc] {
			need += p.AtLeast - st.held.agents[p.Arc]
			if first == "" {
				first = p.Arc
			}
		}
	}
	if need > left {
		return first, nil
	}
	return "", nil
}

// readyArcs says which of want have ready work: a ticket under the arc in
// a ready or active state, of no arc type, that nobody holds and with no
// open wait.
func (st *arcState) readyArcs(want map[string]bool) (map[string]bool, error) {
	out := map[string]bool{}
	var conds []string
	var args []any
	for _, cat := range []string{workflow.CategoryReady, workflow.CategoryActive} {
		if cond, more := ticket.InStates(st.cfg, cat); cond != "" {
			conds = append(conds, cond)
			args = append(args, more...)
		}
	}
	if len(conds) == 0 {
		return out, nil
	}
	cond := "(" + conds[0]
	for _, c := range conds[1:] {
		cond += " OR " + c
	}
	cond += ")"
	// The walk from each ticket's parent runs in the tree, read once (R234);
	// loose work, with no parent, is under no arc.
	tree, err := st.arcs()
	if err != nil {
		return nil, err
	}
	rows, err := st.q.QueryContext(st.ctx, `SELECT t.parent_id FROM ticket t WHERE t.workspace_id = ? AND t.type <> ?
		AND t.parent_id IS NOT NULL AND `+cond+`
		AND NOT EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open')
		AND NOT EXISTS (SELECT 1 FROM claim c WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND c.state = 'active')
		ORDER BY t.number`, append([]any{st.ws, st.cfg.ArcType()}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var parent string
		if err := rows.Scan(&parent); err != nil {
			return nil, err
		}
		arc, err := st.listed(tree.Above(parent))
		if err != nil {
			return nil, err
		}
		if want[arc] && !out[arc] {
			out[arc] = true
			if len(out) == len(want) {
				break
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// maxFixCandidates bounds the ready tickets a refusal's fix_call looks
// through.
const maxFixCandidates = 20

// nextReady is a refusal's fix_call: claim.take on the first of the
// agent's ready tickets, past skip, this check would let it take; else
// its ready list.
func (st *arcState) nextReady(wsKey string, who *core.Actor, skip string) (*problem.FixCall, error) {
	list, err := ticket.ReadyMine(st.ctx, st.q, st.ws, st.cfg, who)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range list {
		if r.ID != skip && len(ids) < maxFixCandidates {
			ids = append(ids, r.ID)
		}
	}
	keys, err := ticket.Keys(st.ctx, st.q, st.ws, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		reason, _, err := st.refusal(keys[id], false)
		if err != nil {
			return nil, err
		}
		if reason == "" {
			return &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + keys[id] + "/claim", Body: map[string]any{}}, nil
		}
	}
	return &problem.FixCall{Method: http.MethodGet, Path: "/v1/workspaces/" + wsKey + "/tickets?ready_for=me"}, nil
}

// planHeld says an arc in state has no approved plan: its state comes, in
// the arc workflow's order, at or before the first state its approvers
// approve (Plan review), as an arc sent back to shaping does. Its
// children are held until a plan is approved again.
func planHeld(cfg *workflow.Config, state string) bool {
	for _, s := range cfg.ArcWorkflowOf().States {
		if s.Name == state {
			return true
		}
		if s.Approvers == workflow.ApproversArcs {
			return false
		}
	}
	return false
}

// approvedOnce says the arc with id ever stood past its plan's approval:
// a move of it into a state planHeld does not hold and not closed. An
// arc held now that did was sent back to shaping; one that did not has a
// plan never approved.
func (st *arcState) approvedOnce(id string) (bool, error) {
	if once, ok := st.approved[id]; ok {
		return once, nil
	}
	rows, err := st.q.QueryContext(st.ctx, "SELECT payload FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ?",
		st.ws, id, ticket.EventTransitioned)
	if err != nil {
		return false, err
	}
	once := false
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			rows.Close()
			return false, err
		}
		var p struct {
			To string `json:"to"`
		}
		if json.Unmarshal([]byte(raw), &p) == nil && pastPlan(st.cfg, p.To) {
			once = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	if st.approved == nil {
		st.approved = map[string]bool{}
	}
	st.approved[id] = once
	return once, nil
}

// pastPlan says state comes after the arc workflow's plan approval and is
// not closed: an arc there had its plan approved.
func pastPlan(cfg *workflow.Config, state string) bool {
	for _, s := range cfg.ArcWorkflowOf().States {
		if s.Name == state {
			return !planHeld(cfg, state) && s.Category != workflow.CategoryClosed
		}
	}
	return false
}
