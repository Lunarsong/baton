// Package link holds a ticket's typed links (design 2; appendix E2; slice
// 2c plan, sections 2, 3 and 10): duplicates, relates-to and supersedes
// between tickets of a workspace, drawn from the obsolete ticket to the
// canonical one, and external links to a web address. It is the link
// table's only writer: link.add, link.remove, link.get and link.list. A
// blocks or blocked-by adds a ticket wait through the wait package, and a
// child-of or parent-of sets a ticket's parent through the ticket package,
// neither with a link row (ruling R149).
//
// It imports internal/ticket and internal/wait, never the reverse: its
// Provide registers the link source the current-state view reads its
// links line from. internal/app registers this module after decision's.
package link

import (
	"context"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
)

// IDPrefix starts a link's id.
const IDPrefix = "l"

// The events and object type of links (appendix A10).
const (
	EventAdded   = "link.added"
	EventRemoved = "link.removed"
	ObjectType   = "link"
)

var guardCycleLinks = guard.Declare("cycle_links",
	"a supersedes or duplicates link may close a cycle, a ticket's link to itself included (I21)")

// Module returns the package's plug-in for internal/app. Its Provide
// registers the ticket package's link source; its Bind binds the link
// operations.
func Module() deps.Module {
	return deps.Module{Name: "link", Provide: func(*deps.Deps) { ticket.UseLinks(source{}) }, Bind: bind, Checks: Checks()}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "link.add", addHandler())
	core.BindWrite(r, "link.remove", removeHandler())
	core.BindRead(r, "link.get", getLink)
	core.BindRead(r, "link.list", listLinks)
}

// link is one link, as its row holds it, with its tickets' keys.
type link struct {
	ID, TicketID, TicketKey string
	Kind                    string
	TargetID, TargetKey     string
	URL, URLKind            string
	LiveStatus              string
	RemovedAt               int64
	RemovedBy               string
	CreatedSeq, CreatedAt   int64
	Version                 int64
}

const columns = `l.id, l.ticket_id, l.kind, COALESCE(l.target_ticket_id, ''), COALESCE(l.url, ''), COALESCE(l.url_kind, ''),
	COALESCE(l.live_status, ''), COALESCE(l.removed_at, 0), COALESCE(l.removed_by, ''), l.created_seq, l.created_at, l.version,
	ws.key, t.number, COALESCE(tt.number, 0)`

const from = ` FROM link l JOIN ticket t ON t.workspace_id = l.workspace_id AND t.id = l.ticket_id
	JOIN workspace ws ON ws.id = l.workspace_id
	LEFT JOIN ticket tt ON tt.workspace_id = l.workspace_id AND tt.id = l.target_ticket_id`

func scan(sc interface{ Scan(...any) error }) (*link, error) {
	l := &link{}
	var wsKey string
	var n, tn int64
	if err := sc.Scan(&l.ID, &l.TicketID, &l.Kind, &l.TargetID, &l.URL, &l.URLKind, &l.LiveStatus, &l.RemovedAt, &l.RemovedBy,
		&l.CreatedSeq, &l.CreatedAt, &l.Version, &wsKey, &n, &tn); err != nil {
		return nil, err
	}
	l.TicketKey = fmt.Sprintf("%s-%d", wsKey, n)
	if l.TargetID != "" {
		l.TargetKey = fmt.Sprintf("%s-%d", wsKey, tn)
	}
	return l, nil
}

func list(ctx context.Context, q store.Queryer, query string, args ...any) ([]*link, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*link
	for rows.Next() {
		l, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// kindOrder is the order a ticket's links are listed in.
var kindOrder = map[string]int{api.LinkSupersedes: 0, api.LinkDuplicates: 1, api.LinkRelatesTo: 2, api.LinkExternal: 3}

// ofTicket lists the links a ticket is at either end of, live ones, removed
// ones or both, by kind, then oldest first.
func ofTicket(ctx context.Context, q store.Queryer, ws int64, ticketID string, live, removed bool) ([]*link, error) {
	query := "SELECT " + columns + from + " WHERE l.workspace_id = ? AND (l.ticket_id = ? OR l.target_ticket_id = ?)"
	switch {
	case live && !removed:
		query += " AND l.removed_at IS NULL"
	case removed && !live:
		query += " AND l.removed_at IS NOT NULL"
	}
	all, err := list(ctx, q, query+" ORDER BY l.created_seq, l.id", ws, ticketID, ticketID)
	if err != nil {
		return nil, err
	}
	for i := 1; i < len(all); i++ {
		for j := i; j > 0 && kindOrder[all[j].Kind] < kindOrder[all[j-1].Kind]; j-- {
			all[j], all[j-1] = all[j-1], all[j]
		}
	}
	return all, nil
}

// as reads a link from the ticket named: the other end, and whether it was
// drawn from that other end ("duplicated by PA-9").
func (l *link) as(ticketID string) (other string, reverse bool) {
	if l.TargetID == ticketID && l.TicketID != ticketID {
		return l.TicketKey, true
	}
	return l.TargetKey, false
}

// Edges is the supersedes, duplicates and fixed-by relation of the cycle
// check (I21): each ticket another settles to that other. A duplicates
// link is drawn from the duplicate, a fixed-by link from the fixed ticket
// and a supersedes link from the ticket the newer one supersedes.
func Edges(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	in := placeholders(len(ids))
	args := []any{ws}
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, args[1:]...)
	rows, err := q.QueryContext(ctx, `SELECT kind, ticket_id, target_ticket_id FROM link WHERE workspace_id = ? AND removed_at IS NULL
		AND kind IN ('duplicates', 'supersedes', 'fixed-by') AND (ticket_id IN (`+in+`) OR target_ticket_id IN (`+in+`))`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	asked := map[string]bool{}
	for _, id := range ids {
		asked[id] = true
	}
	for rows.Next() {
		var kind, from, to string
		if err := rows.Scan(&kind, &from, &to); err != nil {
			return nil, err
		}
		if kind == api.LinkSupersedes {
			from, to = to, from
		}
		if asked[from] {
			out[from] = append(out[from], to)
		}
	}
	return out, rows.Err()
}

// source is the ticket package's way into a ticket's links line.
type source struct{}

// Current is the current-state view's links line: the parent, the count
// of children, the tickets whose open ticket waits name this one, and the
// live links, at most api.LinkViewRows of each list with their counts.
func (source) Current(ctx context.Context, q store.Queryer, ws int64, ticketID string) (api.CurrentLinks, error) {
	out := api.CurrentLinks{Links: []api.LinkBrief{}}
	var parent string
	if err := q.QueryRowContext(ctx, "SELECT COALESCE(parent_id, '') FROM ticket WHERE workspace_id = ? AND id = ?", ws, ticketID).Scan(&parent); err != nil {
		return out, err
	}
	if parent != "" {
		keys, err := ticket.Keys(ctx, q, ws, []string{parent})
		if err != nil {
			return out, err
		}
		out.Parent = keys[parent]
	}
	if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM ticket WHERE workspace_id = ? AND parent_id = ?", ws, ticketID).Scan(&out.Children); err != nil {
		return out, err
	}
	var wsKey string
	if err := q.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", ws).Scan(&wsKey); err != nil {
		return out, err
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT t.number FROM wait w JOIN ticket t ON t.workspace_id = w.workspace_id AND t.id = w.ticket_id
		WHERE w.workspace_id = ? AND w.kind = 'ticket' AND w.state = 'open' AND w.target = ? ORDER BY t.number`, ws, ticketID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var n int64
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return out, err
		}
		out.BlocksCount++
		if len(out.Blocks) < api.LinkViewRows {
			out.Blocks = append(out.Blocks, fmt.Sprintf("%s-%d", wsKey, n))
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	live, err := ofTicket(ctx, q, ws, ticketID, true, false)
	if err != nil {
		return out, err
	}
	out.Count = len(live)
	for _, l := range live {
		if len(out.Links) == api.LinkViewRows {
			break
		}
		other, reverse := l.as(ticketID)
		b := api.LinkBrief{ID: l.ID, Kind: l.Kind, Ticket: other, Reverse: reverse, URL: l.URL, URLKind: l.URLKind}
		var cut bool
		if b.URL, cut = core.CutText(b.URL, ViewURL); cut {
			b.Truncated = true
		}
		out.Links = append(out.Links, b)
	}
	return out, nil
}

// ViewURL is what the current-state view keeps of an external link's
// address, in bytes.
const ViewURL = 200

func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	s := "?"
	for i := 1; i < n; i++ {
		s += ", ?"
	}
	return s
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}
