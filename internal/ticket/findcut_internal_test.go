package ticket

import (
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

// TestRefusalOneCandidateCut: twelve strong rows at the design's limits,
// in a letter JSON escapes, leave a refusal listing one candidate that is
// still over the envelope; its whys go, then its title is cut, until the
// refusal as sent is within it (R440). Guard dup_refusal_one_cut.
// Engine-agnostic.
func TestRefusalOneCandidateCut(t *testing.T) {
	why := strings.Repeat("<", 60)
	var strong []api.SimilarRow
	for i := 0; i < 12; i++ {
		strong = append(strong, api.SimilarRow{Key: fmt.Sprintf("ABCDEFGHIJ-%018d", 999999999999999988+i), Title: strings.Repeat("<", 200),
			State: strings.Repeat("s", 40), Type: strings.Repeat("y", 40), Score: 100, Why: []string{why, why, why}})
	}
	const asOf = int64(9007199254740991)
	_, cands := findRefusal(strong, asOf)
	b, err := FindRefusal(strong, asOf, true).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || len(b) > core.RefusalBudget {
		t.Fatalf("the refusal as sent is %d bytes listing %d; want at most %d listing one", len(b), len(cands), core.RefusalBudget)
	}
	if cd := cands[0]; len(cd.Why) == findWhys && cd.Title == cutEllipsis(strong[0].Title, findTitleMax) {
		t.Errorf("the one candidate kept its %d whys and its title whole", len(cd.Why))
	}
	t.Logf("the refusal as sent is %d bytes, its candidate %d whys and a title of %d characters", len(b), len(cands[0].Why), len([]rune(cands[0].Title)))
}
