package proposal

import (
	"testing"

	"baton/internal/api"
)

// TestItemLineNamesTheWords (BAT-65): an item proposal's line names the
// item by its words, cut to 40 characters, and by its id only when the
// ticket holds it no longer.
func TestItemLineNamesTheWords(t *testing.T) {
	owner := "coord-1"
	b := &api.ItemUpdateBody{Fields: &api.ItemUpdateFields{Owner: &owner}}
	cases := []struct{ words, want string }{
		{"Check the totals", `On PA-7's item "Check the totals", give it to coord-1`},
		{"Check the totals on every order that carries a gift card", `On PA-7's item "Check the totals on every order that ca…", give it to coord-1`},
		{"", `On PA-7's item i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y, give it to coord-1`},
	}
	for _, c := range cases {
		if got := itemLine("PA-7", "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", c.words, b); got != c.want {
			t.Errorf("itemLine(%q) = %q, want %q", c.words, got, c.want)
		}
	}
}
