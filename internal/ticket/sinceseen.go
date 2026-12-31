package ticket

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

// SinceSeenKeys is how many keys since_seen lists, the newest change
// first (R410).
const SinceSeenKeys = 20

var guardArcSinceSeen = guard.Declare("arc_since_seen",
	"ticket.get on an arc ignores the person's marker on it, so they are not told which of its tickets changed since they last looked (R410)")

var guardArcSinceAt = guard.Declare("arc_since_at",
	"since_seen does not say when the person last looked, so the project's page cannot say since when it tells what is new (BAT-82)")

// sinceSeen is ticket.get's since_seen and read_seq on an arc, a person's
// own (R410). read_seq is the workspace's sequence at this read, which
// read_marker.set with scope ticket takes to mark the arc seen. since_seen
// counts the arc and its direct children whose updated_seq is past the
// person's marker on the arc, and lists up to SinceSeenKeys of their keys,
// the newest change first; since_at is when the marker was last set. A
// ticket's updated_seq moves with its moves, entries and waits, never with
// a claim's events (lastEventsAt), so a claim's renewal is no change. A
// ticket whose newest change is the person's own is left out: the event at
// its updated_seq names them. Neither for an agent nor on a ticket that is
// no arc; no since_seen while the person has no marker on the arc.
func sinceSeen(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, sp *space, r *row) (*api.ArcSinceSeen, int64, error) {
	if a == nil || a.Kind != core.KindHuman || r.Type != sp.forType("").ArcType() {
		return nil, 0, nil
	}
	seen, err := sinceSeens(ctx, q, ws, a, sp, []*row{r})
	if err != nil {
		return nil, 0, err
	}
	return seen[r.ID], sp.EventSeq, nil
}

// sinceSeens is sinceSeen's since_seen for each arc of list, by its id. It
// reads the person's markers by their primary key; then, for those there
// are, the arcs' changed tickets in one statement, each one's newest event
// by its primary key.
func sinceSeens(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, sp *space, list []*row) (map[string]*api.ArcSinceSeen, error) {
	if a == nil || a.Kind != core.KindHuman || guardArcSinceSeen.Off() {
		return nil, nil
	}
	arcType := sp.forType("").ArcType()
	args := []any{a.ID, ws, "ticket"}
	for _, r := range list {
		if r.Type == arcType {
			args = append(args, r.ID)
		}
	}
	if len(args) == 3 {
		return nil, nil
	}
	marks, err := q.QueryContext(ctx, `SELECT object, COALESCE(seq, 0), updated_at FROM read_marker
		WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object IN (`+placeholders(len(args)-3)+")", args...)
	if err != nil {
		return nil, err
	}
	defer marks.Close()
	out := map[string]*api.ArcSinceSeen{}
	var arcs []string
	for marks.Next() {
		var arc string
		s := &api.ArcSinceSeen{Keys: []string{}}
		if err := marks.Scan(&arc, &s.SinceSeq, &s.SinceAt); err != nil {
			return nil, err
		}
		if guardArcSinceAt.Off() {
			s.SinceAt = 0
		}
		out[arc], arcs = s, append(arcs, arc)
	}
	if err := marks.Err(); err != nil || len(arcs) == 0 {
		return nil, err
	}
	marks.Close()
	ids := arcArgs(ws, arcs)
	rows, err := q.QueryContext(ctx, "SELECT x.arc, x.number"+fromArcsAndKids(arcs)+`CROSS JOIN read_marker m CROSS JOIN event e
		WHERE m.actor_id = ? AND m.workspace_id = x.workspace_id AND m.scope = ? AND m.object = x.arc AND x.updated_seq > COALESCE(m.seq, 0)
			AND e.workspace_id = x.workspace_id AND e.seq = x.updated_seq AND e.actor_id <> m.actor_id
		ORDER BY x.updated_seq DESC, x.number DESC`, append(append(ids, ids...), a.ID, "ticket")...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var arc string
		var n int64
		if err := rows.Scan(&arc, &n); err != nil {
			return nil, err
		}
		if s := out[arc]; s != nil {
			if s.Count++; len(s.Keys) < SinceSeenKeys {
				s.Keys = append(s.Keys, fmt.Sprintf("%s-%d", sp.Key, n))
			}
		}
	}
	return out, rows.Err()
}
