package redact_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestScanPageEnds (BAT-339): a page of lint.scan's rows ends by how many
// texts it read, and by how long they are, with no hit and a next; the pages
// after it find the one hit in the last text, once, and then end. Guard
// scan_page.
func TestScanPageEnds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for name, x := range map[string]struct {
			texts int
			text  string
		}{
			"many texts": {5_100, "The total is the receipt's."},
			"long texts": {3, strings.Repeat("The total is the receipt's.\n", 60_000)},
		} {
			t.Run(name, func(t *testing.T) {
				w := apitest.New(t, engine)
				lead := w.Lead()
				pa := apitest.P{"ws": apitest.PA}
				var tk api.TicketCreateOut
				lead.Call("ticket.create", pa, body{"idempotency_key": "t:1", "title": "Mistvale"}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
				var e api.EntryAppendOut
				lead.Call("entry.append", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "e:1", "type": "note", "body": "The refund."}).
					WantStatus(t, http.StatusCreated).JSON(t, &e)
				ctx := context.Background()
				tx, err := w.Store().W.BeginTx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()
				last := ""
				for i := range x.texts {
					text := x.text
					if last = fmt.Sprintf("e_9%025d", i); i == x.texts-1 {
						text += " Seen on build-17.corp.example.org."
					}
					if _, err := tx.ExecContext(ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, state, created_seq, author_id, author_kind, created_at, created_by, updated_at, updated_by)
						SELECT ?, workspace_id, ticket_id, 'note', ?, 'current', created_seq, author_id, author_kind, created_at, created_by, updated_at, updated_by FROM entry WHERE id = ?`,
						last, text, e.Entry.ID); err != nil {
						t.Fatal(err)
					}
				}
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
				lead.Call("lint_rule.add", pa, body{"rule": "internal-host", "kind": "literal", "pattern": "corp.example.org",
					"reason": "Internal hosts stay out."}).WantStatus(t, http.StatusCreated)

				var hits []api.LintScanHit
				for after, page := "", 1; ; page++ {
					q := url.Values{"scope": {"rows"}}
					if after != "" {
						q["after"] = []string{after}
					}
					var out api.LintScanOut
					lead.CallQuery("lint.scan", pa, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
					if page == 1 && (len(out.Hits) > 0 || out.Next == "") {
						t.Fatalf("the first page read every text: %d hits, next %q", len(out.Hits), out.Next)
					}
					if hits = append(hits, out.Hits...); out.Next == "" {
						break
					}
					if after = out.Next; page > 9 {
						t.Fatalf("no end after %d pages, at %s", page, after)
					}
				}
				if len(hits) != 1 || hits[0].ID != last || hits[0].Ticket != tk.Ticket.Key {
					t.Errorf("the hits are %+v, want one in %s on %s", hits, last, tk.Ticket.Key)
				}
			})
		}
	})
}
