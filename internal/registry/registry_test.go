package registry_test

import (
	"reflect"
	"strings"
	"testing"

	"baton/internal/registry"
)

type createIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body struct {
		IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier"`
		Title          string   `json:"title" lint:"text"`
		Labels         []string `json:"labels" lint:"identifier"`
		Fields         struct {
			Note string `json:"note" lint:"text"`
		} `json:"fields"`
		Password string `json:"password" lint:"secret"`
	}
}

type createOut struct {
	ID string `json:"id"`
}

type secretOut struct {
	ID   string `json:"id"`
	Code struct {
		Value string `json:"value" secret:"true"`
	} `json:"code"`
}

type unclassifiedIn struct {
	WS   string `path:"ws"`
	Body struct {
		Title  string `json:"title"`
		Nested []struct {
			Text string `json:"text"`
		} `json:"nested"`
		Odd    string `json:"odd" lint:"prose"`
		ByName map[string]struct {
			N int `json:"n"`
		} `json:"by_name"`
	}
}

type updateIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body struct {
		ExpectedVersion *int64 `json:"expected_version"`
		Title           string `json:"title" lint:"text"`
	}
}

func spec() registry.Spec {
	return registry.Spec{Name: "thing.create", Method: "POST", Path: "/v1/workspaces/{ws}/things", Summary: "Create a thing",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: registry.Workspace("ws"),
		Key: registry.KeyRequiredForAgents, In: createIn{}, Out: createOut{}, Status: 201,
		Errors: []string{"not_found", "idempotency_key_required"}, Events: []string{"thing.created"}}
}

func bind(r *registry.Registry, name string, kind registry.Kind, in, out any) {
	r.Bind(name, registry.Binding{Kind: kind, In: reflect.TypeOf(in), Out: reflect.TypeOf(out), Handler: struct{}{}})
}

// The server refuses to start unless every spec is complete and bound with
// its declared types (plan section 2): Validate reports each gap.
func TestValidateRefusesIncompleteSpecs(t *testing.T) {
	r := registry.New()
	r.Declare(spec())
	bind(r, "thing.create", registry.KindWrite, createIn{}, createOut{})
	if err := r.Validate(); err != nil {
		t.Fatalf("a complete registry: %v", err)
	}

	for _, c := range []struct {
		name string
		edit func(s *registry.Spec)
		bind func(r *registry.Registry)
		want string
	}{
		{"no credentials", func(s *registry.Spec) { s.Creds = 0 }, nil, "no credential kinds declared"},
		{"no access", func(s *registry.Spec) { s.Access = 0 }, nil, "no access declared"},
		{"no scope", func(s *registry.Spec) { s.Scope = 0 }, nil, "no token scope declared"},
		{"no stream", func(s *registry.Spec) { s.Stream = registry.Stream{} }, nil, "a write must declare the stream it locks"},
		{"a stream parameter that is not one", func(s *registry.Spec) { s.Stream = registry.Workspace("nope") }, nil, `stream parameter "nope"`},
		{"no key rule", func(s *registry.Spec) { s.Key = 0 }, nil, "a write must declare its key rule"},
		{"a key rule without the field", func(s *registry.Spec) { s.Key = registry.KeyNone }, nil, "idempotency_key true, but the key rule says false"},
		{"versioned without the field", func(s *registry.Spec) { s.Versioned = true }, nil, "expected_version false, but Versioned is true"},
		{"no events", func(s *registry.Spec) { s.Events = nil }, nil, "a write must declare the events it may record"},
		{"an unknown code", func(s *registry.Spec) { s.Errors = append(s.Errors, "no_such_code") }, nil, `error code "no_such_code" is not in internal/problem`},
		{"an unclassified string", func(s *registry.Spec) { s.In = unclassifiedIn{} }, nil, "string input title has no lint class"},
		{"a secret without a reissue", func(s *registry.Spec) { s.Out = secretOut{} }, nil, "secret fields but Reissue names no operation"},
		{"no handler", nil, func(r *registry.Registry) {}, "no handler is bound"},
		{"other types", nil, func(r *registry.Registry) { bind(r, "thing.create", registry.KindWrite, updateIn{}, createOut{}) }, "the handler is bound as"},
		{"a read handler on a write", nil, func(r *registry.Registry) { bind(r, "thing.create", registry.KindRead, createIn{}, createOut{}) }, "a read handler is bound to a POST operation"},
		{"a handler for no operation", nil, func(r *registry.Registry) {
			bind(r, "thing.create", registry.KindWrite, createIn{}, createOut{})
			bind(r, "thing.nothing", registry.KindWrite, createIn{}, createOut{})
		}, "a handler is bound to an operation no spec declares"},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			s := spec()
			if c.edit != nil {
				c.edit(&s)
			}
			r := registry.New()
			r.Declare(s)
			if c.bind != nil {
				c.bind(r)
			} else {
				bind(r, s.Name, registry.KindWrite, s.In, s.Out)
			}
			err := r.Validate()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Validate: %v; want %q", err, c.want)
			}
		})
	}
}

// Every string a write takes is classified for the lint, nested ones
// included, and an unknown class is refused (appendix D2).
func TestUnclassifiedStrings(t *testing.T) {
	if got := registry.UnclassifiedStrings(reflect.TypeOf(createIn{})); len(got) != 0 {
		t.Fatalf("a fully classified input: %v", got)
	}
	got := strings.Join(registry.UnclassifiedStrings(reflect.TypeOf(unclassifiedIn{})), "; ")
	if got != `by_name (map keys); nested.text; odd (unknown class "prose"); title; ws` {
		t.Fatalf("got %q", got)
	}
}

// The shape finds an input's parameters, key, version and body, and the
// strings it carries with their classes.
func TestShape(t *testing.T) {
	sh, err := registry.InputShape(reflect.TypeOf(updateIn{}))
	if err != nil {
		t.Fatal(err)
	}
	v := int64(4)
	in := &updateIn{Key: "PA-7"}
	in.Body.ExpectedVersion, in.Body.Title = &v, "Checkout flow"
	if sh.ParamValue(in, "path", "key") != "PA-7" || *sh.VersionValue(in) != 4 || sh.Key != nil {
		t.Fatalf("shape %+v", sh)
	}
	var seen []string
	registry.EachString(in, func(path, class, value string) { seen = append(seen, path+"="+class+":"+value) })
	if strings.Join(seen, " ") != "key=identifier:PA-7 title=text:Checkout flow" {
		t.Fatalf("strings %v", seen)
	}
	// A map's keys are reported under its class, marked as keys, each
	// before its value (security review: no map key escaped the lint).
	type mapIn struct {
		Body struct {
			Fields map[string]any `json:"fields" lint:"json"`
		}
	}
	m := &mapIn{}
	m.Body.Fields = map[string]any{"note": "hello", "b": map[string]any{"c": "d"}}
	seen = nil
	registry.EachString(m, func(path, class, value string) { seen = append(seen, path+"="+class+":"+value) })
	if got := strings.Join(seen, " "); got != "fields.b#key=json:b fields.b.c#key=json:c fields.b.c=json:d fields.note#key=json:note fields.note=json:hello" {
		t.Fatalf("map strings %q", got)
	}
	if paths := registry.SecretPaths(reflect.TypeOf(secretOut{})); len(paths) != 1 || strings.Join(paths[0], ".") != "code.value" {
		t.Fatalf("secret paths %v", paths)
	}
	type badVersion struct {
		Body struct {
			ExpectedVersion int64 `json:"expected_version"`
		}
	}
	if _, err := registry.InputShape(reflect.TypeOf(badVersion{})); err == nil {
		t.Fatal("an expected_version that cannot be missing was accepted")
	}
}
