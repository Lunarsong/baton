package ticket

import (
	"baton/internal/api"
	"baton/internal/core"
)

// Reparent makes parent the parent of child in command c, for a merge's
// children and the unmerge's return (find-step plan, section 5; R428):
// refused 422 dependency_cycle where it would close a cycle of parents,
// with cycles; else ticket.updated with set.parent and was.parent, the
// child's version raised, as link.add's child-of does (SetParent). It
// needs no claim on the child.
func Reparent(c *core.Cmd, child, parent *Ref, cycles bool) (api.TicketRef, error) {
	if cycles {
		if p, err := ParentCycle(c, child, parent); err != nil {
			return api.TicketRef{}, err
		} else if p != nil {
			return api.TicketRef{}, p
		}
	}
	ref, _, _, err := SetParent(c, child, parent)
	return ref, err
}
