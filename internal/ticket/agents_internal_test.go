package ticket

import (
	"strings"
	"testing"

	"baton/internal/api"
)

// TestAgentRowAtLimits: an Agents strip row at the write limits, its
// handle and host label at 40 characters and its counts past 999, reads
// "999+" and fits api.AgentRowBudget (R200, CM3-G2), in Latin and in a
// six-byte escape.
func TestAgentRowAtLimits(t *testing.T) {
	if got := api.CountText(1000); got != "999+" {
		t.Errorf("CountText(1000) = %q; want 999+", got)
	}
	if got := api.CountText(999); got != "999" {
		t.Errorf("CountText(999) = %q; want 999", got)
	}
	for _, name := range []string{strings.Repeat("x", 40), strings.Repeat("\u0001", 40)} {
		a := api.BoardAgent{Actor: name, HostLabel: name, Claims: api.CountText(10000), Limit: api.CountText(10000), LastSeenAt: 1791715443733}
		before := encodedLen(&a)
		fitAgent(&a)
		n := encodedLen(&a)
		t.Logf("an agents row of %d bytes: %d after the cut; actor %d bytes, host label %d", before, n, len(a.Actor), len(a.HostLabel))
		if n > api.AgentRowBudget || !a.Truncated || a.Actor == "" || a.Claims != "999+" {
			t.Errorf("an agents row at the limits: %d bytes, truncated %v, actor %q, claims %q; want within %d, cut, the actor kept, 999+",
				n, a.Truncated, a.Actor, a.Claims, api.AgentRowBudget)
		}
	}
	short := api.BoardAgent{Actor: "impl-1", HostLabel: "box-b", Claims: "2", Limit: "2", LastSeenAt: 1791715443733}
	fitAgent(&short)
	if short.Truncated {
		t.Errorf("a short agents row was cut: %+v", short)
	}
}
