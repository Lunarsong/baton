package workflow

import "slices"

// ClosingMove is the move that closes a ticket approved into state: the
// first, in the config's order, out of it into a done state that needs
// neither a person nor another's review. ok is false for a state that no
// approval leads into, one whose tickets still wait for theirs
// (OpensApproval: an arc's Checking has an open move to done, which is the
// approval itself), and one only a person or a review closes. It reads the
// moves, never a state's name.
func (c *Config) ClosingMove(state string) (Transition, bool) {
	if !c.StaysApproved(state) {
		return Transition{}, false
	}
	for _, e := range c.Workflow.Transitions {
		if e.Guards.HumanOnly || e.Guards.ReviewKind() != "" || !contains(e.From, state) {
			continue
		}
		if to, ok := c.StateByName(e.To); ok && to.Category == CategoryDone {
			return e, true
		}
	}
	return Transition{}, false
}

// StaysApproved reports whether a ticket in state was approved and is not
// closed: a review state that an approval leads into and that waits for none
// itself. What its approver still wants of it, its open items, is shown there
// as "1 to do" (BAT-187), whoever may close it.
func (c *Config) StaysApproved(state string) bool {
	s, ok := c.StateByName(state)
	return ok && s.Category == CategoryReview && !s.OpensApproval() && c.approvedInto(state)
}

// approvedInto reports whether some move into state is an approval.
func (c *Config) approvedInto(state string) bool {
	return slices.ContainsFunc(c.Workflow.States, func(s State) bool { return c.Approves(s.Name, state) })
}

// Approves reports whether the move from from into to, a later state in the
// workflow's order, is an approval: it needs another's review, only a person
// makes it out of a review state, or it is the forward move out of a state
// that waits for an approval (ForwardApproval), whoever may make it. A move
// back, as Basic's reject into in-review, is none, nor is a person's move
// into review of work nobody has reviewed.
func (c *Config) Approves(from, to string) bool {
	s, ok := c.StateByName(from)
	if !ok || c.stateIndex(from) >= c.stateIndex(to) {
		return false
	}
	if fwd, ok := c.ForwardApproval(from); ok && s.OpensApproval() && fwd.To == to {
		return true
	}
	return slices.ContainsFunc(c.Workflow.Transitions, func(e Transition) bool {
		return e.To == to && contains(e.From, from) && (e.Guards.ReviewKind() != "" || e.Guards.HumanOnly && s.Category == CategoryReview)
	})
}
