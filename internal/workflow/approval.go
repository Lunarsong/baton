package workflow

import (
	"fmt"
	"slices"
	"strings"

	"baton/internal/problem"
)

// A state that awaits a human gives each ticket in it an approval wait,
// which only a move out of the state closes (appendix A5; slice 2c plan,
// section 2 and ruling 29). The edges that approve are the human-only
// edges out of the state whose target is neither done nor closed: Basic's
// approve and reject, not wont-fix. The first, in the config's order, is
// Approve; each other is a secondary action. The wait is owed by any human
// when an approving edge names no allowed_roles, else by the holders of
// their roles.
//
// A state whose approvers are the arcs approvers (arcs plan, section 3;
// R188) gives each ticket in it an approval wait owed by them: people at
// edit and agents at edit and approve. Its approving edges are the moves
// out of it that are not only a person's, into a state that is not
// closed, done included: Plan review's Approve plan and Checking's Accept.
// A person's moves out of it, a send-back or a drop, are not approvals.

// OpensApproval reports whether a ticket in the state has an approval
// wait: the state awaits a human, or the arcs approvers approve it.
func (s State) OpensApproval() bool {
	return s.AwaitsHuman || s.Approvers == ApproversArcs
}

// ApprovingEdges returns the edges that approve a ticket in state, in the
// config's order: the human-only edges out of it whose target is neither
// done nor closed; for a state the arcs approvers approve, the edges out
// of it that are not human-only, whose target is not closed.
func (c *Config) ApprovingEdges(state string) []Transition {
	from, _ := c.StateByName(state)
	arcs := from.Approvers == ApproversArcs
	var out []Transition
	for _, e := range c.Workflow.Transitions {
		if e.Guards.HumanOnly == arcs || e.To == state || !contains(e.From, state) {
			continue
		}
		if to, ok := c.StateByName(e.To); !ok || to.Category == CategoryClosed || to.Category == CategoryDone && !arcs {
			continue
		}
		out = append(out, e)
	}
	return out
}

// ForwardApproval returns the move that approves a ticket in a state that
// awaits a human: the edge out of it to a later state in the workflow's
// order that is not closed, whether or not it is human-only (a workspace
// may open Approve to agents); the edge labelled approve first, then a
// human-only one, then the config's order. The web's approval card makes
// it the one primary, and a move back is never it.
func (c *Config) ForwardApproval(state string) (Transition, bool) {
	from := c.stateIndex(state)
	if from < 0 {
		return Transition{}, false
	}
	var best Transition
	rank := 3
	for _, e := range c.Workflow.Transitions {
		if e.To == state || !contains(e.From, state) || c.stateIndex(e.To) <= from {
			continue
		}
		if to, _ := c.StateByName(e.To); to.Category == CategoryClosed {
			continue
		}
		r := 2
		if strings.EqualFold(strings.TrimSpace(e.Label), "approve") {
			r = 0
		} else if e.Guards.HumanOnly {
			r = 1
		}
		if r < rank {
			best, rank = e, r
		}
	}
	return best, rank < 3
}

// stateIndex is where a state comes in the workflow's order; -1 for one it
// does not have.
func (c *Config) stateIndex(name string) int {
	for i, s := range c.Workflow.States {
		if s.Name == name {
			return i
		}
	}
	return -1
}

// ApprovalOwedBy says who owes the approval wait of a ticket in state:
// any human when an approving edge, or the forward move that approves
// (ForwardApproval) when it is not human-only, names no allowed_roles,
// else the union of their roles, in the config's order. A state with no
// approving edge owes nothing (anyHuman false, no roles), which Validate
// refuses.
func (c *Config) ApprovalOwedBy(state string) (anyHuman bool, roles []string) {
	edges := c.ApprovingEdges(state)
	if fwd, ok := c.ForwardApproval(state); ok && c.AwaitsHuman(state) && !guardApprovalOwedForward.Off() &&
		!slices.ContainsFunc(edges, func(e Transition) bool { return e.To == fwd.To }) {
		edges = append(edges, fwd)
	}
	for _, e := range edges {
		if len(e.Guards.AllowedRoles) == 0 {
			return true, nil
		}
		for _, r := range e.Guards.AllowedRoles {
			if !contains(roles, r) {
				roles = append(roles, r)
			}
		}
	}
	return false, roles
}

// AwaitsHuman reports whether a state awaits a human.
func (c *Config) AwaitsHuman(state string) bool {
	s, ok := c.StateByName(state)
	return ok && s.AwaitsHuman
}

// approvalNoExit reports each state that opens an approval wait with no
// approving edge out (422 approval_no_exit; P-06): its tickets' approval
// waits could never be approved. A state the arcs approvers approve is
// reported on its approvers.
func approvalNoExit(cfg Config, v *violations) {
	if guardApprovalNoExit.Off() {
		return
	}
	for i, s := range cfg.Workflow.States {
		if !s.OpensApproval() || len(cfg.ApprovingEdges(s.Name)) > 0 {
			continue
		}
		if s.Approvers == ApproversArcs {
			v.list = append(v.list, problem.Violation{Code: problem.CodeApprovalNoExit, Field: fmt.Sprintf("workflow.states[%d].approvers", i),
				Detail: fmt.Sprintf("the arcs approvers approve the state %q, but no move out of it that is not only a person's leads to a state that is not closed, so its approval waits could never be approved", s.Name)})
			continue
		}
		v.list = append(v.list, problem.Violation{Code: problem.CodeApprovalNoExit, Field: fmt.Sprintf("workflow.states[%d].awaits_human", i),
			Detail: fmt.Sprintf("the state %q awaits a human, but no human-only edge leads out of it to a state that is neither done nor closed, so its approval waits could never be approved", s.Name)})
	}
}
