package ticket

import (
	"fmt"
	"slices"
	"strings"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
)

// Mentions in a summary (R376). @handle in a summary's text, outside code,
// names a member of the workspace, as in an entry (BAT-67). A change to the
// summary, on create, summary.update or a move, records the members its
// text mentions that the same field's text before it did not
// (summary_mention, by the summary's version and the field), and its event
// is addressed to them, so their wait wakes and their FYI, a person's or an
// agent's, shows who mentioned them and where. A handle the field's text
// already named tells no one again, and taking one out clears nothing
// told. The writer's own handle, and a handle naming no member, tell no
// one. The writer is whoever wrote the words: the proposer, when the
// change approves a proposal (R393).

var (
	guardSummaryMention = guard.Declare("summary_mention",
		"a summary change that mentions a member records no mention, so FYI does not show it")
	guardSummaryMentionNew = guard.Declare("summary_mention_new",
		"a summary change tells again a member whose handle the field's text already named")
	guardSummaryMentionAudience = guard.Declare("summary_mention_audience",
		"a summary change's event is not addressed to the members it mentions, so their wait does not wake")
	guardSummaryMentionWarning = guard.Declare("summary_mention_warning",
		"a summary change that names a handle naming no member carries no unknown_mention warning (R390)")
)

// summaryTextFields are the summary's texts, in the order a change reads
// them.
var summaryTextFields = []string{"goal", "status", "next_step", "notes"}

// summaryMention is a member a summary change mentions, by actor id, and
// the field whose text mentions it.
type summaryMention struct{ field, actor string }

// UnknownMentionCode is the warning of a text that mentions a handle
// naming no member of the workspace: an entry's, a document comment's, a
// summary's or a step's detail's (BAT-67; R390).
const UnknownMentionCode = "unknown_mention"

// UnknownMentionWarning is the unknown_mention warning on field, naming the
// handles unknown, which name no member of workspace wsKey: what was
// written, kept ("entry", "comment", "summary", "step"), is kept, and they
// stay text. None when unknown is empty.
func UnknownMentionWarning(wsKey, field, kept string, unknown []string) []problem.Violation {
	if len(unknown) == 0 {
		return nil
	}
	verb, stays := "names no member", "the handle stays text"
	if len(unknown) > 1 {
		verb, stays = "name no member", "the handles stay text"
	}
	return []problem.Violation{{Code: UnknownMentionCode, Field: field, Detail: fmt.Sprintf(
		"@%s %s of %s, so no one was told; the %s is kept and %s. member.list (GET /v1/workspaces/%s/members) lists the members.",
		strings.Join(unknown, ", @"), verb, wsKey, kept, stays, wsKey)}}
}

// newMentions reads the members next's texts mention that cur's, field by
// field, did not: on create, cur is the empty summary. Its warnings are
// unknown_mention's, under each changed field whose text names a handle
// naming no member, as an entry naming it warns (R390).
func newMentions(c *core.Cmd, cur, next *summary) ([]summaryMention, []problem.Violation, error) {
	if guardSummaryMention.Off() {
		return nil, nil, nil
	}
	was, now := cur.texts(), next.texts()
	type named struct {
		field, handle string
		added         bool
	}
	var said []named
	handles := map[string]bool{}
	for _, f := range summaryTextFields {
		if now[f] == was[f] {
			continue
		}
		before := map[string]bool{}
		if !guardSummaryMentionNew.Off() {
			for _, h := range mdref.Mentions(was[f]) {
				before[h] = true
			}
		}
		for _, h := range mdref.Mentions(now[f]) {
			said = append(said, named{f, h, !before[h]})
			handles[h] = true
		}
	}
	if len(said) == 0 {
		return nil, nil, nil
	}
	ids, err := MemberIDs(c, handles)
	if err != nil {
		return nil, nil, err
	}
	var out []summaryMention
	unknown := map[string][]string{}
	for _, n := range said {
		id, ok := ids[n.handle]
		switch {
		case !ok:
			if !slices.Contains(unknown[n.field], n.handle) {
				unknown[n.field] = append(unknown[n.field], n.handle)
			}
		case id != MentionAuthor(c) && n.added:
			out = append(out, summaryMention{n.field, id})
		}
	}
	var warns []problem.Violation
	if !guardSummaryMentionWarning.Off() {
		for _, f := range summaryTextFields {
			warns = append(warns, UnknownMentionWarning(c.WSKey, f, "summary", unknown[f])...)
		}
	}
	return out, warns, nil
}

// underSummary names newMentions' warnings by the field a create's or a
// move's body writes, as summary.notes: their summary is under summary,
// where summary.update's is at the top (BAT-168).
func underSummary(warns []problem.Violation) []problem.Violation {
	for i := range warns {
		warns[i].Field = "summary." + warns[i].Field
	}
	return warns
}

// MemberIDs maps each handle naming a member of the command's workspace to
// the member's actor id; a handle naming no member is not in it.
func MemberIDs(c *core.Cmd, handles map[string]bool) (map[string]string, error) {
	args := []any{c.WS}
	for h := range handles {
		args = append(args, h)
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.handle, p.id FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.handle IN (?`+strings.Repeat(", ?", len(handles)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[string]string{}
	for rows.Next() {
		var h, id string
		if err := rows.Scan(&h, &id); err != nil {
			return nil, err
		}
		ids[h] = id
	}
	return ids, rows.Err()
}

// MentionAuthor is who wrote a change's words, the author of the mentions
// it adds (R393): the proposer, by actor id, when the change approves a
// proposal, else the actor.
func MentionAuthor(c *core.Cmd) string {
	if p := c.Proposal(); p != nil {
		return p.ProposedBy
	}
	return c.Actor.ID
}

// mentionAudience is the parties a summary change's mentions address: each
// member mentioned, once.
func mentionAudience(ms []summaryMention) []string {
	if guardSummaryMentionAudience.Off() {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, m := range ms {
		if !seen[m.actor] {
			seen[m.actor] = true
			out = append(out, core.AudienceActor+m.actor)
		}
	}
	return out
}

// recordMentions writes a summary change's mentions: the summary's version
// it made, each field and member, its writer and its event seq.
func recordMentions(c *core.Cmd, ticketID string, version, seq int64, ms []summaryMention) error {
	for _, m := range ms {
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO summary_mention (workspace_id, ticket_id, version, field, actor_id, author_id, created_at, created_seq)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, c.WS, ticketID, version, m.field, m.actor, MentionAuthor(c), c.Now, seq); err != nil {
			return err
		}
	}
	return nil
}
