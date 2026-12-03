package core_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/spike/internal/core"
	"baton/spike/internal/store"
	"baton/spike/internal/testenv"
)

var ctx = context.Background()

// fx is one test's service on a fresh database, with two workspaces (PA = 1,
// PB = 2), a fake clock and hooks the test may set before it starts work.
type fx struct {
	t     *testing.T
	eng   store.Engine
	dsn   string
	s     *core.Service
	clock *core.FakeClock
	hooks *core.Hooks
	n     atomic.Int64
	setup string // a session token for set-up writes

	skipFinalVerify bool // the test broke the chain on purpose
}

func newFx(t *testing.T, eng store.Engine, mut ...func(*core.Config)) *fx {
	t.Helper()
	f := &fx{t: t, eng: eng, clock: core.NewFakeClock(core.SpikeEpoch), hooks: &core.Hooks{}}
	f.dsn = testenv.DSN(t, eng)
	cfg := core.Config{Engine: eng, DSN: f.dsn, Clock: f.clock, Hooks: f.hooks, LockTimeout: 5 * time.Second}
	for _, m := range mut {
		m(&cfg)
	}
	s, err := core.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	f.s = s
	t.Cleanup(func() {
		if !f.skipFinalVerify {
			f.verifyChains()
		}
		_, _, internal, _, _, errs := s.Stats.Snapshot()
		if internal != 0 {
			t.Errorf("%d internal errors (not refusals), first: %v", internal, errs[:min(3, len(errs))])
		}
		s.Stats.Read(func(st *core.Stats) {
			if st.BusyEarly != 0 {
				t.Errorf("%d busy refusals before the lock budget ran out, first: %v", st.BusyEarly, st.BusyEarlyErrors[:min(3, len(st.BusyEarlyErrors))])
			}
		})
		s.Close()
	})
	f.must(s.CreateWorkspace(ctx, 1, "PA"))
	f.must(s.CreateWorkspace(ctx, 2, "PB"))
	_, tok := f.agent("setup", "implementer")
	f.setup = f.session(tok, "implementer").SessionToken
	return f
}

func (f *fx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// agent adds an agent principal holding roles in both workspaces, and its
// first machine; it returns the machine's id and token.
func (f *fx) agent(handle string, roles ...string) (string, string) {
	f.t.Helper()
	_, err := f.s.AddPrincipal(ctx, handle, "agent")
	f.must(err)
	f.must(f.s.AddMember(ctx, 1, handle, roles...))
	f.must(f.s.AddMember(ctx, 2, handle, roles...))
	return f.machine(handle, "box-"+handle)
}

func (f *fx) machine(handle, host string) (string, string) {
	f.t.Helper()
	id, tok, err := f.s.EnrolMachine(ctx, handle, host)
	f.must(err)
	return id, tok
}

// session starts a session acting in role in both workspaces.
func (f *fx) session(machineToken, role string) *core.SessionStarted {
	f.t.Helper()
	st, err := f.s.StartSession(ctx, machineToken, map[string]string{"PA": role, "PB": role})
	f.must(err)
	return st
}

// ticket creates a ticket in PA through the set-up session.
func (f *fx) ticket() string { return f.ticketIn("PA") }

func (f *fx) ticketIn(ws string) string {
	f.t.Helper()
	r, err := f.s.CreateTicket(ctx, f.setup, ws, core.CreateTicketIn{Title: "a ticket", IdempotencyKey: fmt.Sprintf("setup:%d", f.n.Add(1))})
	f.must(err)
	var tc core.TicketCreated
	f.must(r.Decode(&tc))
	return tc.Ticket.ID
}

// code returns a refusal's code, "" for success, or "internal: ..." for any
// other error.
func code(err error) string {
	if err == nil {
		return ""
	}
	if p := core.AsProblem(err); p != nil {
		return p.Code
	}
	return "internal: " + err.Error()
}

func (f *fx) wantCode(err error, want string) *core.Problem {
	f.t.Helper()
	if got := code(err); got != want {
		f.t.Fatalf("got %q, want %q", got, want)
	}
	return core.AsProblem(err)
}

// count runs a COUNT(*) query on the reader.
func (f *fx) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	f.must(f.s.DB().R.QueryRowContext(ctx, query, args...).Scan(&n))
	return n
}

func (f *fx) events(typ, objectID string) int {
	return f.count("SELECT COUNT(*) FROM event WHERE type = ? AND object_id = ?", typ, objectID)
}

func (f *fx) activeClaims(ticket string) []core.Claim {
	f.t.Helper()
	cs, err := f.s.ClaimsWhere(ctx, "c.ticket_id = ? AND c.state = 'active' ORDER BY c.id", ticket)
	f.must(err)
	return cs
}

// verifyChains checks every stream: gap-free, linked, hashes and times.
func (f *fx) verifyChains() {
	f.t.Helper()
	v := core.NewVerifier()
	for _, ws := range []int64{0, 1, 2} {
		if err := v.Verify(ctx, f.s.DB().R, ws); err != nil {
			f.t.Errorf("chain: %v", err)
		}
	}
}

// liveClaimsOfEndedSessions counts active claims whose session has ended.
func (f *fx) liveClaimsOfEndedSessions() int {
	return f.count(`SELECT COUNT(*) FROM claim c JOIN session s ON s.id = c.session_id
		WHERE c.state = 'active' AND s.ended_at IS NOT NULL`)
}

// barrier releases n goroutines together.
type barrier struct {
	n    int
	mu   sync.Mutex
	in   int
	open chan struct{}
}

func newBarrier(n int) *barrier { return &barrier{n: n, open: make(chan struct{})} }

// wait blocks until n callers arrived, or fails after d.
func (b *barrier) wait(d time.Duration) bool {
	b.mu.Lock()
	b.in++
	if b.in == b.n {
		close(b.open)
	}
	b.mu.Unlock()
	select {
	case <-b.open:
		return true
	case <-time.After(d):
		return false
	}
}

// parallel runs fns at once and returns their errors in order.
func parallel(fns ...func() error) []error {
	errs := make([]error, len(fns))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

// sameResult reports whether two JSON responses are the same result, apart
// from the "replayed" flag a replay adds.
func sameResult(a, b []byte) bool {
	var ma, mb map[string]any
	if json.Unmarshal(a, &ma) != nil || json.Unmarshal(b, &mb) != nil {
		return false
	}
	delete(ma, "replayed")
	delete(mb, "replayed")
	return reflect.DeepEqual(ma, mb)
}

// replayed reports whether a JSON response carries "replayed": true.
func replayed(b []byte) bool {
	var m map[string]any
	return json.Unmarshal(b, &m) == nil && m["replayed"] == true
}

func codes(errs []error) string {
	var out []string
	for _, e := range errs {
		c := code(e)
		if c == "" {
			c = "ok"
		}
		out = append(out, c)
	}
	return strings.Join(out, ",")
}
