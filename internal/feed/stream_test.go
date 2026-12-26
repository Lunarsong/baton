package feed_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/feed"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// frame is one server-sent event as the stream wrote it: a comment, or
// its event: (empty for an event), id: and data: lines.
type frame struct {
	comment, event, id, data string
	at                       time.Time
}

// openStream opens GET /v1/events/stream?query as c, with Last-Event-ID
// when lastID is set, and sends each frame it reads; the channel closes
// when the stream does. It returns the status and Content-Type.
func openStream(t *testing.T, w *apitest.World, c *apitest.Client, query, lastID string) (int, string, <-chan frame) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.URL+"/v1/events/stream?"+query, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+c.Secret())
	req.Header.Set("Baton-Client", "cli/apitest")
	if c.Addr != "" {
		req.Header.Set("X-Forwarded-For", c.Addr)
	}
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	frames := make(chan frame, 64)
	go func() {
		defer close(frames)
		defer res.Body.Close()
		r := bufio.NewReader(res.Body)
		var f frame
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSuffix(line, "\n")
			switch {
			case line == "":
				f.at = time.Now()
				frames <- f
				f = frame{}
			case strings.HasPrefix(line, ":"):
				f.comment = strings.TrimSpace(line[1:])
			default:
				name, value, _ := strings.Cut(line, ": ")
				switch name {
				case "event":
					f.event = value
				case "id":
					f.id = value
				case "data":
					f.data = value
				}
			}
		}
	}()
	return res.StatusCode, res.Header.Get("Content-Type"), frames
}

// nextEvent returns the stream's next event frame, skipping comments.
func nextEvent(t *testing.T, frames <-chan frame) (frame, api.Event) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case f, ok := <-frames:
			if !ok {
				t.Fatal("the stream closed before an event")
			}
			if f.comment != "" {
				continue
			}
			var e api.Event
			if f.event == "" && json.Unmarshal([]byte(f.data), &e) != nil {
				t.Fatalf("an event frame's data is not an event: %+v", f)
			}
			return f, e
		case <-timeout:
			t.Fatal("no event frame within 5 s")
		}
	}
}

// event.stream as baton serve builds it (ruling 15; appendix A9): event.list
// as server-sent events, each event a frame whose id is the cursor map to
// resume after it, a comment on each empty page, and a last problem frame
// when the credential ends or the server stops.
func TestEventStream(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		fd := feed.New()
		fd.SetKeepAlive(200 * time.Millisecond)
		w := apitest.New(t, eng, apitest.WithModule(fd.Module(), "feed"))
		lead := w.Lead()
		create := func(t *testing.T, title string) string {
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": "PA"}, map[string]any{
				"idempotency_key": "PA:stream:" + strings.ReplaceAll(title, " ", "-"), "title": title}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}

		t.Run("frames_and_resume", func(t *testing.T) {
			a := w.Agent("impl-1", "box-a", "implementer")
			head := headOf(t, a, "PA")
			status, ctype, frames := openStream(t, w, a, fmt.Sprintf("after=PA:%d", head), "")
			if status != http.StatusOK || ctype != "text/event-stream" {
				t.Fatalf("the stream opened with %d %q", status, ctype)
			}
			k1, k2 := create(t, "Checkout flow"), create(t, "Refund flow")
			f1, e1 := nextEvent(t, frames)
			f2, e2 := nextEvent(t, frames)
			if e1.Object != k1 || e2.Object != k2 || e1.Workspace != "PA" {
				t.Fatalf("the frames carry %s and %s; want %s and %s", e1.Object, e2.Object, k1, k2)
			}
			place := func(seq int64) string {
				var h string
				if seq == 0 {
					return "PA:0"
				}
				if err := w.Store().R.QueryRowContext(context.Background(), `SELECT hash FROM event WHERE workspace_id = ? AND seq = ?`, w.WS("PA"), seq).Scan(&h); err != nil {
					t.Fatal(err)
				}
				return "PA:" + api.PlaceAt(seq, h).String()
			}
			if f1.id != place(e1.Seq) || f2.id != place(e2.Seq) {
				t.Fatalf("ids %q and %q; want each the cursor map after its event (%s, %s)", f1.id, f2.id, place(e1.Seq), place(e2.Seq))
			}
			// Both in one page, the first frame's id is the place just before
			// the second event, marked as that event's own.
			_, _, both := openStream(t, w, a, "after="+place(head), "")
			if f, _ := nextEvent(t, both); f.id != place(e2.Seq-1) {
				t.Fatalf("the first of two frames has id %q; want %q", f.id, place(e2.Seq-1))
			}
			// A place of a cut history is refused: no frame could say so (BAT-285).
			for _, after := range []string{fmt.Sprintf("PA:%d-0badc0de", e1.Seq), fmt.Sprintf("PA:%d", e2.Seq+5)} {
				if status, _, _ := openStream(t, w, a, "", after); status != http.StatusBadRequest {
					t.Errorf("a stream from %s opened with %d; want 400", after, status)
				}
			}
			// Resuming from the first frame's id gives the second event
			// again, whatever after= says.
			_, _, again := openStream(t, w, a, fmt.Sprintf("after=PA:%d", head), f1.id)
			if _, e := nextEvent(t, again); e.Seq != e2.Seq {
				t.Fatalf("a stream resumed from %q began at %d; want %d", f1.id, e.Seq, e2.Seq)
			}
		})

		t.Run("keep_alive", func(t *testing.T) {
			a := w.Agent("impl-2", "box-b", "implementer")
			_, _, frames := openStream(t, w, a, fmt.Sprintf("after=PA:%d", headOf(t, a, "PA")), "")
			select {
			case f, ok := <-frames:
				if !ok || f.comment != "keep-alive" {
					t.Fatalf("the first frame of a quiet stream: %+v, open %v; want the keep-alive comment", f, ok)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("no keep-alive comment within 3 s")
			}
		})

		t.Run("refused_before_it_starts", func(t *testing.T) {
			a := w.Agent("impl-3", "box-c", "implementer")
			status, ctype, _ := openStream(t, w, a, "after=PA:1,PA:2", "")
			if status != http.StatusBadRequest || ctype != "application/problem+json" {
				t.Fatalf("a stream naming PA twice opened with %d %q; want the 400 problem", status, ctype)
			}
			// A workspace not the caller's is not found, as event.list's
			// is (R207, B3-G1).
			status, ctype, _ = openStream(t, w, a, "after=PZ:1", "")
			if status != http.StatusNotFound || ctype != "application/problem+json" {
				t.Fatalf("a stream of a workspace not the caller's opened with %d %q; want the 404 problem", status, ctype)
			}
		})

		t.Run("stop_closes_stream", func(t *testing.T) {
			a := w.Agent("impl-5", "box-e", "implementer")
			_, _, frames := openStream(t, w, a, fmt.Sprintf("after=PA:%d", headOf(t, a, "PA")), "")
			<-frames
			fd.StopWhen(stoppedContext())
			var last frame
			n := 0
			deadline := time.After(2 * time.Second)
		read:
			for {
				select {
				case f, ok := <-frames:
					if !ok {
						break read
					}
					last, n = f, n+1
				case <-deadline:
					t.Fatalf("the stream was still open 2 s after the feed stopped, after %d frames", n)
				}
			}
			var p problem.Problem
			if last.event != "problem" || json.Unmarshal([]byte(last.data), &p) != nil || p.Code != problem.CodeBusy || n > 3 {
				t.Fatalf("after the feed stopped the stream wrote %d frames, the last %+v; want a busy problem at once", n, last)
			}
		})
	})
}

// stoppedContext is a context that has ended.
func stoppedContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// A quiet stream sends its headers at once, though its reads wait 10 s for
// an event, and closes within 1 s of its session's end with the 401 as its
// last frame (appendix A9): the long-poll's recheck ends it, not the next
// read. Its recheck runs every 5 s, so closing within 1 s also proves the
// session's end wakes the read, not the timer.
func TestEventStreamEndsWithSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		fd := feed.New()
		fd.SetKeepAlive(10 * time.Second)
		fd.SetRecheckEvery(5 * time.Second)
		w := apitest.New(t, eng, apitest.WithModule(fd.Module(), "feed"))
		a := w.Agent("impl-1", "box-a", "implementer")
		after := fmt.Sprintf("after=PA:%d", headOf(t, a, "PA"))
		opened := time.Now()
		status, _, frames := openStream(t, w, a, after, "")
		if d := time.Since(opened); status != http.StatusOK || d > 2*time.Second {
			t.Fatalf("a quiet stream answered %d after %s; want its headers at once", status, d)
		}
		waitFor(t, "the stream's read to wait", func() bool { return fd.OpenPolls(a.CredentialID) == 1 })
		t0 := time.Now()
		a.Call("session.end", apitest.P{"id": a.SessionID}, map[string]any{}).WantStatus(t, http.StatusOK)
		last := within(t, 3*time.Second, "the stream's last frame", lastFrame(frames))
		var p problem.Problem
		if last.event != "problem" || json.Unmarshal([]byte(last.data), &p) != nil || p.Code != problem.CodeSessionEnded {
			t.Fatalf("the stream's last frame after session.end: %+v; want a session_ended problem", last)
		}
		if d := last.at.Sub(t0); d > time.Second {
			t.Fatalf("the stream closed %s after session.end returned, over 1 s", d)
		}
	})
}

// lastFrame sends the stream's last frame once it closes.
func lastFrame(frames <-chan frame) <-chan frame {
	out := make(chan frame, 1)
	go func() {
		var last frame
		for f := range frames {
			last = f
		}
		out <- last
	}()
	return out
}
