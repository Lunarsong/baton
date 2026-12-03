package item

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/ticket"
)

// What waits on a party here, for internal/needs (slice 2c plan, sections
// 0, 2 and 10; ruling R62): the open items it or its role owns, one row per
// ticket (Unblock), counted once; and a person's FYI rows for their items,
// or their role's, that a ticket's close dropped (F1). internal/needs reads
// these with every source's, so owed.list, needs.get and the board's
// owed_by_me agree. Owed gives every row, whatever after and limit say:
// internal/needs merges the sources' rows, sorts, filters, pages and fits
// them.

// ownedBy reads which owners name party p in workspace ws: its handle and
// role:<label> for each role it holds there, or the role a role party
// names.
func ownedBy(ctx context.Context, q store.Queryer, ws int64, p api.Party) ([]string, error) {
	if p.Kind == "role" {
		return []string{core.AudienceRole + p.Role}, nil
	}
	if p.Kind != "actor" {
		return nil, nil
	}
	owners := []string{p.Handle}
	var labels string
	err := q.QueryRowContext(ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, p.Actor).Scan(&labels)
	if store.IsNoRows(err) {
		return owners, nil
	}
	if err != nil {
		return nil, err
	}
	var roles []string
	if err := json.Unmarshal([]byte(labels), &roles); err != nil {
		return nil, fmt.Errorf("membership role_labels: %w", err)
	}
	for _, r := range roles {
		owners = append(owners, core.AudienceRole+r)
	}
	return owners, nil
}

// Owed lists the tickets whose open items party p or its role owns here,
// or, for an actor, its ticket's holder on a ticket it holds, one row per
// ticket (dir by); an item is owed to no one (dir to).
func Owed(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, after api.OwedCursor, limit int) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if dir == api.OwedDirTo {
		return out, nil
	}
	for _, ws := range p.Workspaces {
		owners, err := ownedBy(ctx, q, ws, p)
		if err != nil {
			return nil, err
		}
		if len(owners) == 0 {
			continue
		}
		// An actor also owes the items its ticket's holder owns on the
		// tickets it holds (ruling 19).
		if p.Kind == "actor" {
			owners = append(owners, ticket.HolderOwner)
		}
		args := []any{ws}
		for _, o := range owners {
			args = append(args, o)
		}
		rows, err := q.QueryContext(ctx, `SELECT i.ticket_id, w.key, t.number, t.title, i.text, i.created_at, i.owner FROM item i
			JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
			JOIN workspace w ON w.id = i.workspace_id
			WHERE i.workspace_id = ? AND i.state = 'open' AND i.owner IN (?`+strings.Repeat(", ?", len(owners)-1)+`)
			ORDER BY t.number, i.position, i.created_at`, args...)
		if err != nil {
			return nil, err
		}
		type owed struct {
			ticket, key, title, text, owner string
			n, at                           int64
		}
		var open []owed
		for rows.Next() {
			var o owed
			if err := rows.Scan(&o.ticket, &o.key, &o.n, &o.title, &o.text, &o.at, &o.owner); err != nil {
				rows.Close()
				return nil, err
			}
			open = append(open, o)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		byTicket := map[string]int{}
		held := map[string]bool{}
		for _, o := range open {
			if o.owner == ticket.HolderOwner {
				h, seen := held[o.ticket]
				if !seen {
					if h, err = ticket.Holds(ctx, q, ws, o.ticket, p.Actor); err != nil {
						return nil, err
					}
					held[o.ticket] = h
				}
				if !h {
					continue
				}
			}
			i, ok := byTicket[o.ticket]
			if !ok {
				i = len(out)
				byTicket[o.ticket] = i
				out = append(out, api.OwedRow{Section: api.SectionUnblock, Kind: "items", Workspace: o.key, Ticket: fmt.Sprintf("%s-%d", o.key, o.n),
					What: o.text, Title: o.title, Since: o.at, Read: "item.list"})
			}
			r := &out[i]
			r.Count++
			if o.at < r.Since {
				r.Since = o.at
			}
		}
	}
	for i := range out {
		if out[i].Count > 1 {
			out[i].What = fmt.Sprintf("%d items, the first: %s", out[i].Count, out[i].What)
		}
	}
	return out, nil
}

// Check lists a person's FYI rows here (F1): their items, or their role's,
// that a ticket's close dropped, from the workspaces named, at or after
// since. Each row's id is its drop's event, e<workspace>.<seq>.
func Check(ctx context.Context, q store.Queryer, human string, workspaces []int64, since api.CheckCursor) ([]api.CheckRow, error) {
	var out []api.CheckRow
	var handle string
	err := q.QueryRowContext(ctx, "SELECT handle FROM actor WHERE id = ?", human).Scan(&handle)
	if store.IsNoRows(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, ws := range workspaces {
		owners, err := ownedBy(ctx, q, ws, api.Party{Kind: "actor", Actor: human, Handle: handle, Human: true})
		if err != nil {
			return nil, err
		}
		args := []any{ws, since.At, "ticket done", "ticket closed"}
		for _, o := range owners {
			args = append(args, o)
		}
		rows, err := q.QueryContext(ctx, `SELECT i.id, COALESCE(i.closed_seq, 0), COALESCE(i.closed_at, 0), i.text, w.key, t.number FROM item i
			JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
			JOIN workspace w ON w.id = i.workspace_id
			WHERE i.workspace_id = ? AND i.state = 'dropped' AND i.closed_at >= ? AND i.drop_reason IN (?, ?)
			AND i.owner IN (?`+strings.Repeat(", ?", len(owners)-1)+`) ORDER BY i.closed_seq`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id, text, key string
			var seq, at, n int64
			if err := rows.Scan(&id, &seq, &at, &text, &key, &n); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, api.CheckRow{ID: fmt.Sprintf("e%d.%d", ws, seq), At: at, Source: "item_dropped", Workspace: key,
				Ticket: fmt.Sprintf("%s-%d", key, n), Object: id, What: text, Read: "item.get"})
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
