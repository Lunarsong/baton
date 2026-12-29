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

// TestAgentQuestionOffersChoices (BAT-227): an agent's question whose body
// offers the person it goes to a choice (numbered options, "A or B?",
// "yes to all?", "which do you prefer") is kept, with one
// choices_as_question warning on body, whose fix raises a decision asking
// the question's addressee about the ticket, blocking nothing, then
// withdraws the question. A question for open information, one whose choice is only in
// code, a quote or a web address, one to an agent, to a role no person
// holds or to no one, which went to the coordinator, and a person's question
// are not warned. agent_check.counts counts
// each under asks. With agent_checks refuse the question is refused, 422
// choices_as_question with the fix but no withdrawal, and nothing is
// stored. Guards: choices_as_question_warning, agent_checks_agents_only,
// agent_checks_refuse.
func TestAgentQuestionOffersChoices(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alice := w.Human("alice", apitest.Member, apitest.PA)
		w.HumanWithRoles("rev", apitest.Member, []string{"reviewer"}, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.Agent("coord-1", "box-c", "coordinator")
		key := w.ticket(alice, apitest.PA)
		ask := func(c *apitest.Client, to, text string) api.EntryAppendOut {
			t.Helper()
			b := body{"type": "question", "body": text}
			if to != "" {
				b["fields"] = body{"addressee": to}
			}
			var out api.EntryAppendOut
			w.try(c, key, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		choices := func(vs []problem.Violation) []problem.Violation {
			var out []problem.Violation
			for _, v := range vs {
				if v.Code == problem.CodeChoicesAsQuestion {
					out = append(out, v)
				}
			}
			return out
		}
		raise := []string{"baton call decision.raise ws=PA", `"about":["` + key + `"]`, `"options":[{"key":"A"`}
		for _, c := range []struct{ to, text string }{
			{"alice", "Which rounding should the cart use?\n\n1. Per line\n2. Per cart"},
			{"any_human", "Should the receipt round per line or per cart?"},
			{"role:reviewer", "The cart, the receipt and the export are renamed. Yes to all?"},
			{"", "@alice the receipt can show the line totals, the cart total, or both. Which do you prefer?"},
		} {
			out := ask(impl, c.to, c.text)
			vs := choices(out.Warnings)
			if len(vs) != 1 || vs[0].Field != "body" {
				t.Fatalf("%q to %q: warnings %+v; want one choices_as_question on body", c.text, c.to, out.Warnings)
			}
			want := append(raise, "Then withdraw this question: baton call entry.set_state key="+key+" id="+out.Entry.ID, `"state":"withdrawn"`)
			if c.to != "" {
				want = append(want, `"addressee":"`+c.to+`"`)
			} else if strings.Contains(vs[0].Detail, `"addressee"`) {
				t.Errorf("%q: the fix names an addressee the question has not: %s", c.text, vs[0].Detail)
			}
			for _, s := range want {
				if !strings.Contains(vs[0].Detail, s) {
					t.Errorf("%q to %q: the fix lacks %q: %s", c.text, c.to, s, vs[0].Detail)
				}
			}
			// The decision blocks nothing the question did not.
			if strings.Contains(vs[0].Detail, `"blocks"`) {
				t.Errorf("%q to %q: the fix blocks the ticket: %s", c.text, c.to, vs[0].Detail)
			}
		}
		for _, c := range []struct {
			by       *apitest.Client
			to, text string
		}{
			{impl, "alice", "Where does the export write its log?"},
			{impl, "alice", "Did the nightly export finish or not?"},
			{impl, "alice", "Steps done:\n1. Rounded per line\n2. Updated the receipt\n\nWhere is the log?"},
			{impl, "alice", "Does `round(a) or round(b)` still compile for you?"},
			{impl, "alice", `Does the error read "retry or abort?" for you too?`},
			{impl, "alice", "Is https://example.com/round-or-cart the page you meant?"},
			{impl, "coord-1", "Should the cart round per line or per cart?"},
			{impl, "role:coordinator", "Should the cart round per line or per cart?"},
			{impl, "", "Should the cart round per line or per cart?"},
			{alice, "rev", "Should the cart round per line or per cart?"},
		} {
			if vs := choices(ask(c.by, c.to, c.text).Warnings); len(vs) != 0 {
				t.Errorf("%q to %q: warned %+v; want none", c.text, c.to, vs)
			}
		}

		var counts api.AgentCheckCountsOut
		w.lead.Call("agent_check.counts", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &counts)
		places := 0
		for _, a := range counts.Agents {
			for _, p := range a.Places {
				if p.Code == problem.CodeChoicesAsQuestion && p.Object == "entry" && p.Ticket == key {
					places++
				}
			}
			if a.Agent == "impl-1" && a.Asks != 4 {
				t.Errorf("agent_check.counts: impl-1 asks %d; want the 4 questions warned", a.Asks)
			}
		}
		if places != 4 {
			t.Errorf("agent_check.counts: %d choices_as_question places; want 4: %+v", places, counts.Agents)
		}

		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		questions := func() int {
			n := 0
			for _, e := range w.list(alice, key, nil).Entries {
				if e.Type == api.EntryQuestion {
					n++
				}
			}
			return n
		}
		before := questions()
		var p problem.Problem
		w.try(impl, key, body{"type": "question", "body": "Should it be per line or per cart?", "fields": body{"addressee": "alice"}}).
			WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		if p.Code != problem.CodeChoicesAsQuestion || len(p.Violations) != 1 || !strings.Contains(p.Violations[0].Detail, raise[0]) ||
			strings.Contains(p.Violations[0].Detail, "entry.set_state") {
			t.Errorf("the refusal: %+v; want choices_as_question with the decision.raise and no withdrawal", p)
		}
		if n := questions(); n != before {
			t.Errorf("questions after the refusal: %d; want %d, nothing stored", n, before)
		}
	})
}
