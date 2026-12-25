package decision

import (
	"testing"

	"baton/internal/api"
)

// TestOptionName (BAT-73): a refusal says an option by its key and label,
// the key once where the label says it too, as many labels do.
func TestOptionName(t *testing.T) {
	for _, c := range []struct{ key, label, want string }{
		{"B", "Guest page", "option B (Guest page)"},
		{"B", "B: Guest page", "option B (Guest page)"},
		{"B", "b:  Guest\npage", "option B (Guest page)"},
		{"B", "Option B: Guest page", "option B (Guest page)"},
		{"B", "Option B", "option B"},
		{"B", "B", "option B"},
		{"B", "", "option B"},
		{"A", "A guest page", "option A (A guest page)"},
		{"B", "Both: page and card", "option B (Both: page and card)"},
		{"yes", "Yes", "option yes"},
		{"B", "B: Gift card first, then the code, as the terms page", "option B (Gift card first, then the code, as the…)"},
	} {
		if got := optionName(api.DecisionOption{Key: c.key, Label: c.label}); got != c.want {
			t.Errorf("option %s, labelled %q: %q; want %q", c.key, c.label, got, c.want)
		}
	}
}
