package claim

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var guardClaimedUnmovedWarning = guard.Declare("claim_unmoved_warning",
	"claim.take without move_to on a backlog or ready ticket gives an agent no claimed_unmoved warning")

// claimedUnmovedWarning is claim.take's warning to an agent that claims a
// ticket in a backlog or ready state without move_to (R382, R384): held
// there, the ticket reads Not moved · claimed, unmoved, so the warning
// names the move_to into the first active state its workflow moves it to
// from there, after a move into ready when it has no such move of its own
// (ticket.MovesToWork). A workflow with no such move an agent may make
// gives none. The claim is taken either way.
func claimedUnmovedWarning(c *core.Cmd, in *api.ClaimTakeIn, t *takeTarget, out *api.ClaimOut) {
	if guardClaimedUnmovedWarning.Off() || in.Body.MoveTo != "" || c.Actor.Kind == core.KindHuman ||
		t.ref.Category != workflow.CategoryBacklog && t.ref.Category != workflow.CategoryReady {
		return
	}
	m := ticket.MovesToWork(t.cfg, t.ref.Type, t.ref.State)
	if len(m) == 0 {
		return
	}
	version := t.ref.Version
	if out.Ticket != 0 {
		version = out.Ticket
	}
	own := t.cfg.ForType(t.ref.Type)
	to := m[len(m)-1]
	fix := fmt.Sprintf("claim.take again with move_to %q and expected_version %d", to, version)
	if len(m) == 2 {
		fix = fmt.Sprintf("ticket.transition to %q with expected_version %d, then claim.take again with move_to %q", m[0], version, to)
	}
	out.Warnings = append(out.Warnings, problem.Violation{Code: api.BehindClaimed, Field: "move_to",
		Detail: fmt.Sprintf("%s is claimed but still in %s, so it reads Not moved. Move it into %s now: %s. Next time, claim with move_to.",
			t.ref.Key, own.StateLabel(t.ref.State), own.StateLabel(to), fix)})
}
