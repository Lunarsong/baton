package core

import (
	"fmt"
	"strings"
	"testing"
)

// TestNotInSessionFits (R224): workspace_not_in_session fits the refusal
// budget (appendix C2) at the limits: a 40-character handle, a session in
// 1, 5 and 49 workspaces of 10-character keys with 40-character roles, and
// the workspace to add with 20 role labels of 40. The ROLE note goes first,
// then the session's other --role flags, counted; past those, the detail's
// names, counted. The workspace to add and its own --role always stay, and
// session_workspaces lists every workspace the session acts in.
func TestNotInSessionFits(t *testing.T) {
	handle, key := strings.Repeat("a", 40), "ZZZZZZZZZZ"
	var acts, flags, labels []string
	for i := range 49 {
		k := fmt.Sprintf("K%09d", i)
		acts, flags = append(acts, k), append(flags, "--role "+k+"="+strings.Repeat("r", 40))
	}
	for i := range 20 {
		labels = append(labels, fmt.Sprintf("%02d", i)+strings.Repeat("l", 38))
	}
	note := " (ROLE: one of " + strings.Join(labels, ", ") + ")"
	for _, c := range []struct {
		n                   int
		note, cut, detailed bool
	}{
		{n: 1, note: true, detailed: true},
		{n: 5, detailed: true},
		{n: 49, cut: true},
	} {
		p := notInSession(handle, "agent", acts[:c.n], flags[:c.n], key, "ROLE", note)
		if size := refusalSize(p); size > RefusalBudget {
			t.Errorf("%d workspaces: %d bytes; want at most %d", c.n, size, RefusalBudget)
		}
		if want := "Start a session that also acts in " + key + ": baton session start --replace "; !strings.HasPrefix(p.Fix, want) || !strings.Contains(p.Fix, "--role "+key+"=ROLE") {
			t.Errorf("%d workspaces: fix %q; want the start with --role %s=ROLE", c.n, p.Fix, key)
		}
		if strings.Contains(p.Fix, "(ROLE: one of ") != c.note {
			t.Errorf("%d workspaces: fix %q; want the note %v", c.n, p.Fix, c.note)
		}
		counted := fmt.Sprintf(" and a --role for each of this session's %d other workspaces (baton session show lists them)", c.n)
		if strings.Contains(p.Fix, counted) != c.cut || !c.cut && !strings.Contains(p.Fix, strings.Join(flags[:c.n], " ")+" --role "+key+"=ROLE") {
			t.Errorf("%d workspaces: fix %q; want the session's flags cut %v, counted", c.n, p.Fix, c.cut)
		}
		if strings.Contains(p.Detail, strings.Join(acts[:c.n], ", ")+", not in "+key) != c.detailed || !strings.HasPrefix(p.Detail, handle+"'s session acts in ") {
			t.Errorf("%d workspaces: detail %q; want every name %v", c.n, p.Detail, c.detailed)
		}
		if c.cut && !strings.Contains(p.Detail, "other workspaces, not in "+key+".") {
			t.Errorf("%d workspaces: detail %q; want the names left out counted", c.n, p.Detail)
		}
		if got, _ := p.Extra["session_workspaces"].([]string); len(got) != c.n {
			t.Errorf("%d workspaces: session_workspaces %v; want all %d", c.n, p.Extra["session_workspaces"], c.n)
		}
	}
	p := notInSession("impl-1", "agent", []string{"PA"}, []string{"--role PA=implementer"}, "PB", "implementer", "")
	if want := "Start a session that also acts in PB: baton session start --replace --role PA=implementer --role PB=implementer."; p.Fix != want || p.Detail != "impl-1's session acts in PA, not in PB." {
		t.Errorf("one workspace: %q, %q; want %q", p.Detail, p.Fix, want)
	}
}
