package needs_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCheckOneRowPerTicket (R403): a ticket an agent handed off a day ago
// that nobody picked up, and that is also stale, makes one Check row, the
// hand-off's, which says it is stale too (stale_at), never a second, stale
// row; acknowledging it can't bring the stale row back, though both fall
// due at the same moment and the stale row's id sorts after. A stale
// ticket that wasn't handed off keeps its own row, in Check's words
// "nobody is working on it". The counts, read without words, count the
// rows. The agent's own Check is unchanged. Guard check_one_row_per_ticket.
func TestCheckOneRowPerTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("docs-1", "box-d", "implementer")
		assigned := func(title, agent string) string {
			t.Helper()
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("fold"), "title": title,
				"summary": body{"goal": "The total is right."}, "assignees": []string{agent}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			w.move(w.lead, out.Ticket.Key, "ready", nil)
			return out.Ticket.Key
		}
		handed := assigned("Handed off", "impl-1")
		w.impl.Call("claim.take", apitest.P{"key": handed}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		w.impl.Call("handoff.write", apitest.P{"key": handed}, body{"idempotency_key": w.key("handoff"),
			"stopped_at": "The parser is half done.", "release": true}).WantSuccess(t)
		left := assigned("Left alone", "docs-1")
		w.move(w.lead, left, "in-progress", nil)
		w.Advance(25 * time.Hour)

		rows := func() []api.CheckRow {
			t.Helper()
			return section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks
		}
		on := func(rs []api.CheckRow, key string) (out []api.CheckRow) {
			for _, r := range rs {
				if r.Ticket == key {
					out = append(out, r)
				}
			}
			return out
		}
		counted := func() int {
			t.Helper()
			return needs(t, w.lead, url.Values{"fields": {"counts"}}).Counts.Check
		}
		got := rows()
		h := on(got, handed)
		if len(h) != 1 || h[0].Source != api.CheckBehind || h[0].Code != api.BehindHandoff || h[0].Actor != "impl-1" || h[0].StaleAt == 0 || h[0].StaleAt > w.Clock.NowMs() {
			t.Fatalf("the handed-off, stale ticket's rows: %+v, want the hand-off's alone, stale too (all: %+v)", h, got)
		}
		s := on(got, left)
		if len(s) != 1 || s[0].Source != api.CheckStale || s[0].Actor != "docs-1" || s[0].StaleAt != 0 ||
			s[0].What != left+" has not changed in 1 day, and nobody is working on it" {
			t.Fatalf("the stale ticket nobody handed off: %+v, want its own stale row", s)
		}
		if len(got) != 2 || counted() != 2 {
			t.Fatalf("lead's Check: %d rows, counted %d, want 2 and 2: %+v", len(got), counted(), got)
		}
		// The agent's own Check, in a new session, is its hand-off's row,
		// with the move it needs, as before.
		mine := section(t, needs(t, w.impl.SecondSession(t, "implementer"), url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks
		if len(mine) != 1 || mine[0].Ticket != handed || mine[0].Move == "" || mine[0].StaleAt != 0 {
			t.Fatalf("impl-1's own Check: %+v", mine)
		}

		// Acknowledged, the hand-off's row takes the stale one with it.
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": h[0].At, "id": h[0].ID}).WantStatus(t, http.StatusOK)
		after := rows()
		if rs := on(after, handed); len(rs) != 0 {
			t.Fatalf("after its hand-off's row was acknowledged, %s still has %+v", handed, rs)
		}
		if len(after) != 1 || counted() != 1 {
			t.Fatalf("after acknowledging: %d rows, counted %d, want 1 and 1: %+v", len(after), counted(), after)
		}
	})
}
