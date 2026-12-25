package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// codes are a reply's warnings as code:field, in order.
func codes(vs []problem.Violation) string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Code+":"+v.Field)
	}
	return strings.Join(out, ",")
}

// TestStepWarningsRule (R408): a step's measurement, a Done when naming a
// pull request and an issue in another tracker are warned; numbers inside
// words, a pull request's address in the text and plain outcomes are not.
func TestStepWarningsRule(t *testing.T) {
	for _, c := range []struct{ text, done, want string }{
		{"A shopper pays with a gift card at checkout", "In a test shop a gift card pays for an order", ""},
		{"S3 holds the backups for a week", "", ""},
		{"Cache each balance for 30 seconds", "", "step_measure:text"},
		{"Limit balance checks to 10 a minute per client", "", "step_measure:text"},
		{"Receipts say what the card paid", "Its pull request is merged and the receipt snapshot is updated.", "done_when_pull_request:done_when"},
		{"Receipts say what the card paid", "The PR lands", "done_when_pull_request:done_when"},
		{"Receipts say what the card paid", "See example.com/shop/web/pull/12 for the receipts", "done_when_pull_request:done_when"},
		{"Receipts say what the card paid", "Approved by a PRoduct owner", ""},
		{"Fix receipts, see example.com/shop/web/issues/88", "", "outside_tracker:text"},
		{"Receipts say what the card paid", "Closes tracker.example.com/browse/SHOP-12", "outside_tracker:done_when"},
	} {
		if got := codes(ticket.StepWarnings("text", c.text, "done_when", c.done)); got != c.want {
			t.Errorf("%q / %q: %q, want %q", c.text, c.done, got, c.want)
		}
	}
	if got := codes(ticket.TitleWarnings("title", "Fix receipts, see example.com/shop/web/issues/88")); got != "outside_tracker:title" {
		t.Errorf("a title naming an issue: %q", got)
	}
}

// TestArcPlanChecks (R408): an arc's step written as a pull request is
// warned where it is written, and the arc's move into plan review warns
// on a long plan, Done whens alike and steps with no ticket; a ticket's
// title naming an issue elsewhere is warned on create and update, and an
// agent's is refused where the agent checks say refuse.
func TestArcPlanChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("shaping", "Gift cards at checkout")
		add := func(key, text, done string) api.ItemAddOut {
			t.Helper()
			var out api.ItemAddOut
			w.lead.Call("item.add", apitest.P{"key": key}, body{"text": text, "done_when": done}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out
		}
		first := add(arc, "Cache each balance for 30 seconds", "Its pull request is merged and the cache test passes.")
		if got := codes(first.Warnings); got != "step_measure:text,done_when_pull_request:done_when" {
			t.Errorf("an arc's pull-request step: %q", got)
		}
		task := w.create(w.lead, apitest.PA, nil)
		if got := codes(add(task, "Cache each balance for 30 seconds", "Its pull request is merged.").Warnings); got != "" {
			t.Errorf("a task's item: %q, want none", got)
		}
		var upd api.ItemUpdateOut
		w.lead.Call("item.update", apitest.P{"key": arc, "id": first.Item.ID}, body{"expected_version": first.Item.Version,
			"fields": body{"done_when": "Closes example.com/shop/web/issues/88"}}).WantStatus(t, http.StatusOK).JSON(t, &upd)
		if got := codes(upd.Warnings); got != "outside_tracker:fields.done_when" {
			t.Errorf("item.update's done_when naming an issue: %q", got)
		}
		second := add(arc, "Check the card number before charging", "Its pull request is merged and the checksum tests pass.")
		for i := 3; i <= 9; i++ {
			add(arc, fmt.Sprintf("Piece %c of the work", 'a'+i), fmt.Sprintf("Its pull request is merged and the %c tests pass.", 'a'+i))
		}
		add(arc, "Finance sees every gift card charge", "") // a step with no Done when and no ticket
		w.create(w.lead, apitest.PA, body{"title": "Checksum on the client", "parent": arc, "fields": body{"from_item": second.Item.ID}})
		out := w.move(w.lead, arc, "plan-review", nil)
		if got := codes(out.Warnings); got != "plan_long:,steps_alike:,steps_without_tickets:" {
			t.Fatalf("into plan review: %q (%+v)", got, out.Warnings)
		}
		if d := out.Warnings[1].Detail; !strings.Contains(d, `8 open steps' Done whens start "Its pull request is merged and the…"`) {
			t.Errorf("steps_alike: %q", d)
		}
		if d := out.Warnings[2].Detail; !strings.HasPrefix(d, "9 steps have no ticket (steps 1, 3, 4, 5, 6 and 4 more)") {
			t.Errorf("steps_without_tickets: %q", d)
		}

		const title = "Fix receipts, see example.com/shop/web/issues/88"
		// The agent's title names an issue too, in other words than the
		// open tickets', so the find check does not refuse it (R414).
		const agentTitle = "Tax line missing from refund emails, see example.com/shop/web/issues/88"
		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"type": "task", "title": title, "summary": body{"goal": "Receipts are right."},
			"idempotency_key": "PA:title-issue"}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		if got := codes(made.Warnings); got != "outside_tracker:title" {
			t.Errorf("ticket.create's title naming an issue: %q", got)
		}
		var tu api.TicketUpdateOut
		w.lead.Call("ticket.update", apitest.P{"key": task}, body{"expected_version": w.version(task), "title": title}).WantStatus(t, http.StatusOK).JSON(t, &tu)
		if got := codes(tu.Warnings); got != "outside_tracker:title" {
			t.Errorf("ticket.update's title naming an issue: %q", got)
		}

		impl := w.Agent("impl-1", "box-a", "implementer")
		agentCreate := func(k string) *apitest.Response {
			return impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"type": "task", "title": agentTitle, "summary": body{"goal": "Receipts are right."}, "idempotency_key": k})
		}
		agentCreate("PA:agent-warned").WantStatus(t, http.StatusCreated)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		var p problem.Problem
		agentCreate("PA:agent-refused").WantStatus(t, http.StatusUnprocessableEntity).JSON(t, &p)
		if p.Code != problem.CodeOutsideTracker || len(p.Violations) != 1 {
			t.Errorf("an agent's title naming an issue, checks at refuse: %+v", p)
		}
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"type": "task", "title": title, "summary": body{"goal": "Receipts are right."},
			"idempotency_key": "PA:person-kept"}).WantStatus(t, http.StatusCreated)
	})
}

// TestArcChecksCounted (R408, R297): an agent's kept write the arc checks
// warn on is kept in agent_check, once for each code, so the Lint page
// counts it (agent_check.counts): a step's step_measure and
// done_when_pull_request on item.add and the arc's steps_without_tickets
// on its move into plan review under plans, and a plan's plan_long and
// steps_alike there too; a step's outside_tracker on item.update and a
// title's on ticket.create and ticket.update under trackers; a ticket it
// makes on no step of the arc's plan (ticket_without_step) under plans;
// each with its place. A person's warned step and an agent's refused one
// are not counted.
func TestArcChecksCounted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("shaping", "Gift cards at checkout")
		const measured, prDone = "Cache each balance for 30 seconds", "Its pull request is merged."
		w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "Hold each balance for 60 seconds", "done_when": prDone}).WantStatus(t, http.StatusCreated)
		plan := w.Agent("plan-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		plan.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		var first, second api.ItemAddOut
		plan.Call("item.add", apitest.P{"key": arc}, body{"idempotency_key": "PA:step:1", "text": measured, "done_when": prDone}).
			WantStatus(t, http.StatusCreated).JSON(t, &first)
		plan.Call("item.add", apitest.P{"key": arc}, body{"idempotency_key": "PA:step:2", "text": "Shoppers pay with a gift card", "done_when": "A shopper pays with one."}).
			WantStatus(t, http.StatusCreated).JSON(t, &second)
		plan.Call("item.update", apitest.P{"key": arc, "id": second.Item.ID}, body{"idempotency_key": "PA:step:2:done", "expected_version": second.Item.Version,
			"fields": body{"done_when": "Closes example.com/shop/web/issues/88"}}).WantStatus(t, http.StatusOK)
		var made api.TicketCreateOut
		plan.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"type": "task", "title": "Fix receipts, see example.com/shop/web/issues/88", "parent": arc,
			"summary": body{"goal": "Receipts are right."}, "idempotency_key": "PA:task"}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		task := made.Ticket.Key
		plan.Call("ticket.update", apitest.P{"key": task}, body{"idempotency_key": "PA:task:title", "expected_version": w.version(task),
			"title": "Fix receipts, see example.com/shop/web/issues/89"}).WantStatus(t, http.StatusOK)
		if got := codes(w.move(plan, arc, "plan-review", nil).Warnings); got != "steps_without_tickets:" {
			t.Errorf("the agent's move into plan review: %q", got)
		}
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)
		plan.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"type": "task", "title": "Fix totals, see example.com/shop/web/issues/90",
			"summary": body{"goal": "Totals are right."}, "idempotency_key": "PA:refused"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeOutsideTracker)
		// A plan's plan_long and steps_alike, kept as the move into plan
		// review keeps steps_without_tickets: workspace counts them by its
		// own copies of ticket's codes, which must count them under plans.
		for _, code := range []string{ticket.WarnPlanLong, ticket.WarnStepsAlike} {
			if _, err := w.Store().W.ExecContext(context.Background(), `INSERT INTO agent_check (workspace_id, actor_id, code, object, object_id, ticket_id, created_at)
				SELECT workspace_id, actor_id, ?, object, object_id, ticket_id, created_at FROM agent_check WHERE code = ?`, code, ticket.WarnStepsWithoutTickets); err != nil {
				t.Fatal(err)
			}
		}

		var out api.AgentCheckCountsOut
		w.lead.Call("agent_check.counts", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Agents) != 1 {
			t.Fatalf("agent_check.counts: %+v; want plan-1 alone", out.Agents)
		}
		if a := out.Agents[0]; a.Agent != "plan-1" || a.Plans != 6 || a.Trackers != 3 || a.Asks+a.Pictures+a.Answers != 0 {
			t.Errorf("plan-1's counts: %+v; want plans 6 and trackers 3, nothing else", a)
		}
		var places []string
		for _, p := range out.Agents[0].Places {
			places = append(places, p.Code+" "+p.Object+" "+p.Ticket+" "+p.Item)
		}
		slices.Sort(places)
		if want := []string{
			"done_when_pull_request item " + arc + " " + first.Item.ID,
			"outside_tracker item " + arc + " " + second.Item.ID,
			"outside_tracker ticket " + task + " ",
			"outside_tracker ticket " + task + " ",
			"plan_long plan " + arc + " ",
			"step_measure item " + arc + " " + first.Item.ID,
			"steps_alike plan " + arc + " ",
			"steps_without_tickets plan " + arc + " ",
			"ticket_without_step ticket " + task + " ",
		}; !slices.Equal(places, want) {
			t.Errorf("plan-1's places:\n%s\nwant\n%s", strings.Join(places, "\n"), strings.Join(want, "\n"))
		}
	})
}

// TestAgentStepRefused (R408): where agent checks say refuse, a planner
// agent's arc step whose Done when names a pull request (item.add), its
// step edit naming an issue in another tracker (item.update) and its
// ticket title naming one (ticket.update) are refused 422 with the
// warning's code, and nothing is stored; a measurement stays a warning.
// Under warn, the same step is kept with its warning.
func TestAgentStepRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("shaping", "Gift cards at checkout")
		plan := w.Agent("plan-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		plan.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		const prDone = "Its pull request is merged."
		var kept api.ItemAddOut
		plan.Call("item.add", apitest.P{"key": arc}, body{"idempotency_key": "PA:step:1", "text": "Shoppers pay with a gift card", "done_when": prDone}).
			WantStatus(t, http.StatusCreated).JSON(t, &kept)
		if got := codes(kept.Warnings); got != "done_when_pull_request:done_when" {
			t.Errorf("an agent's step under warn: %q", got)
		}
		task := w.create(plan, apitest.PA, nil)
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		cfg.Config.AgentChecks = "refuse"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).WantStatus(t, http.StatusOK)

		plan.Call("item.add", apitest.P{"key": arc}, body{"idempotency_key": "PA:step:2", "text": "Finance sees every gift card charge", "done_when": prDone}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDoneWhenPullRequest)
		var measured api.ItemAddOut
		plan.Call("item.add", apitest.P{"key": arc}, body{"idempotency_key": "PA:step:3", "text": "Balances show within 30 seconds", "done_when": "A shopper sees the balance."}).
			WantStatus(t, http.StatusCreated).JSON(t, &measured)
		if got := codes(measured.Warnings); got != "step_measure:text" {
			t.Errorf("an agent's measured step, checks at refuse: %q, want the warning alone", got)
		}
		plan.Call("item.update", apitest.P{"key": arc, "id": measured.Item.ID}, body{"idempotency_key": "PA:step:3:done", "expected_version": measured.Item.Version,
			"fields": body{"done_when": "Closes example.com/shop/web/issues/88"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeOutsideTracker)
		plan.Call("ticket.update", apitest.P{"key": task}, body{"idempotency_key": "PA:task:title", "expected_version": w.version(task), "title": "Fix receipts, see example.com/shop/web/issues/88"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeOutsideTracker)
		var list api.ItemListOut
		w.lead.Call("item.list", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 2 || list.Items[1].DoneWhen != "A shopper sees the balance." {
			t.Errorf("after the refusals: %+v; want the two kept steps, unchanged", list.Items)
		}
		if got := w.get(w.lead, task, nil).Ticket.Title; strings.Contains(got, "issues/88") {
			t.Errorf("the refused title was stored: %q", got)
		}
	})
}

// TestStepsAtOnePosition: item.add's position is the page's place, so two
// steps may share one, and item.list puts the one touched last first. The
// places a warning counts, the order tickets are made in and the steps a
// refusal names follow that order.
func TestStepsAtOnePosition(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := func(state string) (arc string, listed []string) {
			arc = w.arcIn(state, "Gift cards at checkout")
			w.planItem(arc, "A shopper pays with a gift card at checkout", "")
			w.planItem(arc, "A gift card and a bank card can share one order", "")
			w.lead.Call("item.add", apitest.P{"key": arc}, body{"text": "Finance sees every gift card charge", "position": 1}).WantStatus(t, http.StatusCreated)
			var out api.ItemListOut
			w.lead.Call("item.list", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, it := range out.Items {
				listed = append(listed, it.ID)
			}
			return arc, listed
		}

		arc, listed := plan("shaping")
		w.create(w.lead, apitest.PA, body{"title": "Gift card number field", "parent": arc, "fields": body{"from_item": listed[1]}})
		out := w.move(w.lead, arc, "plan-review", nil)
		if len(out.Warnings) != 1 || !strings.HasPrefix(out.Warnings[0].Detail, "2 steps have no ticket (steps 1 and 3)") {
			t.Errorf("into plan review: %+v; want steps 1 and 3 to have no ticket", out.Warnings)
		}

		arc, listed = plan("plan-review")
		loose := w.create(w.lead, apitest.PA, body{"title": "Look after the help desk", "parent": arc})
		fix := w.lead.Call("ticket.update", apitest.P{"key": loose}, body{"expected_version": w.version(loose), "fields": body{"from_item": "i_00000000000000000000000000"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference).Fix
		if want := strings.Join(listed, ", "); !strings.Contains(fix, want) {
			t.Errorf("the refusal's fix %q; want the open steps as listed, %s", fix, want)
		}
		var made api.ItemMakeTicketsOut
		w.lead.Call("item.make_tickets", apitest.P{"key": arc}, body{"idempotency_key": "PA:make:places"}).WantStatus(t, http.StatusOK).JSON(t, &made)
		var from []string
		for _, m := range made.Tickets {
			from = append(from, m.Item)
		}
		if !slices.Equal(from, listed) {
			t.Errorf("tickets made from %v; want the list's order %v", from, listed)
		}
	})
}
