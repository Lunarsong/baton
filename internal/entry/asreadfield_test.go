package entry_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// Only an answer names the words that it was given to: fields.as_read of a
// note, a finding or any other entry is refused like every field that its
// type lacks, and nothing is stored (BAT-326). Guard answer_as_read_field.
func TestOnlyAnAnswerNamesWords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(w.lead, apitest.PA)
		q := w.question(w.lead, key, "impl-1", "Shall I send the report on Tuesday?")
		for _, c := range []struct {
			kind, article string
			fields        body
		}{
			{"note", "a", body{"target": q.ID}},
			{"finding", "a", body{"severity": "minor"}},
			{"question", "a", body{"addressee": "lead"}},
			{"evidence", "an", body{"evidence_key": "run"}},
			{"correction", "a", body{"target": q.ID}},
			{"handoff", "a", body{"stopped_at": "The totals.", "next": []string{"Send it."}}},
		} {
			c.fields["as_read"] = q.ID
			p := w.try(impl, key, body{"type": c.kind, "body": "On Tuesday.", "fields": c.fields}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			if want := "fields.as_read is not a field of " + c.article + " " + c.kind + " entry."; p.Field != "fields.as_read" || p.Detail != want {
				t.Errorf("%s %s with fields.as_read: %s %q, want %q", c.article, c.kind, p.Field, p.Detail, want)
			}
		}
		w.try(impl, key, body{"type": "answer", "body": "On Tuesday.", "fields": body{"target": q.ID, "as_read": q.ID}}).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}
