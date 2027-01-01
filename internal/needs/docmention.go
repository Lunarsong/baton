package needs

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/store"
)

// docCommentEntryType is a document comment's mention row's entry type:
// the row says what mentioned the person, and doc.read opens it.
const docCommentEntryType = "doc_comment"

// docMentionText is how much of a comment a mention row quotes, as an
// entry's mention row does.
const docMentionText = 120

// docMentionRows lists, for actor actor, a person or an agent, the document
// comments by someone else that mention it in workspaces ws, made since
// since, which it has not answered in their thread since, the newest first
// (design-docs plan, section 3; R316 F; R365): FYI rows of source mention
// beside entries' (entry.MentionRows), each id the comment's doc.commented
// event (e<workspace>.<seq>) so the fyi marker dismisses it, its ticket the
// document's key, its object the comment's id, its section the comment's,
// which doc.read opens. With
// words false a row carries no title or text, for a read that counts them.
// The mentions are SQL here: needs never imports internal/doc (the import
// graph).
func docMentionRows(ctx context.Context, q store.Queryer, actor string, ws []int64, since int64, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	for _, w := range ws {
		rows, err := q.QueryContext(ctx, `SELECT c.id, k.key, t.number, t.title, c.section_id, c.body, c.created_at, c.created_seq, COALESCE(a.handle, '')
			FROM document_comment_mention m JOIN document_comment c ON c.workspace_id = m.workspace_id AND c.id = m.comment_id
			JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
			JOIN workspace k ON k.id = c.workspace_id
			LEFT JOIN actor a ON a.id = c.actor_id
			WHERE m.actor_id = ? AND m.workspace_id = ? AND c.created_at >= ? AND c.actor_id <> ?
			AND NOT EXISTS (SELECT 1 FROM document_comment r WHERE r.workspace_id = c.workspace_id AND r.actor_id = m.actor_id
				AND COALESCE(NULLIF(r.reply_to, ''), r.id) = COALESCE(NULLIF(c.reply_to, ''), c.id) AND r.created_seq > c.created_seq)
			ORDER BY c.created_seq DESC LIMIT ?`, actor, w, since, actor, entry.MentionsMax)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, key, title, section, body, by string
			var num, at, seq int64
			if err := rows.Scan(&id, &key, &num, &title, &section, &body, &at, &seq, &by); err != nil {
				rows.Close()
				return nil, err
			}
			doc := fmt.Sprintf("%s-%d", key, num)
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", w, seq), At: at, Source: api.CheckMention, Workspace: key,
				Ticket: doc, Object: id, Actor: by, EntryType: docCommentEntryType, Read: "doc.read", Section: section}
			if words {
				r.Title, _ = core.CutText(title, 80)
				r.What, _ = core.CutText(body, docMentionText)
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

// Mentions is what mentions actor, an agent with handle handle, in
// workspaces ws in FYI's days for mentions, after each workspace's fyi
// marker, the oldest first: the document comments unanswered in their
// thread (R365), the entries (entry.MentionRows) and the summaries' changes
// (summaryMentionRows) (R376), and the steps' details' changes
// (stepMentionRows) (R390); an agent's FYI in needs.get, and the
// digest's mentions part. Each carries its page on the web as its link; a
// person's FYI row leaves it out, so its title fits the row's 420 bytes.
// With guard fyi_agent_mention off there are none.
func Mentions(ctx context.Context, q store.Queryer, me *core.Actor, ws []int64, now int64, words bool) ([]api.CheckRow, error) {
	actor := me.ID
	if guardFyiAgent.Off() {
		return nil, nil
	}
	since := now - replyDays.Milliseconds()
	rows, err := docMentionRows(ctx, q, actor, ws, since, words)
	if err != nil {
		return nil, err
	}
	if !guardFyiAgentEntry.Off() {
		ents, err := entry.MentionRows(ctx, q, actor, me.Handle, ws, store.NewSince(since), since, words, func(ids []string) (map[string]bool, error) {
			return entry.AnswersIn(ctx, q, me, ws, ids)
		})
		if err != nil {
			return nil, err
		}
		rows = append(rows, ents...)
	}
	sums, err := summaryMentionRows(ctx, q, actor, ws, since, words)
	if err != nil {
		return nil, err
	}
	rows = append(rows, sums...)
	steps, err := stepMentionRows(ctx, q, actor, ws, since, words)
	if err != nil {
		return nil, err
	}
	rows = append(rows, steps...)
	_, marks, err := markers(ctx, q, actor)
	if err != nil {
		return nil, err
	}
	var out []api.CheckRow
	for _, r := range rows {
		if w, seq, ok := eventOf(r.ID); ok && !guardFyiMarker.Off() && seq <= marks[w] {
			continue
		}
		switch r.EntryType {
		case docCommentEntryType:
			r.Link = fmt.Sprintf("/w/%s/docs/%s#comment-%s", r.Workspace, r.Ticket, r.Object)
		case stepEntryType:
			// The arc with that step's detail open (R393).
			r.Link = fmt.Sprintf("/t/%s#step-%s", r.Ticket, r.Object)
		case summaryEntryType:
			r.Link = "/t/" + r.Ticket
		default:
			r.Link = fmt.Sprintf("/t/%s#entry-%s", r.Ticket, r.Object)
		}
		out = append(out, r)
	}
	sortChecks(out)
	return out, nil
}
