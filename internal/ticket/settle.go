package ticket

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// ItemsUnsettled is what the item source gives for the settle_items guard
// (slice 2d, F3): the open items on a ticket that mine owns whose
// touched_seq is before since, by position, at most limit, and how many
// there are in all.
type ItemsUnsettled interface {
	Unsettled(ctx context.Context, q store.Queryer, ws int64, ticketID string, mine func(owner string) bool, since int64, limit int) ([]BlockingItem, int, error)
}

// maxUnsettled is how many unsettled items a refusal lists at most, the
// rest counted under omitted (CM2D-G7); unsettledText is how many bytes of
// each item's text it shows (F3).
const (
	maxUnsettled  = 20
	unsettledText = 80
)

// SettledSince is the sequence number an item must be touched at or after
// to pass settle_items: the later of the ticket's entry into its state and
// its newest substantive change (design 7.6), read from the rows as they
// stand before the command. A substantive change here is a summary edit, or
// an evidence or hand-off entry. A remap keeps state_entered_seq and writes
// none of these (ruling 7), so ticket.state_remapped never counts. Item
// changes do not count either, so settling items one at a time never
// unsettles the ones settled before.
func SettledSince(ctx context.Context, q store.Queryer, ws int64, ticketID string) (int64, error) {
	entered := "t.state_entered_seq"
	if guardSettledSubstantive.Off() {
		entered = "t.updated_seq"
	}
	var since int64
	err := q.QueryRowContext(ctx, `SELECT MAX(s) FROM (
		SELECT `+entered+` AS s FROM ticket t WHERE t.workspace_id = ? AND t.id = ?
		UNION ALL SELECT COALESCE(m.edited_seq, 0) FROM summary m WHERE m.workspace_id = ? AND m.ticket_id = ?
		UNION ALL SELECT COALESCE(MAX(e.created_seq), 0) FROM entry e WHERE e.workspace_id = ? AND e.ticket_id = ? AND e.type IN ('evidence', 'handoff')
	) x`, ws, ticketID, ws, ticketID, ws, ticketID).Scan(&since)
	return since, err
}

// Change is one substantive change on a ticket: when, and by which actor.
type Change struct {
	At int64
	By string
}

// SubstantiveChanges lists the substantive changes on a ticket after since
// (unix ms), as SettledSince counts them: its entry into its state, by the
// actor of the event at state_entered_seq; its summary's newest edit; and
// its evidence and hand-off entries. A summary keeps only its newest edit,
// so an earlier edit that a later one replaced is not listed. Claims' runs
// and idle limits read it (appendix A4).
func SubstantiveChanges(ctx context.Context, q store.Queryer, ws int64, ticketID string, since int64) ([]Change, error) {
	of, err := substantiveChanges(ctx, q, ws, []string{ticketID})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(of[ticketID], func(c Change) bool { return c.At <= since }), nil
}

// substantiveChanges is SubstantiveChanges of each of workspace ws's tickets
// ids, by id, whenever they were made.
func substantiveChanges(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string][]Change, error) {
	out := make(map[string][]Change, len(ids))
	err := store.EachIn(ctx, q, `WITH x AS MATERIALIZED (SELECT t.workspace_id AS ws, t.id, t.state_entered_at AS at, t.state_entered_seq AS seq
			FROM ticket t WHERE t.workspace_id = ? AND t.id IN (?...))
		SELECT x.id, x.at, COALESCE(e.actor_id, '') FROM x LEFT JOIN event e ON e.workspace_id = x.ws AND e.seq = x.seq
		UNION ALL SELECT x.id, m.edited_at, COALESCE(m.edited_by, '') FROM x CROSS JOIN summary m
			WHERE m.workspace_id = x.ws AND m.ticket_id = x.id AND m.edited_at IS NOT NULL
		UNION ALL SELECT x.id, n.created_at, n.author_id FROM x CROSS JOIN entry n
			WHERE n.workspace_id = x.ws AND n.ticket_id = x.id AND n.type IN ('evidence', 'handoff')`, []any{ws}, ids, func(rows *sql.Rows) error {
		var id string
		var ch Change
		if err := rows.Scan(&id, &ch.At, &ch.By); err != nil {
			return err
		}
		out[id] = append(out[id], ch)
		return nil
	})
	return out, err
}

var guardSettledSubstantive = guard.Declare("settled_substantive",
	"settle_items counts any change to the ticket as work, a remap included, so a remap unsettles every item")

// settlesItems reports whether the move from state to to is along an edge
// with settle_items, the first edge in the config's order that makes it.
func settlesItems(cfg *workflow.Config, state, to string) bool {
	for _, e := range cfg.Workflow.Transitions {
		if e.To == to && contains(e.From, state) {
			return e.Guards.SettleItems
		}
	}
	return false
}

// Unsettled lists an agent's own open items on a ticket not touched since
// since, at most maxUnsettled, and counts them all. It lists none for a
// person, whom settle_items does not bind, or without an item source that
// can tell (the guard then counts none).
func Unsettled(c *core.Cmd, ticketID string, since int64) ([]BlockingItem, int, error) {
	if c.Actor == nil || c.Actor.Kind != core.KindAgent {
		return nil, 0, nil
	}
	src, ok := Items().(ItemsUnsettled)
	if !ok {
		return nil, 0, errNoItemSource
	}
	mine, err := MineOn(c.Ctx, c.Q, c.WS, c.Actor, ticketID)
	if err != nil {
		return nil, 0, err
	}
	return src.Unsettled(c.Ctx, c.Q, c.WS, ticketID, mine, since, maxUnsettled)
}

// unsettledRefusal is settle_items' refusal: the items listed, each by id
// with its text cut to unsettledText bytes, and a fix_call to item.settle
// keeping each, so the agent reads its whole list once. Items that do not
// fit RefusalBudget, or past maxUnsettled, are counted under
// omitted.items, and the fix names item.list?owner=me, which lists them
// all. A person in a web session is not bound, so who_can names them.
func unsettledRefusal(c *core.Cmd, key string, x problem.Violation, items []BlockingItem, total int) *problem.Problem {
	list := make([]BlockingItem, len(items))
	for i, it := range items {
		it.Text = cutSent(it.Text, unsettledText)
		list[i] = it
	}
	human := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin", "member"}})
	build := func(list []BlockingItem) *problem.Problem {
		keep := make([]map[string]string, len(list))
		for i, it := range list {
			keep[i] = map[string]string{"id": it.ID, "to": "keep"}
		}
		fix := "Settle each item with item.settle (keep, done, dropped or moved), or with handoff.write's settle, then resend the move; nothing was changed."
		if n := total - len(list); n > 0 {
			fix += fmt.Sprintf(" items lists %d of the %d; item.list (GET /v1/tickets/%s/items?owner=me) lists them all.", len(list), total, key)
		}
		p := problem.New(problem.CodeItemsUnsettled, x.Detail, fix)
		p.Field, p.WhoCan = "items", &human
		p.Violations = []problem.Violation{x}
		p.FixCall = &problem.FixCall{Method: http.MethodPost, Path: "/v1/tickets/" + key + "/items/settle",
			Body: map[string]any{"items": keep}}
		p = p.With("items", list)
		if n := total - len(list); n > 0 {
			p = p.With("omitted", map[string]int{"items": n})
		}
		return p
	}
	p := build(list)
	for len(list) > 1 && refusalSize(p) > RefusalBudget {
		list = list[:len(list)-1]
		p = build(list)
	}
	return p
}
