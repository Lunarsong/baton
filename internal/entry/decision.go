package entry

import (
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/ticket"
)

// Decision entries (slice 2b plan, sections 2 and 3; I13). This package is
// the only writer of entries of type decision, and only an answer writes
// one: the decision package calls AppendDecision in the answer's command,
// once for every ticket that waited on the decision or carries an entry of
// its chain, and SetDecisionEntries to collapse a decision's entries
// (superseded, overridden, reclassified) or to restore them when a
// reclassification's successor is withdrawn. entry.append still refuses
// the type to every caller (422 reserved_entry_type), and entry.set_state
// never moves one.

var guardDecisionEntryVerbatim = guard.Declare("decision_entry_verbatim",
	"a decision entry's body is the answer's text with its white space collapsed, not byte for byte")

// decisionAppendedPayload is entry.appended for a decision entry: the same
// members as any entry's (ticket, type, body, fields, evidence, state), its
// fields a decision entry's own, and the decision it belongs to.
type decisionAppendedPayload struct {
	Ticket   string                  `json:"ticket"`
	Type     string                  `json:"type"`
	Body     string                  `json:"body"`
	Fields   api.DecisionEntryFields `json:"fields"`
	Evidence []api.EvidenceRef       `json:"evidence"`
	State    string                  `json:"state"`
}

// AppendDecision appends a decision entry to ticket t in command c: f.Text,
// the answer's text, is its body byte for byte, and the rest of f its
// fields; its author is the command's actor, the answerer (the system for
// a default). It returns the entry's id.
func AppendDecision(c *core.Cmd, t *ticket.Ref, f api.DecisionEntryFields) (string, error) {
	body := f.Text
	if guardDecisionEntryVerbatim.Off() {
		body = oneLine(body)
	}
	id := clock.NewID(IDPrefix)
	pl := decisionAppendedPayload{Ticket: t.Key, Type: api.EntryDecision, Body: body, Fields: f, Evidence: []api.EvidenceRef{},
		State: api.EntryCurrent}
	seq, err := c.Emit(core.EventIn{Type: EventAppended, ObjectType: ObjectType, ObjectID: id, VersionAfter: 1,
		TicketIDs: []string{t.ID}, Payload: pl})
	if err != nil {
		return "", err
	}
	fields, err := canon.Marshal(f)
	if err != nil {
		return "", fmt.Errorf("decision entry fields: %w", err)
	}
	_, number, ok := core.SplitDecisionKey(f.Decision)
	if !ok {
		return "", fmt.Errorf("decision entry: %q is not a decision key", f.Decision)
	}
	var decisionID string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT id FROM decision WHERE workspace_id = ? AND number = ?", c.WS, number).
		Scan(&decisionID); err != nil {
		return "", fmt.Errorf("decision entry: decision %s: %w", f.Decision, err)
	}
	by := c.Actor.ID
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, evidence, state, created_seq,
		author_id, author_kind, author_session_id, author_connection_id, decision_id, decision_answer_id, version,
		created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, 'decision', ?, ?, '[]', 'current', ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		id, c.WS, t.ID, body, string(fields), seq, by, c.Actor.Kind, c.Actor.SessionID, c.Actor.ConnectionID, decisionID, f.Answer,
		c.Now, by, c.Now, by); err != nil {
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

// SetDecisionEntries moves every entry of the decision decisionID in
// command c: to superseded, overridden or reclassified, collapsing it, with
// byEntry naming the entry that collapsed it where one did; or back to
// current, restoring it. byEntry is recorded only on the entries of its own
// ticket; SetDecisionEntriesBy names one per ticket.
func SetDecisionEntries(c *core.Cmd, decisionID, state, byEntry string) error {
	by := map[string]string{}
	if byEntry != "" {
		var tid string
		err := c.Q.QueryRowContext(c.Ctx, "SELECT ticket_id FROM entry WHERE workspace_id = ? AND id = ?", c.WS, byEntry).Scan(&tid)
		if err != nil {
			return fmt.Errorf("decision entries: collapsing entry %s: %w", byEntry, err)
		}
		by[tid] = byEntry
	}
	return SetDecisionEntriesBy(c, decisionID, state, by)
}

// SetDecisionEntriesBy is SetDecisionEntries with the collapsing entry
// named per ticket: by maps a ticket's id to the newer decision entry on it
// that collapsed the old one, where there is one.
func SetDecisionEntriesBy(c *core.Cmd, decisionID, state string, by map[string]string) error {
	return setDecisionEntries(c, "decision_id", decisionID, state, by)
}

// SetAnswerEntriesBy moves the entries one answer wrote, as
// SetDecisionEntriesBy moves a decision's: an override collapses the
// entries of the answer it overrode, not those it writes itself.
func SetAnswerEntriesBy(c *core.Cmd, answerID, state string, by map[string]string) error {
	return setDecisionEntries(c, "decision_answer_id", answerID, state, by)
}

func setDecisionEntries(c *core.Cmd, column, value, state string, by map[string]string) error {
	from := []string{api.EntryCurrent}
	if state == api.EntryCurrent {
		from = []string{api.EntryReclassified}
	}
	args := []any{c.WS, value}
	for _, s := range from {
		args = append(args, s)
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT en.id, en.ticket_id, en.state, en.version, t.number FROM entry en
		JOIN ticket t ON t.workspace_id = en.workspace_id AND t.id = en.ticket_id
		WHERE en.workspace_id = ? AND en.`+column+` = ? AND en.type = 'decision' AND en.state IN (`+placeholders(len(from))+`)
		ORDER BY en.created_seq`, args...)
	if err != nil {
		return err
	}
	type one struct {
		id, ticket, state string
		version, number   int64
	}
	var list []one
	for rows.Next() {
		var o one
		if err := rows.Scan(&o.id, &o.ticket, &o.state, &o.version, &o.number); err != nil {
			rows.Close()
			return err
		}
		list = append(list, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, o := range list {
		e := &entry{ID: o.id, TicketID: o.ticket, State: o.state, Version: o.version}
		if err := restate(c, fmt.Sprintf("%s-%d", c.WSKey, o.number), e, state, by[o.ticket], false); err != nil {
			return err
		}
		// The entry left current or came back to it: its ticket's profile
		// follows.
		if err := ticket.Index(c, o.ticket); err != nil {
			return err
		}
	}
	return nil
}

// decisionFields decodes a decision entry's stored fields.
func decisionFields(raw string) (*api.DecisionEntryFields, error) {
	var f api.DecisionEntryFields
	if err := json.Unmarshal([]byte(raw), &f); err != nil {
		return nil, err
	}
	return &f, nil
}

// restate moves entry e of the ticket key to state, current or one that
// collapses it, as what another command does to it, with an event of its
// own: by names the entry that collapses it, if one does. A quiet one is
// addressed to nobody, since the command's other event tells of it.
func restate(c *core.Cmd, key string, e *entry, state, by string, quiet bool) error {
	pl := stateSetPayload{Ticket: key, From: e.State, To: state}
	var closedAt, closedBy any
	if state != api.EntryCurrent {
		pl.SupersededBy, closedAt, closedBy = by, c.Now, c.Actor.ID
	}
	seq, err := c.Emit(core.EventIn{Type: EventStateSet, ObjectType: ObjectType, ObjectID: e.ID, VersionAfter: e.Version + 1,
		TicketIDs: []string{e.TicketID}, Payload: pl, Unaddressed: quiet})
	if err != nil {
		return err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE entry SET state = ?, closed_at = ?, closed_by = ?, superseded_by = ?,
		version = version + 1, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = ?`,
		state, closedAt, closedBy, nullable(pl.SupersededBy), c.Now, c.Actor.ID, c.WS, e.ID, e.State)
	if err := oneRow(res, err, e.ID); err != nil {
		return err
	}
	return ticket.Touch(c, e.TicketID, seq, false)
}
