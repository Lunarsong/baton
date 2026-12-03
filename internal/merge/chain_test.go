package merge_test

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

// editItem changes item id's text on key as the lead.
func (w *world) editItem(key, id string) {
	w.t.Helper()
	var iv struct {
		Item struct {
			Version int64 `json:"version"`
		} `json:"item"`
	}
	w.lead.Call("item.get", apitest.P{"key": key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &iv)
	w.lead.Call("item.update", apitest.P{"key": key, "id": id}, body{"idempotency_key": w.key("item"), "expected_version": iv.Item.Version,
		"fields": body{"text": "Totals round per line, then per order"}}).WantStatus(w.t, http.StatusOK)
}

// blocked checks that the agent's move of key from ready to in-progress
// is refused blocked (R109f).
func (w *world) blocked(key string) {
	w.t.Helper()
	w.impl.ClaimFirst(w.t, key, "in-progress")
	w.impl.Call("ticket.transition", apitest.P{"key": key}, body{"idempotency_key": w.key("move"), "expected_version": w.get(key).Ticket.Version,
		"to": "in-progress"}).WantProblem(w.t, http.StatusConflict, problem.CodeBlocked)
}

// carriedNote checks that key's last note names each of ids once, as
// carried on for an earlier merge, and not as not returned (R438).
func (w *world) carriedNote(key string, ids ...string) {
	w.t.Helper()
	notes := w.notes(key)
	if len(notes) == 0 {
		w.t.Fatalf("%s has no notes; want its unmerge note to name %v as carried on", key, ids)
	}
	for _, id := range ids {
		var in []string
		for _, s := range strings.Split(notes[len(notes)-1], "\n\n") {
			if head, _, _ := strings.Cut(s, ":"); strings.Contains(s, id) {
				in = append(in, head)
			}
		}
		if len(in) != 1 || in[0] != "Carried on for an earlier merge, and left where they are for its unmerge" {
			w.t.Errorf("%s's unmerge note names %s under %q; want it once, as carried on: %q", key, id, in, notes[len(notes)-1])
		}
	}
}

// where checks, after step, that each wait in waits is open on the ticket
// it maps to, and each item in items is on its ticket.
func (w *world) where(step string, waits, items map[string]string) {
	w.t.Helper()
	for id, want := range waits {
		if on, st := w.wait(id); on != want || st != "open" {
			w.t.Errorf("after %s, wait %s is %s on %s; want open on %s", step, id, st, on, want)
		}
	}
	for id, want := range items {
		if on := w.item(id); on != want {
			w.t.Errorf("after %s, item %s is on %s; want it on %s", step, id, on, want)
		}
	}
}

// TestFoldChainReturns (R438): dup goes into of and of into z, then of and
// dup are unmerged in turn. of's merge carries dup's wait and item on to z
// with their first mark, of's unmerge leaves them there, its note naming
// them as carried on, and dup's returns
// them from z, so the agent is still refused blocked on ready to
// in-progress (R109f). Keep: red before (dup's wait stayed on of and the
// agent's move passed).
func TestFoldChainReturns(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		of, dup, z, third := w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.lead)
		own := w.waitOn(dup, third)
		it := w.addItem(dup, "Totals round per line")
		w.merge(w.impl, dup, of).WantStatus(t, http.StatusOK)
		w.merge(w.impl, of, z).WantStatus(t, http.StatusOK)
		w.unmerge(w.impl, of).WantStatus(t, http.StatusOK)
		w.where(of+"'s unmerge", map[string]string{own: z}, map[string]string{it: z})
		w.carriedNote(of, own, it)
		w.unmerge(w.impl, dup).WantStatus(t, http.StatusOK)
		w.where(dup+"'s unmerge", map[string]string{own: dup}, map[string]string{it: dup})
		if notes := w.notes(dup); len(notes) != 1 || strings.Contains(notes[0], "not returned") {
			t.Errorf("%s's notes after the unmerges: %q; want one, with nothing left behind", dup, notes)
		}
		w.blocked(dup)
		w.Check(t)
	})
}

// TestUnmergeChainThreeDeep (R438): a into b, b into c, c into d, each
// with its own wait and item, and x waiting on a. d already waits on a's
// target, so c's merge cancels a's carried wait and c's unmerge reopens
// it: only merges and unmerges changed it. Unmerged d-side first, each
// unmerge returns only what its own merge moved, from wherever it now is,
// and in the end every wait and item is back where it began. Keep: red
// before (b's unmerge returned c's, and a's wait and item stayed away).
func TestUnmergeChainThreeDeep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		a, b, c, d := w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl)
		ta, tb, tc, x := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		wa, wb, wc := w.waitOn(a, ta), w.waitOn(b, tb), w.waitOn(c, tc)
		ia, ib, ic := w.addItem(a, "Totals round per line"), w.addItem(b, "Receipt shows the gift card"), w.addItem(c, "Refunds keep the code")
		w.waitOn(d, ta)
		on := w.waitOn(x, a)
		w.merge(w.impl, a, b).WantStatus(t, http.StatusOK)
		w.merge(w.impl, b, c).WantStatus(t, http.StatusOK)
		w.merge(w.impl, c, d).WantStatus(t, http.StatusOK)
		if _, st := w.wait(wa); st != "cancelled" {
			t.Errorf("%s's wait %s is %s after %s's merge; want cancelled, as one %s already has", a, wa, st, c, d)
		}
		target := func(step, want string) {
			t.Helper()
			var got string
			w.query("SELECT target FROM wait WHERE id = ?", []any{on}, &got)
			if got != w.ticketID(want) {
				t.Errorf("after %s, %s's wait %s waits on %s's id %s; want %s's", step, x, on, got, want, want)
			}
		}
		target("the merges", d)
		w.unmerge(w.impl, c).WantStatus(t, http.StatusOK)
		w.where(c+"'s unmerge", map[string]string{wa: c, wb: d, wc: c}, map[string]string{ia: d, ib: d, ic: c})
		target(c+"'s unmerge", d)
		w.unmerge(w.impl, b).WantStatus(t, http.StatusOK)
		w.where(b+"'s unmerge", map[string]string{wa: c, wb: b, wc: c}, map[string]string{ia: d, ib: b, ic: c})
		w.unmerge(w.impl, a).WantStatus(t, http.StatusOK)
		w.where(a+"'s unmerge", map[string]string{wa: a, wb: b, wc: c}, map[string]string{ia: a, ib: b, ic: c})
		target(a+"'s unmerge", a)
		for _, k := range []string{a, b, c} {
			if notes := w.notes(k); len(notes) == 0 || !strings.HasPrefix(notes[len(notes)-1], k+" was unmerged") ||
				strings.Contains(notes[len(notes)-1], "not returned") {
				t.Errorf("%s's notes after the unmerges: %q; want its unmerge note last, with nothing left behind", k, notes)
			}
		}
		w.blocked(a)
		w.Check(t)
	})
}

// TestUnmergeChainChanged (R438): dup goes into of and of into z; then the
// ticket dup's carried wait waits on closes, satisfying it, and dup's
// carried item is edited on z. Neither is returned: both stay on z, dup's
// unmerge note names them, and of's, whose merge only carried them, names
// them only as carried on. Keep: red before (of's note named them as not
// returned and dup's did not).
func TestUnmergeChainChanged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, z, third := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		own := w.waitOn(dup, third)
		it := w.addItem(dup, "Totals round per line")
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.merge(w.lead, of, z).WantStatus(t, http.StatusOK)
		w.lead.Call("ticket.transition", apitest.P{"key": third}, body{"idempotency_key": w.key("move"), "expected_version": w.get(third).Ticket.Version,
			"to": "wont-fix", "fields": body{"wont_fix_reason": "Not needed"}}).WantStatus(t, http.StatusOK)
		w.editItem(z, it)
		w.unmerge(w.lead, of).WantStatus(t, http.StatusOK)
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		if on, st := w.wait(own); on != z || st != "satisfied" {
			t.Errorf("%s's satisfied wait is %s on %s after the unmerges; want it left satisfied on %s", dup, st, on, z)
		}
		if on := w.item(it); on != z {
			t.Errorf("%s's edited item is on %s after the unmerges; want it left on %s", dup, on, z)
		}
		if notes := w.notes(dup); len(notes) != 1 || !strings.Contains(notes[0], own) || !strings.Contains(notes[0], it) {
			t.Errorf("%s's notes after the unmerges: %q; want one naming the wait %s and the item %s", dup, notes, own, it)
		}
		w.carriedNote(of, own, it)
		w.Check(t)
	})
}

// TestMergeStaleMark (R438): dup's question wait and item, changed on of
// after dup's merge, stay there at dup's unmerge with dup's mark. They are
// of's own now, so of's merge into z marks them afresh, not as a carry,
// and of's unmerge returns them to of. Keep: red with every mark taken as
// live whatever its merge's unmerge (mutant live in fold-2a2's RESULTS).
func TestMergeStaleMark(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, z, t2 := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		q2 := w.question(w.lead, t2)
		var wo api.WaitAddOut
		w.lead.Call("wait.add", apitest.P{"key": dup}, body{"idempotency_key": w.key("wait"), "kind": "question", "target": q2}).
			WantStatus(t, http.StatusCreated).JSON(t, &wo)
		it := w.addItem(dup, "Totals round per line")
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		for _, to := range []body{{"to": "wont-fix", "fields": body{"wont_fix_reason": "Not needed"}}, {"to": "ready", "reason": "Needed after all"}} {
			to["idempotency_key"], to["expected_version"] = w.key("move"), w.get(t2).Ticket.Version
			w.lead.Call("ticket.transition", apitest.P{"key": t2}, to).WantStatus(t, http.StatusOK)
		}
		w.editItem(of, it)
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		w.where(dup+"'s unmerge", map[string]string{wo.Wait.ID: of}, map[string]string{it: of})
		w.merge(w.lead, of, z).WantStatus(t, http.StatusOK)
		w.where(of+"'s merge", map[string]string{wo.Wait.ID: z}, map[string]string{it: z})
		w.unmerge(w.lead, of).WantStatus(t, http.StatusOK)
		w.where(of+"'s unmerge", map[string]string{wo.Wait.ID: of}, map[string]string{it: of})
		w.Check(t)
	})
}

// TestUnmergeNoteDecision (R438): a decision blocking both dup and of is
// named in ticket.merged, but step 2 cancels dup's wait on it as identical
// to of's, so the merge does not make it about of; the unmerge note names
// it as not made about of, not as staying about it. Keep: red before (the
// note said it stays about of).
func TestUnmergeNoteDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup := w.ticket(w.lead), w.ticket(w.lead)
		var d api.DecisionRaiseOut
		w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical", "addressee": "pat",
			"question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
			"fields":         body{"blocks": []string{dup, of}}}).WantStatus(t, http.StatusCreated).JSON(t, &d)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		notes := w.notes(dup)
		if len(notes) != 1 || strings.Contains(notes[0], "stay about") || !strings.Contains(notes[0], d.Decision.Key+".") ||
			!strings.Contains(notes[0], "not made about "+of) {
			t.Errorf("%s's notes after the unmerge: %q; want one naming %s as not made about %s", dup, notes, d.Decision.Key, of)
		}
		w.Check(t)
	})
}

// TestMergeMarkOtherUnmerge (R438): a mark goes stale only with its own
// merge's unmerge. dup goes into of; another ticket is merged and
// unmerged; of goes into z and is unmerged, then dup: of's merge carried
// dup's wait and item on, and dup's unmerge returns them. Keep: red with
// any ticket's unmerge taken as staling the mark (the fold check's mutant
// stale).
func TestMergeMarkOtherUnmerge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		dup, of, z, x, y, third := w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.lead)
		own := w.waitOn(dup, third)
		it := w.addItem(dup, "Totals round per line")
		w.merge(w.impl, dup, of).WantStatus(t, http.StatusOK)
		w.merge(w.impl, x, y).WantStatus(t, http.StatusOK)
		w.unmerge(w.impl, x).WantStatus(t, http.StatusOK)
		w.merge(w.impl, of, z).WantStatus(t, http.StatusOK)
		w.unmerge(w.impl, of).WantStatus(t, http.StatusOK)
		w.where(of+"'s unmerge", map[string]string{own: z}, map[string]string{it: z})
		w.unmerge(w.impl, dup).WantStatus(t, http.StatusOK)
		w.where(dup+"'s unmerge", map[string]string{own: dup}, map[string]string{it: dup})
		w.blocked(dup)
		w.Check(t)
	})
}

// targetOf reads wait id's target as a ticket key.
func (w *world) targetOf(id string) string {
	w.t.Helper()
	var n int64
	w.query("SELECT t.number FROM wait w JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.target WHERE w.id = ?", []any{id}, &n)
	return apitest.PA + "-" + itoa(n)
}

// leftNothing checks that key's last note is its unmerge note, naming
// nothing as not returned or as carried on.
func (w *world) leftNothing(key string) {
	w.t.Helper()
	notes := w.notes(key)
	if len(notes) == 0 || !strings.HasPrefix(notes[len(notes)-1], key+" was unmerged") ||
		strings.Contains(notes[len(notes)-1], "not returned") || strings.Contains(notes[len(notes)-1], "Carried on") {
		w.t.Errorf("%s's notes after its unmerge: %q; want its unmerge note last, naming nothing left or carried", key, notes)
	}
}

// TestMergeCrossAxisHolder (R443): x waits on tt, and tt goes into t2,
// which retargets x's wait onto t2 with tt's target mark; then the agent
// merges x into into and unmerges it. x's merge moved the wait, with x's
// holder mark, so x's unmerge returns it to x, still on t2, and x is
// blocked again (R109f); tt's unmerge then retargets it back onto tt.
// Keep: red with one mark per wait (x's merge carried tt's mark on, and
// x's unmerge left the wait on into: x was not blocked).
func TestMergeCrossAxisHolder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		x, into, tt, t2 := w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.lead), w.ticket(w.lead)
		wx := w.waitOn(x, tt)
		w.merge(w.lead, tt, t2).WantStatus(t, http.StatusOK)
		w.merge(w.impl, x, into).WantStatus(t, http.StatusOK)
		w.unmerge(w.impl, x).WantStatus(t, http.StatusOK)
		if on, st := w.wait(wx); on != x || st != "open" || w.targetOf(wx) != t2 {
			t.Errorf("after %s's unmerge its wait %s is %s on %s, waiting on %s; want open on %s, waiting on %s", x, wx, st, on, w.targetOf(wx), x, t2)
		}
		w.leftNothing(x)
		w.blocked(x)
		w.unmerge(w.lead, tt).WantStatus(t, http.StatusOK)
		if on, st := w.wait(wx); on != x || st != "open" || w.targetOf(wx) != tt {
			t.Errorf("after %s's unmerge %s's wait %s is %s on %s, waiting on %s; want open on %s, waiting on %s", tt, x, wx, st, on, w.targetOf(wx), x, tt)
		}
		w.leftNothing(tt)
		w.Check(t)
	})
}

// TestMergeCrossAxisTarget (R443): a's own wait on y moves to b with a's
// holder mark; then y goes into z, which retargets the wait onto z with
// y's target mark, and is unmerged. y's merge retargeted the wait, so y's
// unmerge retargets it back onto y, still on b; a's unmerge then returns
// it to a, on y, and a is blocked again (R109f). Keep: red with one mark
// per wait (y's merge carried a's mark on, and y's unmerge left the wait
// on z: finishing z would unblock a while y is open).
func TestMergeCrossAxisTarget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		a, b, y, z := w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.lead), w.ticket(w.lead)
		wa := w.waitOn(a, y)
		w.merge(w.impl, a, b).WantStatus(t, http.StatusOK)
		w.merge(w.impl, y, z).WantStatus(t, http.StatusOK)
		w.unmerge(w.impl, y).WantStatus(t, http.StatusOK)
		if on, st := w.wait(wa); on != b || st != "open" || w.targetOf(wa) != y {
			t.Errorf("after %s's unmerge %s's wait %s is %s on %s, waiting on %s; want open on %s, waiting on %s", y, a, wa, st, on, w.targetOf(wa), b, y)
		}
		w.leftNothing(y)
		w.unmerge(w.impl, a).WantStatus(t, http.StatusOK)
		if on, st := w.wait(wa); on != a || st != "open" || w.targetOf(wa) != y {
			t.Errorf("after %s's unmerge its wait %s is %s on %s, waiting on %s; want open on %s, waiting on %s", a, wa, st, on, w.targetOf(wa), a, y)
		}
		w.leftNothing(a)
		w.blocked(a)
		w.Check(t)
	})
}
