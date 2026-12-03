package feed_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/feed"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestSSEMatchesLongPoll (S6; appendix A9): an SSE client and a long-poll
// client get the same bytes for each event, a ticket's text and a comment,
// within 2 s of the write; a stream resumed with Last-Event-ID starts after
// that id (guard stream_resume, the plan's sse_resume); and a revocation
// closes the stream within 1 s with the refusal as its last frame (guard
// feed_auth, the plan's sse_revoke). The idle recheck runs every 5 s here,
// so only the revocation's wake on the instance stream closes it in time.
func TestSSEMatchesLongPoll(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		fd := feed.New()
		fd.SetKeepAlive(10 * time.Second)
		fd.SetRecheckEvery(5 * time.Second)
		w := apitest.New(t, eng, apitest.WithModule(fd.Module(), "feed"))
		lead := w.Lead()
		polls := newPollSet(t, w)
		sse := w.Agent("impl-1", "box-a", "implementer")
		lp := w.Agent("impl-2", "box-b", "implementer")
		head := headOf(t, lp, "PA")
		_, _, frames := openStream(t, w, sse, fmt.Sprintf("after=PA:%d", head), "")

		// each makes one event while lp's long-poll waits, and returns the
		// long-poll's event, its bytes as the page carries them, and the
		// stream's frame for it.
		after := head
		each := func(what string, write func()) (json.RawMessage, frame) {
			t.Helper()
			// event.list, which the stream streams (ruling 15).
			got := polls.get(lp, fmt.Sprintf("/v1/events?after=PA:%d&wait=10", after))
			waitFor(t, "the long-poll to wait", func() bool { return fd.OpenPolls(lp.CredentialID) == 1 })
			t0 := time.Now()
			write()
			res := within(t, 2*time.Second, what+": the long-poll", got)
			var page struct {
				Events []json.RawMessage `json:"events"`
			}
			if res.err != nil || res.status != http.StatusOK || json.Unmarshal(res.body, &page) != nil || len(page.Events) != 1 {
				t.Fatalf("%s: the long-poll answered %v %d %s; want one event", what, res.err, res.status, res.body)
			}
			f, e := nextEvent(t, frames)
			if d := f.at.Sub(t0); d > 2*time.Second {
				t.Fatalf("%s: the stream's frame came %s after the write, over 2 s", what, d)
			}
			if f.data != string(page.Events[0]) {
				t.Fatalf("%s: the stream's data and the long-poll's event differ:\n%s\n%s", what, f.data, page.Events[0])
			}
			after = e.Seq
			return page.Events[0], f
		}

		var key string
		_, created := each("ticket.create", func() {
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": "PA"}, map[string]any{"idempotency_key": "PA:sse:receipt",
				"title": "Receipt total & gift card <rounding>", "summary": map[string]any{"goal": "The total is right."}}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			key = out.Ticket.Key
		})
		comment, _ := each("entry.append", func() {
			lead.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": "PA:sse:note", "type": "note",
				"body": "Round once, after the discount & before the gift card: \"half up\" <per receipt>."}).WantStatus(t, http.StatusCreated)
		})

		// A stream resumed from the first frame's id starts at the
		// comment, whatever after= says.
		_, _, resumed := openStream(t, w, sse, fmt.Sprintf("after=PA:%d", head), created.id)
		if f, _ := nextEvent(t, resumed); f.data != string(comment) {
			t.Fatalf("a stream resumed from %q began with %s; want the comment's event %s", created.id, f.data, comment)
		}

		// Revoking the stream's connection closes it within 1 s.
		waitFor(t, "both streams to wait", func() bool { return fd.OpenPolls(sse.CredentialID) == 2 })
		t0 := time.Now()
		lead.Call("connection.revoke", apitest.P{"id": sse.ConnectionID}, map[string]any{"reason": "Connection retired"}).
			WantStatus(t, http.StatusOK)
		last := within(t, 3*time.Second, "the stream's last frame", lastFrame(frames))
		var p problem.Problem
		if last.event != "problem" || json.Unmarshal([]byte(last.data), &p) != nil || p.Code != problem.CodeSessionEnded ||
			p.Extra["end_reason"] != "connection_revoked" {
			t.Fatalf("the stream's last frame after connection.revoke: %+v; want session_ended, connection_revoked", last)
		}
		if d := last.at.Sub(t0); d > time.Second {
			t.Fatalf("the stream closed %s after connection.revoke returned, over 1 s", d)
		}
	})
}
