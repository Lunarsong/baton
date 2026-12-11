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

// TestItemLinePlainWords: an item proposal's line gives the item's words
// with no markdown marks, and leaves a mark that is the words' own.
func TestItemLinePlainWords(t *testing.T) {
	cases := []struct{ words, want string }{
		{"Ask, and **keep** them", "Ask, and keep them"},
		{"**Ask** **twice**, *now* or _never_", "Ask twice, now or never"},
		{"Run `make **all**`, ~~not~~ [the rest](https://example.com/a)", "Run make **all**, not the rest"},
		{"See ![the till](attachment:a_1) at\n- 2 * 3 * 4", "See the till at - 2 * 3 * 4"},
		{"Set snake_case_name to a_b", "Set snake_case_name to a_b"},
		{"__Read__ the 2*3*4 rule", "Read the 2*3*4 rule"},
	}
	for _, c := range cases {
		b := &api.ItemUpdateBody{Fields: &api.ItemUpdateFields{Text: &c.words, DoneWhen: &c.words}}
		want := `On PA-7's item "` + c.want + `", reword it to "` + c.want + `", say done means "` + c.want + `"`
		if got := itemLine("PA-7", "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", c.words, b); got != want {
			t.Errorf("itemLine(%q)\n got %s\nwant %s", c.words, got, want)
		}
	}
}
