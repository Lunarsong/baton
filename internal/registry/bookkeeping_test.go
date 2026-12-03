package registry_test

import (
	"strings"
	"testing"

	"baton/internal/registry"
)

type markIn struct {
	Body struct {
		Scope string `json:"scope"`
		Seq   int64  `json:"seq"`
	}
}

type markKeyedIn struct {
	Body struct {
		IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
		Scope          string `json:"scope"`
	}
}

// Bookkeeping (slice 2c plan, section 2) marks an operation sent with POST
// that writes only bookkeeping, outside a command: read_marker.set. It is
// bound as a read, and Validate refuses one that is not a web session's
// alone on the floor, that names a stream, events, a key rule or a
// version, or whose input takes an idempotency key.
func TestValidateBookkeeping(t *testing.T) {
	check := func(edit func(s *registry.Spec)) error {
		r := registry.New()
		s := registry.Spec{Name: "mark.set", Method: "POST", Path: "/v1/marks", Summary: "Move a mark",
			Creds: registry.Web, Access: registry.Self, Scope: registry.NoScope, Floor: true, Bookkeeping: true,
			In: markIn{}, Out: createOut{}}
		if edit != nil {
			edit(&s)
		}
		r.Declare(s)
		kind := registry.KindRead
		if s.IsWrite() {
			kind = registry.KindWrite
		}
		bind(r, s.Name, kind, s.In, s.Out)
		return r.Validate()
	}
	if err := check(nil); err != nil {
		t.Fatalf("a bookkeeping operation: %v", err)
	}
	s := registry.Spec{Method: "POST", Bookkeeping: true}
	if s.IsWrite() || !s.HasBody() {
		t.Fatalf("a bookkeeping operation: IsWrite %v, HasBody %v; want a read sent with a body", s.IsWrite(), s.HasBody())
	}
	for _, c := range []struct {
		name, want string
		edit       func(s *registry.Spec)
	}{
		{"a PUT", "sent with POST", func(s *registry.Spec) { s.Method = "PUT" }},
		{"a token", "a web session alone", func(s *registry.Spec) { s.Creds = registry.Web | registry.AgentSession; s.Scope = registry.Write }},
		{"off the floor", "a web session alone", func(s *registry.Spec) { s.Floor = false }},
		{"a stream", "locks no stream", func(s *registry.Spec) { s.Stream = registry.Instance }},
		{"an event", "records no event", func(s *registry.Spec) { s.Events = []string{"mark.set"} }},
		{"a key rule", "takes no key", func(s *registry.Spec) { s.Key = registry.KeyNone }},
		{"a keyed input", "takes no idempotency_key", func(s *registry.Spec) { s.In = markKeyedIn{} }},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			if err := check(c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Validate: %v; want %q", err, c.want)
			}
		})
	}
}
