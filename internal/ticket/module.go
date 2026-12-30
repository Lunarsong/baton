// Package ticket holds the ticket, transition and board operations
// (plan sections 2 and 5): ticket.create, ticket.get, ticket.list,
// ticket.update, ticket.transition and board.get, with compact reads,
// cursors and filters, declared labels, human-only attributes and fields,
// required fields and transitions judged by the workflow evaluator, and the
// ticket rows-against-events checks. From slice 2a it also holds the
// living summary (summary.get, summary.update, and a summary edit carried
// by ticket.create and ticket.transition), the current-state view
// (ticket.get?view=current) and the guards that read a ticket's entries
// through the EntrySource the entry package registers.
//
// Each write is split into the design's stages (core.Write): Load reads the
// ticket and its workspace's config under the lock; Authorize is stage 7
// (the edge's human_only and allowed_roles guards, human-only attributes
// and fields, the confirmation past open waits); Version is stage 9; Rules
// is stage 10, reporting every broken rule at once; Apply is stage 11,
// with a conditional update and one event.
//
// The events name the ticket by its id: object_type "ticket", object_id
// and ticket_ids "t_…". Each payload carries the key too (payload.go).
package ticket

import (
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
)

// Module returns the package's plug-in for internal/app. Its Provide
// addresses every event that names tickets to their assignees (appendix
// A9: changes on tickets a party is assigned).
func Module() deps.Module {
	return deps.Module{Name: "ticket", Provide: func(*deps.Deps) { core.UseAudience("ticket", assigneesOf) }, Bind: bind, Checks: Checks()}
}

// assigneesOf is the audience of an event that names tickets: their
// assignees, as actor:<id>.
func assigneesOf(c *core.Cmd, in *core.EventIn) ([]string, error) {
	if len(in.TicketIDs) == 0 {
		return nil, nil
	}
	args := []any{c.WS}
	for _, id := range in.TicketIDs {
		args = append(args, id)
	}
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT DISTINCT actor_id FROM ticket_assignee WHERE workspace_id = ? AND ticket_id IN ("+
		placeholders(len(in.TicketIDs))+") ORDER BY actor_id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, core.AudienceActor+id)
	}
	return out, rows.Err()
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "ticket.create", createHandler())
	core.BindWrite(r, "item.make_tickets", makeTicketsHandler())
	core.BindWrite(r, "ticket.update", updateHandler())
	core.BindWrite(r, "ticket.transition", transitionHandler())
	core.UseProposedCheck("ticket.transition", checkProposedMove)
	core.BindWrite(r, "arcs.move", arcsMoveHandler())
	core.UseProposedCheck("arcs.move", checkProposedArcsMove)
	core.BindWrite(r, "handoff.write", handoffHandler())
	core.BindRead(r, "ticket.get", getTicket)
	core.BindRead(r, "ticket.pictures", getPictures)
	core.BindRead(r, "progress.get", getProgress)
	core.BindRead(r, "snapshot.get", getSnapshot)
	core.BindRead(r, "ticket.list", listTickets)
	core.BindRead(r, "board.get", getBoard)
	core.BindWrite(r, "summary.update", summaryUpdateHandler(""))
	core.BindRead(r, "summary.get", getSummary)
}
