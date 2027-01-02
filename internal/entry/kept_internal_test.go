package entry

import (
	"fmt"
	"testing"
)

// TestKeptListsBound (BAT-332): the outlines kept are at most max in all;
// the lists used longest ago go first, one longer than max is not kept, and
// one put again counts once.
func TestKeptListsBound(t *testing.T) {
	ks := &keptLists{max: 500}
	key := func(i int) keptKey { return keptKey{1, fmt.Sprint("t_", i)} }
	is := func(when string, n int, tickets ...int) {
		t.Helper()
		if ks.n != n || len(ks.of) != len(tickets) {
			t.Errorf("%s: %d outlines of %d tickets kept, want %d of %d", when, ks.n, len(ks.of), n, len(tickets))
		}
		for _, i := range tickets {
			if ks.of[key(i)] == nil {
				t.Errorf("%s: ticket %d's are not kept", when, i)
			}
		}
	}
	for i := range 2 {
		ks.put(key(i), 7, "", make([]*outline, 200))
	}
	ks.put(key(1), 8, "", make([]*outline, 210))
	is("two tickets", 410, 0, 1)
	ks.get(key(0))
	ks.put(key(2), 9, "", make([]*outline, 200))
	is("a third", 400, 0, 2)
	ks.put(key(3), 9, "", make([]*outline, 501))
	is("one over the bound", 400, 0, 2)
	ks.put(key(2), 10, "", make([]*outline, 501))
	is("one that grew over it", 200, 0)
}
