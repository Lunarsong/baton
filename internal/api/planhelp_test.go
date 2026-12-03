package api_test

import (
	"strings"
	"testing"

	"baton/internal/api"
)

// TestPlanStepHelp (R408): item.add's and ticket.create's help say the
// plain test, carry one example pair, and name item.update's
// fields.position and item.list's state=all.
func TestPlanStepHelp(t *testing.T) {
	want := []string{
		"If it is one pull request, it is a ticket under a step.",
		`Too low: the step "Cache each balance for 30 seconds"`,
		`At the right level: the step "Receipts and order emails say what the gift card paid"`,
		"fields.position", "state=all",
	}
	found := 0
	for _, s := range api.Specs() {
		if s.Name != "item.add" && s.Name != "ticket.create" {
			continue
		}
		found++
		for _, w := range want {
			if !strings.Contains(s.Summary, w) {
				t.Errorf("%s's help does not say %q", s.Name, w)
			}
		}
	}
	if found != 2 {
		t.Fatalf("found %d of item.add and ticket.create", found)
	}
}
