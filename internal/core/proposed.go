package core

import (
	"strings"
	"sync"

	"baton/internal/problem"
)

// A proposal is checked as its operation's own input when it is proposed
// (R158; B1-G6 lints it so already): an operation whose rules read its
// input alone, with the workspace's state, registers them here, and
// proposal.create runs them in its own command, so a proposal its approval
// would be refused for is refused when it is made, with the operation's own
// codes and fixes.

// ProposedCheck checks a proposed input, the operation's input type as a
// pointer, in the proposal's command (its workspace, under its lock). It
// returns the rules the input breaks, each named as the operation names
// its fields.
type ProposedCheck func(c *Cmd, in any) ([]*problem.Problem, error)

var (
	proposedMu     sync.Mutex
	proposedChecks = map[string]ProposedCheck{}
)

// UseProposedCheck registers op's check, replacing any; nil removes it.
func UseProposedCheck(op string, fn ProposedCheck) {
	proposedMu.Lock()
	defer proposedMu.Unlock()
	if fn == nil {
		delete(proposedChecks, op)
		return
	}
	proposedChecks[op] = fn
}

// ProposedCheckFor returns op's registered check, or nil.
func ProposedCheckFor(op string) ProposedCheck {
	proposedMu.Lock()
	defer proposedMu.Unlock()
	return proposedChecks[op]
}

// OnApproval words p, a rule of the operation that a proposed input breaks,
// as proposal.create's refusal of it (R364): approving the proposal would
// fail with p, and p's fix, the operation's own, is made in the proposal's
// body before it is proposed again. nil stays nil.
func OnApproval(p *problem.Problem) *problem.Problem {
	if p == nil {
		return nil
	}
	q := *p
	q.Detail = "Approving this proposal would fail: " + p.Detail
	q.Fix = strings.TrimSpace(p.Fix + " Make that change in the proposal's body and propose it again.")
	return &q
}

// Problems returns the broken rules v gathered, for a ProposedCheck that
// runs its operation's own Rules.
func (v *Violations) Problems() []*problem.Problem { return v.list }
