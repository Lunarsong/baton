// Package lint is the redaction lint's default rules (appendix D1): pure
// functions over strings, which refuse absolute local paths, user names in
// structural positions, email addresses and tokens. It never restricts
// product or project names.
//
// Stage 4 of the write path runs Check on every string field of a write's
// input, outside the lock, and refuses a write with any match (422
// redaction_lint, appendix D4). The registry classes each string input field
// (D2): text and identifier fields are linted here, json fields have every
// string inside them linted as text, and secret fields are exempt by type.
//
// The rules run in Go's RE2 engine, whose time is linear in its input, plus
// linear scans of their own. The package depends on the standard library
// alone: a workspace's own rules and allow-list (Rules, ForWorkspace) are
// read through any Queryer, such as a store's pool or a command's
// transaction.
package lint

import (
	"sort"
	"strconv"
	"unicode/utf8"
)

// DefaultsVersion is the version of Baton's default rules (appendix D1):
// version 1 is D1's rules without known-key-prefix, and version 2 adds it
// (slice 4 plan, ruling 7). A workspace's ruleset names the defaults
// version it applies (Rules); the instance stream's events record this
// one as their lint_ruleset_version.
const DefaultsVersion = 2

// MaxMatches is how many matches a refusal lists (D4); the counts per rule
// cover all of them.
const MaxMatches = 20

// fieldFixes give the fixes a field's matches carry in place of their
// rule's, by the field's path in a write's input (UseFieldFix).
var fieldFixes = map[string]func() string{}

// UseFieldFix makes every match in the field at path carry what fix
// returns in place of its rule's fix, for a field whose value has a better
// way through than a rewrite: an error signature is sent with baton call
// --error-file. fix is called at each check; "" keeps the rule's. A
// confidential match keeps its neutral fix (D3). It is called from an init
// function, before any check runs.
func UseFieldFix(path string, fix func() string) { fieldFixes[path] = fix }

// Class is how a string field is linted (D2). The values are the registry's
// lint tags.
type Class string

const (
	// Text is free text: every rule applies.
	Text Class = "text"
	// Identifier is a value that must match ^[A-Za-z0-9._:-]{1,128}$ at
	// validation; the token and email rules still apply to it.
	Identifier Class = "identifier"
	// JSON marks a string found inside a json field (ticket fields). It is
	// linted as text, as is a field of no class or of an unknown one.
	JSON Class = "json"
	// Secret is a password, code or link token: exempt by type (E5).
	Secret Class = "secret"
)

// Field is one string to lint.
type Field struct {
	// Name is the field's path in the input as the caller sent it, such as
	// "title" or "fields.verification[0].evidence".
	Name  string
	Value string
	Class Class
	// Marks marks a field that takes host marks (an entry's body): a
	// path in a mark whose host the rules accept passes the path rules,
	// and a path rule's fix offers the marked form (marks.go).
	Marks bool
	// Code is the byte ranges of Value's code spans and code blocks
	// (mdref.Code), read with Marks: a mark there is code text to a
	// reader, not a mark, and the path rules apply to it.
	Code [][2]int
}

// Match is one finding.
type Match struct {
	Field string `json:"field"`
	// Line is the match's line in a text read by Rules.CheckText, from 1;
	// 0 for a field's value.
	Line int `json:"line,omitempty"`
	// Start and End are offsets in characters (Unicode code points) within
	// the field's value, End exclusive.
	Start int    `json:"start"`
	End   int    `json:"end"`
	Rule  string `json:"rule"`
	// Text is the matched text. A token rule's match is masked to its first
	// four characters plus its length, so a refusal never copies a secret
	// back to its sender; so is any other match that contains a token's
	// match. Other text longer than MaxTextChars is cut, ending in "…".
	Text    string `json:"match"`
	Rewrite string `json:"fix"`
}

// MaxTextChars bounds an unmasked match's Text, so that a refusal of 20
// matches stays small; the offsets still cover the whole match.
const MaxTextChars = 48

// Check runs every default rule, at DefaultsVersion, on every field and
// returns all matches, in field order, then by start offset, then in the
// order of the rule table.
func Check(fields []Field) []Match {
	var out []Match
	for _, f := range fields {
		out = append(out, checkField(f, DefaultsVersion, nil)...)
	}
	return out
}

// Summarise returns the first MaxMatches matches and the number of matches
// per rule, as a refusal lists them.
func Summarise(matches []Match) ([]Match, map[string]int) {
	listed := matches
	if len(listed) > MaxMatches && !guardOff("lint_cap") {
		listed = listed[:MaxMatches]
	}
	counted := matches
	if guardOff("lint_counts_all") {
		counted = listed
	}
	counts := map[string]int{}
	for _, m := range counted {
		counts[m.Rule]++
	}
	return listed, counts
}

// rulesFor returns the default rules a field of class c runs (D2), at
// every defaults version; checkField skips those a version lacks.
func rulesFor(c Class) []*rule {
	switch c {
	case Secret:
		if guardOff("lint_secret_exempt") {
			return rules
		}
		return nil
	case Identifier:
		if guardOff("lint_identifier_rules") {
			return nil
		}
		return identifierRules
	case Text:
		return rules
	default:
		// json, no class, or a class this package does not know: linted as
		// text, so a string is never let through by a missing tag.
		if guardOff("lint_other_classes") {
			return nil
		}
		return rules
	}
}

// hit is a match found by a rule, in byte offsets.
type hit struct {
	rule       *rule
	start, end int
	fix        string
	// homeName marks user-name's hit on a home path's account name.
	homeName bool
}

// checkField runs the default rules of defaults version v on the field,
// then a workspace's own rules and allow entries when ws is not nil.
func checkField(f Field, v int64, ws *Rules) []Match {
	var hits []hit
	t := &text{v: f.Value, defaults: v}
	for _, r := range rulesFor(f.Class) {
		if guardOff(r.guard) || !r.runs(v) {
			continue
		}
		for _, h := range r.find(t) {
			h.rule = r
			hits = append(hits, h)
		}
	}
	if f.Marks && f.Class != Identifier && f.Class != Secret {
		hits = markHits(f, hits, ws)
	}
	if ws != nil {
		hits = ws.ownHits(f, hits)
	}
	if len(hits) == 0 {
		return nil
	}
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.start != b.start {
			return a.start < b.start
		}
		if a.rule.order != b.rule.order {
			return a.rule.order < b.rule.order
		}
		return a.end < b.end
	})

	offsets := make([]int, 0, 2*len(hits))
	for _, h := range hits {
		offsets = append(offsets, h.start, h.end)
	}
	chars := charOffsets(f.Value, offsets)

	var secrets, confidential [][2]int
	for _, h := range hits {
		if h.rule.secret {
			secrets = append(secrets, [2]int{h.start, h.end})
		}
		if h.rule.confidential {
			confidential = append(confidential, [2]int{h.start, h.end})
		}
	}
	secretIndex := newSpanIndex(secrets)
	confidentialIndex := newSpanIndex(confidential)

	out := make([]Match, 0, len(hits))
	for _, h := range hits {
		shown := f.Value[h.start:h.end]
		fix := h.fix
		if ws != nil && ws.echoes(fix) && !guardOff("lint_confidential") {
			// A rewrite that would copy text a workspace rule matches.
			fix = fixOwnEcho
		}
		if ff, ok := fieldFixes[f.Name]; ok {
			if s := ff(); s != "" {
				fix = s
			}
		}
		switch {
		case confidentialIndex.overlaps(h.start, h.end) && !guardOff("lint_confidential"):
			// A confidential rule's match, or another rule's match that
			// holds one, carries no text and a neutral fix (D3).
			shown = ""
			fix = fixConfidential
		case h.rule.secret && !guardOff("lint_mask"):
			shown = mask(shown)
		case !h.rule.secret && secretIndex.overlaps(h.start, h.end) && !guardOff("lint_echo_mask"):
			shown = mask(shown)
		default:
			shown = cut(shown, MaxTextChars)
		}
		m := Match{Field: f.Name, Start: chars[h.start], End: chars[h.end], Rule: h.rule.id, Text: shown, Rewrite: fix}
		if guardOff("lint_char_offsets") {
			m.Start, m.End = h.start, h.end
		}
		out = append(out, m)
	}
	return out
}

// charOffsets maps each byte offset to its offset in characters, in one pass
// over the value.
func charOffsets(v string, offsets []int) map[int]int {
	sorted := append([]int(nil), offsets...)
	sort.Ints(sorted)
	out := make(map[int]int, len(sorted))
	pos, chars := 0, 0
	for _, off := range sorted {
		if _, done := out[off]; done {
			continue
		}
		chars += utf8.RuneCountInString(v[pos:off])
		pos = off
		out[off] = chars
	}
	return out
}

// mask keeps a token's first four characters and states its length:
// "bt_s…(57 characters)".
func mask(s string) string {
	n := utf8.RuneCountInString(s)
	keep := 4
	if n <= 2*keep {
		keep = 0 // too short to show any of it
	}
	i, prefix := 0, ""
	for _, r := range s {
		if i == keep {
			break
		}
		prefix += string(r)
		i++
	}
	return prefix + "…(" + strconv.Itoa(n) + " characters)"
}

// cut shortens s to at most max characters, the last of them "…".
func cut(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	i, n := 0, 0
	for i = range s {
		if n == max-1 {
			break
		}
		n++
	}
	return s[:i] + "…"
}
