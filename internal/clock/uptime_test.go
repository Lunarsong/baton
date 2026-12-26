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

// TestUptimeKept (BAT-289): a start goes on from the times away that the
// ones before it knew: within an hour of coming back it is one with the
// last, those of 30 days are kept, and 200 at most.
func TestUptimeKept(t *testing.T) {
	const minute, hour, start = int64(60_000), int64(3600_000), int64(10_000 * 3600_000)
	const day = 24 * hour
	old := Away{start - 5*day, start - 4*day}
	for _, c := range []struct {
		what   string
		last   int64
		before []Away
		want   []Away
	}{
		{"the first start", 0, nil, []Away{{0, start}}},
		{"long after coming back", start - minute, []Away{old}, []Away{old, {start - minute, start}}},
		{"an hour after coming back", old.To + hour, []Away{old}, []Away{old, {old.To + hour, start}}},
		{"within the hour", old.To + hour - 1, []Away{old}, []Away{{old.From, start}}},
		{"no command since it came back", old.From, []Away{old}, []Away{{old.From, start}}},
		{"30 days", start - minute, []Away{{start - 32*day, start - 31*day}, {start - 31*day, start - 30*day}},
			[]Away{{start - 31*day, start - 30*day}, {start - minute, start}}},
	} {
		if got := NewUptime(c.last, start, c.before...).Away(); !slices.Equal(got, c.want) {
			t.Errorf("%s: away %v, want %v", c.what, got, c.want)
		}
	}
	var many []Away
	for i := int64(300); i > 0; i-- {
		many = append(many, Away{start - i*2*hour, start - i*2*hour + minute})
	}
	got := NewUptime(start-minute, start, many...).Away()
	if len(got) != awayMost || got[0] != many[101] || got[awayMost-1] != (Away{start - minute, start}) {
		t.Errorf("of 301 times, %d are kept, from %v to %v", len(got), got[0], got[len(got)-1])
	}
}
