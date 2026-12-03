package check

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/canon"
	"baton/internal/guard"
	"baton/internal/store"
)

var (
	guardAnswerAudit = guard.Declare("answer_audit",
		"the audit does not compare decision answers with the events that recorded them, so an answer's words edited in the database go unseen")
	guardDecisionEntryAudit = guard.Declare("decision_entry_audit",
		"the audit does not compare decision entries with their answers, so an entry whose words differ from the answer it records goes unseen (I13)")
)

// AnswerEvents are the events that record a decision answer: an answer
// (of every kind a caller sends), a decision recorded in its recorder's
// words, and a default the deadline job applied (slice 2b plan, sections 2
// and 3). decision_answer.seq names one of them.
var AnswerEvents = map[string]bool{"decision.answered": true, "decision.recorded": true, "decision.defaulted": true}

// answerWords are the parts of an answer stored byte for byte: its id and
// kind, the option it picks and the human's words. A missing value reads
// as empty, as a NULL column does.
type answerWords struct {
	ID, Kind, Option, Text, Comment, Reasoning string
	// Images are its pictures as canonical JSON: an event that carries
	// none, written before answers had pictures, reads as [] (slice 4
	// plan, section 3).
	Images string
}

// canonImages is a list of pictures as canonical JSON, [] when absent.
func canonImages(raw string) string {
	var v any
	if raw == "" || json.Unmarshal([]byte(raw), &v) != nil || v == nil {
		return "[]"
	}
	return string(canon.MustMarshal(v))
}

func (a answerWords) differs(b answerWords) string {
	switch {
	case a.ID != b.ID:
		return "id"
	case a.Kind != b.Kind:
		return "kind"
	case a.Text != b.Text:
		return "text"
	case a.Comment != b.Comment:
		return "comment"
	case a.Reasoning != b.Reasoning:
		return "reasoning"
	case a.Option != b.Option:
		return "option"
	case canonImages(a.Images) != canonImages(b.Images):
		return "images"
	}
	return ""
}

// VerifyDecisionAnswers is E7's insert-only check for decision answers
// (slice 2b plan, section 3): every answer's id, kind, option, text,
// comment and reasoning are byte-identical to the event that recorded it,
// the event at its seq, which must be an answer event of its decision; an
// event that carries the redaction marker is skipped. The event's payload
// holds the answer at its top level, its id as answer, or as the object
// answer for a recorded decision. Like VerifyEntries it reads the tables
// itself, so internal/check imports no feature package.
func VerifyDecisionAnswers(ctx context.Context, q store.Queryer) error {
	if guardAnswerAudit.Off() {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.decision_id, a.kind, COALESCE(a.option_key, ''), COALESCE(a.text, ''),
		COALESCE(a.comment, ''), COALESCE(a.reasoning, ''), a.images, COALESCE(ev.type, ''), COALESCE(ev.object_id, ''), COALESCE(ev.payload, ''),
		COALESCE(ev.redacted, 0)
		FROM decision_answer a LEFT JOIN event ev ON ev.workspace_id = a.workspace_id AND ev.seq = a.seq
		ORDER BY a.workspace_id, a.seq, a.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, decision, evType, object, payload string
		var stored answerWords
		var redacted int64
		if err := rows.Scan(&id, &decision, &stored.Kind, &stored.Option, &stored.Text, &stored.Comment, &stored.Reasoning, &stored.Images,
			&evType, &object, &payload, &redacted); err != nil {
			return err
		}
		stored.ID = id
		if !AnswerEvents[evType] || object != decision {
			return fmt.Errorf("answer %s: its seq names no answer event of its decision (E7)", id)
		}
		if redacted == 1 {
			continue
		}
		recorded, err := payloadAnswer(payload)
		if err != nil {
			return fmt.Errorf("answer %s: %s payload: %w", id, evType, err)
		}
		if part := stored.differs(recorded); part != "" {
			return fmt.Errorf("answer %s: its %s differs from its %s event (E7)", id, part, evType)
		}
	}
	return rows.Err()
}

// payloadAnswer reads an answer event's answer: under answer when that is
// an object (a recorded decision's payload, which also names its kind,
// question and options), otherwise at the payload's top level, where
// answer is its id.
func payloadAnswer(payload string) (answerWords, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &top); err != nil {
		return answerWords{}, err
	}
	fields := top
	if raw, ok := top["answer"]; ok && len(raw) > 0 && raw[0] == '{' {
		fields = nil
		if err := json.Unmarshal(raw, &fields); err != nil {
			return answerWords{}, err
		}
	}
	var a answerWords
	if raw, ok := fields["images"]; ok {
		a.Images = string(raw)
	}
	for _, f := range []struct {
		name string
		to   *string
	}{{"answer", &a.ID}, {"kind", &a.Kind}, {"option", &a.Option}, {"text", &a.Text}, {"comment", &a.Comment},
		{"reasoning", &a.Reasoning}} {
		raw, ok := fields[f.name]
		if !ok || string(raw) == "null" {
			continue
		}
		if err := json.Unmarshal(raw, f.to); err != nil {
			return answerWords{}, fmt.Errorf("%s: %w", f.name, err)
		}
	}
	return a, nil
}

// VerifyDecisionEntries is I13's check: a decision entry comes only from an
// answer, and holds it byte for byte. Every entry of type decision names
// an answer (decision_answer_id) of the decision it names (decision_id);
// its body is the answer's text; and its fields name the answer and hold
// its kind, option, comment and reasoning (slice 2b plan, section 3).
func VerifyDecisionEntries(ctx context.Context, q store.Queryer) error {
	if guardDecisionEntryAudit.Off() {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT en.id, en.body, en.fields, COALESCE(en.decision_id, ''), COALESCE(a.id, ''),
		COALESCE(a.decision_id, ''), COALESCE(a.kind, ''), COALESCE(a.option_key, ''), COALESCE(a.text, ''), COALESCE(a.comment, ''),
		COALESCE(a.reasoning, '')
		FROM entry en LEFT JOIN decision_answer a ON a.workspace_id = en.workspace_id AND a.id = en.decision_answer_id
		WHERE en.type = 'decision' ORDER BY en.workspace_id, en.created_seq, en.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, body, fieldsJSON, decision, answer, answerDecision, kind string
		var stored answerWords
		if err := rows.Scan(&id, &body, &fieldsJSON, &decision, &answer, &answerDecision, &kind, &stored.Option, &stored.Text,
			&stored.Comment, &stored.Reasoning); err != nil {
			return err
		}
		if answer == "" {
			return fmt.Errorf("decision entry %s: it names no answer; only an answer writes a decision entry (I13)", id)
		}
		if decision != answerDecision {
			return fmt.Errorf("decision entry %s: it names a decision its answer %s does not answer (I13)", id, answer)
		}
		var f struct {
			Answer     string `json:"answer"`
			AnswerKind string `json:"answer_kind"`
			Option     string `json:"option"`
			Comment    string `json:"comment"`
			Reasoning  string `json:"reasoning"`
		}
		if err := json.Unmarshal([]byte(fieldsJSON), &f); err != nil {
			return fmt.Errorf("decision entry %s: fields: %w", id, err)
		}
		stored.ID, stored.Kind = answer, kind
		entry := answerWords{ID: f.Answer, Kind: f.AnswerKind, Option: f.Option, Text: body, Comment: f.Comment, Reasoning: f.Reasoning}
		switch part := stored.differs(entry); part {
		case "":
		case "id":
			return fmt.Errorf("decision entry %s: its fields name answer %q, its row %s (I13)", id, f.Answer, answer)
		case "kind":
			return fmt.Errorf("decision entry %s: its answer_kind %q differs from its answer's %q (I13)", id, f.AnswerKind, kind)
		default:
			return fmt.Errorf("decision entry %s: its %s differs from its answer %s's (I13)", id, part, answer)
		}
	}
	return rows.Err()
}
