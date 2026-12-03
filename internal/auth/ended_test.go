package auth

import (
	"fmt"
	"strings"
	"testing"

	"baton/internal/core"
)

// TestEndedWayBackFits (R224): session_ended's fix names a session's roles
// within the refusal budget (appendix C2), for a session in the most
// workspaces session.start takes (50), each key and role at its longest; the
// roles left out are counted. Every reason's fix names baton session start.
func TestEndedWayBackFits(t *testing.T) {
	var flags []string
	for i := range 50 {
		flags = append(flags, fmt.Sprintf("--role W%09d=%s", i, strings.Repeat("r", 40)))
	}
	for _, reason := range []string{EndExpired, EndUnseen, EndEnded, EndRevoked, EndConnectionRevoked, EndTokenRevoked, EndActorDisabled, EndScopesNarrowed} {
		p := endedWayBack("s_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", reason, strings.Repeat("a", 40), false, flags)
		if n := core.RefusalSize(p); n > core.RefusalBudget {
			t.Errorf("%s: %d bytes; want at most %d", reason, n, core.RefusalBudget)
		}
		if !strings.Contains(p.Fix, "baton session start --role W000000000=") || !strings.Contains(p.Fix, "other workspaces (baton session show lists them)") {
			t.Errorf("%s: fix %q; want the first roles and the rest counted", reason, p.Fix)
		}
	}
	p := endedWayBack("s_1", EndExpired, "impl-1", false, flags[:2])
	if want := "Start a session in the roles it acted in: baton session start " + flags[0] + " " + flags[1] + "."; p.Fix != want {
		t.Errorf("two roles: fix %q; want %q", p.Fix, want)
	}
}
