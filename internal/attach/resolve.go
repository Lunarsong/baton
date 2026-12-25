package attach

import (
	"cmp"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
)

// guardRef is the resolver's check of each reference, and guardRefKept
// keeps one a place cites already.
var (
	guardRef     = guard.Declare("attachment_ref", "a reference to an unknown, redacted or withdrawn attachment, or one of another workspace, is stored, or stored without its attachment_ref row")
	guardRefKept = guard.Declare("attachment_ref_kept", "an edit of a text that cites a picture redacted since is refused, though the text cited it before")
)

// resolver is core's attachment-reference resolver (ruling 34): in the
// command that stores text, pictures or evidence naming attachments.
type resolver struct{}

// Resolve checks each reference at a place, attachment:at_… or a bare id,
// against the workspace's attachments under the lock: an unknown one, one
// of another workspace, or a redacted or withdrawn one the place did not
// cite already, refuses the command with 422 invalid_reference naming the
// place. One the place cites already stays cited, so the text around a
// picture redacted since can still be edited, and the picture keeps its
// place, showing Redacted, as a decision's do through an amend. It
// replaces the place's attachment_ref rows with one per attachment,
// recorded at the workspace's head, and returns what a read's refs say of
// each, whole.
func (resolver) Resolve(c *core.Cmd, place core.RefPlace, refs []string) ([]api.AttachmentInfo, error) {
	cited := map[string]bool{}
	if !guardRefKept.Off() {
		rows, err := c.Q.QueryContext(c.Ctx, `SELECT attachment_id FROM attachment_ref WHERE workspace_id = ? AND object = ? AND object_id = ?
			AND place = ?`, c.WS, place.Object, place.ID, place.Place)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			cited[id] = true
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	if _, err := c.Q.ExecContext(c.Ctx, `DELETE FROM attachment_ref WHERE workspace_id = ? AND object = ? AND object_id = ? AND place = ?`,
		c.WS, place.Object, place.ID, place.Place); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, r := range refs {
		id := strings.TrimPrefix(r, mdref.Scheme)
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	infos, err := core.AttachmentInfos(c.Ctx, c.Q, c.WS, ids, core.RefsFull)
	if err != nil {
		return nil, err
	}
	found := map[string]api.AttachmentInfo{}
	for _, info := range infos {
		found[info.ID] = info
	}
	var seq int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", c.WS).Scan(&seq); err != nil {
		return nil, err
	}
	out := make([]api.AttachmentInfo, 0, len(ids))
	for _, id := range ids {
		info, ok := found[id]
		gone := ok && (info.State == api.AttachmentRedacted || info.State == api.AttachmentWithdrawn) && !cited[id]
		if (!ok || gone) && !guardRef.Off() {
			what := "no attachment of " + c.WSKey
			fix := "Attach the file to a ticket of " + c.WSKey + ", then name it."
			if !strings.Contains(place.Place, "[") {
				// A text's place, as body; options[1].images[2] holds no quote.
				fix = strings.TrimSuffix(fix, ".") + "; or put the reference in a code span if it is only quoted."
			}
			if ok {
				what = info.State
				fix = "Name another attachment; this one's bytes are gone."
			}
			p := problem.InvalidReference(fmt.Sprintf("%s names %s, which is %s.", cmp.Or(place.Name, place.Place), id, what), fix)
			p.Field = place.Place
			return nil, p
		}
		if guardRef.Off() {
			continue
		}
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO attachment_ref (workspace_id, attachment_id, object, object_id, place, seq)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, c.WS, id, place.Object, place.ID, place.Place, seq); err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}
