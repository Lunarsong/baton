package claim

import (
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
)

var guardUnblockedReady = guard.Declare("unblocked_ready",
	"a parked ticket's last wait closes and no ticket.unblocked tells the actor and role that parked it")

// EventUnblocked is the system event of a parked ticket whose last open
// wait closed (A4's parking): it goes to the actor that parked it and that
// claim's acting role, and the ticket heads their ready_for=me.
const EventUnblocked = "ticket.unblocked"

// unblockedPayload is ticket.unblocked's payload: the ticket, the claim
// that parked it, and that claim's actor and acting role.
type unblockedPayload struct {
	Ticket   string `json:"ticket"`
	Claim    string `json:"claim"`
	ParkedBy string `json:"parked_by"`
	Role     string `json:"role"`
}

// Unblocked is wait's last-close hook (slice 3 plan, section 10): wait
// calls it in the command that closed a parked ticket's last open wait,
// naming the actor whose claim parked it. It records ticket.unblocked on
// the ticket, its version unchanged, addressed to that actor and the
// parking claim's acting role.
func Unblocked(c *core.Cmd, t *ticket.Ref, parkedBy string) error {
	if guardUnblockedReady.Off() {
		return nil
	}
	var id, role string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT id, acting_role FROM claim WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?
		AND state = 'released' AND end_reason = 'parked' ORDER BY taken_at DESC, id DESC LIMIT 1`, c.WS, t.ID, parkedBy).Scan(&id, &role)
	if store.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	audience := []string{core.AudienceActor + parkedBy}
	if role != "" {
		audience = append(audience, core.AudienceRole+role)
	}
	_, err = c.Emit(core.EventIn{Type: EventUnblocked, ObjectType: "ticket", ObjectID: t.ID, VersionAfter: t.Version,
		TicketIDs: []string{t.ID}, Payload: unblockedPayload{Ticket: t.Key, Claim: id, ParkedBy: parkedBy, Role: role}, Audience: audience})
	return err
}
