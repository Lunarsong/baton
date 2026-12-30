package redact_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// ticketEvents are the events of a ticket after a sequence number, as its
// page's feed reads them.
func ticketEvents(t *testing.T, c *apitest.Client, key string, after int64) []api.Event {
	t.Helper()
	var out api.EventReadOut
	c.CallQuery("event.read", apitest.P{"ws": key[:strings.Index(key, "-")]}, url.Values{"after": {fmt.Sprint(after)}, "ticket": {key}, "full": {"true"}}, nil).
		WantStatus(t, http.StatusOK).JSON(t, &out)
	return out.Events
}

func lastSeq(t *testing.T, w *apitest.World, ws string) (n int64) {
	t.Helper()
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT event_seq FROM workspace WHERE id = ?", w.WS(ws)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// still is a read's answer without the sequence numbers that say how new it
// is, which every event moves.
func still(t *testing.T, r *apitest.Response) string {
	t.Helper()
	var v any
	if r.Status != http.StatusOK || json.Unmarshal(r.Body, &v) != nil {
		t.Fatalf("a read answered %d: %s", r.Status, r.Body)
	}
	var strip func(any)
	strip = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for _, k := range []string{"as_of_seq", "heads", "head_seq", "next_after", "cursor"} {
				delete(x, k)
			}
			for _, y := range x {
				strip(y)
			}
		case []any:
			for _, y := range x {
				strip(y)
			}
		}
	}
	strip(v)
	b, _ := json.Marshal(v)
	return string(b)
}

// TestRedactionNamesItsTickets: redaction.applied names the tickets whose
// pages show what it took out, so that an open one reads it again: an
// entry's ticket, the ticket a redacted answer's decision blocks, and the
// one a ticked event is of, whose history shows it. It names no other, says
// none of the words, to a viewer either, and is on no ticket of another
// workspace that holds the same words.
func TestRedactionNamesItsTickets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		word := "Obsidianfern"
		decided, _, answer := answered(t, w, word)
		lead, impl := w.Lead(), w.Agent("impl-2", "box-b", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		viewer := w.Human("onlooker", apitest.Viewer, apitest.PA)
		create := func(ws, title string) string {
			var tk api.TicketCreateOut
			impl.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": "n:" + ws + ":" + strings.ReplaceAll(title, " ", "-"), "title": title}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
			return tk.Ticket.Key
		}
		note := func(key string) string {
			var e api.EntryAppendOut
			impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": "e:" + key, "type": "note", "body": "The key is " + word + "."}).
				WantStatus(t, http.StatusCreated).JSON(t, &e)
			return e.Entry.ID
		}
		noted, other, renamed, elsewhere := create(apitest.PA, "Receipts"), create(apitest.PA, "Tips"), create(apitest.PA, word+" export"), create(apitest.PB, "Receipts")
		entry := note(noted)
		note(elsewhere)
		note(other)
		impl.Call("ticket.update", apitest.P{"key": renamed}, body{"idempotency_key": "r:1", "expected_version": 1, "title": "Export"}).WantStatus(t, http.StatusOK)

		redacted := func(name, key string, call func()) {
			t.Helper()
			at := map[string]int64{apitest.PA: lastSeq(t, w, apitest.PA), apitest.PB: lastSeq(t, w, apitest.PB)}
			call()
			for _, k := range []string{decided, noted, other, renamed, elsewhere} {
				got := ticketEvents(t, lead, k, at[k[:strings.Index(k, "-")]])
				if k != key {
					if len(got) != 0 {
						t.Errorf("%s: %s is told of it too: %+v", name, k, got)
					}
					continue
				}
				if len(got) != 1 || got[0].Type != "redaction.applied" || !slices.Equal(got[0].Tickets, []string{key}) {
					t.Errorf("%s: %s's events hold %+v, want one redaction.applied that names it alone", name, k, got)
				}
			}
			r := viewer.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(at[apitest.PA])}, "full": {"true"}}, nil).WantStatus(t, http.StatusOK)
			if strings.Contains(string(r.Body), word) {
				t.Errorf("%s: the event says the words: %s", name, r.Body)
			}
		}
		redacted("an entry", noted, func() { redacts(t, w, "x:1", body{"object": "entry", "id": entry, "field": "body"}) })
		redacted("an answer", decided, func() {
			redacts(t, w, "x:2", body{"object": "decision_answer", "id": answer, "field": "comment"})
		})
		redacted("an earlier title", renamed, func() {
			targets := []any{body{"object": "ticket", "id": renamed, "field": "title", "earlier_only": true}}
			var plan api.RedactionPlanOut
			lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			var seqs []int64
			for _, e := range plan.Earlier {
				seqs = append(seqs, e.Seq)
			}
			lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "events": seqs, "reason": "a name", "as_of_seq": plan.AsOfSeq,
				"idempotency_key": "x:3"}).WantStatus(t, http.StatusCreated)
		})
		w.Check(t)
	})
}

// TestRedactionTellsNoOne: the tickets a redaction names are no news to
// anyone. Its event is addressed to neither the assignee nor the holder, and
// what each reads of the tickets, the board, the list, Dashboard, the digest
// and Progress is what it was: no ticket is newer, higher in a list, changed
// since someone looked, or less quiet for it.
func TestRedactionTellsNoOne(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, holder, assignee := w.Lead(), w.Agent("impl-1", "box-a", "implementer"), w.Agent("impl-2", "box-b", "implementer")
		ws, words := apitest.P{"ws": apitest.PA}, "The key is Larkspurvane."
		var keys []string
		for i := range 2 {
			var tk api.TicketCreateOut
			lead.Call("ticket.create", ws, body{"idempotency_key": fmt.Sprintf("t:%d", i), "title": fmt.Sprintf("Receipts %d", i), "assignees": []string{"impl-2"}}).
				WantStatus(t, http.StatusCreated).JSON(t, &tk)
			keys = append(keys, tk.Ticket.Key)
			w.Clock.Advance(60_000)
		}
		holder.Call("claim.take", apitest.P{"key": keys[0]}, body{"idempotency_key": "c:1"}).WantSuccess(t)
		var e api.EntryAppendOut
		holder.Call("entry.append", apitest.P{"key": keys[0]}, body{"idempotency_key": "e:1", "type": "note", "body": words}).
			WantStatus(t, http.StatusCreated).JSON(t, &e)
		lead.Call("entry.append", apitest.P{"key": keys[1]}, body{"idempotency_key": "e:2", "type": "note", "body": "A later note, on the other ticket."}).
			WantStatus(t, http.StatusCreated)
		day := func(hours int64) string {
			return time.UnixMilli(w.Clock.NowMs() + hours*3_600_000).UTC().Format(time.RFC3339)
		}
		reads := func() map[string]string {
			out := map[string]string{}
			for who, c := range map[string]*apitest.Client{"lead": lead, "holder": holder, "assignee": assignee} {
				out[who+" ticket.get"] = still(t, c.CallQuery("ticket.get", apitest.P{"key": keys[0]}, url.Values{"view": {"current"}}, nil))
				out[who+" ticket.list"] = still(t, c.CallQuery("ticket.list", ws, nil, nil))
				out[who+" needs.get"] = still(t, c.CallQuery("needs.get", nil, nil, nil))
				out[who+" board.get"] = still(t, c.CallQuery("board.get", ws, nil, nil))
			}
			out["progress.get"] = still(t, lead.CallQuery("progress.get", ws, url.Values{"from": {day(-12)}, "until": {day(12)}}, nil))
			out["digest.get"] = still(t, assignee.Call("digest.get", nil, nil))
			return out
		}
		reads()
		before, at := reads(), lastSeq(t, w, apitest.PA)
		redacts(t, w, "x:1", body{"object": "entry", "id": e.Entry.ID, "field": "body"})
		after := reads()
		marker := redact.Marker("lead", w.Clock.NowMs(), "a name")
		for name, was := range before {
			// The words themselves are the marker, as in FYI's row of the note.
			if was = strings.ReplaceAll(was, words, marker); after[name] != was {
				t.Errorf("%s changed with the redaction:\n%s\nwas\n%s", name, after[name], was)
			}
		}
		for who, c := range map[string]*apitest.Client{"lead": lead, "holder": holder, "assignee": assignee} {
			var out api.EventReadOut
			c.CallQuery("event.read", ws, url.Values{"after": {fmt.Sprint(at)}, "addressed_to": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			if len(out.Events) != 0 {
				t.Errorf("the redaction is addressed to %s: %+v", who, out.Events)
			}
		}
		if got := ticketEvents(t, lead, keys[0], at); len(got) != 1 {
			t.Fatalf("the ticket's events hold %+v, want the redaction", got)
		}
		w.Check(t)
	})
}
