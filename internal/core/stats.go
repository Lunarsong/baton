package core

import (
	"fmt"
	"sort"
	"sync"
	"time"
)

// Stats counts what the tests and the soak check: every internal error, and
// every busy given before the lock budget ran out, is a failure there.
type Stats struct {
	mu        sync.Mutex
	lockWaits []time.Duration

	Commits  int64
	Busy     int64
	TimedOut int64 // writes refused busy because the write time-out passed
	// BusyEarly counts busy refusals given before the lock budget ran out
	// and without the write time-out: outside appendix B's case for busy.
	BusyEarly       int64
	BusyEarlyErrors []string
	// BusyInternal samples the first internal problems the write time-out
	// made busy (a rule's statement it stopped, say), each "op: text",
	// since no answer carries their text.
	BusyInternal   []string
	ConnLost       int64 // writes refused busy because their connection was lost before COMMIT
	CommitUnknown  int64 // COMMIT itself failed: 500 outcome_unknown (also counted internal)
	Internal       int64
	InternalErrors []string
	// CancelledMidWrite counts commands whose caller's context ended while
	// they ran; with writes detached they still finish.
	CancelledMidWrite int64
	// Undeclared counts refusals whose code the operation's Errors does not
	// list; under test they count as internal errors too.
	Undeclared int64
}

func (st *Stats) addLockWait(d time.Duration) {
	st.mu.Lock()
	st.lockWaits = append(st.lockWaits, d)
	st.mu.Unlock()
}

func (st *Stats) add(f func(*Stats)) {
	st.mu.Lock()
	f(st)
	st.mu.Unlock()
}

// Read calls f with the counters, under their lock.
func (st *Stats) Read(f func(*Stats)) { st.add(f) }

// RecordInternal counts an internal error found outside Execute, such as a
// handler's panic the HTTP layer recovered.
func (st *Stats) RecordInternal(msg string) {
	st.add(func(st *Stats) {
		st.Internal++
		if len(st.InternalErrors) < 50 {
			st.InternalErrors = append(st.InternalErrors, msg)
		}
	})
}

// Failures returns what a test fails on: internal errors and early busy
// refusals, with their first messages.
func (st *Stats) Failures() (internal, busyEarly int64, msgs []string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	msgs = append(append([]string(nil), st.InternalErrors...), st.BusyEarlyErrors...)
	return st.Internal, st.BusyEarly, msgs
}

// LockWait summarises lock waits.
type LockWait struct {
	N                  int
	P50, P90, P99, Max time.Duration
}

func (l LockWait) String() string {
	return fmt.Sprintf("n=%d p50=%s p90=%s p99=%s max=%s", l.N, l.P50, l.P90, l.P99, l.Max)
}

// LockWaitCount returns how many lock waits have been measured.
func (st *Stats) LockWaitCount() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.lockWaits)
}

// LockWaitsFrom summarises the lock waits measured after the first i.
func (st *Stats) LockWaitsFrom(i int) LockWait {
	st.mu.Lock()
	w := append([]time.Duration(nil), st.lockWaits[min(i, len(st.lockWaits)):]...)
	st.mu.Unlock()
	if len(w) == 0 {
		return LockWait{}
	}
	sort.Slice(w, func(i, j int) bool { return w[i] < w[j] })
	pct := func(p float64) time.Duration { return w[int(p*float64(len(w)-1))] }
	return LockWait{N: len(w), P50: pct(0.50), P90: pct(0.90), P99: pct(0.99), Max: w[len(w)-1]}
}
