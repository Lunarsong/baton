package link

import (
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// A fixed-by link (find-step plan, section 6) is drawn from the fixed
// ticket to the work that fixed it. It joins I21's relation beside
// supersedes and duplicates: each edge leads from a ticket another
// settles to that other, so no chain of them comes back to its start. An
// agent says why the work fixed the ticket; a person need not.

// fixedByRules are the rules a fixed-by link from fixed to fixer adds: an
// agent's reason, and no cycle of fixed-by, supersedes and duplicates.
func fixedByRules(c *core.Cmd, fixed, fixer *ticket.Ref, reason string, v *core.Violations) error {
	if c.Actor.Kind == core.KindAgent && strings.TrimSpace(reason) == "" && !guardFixedByReason.Off() {
		v.Add(problem.RequiredFieldsMissing(fmt.Sprintf("An agent's fixed-by link says in reason why %s fixed %s.", fixer.Key, fixed.Key),
			[]problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: "reason", Type: "text"}}, nil))
	}
	p, err := fixedByCycle(c, fixed, fixer)
	if err != nil {
		return err
	}
	v.Add(p)
	return nil
}

// fixedByCycle is the 422 dependency_cycle of a fixed-by link from fixed
// to fixer that would close a cycle of fixed-by, supersedes and duplicates
// links, a link to itself included; nil when it would close none.
func fixedByCycle(c *core.Cmd, fixed, fixer *ticket.Ref) (*problem.Problem, error) {
	if guardCycleFixedBy.Off() {
		return nil, nil
	}
	path, err := ticket.Path(c.Ctx, c.Q, c.WS, fixer.ID, fixed.ID, Edges)
	if err != nil || path == nil {
		return nil, err
	}
	p, err := ticket.CycleProblem(c.Ctx, c.Q, c.WS, fmt.Sprintf("%s %s %s", fixed.Key, api.LinkFixedBy, fixer.Key), append([]string{fixed.ID}, path...),
		"Nothing was changed. Fixed-by, supersedes and duplicates always lead on to the ticket that settles another: remove a link on the path first (link.remove), or leave this one out.", nil)
	if err != nil {
		return nil, err
	}
	p.Field = "target"
	return p, nil
}

// copyFixedBy is link.Copy's check of a fixed-by link a merge copies onto
// the ticket it goes into (R437): a copy that would close a cycle refuses
// the merge, which changes nothing.
func copyFixedBy(c *core.Cmd, n *link) error {
	if n.Kind != api.LinkFixedBy {
		return nil
	}
	p, err := fixedByCycle(c, &ticket.Ref{ID: n.TicketID, Key: n.TicketKey}, &ticket.Ref{ID: n.TargetID, Key: n.TargetKey})
	if err != nil {
		return err
	}
	if p != nil {
		return p
	}
	return nil
}
