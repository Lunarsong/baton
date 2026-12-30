package feed_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/seen"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSeenSeqOnlyWidens (slice 2d plan, ruling 6; guard seen_seq): a
// session's window rises to the last event a whole event.read page gave
// it, never on a page filtered by ticket, so it never moves past an event
// the session was not given; a mark only rises, and a flush keeps the
// higher. A session given nothing yet in a workspace starts where its
// actor's last ended session left off there.
func TestSeenSeqOnlyWidens(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		st, ws, actor := w.Store(), w.WS(apitest.PA), w.ActorID("impl-1")
		since := func(session string) int64 {
			t.Helper()
			n, err := seen.Since(ctx, st.R, session, actor, ws)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
		var created api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:seen:1", "title": "Receipt total"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:seen:2", "title": "Refund path"}).
			WantStatus(t, http.StatusCreated)

		// The window the session started with: none when the world inserts
		// its rows, and the workspace's head when the agent's session.start
		// read its digest (BATON_APITEST_REAL=1).
		start := since(impl.SessionID)
		var page api.EventReadOut
		impl.Call("event.read", apitest.P{"ws": apitest.PA, "ticket": created.Ticket.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		if len(page.Events) == 0 || page.Events[len(page.Events)-1].Seq <= start {
			t.Fatalf("the ticket's page ends at or before the window's start, %d: %+v", start, page.Events)
		}
		if n := since(impl.SessionID); n != start {
			t.Fatalf("after a page filtered by ticket, to %d, the window starts at %d; want %d", page.Events[len(page.Events)-1].Seq, n, start)
		}
		impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"order": {"newest"}, "limit": {"1"}}, nil).WantStatus(t, http.StatusOK)
		if n := since(impl.SessionID); n != start {
			t.Fatalf("after a page back from the head, which leaves out what is before it, the window starts at %d; want %d", n, start)
		}
		impl.Call("event.read", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		last := page.Events[len(page.Events)-1].Seq
		if n := since(impl.SessionID); n != last {
			t.Fatalf("after a whole page to %d, the window starts at %d", last, n)
		}
		seen.Saw(impl.SessionID, ws, last-1)
		if err := seen.Flush(ctx, st, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		if n := since(impl.SessionID); n != last {
			t.Fatalf("after a lower mark and a flush, the window starts at %d; want %d", n, last)
		}
		// Another of the actor's sessions starts where an ended one left off,
		// and at 0 while none has ended.
		if n := since("s_next"); n != 0 {
			t.Fatalf("with no session ended, a new session's window starts at %d", n)
		}
		if _, err := st.W.ExecContext(ctx, "UPDATE session SET ended_at = ?, end_reason = 'ended' WHERE id = ?", w.Clock.NowMs(), impl.SessionID); err != nil {
			t.Fatal(err)
		}
		if n := since("s_next"); n != last {
			t.Fatalf("after its session ended, a new session's window starts at %d; want %d", n, last)
		}
	})
}
