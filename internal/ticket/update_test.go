package ticket_test

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestPriorityHumanOnlyAfterCreate: priority is free at creation and
// human-only after it, and fields written by humans only (wont_fix_reason,
// approval_comment) refuse every token write, in create, update and
// transition, with 403 human_only; lead's web session writes both (guard
// floor_field).
func TestPriorityHumanOnlyAfterCreate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		cli := w.humanCLI("dev-1", apitest.PA)
		key := w.create(agent, apitest.PA, body{"priority": "high"})
		if got := w.get(agent, key, nil).Ticket.Priority; got != "high" {
			t.Fatalf("priority %q after creation; want high", got)
		}

		for _, c := range []*apitest.Client{agent, cli} {
			p := w.update(c, key, body{"priority": "urgent"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			if !strings.Contains(p.Detail, "Changing the priority of "+key+" is human-only in PA") || p.WhoCan.Credential != "web_session" {
				t.Errorf("%s: detail %q, who_can %+v", c.Handle, p.Detail, *p.WhoCan)
			}
			w.update(c, key, body{"fields": body{"approval_comment": "Looks right"}}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			w.try(c, key, "ready", body{"fields": body{"approval_comment": "Looks right"}}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:wfr:" + c.Handle, "title": "Docs",
				"fields": body{"wont_fix_reason": "Not needed"}}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		w.wantUnchanged(key, 1)

		// What is not human-only stays open to tokens.
		w.update(agent, key, body{"title": "Checkout flow: wrong total with a gift card"}).WantStatus(t, http.StatusOK)
		// Resending the current priority changes nothing, so it is not a
		// human-only write.
		w.update(agent, key, body{"priority": "high", "title": "Checkout flow: gift card total"}).WantStatus(t, http.StatusOK)

		w.update(w.lead, key, body{"priority": "urgent", "fields": body{"approval_comment": "Agreed"}}).WantStatus(t, http.StatusOK)
		got := w.get(agent, key, nil).Ticket
		if got.Priority != "urgent" || got.Fields["approval_comment"] != "Agreed" || got.Version != 4 {
			t.Errorf("after lead's update: priority %q, fields %v, version %d", got.Priority, got.Fields, got.Version)
		}
	})
}

// TestHumanOnlyFieldsNamesField (R395): a field human_only_fields names is
// people-only for writes, as writable_by human makes it: every token write
// of it, in create, update and transition, is 403 human_only; lead's web
// session writes it (guard floor_field).
func TestHumanOnlyFieldsNamesField(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["fields"].(map[string]any)["notes"] = map[string]any{"type": "text", "max": 200}
			cfg["human_only_fields"] = []any{"priority", "notes"}
		})
		agent := w.Agent("impl-1", "box-a", "implementer")
		cli := w.humanCLI("dev-1", apitest.PA)
		key := w.create(agent, apitest.PA, nil)
		for _, c := range []*apitest.Client{agent, cli} {
			p := w.update(c, key, body{"fields": body{"notes": "Mine"}}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			if !strings.Contains(p.Detail, "Changing fields.notes of "+key) {
				t.Errorf("%s: detail %q", c.Handle, p.Detail)
			}
			w.try(c, key, "ready", body{"fields": body{"notes": "Mine"}}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			c.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:notes:" + c.Handle, "title": "Docs",
				"fields": body{"notes": "Mine"}}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		w.wantUnchanged(key, 1)

		w.update(w.lead, key, body{"fields": body{"notes": "Agreed"}}).WantStatus(t, http.StatusOK)
		if got := w.get(agent, key, nil).Ticket; got.Fields["notes"] != "Agreed" {
			t.Errorf("after lead's update: fields %v", got.Fields)
		}
	})
}

// TestUpdateCannotEmptyRequiredField: an update that would empty a field
// the ticket's current state requires is 422 required_fields_missing, with
// a fix_call; other fields stay free (guard fields_stay_filled).
func TestUpdateCannotEmptyRequiredField(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-review")
		v := w.version(key)

		p := w.update(agent, key, body{"fields": body{"head_revision": nil}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing fields.head_revision")
		if p.Violations[0].Type != "revision: 7 to 40 hex characters" {
			t.Errorf("type %q", p.Violations[0].Type)
		}
		wantFix := body{"expected_version": float64(v), "fields": body{"head_revision": "…"}}
		if p.FixCall == nil || p.FixCall.Method != http.MethodPatch || p.FixCall.Path != "/v1/tickets/"+key || !reflect.DeepEqual(p.FixCall.Body, wantFix) {
			t.Errorf("fix_call %s; want PATCH /v1/tickets/%s with %s", jsonOf(t, p.FixCall), key, jsonOf(t, wantFix))
		}
		p = w.update(agent, key, body{"fields": body{"verification": []any{}, "head_revision": nil}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing fields.head_revision", "required_fields_missing fields.verification")
		w.wantUnchanged(key, v)

		// A new value, and a field the state does not require, are free.
		w.update(agent, key, body{"fields": body{"head_revision": "0badc0de"}}).WantStatus(t, http.StatusOK)
		w.update(agent, key, body{"fields": body{"merged_revision": "1234567"}}).WantStatus(t, http.StatusOK)
		w.update(agent, key, body{"fields": body{"merged_revision": nil}}).WantStatus(t, http.StatusOK)
		got := w.get(agent, key, nil).Ticket
		if got.Fields["head_revision"] != "0badc0de" || got.Fields["merged_revision"] != nil {
			t.Errorf("fields %v", got.Fields)
		}
	})
}

// TestUndeclaredLabelRefused: a label the workspace config does not
// declare is refused with 422 invalid_reference and a "did you mean", in
// create and update; once declared, it is accepted (guard label_declared).
func TestUndeclaredLabelRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		p := agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:l:1", "title": "Docs",
			"labels": []any{"chekout"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Detail, `did you mean "checkout"?`) || p.Violations[0].Field != "labels" {
			t.Errorf("detail %q, violations %+v", p.Detail, p.Violations)
		}

		key := w.create(agent, apitest.PA, body{"labels": []any{"docs", "checkout"}})
		if got := w.get(agent, key, nil).Ticket.Labels; !reflect.DeepEqual(got, []string{"checkout", "docs"}) {
			t.Errorf("labels %q; want checkout, docs", got)
		}
		w.update(agent, key, body{"labels": []any{"docs", "billing"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		w.wantUnchanged(key, 1)
		// PB declares no labels.
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PB}, body{"title": "Docs", "labels": []any{"checkout"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		// question is built in (R243): accepted in PB, which declares no
		// labels, and in PA beside its own (guard label_question).
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PB}, body{"title": "Which total?", "labels": []any{"question"}}).
			WantStatus(t, http.StatusCreated)
		w.update(agent, key, body{"labels": []any{"docs", "question"}}).WantStatus(t, http.StatusOK)
		w.update(agent, key, body{"labels": []any{"docs", "checkout"}}).WantStatus(t, http.StatusOK)

		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["labels"] = append(cfg["labels"].([]any), "billing") })
		w.update(agent, key, body{"labels": []any{"docs", "billing"}}).WantStatus(t, http.StatusOK)
		if got := w.get(agent, key, nil).Ticket.Labels; !reflect.DeepEqual(got, []string{"billing", "docs"}) {
			t.Errorf("labels %q; want billing, docs", got)
		}
	})
}

// TestCreateNeedsInitialRequiredFields: a create in a workflow whose
// initial state requires fields is refused without them, with a fix_call
// that adds them (guard initial_required).
func TestCreateNeedsInitialRequiredFields(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["fields"].(map[string]any)["severity"] = map[string]any{"type": "enum", "values": []any{"low", "high"}}
			state(t, cfg, "backlog")["required_fields"] = []any{"severity"}
		})
		agent := w.Agent("impl-1", "box-a", "implementer")
		p := agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:s:1", "title": "Checkout flow"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing fields.severity")
		wantFix := body{"idempotency_key": "PA:s:1", "title": "Checkout flow", "fields": body{"severity": "low"}}
		if p.Violations[0].Type != "enum: low | high" || p.FixCall == nil || p.FixCall.Path != "/v1/workspaces/PA/tickets" ||
			!reflect.DeepEqual(p.FixCall.Body, wantFix) {
			t.Errorf("type %q, fix_call %s; want %s", p.Violations[0].Type, jsonOf(t, p.FixCall), jsonOf(t, wantFix))
		}
		key := w.create(agent, apitest.PA, body{"fields": body{"severity": "high"}})
		if got := w.get(agent, key, nil).Ticket; got.Fields["severity"] != "high" || got.State != "backlog" {
			t.Errorf("created %+v", got)
		}
	})
}

// TestCreateAndUpdate: a create starts in the initial state with the
// config's first type and middle priority, numbered per workspace; it
// checks types, priorities, assignees and fields; an update changes only
// what it names, records the old values, and changes nothing (no event,
// same version) when every value is already current.
func TestCreateAndUpdate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		w.Human("dev-1", apitest.Member, apitest.PA)

		k1 := w.create(agent, apitest.PA, nil)
		k2 := w.create(agent, apitest.PA, body{"type": "bug", "priority": "low", "assignees": []any{"dev-1", "impl-1"},
			"fields": body{"head_revision": "abc1234"}})
		kb := w.create(w.lead, apitest.PB, nil)
		if k1 != "PA-1" || k2 != "PA-2" || kb != "PB-1" {
			t.Fatalf("keys %s, %s, %s; want PA-1, PA-2, PB-1", k1, k2, kb)
		}
		got := w.get(agent, k1, nil).Ticket
		if got.State != "backlog" || got.Category != "backlog" || got.Type != "task" || got.Priority != "normal" ||
			got.CreatedBy.Handle != "impl-1" || got.CreatedBy.HostLabel != "box-a" {
			t.Errorf("defaults: %+v", got)
		}
		got = w.get(agent, k2, nil).Ticket
		if got.Type != "bug" || got.Priority != "low" || !reflect.DeepEqual(got.Assignees, []string{"dev-1", "impl-1"}) ||
			got.Fields["head_revision"] != "abc1234" {
			t.Errorf("created: %+v", got)
		}

		refuse := func(b body, code, field string) {
			t.Helper()
			b["title"] = "Docs"
			w.keys++
			b["idempotency_key"] = "PA:r:" + string(rune('a'+w.keys))
			p := agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantProblem(t, statusOf(code), code)
			if len(p.Violations) == 0 || p.Violations[0].Field != field {
				t.Errorf("%v: violations %+v; want the field %s", b, p.Violations, field)
			}
		}
		refuse(body{"type": "bgu"}, problem.CodeInvalidReference, "type")
		refuse(body{"priority": "critical"}, problem.CodeInvalidReference, "priority")
		refuse(body{"assignees": []any{"dev-2"}}, problem.CodeInvalidReference, "assignees")
		refuse(body{"fields": body{"severity": "high"}}, problem.CodeInvalidReference, "fields.severity")
		refuse(body{"fields": body{"head_revision": "xyz"}}, problem.CodeValidationFailed, "fields.head_revision")
		refuse(body{"fields": body{"verification": []any{body{"check": "a", "colour": "b"}}}}, problem.CodeValidationFailed, "fields.verification")
		// Every broken rule at once.
		p := agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:r:all", "title": "Docs",
			"type": "bgu", "labels": []any{"nope"}, "assignees": []any{"dev-2"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		wantViolations(t, p, "invalid_reference type", "invalid_reference labels", "invalid_reference assignees")

		// An update changes only what it names, and records the old value.
		r := w.update(agent, k2, body{"title": "Gift card total", "assignees": []any{"impl-1"}, "fields": body{"head_revision": nil}})
		var ack api.TicketUpdateOut
		r.WantStatus(t, http.StatusOK).JSON(t, &ack)
		if ack.Ticket != (api.TicketRef{Key: k2, Version: 2}) {
			t.Errorf("ack %+v", ack)
		}
		got = w.get(agent, k2, nil).Ticket
		if got.Title != "Gift card total" || got.Type != "bug" || !reflect.DeepEqual(got.Assignees, []string{"impl-1"}) || len(got.Fields) != 0 {
			t.Errorf("after the update: %+v", got)
		}
		e := w.lastEvent(k2)
		if e.Type != ticket.EventUpdated || jsonOf(t, e.Payload["was"].(map[string]any)["title"]) != `"Receipt omits gift card id"` { // k2, the second default title
			t.Errorf("event %s %v", e.Type, e.Payload)
		}

		// Nothing to change: no event, the same version.
		n := len(w.events(k2))
		r = w.update(agent, k2, body{"title": "Gift card total", "assignees": []any{"impl-1"}})
		r.WantStatus(t, http.StatusOK).JSON(t, &ack)
		if ack.Ticket.Version != 2 || len(w.events(k2)) != n {
			t.Errorf("a no-op update moved the version to %d or recorded an event", ack.Ticket.Version)
		}
		w.update(agent, k2, body{}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.Check(t)
	})
}

// TestUnknownTicketIsOutOfScope404: an unknown ticket number in a
// workspace the caller belongs to gets exactly the 404 of a ticket the
// caller cannot see, on every ticket operation.
func TestUnknownTicketIsOutOfScope404(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		member := w.Agent("impl-1", "box-a", "implementer")
		outsider := w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PB))
		calls := []struct {
			op string
			b  any
		}{
			{"ticket.get", nil},
			{"ticket.update", body{"expected_version": 1, "title": "x"}},
			{"ticket.transition", body{"expected_version": 1, "to": "ready"}},
		}
		before := map[string]string{}
		for _, c := range calls {
			r := member.Call(c.op, apitest.P{"key": "PA-1"}, c.b)
			r.WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			before[c.op] = string(r.Body)
		}
		w.create(w.lead, apitest.PA, nil)
		for _, c := range calls {
			r := outsider.Call(c.op, apitest.P{"key": "PA-1"}, c.b)
			r.WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			if string(r.Body) != before[c.op] {
				t.Errorf("%s: an out-of-scope ticket's 404 differs from an unknown one's:\n%s\n%s", c.op, r.Body, before[c.op])
			}
		}
	})
}

func statusOf(code string) int {
	if code == problem.CodeValidationFailed {
		return http.StatusBadRequest
	}
	return http.StatusUnprocessableEntity
}
