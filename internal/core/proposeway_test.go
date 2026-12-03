package core

import (
	"strings"
	"testing"

	"baton/internal/problem"
)

// TestFitProposalKeepsCutRoles reaches fitProposal's last step, the call
// left out and named in words, on a refusal whose roles were cut first
// (RequireHumanOr's loop): the clause naming where the cut roles are whole
// survives it (R380).
func TestFitProposalKeepsCutRoles(t *testing.T) {
	roles := " config.get (GET /v1/workspaces/PA/config) lists every move's allowed_roles."
	p := problem.HumanOnly("ticket.transition is human-only in PA; "+strings.Repeat("x", RefusalBudget)+".", problem.WhoCan{})
	p.Fix = proposeFix + roles
	p.FixCall = &problem.FixCall{Method: "POST", Path: "/v1/workspaces/PA/proposals", Body: map[string]any{
		"operation": "ticket.transition", "body": map[string]any{"to": "wont_fix"}, "reason": ProposalReason}}
	fitProposal(p)
	if p.FixCall != nil {
		t.Fatalf("the call was kept past the budget: %+v", p.FixCall)
	}
	if !strings.HasPrefix(p.Fix, "File it as a proposal with proposal.create (POST /v1/workspaces/PA/proposals)") || !strings.HasSuffix(p.Fix, roles) {
		t.Errorf("the fix past the budget: %q; want the call in words, then where the cut roles are whole", p.Fix)
	}
}
