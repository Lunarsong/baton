package similar

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// CheckNotDuplicate is the FYI source of a ticket filed as distinct.
const CheckNotDuplicate = "not_duplicate"

// Check is the not_duplicate FYI source (find-step plan, sections 2 and
// 4): a ticket an agent filed as distinct from an open ticket sharing its
// error fingerprint, for that ticket's assignees, quoting because. It
// reads similar_pair's distinct rows (R429: a the ticket filed, b the
// ticket named), from the workspaces named, at or after since. Each row's
// id is the filing's event's, e<workspace>.<seq>.
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor) ([]api.CheckRow, error) {
	var out []api.CheckRow
	for _, ws := range workspaces {
		rows, err := q.QueryContext(ctx, `SELECT p.seq, e.at, p.ticket_a_id, p.ticket_b_id, COALESCE(p.because, ''), ac.handle
			FROM similar_pair p
			JOIN event e ON e.workspace_id = p.workspace_id AND e.seq = p.seq
			JOIN actor ac ON ac.id = p.actor_id
			JOIN ticket_assignee x ON x.workspace_id = p.workspace_id AND x.ticket_id = p.ticket_b_id AND x.actor_id = ?
			WHERE p.workspace_id = ? AND p.judged = ? AND ac.kind = ? AND e.at >= ?
			AND EXISTS (SELECT 1 FROM ticket_signal sa JOIN ticket_signal sb ON sb.workspace_id = sa.workspace_id
				AND sb.kind = sa.kind AND sb.value = sa.value
				WHERE sa.workspace_id = p.workspace_id AND sa.ticket_id = p.ticket_a_id AND sb.ticket_id = p.ticket_b_id AND sa.kind = ?)
			ORDER BY p.seq`, human, ws, JudgedDistinct, core.KindAgent, since.At, kindFP)
		if err != nil {
			return nil, err
		}
		type found struct {
			seq, at          int64
			a, b, because, h string
		}
		var fs []found
		var ids []string
		for rows.Next() {
			var f found
			if err := rows.Scan(&f.seq, &f.at, &f.a, &f.b, &f.because, &f.h); err != nil {
				rows.Close()
				return nil, err
			}
			fs = append(fs, f)
			ids = append(ids, f.a, f.b)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if len(fs) == 0 {
			continue
		}
		sp, err := loadSpace(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		ms, err := metas(ctx, q, ws, sp, ids)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			a, b := ms[f.a], ms[f.b]
			if a == nil || b == nil || !b.open || b.merged {
				continue
			}
			what := f.because
			if what == "" {
				what = a.title
			}
			out = append(out, api.CheckRow{ID: fmt.Sprintf("e%d.%d", ws, f.seq), At: f.at, Source: CheckNotDuplicate, Workspace: sp.key,
				Ticket: b.key, Object: a.key, Actor: f.h, What: what, Read: "ticket.get"})
		}
	}
	return out, nil
}
