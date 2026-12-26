package clock

import (
	"slices"
	"sync"
	"time"
)

// Away is a time the server served nobody: it was stopped, or its computer
// slept. From is the last time it is known to have run before, To when it
// came back.
type Away struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

const (
	// awayMin is the least step of the wall clock that counts as a sleep:
	// a shorter one is a clock set right, which keeps nobody away.
	awayMin = time.Minute
	// awayJoin is how soon after coming back the server has to be away
	// again for the two to be one: a computer that sleeps wakes for moments.
	awayJoin = time.Hour
	// awayKept is how long a time away is kept: as long as a lapse is read
	// for its ticket. No more than 721 fit, each awayJoin after the last.
	awayKept = 30 * 24 * time.Hour
)

// Uptime is when the server was away: until this process's start, in each
// sleep of its computer since, and what its store holds of the processes
// before (app.StoredUptime). It is safe for concurrent use.
type Uptime struct {
	mu   sync.Mutex
	away []Away
	wall int64
	mono time.Time
}

// NewUptime is the uptime of a server that starts at start and is known to
// have run last at last, 0 for never; before are the times that it was away
// until then, oldest first. One that ends after start is from a clock that
// was wrong, and ends there.
func NewUptime(last, start int64, before ...Away) *Uptime {
	u := &Uptime{away: slices.Clone(before)}
	for i := range u.away {
		u.away[i].To = min(u.away[i].To, start)
	}
	u.add(Away{From: last, To: start})
	return u
}

// add takes a, the newest time away, which is one with the last when the
// server had come back from that within awayJoin.
func (u *Uptime) add(a Away) {
	if n := len(u.away); n > 0 && a.From < u.away[n-1].To+awayJoin.Milliseconds() {
		u.away[n-1].To = max(u.away[n-1].To, a.To)
	} else {
		u.away = append(u.away, a)
	}
	u.away = slices.DeleteFunc(u.away, func(old Away) bool { return old.To < a.To-awayKept.Milliseconds() })
}

// Look reads both clocks: a wall clock that went on by awayMin more than
// the monotonic one, which stands still in a sleep, was away since the last
// look, and Look says so. The first look only sets the base.
func (u *Uptime) Look(wall int64, mono time.Time) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	from, step := u.wall, (wall-u.wall)-mono.Sub(u.mono).Milliseconds()
	first := u.mono.IsZero()
	u.wall, u.mono = wall, mono
	if first || step < awayMin.Milliseconds() {
		return false
	}
	u.add(Away{From: from, To: wall})
	return true
}

// Away lists the times the server was away, oldest first.
func (u *Uptime) Away() []Away {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]Away(nil), u.away...)
}
