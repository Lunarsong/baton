package entry

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// What a merge needs of a ticket's entries (find-step plan, section 5;
// R428): its open questions closed with a reason, listed with their
// addressees for the merge's note, and that note.

// noteMax is a note body's limit, entry.append's 16,384 bytes.
const noteMax = 16384

// ClosedQuestion is a question CloseQuestionsWith closed: its id, and its
// addressee where it has one.
type ClosedQuestion struct {
	ID, Addressee string
}

// CloseQuestionsWith closes ticket t's open questions with reason ("merged
// into PA-42"), each by an entry.state_set naming it, with every wait on
// them (R209), as a close with the ticket does; the reopening move out of
// a state t enters later opens none of them. It returns them, oldest
// first.
func CloseQuestionsWith(c *core.Cmd, t *ticket.Ref, reason string) ([]ClosedQuestion, error) {
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT id, COALESCE(addressee, '') FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = ?
		AND state = ? ORDER BY created_seq`, c.WS, t.ID, api.EntryQuestion, api.EntryOpen)
	if err != nil {
		return nil, err
	}
	var out []ClosedQuestion
	for rows.Next() {
		var q ClosedQuestion
		if err := rows.Scan(&q.ID, &q.Addressee); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return nil, err
	}
	// The close's reason is the state a close with the ticket names; a
	// merge is no move, so it records no closed_seq.
	with := *t
	with.State, with.Category, with.StateEnteredSeq = reason, workflow.CategoryClosed, 0
	if err := (source{}).CloseQuestions(c, &with, false); err != nil {
		return nil, err
	}
	return out, nil
}

// AppendNote appends a note to ticket t as the command's actor, recorded
// as entry.appended, its body cut to entry.append's limit, and returns its
// id.
func AppendNote(c *core.Cmd, t *ticket.Ref, body string, fields api.EntryFields) (string, error) {
	body, _ = core.CutText(body, noteMax)
	id := clock.NewID(IDPrefix)
	pl := appendedPayload{Ticket: t.Key, Type: api.EntryNote, Body: body, Fields: fields, Evidence: []api.EvidenceRef{}, State: api.EntryCurrent}
	seq, err := c.Emit(core.EventIn{Type: EventAppended, ObjectType: ObjectType, ObjectID: id, VersionAfter: 1, TicketIDs: []string{t.ID}, Payload: pl})
	if err != nil {
		return "", err
	}
	raw, err := canon.Marshal(fields)
	if err != nil {
		return "", fmt.Errorf("entry fields: %w", err)
	}
	by := c.Actor.ID
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, evidence, addressee, target_entry_id,
		state, created_seq, author_id, author_kind, author_session_id, author_connection_id, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, '[]', ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		id, c.WS, t.ID, api.EntryNote, body, string(raw), nullable(fields.Addressee), nullable(fields.Target), api.EntryCurrent, seq, by,
		c.Actor.Kind, c.Actor.SessionID, c.Actor.ConnectionID, c.Now, by, c.Now, by); err != nil {
		return "", err
	}
	if err := ticket.CopyText(c, ticket.TextEntry, t.ID, id); err != nil {
		return "", err
	}
	if err := ticket.Touch(c, t.ID, seq, false); err != nil {
		return "", err
	}
	// A current entry is in its ticket's profile.
	return id, ticket.Index(c, t.ID)
}
