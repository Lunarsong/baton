package ticket_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestDoneTakesMergeOrResult: in the default template, a move into done
// with merged_revision or with result_ref passes; with neither it is 422
// required_fields_missing, its detail naming both sets in words, its fix
// showing each form and its fix_call filling the first; ticket.get lists
// the sets as done's needs_one_of (R208; guard required_one_of).
func TestDoneTakesMergeOrResult(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		for _, fields := range []body{{"merged_revision": "d4e5f6a7"}, {"result_ref": "v1.4.0"}, {"result_ref": "https://example.test/runs/7"}} {
			key := w.create(agent, apitest.PA, nil)
			w.walk(agent, key, "approved")
			w.move(agent, key, "done", body{"fields": fields})
		}

		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "approved")
		var done *workflow.Target
		for _, tg := range w.get(agent, key, nil).NextTransitions {
			if tg.To == "done" {
				tg := tg
				done = &tg
			}
		}
		if done == nil || len(done.Needs) != 0 || !reflect.DeepEqual(done.NeedsOneOf, [][]string{{"fields.merged_revision"}, {"fields.result_ref"}}) {
			t.Errorf("done in next_transitions: %s", jsonOf(t, done))
		}
		v := w.version(key)
		p := w.try(agent, key, "done", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing fields.merged_revision", "required_fields_missing fields.result_ref")
		if p.Detail != "Moving "+key+" to done needs merged_revision, or result_ref." {
			t.Errorf("detail %q", p.Detail)
		}
		if p.Fix != `Resend once with "fields": {"merged_revision":"…"}, or "fields": {"result_ref":"…"}.` {
			t.Errorf("fix %q", p.Fix)
		}
		for _, x := range p.Violations {
			if x.Detail != "done needs merged_revision, or result_ref" {
				t.Errorf("violation %s: detail %q", x.Field, x.Detail)
			}
		}
		if p.FixCall == nil || !reflect.DeepEqual(p.FixCall.Body.(map[string]any)["fields"], map[string]any{"merged_revision": "…"}) {
			t.Errorf("fix_call %s", jsonOf(t, p.FixCall))
		}
		w.wantUnchanged(key, v)
	})
}

// TestReferenceFieldForms: result_ref takes a revision, an http or https
// address, an entry or attachment id or a tag name; a value that fits none
// is 400 validation_failed naming the forms (guard reference_form), and a
// file:/// address meets the redaction lint first. A 6-hex string is a tag
// name under R208's forms, so it is taken.
func TestReferenceFieldForms(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		entry := w.appendEntry(agent, key, body{"type": "note", "body": "The measurement's record."}).Entry.ID
		att := w.InsertAttachment(t, key, "text/plain", 0, 0, "impl-1")
		for _, s := range []string{"9c41e7a", "https://example.test/r/7", entry, att, "v1.4.0", "abcdef", "e_release"} {
			w.update(agent, key, body{"fields": body{"result_ref": s}}).WantStatus(t, http.StatusOK)
		}
		// The lint refuses a file address first, as it does in any text.
		w.update(agent, key, body{"fields": body{"result_ref": "file:///etc/hosts"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
		for _, s := range []string{"file:notes.txt", "release 1", strings.Repeat("t", 101)} {
			v := w.version(key)
			p := w.update(agent, key, body{"fields": body{"result_ref": s}}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if !strings.Contains(p.Detail, "fields.result_ref") || !strings.Contains(p.Detail, workflow.ReferenceType) {
				t.Errorf("%q: detail %q", s, p.Detail)
			}
			w.wantUnchanged(key, v)
		}
	})
}

// TestReferenceLookedUp: a reference that is an entry or attachment id, in
// any case, names one of the ticket's own; one that is not on the ticket
// (made up, or another ticket's) is 422 invalid_reference naming the field,
// through ticket.update, ticket.transition and ticket.create (R208; guard
// reference_lookup).
func TestReferenceLookedUp(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key, other := w.create(agent, apitest.PA, nil), w.create(agent, apitest.PA, nil)
		otherEntry := w.appendEntry(agent, other, body{"type": "note", "body": "Another ticket's record."}).Entry.ID
		otherAtt := w.InsertAttachment(t, other, "text/plain", 0, 0, "impl-1")
		wantRef := func(p *problem.Problem, s string) {
			t.Helper()
			if p.Field != "fields.result_ref" || !strings.Contains(p.Detail, s) || !strings.Contains(p.Detail, "of this ticket") {
				t.Errorf("%s: field %q detail %q", s, p.Field, p.Detail)
			}
		}
		for _, s := range []string{"e_01JB8Z5Q2W4K6M8N0P2R4T6V8X", "at_01JB8Z5Q2W4K6M8N0P2R4T6V8X", "e_01jb8z5q2w4k6m8n0p2r4t6v8x", "AT_01jb8Z5Q2W4K6M8N0P2R4T6V8X",
			otherEntry, otherAtt, strings.ToLower(otherEntry), strings.ToLower(otherAtt)} {
			v := w.version(key)
			wantRef(w.update(agent, key, body{"fields": body{"result_ref": s}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference), s)
			w.wantUnchanged(key, v)
		}
		// The ticket's own entry in lower case is found.
		own := w.appendEntry(agent, key, body{"type": "note", "body": "The result."}).Entry.ID
		w.update(agent, key, body{"fields": body{"result_ref": strings.ToLower(own)}}).WantStatus(t, http.StatusOK)
		w.walk(agent, key, "approved")
		v := w.version(key)
		wantRef(w.try(agent, key, "done", body{"fields": body{"result_ref": otherEntry}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference), otherEntry)
		w.wantUnchanged(key, v)
		p := agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "A result named at once", "idempotency_key": "ref:create",
			"summary": body{"goal": "A ticket names its result."}, "fields": body{"result_ref": otherEntry}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		wantRef(p, otherEntry)
		// A template's own reference field is looked up as well.
		w.lead.Call("template.edit", apitest.P{"ws": apitest.PA, "key": "result-report"}, body{"idempotency_key": "ref:tpl", "target_kind": "ticket", "target": "bug",
			"fields": []body{{"name": "report_ref", "type": "reference"}}, "sections": []body{}, "activate": true}).WantStatus(t, http.StatusOK)
		p = agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "A report named at once", "idempotency_key": "ref:tpl-create", "template": "result-report",
			"summary": body{"goal": "A ticket names its report."}, "fields": body{"report_ref": otherEntry}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "fields.report_ref" {
			t.Errorf("a template's reference field: %s", jsonOf(t, p))
		}
	})
}

// TestSetsApplyBeyondTheMove: a state's required_one_of applies where its
// required_fields do (R208): the view's fields_missing flag (guard
// fields_missing_one_of), ticket.create in the initial state (guard
// initial_one_of) and ticket.update's stay-filled refusal (guard
// stay_filled_one_of), which lets one of two filled sets be emptied.
func TestSetsApplyBeyondTheMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		before := w.create(agent, apitest.PA, nil)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i := range cfg.Workflow.States {
				if cfg.Workflow.States[i].Name == "backlog" {
					cfg.Workflow.States[i].RequiredOneOf = [][]string{{"merged_revision"}, {"result_ref"}}
				}
			}
		})
		cv := w.get(agent, before, query("view", "current")).Current
		if cv == nil || !reflect.DeepEqual(cv.Flags.FieldsMissing, []string{"fields.merged_revision", "fields.result_ref"}) {
			t.Errorf("a ticket filling neither set: %s", jsonOf(t, cv))
		}
		p := agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Release 1.4", "idempotency_key": "sets:1",
			"summary": body{"goal": "Ship 1.4."}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if p.Detail != "Creating a ticket in backlog needs merged_revision, or result_ref." || len(p.Violations) != 2 || len(p.Violations[0].OneOf) != 2 {
			t.Errorf("create: %s", jsonOf(t, p))
		}
		if p.FixCall == nil || !reflect.DeepEqual(p.FixCall.Body.(map[string]any)["fields"], map[string]any{"merged_revision": "…"}) {
			t.Errorf("create's fix_call %s", jsonOf(t, p.FixCall))
		}
		key := w.create(agent, apitest.PA, body{"fields": body{"result_ref": "v1.4.0"}})
		v := w.version(key)
		p = w.update(agent, key, body{"fields": body{"result_ref": nil}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if p.Detail != key+" is in backlog, which needs merged_revision, or result_ref; the update would empty it." || len(p.Violations) != 1 || p.Violations[0].OneOf == nil {
			t.Errorf("update: %s", jsonOf(t, p))
		}
		w.wantUnchanged(key, v)
		// With the other set filled, the first may be emptied.
		w.update(agent, key, body{"fields": body{"merged_revision": "9c41e7a"}}).WantStatus(t, http.StatusOK)
		w.update(agent, key, body{"fields": body{"result_ref": nil}}).WantStatus(t, http.StatusOK)
		if cv := w.get(agent, key, query("view", "current")).Current; cv == nil || len(cv.Flags.FieldsMissing) != 0 {
			t.Errorf("a ticket holding merged_revision: %s", jsonOf(t, cv))
		}
	})
}
