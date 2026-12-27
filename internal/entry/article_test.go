package entry_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRefusalsPutAnBeforeAVowel: a refusal that names an entry's type or
// state reads as a sentence: "an evidence entry", "an open question".
func TestRefusalsPutAnBeforeAVowel(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "propose"))
		key := w.ticket(w.lead, apitest.PA)
		ev := w.add(impl, key, body{"type": "evidence", "body": "The run is green.", "fields": body{"evidence_key": "run"}})
		f := w.finding(w.lead, key, "minor", "The empty list has no words.")
		q := w.question(impl, key, "lead", "Round before the discount?")

		refused := func(r *apitest.Response, code string) *problem.Problem {
			t.Helper()
			return r.WantProblem(t, http.StatusUnprocessableEntity, code)
		}
		appended := func(b body, code string) string {
			t.Helper()
			return refused(w.try(impl, key, b), code).Detail
		}
		moved := func(id string, b body, code string) string {
			t.Helper()
			return refused(w.set(impl, key, id, b), code).Detail
		}
		for _, c := range []struct{ name, got, want string }{
			{"no body", appended(body{"type": "evidence", "body": " ", "fields": body{"evidence_key": "run"}}, problem.CodeRequiredFieldsMissing),
				"An evidence entry needs a body."},
			{"no body, a consonant", appended(body{"type": "note", "body": " "}, problem.CodeRequiredFieldsMissing),
				"A note entry needs a body."},
			{"no key", appended(body{"type": "evidence", "body": "Green."}, problem.CodeRequiredFieldsMissing),
				"An evidence entry needs fields.evidence_key."},
			{"a template of another type", appended(body{"type": "answer", "body": "Yes.", "template": "pull-request", "fields": body{"target": ev.ID}}, problem.CodeInvalidReference),
				"Template pull-request makes an evidence entry, and this one is of type answer."},
			{"a ticket's template", appended(body{"type": "note", "body": "Read it.", "template": "bug-report"}, problem.CodeInvalidReference),
				"Template bug-report makes a ticket, not an entry."},
			{"a new version of an entry's template, for a ticket", refused(impl.Call("template.propose", apitest.P{"ws": apitest.PA, "key": "pull-request"}, body{"idempotency_key": w.key("tpl"), "target_kind": "ticket", "target": "bug",
				"fields": []body{}, "sections": []body{}, "reason": "Bugs too."}), problem.CodeTemplateInvalid).Violations[0].Detail,
				"Template pull-request makes an entry; a version of it makes one too."},
			{"a field it lacks", appended(body{"type": "evidence", "body": "Green.", "fields": body{"evidence_key": "run", "severity": "minor"}}, problem.CodeRequiredFieldsMissing),
				"fields.severity is not a field of an evidence entry."},
			{"an answer to evidence", appended(body{"type": "answer", "body": "Yes.", "fields": body{"target": ev.ID}}, problem.CodeInvalidReference),
				"fields.target names " + ev.ID + ", an evidence entry; an answer answers a question."},
			{"a wait on evidence", refused(impl.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": w.key("w"), "kind": "question", "target": ev.ID}), problem.CodeInvalidReference).Detail,
				ev.ID + " is an evidence entry; a question wait waits on a question."},
			{"a move it lacks", moved(ev.ID, body{"state": api.EntryResolved, "resolution": body{"revision": "9c41e7a"}}, problem.CodeTransitionNotAllowed),
				"An evidence entry cannot move to resolved; it moves to withdrawn, superseded."},
			{"superseded by an open one of another type", refused(w.set(w.lead, key, f.ID, body{"state": api.EntrySuperseded, "superseded_by": q.ID}), problem.CodeInvalidReference).Detail,
				q.ID + " is an open question; an open finding is superseded only by a newer finding that stands."},
		} {
			if c.got != c.want {
				t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
			}
		}
		w.Check(t)
	})
}
