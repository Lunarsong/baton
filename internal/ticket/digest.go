package ticket

import (
	"context"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The reads the session-start digest makes of tickets (slice 2d plan,
// section 5; R170): what blocks a ready ticket's next move (R75) and the
// reader's open items, by the one definition of an item's owner, Mine.

// OwnItem is one open item a reader owns: its ticket's key, its id, its
// text and its owner.
type OwnItem struct {
	Ticket, ID, Text, Owner string
}

// OpenItemsMine lists the open items of workspace ws whose owner is a
// (MineOn, its ticket's holder read once per ticket), by ticket number,
// then position: the digest's my_open_items, as item.list?owner=me lists
// them.
func OpenItemsMine(ctx context.Context, q store.Queryer, ws int64, wsKey string, a *core.Actor) ([]OwnItem, error) {
	mine, err := Mine(ctx, q, ws, a)
	if err != nil {
		return nil, err
	}
	type own struct {
		OwnItem
		n        int64
		ticketID string
	}
	rows, err := q.QueryContext(ctx, `SELECT t.number, i.ticket_id, i.id, i.text, COALESCE(i.owner, '') FROM item i
		JOIN ticket t ON t.workspace_id = i.workspace_id AND t.id = i.ticket_id
		WHERE i.workspace_id = ? AND i.state = ? ORDER BY t.number, i.position`, ws, api.ItemOpen)
	if err != nil {
		return nil, err
	}
	var open []own
	for rows.Next() {
		var it own
		if err := rows.Scan(&it.n, &it.ticketID, &it.ID, &it.Text, &it.Owner); err != nil {
			rows.Close()
			return nil, err
		}
		open = append(open, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []OwnItem
	held := map[string]bool{}
	for _, it := range open {
		ok := it.Owner != "" && mine(it.Owner)
		if it.Owner == HolderOwner {
			h, seen := held[it.ticketID]
			if !seen {
				if h, err = Holds(ctx, q, ws, it.ticketID, a.ID); err != nil {
					return nil, err
				}
				held[it.ticketID] = h
			}
			ok = h
		}
		if ok {
			it.Ticket = fmt.Sprintf("%s-%d", wsKey, it.n)
			out = append(out, it.OwnItem)
		}
	}
	return out, nil
}

// WhatBlocks says what blocks a's next move on ticket id of workspace ws
// (R75), as ticket.transition would answer it with no fields: the move is
// the first in the config's order out of the ticket's state that a may
// make, into an active state for a ticket in a ready state. It names the
// move's target and the rule that stops it, or is "" when nothing does or
// a may make no move. settle_items counts a's own open items on the
// ticket (R170).
func WhatBlocks(ctx context.Context, q store.Queryer, ws int64, wsKey string, cfg *workflow.Config, a *core.Actor, id string) (string, error) {
	r, err := scanRow(q.QueryRowContext(ctx, "SELECT "+rowColumns+" FROM ticket t WHERE t.workspace_id = ? AND t.id = ?", ws, id))
	if err != nil {
		return "", err
	}
	if err := attach(ctx, q, ws, []*row{r}); err != nil {
		return "", err
	}
	roles, err := heldRoles(ctx, q, a, ws)
	if err != nil {
		return "", err
	}
	// The ticket's own workflow, the arc workflow for an arc (R221).
	cfg = cfg.ForType(r.Type)
	edge := nextMove(cfg, r.State, a, roles)
	if edge == nil {
		return "", nil
	}
	sum, err := loadSummary(ctx, q, ws, id)
	if err != nil {
		return "", err
	}
	f, _, err := facts(ctx, q, ws, cfg, r, sum)
	if err != nil {
		return "", err
	}
	if edge.Guards.SettleItems {
		mine, err := OpenItemsMine(ctx, q, ws, wsKey, a)
		if err != nil {
			return "", err
		}
		key := fmt.Sprintf("%s-%d", wsKey, r.Number)
		for _, it := range mine {
			if it.Ticket == key {
				f.UnsettledItems++
			}
		}
	}
	// The digest words what blocks the move beside the claim, which is the
	// move's first step for an agent.
	f.HoldsClaim = true
	res := workflow.Evaluate(*cfg, evalTicketWith(wsKey, r, sum), workflow.Move{To: edge.To},
		workflow.Mover{Handle: a.Handle, Kind: a.Kind, Roles: roles}, f)
	return blocksText(edge.To, res), nil
}

// nextMove is the first transition in the config's order out of state that
// a may make: into an active state when state is a ready one, never
// human-only for an agent, and naming one of a's roles when it names any.
func nextMove(cfg *workflow.Config, state string, a *core.Actor, roles []string) *workflow.Transition {
	ready := categoryOf(cfg, state) == workflow.CategoryReady
	for i, e := range cfg.Workflow.Transitions {
		if !slices.Contains(e.From, state) || ready && categoryOf(cfg, e.To) != workflow.CategoryActive ||
			e.Guards.HumanOnly && a.Kind != core.KindHuman {
			continue
		}
		if len(e.Guards.AllowedRoles) == 0 || slices.ContainsFunc(roles, func(r string) bool { return slices.Contains(e.Guards.AllowedRoles, r) }) {
			return &cfg.Workflow.Transitions[i]
		}
	}
	return nil
}

// blocksText words what stops a move to state to: its code, then the
// column's count against its limit, the open waits, or the first broken
// rule's field and detail.
func blocksText(to string, res workflow.Result) string {
	if res.OK() {
		return ""
	}
	s := "to " + to + ": " + res.Code
	switch {
	case res.WIP != nil:
		s += fmt.Sprintf(", %s at %d of %d", res.WIP.State, res.WIP.Count, res.WIP.Limit)
	case len(res.Blocked) > 0:
		s += fmt.Sprintf(", %d open waits", len(res.Blocked))
	case len(res.Violations) > 0:
		v := res.Violations[0]
		if v.Field != "" {
			s += ", " + v.Field
		}
		if v.Detail != "" {
			s += ", " + v.Detail
		}
	}
	return s
}
