package workflow

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"baton/internal/problem"
)

// Field limits the config does not set itself.
const (
	// DefaultTextMax is a text field's limit when its definition gives no
	// max.
	DefaultTextMax = 4000
	// MaxTextField is the largest max a text field may declare.
	MaxTextField = 16384
	// ReasonMax is a move's reason limit (appendix C1).
	ReasonMax = 200
)

// ReasonType describes a move's reason as a refusal names it.
var ReasonType = fmt.Sprintf("text: at most %d characters", ReasonMax)

// ReferenceType describes a reference field as a refusal names it (R208).
const ReferenceType = "reference: a revision (7 to 40 hex characters), an http or https address, an entry or attachment id (e_…, at_…), or a tag name of at most 100 letters, digits, . _ - /"

// MaxTagChars is a reference's longest tag name.
const MaxTagChars = 100

// tagPattern is a reference's tag name: letters, digits, ".", "_", "-" and
// "/". A revision and an entry or attachment id are tag names in form.
var tagPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// ReferenceProblem reports why s is not a reference, or "" when it is: an
// http or https address of at most maxURL characters, or a tag name of at
// most MaxTagChars characters (a revision of 7 to 40 hex characters and an
// entry or attachment id are tag names in form).
func ReferenceProblem(s string, maxURL int) string {
	if u, err := url.Parse(s); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		if utf8.RuneCountInString(s) > maxURL {
			return fmt.Sprintf("is an address over %d characters", maxURL)
		}
		return ""
	}
	if !tagPattern.MatchString(s) {
		return "is not a revision, an http or https address, an entry or attachment id, or a tag name"
	}
	if n := utf8.RuneCountInString(s); n > MaxTagChars {
		return fmt.Sprintf("is a tag name of %d characters; at most %d", n, MaxTagChars)
	}
	return ""
}

// OneOfMet reports whether filled holds every field of at least one set;
// true when there are no sets.
func OneOfMet(sets [][]string, filled func(string) bool) bool {
	if len(sets) == 0 {
		return true
	}
	for _, set := range sets {
		all := true
		for _, f := range set {
			if !filled(f) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// OneOfText names a state's sets in words: "merged_revision, or result_ref";
// a set of several fields as "a and b".
func OneOfText(sets [][]string) string {
	parts := make([]string, 0, len(sets))
	for _, set := range sets {
		parts = append(parts, strings.Join(set, " and "))
	}
	return strings.Join(parts, ", or ")
}

// OneOfMissing lists each set's fields that filled reports empty, as
// "fields.<name>", in the sets' order: a violation's one_of and a target's
// needs_one_of.
func OneOfMissing(sets [][]string, filled func(string) bool) [][]string {
	out := make([][]string, 0, len(sets))
	for _, set := range sets {
		need := []string{}
		for _, name := range set {
			if !filled(name) {
				need = append(need, "fields."+name)
			}
		}
		out = append(out, need)
	}
	return out
}

// SplitOneOf parts a move's missing-field violations into the plain ones
// and those of its required_one_of sets, which one_of marks.
func SplitOneOf(missing []problem.Violation) (plain, oneOf []problem.Violation) {
	for _, v := range missing {
		if len(v.OneOf) > 0 {
			oneOf = append(oneOf, v)
		} else {
			plain = append(plain, v)
		}
	}
	return plain, oneOf
}

// setMissing lists the fields of set that missing names.
func setMissing(set []string, missing []problem.Violation) []string {
	var out []string
	for _, name := range set {
		for _, v := range missing {
			if v.Field == "fields."+name {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// NearestOneOf returns the violations of oneOf that the set with the
// fewest missing fields holds (the first such set): what a fix_call fills.
func NearestOneOf(sets [][]string, missing, oneOf []problem.Violation) []problem.Violation {
	best := -1
	for i, set := range sets {
		if best < 0 || len(setMissing(set, missing)) < len(setMissing(sets[best], missing)) {
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	var out []problem.Violation
	for _, name := range setMissing(sets[best], oneOf) {
		for _, v := range oneOf {
			if v.Field == "fields."+name {
				out = append(out, v)
			}
		}
	}
	return out
}

// OneOfForms shows each form of the resend, one per set, with the fields
// it misses: `"fields": {"merged_revision": "…"}, or "fields":
// {"result_ref": "…"}`.
func OneOfForms(cfg Config, sets [][]string, missing []problem.Violation) string {
	var forms []string
	for _, set := range sets {
		fields := map[string]any{}
		for _, name := range setMissing(set, missing) {
			fields[name] = Placeholder(cfg.Fields[name])
		}
		if len(fields) == 0 {
			continue
		}
		b, _ := json.Marshal(fields)
		forms = append(forms, `"fields": `+string(b))
	}
	return strings.Join(forms, ", or ")
}

// TypeText describes what a field holds, as a refusal names it: "revision:
// 7 to 40 hex characters", "table: check | result | evidence".
func TypeText(f Field) string {
	switch f.Type {
	case FieldRevision:
		return "revision: 7 to 40 hex characters"
	case FieldTable:
		return "table: " + strings.Join(f.Columns, " | ")
	case FieldEnum:
		return "enum: " + strings.Join(f.Values, " | ")
	case FieldURL:
		return "url: an http or https address"
	case FieldReference:
		return ReferenceType
	}
	max := f.Max
	if max <= 0 {
		max = DefaultTextMax
	}
	return fmt.Sprintf("text: at most %d characters", max)
}

// Filled reports whether a value counts as set for a required field: text
// that is not blank, or a table with at least one row holding a cell that
// is not blank. A row of no cells, or of blank cells only, fills nothing,
// so a guard such as in-review's verification cannot be passed with "[{}]".
// A value decoded from JSON is one of nil, string, []any or map[string]any.
// Every check of a required field, the evaluator's and ticket's, uses it.
func Filled(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return !Blank(x)
	case []any:
		if guardBlankRows.Off() {
			return len(x) > 0
		}
		for _, row := range x {
			if Filled(row) {
				return true
			}
		}
		return false
	case []map[string]any:
		if guardBlankRows.Off() {
			return len(x) > 0
		}
		for _, row := range x {
			if Filled(row) {
				return true
			}
		}
		return false
	case map[string]any:
		if guardBlankRows.Off() {
			return len(x) > 0
		}
		for _, cell := range x {
			if Filled(cell) {
				return true
			}
		}
		return false
	}
	return true
}

// Placeholder is the value a fix_call shows for a field the caller must
// fill: "…", one row of "…" for a table, or an enum's first value.
func Placeholder(f Field) any {
	switch {
	case f.Type == FieldTable:
		row := map[string]any{}
		for _, c := range f.Columns {
			row[c] = "…"
		}
		return []any{row}
	case f.Type == FieldEnum && len(f.Values) > 0:
		return f.Values[0]
	}
	return "…"
}

// didYouMean returns `; did you mean "x"?` for the closest of among to s,
// or "" when none is close. Validate bounds how often it searches
// (violations.suggest).
func didYouMean(s string, among []string) string {
	if c := Closest(s, among); c != "" {
		return fmt.Sprintf("; did you mean %q?", c)
	}
	return ""
}

// closeEdits is how many edits apart two names may be for one to be
// suggested for the other.
const closeEdits = 2

// Closest returns the name in among closest to s: equal but for case, or
// within two edits and shorter than s by edits. "" when none is close.
// Names longer than a config allows are never compared, so one comparison
// costs at most about 42 by 40 steps.
func Closest(s string, among []string) string {
	n := utf8.RuneCountInString(s)
	if n > MaxName+closeEdits {
		return ""
	}
	ls := []rune(strings.ToLower(s))
	best, bestD := "", closeEdits+1
	for _, a := range among {
		if a == s {
			continue
		}
		m := utf8.RuneCountInString(a)
		if m > MaxName || m-n > closeEdits || n-m > closeEdits {
			continue
		}
		if strings.EqualFold(a, s) {
			return a
		}
		d := distance(ls, []rune(strings.ToLower(a)), bestD-1)
		if d < bestD && d < n {
			best, bestD = a, d
		}
	}
	return best
}

// distance is the Levenshtein distance between two strings, in runes, when
// it is at most limit; otherwise some number above limit. It stops at the
// first row whose every entry is above limit, since later rows never fall.
func distance(a, b []rune, limit int) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		low := cur[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			low = min(low, cur[j])
		}
		if low > limit {
			return limit + 1
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
