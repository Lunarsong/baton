package entry

import (
	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// CloseQuestions closes a ticket's open questions with it, in a move into
// a done or closed state: each moves to closed by an entry.state_set that
// records the move's event as closed_seq and the state it entered as its
// reason, and leaves Waiting on you; the waits on it close with it. With reopen, a move out of that state
// opens again exactly the questions that move closed, as CloseItems
// restores the items (R209, BAT-54): those whose closing entry.state_set
// came after the ref's LeftSeq, the move into the state it leaves, since
// only that move closed a question while the ticket was there. The seq is
// read from the event's row, not its payload, which a redaction may have
// made the marker (BAT-149), so the entry row keeps no column for it.
func (source) CloseQuestions(c *core.Cmd, t *ticket.Ref, reopen bool) error {
	if guardQuestionCloseWithTicket.Off() {
		return nil
	}
	from, to := api.EntryOpen, api.EntryClosed
	if reopen {
		from, to = api.EntryClosed, api.EntryOpen
	}
	questions, err := questionsIn(c, t.ID, from)
	if err != nil {
		return err
	}
	for _, e := range questions {
		if reopen {
			seq, err := closingSeq(c, e.ID)
			if err != nil {
				return err
			}
			if seq <= t.LeftSeq {
				continue
			}
		}
		next := e.Version + 1
		pl := stateSetPayload{Ticket: t.Key, From: from, To: to}
		var closedAt, closedBy any
		var audience []string
		if reopen {
			if audience, err = reopenedAudience(c, e, &pl); err != nil {
				return err
			}
		} else {
			// Its reason is the state the move entered, which the
			// collapsed line names.
			pl.ClosedSeq, pl.Reason = t.StateEnteredSeq, t.State
			closedAt, closedBy = c.Now, c.Actor.ID
		}
		seq, err := c.Emit(core.EventIn{Type: EventStateSet, ObjectType: ObjectType, ObjectID: e.ID, VersionAfter: next,
			TicketIDs: []string{t.ID}, Payload: pl, Audience: audience})
		if err != nil {
			return err
		}
		r, err := c.Q.ExecContext(c.Ctx, `UPDATE entry SET state = ?, reason = ?, closed_at = ?, closed_by = ?, version = ?, updated_at = ?,
			updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
			to, nullable(pl.Reason), closedAt, closedBy, next, c.Now, c.Actor.ID, c.WS, e.ID, e.Version)
		if err := oneRow(r, err, e.ID); err != nil {
			return err
		}
		if err := ticket.Touch(c, t.ID, seq, false); err != nil {
			return err
		}
		// Its waits close with it, and open again with it (R209). The
		// ticket's own close then cancels none of them.
		if reopen {
			err = wait.ReopenWith(c, wait.KindQuestion, e.ID, ReasonQuestionClosed, t.LeftSeq)
		} else {
			err = wait.CloseWith(c, wait.KindQuestion, e.ID, ReasonQuestionClosed)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// questionsIn reads a ticket's questions in state, oldest first.
func questionsIn(c *core.Cmd, ticketID, state string) ([]*entry, error) {
	rows, err := c.Q.QueryContext(c.Ctx, "SELECT "+metaColumns+` FROM entry en WHERE en.workspace_id = ? AND en.ticket_id = ? AND en.type = ? AND en.state = ?
		ORDER BY en.created_seq + 0`, c.WS, ticketID, api.EntryQuestion, state)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*entry
	for rows.Next() {
		e, err := scanMeta(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// closingSeq is the seq of a closed question's last entry.state_set, the
// one that closed it, read from the event's row; 0 when it has none.
func closingSeq(c *core.Cmd, id string) (int64, error) {
	var seq int64
	err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_id = ? AND type || '' = ?`,
		c.WS, id, EventStateSet).Scan(&seq)
	return seq, err
}
