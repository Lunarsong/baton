package entry_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestAssignQuestionChoices (BAT-225 with BAT-227): an agent's question
// sent with assign auto is resolved before the choices check, so one that
// reaches a person (here the ticket's sole assignee) and offers "A or B?"
// is warned with a fix that names that person, and refused with
// agent_checks refuse. Guard: assign_before_choices.
func TestAssignQuestionChoices(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.ticket(alice, apitest.PA)
		alice.Call("ticket.update", apitest.P{"key": key}, body{"assignees": []string{"alice"}, "expected_version": 1}).WantSuccess(t)
		const ask = "Should the cart round per line or per cart?"
		auto := body{"type": "question", "body": ask, "fields": body{"assign": "auto"}}
		var out api.EntryAppendOut
		w.try(impl, key, auto).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if a := out.Assigned; a == nil || a.To != "alice" || a.Reason != api.AssignOnTicket {
			t.Fatalf("the question's assigned: %+v; want alice, on_ticket", out.Assigned)
		}
		var warned []problem.Violation
		for _, v := range out.Warnings {
			if v.Code == problem.CodeChoicesAsQuestion {
				warned = append(warned, v)
			}
		}
		if len(warned) != 1 || !strings.Contains(warned[0].Detail, `"addressee":"alice"`) {
			t.Fatalf("warnings %+v; want one choices_as_question whose fix asks alice", out.Warnings)
		}

		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		var p problem.Problem
		w.try(impl, key, body{"type": "question", "body": ask, "fields": body{"assign": "auto"}, "idempotency_key": w.key("refused")}).
			WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		if p.Code != problem.CodeChoicesAsQuestion || len(p.Violations) != 1 || !strings.Contains(p.Violations[0].Detail, `"addressee":"alice"`) {
			t.Errorf("with agent_checks refuse: %+v; want choices_as_question asking alice", p)
		}
	})
}
