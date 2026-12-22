package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"

	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/ticket"
)

// CheckGroup is the group of the link rows-against-events checks.
const CheckGroup = "link"

// Checks returns the link checks (slice 2c plan, section 3): every link
// event names a link of its workspace; every link has exactly one
// link.added; replaying each workspace's link events rebuilds every link
// row; and the live supersedes and duplicates links, and the parents, hold
// no cycle (I21).
func Checks() []check.Check {
	return []check.Check{
		check.CountZero("a link event naming no link of its workspace", CheckGroup,
			`SELECT COUNT(*) FROM event e WHERE e.object_type = 'link' AND NOT EXISTS (SELECT 1 FROM link l
			 WHERE l.workspace_id = e.workspace_id AND l.id = e.object_id)`),
		check.CountZero("a link without exactly one link.added", CheckGroup,
			`SELECT COUNT(*) FROM link l WHERE (SELECT COUNT(*) FROM event e WHERE e.workspace_id = l.workspace_id
			 AND e.object_id = l.id AND e.type || '' = 'link.added') <> 1`),
		{Name: "a link row that its events do not rebuild", Group: CheckGroup, Run: Replay},
		{Name: "a cycle of supersedes and duplicates links, or of parents (I21)", Group: CheckGroup, Run: noCycles},
	}
}

// noCycles checks that the live supersedes and duplicates links, drawn from
// the obsolete ticket to the canonical one, and the parents, of each
// workspace hold no cycle.
func noCycles(ctx context.Context, q store.Queryer) error {
	links := map[int64]map[string][]string{}
	add := func(m map[int64]map[string][]string, ws int64, from, to string) {
		if m[ws] == nil {
			m[ws] = map[string][]string{}
		}
		m[ws][from] = append(m[ws][from], to)
	}
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, kind, ticket_id, target_ticket_id FROM link WHERE removed_at IS NULL
		AND kind IN ('duplicates', 'supersedes', 'fixed-by')`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws int64
		var kind, from, to string
		if err := rows.Scan(&ws, &kind, &from, &to); err != nil {
			rows.Close()
			return err
		}
		if kind == "supersedes" {
			from, to = to, from
		}
		add(links, ws, from, to)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	parents := map[int64]map[string][]string{}
	prows, err := q.QueryContext(ctx, "SELECT workspace_id, id, parent_id FROM ticket WHERE parent_id IS NOT NULL")
	if err != nil {
		return err
	}
	for prows.Next() {
		var ws int64
		var id, parent string
		if err := prows.Scan(&ws, &id, &parent); err != nil {
			prows.Close()
			return err
		}
		add(parents, ws, id, parent)
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return err
	}
	var errs []error
	for what, m := range map[string]map[int64]map[string][]string{"links": links, "parents": parents} {
		for ws, e := range m {
			if c := ticket.FindCycle(e); c != nil {
				errs = append(errs, fmt.Errorf("%s of workspace %d: %v", what, ws, c))
			}
		}
	}
	return errors.Join(errs...)
}

// wantLink is a link as its events rebuild it.
type wantLink struct {
	TicketID, Kind, TargetID, URL, URLKind string
	Removed                                bool
	CreatedSeq, Version                    int64
}

// Replay rebuilds every link from its workspace's link events, in
// sequence order, and compares each with its row. The events name tickets
// by key, read back to ids from the workspace's tickets.
func Replay(ctx context.Context, q store.Queryer) error {
	ids := map[string]string{} // ticket id by "<workspace id>/<key>"
	trows, err := q.QueryContext(ctx, "SELECT t.workspace_id, t.id, w.key, t.number FROM ticket t JOIN workspace w ON w.id = t.workspace_id")
	if err != nil {
		return err
	}
	for trows.Next() {
		var ws, n int64
		var id, key string
		if err := trows.Scan(&ws, &id, &key, &n); err != nil {
			trows.Close()
			return err
		}
		ids[fmt.Sprintf("%d/%s-%d", ws, key, n)] = id
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return err
	}
	want := map[string]*wantLink{}
	var errs []error
	bad := func(id, format string, args ...any) {
		if len(errs) < 20 {
			errs = append(errs, fmt.Errorf("link %s: %s", id, fmt.Sprintf(format, args...)))
		}
	}
	// redactedAdd names each link whose link.added carries the marker
	// alone: its later events cannot be replayed onto it, and the
	// redaction's record answers for it.
	redactedAdd := map[string]bool{}
	rows, err := q.QueryContext(ctx, `SELECT workspace_id, seq, type, object_id, version_after, payload, redacted FROM event
		WHERE object_type = 'link' ORDER BY workspace_id, seq`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ws, seq, version, redacted int64
		var typ, id, payload string
		if err := rows.Scan(&ws, &seq, &typ, &id, &version, &payload, &redacted); err != nil {
			rows.Close()
			return err
		}
		if redacted == 1 {
			if typ == EventAdded {
				redactedAdd[id] = true
			}
			continue
		}
		var p addedPayload
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			bad(id, "%s at seq %d: %v", typ, seq, err)
			continue
		}
		switch typ {
		case EventAdded:
			w := &wantLink{TicketID: ids[fmt.Sprintf("%d/%s", ws, p.Ticket)], Kind: p.Kind, URL: p.URL, URLKind: p.URLKind, CreatedSeq: seq, Version: version}
			if p.Target != "" {
				w.TargetID = ids[fmt.Sprintf("%d/%s", ws, p.Target)]
			}
			want[id] = w
		case EventRemoved:
			w := want[id]
			if w == nil {
				if !redactedAdd[id] {
					bad(id, "link.removed at seq %d before link.added", seq)
				}
				continue
			}
			if w.Removed || version != w.Version+1 {
				bad(id, "link.removed at seq %d: removed %v, version_after %d after version %d", seq, w.Removed, version, w.Version)
			}
			w.Removed, w.Version = true, version
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	got, err := q.QueryContext(ctx, `SELECT id, ticket_id, kind, COALESCE(target_ticket_id, ''), COALESCE(url, ''), COALESCE(url_kind, ''),
		removed_at IS NOT NULL, created_seq, version FROM link`)
	if err != nil {
		return err
	}
	defer got.Close()
	byID := map[string]*wantLink{}
	var all []string
	for got.Next() {
		var id string
		r := &wantLink{}
		if err := got.Scan(&id, &r.TicketID, &r.Kind, &r.TargetID, &r.URL, &r.URLKind, &r.Removed, &r.CreatedSeq, &r.Version); err != nil {
			return err
		}
		byID[id] = r
		all = append(all, id)
	}
	if err := got.Err(); err != nil {
		return err
	}
	sort.Strings(all)
	redactedObjs, err := check.RedactedObjects(ctx, q)
	if err != nil {
		return err
	}
	for _, id := range all {
		if redactedObjs[id] {
			continue
		}
		r, w := byID[id], want[id]
		if w == nil {
			bad(id, "no events rebuild it")
			continue
		}
		if !reflect.DeepEqual(*r, *w) {
			bad(id, "the row is %+v; its events say %+v", *r, *w)
		}
	}
	return errors.Join(errs...)
}
