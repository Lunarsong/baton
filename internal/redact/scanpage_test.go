package redact_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
)

const scanned = "The total is the receipt's."

// scanWorld is a world with a ticket, and entries of these texts on it, and
// then a rule that finds corp.example.org. It answers the entries' ids.
func scanWorld(t *testing.T, engine store.Engine, texts []string) (w *apitest.World, key string, ids []string) {
	t.Helper()
	w = apitest.New(t, engine)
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
	for i, text := range texts {
		ids = append(ids, fmt.Sprintf("e_9%025d", i))
		if _, err := tx.ExecContext(ctx, `INSERT INTO entry (id, workspace_id, ticket_id, type, body, state, created_seq, author_id, author_kind, created_at, created_by, updated_at, updated_by)
			SELECT ?, workspace_id, ticket_id, 'note', ?, 'current', created_seq, author_id, author_kind, created_at, created_by, updated_at, updated_by FROM entry WHERE id = ?`,
			ids[i], text, e.Entry.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return w, tk.Ticket.Key, ids
}

// scanPages adds the rule and reads a scope's pages to the end.
func scanPages(t *testing.T, w *apitest.World, scope, limit string) (pages []api.LintScanOut) {
	t.Helper()
	pa := apitest.P{"ws": apitest.PA}
	w.Lead().Call("lint_rule.add", pa, body{"idempotency_key": "r:1", "rule": "internal-host", "kind": "literal", "pattern": "corp.example.org",
		"reason": "Internal hosts stay out."}).WantStatus(t, http.StatusCreated)
	q := url.Values{"scope": {scope}, "limit": {limit}}
	for {
		var out api.LintScanOut
		w.Lead().CallQuery("lint.scan", pa, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if pages = append(pages, out); out.Next == "" {
			return pages
		}
		if len(pages) > 9 {
			t.Fatalf("no end after %d pages, at %s", len(pages), out.Next)
		}
		q["after"] = []string{out.Next}
	}
}

// TestScanPageEnds (BAT-339): a page of lint.scan's rows ends by how many
// texts it read, and by how long they are, with no hit and a next; the pages
// after it find the one hit in the last text, once, and then end. Guard
// scan_page.
func TestScanPageEnds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for name, texts := range map[string][]string{
			"many texts": slices.Repeat([]string{scanned}, 5_100),
			"long texts": slices.Repeat([]string{strings.Repeat(scanned+"\n", 60_000)}, 3),
		} {
			t.Run(name, func(t *testing.T) {
				texts[len(texts)-1] += " Seen on build-17.corp.example.org."
				w, key, ids := scanWorld(t, engine, texts)
				var hits []api.LintScanHit
				for i, page := range scanPages(t, w, "rows", "20") {
					if i == 0 && (len(page.Hits) > 0 || page.Next == "") {
						t.Fatalf("the first page read every text: %d hits, next %q", len(page.Hits), page.Next)
					}
					hits = append(hits, page.Hits...)
				}
				if last := ids[len(ids)-1]; len(hits) != 1 || hits[0].ID != last || hits[0].Ticket != key {
					t.Errorf("the hits are %+v, want one in %s on %s", hits, last, key)
				}
			})
		}
	})
}

// TestScanPagesMeet (BAT-339): the texts on both sides of a page's end are each
// told once, in order, where the page ends by how many texts it read, by how
// long they are, and by 8 KB of hits.
func TestScanPagesMeet(t *testing.T) {
	const hit = " Seen on build-17.corp.example.org."
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for name, x := range map[string]struct {
			texts []string
			from  int // the first text with a hit
		}{
			"many texts": {slices.Repeat([]string{scanned}, 5_010), 4_975},
			"long texts": {slices.Repeat([]string{strings.Repeat(scanned+"\n", 60_000)}, 3), 0},
			"many hits":  {slices.Repeat([]string{scanned}, 130), 0},
		} {
			t.Run(name, func(t *testing.T) {
				for i := x.from; i < len(x.texts); i++ {
					x.texts[i] += hit
				}
				w, _, ids := scanWorld(t, engine, x.texts)
				var got []string
				pages := scanPages(t, w, "rows", "200")
				for _, page := range pages {
					for _, h := range page.Hits {
						got = append(got, h.ID)
					}
				}
				if len(pages) < 2 || !slices.Equal(got, ids[x.from:]) {
					t.Errorf("%d pages told %d hits, want each of %d once, in order: %v", len(pages), len(got), len(ids)-x.from, got)
				}
			})
		}
	})
}

// TestScanPastLongText: a text with more hits than a page holds is told with
// those that fit, and the scan goes on after it, in the rows and in the events.
func TestScanPastLongText(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, scope := range []string{"rows", "events"} {
			w, key, _ := scanWorld(t, engine, nil)
			var ids []string
			for i, text := range []string{strings.Repeat("a.corp.example.org ", 200), "And b.corp.example.org."} {
				var e api.EntryAppendOut
				w.Lead().Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": fmt.Sprint("long:", i), "type": "note", "body": text}).
					WantStatus(t, http.StatusCreated).JSON(t, &e)
				ids = append(ids, e.Entry.ID)
			}
			told := map[string]int{}
			for _, page := range scanPages(t, w, scope, "200") {
				for _, h := range page.Hits {
					told[fmt.Sprint(h.ID, h.Start)]++
				}
			}
			for at, n := range told {
				if n != 1 {
					t.Errorf("%s: the hit %s is told %d times", scope, at, n)
				}
			}
			if told[ids[0]+"2"] != 1 || told[ids[1]+"6"] != 1 {
				t.Errorf("%s: the long text or the one after it is not told: %v", scope, told)
			}
		}
	})
}

// TestScanFilePagesMeet: a page of files' hits that ends by 8 KB goes on with
// the hit after the last that went, so each line is told once.
func TestScanFilePagesMeet(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w, key, _ := scanWorld(t, engine, nil)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach"))
		impl.Upload(key, "build.log", []byte(strings.Repeat("On a.corp.example.org.\n", 120)), apitest.UploadForm{IdempotencyKey: "u:1", FileType: "text/plain"}).
			WantStatus(t, http.StatusCreated)
		line := 0
		for _, page := range scanPages(t, w, "attachments", "200") {
			if n := core.EncodedLen(&page); n > core.PageBudget {
				t.Errorf("a page of %d bytes", n)
			}
			for _, h := range page.Hits {
				if line++; h.Line != line {
					t.Fatalf("line %d is told where %d is next", h.Line, line)
				}
			}
		}
		if line != 120 {
			t.Errorf("%d lines are told, want 120", line)
		}
	})
}

// TestScanPageEndsInEventsAndFiles (BAT-339): a page of the events, and one of
// the files, ends by how much it read too, and the next goes on with what
// follows, so each hit is told once. Guard scan_page for the events.
func TestScanPageEndsInEventsAndFiles(t *testing.T) {
	const hit = " On a.corp.example.org."
	long := strings.Repeat(scanned+"\n", 400)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, scope := range []string{"events", "attachments"} {
			w, key, _ := scanWorld(t, engine, nil)
			var want, got []string
			if scope == "events" { // a page of 2 MB ends within the last 50
				for i := range 220 {
					text := fmt.Sprint(i, " ", long)
					if i >= 170 {
						text += hit
					}
					var e api.EntryAppendOut
					w.Lead().Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": fmt.Sprint("long:", i), "type": "note", "body": text}).
						WantStatus(t, http.StatusCreated).JSON(t, &e)
					if i >= 170 {
						want = append(want, e.Entry.ID)
					}
				}
			} else {
				impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "attach"))
				for i, text := range []string{"1 " + strings.Repeat(long, 110), "2 " + strings.Repeat(long, 110) + hit, "3" + hit} {
					var a api.AttachmentUploadOut
					impl.Upload(key, fmt.Sprintf("build-%d.log", i), []byte(text), apitest.UploadForm{IdempotencyKey: fmt.Sprint("u:", i), FileType: "text/plain"}).
						WantStatus(t, http.StatusCreated).JSON(t, &a)
					if i > 0 {
						want = append(want, a.Attachment.ID)
					}
				}
			}
			pages := scanPages(t, w, scope, "200")
			for _, page := range pages {
				for _, h := range page.Hits {
					got = append(got, h.ID)
				}
			}
			if len(pages) != 2 || len(pages[0].Hits) == 0 || !slices.Equal(got, want) {
				t.Errorf("%s: %d pages told %v, want 2 that told %v", scope, len(pages), got, want)
			}
		}
	})
}
