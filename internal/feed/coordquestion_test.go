package feed_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestCoordinatorHearsQuestions (BAT-240): a question asked of any person
// is in an agent's addressed read exactly when its needs.get lists it under
// Answer: for a coordinator while the questions power is on, whose token
// may mark one answered, and never one it asked. Its why says it may
// answer. A coordinator hears nothing else any person is told, a decision
// for one, and an agent that is no coordinator, or a viewer, hears no
// question. Guard audience_coord_questions.
func TestCoordinatorHearsQuestions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, pa := w.Lead(), apitest.P{"ws": apitest.PA}
		cast := map[string]*apitest.Client{
			"lead-coord": w.Agent("lead-coord", "box-k", "coordinator"),
			"mute-coord": w.Agent("mute-coord", "box-m", "coordinator", apitest.WithScopes("read")),
			"role-coord": w.Agent("role-coord", "box-r", "planner"),
			"impl-1":     w.Agent("impl-1", "box-a", "implementer"),
			"pat":        w.Human("pat", apitest.Member, apitest.PA),
			"vic":        w.Human("vic", apitest.Viewer, apitest.PA),
		}
		name := func(k *workflow.Coordinators) {
			t.Helper()
			var got api.ConfigGetOut
			lead.Call("config.get", pa, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			got.Config.Coordinators = k
			lead.Call("config.change", pa, map[string]any{"expected_version": got.ConfigVersion, "config": got.Config}).WantStatus(t, http.StatusOK)
		}
		var made api.TicketCreateOut
		lead.Call("ticket.create", pa, map[string]any{"idempotency_key": "PA:hear:ticket", "title": "Receipt total",
			"summary": map[string]any{"goal": "The total is right."}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		key := made.Ticket.Key
		n := int64(0)
		ask := func(by *apitest.Client) api.EntryAppendOut {
			t.Helper()
			n++
			var out api.EntryAppendOut
			by.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:hear:" + itoa(n), "type": "question",
				"body": "Before or after tax?", "fields": map[string]any{"addressee": "any_human"}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		heard := func(c *apitest.Client, after int64) []api.Event {
			t.Helper()
			var page api.EventReadOut
			c.CallQuery("event.read", pa, url.Values{"after": {itoa(after)}, "addressed_to": {"me"}, "limit": {"500"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &page)
			return page.Events
		}
		// check asks by's question and says who hears it, who is one of
		// cast and lists it, but the people, whose list has their own rule.
		check := func(what string, by *apitest.Client, want ...string) {
			t.Helper()
			q := ask(by)
			for h, c := range cast {
				evs := heard(c, q.EventSeq-1)
				i := slices.IndexFunc(evs, func(e api.Event) bool { return e.Type == "entry.appended" && e.Object == q.Entry.ID })
				if hears := i >= 0; hears != slices.Contains(want, h) {
					t.Errorf("%s: %s hears the question: %v, want %v", what, h, hears, !hears)
				} else if hears && h != "pat" && evs[i].Why != "a question to any person, which you may answer" {
					t.Errorf("%s: %s's why is %q", what, h, evs[i].Why)
				}
				var out api.NeedsGetOut
				c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionAnswer}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
				listed := slices.ContainsFunc(out.Sections, func(s api.NeedsSection) bool {
					return slices.ContainsFunc(s.Rows, func(r api.OwedRow) bool { return r.Object == q.Entry.ID })
				})
				if listed != (i >= 0) {
					t.Errorf("%s: needs.get lists the question for %s: %v; its addressed read has it: %v", what, h, listed, i >= 0)
				}
			}
		}
		check("no coordinator", cast["impl-1"], "pat")
		both := &workflow.Coordinators{Agents: []string{"lead-coord", "mute-coord"}, Roles: []string{"planner"}, Powers: map[string]bool{workflow.PowerQuestions: true}}
		name(both)
		check("the power on", cast["impl-1"], "pat", "lead-coord", "role-coord")
		check("its own", cast["lead-coord"], "pat", "role-coord")
		var d api.DecisionRaiseOut
		lead.Call("decision.raise", pa, map[string]any{"idempotency_key": "PA:hear:decision", "kind": "technical", "addressee": "any_human",
			"question": "Round per line or once?", "options": []any{map[string]any{"key": "A", "label": "Per line", "trade_off": "x"},
				map[string]any{"key": "B", "label": "Once", "trade_off": "y"}}, "recommendation": map[string]any{"option": "A", "reason": "z"}}).
			WantStatus(t, http.StatusCreated).JSON(t, &d)
		if evs := heard(cast["lead-coord"], d.EventSeq-1); len(evs) != 0 {
			t.Errorf("a decision for any person: lead-coord hears %v", evs)
		}
		// Answered, then open again: the question wakes whom it waits on
		// again, as when it was asked, and never the one who opened it.
		again := func(what string, by *apitest.Client, addressee string, reopen func(q string, version int64) int64, want ...string) {
			t.Helper()
			n++
			var q, a api.EntryAppendOut
			by.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:hear:" + itoa(n), "type": "question",
				"body": "Before or after tax?", "fields": map[string]any{"addressee": addressee}}).WantStatus(t, http.StatusCreated).JSON(t, &q)
			answers := lead
			if addressee != "any_human" {
				answers = cast["impl-1"]
			}
			answers.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:hear:a" + itoa(n), "type": "answer",
				"body": "After.", "fields": map[string]any{"target": q.Entry.ID}}).WantStatus(t, http.StatusCreated).JSON(t, &a)
			after := reopen(q.Entry.ID, q.Entry.Version+1)
			for h, c := range cast {
				evs := heard(c, after)
				i := slices.IndexFunc(evs, func(e api.Event) bool { return e.Type == "entry.state_set" && e.Object == q.Entry.ID })
				if hears := i >= 0; hears != slices.Contains(want, h) {
					t.Errorf("%s: %s hears the question open again: %v, want %v", what, h, hears, !hears)
				} else if words := map[bool]string{true: "a question to any person, which you may answer", false: "a question to you"}[addressee == "any_human"]; hears && h != "pat" && evs[i].Why != words {
					t.Errorf("%s: %s's why is %q", what, h, evs[i].Why)
				}
			}
		}
		by := func(c *apitest.Client) func(string, int64) int64 {
			return func(q string, version int64) int64 {
				t.Helper()
				var out api.EntrySetStateOut
				c.Call("entry.set_state", apitest.P{"key": key, "id": q}, map[string]any{"state": "open", "expected_version": version}).
					WantStatus(t, http.StatusOK).JSON(t, &out)
				return out.EventSeq - 1
			}
		}
		again("open again", cast["impl-1"], "any_human", by(cast["impl-1"]), "pat", "lead-coord", "role-coord")
		again("its own, open again", cast["lead-coord"], "any_human", by(cast["lead-coord"]), "pat", "role-coord")
		again("its own, opened again by who answered", cast["lead-coord"], "any_human", by(lead), "pat", "role-coord")
		again("to an agent", cast["lead-coord"], "impl-1", by(cast["lead-coord"]), "impl-1")
		again("to an agent, opened again by it", cast["lead-coord"], "impl-1", by(cast["impl-1"]))
		again("to a role", cast["lead-coord"], "role:implementer", by(cast["lead-coord"]), "impl-1")
		both.Powers = map[string]bool{workflow.PowerQuestions: false}
		name(both)
		check("the power off", cast["impl-1"], "pat")
	})
}
