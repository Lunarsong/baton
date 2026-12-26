package ticket

import (
	"math/rand/v2"
	"testing"
	"time"

	"baton/internal/clock"
	"baton/internal/workflow"
)

// TestQuietDueHolds (BAT-289): over any order of commands, sleeps, stops,
// crashes and starts that fail, the end of a quiet ticket's wait never goes
// back, stays once its person was asked, and is an hour or more after the
// server came back when it was not over before, for as long as its lapse is
// read (quietWindow). After a crash the server knows only of its last
// command, so a person may be asked again; what they answered is a command.
func TestQuietDueHolds(t *testing.T) {
	defer UseUptime(uptime.Load())
	const minute, hour, day = int64(60_000), int64(3600_000), 24 * int64(3600_000)
	type quiet struct {
		ended, due int64 // its claim's end, and Due as last read
		back       bool  // it goes back to ready, or was refused
		asked      bool
	}
	for seed := range uint64(1000) {
		r := rand.New(rand.NewPCG(seed, 289))
		h := []int{1, 4, 24, 168}[r.IntN(4)]
		cfg := &workflow.Config{Timings: &workflow.Timings{QuietHours: &h}}
		// The server's clocks, and what its store holds: the newest command,
		// when it last said that it ran, and whether it stopped then.
		wall, mono := 20_000*day, time.Now()
		newest, until, stopped := wall, wall, false
		up := clock.NewUptime(wall-hour, wall)
		up.Look(wall, mono)
		some := func(most int64) int64 { return 1 + r.Int64N([]int64{minute, hour, 5 * hour, most}[r.IntN(4)]) }
		start := func() { // as app.StoredUptime and Serve do
			last := max(newest, until)
			if stopped {
				last = until
			}
			up = clock.NewUptime(last, wall, up.Away()...)
			up.Look(wall, mono)
			until, stopped = wall, false
		}
		var tickets []*quiet
		var steps []string
		for range 80 {
			step := []string{"run", "run", "run", "command", "ticket", "sleep", "stop", "crash", "failed start"}[r.IntN(9)]
			steps = append(steps, step)
			from, away := wall, true
			switch step {
			case "run", "command", "ticket":
				d := some(3 * day)
				wall, mono, away = wall+d, mono.Add(time.Duration(d)*time.Millisecond), false
				up.Look(wall, mono)
				if step != "run" {
					newest = wall
				}
				if step == "ticket" {
					tickets = append(tickets, &quiet{ended: wall - r.Int64N(15*minute), back: r.IntN(2) == 0})
				}
			case "sleep":
				wall += minute + some(40*day)
				up.Look(wall, mono)
				until = wall
			case "stop", "failed start":
				until, stopped = wall, true
				wall += some(20 * day)
				if step == "failed start" { // its server.restart is a command
					newest = wall
					wall += some(20 * day)
				}
				start()
			case "crash":
				from = max(newest, until)
				wall += some(40 * day)
				start()
			}
			UseUptime(up)
			for _, q := range tickets {
				was, late := q.due, int64(0)
				if q.back {
					late = lateReturn
				}
				q.due = afterAway(cfg, q.ended+cfg.QuietMs(), q.back)
				over := was+late <= from
				if fault := func() string {
					switch {
					case was == 0 || q.ended < wall-quietWindow:
						return ""
					case q.due < was:
						return "went back"
					case q.asked && q.due != was && (step != "crash" || over):
						return "went on once its person was asked"
					case away && !over && q.due < wall+hour:
						return "is less than an hour after the server came back"
					}
					return ""
				}(); fault != "" {
					t.Fatalf("seed %d, %d quiet hours, after %q: the end of a ticket's wait %s: %v from now, it was %v", seed, h, steps, fault,
						time.Duration(q.due-wall)*time.Millisecond, time.Duration(was-wall)*time.Millisecond)
				}
				q.asked = wall >= q.due+late
			}
		}
	}
}
