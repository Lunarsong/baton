package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMakeTicketsFromSteps (R408): item.make_tickets makes a ticket from
// each open step of an arc that has none, in the plan's order, titled from
// its step, the arc its parent and fields.from_item the step; a step with
// a ticket, a done step and a dropped one are left. A second call makes
// none, a retry with its key replays, and anything but an arc, or a
// viewer, is refused.
func TestMakeTicketsFromSteps(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Gift cards at checkout")
		a := w.planItem(arc, "A shopper pays with a gift card at checkout", "")
		b := w.planItem(arc, "A gift card and a bank card can share one order", "")
		done := w.planItem(arc, "Receipts say what the gift card paid", "")
		gone := w.planItem(arc, "Finance gets a report", "")
		e := w.planItem(arc, "Finance sees every gift card charge", "")
		had := w.create(w.lead, apitest.PA, body{"title": "Gift card number field", "parent": arc, "fields": body{"from_item": a}})
		for id, state := range map[string]string{done: "done", gone: "dropped"} {
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE item SET state = ? WHERE id = ?", state, id); err != nil {
				t.Fatal(err)
			}
		}
		mk := func(c *apitest.Client, key, idem string) *apitest.Response {
			return c.Call("item.make_tickets", apitest.P{"key": key}, body{"idempotency_key": idem})
		}
		var out api.ItemMakeTicketsOut
		mk(w.lead, arc, "PA:make:1").WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Tickets) != 2 || out.Tickets[0].Item != b || out.Tickets[1].Item != e {
			t.Fatalf("made %+v; want a ticket from %s, then one from %s", out.Tickets, b, e)
		}
		for i, want := range []string{"A gift card and a bank card can share one order", "Finance sees every gift card charge"} {
			got := w.get(w.lead, out.Tickets[i].Key, nil).Ticket
			if got.Title != want || got.Parent != arc || got.Fields["from_item"] != out.Tickets[i].Item || got.Version != 1 || out.Tickets[i].Version != 1 {
				t.Errorf("ticket %d: %q under %q from %v at version %d; want %q under %s from %s at 1", i, got.Title, got.Parent, got.Fields["from_item"], got.Version, want, arc, out.Tickets[i].Item)
			}
		}
		if out.EventSeq == 0 {
			t.Error("event_seq 0; want the last ticket.created's")
		}
		under := func() int {
			var n int
			_, number := splitKey(t, arc)
			if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM ticket c JOIN ticket p ON p.id = c.parent_id WHERE p.workspace_id = ? AND p.number = ?",
				w.WS(apitest.PA), number).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		if n := under(); n != 3 {
			t.Errorf("%d tickets under %s; want 3", n, arc)
		}
		// Every open step has one now: a second call makes none, whoever
		// sends it (here a member who made none of them).
		var again api.ItemMakeTicketsOut
		mk(w.Human("mika", apitest.Member, apitest.PA), arc, "PA:make:2").WantStatus(t, http.StatusOK).JSON(t, &again)
		if len(again.Tickets) != 0 {
			t.Errorf("the second call made %+v; want none", again.Tickets)
		}
		// A retry with the first key replays its answer and makes nothing.
		var replay api.ItemMakeTicketsOut
		mk(w.lead, arc, "PA:make:1").WantStatus(t, http.StatusOK).JSON(t, &replay)
		if len(replay.Tickets) != 2 || replay.Tickets[0].Key != out.Tickets[0].Key {
			t.Errorf("the retry answered %+v; want the first answer %+v", replay.Tickets, out.Tickets)
		}
		if n := under(); n != 3 {
			t.Errorf("after the second call and the retry: %d tickets under %s; want 3", n, arc)
		}
		// A ticket that is no arc has no steps to make tickets from.
		p := mk(w.lead, had, "PA:make:3").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Field != "key" {
			t.Errorf("refused on %q; want key", p.Field)
		}
		// A viewer may make no ticket.
		mk(w.Human("vera", apitest.Viewer, apitest.PA), arc, "PA:make:4").WantStatus(t, http.StatusForbidden)
	})
}

// ticketsUnder counts the tickets whose parent is key, in PA.
func (w *world) ticketsUnder(key string) int {
	w.t.Helper()
	var n int
	_, number := splitKey(w.t, key)
	if err := w.Store().W.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM ticket c JOIN ticket p ON p.id = c.parent_id WHERE p.workspace_id = ? AND p.number = ?",
		w.WS(apitest.PA), number).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// TestMakeTicketsOnClosedArc (R408): a done or dropped arc's open step
// gets no ticket from item.make_tickets: ticket_closed, as item.add
// refuses an item there.
func TestMakeTicketsOnClosedArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, st := range []string{"done", "dropped"} {
			arc := w.arcIn("plan-review", "Gift card refunds, "+st)
			w.planItem(arc, "A refund goes back to the gift card", "")
			w.setState(arc, st)
			p := w.lead.Call("item.make_tickets", apitest.P{"key": arc}, body{"idempotency_key": "PA:closed:" + st}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed)
			if want := fmt.Sprintf("%s is %s: no ticket is made from its steps.", arc, map[string]string{"done": "Done, a done state", "dropped": "Dropped, a closed state"}[st]); p.Detail != want {
				t.Errorf("%s arc: %q; want %q", st, p.Detail, want)
			}
			// The one refusal is item.make_tickets's own: no step's create
			// is loaded, so ticket.create's refusal on fields.from_item
			// (arcClosed) adds nothing.
			if p.Field != "" || len(p.Violations) != 1 || p.Violations[0].Field != "" {
				t.Errorf("%s arc: field %q, violations %v; want make_tickets's refusal alone", st, p.Field, p.Violations)
			}
			if n := w.ticketsUnder(arc); n != 0 {
				t.Errorf("%s arc: %d tickets made; want none", st, n)
			}
		}
	})
}

// TestMakeTicketsRefusedOnce (R408): when the tickets made from the steps
// are refused, item.make_tickets refuses once. A first state that needs a
// field gives one problem that names the field, the steps by their number
// in the plan (a done step keeps its number, a dropped one has none, and
// past five they are counted) and a fix, and nothing is made. A first
// state's required_one_of is worded as ticket.create words it: each set's
// fields joined by "and", the sets by "or", after the plain fields.
func TestMakeTicketsRefusedOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Gift cards at checkout")
		done := w.planItem(arc, "A shopper pays with a gift card at checkout", "")
		dropped := w.planItem(arc, "Gift cards pay for shipping", "")
		w.planItem(arc, "A gift card and a bank card can share one order", "")
		w.planItem(arc, "Receipts say what the gift card paid", "")
		for id, st := range map[string]string{done: "done", dropped: "dropped"} {
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE item SET state = ? WHERE id = ?", st, id); err != nil {
				t.Fatal(err)
			}
		}
		many := w.arcIn("plan-review", "Gift card reports")
		for i := range 6 {
			w.planItem(many, fmt.Sprintf("Finance sees gift card report %d", i+1), "")
		}
		enum := func(vs ...any) map[string]any { return map[string]any{"type": "enum", "values": vs} }
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			f := cfg["fields"].(map[string]any)
			f["severity"], f["area"], f["component"] = enum("low", "high"), enum("web", "server"), enum("cart", "receipt")
		})
		// detail and fix: %[1]s the steps, %[2]s the arc.
		for _, k := range []struct {
			rule            string
			required, oneOf []any
			violations      []string
			detail, fix     string
		}{
			{"required_fields", []any{"severity"}, nil, []string{"required_fields_missing fields.severity"},
				"No ticket is made from %[1]s of %[2]s: a ticket starts in Backlog, which needs fields.severity, and one made from a step has its title alone.",
				"Make each ticket with ticket.create, its parent %[2]s and fields.from_item its step, filling fields.severity; or take fields.severity off what backlog requires in the config."},
			{"required_one_of", nil, []any{[]any{"severity"}, []any{"area"}}, []string{"required_fields_missing fields.severity", "required_fields_missing fields.area"},
				"No ticket is made from %[1]s of %[2]s: one made from a step has its title alone, and a ticket starts in Backlog, which needs fields.severity, or fields.area.",
				"Take them off what backlog requires in the config, or make each ticket with ticket.create, its parent %[2]s and fields.from_item its step, filling fields.severity, or fields.area."},
			{"both", []any{"severity"}, []any{[]any{"area"}, []any{"component"}}, []string{"required_fields_missing fields.severity", "required_fields_missing fields.area", "required_fields_missing fields.component"},
				"No ticket is made from %[1]s of %[2]s: one made from a step has its title alone, and a ticket starts in Backlog, which needs fields.severity; and fields.area, or fields.component.",
				"Take them off what backlog requires in the config, or make each ticket with ticket.create, its parent %[2]s and fields.from_item its step, filling fields.severity; and fields.area, or fields.component."},
			// The goal is filled from the step (S3 b), so only the field
			// is named.
			{"goal_and_field", []any{"summary.goal", "severity"}, nil, []string{"required_fields_missing fields.severity"},
				"No ticket is made from %[1]s of %[2]s: a ticket starts in Backlog, which needs fields.severity, and one made from a step has its title and goal alone, both its step's text.",
				"Make each ticket with ticket.create, its parent %[2]s and fields.from_item its step, filling fields.severity; or take fields.severity off what backlog requires in the config."},
		} {
			w.setConfig(apitest.PA, func(cfg map[string]any) {
				st := state(t, cfg, "backlog")
				delete(st, "required_fields")
				delete(st, "required_one_of")
				if k.required != nil {
					st["required_fields"] = k.required
				}
				if k.oneOf != nil {
					st["required_one_of"] = k.oneOf
				}
			})
			for _, c := range []struct{ arc, which string }{{arc, "steps 2 and 3"}, {many, "6 steps"}} {
				p := w.lead.Call("item.make_tickets", apitest.P{"key": c.arc}, body{"idempotency_key": "PA:needs:" + k.rule + ":" + c.arc}).
					WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
				wantViolations(t, p, k.violations...)
				if want := fmt.Sprintf(k.detail, c.which, c.arc); p.Detail != want {
					t.Errorf("%s: detail %q; want %q", k.rule, p.Detail, want)
				}
				if want := fmt.Sprintf(k.fix, c.which, c.arc); p.Fix != want {
					t.Errorf("%s: fix %q; want %q", k.rule, p.Fix, want)
				}
				if n := w.ticketsUnder(c.arc); n != 0 {
					t.Errorf("%s: %d tickets made; want none", c.arc, n)
				}
			}
		}
	})
}

// TestMakeTicketsGoalFromStep (R408): where the first state needs a goal,
// item.make_tickets gives each ticket its step's text as its goal, as baton
// step ticket does, and refuses none for want of it.
func TestMakeTicketsGoalFromStep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Gift cards at checkout")
		steps := []string{"A shopper pays with a gift card at checkout", "Receipts say what the gift card paid"}
		for _, s := range steps {
			w.planItem(arc, s, "")
		}
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			state(t, cfg, "backlog")["required_fields"] = []any{"summary.goal"}
		})
		var out api.ItemMakeTicketsOut
		w.lead.Call("item.make_tickets", apitest.P{"key": arc}, body{"idempotency_key": "PA:goal"}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Tickets) != len(steps) {
			t.Fatalf("made %+v; want a ticket from each of the %d steps", out.Tickets, len(steps))
		}
		for i, want := range steps {
			_, number := splitKey(t, out.Tickets[i].Key)
			var goal string
			if err := w.Store().W.QueryRowContext(context.Background(), "SELECT s.goal FROM summary s JOIN ticket k ON k.id = s.ticket_id WHERE k.workspace_id = ? AND k.number = ?",
				w.WS(apitest.PA), number).Scan(&goal); err != nil {
				t.Fatal(err)
			}
			if goal != want {
				t.Errorf("%s's goal %q; want its step's text %q", out.Tickets[i].Key, goal, want)
			}
		}
	})
}

// TestMakeTicketsTitleOutsideTracker (R408): a step whose text names an
// issue in another tracker gives its ticket a title ticket.create warns
// on. Where agent checks say refuse, an agent's command is refused once,
// naming the step, and makes no ticket; a refusal of every step for a
// field names it too. A person's tickets are made, each warning under its
// ticket's place in tickets.
func TestMakeTicketsTitleOutsideTracker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Gift card refunds")
		w.planItem(arc, "A shopper pays with a gift card at checkout", "")
		w.planItem(arc, "Refunds go back to the card, as example.com/shop/web/issues/88 asks", "")
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["agent_checks"] = "refuse" })
		mk := func(c *apitest.Client, idem string) *apitest.Response {
			return c.Call("item.make_tickets", apitest.P{"key": arc}, body{"idempotency_key": idem})
		}
		step2 := func(vs []problem.Violation) bool {
			for _, x := range vs {
				if x.Code == problem.CodeOutsideTracker && x.Field == "title" && strings.HasPrefix(x.Detail, "Step 2: ") {
					return true
				}
			}
			return false
		}
		var p problem.Problem
		mk(impl, "PA:titles:agent").WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		want := fmt.Sprintf("No ticket is made from %s's steps: the text of step 2, the title of the ticket made from it, names an issue outside Baton, and this workspace refuses an agent's write the agent checks find (agent_checks: refuse); nothing was stored.", arc)
		if p.Code != problem.CodeOutsideTracker || p.Detail != want || len(p.Violations) != 1 || !step2(p.Violations) {
			t.Errorf("an agent's tickets, step 2 naming an issue: %+v", p)
		}
		if n := w.ticketsUnder(arc); n != 0 {
			t.Errorf("an agent's refused tickets: %d made; want none", n)
		}

		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["fields"].(map[string]any)["severity"] = map[string]any{"type": "enum", "values": []any{"low", "high"}}
			state(t, cfg, "backlog")["required_fields"] = []any{"severity"}
		})
		mk(impl, "PA:titles:agent-field").WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		if p.Code != problem.CodeRequiredFieldsMissing || !strings.HasPrefix(p.Detail, fmt.Sprintf("No ticket is made from steps 1 and 2 of %s: a ticket starts in Backlog, which needs fields.severity", arc)) ||
			!strings.HasSuffix(p.Detail, " The text of step 2 also names an issue outside Baton, which this workspace refuses from an agent (agent_checks: refuse).") || !step2(p.Violations) {
			t.Errorf("an agent's tickets refused for a field, step 2 naming an issue: %+v", p)
		}
		w.setConfig(apitest.PA, func(cfg map[string]any) { delete(state(t, cfg, "backlog"), "required_fields") })

		var out api.ItemMakeTicketsOut
		mk(w.lead, "PA:titles:person").WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Tickets) != 2 || len(out.Warnings) != 1 || out.Warnings[0].Code != problem.CodeOutsideTracker || out.Warnings[0].Field != "tickets[1].title" {
			t.Errorf("a person's tickets: %+v, warnings %+v; want two, step 2's title warned as tickets[1].title", out.Tickets, out.Warnings)
		}
	})
}
