package identity

import (
	"sync/atomic"

	"baton/internal/core"
	"baton/internal/problem"
)

// ClaimEnderFunc ends the live claims of ended sessions, in the ending
// command and in lock order (slice 3 plan, sections 4 and 10; A4), and
// says how many it ended.
type ClaimEnderFunc func(c *core.Cmd, sessions []string, why string) (int, error)

var claimEnder atomic.Pointer[ClaimEnderFunc]

// UseClaimEnder registers f; internal/app wires claim.EndForSessions and
// refuses to start without it (claim_hooks). A nil f removes it.
func UseClaimEnder(f ClaimEnderFunc) {
	if f == nil {
		claimEnder.Store(nil)
		return
	}
	claimEnder.Store(&f)
}

// ClaimEnder returns the registered claim ender, or nil.
func ClaimEnder() ClaimEnderFunc {
	if p := claimEnder.Load(); p != nil {
		return *p
	}
	return nil
}

// ClaimAbandoned is the end reason of the claims session.end's abandon
// revokes.
const ClaimAbandoned = "abandoned"

// endTarget is session.end's target: the session, and the violations its
// unhanded claims raise unless the caller abandons them.
type endTarget struct {
	sess     *session
	unhanded []*problem.Problem
}

// UnhandedFunc reads, in the command and in the workspaces it locked, the
// live claims session holds on tickets in an active state with no hand-off
// written under them, each as the handoff_required violation that refuses
// the session's end (appendix A2; slice 3 plan, section 2).
type UnhandedFunc func(c *core.Cmd, session string) ([]*problem.Problem, error)

var unhanded atomic.Pointer[UnhandedFunc]

// UseUnhanded registers f; internal/app wires claim.Unhanded and refuses to
// start without it (claim_hooks). A nil f removes it.
func UseUnhanded(f UnhandedFunc) {
	if f == nil {
		unhanded.Store(nil)
		return
	}
	unhanded.Store(&f)
}

// Unhanded returns the registered reader of unhanded claims, or nil.
func Unhanded() UnhandedFunc {
	if p := unhanded.Load(); p != nil {
		return *p
	}
	return nil
}
