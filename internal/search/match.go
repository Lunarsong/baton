package search

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
)

var guardSearchWordStart = guard.Declare("search_word_start",
	"a word of up to three letters is found inside a word, and a ticket's key inside a longer key")

// word is one word typed.
type word struct {
	folded string
	// start says that it is found only at the start of a word: one of up to
	// three letters, or a ticket's key.
	start bool
	// key says that it has a ticket key's form, so no digit follows it.
	key bool
}

var keyForm = regexp.MustCompile(`^[a-z][a-z0-9]{1,9}-[1-9][0-9]{0,17}$`)

// marks are the signs that end or open a phrase, or that Markdown sets a
// word off by: around a word they are the sentence's it was typed in, or
// copied from, and no part of the word.
const marks = "`*" + `"'“”«»„,;:.!?()[]{}<>、。「」`

// signs reports whether a word has only signs, as a dash between two words.
func signs(w word) bool {
	return !strings.ContainsFunc(w.folded, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.So, r) })
}

// wordsOf are the words typed, in the order of Words, each once. One of
// signs alone counts only where nothing else is typed.
func wordsOf(typed string) []word {
	var out []word
	seen := map[string]bool{}
	for _, w := range Words(typed) {
		if bare := strings.Trim(w, marks); bare != "" {
			if len(bare) > 1 && bare[0] == '/' && strings.Contains(w, "."+bare) {
				bare = bare[1:] // of ./app/run.go, which is app/run.go elsewhere
			}
			w = bare
		}
		if seen[w] {
			continue
		}
		seen[w] = true
		key := keyForm.MatchString(w)
		// NFC: Fold leaves a Korean syllable as its letters.
		short := utf8.RuneCountInString(norm.NFC.String(w)) <= 3
		if guardSearchWordStart.Off() {
			key, short = false, false
		}
		out = append(out, word{w, short || key, key})
	}
	if slices.ContainsFunc(out, func(w word) bool { return !signs(w) }) {
		out = slices.DeleteFunc(out, signs)
	}
	return out
}

// in is where a folded text first has the word, or -1. SQL's LIKE finds the
// word anywhere, and this says whether it is there as a word must be.
func (w word) in(folded string) int {
	for from := 0; ; {
		i := strings.Index(folded[from:], w.folded)
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(w.folded)
		if (!w.start || startsWord(folded, i)) && (!w.key || end == len(folded) || folded[end] < '0' || folded[end] > '9') {
			return i
		}
		_, n := utf8.DecodeRuneInString(folded[i:])
		from = i + n
	}
}

// startsWord reports whether a word starts at i: after no letter or digit,
// or in a script that joins words with no blank between them, anywhere.
func startsWord(s string, i int) bool {
	before, _ := utf8.DecodeLastRuneInString(s[:i])
	at, _ := utf8.DecodeRuneInString(s[i:])
	part := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }
	noBlanks := func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
	}
	return i == 0 || !part(before) || !part(at) || noBlanks(before) || noBlanks(at)
}

// has counts the words a folded text has.
func has(folded string, words []word) (n int) {
	for _, w := range words {
		if w.in(folded) >= 0 {
			n++
		}
	}
	return n
}

// sentence is the sentence of a text around the words, at most max bytes as
// sent, on one line: of the first place each word stands at, the one whose
// sentence has the most of them. It is empty when the text has none.
func sentence(text string, words []word, max int) string {
	best, most := "", 0
	for _, at := range places(text, words) {
		s := cutAround(text, at, max)
		if n := has(Fold(s), words); best == "" || n > most {
			best, most = s, n
		}
	}
	return best
}

// places are where each word first stands in a text as written. Folding
// changes how long a text is, so it goes blank by blank and, inside one
// run of letters, character by character.
func places(text string, words []word) []int {
	var out []int
	left := append([]word(nil), words...)
	for at := 0; at < len(text) && len(left) > 0; {
		r, n := utf8.DecodeRuneInString(text[at:])
		if unicode.IsSpace(r) {
			at += n
			continue
		}
		run := text[at:]
		if end := strings.IndexFunc(run, unicode.IsSpace); end >= 0 {
			run = run[:end]
		}
		folded := Fold(run)
		still := left[:0]
		for _, w := range left {
			i := w.in(folded)
			if i < 0 {
				still = append(still, w)
				continue
			}
			for k, r := range run {
				if i -= len(Fold(string(r))); i < 0 {
					out = append(out, at+k)
					break
				}
			}
		}
		left = still
		at += len(run)
	}
	return out
}

// lead is how much of its sentence, as sent, stands before the word at
// most, when the sentence is too long to show whole.
const lead = 80

// cutAround is the sentence of text that holds the character at i.
func cutAround(text string, i, max int) string {
	from, to := 0, len(text)
	for k, r := range text[:i] {
		if ends(text, k, r) {
			from = k + utf8.RuneLen(r)
		}
	}
	for k, r := range text[i:] {
		if ends(text, i+k, r) {
			to = i + k + utf8.RuneLen(r)
			break
		}
	}
	line := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	before, rest := line(text[from:i]), line(text[i:to])
	if before != "" && unicode.IsSpace(lastRune(text[from:i])) {
		before += " "
	}
	if whole := before + rest; core.EncodedLen(whole)-2 <= max {
		return whole
	}
	// Keep the last of what is before the word, from a blank if one is near.
	if core.EncodedLen(before)-2 > lead {
		k := len(before)
		for room := lead - len(core.Ellipsis); k > 0; {
			r, n := utf8.DecodeLastRuneInString(before[:k])
			if room -= core.EncodedLen(string(r)) - 2; room < 0 {
				break
			}
			k -= n
		}
		tail := before[k:]
		if b := strings.IndexByte(tail, ' '); b >= 0 && b < len(tail)-1 {
			tail = tail[b+1:]
		}
		// What joins onto the character cut off goes with it.
		before = core.Ellipsis + strings.TrimLeftFunc(tail, func(r rune) bool { return unicode.IsMark(r) || r == '\u200d' })
	}
	out, _ := core.CutText(before+rest, max)
	return out
}

// headings are the headings a Markdown text begins with.
var headings = regexp.MustCompile(`^(\s*#{1,6}[ \t][^\n]*\n)+`)

// opening is the first sentence of a text, past the headings over it, at
// most max bytes as sent; none where less than a few words fit.
func opening(text string, max int) string {
	if rest := headings.ReplaceAllString(text, ""); strings.TrimSpace(rest) != "" {
		text = rest
	}
	at := strings.IndexFunc(text, func(r rune) bool { return !unicode.IsSpace(r) })
	if at < 0 || max < lead/2 {
		return ""
	}
	return cutAround(text, at, max)
}

func lastRune(s string) rune { r, _ := utf8.DecodeLastRuneInString(s); return r }

// ends reports whether a sentence ends with the character r at i: a line
// end, a full stop as Chinese and Japanese have it, or one that a blank or
// nothing follows.
func ends(s string, i int, r rune) bool {
	switch r {
	case '\n', '。', '！', '？':
		return true
	case '.', '!', '?':
		next, n := utf8.DecodeRuneInString(s[i+1:])
		return n == 0 || unicode.IsSpace(next)
	}
	return false
}

// fitRow holds a row within its budget as sent: its title first, down to
// titleMin, then its sentence.
func fitRow(r *api.SearchRow) {
	const titleMin = 40
	over := func() int { return core.EncodedLen(r) - api.SearchRowBudget }
	if n := over(); n > 0 {
		core.Cut(&r.Title, max(titleMin, core.EncodedLen(r.Title)-2-n))
	}
	if n := over(); n > 0 {
		core.Cut(&r.Text, max(0, core.EncodedLen(r.Text)-2-n))
	}
}
