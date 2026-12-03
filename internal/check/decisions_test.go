package check_test

import (
	"context"
	"strings"
	"testing"

	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The insert-only checks of slice 2b (plan section 3; E7, I13): decision
// answers against the events that recorded them, and decision entries
// against their answers. No operation can edit an answer (06003's triggers
// refuse UPDATE and DELETE), so each forged row is inserted already
// disagreeing, as a write outside execute would leave it. Each world is a
// fresh database at the head, holding the rows the decision package
// writes, in its shape.

var ctx = context.Background()

// The words of the answer the worlds hold: what a normaliser would
// rewrite (a combining mark, CRLF, U+200B, an emoji).
const (
	words   = "A, but list the discount first.\r\nKeep e\u0301 as typed\u200b \U0001F9FE."
	comment = "Check the e\u0301mail receipt\r\ntoo."
)

// decisionWorld is one fresh database with workspace PA, ticket PA-1 and
// decision PA-D1 (d_1), raised at seq 1.
type decisionWorld struct {
	t   *testing.T
	st  *store.Store
	seq int64
}

func newDecisionWorld(t *testing.T, eng store.Engine) *decisionWorld {
	t.Helper()
	w := &decisionWorld{t: t, st: testenv.Open(t, eng, func(o *store.Options) { o.NonDurable = true })}
	w.exec(`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
		VALUES (1, 'PA', 'Project A', '{}', 1, 'system', 1, 'system')`)
	w.exec(`INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, state_entered_at, updated_seq,
		created_at, created_by, updated_at, updated_by) VALUES ('t_1', 1, 1, 'task', 'Checkout totals', 'ready', 'normal', 1, 1,
		1, 'system', 1, 'system')`)
	w.event("decision.raised", "d_1", map[string]any{"question": "Discount or gift card first?"})
	w.exec(`INSERT INTO decision (id, workspace_id, number, kind, question, addressee, state, raised_by, raised_by_kind,
		created_seq, created_at, created_by, updated_at, updated_by)
		VALUES ('d_1', 1, 1, 'scope', 'Discount or gift card first?', 'role:owner', 'open', 'p_1', 'agent', 1, 1, 'p_1', 1, 'p_1')`)
	return w
}

func (w *decisionWorld) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.st.W.ExecContext(ctx, q, args...); err != nil {
		w.t.Fatalf("%v\n%s", err, q)
	}
}

// event appends an event on decision d with payload p, and returns its
// sequence number. The checks under test read only its type, object and
// payload.
func (w *decisionWorld) event(typ, d string, p map[string]any) int64 {
	w.t.Helper()
	w.seq++
	payload := string(canon.MustMarshal(p))
	if err := store.InsertEvent(ctx, w.st.W, &store.Event{WS: 1, Seq: w.seq, At: w.seq, Actor: "{}", Type: typ, ObjectType: "decision",
		ObjectID: d, TicketIDs: `["t_1"]`, Payload: payload, PayloadHash: canon.SHA256([]byte(payload)), Hash: "h"}); err != nil {
		w.t.Fatal(err)
	}
	return w.seq
}

// answer inserts answer id of decision d at seq, with option and words.
func (w *decisionWorld) answer(id, d string, seq int64, kind, option, text, comment string) {
	w.t.Helper()
	w.exec(`INSERT INTO decision_answer (id, workspace_id, decision_id, seq, kind, option_key, text, comment, config_version,
		answered_by, answered_by_kind, credential, at, created_at, created_by, updated_at, updated_by)
		VALUES (?, 1, ?, ?, ?, ?, ?, ?, 1, 'p_2', 'human', 'web_session', ?, ?, 'p_2', ?, 'p_2')`,
		id, d, seq, kind, option, text, comment, seq, seq, seq)
}

// entry inserts a decision entry on PA-1 naming decision d and answer a
// (none when empty), with body and fields.
func (w *decisionWorld) entry(id, d, a, body string, fields map[string]any) {
	w.t.Helper()
	var answer any
	if a != "" {
		answer = a
	}
	w.seq++
	w.exec(`INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, state, created_seq, author_id, author_kind,
		decision_id, decision_answer_id, created_at, created_by, updated_at, updated_by)
		VALUES (?, 1, 't_1', 'decision', ?, ?, 'current', ?, 'p_2', 'human', ?, ?, 1, 'p_2', 1, 'p_2')`,
		id, body, string(canon.MustMarshal(fields)), w.seq, d, answer)
}

// entryFields are the fields the decision package writes on a decision
// entry for answer a.
func entryFields(a, kind, option, comment string) map[string]any {
	return map[string]any{"decision": "PA-D1", "answer": a, "kind": "scope", "answer_kind": kind, "option": option, "comment": comment}
}

// wantCaught fails unless err names what.
func wantCaught(t *testing.T, err error, what string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), what) {
		t.Fatalf("the check did not catch %s: %v", what, err)
	}
}

// TestAuditVerifyCatchesEditedAnswer: E7's insert-only check finds an
// answer whose id, kind, option or words differ from the event that
// recorded it,
// byte for byte (the same words with the combining mark composed, CRLF
// made LF), or whose seq names no answer event of its decision. Answers
// recorded at their top level (decision.answered, decision.defaulted) and
// a recorded decision's, under answer, pass. Guard answer_audit.
func TestAuditVerifyCatchesEditedAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		sound := func(t *testing.T) *decisionWorld {
			w := newDecisionWorld(t, eng)
			s := w.event("decision.answered", "d_1", map[string]any{"key": "PA-D1", "answer": "da_1", "kind": "change", "option": "A",
				"text": words, "comment": comment, "unblocked": []string{"PA-1"}})
			w.answer("da_1", "d_1", s, "change", "A", words, comment)
			s = w.event("decision.defaulted", "d_1", map[string]any{"key": "PA-D1", "answer": "da_2", "kind": "default", "option": "B"})
			w.answer("da_2", "d_1", s, "default", "B", "", "")
			w.event("decision.raised", "d_2", map[string]any{"question": "Recorded"})
			w.exec(`INSERT INTO decision (id, workspace_id, number, kind, question, addressee, state, raised_by, raised_by_kind,
				created_seq, created_at, created_by, updated_at, updated_by)
				VALUES ('d_2', 1, 2, 'scope', 'Recorded', 'any_human', 'answered', 'p_2', 'human', 1, 1, 'p_2', 1, 'p_2')`)
			s = w.event("decision.recorded", "d_2", map[string]any{"key": "PA-D2", "kind": "scope", "question": "Recorded",
				"source": "Planning call", "answer": map[string]any{"answer": "da_3", "kind": "other", "option": "A", "text": words,
					"comment": comment}})
			w.answer("da_3", "d_2", s, "other", "A", words, comment)
			if err := check.VerifyDecisionAnswers(ctx, w.st.R); err != nil {
				t.Fatalf("sound answers: %v", err)
			}
			return w
		}
		t.Run("composed", func(t *testing.T) {
			w := sound(t)
			s := w.event("decision.answered", "d_1", map[string]any{"answer": "da_9", "kind": "change", "option": "A", "text": words,
				"comment": comment})
			w.answer("da_9", "d_1", s, "change", "A", strings.Replace(words, "e\u0301", "\u00e9", 1), comment)
			wantCaught(t, check.VerifyDecisionAnswers(ctx, w.st.R), "da_9: its text differs")
		})
		t.Run("other_decision", func(t *testing.T) {
			w := sound(t)
			s := w.event("decision.recorded", "d_2", map[string]any{"kind": "scope", "answer": map[string]any{"answer": "da_9",
				"kind": "other", "text": words, "comment": comment}})
			w.answer("da_9", "d_1", s, "other", "", words, comment)
			wantCaught(t, check.VerifyDecisionAnswers(ctx, w.st.R), "da_9: its seq names no answer event of its decision")
		})
		t.Run("comment_lf", func(t *testing.T) {
			w := sound(t)
			s := w.event("decision.answered", "d_1", map[string]any{"answer": "da_9", "kind": "other", "text": words, "comment": comment})
			w.answer("da_9", "d_1", s, "other", "", words, strings.ReplaceAll(comment, "\r\n", "\n"))
			wantCaught(t, check.VerifyDecisionAnswers(ctx, w.st.R), "da_9: its comment differs")
		})
		t.Run("option", func(t *testing.T) {
			w := sound(t)
			s := w.event("decision.answered", "d_1", map[string]any{"answer": "da_9", "kind": "option", "option": "A"})
			w.answer("da_9", "d_1", s, "option", "B", "", "")
			wantCaught(t, check.VerifyDecisionAnswers(ctx, w.st.R), "da_9: its option differs")
		})
		t.Run("kind", func(t *testing.T) {
			w := sound(t)
			s := w.event("decision.answered", "d_1", map[string]any{"answer": "da_9", "kind": "override", "option": "A"})
			w.answer("da_9", "d_1", s, "option", "A", "", "")
			wantCaught(t, check.VerifyDecisionAnswers(ctx, w.st.R), "da_9: its kind differs")
		})
		t.Run("another_answers_event", func(t *testing.T) {
			w := sound(t)
			s := w.event("decision.answered", "d_1", map[string]any{"answer": "da_8", "kind": "option", "option": "A"})
			w.answer("da_9", "d_1", s, "option", "A", "", "")
			wantCaught(t, check.VerifyDecisionAnswers(ctx, w.st.R), "da_9: its id differs")
		})
		t.Run("not_an_answer_event", func(t *testing.T) {
			w := sound(t)
			w.answer("da_9", "d_1", 1, "option", "A", "", "")
			wantCaught(t, check.VerifyDecisionAnswers(ctx, w.st.R), "da_9: its seq names no answer event")
		})
	})
}

// TestAuditVerifyCatchesEditedDecisionEntry: I13's check finds a decision
// entry that no answer wrote, or whose body, comment, option, kind or
// answer differ from its answer's; one that holds its answer byte for byte
// passes. Guard decision_entry_audit.
func TestAuditVerifyCatchesEditedDecisionEntry(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		sound := func(t *testing.T) *decisionWorld {
			w := newDecisionWorld(t, eng)
			s := w.event("decision.answered", "d_1", map[string]any{"answer": "da_1", "kind": "change", "option": "A", "text": words,
				"comment": comment})
			w.answer("da_1", "d_1", s, "change", "A", words, comment)
			w.entry("e_1", "d_1", "da_1", words, entryFields("da_1", "change", "A", comment))
			if err := check.VerifyDecisionEntries(ctx, w.st.R); err != nil {
				t.Fatalf("a sound decision entry: %v", err)
			}
			return w
		}
		for _, c := range []struct {
			name, body string
			fields     map[string]any
			answer     string
			want       string
		}{
			{"body_composed", strings.Replace(words, "e\u0301", "\u00e9", 1), entryFields("da_1", "change", "A", comment), "da_1", "e_9: its text differs"},
			{"body_lf", strings.ReplaceAll(words, "\r\n", "\n"), entryFields("da_1", "change", "A", comment), "da_1", "e_9: its text differs"},
			{"comment", words, entryFields("da_1", "change", "A", comment+"\u200b"), "da_1", "e_9: its comment differs"},
			{"option", words, entryFields("da_1", "change", "B", comment), "da_1", "e_9: its option differs"},
			{"answer_kind", words, entryFields("da_1", "other", "A", comment), "da_1", "e_9: its answer_kind"},
			{"answer_named", words, entryFields("da_2", "change", "A", comment), "da_1", "e_9: its fields name answer"},
			{"no_answer", words, entryFields("", "change", "A", comment), "", "e_9: it names no answer"},
		} {
			t.Run(c.name, func(t *testing.T) {
				w := sound(t)
				w.entry("e_9", "d_1", c.answer, c.body, c.fields)
				wantCaught(t, check.VerifyDecisionEntries(ctx, w.st.R), c.want)
			})
		}
	})
}
