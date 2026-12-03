package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/validation"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// Huma's own refusals (a request that fails its schema, a body over 1 MB or
// not JSON, a path no operation serves) become Baton problem documents with
// a fix, through huma.NewError, which this file replaces (plan section 2's
// status table):
//
//	400, 422 (a schema failure)      400 validation_failed, naming the field
//	404, 405                         404 not_found, pointing at the description
//	413 (a body over 1 MB)           413 too_large
//	415 (a body that is not JSON)    415 unsupported_media_type
//	500                              500 internal, counted
//
// Any other 4xx is 400 validation_failed, and any other 5xx is 500
// internal.
func init() {
	shortRules()
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		return &humaError{fromHuma("", nil, status, msg, errs)}
	}
	huma.NewErrorWithContext = func(hc huma.Context, status int, msg string, errs ...error) huma.StatusError {
		op, order := "", []string(nil)
		if hc != nil && hc.Operation() != nil {
			op = hc.Operation().OperationID
			order, _ = hc.Operation().Metadata[fieldOrder].([]string)
		}
		p := fromHuma(op, order, status, msg, errs)
		if p.Code == problem.CodeInternal && hc != nil {
			ctx := hc.Context()
			if e := engineFrom(ctx); e != nil && ctx.Err() == nil {
				e.Stats.RecordInternal(fmt.Sprintf("huma %d on %s %s: %s", status, hc.Method(), hc.URL().Path, describe(msg, errs)))
			}
		}
		return &humaError{p}
	}
}

// patternRule is the words of a broken pattern, the pattern after them.
const patternRule = "must match %s"

// shortRules sets the words the schema check writes for each broken rule
// (R295): each says the rule in the fewest words, since the violation names
// the field, so the worst body of every operation fits its refusal whole.
// Huma words a schema's rules when the schema is built, after init.
func shortRules() {
	validation.MsgExpectedMatchPattern = patternRule
	validation.MsgExpectedBePattern = "must be %s"
	// No < or >: a refusal's JSON writes each as six bytes.
	validation.MsgExpectedMinLength = "min length %d"
	validation.MsgExpectedMaxLength = "max length %d"
	validation.MsgExpectedMinimumNumber = "min %v"
	validation.MsgExpectedExclusiveMinimumNumber = "above %v"
	validation.MsgExpectedMaximumNumber = "max %v"
	validation.MsgExpectedExclusiveMaximumNumber = "below %v"
	validation.MsgExpectedNumberBeMultipleOf = "must be a multiple of %v"
	validation.MsgExpectedMinItems = "min %d items"
	validation.MsgExpectedMaxItems = "max %d items"
	validation.MsgExpectedMinProperties = "min %d properties"
	validation.MsgExpectedMaxProperties = "max %d properties"
	validation.MsgExpectedArrayItemsUnique = "items must be unique"
	validation.MsgExpectedOneOf = `must be one of "%s"`
	validation.MsgExpectedConst = "must be %v"
	validation.MsgExpectedRequiredProperty = "%s is required"
	validation.MsgExpectedDependentRequiredProperty = "%s is required with %s"
	for _, m := range []*string{&validation.MsgExpectedRFC3339DateTime, &validation.MsgExpectedRFC1123DateTime,
		&validation.MsgExpectedRFC3339Date, &validation.MsgExpectedRFC3339Time, &validation.MsgExpectedRFC5322Email,
		&validation.MsgExpectedRFC5322EmailBare, &validation.MsgExpectedRFC5890Hostname, &validation.MsgExpectedRFC2673IPv4,
		&validation.MsgExpectedRFC2373IPv6, &validation.MsgExpectedRFCIPAddr, &validation.MsgExpectedRFC3986URI,
		&validation.MsgExpectedRFC3986AbsoluteURI, &validation.MsgExpectedRFC4122UUID, &validation.MsgExpectedRFC6570URITemplate,
		&validation.MsgExpectedRFC6901JSONPointer, &validation.MsgExpectedRFC6901RelativeJSONPointer, &validation.MsgExpectedRegexp,
		&validation.MsgExpectedBase64String} {
		*m = strings.Replace(*m, "expected string to be ", "must be ", 1)
	}
}

// oneLimit says each limit once (R295): a field that breaks both its
// maximum length and a pattern that matches no more than that length keeps
// the pattern alone, as idempotency_key's ^[A-Za-z0-9._:-]{1,128}$ says
// its 128.
func oneLimit(vs []problem.Violation) []problem.Violation {
	most := map[string]int{}
	for _, v := range vs {
		if p, ok := strings.CutPrefix(v.Detail, strings.TrimSuffix(patternRule, "%s")); ok {
			if n, ok := patternMax(p); ok {
				most[v.Field] = n
			}
		}
	}
	var out []problem.Violation
	for _, v := range vs {
		var n int
		if _, err := fmt.Sscanf(v.Detail, validation.MsgExpectedMaxLength, &n); err == nil {
			if m, ok := most[v.Field]; ok && m == n {
				continue
			}
		}
		out = append(out, v)
	}
	return out
}

// knownFormats are the words for a pattern whose format has a name (R300):
// a violation of one says what the field must be, not the pattern. The
// ticket key gives its example, as R300 words it; the rest name their
// format alone, so ticket.transition's worst body, which breaks a ticket
// key, a proposal key and an idempotency key, fits its refusal whole. A
// pattern with no name keeps "must match P".
var knownFormats = map[string]string{
	api.PatternTicket:       "must be a ticket key, like PA-7",
	api.PatternProposal:     "must be a proposal key",
	api.PatternDecision:     "must be a decision key",
	api.PatternWorkspace:    "must be a workspace key",
	api.PatternHandle:       "must be a handle",
	api.PatternAttachmentID: "must be an attachment id",
	api.PatternEntryID:      "must be an entry id",
	api.PatternSectionID:    "must be a section id, like h12",
	api.PatternSectionRef:   "must be a section's number or id, like 3 or h12",
	api.PatternCommentID:    "must be a comment id",
	api.PatternAskID:        "must be an ask id",
}

// patternWords says what a field that breaks pattern must be: its format
// by name when the format has one (R300), else the pattern. PatternKey is
// an idempotency key only on idempotency_key: an evidence key and an id
// share its pattern. A batch's shorter key keeps its pattern, which says
// its 125.
func patternWords(field, pattern string) string {
	if name, ok := knownFormats[pattern]; ok {
		return name
	}
	if pattern == api.PatternKey && (field == "idempotency_key" || strings.HasSuffix(field, ".idempotency_key")) {
		return "must be an idempotency key"
	}
	return fmt.Sprintf(patternRule, pattern)
}

// namedFormats words each broken pattern by patternWords. It runs after
// oneLimit, which reads the pattern for its limit.
func namedFormats(vs []problem.Violation) []problem.Violation {
	for i, v := range vs {
		if p, ok := strings.CutPrefix(v.Detail, strings.TrimSuffix(patternRule, "%s")); ok {
			vs[i].Detail = patternWords(v.Field, p)
		}
	}
	return vs
}

// patternMax is the most characters an anchored pattern of classes,
// escapes and characters, each once or repeated {n} or {m,n} times,
// matches: ^[a-z0-9][a-z0-9._-]{0,39}$ matches 40. It is false for any
// other pattern, as one with a group, an alternative or an unbounded
// repeat.
func patternMax(p string) (int, bool) {
	body, ok := strings.CutPrefix(p, "^")
	if !ok || !strings.HasSuffix(body, "$") {
		return 0, false
	}
	body = strings.TrimSuffix(body, "$")
	n := 0
	for i := 0; i < len(body); {
		switch c := body[i]; {
		case c == '[':
			j := strings.IndexByte(body[i+1:], ']')
			if j < 0 || strings.ContainsRune(body[i+1:i+1+j], '\\') {
				return 0, false
			}
			i += j + 2
		case c == '\\':
			i += 2
		case strings.IndexByte("()|+*?{}$^", c) >= 0:
			return 0, false
		default:
			i++
		}
		times := 1
		switch {
		case i < len(body) && body[i] == '{':
			j := strings.IndexByte(body[i:], '}')
			if j < 0 {
				return 0, false
			}
			q := body[i+1 : i+j]
			if k := strings.IndexByte(q, ','); k >= 0 {
				q = q[k+1:]
			}
			m, err := strconv.Atoi(q)
			if err != nil {
				return 0, false
			}
			times, i = m, i+j+1
		case i < len(body) && body[i] == '?':
			i++
		case i < len(body) && (body[i] == '+' || body[i] == '*'):
			return 0, false
		}
		n += times
	}
	return n, true
}

// humaError is a Baton problem as Huma writes it: its status, its body (the
// problem document) and its content type.
type humaError struct{ p *problem.Problem }

func (e *humaError) Error() string                { return e.p.Error() }
func (e *humaError) GetStatus() int               { return e.p.Status }
func (e *humaError) ContentType(string) string    { return "application/problem+json" }
func (e *humaError) MarshalJSON() ([]byte, error) { return e.p.MarshalJSON() }

// Problem returns the Baton problem Huma writes.
func (e *humaError) Problem() *problem.Problem { return e.p }

// fromHuma maps one of Huma's refusals of operation op ("" when unknown),
// whose input declares its fields in order (declaredFields; nil when
// unknown), to a Baton problem.
func fromHuma(op string, order []string, status int, msg string, errs []error) *problem.Problem {
	switch {
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
		return schemaProblem(op, order, msg, errs)
	case status == http.StatusNotFound || status == http.StatusMethodNotAllowed:
		p := problem.NotFound("The path")
		p.Detail = "No operation serves this method and path."
		p.Fix = "The API is described at GET " + OpenAPIPath + ".json."
		return p
	case status == http.StatusRequestEntityTooLarge:
		return problem.TooLarge(fmt.Sprintf("The body is over the %d-byte limit.", MaxBody))
	case status == http.StatusUnsupportedMediaType:
		return problem.UnsupportedMediaType("The body is not JSON: " + describe(msg, errs))
	case status >= 400 && status < 500:
		p := problem.Validation("request", "The request was refused: "+describe(msg, errs))
		p.Fix = "Correct the request and resend."
		return p
	}
	return problem.Internal("The request failed inside the server.")
}

// questionOps are the operations whose refusal of a question over its 300
// characters, the one field at fault, says where the rest goes (BAT-119).
var questionOps = map[string]bool{"decision.raise": true, "decision.amend": true}

// schemaProblem is 400 validation_failed for a request to operation op
// that fails its schema: the first field at fault in field, and every one
// in violations, fitted in the order its input declares its fields.
func schemaProblem(op string, order []string, msg string, errs []error) *problem.Problem {
	var vs []problem.Violation
	for _, err := range errs {
		var d huma.ErrorDetailer
		if errors.As(err, &d) {
			ed := d.ErrorDetail()
			vs = append(vs, problem.Violation{Code: problem.CodeValidationFailed, Field: fieldName(ed.Location), Detail: ed.Message})
			continue
		}
		if err != nil {
			vs = append(vs, problem.Violation{Code: problem.CodeValidationFailed, Field: "body", Detail: err.Error()})
		}
	}
	// The refusal's field and detail name the first violation's field as
	// the violations list names it: grouped, so 50 bad keys are one
	// (finding budgets-05). A refusal of more than one broken rule lists
	// them.
	//
	// A body whose one fault is the expected_version its schema requires
	// (ticket.transition's, BAT-125) is 428 version_required, as core
	// answers an update without one.
	if len(vs) == 1 && vs[0].Detail == "expected_version is required" {
		return problem.VersionRequired()
	}
	several := len(vs) > 1
	vs = groupEntries(namedFormats(oneLimit(vs)))
	field := "body"
	if len(vs) > 0 {
		field = vs[0].Field
	}
	// Several name their fields alone: violations says each rule once
	// (R295).
	detail := msg
	switch {
	case len(vs) == 1:
		detail = vs[0].Field + ": " + vs[0].Detail
	case len(vs) > 1:
		detail = severalFields(vs)
	}
	if detail == "" {
		detail = "The request does not match the operation's schema."
	} else {
		detail = schemaDetail(detail)
	}
	p := problem.Validation(field, detail)
	if !several && questionOps[op] && field == "question" {
		var n int
		if _, err := fmt.Sscanf(vs[0].Detail, validation.MsgExpectedMaxLength, &n); err == nil {
			p.Fix = api.QuestionFix + " Then resend."
		}
	}
	if several {
		p.Fix = "Correct every field listed in violations and resend."
		p.Violations = vs
		p = fitSchemaRefusal(p, order)
	}
	return p
}

// schemaDetail is a schema refusal's detail naming what is at fault.
func schemaDetail(fault string) string {
	return "The request does not match the operation's schema: " + fault + "."
}

// severalFields is what is at fault in a schema refusal of several fields:
// the first's name and how many more.
func severalFields(vs []problem.Violation) string {
	return fmt.Sprintf("%s and %d more fields, each in violations", vs[0].Field, len(vs)-1)
}

var guardSchemaGroup = guard.Declare("schema_group",
	"a schema refusal lists one violation per list entry, property and rule at fault, so the 1.5 KB envelope leaves most of 50 bad workspace keys out")

// entryIndex is a list entry's index in a field's name: workspaces[3].
var entryIndex = regexp.MustCompile(`\[(\d+)\]`)

// unexpectedProperty is Huma's detail for a property the schema does not
// define.
const unexpectedProperty = "unexpected property"

// groupEntries makes a schema refusal's violations one per field, so that
// it names every broken rule within its envelope however long the lists
// and maps it checks (slice 1 ruling R14; finding budgets-05):
//   - the same rule broken on the same field is reported once (a list with
//     repeated entries breaks uniqueness once per repeat);
//   - a list's entries that break the same rule are one violation, naming
//     the entries that fit and counting the rest: "workspaces: 50 entries
//     (0, 1, 2 and 47 more): must be a workspace key";
//   - the properties of an object that its schema does not define are one
//     violation on the object, naming those that fit;
//   - the rules one field breaks are one violation, joined with "; ".
//
// Each keeps the place of its first violation.
func groupEntries(vs []problem.Violation) []problem.Violation {
	if guardSchemaGroup.Off() {
		return vs
	}
	type group struct {
		field, detail string
		first         string   // the first grouped violation's own field
		names         []string // entries or properties, when it groups them
		named         string   // what the names are: "entries", "unexpected properties"
	}
	var order []string
	groups := map[string]*group{}
	// A schema's violations carry no one_of, so the four texts identify one.
	type rule struct{ code, field, typ, detail string }
	seen := map[rule]bool{}
	add := func(key string, g *group, name string) {
		if have, ok := groups[key]; ok {
			have.names = append(have.names, name)
			return
		}
		if name != "" {
			g.names = []string{name}
		}
		groups[key] = g
		order = append(order, key)
	}
	for _, v := range vs {
		k := rule{v.Code, v.Field, v.Type, v.Detail}
		if seen[k] {
			continue
		}
		seen[k] = true
		if m := entryIndex.FindAllStringSubmatchIndex(v.Field, -1); len(m) > 0 {
			last := m[len(m)-1]
			field := v.Field[:last[0]]
			if rest := v.Field[last[1]:]; rest != "" {
				field += "[]" + rest
			}
			add("e\x00"+field+"\x00"+v.Detail, &group{field: field, first: v.Field, detail: v.Detail, named: "entries"}, v.Field[last[2]:last[3]])
			continue
		}
		if v.Detail == unexpectedProperty {
			parent, name := "body", v.Field
			if i := strings.LastIndexByte(v.Field, '.'); i >= 0 {
				parent, name = v.Field[:i], v.Field[i+1:]
			}
			add("p\x00"+parent, &group{field: parent, first: v.Field, detail: unexpectedProperty, named: "unexpected properties"}, core.CutSent(name, core.NameBytes))
			continue
		}
		add("v\x00"+v.Field+"\x00"+v.Detail, &group{field: v.Field, detail: v.Detail}, "")
	}
	// One violation per field, in order, joining the rules it breaks.
	var out []problem.Violation
	at := map[string]int{}
	for _, key := range order {
		g := groups[key]
		detail := g.detail
		switch {
		case len(g.names) > 1 && g.named == "entries":
			list, _ := core.KeyList(g.names, 40)
			detail = fmt.Sprintf("%d entries (%s): %s", len(g.names), list, g.detail)
		case len(g.names) > 1:
			list, _ := core.KeyList(g.names, 80)
			detail = fmt.Sprintf("%d %s: %s", len(g.names), g.named, list)
		case g.first != "":
			// One entry, or one unknown property, keeps its own field.
			g.field = g.first
		}
		if i, ok := at[g.field]; ok {
			out[i].Detail += "; " + detail
			continue
		}
		at[g.field] = len(out)
		out = append(out, problem.Violation{Code: problem.CodeValidationFailed, Field: g.field, Detail: detail})
	}
	return out
}

var guardSchemaFit = guard.Declare("schema_fit",
	"a schema refusal lists every field at fault, however many, past the 1.5 KB refusal envelope")

// fitSchemaRefusal fits a schema refusal to the 1.5 KB envelope (appendix
// C2; slice 1 ruling R14: the envelope wins), as core.FitViolations does:
// the violations it cannot hold are left out and counted under "omitted",
// and its fix says how many it lists and that the operation's schema, in
// the description, states every field's rules. A refusal that fits is
// returned as it is. One that does not lists its violations in order, the
// order its operation's input declares its fields (declaredFields; R424),
// each violation at its field's top-level name and a name the input does
// not declare last, so that what it leaves out are the last-declared
// fields; its field and detail name the first it lists.
func fitSchemaRefusal(p *problem.Problem, order []string) *problem.Problem {
	if guardSchemaFit.Off() || core.RefusalSize(p) <= core.RefusalBudget {
		return p
	}
	rank := make(map[string]int, len(order))
	for i, name := range order {
		if _, ok := rank[name]; !ok {
			rank[name] = i
		}
	}
	at := func(v problem.Violation) int {
		name := v.Field
		if i := strings.IndexAny(name, ".["); i >= 0 {
			name = name[:i]
		}
		if i, ok := rank[name]; ok {
			return i
		}
		return len(order)
	}
	r := *p
	r.Violations = slices.Clone(p.Violations)
	slices.SortStableFunc(r.Violations, func(a, b problem.Violation) int { return at(a) - at(b) })
	if len(r.Violations) > 1 && r.Violations[0].Field != p.Field {
		r.Field = r.Violations[0].Field
		r.Detail = schemaDetail(severalFields(r.Violations))
	}
	return core.FitViolations(&r, func(listed, all int) string {
		return fmt.Sprintf("Correct every field listed in violations and resend. violations lists %d of the %d; the operation's schema in GET %s.json states every field's rules.",
			listed, all, OpenAPIPath)
	})
}

// fieldOrder is the key under which an operation's Metadata holds the
// order its input declares its fields.
const fieldOrder = "baton.field_order"

// declaredFields is the order an input type declares its fields in, by
// the names a schema refusal gives them: its path, query and header
// parameters and its Body's members, as the type lists them.
func declaredFields(in any) []string {
	t := reflect.TypeOf(in)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		for _, where := range []string{"path", "query", "header"} {
			if name := f.Tag.Get(where); name != "" {
				out = append(out, name)
			}
		}
		body := f.Type
		for body.Kind() == reflect.Pointer {
			body = body.Elem()
		}
		if f.Name != "Body" || len(f.Index) != 1 || body.Kind() != reflect.Struct {
			continue
		}
		for _, m := range reflect.VisibleFields(body) {
			if !m.IsExported() || m.Anonymous {
				continue
			}
			switch name, _, _ := cutComma(m.Tag.Get("json")); name {
			case "-":
			case "":
				out = append(out, m.Name)
			default:
				out = append(out, name)
			}
		}
	}
	return out
}

// fieldName turns Huma's location of an error into the field's name as the
// caller sent it: body.title is title, path.ws is ws, query.limit is limit,
// body.labels[0] is labels[0], and body is the body as a whole.
func fieldName(location string) string {
	for _, prefix := range []string{"body.", "path.", "query.", "header.", "cookie."} {
		if rest, ok := strings.CutPrefix(location, prefix); ok && rest != "" {
			return rest
		}
	}
	if location == "" {
		return "body"
	}
	return location
}

// describe joins Huma's message and its errors' messages.
func describe(msg string, errs []error) string {
	parts := []string{}
	if msg != "" {
		parts = append(parts, msg)
	}
	for _, err := range errs {
		if err != nil {
			parts = append(parts, err.Error())
		}
	}
	if len(parts) == 0 {
		return "no detail"
	}
	return truncate(strings.Join(parts, "; "), 300)
}
