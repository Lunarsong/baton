package auth

import (
	"net/netip"
	"sync"
	"time"

	"baton/internal/guard"
)

// Enrolment requests (follow-up plan, section 2 and ruling 3): a host
// asks to be let in as a new connection, with no credential, and a human
// approves it on the web, as a TV is signed in to an account (RFC 8628).
// These are the request's fixed numbers and the in-memory limits that
// keep a flood of requests and polls off the write path. Like the other
// throttles, their state is in memory, which is enough with one server per
// database (I22).
const (
	// RequestLife is how long a request stays open, by the server's clock.
	RequestLife = 10 * time.Minute
	// PickupGrace is how long after its approval a request's code may be
	// exchanged for the connection token when the request would expire
	// sooner: the pickup's deadline is the later of the two.
	PickupGrace = 2 * time.Minute
	// PollInterval is the interval a client polls enrolment.status at, and
	// PollSlowDown what an early poll adds to it (RFC 8628's slow_down).
	PollInterval = 5 * time.Second
	PollSlowDown = 5 * time.Second
	// RequestsPerWindow requests per RequestWindow are admitted from one
	// address prefix; PendingPerPrefix of them may be pending at once,
	// and PendingInAll from every address together.
	RequestsPerWindow = 5
	RequestWindow     = 10 * time.Minute
	PendingPerPrefix  = 3
	PendingInAll      = 50
	// PendingReserved of PendingInAll are kept for requests from an
	// address seen before, so a flood from unseen addresses cannot fill
	// the cap against every legitimate device (finding r-10).
	PendingReserved = 10
	// After CodeMisses user codes or request ids that name no request a
	// web session can see, the session is backed off.
	CodeMisses = 10
)

var (
	guardRequestThrottle = guard.Declare("request_throttle",
		"enrolment.request admits any number of requests from one address prefix, instead of 5 per 10 minutes")
	guardThrottle48 = guard.Declare("throttle_48",
		"enrolment requests are throttled per IPv6 /64, so one client rotates through the /64s of its /48 past every limit")
	guardPollInterval = guard.Declare("poll_interval",
		"enrolment.status answers polls of a request at any rate, instead of once per interval, slowing down an early one")
)

// PrefixKey is the address prefix an enrolment request counts against:
// the /24 of an IPv4 address or the /64 of an IPv6 one, as the subnet
// binding compares them (appendix A3), so one client cannot rotate through
// the addresses next to its own. An IPv4-mapped address counts as IPv4.
func PrefixKey(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	a = a.Unmap()
	bits := 64
	if a.Is4() {
		bits = 24
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return a.String()
	}
	return p.String()
}

// RequestKey is the network an enrolment request's throttles count it
// against (finding r-10): the /24 of an IPv4 address, as PrefixKey, but
// the /48 of an IPv6 one, which one client commonly holds whole, so that it
// cannot rotate through its 65,536 /64s.
func RequestKey(a netip.Addr) string {
	if !a.IsValid() {
		return ""
	}
	a = a.Unmap()
	bits := 48
	if a.Is4() || guardThrottle48.Off() {
		return PrefixKey(a)
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return a.String()
	}
	return p.String()
}

// SamePrefix reports whether two stored addresses share a PrefixKey.
func SamePrefix(x, y string) bool {
	ax, err1 := netip.ParseAddr(x)
	ay, err2 := netip.ParseAddr(y)
	return err1 == nil && err2 == nil && PrefixKey(ax) == PrefixKey(ay)
}

// Window admits at most Max events per key within Span, a sliding window:
// enrolment.request's 5 requests per 10 minutes per address prefix. It
// counts the events it admitted, never the ones it refused, so a flood
// that keeps being refused does not extend its own wait; an event given
// back (Give) stops counting.
type Window struct {
	Max  int
	Span time.Duration

	mu sync.Mutex
	m  map[string][]int64
}

// NewRequestWindow returns enrolment.request's window.
func NewRequestWindow() *Window {
	return &Window{Max: RequestsPerWindow, Span: RequestWindow, m: map[string][]int64{}}
}

// Take admits an event for key at now and returns 0, or refuses it and
// returns how many milliseconds key must wait until the oldest event it
// holds leaves the window.
func (w *Window) Take(key string, now int64) int64 {
	if guardRequestThrottle.Off() {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.m) > 50000 {
		w.prune(now)
	}
	span := w.Span.Milliseconds()
	kept := w.m[key][:0]
	for _, at := range w.m[key] {
		if now-at < span {
			kept = append(kept, at)
		}
	}
	if len(kept) >= w.Max {
		w.m[key] = kept
		return kept[0] + span - now
	}
	w.m[key] = append(kept, now)
	return 0
}

// Give gives back the place key took for an event at or near at: an
// enrolment request approved or denied no longer counts against its
// address (BAT-14, R198). The window holds no record of which event was
// which, so it drops the one taken nearest at; a key with none left in
// the window gives nothing.
func (w *Window) Give(key string, at int64) {
	if guardRequestThrottle.Off() {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ats := w.m[key]
	if len(ats) == 0 {
		return
	}
	near := 0
	for i, x := range ats {
		if distance(x, at) < distance(ats[near], at) {
			near = i
		}
	}
	w.m[key] = append(ats[:near], ats[near+1:]...)
}

func distance(x, y int64) int64 {
	if x < y {
		return y - x
	}
	return x - y
}

func (w *Window) prune(now int64) {
	span := w.Span.Milliseconds()
	for k, ats := range w.m {
		if len(ats) == 0 || now-ats[len(ats)-1] >= span {
			delete(w.m, k)
		}
	}
}

// Polls holds when each enrolment request's code may next poll, and at
// what interval (RFC 8628, section 3.5): a poll before its time is
// refused, and the interval grows by PollSlowDown for it and every later
// poll.
type Polls struct {
	mu sync.Mutex
	m  map[string]*pollState
}

type pollState struct {
	next     int64 // no poll before this time (UTC ms)
	interval time.Duration
}

// NewPolls returns an empty tracker.
func NewPolls() *Polls { return &Polls{m: map[string]*pollState{}} }

// Poll records a poll of the request whose code is credential at now. It
// returns the interval to tell the client, and 0, or, for an early poll,
// how many milliseconds the client must still wait at the new interval.
func (p *Polls) Poll(credential string, now int64) (interval time.Duration, wait int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.m) > 50000 {
		for k, s := range p.m {
			if now-s.next > RequestLife.Milliseconds() {
				delete(p.m, k)
			}
		}
	}
	s, ok := p.m[credential]
	if !ok {
		s = &pollState{interval: PollInterval}
		p.m[credential] = s
	}
	if now < s.next && !guardPollInterval.Off() {
		s.interval += PollSlowDown
		s.next = now + s.interval.Milliseconds()
		return s.interval, s.interval.Milliseconds()
	}
	s.next = now + s.interval.Milliseconds()
	return s.interval, 0
}

// Forget drops a request's poll state once its code is spent.
func (p *Polls) Forget(credential string) {
	p.mu.Lock()
	delete(p.m, credential)
	p.mu.Unlock()
}

// NewMisses returns the back-off for user codes and request ids that name
// no request a web session can see: after CodeMisses misses the session
// waits 1 s, doubling with each further miss to 15 minutes.
func NewMisses() *Throttle {
	t := NewThrottle()
	t.Free = CodeMisses - 1
	return t
}
