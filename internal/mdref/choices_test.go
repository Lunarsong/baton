package mdref_test

import (
	"slices"
	"testing"

	"baton/internal/mdref"
)

// TestChoices (BAT-227): Choices finds the sentences of a question's body
// that offer a choice, as written: numbered options after the question, a
// choosing question after them, "A or B?" with a word that asks to choose
// (should, want, which, ...), "yes to all?" and "which do you prefer" in
// a question or after "tell me" or "let me know"; never "or not?", "A or
// B?" that asks for information, "which you prefer" in a statement,
// "either" after a list with no "or", a list of steps before a question that
// chooses nothing, a question the next sentence answers, or a choice in
// code, a quote or a web address.
func TestChoices(t *testing.T) {
	for _, c := range []struct{ name, markdown, want string }{
		{"numbered options", "Which rounding should the cart use?\n\n1. Per line\n2. Per cart", "Which rounding should the cart use?"},
		{"options, then which", "Two ways:\n1. Per line\n2. Per cart\n\nWhich one should I take?", "Which one should I take?"},
		{"A or B", "The totals are fixed. Should the receipt round per line or per cart?", "Should the receipt round per line or per cart?"},
		{"yes to all", "The cart, the receipt and the export are renamed. Yes to all?", "Yes to all?"},
		{"which do you prefer", "The receipt can show the line totals, the cart total, or both.\nWhich do you prefer?", "Which do you prefer?"},
		{"which you prefer, no question mark", "Tell me which layout you prefer.", "Tell me which layout you prefer."},
		{"open information", "Where does the export write its log?", ""},
		{"or not", "Did the nightly export finish or not?", ""},
		{"or, no choice cue", "Did the nightly export fail on sqlite or on postgres?", ""},
		{"before or after", "Was the outage before or after the 14:00 deploy?", ""},
		{"or, want", "Do you want the export to run nightly or hourly?", "Do you want the export to run nightly or hourly?"},
		{"or, would you like", "Would you like the totals per line or per cart?", "Would you like the totals per line or per cart?"},
		{"steps before a question", "Steps done:\n1. Rounded per line\n2. Updated the receipt\n\nWhere is the log?", ""},
		{"answered", "Per line or per cart? Neither: the invoice rounds once. Where is the log?", ""},
		{"code", "Does `round(a) or round(b)` still compile?", ""},
		{"quote", `Does the error read "retry or abort?" for you too?`, ""},
		{"address", "Is https://example.com/round-or-cart the page?", ""},
		{"which, no you", "The fix, which I prefer, rounds per line. Where is the log?", ""},
		{"let me know which you prefer", "Let me know which layout you prefer.", "Let me know which layout you prefer."},
		{"which you prefer, a statement", "I kept the layout which you said you prefer. Where is the log?", ""},
		{"either after steps", "Done:\n1. Rounded per line\n2. Updated the receipt\n\nCan either of you check the log?", ""},
		{"either or after options", "Two ways:\n1. Per line\n2. Per cart\n\nIs either of these fine, or do I keep both?", "Is either of these fine, or do I keep both?"},
	} {
		got := mdref.Choices(c.markdown)
		var want []string
		if c.want != "" {
			want = []string{c.want}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: Choices(%q) = %q; want %q", c.name, c.markdown, got, want)
		}
	}
}
