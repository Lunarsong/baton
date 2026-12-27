package entry

import (
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Automatic assignment's request (BAT-225, step 2): the question
// ticket.create's assign auto asks the workspace's assign.unsure_to role
// when the board is not sure, and its withdrawal once someone is assigned.

var guardAssignRequestOnly = guard.Declare("assign_request_only",
	"assigning a ticket withdraws an open question its record names that is not marked assign_request")

// AppendRequest fills ticket's request seam (ticket.RequestAsking): an
// open question on ticket t to role to, asked by the command's actor,
// marked assign_request, recorded as entry.appended and addressed to the
// role. It returns its id.
func (source) AppendRequest(c *core.Cmd, t *ticket.Ref, body, to string) (string, error) {
	id := clock.NewID(IDPrefix)
	fields := api.EntryFields{Addressee: to, AssignRequest: true}
	aud, err := partyOf(c, to)
	if err != nil {
		return "", err
	}
	pl := appendedPayload{Ticket: t.Key, Type: api.EntryQuestion, Body: body, Fields: fields, Evidence: []api.EvidenceRef{}, State: api.EntryOpen}
	seq, err := c.Emit(core.EventIn{Type: EventAppended, ObjectType: ObjectType, ObjectID: id, VersionAfter: 1, TicketIDs: []string{t.ID},
		Payload: pl, Audience: aud})
	if err != nil {
		return "", err
	}
	raw, err := canon.Marshal(fields)
	if err != nil {
		return "", fmt.Errorf("entry fields: %w", err)
	}
	by := c.Actor.ID
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, evidence, addressee,
		state, created_seq, author_id, author_kind, author_session_id, author_connection_id, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, '[]', ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		id, c.WS, t.ID, api.EntryQuestion, body, string(raw), to, api.EntryOpen, seq, by,
		c.Actor.Kind, c.Actor.SessionID, c.Actor.ConnectionID, c.Now, by, c.Now, by); err != nil {
		return "", err
	}
	if err := ticket.CopyText(c, ticket.TextEntry, t.ID, id); err != nil {
		return "", err
	}
	if err := ticket.Touch(c, t.ID, seq, false); err != nil {
		return "", err
	}
	return id, ticket.Index(c, t.ID)
}

// WithdrawRequest fills ticket's request seam: question id on ticket t,
// while open and marked assign_request, moves to withdrawn with reason by
// an entry.state_set, as its author's withdrawal does, and its waits are
// cancelled. Anything else is left as it is; withdrawn says whether it
// moved.
func (source) WithdrawRequest(c *core.Cmd, t *ticket.Ref, id, reason string) (withdrawn bool, err error) {
	var typ, state, raw string
	var version int64
	err = c.Q.QueryRowContext(c.Ctx, `SELECT type, state, fields, version FROM entry WHERE workspace_id = ? AND ticket_id = ? AND id = ?`,
		c.WS, t.ID, id).Scan(&typ, &state, &raw, &version)
	if store.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var f api.EntryFields
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		return false, fmt.Errorf("entry %s fields: %w", id, err)
	}
	if typ != api.EntryQuestion || state != api.EntryOpen || (!f.AssignRequest && !guardAssignRequestOnly.Off()) {
		return false, nil
	}
	next := version + 1
	pl := stateSetPayload{Ticket: t.Key, From: api.EntryOpen, To: api.EntryWithdrawn, Reason: reason}
	seq, err := c.Emit(core.EventIn{Type: EventStateSet, ObjectType: ObjectType, ObjectID: id, VersionAfter: next,
		TicketIDs: []string{t.ID}, Payload: pl})
	if err != nil {
		return false, err
	}
	by := c.Actor.ID
	r, err := c.Q.ExecContext(c.Ctx, `UPDATE entry SET state = ?, reason = ?, closed_at = ?, closed_by = ?, version = ?, updated_at = ?,
		updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
		api.EntryWithdrawn, reason, c.Now, by, next, c.Now, by, c.WS, id, version)
	if err := oneRow(r, err, id); err != nil {
		return false, err
	}
	if err := ticket.Touch(c, t.ID, seq, false); err != nil {
		return false, err
	}
	if err := ticket.Index(c, t.ID); err != nil {
		return false, err
	}
	return true, questionMoved(c, id, api.EntryWithdrawn, seq)
}
