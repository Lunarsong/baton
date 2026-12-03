// Package claim is slice 3's claims: a session's lease on a ticket, its
// renewals, release, takeover and break, the reaper and the idle limits
// (slice 3 plan, sections 2 to 4). Its interfaces are fixed (section 10);
// internal/app wires them into ticket, identity, wait and core's audience.
//
// Live, Require, HolderOf, EndForSessions, EndOnClose, ExtendAll, Unblocked,
// the audience, the reaper and the claim operations are built.
package claim

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

func notBuilt(name string) error {
	return problem.Internal("claim." + name + " is declared, but not built yet.")
}

// nowOf is the engine's time from a command's or a read's context, which
// carries its clock (core.NowOf). Any other context is refused, so a lease
// is never judged at a time a test's fake clock does not set.
func nowOf(ctx context.Context) (int64, error) {
	if now, ok := core.NowOf(ctx); ok {
		return now, nil
	}
	return 0, problem.Internal("claim.Live judges a lease at the engine's time, and its context carries no clock: " +
		"call it with a command's or a read's context.")
}

// Source is the lease ticket reads through ticket.UseClaims.
type Source struct{}

func (Source) Require(c *core.Cmd, t *ticket.Ref, write string) error { return Require(c, t, write) }
func (Source) Live(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*api.Holder, error) {
	return Live(ctx, q, ws, ticketID)
}
func (Source) EndOnClose(c *core.Cmd, t *ticket.Ref) error { return EndOnClose(c, t) }
func (Source) EndOnMove(c *core.Cmd, t *ticket.Ref, to string) error {
	return EndOnMove(c, t, to)
}
func (Source) ReleasePart(c *core.Cmd, t *ticket.Ref, park bool) (*core.Part, error) {
	return ReleasePart(c, t, park)
}

var guardAudienceHolder = guard.Declare("audience_holder",
	"a ticket's holder is left out of its events' audience, so addressed_to=me never reaches the work it holds (ruling 7)")

// Audience adds the holder of each ticket an event names to its audience,
// beside ticket's assignees (ruling 7, R109g #5): the actor of the ticket's
// live claim at the command's time, so addressed_to=me and the feed reach
// whoever holds the work.
func Audience(c *core.Cmd, in *core.EventIn) ([]string, error) {
	var out []string
	if guardAudienceHolder.Off() {
		return nil, nil
	}
	seen := map[string]bool{}
	for _, id := range in.TicketIDs {
		h, err := Live(c.Ctx, c.Q, c.WS, id)
		if err != nil {
			return nil, err
		}
		if h != nil && !seen[h.Actor] {
			seen[h.Actor] = true
			out = append(out, core.AudienceActor+h.Actor)
		}
	}
	return out, nil
}
