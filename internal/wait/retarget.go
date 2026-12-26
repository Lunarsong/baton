package wait

import (
	"encoding/json"
	"fmt"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// The events of a merge's waits (find-step plan, section 5): a wait on the
// duplicate retargeted to the ticket it goes into, and one of the
// duplicate's own moved there; the unmerge records the same events back.
const (
	EventRetargeted = "wait.retargeted"
	EventMoved      = "wait.moved"
)

// ReasonUnmerged is the reason of the waits an unmerge reopens, and of a
// retargeted wait it cancels because its waiter waits on the duplicate
// again.
const ReasonUnmerged = "unmerged"

// MergedInto is the cancel reason of the waits a merge drops: "merged
// into PA-42" (R414).
func MergedInto(ofKey string) string { return "merged into " + ofKey }

// movedPayload is wait.retargeted and wait.moved: the wait's ticket, kind
// and target as they now stand, and what it was moved from (the target's
// id for a retarget, the ticket's id for a move). On a merge, moved_seq is
// the sequence of the merge whose mark the wait bears on the event's axis
// (R443): its target mark on a retarget, its holder mark on a move. That
// is this merge's, or, on a carry, the earlier merge's, with carried_seq
// this one's (R438). Both are absent on the unmerge's return, which
// clears that axis's mark.
type movedPayload struct {
	Ticket     string `json:"ticket"`
	Kind       string `json:"kind"`
	Target     string `json:"target"`
	From       string `json:"from"`
	MovedSeq   int64  `json:"moved_seq,omitempty"`
	CarriedSeq int64  `json:"carried_seq,omitempty"`
}

// DropPair cancels the open ticket waits between dup and of, either way,
// with reason (step 0): a retarget would make of wait on itself. It
// returns how many it cancelled.
func DropPair(c *core.Cmd, dup, of *ticket.Ref, reason string) (int, error) {
	n := 0
	for _, pair := range [][2]*ticket.Ref{{dup, of}, {of, dup}} {
		list, err := openOn(c.Ctx, c.Q, c.WS, KindTicket, pair[1].ID, []string{pair[0].ID})
		if err != nil {
			return 0, err
		}
		if err := cancelAll(c, list, reason); err != nil {
			return 0, err
		}
		n += len(list)
	}
	return n, nil
}

// cancelAll cancels open waits with reason, then calls the functions
// OnCancelled registered for each one's kind.
func cancelAll(c *core.Cmd, list []Wait, reason string) error {
	for i := range list {
		w := &list[i]
		if err := closeWait(c, w, EventCancelled, closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, Reason: reason}); err != nil {
			return err
		}
		for _, fn := range onCancelled(w.Kind) {
			if err := fn(c, list[i:i+1], reason); err != nil {
				return err
			}
		}
	}
	return nil
}

// Retarget moves every open ticket wait on dup onto of (step 1), none
// satisfied, each recorded as wait.retargeted with its target mark,
// retargeted_from and retargeted_seq (R443). One whose waiter already
// waits on of is cancelled "merged
// into <of>" instead, as step 2 does for identical own waits, and the
// unmerge reopens it (R437). With cycles, a retarget that would close a
// cycle of ticket waits refuses the merge with its path. It returns how
// many it moved or cancelled.
func Retarget(c *core.Cmd, dup, of *ticket.Ref, mergedSeq int64, cycles bool) (int, error) {
	list, err := openOn(c.Ctx, c.Q, c.WS, KindTicket, dup.ID, nil)
	if err != nil {
		return 0, err
	}
	for i := range list {
		w := &list[i]
		if same, err := identical(c.Ctx, c.Q, c.WS, w.TicketID, w.Kind, of.ID, w.Condition); err != nil {
			return 0, err
		} else if same != nil {
			if err := cancelAll(c, list[i:i+1], MergedInto(of.Key)); err != nil {
				return 0, err
			}
			continue
		}
		if cycles {
			if p, err := cyclePath(c, &ticket.Ref{ID: w.TicketID, Key: w.TicketKey, WS: c.WS}, of.ID); err != nil {
				return 0, err
			} else if p != nil {
				p.Detail = fmt.Sprintf("Merging %s into %s moves %s's wait on %s onto %s: %s", dup.Key, of.Key, w.TicketKey, dup.Key, of.Key, p.Detail)
				return 0, p
			}
		}
		if err := shift(c, w, w.TicketID, of.ID, dup.ID, mergedSeq, EventRetargeted, movedPayload{Ticket: w.TicketKey, Kind: w.Kind,
			Target: of.ID, From: dup.ID, MovedSeq: mergedSeq}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// MoveOwn moves dup's own open waits onto of (step 2), each recorded as
// wait.moved with its holder mark, moved_from and moved_seq (R443):
// decision, ticket, actor, role and external waits, and question waits on other tickets' questions. A
// question wait on dup's own question ends with it in step 3; an approval
// wait, one identical to a wait open on of, and one on a project of is part
// of, which of would hold open (ticket.WaitAbove), is cancelled with reason.
// Past of's MaxOpen open waits the merge is refused, the limit named
// (R414); with cycles, a ticket wait that would close a cycle is refused.
func MoveOwn(c *core.Cmd, dup, of *ticket.Ref, mergedSeq int64, reason string, cycles bool) (moved, cancelled int, err error) {
	open, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.state = 'open' ORDER BY w.created_seq",
		c.WS, dup.ID)
	if err != nil {
		return 0, 0, err
	}
	var move, drop []Wait
	for _, w := range open {
		if w.Kind == KindQuestion {
			var on string
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT ticket_id FROM entry WHERE workspace_id = ? AND id = ?", c.WS, w.Target).Scan(&on); err != nil {
				return 0, 0, err
			}
			if on == dup.ID {
				continue
			}
		}
		if w.Kind == KindApproval {
			drop = append(drop, w)
			continue
		}
		same, err := identical(c.Ctx, c.Q, c.WS, of.ID, w.Kind, w.Target, w.Condition)
		if err != nil {
			return 0, 0, err
		}
		if same != nil {
			drop = append(drop, w)
			continue
		}
		if w.Kind == KindTicket {
			if p, err := ticket.WaitAbove(c, of, w.Target); err != nil {
				return 0, 0, err
			} else if p != nil {
				drop = append(drop, w)
				continue
			}
		}
		move = append(move, w)
	}
	n, err := openCount(c.Ctx, c.Q, c.WS, of.ID)
	if err != nil {
		return 0, 0, err
	}
	if n+len(move) > MaxOpen {
		return 0, 0, problem.TooManyWaits(fmt.Sprintf("Merging %s into %s would give %s %d open waits (%d of its own, %d moved), past the %d a ticket may have.",
			dup.Key, of.Key, of.Key, n+len(move), n, len(move), MaxOpen))
	}
	if err := cancelAll(c, drop, reason); err != nil {
		return 0, 0, err
	}
	for i := range move {
		w := &move[i]
		if cycles && w.Kind == KindTicket {
			if p, err := cyclePath(c, of, w.Target); err != nil {
				return 0, 0, err
			} else if p != nil {
				p.Detail = fmt.Sprintf("Merging %s into %s moves its wait %s onto %s: %s", dup.Key, of.Key, w.ID, of.Key, p.Detail)
				return 0, 0, p
			}
		}
		if err := shift(c, w, of.ID, w.Target, dup.ID, mergedSeq, EventMoved, movedPayload{Ticket: of.Key, Kind: w.Kind, Target: w.Target,
			From: dup.ID, MovedSeq: mergedSeq}); err != nil {
			return 0, 0, err
		}
	}
	return len(move), len(drop), nil
}

// marks are a wait's two marks (R443), one per axis it moves on, each
// with the event that sets it and its columns: the holder mark, set by a
// merge of the ticket that waits (step 2's move), and the target mark, set
// by a merge of the ticket it waits on (step 1's retarget).
var marks = []struct{ typ, from, seq string }{
	{EventMoved, "moved_from", "moved_seq"},
	{EventRetargeted, "retargeted_from", "retargeted_seq"},
}

// markOf is the columns of the mark event typ sets.
func markOf(typ string) (from, seq string) {
	for _, m := range marks {
		if m.typ == typ {
			return m.from, m.seq
		}
	}
	panic("wait: no mark for " + typ)
}

// shift records a wait's retarget or move and writes its row: its ticket
// and target as they now stand, and the mark of typ's axis (R443) set on
// a merge (seq above 0) and cleared on the unmerge's return, the other
// axis's mark left as it is; then it raises the ticket's updated_seq. A
// merge carries a wait whose mark on typ's axis is live on and leaves
// that mark, recording the carry (R438).
func shift(c *core.Cmd, w *Wait, ticketID, target, movedFrom string, seq int64, typ string, pl movedPayload) error {
	ids := []string{ticketID}
	if ticketID != w.TicketID {
		ids = append(ids, w.TicketID)
	}
	fromCol, seqCol := markOf(typ)
	var from, ms any
	if seq > 0 {
		from, ms = movedFrom, seq
		var markFrom string
		var markSeq int64
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE("+fromCol+", ''), COALESCE("+seqCol+", 0) FROM wait WHERE workspace_id = ? AND id = ?",
			c.WS, w.ID).Scan(&markFrom, &markSeq); err != nil {
			return err
		}
		if live, err := ticket.MarkLive(c, markFrom, markSeq); err != nil {
			return err
		} else if live {
			from, ms = markFrom, markSeq
			pl.MovedSeq, pl.CarriedSeq = markSeq, seq
		}
	}
	at, err := c.Emit(core.EventIn{Type: typ, ObjectType: ObjectType, ObjectID: w.ID, VersionAfter: w.Version + 1, TicketIDs: ids,
		Payload: pl, Audience: owedTo(w)})
	if err != nil {
		return err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE wait SET ticket_id = ?, target = ?, `+fromCol+` = ?, `+seqCol+` = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = 'open' AND version = ?`,
		ticketID, target, from, ms, c.Now, c.Actor.ID, c.WS, w.ID, w.Version)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("wait %s: the conditional update changed %d rows under the lock", w.ID, n)
	}
	w.TicketID, w.Target, w.Version = ticketID, target, w.Version+1
	for _, id := range ids {
		if err := ticket.Touch(c, id, at, false); err != nil {
			return err
		}
	}
	return nil
}

// Unmerge returns what a merge of dup into of moved (find-step plan,
// section 5): the waits bearing its mark, wherever they now are, still
// open and changed by nothing but merges and unmerges since leftSeq, the
// merge's move into duplicate (R438), go back along the axis the merge
// moved them on (R443). Those with its holder mark move back to dup, and
// those with its target mark retarget back onto dup, but one whose waiter
// waits on dup again, which is cancelled ReasonUnmerged. One with its
// target mark that of's close has satisfied since, changed by nothing
// else, opens again, as wait.reopened ReasonUnmerged, which names its
// waiter and so reaches the waiter's people, and retargets back onto dup:
// dup's own work is not done (R455); not when its waiter is closed or
// waits on dup again. One with its holder mark that of's close has
// cancelled since ("ticket closed"), changed by nothing else, opens again
// likewise and moves back to dup (R458); not when dup waits on the same
// again, nor when of, reopened since, does, which the note then lists.
// dup, the waiter, is open: the unmerge is its move into an open state.
// Those its own wait.cancelled events cancelled, dup's
// and of's own and the ticket waits on dup, open again, as wait.reopened,
// but for approval waits, whose state the unmerge left. A ticket wait that
// would close a cycle refuses the unmerge with its path. It returns how
// many it returned and reopened. back and reopen choose the halves, each
// under its own guard in the merge package.
func Unmerge(c *core.Cmd, dup, of *ticket.Ref, mergedSeq, leftSeq int64, back, reopen bool) (returned, reopened int, err error) {
	// toReturn is a wait the merge marked, with the event of its mark's
	// axis: wait.moved for the holder mark, wait.retargeted for the target
	// mark.
	type toReturn struct {
		w   Wait
		typ string
	}
	var moved []toReturn
	var satisfied, closed []Wait
	if back {
		for _, m := range marks {
			got, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w."+m.from+" = ? AND w."+m.seq+
				" = ? AND w.state = 'open' ORDER BY w.created_seq", c.WS, dup.ID, mergedSeq)
			if err != nil {
				return 0, 0, err
			}
			for _, w := range got {
				if same, err := unchangedSince(c, w.ID, leftSeq, 0, false); err != nil {
					return 0, 0, err
				} else if same {
					moved = append(moved, toReturn{w, m.typ})
				}
			}
		}
		// The waits it retargeted onto of that an event of of's, its
		// close, has satisfied since (R455).
		got, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` JOIN event e ON e.workspace_id = w.workspace_id AND e.seq = w.satisfied_by_seq
			WHERE w.workspace_id = ? AND w.retargeted_from = ? AND w.retargeted_seq = ? AND w.state = 'satisfied' AND w.target = ?
			AND e.object_id = ? AND e.seq > ? ORDER BY w.created_seq`, c.WS, dup.ID, mergedSeq, of.ID, of.ID, leftSeq)
		if err != nil {
			return 0, 0, err
		}
		for _, w := range got {
			if same, err := unchangedSince(c, w.ID, leftSeq, w.SatisfiedBySeq, false); err != nil {
				return 0, 0, err
			} else if same {
				satisfied = append(satisfied, w)
			}
		}
		// dup's own waits it moved onto of that of's close has cancelled
		// since (R458).
		got, err = list(c.Ctx, c.Q, "SELECT "+columns+from+` WHERE w.workspace_id = ? AND w.moved_from = ? AND w.moved_seq = ?
			AND w.state = 'cancelled' AND w.cancel_reason = ? AND w.ticket_id = ? ORDER BY w.created_seq`,
			c.WS, dup.ID, mergedSeq, ReasonTicketClosed, of.ID)
		if err != nil {
			return 0, 0, err
		}
		for _, w := range got {
			if same, err := unchangedSince(c, w.ID, leftSeq, 0, true); err != nil {
				return 0, 0, err
			} else if same {
				closed = append(closed, w)
			}
		}
	}
	for i := range moved {
		w := &moved[i].w
		if moved[i].typ == EventMoved {
			if w.Kind == KindTicket {
				if p, err := cyclePath(c, dup, w.Target); err != nil {
					return 0, 0, err
				} else if p != nil {
					return 0, 0, p
				}
			}
			err = shift(c, w, dup.ID, w.Target, "", 0, EventMoved, movedPayload{Ticket: dup.Key, Kind: w.Kind, Target: w.Target, From: w.TicketID})
		} else {
			// A waiter that waits on dup again keeps that wait, and this
			// one is cancelled "unmerged" (R437).
			if same, err := identical(c.Ctx, c.Q, c.WS, w.TicketID, w.Kind, dup.ID, w.Condition); err != nil {
				return 0, 0, err
			} else if same != nil {
				if err := cancelAll(c, []Wait{*w}, ReasonUnmerged); err != nil {
					return 0, 0, err
				}
				continue
			}
			if p, err := cyclePath(c, &ticket.Ref{ID: w.TicketID, Key: w.TicketKey, WS: c.WS}, dup.ID); err != nil {
				return 0, 0, err
			} else if p != nil {
				return 0, 0, p
			}
			err = shift(c, w, w.TicketID, dup.ID, "", 0, EventRetargeted, movedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: dup.ID, From: w.Target})
		}
		if err != nil {
			return 0, 0, err
		}
	}
	returned = len(moved)
	if len(satisfied) > 0 {
		cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
		if err != nil {
			return 0, 0, err
		}
		for i := range satisfied {
			w := &satisfied[i]
			var typ, state string
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT type, state FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, w.TicketID).Scan(&typ, &state); err != nil {
				return 0, 0, err
			}
			if !isOpen(cfg, typ, state) {
				continue
			}
			if same, err := identical(c.Ctx, c.Q, c.WS, w.TicketID, w.Kind, dup.ID, w.Condition); err != nil {
				return 0, 0, err
			} else if same != nil {
				continue
			}
			if p, err := cyclePath(c, &ticket.Ref{ID: w.TicketID, Key: w.TicketKey, WS: c.WS}, dup.ID); err != nil {
				return 0, 0, err
			} else if p != nil {
				return 0, 0, p
			}
			if err := reopenOne(c, w, ReasonUnmerged); err != nil {
				return 0, 0, err
			}
			if err := shift(c, w, w.TicketID, dup.ID, "", 0, EventRetargeted, movedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: dup.ID, From: w.Target}); err != nil {
				return 0, 0, err
			}
			returned++
		}
	}
	for i := range closed {
		w := &closed[i]
		skip := false
		for _, on := range []string{dup.ID, of.ID} {
			if same, err := identical(c.Ctx, c.Q, c.WS, on, w.Kind, w.Target, w.Condition); err != nil {
				return 0, 0, err
			} else if same != nil {
				skip = true
			}
		}
		if skip {
			continue
		}
		if w.Kind == KindTicket {
			if p, err := cyclePath(c, dup, w.Target); err != nil {
				return 0, 0, err
			} else if p != nil {
				return 0, 0, p
			}
		}
		if err := reopenCancelled(c, w); err != nil {
			return 0, 0, err
		}
		if err := shift(c, w, dup.ID, w.Target, "", 0, EventMoved, movedPayload{Ticket: dup.Key, Kind: w.Kind, Target: w.Target, From: w.TicketID}); err != nil {
			return 0, 0, err
		}
		returned++
	}
	if !reopen {
		return returned, 0, nil
	}
	cancelled, err := list(c.Ctx, c.Q, "SELECT "+columns+from+` JOIN event e ON e.workspace_id = w.workspace_id AND e.object_type = 'wait'
		AND e.object_id = w.id AND e.type || '' = ? AND e.version_after = w.version WHERE w.workspace_id = ? AND w.state = 'cancelled'
		AND w.kind <> ? AND e.seq >= ? AND e.seq <= ? AND (w.ticket_id IN (?, ?) OR w.kind = ? AND w.target = ?) ORDER BY e.seq`,
		EventCancelled, c.WS, KindApproval, mergedSeq, leftSeq, dup.ID, of.ID, KindTicket, dup.ID)
	if err != nil {
		return 0, 0, err
	}
	for i := range cancelled {
		w := &cancelled[i]
		if same, err := identical(c.Ctx, c.Q, c.WS, w.TicketID, w.Kind, w.Target, w.Condition); err != nil {
			return 0, 0, err
		} else if same != nil {
			continue
		}
		if w.Kind == KindTicket {
			if p, err := cyclePath(c, &ticket.Ref{ID: w.TicketID, Key: w.TicketKey, WS: c.WS}, w.Target); err != nil {
				return 0, 0, err
			} else if p != nil {
				return 0, 0, p
			}
		}
		if err := reopenCancelled(c, w); err != nil {
			return 0, 0, err
		}
		reopened++
	}
	return returned, reopened, nil
}

// unchangedSince reports whether nothing but merges and unmerges has
// changed wait id since leftSeq (R438): its moves don't count, nor a
// merge's cancel that its unmerge reopened (wait.reopened, reason
// ReasonUnmerged, as an unmerge records it), nor, with closedBy above 0,
// its satisfaction by the event closedBy, of's close (R455). With closed,
// its last event is its cancel by its ticket's close, "ticket closed"
// (R458).
func unchangedSince(c *core.Cmd, id string, leftSeq, closedBy int64, closed bool) (bool, error) {
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT type, payload FROM event WHERE workspace_id = ? AND object_type = ? AND object_id = ? AND seq > ? ORDER BY seq",
		c.WS, ObjectType, id, leftSeq)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	cancelled, reason := false, ""
	for rows.Next() {
		var typ, payload string
		if err := rows.Scan(&typ, &payload); err != nil {
			return false, err
		}
		switch typ {
		case EventMoved, EventRetargeted:
		case EventSatisfied:
			var p closedPayload
			if closedBy == 0 || json.Unmarshal([]byte(payload), &p) != nil || p.SatisfiedBySeq != closedBy {
				return false, nil
			}
		case EventCancelled:
			var p closedPayload
			if cancelled || json.Unmarshal([]byte(payload), &p) != nil {
				return false, nil
			}
			cancelled, reason = true, p.Reason
		case EventReopened:
			var p closedPayload
			if !cancelled || json.Unmarshal([]byte(payload), &p) != nil || p.Reason != ReasonUnmerged {
				return false, nil
			}
			cancelled = false
		default:
			return false, nil
		}
	}
	if closed {
		return cancelled && reason == ReasonTicketClosed, rows.Err()
	}
	return !cancelled, rows.Err()
}

// reopenCancelled moves a wait a merge cancelled back to open, recording
// wait.reopened, and raises its ticket's updated_seq.
func reopenCancelled(c *core.Cmd, w *Wait) error {
	pl := closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, Reason: ReasonUnmerged}
	seq, err := c.Emit(core.EventIn{Type: EventReopened, ObjectType: ObjectType, ObjectID: w.ID, VersionAfter: w.Version + 1,
		TicketIDs: []string{w.TicketID}, Payload: pl, Audience: withParties(nil, w)})
	if err != nil {
		return err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE wait SET state = 'open', satisfied_by_seq = NULL, cancel_reason = NULL, closed_at = NULL,
		closed_by = NULL, version = version + 1, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = 'cancelled' AND version = ?`,
		c.Now, c.Actor.ID, c.WS, w.ID, w.Version)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("wait %s: the conditional update changed %d rows under the lock", w.ID, n)
	}
	w.State, w.CancelReason, w.Version = StateOpen, "", w.Version+1
	return ticket.Touch(c, w.TicketID, seq, false)
}
