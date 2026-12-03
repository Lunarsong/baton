package claim_test

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

// TestClaimAcknowledgementSizes: a claim command's acknowledgement and
// review.submit's stay within api.ClaimAckBudget at their largest values
// (R200, CM3-G4, CM3-G8): claim.take's, a takeover's with the previous
// claim's id, a re-claim's, and a review with 20 findings; versions at six
// digits, as the size tests write them, and an 18-digit sequence.
func TestClaimAcknowledgementSizes(t *testing.T) {
	id := "c_" + strings.Repeat("Z", 26)
	const big, version = 999999999999999999, 999999
	take := api.ClaimOut{Claim: id, Version: version, ExpiresAt: 9999999999999, EventSeq: big, Ticket: version}
	takeover := take
	takeover.Previous = id
	again := take
	again.Unchanged = true
	review := api.ReviewSubmitOut{Entry: "e_" + strings.Repeat("Z", 26), FindingsCount: 20, EventSeq: big}
	for _, c := range []struct {
		name string
		v    any
	}{{"claim.take", take}, {"claim.takeover", takeover}, {"a re-claim", again}, {"review.submit", review}} {
		n := core.EncodedLen(c.v)
		t.Logf("%s: %d bytes", c.name, n)
		if n > api.ClaimAckBudget {
			t.Errorf("%s's acknowledgement is %d bytes; the budget is %d", c.name, n, api.ClaimAckBudget)
		}
	}
}
