package item

import (
	"strings"
	"testing"
)

// TestPlainStepRule (BAT-143 part 2, R367): a step that numbers itself is
// warned item_numbered, with the text without its number; a step that is
// mostly code words, three or more and a third of its words, is warned
// item_code_words; a plain step is not warned.
func TestPlainStepRule(t *testing.T) {
	for _, c := range []struct {
		text  string
		codes string
		rest  string
	}{
		// Plain steps.
		{"Players choose 3 or 4 seats", "", ""},
		{"Old games are unchanged", "", ""},
		{"2 players can share a seat", "", ""},
		{"Scores update at 10:30 each day", "", ""},
		{"Prices are 3.5% lower (a discount) for members", "", ""},
		{"Step up the onboarding so new players see a tour", "", ""},
		{"S3 holds the backups for a week", "", ""},
		{"Works on iOS and macOS with GitHub sign-in", "", ""},
		{"Search finds names with and/or without accents", "", ""},
		{"Totals match the price list, e.g. for every discount", "", ""},
		{"The item.add reply names the code words it found", "", ""},
		{"Players keep their seats when seat_map, load_order or save_format change between versions", "", ""},
		{"Playtests run on 3/11/2026, 3/18/2026 and 3/25/2026", "", ""},
		{"12 - 15 players can join a table", "", ""},
		// Numbered.
		{"S1 Add the migration", "item_numbered", "Add the migration"},
		{"S2. Players choose seats", "item_numbered", "Players choose seats"},
		{"s3: players choose seats", "item_numbered", "Players choose seats"},
		{"Step 2: Players choose seats", "item_numbered", "Players choose seats"},
		{"Step 2 Players choose seats", "item_numbered", "Players choose seats"},
		{"Phase 1: Old games are unchanged", "item_numbered", "Old games are unchanged"},
		{"1. Players choose seats", "item_numbered", "Players choose seats"},
		{"1) Players choose seats", "item_numbered", "Players choose seats"},
		{"12 - Players choose seats", "item_numbered", "Players choose seats"},
		{"(a) players choose seats", "item_numbered", "Players choose seats"},
		{"(iv) Old games are unchanged", "item_numbered", "Old games are unchanged"},
		{"b) Old games are unchanged", "item_numbered", "Old games are unchanged"},
		{"#1 Players choose seats", "item_numbered", "Players choose seats"},
		// Mostly code words.
		{"Add item_numbered to internal/item/plain.go via plainWarnings()", "item_code_words", ""},
		{"Run `go test` with --count=1 and BATON_REQUIRE_PG=1", "item_code_words", ""},
		{"Set cfg.Engine when x >= 3 in main.go", "item_code_words", ""},
		{"Wire ItemAddOut through ticket.transition and api.Register()", "item_code_words", ""},
		// Both.
		{"S4 Wire ItemAddOut through ticket.transition and api.Register()", "item_numbered,item_code_words", "Wire ItemAddOut through ticket.transition and api.Register()"},
	} {
		ws := plainWarnings("text", "The text", c.text)
		var codes []string
		for _, w := range ws {
			codes = append(codes, w.Code)
			if w.Field != "text" {
				t.Errorf("%q: %s on %q", c.text, w.Code, w.Field)
			}
		}
		if got := strings.Join(codes, ","); got != c.codes {
			t.Errorf("%q: warnings %q; want %q (%+v)", c.text, got, c.codes, ws)
			continue
		}
		if c.rest != "" && !strings.HasSuffix(ws[0].Detail, "Without it: \""+c.rest+"\".") {
			t.Errorf("%q: detail %q gives no text %q", c.text, ws[0].Detail, c.rest)
		}
	}
	if ws := plainWarnings("done_when", "Done when", "  "); ws != nil {
		t.Errorf("a blank done_when is warned: %+v", ws)
	}
}
