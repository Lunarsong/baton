package core

import (
	"context"
	"fmt"
	"reflect"

	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
)

// Write is a write handler split into the design's stages, so that every
// operation runs them in order (design 1.1). Every phase but Apply may be
// nil.
type Write[I, T, O any] struct {
	// Prepare runs before the lock, after the lint (between stages 4 and
	// 5), on the reader pool: slow work that must never hold the write
	// lock, such as checking or hashing a password. What it returns is
	// c.Prepared under the lock, where Load re-reads whatever it relied on
	// that could have changed meanwhile.
	Prepare func(p *Pre, in *I) (any, error)
	// Load reads the target under the lock (nil for a create), names it
	// with c.SetTarget, and locks any further workspaces.
	Load func(c *Cmd, in *I) (*T, error)
	// Authorize is stage 7: the floor, roles and human-only fields. For a
	// proposable operation, core then consumes the proposal an approval
	// names (follow-up plan, section 2), still at stage 7, so the
	// operation's own checks always come first.
	Authorize func(c *Cmd, in *I, t *T) error
	// Version is stage 9: c.CheckVersion(…).
	Version func(c *Cmd, in *I, t *T) error
	// Rules is stage 10: report every broken rule into v, at once.
	Rules func(c *Cmd, in *I, t *T, v *Violations)
	// Apply is stage 11: conditional updates, inserts and c.Emit(…).
	Apply func(c *Cmd, in *I, t *T) (*O, error)
	// After runs once the command has committed, outside its transaction
	// and its lock, and only reads, through c.Read: it adds to out what the
	// committed command makes readable, such as session.start's digest
	// (slice 2d plan, section 2; R173). It never fails the command, so a
	// read it could not make it reports in out itself. A replay does not
	// run it: the response a key stores is the one Apply returned.
	After func(ctx context.Context, c *ReadCmd, in *I, out *O)
}

// ReadFunc is a read handler. It runs with the caller's context, which ends
// a long-poll's wait, and reads through c.Read, which runs each query
// detached from it.
type ReadFunc[I, O any] func(ctx context.Context, c *ReadCmd, in *I) (*O, error)

// writeRunner and readRunner are what the registry's bindings hold.
type writeRunner interface {
	run(c *Cmd, in any) (any, error)
	// prepare runs the Prepare phase, if the handler has one; ok is false
	// when it has none.
	prepare(p *Pre, in any) (v any, ok bool, err error)
	// hasAfter says whether the handler has an After phase, and after runs
	// it on a fresh response's output.
	hasAfter() bool
	after(ctx context.Context, c *ReadCmd, in, out any)
}

type readRunner interface {
	run(ctx context.Context, c *ReadCmd, in any) (any, error)
}

type boundWrite[I, T, O any] struct{ h Write[I, T, O] }

func (b *boundWrite[I, T, O]) prepare(p *Pre, in any) (any, bool, error) {
	if b.h.Prepare == nil {
		return nil, false, nil
	}
	i, ok := in.(*I)
	if !ok {
		return nil, true, fmt.Errorf("%s: input is %T, want %T", p.Spec.Name, in, (*I)(nil))
	}
	v, err := b.h.Prepare(p, i)
	return v, true, err
}

func (b *boundWrite[I, T, O]) hasAfter() bool { return b.h.After != nil }

func (b *boundWrite[I, T, O]) after(ctx context.Context, c *ReadCmd, in, out any) {
	i, iok := in.(*I)
	o, ook := out.(*O)
	if b.h.After == nil || !iok || !ook || o == nil {
		return
	}
	b.h.After(ctx, c, i, o)
}

func (b *boundWrite[I, T, O]) run(c *Cmd, in any) (any, error) {
	i, ok := in.(*I)
	if !ok {
		return nil, fmt.Errorf("%s: input is %T, want %T", c.Spec.Name, in, (*I)(nil))
	}
	var t *T
	var err error
	if err := c.lockProposal(i); err != nil {
		return nil, err
	}
	if b.h.Load != nil {
		if t, err = b.h.Load(c, i); err != nil {
			return nil, err
		}
	}
	if err := c.lockedProposal(); err != nil {
		return nil, err
	}
	if b.h.Authorize != nil {
		if err := b.h.Authorize(c, i, t); err != nil {
			return nil, err
		}
	}
	if err := c.consumeProposal(i); err != nil {
		return nil, err
	}
	if b.h.Version != nil {
		if err := b.h.Version(c, i, t); err != nil {
			return nil, err
		}
	}
	if b.h.Rules != nil {
		var v Violations
		b.h.Rules(c, i, t, &v)
		if err := v.Err(); err != nil {
			return nil, err
		}
	}
	out, err := b.h.Apply(c, i, t)
	if err != nil {
		return nil, err
	}
	if err := c.approveProposal(); err != nil {
		return nil, err
	}
	return out, nil
}

type boundRead[I, O any] struct{ h ReadFunc[I, O] }

func (b *boundRead[I, O]) run(ctx context.Context, c *ReadCmd, in any) (any, error) {
	i, ok := in.(*I)
	if !ok {
		return nil, fmt.Errorf("%s: input is %T, want %T", c.Spec.Name, in, (*I)(nil))
	}
	out, err := b.h(ctx, c, i)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// BindWrite binds a write handler to the operation the registry declares as
// name. A handler bound to an unknown operation, twice, or with types other
// than the spec's is reported by the registry's Validate, so the server
// refuses to start.
func BindWrite[I, T, O any](r *registry.Registry, name string, h Write[I, T, O]) {
	if h.Apply == nil {
		panic(fmt.Sprintf("core.BindWrite(%s): Apply is required", name))
	}
	r.Bind(name, registry.Binding{Kind: registry.KindWrite, In: reflect.TypeFor[I](), Out: reflect.TypeFor[O](), Handler: &boundWrite[I, T, O]{h}})
}

// BindRead binds a read handler to the operation the registry declares as
// name.
func BindRead[I, O any](r *registry.Registry, name string, h func(ctx context.Context, c *ReadCmd, in *I) (*O, error)) {
	r.Bind(name, registry.Binding{Kind: registry.KindRead, In: reflect.TypeFor[I](), Out: reflect.TypeFor[O](), Handler: &boundRead[I, O]{h}})
}

// Violations collects every broken rule of stage 10, so a refusal reports
// them all at once (appendix B), within the 1.5 KB refusal envelope
// (appendix C2; slice 1 ruling R14): see Err.
type Violations struct {
	list []*problem.Problem
	rest string
}

// Rest names where every violation a refusal fitted to the envelope leaves
// out is listed: an operation that returns them all, or what the client
// can tell them from, such as "auth.session (GET /v1/auth/session) lists
// every workspace you belong to." Err adds it to the fix only when it
// leaves violations out.
func (v *Violations) Rest(where string) { v.rest = where }

// Add records a broken rule.
func (v *Violations) Add(p *problem.Problem) {
	if p != nil {
		v.list = append(v.list, p)
	}
}

// Len returns how many rules are broken.
func (v *Violations) Len() int { return len(v.list) }

// violationOrder ranks the codes stage 10 reports: the refusal's top-level
// code is the first violation's in this order (plan section 5).
var violationOrder = map[string]int{
	problem.CodeTransitionNotAllowed:  0,
	problem.CodeRequiredFieldsMissing: 1,
	problem.CodeBlocked:               2,
}

// Err returns nil when no rule is broken. Otherwise it returns the first
// refusal in the order transition_not_allowed, required_fields_missing,
// blocked, then any other in the order added, with every broken rule in its
// violations. A missing edge is reported alone. A refusal over the 1.5 KB
// envelope is fitted to it as FitViolations does (slice 1 ruling R14: the
// envelope wins): the violations it cannot hold are left out and counted
// under "omitted", and its fix says how many it lists and, when the
// handler named one with Rest, where the rest are. Handlers whose rules
// repeat per entry of a list group them into one violation that names
// what fits (KeyList), so that this backstop leaves out as little as it
// can.
func (v *Violations) Err() error {
	p := v.merged()
	if p == nil {
		return nil
	}
	if guardViolationsFit.Off() || p.Code == problem.CodeTransitionNotAllowed {
		return p
	}
	rest := v.rest
	base := p.Fix
	return FitViolations(p, func(listed, all int) string {
		fix := fmt.Sprintf("violations lists %d of the %d.", listed, all)
		if rest != "" {
			fix = fmt.Sprintf("violations lists %d of the %d; %s", listed, all, rest)
		}
		if base != "" {
			fix = base + " " + fix
		}
		return fix
	})
}

var guardViolationsFit = guard.Declare("violations_fit",
	"a stage-10 refusal lists every violation it merged, however many, past the 1.5 KB refusal envelope")

// merged is Err's refusal before it is fitted: nil when no rule is broken.
func (v *Violations) merged() *problem.Problem {
	if len(v.list) == 0 {
		return nil
	}
	first := 0
	rank := func(p *problem.Problem) int {
		if r, ok := violationOrder[p.Code]; ok {
			return r
		}
		return len(violationOrder)
	}
	for i, p := range v.list {
		if rank(p) < rank(v.list[first]) {
			first = i
		}
	}
	top := *v.list[first]
	if top.Code == problem.CodeTransitionNotAllowed {
		return &top
	}
	var all []problem.Violation
	for _, p := range v.list {
		if len(p.Violations) > 0 {
			all = append(all, p.Violations...)
		} else {
			all = append(all, problem.Violation{Code: p.Code, Field: p.Field, Detail: p.Detail})
		}
	}
	top.Violations = all
	return &top
}
