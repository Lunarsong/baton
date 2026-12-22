package wait

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// CheckGroup is the group of the wait rows-against-events checks.
const CheckGroup = "wait"

// Checks returns the wait checks (slice 2b plan, section 3; slice 2c plan,
// section 3): every wait event names a wait of its workspace; every wait
// has exactly one wait.added, but the approval waits migration 08006 made,
// which have none, created_seq 0 and the system as their adder; no done or
// closed ticket has an open wait (I17); replaying each workspace's wait
// events, from those rows as a baseline open at version 1 (P-05), rebuilds
// every wait row; every ticket in a state that awaits a human has exactly
// one open approval wait, for that state, and no other ticket has one;
// every approval wait.added sits in a command that moved or created its
// ticket into its state, or turned its state's awaits_human on (P-02,
// R83a; ruling 28); the approval.shared and approval.leaned events rebuild
// every approval's shares and leanings (R406 part 4); and the open ticket
// waits hold no cycle (I21).
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("a wait event naming no wait of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'wait' AND NOT EXISTS (SELECT 1 FROM wait w
			 WHERE w.workspace_id = e.workspace_id AND w.id = e.object_id)`),
		check.CountZero("a wait without exactly one wait.added", CheckGroup,
			`SELECT COUNT(*) FROM wait w WHERE NOT (w.created_seq = 0 AND w.created_by = 'system') AND (SELECT COUNT(*) FROM event e
			 WHERE e.workspace_id = w.workspace_id AND e.object_id = w.id AND e.type || '' = 'wait.added') <> 1`),
		check.CountZero("a wait with no wait.added that is not an approval wait by the system (08006)", CheckGroup,
			`SELECT COUNT(*) FROM wait WHERE created_seq = 0 AND (kind <> 'approval' OR created_by <> 'system')`),
		{Name: "an open wait on a done or closed ticket (I17)", Group: CheckGroup, Run: openOnClosed},
		{Name: "a wait row that its events do not rebuild", Group: CheckGroup, Run: Replay},
		{Name: "an approval's shares or leanings that their events do not rebuild", Group: CheckGroup, Run: ReplayApprovalShares},
		{Name: "a ticket in a state that awaits a human without exactly one open approval wait for it, or an open approval wait elsewhere",
			Group: CheckGroup, Run: approvalsMatchStates},
		{Name: "an approval wait.added outside a move, create or config change that put its ticket in a state that awaits a human",
			Group: CheckGroup, Run: approvalsAddedByMoves},
		{Name: "a cycle of open ticket waits (I21)", Group: CheckGroup, Run: noWaitCycle},
	}
}

// configs reads every workspace's config, by id.
func configs(ctx context.Context, q store.Queryer) (map[int64]*workflow.Config, error) {
	cfgs := map[int64]*workflow.Config{}
	rows, err := q.QueryContext(ctx, "SELECT id, config FROM workspace")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var c workflow.Config
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, fmt.Errorf("workspace %d: config: %w", id, err)
		}
		cfgs[id] = &c
	}
	return cfgs, rows.Err()
}

// approvalsMatchStates checks that every ticket in a state that opens an
// approval wait, by its own workflow (an arc's is the arc workflow), has
// exactly one open approval wait, whose target is its state, and that no
// open approval wait sits on a ticket in another state.
func approvalsMatchStates(ctx context.Context, q store.Queryer) error {
	cfgs, err := configs(ctx, q)
	if err != nil {
		return err
	}
	rows, err := q.QueryContext(ctx, `SELECT t.id, t.workspace_id, t.type, t.state, (SELECT COUNT(*) FROM wait w WHERE w.workspace_id = t.workspace_id
		AND w.ticket_id = t.id AND w.kind = 'approval' AND w.state = 'open'), (SELECT COUNT(*) FROM wait w WHERE w.workspace_id = t.workspace_id
		AND w.ticket_id = t.id AND w.kind = 'approval' AND w.state = 'open' AND w.target = t.state) FROM ticket t`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var bad []string
	for rows.Next() {
		var id, typ, state string
		var ws int64
		var open, own int
		if err := rows.Scan(&id, &ws, &typ, &state, &open, &own); err != nil {
			return err
		}
		if cfgs[ws] == nil {
			continue
		}
		s, _ := cfgs[ws].ForType(typ).StateByName(state)
		if s.OpensApproval() && (open != 1 || own != 1) || !s.OpensApproval() && open != 0 {
			bad = append(bad, fmt.Sprintf("%s (in %s: %d open, %d for its state)", id, state, open, own))
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("%d found, such as %s", len(bad), bad[0])
	}
	return nil
}

// approvalsAddedByMoves checks that each approval wait.added sits in a
// command that put its ticket into the state it names: a ticket.transitioned
// to it or a ticket.created in it, or a config.changed, earlier in the same
// command (the events before it at the same time, by the same actor).
// 08006's waits have no wait.added.
func approvalsAddedByMoves(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, `SELECT e.workspace_id, e.seq, e.at, e.actor_id, w.ticket_id, w.target FROM event e
		JOIN wait w ON w.workspace_id = e.workspace_id AND w.id = e.object_id
		WHERE e.type = 'wait.added' AND w.kind = 'approval' ORDER BY e.workspace_id, e.seq`)
	if err != nil {
		return err
	}
	type added struct {
		ws, seq, at      int64
		actor, ticket, s string
	}
	var all []added
	for rows.Next() {
		var a added
		if err := rows.Scan(&a.ws, &a.seq, &a.at, &a.actor, &a.ticket, &a.s); err != nil {
			rows.Close()
			return err
		}
		all = append(all, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(all) == 0 {
		return nil
	}
	// One pass over every stream, in order, holds the moves of the command
	// it is in: the run of events next to each other of one stream, time
	// and actor. An added wait looks at its run's last 1000 events before
	// it.
	events, err := q.QueryContext(ctx, `SELECT workspace_id, seq, at, actor_id, type, object_id,
		CASE WHEN type IN ('ticket.transitioned', 'ticket.created') THEN payload ELSE '' END FROM event ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	defer events.Close()
	type move struct {
		n               int // the event's place among all the events read
		typ, ticket, to string
	}
	var run []move
	var ws, at int64
	var actor string
	var bad []string
	next := 0 // the first of all not reached
	for n := 0; next < len(all) && events.Next(); n++ {
		var e struct {
			ws, seq, at                 int64
			actor, typ, object, payload string
		}
		if err := events.Scan(&e.ws, &e.seq, &e.at, &e.actor, &e.typ, &e.object, &e.payload); err != nil {
			return err
		}
		if n == 0 || e.ws != ws || e.at != at || e.actor != actor {
			ws, at, actor, run = e.ws, e.at, e.actor, run[:0]
		}
		for ; next < len(all) && all[next].ws == e.ws && all[next].seq == e.seq; next++ {
			a := all[next]
			found := false
			for _, m := range run {
				found = found || n-m.n <= 1000 && (m.typ == "config.changed" || m.ticket == a.ticket && m.to == a.s)
			}
			if !found {
				bad = append(bad, fmt.Sprintf("seq %d in workspace %d", a.seq, a.ws))
			}
		}
		var p struct {
			To    string `json:"to"`
			State string `json:"state"`
		}
		switch e.typ {
		case "config.changed":
			run = append(run, move{n: n, typ: e.typ})
		case "ticket.transitioned":
			_ = json.Unmarshal([]byte(e.payload), &p)
			run = append(run, move{n: n, typ: e.typ, ticket: e.object, to: p.To})
		case "ticket.created":
			_ = json.Unmarshal([]byte(e.payload), &p)
			run = append(run, move{n: n, typ: e.typ, ticket: e.object, to: p.State})
		}
	}
	if err := events.Err(); err != nil {
		return err
	}
	for _, a := range all[next:] {
		bad = append(bad, fmt.Sprintf("seq %d in workspace %d", a.seq, a.ws))
	}
	if len(bad) > 0 {
		return fmt.Errorf("%d found, such as %s", len(bad), bad[0])
	}
	return nil
}

// noWaitCycle checks that the open ticket waits of each workspace hold no
// cycle (I21).
func noWaitCycle(ctx context.Context, q store.Queryer) error {
	rows, err := q.QueryContext(ctx, "SELECT workspace_id, ticket_id, target FROM wait WHERE kind = 'ticket' AND state = 'open'")
	if err != nil {
		return err
	}
	defer rows.Close()
	edges := map[int64]map[string][]string{}
	for rows.Next() {
		var ws int64
		var from, to string
		if err := rows.Scan(&ws, &from, &to); err != nil {
			return err
		}
		if edges[ws] == nil {
			edges[ws] = map[string][]string{}
		}
		edges[ws][from] = append(edges[ws][from], to)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for ws, e := range edges {
		if c := ticket.FindCycle(e); c != nil {
			return fmt.Errorf("workspace %d: %v", ws, c)
		}
	}
	return nil
}

// openOnClosed finds open waits on tickets in a done or closed state, by
// each workspace's config.
func openOnClosed(ctx context.Context, q store.Queryer) error {
	cfgs := map[int64]*workflow.Config{}
	rows, err := q.QueryContext(ctx, "SELECT id, config FROM workspace")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		var c workflow.Config
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			rows.Close()
			return fmt.Errorf("workspace %d: config: %w", id, err)
		}
		cfgs[id] = &c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	open, err := q.QueryContext(ctx, `SELECT w.id, w.workspace_id, t.type, t.state FROM wait w
		JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id WHERE w.state = 'open'`)
	if err != nil {
		return err
	}
	defer open.Close()
	var bad []string
	for open.Next() {
		var id, typ, state string
		var ws int64
		if err := open.Scan(&id, &ws, &typ, &state); err != nil {
			return err
		}
		// An arc's state is judged by the arc workflow (R222).
		if c := cfgs[ws]; c != nil {
			if s, ok := c.ForType(typ).StateByName(state); ok && (s.Category == workflow.CategoryDone || s.Category == workflow.CategoryClosed) {
				bad = append(bad, id)
			}
		}
	}
	if err := open.Err(); err != nil {
		return err
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return fmt.Errorf("%d found, such as %s", len(bad), bad[0])
	}
	return nil
}

// wantWait is a wait as its events rebuild it.
type wantWait struct {
	ticketID, kind, target, state, cancelReason, closedBy string
	dueAt, satisfiedBySeq, closedAt, createdSeq, version  int64
	createdBy                                             string
	condition, reason, owedBy, owedTo                     string
	// movedFrom and movedSeq are a merge's holder mark (find-step plan,
	// section 5), what the wait was moved from and the merge's
	// ticket.merged, and retargetedFrom and retargetedSeq its target mark,
	// what the wait waited on before the merge (R443); each axis's return
	// by the unmerge clears that axis's mark.
	movedFrom      string
	movedSeq       int64
	retargetedFrom string
	retargetedSeq  int64
}

// Replay rebuilds every wait from its workspace's wait events, in sequence
// order, and compares each with its row. An approval wait migration 08006
// made has no wait.added: its row's ticket, kind and target, open at
// version 1 and added by the system at sequence 0, is the baseline its
// events replay from (P-05).
func Replay(ctx context.Context, q store.Queryer) error {
	want := map[string]*wantWait{}
	var errs []error
	bad := func(id, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("wait %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	base, err := q.QueryContext(ctx, `SELECT id, ticket_id, kind, target, COALESCE(owed_to, '') FROM wait WHERE created_seq = 0 AND created_by = 'system'`)
	if err != nil {
		return err
	}
	for base.Next() {
		var id string
		w := &wantWait{state: StateOpen, version: 1, createdBy: System}
		if err := base.Scan(&id, &w.ticketID, &w.kind, &w.target, &w.owedTo); err != nil {
			base.Close()
			return err
		}
		want[id] = w
	}
	base.Close()
	if err := base.Err(); err != nil {
		return err
	}
	// redactedAdd names each wait whose wait.added carries the marker
	// alone: its later events cannot be replayed onto it, and the
	// redaction's record answers for it.
	redactedAdd := map[string]bool{}
	rows, err := q.QueryContext(ctx, `SELECT seq, at, type, object_id, version_after, ticket_ids, actor_id, payload, redacted
		FROM event WHERE object_type = 'wait' ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var seq, at, version, redacted int64
		var typ, id, ids, by, payload string
		if err := rows.Scan(&seq, &at, &typ, &id, &version, &ids, &by, &payload, &redacted); err != nil {
			rows.Close()
			return err
		}
		if redacted == 1 {
			if typ == EventAdded {
				redactedAdd[id] = true
			}
			continue
		}
		var tickets []string
		_ = json.Unmarshal([]byte(ids), &tickets)
		switch typ {
		case EventAdded:
			if w := want[id]; w != nil && w.createdSeq == 0 {
				bad(id, "wait.added at seq %d for a wait the upgrade made", seq)
				continue
			}
			var p addedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil || len(tickets) != 1 {
				bad(id, "wait.added at seq %d is malformed", seq)
				continue
			}
			w := &wantWait{ticketID: tickets[0], kind: p.Kind, target: p.Target, state: StateOpen, createdSeq: seq, version: version,
				createdBy: by, reason: p.Reason, owedBy: p.OwedBy, owedTo: p.OwedTo}
			if p.DueAt != nil {
				w.dueAt = *p.DueAt
			}
			if p.Condition != nil {
				cond, err := canonCondition(p.Condition)
				if err != nil {
					bad(id, "wait.added at seq %d: %v", seq, err)
				}
				w.condition = cond
			}
			want[id] = w
		case EventReopened:
			w := want[id]
			if w == nil {
				if !redactedAdd[id] {
					bad(id, "%s at seq %d before wait.added", typ, seq)
				}
				continue
			}
			// An unmerge reopens the waits its merge cancelled (find-step
			// plan, section 5).
			if w.state != StateSatisfied && w.state != StateCancelled {
				bad(id, "%s at seq %d reopens a wait that is %s", typ, seq, w.state)
			}
			if version != w.version+1 {
				bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.version)
			}
			w.state, w.satisfiedBySeq, w.closedAt, w.closedBy, w.cancelReason, w.version = StateOpen, 0, 0, "", "", version
		case EventRetargeted, EventMoved:
			// A merge's retarget or move, or the unmerge's return: the
			// wait's ticket and target as they now stand.
			w := want[id]
			if w == nil {
				if !redactedAdd[id] {
					bad(id, "%s at seq %d before wait.added", typ, seq)
				}
				continue
			}
			var p movedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil || len(tickets) == 0 {
				bad(id, "%s at seq %d is malformed", typ, seq)
				continue
			}
			if w.state != StateOpen {
				bad(id, "%s at seq %d moves a wait that is %s", typ, seq, w.state)
			}
			if version != w.version+1 {
				bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.version)
			}
			w.ticketID, w.target, w.version = tickets[0], p.Target, version
			// A merge's move or retarget marks the wait on that axis, a
			// carry keeps the mark an earlier merge gave it on that axis
			// (R438), and the return clears it; the other axis's mark stays
			// (R443).
			markFrom, markSeq := &w.movedFrom, &w.movedSeq
			if typ == EventRetargeted {
				markFrom, markSeq = &w.retargetedFrom, &w.retargetedSeq
			}
			switch {
			case p.CarriedSeq > 0:
				if *markSeq == 0 || *markSeq != p.MovedSeq {
					bad(id, "%s at seq %d carries a wait marked %d as one marked %d", typ, seq, *markSeq, p.MovedSeq)
				}
			case p.MovedSeq > 0:
				*markFrom, *markSeq = p.From, p.MovedSeq
			default:
				*markFrom, *markSeq = "", 0
			}
		case EventSatisfied, EventCancelled, EventClosed:
			w := want[id]
			if w == nil {
				if !redactedAdd[id] {
					bad(id, "%s at seq %d before wait.added", typ, seq)
				}
				continue
			}
			var p closedPayload
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				bad(id, "%s at seq %d: %v", typ, seq, err)
				continue
			}
			if w.state != StateOpen {
				bad(id, "%s at seq %d closes a wait already %s", typ, seq, w.state)
			}
			if version != w.version+1 {
				bad(id, "%s at seq %d has version_after %d after version %d", typ, seq, version, w.version)
			}
			w.state, w.closedAt, w.closedBy, w.version = StateSatisfied, at, by, version
			switch typ {
			case EventCancelled:
				w.state, w.cancelReason = StateCancelled, p.Reason
			case EventClosed:
				w.satisfiedBySeq = seq
			default:
				w.satisfiedBySeq = p.SatisfiedBySeq
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	got, err := q.QueryContext(ctx, `SELECT id, ticket_id, kind, target, state, COALESCE(cancel_reason, ''), COALESCE(closed_by, ''),
		due_at, COALESCE(satisfied_by_seq, 0), COALESCE(closed_at, 0), created_seq, version, created_by, COALESCE(condition, ''),
		COALESCE(reason, ''), COALESCE(owed_by, ''), COALESCE(owed_to, ''), COALESCE(moved_from, ''), COALESCE(moved_seq, 0),
		COALESCE(retargeted_from, ''), COALESCE(retargeted_seq, 0) FROM wait`)
	if err != nil {
		return err
	}
	defer got.Close()
	byID := map[string]*wantWait{}
	var ids []string
	for got.Next() {
		var id string
		var due sql.NullInt64
		r := &wantWait{}
		if err := got.Scan(&id, &r.ticketID, &r.kind, &r.target, &r.state, &r.cancelReason, &r.closedBy, &due, &r.satisfiedBySeq,
			&r.closedAt, &r.createdSeq, &r.version, &r.createdBy, &r.condition, &r.reason, &r.owedBy, &r.owedTo, &r.movedFrom, &r.movedSeq,
			&r.retargetedFrom, &r.retargetedSeq); err != nil {
			return err
		}
		r.dueAt = due.Int64
		byID[id] = r
		ids = append(ids, id)
	}
	if err := got.Err(); err != nil {
		return err
	}
	sort.Strings(ids)
	redactedObjs, err := check.RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if redactedObjs[id] {
			continue
		}
		r, w := byID[id], want[id]
		if w == nil {
			bad(id, "no events rebuild it")
			continue
		}
		if !reflect.DeepEqual(*r, *w) {
			bad(id, "the row is %+v; its events say %+v", *r, *w)
		}
	}
	return errors.Join(errs...)
}
