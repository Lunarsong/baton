package feed_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/config"
	"baton/internal/deps"
	"baton/internal/feed"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The reader pages events after a cursor, gap-free and in order, and every
// page names the head and the instance epoch (A9). Ported from the spike.
func TestEventPaging(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		for i := 0; i < 7; i++ {
			a.create("PA", fmt.Sprintf("Checkout flow step %d", i))
		}
		head, epoch := f.head("PA"), f.epoch()
		var after int64
		var seen []int64
		for pages := 0; ; pages++ {
			p := a.mustRead(api.EventReadIn{WS: "PA", After: after, Limit: 3})
			seen = append(seen, seqs(p)...)
			if p.HeadSeq != head || p.Epoch != epoch {
				t.Fatalf("page %d: head_seq %d, epoch %q; want %d, %q", pages, p.HeadSeq, p.Epoch, head, epoch)
			}
			after = p.NextAfter
			if !p.HasMore {
				if p.NextAfter != head {
					t.Fatalf("the last page's next_after is %d, want the head %d", p.NextAfter, head)
				}
				break
			}
			if len(p.Events) != 3 {
				t.Fatalf("page %d holds %d events and has_more", pages, len(p.Events))
			}
			if pages > 10 {
				t.Fatal("paging does not end")
			}
		}
		for i, s := range seen {
			if s != int64(i+1) {
				t.Fatalf("sequence %v is not 1..%d", seen, head)
			}
		}
		if int64(len(seen)) != head || head != 7 {
			t.Fatalf("read %d events, head %d, want 7", len(seen), head)
		}
		// The page after the head is empty, and still names both.
		p := a.mustRead(api.EventReadIn{WS: "PA", After: head})
		if len(p.Events) != 0 || p.HasMore || p.NextAfter != head || p.HeadSeq != head || p.Epoch != epoch {
			t.Fatalf("the page after the head: %+v", p)
		}
	})
}

// A long-poll wakes on commit (design 1.1 step 13), through the engine and
// over HTTP. Ported from the spike.
func TestLongPollWakesOnCommit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		a.create("PA", "Checkout flow")
		t.Run("engine", func(t *testing.T) {
			after := f.head("PA")
			got := a.poll(ctx, api.EventReadIn{WS: "PA", After: after, Wait: 10})
			waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
			t0 := time.Now()
			key := f.lead.create("PA", "Gift card total")
			r := within(t, 2*time.Second, "the long-poll after the commit", got)
			if r.err != nil {
				t.Fatal(r.err)
			}
			if len(r.p.Events) != 1 || r.p.Events[0].Seq != after+1 || r.p.Events[0].Type != "ticket.created" || r.p.Events[0].Object != key {
				t.Fatalf("woke with %+v", r.p.Events)
			}
			t.Logf("woke %s after the commit", r.at.Sub(t0))
		})
		t.Run("filtered", func(t *testing.T) {
			// A commit the filters skip wakes the poll, which reads nothing
			// and waits on from the new head; the first match returns.
			k1, k2 := f.lead.create("PA", "Gift card total"), f.lead.create("PA", "Discount code")
			after := f.head("PA")
			byType := a.poll(ctx, api.EventReadIn{WS: "PA", After: after, Wait: 10, Types: []string{"ticket.updated"}})
			byTicket := a.poll(ctx, api.EventReadIn{WS: "PA", After: after, Wait: 10, Ticket: k2})
			waitFor(t, "both polls to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 2 })
			f.lead.create("PA", "Rounding")
			f.lead.update(k1, "Gift card total, rounded")
			r := within(t, 2*time.Second, "the poll by type", byType)
			if r.err != nil || types(r.p) != "ticket.updated" || r.p.Events[0].Object != k1 || r.p.Events[0].Seq != after+2 {
				t.Fatalf("by type: %+v, %v", r.p, r.err)
			}
			if f.feed.OpenPolls(a.credentialID) != 1 {
				t.Fatalf("the poll by ticket returned on another ticket's events: %d open", f.feed.OpenPolls(a.credentialID))
			}
			f.lead.update(k2, "Discount code, applied once")
			r = within(t, 2*time.Second, "the poll by ticket", byTicket)
			if r.err != nil || len(r.p.Events) != 1 || r.p.Events[0].Object != k2 || r.p.Events[0].Seq != after+3 {
				t.Fatalf("by ticket: %+v, %v", r.p, r.err)
			}
		})
		t.Run("http", func(t *testing.T) {
			after := f.head("PA")
			type res struct {
				status int
				body   []byte
			}
			got := make(chan res, 1)
			go func() {
				status, _, body := a.get(fmt.Sprintf("/v1/workspaces/PA/events?after=%d&wait=10", after))
				got <- res{status, body}
			}()
			waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
			key := f.lead.create("PA", "Discount code")
			r := within(t, 2*time.Second, "the long-poll after the commit", got)
			var p api.EventReadOut
			if r.status != http.StatusOK || json.Unmarshal(r.body, &p) != nil {
				t.Fatalf("%d %s", r.status, r.body)
			}
			if len(p.Events) != 1 || p.Events[0].Object != key || p.Epoch != f.epoch() || p.HeadSeq != after+1 {
				t.Fatalf("woke with %s", r.body)
			}
		})
	})
}

// No lost wake-ups (A9): a commit between the poller's read and its wait is
// seen through the watermark's re-check, not after the time-out. Ported from
// the spike; the guard is the watermark's (feed_wake).
func TestLongPollCommitBetweenReadAndWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		after := f.head("PA")
		var armed atomic.Bool
		armed.Store(true)
		f.feed.SetAfterRead(func(int64) {
			if armed.CompareAndSwap(true, false) {
				f.lead.create("PA", "Checkout flow") // commits after the empty read, before the wait
				time.Sleep(200 * time.Millisecond)
			}
		})
		// A wait that runs out returns the page it read before the commit,
		// which is empty: the event says that the wait saw the commit,
		// however long a loaded computer took. Its second counts from before
		// the read, the recheck's of every second from 0.2 s after it, so what
		// only the recheck would find is lost.
		p, err := a.read(ctx, api.EventReadIn{WS: "PA", After: after, Wait: 1})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Events) != 1 {
			t.Fatalf("%d events; the wake-up was lost", len(p.Events))
		}
	})
}

// Ending a session, or revoking its connection, closes its long-polls with 401
// within 1 s (A3), and the poll never returns an event, here one committed
// by another actor right after the end. A session token whose session
// ended, for whatever reason, gets session_ended with its end_reason; a
// revoked connection token gets token_revoked (plan section 4). Ported from the
// spike and widened to every credential kind event.read accepts.
func TestLongPollEndsWithSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.lead.create("PA", "Checkout flow")
		for _, c := range []struct {
			name, code, reason string
			end                func(a *who)
			reader             func(a *who) *who
		}{
			{"session.end", problem.CodeSessionEnded, "ended", func(a *who) { a.endSession() }, func(a *who) *who { return a }},
			{"connection.revoke/session_token", problem.CodeSessionEnded, "connection_revoked", func(a *who) { f.lead.revoke(a) }, func(a *who) *who { return a }},
			{"connection.revoke/connection_token", problem.CodeTokenRevoked, "", func(a *who) { f.lead.revoke(a) }, func(a *who) *who { return a.connection }},
		} {
			t.Run(c.name, func(t *testing.T) {
				a := f.agent("impl-"+strings.NewReplacer(".", "-", "/", "-").Replace(c.name), "box-a", "implementer")
				r := c.reader(a)
				got := r.poll(ctx, api.EventReadIn{WS: "PA", After: f.head("PA"), Wait: 10})
				waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(r.credentialID) == 1 })
				t0 := time.Now()
				c.end(a)
				f.lead.create("PA", "Committed after the end")
				res := within(t, 3*time.Second, "the poll after the end", got)
				if code(res.err) != c.code {
					t.Fatalf("the poll got %v (%+v), want %s", res.err, res.p, c.code)
				}
				if p := problem.As(res.err); c.reason != "" && (p == nil || p.Extra["end_reason"] != c.reason) {
					t.Fatalf("end_reason: %+v, want %s", p, c.reason)
				}
				if d := res.at.Sub(t0); d > time.Second {
					t.Fatalf("the poll ended %s after the end, over 1 s", d)
				}
				t.Logf("the poll ended %s after the end", res.at.Sub(t0))
			})
		}
		t.Run("web_session", func(t *testing.T) {
			h := f.human("dev-1", false, map[string]string{"PA": "member"})
			other := f.agent("impl-web", "box-c", "implementer")
			got := h.poll(ctx, api.EventReadIn{WS: "PA", After: f.head("PA"), Wait: 10})
			waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(h.credentialID) == 1 })
			// The web session is ended as auth.logout ends it; another
			// session's end then commits to the instance stream.
			f.exec("UPDATE session SET ended_at = ?, end_reason = 'ended' WHERE id = ?", f.clock.NowMs(), h.sessionID)
			t0 := time.Now()
			other.endSession()
			f.lead.create("PA", "Committed after the end")
			res := within(t, 3*time.Second, "the poll after the end", got)
			if code(res.err) != problem.CodeSessionEnded {
				t.Fatalf("the poll got %v (%+v), want session_ended", res.err, res.p)
			}
			if d := res.at.Sub(t0); d > time.Second {
				t.Fatalf("the poll ended %s after the instance commit, over 1 s", d)
			}
		})
	})
}

// A long-poll never returns an event committed after its credential ended:
// here the session ends, and another actor commits, between the
// wake-up's recheck and the read. The page is rechecked after the read.
func TestLongPollNeverReturnsEventsAfterEnd(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		var armed atomic.Bool
		armed.Store(true)
		f.feed.SetBeforeRead(func(int64) {
			if armed.CompareAndSwap(true, false) {
				a.endSession()
				f.lead.create("PA", "Committed after the end")
			}
		})
		got := a.poll(ctx, api.EventReadIn{WS: "PA", After: f.head("PA"), Wait: 10})
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		f.lead.create("PA", "Committed while the session was live") // wakes the poll
		res := within(t, 3*time.Second, "the poll", got)
		if code(res.err) != problem.CodeSessionEnded {
			var got []string
			if res.p != nil {
				for _, e := range res.p.Events {
					got = append(got, fmt.Sprintf("%d %s %s", e.Seq, e.Type, e.Object))
				}
			}
			t.Fatalf("the poll got %v and events %v, want 401 session_ended and none", res.err, got)
		}
		if armed.Load() {
			t.Fatal("the hook never ran")
		}
	})
}

// A page's head_seq is never behind its cursor (A9), even while a commit has
// returned but not yet moved the in-memory watermark: a reader gets the new
// event, then pages on from it, and must not see head_seq below next_after.
// Ported from the spike.
func TestHeadSeqNeverBehindCursor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		a.create("PA", "Checkout flow")
		before := f.hub.Head(f.ws["PA"])
		held, release := f.holdAt("ticket.create")
		done := make(chan struct{})
		go func() { defer close(done); f.lead.create("PA", "Gift card total") }()
		<-held // committed; the watermark still says before
		p1 := a.mustRead(api.EventReadIn{WS: "PA", After: before})
		p2 := a.mustRead(api.EventReadIn{WS: "PA", After: p1.NextAfter})
		close(release)
		<-done
		if len(p1.Events) != 1 || p1.HeadSeq < p1.NextAfter || p2.HeadSeq < p2.NextAfter {
			t.Fatalf("page 1: %d events, head_seq %d, next_after %d; page 2: head_seq %d, next_after %d",
				len(p1.Events), p1.HeadSeq, p1.NextAfter, p2.HeadSeq, p2.NextAfter)
		}
	})
}

// Feed parameters out of range are refused, never silently replaced (A9:
// limit 1 to 500, 50 when absent; wait at most 600 s), through the engine
// and over HTTP. Ported from the spike, with the filters added.
func TestFeedParameterLimits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		a.create("PA", "Checkout flow")
		pb := f.lead.create("PB", "Docs")
		head := f.head("PA")
		many := strings.Repeat("ticket.created,", feed.MaxTypes) + "ticket.updated"
		for _, c := range []struct {
			name  string
			in    api.EventReadIn
			code  string
			field string
		}{
			{"limit 500", api.EventReadIn{Limit: 500}, "", ""},
			{"limit absent", api.EventReadIn{}, "", ""},
			{"wait 600", api.EventReadIn{After: head, Wait: 600}, "timeout", ""},
			{"limit 501", api.EventReadIn{Limit: 501}, problem.CodeValidationFailed, "limit"},
			{"limit -1", api.EventReadIn{Limit: -1}, problem.CodeValidationFailed, "limit"},
			{"wait 601", api.EventReadIn{Wait: 601}, problem.CodeValidationFailed, "wait"},
			{"wait -1", api.EventReadIn{Wait: -1}, problem.CodeValidationFailed, "wait"},
			{"after -1", api.EventReadIn{After: -1}, problem.CodeValidationFailed, "after"},
			{"types prefix", api.EventReadIn{Types: []string{"ticket.*"}}, "", ""},
			{"types not a type", api.EventReadIn{Types: []string{"ticket"}}, problem.CodeValidationFailed, "types"},
			{"types capitals", api.EventReadIn{Types: []string{"Ticket.created"}}, problem.CodeValidationFailed, "types"},
			{"types bare star", api.EventReadIn{Types: []string{"*"}}, problem.CodeValidationFailed, "types"},
			{"types too long", api.EventReadIn{Types: []string{"ticket." + strings.Repeat("a", feed.MaxTypeLen)}}, problem.CodeValidationFailed, "types"},
			{"types too many", api.EventReadIn{Types: []string{many}}, problem.CodeValidationFailed, "types"},
			{"ticket not a key", api.EventReadIn{Ticket: "pa-1"}, problem.CodeValidationFailed, "ticket"},
			{"ticket in another workspace", api.EventReadIn{Ticket: pb}, problem.CodeNotFound, ""},
			{"ticket unknown", api.EventReadIn{Ticket: "PA-999"}, problem.CodeNotFound, ""},
		} {
			c.in.WS = "PA"
			rctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
			_, err := a.read(rctx, c.in)
			cancel()
			got := code(err)
			if c.code == "timeout" && errors.Is(err, context.DeadlineExceeded) {
				got = "timeout"
			}
			if got != c.code {
				t.Errorf("%s: got %q (%v), want %q", c.name, got, err, c.code)
				continue
			}
			if p := problem.As(err); c.field != "" && (p == nil || p.Field != c.field) {
				t.Errorf("%s: the refusal names field %q, want %q", c.name, p.Field, c.field)
			}
		}
		// Over HTTP the schema refuses most of these before the feed sees
		// them. Its refusal is 400 validation_failed once the HTTP layer
		// maps Huma's 422 (plan section 2, TestHumaStatusesMapToCodes in
		// internal/httpapi); here either status shows the value was refused
		// rather than replaced.
		const schema = -1
		for _, c := range []struct {
			query  string
			status int
		}{
			{"limit=500", 200}, {"types=ticket.created,ticket.updated", 200}, {"types=ticket.created&types=ticket.*", 200},
			{"limit=0", schema}, {"limit=501", schema}, {"wait=601", schema}, {"after=-1", schema}, {"limit=x", schema},
			{"ticket=pa-1", schema}, {"types=ticket", 400}, {"ticket=PA-999", 404},
		} {
			status, _, body := a.get("/v1/workspaces/PA/events?" + c.query)
			ok := status == c.status || c.status == schema && (status == 400 || status == 422)
			if !ok {
				t.Errorf("GET ?%s: %d %s, want %d", c.query, status, body, c.status)
			}
		}
	})
}

// The fifth long-poll one credential opens is refused with 429 rate_limited
// and retry_after_ms, as is the seventeenth of one actor across its
// credentials (A13); a poll that ends frees its slot.
func TestFifthLongPollRateLimited(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		t.Run("credential", func(t *testing.T) {
			a := f.agent("impl-1", "box-a", "implementer")
			after := f.head("PA")
			var cancels []context.CancelFunc
			var results []<-chan result
			for i := 0; i < feed.MaxPollsPerCredential; i++ {
				c, cancel := context.WithCancel(ctx)
				cancels = append(cancels, cancel)
				results = append(results, a.poll(c, api.EventReadIn{WS: "PA", After: after, Wait: 30}))
			}
			defer func() {
				for _, c := range cancels {
					c()
				}
			}()
			waitFor(t, "four open polls", func() bool { return f.feed.OpenPolls(a.credentialID) == feed.MaxPollsPerCredential })
			_, err := a.read(ctx, api.EventReadIn{WS: "PA", After: after, Wait: 30})
			p := problem.As(err)
			if p == nil || p.Code != problem.CodeRateLimited || !p.Retryable || p.RetryAfterMs < 1000 {
				t.Fatalf("the fifth poll got %v, want 429 rate_limited, retryable, with retry_after_ms", err)
			}
			// retry_after_ms is when the soonest open poll runs out (about
			// 30 s here), whatever the refused poll asked to wait.
			_, err = a.read(ctx, api.EventReadIn{WS: "PA", After: after, Wait: 1})
			if p := problem.As(err); p == nil || p.Code != problem.CodeRateLimited || p.RetryAfterMs < 20_000 {
				t.Fatalf("a fifth poll of 1 s got %v, want 429 with retry_after_ms near the open polls' 30 s", err)
			}
			status, header, body := a.get(fmt.Sprintf("/v1/workspaces/PA/events?after=%d&wait=30", after))
			if status != http.StatusTooManyRequests || header.Get("Retry-After") == "" || !strings.Contains(string(body), `"rate_limited"`) {
				t.Fatalf("over HTTP the fifth poll got %d %s, Retry-After %q", status, body, header.Get("Retry-After"))
			}
			// A read that need not wait is no long-poll.
			if _, err := a.read(ctx, api.EventReadIn{WS: "PA"}); err != nil {
				t.Fatalf("a plain read beside four polls: %v", err)
			}
			// The connection token is another credential.
			mc, mcancel := context.WithCancel(ctx)
			defer mcancel()
			mres := a.connection.poll(mc, api.EventReadIn{WS: "PA", After: after, Wait: 30})
			waitFor(t, "the connection token's poll", func() bool { return f.feed.OpenPolls(a.connection.credentialID) == 1 })
			mcancel()
			within(t, 2*time.Second, "the cancelled connection poll", mres)
			// One poll ends; a fifth now opens.
			cancels[0]()
			within(t, 2*time.Second, "the cancelled poll", results[0])
			waitFor(t, "three open polls", func() bool { return f.feed.OpenPolls(a.credentialID) == feed.MaxPollsPerCredential-1 })
			c, cancel := context.WithCancel(ctx)
			cancels = append(cancels, cancel)
			res := a.poll(c, api.EventReadIn{WS: "PA", After: after, Wait: 30})
			waitFor(t, "four open polls again", func() bool { return f.feed.OpenPolls(a.credentialID) == feed.MaxPollsPerCredential })
			// A commit ends every open poll, each with the event.
			f.lead.create("PA", "Checkout flow")
			for i, r := range append(results[1:], res) {
				if got := within(t, 2*time.Second, "a poll after the commit", r); got.err != nil || len(got.p.Events) != 1 {
					t.Fatalf("poll %d: %+v, %v", i, got.p, got.err)
				}
			}
			waitFor(t, "every slot freed", func() bool { return f.feed.OpenPolls(a.credentialID) == 0 })
		})
		t.Run("actor", func(t *testing.T) {
			after := f.head("PB")
			var sessions []*who
			for i := 0; i <= feed.MaxPollsPerActor/feed.MaxPollsPerCredential; i++ {
				sessions = append(sessions, f.human("lead", true, nil))
			}
			c, cancel := context.WithCancel(ctx)
			defer cancel()
			var results []<-chan result
			for _, s := range sessions[:len(sessions)-1] {
				for i := 0; i < feed.MaxPollsPerCredential; i++ {
					results = append(results, s.poll(c, api.EventReadIn{WS: "PB", After: after, Wait: 30}))
				}
				waitFor(t, "four open polls", func() bool { return f.feed.OpenPolls(s.credentialID) == feed.MaxPollsPerCredential })
			}
			last := sessions[len(sessions)-1]
			_, err := last.read(ctx, api.EventReadIn{WS: "PB", After: after, Wait: 30})
			if p := problem.As(err); p == nil || p.Code != problem.CodeRateLimited || !p.Retryable || p.RetryAfterMs <= 0 {
				t.Fatalf("the seventeenth poll of one actor got %v, want 429 rate_limited", err)
			}
			cancel()
			for _, r := range results {
				within(t, 2*time.Second, "a cancelled poll", r)
			}
		})
	})
}

// event.read reaches only workspaces in the caller's scope (design 2.2:
// membership access ∩ the token's workspaces). A workspace outside it gets
// exactly the 404 of an unknown key (appendix B), and a long-poll whose
// scope is lost while it waits closes with that 404 and returns nothing.
func TestFeedScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		f.lead.create("PB", "Docs")
		t.Run("not_a_member", func(t *testing.T) {
			h := f.human("dev-1", false, map[string]string{"PA": "viewer"})
			if _, err := h.read(ctx, api.EventReadIn{WS: "PB"}); code(err) != problem.CodeNotFound {
				t.Fatalf("a non-member read PB: %v, want 404", err)
			}
			if _, err := h.read(ctx, api.EventReadIn{WS: "PA"}); err != nil {
				t.Fatalf("a viewer reads PA: %v", err)
			}
			s1, _, outside := h.get("/v1/workspaces/PB/events")
			s2, _, unknown := h.get("/v1/workspaces/ZZ/events")
			if s1 != http.StatusNotFound || s2 != http.StatusNotFound ||
				string(outside) != strings.ReplaceAll(string(unknown), "ZZ", "PB") {
				t.Fatalf("outside the scope: %d %s\nunknown key: %d %s", s1, outside, s2, unknown)
			}
		})
		t.Run("token_lists_other_workspaces", func(t *testing.T) {
			// A member of PA and PB whose connection, and so its tokens, lists
			// PA alone.
			a := f.agent("impl-1", "box-a", "implementer", "PA")
			f.member("PB", a.actorID, "agent", "implementer")
			for _, r := range []*who{a, a.connection} {
				if _, err := r.read(ctx, api.EventReadIn{WS: "PB"}); code(err) != problem.CodeNotFound {
					t.Fatalf("%s's token read PB, which it does not list: %v, want 404", r.credentialID, err)
				}
				if _, err := r.read(ctx, api.EventReadIn{WS: "PA"}); err != nil {
					t.Fatalf("%s reads PA: %v", r.credentialID, err)
				}
			}
		})
		t.Run("token_narrowed_while_waiting", func(t *testing.T) {
			a := f.agent("impl-2", "box-b", "implementer", "PA", "PB")
			other := f.agent("impl-3", "box-c", "implementer")
			got := a.poll(ctx, api.EventReadIn{WS: "PB", After: f.head("PB"), Wait: 10})
			waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
			// As an admin's connection.revoke drops PB from the connection's
			// tokens; the revocation commits to the instance stream.
			pa := fmt.Sprintf("[%d]", f.ws["PA"])
			f.exec("UPDATE credential SET workspaces = ? WHERE connection_id = ?", pa, a.connectionID)
			t0 := time.Now()
			other.endSession()
			f.lead.create("PB", "Committed after the narrowing")
			res := within(t, 3*time.Second, "the poll after the narrowing", got)
			if code(res.err) != problem.CodeNotFound {
				t.Fatalf("the poll got %v (%+v), want 404", res.err, res.p)
			}
			if d := res.at.Sub(t0); d > time.Second {
				t.Fatalf("the poll closed %s after the narrowing, over 1 s", d)
			}
		})
		t.Run("member_removed_while_waiting", func(t *testing.T) {
			h := f.human("dev-2", false, map[string]string{"PB": "member"})
			got := h.poll(ctx, api.EventReadIn{WS: "PB", After: f.head("PB"), Wait: 10})
			waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(h.credentialID) == 1 })
			// As member.remove removes it; a commit to PB follows.
			f.exec("DELETE FROM membership WHERE workspace_id = ? AND actor_id = ?", f.ws["PB"], h.actorID)
			t0 := time.Now()
			f.lead.create("PB", "Committed after the removal")
			res := within(t, 3*time.Second, "the poll after the removal", got)
			if code(res.err) != problem.CodeNotFound {
				t.Fatalf("the poll got %v (%+v), want 404", res.err, res.p)
			}
			if d := res.at.Sub(t0); d > time.Second {
				t.Fatalf("the poll closed %s after the removal, over 1 s", d)
			}
		})
	})
}

// The filters (types, with exact types and prefixes; ticket) and the two
// forms: compact by default (sequence, time, type, object, version, ticket
// keys and the short actor) and full (the payload as data and the whole
// actor as recorded). A filtered page's next_after passes the events it
// skipped.
func TestEventFilters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		k1 := a.create("PA", "Checkout flow")
		k2 := f.lead.create("PA", "Gift card total")
		a.update(k1, "Checkout flow: discount code")
		f.lead.update(k2, "Gift card total, rounded")
		f.lead.create("PB", "Docs")
		head := f.head("PA")

		p := a.mustRead(api.EventReadIn{WS: "PA", Types: []string{"ticket.updated"}})
		if types(p) != "ticket.updated,ticket.updated" || p.NextAfter != head || p.HasMore {
			t.Fatalf("types=ticket.updated: %s, next_after %d, has_more %v", types(p), p.NextAfter, p.HasMore)
		}
		p = a.mustRead(api.EventReadIn{WS: "PA", Types: []string{"ticket.*"}, Limit: 3})
		if types(p) != "ticket.created,ticket.created,ticket.updated" || !p.HasMore || p.NextAfter != 3 {
			t.Fatalf("types=ticket.*: %s, next_after %d, has_more %v", types(p), p.NextAfter, p.HasMore)
		}
		p = a.mustRead(api.EventReadIn{WS: "PA", Types: []string{"config.changed, ticket.created"}})
		if types(p) != "ticket.created,ticket.created" {
			t.Fatalf("types listed with a comma: %s", types(p))
		}
		p = a.mustRead(api.EventReadIn{WS: "PA", Types: []string{"member.*"}})
		if len(p.Events) != 0 || p.NextAfter != head || p.HeadSeq != head {
			t.Fatalf("types=member.*: %+v", p)
		}

		p = a.mustRead(api.EventReadIn{WS: "PA", Ticket: k2})
		if types(p) != "ticket.created,ticket.updated" || p.Events[0].Object != k2 || p.Events[1].Object != k2 {
			t.Fatalf("ticket=%s: %+v", k2, p.Events)
		}
		for _, e := range p.Events {
			if len(e.Tickets) != 1 || e.Tickets[0] != k2 || e.ObjectType != "ticket" {
				t.Fatalf("an event of %s names %v (%s)", k2, e.Tickets, e.ObjectType)
			}
		}

		// Compact: the short actor, no payload.
		p = a.mustRead(api.EventReadIn{WS: "PA", Ticket: k1})
		e := p.Events[0]
		want := api.Actor{Handle: "impl-1", Kind: "agent", Credential: "session_token", Role: "implementer", HostLabel: "box-a", Session: a.sessionID}
		if !reflect.DeepEqual(e.Actor, want) || e.Data != nil || e.At == 0 || e.Version != 1 || p.Events[1].Version != 2 {
			t.Fatalf("compact: %+v, want actor %+v and no data", e, want)
		}
		// Full: the whole actor and the payload.
		p = a.mustRead(api.EventReadIn{WS: "PA", Ticket: k1, Full: true})
		e = p.Events[0]
		if e.Actor.ID != a.actorID || e.Actor.CredentialID != a.credentialID || e.Actor.Connection != a.connectionID ||
			e.Actor.Handle != "impl-1" || e.Actor.Session != a.sessionID || e.Actor.Client != "cli" {
			t.Fatalf("full actor: %+v", e.Actor)
		}
		data, _ := json.Marshal(e.Data)
		if !strings.Contains(string(data), `"title":"Checkout flow"`) {
			t.Fatalf("full data: %s", data)
		}
		// Lead's events show a human in a web session.
		p = a.mustRead(api.EventReadIn{WS: "PA", Ticket: k2})
		if got := p.Events[0].Actor; got.Handle != "lead" || got.Kind != "human" || got.Credential != "web_session" || got.HostLabel != "" {
			t.Fatalf("lead's event: %+v", got)
		}
	})
}

// Every page carries the instance epoch (A9): a plain page, a page with
// more to come, a long-poll's page, and an empty long-poll that ran out.
func TestEpochOnEveryPage(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		a.create("PA", "Checkout flow")
		a.create("PA", "Gift card total")
		epoch := f.epoch()
		if epoch == "" {
			t.Fatal("the instance has no epoch")
		}
		check := func(what string, p *api.EventReadOut) {
			t.Helper()
			if p.Epoch != epoch {
				t.Fatalf("%s: epoch %q, want %q", what, p.Epoch, epoch)
			}
		}
		check("a page", a.mustRead(api.EventReadIn{WS: "PA"}))
		check("a page with more", a.mustRead(api.EventReadIn{WS: "PA", Limit: 1}))
		check("an empty page", a.mustRead(api.EventReadIn{WS: "PA", After: f.head("PA")}))
		got := a.poll(ctx, api.EventReadIn{WS: "PA", After: f.head("PA"), Wait: 10})
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		f.lead.create("PA", "Discount code")
		r := within(t, 2*time.Second, "the poll", got)
		if r.err != nil {
			t.Fatal(r.err)
		}
		check("a long-poll's page", r.p)
		check("an empty long-poll", a.mustRead(api.EventReadIn{WS: "PA", After: f.head("PA"), Wait: 1}))
		_, _, body := a.get("/v1/workspaces/PA/events?limit=1")
		if !strings.Contains(string(body), `"epoch":"`+epoch+`"`) {
			t.Fatalf("over HTTP: %s", body)
		}
	})
}

// When the server shuts down (the context the app started with ends), every
// open long-poll returns its empty page at once, and so does any that
// starts later, so a shutdown never waits on one.
func TestShutdownEndsLongPolls(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		a.create("PA", "Checkout flow")
		serve, stop := context.WithCancel(ctx)
		defer stop()
		if err := f.feed.Module().Start(serve, deps.Deps{}); err != nil {
			t.Fatal(err)
		}
		head := f.head("PA")
		got := a.poll(ctx, api.EventReadIn{WS: "PA", After: head, Wait: 30})
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		t0 := time.Now()
		stop()
		r := within(t, 3*time.Second, "the poll after the shutdown began", got)
		if r.err != nil || len(r.p.Events) != 0 || r.p.NextAfter != head || r.p.HeadSeq != head {
			t.Fatalf("the poll got %+v, %v; want its empty page", r.p, r.err)
		}
		if d := r.at.Sub(t0); d > 500*time.Millisecond {
			t.Fatalf("the poll ended %s after the shutdown began", d)
		}
		t0 = time.Now()
		p := a.mustRead(api.EventReadIn{WS: "PA", After: head, Wait: 30})
		if len(p.Events) != 0 || time.Since(t0) > 500*time.Millisecond {
			t.Fatalf("a poll that started during the shutdown took %s: %+v", time.Since(t0), p)
		}
	})
}

// The module's Stop, which the app runs after the HTTP server has stopped
// and before the store closes, ends every open long-poll with its empty
// page, and any that starts later: a server whose shutdown gave up waiting
// leaves no poll reading a closed store.
func TestModuleStopEndsLongPolls(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		f := newFx(t, eng)
		a := f.agent("impl-1", "box-a", "implementer")
		a.create("PA", "Checkout flow")
		head := f.head("PA")
		got := a.poll(ctx, api.EventReadIn{WS: "PA", After: head, Wait: 30})
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		t0 := time.Now()
		if err := f.feed.Module().Stop(ctx, deps.Deps{}); err != nil {
			t.Fatal(err)
		}
		r := within(t, 3*time.Second, "the poll after Stop", got)
		if r.err != nil || len(r.p.Events) != 0 || r.p.NextAfter != head {
			t.Fatalf("the poll got %+v, %v; want its empty page", r.p, r.err)
		}
		if d := r.at.Sub(t0); d > 500*time.Millisecond {
			t.Fatalf("the poll ended %s after Stop", d)
		}
		t0 = time.Now()
		if p := a.mustRead(api.EventReadIn{WS: "PA", After: head, Wait: 30}); len(p.Events) != 0 || time.Since(t0) > 500*time.Millisecond {
			t.Fatalf("a poll that started after Stop took %s: %+v", time.Since(t0), p)
		}
	})
}

// TestPollWaitCapped: the server's --max-poll-wait caps every long-poll
// (G5). A longer wait is answered when the cap runs out, with the empty
// page a wait that ran out gets: no events, next_after and head_seq the
// head it read. A commit during the cap still wakes it, and a capped poll
// frees its slot. Over HTTP the answer is the same 200. Guard
// poll_wait_cap.
// capBound is how long a poll capped at 1 s may take to answer in
// TestPollWaitCapped: far under the 30 s it asked for, with room for a
// loaded host and the race detector.
const capBound = 10 * time.Second

func TestPollWaitCapped(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		cfg := config.Default()
		cfg.MaxPollWait = 1
		f := newFxConfig(t, eng, cfg)
		a := f.agent("impl-1", "box-a", "implementer")
		a.create("PA", "Checkout flow")
		head := f.head("PA")

		t0 := time.Now()
		r := within(t, capBound, "a wait of 30 s under a cap of 1 s", a.poll(ctx, api.EventReadIn{WS: "PA", After: head, Wait: 30}))
		if r.err != nil {
			t.Fatal(r.err)
		}
		if took := r.at.Sub(t0); took < 900*time.Millisecond {
			t.Fatalf("the capped poll answered after %s, before its cap of 1 s", took)
		}
		if len(r.p.Events) != 0 || r.p.HasMore || r.p.NextAfter != head || r.p.HeadSeq != head || r.p.Epoch != f.epoch() {
			t.Fatalf("the capped poll answered %+v; want the empty page at head %d", r.p, head)
		}
		waitFor(t, "the capped poll's slot to be freed", func() bool { return f.feed.OpenPolls(a.credentialID) == 0 })

		// A commit during the cap still wakes the poll.
		got := a.poll(ctx, api.EventReadIn{WS: "PA", After: head, Wait: 30})
		waitFor(t, "the poll to wait", func() bool { return f.feed.OpenPolls(a.credentialID) == 1 })
		key := f.lead.create("PA", "Gift card total")
		r = within(t, 2*time.Second, "the poll after the commit", got)
		if r.err != nil || len(r.p.Events) != 1 || r.p.Events[0].Object != key {
			t.Fatalf("woke with %+v, %v", r.p, r.err)
		}

		// Over HTTP: the same empty page, 200, with no new field.
		head = f.head("PA")
		t0 = time.Now()
		status, _, body := a.get(fmt.Sprintf("/v1/workspaces/PA/events?after=%d&wait=30", head))
		var p api.EventReadOut
		if status != http.StatusOK || json.Unmarshal(body, &p) != nil || len(p.Events) != 0 || p.NextAfter != head {
			t.Fatalf("over HTTP: %d %s", status, body)
		}
		if took := time.Since(t0); took > capBound {
			t.Fatalf("over HTTP the capped poll took %s", took)
		}

		// event.list is held no longer: its empty page names every
		// workspace's head.
		t0 = time.Now()
		lr := within(t, capBound, "an event.list of 30 s under a cap of 1 s", a.pollList(ctx, api.EventListIn{Wait: 30}))
		if lr.err != nil {
			t.Fatal(lr.err)
		}
		if took := lr.at.Sub(t0); took < 900*time.Millisecond {
			t.Fatalf("the capped event.list answered after %s, before its cap of 1 s", took)
		}
		if want := f.place("PA", f.head("PA")); len(lr.p.Events) != 0 || lr.p.HasMore || lr.p.NextAfter != want {
			t.Fatalf("the capped event.list answered %+v; want the empty page at %s", lr.p, want)
		}
	})
}

// result is what a long-poll returned, and when.
type result struct {
	p   *api.EventReadOut
	err error
	at  time.Time
}

// poll runs event.read as w in the background.
func (w *who) poll(c context.Context, in api.EventReadIn) <-chan result {
	ch := make(chan result, 1)
	go func() {
		p, err := w.read(c, in)
		ch <- result{p, err, time.Now()}
	}()
	return ch
}

// endSession ends w's own session through session.end.
func (w *who) endSession() {
	w.f.t.Helper()
	if _, err := w.execute(ctx, "session.end", &api.SessionEndIn{ID: w.sessionID}); err != nil {
		w.f.t.Fatalf("session.end as %s: %v", w.handle, err)
	}
}

// revoke revokes a's connection, as w.
func (w *who) revoke(a *who) {
	w.f.t.Helper()
	in := &api.ConnectionRevokeIn{ID: a.connectionID, Body: api.ConnectionRevokeBody{Reason: "Connection retired"}}
	if _, err := w.execute(ctx, "connection.revoke", in); err != nil {
		w.f.t.Fatalf("connection.revoke as %s: %v", w.handle, err)
	}
}

// holdAt makes the next command named op stop after its COMMIT returned,
// before the watermark moves, until release is closed.
func (f *fx) holdAt(op string) (held <-chan struct{}, release chan struct{}) {
	h, r := make(chan struct{}), make(chan struct{})
	var once sync.Once
	f.hooks.BeforeAdvance = func(name string) {
		if name != op {
			return
		}
		once.Do(func() {
			close(h)
			<-r
		})
	}
	return h, r
}
