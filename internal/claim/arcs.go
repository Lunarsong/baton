package claim

import (
	"sync/atomic"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// ArcCheck is the focus's check of a claim on a ticket (arcs plan, section
// 4): a document's, anyone's (R323), and an agent's under an arc. It
// returns nil to allow the claim, else the refusal.
type ArcCheck func(c *core.Cmd, t *ticket.Ref, who *core.Actor) *problem.Problem

var arcCheck atomic.Pointer[ArcCheck]

// UseArcLimits registers the focus's claim check; internal/app wires it
// and refuses to start without it (arc_hook), and claim.take and
// claim.takeover refuse rather than skip it. A nil check removes it.
func UseArcLimits(check func(c *core.Cmd, t *ticket.Ref, who *core.Actor) *problem.Problem) {
	if check == nil {
		arcCheck.Store(nil)
		return
	}
	f := ArcCheck(check)
	arcCheck.Store(&f)
}

// checkArcs asks the registered arc limits about the command's claim,
// written already, so the counts include it (I9). It asks for a person's
// claim too: the check refuses anyone's claim on a document (R323), and
// counts an agent's alone, since a person's claim is shown, not counted
// (slice 3's ruling 3). With no check registered it refuses (fail closed).
func checkArcs(c *core.Cmd, ref *ticket.Ref) error {
	check := ArcLimits()
	if check == nil {
		return problem.Internal("No arc limits are registered: the server wires them at start.")
	}
	if p := check(c, ref, c.Actor); p != nil {
		return p
	}
	return nil
}

// ArcLimits returns the registered check, or nil when there is none.
func ArcLimits() ArcCheck {
	p := arcCheck.Load()
	if p == nil {
		return nil
	}
	return *p
}
