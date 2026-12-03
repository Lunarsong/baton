package item

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"baton/internal/guard"
	"baton/internal/problem"
)

// Plain steps (BAT-143 part 2, R367). item.add and item.update warn, and
// never refuse, when an item's text or its done_when numbers itself, or is
// mostly code words: the page numbers the steps, and file names, flags,
// code and approach go in the step's detail, which is never warned, and the
// ticket made from the step. Every writer is
// warned, a person as an agent, and each warning names its field.

var guardPlainSteps = guard.Declare("item_plain_steps",
	"item.add and item.update give no item_numbered or item_code_words warning")

const (
	// WarnNumbered is the warning of a text that starts with its own
	// number or label.
	WarnNumbered = "item_numbered"
	// WarnCodeWords is the warning of a text that is mostly code words.
	WarnCodeWords = "item_code_words"
)

// numberPrefix is a text's own number or label at its start, then a
// space: Step 2, Phase 1:, S2., S2 -, 1., 1), #1, (a), (iv), a).
var numberPrefix = regexp.MustCompile(`^(?:(?i:step|phase|stage|part)\s*\d{1,3}[a-z]?\s*[.:)\-–—]?|[Ss]\d{1,3}(?:[.:)]|\s*[-–—])|\d{1,3}(?:[.):]|\s+[-–—])|#\d{1,3}[.:)]?|\((?:\d{1,3}|[A-Za-z]|[ivxIVX]{1,4})\)|[a-z]\))\s+`)

// bareS is S1 with no mark after it, then a capital: "S1 Add the
// migration". A lone S and digits before a lower-case word ("S3 holds the
// backups") is a name, not a number.
var bareS = regexp.MustCompile(`^S\d{1,3}\s+\p{Lu}`)

// numbered is the text without its own number or label, and the number as
// written; ok is false when it has none.
func numbered(text string) (rest, label string, ok bool) {
	s := strings.TrimSpace(text)
	n := len(numberPrefix.FindString(s))
	if n == 0 {
		if m := bareS.FindString(s); m != "" {
			n = len(m) - utf8.RuneLen(lastRune(m))
		}
	}
	if n == 0 {
		return "", "", false
	}
	label, rest = strings.TrimSpace(s[:n]), strings.TrimSpace(s[n:])
	r, size := utf8.DecodeRuneInString(rest)
	// "12 - 15 players" is a range, not a number.
	if rest == "" || unicode.IsDigit(r) {
		return "", "", false
	}
	return string(unicode.ToUpper(r)) + rest[size:], label, true
}

func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

// The code words a text may hold, each counted once per word. A word is
// a run of text between spaces with its surrounding punctuation trimmed,
// and a backticked span is one word and one code word.
var (
	backticked = regexp.MustCompile("`[^`]+`")
	// --flag, -v, --count=3.
	flagWord = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9-]*(?:=\S*)?$`)
	// NAME=value, a.b=c.
	assignWord = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*=\S+$`)
	// item_numbered, BATON_REQUIRE_PG.
	snakeWord = regexp.MustCompile(`^[A-Za-z0-9]+(?:_[A-Za-z0-9]+)+$`)
	// plainWarnings, forType: two lower-case letters or more, a capital,
	// then a lower-case letter (macOS and iPhone are names).
	camelWord = regexp.MustCompile(`^[a-z]{2,}[A-Z][a-z]\w*$`)
	// ItemAddOut: three capitalised humps or more (GitHub and JavaScript
	// are names).
	pascalWord = regexp.MustCompile(`^[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+){2,}$`)
	// a.b(), cfg.ForType(typ), run().
	callWord = regexp.MustCompile(`^(?:[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)+\(.*\)?|[A-Za-z_]\w*\(\))$`)
	// item.add, cfg.Engine: a lower-case first part of two letters or
	// more (e.g. and i.e. are words).
	dottedWord = regexp.MustCompile(`^[a-z][A-Za-z0-9_]+(?:\.[A-Za-z_][A-Za-z0-9_]+)+$`)
	// main.go, README.md.
	fileWord = regexp.MustCompile(`\w\.(?:go|ts|tsx|js|jsx|mjs|json|md|py|rb|rs|java|kt|swift|c|h|cc|cpp|cs|sql|sh|bash|yaml|yml|toml|ini|css|scss|html|xml|txt|csv|lock|mod|proto|env|log)$`)
)

// codeOperators are the operators that make a word code.
var codeOperators = []string{"<=", ">=", "==", "!=", "&&", "||"}

// isCodeWord says the word w, its punctuation trimmed, is a code word.
func isCodeWord(w string) bool {
	for _, op := range codeOperators {
		if strings.Contains(w, op) {
			return true
		}
	}
	if strings.Contains(w, "/") && (strings.HasPrefix(w, "/") || strings.HasPrefix(w, "./") || strings.HasPrefix(w, "../") ||
		strings.HasPrefix(w, "~/") || strings.Count(w, "/") >= 2 && strings.ContainsFunc(w, unicode.IsLetter) || fileWord.MatchString(w)) {
		return true
	}
	for _, re := range []*regexp.Regexp{flagWord, assignWord, snakeWord, camelWord, pascalWord, callWord, dottedWord, fileWord} {
		if re.MatchString(w) {
			return true
		}
	}
	return false
}

// codeWords are the text's code words, in order, and its count of words.
func codeWords(text string) (code []string, words int) {
	for _, span := range backticked.FindAllString(text, -1) {
		code = append(code, span)
		words++
	}
	for _, w := range strings.Fields(backticked.ReplaceAllString(text, " ")) {
		w = strings.TrimRight(strings.TrimLeft(w, `"'([{“‘`), `"'.,;:!?]}”’`)
		// A closing parenthesis is punctuation unless the word opens one:
		// run() keeps its own.
		if !strings.Contains(w, "(") {
			w = strings.TrimRight(w, `)"'.,;:!?]}”’`)
		}
		if w == "" {
			continue
		}
		words++
		if isCodeWord(w) {
			code = append(code, w)
		}
	}
	return code, words
}

// mostlyCode says the text is mostly code words: three or more, and at
// least a third of its words.
func mostlyCode(text string) ([]string, bool) {
	code, words := codeWords(text)
	return code, len(code) >= 3 && 3*len(code) >= words
}

// plainWarnings are the warnings of an item's text or done_when as
// written, under field; what names it in the detail ("The text", "Done
// when"). An empty text gives none.
func plainWarnings(field, what, text string) []problem.Violation {
	if guardPlainSteps.Off() || strings.TrimSpace(text) == "" {
		return nil
	}
	var out []problem.Violation
	if rest, label, ok := numbered(text); ok {
		out = append(out, problem.Violation{Code: WarnNumbered, Field: field,
			Detail: fmt.Sprintf("%s starts with its own number, %q; the page numbers the steps. Without it: %q.", what, label, rest)})
	}
	if code, ok := mostlyCode(text); ok {
		shown := code
		if len(shown) > 3 {
			shown = shown[:3]
		}
		out = append(out, problem.Violation{Code: WarnCodeWords, Field: field,
			Detail: fmt.Sprintf("%s is mostly code words (%s): write the outcome a person outside the work understands, and put the code words in the step's detail or the ticket made from the step.",
				what, strings.Join(shown, ", "))})
	}
	return out
}
