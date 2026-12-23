package check

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/store"
)

var guardEntryBodyAudit = guard.Declare("entry_body_audit",
	"the audit does not compare entry bodies and fields with their entry.appended payloads, so an edited body goes unseen")

// GroupInsertOnly is the group of E7's insert-only checks.
const GroupInsertOnly = "insert_only"

// VerifyEntries is E7's insert-only check for entries (slice 2a plan,
// section 3): every entry's type, body and fields are byte-identical to
// the entry.appended event that created it, unless that event carries the
// redaction marker; and of them only an answer carries as_coordinator,
// since the Dashboard finds coordinators' acts among entries by the
// answers alone. It reads the entry table itself, so internal/check
// imports no feature package; the fields are compared as canonical JSON,
// as the entry package stores them.
func VerifyEntries(ctx context.Context, q store.Queryer) error {
	if guardEntryBodyAudit.Off() {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT en.id, en.type, en.body, en.fields, COALESCE(ev.type, ''), COALESCE(ev.object_id, ''),
		COALESCE(ev.payload, ''), COALESCE(ev.redacted, 0)
		FROM entry en LEFT JOIN event ev ON ev.workspace_id = en.workspace_id AND ev.seq = en.created_seq ORDER BY en.workspace_id, en.created_seq`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, typ, body, fields, evType, object, payload string
		var redacted int64
		if err := rows.Scan(&id, &typ, &body, &fields, &evType, &object, &payload, &redacted); err != nil {
			return err
		}
		// handoff.written creates handoff.write's hand-off, with
		// entry.appended's payload (slice 2d, CT2D-G8); review.submitted
		// creates review.submit's review entry, whose fields are its
		// verdict (slice 3) and the revision it reviewed (BAT-249).
		if (evType != "entry.appended" && evType != "handoff.written" && evType != "review.submitted") || object != id {
			return fmt.Errorf("entry %s: its created_seq names no entry.appended, handoff.written or review.submitted event for it", id)
		}
		if redacted == 1 {
			continue
		}
		var p struct {
			Type    string          `json:"type"`
			Body    string          `json:"body"`
			Fields  json.RawMessage `json:"fields"`
			Verdict string          `json:"verdict"`
			// ReviewedRevision is a review's head_revision when written
			// (BAT-249), in its fields when set.
			ReviewedRevision string `json:"reviewed_revision"`
			AsCoordinator    bool   `json:"as_coordinator"`
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			return fmt.Errorf("entry %s: entry.appended payload: %w", id, err)
		}
		if evType == "review.submitted" {
			f := map[string]string{"verdict": p.Verdict}
			if p.ReviewedRevision != "" {
				f["reviewed_revision"] = p.ReviewedRevision
			}
			p.Fields, _ = json.Marshal(f)
		}
		v, err := canon.Decode(p.Fields)
		if err != nil {
			return fmt.Errorf("entry %s: entry.appended fields: %w", id, err)
		}
		want, err := canon.Marshal(v)
		if err != nil {
			return fmt.Errorf("entry %s: entry.appended fields: %w", id, err)
		}
		switch {
		case p.Type != typ:
			return fmt.Errorf("entry %s: its type is %q, its entry.appended says %q (E7)", id, typ, p.Type)
		case p.Body != body:
			return fmt.Errorf("entry %s: its body differs from its entry.appended payload (E7)", id)
		case string(want) != fields:
			return fmt.Errorf("entry %s: its fields differ from its entry.appended payload (E7)", id)
		case p.AsCoordinator && typ != "answer":
			return fmt.Errorf("entry %s: a %s marked as_coordinator, which only an answer may be: the Dashboard leaves its act out", id, typ)
		}
	}
	return rows.Err()
}
