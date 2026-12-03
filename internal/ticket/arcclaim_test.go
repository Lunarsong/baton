package ticket_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// child files a ticket under parent as lead.
func (w *world) child(parent, title string) string {
	w.t.Helper()
	return w.create(w.lead, apitest.PA, body{"title": title, "parent": parent})
}

// claimRefused checks c's claim.take on key is refused wip_limit_reached
// with scope arc, the reason and the arc, and a fix_call; it returns the
// fix_call's path.
func (w *world) claimRefused(c *apitest.Client, key, reason, arc string) string {
	w.t.Helper()
	r := c.Call("claim.take", apitest.P{"key": key}, body{})
	r.WantProblem(w.t, http.StatusConflict, problem.CodeWIPLimitReached)
	var got struct {
		Scope, Reason, Arc string
		FixCall            *problem.FixCall `json:"fix_call"`
	}
	if err := json.Unmarshal(r.Body, &got); err != nil {
		w.t.Fatal(err)
	}
	if got.Scope != "arc" || got.Reason != reason || got.Arc != arc || got.FixCall == nil {
		w.t.Errorf("%s's claim on %s: scope %q, reason %q, arc %q, fix_call %v; want arc, %s, %s and a fix_call",
			c.Handle, key, got.Scope, got.Reason, got.Arc, got.FixCall, reason, arc)
		return ""
	}
	return got.FixCall.Path
}

// TestClaimUnderPausedArc (arcs plan, section 4; guard arc_paused_refuses):
// an agent's claim under a paused arc is refused paused, naming it, while
// a person's is taken, and an agent's under the arc in Now is taken.
func TestClaimUnderPausedArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		now, paused := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		inNow, held := w.child(now, "Fix the total"), w.child(paused, "Index the titles")
		w.changeFocus(body{"now": []body{{"arc": now}}, "paused": []body{{"arc": paused}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		w.claimRefused(impl, held, "paused", paused)
		impl.Call("claim.take", apitest.P{"key": inNow}, body{}).WantSuccess(t)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		dev.Call("claim.take", apitest.P{"key": held}, body{}).WantSuccess(t)
	})
}

// TestPauseKeepsException (arcs plan, section 4; guard pause_exception): a
// pause holds the smaller arcs inside the paused arc, except those it
// excepts, which keep running with the smaller arcs inside them. An
// agent's ready_for=me lists the work under the excepted arc and under a
// smaller arc inside it, and its claims there are taken; work under the
// paused arc itself or under another smaller arc in it is left out, and
// its claim refused paused, naming the paused arc.
func TestPauseKeepsException(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 8} })
		big := w.arcIn("building", "Checkout")
		smaller := func(parent, title string) string {
			key := w.create(w.lead, apitest.PA, body{"type": "arc", "title": title, "parent": parent})
			w.setState(key, "building")
			return key
		}
		kept, held := smaller(big, "Checkout receipts"), smaller(big, "Checkout coupons")
		deeper := smaller(kept, "Receipt wording")
		task := func(parent string) string {
			key := w.child(parent, "Task under "+parent)
			w.setState(key, "ready")
			return key
		}
		underBig, underKept, underHeld, underDeeper := task(big), task(kept), task(held), task(deeper)
		w.changeFocus(body{"now": []body{{"arc": big}}})
		w.changeFocus(body{"now": []body{}, "paused": []body{{"arc": big, "except": []string{kept}}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		keys, want := w.readyKeys(impl), []string{underKept, underDeeper}
		slices.Sort(keys)
		slices.Sort(want)
		if !slices.Equal(keys, want) {
			t.Errorf("ready_for=me under a pause excepting %s: %v; want %v", kept, keys, want)
		}
		for _, key := range []string{underBig, underHeld} {
			w.claimRefused(impl, key, "paused", big)
		}
		for _, key := range []string{underKept, underDeeper} {
			impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
		}
	})
}

// TestSendBackToShapingHolds, its claim and its ready list (guard
// sent_back_holds): an arc in Now whose approved plan a person sends back
// to shaping holds its tickets out of an agent's ready_for=me and refuses
// an agent's claim on them sent_back until a plan is approved again.
func TestSendBackToShapingHolds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("plan-review", "Checkout")
		task := w.child(arc, "Fix the total")
		w.setState(task, "ready")
		w.changeFocus(body{"now": []body{{"arc": arc}}})
		w.move(w.lead, arc, "building", nil)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		if keys := w.readyKeys(impl); !slices.Equal(keys, []string{task}) {
			t.Errorf("ready_for=me under an approved plan %v; want [%s]", keys, task)
		}
		w.move(w.lead, arc, "shaping", body{"reason": "The plan leaves out refunds."})
		if keys := w.readyKeys(impl); len(keys) != 0 {
			t.Errorf("ready_for=me with the plan sent back %v; want none", keys)
		}
		w.claimRefused(impl, task, "sent_back", arc)
		w.setState(arc, "building")
		impl.Call("claim.take", apitest.P{"key": task}, body{}).WantSuccess(t)
	})
}

// TestNeverApprovedHolds (R227; guard sent_back_holds): work under an arc
// in Now whose plan was never approved, in Shaping or in Plan review, is
// refused not_approved, naming the arc.
func TestNeverApprovedHolds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		shaping, review := w.arcIn("shaping", "Checkout"), w.arcIn("plan-review", "Search")
		first, second := w.child(shaping, "Fix the total"), w.child(review, "Index the titles")
		w.changeFocus(body{"now": []body{{"arc": shaping}, {"arc": review}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		w.claimRefused(impl, first, "not_approved", shaping)
		w.claimRefused(impl, second, "not_approved", review)
	})
}

// TestClaimOutsideNow (guard ready_only_now): an agent's claim under an
// arc in Next, or under an arc the focus does not list, is refused
// not_in_now, its fix naming the way to ask for the arc in Now, a
// focus.change proposal (R411); planner work, a claim on the arc in Next
// itself, is taken (BAT-D36).
func TestClaimOutsideNow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		now, next, later := w.arcIn("building", "Checkout"), w.arcIn("shaping", "Search"), w.arcIn("building", "Refunds")
		w.child(now, "Fix the total")
		inNext, inLater := w.child(next, "Index the titles"), w.child(later, "Refund a gift card")
		w.setState(next, "building")
		w.changeFocus(body{"now": []body{{"arc": now}}, "next": []body{{"arc": next}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		w.claimRefused(impl, inNext, "not_in_now", next)
		w.claimRefused(impl, inLater, "not_in_now", later)
		var got struct{ Fix string }
		if err := json.Unmarshal(impl.Call("claim.take", apitest.P{"key": inLater}, body{}).Body, &got); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"ask for " + later + " in Now", "proposal.create of focus.change (POST /v1/workspaces/" + apitest.PA + "/proposals)",
			later + " added to now and taken out of next if it is there", "with an idempotency_key, a reason", "arcs permission at propose only or above", "approves it under Approve"} {
			if !strings.Contains(got.Fix, want) {
				t.Errorf("not_in_now's fix %q lacks %q", got.Fix, want)
			}
		}
		if strings.Contains(got.Fix, "Now is full") {
			t.Errorf("not_in_now's fix with Now 1 of 3 says it is full: %q", got.Fix)
		}
		// Now full (1 of 1): the body it describes would be refused too_many_in_now, so the fix says what to propose instead (review 44, S2).
		w.changeFocus(body{"now_max": 1, "now": []body{{"arc": now}}, "next": []body{{"arc": next}}})
		got.Fix = ""
		if err := json.Unmarshal(impl.Call("claim.take", apitest.P{"key": inLater}, body{}).Body, &got); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"Now is full (1 of 1)", "also take one arc out of now as " + later + " goes in, the one you choose, named in the reason", "or ask for now_max raised by one instead"} {
			if !strings.Contains(got.Fix, want) {
				t.Errorf("not_in_now's fix with Now full %q lacks %q", got.Fix, want)
			}
		}
		w.setState(next, "shaping")
		planner := w.Agent("planner-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		planner.Call("claim.take", apitest.P{"key": next}, body{}).WantSuccess(t)
	})
}

// TestAtMostFull (guard arc_full): an arc in Now at its at most refuses
// the next agent's claim full.
func TestAtMostFull(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("building", "Checkout")
		first, second := w.child(arc, "Fix the total"), w.child(arc, "Fix the tax")
		w.changeFocus(body{"now": []body{{"arc": arc, "at_least": 1, "at_most": 1}}})
		impl1 := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		impl2 := w.Agent("impl-2", "box-l", "implementer", apitest.WithScopes("read", "write"))
		impl1.Call("claim.take", apitest.P{"key": first}, body{}).WantSuccess(t)
		w.claimRefused(impl2, second, "full", arc)
	})
}

// TestAtLeastReserves (arcs plan, section 7; ruling 7; guard
// arc_minimum): with Capacity 3 and PA-20 at least 1 with ready work, the
// third agent's claim under PA-10 is refused reserved, naming PA-20, and
// its fix_call claims PA-20's ticket, which it may take.
func TestAtLeastReserves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 3} })
		first, second := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		tasks := []string{w.child(first, "Fix the total"), w.child(first, "Fix the tax"), w.child(first, "Fix the rounding")}
		waiting := w.child(second, "Index the titles")
		w.setState(waiting, "ready")
		// A review that falls to the third agent is no ticket to claim (R353).
		w.ReviewByOtherAs(t, apitest.PA, true)
		w.setState(w.child(second, "Rank the titles"), "in-review")
		w.changeFocus(body{"now": []body{{"arc": first, "at_least": 1}, {"arc": second, "at_least": 1}}})
		for i, task := range tasks {
			impl := w.Agent("impl-"+string(rune('1'+i)), "box-"+string(rune('k'+i)), "implementer", apitest.WithScopes("read", "write"))
			if i < 2 {
				impl.Call("claim.take", apitest.P{"key": task}, body{}).WantSuccess(t)
				continue
			}
			fix := w.claimRefused(impl, task, "reserved", second)
			if fix != "" && !strings.HasSuffix(fix, "/"+waiting+"/claim") && !strings.Contains(fix, "ready_for=me") {
				t.Errorf("the fix_call is %s; want claim.take on %s or the ready list", fix, waiting)
			}
			impl.Call("claim.take", apitest.P{"key": waiting}, body{}).WantSuccess(t)
		}
	})
}

// TestAtLeastReservesUnderSmallerArc (R234): the reserved check counts
// ready work under a smaller arc the focus does not list as the work of
// the arc in Now above it. With Capacity 2 and the second arc at least 1,
// whose only ready work is under its smaller arc, the second agent's
// claim under the first arc is refused reserved, naming the second.
func TestAtLeastReservesUnderSmallerArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 2} })
		first, second := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		smaller := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Search index", "parent": second})
		w.setState(smaller, "building")
		waiting := w.child(smaller, "Index the titles")
		w.setState(waiting, "ready")
		w.changeFocus(body{"now": []body{{"arc": first, "at_least": 1}, {"arc": second, "at_least": 1}}})
		w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write")).
			Call("claim.take", apitest.P{"key": w.child(first, "Fix the total")}, body{}).WantSuccess(t)
		impl := w.Agent("impl-2", "box-l", "implementer", apitest.WithScopes("read", "write"))
		w.claimRefused(impl, w.child(first, "Fix the tax"), "reserved", second)
	})
}

// TestFixCallWithoutRefusedClaim (R227): the fix_call's search for ready
// work judges places without the refused claim. With Capacity 3 and three
// arcs at least 1 each, the second claim under the first is refused
// reserved, and its fix_call claims a ready ticket under the second or
// the third, which the agent then takes.
func TestFixCallWithoutRefusedClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 3} })
		a, b, c := w.arcIn("building", "Checkout"), w.arcIn("building", "Search"), w.arcIn("building", "Refunds")
		first, second := w.child(a, "Fix the total"), w.child(a, "Fix the tax")
		underB, underC := w.child(b, "Index the titles"), w.child(c, "Refund a gift card")
		w.setState(underB, "ready")
		w.setState(underC, "ready")
		w.changeFocus(body{"now": []body{{"arc": a, "at_least": 1}, {"arc": b, "at_least": 1}, {"arc": c, "at_least": 1}}})
		impl1 := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		impl2 := w.Agent("impl-2", "box-l", "implementer", apitest.WithScopes("read", "write"))
		impl1.Call("claim.take", apitest.P{"key": first}, body{}).WantSuccess(t)
		fix := w.claimRefused(impl2, second, "reserved", b)
		var offered string
		for _, k := range []string{underB, underC} {
			if strings.HasSuffix(fix, "/"+k+"/claim") {
				offered = k
			}
		}
		if offered == "" {
			t.Fatalf("the fix_call is %s; want claim.take on %s or %s", fix, underB, underC)
		}
		impl2.Call("claim.take", apitest.P{"key": offered}, body{}).WantSuccess(t)
	})
}

// TestPlannerFixCallWithoutRefusedClaim (R227, R229): a refused planner
// claim is taken from the arc it counted under, the arc itself. With
// Capacity 3, Checkout being shaped at least 0, Search at least 1 and
// Refunds at least 2, a claim on Checkout is refused reserved for Search,
// and its
// fix_call claims Search's ready ticket: without the refused claim, the
// places left cover Refunds' at least.
func TestPlannerFixCallWithoutRefusedClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 3} })
		a, b, c := w.arcIn("shaping", "Checkout"), w.arcIn("building", "Search"), w.arcIn("building", "Refunds")
		underB := w.child(b, "Index the titles")
		w.setState(underB, "ready")
		for _, title := range []string{"Refund a gift card", "Refund a voucher"} {
			w.setState(w.child(c, title), "ready")
		}
		w.changeFocus(body{"now": []body{{"arc": a}}})
		w.changeFocus(body{"now": []body{{"arc": a}, {"arc": b, "at_least": 1}, {"arc": c, "at_least": 2}}})
		planner := w.Agent("planner-1", "box-p", "implementer", apitest.WithScopes("read", "write"))
		if fix := w.claimRefused(planner, a, "reserved", b); !strings.HasSuffix(fix, "/"+underB+"/claim") {
			t.Errorf("the fix_call is %s; want claim.take on %s", fix, underB)
		}
	})
}

// TestPlacesFreeAgreesWithClaimCheck (R227): focus.get's places_free
// counts agents' claims only, as the claim check does: with Capacity 4, a
// person's claim and an agent's under PA-10, and PA-20 at least 2 with
// ready work, two places are free beyond the two kept; a second agent's
// claim under PA-10 is taken, and with places_free then 2, a third's is
// refused reserved.
func TestPlacesFreeAgreesWithClaimCheck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 4} })
		a, b := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		var tasks []string
		for _, title := range []string{"Fix the total", "Fix the tax", "Fix the rounding", "Fix the currency"} {
			tasks = append(tasks, w.child(a, title))
		}
		for _, title := range []string{"Index the titles", "Index the authors"} {
			w.setState(w.child(b, title), "ready")
		}
		w.changeFocus(body{"now": []body{{"arc": a}, {"arc": b, "at_least": 2}}})
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		dev.Call("claim.take", apitest.P{"key": tasks[0]}, body{}).WantSuccess(t)
		impl1 := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		impl1.Call("claim.take", apitest.P{"key": tasks[1]}, body{}).WantSuccess(t)
		places := func(want int) {
			t.Helper()
			if g := w.focus(); g.PlacesFree != want || g.MinimumsWaiting != 2 {
				t.Errorf("places_free %d, minimums_waiting %d; want %d and 2", g.PlacesFree, g.MinimumsWaiting, want)
			}
		}
		places(3)
		impl2 := w.Agent("impl-2", "box-l", "implementer", apitest.WithScopes("read", "write"))
		impl2.Call("claim.take", apitest.P{"key": tasks[2]}, body{}).WantSuccess(t)
		places(2)
		impl3 := w.Agent("impl-3", "box-m", "implementer", apitest.WithScopes("read", "write"))
		w.claimRefused(impl3, tasks[3], "reserved", b)
		places(2)
	})
}

// TestTakeoverUnderPausedArc (guard arc_paused_refuses): claim.takeover
// asks the arc limits too. An agent's takeover of a claim under an arc
// paused since is refused paused, and the holder keeps its claim.
func TestTakeoverUnderPausedArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.arcIn("building", "Checkout")
		task := w.child(arc, "Fix the total")
		w.changeFocus(body{"now": []body{{"arc": arc}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		var held struct {
			Claim string `json:"claim"`
		}
		impl.Call("claim.take", apitest.P{"key": task}, body{}).WantSuccess(t).JSON(t, &held)
		w.changeFocus(body{"paused": []body{{"arc": arc}}})
		coord := w.Agent("coord-1", "box-l", "coordinator", apitest.WithScopes("read", "write"))
		r := coord.Call("claim.takeover", apitest.P{"key": task}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"force": true, "reason": "Its holder stopped."})
		r.WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		if !strings.Contains(string(r.Body), `"reason":"paused"`) {
			t.Errorf("the takeover's refusal: %s; want reason paused", r.Body)
		}
		var state string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT state FROM claim WHERE id = ?", held.Claim).Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != "active" {
			t.Errorf("the holder's claim is %s after the refused takeover; want active", state)
		}
	})
}
