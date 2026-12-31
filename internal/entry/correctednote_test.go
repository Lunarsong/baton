package entry_test

import (
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestNoteQuotesACorrectedQuestion (BAT-325): what an agent's note on a
// ticket with a question open is told quotes the question's words that hold,
// a correction's, whether a person asks (answer_as_note) or an agent
// (question_open); and the first ones once the correction is taken back.
// Guard corrected_question.
func TestNoteQuotesACorrectedQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl, rev := w.Agent("impl-1", "box-a", "implementer"), w.Agent("rev-1", "box-c", "reviewer")
		for asker, c := range map[string]*apitest.Client{"lead": w.lead, "rev-1": rev} {
			key := w.ticket(w.lead, apitest.PA)
			q := w.question(c, key, "impl-1", "Shall I send it on Tuesday?")
			fix := w.add(c, key, body{"type": "correction", "body": "I mean Thursday.", "fields": body{"target": q.ID}})
			quotes := func(when, words, not string) {
				t.Helper()
				out := w.noteOut(impl, key, "Looking at it "+when+".")
				if len(out.Warnings) == 0 || !strings.Contains(out.Warnings[0].Detail, words) || strings.Contains(out.Warnings[0].Detail, not) {
					t.Errorf("%s's question, %s: warnings %+v; want %q quoted", asker, when, out.Warnings, words)
				}
			}
			quotes("corrected", "I mean Thursday.", "Tuesday")
			w.set(c, key, fix.ID, body{"state": "withdrawn"}).WantSuccess(t)
			quotes("taken back", "Shall I send it on Tuesday?", "Thursday")
		}
	})
}
