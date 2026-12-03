package needs_test

import (
	"net/url"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// startOf describes needs.get's Start here for a failure: its reason, the
// ticket it holds, the agent waiting and the row's object or ticket.
func startOf(out api.NeedsGetOut) string {
	s := out.Start
	if s == nil {
		return "none"
	}
	of := s.Row.Object
	if of == "" {
		of = s.Row.Ticket
	}
	return s.Why + " " + of + " holds=" + s.Holds + " waiting=" + s.Waiting
}

// TestNeedsStart (R464, R469): Start here is one action row that stands
// out, and none when nothing does: a decision a person or an agent asked,
// blocking nothing, is no start; one blocking a ticket holds it up, and an
// agent that claims the ticket waits on it; a high one stands out by its
// urgency, and an urgent one that blocks a ticket still names it and the
// agent waiting. The workspace filter narrows it as it narrows the rows, and a
// counts read or a section's page names none. Guard needs_start.
func TestNeedsStart(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.raise(w.lead, apitest.PA, "pat", nil)
		if got := startOf(needs(t, w.pat, nil)); got != "none" {
			t.Errorf("with a plain decision, Start here is %s; want none", got)
		}
		w.raise(w.impl, apitest.PA, "pat", nil)
		if got := startOf(needs(t, w.pat, nil)); got != "none" {
			t.Errorf("with a decision an agent asked, blocking nothing, Start here is %s; want none", got)
		}
		task := w.ticket(apitest.PA, "Gift card totals")
		w.Clock.Advance(time.Minute)
		held := w.raise(w.lead, apitest.PA, "pat", nil, task)
		if got, want := startOf(needs(t, w.pat, nil)), "holds "+held+" holds="+task+" waiting="; got != want {
			t.Errorf("with a decision that blocks %s, Start here is %s; want %s", task, got, want)
		}
		w.impl.Call("claim.take", apitest.P{"key": task}, body{}).WantSuccess(t)
		if got, want := startOf(needs(t, w.pat, nil)), "holds "+held+" holds="+task+" waiting=impl-1"; got != want {
			t.Errorf("with impl-1 holding %s, Start here is %s; want %s", task, got, want)
		}
		w.Clock.Advance(time.Minute)
		high := w.raise(w.lead, apitest.PA, "pat", body{"urgency": api.UrgencyHigh})
		out := needs(t, w.pat, nil)
		if got, want := startOf(out), "urgency "+high+" holds= waiting="; got != want {
			t.Errorf("with a high decision, Start here is %s; want %s", got, want)
		}
		if out.Start != nil && (out.Start.Row.Section != api.SectionDecide || out.Start.Row.Urgency != api.UrgencyHigh || out.Start.Row.What == "") {
			t.Errorf("Start here's row is not as Decide lists it: %+v", out.Start.Row)
		}
		w.Clock.Advance(time.Minute)
		urgent := w.raise(w.lead, apitest.PA, "pat", body{"urgency": api.UrgencyUrgent}, task)
		if got, want := startOf(needs(t, w.pat, nil)), "urgency "+urgent+" holds="+task+" waiting=impl-1"; got != want {
			t.Errorf("with an urgent decision that blocks %s, which impl-1 holds, Start here is %s; want %s", task, got, want)
		}
		for _, q := range []url.Values{{"fields": {"counts"}}, {"section": {api.SectionDecide}}, {"workspace": {apitest.PB}}} {
			if got := startOf(needs(t, w.pat, q)); got != "none" {
				t.Errorf("needs.get?%s names Start here %s; want none", q.Encode(), got)
			}
		}
	})
}

// TestNeedsStartOrder (R469): the most overdue first, then urgent before
// high, then what holds up someone's work (it blocks a ticket, and an
// agent waits on it when one claims a ticket it blocks, which is then the
// ticket it holds, though its cost names another first), the oldest
// first; a row that only waits is never the start, though an agent asked
// it. Each pick is answered in turn. Guard needs_start_order.
func TestNeedsStartOrder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		task := w.ticket(apitest.PA, "Gift card totals")
		claimed := w.ticket(apitest.PA, "Refund rounding")
		step := func() { w.Clock.Advance(time.Minute) }
		plain := w.raise(w.lead, apitest.PA, "pat", nil)
		step()
		asked := w.raise(w.impl, apitest.PA, "pat", nil)
		step()
		waited := w.raise(w.impl, apitest.PA, "pat", nil, task, claimed)
		step()
		blocks := w.raise(w.lead, apitest.PA, "pat", nil, task)
		step()
		high := w.raise(w.lead, apitest.PA, "pat", body{"urgency": api.UrgencyHigh})
		step()
		urgent := w.raise(w.lead, apitest.PA, "pat", body{"urgency": api.UrgencyUrgent})
		step()
		due := func(after time.Duration) body {
			return body{"default": body{"option": "A", "deadline": w.Clock.NowMs() + after.Milliseconds(), "on_deadline": "keep_waiting"}}
		}
		later := w.raise(w.lead, apitest.PA, "pat", due(6*time.Hour))
		step()
		sooner := w.raise(w.lead, apitest.PA, "pat", due(5*time.Hour))
		w.Clock.Advance(7 * time.Hour)
		w.impl.Call("claim.take", apitest.P{"key": claimed}, body{}).WantSuccess(t)
		for _, want := range []string{
			"overdue " + sooner + " holds= waiting=",
			"overdue " + later + " holds= waiting=",
			"urgency " + urgent + " holds= waiting=",
			"urgency " + high + " holds= waiting=",
			"holds " + waited + " holds=" + claimed + " waiting=impl-1",
			"holds " + blocks + " holds=" + task + " waiting=",
		} {
			out := needs(t, w.pat, nil)
			if got := startOf(out); got != want {
				t.Fatalf("Start here is %s; want %s", got, want)
			}
			w.answer(w.pat, out.Start.Row.Object)
		}
		if got := startOf(needs(t, w.pat, nil)); got != "none" {
			t.Errorf("with %s and %s left, which only wait, Start here is %s; want none", plain, asked, got)
		}
	})
}

// TestNeedsStartPastFirstPage (R469): Start here is picked from every row,
// not a section's first page: the one high decision, the sixth in
// Decide's order, is the start while Decide shows five. Guard
// needs_start_all_rows.
func TestNeedsStartPastFirstPage(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for range api.NeedsRows {
			w.raise(w.lead, apitest.PA, "pat", nil)
			w.Clock.Advance(time.Minute)
		}
		high := w.raise(w.lead, apitest.PA, "pat", body{"urgency": api.UrgencyHigh})
		out := needs(t, w.pat, nil)
		decide := section(t, out, api.SectionDecide)
		for _, r := range decide.Rows {
			if r.Object == high {
				t.Fatalf("Decide's first page shows %s; the test wants it past the page", high)
			}
		}
		if got, want := startOf(out), "urgency "+high+" holds= waiting="; got != want || decide.More != 1 {
			t.Errorf("Start here is %s with Decide's more %d; want %s with 1", got, decide.More, want)
		}
	})
}
