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

// sinceSeen is ticket.get's since_seen and read_seq on an arc, a person's
// own (R410). read_seq is the workspace's sequence at this read, which
// read_marker.set with scope ticket takes to mark the arc seen. since_seen
// counts the arc and its direct children whose updated_seq is past the
// person's marker on the arc, and lists up to SinceSeenKeys of their keys,
// the newest change first. A ticket's updated_seq moves with its moves,
// entries and waits, never with a claim's events (lastEventAt), so a
// claim's renewal is no change. A ticket whose newest change is the
// person's own is left out: the event at its updated_seq names them. Neither
// for an agent nor on a ticket that is no arc; no since_seen while the
// person has no marker on the arc. It reads the marker by its primary key,
// then with one, counts and lists in one statement through ticket_parent,
// with each changed ticket's newest event read by its primary key.
func sinceSeen(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, sp *space, r *row) (*api.ArcSinceSeen, int64, error) {
	if a == nil || a.Kind != core.KindHuman || r.Type != sp.forType("").ArcType() {
		return nil, 0, nil
	}
	if guardArcSinceSeen.Off() {
		return nil, sp.EventSeq, nil
	}
	var mark int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(seq, 0) FROM read_marker
		WHERE actor_id = ? AND workspace_id = ? AND scope = ? AND object = ?`, a.ID, ws, "ticket", r.ID).Scan(&mark)
	if store.IsNoRows(err) {
		return nil, sp.EventSeq, nil
	}
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.QueryContext(ctx, `SELECT t.number, COUNT(*) OVER () FROM ticket t
		JOIN event e ON e.workspace_id = t.workspace_id AND e.seq = t.updated_seq
		WHERE t.workspace_id = ? AND (t.id = ? OR t.parent_id = ?) AND t.updated_seq > ? AND e.actor_id <> ?
		ORDER BY t.updated_seq DESC, t.number DESC LIMIT ?`, ws, r.ID, r.ID, mark, a.ID, SinceSeenKeys)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := &api.ArcSinceSeen{Keys: []string{}, SinceSeq: mark}
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n, &out.Count); err != nil {
			return nil, 0, err
		}
		out.Keys = append(out.Keys, fmt.Sprintf("%s-%d", sp.Key, n))
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, sp.EventSeq, nil
}
