package digest

import (
	"strings"
	"testing"
)

// TestFlowOfCountsTheRest: past the first workspace and two that differ
// from it, the rest are counted, one in the singular.
func TestFlowOfCountsTheRest(t *testing.T) {
	flows := [][2]string{{"PA", "Claim first."}, {"PB", "Move first."}, {"PC", "Ask first."}, {"PD", "Wait first."}, {"PE", "Plan first."}}
	for _, c := range []struct {
		n    int
		want string
	}{
		{4, "\n1 more workspace moves tickets differently: see its workflow with config.get."},
		{5, "\n2 more workspaces move tickets differently: see their workflow with config.get."},
	} {
		if got := flowOf(flows[:c.n]); !strings.HasSuffix(got, c.want) {
			t.Errorf("flowOf of %d workspaces: %q; want it to end %q", c.n, got, c.want)
		}
	}
}
