package wait

import (
	"context"
	"sync/atomic"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// HolderFunc reads a ticket's live claim's holder, nil when it has none,
// inside the caller's transaction (slice 3 plan, section 10): owed-by,
// Unblock rows and the holder as an item's owner take the holder in place
// of the assignees (R109g #5).
type HolderFunc func(c *core.Cmd, ticketID string) (*api.Holder, error)

// LastClosedFunc runs when a parked ticket's last open wait closes, in
// that command: it emits ticket.unblocked, and only then is the ticket
// ready (R180). parkedBy is the actor that parked it.
type LastClosedFunc func(c *core.Cmd, t *ticket.Ref, parkedBy string) error

var (
	holderHook     atomic.Pointer[HolderFunc]
	lastClosedHook atomic.Pointer[LastClosedFunc]
)

// UseHolder registers f; internal/app wires it and refuses to start
// without it (claim_hooks). A nil f removes it.
func UseHolder(f HolderFunc) {
	if f == nil {
		holderHook.Store(nil)
		return
	}
	holderHook.Store(&f)
}

// Holder returns the registered holder resolver, or nil.
func Holder() HolderFunc {
	if p := holderHook.Load(); p != nil {
		return *p
	}
	return nil
}

// holders names the live holder of each target ticket by handle, read
// through Holder() at the engine's time: a held ticket's waits are owed by
// its holder in place of its assignees (R109g #5). With no resolver
// registered, as in a package's tests without the app, none is held.
func holders(ctx context.Context, q store.Queryer, ws int64, targets map[string]Named) (map[string]string, error) {
	f := Holder()
	if f == nil || len(targets) == 0 || guardOwedByHolder.Off() {
		return nil, nil
	}
	now, ok := core.NowOf(ctx)
	if !ok {
		return nil, problem.Internal("Who owes a ticket wait reads its holder at the engine's time, and the context carries no clock.")
	}
	c := &core.Cmd{Ctx: ctx, Q: q, WS: ws, Now: now}
	out := map[string]string{}
	for id := range targets {
		h, err := f(c, id)
		if err != nil {
			return nil, err
		}
		if h == nil {
			continue
		}
		var handle string
		if err := q.QueryRowContext(ctx, `SELECT handle FROM actor WHERE id = ?`, h.Actor).Scan(&handle); err != nil {
			return nil, err
		}
		out[id] = handle
	}
	return out, nil
}

// OnLastClosed registers f; internal/app wires it and refuses to start
// without it (claim_hooks). A nil f removes it.
func OnLastClosed(f LastClosedFunc) {
	if f == nil {
		lastClosedHook.Store(nil)
		return
	}
	lastClosedHook.Store(&f)
}

// LastClosed returns the registered last-close hook, or nil.
func LastClosed() LastClosedFunc {
	if p := lastClosedHook.Load(); p != nil {
		return *p
	}
	return nil
}

// lastClosed calls the last-close hook when closing w left its ticket
// with no open wait and the ticket is parked: its newest claim ended
// parked (a release with park), so no claim was taken since. parkedBy is
// that claim's actor. The claim is read by SQL, as ticket reads holders:
// wait does not import claim.
func lastClosed(c *core.Cmd, w *Wait) error {
	f := LastClosed()
	if f == nil {
		return nil
	}
	var open int
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'`,
		c.WS, w.TicketID).Scan(&open); err != nil || open > 0 {
		return err
	}
	var parkedBy string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT CASE WHEN state = 'released' AND end_reason = 'parked' THEN actor_id ELSE '' END
		FROM claim WHERE workspace_id = ? AND ticket_id = ? ORDER BY taken_at DESC, id DESC LIMIT 1`, c.WS, w.TicketID).Scan(&parkedBy)
	if store.IsNoRows(err) || (err == nil && parkedBy == "") {
		return nil
	}
	if err != nil {
		return err
	}
	t, err := ticket.LoadRef(c, w.TicketKey)
	if err != nil {
		return err
	}
	return f(c, t, parkedBy)
}
