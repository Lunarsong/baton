package core

import (
	"errors"

	"baton/internal/problem"
)

// Part is a write handler run as one part of another command (slice 2d
// plan, section 2: handoff.write settles items, writes a hand-off, edits
// the summary and moves, in that order, in one command). LoadPart runs the
// handler's Load at once, under the command's lock; the command runs the
// other phases within its own, or Run runs them all. Every method of a nil
// Part does nothing, so a part a body leaves out needs no check.
type Part struct {
	authorize, version func() error
	rules              func(v *Violations)
	apply              func() (any, error)
	field              func(string) string
}

// LoadPart loads handler h's target for in, as a part of command c.
func LoadPart[I, T, O any](c *Cmd, h Write[I, T, O], in *I) (*Part, error) {
	var t *T
	if h.Load != nil {
		var err error
		if t, err = h.Load(c, in); err != nil {
			return nil, err
		}
	}
	p := &Part{apply: func() (any, error) {
		o, err := h.Apply(c, in, t)
		return o, err
	}}
	if h.Authorize != nil {
		p.authorize = func() error { return h.Authorize(c, in, t) }
	}
	if h.Version != nil {
		p.version = func() error { return h.Version(c, in, t) }
	}
	if h.Rules != nil {
		p.rules = func(v *Violations) { h.Rules(c, in, t, v) }
	}
	return p, nil
}

// Fields renames the fields the part's refusals name, so that they name
// the field of the command's own body: handoff.write's settle[0].reason for
// item.settle's items[0].reason.
func (p *Part) Fields(rename func(field string) string) {
	if p != nil {
		p.field = rename
	}
}

// Authorize is the part's stage 7.
func (p *Part) Authorize() error {
	if p == nil || p.authorize == nil {
		return nil
	}
	return p.renamed(p.authorize())
}

// Version is the part's stage 9.
func (p *Part) Version() error {
	if p == nil || p.version == nil {
		return nil
	}
	return p.renamed(p.version())
}

// Rules is the part's stage 10, reported into the command's v.
func (p *Part) Rules(v *Violations) {
	if p == nil || p.rules == nil {
		return
	}
	var w Violations
	p.rules(&w)
	for _, x := range w.list {
		v.Add(p.rename(x))
	}
}

// Apply is the part's stage 11; nil for a nil part.
func (p *Part) Apply() (any, error) {
	if p == nil {
		return nil, nil
	}
	o, err := p.apply()
	return o, p.renamed(err)
}

// Run runs the part's phases after Load in order, as a command runs them:
// the first error, or the refusal of the rules it breaks, ends it.
func (p *Part) Run() (any, error) {
	if err := p.Authorize(); err != nil {
		return nil, err
	}
	if err := p.Version(); err != nil {
		return nil, err
	}
	var v Violations
	p.Rules(&v)
	if err := v.Err(); err != nil {
		return nil, err
	}
	return p.Apply()
}

// renamed renames the fields of a refusal err is.
func (p *Part) renamed(err error) error {
	var x *problem.Problem
	if p.field == nil || !errors.As(err, &x) {
		return err
	}
	return p.rename(x)
}

// rename returns a copy of x with its fields renamed.
func (p *Part) rename(x *problem.Problem) *problem.Problem {
	if p.field == nil || x == nil {
		return x
	}
	y := *x
	if y.Field != "" {
		y.Field = p.field(y.Field)
	}
	if len(y.Violations) > 0 {
		y.Violations = append([]problem.Violation(nil), y.Violations...)
		for i := range y.Violations {
			if y.Violations[i].Field != "" {
				y.Violations[i].Field = p.field(y.Violations[i].Field)
			}
			if sets := y.Violations[i].OneOf; len(sets) > 0 {
				y.Violations[i].OneOf = make([][]string, len(sets))
				for j, set := range sets {
					y.Violations[i].OneOf[j] = make([]string, len(set))
					for k, f := range set {
						y.Violations[i].OneOf[j][k] = p.field(f)
					}
				}
			}
		}
	}
	return &y
}
