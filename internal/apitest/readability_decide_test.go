package apitest_test

import (
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadabilityDecide (R466, R467, R469, R472; BAT-209), through the real
// operations with an enrolled agent: the agent's raise whose context
// passes 600 characters as read succeeds with context_long on
// fields.context, counting the context without its bold marks and giving
// the writing rule; its amendment to a short context carries none.
// decision.list's row names the ticket it is about, and the page gives
// that ticket's title and the effort and project it sits in. A
// person asked to weigh in who sends the same leaning twice is answered
// unchanged the second time, with one leaning and one decision.leaned
// recorded. The same person sets the Dashboard's grouping with me.update and
// auth.session reads it back.
func TestReadabilityDecide(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "decide"))
		ines := w.HumanWithRoles("ines", apitest.Member, []string{"designer"}, apitest.PA)

		var project, effort, tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:arc:checkout", "type": "arc", "title": "Checkout"}).
			WantStatus(t, http.StatusCreated).JSON(t, &project)
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:arc:gift-cards", "type": "arc", "title": "Gift cards",
			"parent": project.Ticket.Key}).WantStatus(t, http.StatusCreated).JSON(t, &effort)
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:ticket:gift-card", "title": "Gift card field at checkout",
			"parent": effort.Ticket.Key, "summary": map[string]any{"goal": "A shopper can pay with a gift card."}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		long := "**Why now.** " + strings.Repeat("The three tickets after it read the code from wherever this field puts it. ", 9)
		long = strings.TrimSpace(long)
		var raised struct {
			Decision struct{ Key string }
			Warnings []problem.Violation
		}
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:raise:gift-card",
			"question": "Where does the gift card field go?",
			"options": []any{map[string]any{"key": "A", "label": "In the payment step", "explanation": "Under the card."},
				map[string]any{"key": "B", "label": "In the order summary", "explanation": "Beside the discount code."}},
			"recommendation": map[string]any{"option": "A", "reason": "Shoppers type it where they pay."}, "addressee": "lead",
			"fields": map[string]any{"about": []string{tk.Ticket.Key}, "context": long}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		key := raised.Decision.Key
		asRead := utf8.RuneCountInString(long) - 4
		var warned []problem.Violation
		for _, v := range raised.Warnings {
			if v.Code == "context_long" {
				warned = append(warned, v)
			}
		}
		if len(warned) != 1 || warned[0].Field != "fields.context" || !strings.HasPrefix(warned[0].Detail, fmt.Sprintf("The context is %d characters as read", asRead)) ||
			!strings.Contains(warned[0].Detail, "plain words") {
			t.Fatalf("the agent's long raise warns %+v; want one context_long on fields.context counting %d characters, with the rule", raised.Warnings, asRead)
		}

		// Decide's about line: the row names the ticket it is about, and
		// the page that ticket's title and its effort in its project.
		var list api.DecisionListOut
		lead.Call("decision.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		wantArcs := []api.ArcBrief{{Key: effort.Ticket.Key, Title: "Gift cards", Parent: project.Ticket.Key}, {Key: project.Ticket.Key, Title: "Checkout"}}
		if len(list.Decisions) != 1 || list.Decisions[0].Ticket != tk.Ticket.Key ||
			!reflect.DeepEqual(list.Tickets, []api.DecisionTicket{{Key: tk.Ticket.Key, Title: "Gift card field at checkout", Arc: effort.Ticket.Key}}) ||
			!reflect.DeepEqual(list.Arcs, wantArcs) {
			t.Errorf("decision.list: %+v, tickets %+v, arcs %+v; want the row about %s, its title in the effort %s of %s", list.Decisions, list.Tickets,
				list.Arcs, tk.Ticket.Key, effort.Ticket.Key, project.Ticket.Key)
		}

		get := func() api.DecisionView {
			t.Helper()
			var out api.DecisionGetOut
			lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Decision
		}
		var amended struct{ Warnings []problem.Violation }
		impl.Call("decision.amend", apitest.P{"key": key}, map[string]any{"expected_version": get().Version,
			"fields": map[string]any{"context": "PA's next three tickets read the code from wherever this field puts it.\n\n**What changes for you.** A grows the payment step by one field."}}).
			WantStatus(t, http.StatusOK).JSON(t, &amended)
		for _, v := range amended.Warnings {
			if v.Code == "context_long" {
				t.Errorf("the amendment to a short context warns %+v", v)
			}
		}

		lead.Call("decision.share", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:share:gift-card", "expected_version": get().Version,
			"to": []string{"ines"}, "level": "weigh_in"}).WantStatus(t, http.StatusOK)
		var first, again api.DecisionLeanOut
		for i, out := range []*api.DecisionLeanOut{&first, &again} {
			ines.Call("decision.lean", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("PA:lean:%d", i), "option": "B",
				"line": "Shoppers know the discount box."}).WantStatus(t, http.StatusOK).JSON(t, out)
		}
		if first.Unchanged || first.EventSeq == 0 || !again.Unchanged || again.EventSeq != 0 {
			t.Errorf("the two same leanings: %+v, then %+v; want the first recorded and the second unchanged", first, again)
		}
		var events api.EventReadOut
		lead.Call("event.read", apitest.P{"ws": apitest.PA, "types": "decision.leaned"}, nil).WantStatus(t, http.StatusOK).JSON(t, &events)
		if l := get().Leanings; len(events.Events) != 1 || len(l) != 1 || l[0].Option != "B" {
			t.Errorf("after the two leanings: %d decision.leaned, leanings %+v; want one each", len(events.Events), l)
		}

		var session api.AuthSessionOut
		ines.Call("auth.session", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &session)
		ines.Call("me.update", nil, map[string]any{"expected_version": session.Person.Version, "needs_group": "project"}).WantStatus(t, http.StatusOK)
		ines.Call("auth.session", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &session)
		if session.Person.NeedsGroup != "project" {
			t.Errorf("auth.session reads the grouping %q after me.update; want project", session.Person.NeedsGroup)
		}
		w.Check(t)
	})
}
