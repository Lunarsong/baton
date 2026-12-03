package entry

import (
	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/ticket"
)

// AppendNote fills ticket's note seam (ticket.NoteAppending; R434): the
// report ticket.create's duplicate_of adds to an open ticket is a note,
// appended as a merge's is.
func (source) AppendNote(c *core.Cmd, t *ticket.Ref, body string, fields api.EntryFields) (string, error) {
	return AppendNote(c, t, body, fields)
}
