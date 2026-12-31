package core_test

import (
	"testing"

	"baton/internal/core"
)

// TestReadsAs: what a person takes for the same handle reads the same, and
// handles that number agents, or name them by a letter, do not.
func TestReadsAs(t *testing.T) {
	for _, same := range [][]string{
		{"rev-13", "rev-l3", "rev-i3", "Rev-I3", "rev13", "rev_13", "rev.13", "r.e-v_13"},
		{"bot-0", "bot-o", "b0t-0", "BOT.O"},
		{"lead", "1ead", "iead"},
	} {
		for _, h := range same[1:] {
			if core.ReadsAs(h) != core.ReadsAs(same[0]) {
				t.Errorf("%s and %s read as %q and %q, want the same", same[0], h, core.ReadsAs(same[0]), core.ReadsAs(h))
			}
		}
	}
	other := []string{"impl-1", "impl-2", "impl-11", "impl-3", "impl-e", "impl-4", "impl-a", "impl-5", "impl-s", "imp-1", "dev-1"}
	seen := map[string]string{}
	for _, h := range other {
		if was, ok := seen[core.ReadsAs(h)]; ok {
			t.Errorf("%s reads as %s", h, was)
		}
		seen[core.ReadsAs(h)] = h
	}
}

// TestReadsSame: a dot between two digits counts, so 1.0 and 10 are two
// names; a letter that looks like a digit, another separator or a dot
// anywhere else still leaves two handles to be taken for one another.
func TestReadsSame(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"build-1.0", "build-10", false},
		{"build1.0", "build-10", false},
		{"build-1.10", "build-11.0", false},
		{"build-1.0.0", "build-10.0", false},
		{"build-1.0", "build_1.0", true},
		{"build-1.0", "build-l.0", true},
		{"build-1.0", "build-1.o", true},
		{"build-1.0", "build-l0", true},
		{"build-1.0", "build-1-0", true},
		{"build-10", "build-1-0", true},
		{"build-10", "build-1..0", true},
		{"build.10", "build-10", true},
		{"rev-13", "rev-l3", true},
		{"api.local", "api-local", true},
		{"build-1.0", "build-1.1", false},
	} {
		if core.ReadsSame(c.a, c.b) != c.same || core.ReadsSame(c.b, c.a) != c.same {
			t.Errorf("%s and %s read the same: want %v", c.a, c.b, c.same)
		}
	}
}
