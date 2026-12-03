package workflow

import (
	"strings"
	"unicode"
)

// Blank reports whether a text shows nothing: it is empty, or holds only
// white space (U+0020, U+00A0, U+3000 and every other space) and characters
// that render as nothing (Invisible). A required text, whether a summary
// field, a ticket field, an entry's body or a hand-off's stopped_at, a
// reason, must be more than that.
func Blank(s string) bool {
	if guardVisibleText.Off() {
		return strings.TrimSpace(s) == ""
	}
	for _, r := range s {
		if !unicode.IsSpace(r) && !unicode.Is(unicode.Z, r) && !Invisible(r) {
			return false
		}
	}
	return true
}

// Invisible reports whether a character renders as nothing on its own:
// a format character (Unicode category Cf: U+200B zero width space, U+200D,
// U+2060, U+FEFF, the bidirectional controls, the tag characters), a
// control character, a variation selector, another default-ignorable code
// point (U+034F, the Hangul fillers U+115F, U+1160, U+3164, U+FFA0), or the
// blank Braille pattern U+2800. White space is not counted here.
func Invisible(r rune) bool {
	return r == 0x2800 || unicode.In(r, unicode.Cf, unicode.Cc, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
}

// VisibleText is a text as a reader sees it, for telling whether an edit
// changed anything (slice 2a plan, section 11: a change of nothing records
// nothing): invisible characters removed, each line's trailing white space
// dropped, and the blank lines at the start and the end dropped. A text
// that is Blank reads as "". Line breaks, indentation and the spaces
// inside a line are kept, since markdown renders them (a list, a paragraph,
// code).
func VisibleText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && r != '\r' && Invisible(r) {
			return -1
		}
		return r
	}, s)
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRightFunc(l, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Z, r) })
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
