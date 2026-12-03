package ticket

import (
	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/template"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"baton/internal/problem"
	"baton/internal/workflow"
)

// Field limits beyond the config's (plan section 5): a text field without
// its own max, a table's rows and each cell, and a URL.
const (
	DefaultTextMax = 4000
	MaxTableRows   = 50
	MaxCellChars   = 1000
	MaxURLChars    = 2000
)

var revisionPattern = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

var guardReferenceForm = guard.Declare("reference_form",
	"a reference field takes any text, so a done ticket's result_ref may be a sentence, a file path or a blank")

var guardReferenceLookup = guard.Declare("reference_lookup",
	"a reference field takes any entry or attachment id, so a done ticket's result_ref may name another ticket's entry or none at all")

// entryIDForm and attachmentIDForm are an entry's and an attachment's id,
// in any case: a reference of either form names one of the ticket's own,
// looked up as idOf writes it (R208). Other text of the prefix, such as
// e_release, is a tag name.
var (
	entryIDForm      = regexp.MustCompile(`(?i)^e_[0-9A-HJKMNP-TV-Z]{26}$`)
	attachmentIDForm = regexp.MustCompile(`(?i)^at_[0-9A-HJKMNP-TV-Z]{26}$`)
)

// idOf writes a reference of an id form as ids are stored: the prefix in
// lower case and the rest in upper case.
func idOf(s string) string {
	prefix, rest, _ := strings.Cut(s, "_")
	return strings.ToLower(prefix) + "_" + strings.ToUpper(rest)
}

// checkRefs refuses each reference field in set whose value is an entry or
// attachment id that is not on the ticket ticketID (422 invalid_reference,
// naming the field). A ticket being created ("") has none yet.
func checkRefs(c *core.Cmd, cfg *workflow.Config, ticketID string, set map[string]any) ([]*problem.Problem, error) {
	if guardReferenceLookup.Off() {
		return nil, nil
	}
	var out []*problem.Problem
	for _, name := range sortedKeys(set) {
		s, ok := set[name].(string)
		if f, def := cfg.Fields[name]; !ok || !def || f.Type != workflow.FieldReference {
			continue
		}
		var q, what string
		switch {
		case entryIDForm.MatchString(s):
			q, what = "SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND ticket_id = ? AND id = ?", "entry"
		case attachmentIDForm.MatchString(s):
			q, what = "SELECT COUNT(*) FROM attachment WHERE workspace_id = ? AND ticket_id = ? AND id = ?", "attachment"
		default:
			continue
		}
		n := 0
		if ticketID != "" {
			if err := c.Q.QueryRowContext(c.Ctx, q, c.WS, ticketID, idOf(s)).Scan(&n); err != nil {
				return nil, err
			}
		}
		if n == 0 {
			p := problem.InvalidReference(fmt.Sprintf("fields.%s names %s, which is no %s of this ticket.", name, s, what),
				"Name an entry or attachment of this ticket, a revision, an http or https address or a tag name.")
			p.Field = "fields." + name
			out = append(out, p)
		}
	}
	return out, nil
}

var (
	guardViewOneOf = guard.Declare("fields_missing_one_of",
		"a ticket in a state whose required_one_of sets it fills none of is not flagged fields_missing")
	guardStayFilledOneOf = guard.Declare("stay_filled_one_of",
		"ticket.update may empty the field that leaves a ticket filling none of its state's required_one_of sets")
	guardInitialOneOf = guard.Declare("initial_one_of",
		"ticket.create makes a ticket that fills none of the initial state's required_one_of sets")
)

// ruleNames names the config's members a refusal's fields come from:
// "required_fields", and "required_fields and required_one_of" when a
// set's field is among them.
func ruleNames(oneOf []problem.Violation) string {
	if len(oneOf) > 0 {
		return "required_fields and required_one_of"
	}
	return "required_fields"
}

// setViolations reports, when fields fills none of state's required_one_of
// sets, each field the sets miss that skip does not exclude, as a
// required_fields_missing violation whose detail names the sets and whose
// one_of holds each set's missing fields, as a move reports them (R208).
func setViolations(cfg *workflow.Config, state workflow.State, fields map[string]any, skip func(string) bool) []problem.Violation {
	filled := func(name string) bool { return workflow.Filled(fields[name]) }
	if len(state.RequiredOneOf) == 0 || workflow.OneOfMet(state.RequiredOneOf, filled) {
		return nil
	}
	sets := workflow.OneOfMissing(state.RequiredOneOf, filled)
	detail := state.Name + " needs " + workflow.OneOfText(state.RequiredOneOf)
	var out []problem.Violation
	seen := map[string]bool{}
	for _, set := range state.RequiredOneOf {
		for _, name := range set {
			if filled(name) || seen[name] || skip(name) {
				continue
			}
			seen[name] = true
			out = append(out, problem.Violation{Code: problem.CodeRequiredFieldsMissing, Field: "fields." + name,
				Type: typeText(cfg.Fields[name]), Detail: detail, OneOf: sets})
		}
	}
	return out
}

// typeText describes what a field holds, as a refusal names it: "revision:
// 7 to 40 hex characters", "table: check | result | evidence".
func typeText(f workflow.Field) string {
	switch f.Type {
	case fieldNumber:
		return "number"
	case workflow.FieldRevision:
		return "revision: 7 to 40 hex characters"
	case workflow.FieldTable:
		return fmt.Sprintf("table: %s", strings.Join(f.Columns, " | "))
	case workflow.FieldEnum:
		return fmt.Sprintf("enum: %s", strings.Join(f.Values, " | "))
	case workflow.FieldURL:
		return "url: an http or https address"
	case workflow.FieldReference:
		return workflow.ReferenceType
	}
	return fmt.Sprintf("text: at most %d characters", textMax(f))
}

func textMax(f workflow.Field) int {
	if f.Max > 0 {
		return f.Max
	}
	return DefaultTextMax
}

// checkValue reports why v does not fit field f, or "" when it does. A nil
// value clears the field and always fits.
func checkValue(f workflow.Field, v any) string {
	if v == nil {
		return ""
	}
	if f.Type == fieldNumber {
		switch v.(type) {
		case float64, json.Number, int, int64:
			return ""
		}
		return "is not a number"
	}
	switch f.Type {
	case workflow.FieldTable:
		rows, ok := v.([]any)
		if !ok {
			return "is not a table: send a list of rows, each an object of the columns"
		}
		if len(rows) > MaxTableRows {
			return fmt.Sprintf("has %d rows; at most %d", len(rows), MaxTableRows)
		}
		for i, r := range rows {
			obj, ok := r.(map[string]any)
			if !ok {
				return fmt.Sprintf("row %d is not an object of the columns", i+1)
			}
			for col, cell := range obj {
				if !contains(f.Columns, col) {
					return fmt.Sprintf("row %d has the column %q, which the table does not define", i+1, col)
				}
				s, ok := cell.(string)
				if !ok {
					return fmt.Sprintf("row %d, column %s is not text", i+1, col)
				}
				if utf8.RuneCountInString(s) > MaxCellChars {
					return fmt.Sprintf("row %d, column %s is over %d characters", i+1, col, MaxCellChars)
				}
			}
		}
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return "is not text"
	}
	switch f.Type {
	case workflow.FieldRevision:
		if !revisionPattern.MatchString(s) {
			return "is not 7 to 40 hex characters"
		}
	case workflow.FieldEnum:
		if !contains(f.Values, s) {
			return fmt.Sprintf("is not one of %s", strings.Join(f.Values, ", "))
		}
	case workflow.FieldURL:
		if utf8.RuneCountInString(s) > MaxURLChars {
			return fmt.Sprintf("is over %d characters", MaxURLChars)
		}
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "is not an http or https address"
		}
	case workflow.FieldReference:
		if guardReferenceForm.Off() {
			return ""
		}
		return workflow.ReferenceProblem(s, MaxURLChars)
	default:
		if n := utf8.RuneCountInString(s); n > textMax(f) {
			return fmt.Sprintf("has %d characters; at most %d", n, textMax(f))
		}
	}
	return ""
}

// placeholder is the value a fix_call shows for a field the caller must
// fill: "…", or one row of "…" for a table.
func placeholder(f workflow.Field) any {
	if f.Type == workflow.FieldTable {
		row := map[string]any{}
		for _, c := range f.Columns {
			row[c] = "…"
		}
		return []any{row}
	}
	if f.Type == workflow.FieldEnum && len(f.Values) > 0 {
		return f.Values[0]
	}
	return "…"
}

// checkFields reports every field in set that the config does not define
// (422 invalid_reference) or whose value does not fit its type (400
// validation_failed), as violations named "fields.<name>". The server's
// own fields (builtinField) are checked as a ticket of type typ holds
// them, creating or not.
func checkFields(cfg *workflow.Config, typ string, creating bool, set map[string]any) []*problem.Problem {
	var out []*problem.Problem
	for _, name := range sortedKeys(set) {
		if builtinField(name) {
			if p := checkBuiltin(cfg, typ, name, set[name], creating); p != nil {
				out = append(out, p)
			}
			continue
		}
		f, ok := cfg.Fields[name]
		if !ok {
			p := problem.InvalidReference(fmt.Sprintf("The config defines no field %q%s.", name, didYouMean(name, fieldNames(cfg))),
				"Use a field the workspace config defines, or ask an admin to define it.")
			p.Field = "fields." + name
			out = append(out, p)
			continue
		}
		if why := checkValue(f, set[name]); why != "" {
			p := problem.Validation("fields."+name, fmt.Sprintf("fields.%s %s (%s).", name, why, typeText(f)))
			out = append(out, p)
		}
	}
	return out
}

func fieldNames(cfg *workflow.Config) []string {
	out := make([]string, 0, len(cfg.Fields))
	for n := range cfg.Fields {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// humanOnlyField reports whether a field only a human in a web session may
// write (writable_by: human, or named in human_only_fields; appendix E4).
func humanOnlyField(cfg *workflow.Config, name string) bool {
	return cfg.FieldHumanOnly(name)
}

// humanOnlyAttr reports whether a ticket attribute (priority, title, type,
// labels, assignees) is human-only after creation in this config.
func humanOnlyAttr(cfg *workflow.Config, attr string) bool {
	return contains(cfg.HumanOnlyFields, attr)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// didYouMean returns `; did you mean "x"?` for the closest candidate within
// a small edit distance, ignoring case, or "".
func didYouMean(got string, candidates []string) string {
	best, bestD := "", 1<<30
	g := strings.ToLower(got)
	for _, c := range candidates {
		d := editDistance(g, strings.ToLower(c))
		if d < bestD {
			best, bestD = c, d
		}
	}
	limit := 2
	if n := utf8.RuneCountInString(got); n <= 4 {
		limit = 1
	}
	if best == "" || bestD > limit {
		return ""
	}
	return fmt.Sprintf("; did you mean %q?", best)
}

// editDistance is the Levenshtein distance between a and b, in characters.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) > 64 || len(rb) > 64 {
		if a == b {
			return 0
		}
		return 1 << 20
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// cutRunes cuts s to at most n characters, reporting whether it cut.
func cutRunes(s string, n int) (string, bool) {
	if n < 0 {
		n = 0
	}
	if utf8.RuneCountInString(s) <= n {
		return s, false
	}
	i, count := 0, 0
	for i < len(s) && count < n {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		count++
	}
	return s[:i], true
}

// cutValue cuts every text inside a field value to at most n characters and
// a table to at most rows rows (rows < 0 keeps every row). It returns the
// cut value and whether anything was cut.
func cutValue(v any, n, rows int) (any, bool) {
	switch x := v.(type) {
	case string:
		return cutRunes(x, n)
	case []any:
		cut := false
		list := x
		if rows >= 0 && len(list) > rows {
			list, cut = list[:rows], true
		}
		out := make([]any, len(list))
		for i, e := range list {
			var c bool
			out[i], c = cutValue(e, n, rows)
			cut = cut || c
		}
		return out, cut
	case map[string]any:
		out := make(map[string]any, len(x))
		cut := false
		for k, e := range x {
			var c bool
			out[k], c = cutValue(e, n, rows)
			cut = cut || c
		}
		return out, cut
	}
	return v, false
}

// copyFields returns a shallow copy of a fields map.
func copyFields(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// fieldNumber is a template field's number type (slice 4 plan, ruling 11).
const fieldNumber = api.FieldNumber

// withTemplate adds a template version's fields to the space's config, so
// the field checks, the human-only floor and the fix calls of a ticket
// made from it read them as the config's own; a field the config defines
// keeps the config's definition, which the template matches.
func (sp *space) withTemplate(v *template.Version) {
	if v == nil {
		return
	}
	merged := make(map[string]workflow.Field, len(sp.Config.Fields))
	for k, f := range sp.Config.Fields {
		merged[k] = f
	}
	for k, f := range v.ConfigFields() {
		if _, ok := merged[k]; !ok {
			merged[k] = f
		}
	}
	sp.Config.Fields = merged
}

// ticketTemplate reads the template version a ticket was created from, or
// nil.
func ticketTemplate(c *core.Cmd, ticketID string) (*template.Version, error) {
	var id string
	err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(template_version_id, '') FROM ticket WHERE workspace_id = ? AND id = ?", c.WS, ticketID).Scan(&id)
	if err != nil || id == "" {
		return nil, err
	}
	return template.ByID(c.Ctx, c.Q, c.WS, id)
}

var guardFieldImmutable = guard.Declare("template_field_immutable",
	"a template's immutable field may be changed once it is set")

// checkImmutable refuses a change to a field the ticket's template makes
// immutable, once it holds a value (422 field_immutable).
func checkImmutable(v *template.Version, old, set map[string]any) []*problem.Problem {
	if v == nil || guardFieldImmutable.Off() {
		return nil
	}
	var out []*problem.Problem
	for _, name := range sortedKeys(set) {
		if !v.Immutable(name) || old[name] == nil || sameValue(old[name], set[name]) {
			continue
		}
		out = append(out, problem.FieldImmutable("fields."+name, fmt.Sprintf("fields.%s is set, and template %s makes it immutable: once set it never changes.",
			name, v.Key)))
	}
	return out
}
