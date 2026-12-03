package namescan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// The residue scan (RS-I09; R115a, ruling 14). It
// reads stored data, never a rename table, and forbids every word of the
// matcher, case-insensitive, as any substring, everywhere but user text:
//   - every table, column, index, constraint and trigger name, the stored
//     schema text, and a fixture's table and column keys and its meta;
//   - every key, at any depth, of every JSON value (payloads, actor records
//     and JSON columns), but the keys the allowlist names as user text;
//   - every string of a JSON value, but at the allowlist's places;
//   - every other text column, whole, but the allowlist's whole columns.

// A Dataset is what the scan reads: a fixture, or a database.
type Dataset struct {
	Name string
	// Names are schema names and other stored names that are never user
	// text, each with where it was found: table and column names, index,
	// constraint and trigger names, the schema's stored text, a fixture's
	// meta.
	Names []Named
	// Tables hold the rows, by their stored table names.
	Tables []Table
}

// Named is one stored name and where it is.
type Named struct {
	Where string
	Text  string
}

// A Table is a table's rows: each a column-to-value map, values as JSON
// decodes them (strings, json.Number, bools, nil).
type Table struct {
	Name string
	Rows []map[string]any
}

// A Report is the scan's result: its findings, and how many strings at each
// allowlisted place held a word, which the conversion tool's check prints
// before any conversion (RC2-04).
type Report struct {
	Findings []Finding
	Allowed  map[string]int
	Values   int // strings read
}

// Residue scans one dataset.
func Residue(ds Dataset, m *Matcher) Report {
	r := Report{Allowed: map[string]int{}}
	for _, n := range ds.Names {
		for _, x := range m.Find([]byte(n.Text)) {
			r.Findings = append(r.Findings, Finding{Path: ds.Name, What: n.Where, Word: x.Word})
		}
	}
	for _, t := range ds.Tables {
		rules := Rows[t.Name]
		whole := map[string]bool{}
		for _, c := range rules.Whole {
			whole[c] = true
		}
		for i, row := range t.Rows {
			cols := make([]string, 0, len(row))
			for c := range row {
				cols = append(cols, c)
			}
			sort.Strings(cols)
			for _, c := range cols {
				s, ok := row[c].(string)
				if !ok {
					continue
				}
				r.Values++
				where := fmt.Sprintf("%s[%d].%s", t.Name, i, c)
				hit := func(what string, text string) {
					for _, x := range m.Find([]byte(text)) {
						r.Findings = append(r.Findings, Finding{Path: ds.Name, What: what, Word: x.Word})
					}
				}
				switch {
				case whole[c]:
					if m.Contains(s) {
						r.Allowed[t.Name+"."+c]++
					}
				case t.Name == "event" && c == "object_id" && contains(ObjectIDText, str(row["object_type"])):
					if m.Contains(s) {
						r.Allowed["event.object_id"]++
					}
				case t.Name == "event" && c == "payload":
					typ := str(row["type"])
					r.scanJSON(m, ds.Name, where, s, PayloadPlaces(typ), "event "+typ+" payload")
				default:
					places := rules.JSON[c]
					if len(places) == 1 && places[0] == BucketWho {
						fields := strings.Split(s, "|")
						for k, f := range fields {
							if k == 1 {
								if m.Contains(f) {
									r.Allowed[t.Name+"."+c+" who"]++
								}
								continue
							}
							hit(fmt.Sprintf("%s field %d", where, k+1), f)
						}
						continue
					}
					if _, ok := jsonValue(s); ok {
						r.scanJSON(m, ds.Name, where, s, places, t.Name+"."+c)
						continue
					}
					if len(places) == 1 && places[0] == Party {
						r.party(m, ds.Name, where, s, t.Name+"."+c)
						continue
					}
					hit(where, s)
				}
			}
		}
	}
	return r
}

func str(v any) string { s, _ := v.(string); return s }

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// jsonValue decodes s when it holds a JSON object or array.
func jsonValue(s string) (any, bool) {
	t := strings.TrimSpace(s)
	if t == "" || (t[0] != '{' && t[0] != '[') {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader([]byte(t)))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil || d.More() {
		return nil, false
	}
	return v, true
}

// party checks a party string: its prefix before the first colon may hold
// no word; the rest is user text.
func (r *Report) party(m *Matcher, name, where, s, place string) {
	prefix, rest, found := strings.Cut(s, ":")
	if !found {
		if m.Contains(s) {
			r.Allowed[place]++
		}
		return
	}
	for _, x := range m.Find([]byte(prefix)) {
		r.Findings = append(r.Findings, Finding{Path: name, What: where + " (a party's prefix)", Word: x.Word})
	}
	if m.Contains(rest) {
		r.Allowed[place]++
	}
}

// PayloadPlaces is an event type's places: its own and every payload's.
func PayloadPlaces(typ string) []string {
	return append(append([]string(nil), Payloads[typ]...), EveryPayload...)
}

// scanJSON walks one JSON text: every key not named as user text is
// checked, and every string not at an allowed place.
func (r *Report) scanJSON(m *Matcher, name, where, text string, places []string, place string) {
	v, ok := jsonValue(text)
	if !ok {
		for _, x := range m.Find([]byte(text)) {
			r.Findings = append(r.Findings, Finding{Path: name, What: where, Word: x.Word})
		}
		return
	}
	allow, deny, nearest := compile(places)
	partyRule := len(places) == 1 && places[0] == Party
	var walk func(v any, path []string)
	walk = func(v any, path []string) {
		switch x := v.(type) {
		case map[string]any:
			keys := make([]string, 0, len(x))
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				p := append(append([]string(nil), path...), k)
				if keyAllowed(p, allow, deny) {
					if m.Contains(k) {
						r.Allowed[place+" key "+strings.Join(p, ".")]++
					}
				} else {
					for _, h := range m.Find([]byte(k)) {
						r.Findings = append(r.Findings, Finding{Path: name, What: where + " key " + strings.Join(p, "."), Word: h.Word})
					}
				}
				walk(x[k], p)
			}
		case []any:
			p := append(append([]string(nil), path...), "[]")
			for _, e := range x {
				walk(e, p)
			}
		case string:
			r.Values++
			if partyRule {
				r.party(m, name, where+" "+strings.Join(path, "."), x, place)
				return
			}
			if allowed(path, allow, deny, nearest) {
				if m.Contains(x) {
					r.Allowed[place+" "+strings.Join(path, ".")]++
				}
				return
			}
			for _, h := range m.Find([]byte(x)) {
				r.Findings = append(r.Findings, Finding{Path: name, What: where + " at " + strings.Join(path, "."), Word: h.Word})
			}
		}
	}
	walk(v, nil)
}

// compile splits places into allowed patterns, denied patterns and nearest
// keys. A pattern is a list of segments, "[]" an array element.
func compile(places []string) (allow, deny [][]string, nearest []string) {
	for _, p := range places {
		switch {
		case p == Party || p == BucketWho:
		case strings.HasPrefix(p, "@"):
			nearest = append(nearest, p[1:])
		case strings.HasPrefix(p, "!"):
			deny = append(deny, segments(p[1:]))
		default:
			allow = append(allow, segments(p))
		}
	}
	return
}

// segments splits "a.b[].c" into ["a", "b", "[]", "c"]; "**" alone is a
// pattern of one segment.
func segments(p string) []string {
	var out []string
	for _, s := range strings.Split(p, ".") {
		n := 0
		for strings.HasSuffix(s, "[]") {
			s = strings.TrimSuffix(s, "[]")
			n++
		}
		if s != "" {
			out = append(out, s)
		}
		for ; n > 0; n-- {
			out = append(out, "[]")
		}
	}
	return out
}

// allowed reports whether a string at path is user text.
func allowed(path []string, allow, deny [][]string, nearest []string) bool {
	for _, d := range deny {
		if match(d, path) {
			return false
		}
	}
	for _, a := range allow {
		if match(a, path) {
			return true
		}
	}
	if len(nearest) > 0 {
		for i := len(path) - 1; i >= 0; i-- {
			if path[i] == "[]" {
				continue
			}
			return contains(nearest, path[i])
		}
	}
	return false
}

// keyAllowed reports whether the key ending path is user text: an allowed
// pattern whose last segment is "*" matches the path, the key included,
// and no denied one does. "**" and "@name" never make a key user text.
func keyAllowed(path []string, allow, deny [][]string) bool {
	for _, d := range deny {
		if match(d, path) {
			return false
		}
	}
	for _, a := range allow {
		if len(a) > 0 && a[len(a)-1] == "*" && match(a, path) {
			return true
		}
	}
	return false
}

// match reports whether pattern matches path exactly, with "*" for one key
// and a final "**" for any rest, none included.
func match(pattern, path []string) bool {
	for i, s := range pattern {
		if s == "**" && i == len(pattern)-1 {
			return true
		}
		if i >= len(path) {
			return false
		}
		switch {
		case s == "*":
			if path[i] == "[]" {
				return false
			}
		case s != path[i]:
			return false
		}
	}
	return len(pattern) == len(path)
}

// ReadFixture reads a JSON fixture in internal/apitest/testdata's form:
// {"meta": {...}, "logins": {...}, "tables": {"name": [rows]}}. Its meta,
// keys and values, and its table and column keys are stored names; logins
// (handles and passwords) are user text and are not read.
func ReadFixture(path string) (Dataset, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Dataset{}, err
	}
	var f struct {
		Meta   map[string]any              `json:"meta"`
		Tables map[string][]map[string]any `json:"tables"`
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&f); err != nil {
		return Dataset{}, fmt.Errorf("%s: %v", path, err)
	}
	if f.Tables == nil {
		return Dataset{}, fmt.Errorf("%s: no tables", path)
	}
	ds := Dataset{Name: path}
	metaKeys := make([]string, 0, len(f.Meta))
	for k := range f.Meta {
		metaKeys = append(metaKeys, k)
	}
	sort.Strings(metaKeys)
	for _, k := range metaKeys {
		ds.Names = append(ds.Names, Named{Where: "meta key " + k, Text: k})
		if s, ok := f.Meta[k].(string); ok {
			ds.Names = append(ds.Names, Named{Where: "meta " + k, Text: s})
		}
	}
	names := make([]string, 0, len(f.Tables))
	for t := range f.Tables {
		names = append(names, t)
	}
	sort.Strings(names)
	for _, t := range names {
		ds.Names = append(ds.Names, Named{Where: "table " + t, Text: t})
		cols := map[string]bool{}
		for _, row := range f.Tables[t] {
			for c := range row {
				cols[c] = true
			}
		}
		cl := make([]string, 0, len(cols))
		for c := range cols {
			cl = append(cl, c)
		}
		sort.Strings(cl)
		for _, c := range cl {
			ds.Names = append(ds.Names, Named{Where: "column " + t + "." + c, Text: c})
		}
		ds.Tables = append(ds.Tables, Table{Name: t, Rows: f.Tables[t]})
	}
	return ds, nil
}
