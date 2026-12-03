package identity

import (
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

// TestSessionStartNoticesFit: session.start's answer fits its 1 KB with its
// notices by cutting the acting roles first, then the notices from the
// end, counted (R200, CM3-G3). Fifty acting roles of 40 characters and
// two taken-over notices fit as one role and both notices; six notices
// keep what fits and count the rest.
func TestSessionStartNoticesFit(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	answer := func(notices int) *api.SessionStartOut {
		roles := map[string]string{}
		for i := 0; i < 50; i++ {
			roles[fmt.Sprintf("W%09d", i)] = x(40)
		}
		out := &api.SessionStartOut{SessionToken: "bst_" + x(60), EventSeq: 999999999,
			Session: api.SessionView{ID: "s_" + x(26), Actor: x(40), HostLabel: x(40), ActingRoles: roles}}
		for i := 0; i < notices; i++ {
			out.Notices = append(out.Notices, x(155))
		}
		return out
	}
	two := answer(2)
	fitSessionAnswer(two)
	n := core.EncodedLen(two)
	t.Logf("two notices: %d bytes, %d acting roles (count %d), %d notices", n, len(two.Session.ActingRoles), two.Session.ActingRolesCount, len(two.Notices))
	if n > core.AnswerBudget || len(two.Notices) != 2 || two.NoticesMore != 0 || len(two.Session.ActingRoles) >= 50 || two.Session.ActingRolesCount != 50 {
		t.Errorf("two notices: %d bytes, notices %d (+%d), acting roles %d of %d; want within %d, both notices kept and the roles cut first",
			n, len(two.Notices), two.NoticesMore, len(two.Session.ActingRoles), two.Session.ActingRolesCount, core.AnswerBudget)
	}
	six := answer(6)
	fitSessionAnswer(six)
	n = core.EncodedLen(six)
	t.Logf("six notices: %d bytes, %d notices kept, %d more", n, len(six.Notices), six.NoticesMore)
	if n > core.AnswerBudget || len(six.Notices) == 0 || len(six.Notices)+six.NoticesMore != 6 {
		t.Errorf("six notices: %d bytes, %d kept and %d counted; want within %d, at least one kept and all six accounted for",
			n, len(six.Notices), six.NoticesMore, core.AnswerBudget)
	}
}
