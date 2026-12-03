package registry_test

import (
	"strings"
	"testing"

	"baton/internal/registry"
)

type changeIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body changeBody
}

type changeBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier"`
	ExpectedVersion *int64 `json:"expected_version"`
	Proposal        string `json:"proposal,omitempty" lint:"identifier"`
	Title           string `json:"title" lint:"text"`
}

func (in *changeIn) ProposalKey() string { return in.Body.Proposal }

func (in *changeIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

type plainChangeIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body changeBody
}

func proposableSpec() registry.Spec {
	return registry.Spec{Name: "thing.change", Method: "PATCH", Path: "/v1/things/{key}", Summary: "Change a thing",
		Creds: registry.Web, Access: registry.Admin, Scope: registry.NoScope, Stream: registry.Instance,
		Key: registry.KeyAccepted, Versioned: true, Proposable: true, In: changeIn{}, Out: createOut{},
		Errors: []string{"proposal_mismatch", "request_closed", "invalid_reference"}, Events: []string{"thing.changed", "proposal.approved"}}
}

// A proposable operation (follow-up plan, section 2) is a write a web
// session sends, so that a human's web session approves a proposal; a
// token may reach it too (item.update, BAT-65); its input implements
// ProposalInput; and it declares the approval's refusals and event.
// Validate reports each gap.
func TestValidateProposable(t *testing.T) {
	complete := func(edit func(s *registry.Spec)) error {
		r := registry.New()
		s := proposableSpec()
		if edit != nil {
			edit(&s)
		}
		r.Declare(s)
		kind := registry.KindWrite
		if !s.IsWrite() {
			kind = registry.KindRead
		}
		bind(r, s.Name, kind, s.In, s.Out)
		return r.Validate()
	}
	if err := complete(nil); err != nil {
		t.Fatalf("a complete proposable operation: %v", err)
	}
	if err := complete(func(s *registry.Spec) {
		s.Creds, s.Access, s.Scope = registry.WriteCreds, registry.Writer, registry.Write
		s.Errors = append(s.Errors, "human_only")
	}); err != nil {
		t.Fatalf("a proposable operation a token reaches too: %v", err)
	}
	for _, c := range []struct {
		name string
		edit func(s *registry.Spec)
		want string
	}{
		{"no web session reaches it", func(s *registry.Spec) {
			s.Creds, s.Access, s.Scope = registry.Session, registry.Writer, registry.Write
		},
			"a proposable operation is a write a web session sends"},
		{"a read", func(s *registry.Spec) {
			s.Method, s.Key, s.Versioned, s.Events, s.Stream = "GET", 0, false, []string{"proposal.approved"}, registry.Stream{}
		}, "a proposable operation is a write a web session sends"},
		{"an input without the methods", func(s *registry.Spec) { s.In = plainChangeIn{} }, "does not implement registry.ProposalInput"},
		{"no proposal_mismatch", func(s *registry.Spec) { s.Errors = []string{"request_closed", "invalid_reference"} },
			"declares proposal_mismatch"},
		{"no proposal.approved", func(s *registry.Spec) { s.Events = []string{"thing.changed"} }, "declares the event proposal.approved"},
		{"a token reaches it without human_only", func(s *registry.Spec) {
			s.Creds, s.Access, s.Scope = registry.WriteCreds, registry.Writer, registry.Write
		}, "a proposable operation a token reaches declares human_only"},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			if err := complete(c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Validate: %v; want %q", err, c.want)
			}
		})
	}
}

// The new credential kind and scopes (follow-up plan, section 2): an
// enrolment request's code is a kind of its own, and propose and provision
// are token scopes that no other scope implies. A proposal key names its
// workspace's stream, as a decision key does.
func TestRequestKindAndScopes(t *testing.T) {
	if got := registry.Request.String(); got != "enrolment_request" {
		t.Errorf("Request names %q", got)
	}
	if !(registry.Code | registry.Request).Has(registry.Request) || registry.ReadCreds.Has(registry.Request) {
		t.Error("Request is not its own kind")
	}
	for _, s := range []registry.Scope{registry.Propose, registry.Provision} {
		if !s.Token() {
			t.Errorf("%s is not a token scope", s)
		}
	}
	if registry.Propose.String() != "propose" || registry.Provision.String() != "provision" {
		t.Errorf("scopes %q and %q", registry.Propose, registry.Provision)
	}
	if p := registry.Proposal("key"); !p.Named() || p.Kind != registry.StreamProposal || p.Param != "key" {
		t.Errorf("Proposal(key) = %+v", p)
	}
}

type thingGetIn struct {
	Key string `path:"key" lint:"identifier"`
}

// OperatorReach (ruling R88) marks an operation on the proposal stream that
// an operator's web session reaches in any workspace: Validate refuses it
// on any other stream, or on an operation no web session sends.
func TestValidateOperatorReach(t *testing.T) {
	check := func(edit func(s *registry.Spec)) error {
		r := registry.New()
		s := registry.Spec{Name: "thing.get", Method: "GET", Path: "/v1/things/{key}", Summary: "Read a thing",
			Creds: registry.Web | registry.AgentSession, Access: registry.Viewer, Scope: registry.Read, Stream: registry.Proposal("key"),
			OperatorReach: true, In: thingGetIn{}, Out: createOut{}}
		if edit != nil {
			edit(&s)
		}
		r.Declare(s)
		bind(r, s.Name, registry.KindRead, s.In, s.Out)
		return r.Validate()
	}
	if err := check(nil); err != nil {
		t.Fatalf("a proposal read an operator reaches: %v", err)
	}
	for _, c := range []struct {
		name string
		edit func(s *registry.Spec)
	}{
		{"a workspace stream", func(s *registry.Spec) { s.Path, s.Stream = "/v1/workspaces/{key}/things", registry.Workspace("key") }},
		{"no web session", func(s *registry.Spec) { s.Creds = registry.AgentSession }},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "_"), func(t *testing.T) {
			if err := check(c.edit); err == nil || !strings.Contains(err.Error(), "OperatorReach is for an operation on the proposal stream") {
				t.Fatalf("Validate: %v", err)
			}
		})
	}
}
