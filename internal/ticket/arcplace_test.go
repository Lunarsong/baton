package ticket_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/focus"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// arcIn files an arc as lead and sets its state in the row.
func (w *world) arcIn(state, title string) string {
	w.t.Helper()
	key := w.create(w.lead, apitest.PA, body{"type": "arc", "title": title})
	w.setState(key, state)
	return key
}

// setState sets a ticket's state in its row, with no event.
func (w *world) setState(key, state string) {
	w.t.Helper()
	ws, n := splitKey(w.t, key)
	if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?",
		state, w.WS(ws), n); err != nil {
		w.t.Fatal(err)
	}
}

// focus reads the workspace's focus as lead.
func (w *world) focus() api.FocusGetOut {
	w.t.Helper()
	var out api.FocusGetOut
	w.lead.Call("focus.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// changeFocus changes the focus as lead at its current version.
func (w *world) changeFocus(b body) {
	w.t.Helper()
	b["expected_version"] = w.focus().Version
	w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, b).WantStatus(w.t, http.StatusOK)
}

// focusEvents are the workspace's focus.changed events, oldest first.
func (w *world) focusEvents() []event {
	w.t.Helper()
	var out []event
	for _, e := range w.objectEvents(apitest.PA, apitest.PA) {
		if e.Type == focus.EventChanged {
			out = append(out, e)
		}
	}
	return out
}

func arcsOf(rows []api.FocusPlace) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Arc)
	}
	return out
}

// TestApproveAndPlaceOneCommand (arcs plan, sections 2 and 4; R221 G12;
// guard approve_place_atomic): a plan's approval with place writes the
// focus version in its own command, focus.changed next to the move, and
// an arc entering Now takes at least 1; the event's changes rebuild the
// stored focus. A place that makes the focus invalid refuses the
// approval 422 focus_invalid with the focus's violations, and neither the
// arc nor the focus moves. next puts the arc last in Next; an approval
// without place leaves the focus as it was; place on any other move is
// refused on place. With no placer registered the approval is refused,
// never made without its place.
func TestApproveAndPlaceOneCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.AllowInternal()
		a, b := w.arcIn("plan-review", "Checkout redesign"), w.arcIn("plan-review", "Search revamp")
		c, d := w.arcIn("plan-review", "Billing export"), w.arcIn("plan-review", "Audit trail")

		out := w.move(w.lead, a, "building", body{"place": "now:1"})
		g := w.focus()
		if g.Version != 1 || !reflect.DeepEqual(g.Now, []api.FocusNowRow{{Arc: a, AtLeast: 1}}) || g.ChangedBy != apitest.LeadHandle {
			t.Fatalf("after the approval with now:1: %+v", g)
		}
		es := w.focusEvents()
		if len(es) != 1 || es[0].Type != focus.EventChanged || es[0].Seq != out.EventSeq+1 {
			t.Fatalf("focus.changed is not next to the move (%d): %+v", out.EventSeq, es)
		}
		var payload, stored string
		q := w.Store().R
		if err := q.QueryRowContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND seq = ?", w.WS(apitest.PA), es[0].Seq).
			Scan(&payload); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(context.Background(), "SELECT body FROM focus WHERE workspace_id = ?", w.WS(apitest.PA)).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		var pl focus.ChangedPayload
		if err := json.Unmarshal([]byte(payload), &pl); err != nil {
			t.Fatal(err)
		}
		if replayed, err := focus.Apply(focus.Focus{}, pl.Changes); err != nil || string(focus.Encode(replayed)) != stored || pl.Version != 1 {
			t.Errorf("replay: %s, %v; stored %s; payload %s", focus.Encode(replayed), err, stored, payload)
		}
		// The approval's focus.changed names its arc and place (R255).
		if pl.Arc != a || pl.Place != "now #1 (at least 1)" {
			t.Errorf("the approval's focus.changed places %q at %q; want %s at now #1 (at least 1)", pl.Arc, pl.Place, a)
		}

		// Now full: the approval is refused with the focus's violations.
		w.changeFocus(body{"now_max": 1, "now": []body{{"arc": a, "at_least": 1}}})
		vb, vf := w.version(b), w.focus().Version
		p := w.try(w.lead, b, "building", body{"place": "now:1"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		wantViolations(t, p, focus.ProblemTooManyInNow+" now")
		// The web reads these two sentences and the violation's numbers
		// (web/src/lib/problem.ts): a change here is made there too.
		if want := "Placing " + b + " at now #1 (at least 1) leaves the focus with 1 problem."; p.Detail != want {
			t.Errorf("the refusal's detail is %q; want %q", p.Detail, want)
		}
		if want := "Make room with focus.change, or send the move with another place."; p.Fix != want {
			t.Errorf("the refusal's fix is %q; want %q", p.Fix, want)
		}
		if v := p.Violations[0]; v.Count != 2 || v.Limit != 1 {
			t.Errorf("the violation says %d over %d; want 2 over 1", v.Count, v.Limit)
		}
		w.wantUnchanged(b, vb)
		if g := w.focus(); g.Version != vf || len(g.Now) != 1 {
			t.Errorf("the focus moved under a refused approval: %+v", g)
		}

		// next puts it last in Next; no place leaves the focus alone.
		w.move(w.lead, b, "building", body{"place": "next"})
		w.move(w.lead, c, "building", body{"place": "next"})
		if g := w.focus(); g.Version != vf+2 || !reflect.DeepEqual(arcsOf(g.Next), []string{b, c}) {
			t.Errorf("after two approvals with next: %+v", g)
		}
		n := len(w.focusEvents())
		w.move(w.lead, d, "building", nil)
		if len(w.focusEvents()) != n {
			t.Errorf("an approval without place wrote the focus")
		}

		// place goes only with a plan's approval.
		w.setState(d, "plan-review")
		w.try(w.lead, d, "shaping", body{"reason": "Too broad.", "place": "next"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		task := w.create(w.lead, apitest.PA, body{"title": "Refund flow"})
		w.try(w.lead, task, "ready", body{"place": "next"}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)

		// No placer: refused, and nothing moves.
		vd := w.version(d)
		p0 := ticket.ArcPlacer()
		ticket.UsePlacer(nil)
		t.Cleanup(func() { ticket.UsePlacer(p0) })
		if r := w.try(w.lead, d, "building", body{"place": "later"}); r.Status != http.StatusInternalServerError {
			t.Errorf("without a placer: %d %s; want refused", r.Status, r.Body)
		}
		w.wantUnchanged(d, vd)
		ticket.UsePlacer(p0)
	})
}

// TestApprovePlaceOverCapacity (arcs plan, section 2; R221 G12): an
// approval whose place puts Now's minimums over the workspace's capacity
// is refused 422 focus_invalid with minimums_over_capacity, as
// focus.change is, the arc entering Now counting its at least of 1; the
// arc and the focus stay as they were. Next takes it.
func TestApprovePlaceOverCapacity(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.arcIn("building", "Checkout redesign"), w.arcIn("plan-review", "Search revamp")
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 1} })
		w.changeFocus(body{"now": []body{{"arc": a, "at_least": 1}}})
		vb, vf := w.version(b), w.focus().Version

		p := w.try(w.lead, b, "building", body{"place": "now:2"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		wantViolations(t, p, focus.ProblemMinimumsOverCapacity+" now")
		w.wantUnchanged(b, vb)
		if g := w.focus(); g.Version != vf || !reflect.DeepEqual(g.Now, []api.FocusNowRow{{Arc: a, AtLeast: 1}}) {
			t.Errorf("the focus moved under a refused approval: %+v", g)
		}
		w.move(w.lead, b, "building", body{"place": "next"})
		if g := w.focus(); g.Version != vf+1 || !reflect.DeepEqual(arcsOf(g.Next), []string{b}) {
			t.Errorf("after the approval with next: %+v", g)
		}
	})
}

// TestApprovePausedArc (arcs plan, section 2; R221 G12): a paused arc's
// approval with place takes it out of its pause, and the pause's
// exceptions leave the focus with it, since an exception is a smaller
// arc that runs only while the arc around it is paused; in Now the arc's
// children run under it. The change wording records each move, and
// replays to the stored focus.
func TestApprovePausedArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, x := w.arcIn("plan-review", "Checkout redesign"), w.arcIn("building", "Search revamp")
		e := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Refund flow", "parent": a})
		w.changeFocus(body{"now": []body{{"arc": x}}, "paused": []body{{"arc": a, "except": []string{e}}}})

		w.move(w.lead, a, "building", body{"place": "now:1"})
		g := w.focus()
		if !reflect.DeepEqual(arcsOf(rowsOf(g.Now)), []string{a, x}) || len(g.Paused) != 0 || len(g.Next) != 0 {
			t.Fatalf("after the paused arc's approval: %+v", g)
		}
		es := w.focusEvents()
		want := []any{a + ": paused #1 to now #1 (at least 1)", x + ": now #1 (at least 1) to now #2 (at least 1)", e + ": except #1 of " + a + " to later"}
		if got := es[len(es)-1].Payload["changes"]; !reflect.DeepEqual(got, want) {
			t.Errorf("changes %q; want %q", got, want)
		}
		var stored string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT body FROM focus WHERE workspace_id = ?", w.WS(apitest.PA)).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		before, err := focus.Apply(focus.Focus{}, changesOf(es[0]))
		if err != nil {
			t.Fatal(err)
		}
		if after, err := focus.Apply(before, changesOf(es[1])); err != nil || string(focus.Encode(after)) != stored {
			t.Errorf("replay: %s, %v; stored %s", focus.Encode(after), err, stored)
		}
	})
}

// rowsOf is Now's rows as places, for arcsOf.
func rowsOf(rows []api.FocusNowRow) []api.FocusPlace {
	var out []api.FocusPlace
	for _, r := range rows {
		out = append(out, api.FocusPlace{Arc: r.Arc})
	}
	return out
}

// changesOf is a focus.changed event's change wording.
func changesOf(e event) []string {
	var out []string
	for _, c := range e.Payload["changes"].([]any) {
		out = append(out, c.(string))
	}
	return out
}

// TestReopenIntoFullFocus: a reopen when the focus names its most arcs
// (focus.MaxArcs) is kept, and its arc is not placed: the reply warns
// focus_full, telling the mover to place the arc by hand, and the focus's
// history records the reopen as it was, in a version that changes nothing.
func TestReopenIntoFullFocus(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var next []body
		for range focus.MaxArcs {
			next = append(next, body{"arc": w.arcIn("building", "Search revamp")})
		}
		w.changeFocus(body{"next": next})
		a := w.arcIn("done", "Checkout redesign")
		out := w.move(w.lead, a, "building", body{"reason": "Refunds came back."})
		words := "The focus is full, so " + a + " is not placed; place it by hand."
		if len(out.Warnings) != 1 || out.Warnings[0].Code != focus.WarningFocusFull || out.Warnings[0].Detail != words {
			t.Errorf("the reopen's warnings %+v; want focus_full, %q", out.Warnings, words)
		}
		g := w.focus()
		if g.Version != 2 || len(g.Next) != focus.MaxArcs || reflect.DeepEqual(arcsOf(g.Next)[0], a) {
			t.Errorf("after the reopen: version %d, %d in Next; want version 2, the %d arcs as they were", g.Version, len(g.Next), focus.MaxArcs)
		}
		line := a + " reopened while the focus was full, so it was not placed."
		if len(g.History) == 0 || g.History[0].Change != line {
			t.Errorf("the focus's history %+v; want its newest %q", g.History, line)
		}
		// The version that changes nothing replays, and names no place
		// for focus_after_approval to judge: the focus's checks pass.
		for _, c := range w.App.Checks() {
			if c.Group == focus.GroupFocus {
				if err := c.Run(context.Background(), w.Store().R); err != nil {
					t.Errorf("%s, after the reopen: %v", c.Name, err)
				}
			}
		}
	})
}

// TestApprovedReopensIntoFullFocus (BAT-294): approving a proposal answers as
// the operation it runs does, warnings and all: a reopen's, and that of
// several projects' moves at once, which names the move by its place, say
// the focus was too full to place the project.
func TestApprovedReopensIntoFullFocus(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("coord-1", "box-c", "coordinator", apitest.WithScopes("read", "write", "propose"))
		var next []body
		for range focus.MaxArcs {
			next = append(next, body{"arc": w.arcIn("building", "Search revamp")})
		}
		w.changeFocus(body{"next": next})
		idea, one, many := w.arcIn("idea", "Seats for four"), w.arcIn("done", "Checkout redesign"), w.arcIn("done", "Gift cards")
		reopen := func(key string) body {
			return body{"expected_version": w.version(key), "to": "building", "reason": "Refunds came back."}
		}
		approve := func(op string, p apitest.P, b body, out any) {
			t.Helper()
			params := p
			if op == "arcs.move" {
				params = nil // its workspace is the proposal's
			}
			var made api.ProposalCreateOut
			coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "p-" + op, "operation": op, "params": params, "body": b, "reason": "The refunds need work again."}).
				WantSuccess(t).JSON(t, &made)
			sent := body{"idempotency_key": "a-" + op, "proposal": made.Proposal.Key}
			for k, v := range b {
				sent[k] = v
			}
			w.lead.Call(op, p, sent).WantSuccess(t).JSON(t, out)
		}
		want := func(what string, got []problem.Violation, field, key string) {
			t.Helper()
			words := "The focus is full, so " + key + " is not placed; place it by hand."
			if len(got) != 1 || got[0].Code != focus.WarningFocusFull || got[0].Field != field || got[0].Detail != words {
				t.Errorf("%s: warnings %+v; want focus_full on %s, %q", what, got, field, words)
			}
		}
		var moved api.TicketTransitionOut
		approve("ticket.transition", apitest.P{"key": one}, reopen(one), &moved)
		want("a move approved", moved.Warnings, "focus", one)

		back := reopen(many)
		back["key"] = many
		var moves api.ArcsMoveOut
		approve("arcs.move", apitest.P{"ws": apitest.PA}, body{"moves": []body{{"key": idea, "to": "to-shape", "expected_version": w.version(idea)}, back}}, &moves)
		if len(moves.Moved) != 2 {
			t.Fatalf("the moves approved: %+v, want both made", moves)
		}
		want("several moves approved", moves.Warnings, "moves[1].focus", many)
	})
}

// TestReopenTopOfNext (arcs plan, sections 2 and 4; R188; guard
// reopen_place): Reopen returns a done arc to Building with its tickets as
// they are, at the top of Next, its focus.changed next to the move; an
// arc already at Next's top writes no version; one still listed in Now
// leaves it for Next's top. Reopen takes no place.
func TestReopenTopOfNext(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		x, a := w.arcIn("building", "Search revamp"), w.arcIn("building", "Checkout redesign")
		child := w.create(w.lead, apitest.PA, body{"title": "Refund flow", "parent": a})
		w.changeFocus(body{"next": []body{{"arc": x}}})
		w.setState(a, "done")
		vc := w.version(child)
		reason := body{"reason": "Refunds came back."}

		w.try(w.lead, a, "building", body{"reason": "Refunds came back.", "place": "now:1"}).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		out := w.move(w.lead, a, "building", reason)
		g := w.focus()
		if g.Version != 2 || !reflect.DeepEqual(arcsOf(g.Next), []string{a, x}) {
			t.Fatalf("after the reopen: %+v", g)
		}
		es := w.focusEvents()
		if len(es) != 2 || es[1].Seq != out.EventSeq+1 {
			t.Fatalf("focus.changed is not next to the reopen (%d): %+v", out.EventSeq, es)
		}
		// The reopen's names its arc and place; focus.change's neither (R255).
		if es[1].Payload["arc"] != a || es[1].Payload["place"] != "next #1" || es[0].Payload["arc"] != nil || es[0].Payload["place"] != nil {
			t.Errorf("focus.changed's arc and place: focus.change's %v, %v; the reopen's %v, %v; want none, then %s at next #1",
				es[0].Payload["arc"], es[0].Payload["place"], es[1].Payload["arc"], es[1].Payload["place"], a)
		}
		w.wantUnchanged(child, vc)

		// Already Next #1: no version.
		w.setState(a, "done")
		w.move(w.lead, a, "building", reason)
		if g := w.focus(); g.Version != 2 || len(w.focusEvents()) != 2 {
			t.Errorf("a reopen at Next's top wrote the focus: %+v", g)
		}

		// Still in Now: it leaves for Next's top.
		w.changeFocus(body{"now": []body{{"arc": a}}, "next": []body{{"arc": x}}})
		w.setState(a, "done")
		w.move(w.lead, a, "building", reason)
		if g := w.focus(); g.Version != 4 || len(g.Now) != 0 || !reflect.DeepEqual(arcsOf(g.Next), []string{a, x}) {
			t.Errorf("a reopen from Now: %+v", g)
		}
	})
}

// TestFinishedLeavesFocus (R409; guard finished_leaves_focus): an arc
// moved into a done or closed state leaves the focus in its move's own
// command, the system's focus.changed next to the move: out of Now with
// Now's other rows, loose work and the caps as they were, out of Next,
// and out of a paused arc's exceptions. A dropped paused arc's exceptions
// still open go to the top of Next in their order, and a closed one
// leaves with it. The history says why. An arc in no lane writes nothing,
// a smaller arc still open keeps its place, and a reopen after the leave
// puts the arc at the top of Next (R188).
func TestFinishedLeavesFocus(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		left := func(t *testing.T, w *world, out api.TicketTransitionOut, version int64, want string) {
			t.Helper()
			g := w.focus()
			es := w.focusEvents()
			e := es[len(es)-1]
			if g.Version != version || e.Seq != out.EventSeq+1 {
				t.Fatalf("focus version %d (want %d), its focus.changed at %d, the move at %d", g.Version, version, e.Seq, out.EventSeq)
			}
			if e.Actor["kind"] != "system" || e.Payload["place"] != "later" {
				t.Errorf("focus.changed by %v at %v; want the system's, at later", e.Actor, e.Payload["place"])
			}
			if len(g.History) == 0 || g.History[0].Change != want || g.History[0].By != "system" {
				t.Errorf("history: %+v; want %q by system", g.History, want)
			}
		}
		t.Run("done from Now", func(t *testing.T) {
			w := newWorld(t, engine)
			x, a, y := w.arcIn("building", "Search revamp"), w.arcIn("checking", "Checkout redesign"), w.arcIn("building", "Refunds")
			w.changeFocus(body{"now": []body{{"arc": x, "at_least": 2, "at_most": 3}, {"arc": a}, {"arc": y}}, "loose_at": 2})
			out := w.move(w.lead, a, "done", nil)
			left(t, w, out, 2, a+" is done, so it leaves Now.")
			g := w.focus()
			if now := g.Now; !reflect.DeepEqual(arcsOf(rowsOf(now)), []string{x, y}) || g.LooseAt != 1 || now[0].AtLeast != 2 || now[0].AtMost != 3 {
				t.Errorf("Now after %s is done: %+v, loose at %d", a, now, g.LooseAt)
			}
		})
		t.Run("dropped from Next", func(t *testing.T) {
			w := newWorld(t, engine)
			x, a, y := w.arcIn("building", "Search revamp"), w.arcIn("building", "Checkout redesign"), w.arcIn("building", "Refunds")
			w.changeFocus(body{"next": []body{{"arc": x}, {"arc": a}, {"arc": y}}})
			out := w.move(w.lead, a, "dropped", body{"reason": "Not needed."})
			left(t, w, out, 2, a+" is dropped, so it leaves Next.")
			if g := w.focus(); !reflect.DeepEqual(arcsOf(g.Next), []string{x, y}) {
				t.Errorf("Next after %s is dropped: %+v", a, g.Next)
			}
		})
		t.Run("a paused arc's exception", func(t *testing.T) {
			w := newWorld(t, engine)
			p := w.arcIn("building", "Search revamp")
			c, d := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Facets", "parent": p}), w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Synonyms", "parent": p})
			w.setState(c, "checking")
			w.setState(d, "building")
			w.changeFocus(body{"paused": []body{{"arc": p, "except": []string{c, d}}}})
			out := w.move(w.lead, c, "done", nil)
			left(t, w, out, 2, c+" is done, so it no longer runs on while "+p+" is paused.")
			if g := w.focus(); len(g.Paused) != 1 || g.Paused[0].Arc != p || !reflect.DeepEqual(g.Paused[0].Except, []string{d}) {
				t.Errorf("Paused after %s is done: %+v", c, g.Paused)
			}
		})
		t.Run("a dropped pause's open exceptions go to the top of Next", func(t *testing.T) {
			w := newWorld(t, engine)
			x, p := w.arcIn("building", "Refunds"), w.arcIn("building", "Search revamp")
			c := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Facets", "parent": p})
			e := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Spelling", "parent": p})
			d := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Synonyms", "parent": p})
			w.setState(c, "building")
			w.setState(e, "building")
			w.setState(d, "checking")
			w.changeFocus(body{"next": []body{{"arc": x}}, "paused": []body{{"arc": p, "except": []string{c, e, d}}}})
			// A parent move takes c out of p; the pause still lists it, so it runs on, and goes to Next too.
			w.lead.Call("link.add", apitest.P{"key": c}, body{"kind": "child-of", "target": x}).WantStatus(t, http.StatusCreated)
			w.setState(e, "done")
			out := w.move(w.lead, p, "dropped", body{"reason": "Not needed."})
			left(t, w, out, 2, p+" is dropped, so it leaves Paused; its exceptions "+c+" and "+d+" go to the top of Next; "+e+" leaves with it.")
			if g := w.focus(); len(g.Paused) != 0 || !reflect.DeepEqual(arcsOf(g.Next), []string{c, d, x}) {
				t.Errorf("after %s is dropped: Paused %+v, Next %v; want Next [%s %s %s]", p, g.Paused, arcsOf(g.Next), c, d, x)
			}
		})
		t.Run("an agent's accept", func(t *testing.T) {
			w := newWorld(t, engine)
			approver := w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
			x, a := w.arcIn("building", "Search revamp"), w.arcIn("checking", "Checkout redesign")
			w.changeFocus(body{"now": []body{{"arc": a}, {"arc": x}}})
			left(t, w, w.move(approver, a, "done", nil), 2, a+" is done, so it leaves Now.")
		})
		t.Run("in no lane", func(t *testing.T) {
			w := newWorld(t, engine)
			x, a := w.arcIn("building", "Search revamp"), w.arcIn("checking", "Checkout redesign")
			w.changeFocus(body{"now": []body{{"arc": x}}})
			w.move(w.lead, a, "done", nil)
			if g := w.focus(); g.Version != 1 || len(w.focusEvents()) != 1 {
				t.Errorf("an arc in no lane wrote the focus: %+v", g)
			}
		})
		t.Run("a smaller arc stays", func(t *testing.T) {
			w := newWorld(t, engine)
			p := w.arcIn("building", "Search revamp")
			c := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Facets", "parent": p})
			w.setState(c, "building")
			w.changeFocus(body{"now": []body{{"arc": p}}, "next": []body{{"arc": c}}})
			out := w.move(w.lead, p, "dropped", body{"reason": "Not needed."})
			left(t, w, out, 2, p+" is dropped, so it leaves Now.")
			if g := w.focus(); len(g.Now) != 0 || !reflect.DeepEqual(arcsOf(g.Next), []string{c}) {
				t.Errorf("after %s is dropped: %+v", p, g)
			}
		})
		t.Run("a reopen after the leave goes to the top of Next", func(t *testing.T) {
			w := newWorld(t, engine)
			x, a := w.arcIn("building", "Search revamp"), w.arcIn("checking", "Checkout redesign")
			w.changeFocus(body{"now": []body{{"arc": a}, {"arc": x}}})
			w.move(w.lead, a, "done", nil)
			w.try(w.lead, a, "building", body{"reason": "Refunds came back.", "place": "now:1"}).
				WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			w.move(w.lead, a, "building", body{"reason": "Refunds came back."})
			g := w.focus()
			if g.Version != 3 || len(w.focusEvents()) != 3 || !reflect.DeepEqual(arcsOf(rowsOf(g.Now)), []string{x}) || !reflect.DeepEqual(arcsOf(g.Next), []string{a}) {
				t.Errorf("after the reopen: %+v", g)
			}
		})
	})
}

// TestFinishedMovesUp (R409; guard finished_moves_up): with the
// workspace's arc_finished move_up, set with config.change, an arc in Now
// that finishes moves the first open arc in Next up, in the leave's own
// version: to the end of Now, after the arcs already there and above a
// loose row that is last, at least 1, so two arcs finishing in either
// order move Next's first two up in Next's order. A done arc first in
// Next is passed over, and the history names what moved up. An arc
// leaving Next moves nothing up, nor does one
// leaving Now with no open arc in Next. config.change refuses a value it
// does not know.
func TestFinishedMovesUp(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		moveUp := func(t *testing.T, w *world) {
			t.Helper()
			var got api.ConfigGetOut
			w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			raw, _ := json.Marshal(got.Config)
			var cfg map[string]any
			_ = json.Unmarshal(raw, &cfg)
			cfg["arc_finished"] = "sometimes"
			if r := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": cfg}); r.Status < 400 {
				t.Fatalf("config.change took arc_finished \"sometimes\": %d", r.Status)
			}
			cfg["arc_finished"] = "move_up"
			w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": cfg}).WantStatus(t, http.StatusOK)
		}
		t.Run("done from Now", func(t *testing.T) {
			w := newWorld(t, engine)
			moveUp(t, w)
			x, a, y := w.arcIn("building", "Search revamp"), w.arcIn("checking", "Checkout redesign"), w.arcIn("building", "Refunds")
			d, n, m := w.arcIn("checking", "Receipts"), w.arcIn("building", "Gift cards"), w.arcIn("building", "Tax table")
			w.changeFocus(body{"now": []body{{"arc": x}, {"arc": a, "at_least": 2, "at_most": 3}, {"arc": y}}, "loose_at": 2,
				"next": []body{{"arc": d}, {"arc": n}, {"arc": m}}})
			w.setState(d, "done")
			out := w.move(w.lead, a, "done", nil)
			g := w.focus()
			es := w.focusEvents()
			if e := es[len(es)-1]; g.Version != 2 || e.Seq != out.EventSeq+1 || e.Actor["kind"] != "system" {
				t.Fatalf("focus version %d, its focus.changed at %d by %v, the move at %d", g.Version, e.Seq, e.Actor, out.EventSeq)
			}
			if now := g.Now; !reflect.DeepEqual(arcsOf(rowsOf(now)), []string{x, y, n}) || g.LooseAt != 1 || now[2].AtLeast != 1 || now[2].AtMost != 0 {
				t.Errorf("Now after %s is done: %+v, loose at %d; want %s last at least 1, loose at 1", a, now, g.LooseAt, n)
			}
			if !reflect.DeepEqual(arcsOf(g.Next), []string{d, m}) {
				t.Errorf("Next after %s moved up: %+v", n, g.Next)
			}
			if want := a + " is done, so it leaves Now; " + n + " moves up from Next."; len(g.History) == 0 || g.History[0].Change != want {
				t.Errorf("history: %+v; want %q", g.History, want)
			}
		})
		// Review 41d's world: two arcs in Now finish one after the other,
		// in either order; Next's first two join the end of Now in Next's
		// order, above the loose row that is last.
		for _, first := range []string{"Alpha", "Beta"} {
			t.Run("two finishes, "+first+" first", func(t *testing.T) {
				w := newWorld(t, engine)
				moveUp(t, w)
				a, b := w.arcIn("checking", "Alpha"), w.arcIn("checking", "Beta")
				n1, n2, n3 := w.arcIn("building", "N1"), w.arcIn("building", "N2"), w.arcIn("building", "N3")
				w.changeFocus(body{"now": []body{{"arc": a}, {"arc": b}}, "loose_at": 2, "next": []body{{"arc": n1}, {"arc": n2}, {"arc": n3}}})
				order := []string{a, b}
				if first == "Beta" {
					order = []string{b, a}
				}
				for _, k := range order {
					w.move(w.lead, k, "done", nil)
				}
				g := w.focus()
				if !reflect.DeepEqual(arcsOf(rowsOf(g.Now)), []string{n1, n2}) || g.LooseAt != 2 || !reflect.DeepEqual(arcsOf(g.Next), []string{n3}) || g.Version != 3 {
					t.Errorf("Now %v, loose at %d, Next %v, version %d; want Now [%s %s], loose at 2, Next [%s], version 3",
						arcsOf(rowsOf(g.Now)), g.LooseAt, arcsOf(g.Next), g.Version, n1, n2, n3)
				}
				if want := order[1] + " is done, so it leaves Now; " + n2 + " moves up from Next."; len(g.History) == 0 || g.History[0].Change != want {
					t.Errorf("history: %+v; want %q", g.History, want)
				}
			})
		}
		t.Run("a loose row the leave leaves last stays last", func(t *testing.T) {
			w := newWorld(t, engine)
			moveUp(t, w)
			x, a, n := w.arcIn("building", "Search revamp"), w.arcIn("checking", "Checkout redesign"), w.arcIn("building", "Refunds")
			w.changeFocus(body{"now": []body{{"arc": x}, {"arc": a}}, "loose_at": 1, "next": []body{{"arc": n}}})
			if w.move(w.lead, a, "done", nil); !reflect.DeepEqual(arcsOf(rowsOf(w.focus().Now)), []string{x, n}) || w.focus().LooseAt != 2 {
				t.Errorf("after %s is done: %+v; want Now [%s %s], loose at 2", a, w.focus(), x, n)
			}
		})
		t.Run("from Next nothing moves up", func(t *testing.T) {
			w := newWorld(t, engine)
			moveUp(t, w)
			x, a, n := w.arcIn("building", "Search revamp"), w.arcIn("building", "Checkout redesign"), w.arcIn("building", "Refunds")
			w.changeFocus(body{"now": []body{{"arc": x}}, "next": []body{{"arc": a}, {"arc": n}}})
			w.move(w.lead, a, "dropped", body{"reason": "Not needed."})
			if g := w.focus(); g.Version != 2 || !reflect.DeepEqual(arcsOf(rowsOf(g.Now)), []string{x}) || !reflect.DeepEqual(arcsOf(g.Next), []string{n}) {
				t.Errorf("after %s is dropped from Next: %+v", a, g)
			}
		})
		t.Run("no open arc in Next", func(t *testing.T) {
			w := newWorld(t, engine)
			moveUp(t, w)
			x, a := w.arcIn("building", "Search revamp"), w.arcIn("checking", "Checkout redesign")
			w.changeFocus(body{"now": []body{{"arc": x}, {"arc": a}}})
			w.move(w.lead, a, "done", nil)
			if g := w.focus(); g.Version != 2 || !reflect.DeepEqual(arcsOf(rowsOf(g.Now)), []string{x}) || len(g.Next) != 0 {
				t.Errorf("after %s is done with Next empty: %+v", a, g)
			}
		})
	})
}
