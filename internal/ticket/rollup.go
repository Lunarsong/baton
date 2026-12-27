package ticket

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The rollup's limits (CMA-G2): blocked children listed, then counted;
// owed_by's characters; the quiet time; and its budget in bytes.
const (
	RollupBlocked  = 5
	RollupOwedBy   = 40
	RollupQuietMs  = 24 * 60 * 60 * 1000
	RollupMaxBytes = 800
)

var guardChildBeforePlan = guard.Declare("child_before_plan",
	"an arc's rollup flags no child made before its plan's first approval, nor any added after it")

var guardApprovalOnPerson = guard.Declare("arc_approval_on_person",
	"an arc's child awaiting approval waits on no person, so the arc's hill reads downhill though a person may approve it")

var guardRollupUrgent = guard.Declare("rollup_urgent_decision",
	"an arc's blocked child names the oldest decision it waits on, though a newer one is overdue or more urgent")

var guardRollupReader = guard.Declare("rollup_reader_decision",
	"an arc's blocked child names the most urgent decision it waits on, though that one asks someone else and another waits on the reader")

var guardRollupPlanAsker = guard.Declare("rollup_plan_asker",
	"an arc's rollup names the arcs approvers on an effort whose plan waits on the one who asked for it, so its page says nobody in particular is waited on")

var guardRollupOwed = guard.Declare("rollup_reader_waits",
	"an arc's rollup lists a question or an approval the reader owes after every decision, so other people's low ones push it off the list and its ticket names their decision instead")

var guardRollupByName = guard.Declare("rollup_by_name",
	"an arc's rollup orders what any person may do among what asks the reader by name or role, so an urgent decision for anybody hides one only the reader is asked")

var guardRollupTickets = guard.Declare("rollup_urgent_tickets",
	"an arc's rollup lists its first five blocked children by number, so an urgent decision on the sixth, the reader's own included, is never named")

// rollupChild is one direct child of an arc as the rollup reads it.
type rollupChild struct {
	arc            string // the arc's id
	id, typ, state string
	number         int64
	step           string // its fields.from_item, "" for none
	createdSeq     int64
	open           bool
	withheld       bool // an open wait or an active claim keeps it from agents' offers
}

// rollupWait is one open wait of a blocked child: on a decision, by its
// number, on a ticket, by its number, or on whoever owes it.
type rollupWait struct {
	child              *rollupChild
	id, stored         string // the wait's id and the owed_by its row stores
	kind, target, owed string
	decision, onTicket int64
	owing              Owing // how the wait is the reader's
	late, urgency      int   // the decision's place among others, least first
	seq                int64 // when it was opened
}

// rank is the wait's place among an arc's by whose it is, least first: a
// decision the reader is asked to answer by name or role, another wait they
// owe that names them or their role, a decision they may answer as anyone's,
// a wait any person may end, a decision that waits on someone else, then the
// rest.
func (w rollupWait) rank() int {
	anyones := w.decision == 0 && w.owed == core.AudienceAnyHuman && !guardRollupByName.Off()
	switch {
	case w.owing == OwesByName:
		return 0
	case w.owing == OwesWait && !anyones:
		return 1
	case w.owing == OwesAsAnyone:
		return 2
	case w.owing == OwesWait:
		return 3
	case w.decision > 0:
		return 4
	}
	return 5
}

// compare orders the waits of a blocked child, and the blocked children by
// the wait each shows: by rank, then the waits the reader owes by age, and
// decisions by overdue, then urgency, with one answered that waits to be
// ratified last. At a tie they keep their order: a child's by age, the
// children by number.
func (w rollupWait) compare(o rollupWait) int {
	if c := cmp.Compare(w.rank(), o.rank()); c != 0 {
		return c
	}
	if w.owing == OwesWait {
		return cmp.Compare(w.seq, o.seq)
	}
	return cmp.Or(cmp.Compare(w.late, o.late), cmp.Compare(w.urgency, o.urgency))
}

// arcRollup is an arc's children in brief (arcs plan, section 2;
// CMA-G2) as a reads it, or nil when r is no arc. Its children are its direct ones, as
// Checking's open children are (openChildren): counted by state
// category in each child's own workflow; the blocked, those with an open
// wait, by key with the decision it waits on, or who owes the oldest, or
// the ticket it waits on (rollupWaits); those made before the plan's
// first approval, and those added after it from none of its items
// (R238); with a child open, uphill while an open child waits on a
// person, an open decision or a question to a person, or a child has an
// open question or a
// decision pending about it,
// downhill once only building is left;
// quiet when no event on the arc or a child is newer than 24 hours
// (R239); and the newest such event's time, last_at (R410).
func arcRollup(ctx context.Context, q store.Queryer, ws, now int64, a *core.Actor, sp *space, r *row) (*api.ArcRollup, error) {
	out, err := arcRollups(ctx, q, ws, now, a, sp, []*row{r})
	return out[r.ID], err
}

// arcRollups is arcRollup for each arc of list, by its id. Each part is one
// statement for all of them, so a page of projects takes as many as one
// project does (BAT-293).
func arcRollups(ctx context.Context, q store.Queryer, ws, now int64, a *core.Actor, sp *space, list []*row) (map[string]*api.ArcRollup, error) {
	arcType := sp.forType("").ArcType()
	out := map[string]*api.ArcRollup{}
	var arcs []string
	for _, r := range list {
		if r.Type == arcType && out[r.ID] == nil {
			out[r.ID] = &api.ArcRollup{States: map[string]int{}}
			arcs = append(arcs, r.ID)
		}
	}
	if len(arcs) == 0 {
		return nil, nil
	}
	kids, err := rollupKids(ctx, q, ws, arcs)
	if err != nil {
		return nil, err
	}
	byID, open := map[string]*rollupChild{}, map[string]bool{}
	for _, k := range kids {
		o := out[k.arc]
		byID[k.id] = k
		s, ok := sp.forType(k.typ).StateByName(k.state)
		cat := s.Category
		if !ok {
			cat = "unknown"
		}
		o.States[cat]++
		// Offered as the focus's claim check reads ready work (readyArcs):
		// a ready or active child of no arc type that no open wait or
		// active claim withholds.
		if ok && (cat == workflow.CategoryReady || cat == workflow.CategoryActive) && k.typ != arcType && !k.withheld {
			o.Offered++
		}
		k.open = ok && cat != workflow.CategoryDone && cat != workflow.CategoryClosed
		open[k.arc] = open[k.arc] || k.open
	}
	if !guardChildBeforePlan.Off() {
		approved, err := planApprovals(ctx, q, ws, sp.forType(arcType), arcs)
		if err != nil {
			return nil, err
		}
		for _, k := range kids {
			switch at := approved[k.arc]; {
			case at == 0 || k.createdSeq < at:
				out[k.arc].MadeBeforeApproval++
			case k.step == "":
				out[k.arc].AddedAfterPlan++
			}
		}
	}
	// A child made from a step the plan has since dropped counts apart,
	// as the arc page lists it, whenever it was made (R405).
	if err := rollupDropped(ctx, q, ws, arcs, kids, out); err != nil {
		return nil, err
	}
	uphill, err := rollupWaits(ctx, q, ws, now, a, sp, arcs, byID, out)
	if err != nil {
		return nil, err
	}
	var quietly []string // with a child open and none that waits on a person
	for _, arc := range arcs {
		if open[arc] && !uphill[arc] {
			quietly = append(quietly, arc)
		}
	}
	asks, err := rollupAsks(ctx, q, ws, quietly)
	if err != nil {
		return nil, err
	}
	last, err := lastEventsAt(ctx, q, ws, arcs)
	if err != nil {
		return nil, err
	}
	for _, arc := range arcs {
		o := out[arc]
		switch {
		case !open[arc]:
		case uphill[arc] || asks[arc]:
			o.Hill = "uphill"
		default:
			o.Hill = "downhill"
		}
		at, any := last[arc]
		o.Quiet = any && now-at >= RollupQuietMs
		o.LastAt = at
	}
	return out, nil
}

// fromArcs begins the reads made for a set of arcs at the arcs, each by its
// id, as p, and the CROSS JOIN after it keeps SQLite there: with the ids in
// an IN list on the table read, SQLite, which has no statistics, walks the
// workspace's every event to have them in order, or its every wait of a
// kind. The + keeps PostgreSQL from carrying the workspace over to the rows
// joined, and reading all of the workspace's to merge them with the arcs.
// Its arguments are arcArgs'.
func fromArcs(arcs []string) string {
	return " FROM (SELECT p.id, p.workspace_id, p.number, p.updated_seq FROM ticket p WHERE +p.workspace_id = ? AND p.id IN (" + placeholders(len(arcs)) + ")) p "
}

// arcArgs is fromArcs' arguments, after those given.
func arcArgs(ws int64, arcs []string, before ...any) []any {
	args := append(before, ws)
	for _, id := range arcs {
		args = append(args, id)
	}
	return args
}

// rollupKids reads the direct children of the arcs, by number: + keeps SQLite
// from walking the workspace's every ticket to have one arc's in that order.
func rollupKids(ctx context.Context, q store.Queryer, ws int64, arcs []string) ([]*rollupChild, error) {
	rows, err := q.QueryContext(ctx, `SELECT p.id, t.id, t.number, t.type, t.state, t.fields,
		(SELECT MIN(e.seq) FROM event e WHERE e.workspace_id = t.workspace_id AND e.object_id = t.id AND e.type || '' = ?),
		EXISTS (SELECT 1 FROM wait w WHERE w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = 'open')
			OR EXISTS (SELECT 1 FROM claim c WHERE c.workspace_id = t.workspace_id AND c.ticket_id = t.id AND c.state = 'active')`+
		fromArcs(arcs)+`CROSS JOIN ticket t WHERE t.workspace_id = p.workspace_id AND t.parent_id = p.id ORDER BY +t.number`,
		arcArgs(ws, arcs, EventCreated)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var kids []*rollupChild
	for rows.Next() {
		k := &rollupChild{}
		var fields string
		var created sql.NullInt64
		if err := rows.Scan(&k.arc, &k.id, &k.number, &k.typ, &k.state, &fields, &created, &k.withheld); err != nil {
			return nil, err
		}
		if strings.Contains(fields, FieldFromItem) {
			var f map[string]any
			_ = json.Unmarshal([]byte(fields), &f)
			k.step, _ = f[FieldFromItem].(string)
		}
		k.createdSeq = created.Int64
		kids = append(kids, k)
	}
	return kids, rows.Err()
}

// lastEventsAt is, by arc, when the latest event naming it or one of its
// direct children was recorded (R239); an arc whose events are all gone has
// none. A ticket's updated_seq is the latest event naming it, its entries'
// and waits' included, apart from a claim's events and ticket.unblocked
// (check's lastNaming), so those two are read beside it: a claim's through
// its rows, the unblocking as an event on the ticket itself. Each is read
// ticket by ticket, by seq or by what the event names, never from the
// workspace's events: CROSS JOIN keeps SQLite's order, and a subquery of one
// ticket's keeps PostgreSQL's.
func lastEventsAt(ctx context.Context, q store.Queryer, ws int64, arcs []string) (map[string]int64, error) {
	ids := arcArgs(ws, arcs)
	rows, err := q.QueryContext(ctx, `SELECT x.arc,
		(SELECT e.at FROM event e WHERE e.workspace_id = x.workspace_id AND e.seq = x.updated_seq),
		(SELECT MAX(e.at) FROM claim c CROSS JOIN event e WHERE c.workspace_id = x.workspace_id AND c.ticket_id = x.id
			AND e.workspace_id = c.workspace_id AND e.object_id = c.id),
		(SELECT MAX(e.at) FROM event e WHERE e.workspace_id = x.workspace_id AND e.object_id = x.id AND e.type || '' = 'ticket.unblocked')`+
		fromArcsAndKids(arcs), append(ids, ids...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	last := map[string]int64{}
	for rows.Next() {
		var arc string
		var at [3]sql.NullInt64
		if err := rows.Scan(&arc, &at[0], &at[1], &at[2]); err != nil {
			return nil, err
		}
		for _, t := range at {
			if t.Valid {
				last[arc] = max(last[arc], t.Int64)
			}
		}
	}
	return last, rows.Err()
}

// fromArcsAndKids reads, as x, each arc of a set and each direct child of
// one, with the arc's id: an arc under another of the set is there twice,
// once as itself. Its arguments are arcArgs' twice.
func fromArcsAndKids(arcs []string) string {
	return " FROM (SELECT p.id AS arc, p.workspace_id, p.id, p.number, p.updated_seq" + fromArcs(arcs) +
		"UNION ALL SELECT p.id, t.workspace_id, t.id, t.number, t.updated_seq" + fromArcs(arcs) +
		"CROSS JOIN ticket t WHERE t.workspace_id = p.workspace_id AND t.parent_id = p.id) x "
}

// planApprovals is, by arc, the seq of its plan's first approval: its first
// move out of a state the arcs approvers approve, along an edge that is
// no send back (one asking a reason); 0 when there is none yet.
func planApprovals(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, arcs []string) (map[string]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT p.id, e.seq, e.payload"+fromArcs(arcs)+
		"CROSS JOIN event e WHERE e.workspace_id = p.workspace_id AND e.object_id = p.id AND e.type || '' = ? ORDER BY e.seq",
		append(arcArgs(ws, arcs), EventTransitioned)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	approved := map[string]int64{}
	for rows.Next() {
		var arc, raw string
		var seq int64
		if err := rows.Scan(&arc, &seq, &raw); err != nil {
			return nil, err
		}
		var pl struct{ From, To string }
		if approved[arc] > 0 || json.Unmarshal([]byte(raw), &pl) != nil {
			continue
		}
		if from, ok := cfg.StateByName(pl.From); !ok || from.Approvers != workflow.ApproversArcs {
			continue
		}
		for _, e := range cfg.Workflow.Transitions {
			if e.To == pl.To && contains(e.From, pl.From) && !e.Guards.RequiresReason {
				approved[arc] = seq
				break
			}
		}
	}
	return approved, rows.Err()
}

// rollupDropped counts each arc's children whose fields.from_item names a
// step of that arc that is dropped, under OnDroppedStep (R405).
func rollupDropped(ctx context.Context, q store.Queryer, ws int64, arcs []string, kids []*rollupChild, out map[string]*api.ArcRollup) error {
	if !slices.ContainsFunc(kids, func(k *rollupChild) bool { return k.step != "" }) {
		return nil
	}
	rows, err := q.QueryContext(ctx, "SELECT p.id, i.id"+fromArcs(arcs)+
		"CROSS JOIN item i WHERE i.workspace_id = p.workspace_id AND i.ticket_id = p.id AND i.state = 'dropped'", arcArgs(ws, arcs)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	dropped := map[[2]string]bool{} // an arc and its step
	for rows.Next() {
		var of [2]string
		if err := rows.Scan(&of[0], &of[1]); err != nil {
			return err
		}
		dropped[of] = true
	}
	for _, k := range kids {
		if dropped[[2]string{k.arc, k.step}] {
			out[k.arc].OnDroppedStep++
		}
	}
	return rows.Err()
}

// rollupWaits lists each arc's blocked children, those with an open wait,
// RollupBlocked of them and then a count. Each shows one wait, reader a's
// before anyone else's (rollupOwing, BAT-259): a decision that asks them by
// name or role; then the oldest other wait they owe that does; then what any
// person may do, a decision first; then the open decision it waits on. A decision shows by key
// (B2-G22), of several an overdue one first, then the most urgent, then
// the oldest wait's, as the project page's call orders them (R469,
// BAT-212), and one answered that waits to be ratified last. With neither,
// it shows its oldest open wait. A wait on no decision shows by who owes
// it cut to RollupOwedBy characters, or by the ticket's key when it waits
// on a ticket; one or the other keeps the rollup within RollupMaxBytes.
// The children come in the order of what they show (rollupWait.compare),
// then by number, so those counted are never the reader's while one listed
// is not. It reports the arcs with an open child that waits on
// a person: on an open decision, a wait owed by a person, a question to a
// person (a human's handle, any_human, or a role a person holds), or an
// approval a person may give (any_human, or a role a person holds); a wait
// on a ticket holds no person.
func rollupWaits(ctx context.Context, q store.Queryer, ws, now int64, a *core.Actor, sp *space, arcs []string, kids map[string]*rollupChild, out map[string]*api.ArcRollup) (map[string]bool, error) {
	// A wait owed by an actor names it "actor:<id>"; the rollup shows its
	// handle, and a role or another party as stored. A decision wait's
	// target is its decision's id, read for the decision's number; a
	// ticket wait's is the ticket's id, read for its number, since its
	// owed_by is the one who asked. A question wait stores no party: its
	// target is the question's entry id, read for whom the question asks
	// and, for a handle, that actor's kind. An approval wait that stores no
	// party reads who sent its ticket for approval from the event that
	// moved it in (R406): that person, or the responsible person of the
	// connection an agent moved it through.
	//
	// A decision answered whose pending ratification blocks keeps its waits
	// open: no longer overdue, whatever its deadline, it comes after those
	// that wait on an answer, which the page's call may name.
	late, args := "0 AS late, 0 AS urgency_rank", []any{}
	if !guardRollupUrgent.Off() {
		late = `CASE WHEN d.state NOT IN (?, ?) THEN 2 WHEN d.deadline > 0 AND d.deadline <= ? THEN 0 ELSE 1 END AS late,
			CASE d.urgency WHEN ? THEN 0 WHEN ? THEN 1 WHEN ? THEN 3 ELSE 2 END AS urgency_rank`
		args = append(args, api.DecisionOpen, api.DecisionDelegated, now, api.UrgencyUrgent, api.UrgencyHigh, api.UrgencyLow)
	}
	args = append(arcArgs(ws, arcs, args...), api.WaitKindDecision, api.WaitKindTicket, api.WaitKindQuestion, api.WaitKindApproval,
		core.KindHuman, core.KindHuman, core.KindHuman, api.WaitOpen)
	rows, err := q.QueryContext(ctx, `SELECT w.ticket_id, w.kind, w.target, COALESCE(a.handle, w.owed_by, e.addressee, ''),
			COALESCE(a.kind, qa.kind, ''), COALESCE(d.number, 0), COALESCE(o.number, 0), COALESCE(ea.handle, ''),
			w.id, COALESCE(w.owed_by, ''), w.created_seq, `+late+
		fromArcs(arcs)+`CROSS JOIN ticket t CROSS JOIN wait w
		LEFT JOIN actor a ON w.owed_by LIKE 'actor:%' AND a.id = substr(w.owed_by, 7)
		LEFT JOIN decision d ON w.kind = ? AND d.workspace_id = w.workspace_id AND d.id = w.target
		LEFT JOIN ticket o ON w.kind = ? AND o.workspace_id = w.workspace_id AND o.id = w.target
		LEFT JOIN entry e ON w.kind = ? AND e.workspace_id = w.workspace_id AND e.id = w.target
		LEFT JOIN actor qa ON qa.handle = e.addressee
		LEFT JOIN event ev ON w.kind = ? AND COALESCE(w.owed_by, '') = '' AND ev.workspace_id = t.workspace_id AND ev.seq = t.state_entered_seq
		LEFT JOIN connection ec ON ev.actor_kind <> ? AND ec.id = ev.actor_connection_id
		LEFT JOIN actor ea ON ea.kind = ? AND ea.id = CASE WHEN ev.actor_kind = ? THEN ev.actor_id ELSE ec.responsible_human END
		WHERE t.workspace_id = p.workspace_id AND t.parent_id = p.id AND w.workspace_id = t.workspace_id AND w.ticket_id = t.id AND w.state = ?
		ORDER BY +t.number, CASE WHEN d.number IS NULL THEN 1 ELSE 0 END, late, urgency_rank, w.created_seq`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var waits []rollupWait // the children by number, each child's in its order
	person := map[string]bool{}
	// The roles each arc's open children's questions ask, read after the
	// rows for whether a person holds one.
	asked := map[string][]string{}
	for rows.Next() {
		var id, waitKind, target, owed, kind, entered, waitID, stored string
		var decision, onTicket, seq int64
		var late, urgency int
		if err := rows.Scan(&id, &waitKind, &target, &owed, &kind, &decision, &onTicket, &entered, &waitID, &stored, &seq, &late, &urgency); err != nil {
			return nil, err
		}
		k := kids[id]
		if k == nil {
			continue
		}
		// An approval that stores no party waits on whoever may approve it:
		// each role its approving edges name (BAT-158), else who sent it for
		// approval, read from the event that moved it in (R406), else any
		// human.
		if waitKind == api.WaitKindApproval && owed == "" && !guardApprovalOnPerson.Off() {
			cfg := sp.forType(k.typ)
			all, roles := cfg.ApprovalOwedBy(target)
			owed = approvers(cfg, target)
			if (all || len(roles) == 0) && entered != "" {
				owed, kind = entered, core.KindHuman
			}
			if k.open && !all {
				asked[k.arc] = append(asked[k.arc], roles...)
			}
		}
		// An open decision waits on its addressee, a person: a handle, a
		// role or any human. A question waits on a person when it asks a
		// human's handle (its kind), any human, or a role a person holds
		// (read after the rows; the hill counts it though an agent may
		// hold it too, where blocked_on=human counts no question to a
		// role); an approval, when any human may give it or a role a
		// person holds.
		person[k.arc] = person[k.arc] || k.open && (waitKind == api.WaitKindDecision || waitKind != api.WaitKindTicket && kind == core.KindHuman ||
			(waitKind == api.WaitKindQuestion || waitKind == api.WaitKindApproval) && owed == core.AudienceAnyHuman)
		if k.open && waitKind == api.WaitKindQuestion && strings.HasPrefix(owed, core.AudienceRole) {
			asked[k.arc] = append(asked[k.arc], strings.TrimPrefix(owed, core.AudienceRole))
		}
		waits = append(waits, rollupWait{child: k, id: waitID, stored: stored, kind: waitKind, target: target, owed: owed, decision: decision,
			onTicket: onTicket, late: late, urgency: urgency, seq: seq})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := rollupOwing(ctx, q, ws, a, sp, waits); err != nil {
		return nil, err
	}
	of := map[string][]rollupWait{} // an arc's, one a child: the first by compare
	for _, w := range waits {
		arc := of[w.child.arc]
		switch n := len(arc) - 1; {
		case n < 0 || arc[n].child != w.child:
			of[w.child.arc] = append(arc, w)
		case w.compare(arc[n]) < 0:
			arc[n] = w
		}
	}
	var shown []rollupWait // each arc's first RollupBlocked, one arc after another
	for _, id := range arcs {
		arc := of[id]
		if !guardRollupTickets.Off() {
			slices.SortStableFunc(arc, rollupWait.compare)
		}
		if len(arc) > RollupBlocked {
			out[id].BlockedCount = len(arc) - RollupBlocked
			arc = arc[:RollupBlocked]
		}
		shown = append(shown, arc...)
	}
	plans, err := rollupPlans(ctx, q, ws, shown)
	if err != nil {
		return nil, err
	}
	for _, w := range shown {
		owed := w.owed
		if p := plans[w.id]; p != "" {
			owed = p
		}
		switch {
		case w.kind == api.WaitKindTicket:
			owed = ""
			if w.onTicket > 0 {
				owed = sp.Key + "-" + strconv.FormatInt(w.onTicket, 10)
			}
		case owed == "" && w.kind == api.WaitKindApproval:
			owed = approvers(sp.forType(w.child.typ), w.target)
		case owed == "":
			owed = w.target
		}
		b := api.ArcBlockedChild{Key: sp.Key + "-" + strconv.FormatInt(w.child.number, 10)}
		switch {
		case w.decision > 0:
			b.Decision = sp.Key + "-D" + strconv.FormatInt(w.decision, 10)
		case utf8.RuneCountInString(owed) > RollupOwedBy:
			b.OwedBy, _ = cutRunes(owed, RollupOwedBy)
		default:
			b.OwedBy = owed
		}
		o := out[w.child.arc]
		o.Blocked = append(o.Blocked, b)
	}
	var held map[string]bool // read once, for the first arc that asks a role alone
	for _, id := range arcs {
		if person[id] || len(asked[id]) == 0 {
			continue
		}
		if held == nil {
			if held, err = peoplesRoles(ctx, q, ws); err != nil {
				return nil, err
			}
		}
		person[id] = slices.ContainsFunc(asked[id], func(r string) bool { return held[r] })
	}
	return person, nil
}

// rollupPlans gives, by wait id, who an effort's plan or outcome shown in
// the rollup waits on: the person who asked for the plan (BAT-245), else
// the arcs approvers, as its row stores. It reads nothing when no approval
// shown is an effort's.
func rollupPlans(ctx context.Context, q store.Queryer, ws int64, shown []rollupWait) (map[string]string, error) {
	var plans []OpenWait
	for _, w := range shown {
		if w.kind == api.WaitKindApproval && w.stored == core.AudienceArcsApprovers {
			plans = append(plans, OpenWait{ID: w.id, Kind: w.kind, Target: w.target, OwedBy: w.stored})
		}
	}
	if len(plans) == 0 || guardRollupPlanAsker.Off() {
		return nil, nil
	}
	src := Owed()
	if src == nil {
		return nil, errNoOwedSource
	}
	return src.Parties(ctx, q, ws, plans)
}

// rollupOwing marks how each wait is reader a's, a person's or an agent's,
// as needs.get's sections list it (OwedSource.Owes). It reads nothing for
// no reader, nor for an arc's single wait, where there is none to choose
// between.
func rollupOwing(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, sp *space, waits []rollupWait) error {
	if a == nil || len(waits) < 2 || guardRollupReader.Off() {
		return nil
	}
	src := Owed()
	if src == nil {
		return errNoOwedSource
	}
	n := map[string]int{} // each arc's waits
	for _, w := range waits {
		n[w.child.arc]++
	}
	var open []OpenWait
	for _, w := range waits {
		if n[w.child.arc] > 1 {
			open = append(open, OpenWait{ID: w.id, Kind: w.kind, Target: w.target, OwedBy: w.stored})
		}
	}
	if len(open) == 0 {
		return nil
	}
	owed, err := src.Owes(ctx, q, ws, &sp.Config, a, open)
	if err != nil {
		return err
	}
	for i := range waits {
		o := owed[waits[i].id]
		if o == OwesWait && guardRollupOwed.Off() {
			o = OwesNothing
		}
		if o == OwesAsAnyone && guardRollupByName.Off() {
			o = OwesByName
		}
		waits[i].owing = o
	}
	return nil
}

// errNoOwedSource answers a rollup read when nothing says what its reader
// owes: internal/app refuses to start without the source.
var errNoOwedSource = errors.New("ticket: no owed source is registered, so an arc's rollup cannot tell which waits are its reader's")

// peoplesRoles is the roles held by the people who can answer, the human
// members neither disabled nor viewers.
func peoplesRoles(ctx context.Context, q store.Queryer, ws int64) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT m.role_labels FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.kind = ? AND p.disabled_at IS NULL AND m.access <> 'viewer'`, ws, core.KindHuman)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := map[string]bool{}
	for rows.Next() {
		var labels string
		if err := rows.Scan(&labels); err != nil {
			return nil, err
		}
		var held []string
		_ = json.Unmarshal([]byte(labels), &held)
		for _, r := range held {
			roles[r] = true
		}
	}
	return roles, rows.Err()
}

// approvers is who approves a ticket in state of cfg, as an approval wait
// with no party stored is owed: any human, or the first role its
// approving edges allow (the wait package's approvalParty).
func approvers(cfg *workflow.Config, state string) string {
	all, roles := cfg.ApprovalOwedBy(state)
	if all || len(roles) == 0 {
		return core.AudienceAnyHuman
	}
	return core.AudienceRole + roles[0]
}

// rollupAsks reports the arcs with a child that has an open question or a
// decision pending about it. The questions are found child by child, and the
// decisions first, by their state: those of a workspace that wait are few,
// where its decisions of every state are not.
func rollupAsks(ctx context.Context, q store.Queryer, ws int64, arcs []string) (map[string]bool, error) {
	if len(arcs) == 0 {
		return nil, nil
	}
	args := append(arcArgs(ws, arcs), api.EntryQuestion, api.EntryOpen, ws)
	for _, id := range arcs {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, "SELECT p.id"+fromArcs(arcs)+`CROSS JOIN ticket t CROSS JOIN entry e
			WHERE t.workspace_id = p.workspace_id AND t.parent_id = p.id AND e.workspace_id = t.workspace_id AND e.ticket_id = t.id AND e.type = ? AND e.state = ?
		UNION SELECT t.parent_id FROM decision d CROSS JOIN decision_about da CROSS JOIN ticket t
			WHERE d.workspace_id = ? AND d.state IN ('open', 'delegated') AND da.workspace_id = d.workspace_id AND da.decision_id = d.id
				AND t.workspace_id = da.workspace_id AND t.id = da.ticket_id AND t.parent_id IN (`+placeholders(len(arcs))+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	asks := map[string]bool{}
	for rows.Next() {
		var arc string
		if err := rows.Scan(&arc); err != nil {
			return nil, err
		}
		asks[arc] = true
	}
	return asks, rows.Err()
}
