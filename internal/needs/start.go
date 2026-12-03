package needs

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Start here (R464, R469) is one action row, never a list, shown only when
// it stands out: it is overdue, its urgency is urgent or high, or it holds
// up someone's work, which is that it blocks a ticket (its cost names one).
// An agent with a live claim on a ticket it blocks waits on it. A row an
// agent asked, blocking nothing, holds up nothing. The most overdue goes
// first, then urgent before high, then one that holds up work, then the
// oldest; ties keep needs.get's own order. An old row alone does not stand
// out. A weigh-in (a lean row) is never the start: the decision is someone
// else's to make. Whatever the reason it stands out, a row that blocks a
// ticket says which, and which agent waits on it.

const (
	startOverdue = "overdue"
	startUrgency = "urgency"
	startHolds   = "holds"
)

// startRow is a candidate: the row and the ticket it blocks.
type startRow struct {
	row   api.OwedRow
	holds string
}

func (s startRow) urgent() bool {
	return s.row.Urgency == api.UrgencyUrgent || s.row.Urgency == api.UrgencyHigh
}

func (s startRow) holdsUp() bool { return s.holds != "" }

func (s startRow) standsOut() bool { return s.row.Overdue || s.urgent() || s.holdsUp() }

// urgencyRank orders urgent before high before the rest.
func urgencyRank(u string) int {
	switch u {
	case api.UrgencyUrgent:
		return 0
	case api.UrgencyHigh:
		return 1
	}
	return 2
}

// compareStart is R469's order: overdue first, the most overdue first;
// then urgent, then high; then one that holds up work; then the oldest.
func compareStart(a, b startRow) int {
	if a.row.Overdue != b.row.Overdue {
		if a.row.Overdue {
			return -1
		}
		return 1
	}
	if a.row.Overdue && a.row.DueAt != b.row.DueAt {
		return cmp.Compare(a.row.DueAt, b.row.DueAt)
	}
	if c := cmp.Compare(urgencyRank(a.row.Urgency), urgencyRank(b.row.Urgency)); c != 0 {
		return c
	}
	if a.holdsUp() != b.holdsUp() {
		if a.holdsUp() {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.row.Since, b.row.Since)
}

// holdsOf is the first ticket row r blocks, by key, as its cost names it
// ("blocks PA-6", or "blocks PA-6 and 2 more"); "" when it blocks none.
// Every source that writes a row's cost writes it so (a decision's, a
// question's, a wait's and a review's), and a review row's cost is its only
// record of the tickets waiting on it, so Start here reads what the row
// shows.
func holdsOf(r api.OwedRow) string {
	rest, ok := strings.CutPrefix(r.Cost, "blocks ")
	if !ok {
		return ""
	}
	key, _, _ := strings.Cut(rest, " ")
	return key
}

// pickStart picks Start here from every action section's rows, filtered by
// the read's workspace and urgency as its sections are, before they are
// paged: rows are bySection's, in needs.get's order, not yet fitted. It
// returns nil when no row stands out. spaces gives each workspace's id by
// key, for the claims on the tickets a row blocks.
func pickStart(ctx context.Context, q store.Queryer, now int64, in *api.NeedsGetIn, spaces []space, bySection map[string][]api.OwedRow) (*api.NeedsStart, error) {
	if guardStart.Off() {
		return nil, nil
	}
	var rows []startRow
	for _, s := range actionSections {
		shown := filterRows(bySection[s], "", in.Workspace, in.Urgency)
		if guardStartAllRows.Off() && len(shown) > api.NeedsRows {
			shown = shown[:api.NeedsRows]
		}
		for _, r := range shown {
			if r.Lean {
				continue
			}
			rows = append(rows, startRow{row: r, holds: holdsOf(r)})
		}
	}
	if !guardStartOrder.Off() {
		slices.SortStableFunc(rows, compareStart)
	}
	i := slices.IndexFunc(rows, startRow.standsOut)
	if i < 0 {
		return nil, nil
	}
	pick := rows[i]
	out := &api.NeedsStart{Row: fitted([]api.OwedRow{pick.row})[0]}
	switch {
	case pick.row.Overdue:
		out.Why = startOverdue
	case pick.urgent():
		out.Why = startUrgency
	default:
		out.Why = startHolds
	}
	// Whatever why says, a row that blocks a ticket names it, and the
	// agent waiting on it with the ticket that agent claims.
	if pick.holdsUp() {
		waiting, claimed, err := claimingAgent(ctx, q, now, spaces, pick.row)
		if err != nil {
			return nil, err
		}
		out.Holds, out.Waiting = pick.holds, waiting
		if waiting != "" {
			out.Holds = claimed
		}
	}
	return out, nil
}

// claimingAgent is the agent, by handle, that holds a live claim on a
// ticket row r blocks (the one its cost names, or one of its waits'), and
// that ticket by key, the first by number; "" when none does. A claim is live as ticket.LiveClaimCond says: active,
// its lease not run out, its session neither ended nor expired.
func claimingAgent(ctx context.Context, q store.Queryer, now int64, spaces []space, r api.OwedRow) (string, string, error) {
	key := holdsOf(r)
	wsKey, digits, ok := strings.Cut(key, "-")
	num, err := strconv.ParseInt(digits, 10, 64)
	if !ok || err != nil {
		return "", "", nil
	}
	var ws int64
	for _, s := range spaces {
		if s.key == wsKey {
			ws = s.id
		}
	}
	if ws == 0 {
		return "", "", nil
	}
	args := []any{ws, num}
	waits := ""
	if len(r.Waits) > 0 {
		waits = ` OR c.ticket_id IN (SELECT w.ticket_id FROM wait w WHERE w.workspace_id = c.workspace_id AND w.id IN (?` +
			strings.Repeat(", ?", len(r.Waits)-1) + `))`
		for _, w := range r.Waits {
			args = append(args, w)
		}
	}
	args = append(args, core.KindAgent, now, now)
	rows, err := q.QueryContext(ctx, `SELECT a.handle, t.number FROM claim c JOIN session s ON s.id = c.session_id JOIN actor a ON a.id = c.actor_id
		JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
		WHERE c.workspace_id = ? AND (t.number = ?`+waits+`) AND a.kind = ? AND `+ticket.LiveClaimCond+`
		ORDER BY t.number, a.handle LIMIT 1`, args...)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	var h, claimed string
	if rows.Next() {
		var n int64
		if err := rows.Scan(&h, &n); err != nil {
			return "", "", err
		}
		claimed = wsKey + "-" + strconv.FormatInt(n, 10)
	}
	return h, claimed, rows.Err()
}
