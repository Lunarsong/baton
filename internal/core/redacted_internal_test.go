package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/problem"
)

// Which rewrites put redacted words back: a marker of the old value gone
// from the new, with words the old one did not have (BAT-318).
func TestRewriteOverMarker(t *testing.T) {
	const m = "redacted by lead, 30 Dec: a name"
	list := func(v ...any) any { return v }
	obj := func(a, b string) any { return map[string]any{"a": a, "b": b} }
	for name, c := range map[string]struct {
		old, new any
		want     string
	}{
		"text over a marker":            {m, "the words", m},
		"no marker":                     {"was", "is", ""},
		"the marker kept":               {m, m, ""},
		"cleared":                       {m, " \n", ""},
		"absent":                        {m, nil, ""},
		"longer than a marker":          {m + string(make([]byte, 120)), "the words", ""},
		"a list's text over it":         {list(obj(m, "x"), obj("y", "z")), list(obj("the words", "x"), obj("y", "z")), m},
		"a list in another order":       {list(obj(m, "x"), obj("y", "z")), list(obj("y", "z"), obj(m, "x")), ""},
		"a list's entry left out":       {list(obj(m, "x"), obj("y", "z")), list(obj("y", "z")), ""},
		"beside it in a list":           {list(obj(m, "x")), list(obj(m, "new")), ""},
		"one of two of the same marker": {list(m, m), list(m, "the words"), m},
		"two markers":                   {list(m, m+"s"), list("the words"), m + "|" + m + "s"},
	} {
		if got := strings.Join((Rewrite{Old: c.old, New: c.new}).overMarkers(), "|"); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// The redactions' record is read only when a save writes over a text that
// reads as a marker, once for each marker, and a text nobody redacted is not
// named (BAT-318).
func TestCheckRedactedReads(t *testing.T) {
	const m, typed = "redacted by lead, 30 Dec: a name", "redacted by hand, all of it"
	var asked []string
	check := func(rs ...Rewrite) *problem.Problem {
		t.Helper()
		asked = nil
		err := (&Cmd{}).CheckRedacted(Rewrites{What: "PA-7", Texts: rs, Record: func(marker string) (bool, error) {
			asked = append(asked, marker)
			return marker == m, nil
		}})
		p := problem.As(err)
		if err != nil && p == nil {
			t.Fatal(err)
		}
		return p
	}
	if p := check(Rewrite{"title", "was", "is"}, Rewrite{"goal", m, m}, Rewrite{"notes", m, ""}); p != nil || asked != nil {
		t.Errorf("nothing written over: %v, after reading %q", p, asked)
	}
	if p := check(Rewrite{"title", typed, "is"}); p != nil {
		t.Errorf("a line typed like a marker: %v", p)
	}
	p := check(Rewrite{"title", typed, "is"}, Rewrite{"goal", m, "is"}, Rewrite{"options", []string{typed, m}, []string{"is"}})
	if p == nil || !strings.Contains(p.Detail, "PA-7: goal, options were redacted, and now read \""+m) || strings.Join(asked, "|") != typed+"|"+m {
		t.Errorf("two of three redacted: %v, after reading %q", p, asked)
	}
	failed := errors.New("no database")
	if err := (&Cmd{}).CheckRedacted(Rewrites{Texts: []Rewrite{{"goal", m, "is"}}, Record: func(string) (bool, error) { return false, failed }}); !errors.Is(err, failed) {
		t.Errorf("a record that cannot be read: %v", err)
	}
}

// The refusal at its longest, more fields than it names, each at its
// longest, with a marker and a reason full of quotes, fits RefusalBudget
// with nothing cut (BAT-318).
func TestTextRedactedFits(t *testing.T) {
	marker := (RedactionMarkerPrefix + strings.Repeat(`"`, api.RedactionMarkerMax))[:api.RedactionMarkerMax]
	var fields []string
	for i := range 9 {
		fields = append(fields, fmt.Sprintf("fields.%s%d", strings.Repeat("n", 39), i))
	}
	r := Rewrites{What: "Item i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y of ABCDEFGHIJ-123456", In: "summary"}
	for name, c := range map[string]*Cmd{
		"a save":      {},
		"an approval": {proposal: &ProposalRef{Key: "ABCDEFGHIJ-P123456", Proposer: strings.Repeat("p", 40)}},
	} {
		p := c.textRedacted(r, fields, marker)
		if n := refusalSize(p); n > RefusalBudget {
			t.Errorf("%s: %d bytes, over %d", name, n, RefusalBudget)
		} else {
			t.Logf("%s: %d bytes", name, n)
		}
	}
}
