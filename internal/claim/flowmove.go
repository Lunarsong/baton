package claim

import (
	"errors"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var (
	guardClaimMoves = guard.Declare("claim_moves",
		"an agent's claim with no move_to leaves its backlog or ready ticket where it is, though the workspace's claim_moves is on")
	guardReleaseMovesBack = guard.Declare("release_moves_back",
		"claim.release leaves its ticket in its active state, though the workspace's release_moves_back is on")
	guardReleaseUnassigns = guard.Declare("release_unassigns",
		"a release's move back to ready keeps the releasing agent as an assignee, though its own claim assigned it")
)

// claimMoves is claim_moves (BAT-D50 B, a claim moves it to In progress
// through Ready): an agent's new claim with no move_to on a ticket in a
// backlog or ready state moves it, as the agent, into the first active
// state its workflow moves it to from there (ticket.MovesToWork), through
// ready from backlog. A move its rules refuse is left out and the claim
// kept: the ticket stays where the last allowed move left it, and the
// reply's claim_moves warning says why. It returns whether it made or
// tried a move, so claim.take gives no claimed_unmoved warning as well.
func claimMoves(c *core.Cmd, in *api.ClaimTakeIn, t *takeTarget, out *api.ClaimOut) (bool, error) {
	if guardClaimMoves.Off() || !t.cfg.ClaimMovesOn() || in.Body.MoveTo != "" || out.Unchanged || c.Actor.Kind != core.KindAgent ||
		t.ref.Category != workflow.CategoryBacklog && t.ref.Category != workflow.CategoryReady {
		return false, nil
	}
	steps := ticket.MovesToWork(t.cfg, t.ref.Type, t.ref.State)
	if len(steps) == 0 {
		return false, nil
	}
	own := t.cfg.ForType(t.ref.Type)
	version := t.ref.Version
	for i, to := range steps {
		m, err := ticket.Move(c, t.ref.Key, to, version, nil)
		if err != nil {
			var p *problem.Problem
			if !errors.As(err, &p) {
				return false, err
			}
			at := t.ref.State
			if i > 0 {
				at = steps[i-1]
			}
			why := p.Detail
			if len(p.Violations) > 0 {
				why += " " + p.Violations[0].Detail
			}
			out.Warnings = append(out.Warnings, problem.Violation{Code: api.WarnClaimMoves, Field: "move_to",
				Detail: fmt.Sprintf("%s is claimed but stays in %s: its move to %s was refused (%s). %s Then move it with ticket.transition.",
					t.ref.Key, own.StateLabel(at), own.StateLabel(to), p.Code, why)})
			return true, nil
		}
		version = m.Ticket.Version
		out.Ticket, out.EventSeq, out.MovedTo = m.Ticket.Version, m.EventSeq, to
	}
	return true, nil
}

// releaseMove is the release's move back to ref's ready state to: an
// agent its own claim made an assignee is dropped from the assignees in
// the move's own event (R483, BAT-251), so the ticket is ready for the
// next agent; an agent a person assigned stays.
func releaseMove(c *core.Cmd, ref *ticket.Ref, to string) (*api.TicketTransitionOut, error) {
	if c.Actor.Kind == core.KindAgent && !guardReleaseUnassigns.Off() {
		own, err := ticket.ClaimAssigned(c, ref.ID, c.Actor.ID)
		if err != nil {
			return nil, err
		}
		if own {
			return ticket.MoveUnassigning(c, ref.Key, to, ref.Version, c.Actor.ID)
		}
	}
	return ticket.Move(c, ref.Key, to, ref.Version, nil)
}

// releaseMovesBack is release_moves_back (BAT-D50 B, a release moves it
// back to Ready): claim.release from an active state, its hand-off
// written, moves the ticket back to its workflow's ready state by an edge
// the holder may take itself (lapseInto), as a lapse does. A park, a
// ticket not active, one waiting on a person, a workflow with no such
// edge and a move its rules refuse each move nothing. It returns the
// state moved to and the ticket's version after the move, or "".
func releaseMovesBack(c *core.Cmd, t *releaseTarget, park bool) (string, int64, error) {
	if guardReleaseMovesBack.Off() || park || !t.cfg.ReleaseMovesBackOn() {
		return "", 0, nil
	}
	ref, err := ticket.LoadRef(c, t.ref.Key)
	if err != nil || ref.Category != workflow.CategoryActive {
		return "", 0, err
	}
	if waiting, err := waitsOnPerson(c, ref.WS, ref.ID); waiting || err != nil {
		return "", 0, err
	}
	to, err := lapseInto(c, t.cfg, ref, t.mine)
	if to == "" || err != nil {
		return "", 0, err
	}
	m, err := releaseMove(c, ref, to)
	var p *problem.Problem
	if errors.As(err, &p) {
		return "", 0, nil
	}
	if err != nil {
		return "", 0, err
	}
	return to, m.Ticket.Version, nil
}
