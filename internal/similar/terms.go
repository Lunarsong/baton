package similar

import (
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// stop is the short stop list (design section 3): words too common in
// tickets to say what one is about. "not" and "no" stay, since they turn
// what an error says.
var stop = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "of": true, "to": true, "in": true, "on": true,
	"at": true, "for": true, "is": true, "it": true, "be": true, "as": true, "by": true, "with": true, "from": true,
	"this": true, "that": true, "are": true, "was": true, "were": true, "if": true, "then": true, "but": true,
	"so": true, "we": true, "its": true, "into": true, "when": true, "which": true, "there": true, "has": true,
	"have": true, "been": true, "will": true, "can": true, "do": true, "does": true,
}

var folder = cases.Fold()

// Terms are a text's terms (design section 3), in the text's order: NFKC
// and case folding; identifiers split, so applyGiftCard gives apply, gift,
// card and the whole; the short stop list; numbers of 3 or more digits
// kept and shorter ones dropped; character pairs for scripts written
// without spaces; no stemming. A term may repeat: its count is its
// frequency. Pure; slice 5's search reuses it.
func Terms(text string) []string {
	if guardTermsSplit.Off() {
		return strings.Fields(text)
	}
	text = norm.NFKC.String(text)
	var out []string
	rs := []rune(text)
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case unspaced(r):
			j := i
			for j < len(rs) && unspaced(rs[j]) {
				j++
			}
			out = appendPairs(out, []rune(folder.String(string(rs[i:j]))))
			i = j
		case wordRune(r):
			j := i
			for j < len(rs) && wordRune(rs[j]) && !unspaced(rs[j]) {
				j++
			}
			out = appendWord(out, rs[i:j])
			i = j
		default:
			i++
		}
	}
	return out
}

// wordRune is a letter, a digit or an underscore: what an identifier is
// made of.
func wordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r)
}

// unspaced is a rune of a script written without spaces between words,
// whose terms are character pairs.
func unspaced(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
}

// appendPairs adds a run's character pairs, or the run itself when it is
// one character.
func appendPairs(out []string, run []rune) []string {
	if len(run) == 1 {
		return append(out, string(run))
	}
	for i := 0; i+1 < len(run); i++ {
		out = append(out, string(run[i:i+2]))
	}
	return out
}

// appendWord adds a word's parts, split at underscores, where letters
// meet digits, at a lower to upper change, and before the last capital of
// a run followed by a lower (HTTPServer gives http and server), each
// folded; then the whole, folded, when it had more than one part.
func appendWord(out []string, word []rune) []string {
	parts := splitWord(word)
	for _, p := range parts {
		if p = folder.String(p); keep(p) {
			out = append(out, p)
		}
	}
	if len(parts) > 1 {
		if whole := folder.String(strings.Trim(string(word), "_")); keep(whole) {
			out = append(out, whole)
		}
	}
	return out
}

// splitWord splits a word, before folding, into its identifier parts.
func splitWord(word []rune) []string {
	var parts []string
	start := -1
	flush := func(i int) {
		if start >= 0 && i > start {
			parts = append(parts, string(word[start:i]))
		}
		start = -1
	}
	for i, r := range word {
		if r == '_' {
			flush(i)
			continue
		}
		if start >= 0 && i > start {
			prev := word[i-1]
			switch {
			case unicode.IsDigit(r) != unicode.IsDigit(prev):
				flush(i)
			case unicode.IsUpper(r) && unicode.IsLower(prev):
				flush(i)
			case unicode.IsUpper(r) && unicode.IsUpper(prev) && i+1 < len(word) && unicode.IsLower(word[i+1]):
				flush(i)
			}
		}
		if start < 0 {
			start = i
		}
	}
	flush(len(word))
	return parts
}

// keep says a term is kept: not a stop word, not a lone letter, and not a
// number of fewer than 3 digits.
func keep(t string) bool {
	if t == "" || stop[t] {
		return false
	}
	rs := []rune(t)
	if len(rs) == 1 && !unspaced(rs[0]) {
		return false
	}
	digits := true
	for _, r := range rs {
		if !unicode.IsDigit(r) {
			digits = false
			break
		}
	}
	return !digits || len(rs) >= 3
}
