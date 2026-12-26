package needs_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// closedSource is the Check source of a project being built whose every
// ticket is closed (BAT-283), written out as stepsSource is.
const closedSource = "tickets_closed"

// about are c's Check rows about the ticket key, each as source/code.
func about(t *testing.T, c *apitest.Client, key string) ([]api.CheckRow, string) {
	t.Helper()
	var rows []api.CheckRow
	var said []string
	for _, r := range section(t, needs(t, c, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
		if r.Ticket == key {
			rows, said = append(rows, r), append(said, r.Source+"/"+r.Code)
		}
	}
	return rows, strings.Join(said, " ")
}

// closeTicket closes the ticket key as lead, as not done.
func closeTicket(t *testing.T, w *world, key string) {
	t.Helper()
	w.Clock.Advance(time.Second)
	w.move(w.lead, key, "wont-fix", body{"fields": body{"wont_fix_reason": "Covered by another."}})
}

// TestTicketsClosedLine (BAT-283): a project in Building has a Check line
// once its last open ticket closes, and not before, for the agent that
// planned it, with the move into Checking, and for the person that agent
// answers to; nobody else has one. With its steps settled it has that one
// line and no Not moved row, which before the last close told the agent to
// make a move that is refused. A step with no ticket keeps the steps' line
// instead. The line goes while a ticket is open and once the project is in
// Checking. Guards check_tickets_closed and items_settled_built.
func TestTicketsClosedLine(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc, steps := arcPlan(t, w, "Gift cards at checkout", 3, true)
		one, two := stepTicket(t, w, arc, steps[0]), stepTicket(t, w, arc, steps[1])
		says := func(when, lead, impl string) {
			t.Helper()
			for _, c := range []struct {
				who  string
				c    *apitest.Client
				want string
			}{{"lead", w.lead, lead}, {"impl-1", w.impl, impl}, {"pat", w.pat, ""}} {
				if _, got := about(t, c.c, arc); got != c.want {
					t.Fatalf("%s: %s's Check has %q for %s, want %q", when, c.who, got, arc, c.want)
				}
			}
			// The project's page has its button by these two reads (builtMove in web/src/lib/arcActions.ts).
			var got api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			var items api.ItemListOut
			w.lead.Call("item.list", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &items)
			n := got.Rollup.States
			page := len(n) > 0 && n["done"]+n["closed"] == childCount(n) && !slices.ContainsFunc(items.Items, func(i api.ItemRow) bool { return i.State == "open" && i.MadeCount == 0 })
			if page != strings.HasPrefix(lead, closedSource) {
				t.Fatalf("%s: the page's button is there: %v; lead's line is %q (rollup %v)", when, page, lead, n)
			}
		}
		closeTicket(t, w, one)
		closeTicket(t, w, two)
		says("a step has no ticket", stepsSource+"/planner", stepsSource+"/planner")
		three := stepTicket(t, w, arc, steps[2])
		says("a ticket is open", "", "")
		for _, s := range steps {
			settleStep(t, w, arc, s, "done")
		}
		w.Clock.Advance(25 * time.Hour)
		w.impl = w.Agent("impl-1", "box-a", "implementer")
		w.impl.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		says("its steps are settled and a ticket is open", "", "")
		closeTicket(t, w, three)
		says("every ticket is closed", closedSource+"/planner", closedSource+"/planner")

		rows, _ := about(t, w.lead, arc)
		if r := rows[0]; r.What != "every ticket is closed · move it to Checking" || r.Title != "Gift cards at checkout" || r.State != "building" || r.Actor != "impl-1" ||
			r.At != w.Clock.NowMs() || r.Group != fmt.Sprintf("g%d.%s.%s", w.WS(apitest.PA), closedSource, arcID(t, w, arc)) || r.Truncated {
			t.Errorf("lead's line: %+v", r)
		}
		rows, _ = about(t, w.impl, arc)
		if r := rows[0]; r.What != "every ticket is closed · move it to Checking" || r.Move != "move it to checking" {
			t.Errorf("impl-1's own row, holding it: %+v", r)
		}
		w.impl.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Every piece is in.", "release": true}).WantSuccess(t)
		rows, _ = about(t, w.impl, arc)
		var got api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if len(rows) != 1 || rows[0].Move != api.TakeCommand(arc, "checking", got.Ticket.Version) {
			t.Errorf("impl-1's own row, not holding it: %+v", rows)
		}

		four := childOf(t, w, arc)
		if _, got := about(t, w.impl, arc); got != "" {
			t.Fatalf("a ticket opened: impl-1's Check has %q", got)
		}
		closeTicket(t, w, four)
		if _, got := about(t, w.impl, arc); got != closedSource+"/planner" {
			t.Fatalf("it closed: impl-1's Check has %q", got)
		}
		w.move(w.lead, arc, "checking", nil)
		if _, got := about(t, w.impl, arc); got != "" {
			t.Fatalf("in Checking: impl-1's Check has %q", got)
		}
	})
}

// childCount is how many tickets a rollup's states count.
func childCount(states map[string]int) int {
	n := 0
	for _, x := range states {
		n += x
	}
	return n
}

// childOf makes a ticket on no step under arc, as lead.
func childOf(t *testing.T, w *world, arc string) string {
	t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("child"), "title": "One more thing", "parent": arc}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Ticket.Key
}

// TestTicketsClosedAcknowledge (BAT-283): a person acknowledges a project's
// line alone; it stays away, and comes back once another ticket of the
// project has opened and closed. Check's own cursor, moved past the last
// close while a step still had no ticket, does not hide it. Guard
// check_tickets_closed_again.
func TestTicketsClosedAcknowledge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc, steps := arcPlan(t, w, "Gift cards at checkout", 2, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		w.Clock.Advance(time.Hour)
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": w.Clock.NowMs(), "id": "e1.1"}).WantSuccess(t)
		settleStep(t, w, arc, steps[1], "dropped")
		rows, got := about(t, w.lead, arc)
		if got != closedSource+"/planner" {
			t.Fatalf("Check's cursor passed the line: %q", got)
		}
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "group": rows[0].Group, "at": rows[0].At, "id": rows[0].ID}).WantSuccess(t)
		if _, got := about(t, w.lead, arc); got != "" {
			t.Fatalf("acknowledged: %q", got)
		}
		closeTicket(t, w, childOf(t, w, arc))
		if _, got := about(t, w.lead, arc); got != closedSource+"/planner" {
			t.Fatalf("another ticket closed since: %q", got)
		}
	})
}

// TestTicketsClosedOthers (BAT-283): once the planner's connection is
// revoked and nobody holds the project, its line goes to the person it is
// assigned to, and with no such person to the one who asked for its plan.
// While its planner is there, neither has one. Guard
// check_tickets_closed_other.
func TestTicketsClosedOthers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := w.Agent("plan-1", "box-p", "implementer", apitest.RunBy("pat"))
		arc, steps := arcPlanBy(t, w, plan, "Gift cards at checkout", 1, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		both := func(when, lead, pat string) {
			t.Helper()
			if _, got := about(t, w.lead, arc); got != lead {
				t.Errorf("%s: lead has %q, want %q", when, got, lead)
			}
			if _, got := about(t, w.pat, arc); got != pat {
				t.Errorf("%s: pat has %q, want %q", when, got, pat)
			}
		}
		both("plan-1 is there", "", closedSource+"/planner")
		w.lead.Call("connection.revoke", apitest.P{"handle": plan.Handle, "id": plan.ConnectionID}, body{"reason": "Its host is retired."}).WantStatus(t, http.StatusOK)
		both("plan-1's connection is revoked", closedSource+"/asker", "")
		var got api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		w.lead.Call("ticket.update", apitest.P{"key": arc}, body{"expected_version": got.Ticket.Version, "assignees": []string{"pat"}}).WantSuccess(t)
		both("it is assigned to pat", "", closedSource+"/assignee")
		if rows, _ := about(t, w.pat, arc); len(rows) == 1 && rows[0].Actor != "pat" {
			t.Errorf("pat's line names %q, want pat", rows[0].Actor)
		}
		var gone struct {
			Member struct {
				Version int64 `json:"version"`
			} `json:"member"`
		}
		w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": "pat"}, nil).WantStatus(t, http.StatusOK).JSON(t, &gone)
		w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "pat"}, body{"expected_version": gone.Member.Version}).WantStatus(t, http.StatusOK)
		both("pat left the workspace", closedSource+"/asker", "")
	})
}

// TestTicketsClosedPersonDisabled (BAT-283): a planner whose connection
// lives on, but whose person can no longer sign in, tells no person: the one
// who asked for the plan has the line, and not while the planner holds the
// project. Guard check_tickets_closed_other.
func TestTicketsClosedPersonDisabled(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := w.Agent("plan-1", "box-p", "implementer", apitest.RunBy("pat"))
		arc, steps := arcPlanBy(t, w, plan, "Gift cards at checkout", 1, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		w.exec("UPDATE actor SET disabled_at = ? WHERE handle = 'pat'", w.Clock.NowMs())
		if _, got := about(t, w.lead, arc); got != "" {
			t.Errorf("plan-1 holds it: lead has %q", got)
		}
		plan.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Every piece is in.", "release": true}).WantSuccess(t)
		if rows, got := about(t, w.lead, arc); !strings.Contains(got, closedSource+"/asker") {
			t.Errorf("nobody holds it: lead has %+v", rows)
		}
	})
}

// TestStepsWithoutTicketsOthers (BAT-283): a project's steps line is its
// planner's while the planner can act, though the project is assigned to a
// person, and goes as tickets_closed does once the planner's connection is
// revoked: to the person it is assigned to, else to the one who asked for its
// plan, with its tickets closed, open or none made yet. Guard
// check_tickets_closed_other.
func TestStepsWithoutTicketsOthers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := w.Agent("plan-1", "box-p", "implementer", apitest.RunBy("pat"))
		arc, steps := arcPlanBy(t, w, plan, "Gift cards at checkout", 2, true)
		none, _ := arcPlanBy(t, w, plan, "Receipts by email", 2, true)
		one := stepTicket(t, w, arc, steps[0])
		for _, k := range []string{arc, none} {
			plan.Call("handoff.write", apitest.P{"key": k}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Approved.", "release": true}).WantSuccess(t)
		}
		all := func(when, key, lead, pat string) {
			t.Helper()
			for _, c := range []struct {
				c    *apitest.Client
				want string
			}{{w.lead, lead}, {w.pat, pat}} {
				if _, got := about(t, c.c, key); got != c.want {
					t.Errorf("%s: %s has %q for %s, want %q", when, c.c.Handle, got, key, c.want)
				}
			}
		}
		assign := func(who ...string) {
			t.Helper()
			var got api.TicketGetOut
			w.lead.Call("ticket.get", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			w.lead.Call("ticket.update", apitest.P{"key": arc}, body{"expected_version": got.Ticket.Version, "assignees": append([]string{}, who...)}).WantSuccess(t)
		}
		assign("lead")
		all("plan-1 is there", arc, "", stepsSource+"/planner")
		all("plan-1 is there", none, "", stepsSource+"/planner")
		w.lead.Call("connection.revoke", apitest.P{"handle": plan.Handle, "id": plan.ConnectionID}, body{"reason": "Its host is retired."}).WantStatus(t, http.StatusOK)
		all("plan-1's connection is revoked, a ticket open", arc, stepsSource+"/assignee", "")
		all("plan-1's connection is revoked, no ticket made", none, stepsSource+"/asker", "")
		closeTicket(t, w, one)
		all("its ticket is closed", arc, stepsSource+"/assignee", "")
		if rows, _ := about(t, w.lead, arc); len(rows) == 1 && (rows[0].Count != 1 || rows[0].Actor != "lead" || rows[0].Title != "Gift cards at checkout") {
			t.Errorf("lead's line: %+v", rows[0])
		}
		assign("pat")
		all("it is assigned to pat", arc, "", stepsSource+"/assignee")
		assign()
		all("it is assigned to nobody", arc, stepsSource+"/asker", "")
		settleStep(t, w, arc, steps[1], "dropped")
		all("the step is dropped", arc, closedSource+"/asker", "")
	})
}

// TestTicketsClosedViewer (BAT-283): a person who may only view the
// workspace, and so cannot move the project, is passed over though their
// agent planned it or it is assigned to them, and the one who asked for its
// plan has the line. Guard check_arc_line_viewer.
func TestTicketsClosedViewer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := w.Agent("plan-1", "box-p", "implementer", apitest.RunBy("pat"))
		arc, steps := arcPlanBy(t, w, plan, "Gift cards at checkout", 1, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		plan.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Every piece is in.", "release": true}).WantSuccess(t)
		if _, got := about(t, w.pat, arc); got != closedSource+"/planner" {
			t.Fatalf("pat may write: pat has %q", got)
		}
		var got api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		w.lead.Call("ticket.update", apitest.P{"key": arc}, body{"expected_version": got.Ticket.Version, "assignees": []string{"pat"}}).WantSuccess(t)
		w.exec("UPDATE membership SET access = 'viewer' WHERE workspace_id = ? AND actor_id = ?", w.WS(apitest.PA), w.ActorID("pat"))
		if _, got := about(t, w.pat, arc); got != "" {
			t.Errorf("pat may only view: pat has %q", got)
		}
		if _, got := about(t, w.lead, arc); got != closedSource+"/asker" {
			t.Errorf("pat may only view: lead, who asked for the plan, has %q", got)
		}
	})
}

// TestTicketsClosedNone (BAT-283): a project being built with no ticket,
// whose steps were ticked by hand, is still Not moved and says nothing of
// tickets; one whose ticket is done, not dropped, has the line. Guards
// items_settled_built and check_tickets_closed.
func TestTicketsClosedNone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc, steps := arcPlan(t, w, "Gift cards at checkout", 1, true)
		w.Clock.Advance(time.Second)
		settleStep(t, w, arc, steps[0], "done")
		if _, got := about(t, w.impl, arc); got != "behind/items_settled_unmoved" {
			t.Errorf("no ticket, its step ticked: impl-1 has %q", got)
		}
		other, steps := arcPlan(t, w, "Receipts by email", 1, true)
		stepTicket(t, w, other, steps[0])
		w.exec("UPDATE ticket SET state = 'done' WHERE parent_id = ?", arcID(t, w, other))
		if _, got := about(t, w.lead, other); got != closedSource+"/planner" {
			t.Errorf("its ticket done: lead has %q", got)
		}
	})
}

// TestTicketsClosedHeldMove (BAT-283): a person moves a project whose every
// ticket is closed though an agent holds it. The agent's claim ends, its News
// says who moved the project where, or that it was closed where the move
// finishes it, and nobody has a line for it in Check. A person who holds it
// themselves keeps it in Checking.
func TestTicketsClosedHeldMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		wf := workflow.ArcWorkflowSeed()
		wf.Transitions = append(wf.Transitions, workflow.Transition{From: []string{"building"}, To: "done", Label: "finish"})
		w.editConfig(func(c map[string]any) { c["arc_workflow"] = wf })
		held := func(arc string) string {
			t.Helper()
			var got string
			if err := w.Store().R.QueryRowContext(t.Context(), `SELECT COALESCE(MAX(a.handle), '') FROM claim c JOIN actor a ON a.id = c.actor_id
				WHERE c.ticket_id = ? AND c.state = 'active'`, arcID(t, w, arc)).Scan(&got); err != nil {
				t.Fatal(err)
			}
			return got
		}
		for _, c := range []struct{ to, code, what string }{
			{"checking", "moved", "your claim ended: the ticket was moved to checking"},
			{"done", "closed", "your claim ended: the ticket was closed"},
		} {
			arc, steps := arcPlan(t, w, "Gift cards at checkout, then "+c.to, 1, true)
			closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
			if got := held(arc); got != "impl-1" {
				t.Fatalf("%s is held by %q, want impl-1", arc, got)
			}
			since := here(t, w, apitest.PA)
			w.move(w.lead, arc, c.to, nil)
			if got := held(arc); got != "" {
				t.Errorf("moved to %s, it is held by %q", c.to, got)
			}
			var said []string
			for _, r := range section(t, news(t, w.impl, since), api.SectionNews).Checks {
				if r.Ticket == arc {
					said = append(said, r.Source+" "+r.Code+" "+r.Actor+" "+r.What)
				}
			}
			if want := "claim_lost " + c.code + " lead " + c.what; len(said) != 1 || said[0] != want {
				t.Errorf("moved to %s, impl-1's News says %q, want %q", c.to, said, want)
			}
			for _, who := range []*apitest.Client{w.lead, w.impl} {
				if _, got := about(t, who, arc); got != "" {
					t.Errorf("moved to %s, %s's Check has %q", c.to, who.Handle, got)
				}
			}
		}

		arc, steps := arcPlan(t, w, "Receipts by email", 1, true)
		w.impl.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Approved.", "release": true}).WantSuccess(t)
		w.lead.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		w.move(w.lead, arc, "checking", nil)
		if got := held(arc); got != "lead" {
			t.Errorf("lead, who holds it, moved it: it is held by %q", got)
		}
	})
}

// TestTicketsClosedMove (BAT-283): where a person alone moves a project from
// Building to Checking and an agent may finish it, each one's line names the
// move that they can make.
func TestTicketsClosedMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc, steps := arcPlan(t, w, "Gift cards at checkout", 1, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		wf := workflow.ArcWorkflowSeed()
		for i, e := range wf.Transitions {
			if e.To == "checking" {
				wf.Transitions[i].Guards.HumanOnly = true
			}
		}
		wf.Transitions = append(wf.Transitions, workflow.Transition{From: []string{"building"}, To: "done", Label: "finish"})
		w.editConfig(func(c map[string]any) { c["arc_workflow"] = wf })
		rows, _ := about(t, w.lead, arc)
		if len(rows) != 1 || !strings.HasSuffix(rows[0].What, "move it to Checking") {
			t.Errorf("lead's line: %+v", rows)
		}
		rows, _ = about(t, w.impl, arc)
		if len(rows) != 1 || !strings.HasSuffix(rows[0].What, "move it to Done") || rows[0].Move != "move it to done" {
			t.Errorf("impl-1's own row: %+v", rows)
		}
	})
}

// TestTicketsClosedWhoMoves: where only a person at the projects
// permission's edit level may move a project into Checking, or one with a
// role, a person who may not reads who makes the move, and one who may that
// the move is theirs.
func TestTicketsClosedWhoMoves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := w.Agent("plan-1", "box-p", "implementer", apitest.RunBy("pat"))
		arc, steps := arcPlanBy(t, w, plan, "Gift cards at checkout", 1, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		what := func(when, want string) {
			t.Helper()
			if rows, _ := about(t, w.pat, arc); len(rows) != 1 || rows[0].What != "every ticket is closed · "+want {
				t.Errorf("%s: pat's line %+v, want %q", when, rows, want)
			}
		}
		what("anyone who writes may move it", "move it to Checking")
		may := func(human bool, roles ...string) {
			t.Helper()
			wf := workflow.ArcWorkflowSeed()
			for i, e := range wf.Transitions {
				if e.To == "checking" {
					wf.Transitions[i].Guards.HumanOnly, wf.Transitions[i].Guards.AllowedRoles = human, roles
				}
			}
			w.editConfig(func(c map[string]any) { c["arc_workflow"] = wf })
		}
		pat := func(change body) {
			t.Helper()
			var m struct {
				Member struct {
					Version int64 `json:"version"`
				} `json:"member"`
			}
			w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": "pat"}, nil).WantStatus(t, http.StatusOK).JSON(t, &m)
			change["expected_version"] = m.Member.Version
			w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "pat"}, change).WantStatus(t, http.StatusOK)
		}
		may(false, "lead")
		what("only a lead may", "a person with the role lead moves it to Checking")
		may(true, "lead", "reviewer")
		what("a lead or reviewer at edit", "a person at edit level with the role lead or reviewer moves it to Checking")
		may(true, "lead", "reviewer", "planner")
		what("three roles", "a person at edit level with a role the move takes moves it to Checking")
		may(true)
		what("only a person at edit may", "a person at edit level moves it to Checking")
		pat(body{"arcs": "edit"})
		what("pat is at edit", "move it to Checking")
		may(true, "lead")
		what("pat is at edit and no lead", "a person at edit level with the role lead moves it to Checking")
		pat(body{"roles": []string{"implementer", "lead"}})
		what("pat is a lead at edit", "move it to Checking")
		pat(body{"arcs": "propose"})
		what("pat is a lead below edit", "a person at edit level with the role lead moves it to Checking")
	})
}

// TestTicketsClosedRowSize (BAT-283): at ordinary sizes, as
// TestArcStepsRowSize has them, a person's line keeps the project's title
// and its words whole within the row's 420 bytes, and so does the agent's
// own row its command. A state's long name leaves the move theirs.
func TestTicketsClosedRowSize(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine, apitest.WorkspaceIDsFrom(123))
		const handle = "planner-of-gift-cards-at-checkout-agent1"
		const title = "Let support void a gift card at the till"
		plan := w.Agent(handle, "box-z", "implementer", apitest.WithScopes("read", "write", "decide"), apitest.OnWorkspaces(apitest.PA))
		w.exec("UPDATE workspace SET next_ticket_no = 456 WHERE id = ?", w.WS(apitest.PA))
		arc, steps := arcPlanBy(t, w, plan, title, 1, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		plan.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Every piece is in.", "release": true}).WantSuccess(t)
		const words = "every ticket is closed · move it to Checking"
		rows, _ := about(t, w.lead, arc)
		if len(rows) != 1 {
			t.Fatalf("lead's Check: %+v", rows)
		}
		if r := rows[0]; r.What != words || r.Title != title || r.Actor != handle || r.Truncated || core.EncodedLen(&r) > api.OwedRowMax {
			t.Errorf("lead's line, %d bytes: %+v", core.EncodedLen(&r), r)
		}
		rows, _ = about(t, plan, arc)
		if len(rows) != 1 || rows[0].What != words || !strings.Contains(rows[0].Move, "move_to") || rows[0].Truncated {
			t.Errorf("%s's own row: %+v", handle, rows)
		}
		wf, label := workflow.ArcWorkflowSeed(), strings.Repeat("検", 24)
		for i, s := range wf.States {
			if s.Name == "checking" {
				wf.States[i].Label = label
			}
		}
		w.editConfig(func(c map[string]any) { c["arc_workflow"] = wf })
		for _, who := range []*apitest.Client{w.lead, plan} {
			if rows, _ := about(t, who, arc); len(rows) != 1 || !strings.HasPrefix(rows[0].What, "every ticket is closed · move it to "+label[:9]) {
				t.Errorf("with a state's long name: %+v", rows)
			}
		}
	})
}

// TestTicketsClosedRowSizeBelowEdit: at the same sizes, the line of a person
// below edit keeps its title and its words whole, leaving out what says the
// project again, and with a state's 39-letter name or two roles it cuts the
// title, never the words, which end in that name: with a role too long for
// them, they say that another person makes the move.
func TestTicketsClosedRowSizeBelowEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine, apitest.WorkspaceIDsFrom(123))
		const title = "Let support void a gift card at the till"
		plan := w.Agent("planner-of-gift-cards-at-checkout-agent1", "box-z", "implementer", apitest.RunBy("pat"))
		w.exec("UPDATE workspace SET next_ticket_no = 456 WHERE id = ?", w.WS(apitest.PA))
		arc, steps := arcPlanBy(t, w, plan, title, 1, true)
		closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
		const long = "Waiting for the people who asked for it"
		for _, c := range []struct {
			label string
			roles []string
			who   string
			cut   bool
		}{
			{"Checking", nil, "a person at edit level", false},
			{long, nil, "a person at edit level", true},
			{"Checking", []string{"lead", "reviewer"}, "a person at edit level with the role lead or reviewer", true},
			{long, []string{"lead"}, "another person", true},
			{"Checking", []string{strings.Repeat("a", 40)}, "another person", false},
		} {
			label := c.label
			wf := workflow.ArcWorkflowSeed()
			for i, e := range wf.Transitions {
				if e.To == "checking" {
					wf.Transitions[i].Guards.HumanOnly, wf.Transitions[i].Guards.AllowedRoles = true, c.roles
				}
			}
			for i, s := range wf.States {
				if s.Name == "checking" {
					wf.States[i].Label = label
				}
			}
			w.editConfig(func(c map[string]any) { c["arc_workflow"] = wf })
			rows, _ := about(t, w.pat, arc)
			if len(rows) != 1 {
				t.Fatalf("pat's Check: %+v", rows)
			}
			if r := rows[0]; r.What != "every ticket is closed · "+c.who+" moves it to "+label || core.EncodedLen(&r) > api.OwedRowMax ||
				(r.Title != title || r.Truncated) != c.cut {
				t.Errorf("pat's line for %q and roles %q, %d bytes: %+v", label, c.roles, core.EncodedLen(&r), r)
			}
		}
	})
}

// TestBuiltProjectHandedOff (BAT-283): a day after its planner handed it
// off and let it go, a project in Building tells nobody that nobody picked
// it up, since its tickets are where the work is; one in Shaping still
// does. Guard handoff_built.
func TestBuiltProjectHandedOff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		built, steps := arcPlan(t, w, "Gift cards at checkout", 1, true)
		stepTicket(t, w, built, steps[0])
		shaping, _ := arcPlan(t, w, "Receipts by email", 1, false)
		w.move(w.lead, shaping, "shaping", body{"reason": "Split the refunds out."})
		for _, k := range []string{built, shaping} {
			w.Clock.Advance(time.Second)
			w.impl.Call("handoff.write", apitest.P{"key": k}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Stopped for the day.", "release": true}).WantSuccess(t)
		}
		w.Clock.Advance(49 * time.Hour)
		for _, c := range []*apitest.Client{w.lead, w.Agent("impl-1", "box-a", "implementer")} {
			for key, want := range map[string]bool{built: false, shaping: true} {
				if _, got := about(t, c, key); strings.Contains(got, "behind/handoff_unmoved") != want {
					t.Errorf("%s's Check for %s has %q; want the hand-off's row: %v", c.Handle, key, got, want)
				}
			}
		}
	})
}
