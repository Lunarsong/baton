package item

import (
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/ticket"
)

// Mentions in a step's detail (R390), as in a summary (R376). @handle in a
// detail's Markdown, outside code, names a member of the workspace. A step
// added with a detail, or a change to its detail, records the members the
// new detail mentions that the detail before it did not (item_mention, by
// the item's version the change made), and its event is addressed to them,
// so their wait wakes and their FYI, a person's or an agent's, shows who
// mentioned them in which step. A handle the detail already named tells no
// one again; the writer's own handle tells no one, the writer being
// whoever wrote the words (the proposer, when the change approves a
// proposal, R393); a handle naming no
// member stays text, and each change that writes it warns with
// unknown_mention, as an entry naming it does. A step a settle moves
// to another ticket keeps its detail and tells no one.

var (
	guardItemMention = guard.Declare("item_mention",
		"a step's detail that mentions a member records no mention, so FYI does not show it (R390)")
	guardItemMentionNew = guard.Declare("item_mention_new",
		"a change to a step's detail tells again a member whose handle the detail already named (R390)")
	guardItemMentionAudience = guard.Declare("item_mention_audience",
		"a step's change is not addressed to the members its detail mentions, so their wait does not wake (R390)")
	guardItemMentionWarning = guard.Declare("item_mention_warning",
		"a step's detail that names a handle naming no member carries no unknown_mention warning (R390)")
)

// detailMentions is what a step's new detail mentions: the members its
// detail before did not name, by actor id, and every handle in it that
// names no member of the workspace, each in the order the detail names it.
type detailMentions struct {
	ids, unknown []string
}

// mentionsAdded reads the mentions detail now adds to detail was: on add,
// was is empty.
func mentionsAdded(c *core.Cmd, was, now string) (*detailMentions, error) {
	out := &detailMentions{}
	if was == now || guardItemMention.Off() {
		return out, nil
	}
	before := map[string]bool{}
	if !guardItemMentionNew.Off() {
		for _, h := range mdref.Mentions(was) {
			before[h] = true
		}
	}
	var said []string
	handles := map[string]bool{}
	for _, h := range mdref.Mentions(now) {
		if !handles[h] {
			said, handles[h] = append(said, h), true
		}
	}
	if len(said) == 0 {
		return out, nil
	}
	ids, err := ticket.MemberIDs(c, handles)
	if err != nil {
		return nil, err
	}
	for _, h := range said {
		switch id, ok := ids[h]; {
		case !ok:
			out.unknown = append(out.unknown, h)
		case id != ticket.MentionAuthor(c) && !before[h]:
			out.ids = append(out.ids, id)
		}
	}
	return out, nil
}

// audience is the parties the mentions address: each member mentioned.
func (m *detailMentions) audience() []string {
	if guardItemMentionAudience.Off() {
		return nil
	}
	var out []string
	for _, id := range m.ids {
		out = append(out, core.AudienceActor+id)
	}
	return out
}

// record writes the mentions of the change event seq made, at the item's
// version it made.
func (m *detailMentions) record(c *core.Cmd, itemID string, version, seq int64) error {
	for _, id := range m.ids {
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO item_mention (workspace_id, item_id, version, actor_id, author_id, created_at, created_seq)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, c.WS, itemID, version, id, ticket.MentionAuthor(c), c.Now, seq); err != nil {
			return err
		}
	}
	return nil
}

// warning is the unknown_mention warning on field: the step is kept, and
// the handles stay text.
func (m *detailMentions) warning(wsKey, field string) []problem.Violation {
	if guardItemMentionWarning.Off() {
		return nil
	}
	return ticket.UnknownMentionWarning(wsKey, field, "step", m.unknown)
}
