package focus

import "testing"

// TestSinceStep (R279's G23): the walk back to the version that paused an
// arc, over change lines and over versions whose event carries the whole
// body; the newest version first.
func TestSinceStep(t *testing.T) {
	lines := func(v int64, l ...string) *pauseEvent { return &pauseEvent{version: v, changes: l} }
	whole := func(v int64, arcs ...string) *pauseEvent {
		e := &pauseEvent{version: v, whole: map[string]bool{}}
		for _, a := range arcs {
			e.whole[a] = true
		}
		return e
	}
	for _, c := range []struct {
		name  string
		walk  []*pauseEvent
		start bool // the walk reaches version 1
		want  int64
	}{
		{"paused by a change line", []*pauseEvent{lines(3, "PA-2: next #1 to now #1"), lines(2, "PA-1: next #1 to paused #1"), lines(1, "PA-1: later to next #1")}, false, 2},
		{"moved within Paused", []*pauseEvent{lines(3, "PA-1: paused #2 to paused #1"), lines(2, "PA-1: later to paused #2")}, false, 2},
		{"whole bodies", []*pauseEvent{whole(4, "PA-1"), whole(3, "PA-1", "PA-2"), whole(2), whole(1, "PA-1")}, false, 3},
		{"a whole body after a line from Paused", []*pauseEvent{lines(4, "PA-1: paused #2 to paused #1"), whole(3, "PA-1"), lines(2, "PA-2: later to now #1"), whole(1)}, false, 3},
		{"a change line before a whole body", []*pauseEvent{whole(3, "PA-1"), lines(2, "PA-1: now #1 to paused #1"), lines(1, "PA-1: later to now #1")}, false, 2},
		{"paused at version 1", []*pauseEvent{lines(2, "PA-2: later to next #1"), whole(1, "PA-1")}, true, 1},
		{"from Paused at version 1: none", []*pauseEvent{lines(1, "PA-1: paused #1 to paused #2")}, true, 0},
		{"not reached", []*pauseEvent{whole(9, "PA-1"), lines(8, "PA-2: later to next #1")}, false, 0},
	} {
		var s since
		for _, e := range c.walk {
			if s.step("PA-1", e); s.done {
				break
			}
		}
		if !s.done && c.start {
			s.found, s.done = s.cand, true
		}
		got := int64(0)
		if s.found != nil {
			got = s.found.version
		}
		if got != c.want {
			t.Errorf("%s: paused at version %d, want %d", c.name, got, c.want)
		}
	}
}
