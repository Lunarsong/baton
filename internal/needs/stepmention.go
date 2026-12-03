package needs

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/store"
)

// stepEntryType is a step's mention row's entry type: the row says a
// step's detail mentioned the member, and item.get opens the step.
const stepEntryType = "step"

// stepWordsMax is the most bytes of a step's words its mention's row
// carries (R393); fitCheck cuts them to 40, then 12, when the row needs
// the room, as it cuts a title.
const stepWordsMax = 60

// stepMentionRows lists, for actor actor, a person or an agent, the
// changes by someone else to steps' details that mention it in workspaces
// ws, made since since, the newest first (R390): FYI rows of source
// mention beside summaries', one for each change, each id the change's
// event (e<workspace>.<seq>) so the fyi marker and fyi.read dismiss it, its
// ticket the step's, its object the step, and its text the line of the
// step's detail now that mentions the member (mentionLine). With words
// false a row carries no title or text, for a read that counts them. The
// mentions are SQL here, as a summary's are.
func stepMentionRows(ctx context.Context, q store.Queryer, actor string, ws []int64, since int64, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	for _, w := range ws {
		rows, err := q.QueryContext(ctx, `SELECT m.created_seq, m.item_id, k.key, t.number, t.title, i.text, COALESCE(i.detail, ''), m.created_at,
			COALESCE(a.handle, ''), COALESCE(me.handle, '')
			FROM item_mention m JOIN item i ON i.workspace_id = m.workspace_id AND i.id = m.item_id
			JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
			JOIN workspace k ON k.id = m.workspace_id
			LEFT JOIN actor me ON me.id = m.actor_id
			LEFT JOIN actor a ON a.id = m.author_id
			WHERE m.actor_id = ? AND m.workspace_id = ? AND m.created_at >= ? AND m.author_id <> ?
			ORDER BY m.created_seq DESC`, actor, w, since, actor)
		if err != nil {
			return nil, err
		}
		n := 0
		for rows.Next() {
			var item, key, title, text, detail, by, handle string
			var seq, num, at int64
			if err := rows.Scan(&seq, &item, &key, &num, &title, &text, &detail, &at, &by, &handle); err != nil {
				rows.Close()
				return nil, err
			}
			if n >= entry.MentionsMax {
				continue
			}
			n++
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", w, seq), At: at, Source: api.CheckMention, Workspace: key,
				Ticket: fmt.Sprintf("%s-%d", key, num), Object: item, Actor: by, EntryType: stepEntryType, Read: "item.get"}
			if words {
				var cut bool
				r.Title, _ = core.CutText(title, 80)
				r.Step, cut = core.CutText(text, stepWordsMax)
				r.What, _ = core.CutText(mentionLine(detail, handle), docMentionText)
				r.Truncated = r.Truncated || cut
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
