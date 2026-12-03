package assign

import (
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/api"
)

// TestCreateQueryCutsWholeRunes: a create's text past 4096 bytes is cut at
// a rune's start, so a multi-byte character across the boundary goes whole
// and the text the ranking reads stays valid UTF-8.
func TestCreateQueryCutsWholeRunes(t *testing.T) {
	title := strings.Repeat("x", 4095) + "漢" + "tail"
	q := createQuery(&api.TicketCreateBody{Title: title})
	if !utf8.ValidString(q.Text) || q.Text != strings.Repeat("x", 4095) {
		t.Fatalf("the text is %d bytes, valid UTF-8 %v, ending %q; want the 4095 bytes before 漢", len(q.Text), utf8.ValidString(q.Text),
			q.Text[len(q.Text)-3:])
	}
}
