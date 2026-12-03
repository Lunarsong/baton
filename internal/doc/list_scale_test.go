package doc_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDocListAt200 (design-docs plan, section 11; appendix A3): doc.list
// at 200 documents, each naming a decision and about three arcs, so every
// page computes Needs updating on read. Half name an answered decision and
// need an update; half name an open one. Every page is within 16 KB, the
// pages give each document once, and needs=updating gives the 100 flagged
// ones. The times are logged, not asserted: the plan's budget is the page.
func TestDocListAt200(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		ws := apitest.P{"ws": apitest.PA}
		var arcs []string
		for i := 0; i < 3; i++ {
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", ws, body{"idempotency_key": w.key("arc"), "type": "arc", "title": fmt.Sprintf("Arc %d", i)}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			arcs = append(arcs, out.Ticket.Key)
		}
		answered, open := w.raise(), w.raise()
		title := strings.Repeat("Title words ", 8)
		flagged := map[string]bool{}
		for i := 0; i < 200; i++ {
			d := open
			if i%2 == 0 {
				d = answered
			}
			var ack api.DocAck
			w.lead.Call("doc.create", ws, body{"idempotency_key": w.key("doc"), "title": title, "about": arcs,
				"text": "# Intro\n\n" + strings.Repeat("A first line that runs long. ", 8) + "\n\n## Flow\n\nAs " + d + " says.\n"}).
				WantStatus(t, http.StatusCreated).JSON(t, &ack)
			flagged[ack.Doc] = d == answered
		}
		w.answer(answered)
		walk := func(needs string) map[string]bool {
			seen, pages, most := map[string]bool{}, 0, 0
			var first, slowest, total time.Duration
			for cursor := ""; pages < 20; {
				q := map[string][]string{}
				if cursor != "" {
					q["cursor"] = []string{cursor}
				}
				if needs != "" {
					q["needs"] = []string{needs}
				}
				start := time.Now()
				r := w.lead.CallQuery("doc.list", ws, q, nil).WantSuccess(t)
				took := time.Since(start)
				if pages++; pages == 1 {
					first = took
				}
				slowest, total, most = max(slowest, took), total+took, max(most, len(r.Body))
				var page api.DocListOut
				r.JSON(t, &page)
				if len(r.Body) > 16<<10 {
					t.Errorf("doc.list needs=%q: page %d is %d bytes with %d rows, want at most 16 KB", needs, pages, len(r.Body), len(page.Docs))
				}
				for _, d := range page.Docs {
					if seen[d.Key] || flagged[d.Key] != (d.NeedUpdate == 1) || len(d.Arcs) != 3 {
						t.Errorf("doc.list needs=%q: %s again, or with %d sections needing an update and %d arcs", needs, d.Key, d.NeedUpdate, len(d.Arcs))
					}
					seen[d.Key] = true
				}
				if cursor = page.Next; cursor == "" {
					break
				}
			}
			t.Logf("%s doc.list needs=%q at 200 documents: %d rows over %d pages, largest page %d bytes; first page %v, slowest %v, all pages %v",
				engine, needs, len(seen), pages, most, first, slowest, total)
			return seen
		}
		if seen := walk(""); len(seen) != 200 {
			t.Errorf("doc.list gave %d documents, want 200", len(seen))
		}
		seen := walk("updating")
		for d, f := range flagged {
			if seen[d] != f {
				t.Errorf("doc.list needs=updating: %s shown %v, want %v", d, seen[d], f)
			}
		}
		w.Check(t)
	})
}
