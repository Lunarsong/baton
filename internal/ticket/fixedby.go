package ticket

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/workflow"
)

// CheckFixedBy is the source of a ticket a done fixer may have fixed.
const CheckFixedBy = "fixed_by"

// FixedByWords is a fixed_by row's words: "PA-7 is done and may have fixed
// PA-12".
func FixedByWords(fixer, fixed string) string {
	return fmt.Sprintf("%s is done and may have fixed %s", fixer, fixed)
}

// FixedByCheck is the fixed_by Check source (R413.2; find-step plan,
// section 6): when a fixer reaches done, each open ticket linked fixed-by
// it is a row for the fixed ticket's people, at once, "PA-7 is done and
// may have fixed PA-12". Its people are its human assignees and the
// people responsible for its agent assignees, else the workspace's
// admins, in the workspaces named only. A row's time and id are the later
// of the fixer's move into done and the link's adding, so Check's cursor
// passes it once; it names the fixed ticket, which it opens, and in target
// the fixer. Of names the fixed ticket and, as its situation, the fixer by
// id, for the person's Check to group by the fixer. The row leaves when
// the fixed ticket is done or closed, the link is removed (Not fixed) or
// the fixer leaves done.
func FixedByCheck(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor, words bool) ([]api.CheckRow, error) {
	if guardCheckFixedBy.Off() {
		return nil, nil
	}
	var out []api.CheckRow
	for _, ws := range workspaces {
		sp, err := loadSpace(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		got, err := fixedByRows(ctx, q, sp, human, since)
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
	}
	return out, nil
}

// fixedByRows are one workspace's fixed_by rows for human. It reads only
// the live links that are due, in SQL (R458): the fixer's move into its
// state or the link's adding at since or later, the later of which is the
// row's time.
func fixedByRows(ctx context.Context, q store.Queryer, sp *space, human string, since api.CheckCursor) ([]api.CheckRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT l.id, l.created_seq, l.created_at, f.id, f.number, f.type, f.state, x.id, x.number, x.type, x.state,
		x.state_entered_seq, x.state_entered_at FROM link l
		JOIN ticket f ON f.workspace_id = l.workspace_id AND f.id = l.ticket_id
		JOIN ticket x ON x.workspace_id = l.workspace_id AND x.id = l.target_ticket_id
		WHERE l.workspace_id = ? AND l.kind = ? AND l.removed_at IS NULL AND (x.state_entered_at >= ? OR l.created_at >= ?)
		ORDER BY l.created_seq`, sp.ID, api.LinkFixedBy, since.At, since.At)
	if err != nil {
		return nil, err
	}
	type due struct {
		seq, at            int64
		link, fixed, fixer string
		fixedN, fixerN     int64
	}
	var all []due
	for rows.Next() {
		var d due
		var linkSeq, linkAt, enteredSeq, enteredAt int64
		var fType, fState, xType, xState string
		if err := rows.Scan(&d.link, &linkSeq, &linkAt, &d.fixed, &d.fixedN, &fType, &fState, &d.fixer, &d.fixerN, &xType, &xState, &enteredSeq, &enteredAt); err != nil {
			rows.Close()
			return nil, err
		}
		if open := stateCategory(sp, fType, fState); open == workflow.CategoryDone || open == workflow.CategoryClosed {
			continue
		}
		if stateCategory(sp, xType, xState) != workflow.CategoryDone {
			continue
		}
		d.seq, d.at = max(linkSeq, enteredSeq), max(linkAt, enteredAt)
		all = append(all, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []api.CheckRow
	for _, d := range all {
		ok, err := fixedFor(ctx, q, sp.ID, d.fixed, human)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		fixed, fixer := fmt.Sprintf("%s-%d", sp.Key, d.fixedN), fmt.Sprintf("%s-%d", sp.Key, d.fixerN)
		out = append(out, api.CheckRow{ID: fmt.Sprintf("e%d.%d.%d", sp.ID, d.seq, d.fixedN), At: d.at, Source: CheckFixedBy, Workspace: sp.Key,
			Ticket: fixed, Object: d.link, Target: fixer, What: FixedByWords(fixer, fixed), Read: "ticket.get",
			Of: api.CheckOf{Ticket: d.fixed, Situation: d.fixer}})
	}
	return out, nil
}

// stateCategory is a ticket's state's category under its type's workflow.
func stateCategory(sp *space, typ, state string) string {
	if st, ok := sp.forType(typ).StateByName(state); ok {
		return st.Category
	}
	return ""
}

// fixedFor says a fixed ticket's row goes to human: one of its human
// assignees or the person responsible for one of its agent assignees, or,
// when it has neither, an admin of its workspace.
func fixedFor(ctx context.Context, q store.Queryer, ws int64, fixed, human string) (bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT ta.actor_id FROM ticket_assignee ta JOIN actor a ON a.id = ta.actor_id
		WHERE ta.workspace_id = ? AND ta.ticket_id = ? AND a.kind = 'human'
		UNION SELECT c.responsible_human FROM ticket_assignee ta JOIN connection c ON c.agent_id = ta.actor_id
		WHERE ta.workspace_id = ? AND ta.ticket_id = ? AND c.revoked_at IS NULL AND c.responsible_human IS NOT NULL`, ws, fixed, ws, fixed)
	if err != nil {
		return false, err
	}
	people := 0
	found := false
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return false, err
		}
		people++
		found = found || id == human
	}
	rows.Close()
	if err := rows.Err(); err != nil || people > 0 {
		return found, err
	}
	var n int
	err = q.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE workspace_id = ? AND actor_id = ? AND access = 'admin'", ws, human).Scan(&n)
	return n > 0, err
}
