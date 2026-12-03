package registry_test

import (
	"strings"
	"testing"

	"baton/internal/registry"
)

type itemIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body struct {
		IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier"`
		ExpectedVersion *int64 `json:"expected_version"`
		Title           string `json:"title" lint:"text"`
	}
}

type batchIn struct {
	Body struct {
		IdempotencyKey string `json:"idempotency_key" lint:"identifier"`
		Items          []struct {
			Key   string `json:"key" lint:"identifier"`
			Title string `json:"title" lint:"text"`
		} `json:"items"`
	}
}

func (b *batchIn) BatchItems() []registry.BatchItem { return nil }

type notBatchIn struct {
	Body struct {
		IdempotencyKey string `json:"idempotency_key" lint:"identifier"`
	}
}

type jobIn struct {
	Key string `path:"key" lint:"identifier"`
}

func itemSpec() registry.Spec {
	return registry.Spec{Name: "thing.update", Method: "PATCH", Path: "/v1/things/{key}", Summary: "Update a thing",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: registry.Decision("key"),
		Key: registry.KeyAccepted, Versioned: true, In: itemIn{}, Out: createOut{}, Events: []string{"thing.updated"}}
}

func batchSpec() registry.Spec {
	return registry.Spec{Name: "thing.update_batch", Method: "POST", Path: "/v1/things/updates", Summary: "Update things",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Batch: "thing.update", Key: registry.KeyRequired,
		In: batchIn{}, Out: createOut{}}
}

func jobSpec() registry.Spec {
	return registry.Spec{Name: "thing.expire", SystemOnly: true, Summary: "Expire a thing", Access: registry.System,
		Scope: registry.NoScope, Stream: registry.Decision("key"), Key: registry.KeyNone, In: jobIn{}, Out: createOut{},
		Events: []string{"thing.expired"}}
}

// A batch (slice 2b plan, ruling 2) names a declared write as its item
// operation, locks no stream, records no event, requires a key, takes no
// version, implements BatchInput and is bound to no handler, since core
// serves it. A SystemOnly operation (ruling 3) has no route and no
// credential kind, and its access is System. Validate reports each gap.
func TestValidateBatchAndSystemOnly(t *testing.T) {
	complete := func(edit func(b, j *registry.Spec), extra func(r *registry.Registry)) error {
		r := registry.New()
		item, b, j := itemSpec(), batchSpec(), jobSpec()
		if edit != nil {
			edit(&b, &j)
		}
		for _, s := range []registry.Spec{item, b, j} {
			r.Declare(s)
		}
		bind(r, item.Name, registry.KindWrite, item.In, item.Out)
		bind(r, j.Name, registry.KindWrite, j.In, j.Out)
		if extra != nil {
			extra(r)
		}
		return r.Validate()
	}
	if err := complete(nil, nil); err != nil {
		t.Fatalf("a complete registry: %v", err)
	}
	for _, c := range []struct {
		name  string
		edit  func(b, j *registry.Spec)
		extra func(r *registry.Registry)
		want  string
	}{
		{"an undeclared item", func(b, _ *registry.Spec) { b.Batch = "thing.nothing" }, nil, `its item operation "thing.nothing" is not declared`},
		{"a batch of a batch", func(b, _ *registry.Spec) { b.Batch = "thing.update_batch" }, nil, "must be a routed write that is not itself a batch"},
		{"a batch of a system job", func(b, _ *registry.Spec) { b.Batch = "thing.expire" }, nil, "must be a routed write that is not itself a batch"},
		{"a batch with a stream", func(b, _ *registry.Spec) { b.Stream = registry.Instance }, nil, "a batch locks no stream of its own"},
		{"a batch whose key is optional", func(b, _ *registry.Spec) { b.Key = registry.KeyAccepted }, nil, "a batch requires an idempotency_key"},
		{"a batch with events", func(b, _ *registry.Spec) { b.Events = []string{"thing.updated"} }, nil, "a batch records no event of its own"},
		{"a batch input without items", func(b, _ *registry.Spec) { b.In = notBatchIn{} }, nil, "does not implement registry.BatchInput"},
		{"a batch with a handler", nil, func(r *registry.Registry) {
			bind(r, "thing.update_batch", registry.KindWrite, batchIn{}, createOut{})
		}, "a handler is bound to a batch"},
		{"KeyRequired on a plain write", func(_, j *registry.Spec) { j.Key = registry.KeyRequired }, nil, "KeyRequired is a batch's key rule"},
		{"a system job with a route", func(_, j *registry.Spec) { j.Method, j.Path = "POST", "/v1/things/{key}/expire" }, nil, "has no route"},
		{"a system job a token reaches", func(_, j *registry.Spec) { j.Creds = registry.Session }, nil, "lists no credential kind"},
		{"a system job with writer access", func(_, j *registry.Spec) { j.Access = registry.Writer }, nil, "access is System"},
		{"a system job with a scope", func(_, j *registry.Spec) { j.Scope = registry.Write }, nil, "scope is NoScope"},
		{"System access on a routed operation", func(b, _ *registry.Spec) { b.Access = registry.System }, nil, "only a SystemOnly operation has access System"},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			if err := complete(c.edit, c.extra); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Validate: %v; want %q", err, c.want)
			}
		})
	}
}

// Specs lists the routed operations, which routes, tools and commands are
// built from; AllSpecs adds the SystemOnly ones, which are bound and
// checked too.
func TestSpecsLeaveOutSystemOnly(t *testing.T) {
	r := registry.New()
	for _, s := range []registry.Spec{itemSpec(), batchSpec(), jobSpec()} {
		r.Declare(s)
	}
	names := func(specs []*registry.Spec) string {
		var out []string
		for _, s := range specs {
			out = append(out, s.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names(r.Specs()); got != "thing.update,thing.update_batch" {
		t.Errorf("Specs: %s", got)
	}
	if got := names(r.AllSpecs()); got != "thing.update,thing.update_batch,thing.expire" {
		t.Errorf("AllSpecs: %s", got)
	}
	if s, ok := r.Spec("thing.expire"); !ok || !s.SystemOnly || s.Routed() {
		t.Errorf("Spec(thing.expire): %+v, %v", s, ok)
	}
}
