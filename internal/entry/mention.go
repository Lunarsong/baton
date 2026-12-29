package entry

import (
	"strings"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// Mentions (BAT-67; R214). @handle in an entry's text, outside code, names
// a member of the workspace. The entry records the members it mentions
// (entry_mention, and its event's mentions), and its event is addressed to
// them, so `baton wait --addressed-to-me` wakes for it and a person sees it
// under FYI, never counted. A handle that names no member stays text, with
// an unknown_mention warning; the author's own handle is no mention. A
// mention never moves or blocks anything.

var (
	guardMentionAudience = guard.Declare("mention_audience",
		"an entry's event is not addressed to the members it mentions, so their wait does not wake")
	guardMentionWarning = guard.Declare("mention_warning",
		"an entry that mentions a handle naming no member of the workspace carries no warning")
)

// UnknownMentionCode is the warning of an entry that mentions a handle
// naming no member of the workspace.
const UnknownMentionCode = ticket.UnknownMentionCode

// mentioned is an entry's mentions: the members it names, by handle and
// actor id in the order the text names them, and the handles that name no
// member of the workspace.
type mentioned struct {
	handles, ids []string
	unknown      []string
	// able are those of them who can write, whom a question that names no
	// one goes to.
	able []recipient
}

// mentionsOf reads body's mentions against the workspace's members.
func mentionsOf(c *core.Cmd, body string) (*mentioned, error) {
	out := &mentioned{}
	handles := mdref.Mentions(body)
	if len(handles) == 0 {
		return out, nil
	}
	args := []any{c.WS}
	for _, h := range handles {
		args = append(args, h)
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.handle, p.id, CASE WHEN p.disabled_at IS NULL AND m.access <> 'viewer' THEN 1 ELSE 0 END,
		CASE WHEN p.kind = 'human' THEN 1 ELSE 0 END FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.handle IN (?`+strings.Repeat(", ?", len(handles)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids, writers := map[string]string{}, map[string]recipient{}
	for rows.Next() {
		var h, id string
		var able, human bool
		if err := rows.Scan(&h, &id, &able, &human); err != nil {
			return nil, err
		}
		if ids[h] = id; able {
			writers[h] = recipient{id: id, handle: h, human: human}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, h := range handles {
		switch id, ok := ids[h]; {
		case !ok:
			out.unknown = append(out.unknown, h)
		case id != c.Actor.ID:
			out.handles, out.ids = append(out.handles, h), append(out.ids, id)
			if r, ok := writers[h]; ok {
				out.able = append(out.able, r)
			}
		}
	}
	return out, nil
}

// audience is the parties the mentions address: each member mentioned.
func (m *mentioned) audience() []string {
	if guardMentionAudience.Off() {
		return nil
	}
	var out []string
	for _, id := range m.ids {
		out = append(out, core.AudienceActor+id)
	}
	return out
}

// record writes the entry's mentions.
func (m *mentioned) record(c *core.Cmd, entryID string) error {
	for _, id := range m.ids {
		if _, err := c.Q.ExecContext(c.Ctx, "INSERT INTO entry_mention (workspace_id, entry_id, actor_id, created_at) VALUES (?, ?, ?, ?)",
			c.WS, entryID, id, c.Now); err != nil {
			return err
		}
	}
	return nil
}

// warning is the unknown_mention warning, naming the handles that name no
// member of the workspace, on the field whose text names them: the entry is
// kept, and they stay text.
func (m *mentioned) warning(wsKey, field string) []problem.Violation {
	if guardMentionWarning.Off() {
		return nil
	}
	return ticket.UnknownMentionWarning(wsKey, field, "entry", m.unknown)
}
