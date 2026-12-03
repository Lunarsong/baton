package needs

import "testing"

// TestMentionLine (R417): a summary's or a step's mention row quotes the
// line that mentions the member, whatever the capitals the writer typed.
func TestMentionLine(t *testing.T) {
	text := "Totals agreed.\nOver to @Lead for the wording.\nThen ship."
	if got := mentionLine(text, "lead"); got != "Over to @Lead for the wording." {
		t.Fatalf("mentionLine = %q; want the line that mentions @Lead", got)
	}
}
