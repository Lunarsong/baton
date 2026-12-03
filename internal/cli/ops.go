package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"baton/internal/app"
)

// opShown is one operation in `baton ops`.
type opShown struct {
	Name        string   `json:"name"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Credentials []string `json:"credentials"`
	Access      string   `json:"access"`
	HumanOnly   bool     `json:"human_only,omitempty"`
	Summary     string   `json:"summary"`
}

// opDescribed is one operation in `baton ops NAME --json`: its parameters
// and request body as the OpenAPI description gives them, references
// resolved.
type opDescribed struct {
	opShown
	Parameters  []any          `json:"parameters"`
	RequestBody *bodyDescribed `json:"request_body,omitempty"`
}

type bodyDescribed struct {
	ContentType string `json:"content_type"`
	Required    bool   `json:"required"`
	Schema      any    `json:"schema"`
}

// newOps is `baton ops [NAME]`: every operation this binary knows, with its
// method, path and the credentials that may call it, or one operation's
// fields.
func newOps(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "ops [OPERATION]",
		Short: "List the operations baton call can send, or describe one's fields",
		Long: `With no name, list every operation baton call can send: its method, path and
the credentials that may call it.

With a name, describe that operation: its method, path, credentials and
access, then its path, query and header parameters and its body's fields,
nested ones as options[].images[].caption, each with its type, limits,
whether it is required and its description. They come from the OpenAPI
description the server publishes at /v1/openapi.json, built here from the same
contract. --json prints the operation's parameters and request schema, with
every reference resolved. An unknown name exits 1 and names the nearest.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				return describeOp(cmd.OutOrStdout(), g, args[0])
			}
			var out []opShown
			for _, s := range operations().Specs() {
				out = append(out, shown(s.Name))
			}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), out)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 2, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "OPERATION\tMETHOD\tPATH\tCREDENTIALS")
			for _, o := range out {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", o.Name, o.Method, o.Path, strings.Join(o.Credentials, ", "))
			}
			return tw.Flush()
		},
	}
}

// shown is a known operation's line in baton ops.
func shown(name string) opShown {
	s, _ := operations().Spec(name)
	return opShown{Name: s.Name, Method: s.Method, Path: s.Path, Credentials: s.Creds.Kinds(),
		Access: s.Access.String(), HumanOnly: s.IsFloor(), Summary: s.Summary}
}

// describeOp prints one operation's fields.
func describeOp(w io.Writer, g *Globals, name string) error {
	if _, ok := operations().Spec(name); !ok {
		var names []string
		for _, s := range operations().Specs() {
			names = append(names, s.Name)
		}
		if near := nearest(name, names); len(near) > 0 {
			return fmt.Errorf("no operation %q; the nearest: %s (baton ops lists them all)", name, strings.Join(near, ", "))
		}
		return fmt.Errorf("no operation %q: baton ops lists them", name)
	}
	doc, err := openAPIDoc()
	if err != nil {
		return err
	}
	op := doc.ops[name]
	if op == nil {
		return fmt.Errorf("the OpenAPI description has no operation %s", name)
	}
	d := opDescribed{opShown: shown(name), Parameters: []any{}}
	if ps, ok := op["parameters"].([]any); ok {
		for _, p := range ps {
			d.Parameters = append(d.Parameters, doc.resolve(p, map[string]bool{}))
		}
	}
	if rb, ok := doc.resolve(op["requestBody"], map[string]bool{}).(map[string]any); ok {
		content, _ := rb["content"].(map[string]any)
		var types []string
		for t := range content {
			types = append(types, t)
		}
		sort.Strings(types)
		if len(types) > 0 {
			mt, _ := content[types[0]].(map[string]any)
			req, _ := rb["required"].(bool)
			d.RequestBody = &bodyDescribed{ContentType: types[0], Required: req, Schema: mt["schema"]}
		}
	}
	if g.JSON {
		return printJSON(w, d)
	}
	return printDescribed(w, d)
}

// printDescribed prints an operation's description as text.
func printDescribed(w io.Writer, d opDescribed) error {
	access := d.Access
	if d.HumanOnly {
		access += ", a person only"
	}
	fmt.Fprintf(w, "%s  %s %s\n  %s\n  credentials: %s\n  access: %s\n", d.Name, d.Method, d.Path, d.Summary,
		strings.Join(d.Credentials, ", "), access)
	for _, in := range []string{"path", "query", "header"} {
		var lines []fieldLine
		for _, p := range d.Parameters {
			pm, _ := p.(map[string]any)
			if pm["in"] != in {
				continue
			}
			s, _ := pm["schema"].(map[string]any)
			req, _ := pm["required"].(bool)
			name, _ := pm["name"].(string)
			desc, _ := pm["description"].(string)
			lines = append(lines, field(name, s, req, desc))
		}
		if len(lines) > 0 {
			fmt.Fprintf(w, "\n%s parameters\n", strings.ToUpper(in[:1])+in[1:])
			writeFields(w, lines)
		}
	}
	if d.RequestBody == nil {
		fmt.Fprintln(w, "\nNo body.")
		return nil
	}
	fmt.Fprintf(w, "\nBody (%s)\n", d.RequestBody.ContentType)
	var lines []fieldLine
	if s, ok := d.RequestBody.Schema.(map[string]any); ok {
		fields("", s, &lines)
	}
	writeFields(w, lines)
	return nil
}

// fieldLine is one field: its name, its type and limits, and what it is.
type fieldLine struct{ name, kind, desc string }

func writeFields(w io.Writer, lines []fieldLine) {
	for _, l := range lines {
		fmt.Fprintf(w, "  %s  %s\n", l.name, l.kind)
		if l.desc != "" {
			fmt.Fprintf(w, "      %s\n", l.desc)
		}
	}
}

// fields appends a line for each property of the object s, required ones
// first, each followed by its own fields: an object's, as name.field, and
// an array's or a map's items', as name[].field and name.*.field.
func fields(prefix string, s map[string]any, lines *[]fieldLine) {
	props, _ := s["properties"].(map[string]any)
	required := map[string]bool{}
	if rs, ok := s["required"].([]any); ok {
		for _, r := range rs {
			if n, ok := r.(string); ok {
				required[n] = true
			}
		}
	}
	var names []string
	for n := range props {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if required[names[i]] != required[names[j]] {
			return required[names[i]]
		}
		return names[i] < names[j]
	})
	for _, n := range names {
		p, _ := props[n].(map[string]any)
		desc, _ := p["description"].(string)
		*lines = append(*lines, field(prefix+n, p, required[n], desc))
		if _, ok := p["properties"]; ok {
			fields(prefix+n+".", p, lines)
		}
		if it, ok := p["items"].(map[string]any); ok {
			if _, ok := it["properties"]; ok {
				fields(prefix+n+"[].", it, lines)
			}
		}
		if ap, ok := p["additionalProperties"].(map[string]any); ok {
			if _, ok := ap["properties"]; ok {
				fields(prefix+n+".*.", ap, lines)
			}
		}
	}
}

// field is one field's line: its type, then required, its limits, its
// values, its pattern and its default.
func field(name string, s map[string]any, required bool, desc string) fieldLine {
	notes := []string{typeOf(s)}
	if required {
		notes = append(notes, "required")
	}
	for _, l := range [][3]string{{"minLength", "maxLength", "characters"}, {"minItems", "maxItems", "items"},
		{"minProperties", "maxProperties", "entries"}, {"minimum", "maximum", ""}} {
		if sp := span(s[l[0]], s[l[1]], l[2]); sp != "" {
			notes = append(notes, sp)
		}
	}
	if u, _ := s["uniqueItems"].(bool); u {
		notes = append(notes, "unique")
	}
	if e, ok := s["enum"].([]any); ok {
		var vs []string
		for _, v := range e {
			vs = append(vs, fmt.Sprint(v))
		}
		notes = append(notes, "one of "+strings.Join(vs, ", "))
	}
	if p, ok := s["pattern"].(string); ok {
		notes = append(notes, "pattern "+p)
	}
	if v, ok := s["default"]; ok {
		notes = append(notes, "default "+fmt.Sprint(v))
	}
	return fieldLine{name: name, kind: strings.Join(notes, ", "), desc: desc}
}

// typeOf names a schema's type: null left out, an array's items' and a
// map's values' named after it, and a string's format in brackets.
func typeOf(s map[string]any) string {
	var t string
	switch v := s["type"].(type) {
	case string:
		t = v
	case []any:
		for _, x := range v {
			if x != "null" {
				t = fmt.Sprint(x)
			}
		}
	}
	if t == "" {
		t = "any"
		if _, ok := s["properties"]; ok {
			t = "object"
		}
	}
	switch {
	case t == "array":
		if it, ok := s["items"].(map[string]any); ok {
			t = "array of " + typeOf(it)
		}
	case t == "object":
		if ap, ok := s["additionalProperties"].(map[string]any); ok {
			t = "map of " + typeOf(ap)
		}
	}
	if f, ok := s["format"].(string); ok {
		t += " (" + f + ")"
	}
	return t
}

// span says a pair of limits: "1 to 300 characters", "at most 8 items".
func span(lo, hi any, unit string) string {
	l, hasLo := lo.(float64)
	h, hasHi := hi.(float64)
	n := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	var s string
	switch {
	case hasLo && hasHi && l == h:
		s = "exactly " + n(l)
	case hasLo && hasHi:
		s = n(l) + " to " + n(h)
	case hasHi:
		s = "at most " + n(h)
	case hasLo && !(l == 0 && unit != ""):
		s = "at least " + n(l)
	default:
		return ""
	}
	if unit != "" {
		s += " " + unit
	}
	return s
}

// nearest names the operations nearest to a name that is none: those a
// few edits away, and those that contain it, closest first, at most five.
func nearest(name string, names []string) []string {
	type cand struct {
		name string
		d    int
	}
	var cs []cand
	for _, n := range names {
		d := editDistance(name, n)
		if d <= max(2, len(name)/4) || len(name) >= 3 && strings.Contains(n, name) {
			cs = append(cs, cand{n, d})
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].d != cs[j].d {
			return cs[i].d < cs[j].d
		}
		return cs[i].name < cs[j].name
	})
	var out []string
	for i := 0; i < len(cs) && i < 5; i++ {
		out = append(out, cs[i].name)
	}
	return out
}

// editDistance is the Levenshtein distance between a and b, in bytes.
func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// openAPI is the OpenAPI description the server publishes, built from the
// contract this binary has: its operations by name, and its schemas.
type openAPI struct {
	ops     map[string]map[string]any
	schemas map[string]any
}

var (
	openAPIOnce sync.Once
	openAPIRead *openAPI
	openAPIErr  error
)

func openAPIDoc() (*openAPI, error) {
	openAPIOnce.Do(func() {
		b, err := app.OpenAPI(operations())
		if err != nil {
			openAPIErr = fmt.Errorf("building the OpenAPI description: %w", err)
			return
		}
		var doc struct {
			Paths      map[string]map[string]map[string]any `json:"paths"`
			Components struct {
				Schemas map[string]any `json:"schemas"`
			} `json:"components"`
		}
		if err := json.Unmarshal(b, &doc); err != nil {
			openAPIErr = fmt.Errorf("reading the OpenAPI description: %w", err)
			return
		}
		o := &openAPI{ops: map[string]map[string]any{}, schemas: doc.Components.Schemas}
		for _, methods := range doc.Paths {
			for _, op := range methods {
				if id, ok := op["operationId"].(string); ok {
					o.ops[id] = op
				}
			}
		}
		openAPIRead = o
	})
	return openAPIRead, openAPIErr
}

// resolve returns v with each $ref replaced by the schema it names, the
// referring schema's own keywords (its description) kept over the named
// one's. A reference inside the schema it names is left as it is.
func (o *openAPI) resolve(v any, seen map[string]bool) any {
	switch v := v.(type) {
	case map[string]any:
		out := map[string]any{}
		if ref, ok := v["$ref"].(string); ok {
			name := strings.TrimPrefix(ref, "#/components/schemas/")
			if target, found := o.schemas[name]; found && !seen[name] {
				seen[name] = true
				if m, ok := o.resolve(target, seen).(map[string]any); ok {
					for k, x := range m {
						out[k] = x
					}
				}
				delete(seen, name)
			} else {
				out["$ref"] = ref
			}
		}
		for k, x := range v {
			if k != "$ref" {
				out[k] = o.resolve(x, seen)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = o.resolve(x, seen)
		}
		return out
	}
	return v
}
