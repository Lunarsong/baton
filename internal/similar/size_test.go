package similar_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/ticket"
)

// TestGoldenSizesFind (find-step plan, section 8; appendix B): the find
// step's ticket.similar, related_open and possible_duplicate built at
// their write limits, as the contract states them. A row's fixed members
// leave room within core.RowBudget for the title and whys the row's
// fitter cuts, and a page of 20 rows at that budget fits core.PageBudget;
// related_open at its limits fits its 512 bytes; the refusal as sent, of
// twelve strong rows at their limits, fits core.RefusalBudget, listing as
// many as fit and at least one; and a ticket's signals in view=current,
// at their limits, fit ticket.SignalsCurrentMax.
// Engine-agnostic. Guard similar_fit.
func TestGoldenSizesFind(t *testing.T) {
	const seq = 999999999999999999
	key := "ABCDEFGHIJ-" + strings.Repeat("9", 18)
	h40 := strings.Repeat("h", 40)
	size := func(v any) int {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return len(b)
	}

	// A row's fixed members at their limits: a 29-character key, 40-
	// character state and type names, the longest kind and category, and
	// a judgement naming a 40-character handle.
	row := api.SimilarRow{Key: key, State: h40, Type: h40, Kind: api.SimilarKindDesign, Score: 100, ClosedAs: "closed",
		Judged: "dismissed, " + h40}
	fixed := size(row)
	room := core.RowBudget - fixed - len(`,"why":[""]`)
	if room < 40 {
		t.Errorf("a row's fixed members take %d of %d bytes, leaving %d for its title and whys", fixed, core.RowBudget, room)
	}
	t.Logf("ticket.similar row: fixed members %d bytes, %d left for the title and the whys", fixed, room)
	row.Title = strings.Repeat("t", room)
	row.Why = []string{""}
	if n := size(row); n != core.RowBudget {
		t.Fatalf("the fitted row is %d bytes, want %d", n, core.RowBudget)
	}
	page := api.TicketSimilarOut{AsOfSeq: seq}
	for i := 0; i < 20; i++ {
		page.Rows = append(page.Rows, row)
	}
	if n := size(page); n > core.PageBudget {
		t.Errorf("a page of 20 rows at %d bytes is %d bytes, over %d", core.RowBudget, n, core.PageBudget)
	} else {
		t.Logf("ticket.similar page of 20 rows at the row budget: %d bytes", n)
	}

	// related_open: three rows of a key, a 48-byte title and a 32-byte
	// why, the count of the rest (at most 197 of the 200 scored) and the
	// call that lists them.
	var rows []api.RelatedRow
	for i := 0; i < 200; i++ {
		rows = append(rows, api.RelatedRow{Key: key, Title: strings.Repeat("t", 48), Why: strings.Repeat("w", 32)})
	}
	related := api.RelatedOpenOf(key, rows)
	if n := size(related); n > 512 || len(related.Rows) != api.RelatedOpenRows || related.More != 197 {
		t.Errorf("related_open is %d bytes with %d rows and %d more; want at most 512 with %d", n, len(related.Rows), related.More, api.RelatedOpenRows)
	} else {
		t.Logf("related_open: %d bytes, %d with its member's name", n, n+len(`,"related_open":`))
	}

	// possible_duplicate as sent (section 8: 1.5 KB, five candidates, then
	// omitted and a fix): twelve strong rows of a 200-character title,
	// three whys of 60 and 40-character state and type names, with the
	// sentence a missing because adds, in letters of one byte, of three,
	// and of one that JSON escapes.
	for _, s := range []struct{ name, letter string }{{"plain", "t"}, {"wide", "漢"}, {"escaped", "<"}} {
		var strong []api.SimilarRow
		for i := 0; i < 12; i++ {
			why := strings.Repeat(s.letter, 60)
			strong = append(strong, api.SimilarRow{Key: fmt.Sprintf("ABCDEFGHIJ-%018d", 999999999999999988+i), Title: strings.Repeat(s.letter, 200),
				State: h40, Type: h40, Score: 100, Why: []string{why, why, why}})
		}
		b, err := ticket.FindRefusal(strong, seq, true).MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var sent struct {
			Candidates []json.RawMessage `json:"candidates"`
			Omitted    struct {
				Candidates int `json:"candidates"`
			} `json:"omitted"`
		}
		if err := json.Unmarshal(b, &sent); err != nil {
			t.Fatal(err)
		}
		listed := len(sent.Candidates)
		if len(b) > core.RefusalBudget || listed < 1 || listed+sent.Omitted.Candidates != 12 {
			t.Errorf("%s: the refusal as sent is %d bytes, listing %d and omitting %d; want at most %d, listing at least one",
				s.name, len(b), listed, sent.Omitted.Candidates, core.RefusalBudget)
		} else {
			t.Logf("%s: the refusal as sent is %d bytes, listing %d", s.name, len(b), listed)
		}
	}

	// signals in ticket.get's view=current (section 8: 400 bytes, the
	// fingerprint, 3 paths, counts): twenty paths and ten tests of 200
	// characters, ten commits of 40 and a 500-character signature, in
	// letters of one byte, of three, and of one JSON escapes. A path of
	// 200 one-byte letters fits beside the fingerprint and the counts; a
	// path of the others does not.
	for _, s := range []struct {
		name, letter string
		paths        int
	}{{"plain", "t", 1}, {"wide", "漢", 0}, {"escaped", `"`, 0}} {
		sig := &api.Signals{Error: &api.SignalError{Signature: strings.Repeat(s.letter, 500), Fingerprint: "9f2c41d0a7b3e811"}}
		for i := 0; i < 20; i++ {
			sig.Paths = append(sig.Paths, fmt.Sprintf("%02d", i)+strings.Repeat(s.letter, 198))
		}
		for i := 0; i < 10; i++ {
			sig.Tests = append(sig.Tests, fmt.Sprintf("Test%02d", i)+strings.Repeat(s.letter, 194))
			sig.Commits = append(sig.Commits, fmt.Sprintf("%040d", i))
		}
		cur, counts := ticket.CurrentSignals(sig)
		n := core.EncodedLen(struct {
			Signals *api.Signals      `json:"signals"`
			Counts  *api.SignalCounts `json:"signal_counts"`
		}{cur, counts})
		if n > ticket.SignalsCurrentMax || cur == nil || cur.Error == nil || *cur.Error != (api.SignalError{Fingerprint: "9f2c41d0a7b3e811"}) ||
			len(cur.Paths) != s.paths || cur.Tests != nil || cur.Commits != nil || counts == nil || *counts != (api.SignalCounts{Paths: 20, Tests: 10, Commits: 10}) {
			t.Errorf("%s: signals in view=current are %d bytes: %+v, counts %+v; want at most %d, the fingerprint, %d paths and counts 20, 10 and 10",
				s.name, n, cur, counts, ticket.SignalsCurrentMax, s.paths)
		} else {
			t.Logf("%s: signals in view=current are %d bytes with %d paths", s.name, n, len(cur.Paths))
		}
	}
}

// TestRelatedOpenEmpty: with nothing related, a reply has no
// related_open, so a hand-off's, link's or move's reply is unchanged while
// the finder lists nothing (find-step plan, section 10). Engine-agnostic.
func TestRelatedOpenEmpty(t *testing.T) {
	if got := api.RelatedOpenOf("PA-7", nil); got != nil {
		t.Errorf("related_open with no rows is %+v; want it left out", got)
	}
}
