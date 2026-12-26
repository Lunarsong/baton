package notice

import (
	"strings"
	"testing"

	"baton/internal/api"
)

// TestLostLineFits: a lost ticket's line fits a reply's 200 bytes at the
// longest key and state names, with its command where that has room, else
// with where to read it; and how many more only where that fits too.
func TestLostLineFits(t *testing.T) {
	const at, budget = 1798761540000, 200
	key, state := "ABCDEFGHIJ-999999", strings.Repeat("s", 40)
	for _, c := range []struct {
		what string
		l    api.LostTicket
		call bool
	}{
		{"goes back", api.LostTicket{Ticket: "PA-7", State: "in-progress", Since: at, Until: at, BackTo: "ready"}, true},
		{"stays", api.LostTicket{Ticket: "PA-7", State: "in-progress", Since: at, Until: at}, true},
		{"returned", api.LostTicket{Ticket: "PA-7", State: "ready", Since: at, ReturnedAt: at, MoveTo: "in-progress", Version: 12}, true},
		{"goes back, long names", api.LostTicket{Ticket: key, State: state, Since: at, Until: at, BackTo: state}, true},
		{"stays, long names", api.LostTicket{Ticket: key, State: state, Since: at, Until: at}, false},
		{"returned, long names", api.LostTicket{Ticket: key, State: state, Since: at, ReturnedAt: at, MoveTo: state, Version: 1234}, false},
	} {
		for _, n := range []int{1, 12} {
			lost := make([]api.LostTicket, n)
			for i := range lost {
				lost[i] = c.l
			}
			text := lostText(lost, budget)
			if m := Member([]string{text}); m > budget || !strings.Contains(text, c.l.Words()) || strings.Contains(text, c.l.Take()) != c.call || !c.call && !strings.HasSuffix(text, "See baton needs") {
				t.Errorf("%s, %d lost: %d bytes, %q", c.what, n, m, text)
			}
		}
	}
}
