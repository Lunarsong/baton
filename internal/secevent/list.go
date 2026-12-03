package secevent

import (
	"context"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

// minuteMs is a bucket's minute, in milliseconds.
const minuteMs = 60000

var (
	guardListCursor = guard.Declare("sec_list_cursor",
		"security_event.list's next page skips the rest of the minute the last page stopped in")
	guardListRefusals = guard.Declare("sec_list_refusals",
		"security_event.list lists each sign-in beside the refusals")
)

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindRead(r, "security_event.list", list)
	core.BindRead(r, "me.signins", signins)
}

// Cursor is security_event.list's after and next_after: a bucket's minute
// (as a count of minutes) in the high bits, and how many of that minute's
// rows were sent in the low 32. A page lists the newest minute first and a
// minute's rows in the order they were written (by id, which grows with
// time), so a bucket written to a minute already paged lands after the
// cursor: a page never repeats a row and never skips one. A bucket whose
// count grows after it was paged shows its new count only on a read from
// the start.
func Cursor(minute int64, sent int64) int64 { return minute/minuteMs<<32 | sent }

func uncursor(c int64) (minute, sent int64) { return (c >> 32) * minuteMs, c & (1<<32 - 1) }

const listColumns = `SELECT s.id, s.minute, s.bucket, s.code, s.rule_id, s.address, s.credential_id,
	COALESCE(a.handle, ''), s.operation, s.object, s.count FROM security_event s LEFT JOIN actor a ON a.id = s.actor_id`

type listRow struct {
	id     string
	minute int64
	ev     api.SecurityEvent
}

// list answers security_event.list for an operator: the stream's buckets
// as security_event holds them, newest minute first, limit at a time.
func list(ctx context.Context, c *core.ReadCmd, in *api.SecurityEventListIn) (*api.SecurityEventListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	if in.After < 0 {
		return nil, problem.Validation("after", "after is the previous page's next_after; start again without it.")
	}
	var page []listRow
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		read := func(query string, args ...any) error {
			rows, err := q.QueryContext(ctx, query, args...)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var r listRow
				var bucket string
				var count int64
				if err := rows.Scan(&r.id, &r.minute, &bucket, &r.ev.Code, &r.ev.Rule, &r.ev.Address, &r.ev.Credential, &r.ev.Actor, &r.ev.Operation, &r.ev.Object,
					&count); err != nil {
					return err
				}
				r.ev.Minute, r.ev.Count = r.minute, int(count)
				if r.ev.Actor == "" {
					r.ev.Actor = attempted(bucket)
				}
				page = append(page, r)
			}
			return rows.Err()
		}
		// The operators' list is what was refused or caught: a sign-in's
		// own row is its account's (me.signins).
		skip := core.SecSignedIn
		if guardListRefusals.Off() {
			skip = ""
		}
		if in.After == 0 {
			return read(listColumns+" WHERE s.code <> ? ORDER BY s.minute DESC, s.id LIMIT ?", skip, limit)
		}
		minute, sent := uncursor(in.After)
		if !guardListCursor.Off() {
			if err := read(listColumns+" WHERE s.code <> ? AND s.minute = ? ORDER BY s.id LIMIT ? OFFSET ?", skip, minute, limit, sent); err != nil {
				return err
			}
		}
		if len(page) < limit {
			return read(listColumns+" WHERE s.code <> ? AND s.minute < ? ORDER BY s.minute DESC, s.id LIMIT ?", skip, minute, limit-len(page))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := &api.SecurityEventListOut{Events: make([]api.SecurityEvent, 0, len(page))}
	for _, r := range page {
		out.Events = append(out.Events, r.ev)
	}
	if len(page) == limit {
		last := page[len(page)-1].minute
		sent := int64(0)
		for _, r := range page {
			if r.minute == last {
				sent++
			}
		}
		if m, s := uncursor(in.After); in.After != 0 && m == last {
			sent += s
		}
		out.NextAfter = Cursor(last, sent)
	}
	return out, nil
}

// attempted is a failed sign-in's attempted handle, which only its
// bucket's key holds ("minute|handle:<h>|…").
func attempted(bucket string) string {
	parts := strings.Split(bucket, "|")
	if len(parts) > 1 {
		if h, ok := strings.CutPrefix(parts[1], "handle:"); ok {
			return h
		}
	}
	return ""
}
