package ticket

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
)

// WithProject is ticket.list's with=project, and ProjectPageBudget the
// bytes a page of it holds: some 80 projects of the usual size.
const (
	WithProject       = "project"
	ProjectPageBudget = 64 * 1024
)

// projectPageBudget is ProjectPageBudget, or a test's.
var projectPageBudget = ProjectPageBudget

// rowProjects gives each arc of list its row's project block (BAT-293), as
// the caller's ticket.get reads it: the same functions read its rollup, its
// since_seen and its approval, once an arc, and the rest is read for all of
// them at once. It stops once the rows pass ProjectPageBudget, and answers
// how many it did, the one that passed it included, so that a page never
// reads the projects of the next.
func rowProjects(ctx context.Context, q store.Queryer, c *core.ReadCmd, sp *space, list []*row, listed []api.TicketRow) (int, error) {
	arcType := sp.Config.ArcType()
	arcs := sp.Config.ForType(arcType)
	plan := planState(&sp.Config)
	var parents []string
	var seqs []any
	var plans []ticketless
	for _, r := range list {
		if r.Type != arcType {
			continue
		}
		if r.ParentID != "" {
			parents = append(parents, r.ParentID)
		}
		seqs = append(seqs, r.UpdatedSeq)
		if r.State == plan {
			plans = append(plans, ticketless{id: r.ID})
		}
	}
	if len(seqs) == 0 {
		return len(list), nil
	}
	keys, err := Keys(ctx, q, c.WS, parents)
	if err != nil {
		return 0, err
	}
	changed, err := eventTimes(ctx, q, c.WS, seqs)
	if err != nil {
		return 0, err
	}
	tallies, err := planTallies(ctx, q, sp, arcType, plans)
	if err != nil {
		return 0, err
	}
	size := 0
	for i, r := range list {
		if r.Type == arcType {
			p := &api.RowProject{Parent: keys[r.ParentID], ChangedAt: changed[r.UpdatedSeq], Plan: tallies[r.ID]}
			if listed[i].Title != r.Title {
				p.Title = r.Title
			}
			if p.Rollup, err = arcRollup(ctx, q, c.WS, c.Now, c.Actor, sp, r); err != nil {
				return 0, err
			}
			if p.SinceSeen, _, err = sinceSeen(ctx, q, c.WS, c.Actor, sp, r); err != nil {
				return 0, err
			}
			if st, ok := arcs.StateByName(r.State); ok && st.Approvers != "" {
				if wa, ok := Waits().(WaitsApproval); ok {
					w, err := wa.Approval(ctx, q, c.WS, r.ID)
					if err != nil {
						return 0, err
					}
					if w != nil {
						p.ApprovalOwedBy = w.OwedBy.Party
					}
				}
			}
			listed[i].Project = p
		}
		if size += core.EncodedLen(&listed[i]); size > projectPageBudget {
			return i + 1, nil
		}
	}
	return len(list), nil
}

// eventTimes is when each of the workspace's events seqs was recorded.
func eventTimes(ctx context.Context, q store.Queryer, ws int64, seqs []any) (map[int64]int64, error) {
	rows, err := q.QueryContext(ctx, "SELECT seq, at FROM event WHERE workspace_id = ? AND seq IN ("+placeholders(len(seqs))+")",
		append([]any{ws}, seqs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var seq, at int64
		if err := rows.Scan(&seq, &at); err != nil {
			return nil, err
		}
		out[seq] = at
	}
	return out, rows.Err()
}

// planTallies counts each arc's plan by the arc's id: the tickets directly
// under it that are no arc, its steps and those no ticket is made from
// (stepsWithoutTickets); and names its planner as snapshot.get's claims
// block does, the actor of its newest claim, live or not. It reads nothing
// when no arc waits for its plan's approval, which is usual.
func planTallies(ctx context.Context, q store.Queryer, sp *space, arcType string, arcs []ticketless) (map[string]*api.RowPlan, error) {
	out := map[string]*api.RowPlan{}
	if len(arcs) == 0 {
		return out, nil
	}
	ids := make([]any, 0, len(arcs))
	for _, a := range arcs {
		out[a.id] = &api.RowPlan{}
		ids = append(ids, a.id)
	}
	in := " IN (" + placeholders(len(ids)) + ")"
	count := func(query string, args []any, set func(p *api.RowPlan, n int)) error {
		rows, err := q.QueryContext(ctx, query, args...)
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
			set(out[id], n)
		}
		return rows.Err()
	}
	if err := count("SELECT parent_id, COUNT(*) FROM ticket WHERE workspace_id = ? AND parent_id"+in+" AND type <> ? GROUP BY parent_id",
		append(append([]any{sp.ID}, ids...), arcType), func(p *api.RowPlan, n int) { p.Tickets = n }); err != nil {
		return nil, err
	}
	if err := count("SELECT ticket_id, COUNT(*) FROM item WHERE workspace_id = ? AND ticket_id"+in+" AND state <> ? GROUP BY ticket_id",
		append(append([]any{sp.ID}, ids...), api.ItemDropped), func(p *api.RowPlan, n int) { p.Steps = n }); err != nil {
		return nil, err
	}
	none, err := stepsWithoutTickets(ctx, q, sp, arcs)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT c.ticket_id, a.handle FROM claim c JOIN actor a ON a.id = c.actor_id WHERE c.workspace_id = ? AND c.ticket_id"+in+
		" ORDER BY c.taken_at, c.id", append([]any{sp.ID}, ids...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() { // the last of an arc's is its newest
		var id, by string
		if err := rows.Scan(&id, &by); err != nil {
			return nil, err
		}
		out[id].By = by
	}
	for id, n := range none {
		out[id].WithoutTicket = n
	}
	return out, rows.Err()
}
