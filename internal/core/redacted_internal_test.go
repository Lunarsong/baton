package core

import "testing"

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
	} {
		if got := (Rewrite{Old: c.old, New: c.new}).overMarker(); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
