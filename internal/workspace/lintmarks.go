package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// markedPayload is what lint_mark.list reads of an entry.appended event:
// its ticket and the paths its body marks (R209, BAT-29).
type markedPayload struct {
	Ticket string         `json:"ticket"`
	Type   string         `json:"type"`
	Marks  []api.HostMark `json:"marks"`
}

// listLintMarks is lint_mark.list: the entries of the workspace that mark
// a path on a host, newest first, read from their entry.appended events, in
// pages of limit entries or 8 KB. It scans the workspace's entry events
// whose payload records marks; the cursor is the last listed event's seq.
func listLintMarks(ctx context.Context, c *core.ReadCmd, in *api.LintMarkListIn) (*api.LintMarkListOut, error) {
	before := int64(-1)
	if in.Cursor != "" {
		n, err := strconv.ParseInt(in.Cursor, 10, 64)
		if err != nil || n <= 0 {
			return nil, problem.Validation("cursor", "The cursor is not one lint_mark.list gave.")
		}
		before = n
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	var out *api.LintMarkListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		_, head, err := rulesetHead(ctx, q, c.WS)
		if err != nil {
			return err
		}
		query, args := `SELECT seq, at, actor, object_id, payload FROM event WHERE workspace_id = ? AND type = 'entry.appended'
			AND payload LIKE '%"marks":[%'`, []any{c.WS}
		if before > 0 {
			query, args = query+" AND seq < ?", append(args, before)
		}
		rows, err := q.QueryContext(ctx, query+" ORDER BY seq DESC LIMIT ?", append(args, limit+1)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		page, scanned, more := []api.LintMarkView{}, []int64{}, false
		for rows.Next() {
			var seq, at int64
			var actor, id, payload string
			if err := rows.Scan(&seq, &at, &actor, &id, &payload); err != nil {
				return err
			}
			if len(scanned) == limit {
				more = true
				break
			}
			var p markedPayload
			var a api.Actor
			if err := json.Unmarshal([]byte(payload), &p); err != nil {
				return fmt.Errorf("event %d payload: %w", seq, err)
			}
			if err := json.Unmarshal([]byte(actor), &a); err != nil {
				return fmt.Errorf("event %d actor: %w", seq, err)
			}
			scanned = append(scanned, seq)
			if len(p.Marks) == 0 {
				continue
			}
			page = append(page, api.LintMarkView{Entry: id, Type: p.Type, Ticket: p.Ticket, Marks: p.Marks,
				Written: api.Changed{At: at, Seq: seq, By: api.Actor{Handle: a.Handle, Kind: a.Kind, HostLabel: a.HostLabel}}})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		out = &api.LintMarkListOut{Marks: page, AsOfSeq: head}
		k := core.FitPage(len(page), core.PageBudget, func(k int) int {
			p := *out
			p.Marks = page[:k]
			if k > 0 {
				p.NextCursor = strconv.FormatInt(page[k-1].Written.Seq, 10)
			}
			return core.EncodedLen(&p)
		})
		out.Marks = page[:k]
		switch {
		case k < len(page):
			out.NextCursor = strconv.FormatInt(page[k-1].Written.Seq, 10)
		case more && len(scanned) > 0:
			out.NextCursor = strconv.FormatInt(scanned[len(scanned)-1], 10)
		}
		return nil
	})
	return out, err
}
