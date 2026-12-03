package ticket

import (
	"context"
	"strconv"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/workflow"
)

// duplicateOf reads, for each ticket of list in the duplicate state, the
// key of the ticket it was merged into: the target of its newest live
// duplicates link, which the merge adds and the unmerge removes (find-step
// plan, section 2). ticket.get, ticket.list and board.get send it as
// duplicate_of. A ticket in any other state has none, a duplicates link
// added by hand included.
func duplicateOf(ctx context.Context, q store.Queryer, ws int64, wsKey string, list []*row) (map[string]string, error) {
	var ids []any
	for _, r := range list {
		if r.State == workflow.DuplicateState {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT l.ticket_id, t.number FROM link l JOIN ticket t ON t.workspace_id = l.workspace_id AND t.id = l.target_ticket_id
		WHERE l.workspace_id = ? AND l.kind = ? AND l.removed_at IS NULL AND l.ticket_id IN (`+placeholders(len(ids))+`) ORDER BY l.created_seq`,
		append([]any{ws, api.LinkDuplicates}, ids...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id string
		var n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = wsKey + "-" + strconv.FormatInt(n, 10)
	}
	return out, rows.Err()
}

// duplicateOfOne is duplicateOf for one ticket: its duplicate_of, or none.
func duplicateOfOne(ctx context.Context, q store.Queryer, ws int64, wsKey string, r *row) (string, error) {
	m, err := duplicateOf(ctx, q, ws, wsKey, []*row{r})
	return m[r.ID], err
}
