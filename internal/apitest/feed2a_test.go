package apitest_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestFeedCarriesWholeEntries: slice 2a's events reach the feed (slice 2a
// plan, section 5): event.read's ticket filter finds a ticket's summary and
// entry events, and with full=true an entry.appended whose body is at its
// 16,384-byte limit fills a page alone, at least one event a page, the
// next page carrying on after it (appendix A9, C2).
func TestFeedCarriesWholeEntries(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var created api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:feed", "title": "Feed",
			"summary": map[string]any{"goal": "Feed the entries."}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		key := created.Ticket.Key
		big := strings.Repeat("x", api.EntryBodyMax)
		var seqs []int64
		for i := 0; i < 2; i++ {
			var out api.EntryAppendOut
			lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprintf("PA:feed:%d", i), "type": "note",
				"body": big}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			seqs = append(seqs, out.EventSeq)
		}
		var page api.EventReadOut
		lead.Call("event.read", apitest.P{"ws": apitest.PA, "after": fmt.Sprint(seqs[0] - 1), "full": "true"}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &page)
		if len(page.Events) != 1 || page.Events[0].Seq != seqs[0] || !page.HasMore || page.NextAfter != seqs[0] {
			t.Fatalf("a page of %d events, has_more %v, next_after %d; want the first entry alone", len(page.Events), page.HasMore, page.NextAfter)
		}
		raw, _ := json.Marshal(page.Events[0])
		if !strings.Contains(string(raw), big) {
			t.Errorf("the full event does not carry the whole body")
		}
		lead.Call("event.read", apitest.P{"ws": apitest.PA, "after": fmt.Sprint(page.NextAfter), "full": "true"}, nil).
			WantStatus(t, http.StatusOK).JSON(t, &page)
		if len(page.Events) != 1 || page.Events[0].Seq != seqs[1] {
			t.Errorf("the next page holds %d events; want the second entry", len(page.Events))
		}
		// The ticket filter finds the ticket's own, summary and entry
		// events.
		var mine api.EventReadOut
		lead.Call("event.read", apitest.P{"ws": apitest.PA, "ticket": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &mine)
		types := map[string]bool{}
		for _, e := range mine.Events {
			types[e.Type] = true
		}
		if !types["ticket.created"] || !types["entry.appended"] {
			t.Errorf("the ticket's events %v", types)
		}
	})
}
