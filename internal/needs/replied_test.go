package needs_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReplied (BAT-78): lead's note that replies to impl-1's entry by
// fields.target, naming nobody, shows under impl-1's FYI, source replied,
// and one that also mentions impl-1 shows once, as a reply; neither is on
// coord-1's. impl-1's reply to pat's entry shows on pat's, a person's, not
// counted as waiting. A reply to one's own entry shows nowhere, a withdrawn
// one goes, and pat's is gone after 7 days. Guard fyi_replied.
func TestReplied(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(apitest.PA, "Refunds in the export")
		write := func(c *apitest.Client, text, target string) string {
			t.Helper()
			w.Advance(time.Minute)
			b := body{"idempotency_key": w.key(key + ":note"), "type": "note", "body": text}
			if target != "" {
				b["fields"] = body{"target": target}
			}
			var out api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Entry.ID
		}
		want := func(when string, c *apitest.Client, rows ...string) {
			t.Helper()
			out := needs(t, c, nil)
			got := []string{}
			for _, r := range section(t, out, api.SectionFYI).Checks {
				if r.Source != api.CheckReply {
					got = append(got, fmt.Sprintf("%s %s %s: %s", r.Source, r.Ticket, r.Actor, r.What))
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(rows) || out.Counts.Total != 0 {
				t.Fatalf("%s: FYI %q, counts %+v; want %q, not counted", when, got, out.Counts, rows)
			}
		}
		mine := write(w.impl, "The export drops refunds.", "")
		pats := write(w.pat, "October closes on Friday.", "")
		first := write(w.lead, "Which refunds?", mine)
		want("a reply", w.impl, "replied PA-1 lead: Which refunds?")
		want("somebody else's reply", w.coord)
		write(w.lead, "@impl-1 the second one of an order?", mine)
		want("a reply that mentions too", w.impl, "replied PA-1 lead: Which refunds?", "replied PA-1 lead: @impl-1 the second one of an order?")
		write(w.impl, "It will be in by then.", pats)
		want("a person's", w.pat, "replied PA-1 impl-1: It will be in by then.")
		write(w.pat, "Thursday, that is.", pats)
		want("one's own", w.pat, "replied PA-1 impl-1: It will be in by then.")
		w.lead.Call("entry.set_state", apitest.P{"key": key, "id": first}, body{"expected_version": 1, "state": "withdrawn"}).WantStatus(t, http.StatusOK)
		want("withdrawn", w.impl, "replied PA-1 lead: @impl-1 the second one of an order?")
		w.Advance(8 * 24 * time.Hour)
		want("8 days later", w.pat)
	})
}
