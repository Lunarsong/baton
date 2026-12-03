package ticket

import (
	"strings"
	"testing"

	"baton/internal/api"
)

// TestDuplicateOfFits: a duplicate's row and card carry duplicate_of at
// its widest, a 29-character key, and none of the members a merge leaves
// off them (its waits move, so no wait nor owed_by_me; its claim ends, so
// no holder, lease or claim flags). At the write limits, in Latin, the row
// keeps the 68 title characters a plain row keeps within RowBudget, and
// the card the 61 a card keeps within CardBudget, duplicate_of whole.
func TestDuplicateOfFits(t *testing.T) {
	x := func(n int) string { return strings.Repeat("x", n) }
	h40, into := x(40), "ABCDEFGHIJ-"+strings.Repeat("9", 18)
	r := api.TicketRow{Key: "ABCDEFGHIJ-999999", Title: x(200), Type: h40, State: h40, Priority: h40, Labels: []string{h40, h40, h40},
		Assignees: []string{h40, h40}, Version: 999999, UpdatedSeq: 999999999, DuplicateOf: into}
	fitRow(&r)
	if n := encodedLen(&r); n > RowBudget || len(r.Title) < 68 || r.DuplicateOf != into {
		t.Errorf("a duplicate's row at the write limits is %d bytes with %d title characters, duplicate_of %q; want at most %d, at least 68, %s",
			n, len(r.Title), r.DuplicateOf, RowBudget, into)
	}
	c := api.Card{Key: "ABCDEFGHIJ-999999", Title: x(200), Type: h40, Priority: h40, Labels: []string{h40, h40, h40}, Assignees: []string{h40, h40},
		Version: 999999, Behind: api.BehindItemsSettled, BehindBy: h40, FieldsMissing: true,
		Changed: api.Changed{At: 1791715443733, Seq: 999999999, By: api.Actor{Handle: h40, Kind: "agent", Credential: "connection_token", Role: h40,
			HostLabel: h40, HostLabelReported: true, Session: "s_" + strings.Repeat("0", 26)}},
		SummaryBehind: true, Arc: into, Paused: true, SelfReviewed: true, DuplicateOf: into}
	fitCard(&c)
	if n := encodedLen(&c); n > CardBudget || len(c.Title) < 61 || c.DuplicateOf != into {
		t.Errorf("a duplicate's card at the write limits is %d bytes with %d title characters, duplicate_of %q; want at most %d, at least 61, %s",
			n, len(c.Title), c.DuplicateOf, CardBudget, into)
	}
}
