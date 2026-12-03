package cli_test

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/cli"
)

// TestDescribeCutSession: session.start's answer, cut to 1 KB at the write
// limits, lists the acting roles of the first workspaces only, with
// acting_roles_count; the client says how many it left out rather than
// print the cut list as whole (slice 1 ruling R14). Guard cli_and_more.
func TestDescribeCutSession(t *testing.T) {
	s := api.SessionView{Actor: "impl-1", HostLabel: "box-a", ActingRoles: map[string]string{"PA": "implementer", "PB": "reviewer"},
		ActingRolesCount: 50, Truncated: true}
	got := cli.DescribeSession(s)
	if !strings.Contains(got, "acting as PA=implementer, PB=reviewer, and 48 more") {
		t.Errorf("describeSession: %q", got)
	}
	s.ActingRolesCount, s.Truncated = 0, false
	if got := cli.DescribeSession(s); strings.Contains(got, "more") {
		t.Errorf("describeSession of a whole session: %q", got)
	}
}
