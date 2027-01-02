package item

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"sync"
	"time"

	"baton/internal/api"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Slice 3's two behind reasons (R106; O11 F5, R109d; ruling 21), which
// join 2d's registry after its three: claimed_unmoved, then
// items_untouched. Both read a ticket's live agent claim from the claim
// table, as claim.Live defines live: active, its lease not run out and its
// session open. The claim table has no sequence number, so a claim's time
// is its claim.taken or claim.taken_over event, which names it as the
// object.
const (
	// UntouchedChanges is how many substantive changes (2d's one
	// definition: a summary edit, an evidence or hand-off entry, the state's
	// entry) the holder makes after its items' newest touch before they are
	// untouched (F5).
	UntouchedChanges = 2
	// UntouchedAfter is how long after the change that makes them so the
	// holder's items are untouched (F5).
	UntouchedAfter = 30 * time.Minute
)

var (
	guardBehindClaimed = guard.Declare("behind_claimed",
		"a ticket an agent holds in a backlog or ready state is never flagged claimed_unmoved")
	guardItemsUntouched = guard.Declare("items_untouched",
		"a holder's open items untouched across its substantive changes never flag the ticket items_untouched")
	addBehind sync.Once
)

// addBehindReasons registers slice 3's reasons once: the registry is a
// package-level list, and every app built in a process provides again.
func addBehindReasons() {
	addBehind.Do(func() {
		ticket.AddBehindReason(ticket.BehindReason{Code: api.BehindClaimed, In: ticket.InCategories(ticket.NotBegun...), Read: claimedUnmoved})
		ticket.AddBehindReason(ticket.BehindReason{Code: api.BehindItemsUntouched, In: ticket.InCategories(ticket.NotReviewed...), Read: itemsUntouched})
	})
}

// liveHolders is the join and condition for a ticket's live agent claim,
// with its arguments after the scope's: now twice.
const liveHolders = ` FROM claim c JOIN ticket t ON t.workspace_id = c.workspace_id AND t.id = c.ticket_id
	JOIN session x ON x.id = c.session_id JOIN actor a ON a.id = c.actor_id`

func liveCond(now int64) (string, []any) {
	return ` AND c.state = 'active' AND c.expires_at > ? AND x.ended_at IS NULL AND x.expires_at > ? AND a.kind = 'agent'`, []any{now, now}
}

// behindIn is the condition on ticket t: the workspace, its states of the
// categories given in its own workflow (ticket.InStates: an arc's in the
// arc workflow), and the tickets named in only. It is false when the
// config has no such state.
func behindIn(ws int64, cfg *workflow.Config, only []string, cats ...string) (string, []any, bool) {
	in, more := ticket.InStates(cfg, cats...)
	if in == "" {
		return "", nil, false
	}
	cond, args := "t.workspace_id = ? AND "+in, append([]any{ws}, more...)
	if len(only) > 0 {
		cond += " AND t.id IN (" + marks(len(only)) + ")"
		for _, id := range only {
			args = append(args, id)
		}
	}
	return cond, args, true
}

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

// claimedUnmoved (R106, R482): an agent holds the claim, but the ticket is
// in a backlog or ready state. A hold in a review state is the agent's to
// end, and its notice tells it (R482); a move into done or closed ends the
// claim. Its change is the newer of the claim's taking and the ticket's
// entry into its state; its actor is the holder.
func claimedUnmoved(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, now int64) (map[string]ticket.BehindMark, error) {
	if guardBehindClaimed.Off() {
		return nil, nil
	}
	cond, args, ok := behindIn(ws, cfg, only, ticket.NotBegun...)
	if !ok {
		return nil, nil
	}
	live, largs := liveCond(now)
	rows, err := q.QueryContext(ctx, `SELECT t.id, c.actor_id, t.state_entered_seq, COALESCE(s.at, 0), COALESCE(e.seq, 0), COALESCE(e.at, 0)`+liveHolders+`
		LEFT JOIN event s ON s.workspace_id = t.workspace_id AND s.seq = t.state_entered_seq
		LEFT JOIN event e ON e.workspace_id = c.workspace_id AND e.object_id = c.id AND e.type || '' IN ('claim.taken', 'claim.taken_over')
		WHERE `+cond+live, append(args, largs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ticket.BehindMark{}
	for rows.Next() {
		var id string
		var m, taken ticket.BehindMark
		if err := rows.Scan(&id, &m.Actor, &m.Seq, &m.At, &taken.Seq, &taken.At); err != nil {
			return nil, err
		}
		if taken.Seq > m.Seq {
			m.Seq, m.At = taken.Seq, taken.At
		}
		out[id] = m
	}
	return out, rows.Err()
}

// itemsUntouched (O11 F5): a ticket's live agent holder owns open items on
// it (by its handle or its acting role), has made UntouchedChanges
// substantive changes to the ticket since their newest touched_seq, and
// UntouchedAfter has passed since the change that made it so, which is the
// reason's change. A hold in a review state is the agent's to end, and its
// notice tells it (R482), so a ticket there is never items_untouched.
func itemsUntouched(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, only []string, now int64) (map[string]ticket.BehindMark, error) {
	if guardItemsUntouched.Off() {
		return nil, nil
	}
	cond, args, ok := behindIn(ws, cfg, only, ticket.NotReviewed...)
	if !ok {
		return nil, nil
	}
	live, largs := liveCond(now)
	// Each live hold with the newest touched_seq of the holder's open
	// items: its handle's, its acting role's and the ticket's holder's
	// (ruling 19); every held ticket in one read, and their changes in one
	// more (changedSince), so a reply's reads do not grow with the tickets
	// held.
	var holds []hold
	rows, err := q.QueryContext(ctx, `SELECT t.id, c.actor_id, (SELECT MAX(i.touched_seq) FROM item i WHERE i.workspace_id = t.workspace_id
		AND i.ticket_id = t.id AND i.state = 'open' AND (i.owner = a.handle OR i.owner = 'role:' || c.acting_role OR i.owner = ?))`+liveHolders+`
		WHERE `+cond+live, append(append([]any{ticket.HolderOwner}, args...), largs...)...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h hold
		var touched sql.NullInt64
		if err := rows.Scan(&h.ticket, &h.actor, &touched); err != nil {
			rows.Close()
			return nil, err
		}
		if touched.Valid {
			h.touched = touched.Int64
			holds = append(holds, h)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	byHold, err := changedSince(ctx, q, ws, holds)
	if err != nil {
		return nil, err
	}
	out := map[string]ticket.BehindMark{}
	for _, h := range holds {
		changes := byHold[[2]string{h.ticket, h.actor}]
		if len(changes) < UntouchedChanges {
			continue
		}
		m := changes[UntouchedChanges-1]
		if now-m.At < UntouchedAfter.Milliseconds() {
			continue
		}
		m.Actor = h.actor
		out[h.ticket] = m
	}
	return out, nil
}

// hold is a live agent hold on a ticket whose holder owns open items on
// it, with their newest touched_seq.
type hold struct {
	ticket, actor string
	touched       int64
}

// changedSince lists, by hold (ticket, actor), each holder's substantive
// changes to its ticket after its items' newest touch, oldest first: its
// summary edits and moves from the events, its evidence and hand-off
// entries from the entries. A remap is neither (R176). One read for every
// hold: the rows of the holds' tickets and holders after the oldest touch,
// each kept for its own hold.
func changedSince(ctx context.Context, q store.Queryer, ws int64, holds []hold) (map[[2]string][]ticket.BehindMark, error) {
	out := map[[2]string][]ticket.BehindMark{}
	if len(holds) == 0 {
		return out, nil
	}
	of := map[string]string{} // event object id to ticket id
	after := map[[2]string]int64{}
	var tickets, objects, actors []any
	low := holds[0].touched
	for _, h := range holds {
		after[[2]string{h.ticket, h.actor}] = h.touched
		tickets, actors = append(tickets, h.ticket), append(actors, h.actor)
		of[h.ticket], of[ticket.SummaryObjectID(h.ticket)] = h.ticket, h.ticket
		objects = append(objects, h.ticket, ticket.SummaryObjectID(h.ticket))
		low = min(low, h.touched)
	}
	args := append([]any{ws}, objects...)
	args = append(append(append(args, low), actors...), ticket.EventSummaryUpdated, ticket.EventTransitioned, ws)
	args = append(append(append(args, tickets...), low), actors...)
	rows, err := q.QueryContext(ctx, `SELECT object_id, actor_id, seq, at FROM event WHERE workspace_id = ? AND object_id IN (`+marks(len(objects))+`)
		AND seq > ? AND actor_id IN (`+marks(len(actors))+`) AND type || '' IN (?, ?)
		UNION ALL SELECT ticket_id, author_id, created_seq, created_at FROM entry WHERE workspace_id = ? AND ticket_id IN (`+marks(len(tickets))+`)
		AND created_seq > ? AND author_id IN (`+marks(len(actors))+`) AND type IN ('evidence', 'handoff')`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var object, actor string
		var m ticket.BehindMark
		if err := rows.Scan(&object, &actor, &m.Seq, &m.At); err != nil {
			return nil, err
		}
		k := [2]string{of[object], actor}
		if seq, ok := after[k]; ok && m.Seq > seq {
			out[k] = append(out[k], m)
		}
	}
	for _, ms := range out {
		sort.Slice(ms, func(i, j int) bool { return ms[i].Seq < ms[j].Seq })
	}
	return out, rows.Err()
}
