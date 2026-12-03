package check_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// m is a request body.
type m = map[string]any

// arcWalk is an API world for the arcs' acceptance walks (arcs plan,
// section 7), which move every ticket by real operations only, never a
// row written behind the events, and run the app's checks, baton audit
// verify and arc_off_board (R258) after each stage.
type arcWalk struct {
	*apitest.World
	t         *testing.T
	lead, rev *apitest.Client
	n         int
}

func newArcWalk(t *testing.T, engine store.Engine) *arcWalk {
	t.Helper()
	w := apitest.New(t, engine)
	return &arcWalk{World: w, t: t, lead: w.Lead(), rev: w.Agent("rev-1", "box-r", "reviewer")}
}

func (w *arcWalk) key(what string) string {
	w.n++
	return fmt.Sprintf("PA:walk:%s:%d", what, w.n)
}

// file creates a ticket in PA as c, with a goal so that it may enter
// ready, and returns its key.
func (w *arcWalk) file(c *apitest.Client, b m) string {
	w.t.Helper()
	b["idempotency_key"] = w.key("create")
	b["summary"] = m{"goal": "Order totals follow the decided rule for discount codes with gift cards."}
	var out api.TicketCreateOut
	c.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

func (w *arcWalk) get(key string) api.TicketGetOut {
	w.t.Helper()
	var out api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// try sends c's move of key to state to at the ticket's version, after the
// claim and the review a real team would have made first; an agent's move
// into in-review edits the summary, as requires_summary_edit asks.
func (w *arcWalk) try(c *apitest.Client, key, to string, extra m) *apitest.Response {
	w.t.Helper()
	c.ClaimFirst(w.t, key, to)
	c.ReviewFirst(w.t, w.rev, key, to)
	b := m{"expected_version": w.get(key).Ticket.Version, "to": to}
	if to == "in-review" && c.Kind == "agent" {
		var s api.SummaryGetOut
		w.lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &s)
		b["summary"] = m{"expected_version": s.Summary.Version, "status": fmt.Sprintf("Ready for review (%d).", w.n)}
	}
	maps.Copy(b, extra)
	return c.Call("ticket.transition", apitest.P{"key": key}, b)
}

func (w *arcWalk) move(c *apitest.Client, key, to string, extra m) {
	w.t.Helper()
	w.try(c, key, to, extra).WantStatus(w.t, http.StatusOK)
}

// claim takes c's claim on key, moving it to to when to is set.
func (w *arcWalk) claim(c *apitest.Client, key, to string) *apitest.Response {
	w.t.Helper()
	b := m{"idempotency_key": w.key("claim")}
	if to != "" {
		b["move_to"], b["expected_version"] = to, w.get(key).Ticket.Version
	}
	return c.Call("claim.take", apitest.P{"key": key}, b)
}

// shape walks arc from an idea to plan-review: lead presses Shape this,
// planner claims it into shaping and writes the plan's items, and rev-1
// reviews it READY. It returns the items' ids.
func (w *arcWalk) shape(planner *apitest.Client, arc string, items ...string) []string {
	w.t.Helper()
	w.move(w.lead, arc, "to-shape", nil)
	w.claim(planner, arc, "shaping").WantSuccess(w.t)
	var ids []string
	for i, text := range items {
		var out api.ItemAddOut
		planner.Call("item.add", apitest.P{"key": arc}, m{"idempotency_key": w.key("item"), "text": text,
			"done_when": fmt.Sprintf("Step %d passes its tests", i+1)}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
		ids = append(ids, out.Item.ID)
	}
	w.move(planner, arc, "plan-review", nil)
	w.rev.Call("review.submit", apitest.P{"key": arc}, m{"verdict": "READY", "body": "The plan covers the goal."}).WantSuccess(w.t)
	return ids
}

// ready moves a ticket from backlog to ready as lead.
func (w *arcWalk) ready(key string) { w.move(w.lead, key, "ready", nil) }

// build has c claim key into in-progress and take it along Basic's path to
// done; lead approves.
func (w *arcWalk) build(c *apitest.Client, key string) {
	w.t.Helper()
	w.claim(c, key, "in-progress").WantSuccess(w.t)
	w.move(c, key, "in-review", m{"fields": m{"head_revision": "a1b2c3d",
		"verification": []any{m{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}})
	w.move(c, key, "awaiting-approval", nil)
	w.move(w.lead, key, "approved", nil)
	w.move(c, key, "done", m{"fields": m{"merged_revision": "d4e5f6a7"}})
}

// readyFor is c's ticket.list ready_for=me in PA, by key.
func (w *arcWalk) readyFor(c *apitest.Client) []string {
	w.t.Helper()
	var out api.TicketListOut
	c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var keys []string
	for _, tk := range out.Tickets {
		keys = append(keys, tk.Key)
	}
	return keys
}

// focus changes PA's focus as lead at its current version.
func (w *arcWalk) focus(b m) api.FocusGetOut {
	w.t.Helper()
	var g api.FocusGetOut
	w.lead.Call("focus.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &g)
	if b != nil {
		b["expected_version"] = g.Version
		w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusOK)
	}
	return g
}

// board reads ws's board.get cards through lead's client, for arc_off_board.
func (w *arcWalk) board(_ context.Context, ws string) ([]string, error) {
	var out api.BoardGetOut
	w.lead.Call("board.get", apitest.P{"ws": ws}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var keys []string
	for _, col := range out.Columns {
		for _, c := range col.Cards {
			keys = append(keys, c.Key)
		}
	}
	return keys, nil
}

// checked runs the app's checks, baton audit verify and arc_off_board,
// and stops the walk after stage if any fails.
func (w *arcWalk) checked(stage string) {
	w.t.Helper()
	w.Check(w.t)
	w.Audit(w.t)
	if err := check.Run(ctx, w.Store().R, []check.Check{check.ArcOffBoard(w.board)}); err != nil {
		w.t.Errorf("arc_off_board: %v", err)
	}
	if w.t.Failed() {
		w.t.Fatalf("after %s: the checks fail", stage)
	}
}

// refusedArc checks r is refused wip_limit_reached with scope arc, reason
// and arc.
func refusedArc(t *testing.T, what string, r *apitest.Response, reason, arc string) {
	t.Helper()
	r.WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
	var got struct{ Scope, Reason, Arc string }
	if err := json.Unmarshal(r.Body, &got); err != nil {
		t.Fatal(err)
	}
	if got.Scope != "arc" || got.Reason != reason || got.Arc != arc {
		t.Errorf("%s: scope %q, reason %q, arc %q; want arc, %s, %s", what, got.Scope, got.Reason, got.Arc, reason, arc)
	}
}

// TestArcIdeaToDone (arcs plan, section 7; guards approve_place_atomic and
// children_open): lead files PA-40 and presses Shape this; plan-1 claims
// it outside Now and writes the plan; rev-1 reviews it READY; lead's
// approval at Now #2 while Now is full is refused and moves nothing, and
// with room it approves at Now #2; plan-1 makes 7 children, is refused
// Checking while they are open, and parks the arc on them; impl-1 and
// impl-2 build the work in focus order, Now #1's first; the arc is ready
// for plan-1 again once its children are done, and plan-1 moves it to
// Checking; rev-1 reviews; lead accepts.
func TestArcIdeaToDone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newArcWalk(t, engine)
		planner := w.Agent("plan-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		impls := []*apitest.Client{w.Agent("impl-1", "box-a", "implementer"), w.Agent("impl-2", "box-b", "implementer")}

		// Now #1: an arc already building, with one ready ticket.
		first := w.file(w.lead, m{"type": "arc", "title": "Search revamp"})
		w.shape(planner, first, "Index the catalogue")
		w.move(w.lead, first, "building", m{"place": "now:1"})
		firstWork := w.file(w.lead, m{"title": "Search index", "parent": first})
		w.ready(firstWork)
		w.checked("Now #1 building")

		arc := w.file(w.lead, m{"type": "arc", "title": "Checkout redesign"})
		var steps []string
		for i := range 7 {
			steps = append(steps, fmt.Sprintf("Checkout step %d", i+1))
		}
		items := w.shape(planner, arc, steps...)
		if g := w.focus(nil); len(g.Now) != 1 || g.Now[0].Arc != first {
			t.Fatalf("plan-1 shaped %s outside Now; the focus's Now is %+v", arc, g.Now)
		}
		w.checked("shaped and reviewed")

		// Now full: the approval at Now #2 is refused, and neither the arc
		// nor the focus moves.
		w.focus(m{"now_max": 1, "now": []m{{"arc": first, "at_least": 1}}})
		v, g := w.get(arc).Ticket.Version, w.focus(nil)
		w.try(w.lead, arc, "building", m{"place": "now:2"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		if got := w.get(arc).Ticket; got.State != "plan-review" || got.Version != v {
			t.Errorf("a refused approval moved %s: %s at version %d, want plan-review at %d", arc, got.State, got.Version, v)
		}
		if h := w.focus(nil); h.Version != g.Version || len(h.Now) != 1 {
			t.Errorf("a refused approval changed the focus: version %d, Now %+v", h.Version, h.Now)
		}
		w.focus(m{"now_max": 3, "now": []m{{"arc": first, "at_least": 1}}})
		w.move(w.lead, arc, "building", m{"place": "now:2"})
		if h := w.focus(nil); len(h.Now) != 2 || h.Now[0].Arc != first || h.Now[1].Arc != arc {
			t.Fatalf("after the approval at Now #2, Now is %+v", h.Now)
		}
		w.checked("approved at Now #2")

		// plan-1 makes the children from the plan's items, may not move the
		// arc to Checking while they are open, and parks the arc on them.
		var children []string
		for i, item := range items {
			c := w.file(planner, m{"title": steps[i], "parent": arc, "fields": m{"from_item": item}})
			w.move(planner, c, "ready", nil)
			children = append(children, c)
		}
		w.try(planner, arc, "checking", nil).WantProblem(t, http.StatusConflict, problem.CodeChildrenOpen)
		if got := w.get(arc).Ticket.State; got != "building" {
			t.Errorf("Checking with open children: %s is in %s, want building", arc, got)
		}
		for _, c := range children {
			planner.Call("wait.add", apitest.P{"key": arc}, m{"idempotency_key": w.key("wait"), "kind": "ticket", "target": c,
				"reason": "The arc is checked once its children are done."}).WantStatus(t, http.StatusCreated)
		}
		planner.Call("handoff.write", apitest.P{"key": arc}, m{"idempotency_key": w.key("park"), "park": true,
			"stopped_at": "Seven children made from the plan.", "next": []string{"Move to Checking once they are done"}}).WantSuccess(t)
		w.checked("children made, the arc parked")

		// The implementers build in focus order: Now #1's work, then the
		// arc's children in key order.
		order := append([]string{firstWork}, children...)
		if got := w.readyFor(impls[0]); !slices.Equal(got, order) {
			t.Fatalf("impl-1's ready_for=me %v; want %v", got, order)
		}
		for i, want := range order {
			c := impls[i%2]
			if got := w.readyFor(c); len(got) == 0 || got[0] != want {
				t.Fatalf("%s's ready_for=me %v; want %s first", c.Handle, got, want)
			}
			w.build(c, want)
		}
		w.checked("the children built")

		// The children done, the arc is ready for plan-1 again.
		if got := w.readyFor(planner); !slices.Contains(got, arc) {
			t.Errorf("plan-1's ready_for=me %v once the children are done; want %s", got, arc)
		}
		w.claim(planner, arc, "").WantSuccess(t)
		w.move(planner, arc, "checking", nil)
		w.rev.Call("review.submit", apitest.P{"key": arc}, m{"verdict": "READY", "body": "Every step works end to end."}).WantSuccess(t)
		w.move(w.lead, arc, "done", nil)
		if got := w.get(arc).Ticket.State; got != "done" {
			t.Errorf("the arc ends in %s; want done", got)
		}
		w.checked("accepted")
	})
}

// TestPauseHoldsWork (arcs plan, section 7; guards pause_notice,
// pause_exception and arc_paused_refuses): impl-1 holds PA-31 under PA-30;
// lead pauses PA-30 with the smaller arc PA-38 excepted; impl-1 hears it
// on its next reply, finishes its step and hands off; impl-2's claim under
// PA-30 is refused paused, and under PA-38 it succeeds; on resume PA-31
// leads the unheld group of impl-2's ready list.
func TestPauseHoldsWork(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newArcWalk(t, engine)
		planner := w.Agent("plan-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		impl1, impl2 := w.Agent("impl-1", "box-a", "implementer"), w.Agent("impl-2", "box-b", "implementer")

		pa30 := w.file(w.lead, m{"type": "arc", "title": "Checkout redesign"})
		w.shape(planner, pa30, "Totals for gift cards")
		w.move(w.lead, pa30, "building", m{"place": "now:1"})
		pa38 := w.file(w.lead, m{"type": "arc", "title": "Checkout receipts", "parent": pa30})
		w.shape(planner, pa38, "Receipts list the gift card")
		w.move(w.lead, pa38, "building", nil)
		// pa32 is filed before pa31, so key order alone would put it
		// first: only the work-in-hand group puts pa31 first on resume.
		pa32 := w.file(w.lead, m{"title": "Gift card refunds", "parent": pa30})
		pa31 := w.file(w.lead, m{"title": "Gift card totals", "parent": pa30})
		pa39 := w.file(w.lead, m{"title": "Gift card on the receipt", "parent": pa38})
		for _, k := range []string{pa31, pa32, pa39} {
			w.ready(k)
		}
		w.claim(impl1, pa31, "in-progress").WantSuccess(t)
		w.checked("impl-1 holds work under the arc")

		w.focus(m{"paused": []m{{"arc": pa30, "except": []string{pa38}}}})
		var heard struct{ Notices []string }
		impl1.Call("ticket.get", apitest.P{"key": pa31}, nil).WantStatus(t, http.StatusOK).JSON(t, &heard)
		if want := []string{pa30 + " paused: finish this step, then hand off."}; !slices.Equal(heard.Notices, want) {
			t.Errorf("impl-1's reply after the pause: notices %q; want %q", heard.Notices, want)
		}
		impl1.Call("handoff.write", apitest.P{"key": pa31}, m{"idempotency_key": w.key("handoff"), "release": true,
			"stopped_at": "Totals done for one gift card; paused.", "next": []string{"Totals for two gift cards"}}).WantSuccess(t)
		w.checked("paused, impl-1 handed off")

		refusedArc(t, "impl-2's claim under the paused "+pa30, w.claim(impl2, pa32, "in-progress"), "paused", pa30)
		if got := w.readyFor(impl2); slices.Contains(got, pa31) || slices.Contains(got, pa32) || !slices.Contains(got, pa39) {
			t.Errorf("impl-2's ready_for=me while %s is paused: %v; want %s and neither %s nor %s", pa30, got, pa39, pa31, pa32)
		}
		w.claim(impl2, pa39, "in-progress").WantSuccess(t)
		w.checked("impl-2 works under the exception")

		// On resume the work impl-1 handed off leads what nobody holds;
		// ticket.list puts held and handed-off work together in place
		// and key order, then new work (Part 3b).
		w.focus(m{"now": []m{{"arc": pa30}}})
		got := w.readyFor(impl2)
		unheld := slices.DeleteFunc(slices.Clone(got), func(k string) bool { return k == pa39 })
		if !slices.Contains(got, pa39) || len(unheld) != 2 || unheld[0] != pa31 || unheld[1] != pa32 {
			t.Errorf("impl-2's ready_for=me on resume: %v; want %s, which it holds, and %s leading the unheld %s", got, pa39, pa31, pa32)
		}
		w.checked("resumed")
	})
}
