package workflow

import "testing"

// u builds a text from code points, so that the invisible characters these
// tests need are named by number in the source.
func u(rs ...rune) string { return string(rs) }

// TestBlankText: a required text is Blank when it shows nothing: white
// space of any kind (U+00A0, U+3000), or characters that render as nothing
// (U+200B, U+2060, U+FEFF, a variation selector, a Hangul filler, the blank
// Braille pattern); a visible character, in any script, fills it. A
// required summary field, a ticket text field and a reason use it. Guard:
// visible_text (the independent review of slice 2a: a hand-off or goal of
// U+200B passed the guards).
func TestBlankText(t *testing.T) {
	for _, s := range []string{"", " ", "\t\n", u(0xa0), u(0x3000), u(0x200b), u(0x2060, 0xfeff), u(' ', 0x200b, ' ', 0xa0),
		u(0xfe0f), u(0x3164), u(0x2800), u(0x202e, 0x200d)} {
		if !Blank(s) {
			t.Errorf("Blank(%q) = false; want true", s)
		}
		if SummaryFilled(map[string]string{"goal": s}, "summary.goal") || Filled(s) {
			t.Errorf("%q fills a required field", s)
		}
	}
	for _, s := range []string{"a", " a ", u(0x200b, 'x'), u(0x6f22), "-", u(0x1f600), "0"} {
		if Blank(s) {
			t.Errorf("Blank(%q) = true; want false", s)
		}
	}
	cfg := Basic()
	tk := ticketIn("backlog", nil)
	tk.Summary = map[string]string{"goal": u(0x200b)}
	if r := Evaluate(cfg, tk, Move{To: "ready"}, agent, Facts{}); r.Code != "required_fields_missing" {
		t.Errorf("a goal of U+200B into ready: %q; want required_fields_missing", r.Code)
	}
}

// TestVisibleText: what a reader sees of a summary text, for telling an
// edit of nothing: invisible characters, each line's trailing white space
// and the blank lines at either end are left out; line breaks, indentation
// and the spaces inside a line stay, since markdown renders them.
func TestVisibleText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{" ", ""},
		{u(0x200b), ""},
		{"Started. ", "Started."},
		{"Started." + u(0x200b), "Started."},
		{"\n\nStarted.\n\n", "Started."},
		{"- a\n- b", "- a\n- b"},
		{"- a - b", "- a - b"},
		{"a  b", "a  b"},
		{"    code", "    code"},
		{"a" + u(0xa0) + "\r\nb", "a\nb"},
	} {
		if got := VisibleText(c.in); got != c.want {
			t.Errorf("VisibleText(%q) = %q; want %q", c.in, got, c.want)
		}
	}
}
