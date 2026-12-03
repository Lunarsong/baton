package ticket

import (
	"baton/internal/api"
	"baton/internal/core"
)

// Move makes a move to state to as a part of another command, as
// ticket.transition makes it, with every one of its rules: claim.take's
// move_to, under the claim the command has just taken. expected is the
// ticket's version the caller read. rename names the command's own fields
// in the move's refusals.
func Move(c *core.Cmd, key, to string, expected int64, rename func(field string) string) (*api.TicketTransitionOut, error) {
	in := &api.TicketTransitionIn{Key: key, Body: api.TicketTransitionBody{ExpectedVersion: &expected, To: to}}
	p, err := core.LoadPart(c, transitionHandler(), in)
	if err != nil {
		return nil, err
	}
	p.Fields(rename)
	o, err := p.Run()
	if err != nil {
		return nil, err
	}
	out, _ := o.(*api.TicketTransitionOut)
	return out, nil
}
