package registry

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"

	"baton/internal/problem"
)

// Registry holds every operation's spec and the handler bound to it.
type Registry struct {
	mu      sync.Mutex
	specs   map[string]*Spec
	order   []string
	bound   map[string]*Binding
	bindErr []error
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{specs: map[string]*Spec{}, bound: map[string]*Binding{}}
}

// Kind says whether a binding is a write or a read.
type Kind uint8

const (
	// KindWrite is a handler bound with core.BindWrite.
	KindWrite Kind = iota + 1
	// KindRead is a handler bound with core.BindRead.
	KindRead
)

// Binding is a handler bound to an operation. The registry never calls the
// handler: core does, through Handler, which holds core's own typed value.
type Binding struct {
	Kind    Kind
	In, Out reflect.Type
	Handler any
}

// Declare adds an operation's spec. Declaring a name twice panics: specs are
// fixed at build time.
func (r *Registry) Declare(s Spec) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.specs[s.Name]; dup {
		panic(fmt.Sprintf("registry: operation %q declared twice", s.Name))
	}
	cp := s
	cp.Errors = append([]string(nil), s.Errors...)
	cp.Events = append([]string(nil), s.Events...)
	r.specs[s.Name] = &cp
	r.order = append(r.order, s.Name)
}

// Spec returns an operation's spec.
func (r *Registry) Spec(name string) (*Spec, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.specs[name]
	return s, ok
}

// Specs returns every routed spec in declaration order: every one but a
// SystemOnly operation, which has no route, tool or command (Spec.Routed).
// Whatever builds routes, tools or commands iterates these.
func (r *Registry) Specs() []*Spec {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Spec, 0, len(r.order))
	for _, n := range r.order {
		if s := r.specs[n]; s.Routed() {
			out = append(out, s)
		}
	}
	return out
}

// AllSpecs returns every spec in declaration order, the SystemOnly ones
// included: what binds or checks every operation's handler iterates these.
func (r *Registry) AllSpecs() []*Spec {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Spec, 0, len(r.order))
	for _, n := range r.order {
		out = append(out, r.specs[n])
	}
	return out
}

// Bind records the handler of an operation. A binding to an unknown
// operation, or a second binding, is kept as an error that Validate reports,
// so the server refuses to start.
func (r *Registry) Bind(name string, b Binding) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.specs[name]; !ok {
		r.bindErr = append(r.bindErr, fmt.Errorf("%s: a handler is bound to an operation no spec declares", name))
		return
	}
	if _, dup := r.bound[name]; dup {
		r.bindErr = append(r.bindErr, fmt.Errorf("%s: two handlers are bound", name))
		return
	}
	r.bound[name] = &b
}

// Binding returns the handler bound to an operation.
func (r *Registry) Binding(name string) (*Binding, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.bound[name]
	return b, ok
}

var (
	namePattern  = regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z][a-z_]*)+$`)
	eventPattern = regexp.MustCompile(`^[a-z][a-z_]*(\.[a-z][a-z_]*)+$`)
	methods      = map[string]bool{http.MethodGet: true, http.MethodPost: true, http.MethodPut: true, http.MethodPatch: true, http.MethodDelete: true}
)

// Validate checks every spec and binding (plan section 2). The server
// refuses to start, and a test fails, unless:
//   - every routed spec declares its route, credentials, access and scope;
//   - every write declares its stream and its key and version rules, and
//     its input carries idempotency_key and expected_version exactly when
//     those rules say so;
//   - every operation has a handler bound with the declared types, but a
//     batch, which core serves itself;
//   - a batch names a declared write as its item operation, locks no
//     stream of its own, requires a key, records no event of its own and
//     has an input that implements BatchInput (slice 2b plan, ruling 2);
//   - a SystemOnly operation has no route and no credential kind, and its
//     access is System (slice 2b plan, ruling 3);
//   - a Proposable operation is a floor write whose input implements
//     ProposalInput, and it declares the approval's refusals and event
//     (follow-up plan, section 2);
//   - a raw operation is a multipart write whose input implements
//     MultipartInput, or a GET whose output implements FileAnswer (slice
//     4 plan, sections 2 and 4);
//   - every string field of a write's input has a lint class (D2);
//   - every code in Errors exists in internal/problem;
//   - an output field marked secret names the operation that reissues it.
func (r *Registry) Validate() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	errs := append([]error(nil), r.bindErr...)
	routes := map[string]string{}
	for _, name := range r.order {
		s := r.specs[name]
		bad := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("%s: %s", name, fmt.Sprintf(format, args...)))
		}
		if !namePattern.MatchString(s.Name) {
			bad("the name is not a dotted lower-case name")
		}
		if s.SystemOnly {
			if s.Method != "" || s.Path != "" {
				bad("a SystemOnly operation has no route: its Method and Path are empty")
			}
			if s.Creds != 0 {
				bad("a SystemOnly operation lists no credential kind: only a system actor runs it")
			}
			if s.Access != System {
				bad("a SystemOnly operation's access is System")
			}
			if s.Scope != NoScope {
				bad("a SystemOnly operation's scope is NoScope: no token reaches it")
			}
			if s.Batch != "" || s.Floor || s.ReadOnly || s.Bookkeeping {
				bad("a SystemOnly operation is not a batch, floor, read-only or bookkeeping")
			}
		} else {
			if !methods[s.Method] {
				bad("method %q is not GET, POST, PUT, PATCH or DELETE", s.Method)
			}
			if !strings.HasPrefix(s.Path, "/v1/") {
				bad("path %q is not under /v1/", s.Path)
			}
			if other, dup := routes[s.Method+" "+s.Path]; dup {
				bad("route %s %s is also %s's", s.Method, s.Path, other)
			}
			routes[s.Method+" "+s.Path] = name
			if s.Creds == 0 {
				bad("no credential kinds declared")
			}
			if s.Access == accessUnset {
				bad("no access declared")
			}
			if s.Access == System {
				bad("only a SystemOnly operation has access System")
			}
			if s.Scope == scopeUnset {
				bad("no token scope declared")
			}
		}
		for _, c := range s.Errors {
			if !problem.Known(c) {
				bad("error code %q is not in internal/problem", c)
			}
		}
		for _, e := range s.Events {
			if !eventPattern.MatchString(e) {
				bad("event type %q is not a dotted lower-case name", e)
			}
		}
		if s.In == nil || s.Out == nil {
			bad("In and Out must be declared")
			continue
		}
		in, out := reflect.TypeOf(s.In), reflect.TypeOf(s.Out)
		shape, err := InputShape(in)
		if err != nil {
			bad("input: %v", err)
			continue
		}
		if s.Stream.Named() {
			if _, ok := shape.Param("path", s.Stream.Param); !ok {
				bad("stream parameter %q is not a path parameter of %s", s.Stream.Param, in)
			}
		}
		if s.ReadOnly && s.Method == http.MethodGet {
			bad("ReadOnly is for an operation sent with a body; a GET is a read already")
		}
		if s.Bookkeeping {
			validateBookkeeping(s, shape, bad)
		}
		if s.Raw != RawNone {
			validateRaw(s, shape, in, out, bad)
		}
		if s.IsBatch() {
			r.validateBatch(s, shape, in, bad)
			continue
		}
		if s.Proposable {
			validateProposable(s, in, bad)
		}
		if s.OriginOptional && (s.Creds != None || !s.IsWrite()) {
			bad("OriginOptional is for a write that takes no credential, sent by a device")
		}
		if s.OperatorReach && (s.Stream.Kind != StreamProposal || s.Creds&Web == 0) {
			bad("OperatorReach is for an operation on the proposal stream that a web session sends")
		}
		if s.IsWrite() {
			if s.Stream.Kind == streamUnset {
				bad("a write must declare the stream it locks")
			}
			if s.Key == keyUnset {
				bad("a write must declare its key rule")
			}
			if s.Key == KeyRequired {
				bad("KeyRequired is a batch's key rule")
			}
			if hasKey := shape.Key != nil; hasKey != (s.Key == KeyAccepted || s.Key == KeyRequiredForAgents) {
				bad("the input has idempotency_key %v, but the key rule says %v", hasKey, !hasKey)
			}
			if hasVersion := shape.Version != nil; hasVersion != s.Versioned {
				bad("the input has expected_version %v, but Versioned is %v", hasVersion, s.Versioned)
			}
			if len(s.Events) == 0 {
				bad("a write must declare the events it may record")
			}
			for _, e := range UnclassifiedStrings(in) {
				bad("string input %s has no lint class (lint:\"text|identifier|secret|json\")", e)
			}
		}
		if secrets := SecretPaths(out); len(secrets) > 0 && s.Reissue == "" {
			bad("the output has secret fields but Reissue names no operation that issues a new one")
		}
		b, ok := r.bound[name]
		switch {
		case !ok:
			bad("no handler is bound")
		case b.In != in || b.Out != out:
			bad("the handler is bound as (%s, %s), the spec declares (%s, %s)", b.In, b.Out, in, out)
		case (b.Kind == KindWrite) != s.IsWrite():
			bad("a %s handler is bound to a %s operation", kindName(b.Kind), s.Method)
		}
	}
	sort.Slice(errs, func(i, j int) bool { return errs[i].Error() < errs[j].Error() })
	return errors.Join(errs...)
}

// validateBatch checks a batch's spec (Spec.Batch): its item operation is
// a declared, routed write that is no batch itself; it is sent with POST;
// it locks no stream and records no event of its own, since each item is
// its own command; it requires a key, from which each item's derives, and
// takes no version; its input implements BatchInput and lints every
// string; and no handler is bound, since core serves it.
func (r *Registry) validateBatch(s *Spec, shape *Shape, in reflect.Type, bad func(string, ...any)) {
	item, ok := r.specs[s.Batch]
	switch {
	case !ok:
		bad("its item operation %q is not declared", s.Batch)
	case !item.IsWrite() || item.IsBatch() || item.SystemOnly:
		bad("its item operation %q must be a routed write that is not itself a batch", s.Batch)
	}
	if s.Method != http.MethodPost {
		bad("a batch is sent with POST")
	}
	if s.Stream.Kind != streamUnset {
		bad("a batch locks no stream of its own: each item locks its own")
	}
	if s.Key != KeyRequired || shape.Key == nil {
		bad("a batch requires an idempotency_key (KeyRequired), from which each item's derives")
	}
	if s.Versioned || shape.Version != nil {
		bad("a batch takes no expected_version of its own: each item takes its own")
	}
	if len(s.Events) > 0 {
		bad("a batch records no event of its own: each item records its own")
	}
	if !implementsBatch(in) {
		bad("its input %s does not implement registry.BatchInput", in)
	}
	if s.BatchMax < 0 || s.BatchMax > BatchItemsLimit {
		bad("a batch holds at most %d items; BatchMax is %d", BatchItemsLimit, s.BatchMax)
	}
	for _, e := range UnclassifiedStrings(in) {
		bad("string input %s has no lint class (lint:\"text|identifier|secret|json\")", e)
	}
	if _, bound := r.bound[s.Name]; bound {
		bad("a handler is bound to a batch, which core serves itself")
	}
}

// validateProposable checks a proposable operation's spec (Spec.Proposable):
// it is a write a human's web session may send, which alone approves a
// proposal (the proposal hook refuses any other approver, so the floor
// holds); one a token reaches too, such as item.update, is proposed by an
// agent its own rules refuse; its input implements ProposalInput; and it
// declares
// proposal_mismatch, request_closed and invalid_reference, and the event
// proposal.approved.
func validateProposable(s *Spec, in reflect.Type, bad func(string, ...any)) {
	if !s.IsWrite() || s.Creds&Web == 0 || s.IsBatch() || s.SystemOnly {
		bad("a proposable operation is a write a web session sends: only a human's web session approves a proposal")
	}
	if !implementsProposal(in) {
		bad("its input %s does not implement registry.ProposalInput", in)
	}
	for _, c := range proposalCodes {
		if !s.AllowsError(c) {
			bad("a proposable operation declares %s", c)
		}
	}
	// Off the floor, the hook's refusal of an agent's approval is the
	// operation's own answer.
	if !s.IsFloor() && !s.AllowsError("human_only") {
		bad("a proposable operation a token reaches declares human_only")
	}
	found := false
	for _, e := range s.Events {
		found = found || e == ProposalEvent
	}
	if !found {
		bad("a proposable operation declares the event %s", ProposalEvent)
	}
}

// validateBookkeeping checks a bookkeeping operation's spec
// (Spec.Bookkeeping): it is sent with POST by a web session alone, so it is
// on the floor; it is no dry run, batch or proposal; and, written outside a
// command, it locks no stream, records no event and takes neither an
// idempotency key nor a version.
func validateBookkeeping(s *Spec, shape *Shape, bad func(string, ...any)) {
	if s.Method != http.MethodPost {
		bad("a bookkeeping operation is sent with POST")
	}
	if s.Creds != Web || !s.Floor {
		bad("a bookkeeping operation is sent by a web session alone, and is on the floor")
	}
	if s.ReadOnly || s.IsBatch() || s.Proposable {
		bad("a bookkeeping operation is no dry run, batch or proposal")
	}
	if s.Stream.Kind != streamUnset || len(s.Events) > 0 || s.Key != keyUnset || s.Versioned {
		bad("a bookkeeping operation locks no stream, records no event and takes no key or version")
	}
	if shape.Key != nil || shape.Version != nil {
		bad("a bookkeeping operation's input takes no idempotency_key or expected_version")
	}
}

func kindName(k Kind) string {
	if k == KindWrite {
		return "write"
	}
	return "read"
}
