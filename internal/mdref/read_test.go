package mdref

import "testing"

// TestReadLength: markdown counts as a person reads it, in characters:
// emphasis, headings', lists' and quotes' marks and a link's destination
// are not read, a picture counts nothing (its alt text included), code is
// read whole, and a line break inside a paragraph is one space.
func TestReadLength(t *testing.T) {
	for _, c := range []struct {
		md   string
		want int
	}{
		{"Plain words.", 12},
		{"**What changes for you.** A grows.", 30},
		{"See [the plan](https://example.org/plans/gift-cards) first.", 19},
		{"Before ![The payment step today](attachment:at_01JB7K2FA0000000000000000A) after", 13},
		{"![A on a phone][a]\n\n[a]: attachment:at_01JB7K2FA0000000000000000A", 0},
		{"# Why now\n\n> Support asked twice.\n\n- one\n- two", 7 + 20 + 3 + 3},
		{"Run `go test` now.", 16},
		{"```\nab\ncd\n```", 6},
		{"two\nlines", 9},
		{"<https://example.org> and https://example.org", 19 + 5 + 19},
		{"Prix: 12 €, déjà vu.", 20},
		{"| a | b |\n|---|---|\n| c | d |", 4},
	} {
		if got := ReadLength(c.md); got != c.want {
			t.Errorf("ReadLength(%q) = %d, want %d", c.md, got, c.want)
		}
	}
}
