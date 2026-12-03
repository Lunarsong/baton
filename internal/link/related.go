package link

import (
	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/ticket"
)

// AddRelated fills ticket's relates-to seam (ticket.RelatedLinking; R434):
// ticket.create's relates_to links the new ticket to each ticket it names
// through the add a merge's links use, recorded as link.added.
func (source) AddRelated(c *core.Cmd, from, to *ticket.Ref) (string, error) {
	return addLink(c, &link{TicketID: from.ID, TicketKey: from.Key, Kind: api.LinkRelatesTo, TargetID: to.ID, TargetKey: to.Key})
}
