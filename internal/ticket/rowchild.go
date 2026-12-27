package ticket

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// WithChild is ticket.list's with=child, whose page holds ProjectPageBudget
// bytes: some 170 tickets of the usual size.
const WithChild = "child"

// rowChildren gives each ticket of list its row's child block (BAT-293), as
// the caller's ticket.get reads it: at most two reads for all of them, the
// efforts' counts and the agent assignees' responsible humans.
func rowChildren(ctx context.Context, q store.Queryer, c *core.ReadCmd, sp *space, list []*row, listed []api.TicketRow) error {
	arcType := sp.Config.ArcType()
	under := map[string]*int{}
	var arcs []string
	for _, r := range list {
		if r.Type == arcType {
			under[r.ID] = new(int)
			arcs = append(arcs, r.ID)
		}
	}
	if err := countUnder(ctx, q, c.WS, arcs, under); err != nil {
		return err
	}
	people, err := assigneesResponsible(ctx, q, c.WS, c.Now, list)
	if err != nil {
		return err
	}
	for i, r := range list {
		listed[i].Child = &api.RowChild{CreatedAt: r.CreatedAt, Tickets: under[r.ID], AssigneeResponsible: people[r.ID], Fields: closedFields(sp, r)}
	}
	return nil
}

// countUnder adds up the tickets directly under each of arcs, by its id.
func countUnder(ctx context.Context, q store.Queryer, ws int64, arcs []string, under map[string]*int) error {
	if len(arcs) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, "SELECT parent_id, COUNT(*) FROM ticket WHERE workspace_id = ? AND parent_id IN ("+placeholders(len(arcs))+") GROUP BY parent_id",
		append([]any{ws}, toAny(arcs)...)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		*under[id] = n
	}
	return rows.Err()
}

// closedFields is a closed ticket's fields that its state requires, as why
// it was closed, each cut as ticket.get cuts it; nil for any other.
func closedFields(sp *space, r *row) map[string]any {
	st, ok := sp.forType(r.Type).StateByName(r.State)
	if !ok || st.Category != workflow.CategoryClosed {
		return nil
	}
	var out map[string]any
	for _, name := range st.RequiredFields {
		if v, ok := r.Fields[name]; ok {
			if out == nil {
				out = map[string]any{}
			}
			out[name], _ = cutValue(v, CompactChars, CompactRows)
		}
	}
	return out
}
