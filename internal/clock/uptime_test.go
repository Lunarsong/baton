package clock

import (
	"slices"
	"testing"
	"time"
)

// TestUptime (BAT-282): a server is away until its start, and whenever the
// wall clock goes on by a minute or more while the monotonic one stands
// still. A clock set right by less, or back, keeps nobody away, and a sleep
// within an hour of coming back goes on the one before.
func TestUptime(t *testing.T) {
	const minute, hour, start = int64(60_000), int64(3600_000), int64(1_000 * 3600_000)
	u := NewUptime(start-hour, start)
	wall, mono := start, time.Now()
	pass := func(awake, asleep int64) {
		wall, mono = wall+awake+asleep, mono.Add(time.Duration(awake)*time.Millisecond)
		u.Look(wall, mono)
	}
	want := []Away{{start - hour, start}}
	for _, c := range []struct {
		what          string
		awake, asleep int64
		add, join     bool
	}{
		{"the first look, however late", hour, 5 * hour, false, false},
		{"two hours awake", 2 * hour, 0, false, false},
		{"a step of a second under a minute", 1000, minute - 1000, false, false},
		{"a clock set back", 1000, -3 * hour, false, false},
		{"a night", 1000, 8 * hour, true, false},
		{"awake for 59 minutes", 59 * minute, 0, false, false},
		{"a sleep of a minute then", 1000, minute, false, true},
		{"awake for an hour", hour, 0, false, false},
		{"a sleep after it", 1000, 2 * hour, true, false},
	} {
		from := wall
		pass(c.awake, c.asleep)
		if c.add {
			want = append(want, Away{from, wall})
		}
		if c.join {
			want[len(want)-1].To = wall
		}
		if got := u.Away(); !slices.Equal(got, want) {
			t.Fatalf("after %s: away %v, want %v", c.what, got, want)
		}
	}
}
