package wait

import (
	"context"
	"fmt"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// An entry that is the result a wait waited for closes it in its own
// command (BAT-49): entry.append's satisfies names the waits, and each
// closes as wait.close closes it, by the same actors, for the same kinds
// and with the same event, which names the entry.

// Closing is an open wait an entry's satisfies names.
type Closing struct {
	t *oneTarget
	// act opens a coordinator's close for people; nil for anyone else's.
	act func()
}

// LoadClosing reads the wait id of ticket ref; nil when the ticket has none.
func LoadClosing(c *core.Cmd, ref *ticket.Ref, id string) (*Closing, error) {
	t, err := loadOf(c, ref, id)
	if err != nil || t == nil {
		return nil, err
	}
	return &Closing{t: t}, nil
}

// Authorize refuses an actor who may not close the wait, as wait.close
// does. A coordinator's act for people opens only as the wait closes, so
// that the entry, its own, is not marked as one.
func (x *Closing) Authorize(c *core.Cmd) error {
	return x.t.mayClose(c, func(cfg core.Coordinators, power string) bool {
		x.act = func() { c.ActsForPeople(cfg, power) }
		return c.MayActForPeople(cfg, power)
	})
}

// AsCoordinator says the close is a coordinator's act for people.
func (x *Closing) AsCoordinator() bool { return x.act != nil }

// Problem is wait.close's refusal of a wait that closes itself or is no
// longer open, in the words of an entry's sender; nil for one the entry may
// close.
func (x *Closing) Problem() *problem.Problem {
	p := x.t.closable()
	if p == nil {
		return nil
	}
	w := x.t.w
	if p.Code == problem.CodeReservedWaitKind {
		p.Detail = fmt.Sprintf("Wait %s closes itself: it %s.", w.ID, closesWhen(w, x.t.named))
		p.Fix = "Nothing was stored: send the entry without it in satisfies."
	} else {
		p.Detail = fmt.Sprintf("Wait %s is %s already.", w.ID, w.State)
		p.Fix = "Nothing was stored: send the entry without it in satisfies; wait.get names how it closed."
	}
	p.Field = "satisfies"
	return p
}

// Close closes the wait, recording wait.closed, which names the entry.
func (x *Closing) Close(c *core.Cmd, entry string) error {
	if x.act != nil {
		x.act()
	}
	return x.t.closeByHand(c, "", entry)
}

// ID is the wait's.
func (x *Closing) ID() string { return x.t.w.ID }

// Awaited is an open wait for something of the command's actor: on it, or
// on the role Role it holds, owed to Owner, by handle.
type Awaited struct {
	ID, Reason, Role, Owner string
	Version                 int64
}

// AwaitedOf lists ticketID's open actor and role waits on the command's
// actor, oldest first. A role wait the actor itself is owed is on the
// role's others.
func AwaitedOf(c *core.Cmd, ticketID string) ([]Awaited, error) {
	open, err := openByHand(c.Ctx, c.Q, c.WS, ticketID)
	if err != nil {
		return nil, err
	}
	var out []Awaited
	for i := range open {
		w := &open[i]
		on, role := w.Target == c.Actor.ID, ""
		if w.Kind == KindRole {
			role = w.Target
			if on, err = isParty(c, w); err != nil {
				return nil, err
			}
			on = on && w.OwedTo != c.Actor.ID
		}
		if !on {
			continue
		}
		out = append(out, Awaited{ID: w.ID, Reason: w.Reason, Role: role, Owner: ownerHandle(c, w), Version: w.Version})
	}
	return out, nil
}

// openByHand lists a ticket's open actor and role waits, oldest first.
func openByHand(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]Wait, error) {
	return list(ctx, q, "SELECT "+columns+from+` WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.state = 'open' AND w.kind IN (?, ?)
		ORDER BY w.created_seq`, ws, ticketID, KindActor, KindRole)
}
