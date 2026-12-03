package entry

import (
	"strings"

	"baton/internal/api"
	"baton/internal/core"
)

// HandoffPart is handoff.write's hand-off (slice 2d plan, section 2):
// entry.append's phases for a hand-off entry of the ticket key names, with
// the body's stopped_at, next, work and markdown body, recorded by
// handoff.written (CT2D-G8) and superseding the current hand-off as
// entry.append's does. Its refusals name the hand-off body's own fields.
func (source) HandoffPart(c *core.Cmd, key string, b *api.HandoffWriteBody) (*core.Part, error) {
	h := appendHandler()
	h.Apply = func(c *core.Cmd, in *api.EntryAppendIn, t *appendTarget) (*api.EntryAppendOut, error) {
		t.event = EventHandoffWritten
		return appendApply(c, in, t)
	}
	in := &api.EntryAppendIn{Key: key, Body: api.EntryAppendBody{Type: api.EntryHandoff, Body: b.Body,
		Fields: &api.EntryFields{HandoffFields: api.HandoffFields{StoppedAt: b.StoppedAt, Next: b.Next, Work: b.Work}}}}
	p, err := core.LoadPart(c, h, in)
	if err != nil {
		return nil, err
	}
	p.Fields(func(f string) string { return strings.TrimPrefix(f, "fields.") })
	return p, nil
}
