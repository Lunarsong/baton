package item

import (
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
)

// TestRowCutWithLongestKeys (R405): an item.list row of a step with the
// most it can carry, three tickets of the longest keys a workspace can
// have, a done step with no evidence, a long owner and the longest text
// and done_when, stays within RowBudget, still names its three tickets and
// its count, and keeps the start of its text.
func TestRowCutWithLongestKeys(t *testing.T) {
	long := "ABCDEFGHIJ-" + strings.Repeat("9", 18)
	made := []string{long[:len(long)-1] + "1", long[:len(long)-1] + "2", long[:len(long)-1] + "3", long[:len(long)-1] + "4"}
	text := strings.Repeat("Refunds return to the gift card they came from, ", 5)[:api.ItemTextMax]
	it := &item{ID: "i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Text: text, State: api.ItemDone, Owner: "role:" + strings.Repeat("r", 40),
		DoneWhen: strings.Repeat("d", api.ItemTextMax), Detail: "x", Position: api.ItemsOpenMax, Version: 99999}
	r := Row(it, made)
	if n := core.EncodedLen(r); n > RowBudget {
		t.Errorf("the row is %d bytes; want at most %d", n, RowBudget)
	}
	if !r.Truncated || r.DoneWhen != "" {
		t.Errorf("truncated %v, done_when %q; want the row marked truncated and done_when cut first", r.Truncated, r.DoneWhen)
	}
	if len(r.MadeTickets) != madeRowNamed || r.MadeCount != len(made) {
		t.Errorf("made_tickets %v, made_count %d; want the first %d of %d", r.MadeTickets, r.MadeCount, madeRowNamed, len(made))
	}
	const textFloor = 40
	if !strings.HasPrefix(text, strings.TrimSuffix(r.Text, "…")) || len(r.Text) < textFloor {
		t.Errorf("the text %q (%d bytes) is not the start of the step's text, at least %d bytes of it", r.Text, len(r.Text), textFloor)
	}
	t.Logf("the row: %d bytes, the text keeps %d bytes", core.EncodedLen(r), len(r.Text))
}
