package proposal

import "testing"

// TestArcsChanged (R279's A-F4): a connection proposal gives, changes or
// removes an arcs level when the level its scopes hold moves, and then an
// operator's reach does not approve it. Scopes that move around an
// unchanged level do not.
func TestArcsChanged(t *testing.T) {
	for _, c := range []struct {
		was, now []string
		want     bool
	}{
		{nil, []string{"read", "write"}, false},
		{nil, []string{"read", "arcs_propose"}, true},
		{[]string{"read", "arcs"}, []string{"read", "write", "arcs"}, false},
		{[]string{"read", "arcs"}, []string{"read", "arcs_approve"}, true},
		{[]string{"read", "arcs_approve"}, []string{"read"}, true},
		{[]string{"read"}, []string{"read", "propose"}, false},
	} {
		if got := arcsChanged(c.was, c.now); got != c.want {
			t.Errorf("%v to %v: arcsChanged %v, want %v", c.was, c.now, got, c.want)
		}
	}
}
