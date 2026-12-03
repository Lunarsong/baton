package registry

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// The shape of an operation's input and output types. Huma's conventions
// apply:
//   - path, query and header parameters are fields tagged path:"name",
//     query:"name" and header:"name";
//   - the request body is the field named Body; a type without one (core's
//     test operations) has its json-tagged fields as the body;
//   - idempotency_key (string) and expected_version (*int64) are members of
//     the body;
//   - a response body is the output's Body field, or the whole output.

// Param is one path, query or header parameter of an input type.
type Param struct {
	In    string // path, query or header
	Name  string
	Index []int
}

// Shape is where an input type keeps its parameters, body, key and version.
type Shape struct {
	Type   reflect.Type // the struct type
	Params []Param
	// Body is the index of the Body field; nil when the type's own json
	// fields are the body.
	Body []int
	// Key and Version are the indexes of idempotency_key and
	// expected_version, nil when absent.
	Key, Version []int
}

// InputShape describes an input type: a struct or a pointer to one.
func InputShape(t reflect.Type) (*Shape, error) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("%s is not a struct", t)
	}
	s := &Shape{Type: t}
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		for _, in := range []string{"path", "query", "header"} {
			if name := f.Tag.Get(in); name != "" {
				s.Params = append(s.Params, Param{In: in, Name: name, Index: f.Index})
			}
		}
		if f.Name == "Body" && len(f.Index) == 1 {
			s.Body = f.Index
		}
	}
	bodyType, prefix := t, []int(nil)
	if s.Body != nil {
		bodyType, prefix = t.Field(s.Body[0]).Type, s.Body
		for bodyType.Kind() == reflect.Pointer {
			bodyType = bodyType.Elem()
		}
	}
	if bodyType.Kind() == reflect.Struct {
		for _, f := range reflect.VisibleFields(bodyType) {
			if !f.IsExported() || f.Anonymous {
				continue
			}
			switch jsonName(f) {
			case "idempotency_key":
				if f.Type.Kind() != reflect.String {
					return nil, fmt.Errorf("idempotency_key is %s, not a string", f.Type)
				}
				s.Key = append(append([]int(nil), prefix...), f.Index...)
			case "expected_version":
				if f.Type != reflect.TypeOf((*int64)(nil)) {
					return nil, fmt.Errorf("expected_version is %s, not *int64 (a missing version must be told from 0)", f.Type)
				}
				s.Version = append(append([]int(nil), prefix...), f.Index...)
			}
		}
	}
	return s, nil
}

// Param finds a parameter by where it travels and its name.
func (s *Shape) Param(in, name string) (Param, bool) {
	for _, p := range s.Params {
		if p.In == in && p.Name == name {
			return p, true
		}
	}
	return Param{}, false
}

// field returns the field at index of v (a struct or a pointer to one),
// stepping through pointers; ok is false when a nil pointer is in the way.
func field(v reflect.Value, index []int) (reflect.Value, bool) {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return reflect.Value{}, false
		}
		v = v.Elem()
	}
	for i, x := range index {
		if i > 0 {
			for v.Kind() == reflect.Pointer {
				if v.IsNil() {
					return reflect.Value{}, false
				}
				v = v.Elem()
			}
		}
		v = v.Field(x)
	}
	return v, true
}

// ParamValue returns a path, query or header parameter of in as a string.
func (s *Shape) ParamValue(in any, where, name string) string {
	p, ok := s.Param(where, name)
	if !ok {
		return ""
	}
	v, ok := field(reflect.ValueOf(in), p.Index)
	if !ok {
		return ""
	}
	if v.Kind() == reflect.String {
		return v.String()
	}
	return fmt.Sprint(v.Interface())
}

// PathParams returns every path parameter of in.
func (s *Shape) PathParams(in any) map[string]string {
	out := map[string]string{}
	for _, p := range s.Params {
		if p.In == "path" {
			out[p.Name] = s.ParamValue(in, "path", p.Name)
		}
	}
	return out
}

// KeyValue returns in's idempotency_key, or "".
func (s *Shape) KeyValue(in any) string {
	if s.Key == nil {
		return ""
	}
	v, ok := field(reflect.ValueOf(in), s.Key)
	if !ok {
		return ""
	}
	return v.String()
}

// SetKey sets in's idempotency_key, as core sets a batch item's own
// (ruling R45). It reports false when the type takes no key or a nil
// pointer is in the way.
func (s *Shape) SetKey(in any, key string) bool {
	if s.Key == nil {
		return false
	}
	v, ok := field(reflect.ValueOf(in), s.Key)
	if !ok || !v.CanSet() {
		return false
	}
	v.SetString(key)
	return true
}

// VersionValue returns in's expected_version, or nil.
func (s *Shape) VersionValue(in any) *int64 {
	if s.Version == nil {
		return nil
	}
	v, ok := field(reflect.ValueOf(in), s.Version)
	if !ok || v.IsNil() {
		return nil
	}
	x := v.Elem().Int()
	return &x
}

// BodyValue returns in's request body: the Body field, or in itself.
func (s *Shape) BodyValue(in any) any {
	if s.Body == nil {
		return in
	}
	v, ok := field(reflect.ValueOf(in), s.Body)
	if !ok {
		return nil
	}
	return v.Interface()
}

// OutputBody returns a response's body: out's Body field, or out itself.
func OutputBody(out any) any {
	v := reflect.ValueOf(out)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() == reflect.Struct {
		if sf, ok := v.Type().FieldByName("Body"); ok && sf.IsExported() && len(sf.Index) == 1 {
			return v.Field(sf.Index[0]).Interface()
		}
	}
	return out
}

// jsonName is the name encoding/json gives a field, or "-".
func jsonName(f reflect.StructField) string {
	tag := f.Tag.Get("json")
	if tag == "-" {
		return "-"
	}
	if name, _, _ := strings.Cut(tag, ","); name != "" {
		return name
	}
	return f.Name
}

// paramName returns the parameter name of a path, query or header field.
func paramName(f reflect.StructField) (string, bool) {
	for _, in := range []string{"path", "query", "header"} {
		if n := f.Tag.Get(in); n != "" {
			return n, true
		}
	}
	return "", false
}

// isStringish reports whether t holds strings a caller sends: string, or a
// pointer, slice, array or map of them.
func isStringish(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.String:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return isStringish(t.Elem())
	case reflect.Map:
		return isStringish(t.Elem()) || t.Key().Kind() == reflect.String && t.Elem().Kind() == reflect.Interface
	case reflect.Interface:
		return true
	}
	return false
}

// UnclassifiedStrings lists the string fields of an input type that carry no
// lint class, by their path as a caller names them. Every string a write
// takes must be linted or declared exempt (appendix D2).
func UnclassifiedStrings(t reflect.Type) []string {
	var out []string
	var walk func(t reflect.Type, prefix string, top bool, seen map[reflect.Type]bool)
	walk = func(t reflect.Type, prefix string, top bool, seen map[reflect.Type]bool) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
			t = t.Elem()
		}
		if t.Kind() == reflect.Map && t.Elem().Kind() == reflect.Struct {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		defer delete(seen, t)
		for _, f := range reflect.VisibleFields(t) {
			if !f.IsExported() || f.Anonymous {
				continue
			}
			name, isParam := paramName(f)
			if !isParam {
				name = jsonName(f)
			}
			if name == "-" {
				continue
			}
			path := name
			if f.Name == "Body" && top && !isParam {
				path = ""
			} else if prefix != "" {
				path = prefix + "." + name
			}
			class := f.Tag.Get(LintTag)
			switch class {
			case LintText, LintIdentifier, LintSecret, LintJSON:
				continue
			case "":
			default:
				out = append(out, path+" (unknown class "+strconv.Quote(class)+")")
				continue
			}
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct || (ft.Kind() == reflect.Slice || ft.Kind() == reflect.Array || ft.Kind() == reflect.Map) && elemStruct(ft) {
				if hasStringKeys(ft) {
					out = append(out, path+" (map keys)")
				}
				walk(ft, path, false, seen)
				continue
			}
			if isStringish(ft) {
				out = append(out, path)
			}
		}
	}
	walk(t, "", true, map[reflect.Type]bool{})
	sort.Strings(out)
	return out
}

// KeySuffix marks a map key's path in EachString: "fields.note#key" is the
// key "note" of the map at "fields", where "fields.note" is its value.
const KeySuffix = "#key"

// hasStringKeys reports whether a type is, or holds, a map with string
// keys: strings a caller stores, which need a lint class like any other.
func hasStringKeys(t reflect.Type) bool {
	for {
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			t = t.Elem()
		case reflect.Map:
			return t.Key().Kind() == reflect.String
		default:
			return false
		}
	}
}

func elemStruct(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	return t.Kind() == reflect.Struct
}

// SecretPaths lists the members of an output type's response body tagged
// secret:"true", each as its path of JSON names from the body's root. A path
// through a list applies to every element.
func SecretPaths(t reflect.Type) [][]string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Struct {
		if f, ok := t.FieldByName("Body"); ok && f.IsExported() && len(f.Index) == 1 {
			t = f.Type
		}
	}
	var out [][]string
	var walk func(t reflect.Type, prefix []string, seen map[reflect.Type]bool)
	walk = func(t reflect.Type, prefix []string, seen map[reflect.Type]bool) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		defer delete(seen, t)
		for _, f := range reflect.VisibleFields(t) {
			if !f.IsExported() || f.Anonymous {
				continue
			}
			name := jsonName(f)
			if name == "-" {
				continue
			}
			path := append(append([]string(nil), prefix...), name)
			if f.Tag.Get(SecretTag) == "true" {
				out = append(out, path)
				continue
			}
			walk(f.Type, path, seen)
		}
	}
	walk(t, nil, map[reflect.Type]bool{})
	return out
}

// EachString calls fn with every string the input value carries, its path as
// a caller names it, and its field's lint class ("" when unclassified). A
// field of class json has every string value inside it reported as text.
// Secret fields are reported with class secret; callers skip them. A
// map's string keys are strings the caller stores too (a config's field
// names, the keys of a ticket's fields), so each is reported under the
// map's class, its path the key's own path marked KeySuffix. The input's
// Body names no path of its own; a member of it is named from the body, a
// member called body (an entry's text) included.
func EachString(in any, fn func(path, class, value string)) {
	var visit func(v reflect.Value, path, class string, top bool)
	visit = func(v reflect.Value, path, class string, top bool) {
		if !v.IsValid() {
			return
		}
		switch v.Kind() {
		case reflect.Pointer, reflect.Interface:
			if !v.IsNil() {
				visit(v.Elem(), path, class, top)
			}
		case reflect.String:
			fn(path, class, v.String())
		case reflect.Slice, reflect.Array:
			if v.Type().Elem().Kind() == reflect.Uint8 { // json.RawMessage and []byte
				if class == LintJSON && v.Len() > 0 {
					var x any
					if json.Unmarshal(v.Bytes(), &x) == nil {
						visit(reflect.ValueOf(x), path, class, false)
					}
				}
				return
			}
			for i := 0; i < v.Len(); i++ {
				visit(v.Index(i), path+"["+strconv.Itoa(i)+"]", class, false)
			}
		case reflect.Map:
			keys := v.MapKeys()
			sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
			for _, k := range keys {
				kp := join(path, fmt.Sprint(k.Interface()))
				visit(k, kp+KeySuffix, class, false)
				visit(v.MapIndex(k), kp, class, false)
			}
		case reflect.Struct:
			t := v.Type()
			for _, f := range reflect.VisibleFields(t) {
				if !f.IsExported() || f.Anonymous {
					continue
				}
				name, isParam := paramName(f)
				if !isParam {
					name = jsonName(f)
				}
				if name == "-" {
					continue
				}
				p := join(path, name)
				if f.Name == "Body" && top && !isParam {
					p = ""
				}
				c := f.Tag.Get(LintTag)
				if c == "" {
					c = class
				}
				fv, ok := field(v, f.Index)
				if ok {
					visit(fv, p, c, false)
				}
			}
		}
	}
	visit(reflect.ValueOf(in), "", "", true)
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}
