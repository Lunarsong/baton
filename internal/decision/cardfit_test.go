package decision

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"baton/internal/api"
)

// TestCardKeepsAddressees (R406 part 2): a card asking several keeps the
// list while it fits, and keeps it too when C1's overflow rule, cutting
// the texts to bytes, is enough; only a card still over after every other
// cut loses it, counted under omitted. A card asking one says it by
// addressee alone.
func TestCardKeepsAddressees(t *testing.T) {
	several := []string{"lead", "role:designer", "omar"}
	options := func(n int, r string, explanation int) []api.DecisionOptionView {
		var out []api.DecisionOptionView
		for i := 0; i < n; i++ {
			out = append(out, api.DecisionOptionView{Key: fmt.Sprint("o", i), Label: strings.Repeat(r, 80), TradeOff: strings.Repeat(r, 200),
				Explanation: strings.Repeat(r, explanation)})
		}
		return out
	}
	card := func(context string, opts []api.DecisionOptionView, to []string) *api.DecisionGetOut {
		out := &api.DecisionGetOut{Decision: api.DecisionView{Key: "PA-D1", Kind: "scope", State: api.DecisionOpen, Version: 1,
			Question: "Which?", Context: context, Options: opts, Addressee: to[0], Addressees: slices.Clone(to),
			Blocks: []string{}, Answers: []api.DecisionAnswerView{}}}
		return out
	}
	for _, c := range []struct {
		name     string
		out      *api.DecisionGetOut
		overflow bool     // C1's overflow rule ran
		want     []string // the addressees the card keeps
		omitted  int      // counted under omitted
	}{
		{"small", card("", options(2, "a", 0), several), false, several, 0},
		{"one", card("", options(2, "a", 0), several[:1]), false, nil, 0},
		// Three-byte text: over until the overflow rule cuts it to bytes.
		{"bytes cut", card(strings.Repeat("語", cardContext), options(6, "語", cardExplanation), several), true, several, 0},
		// More options than a raise takes, so that nothing else is left
		// to cut.
		{"still over", card("", options(40, "a", 0), several), true, nil, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			if over := size(c.out) > CardBudget; over != c.overflow {
				t.Fatalf("over the budget before the cut: %v", over)
			}
			fitCard(c.out, nil)
			v := c.out.Decision
			if v.Truncated != c.overflow {
				t.Errorf("truncated %v", v.Truncated)
			}
			if !slices.Equal(v.Addressees, c.want) || v.Addressee != "lead" {
				t.Errorf("addressee %q, addressees %v; want %v", v.Addressee, v.Addressees, c.want)
			}
			if got := c.out.Omitted["addressees"]; got != c.omitted {
				t.Errorf("omitted addressees %d, want %d (omitted %v)", got, c.omitted, c.out.Omitted)
			}
			if c.name != "still over" && c.out.UsedBytes > CardBudget {
				t.Errorf("the card is %d bytes", c.out.UsedBytes)
			}
		})
	}
}

// TestCardBudgetsShares (R406 part 4): a card keeps whom it was shared
// with and the leanings while they fit; over the budget, C1's overflow
// rule cuts their names and lines to bytes, then the shares go from the
// last and then the leanings, counted under omitted, so a decision
// shared with 20 and leaned on by 10, each line at its 200 three-byte
// characters or Other's words at 4,096 bytes (R422), cut to 280, stays
// within 8 KB. Guard card_shares.
func TestCardBudgetsShares(t *testing.T) {
	name := func(i int) string { return fmt.Sprintf("%s%02d", strings.Repeat("n", 38), i) }
	card := func(context, r string, shares, leanings int) *api.DecisionGetOut {
		var opts []api.DecisionOptionView
		for i := 0; i < 6; i++ {
			opts = append(opts, api.DecisionOptionView{Key: fmt.Sprint("o", i), Label: strings.Repeat(r, 80), TradeOff: strings.Repeat(r, 200),
				Explanation: strings.Repeat(r, cardExplanation)})
		}
		out := &api.DecisionGetOut{Decision: api.DecisionView{Key: "PA-D1", Kind: "scope", State: api.DecisionOpen, Version: 1,
			Question: "Which?", Context: context, Options: opts, Addressee: "lead", Blocks: []string{}, Answers: []api.DecisionAnswerView{}}}
		for i := 0; i < shares; i++ {
			level := "decide"
			if i%2 == 1 {
				level = "weigh_in"
			}
			out.Decision.Shared = append(out.Decision.Shared, api.DecisionShare{To: "role:" + name(i), Level: level, By: name(i), At: 1})
		}
		for i := 0; i < leanings; i++ {
			l := api.DecisionLeaning{By: name(i), Option: "o1", Line: strings.Repeat(r, cardLean), At: 1}
			if i%2 == 1 {
				// Other's words at 4,096 bytes (R422).
				l = api.DecisionLeaning{By: name(i), Other: strings.Repeat(r, 4096/len(r)), At: 1}
			}
			out.Decision.Leanings = append(out.Decision.Leanings, l)
		}
		return out
	}
	small := card("", "a", 2, 2)
	fitCard(small, nil)
	if v := small.Decision; v.Truncated || len(v.Shared) != 2 || len(v.Leanings) != 2 || v.Leanings[0].Line != strings.Repeat("a", cardLean) {
		t.Errorf("a small card: truncated %v, %d shares, %d leanings", v.Truncated, len(v.Shared), len(v.Leanings))
	}
	full := card(strings.Repeat("語", cardContext), "語", 20, 10)
	if size(full) <= CardBudget {
		t.Fatalf("the full card is %d bytes before the cut; want over %d", size(full), CardBudget)
	}
	fitCard(full, nil)
	v := full.Decision
	if full.UsedBytes > CardBudget || size(full) > CardBudget {
		t.Errorf("the card is %d bytes (used_bytes %d); the budget is %d", size(full), full.UsedBytes, CardBudget)
	}
	if len(v.Shared)+full.Omitted["shared"] != 20 || len(v.Leanings)+full.Omitted["leanings"] != 10 || full.Omitted["shared"] == 0 {
		t.Errorf("kept %d shares and %d leanings, omitted %v; want the shares cut first, each counted", len(v.Shared), len(v.Leanings), full.Omitted)
	}
	for _, l := range v.Leanings {
		if len(l.Line) > cardLean || len(l.Other) > cardAnswer {
			t.Errorf("a leaning's line is %d bytes, its words %d", len(l.Line), len(l.Other))
		}
	}
}

// TestCardContextEndsOnAWord: the card's context, cut to its 600
// characters with its "…" among them, ends on a whole word and the
// ellipsis when a space falls within its last 40, so "This card was cut to
// fit" never follows half a word; a context with no space there keeps 599
// characters and the ellipsis.
func TestCardContextEndsOnAWord(t *testing.T) {
	for _, c := range []struct{ name, context string }{
		{"words", strings.Repeat("The help pages list each step. ", 30)},
		{"one word", strings.Repeat("x", cardContext+100)},
	} {
		out := &api.DecisionGetOut{Decision: api.DecisionView{Key: "PA-D1", Kind: "scope", State: api.DecisionOpen, Version: 1,
			Question: "Which?", Context: c.context, Addressee: "lead", Blocks: []string{}, Answers: []api.DecisionAnswerView{}}}
		fitCard(out, nil)
		got, dots := strings.CutSuffix(out.Decision.Context, "…")
		n := utf8.RuneCountInString(out.Decision.Context)
		if !dots || !strings.HasPrefix(c.context, got) || n > cardContext || out.Omitted["context"] != 1 {
			t.Fatalf("%s: %q, %d characters, omitted %v", c.name, out.Decision.Context[len(out.Decision.Context)-12:], n, out.Omitted)
		}
		next, _ := utf8.DecodeRuneInString(c.context[len(got):])
		if c.name == "words" && (!unicode.IsSpace(next) || n < cardContext-40) {
			t.Errorf("%s: the card's context ends %q before %q; want a whole word within 40 of %d", c.name, got[len(got)-12:], next, cardContext)
		}
		if c.name == "one word" && n != cardContext {
			t.Errorf("%s: %d characters; want the rune cut's %d", c.name, n, cardContext)
		}
	}
}
