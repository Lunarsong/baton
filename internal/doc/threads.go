package doc

import (
	"context"
	"fmt"
	"strconv"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// doc.comments (R343): a document's threads, open or resolved, by section,
// each with its replies under it, and one thread by any of its comments.
// A thread is resolved and reopened by its first comment, so a reply's
// state is its thread's.

const (
	// threadBudget is doc.comments' page (appendix A3).
	threadBudget = 24 << 10
	// threadRows is the most threads a page reads.
	threadRows = 100
)

// commentRow is a comment as doc.read and doc.comments read it.
type commentRow struct {
	api.DocComment
	section string
	seq     int64
}

// commentRows reads the comments where picks, with who resolved a thread
// and when: the time of the event that resolved it. where may name root,
// a reply's thread's first comment.
func commentRows(ctx context.Context, q store.Queryer, where string, args ...any) ([]commentRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT dc.id, COALESCE(dc.reply_to, ''), COALESCE(dc.quote, ''), dc.body, a.handle, dc.created_at,
		dc.on_version, COALESCE(r.handle, ''), COALESCE(e.at, 0), dc.section_id, dc.created_seq
		FROM document_comment dc JOIN actor a ON a.id = dc.actor_id
		LEFT JOIN actor r ON r.id = dc.resolved_by
		LEFT JOIN event e ON e.workspace_id = dc.workspace_id AND e.seq = dc.resolved_seq
		LEFT JOIN document_comment root ON root.id = dc.reply_to
		WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []commentRow
	for rows.Next() {
		var r commentRow
		if err := rows.Scan(&r.ID, &r.ReplyTo, &r.Quote, &r.Body, &r.By, &r.At, &r.OnVersion, &r.ResolvedBy, &r.ResolvedAt,
			&r.section, &r.seq); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// threads is doc.comments: without thread, the threads oldest first, whole,
// while a page fits 24 KB, a first thread too long alone with its replies
// cut and counted; with thread, that thread with its replies after cursor
// while they fit, one at least.
func threads(ctx context.Context, c *core.ReadCmd, in *api.DocCommentsIn) (*api.DocCommentsOut, error) {
	var after int64
	if in.Cursor != "" {
		n, err := strconv.ParseInt(in.Cursor, 10, 64)
		if err != nil || n < 0 {
			return nil, problem.Validation("cursor", "This cursor is not one doc.comments gave: send the next of the previous page, or none.")
		}
		after = n
	}
	out := &api.DocCommentsOut{Threads: []api.DocThread{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		d, err := loadDoc(ctx, q, c.WS, c.WSKey, in.Doc)
		if err != nil {
			return err
		}
		if in.Thread != "" {
			return oneThread(ctx, q, d, in, after, out)
		}
		where, args := "dc.ticket_id = ? AND dc.reply_to IS NULL AND dc.created_seq > ?", []any{d.TicketID, after}
		switch in.State {
		case "open":
			where += " AND dc.resolved_seq IS NULL"
		case "resolved":
			where += " AND dc.resolved_seq IS NOT NULL"
		}
		if in.Section != "" {
			where, args = where+" AND dc.section_id = ?", append(args, in.Section)
		}
		heads, err := commentRows(ctx, q, where+" ORDER BY dc.created_seq LIMIT ?", append(args, threadRows+1)...)
		if err != nil || len(heads) == 0 {
			return err
		}
		more := len(heads) > threadRows
		if more {
			heads = heads[:threadRows]
		}
		ids := make([]string, len(heads))
		for i, h := range heads {
			ids[i] = h.ID
		}
		replies, err := commentRows(ctx, q, "dc.ticket_id = ? AND dc.reply_to IN ("+marks(len(ids))+") ORDER BY dc.created_seq",
			append([]any{d.TicketID}, anys(ids)...)...)
		if err != nil {
			return err
		}
		under := map[string][]commentRow{}
		for _, r := range replies {
			under[r.ReplyTo] = append(under[r.ReplyTo], r)
		}
		total := size(out) + len(`,"next":"9223372036854775807"`)
		for i, h := range heads {
			th := api.DocThread{DocComment: h.DocComment, Section: h.section}
			for _, r := range under[h.ID] {
				th.Replies = append(th.Replies, r.DocComment)
			}
			n := size(th) + 1
			if total+n > threadBudget {
				if i > 0 {
					out.Next = strconv.FormatInt(heads[i-1].seq, 10)
					return nil
				}
				fitReplies(&th, under[h.ID], threadBudget-total, false)
				n = size(th) + 1
			}
			total += n
			out.Threads = append(out.Threads, th)
		}
		if more {
			out.Next = strconv.FormatInt(heads[len(heads)-1].seq, 10)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// oneThread is doc.comments with thread: the thread holding that comment,
// with its replies after the reply seq after.
func oneThread(ctx context.Context, q store.Queryer, d *docRow, in *api.DocCommentsIn, after int64, out *api.DocCommentsOut) error {
	heads, err := commentRows(ctx, q, `dc.ticket_id = ? AND dc.id = (SELECT COALESCE(x.reply_to, x.id) FROM document_comment x
		WHERE x.ticket_id = ? AND x.id = ?)`, d.TicketID, d.TicketID, in.Thread)
	if err != nil {
		return err
	}
	if len(heads) == 0 {
		return problem.NotFound(fmt.Sprintf("Comment %s on %s", in.Thread, in.Doc))
	}
	replies, err := commentRows(ctx, q, "dc.ticket_id = ? AND dc.reply_to = ? AND dc.created_seq > ? ORDER BY dc.created_seq",
		d.TicketID, heads[0].ID, after)
	if err != nil {
		return err
	}
	th := api.DocThread{DocComment: heads[0].DocComment, Section: heads[0].section}
	if last := fitReplies(&th, replies, threadBudget-size(out)-len(`,"next":"9223372036854775807"`), true); th.RepliesMore > 0 {
		out.Next = strconv.FormatInt(last, 10)
	}
	out.Threads = append(out.Threads, th)
	return nil
}

// fitReplies sets th's replies to the first of all that fit room with it,
// one at least when atLeastOne, counts the rest in replies_more, and gives
// the last reply's seq.
func fitReplies(th *api.DocThread, all []commentRow, room int, atLeastOne bool) int64 {
	th.Replies, th.RepliesMore = nil, 0
	used := size(th) + len(`,"replies":[],"replies_more":64000`) + 1
	var last int64
	for i, r := range all {
		if used += size(r.DocComment) + 1; used > room && (i > 0 || !atLeastOne) {
			th.RepliesMore = len(all) - i
			break
		}
		th.Replies, last = append(th.Replies, r.DocComment), r.seq
	}
	return last
}
