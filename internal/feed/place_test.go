package feed_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/testenv"
)

// place is the place at event seq of ws as next_after gives it, bare at 0.
func (f *fx) place(ws string, seq int64) string {
	f.t.Helper()
	var h string
	if seq > 0 {
		f.must(f.st.R.QueryRowContext(context.Background(), `SELECT e.hash FROM event e JOIN workspace w ON w.id = e.workspace_id WHERE w.key = ? AND e.seq = ?`, ws, seq).Scan(&h))
	}
	return ws + ":" + api.PlaceAt(seq, h).String()
}

// TestPlaceInCutHistory (BAT-285): a place carries the mark of its event. One
// whose event is another here, or past the head, is answered at once on
// event.list and event.read with no events, an epoch that is not the
// server's and another each time, and the head to go on from; the other
// workspaces' places come back as sent. A place the history
// holds reads on, behind the head too, and a bare one is not
// checked. Guard event_place_cut.
func TestPlaceInCutHistory(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.workspace("PE")
		a := f.agent("impl-1", "box-a", "implementer", "PA", "PB")
		ctx := context.Background()
		place := f.place
		hash := func(ws string, seq int64) string {
			_, p, _ := api.ParsePlace(place(ws, seq))
			return p.Mark
		}
		const other = "-0badc0de"
		list := func(after string) *api.EventListOut {
			t.Helper()
			p, err := a.list(ctx, api.EventListIn{After: after})
			if err != nil {
				t.Fatalf("event.list after %s: %v", after, err)
			}
			return p
		}
		f.lead.create("PA", "Cart")
		f.lead.create("PB", "Search")
		at, pb := f.head("PA"), f.head("PB")
		second := f.lead.create("PA", "Checkout")
		f.lead.create("PB", "Sort")
		head := f.head("PA")

		// Held: the place reads on, and its answer's places are marked.
		p := list(place("PA", at) + "," + place("PB", f.head("PB")))
		if lines(p) != "PA ticket.created "+second || p.Epoch != f.epoch() || p.Restarted != nil ||
			!strings.Contains(p.NextAfter+",", place("PA", head)+",") || !strings.Contains(p.NextAfter+",", place("PB", f.head("PB"))+",") {
			t.Errorf("a place held: %q, next_after %s, restarted %v", lines(p), p.NextAfter, p.Restarted)
		}
		if p, err := a.list(ctx, api.EventListIn{After: place("PA", f.head("PA")-2) + "," + place("PB", f.head("PB")), Limit: 1}); err != nil || !p.HasMore ||
			!strings.Contains(p.NextAfter+",", place("PA", p.Events[0].Seq)+",") {
			t.Errorf("a page cut at its limit: %v, next_after %s", err, p.NextAfter)
		}
		// Bare: never checked.
		if p := list(fmt.Sprintf("PA:%d", at)); lines(p) != "PA ticket.created "+second || p.Restarted != nil {
			t.Errorf("a bare place: %q, restarted %v", lines(p), p.Restarted)
		}

		// Void, below the head, at it and past it, the last bare too: PB's
		// place stands, though it has news.
		epochs := map[string]bool{f.epoch(): true}
		for _, void := range []string{fmt.Sprintf("PA:%d", at) + other, fmt.Sprintf("PA:%d", head) + other, fmt.Sprintf("PA:%d", head+5) + other, fmt.Sprintf("PA:%d", head+5)} {
			p := list(void + "," + place("PB", pb))
			if len(p.Events) != 0 || p.HasMore || fmt.Sprint(p.Restarted) != "[PA]" || epochs[p.Epoch] ||
				!strings.Contains(p.NextAfter+",", place("PA", head)+",") || !strings.Contains(p.NextAfter+",", place("PB", pb)+",") {
				t.Errorf("after %s: %d events, epoch %s, restarted %v, next_after %s", void, len(p.Events), p.Epoch, p.Restarted, p.NextAfter)
			}
			epochs[p.Epoch] = true
			if again := list(p.NextAfter); again.Restarted != nil || again.Epoch != f.epoch() {
				t.Errorf("read on from %s: restarted %v, epoch %s", p.NextAfter, again.Restarted, again.Epoch)
			}
		}
		// Held open or not, it is answered at once.
		if p, err := a.list(ctx, api.EventListIn{After: fmt.Sprintf("PA:%d", head) + other, Wait: 600}); err != nil || p.Restarted == nil {
			t.Errorf("a long-poll from a void place: %v", err)
		}

		read := func(in api.EventReadIn) *api.EventReadOut {
			t.Helper()
			in.WS = "PA"
			p, err := a.read(ctx, in)
			if err != nil {
				t.Fatalf("event.read %+v: %v", in, err)
			}
			return p
		}
		if p := read(api.EventReadIn{After: at, Mark: api.MarkOf(hash("PA", at))}); len(p.Events) != 1 || p.Restarted || p.NextAfter != head || p.NextMark != api.MarkOf(hash("PA", head)) {
			t.Errorf("event.read from a place held: %+v", p)
		}
		if p := read(api.EventReadIn{After: at}); len(p.Events) != 1 || p.Restarted {
			t.Errorf("event.read from a bare place: %+v", p)
		}
		if p := read(api.EventReadIn{Limit: 1}); !p.HasMore || p.NextMark != api.MarkOf(hash("PA", p.NextAfter)) {
			t.Errorf("event.read's page cut at its limit: next_after %d, next_mark %s", p.NextAfter, p.NextMark)
		}
		for _, in := range []api.EventReadIn{{After: at, Mark: other[1:]}, {After: head, Mark: other[1:], Wait: 600}, {After: head + 5}} {
			if p := read(in); len(p.Events) != 0 || !p.Restarted || epochs[p.Epoch] || p.NextAfter != head || p.HeadSeq != head || p.NextMark != api.MarkOf(hash("PA", head)) {
				t.Errorf("event.read %+v: %+v", in, p)
			}
		}
	})
}
