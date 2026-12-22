package ticket

import (
	"context"
	"strings"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
)

// HolderOwner is the item owner that names a ticket's holder (ruling 19):
// whoever holds the ticket's live claim owes the item, may tick it, and
// finds it under owner=me and in needs.get; while no one holds the ticket,
// no agent owes it and a person may still tick it. It sits outside the
// handle pattern, beside role:<label>, so no handle is reserved (R147).
const HolderOwner = "ticket:holder"

var guardItemHolder = guard.Declare("item_holder",
	"an item owned by ticket:holder is no one's: its ticket's holder neither owes it on the Dashboard, finds it under owner=me, nor may tick it (ruling 19)")

// Holds reports whether actor holds ticket ticketID of workspace ws: the
// actor of its live claim at the engine's time, read through the claim
// source, which judges the claims as wait's holder does (claim.Live and
// claim.HolderOf). Without a claim source, as in a package's tests without
// the app, no one holds it.
func Holds(ctx context.Context, q store.Queryer, ws int64, ticketID, actor string) (bool, error) {
	if actor == "" {
		return false, nil // no one, whom a read with no clock may ask of
	}
	h, err := holderOf(ctx, q, ws, ticketID)
	return h != "" && h == actor, err
}

// holderOf is the actor Holds judges by, "" when no one holds the ticket.
func holderOf(ctx context.Context, q store.Queryer, ws int64, ticketID string) (string, error) {
	src := Claims()
	if src == nil || guardItemHolder.Off() {
		return "", nil
	}
	h, err := src.Live(ctx, q, ws, ticketID)
	if err != nil || h == nil {
		return "", err
	}
	return h.Actor, nil
}

// OwnsItem reports whether the command's actor owns an item of ticket
// ticketID, as item.update and item.settle judge an agent: its handle, a
// role it acts with (an agent's acting role), or HolderOwner while it
// holds the ticket.
func OwnsItem(c *core.Cmd, owner, ticketID string) (bool, error) {
	owns, err := ItemOwners(c.Ctx, c.Q, c.WS, owner, ticketID)
	return err == nil && owns(c.Actor), err
}

// ItemOwners is OwnsItem's rule for an item of ticket ticketID in
// workspace ws, read once and then asked of any actor: a read has no
// command, and may ask it of many.
func ItemOwners(ctx context.Context, q store.Queryer, ws int64, owner, ticketID string) (func(*core.Actor) bool, error) {
	if owner == HolderOwner {
		h, err := holderOf(ctx, q, ws, ticketID)
		return func(a *core.Actor) bool { return h != "" && h == a.ID }, err
	}
	if label, ok := strings.CutPrefix(owner, "role:"); ok {
		return func(a *core.Actor) bool { return a.Roles[ws] == label }, nil
	}
	return func(a *core.Actor) bool { return owner != "" && owner == a.Handle }, nil
}

// MineOn is Mine on ticket ticketID: HolderOwner is a's too while a holds
// that ticket.
func MineOn(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, ticketID string) (func(owner string) bool, error) {
	mine, err := Mine(ctx, q, ws, a)
	if err != nil {
		return nil, err
	}
	held, err := Holds(ctx, q, ws, ticketID, a.ID)
	if err != nil {
		return nil, err
	}
	return func(owner string) bool { return (held && owner == HolderOwner) || mine(owner) }, nil
}
