package proposal

import (
	"encoding/json"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/workflow"
)

// TestCardKeepsItsChanges (BAT-298): over its budget, a config proposal's
// card leaves out its body before what it changes: a card with no change
// would read as changing nothing.
func TestCardKeepsItsChanges(t *testing.T) {
	out := &api.ProposalGetOut{Proposal: api.ProposalView{Key: "PA-P1", Operation: "config.change", Reason: strings.Repeat("\u8a9e", 1000),
		Body:    json.RawMessage(`"` + strings.Repeat("a", CardBodyBytes-100) + `"`),
		Changes: []workflow.Change{{Path: "moves.a->b.guards.human_only", Before: "true"}, {Path: "states.a.label", Before: "A", After: "B"}}}}
	fitCard(out)
	if p := out.Proposal; len(p.Changes) != 2 || p.Body != nil || !p.Truncated || p.Omitted == nil || p.Omitted.Changes != 0 || p.Omitted.BodyBytes == 0 {
		t.Errorf("the card has %d of 2 changes, a body %v, omitted %+v", len(p.Changes), p.Body != nil, p.Omitted)
	}
}
