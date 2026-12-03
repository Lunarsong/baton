package item

import (
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// stepWarnings are the warnings of an arc's step as a write sets it
// (R408, ticket.StepWarnings): its text, given without its own number or
// label, and its done_when, each nil when the write leaves it; none on a
// ticket that is no arc. Where the agent checks say refuse, an agent's
// done_when_pull_request and outside_tracker refuse the write.
func stepWarnings(c *core.Cmd, ref *ticket.Ref, textField string, text *string, doneField string, doneWhen *string) ([]problem.Violation, error) {
	if text == nil && doneWhen == nil {
		return nil, nil
	}
	arc, err := ticket.IsArc(c, ref)
	if err != nil || !arc {
		return nil, err
	}
	var t, d string
	if text != nil {
		t = *text
		if rest, _, ok := numbered(t); ok {
			t = rest
		}
	}
	if doneWhen != nil {
		d = *doneWhen
	}
	vs := ticket.StepWarnings(textField, t, doneField, d)
	if err := ticket.AgentRefused(c, vs); err != nil {
		return nil, err
	}
	return vs, nil
}
