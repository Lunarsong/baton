package needs_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// stepsSource is the Check source of an arc being built whose open steps
// have no ticket (R408), written out so a build without it fails the
// assertions, not the compile.
const stepsSource = "steps_without_tickets"

// arcPlan is an arc impl-1 shaped: lead makes it and sends it to shaping,
// impl-1 claims it, adds n steps and submits the plan, and lead, unless
// left in plan review, approves it into building. It returns the arc's
// key and its steps' ids.
func arcPlan(t *testing.T, w *world, title string, n int, approve bool) (string, []string) {
	t.Helper()
	return arcPlanBy(t, w, w.impl, title, n, approve)
}

// arcPlanBy is arcPlan with the arc shaped by planner.
func arcPlanBy(t *testing.T, w *world, planner *apitest.Client, title string, n int, approve bool) (string, []string) {
	t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": title}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	arc := out.Ticket.Key
	w.move(w.lead, arc, "to-shape", nil)
	planner.Call("claim.take", apitest.P{"key": arc}, body{"move_to": "shaping", "expected_version": 2}).WantSuccess(t)
	var steps []string
	for i := range n {
		var it api.ItemAddOut
		planner.Call("item.add", apitest.P{"key": arc}, body{"idempotency_key": w.key("step"), "text": fmt.Sprintf("Shoppers reach outcome %d", i+1),
			"done_when": fmt.Sprintf("A shopper sees outcome %d", i+1)}).WantSuccess(t).JSON(t, &it)
		steps = append(steps, it.Item.ID)
	}
	w.move(planner, arc, "plan-review", nil)
	if approve {
		w.move(w.lead, arc, "building", nil)
	}
	return arc, steps
}

// TestArcApprovalClosesByLabel (BAT-75): an arc's approval wait says when
// it closes by the arc workflow's label of its state.
func TestArcApprovalClosesByLabel(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc, _ := arcPlan(t, w, "Gift cards at checkout", 1, false)
		var list api.WaitListOut
		w.lead.Call("wait.list", apitest.P{"key": arc}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Waits) != 1 {
			t.Fatalf("%s in plan review has waits %+v; want its approval alone", arc, list.Waits)
		}
		var got api.WaitGetOut
		w.lead.Call("wait.get", apitest.P{"key": arc, "id": list.Waits[0].ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Wait.ClosesWhen != "closes with the move out of Plan review" {
			t.Errorf("closes_when %q; want the state named Plan review", got.Wait.ClosesWhen)
		}
	})
}

// TestArcStepsRowSize (R408 part 3): at ordinary sizes, a 40-character
// title, workspace 123's arc PA-456 and an agent's 40-character handle, the
// person's row keeps the arc's title whole and is not cut: it leaves out
// the words, which the web says from the count. The agent's own row keeps
// its words and its move whole, as baton call needs.get prints them, and
// leaves out its own handle. Both fit the row's 420 bytes.
func TestArcStepsRowSize(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine, apitest.WorkspaceIDsFrom(123))
		const handle = "planner-of-gift-cards-at-checkout-agent1"
		const title = "Let support void a gift card at the till"
		plan := w.Agent(handle, "box-z", "implementer", apitest.WithScopes("read", "write", "decide"), apitest.OnWorkspaces(apitest.PA))
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE workspace SET next_ticket_no = 456 WHERE id = ?", w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		arc, _ := arcPlanBy(t, w, plan, title, 12, true)
		lead, _ := arcRows(t, w.lead)
		id := fmt.Sprintf("a%d.456.000012", w.WS(apitest.PA))
		if len(lead) != 1 || lead[0].ID != id || lead[0].Ticket != arc || arc != "PA-456" {
			t.Fatalf("lead's line for %s: %+v", id, lead)
		}
		if r := lead[0]; r.Title != title || r.Truncated || r.What != "" || r.Count != 12 || r.Actor != handle || core.EncodedLen(&r) > api.OwedRowMax {
			t.Fatalf("lead's line, %d bytes: title %q, truncated %v, what %q, count %d, actor %q", core.EncodedLen(&r), r.Title, r.Truncated, r.What, r.Count, r.Actor)
		}
		mine, _ := arcRows(t, plan)
		if len(mine) != 1 {
			t.Fatalf("%s's own Check: %+v", handle, mine)
		}
		if r := mine[0]; r.What != "12 steps have no ticket · make tickets from them or settle them" || r.Move != "baton step ticket PA-456 <step> --title \"…\"" ||
			r.Actor != "" || r.Code != "planner" || r.Truncated || core.EncodedLen(&r) > api.OwedRowMax {
			t.Fatalf("%s's own row, %d bytes: what %q, move %q, actor %q, code %q, truncated %v", handle, core.EncodedLen(&r), r.What, r.Move, r.Actor, r.Code, r.Truncated)
		}
	})
}

// stepTicket makes a ticket from the arc's step, as lead.
func stepTicket(t *testing.T, w *world, arc, step string) string {
	t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("piece"), "title": "A piece of " + step,
		"summary": body{"goal": "The piece works."}, "parent": arc, "fields": body{"from_item": step}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Ticket.Key
}

// settleStep settles the arc's step on its own, done or dropped, as lead.
func settleStep(t *testing.T, w *world, arc, step, state string) {
	t.Helper()
	var g api.ItemGetOut
	w.lead.Call("item.get", apitest.P{"key": arc, "id": step}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
	b := body{"expected_version": g.Item.Version, "state": state}
	if state == "dropped" {
		b["reason"] = "Not needed after all."
	}
	w.lead.Call("item.update", apitest.P{"key": arc, "id": step}, b).WantSuccess(t)
}

// arcRows are c's Check rows of the source, and its Check count.
func arcRows(t *testing.T, c *apitest.Client) ([]api.CheckRow, int) {
	t.Helper()
	var rows []api.CheckRow
	for _, r := range section(t, needs(t, c, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
		if r.Source == stepsSource {
			rows = append(rows, r)
		}
	}
	return rows, needs(t, c, url.Values{"fields": {"counts"}}).Counts.Check
}

// TestArcStepsWithoutTickets (R408 part 3): an arc being built whose open
// steps have no ticket is a Check line, "3 steps have no ticket · make
// tickets from them or settle them", for the agent that planned it (in
// its own Check, with the move it needs) and for the person that agent
// answers to, counted once. A step with a ticket, done or dropped on its
// own is not counted. An arc still in plan review, or in Checking, has
// none. An agent that holds the arc another planned gets it too, and so
// does the person it answers to, as its holder. Once each open step has a
// ticket, the line goes. Guard check_steps_without_tickets.
func TestArcStepsWithoutTickets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		build := w.Agent("build-1", "box-b", "implementer", apitest.RunBy("pat"))
		arc, steps := arcPlan(t, w, "Gift cards at checkout", 6, true)
		stepTicket(t, w, arc, steps[0])
		settleStep(t, w, arc, steps[1], "done")
		settleStep(t, w, arc, steps[2], "dropped")
		// A plan in review, and a plan approved and now in Checking, have
		// steps with no ticket, and no line.
		arcPlan(t, w, "Search rewrite", 2, false)
		checking, _ := arcPlan(t, w, "Receipts by email", 2, true)
		w.move(w.lead, checking, "checking", nil)

		const words = "3 steps have no ticket · make tickets from them or settle them"
		rows, counted := arcRows(t, w.lead)
		if len(rows) != 1 || counted != 1 {
			t.Fatalf("lead's Check: %d arc lines, counted %d, want 1 and 1: %+v", len(rows), counted, rows)
		}
		r := rows[0]
		if r.Ticket != arc || r.Count != 3 || r.What != "" || r.Actor != "impl-1" || r.Code != "planner" || r.State != "building" ||
			r.Title != "Gift cards at checkout" || r.Read != "" || r.Move != "" ||
			r.Group != fmt.Sprintf("g%d.%s.%s", w.WS(apitest.PA), stepsSource, arcID(t, w, arc)) {
			t.Fatalf("lead's line for %s: %+v", arc, r)
		}
		mine, _ := arcRows(t, w.impl)
		if len(mine) != 1 || mine[0].Ticket != arc || mine[0].What != words || mine[0].Code != "planner" ||
			mine[0].Move != "baton step ticket "+arc+" <step> --title \"…\"" {
			t.Fatalf("impl-1's own Check: %+v", mine)
		}
		if got, _ := arcRows(t, w.pat); len(got) != 0 {
			t.Fatalf("pat answers for no agent of %s: %+v", arc, got)
		}

		// build-1, pat's agent, holds the arc impl-1 planned.
		w.impl.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"),
			"stopped_at": "The plan is approved.", "release": true}).WantSuccess(t)
		build.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		if got, _ := arcRows(t, w.pat); len(got) != 1 || got[0].Actor != "build-1" || got[0].Code != "holder" || got[0].Count != 3 {
			t.Fatalf("pat's line for build-1's arc: %+v", got)
		}
		if got, _ := arcRows(t, build); len(got) != 1 || got[0].Code != "holder" || got[0].Move == "" {
			t.Fatalf("build-1's own Check: %+v", got)
		}
		if got, _ := arcRows(t, w.lead); len(got) != 1 || got[0].Actor != "impl-1" || got[0].Code != "planner" {
			t.Fatalf("lead's line once build-1 holds the arc: %+v", got)
		}

		for _, s := range steps[3:] {
			stepTicket(t, w, arc, s)
		}
		for _, c := range []*apitest.Client{w.lead, w.impl, w.pat, build} {
			if got, _ := arcRows(t, c); len(got) != 0 {
				t.Fatalf("every open step has a ticket: %+v", got)
			}
		}
	})
}

// TestArcStepsPlannerHolder (R408 part 3): an arc's planner is who moved
// it into plan review last, and its holder is its live claim's actor, however
// many claims came between. impl-1, lead's agent, planned the arc; build-1,
// pat's, took it and let it go; build-2, pat's, holds it. lead and impl-1
// have the planner's line, pat and build-2 the holder's, and build-1 none.
// Once build-2 lets it go, nobody holds it. A plan sent back and submitted
// again by build-1 is build-1's.
func TestArcStepsPlannerHolder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		b1 := w.Agent("build-1", "box-b", "implementer", apitest.RunBy("pat"))
		b2 := w.Agent("build-2", "box-c", "implementer", apitest.RunBy("pat"))
		arc, _ := arcPlan(t, w, "Gift cards at checkout", 3, true)
		w.impl.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "The plan is approved.", "release": true}).WantSuccess(t)
		b1.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		b1.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Looked it over.", "release": true}).WantSuccess(t)
		b2.Call("claim.take", apitest.P{"key": arc}, body{}).WantSuccess(t)
		// lines wants lead's, impl-1's, pat's, build-2's and build-1's lines.
		lines := func(when string, want ...string) {
			for i, c := range []*apitest.Client{w.lead, w.impl, w.pat, b2, b1} {
				got, _ := arcRows(t, c)
				var parts []string
				for _, r := range got {
					parts = append(parts, r.Actor+" "+r.Code)
				}
				if s := strings.Join(parts, ", "); s != want[i] {
					t.Errorf("%s: %s's arc lines: %q, want %q", when, []string{"lead", "impl-1", "pat", "build-2", "build-1"}[i], s, want[i])
				}
			}
		}
		lines("build-2 holds it", "impl-1 planner", " planner", "build-2 holder", " holder", "")
		// build-2 lets it go, so nobody holds it. lead sends impl-1's plan for
		// a second arc back, and build-1 submits it again, so planned it.
		b2.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Stopped.", "release": true}).WantSuccess(t)
		again, _ := arcPlan(t, w, "Receipts by email", 2, false)
		w.move(w.lead, again, "shaping", body{"reason": "Split the refunds out."})
		w.impl.Call("handoff.write", apitest.P{"key": again}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Sent back.", "release": true}).WantSuccess(t)
		b1.Call("claim.take", apitest.P{"key": again}, body{}).WantSuccess(t)
		w.move(b1, again, "plan-review", nil)
		w.move(w.lead, again, "building", nil)
		lines("nobody holds it; build-1 resubmitted a second", "impl-1 planner", " planner", "build-1 planner", "", " planner")
	})
}

// TestArcStepsPersonPlans (R408 part 3): a person who planned an arc
// themselves, or holds one another planned, has its line, naming them:
// pat claimed an arc, shaped it and sent it to plan review, and lead
// approved it; pat's line names pat as its planner, and lead, whose agents
// neither planned nor hold it, has none. impl-1 planned a second arc and
// let it go, and pat took it: pat's line names pat as its holder, and
// lead's names impl-1 as its planner.
func TestArcStepsPersonPlans(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var out api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": "Pat's arc"}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		own := out.Ticket.Key
		w.move(w.lead, own, "to-shape", nil)
		w.pat.Call("claim.take", apitest.P{"key": own}, body{"move_to": "shaping", "expected_version": 2}).WantSuccess(t)
		for i := range 2 {
			w.pat.Call("item.add", apitest.P{"key": own}, body{"idempotency_key": w.key("step"), "text": fmt.Sprintf("Shoppers reach outcome %d", i+1),
				"done_when": "A shopper sees it"}).WantSuccess(t)
		}
		w.move(w.pat, own, "plan-review", nil)
		w.move(w.lead, own, "building", nil)
		if got, _ := arcRows(t, w.pat); len(got) != 1 || got[0].Ticket != own || got[0].Actor != "pat" || got[0].Code != "planner" || got[0].Count != 2 {
			t.Fatalf("pat's line for the arc pat planned: %+v", got)
		}
		if got, _ := arcRows(t, w.lead); len(got) != 0 {
			t.Fatalf("lead's agents neither planned nor hold %s: %+v", own, got)
		}

		held, _ := arcPlan(t, w, "Gift cards at checkout", 3, true)
		w.impl.Call("handoff.write", apitest.P{"key": held}, body{"idempotency_key": w.key("handoff"), "stopped_at": "The plan is approved.", "release": true}).WantSuccess(t)
		w.pat.Call("claim.take", apitest.P{"key": held}, body{}).WantSuccess(t)
		got, _ := arcRows(t, w.pat)
		if len(got) != 2 || got[1].Ticket != held || got[1].Actor != "pat" || got[1].Code != "holder" {
			t.Fatalf("pat's lines once pat holds %s: %+v", held, got)
		}
		if got, _ := arcRows(t, w.lead); len(got) != 1 || got[0].Ticket != held || got[0].Actor != "impl-1" || got[0].Code != "planner" {
			t.Fatalf("lead's line for %s, which impl-1 planned: %+v", held, got)
		}
	})
}

// countingQ counts the queries made through it.
type countingQ struct {
	q store.Queryer
	n int
}

func (c *countingQ) ExecContext(ctx context.Context, s string, a ...any) (sql.Result, error) {
	c.n++
	return c.q.ExecContext(ctx, s, a...)
}

func (c *countingQ) QueryContext(ctx context.Context, s string, a ...any) (*sql.Rows, error) {
	c.n++
	return c.q.QueryContext(ctx, s, a...)
}

func (c *countingQ) QueryRowContext(ctx context.Context, s string, a ...any) *sql.Row {
	c.n++
	return c.q.QueryRowContext(ctx, s, a...)
}

// TestArcStepsReadCost (R408 part 3): an agent's arc rows cost a few reads
// a workspace, however many arcs are being built. One that planned and
// holds none pays two, its workspace and the arcs; the planner of them all
// pays five, with the arcs' moves, their open steps and the tickets made
// from steps; the person it answers to one more, for their agents.
func TestArcStepsReadCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx, ws, now := context.Background(), []int64{w.WS(apitest.PA)}, w.Clock.NowMs()
		impl := &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent}
		coord := &core.Actor{ID: w.ActorID("coord-1"), Handle: "coord-1", Kind: core.KindAgent}
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		for i := range 4 {
			arc, steps := arcPlan(t, w, fmt.Sprintf("Arc %d", i), 3, true)
			stepTicket(t, w, arc, steps[0])
			for _, c := range []struct {
				who  string
				read func(q store.Queryer) ([]api.CheckRow, error)
				want int
			}{
				{"coord-1", func(q store.Queryer) ([]api.CheckRow, error) { return ticket.ArcRows(ctx, q, coord, ws, now, true) }, 2},
				{"impl-1", func(q store.Queryer) ([]api.CheckRow, error) { return ticket.ArcRows(ctx, q, impl, ws, now, true) }, 5},
				{"lead", func(q store.Queryer) ([]api.CheckRow, error) {
					return ticket.ArcCheck(ctx, q, lead, ws, now, true)
				}, 6},
			} {
				q := &countingQ{q: w.Store().R}
				if _, err := c.read(q); err != nil {
					t.Fatal(err)
				}
				if q.n != c.want {
					t.Errorf("%d arcs being built: %s's arc rows read %d times, want %d", i+1, c.who, q.n, c.want)
				}
			}
		}
	})
}

// TestArcOthersReadCost (BAT-283): the projects that other people's agents
// planned and nobody holds cost the person who approved them one read more a
// workspace while those agents can act, and five once one cannot, for the
// people they are assigned to, who asked for them and their steps, however
// many there are.
func TestArcOthersReadCost(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		plan := w.Agent("plan-1", "box-p", "implementer", apitest.RunBy("pat"))
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		read := func(when string, rows, want int) {
			t.Helper()
			q := &countingQ{q: w.Store().R}
			got, err := ticket.ArcCheck(context.Background(), q, lead, []int64{w.WS(apitest.PA)}, w.Clock.NowMs(), true)
			if err != nil || len(got) != rows || q.n != want {
				t.Errorf("%s: %d rows in %d reads, err %v; want %d in %d", when, len(got), q.n, err, rows, want)
			}
		}
		for i := range 3 {
			arc, steps := arcPlanBy(t, w, plan, fmt.Sprintf("Arc %d", i), 1, true)
			read(fmt.Sprintf("%d projects, plan-1 holding the last", i+1), 0, min(4+i, 5))
			plan.Call("handoff.write", apitest.P{"key": arc}, body{"idempotency_key": w.key("handoff"), "stopped_at": "Approved.", "release": true}).WantSuccess(t)
			read(fmt.Sprintf("%d projects, one with a step without a ticket", i+1), 0, 5)
			closeTicket(t, w, stepTicket(t, w, arc, steps[0]))
			read(fmt.Sprintf("%d projects, their tickets closed", i+1), 0, 5)
		}
		w.lead.Call("connection.revoke", apitest.P{"handle": plan.Handle, "id": plan.ConnectionID}, body{"reason": "Its host is retired."}).WantStatus(t, http.StatusOK)
		read("plan-1's connection revoked", 3, 9)
	})
}

// TestArcStepsMovesByObject (R408 part 3, review 41c S4): the arcs read
// finds who moved each arc being built, and the planners read the arcs'
// moves, by the arc, through event_object, on SQLite, which has no
// statistics to choose by: through event_type each walks every move in the
// workspace, the arcs read once an arc. PostgreSQL chooses by its
// statistics, so its plans are logged, not held.
func TestArcStepsMovesByObject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// Two arcs: with two objects or more, ORDER BY seq would take
		// SQLite off event_object (hotfix 46b).
		arcPlan(t, w, "Gift cards at checkout", 2, true)
		arcPlan(t, w, "Store credit at checkout", 2, true)
		coord := &core.Actor{ID: w.ActorID("coord-1"), Handle: "coord-1", Kind: core.KindAgent}
		impl := &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent}
		// coord-1 neither holds nor moved the arc, so the arcs read reaches its
		// moves; impl-1 planned it, so the planners read runs.
		for _, r := range []struct {
			name, stmt, table string
			who               *core.Actor
		}{
			{"the arcs read", "FROM event m", "m", coord},
			{"the planners read", "SELECT object_id, actor_id, payload FROM event", "event", impl},
		} {
			pr := &planReads{Queryer: w.Store().R}
			if _, err := ticket.ArcRows(context.Background(), pr, r.who, []int64{w.WS(apitest.PA)}, w.Clock.NowMs(), true); err != nil {
				t.Fatal(err)
			}
			var plan []string
			for i, s := range pr.stmts {
				if strings.Contains(s, r.stmt) {
					plan = append(plan, queryPlan(t, w.Store().R, engine, s, pr.args[i])...)
				}
			}
			if engine != store.SQLite {
				t.Logf("%s: %s's plan:\n%s", engine, r.name, strings.Join(plan, "\n"))
				continue
			}
			var byObject, other int
			for _, l := range plan {
				switch {
				case !strings.HasPrefix(l, "SEARCH "+r.table+" ") && !strings.HasPrefix(l, "SCAN "+r.table):
				case strings.HasPrefix(l, "SEARCH "+r.table+" ") && strings.Contains(l, " INDEX event_object "):
					byObject++
				default:
					other++
				}
			}
			if byObject != 1 || other != 0 {
				t.Errorf("%s finds an arc's moves by %d object lookups and %d other reads, want 1 and 0; its plan:\n%s", r.name, byObject, other, strings.Join(plan, "\n"))
			}
		}
	})
}

// TestArcStepsAcknowledge (R408 part 3): a person acknowledges an arc's
// line alone, and it stays acknowledged while its count holds or falls; it
// comes back when the count rises past the one acknowledged. Check's one
// cursor, moved past the arc's time, does
// not hide it once it has passed it, and "Acknowledge these n" marks it.
// Guards check_steps_count and check_steps_own_line.
func TestArcStepsAcknowledge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc, steps := arcPlan(t, w, "Gift cards at checkout", 2, true)
		line := func(want int) api.CheckRow {
			t.Helper()
			rows, counted := arcRows(t, w.lead)
			if len(rows) != 1 || rows[0].Count != want || counted != 1 {
				t.Fatalf("lead's line, want %d steps: %+v, counted %d", want, rows, counted)
			}
			return rows[0]
		}
		gone := func(why string) {
			t.Helper()
			if rows, counted := arcRows(t, w.lead); len(rows) != 0 || counted != 0 {
				t.Fatalf("%s: lead's line %+v, counted %d", why, rows, counted)
			}
		}
		added := 0
		addStep := func() {
			t.Helper()
			added++
			w.impl.Call("item.add", apitest.P{"key": arc}, body{"idempotency_key": w.key("step"), "text": fmt.Sprintf("Shoppers reach added outcome %d", added),
				"done_when": "A shopper sees it"}).WantSuccess(t)
		}
		r := line(2)

		w.lead.Call("read_marker.set", nil, body{"scope": "check", "group": r.Group, "at": r.At, "id": r.ID}).WantSuccess(t)
		gone("acknowledged at 2")
		stepTicket(t, w, arc, steps[0])
		gone("fell to 1")
		addStep()
		gone("back to 2, the count acknowledged")
		addStep()
		r = line(3)

		// Acknowledge these n, an hour on: Check's cursor to the last row
		// shown, newer than the line, marks the line as it passes. The
		// cursor then stands past the line's time, which a rise in its
		// count does not move.
		w.Advance(time.Hour)
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": w.Clock.NowMs(), "id": "e0.0"}).WantSuccess(t)
		gone("Acknowledge these n")
		addStep()
		if got := line(4); got.ID == r.ID || got.At != r.At {
			t.Fatalf("the line keeps its time and takes a new id: %+v, was %+v", got, r)
		}
	})
}

// arcID is a ticket's id, which a Check group names.
func arcID(t *testing.T, w *world, key string) string {
	t.Helper()
	n, _ := strconv.Atoi(strings.TrimPrefix(key, apitest.PA+"-"))
	var id string
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), n).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
