package ticket_test

import (
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcSinceSeen (R410): ticket.get on an arc gives a person read_seq,
// and, once they have a marker on the arc, the arc and its direct children
// changed past it, newest first, at most 20 keys. A claim's renewal, a
// grandchild's change and another ticket's do not count, nor does a ticket
// whose newest change is the person's own; an agent's does. An agent gets
// neither, nor does any ticket but an arc; a person with no marker gets no
// since_seen.
func TestArcSinceSeen(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		arc := w.arcIn("building", "Checkout")
		k1, k2, k3 := w.child(arc, "Fix the total"), w.child(arc, "Gift card order"), w.child(arc, "Receipt lines")
		grand := w.child(k1, "Round the cents")
		other := w.create(w.lead, apitest.PA, nil)
		current := url.Values{"view": {"current"}}
		w.changeFocus(body{"now": []body{{"arc": arc}}})
		w.setState(k3, "ready")
		impl.Call("claim.take", apitest.P{"key": k3}, body{}).WantSuccess(t)

		g := w.get(w.lead, arc, nil)
		if g.SinceSeen != nil || g.ReadSeq == 0 || g.ReadSeq != g.AsOfSeq {
			t.Fatalf("lead's first read of %s: since_seen %+v, read_seq %d, as_of_seq %d; want none, and read_seq the read's sequence", arc, g.SinceSeen, g.ReadSeq, g.AsOfSeq)
		}
		if a := w.get(impl, arc, nil); a.SinceSeen != nil || a.ReadSeq != 0 {
			t.Errorf("impl-1's read of %s: since_seen %+v, read_seq %d; want neither for an agent", arc, a.SinceSeen, a.ReadSeq)
		}
		if k := w.get(w.lead, k1, nil); k.SinceSeen != nil || k.ReadSeq != 0 {
			t.Errorf("lead's read of %s, no arc: since_seen %+v, read_seq %d; want neither", k1, k.SinceSeen, k.ReadSeq)
		}
		w.lead.Call("read_marker.set", nil, body{"scope": "ticket", "workspace": apitest.PA, "ticket": arc, "seq": g.ReadSeq}).WantSuccess(t)
		want := func(what string, c *apitest.Client, q url.Values, count int, keys []string) {
			t.Helper()
			s := w.get(c, arc, q).SinceSeen
			if s == nil || s.Count != count || !slices.Equal(s.Keys, keys) || s.SinceSeq != g.ReadSeq {
				t.Errorf("%s: %s's since_seen on %s %+v; want count %d, keys %v, since_seq %d", what, c.Handle, arc, s, count, keys, g.ReadSeq)
			}
		}
		want("nothing since", w.lead, nil, 0, []string{})

		w.Advance(time.Minute)
		impl.Call("claim.renew", nil, body{"tickets": []string{k3}}).WantSuccess(t)
		w.appendEntry(dev, grand, body{"type": "note", "body": "Half up or half even?"})
		w.appendEntry(dev, other, body{"type": "note", "body": "Unrelated."})
		want("a claim's renewal, a grandchild's entry and another ticket's", w.lead, nil, 0, []string{})

		w.appendEntry(dev, k1, body{"type": "note", "body": "Looking at the totals."})
		w.appendEntry(dev, k2, body{"type": "note", "body": "Which card pays first?"})
		w.appendEntry(dev, arc, body{"type": "note", "body": "Plan holds."})
		want("entries on two children and the arc", w.lead, nil, 3, []string{arc, k2, k1})
		want("the current-state view", w.lead, current, 3, []string{arc, k2, k1})
		if d := w.get(dev, arc, nil); d.SinceSeen != nil || d.ReadSeq == 0 {
			t.Errorf("dev-1, with no marker on %s: since_seen %+v, read_seq %d; want none, and a read_seq", arc, d.SinceSeen, d.ReadSeq)
		}
		if a := w.get(impl, arc, current); a.SinceSeen != nil || a.ReadSeq != 0 {
			t.Errorf("impl-1's current-state view of %s: since_seen %+v, read_seq %d; want neither for an agent", arc, a.SinceSeen, a.ReadSeq)
		}

		w.appendEntry(w.lead, k1, body{"type": "note", "body": "Totals look right to me."})
		want("lead's own entry, the newest change on one of them", w.lead, nil, 2, []string{arc, k2})
		w.appendEntry(impl, k3, body{"type": "status", "body": "Receipt lines print."})
		want("impl-1's entry", w.lead, nil, 3, []string{k3, arc, k2})

		keys := []string{}
		for i := range 22 {
			keys = append([]string{w.create(dev, apitest.PA, body{"title": fmt.Sprintf("Step %d", i), "parent": arc})}, keys...)
		}
		want("22 children filed by dev-1", w.lead, nil, 25, keys[:20])
	})
}

// TestArcMarkerIsOwn (R410): read_marker.set with scope ticket keeps one
// marker per person and ticket, never moves it back, and records no event.
func TestArcMarkerIsOwn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		a, b := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		kid := w.child(a, "Fix the total")
		first := w.get(w.lead, a, nil).ReadSeq
		w.appendEntry(dev, kid, body{"type": "note", "body": "Looking at the totals."})
		later := w.get(w.lead, a, nil).ReadSeq
		set := func(seq int64) {
			t.Helper()
			before := w.get(w.lead, a, nil).AsOfSeq
			w.lead.Call("read_marker.set", nil, body{"scope": "ticket", "workspace": apitest.PA, "ticket": a, "seq": seq}).WantSuccess(t)
			if after := w.get(w.lead, a, nil).AsOfSeq; after != before {
				t.Errorf("read_marker.set to %d: the workspace's sequence %d, then %d; want no event", seq, before, after)
			}
		}
		set(later)
		set(first)
		if s := w.get(w.lead, a, nil).SinceSeen; s == nil || s.SinceSeq != later || s.Count != 0 {
			t.Errorf("lead's marker on %s set to %d, then back to %d: since_seen %+v; want since_seq %d, count 0", a, later, first, s, later)
		}
		if s := w.get(dev, a, nil).SinceSeen; s != nil {
			t.Errorf("dev-1, after lead's marker on %s: since_seen %+v; want none, lead's marker is lead's", a, s)
		}
		if s := w.get(w.lead, b, nil).SinceSeen; s != nil {
			t.Errorf("lead on %s, after lead's marker on %s: since_seen %+v; want none, a marker is one arc's", b, a, s)
		}
	})
}

// TestArcSinceAt (BAT-82): since_seen says when the person last looked. A
// look with nothing new in the workspace is one too; one that an older read
// asks for is not, and what others write moves nothing.
func TestArcSinceAt(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout")
		look := func(seq int64) int64 {
			t.Helper()
			w.Advance(time.Hour)
			w.lead.Call("read_marker.set", nil, body{"scope": "ticket", "workspace": apitest.PA, "ticket": arc, "seq": seq}).WantSuccess(t)
			return w.Clock.NowMs()
		}
		want := func(what string, at, seq int64) {
			t.Helper()
			if s := w.get(w.lead, arc, nil).SinceSeen; s == nil || s.SinceAt != at || s.SinceSeq != seq {
				t.Errorf("%s: since_seen %+v; want since_at %d, since_seq %d", what, s, at, seq)
			}
		}
		first := w.get(w.lead, arc, nil).ReadSeq
		at := look(first)
		want("a first look", at, first)
		w.Advance(time.Hour)
		w.appendEntry(dev, arc, body{"type": "note", "body": "Plan holds."})
		want("dev-1's entry since", at, first)
		next := w.get(w.lead, arc, nil).ReadSeq
		at = look(next)
		want("a second look", at, next)
		at = look(next)
		want("a third, with nothing new in the workspace", at, next)
		look(first)
		want("one that an older read asks for", at, next)
	})
}
