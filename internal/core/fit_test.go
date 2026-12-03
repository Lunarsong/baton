package core

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"baton/internal/problem"
)

// CutText cuts on a character boundary to a byte budget as encoded, the
// "…" counted, in Latin, a three-byte script and text JSON escapes.
func TestCutText(t *testing.T) {
	for _, c := range []struct{ s string }{
		{strings.Repeat("x", 80)},
		{strings.Repeat("漢", 80)},
		{strings.Repeat("\"\\<&\x01", 16)},
	} {
		for _, n := range []int{3, 10, 40, 79} {
			got, cut := CutText(c.s, n)
			if !cut || textLen(got) > n || !utf8.ValidString(got) || !strings.HasSuffix(got, Ellipsis) {
				t.Errorf("CutText(%q, %d) = %q (%d bytes), cut %v", c.s[:6], n, got, textLen(got), cut)
			}
		}
		if got, cut := CutText(c.s, 1000); cut || got != c.s {
			t.Errorf("CutText cut %q, which fits", c.s[:6])
		}
	}
}

// CutWords cuts as CutRunes does, then back to the last space within
// WordBack characters, and ends the cut in "…", counted in its n
// characters; with no space there, or one only at the start, the rune cut
// stands. A cut that falls on a space keeps the word before it. A limit
// with no room for a character before the ellipsis leaves just the
// ellipsis.
func TestCutWords(t *testing.T) {
	far := "ab " + strings.Repeat("x", 60)
	for _, c := range []struct {
		s    string
		n    int
		want string
		cut  bool
	}{
		{"one two three four", 10, "one two…", true},
		{"one two three", 7, "one…", true},
		{"one two  three", 8, "one two…", true},
		{"déjà vu encore", 10, "déjà vu…", true},
		{strings.Repeat("x", 100), 50, strings.Repeat("x", 49) + "…", true},
		{far, 50, far[:49] + "…", true},
		{"   xxxxxxx", 5, "   x…", true},
		{"one two", 1, "…", true},
		{"short", 10, "short", false},
		{"short", 5, "short", false},
	} {
		got, cut := CutWords(c.s, c.n)
		if got != c.want || cut != c.cut {
			t.Errorf("CutWords(%q, %d) = %q, %v; want %q, %v", c.s, c.n, got, cut, c.want, c.cut)
		}
		if utf8.RuneCountInString(got) > c.n {
			t.Errorf("CutWords(%q, %d) = %q: %d characters", c.s, c.n, got, utf8.RuneCountInString(got))
		}
	}
}

// CutSent measures as a problem document sends text: <, > and & escaped.
func TestCutSent(t *testing.T) {
	s := strings.Repeat("<&>", 20)
	got := CutSent(s, 40)
	b, _ := json.Marshal(got)
	if len(b)-2 > 40 || !strings.HasSuffix(got, Ellipsis) || !utf8.ValidString(got) {
		t.Errorf("CutSent(%q, 40) = %q, %d bytes as sent", s[:6], got, len(b)-2)
	}
	if got := CutSent("short", 40); got != "short" {
		t.Errorf("CutSent cut %q, which fits", got)
	}
}

// FitPage keeps the most rows within the budget, and always one, so that a
// cursor moves even past a row larger than the budget (guard page_bytes).
func TestFitPage(t *testing.T) {
	rows := []int{100, 100, 100, 100, 100}
	size := func(k int) int {
		n := 20
		for _, r := range rows[:k] {
			n += r
		}
		return n
	}
	if got := FitPage(len(rows), 1000, size); got != 5 {
		t.Errorf("all five fit 1,000 bytes, got %d", got)
	}
	if got := FitPage(len(rows), 330, size); got != 3 {
		t.Errorf("three rows fit 330 bytes, got %d", got)
	}
	rows[0] = 5000
	if got := FitPage(len(rows), 330, size); got != 1 {
		t.Errorf("a first row over the budget still goes alone, got %d", got)
	}
	if got := FitPage(0, 330, size); got != 0 {
		t.Errorf("no rows, got %d", got)
	}
}

// Fit marks the value truncated and stops at the first cut that fits.
func TestFit(t *testing.T) {
	type row struct {
		Name      string   `json:"name"`
		List      []string `json:"list"`
		Truncated bool     `json:"truncated,omitempty"`
	}
	r := row{Name: strings.Repeat("n", 100), List: []string{strings.Repeat("a", 100), strings.Repeat("b", 100)}}
	size := func() int { return EncodedLen(&r) }
	calls := 0
	cut := Fit(size, 260, &r.Truncated,
		func() { calls++; KeepFitting(&r.List, 260, size) },
		func() { calls++; Cut(&r.Name, DisplayBytes) },
		func() { calls++; r.List = nil })
	if !cut || !r.Truncated || size() > 260 || calls != 1 || len(r.List) != 1 {
		t.Errorf("Fit: cut %v, %d calls, %d bytes, %d in list: %+v", cut, calls, size(), len(r.List), r)
	}
	small := row{Name: "x", List: []string{"y"}}
	if Fit(func() int { return EncodedLen(&small) }, 200, &small.Truncated, func() { t.Error("a value within budget was cut") }) || small.Truncated {
		t.Error("Fit marked a value within budget")
	}
}

// KeyList names the keys that fit and counts the rest, so a violation that
// groups a rule broken once per entry of a list stays bounded.
// AndList joins whole lists as the item, ticket and decision words read
// them, byte for byte.
func TestAndList(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"step 2"}, "step 2"},
		{[]string{"step 2", "step 5"}, "step 2 and step 5"},
		{[]string{"PA-3", "PA-4", "PA-5"}, "PA-3, PA-4 and PA-5"},
		{[]string{"a person", "role:reviewer", "any_human", "lead"}, "a person, role:reviewer, any_human and lead"},
	} {
		if got := AndList(c.in); got != c.want {
			t.Errorf("AndList(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestKeyList(t *testing.T) {
	keys := make([]string, 50)
	for i := range keys {
		keys[i] = "WS" + strings.Repeat("0", 6) + string(rune('A'+i%26)) + string(rune('A'+i/26))
	}
	got, n := KeyList(keys, 120)
	if len(got) > 120 || n < 1 || n >= len(keys) || !strings.HasSuffix(got, " more") {
		t.Errorf("KeyList(50 keys, 120) = %q (%d bytes), %d named", got, len(got), n)
	}
	if got, n := KeyList(keys[:3], 120); got != keys[0]+", "+keys[1]+" and "+keys[2] || n != 3 {
		t.Errorf("KeyList(3 keys) = %q, %d named", got, n)
	}
	if got, n := KeyList(keys[:1], 2); got != keys[0] || n != 1 {
		t.Errorf("KeyList keeps one key however small the budget: %q, %d", got, n)
	}
}

// A stage-10 refusal that merges more violations than the 1.5 KB envelope
// holds lists what fits, counts the rest under omitted, and names where
// they are when the handler said (slice 1 ruling R14; finding budgets-01).
// Guard violations_fit.
func TestViolationsFitEnvelope(t *testing.T) {
	var v Violations
	for i := 0; i < 100; i++ {
		v.Add(problem.InvalidReference(fmt.Sprintf("%s is not an agent member of WS%08d.", strings.Repeat("x", 40), i), "Add it with member.add first."))
	}
	v.Rest("member.list (GET /v1/workspaces/{ws}/members) lists each named workspace's members.")
	p := problem.As(v.Err())
	if p == nil {
		t.Fatal("no refusal")
	}
	if size := RefusalSize(p); size > RefusalBudget {
		t.Fatalf("the refusal is %d bytes, over the %d-byte envelope", size, RefusalBudget)
	}
	omitted, _ := p.Extra["omitted"].(map[string]int)
	if len(p.Violations) == 0 || len(p.Violations)+omitted["violations"] != 100 {
		t.Errorf("%d violations listed and %d omitted, want 100 in all", len(p.Violations), omitted["violations"])
	}
	want := fmt.Sprintf("violations lists %d of the 100; member.list", len(p.Violations))
	if !strings.Contains(p.Fix, want) || !strings.HasPrefix(p.Fix, "Add it with member.add first.") {
		t.Errorf("fix %q: want the first violation's fix, then %q", p.Fix, want)
	}

	var small Violations
	small.Add(problem.Validation("name", "A workspace needs a name."))
	if p := problem.As(small.Err()); p == nil || len(p.Violations) != 1 || p.Extra["omitted"] != nil {
		t.Errorf("a refusal within the envelope is left whole: %+v", p)
	}
}
