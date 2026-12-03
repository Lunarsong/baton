package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/problem"
)

// The follower sends a feed read answered 503 busy again after its
// retry_after, then after 2.5 s and 5 s, as the web does (R394), and goes
// on following; its tries start again after a read that succeeds. A read
// still busy after three tries is a failure, as is any other refusal.
func TestFollowerRidesOutBusy(t *testing.T) {
	busy := answer{res: &client.Response{Status: http.StatusServiceUnavailable, Body: []byte(`{"code":"busy"}`),
		Problem: &problem.Problem{Status: http.StatusServiceUnavailable, Code: problem.CodeBusy, Retryable: true, RetryAfterMs: 100}}}
	internal := answer{res: &client.Response{Status: http.StatusInternalServerError, Body: []byte(`{"code":"internal"}`),
		Problem: &problem.Problem{Status: http.StatusInternalServerError, Code: problem.CodeInternal}}}
	events := func(seqs ...int64) answer {
		var out api.EventReadOut
		for _, s := range seqs {
			out.Events = append(out.Events, api.Event{Seq: s})
		}
		b, _ := json.Marshal(out)
		return answer{res: &client.Response{Status: http.StatusOK, Body: b}}
	}
	const ms = time.Millisecond
	for _, c := range []struct {
		name    string
		answers []answer
		at      int64
		waits   []time.Duration
		bad     string // "" when the follower meets nothing unexpected
	}{
		{"busy twice, then events", []answer{busy, busy, events(1, 2)}, 2, []time.Duration{250 * ms, 2500 * ms}, ""},
		{"the tries start again after a success", []answer{busy, busy, busy, events(1), busy, busy, busy, events(2)}, 2,
			[]time.Duration{250 * ms, 2500 * ms, 5000 * ms, 250 * ms, 2500 * ms, 5000 * ms}, ""},
		{"busy past three tries", []answer{busy, busy, busy, busy, events(1)}, 0, []time.Duration{250 * ms, 2500 * ms, 5000 * ms}, "feed PA: 503"},
		{"internal", []answer{internal, events(1)}, 0, nil, "feed PA: 500"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var waits []time.Duration
			was := pause
			pause = func(ctx context.Context, d time.Duration) bool { waits = append(waits, d); return true }
			defer func() { pause = was }()
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			next := 0
			read := func(ctx context.Context, q url.Values) answer {
				if next == len(c.answers) {
					stop()
					return answer{err: ctx.Err(), cancelled: true}
				}
				next++
				return c.answers[next-1]
			}
			s := &soak{checks: map[string]int{}}
			var at atomic.Int64
			s.followFeed(ctx, "PA", &at, read)
			bad := s.unexpectedSnapshot()
			switch {
			case c.bad == "" && len(bad) > 0:
				t.Errorf("the follower met %q; want nothing", bad)
			case c.bad != "" && (len(bad) != 1 || !strings.HasPrefix(bad[0], c.bad)):
				t.Errorf("the follower met %q; want one %q", bad, c.bad)
			}
			if got := at.Load(); got != c.at {
				t.Errorf("the follower reached %d, want %d", got, c.at)
			}
			if !slices.Equal(waits, c.waits) {
				t.Errorf("the follower waited %v, want %v", waits, c.waits)
			}
			if got := s.retries.Load(); got != int64(len(c.waits)) {
				t.Errorf("the follower counted %d busy retries, want %d", got, len(c.waits))
			}
		})
	}
	if got := busyWaits(0)[0]; got != time.Second {
		t.Errorf("with no retry_after the first wait is %v, want 1s", got)
	}
	if got := busyWaits(60_000)[0]; got != 2500*ms {
		t.Errorf("with a retry_after of a minute the first wait is %v, want 2.5s", got)
	}
}

// A read may answer 503 busy, retryable (R394, BAT-171): neither record nor
// want counts it a violation, and the report counts it as a busy read. A
// write's busy is no busy read. A busy read that is not retryable, and any
// other 5xx on a read, still fail the run.
func TestBusyReadIsNoViolation(t *testing.T) {
	reply := func(status int, code string, retryable bool) *client.Response {
		return &client.Response{Status: status, Body: []byte(`{"code":"` + code + `"}`),
			Problem: &problem.Problem{Status: status, Code: code, Retryable: retryable}}
	}
	for _, c := range []struct {
		name string
		op   string
		res  *client.Response
		busy int64
		bad  string // the first violation's start; "" for none
	}{
		{"a busy read", "ticket.get", reply(503, "busy", true), 1, ""},
		{"a busy write", "ticket.update", reply(503, "busy", true), 0, ""},
		{"a busy read that is not retryable", "ticket.get", reply(503, "busy", false), 0, "ticket.get: 503 busy"},
		{"an internal error on a read", "ticket.get", reply(500, "internal", false), 0, "ticket.get: 500 internal"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &soak{checks: map[string]int{}, outcomes: map[string]int{}, statuses: map[string]int{},
				specs: map[string]opSpec{"ticket.get": {errors: map[string]bool{}}, "ticket.update": {write: true, errors: map[string]bool{}}}}
			code := s.record(c.op, "first", c.res, nil)
			s.want(c.op, &slot{human: true, handle: "lead"}, code, c.res, "not_found")
			bad := s.unexpectedSnapshot()
			switch {
			case c.bad == "" && len(bad) > 0:
				t.Errorf("%s met %q; want nothing", c.op, bad)
			case c.bad != "" && (len(bad) == 0 || !strings.HasPrefix(bad[0], c.bad)):
				t.Errorf("%s met %q; want %q first", c.op, bad, c.bad)
			}
			if got := s.busyReads.Load(); got != c.busy {
				t.Errorf("%d busy reads counted, want %d", got, c.busy)
			}
		})
	}
}
