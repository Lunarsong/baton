package lint

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzCheck holds Check to what every refusal relies on, for any input: it
// does not panic; offsets lie within the value, in order; a token rule's
// match is always masked; and every match has a fix. Its seeds are the
// fixtures, so a plain test run checks those.
func FuzzCheck(f *testing.F) {
	for _, fx := range ruleFixtures {
		for _, x := range append(fx.match, fx.pass...) {
			f.Add(x.text, false)
			f.Add(x.text, true)
		}
	}
	f.Add("", false)
	f.Add("ab\xffcd /home/alice/x", false)
	f.Fuzz(func(t *testing.T, value string, identifier bool) {
		class := Text
		if identifier {
			class = Identifier
		}
		ms := Check([]Field{{Name: "f", Value: value, Class: class}})
		n := utf8.RuneCountInString(value)
		last := 0
		for _, m := range ms {
			if m.Start < 0 || m.Start >= m.End || m.End > n {
				t.Fatalf("%s at %d..%d in %d characters: %q", m.Rule, m.Start, m.End, n, value)
			}
			if m.Start < last {
				t.Fatalf("%s at %d comes after a match at %d", m.Rule, m.Start, last)
			}
			last = m.Start
			r := ruleByID(m.Rule)
			if r == nil {
				t.Fatalf("unknown rule %s", m.Rule)
			}
			if r.secret && !strings.HasSuffix(m.Text, " characters)") {
				t.Fatalf("%s match not masked: %q", m.Rule, m.Text)
			}
			if m.Rewrite == "" {
				t.Fatalf("%s match has no fix", m.Rule)
			}
			if identifier && !r.identifier {
				t.Fatalf("identifier ran %s", m.Rule)
			}
		}
	})
}

func ruleByID(id string) *rule {
	for _, r := range rules {
		if r.id == id {
			return r
		}
	}
	return nil
}
