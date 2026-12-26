package clock

import (
	"sync"
	"time"
)

// Away is a time the server served nobody: it was stopped, or its computer
// slept. From is the last time it is known to have run before, To when it
// came back.
type Away struct{ From, To int64 }

const (
	// awayMin is the least step of the wall clock that counts as a sleep:
	// a shorter one is a clock set right, which keeps nobody away.
	awayMin = time.Minute
	// awayJoin is how soon after coming back the server has to be away
	// again for the two to be one: a computer that sleeps wakes for moments.
	awayJoin = time.Hour
)

// Uptime is when this server process was away: until its start, and in each
// sleep of its computer since. It is the process's own and is stored
// nowhere, so what an earlier process knew is lost. It is safe for
// concurrent use.
type Uptime struct {
	mu   sync.Mutex
	away []Away
	wall int64
	mono time.Time
}

// NewUptime is the uptime of a server that starts at start, on a store
// whose last command ran at last, 0 for none.
func NewUptime(last, start int64) *Uptime {
	return &Uptime{away: []Away{{From: last, To: start}}}
}

// Look reads both clocks: a wall clock that went on by awayMin more than
// the monotonic one, which stands still in a sleep, was away since the last
// look. The first look only sets the base.
func (u *Uptime) Look(wall int64, mono time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	from, step := u.wall, (wall-u.wall)-mono.Sub(u.mono).Milliseconds()
	first := u.mono.IsZero()
	u.wall, u.mono = wall, mono
	if first || step < awayMin.Milliseconds() {
		return
	}
	if last := &u.away[len(u.away)-1]; from < last.To+awayJoin.Milliseconds() {
		last.To = wall
		return
	}
	u.away = append(u.away, Away{From: from, To: wall})
}

// Away lists the times the server was away, oldest first. The first ends
// at the server's start.
func (u *Uptime) Away() []Away {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]Away(nil), u.away...)
}
