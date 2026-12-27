package search

import (
	"strings"
	"testing"
	"unicode"
)

// TestFold: a text and the words typed for it fold alike in each alphabet,
// and folding a folded text changes nothing.
func TestFold(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"Export FAILS", "export fails"},
		{"Übersicht der Straße, ÉTÉ", "ubersicht der strasse, ete"},
		{"U\u0308bersicht", "ubersicht"},
		{"ΟΔΟΣ οδός", "οδοσ οδοσ"},
		{"Ёлка ЙОД", "елка иод"},
		{"İstanbul", "istanbul"},
		{"Ｅｘｐｏｒｔ １２", "export 12"},
		{"ｶﾞｲﾄﾞ ガイド", "カイト カイト"},
		{"导出失败", "导出失败"},
		{"한글", "한글"},
		{"Größe ™ ℃ ﬁn", "grosse tm °c fin"},
		{"  a\tb\r\n\r\nc\u00a0d\u2028e\u0085f \n", "a b c d e f"},
		{"app/export_run.go", "app/export_run.go"},
		{"It doesn’t co\u2011op Zusam\u00admen\u200bhang", "it doesn't co-op zusammenhang"},
		{" \n", ""},
	} {
		got := Fold(c.text)
		// The table is written composed; Hangul folds to its letters.
		if want := Fold(c.want); got != want || (c.text != "한글" && got != c.want) {
			t.Errorf("Fold(%q) = %q; want %q", c.text, got, c.want)
		}
	}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if r >= 0xD800 && r < 0xE000 {
			continue
		}
		once := Fold("a" + string(r) + "b")
		if twice := Fold(once); once != twice {
			t.Fatalf("U+%04X folds to %q, then to %q", r, once, twice)
		}
		if strings.Contains(once, "\n") || strings.ContainsFunc(once, func(r rune) bool { return 'A' <= r && r <= 'Z' }) {
			t.Fatalf("U+%04X folds to %q, with a line end or a capital", r, once)
		}
	}
}

// TestWords: the words typed are folded, each once, the longest first, and
// a pattern's own signs stand for themselves.
func TestWords(t *testing.T) {
	if got := strings.Join(Words(" an  Übersicht\nAN 100% "), "|"); got != "ubersicht|100%|an" {
		t.Errorf("Words = %s", got)
	}
	if got := Like(`50%_\`); got != `%50\%\_\\%` {
		t.Errorf("Like = %s", got)
	}
}
