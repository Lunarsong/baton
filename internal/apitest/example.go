package apitest

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strconv"
	"strings"

	"baton/internal/registry"
)

// P holds an operation's path and query parameters by name. Call fills the
// path's {name} placeholders from it and sends the rest as the query.
type P map[string]string

// Example returns parameters and a body that pass an operation's schema:
// every path parameter, every required query parameter and every required
// body member, each from its field's example tag, else its first enum value,
// else the smallest value its limits allow. Optional members and query
// parameters are left out. The body is nil when the operation takes none.
// Call takes the parameters as they are; ExamplePath puts them in an address.
//
// It is how a test calls every operation without writing each request by
// hand: section 9's generated wrong-credential test, and the contract's own
// tests.
func Example(spec *registry.Spec) (P, any) {
	params := P{}
	t := reflect.TypeOf(spec.In)
	var body any
	for _, f := range reflect.VisibleFields(t) {
		if !f.IsExported() || f.Anonymous {
			continue
		}
		if name := f.Tag.Get("path"); name != "" {
			params[name] = scalarString(f)
			continue
		}
		if name := f.Tag.Get("query"); name != "" && f.Tag.Get("required") == "true" {
			params[name] = scalarString(f)
			continue
		}
		if f.Name == "Body" && len(f.Index) == 1 {
			body = example(f.Type, f)
		}
	}
	return params, body
}

// ExamplePath is the operation's path with Example's parameters in it, those
// the path does not name as its query.
func ExamplePath(spec *registry.Spec, params P) string {
	path, query := spec.Path, url.Values{}
	for k, v := range params {
		if at := "{" + k + "}"; strings.Contains(path, at) {
			path = strings.ReplaceAll(path, at, url.PathEscape(v))
		} else {
			query.Set(k, v)
		}
	}
	if len(query) == 0 {
		return path
	}
	return path + "?" + query.Encode()
}

// example builds a value of type t that the tags of field f allow.
func example(t reflect.Type, f reflect.StructField) any {
	if ex, ok := f.Tag.Lookup("example"); ok && (t.Kind() == reflect.Slice || t.Kind() == reflect.Map) {
		var v any
		if json.Unmarshal([]byte(ex), &v) == nil {
			return v
		}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return example(t.Elem(), f)
	case reflect.Struct:
		m := map[string]any{}
		for _, sf := range reflect.VisibleFields(t) {
			if !sf.IsExported() || sf.Anonymous {
				continue
			}
			name, opts, _ := strings.Cut(sf.Tag.Get("json"), ",")
			if name == "-" || strings.Contains(opts, "omitempty") || strings.Contains(opts, "omitzero") {
				continue
			}
			if name == "" {
				name = sf.Name
			}
			m[name] = example(sf.Type, sf)
		}
		return m
	case reflect.Slice, reflect.Array:
		n := intTag(f, "minItems", 0)
		out := []any{}
		for i := 0; i < n; i++ {
			out = append(out, example(t.Elem(), itemField(f)))
		}
		return out
	case reflect.Map:
		out := map[string]any{}
		if intTag(f, "minProperties", 0) > 0 {
			out["a"] = example(t.Elem(), reflect.StructField{})
		}
		return out
	case reflect.String:
		return scalarString(f)
	case reflect.Bool:
		return false
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v, err := strconv.ParseInt(f.Tag.Get("example"), 10, 64); err == nil {
			return v
		}
		return int64(intTag(f, "minimum", 1))
	case reflect.Interface:
		return nil
	}
	return nil
}

// itemField carries a list field's item constraints (Huma applies
// maxLength, pattern and enum to the items) without its example, which
// describes the whole list.
func itemField(f reflect.StructField) reflect.StructField {
	var b strings.Builder
	for _, k := range []string{"enum", "minLength", "maxLength", "pattern"} {
		if v, ok := f.Tag.Lookup(k); ok {
			b.WriteString(k + ":" + strconv.Quote(v) + " ")
		}
	}
	return reflect.StructField{Tag: reflect.StructTag(b.String())}
}

// scalarString is a string field's example, its first enum value, or the
// shortest run of "a" its minLength allows.
func scalarString(f reflect.StructField) string {
	if ex, ok := f.Tag.Lookup("example"); ok && !strings.HasPrefix(ex, "[") && !strings.HasPrefix(ex, "{") {
		return ex
	}
	if enum := f.Tag.Get("enum"); enum != "" {
		first, _, _ := strings.Cut(enum, ",")
		return first
	}
	return strings.Repeat("a", intTag(f, "minLength", 1))
}

func intTag(f reflect.StructField, name string, def int) int {
	if v, err := strconv.Atoi(f.Tag.Get(name)); err == nil {
		return v
	}
	return def
}
