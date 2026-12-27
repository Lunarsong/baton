package proposal

import (
	"testing"

	"baton/internal/api"
)

// TestWorkspaceLooksLike (BAT-4): a proposed workspace is compared with
// every other: a used key, a key that reads the same, the same name, and
// one character apart in keys of four characters or more. A name's
// characters that no reader sees, a joiner or a blank letter, don't count.
func TestWorkspaceLooksLike(t *testing.T) {
	all := []api.WorkspaceLike{{Key: "ATLAS", Name: "Atlas"}, {Key: "P8", Name: "Project 8"}, {Key: "PA", Name: "Project A"}}
	for _, c := range []struct{ key, name, want string }{
		{"PA", "Another", "used"},
		{"PB", "Project B", "P8"},
		{"ATLA5", "Maps", "ATLAS"},
		{"ATLS", "Maps", "ATLAS"},
		{"ATLASX", "Maps", "ATLAS"},
		{"BTLAS", "Maps", "ATLAS"},
		{"ATXXS", "Maps", ""},
		{"PC", "Project C", ""},
		{"PORT", " project  a ", "PA same name"},
		{"PORT", "Project\u200d A\u3164", "PA same name"},
	} {
		f, got := factsOf(c.key, c.name, all), ""
		switch {
		case f.KeyInUse:
			got = "used"
		case f.LooksLike != nil:
			got = f.LooksLike.Key
			if f.LooksLike.SameName {
				got += " same name"
			}
		}
		if got != c.want {
			t.Errorf("%s, %s: %q, want %q", c.key, c.name, got, c.want)
		}
	}
}
