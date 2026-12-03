package ticket_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDuplicateOfReads (find-step plan, section 2): a merged ticket's
// ticket.get, compact and view=current, its ticket.list row and its board
// card name the ticket it went into as duplicate_of, read from its live
// duplicates link; the ticket it went into names none, nor does a ticket
// linked duplicates by hand outside the duplicate state. With that ticket
// merged in turn, the first still names the ticket it went into, not the
// chain's end. Each unmerge removes its link, so the reads lose it. Keep:
// red before the reads filled duplicate_of.
func TestDuplicateOfReads(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dup, of, end, byHand := w.create(w.lead, apitest.PA, nil), w.create(w.lead, apitest.PA, nil), w.create(w.lead, apitest.PA, nil),
			w.create(w.lead, apitest.PA, nil)
		w.lead.Call("link.add", apitest.P{"key": byHand}, body{"idempotency_key": "PA:dupof:link", "kind": api.LinkDuplicates, "target": of}).
			WantStatus(t, http.StatusCreated)
		merge := func(d, into string) {
			w.lead.Call("ticket.mark_duplicate", apitest.P{"key": d}, body{"idempotency_key": "PA:dupof:merge:" + d, "expected_version": w.version(d),
				"of": into, "reason": "Same failure as " + into}).WantSuccess(t)
		}
		unmerge := func(d string) {
			w.lead.Call("ticket.transition", apitest.P{"key": d}, body{"idempotency_key": "PA:dupof:unmerge:" + d, "expected_version": w.version(d),
				"to": "ready", "reason": "Not the same failure after all"}).WantStatus(t, http.StatusOK)
		}
		want := func(when string, keys map[string]string) {
			t.Helper()
			for key, into := range keys {
				if got := w.duplicateOf(key); got != [4]string{into, into, into, into} {
					t.Errorf("%s: %s's duplicate_of on ticket.get, view=current, ticket.list and board.get is %q; want %q on each", when, key, got, into)
				}
			}
		}
		merge(dup, of)
		want("after the merge", map[string]string{dup: of, of: "", byHand: ""})
		merge(of, end)
		want("with the ticket it went into merged too", map[string]string{dup: of, of: end, end: ""})
		unmerge(of)
		unmerge(dup)
		want("after the unmerges", map[string]string{dup: "", of: "", end: ""})
	})
}

// duplicateOf reads key's duplicate_of as lead: on ticket.get, compact and
// view=current, on its ticket.list row and on its board card.
func (w *world) duplicateOf(key string) [4]string {
	w.t.Helper()
	got := [4]string{w.get(w.lead, key, nil).Ticket.DuplicateOf, w.get(w.lead, key, url.Values{"view": {"current"}}).Ticket.DuplicateOf}
	var list api.TicketListOut
	w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"limit": {"200"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &list)
	var row, card bool
	for _, r := range list.Tickets {
		if r.Key == key {
			got[2], row = r.DuplicateOf, true
		}
	}
	var board api.BoardGetOut
	w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &board)
	for _, col := range board.Columns {
		for _, c := range col.Cards {
			if c.Key == key {
				got[3], card = c.DuplicateOf, true
			}
		}
	}
	if !row || !card {
		w.t.Fatalf("%s: listed %v, on the board %v; want both", key, row, card)
	}
	return got
}
