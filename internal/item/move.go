package item

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// EventMoved is an item moved by a merge to the ticket it goes into, or
// back by the unmerge (find-step plan, section 5).
const EventMoved = "item.moved"

// movedPayload is item.moved: the ticket the item is now on and the one it
// was moved from, by key (the event's ticket_ids name them by id, the new
// one first). On a merge, moved_seq is the sequence of the merge whose
// mark the item bears: this one's, or, on a carry, the earlier merge's,
// with carried_seq this one's (R438). Both are absent on the unmerge's
// return, which clears the mark.
type movedPayload struct {
	Ticket     string `json:"ticket"`
	From       string `json:"from"`
	MovedSeq   int64  `json:"moved_seq,omitempty"`
	CarriedSeq int64  `json:"carried_seq,omitempty"`
}

// Merge moves dup's open items to of (step 4), with their owner,
// confidence, evidence, detail and touched_seq, each recorded as
// item.moved with moved_from and moved_seq. Past of's api.ItemsOpenMax
// open items the merge is refused. It returns how many it moved.
func Merge(c *core.Cmd, dup, of *ticket.Ref, mergedSeq int64) (int, error) {
	open, err := ofTicket(c.Ctx, c.Q, c.WS, dup.ID, api.ItemOpen)
	if err != nil || len(open) == 0 {
		return 0, err
	}
	theirs, err := ofTicket(c.Ctx, c.Q, c.WS, of.ID, api.ItemOpen)
	if err != nil {
		return 0, err
	}
	if n := len(theirs) + len(open); n > api.ItemsOpenMax {
		return 0, problem.TooManyItems(fmt.Sprintf("Merging %s into %s would give %s %d open items (%d of its own, %d moved), past the %d a ticket may have.",
			dup.Key, of.Key, of.Key, n, len(theirs), len(open), api.ItemsOpenMax))
	}
	for _, it := range open {
		if err := moveItem(c, it, of, dup, mergedSeq); err != nil {
			return 0, err
		}
	}
	return len(open), nil
}

// Unmerge returns to dup the items bearing the mark of its merge, from
// whichever ticket now holds them, still open and unchanged since (no
// event of theirs after leftSeq, the merge's move into duplicate, but
// moves; R438). It returns how many it returned.
func Unmerge(c *core.Cmd, dup *ticket.Ref, mergedSeq, leftSeq int64) (int, error) {
	moved, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE i.workspace_id = ? AND i.moved_from = ? AND i.moved_seq = ?
		AND i.state = 'open' AND NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = i.workspace_id AND e.object_type = 'item'
		AND e.object_id = i.id AND e.seq > ? AND e.type <> ?) ORDER BY i.position, i.id`, c.WS, dup.ID, mergedSeq, leftSeq, EventMoved)
	if err != nil {
		return 0, err
	}
	for _, it := range moved {
		if err := moveItem(c, it, dup, &ticket.Ref{ID: it.TicketID, Key: it.TicketKey, WS: c.WS}, 0); err != nil {
			return 0, err
		}
	}
	return len(moved), nil
}

// moveItem records an item's move from ticket from to t and writes its
// row: moved_from and moved_seq set on a merge (seq above 0) and cleared on
// the return; its touched_seq stays. A merge carries an item whose mark is
// live on and leaves the mark, recording the carry (R438). Both tickets'
// updated_seq rise.
func moveItem(c *core.Cmd, it *item, t, from *ticket.Ref, seq int64) error {
	old := it.TicketID
	pl := movedPayload{Ticket: t.Key, From: from.Key, MovedSeq: seq}
	var movedFrom, movedSeq any
	if seq > 0 {
		movedFrom, movedSeq = from.ID, seq
		var markFrom string
		var markSeq int64
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(moved_from, ''), COALESCE(moved_seq, 0) FROM item WHERE workspace_id = ? AND id = ?",
			c.WS, it.ID).Scan(&markFrom, &markSeq); err != nil {
			return err
		}
		if live, err := ticket.MarkLive(c, markFrom, markSeq); err != nil {
			return err
		} else if live {
			movedFrom, movedSeq = markFrom, markSeq
			pl.MovedSeq, pl.CarriedSeq = markSeq, seq
		}
	}
	at, err := c.Emit(core.EventIn{Type: EventMoved, ObjectType: ObjectType, ObjectID: it.ID, VersionAfter: it.Version + 1,
		TicketIDs: []string{t.ID, old}, Payload: pl})
	if err != nil {
		return err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE item SET ticket_id = ?, moved_from = ?, moved_seq = ?, version = version + 1, updated_at = ?,
		updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`, t.ID, movedFrom, movedSeq, c.Now, c.Actor.ID, c.WS, it.ID, it.Version)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("item %s: the conditional update changed %d rows under the lock", it.ID, n)
	}
	it.TicketID, it.Version = t.ID, it.Version+1
	for _, id := range []string{t.ID, old} {
		if err := ticket.CopyText(c, ticket.TextItem, id, it.ID); err != nil {
			return err
		}
		if err := ticket.Touch(c, id, at, false); err != nil {
			return err
		}
	}
	return nil
}
