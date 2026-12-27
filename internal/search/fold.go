// Package search keeps a folded copy of every text a ticket holds, so that
// a ticket is found by any word in it (BAT-296): its title, its summary's
// goal, status, next step and notes, its own fields, its entries in every
// state with the texts in their fields and why each was declined or
// withdrawn, and its steps with why each was dropped. What resolved an entry
// is not copied: it is an address, a revision or an entry's id, and an
// answer is an entry of its own.
//
// The copy is derived. Each command that writes a text writes its copy
// (Copy, which app wires into ticket), a redaction makes its ticket's copy
// anew (Redact), a start fills it after the upgrade and after a build that
// kept none (Anew, Fill), and Consistent holds it to the texts.
package search

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Fold is a text as a search compares it, and so are the words typed:
// without case, accents and width, ß as ss, ς as σ, a sign such as ™ as its
// letters, a curly apostrophe as ', a hyphen of its own as -, no soft hyphen
// or blank of no width, and every run of blanks and line ends as one space,
// none at either end. Folding a folded text changes nothing. No line end is left,
// so one can stand between two texts kept in one row.
func Fold(s string) string {
	if guardSearchFold.Off() {
		return strings.Join(strings.Fields(strings.ToLower(s)), " ")
	}
	var b strings.Builder
	b.Grow(len(s))
	ascii := !strings.ContainsFunc(s, func(r rune) bool { return r >= 0x80 })
	if !ascii {
		s = norm.NFKD.String(s)
	}
	blank := false
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			blank = b.Len() > 0
			continue
		case !ascii && (unicode.Is(unicode.Mn, r) || r == '\u00ad' || r == '\u200b'):
			continue
		case r == '‘' || r == '’' || r == 'ʼ':
			r = '\''
		case r == '\u2010': // U+2011, which breaks no line, is this by now
			r = '-'
		case 'A' <= r && r <= 'Z':
			r += 'a' - 'A'
		case !ascii && unicode.Is(unicode.Cherokee, r):
			// cases.Fold turns each of its two cases into the other.
			r = unicode.ToUpper(r)
		}
		if blank {
			b.WriteByte(' ')
			blank = false
		}
		b.WriteRune(r)
	}
	if ascii {
		return b.String()
	}
	return cases.Fold().String(b.String())
}

// Words are the different words typed, each folded, the longest first: the
// longest is on the fewest tickets, so asking for it first asks least.
func Words(typed string) []string {
	var out []string
	for _, w := range strings.Fields(Fold(typed)) {
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// Like is a folded word as the pattern LIKE finds it by, anywhere in a
// text, with ESCAPE '\'.
func Like(word string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(word) + "%"
}

// Walk is the statement that finds the tickets of one workspace that have
// every one of n words, the one changed last first, each word in any of a
// ticket's texts. Its arguments are the workspace, each word's Like in the
// order of Words, and how many tickets to find. Each EXISTS reads one
// ticket's rows by search_text's key and stops at the first that has the
// word, and the walk stops when it has found enough. OFFSET 0 changes no
// answer: it keeps each EXISTS a question asked of one ticket, where either
// database may else join the two tables, in an order of its own choosing.
func Walk(n int) string {
	return "SELECT t.id FROM ticket t WHERE t.workspace_id = ?" + strings.Repeat(` AND EXISTS (SELECT 1 FROM search_text s
		WHERE s.workspace_id = t.workspace_id AND s.ticket_id = t.id AND s.folded LIKE ? ESCAPE '\' LIMIT 1 OFFSET 0)`, n) +
		" ORDER BY t.updated_seq DESC LIMIT ?"
}
