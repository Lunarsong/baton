package entry_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// project creates a project in PA as the lead and returns its key.
func (w *world) project(title string) string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("project"), "type": "arc", "title": title,
		"summary": body{"goal": "Shoppers pay with a gift card."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// sortAsk is a question marked sort_steps to addressee.
func sortAsk(addressee string) body {
	f := body{"sort_steps": true}
	if addressee != "" {
		f["addressee"] = addressee
	}
	return body{"type": "question", "body": "Put each ticket that is on no step where it belongs.", "fields": f}
}

// TestSortStepsPlace (BAT-182): a question marked sort_steps is taken on a
// project that is not finished and to an agent alone, its row and its entry
// carry the mark, which no other question has, and entry.list lists those
// marked alone with sort_steps. Guard: sort_steps_place.
func TestSortStepsPlace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("plan-1", "box-a", "coordinator")
		w.Human("alice", apitest.Member, apitest.PA)
		arc, task := w.project("Gift cards at checkout"), w.ticket(w.lead, apitest.PA)
		for name, bad := range map[string]struct {
			key string
			b   body
		}{
			"a ticket":    {task, sortAsk("plan-1")},
			"to a person": {arc, sortAsk("alice")},
			"to a role":   {arc, sortAsk("role:coordinator")},
			"to anyone":   {arc, sortAsk("any_human")},
			"to no one":   {arc, sortAsk("")},
		} {
			p := w.try(w.lead, bad.key, bad.b).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != "fields.sort_steps" {
				t.Errorf("%s: refused on %q; want fields.sort_steps", name, p.Field)
			}
		}
		w.try(w.lead, arc, sortAsk("plan-9")).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotMember)
		w.try(w.lead, arc, body{"type": "note", "body": "Sorted.", "fields": body{"sort_steps": true}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)

		asked := w.add(w.lead, arc, sortAsk("plan-1"))
		plain := w.question(w.lead, arc, "plan-1", "Which step is the balance page on?")
		if e := w.get(w.lead, arc, asked.ID); !e.Fields.SortSteps || e.Fields.Addressee != "plan-1" {
			t.Errorf("the ask's fields: %+v", e.Fields)
		}
		rows := w.list(w.lead, arc, query("type", "question", "state", "all")).Entries
		if len(rows) != 2 {
			t.Fatalf("%d questions; want 2", len(rows))
		}
		for _, r := range rows {
			if r.SortSteps != (r.ID == asked.ID) || r.ID != asked.ID && r.ID != plain.ID {
				t.Errorf("row %s: sort_steps %v", r.ID, r.SortSteps)
			}
		}
		if got := w.list(w.lead, arc, query("type", "question", "state", "all", "sort_steps", "true")); got.Total != 1 || got.Entries[0].ID != asked.ID {
			t.Errorf("those marked alone: %s; want %s", jsonOf(t, got), asked.ID)
		}
		shut := w.project("Refunds to a gift card")
		w.lead.Call("ticket.transition", apitest.P{"key": shut}, body{"expected_version": 1, "to": "dropped", "reason": "The partner left."}).
			WantStatus(t, http.StatusOK)
		if p := w.try(w.lead, shut, sortAsk("plan-1")).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); !strings.Contains(p.Detail, "dropped") {
			t.Errorf("on a dropped project: %s", p.Detail)
		}
		w.Check(t)
	})
}

// TestSortStepsOnce (BAT-182): a project has one open question marked
// sort_steps. Of several sent at once by two people one is taken, and each
// other is refused 409 already_asked, naming it; its sender's retry gets
// its result again; another project, and a question without the mark, are
// free; once it is answered, or withdrawn, the next is taken; and an
// answered one goes back to open only while no other is open. Guard:
// sort_steps_once.
func TestSortStepsOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := w.Agent("plan-1", "box-a", "coordinator")
		w.Agent("plan-2", "box-b", "coordinator")
		alice := w.Human("alice", apitest.Member, apitest.PA)
		arc := w.project("Gift cards at checkout")
		people, to := []*apitest.Client{w.lead, alice}, []string{"plan-1", "plan-2"}
		const n = 6
		got := make([]*apitest.Response, n)
		send := func(i int) *apitest.Response {
			b := sortAsk(to[i%2])
			b["idempotency_key"] = fmt.Sprintf("race:%d", i)
			return people[i%2].Call("entry.append", apitest.P{"key": arc}, b)
		}
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() { defer wg.Done(); got[i] = send(i) }()
		}
		wg.Wait()
		stands, first := "", -1
		for i, r := range got {
			if r.Status == http.StatusCreated {
				if stands != "" {
					t.Errorf("two asks were taken")
				}
				var out api.EntryAppendOut
				r.JSON(t, &out)
				stands, first = out.Entry.ID, i
			}
		}
		if stands == "" {
			t.Fatal("no ask was taken")
		}
		for i, r := range got {
			if i == first {
				continue
			}
			p := r.WantProblem(t, http.StatusConflict, problem.CodeAlreadyAsked)
			var ext struct{ Entry string }
			r.JSON(t, &ext)
			if ext.Entry != stands || p.Field != "fields.sort_steps" || !strings.Contains(p.Detail, stands) || !strings.Contains(p.Detail, to[first%2]) {
				t.Errorf("the refusal names %q on %q: %s; want %s, asked of %s", ext.Entry, p.Field, p.Detail, stands, to[first%2])
			}
		}
		var again api.EntryAppendOut
		send(first).WantStatus(t, http.StatusOK).JSON(t, &again)
		if again.Entry.ID != stands {
			t.Errorf("the retry made %s; want %s again", again.Entry.ID, stands)
		}
		w.question(w.lead, arc, "plan-1", "Which step is the balance page on?")
		w.add(w.lead, w.project("Refunds to a gift card"), sortAsk("plan-1"))

		asker := people[first%2]
		asker.Call("entry.set_state", apitest.P{"key": arc, "id": stands}, body{"expected_version": 1, "state": "withdrawn"}).WantStatus(t, http.StatusOK)
		next := w.add(w.lead, arc, sortAsk("plan-1"))
		w.try(alice, arc, sortAsk("plan-2")).WantProblem(t, http.StatusConflict, problem.CodeAlreadyAsked)
		if a := w.answer(plan, arc, next.ID, "Each is on a step."); a.QuestionState != api.EntryAnswered {
			t.Fatalf("the answer left it %s", a.QuestionState)
		}
		last := w.add(alice, arc, sortAsk("plan-1"))
		reopen := func() *apitest.Response {
			return w.lead.Call("entry.set_state", apitest.P{"key": arc, "id": next.ID}, body{"expected_version": 2, "state": "open"})
		}
		if p := reopen().WantProblem(t, http.StatusConflict, problem.CodeAlreadyAsked); p.Field != "state" || !strings.Contains(p.Detail, last.ID) {
			t.Errorf("back to open while %s is: refused on %q: %s", last.ID, p.Field, p.Detail)
		}
		alice.Call("entry.set_state", apitest.P{"key": arc, "id": last.ID}, body{"expected_version": 1, "state": "withdrawn"}).WantStatus(t, http.StatusOK)
		reopen().WantStatus(t, http.StatusOK)
		// A page of those marked alone goes on only as one of them.
		page := w.list(w.lead, arc, query("state", "all", "sort_steps", "true", "limit", "1"))
		w.lead.CallQuery("entry.list", apitest.P{"key": arc}, query("state", "all", "limit", "1", "cursor", page.NextCursor), nil).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.Check(t)
	})
}
