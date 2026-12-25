package workflow

// ClosingMove is the move that closes a ticket approved into state: the
// first, in the config's order, out of it into a done state that needs
// neither a person nor another's review. ok is false for a state that no
// approval leads into, one whose tickets still wait for theirs
// (OpensApproval: an arc's Checking has an open move to done, which is the
// approval itself), and one only a person or a review closes. It reads the
// moves, never a state's name.
func (c *Config) ClosingMove(state string) (Transition, bool) {
	s, ok := c.StateByName(state)
	if !ok || s.Category != CategoryReview || s.OpensApproval() || !c.approvedInto(state) {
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

// approvedInto reports whether a move into state from one before it, in the
// workflow's order, is an approval: only a person makes it, it needs
// another's review, or it is the forward move out of a state that waits for
// an approval (ForwardApproval), whoever may make it. A move back, as
// Basic's reject into in-review, is none.
func (c *Config) approvedInto(state string) bool {
	at := c.stateIndex(state)
	for _, e := range c.Workflow.Transitions {
		if e.To != state {
			continue
		}
		for _, from := range e.From {
			if i := c.stateIndex(from); i < 0 || i >= at {
				continue
			}
			if e.Guards.HumanOnly || e.Guards.ReviewKind() != "" {
				return true
			}
			if s, _ := c.StateByName(from); s.OpensApproval() {
				if fwd, ok := c.ForwardApproval(from); ok && fwd.To == state {
					return true
				}
			}
		}
	}
	return false
}
