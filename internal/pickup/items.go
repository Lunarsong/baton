package pickup

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardAssignedOpens = guard.Declare("pickup_assigned_opens",
		"a ticket assigned to an agent that it has not claimed gets no pick-up record, so it waits on a silent agent for ever")
	guardNeverDecisions = guard.Declare("pickup_never_decisions",
		"a decision addressed to an agent with no deadline is sent on to the agent's person like a question, so who may answer it changes")
	guardReviewAssigned = guard.Declare("pickup_review_assigned",
		"a ticket in review assigned to an agent that nobody holds gets no pick-up record, so the review waits on a silent agent for ever")
	guardClockStart = guard.Declare("pickup_clock_start",
		"an assigned ticket's clock runs from its last change, so any edit restarts it")
	guardWaitReopens = guard.Declare("pickup_wait_reopens",
		"an assigned record closed because a wait opened on its ticket stays closed when the wait closes, so the ticket waits on a silent agent for ever")
	guardReviewPicksUp = guard.Declare("pickup_review_picks_up",
		"the agent's review.submit on a ticket assigned to it does not pick it up, so a review given without a claim is sent on as if never given")
)

// Reassign replaces assignee from with person to on a ticket, in the
// command, and returns "" when it did, or why it did not: internal/ticket's Reassign, wired
// by internal/app, since pickup imports no ticket.
type Reassign func(c *core.Cmd, ticket, from, to string) (string, error)

var reassign Reassign

// UseReassign sets the ticket reassignment the sweep uses.
func UseReassign(f Reassign) { reassign = f }

// OwnWork names, by id, the actors that wrote or held a ticket of type
// typ since its work began, under the workspace config cfg: internal/
// ticket's OwnWork, wired by internal/app.
type OwnWork func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, typ, ticket string) (map[string]bool, error)

var ownWork OwnWork

// UseOwnWork sets the read of a ticket's own workers that newAssigned and
// closeAssigned use.
func UseOwnWork(f OwnWork) { ownWork = f }

// QuietEnds says when the quiet hours of each quiet ticket of ids end
// (BAT-D121): internal/ticket's QuietEnds, wired by internal/app.
type QuietEnds func(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, ids []string, now int64) (map[string]int64, error)

var quietEnds QuietEnds

// UseQuietEnds sets the read of quiet tickets that newAssigned uses.
func UseQuietEnds(f QuietEnds) { quietEnds = f }

// BeingBuilt says whether a ticket of type typ in state is a project whose
// tickets are being built: internal/ticket's, wired by internal/app.
type BeingBuilt func(cfg *workflow.Config, typ, state string) bool

var beingBuilt BeingBuilt

// UseBeingBuilt sets the read of projects being built that newAssigned uses.
func UseBeingBuilt(f BeingBuilt) { beingBuilt = f }

var guardPickupBuilt = guard.Declare("pickup_built",
	"a day after the claim on a project whose tickets are being built ends, its assignee's person hears that nobody picked the project up")

var guardQuietClock = guard.Declare("pickup_quiet_clock",
	"a ticket's pick-up clock runs from its last claim's end while it waits quiet for its agent, so its person hears that nobody picked it up before its hours are over")

var guardReviewOwnWork = guard.Declare("pickup_review_own_work",
	"an agent that did a ticket's work and released it in a review state gets an assigned record for its own review, so its person hears it did not pick it up")

// candidate is an item addressed to an agent that has no record yet.
type candidate struct {
	ws                    int64
	object, ticket, agent string
	at                    int64
	// review is an assigned ticket in a review state, due its review time.
	review bool
}

// lastClaimEnd is the end of a ticket's last claim, 0 with none.
const lastClaimEnd = `COALESCE((SELECT MAX(l.ended_at) FROM claim l WHERE l.workspace_id = t.workspace_id AND l.ticket_id = t.id), 0)`

// assignedSQL selects the tickets assigned to an agent that nobody holds
// a claim on, with no open wait, and no assigned record for that agent
// from the ticket's current start: workspace, ticket, type, state, the
// assignment's time, the ticket's entry into its state, its last claim's
// end, and the agent. The clock starts at the latest of the three, so an
// edit does not restart it; a record from an earlier start (closed by the
// agent's claim, say, before another did the work and moved the ticket to
// review) is opened again. newAssigned drops a review the agent's own work
// is in.
// Whether the ticket is held (in a ready, an active or a review state) is
// the workspace config's, which holdableSQL reads into where. The read
// starts at the ticket's state index, so the assignees of done tickets
// are never read: SQLite keeps a CROSS JOIN's order.
func assignedSQL(where string) string {
	start := clockStart()
	return `SELECT t.workspace_id, t.id, t.type, t.state, ` + start + `, a.id, ` + heldSince() + ` FROM ticket t
		CROSS JOIN ticket_assignee ta
		JOIN actor a ON a.id = ta.actor_id AND a.kind = 'agent'
		WHERE ta.workspace_id = t.workspace_id AND ta.ticket_id = t.id AND NOT EXISTS (SELECT 1 FROM claim l WHERE l.workspace_id = t.workspace_id AND l.ticket_id = t.id AND l.state = 'active')
		AND NOT EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open')
		AND NOT EXISTS (SELECT 1 FROM pickup p WHERE p.workspace_id = t.workspace_id AND p.item_kind = 'assigned'
			AND p.object_id = t.id AND p.agent_id = a.id AND p.clock_from >= ` + start + `)
		AND ` + since(start, "t.workspace_id") + where
}

// lastWaitEnd is the close of a ticket's last closed wait, 0 with none.
const lastWaitEnd = `COALESCE((SELECT MAX(w.closed_at) FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id), 0)`

// clockStart is an assigned ticket's clock start in SQL: the latest of
// its assignment, its entry into its current state, its last claim's end
// and its last wait's close, so a record closed because a wait opened is
// opened again, its clock from the close, once the wait closes.
func clockStart() string {
	if guardClockStart.Off() {
		return "t.updated_at"
	}
	if guardWaitReopens.Off() {
		return greatest("ta.assigned_at", "t.state_entered_at", lastClaimEnd)
	}
	return greatest("ta.assigned_at", "t.state_entered_at", lastClaimEnd, lastWaitEnd)
}

// heldSince is 1 when an assigned ticket's last claim ended after its
// clock would else have started (clockStart): whoever it is assigned to, it
// was picked up since. 0 else.
func heldSince() string {
	return "CASE WHEN " + lastClaimEnd + " > " + greatest("ta.assigned_at", "t.state_entered_at", lastWaitEnd) + " THEN 1 ELSE 0 END"
}

// greatest is the greatest of the SQL expressions xs, in SQL both engines
// read: the first that is at least every later one.
func greatest(xs ...string) string {
	s := "CASE"
	for i, x := range xs[:len(xs)-1] {
		s += " WHEN " + x + " >= " + strings.Join(xs[i+1:], " AND "+x+" >= ") + " THEN " + x
	}
	return s + " ELSE " + xs[len(xs)-1] + " END"
}

// holdable reports whether a ticket of type typ in state is one its
// assignee could take up now, and whether that is a review: in a ready
// or an active state of its type's workflow, or a review state (R481: a
// review assigned to an agent goes the assigned way, with the review
// time).
func holdable(cfg *workflow.Config, typ, state string) (ok, review bool) {
	st, found := cfg.ForType(typ).StateByName(state)
	if !found {
		return false, false
	}
	return stateHoldable(st)
}

// stateHoldable is holdable for a state of the workflow.
func stateHoldable(st workflow.State) (ok, review bool) {
	if st.Category == workflow.CategoryReview && !guardReviewAssigned.Off() {
		return true, true
	}
	return st.Category == workflow.CategoryReady || st.Category == workflow.CategoryActive, false
}

// holdableSQL is the SQL condition, with its arguments, that ticket t is
// in a state its assignee could take up now under the workspace config
// cfg (holdable): the arc and the design types in their own workflows,
// every other type in cfg's. It names the states, so the read starts at
// the ticket's state index.
func holdableSQL(cfg *workflow.Config) (string, []any) {
	var ors, all []string
	var args, allArgs []any
	clause := func(typeCond string, typeArgs []any, wf workflow.Workflow) {
		var marks []string
		var states []any
		for _, st := range wf.States {
			if ok, _ := stateHoldable(st); ok {
				marks = append(marks, "?")
				states = append(states, st.Name)
			}
		}
		if len(marks) == 0 {
			return
		}
		ors = append(ors, "("+typeCond+" AND t.state IN ("+strings.Join(marks, ", ")+"))")
		args = append(append(args, typeArgs...), states...)
		all = append(all, marks...)
		allArgs = append(allArgs, states...)
	}
	var own []string
	var ownArgs []any
	for _, typ := range []string{cfg.ArcType(), cfg.DesignType()} {
		if typ == "" || slices.Contains(ownArgs, any(typ)) {
			continue
		}
		own = append(own, "?")
		ownArgs = append(ownArgs, typ)
		clause("t.type = ?", []any{typ}, cfg.ForType(typ).Workflow)
	}
	general := "1 = 1"
	if len(own) > 0 {
		general = "t.type NOT IN (" + strings.Join(own, ", ") + ")"
	}
	clause(general, ownArgs, cfg.Workflow)
	if len(ors) == 0 {
		return "1 = 0", nil
	}
	return "t.state IN (" + strings.Join(all, ", ") + ") AND (" + strings.Join(ors, " OR ") + ")", append(allArgs, args...)
}

// newAssigned lists workspace ws's assigned tickets that need a record,
// each with its clock start (clockStart); cfg is the workspace's config. A
// quiet ticket needs none until its hours are over at now, and its clock
// starts there when it stays where it is. A project being built whose last
// claim's end is the newest needs none: whoever held it did pick it up, and
// its tickets are where the work is (BAT-283). An assignment, the approval
// that brought it there or a wait's close since still gets one.
func newAssigned(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, now int64) ([]candidate, error) {
	if guardAssignedOpens.Off() {
		return nil, nil
	}
	cond, args := holdableSQL(cfg)
	rows, err := q.QueryContext(ctx, assignedSQL(" AND t.workspace_id = ? AND "+cond), append([]any{ws}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []candidate
	var types []string
	for rows.Next() {
		var c candidate
		var typ, state string
		var held int
		if err := rows.Scan(&c.ws, &c.object, &typ, &state, &c.at, &c.agent, &held); err != nil {
			return nil, err
		}
		if held > 0 && beingBuilt != nil && beingBuilt(cfg, typ, state) && !guardPickupBuilt.Off() {
			continue
		}
		c.ticket = c.object
		_, c.review = holdable(cfg, typ, state)
		out = append(out, c)
		types = append(types, typ)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if quietEnds != nil && !guardQuietClock.Off() && len(out) > 0 {
		ids := make([]string, len(out))
		for i, c := range out {
			ids[i] = c.ticket
		}
		ends, err := quietEnds(ctx, q, ws, cfg, ids, now)
		if err != nil {
			return nil, err
		}
		kept, keptTypes := out[:0], types[:0]
		for i, c := range out {
			if ends[c.ticket] > now {
				continue
			}
			c.at = max(c.at, ends[c.ticket])
			kept, keptTypes = append(kept, c), append(keptTypes, types[i])
		}
		out, types = kept, keptTypes
	}
	if ownWork == nil || guardReviewOwnWork.Off() {
		return out, nil
	}
	// A review is not its writer's to give: the agent that held or wrote
	// the ticket since its work began and before its review began, still
	// its assignee after it released it in review, gets no record; a
	// reviewer that claimed it in review and released it does (R481), a
	// reject back to review included.
	kept := out[:0]
	for i, c := range out {
		if c.review {
			own, err := ownWork(ctx, q, ws, cfg, types[i], c.ticket)
			if err != nil {
				return nil, err
			}
			if own[c.agent] {
				continue
			}
		}
		kept = append(kept, c)
	}
	return kept, nil
}

// newDecisions lists the open decisions with no deadline (none, or one
// that keeps waiting) addressed to an agent, by handle, that the agent
// did not raise and that have no record for it. Its clock starts at the
// raise. It reads workspace ws's decisions, then their addressees in one
// read and their records in another.
func newDecisions(ctx context.Context, q store.Queryer, ws int64) ([]candidate, error) {
	rows, err := q.QueryContext(ctx, decisionsSQL(), ws)
	if err != nil {
		return nil, err
	}
	type row struct {
		c          candidate
		to, raiser string
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.c.ws, &r.c.object, &r.to, &r.c.at, &r.raiser); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	tos := make([][]string, len(list))
	var handles, objects []any
	var hMarks, oMarks []string
	for i, r := range list {
		if err := json.Unmarshal([]byte(r.to), &tos[i]); err != nil {
			return nil, fmt.Errorf("decision %s: addressees: %w", r.c.object, err)
		}
		for _, h := range tos[i] {
			handles = append(handles, h)
			hMarks = append(hMarks, "?")
		}
		objects = append(objects, r.c.object)
		oMarks = append(oMarks, "?")
	}
	if len(handles) == 0 {
		return nil, nil
	}
	// actor.handle is unique instance-wide (00001_instance.sql).
	agents := map[string]string{}
	if err := scanPairs(ctx, q, agents, `SELECT a.handle, a.id FROM actor a WHERE a.handle IN (`+strings.Join(hMarks, ", ")+`)`+agentOnly(), handles...); err != nil {
		return nil, err
	}
	recorded := map[string]string{}
	if err := scanPairs(ctx, q, recorded, `SELECT p.object_id || ' ' || p.agent_id, p.id FROM pickup p WHERE p.workspace_id = ? AND p.item_kind = 'decision'
		AND p.object_id IN (`+strings.Join(oMarks, ", ")+`)`, append([]any{ws}, objects...)...); err != nil {
		return nil, err
	}
	var out []candidate
	for i, r := range list {
		for _, h := range tos[i] {
			id, ok := agents[h]
			if !ok || id == r.raiser || recorded[r.c.object+" "+id] != "" {
				continue
			}
			c := r.c
			c.agent = id
			out = append(out, c)
		}
	}
	return out, nil
}

// decisionsSQL selects a workspace's open decisions with no deadline, or
// one that keeps waiting, raised since pick-up began there: workspace,
// id, addressees, raise time and raiser.
func decisionsSQL() string {
	return `SELECT d.workspace_id, d.id, d.addressees, d.created_at, d.raised_by FROM decision d
		WHERE d.workspace_id = ? AND d.state = 'open' AND (d.deadline IS NULL OR d.on_deadline = '` + api.OnDeadlineKeepWaiting + `')
		AND ` + since("d.created_at", "d.workspace_id")
}

// scanPairs reads query's rows of two text columns into m, the first
// the key.
func scanPairs(ctx context.Context, q store.Queryer, m map[string]string, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		m[k] = v
	}
	return rows.Err()
}

// agentOnly limits an addressee to agents.
func agentOnly() string {
	if guardNeverPeople.Off() {
		return ""
	}
	return " AND a.kind = 'agent'"
}

// closeAssigned brings each assigned record up to date: one whose agent
// claimed the ticket, or submitted a review on it since the record's
// clock start, is picked up and closed; one whose holder (the agent,
// or the person once it was passed) is no longer an assignee, whose ticket
// someone else claimed, that waits, or that left its ready, active and
// review states, is closed, as is one still waiting for, or taken by, an
// agent whose own work is in review (ownWork): a move straight into
// review, or a claim no sweep saw, leaves its earlier record open. Any
// other is marked looked at, so the unlocked read passes it over until
// the ticket changes again.
func closeAssigned(c *core.Cmd, cfg *workflow.Config) (int, error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.id, p.agent_id, p.state, t.id, t.type, t.state,
		CASE WHEN EXISTS (SELECT 1 FROM ticket_assignee ta WHERE ta.workspace_id = t.workspace_id AND ta.ticket_id = t.id
			AND ta.actor_id = CASE p.state WHEN 'passed' THEN p.person_id ELSE p.agent_id END) THEN 1 ELSE 0 END,
		COALESCE((SELECT l.actor_id FROM claim l WHERE l.workspace_id = t.workspace_id AND l.ticket_id = t.id AND l.state = 'active'), ''),
		CASE WHEN EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open') THEN 1 ELSE 0 END,
		CASE WHEN EXISTS (`+reviewedSQL+`) THEN 1 ELSE 0 END
		FROM pickup p JOIN ticket t ON t.workspace_id = p.workspace_id AND t.id = p.object_id
		WHERE p.workspace_id = ? AND p.item_kind = 'assigned' AND p.state <> 'closed'`, c.WS)
	if err != nil {
		return 0, err
	}
	type row struct {
		id, agent, record, ticket, typ, state, claimer string
		assigned, waits, reviewed                      int
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.agent, &r.record, &r.ticket, &r.typ, &r.state, &r.assigned, &r.claimer, &r.waits, &r.reviewed); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, r := range list {
		own := false
		if _, review := holdable(cfg, r.typ, r.state); review && (r.record == api.PickupWaiting || r.record == api.PickupTaken) &&
			ownWork != nil && !guardReviewOwnWork.Off() {
			who, err := ownWork(c.Ctx, c.Q, c.WS, cfg, r.typ, r.ticket)
			if err != nil {
				return 0, err
			}
			own = who[r.agent]
		}
		set := "updated_at = ?"
		args := []any{c.Now}
		switch {
		case r.claimer != "" && r.claimer == r.agent:
			set = "state = 'closed', picked_up_at = ?, picked_up_how = 'claim', version = version + 1, updated_at = ?, updated_by = ?"
			args = []any{c.Now, c.Now, c.Actor.ID}
		case r.reviewed > 0 && !guardReviewPicksUp.Off():
			set = "state = 'closed', picked_up_at = ?, picked_up_how = 'review', version = version + 1, updated_at = ?, updated_by = ?"
			args = []any{c.Now, c.Now, c.Actor.ID}
		case r.claimer != "" || r.assigned == 0 || r.waits > 0 || !held(cfg, r.typ, r.state) || own:
			set = "state = 'closed', version = version + 1, updated_at = ?, updated_by = ?"
			args = []any{c.Now, c.Actor.ID}
		}
		if _, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET `+set+` WHERE workspace_id = ? AND id = ?`, append(args, c.WS, r.id)...); err != nil {
			return 0, err
		}
		if set != "updated_at = ?" {
			n++
		}
	}
	return n, nil
}

// held reports whether a ticket is in a state its assignee holds it in.
func held(cfg *workflow.Config, typ, state string) bool {
	ok, _ := holdable(cfg, typ, state)
	return ok
}

// closeDecisions closes the decision records whose decision is no longer
// open: answered, withdrawn or otherwise settled.
func closeDecisions(c *core.Cmd) (int, error) {
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE pickup SET state = 'closed', version = version + 1, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND item_kind = 'decision' AND state <> 'closed'
		AND object_id IN (SELECT d.id FROM decision d WHERE d.workspace_id = ? AND d.state <> 'open')`, c.Now, c.Actor.ID, c.WS, c.WS)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// reviewedSQL selects, for an assigned record p on ticket t, a review the
// record's agent submitted on the ticket since the record's clock start:
// review.submit picks the item up, with or without a claim.
const reviewedSQL = `SELECT 1 FROM entry e WHERE e.workspace_id = t.workspace_id AND e.ticket_id = t.id AND e.type = 'review'
			AND e.author_id = p.agent_id AND e.created_at >= p.clock_from`

// otherWorkSQL selects the workspaces whose assigned or decision records
// need the sweep: a record whose ticket changed since the sweep last
// looked, was claimed or reviewed by its agent, waits or lost its holder,
// or whose decision closed.
const otherWorkSQL = `SELECT p.workspace_id FROM pickup p JOIN ticket t ON t.workspace_id = p.workspace_id AND t.id = p.object_id
		WHERE p.item_kind = 'assigned' AND p.state IN ('waiting', 'taken', 'passed', 'told') AND (t.updated_at > p.updated_at
			OR EXISTS (` + reviewedSQL + `)
			OR EXISTS (SELECT 1 FROM claim l WHERE l.workspace_id = t.workspace_id AND l.ticket_id = t.id AND l.state = 'active')
			OR EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open')
			OR NOT EXISTS (SELECT 1 FROM ticket_assignee ta WHERE ta.workspace_id = t.workspace_id AND ta.ticket_id = t.id
				AND ta.actor_id = CASE p.state WHEN 'passed' THEN p.person_id ELSE p.agent_id END))
	UNION SELECT p.workspace_id FROM pickup p JOIN decision d ON d.id = p.object_id
		WHERE p.item_kind = 'decision' AND p.state IN ('waiting', 'taken', 'passed', 'told') AND d.state <> 'open'`
