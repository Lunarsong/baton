package needs

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/mdref"
	"baton/internal/store"
)

// summaryEntryType is a summary's mention row's entry type: the row says a
// summary's field mentioned the member, and summary.get opens it.
const summaryEntryType = "summary"

// summaryMentionRows lists, for actor actor, a person or an agent, the
// summaries' changes by someone else that mention it in workspaces ws, made
// since since, the newest first (R376): FYI rows of source mention beside
// entries' and document comments', one for each change, each id the
// change's event (e<workspace>.<seq>) so the fyi marker and fyi.read
// dismiss it, its ticket the summary's, its section the field the mention
// is in (goal, status, next_step or notes, the description), the first one
// when the change mentions it in several, and its text the line of that
// field's text now that mentions the member (mentionLine). With words false a row carries no title or text, for a read that
// counts them. The mentions are SQL here: needs never imports
// internal/ticket's writes.
func summaryMentionRows(ctx context.Context, q store.Queryer, actor string, ws []int64, since int64, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	for _, w := range ws {
		rows, err := q.QueryContext(ctx, `SELECT m.created_seq, m.field, k.key, t.number, t.title, COALESCE(s.goal, ''), COALESCE(s.status, ''),
			COALESCE(s.next_step, ''), COALESCE(s.notes, ''), m.created_at, COALESCE(a.handle, ''), COALESCE(me.handle, '')
			FROM summary_mention m JOIN ticket t ON t.workspace_id = m.workspace_id AND t.id = m.ticket_id
			LEFT JOIN actor me ON me.id = m.actor_id
			JOIN workspace k ON k.id = m.workspace_id
			LEFT JOIN summary s ON s.workspace_id = m.workspace_id AND s.ticket_id = m.ticket_id
			LEFT JOIN actor a ON a.id = m.author_id
			WHERE m.actor_id = ? AND m.workspace_id = ? AND m.created_at >= ? AND m.author_id <> ?
			ORDER BY m.created_seq DESC, m.field`, actor, w, since, actor)
		if err != nil {
			return nil, err
		}
		last, n := int64(-1), 0
		for rows.Next() {
			var field, key, title, goal, status, next, notes, by, handle string
			var seq, num, at int64
			if err := rows.Scan(&seq, &field, &key, &num, &title, &goal, &status, &next, &notes, &at, &by, &handle); err != nil {
				rows.Close()
				return nil, err
			}
			if seq == last || n >= entry.MentionsMax {
				continue
			}
			last, n = seq, n+1
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", w, seq), At: at, Source: api.CheckMention, Workspace: key,
				Ticket: fmt.Sprintf("%s-%d", key, num), Actor: by, EntryType: summaryEntryType, Read: "summary.get", Section: field}
			if words {
				text := map[string]string{"goal": goal, "status": status, "next_step": next, "notes": notes}[field]
				r.Title, _ = core.CutText(title, 80)
				r.What, _ = core.CutText(mentionLine(text, handle), docMentionText)
			}
			out = append(out, r)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// mentionLine is the line of text that mentions handle, trimmed, what a
// summary's mention row quotes; text whole, its start quoted, when no line
// does (a redaction or a later change took the mention out).
func mentionLine(text, handle string) string {
	for _, line := range strings.Split(text, "\n") {
		if slices.Contains(mdref.Mentions(line), handle) {
			return strings.TrimSpace(line)
		}
	}
	return text
}
