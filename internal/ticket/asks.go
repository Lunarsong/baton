package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// What an approver still wants of a ticket they approve (BAT-187): asks on
// the approval, each of which becomes an open item of the ticket in the
// move's own command.

var (
	guardAsksApproval = guard.Declare("asks_approval",
		"ticket.transition takes asks on a move that is no approval, or on one that closes the ticket")
	guardAskOwnEntry = guard.Declare("ask_own_entry",
		"an ask of ticket.transition may name another author's entry, one of another ticket, or one its author took back or replaced")
)

// Asked is one ask as the item source is given it: the words, and the entry
// they were written in, with its decision when it is an answer to one.
type Asked struct {
	Words, Entry, Decision string
}

// ItemsAsked is what the item source gives besides ItemSource: an
// approver's asks as items of ticket t, owned by owner, a handle. Load
// reads what it needs and judges them; add makes the items, in the move's
// Apply. One the ticket has open already is not made again.
type ItemsAsked interface {
	Ask(c *core.Cmd, t *Ref, owner string, asks []Asked) (add func(c *core.Cmd) error, refusal *problem.Problem, err error)
}

// asksPlan is a move's asks as its Load judged them.
type asksPlan struct {
	add   func(c *core.Cmd) error
	probs []*problem.Problem
}

// takesAsks reports whether the move of a ticket of type typ from from into
// to takes asks: an approval that leaves the ticket approved, for someone to
// close (workflow.Config.StaysApproved). A project's items are the steps of
// its plan, so its approvals take none.
func (sp *space) takesAsks(typ, from, to string) bool {
	of := sp.forType(typ)
	return typ != sp.forType("").ArcType() && of.StaysApproved(to) && of.Approves(from, to)
}

// loadAsks judges a move's asks; with none it reads nothing.
func loadAsks(c *core.Cmd, t *target, b *api.TicketTransitionBody) (*asksPlan, error) {
	if len(b.Asks) == 0 {
		return nil, nil
	}
	plan, key := &asksPlan{}, t.tk.key(c.WSKey)
	refuse := func(p *problem.Problem) { plan.probs = append(plan.probs, p) }
	if !t.sp.takesAsks(t.tk.Type, t.tk.State, b.To) && !guardAsksApproval.Off() {
		p := problem.Validation("asks", fmt.Sprintf("%s's move from %s to %s takes no asks: they go with an approval that leaves a ticket approved, to be closed later.",
			key, t.sp.Config.StateLabel(t.tk.State), t.sp.Config.StateLabel(b.To)))
		p.Fix = fmt.Sprintf("Leave asks out; what is still to do on it is an item (item.add, POST /v1/tickets/%s/items).", key)
		refuse(p)
		return plan, nil
	}
	src, ok := Items().(ItemsAsked)
	if !ok {
		return nil, errNoItemSource
	}
	asks := make([]Asked, 0, len(b.Asks))
	for i, a := range b.Asks {
		at := fmt.Sprintf("asks[%d]", i)
		switch {
		case (a.Entry != "") == (a.Text != ""):
			refuse(problem.Validation(at, "An ask gives either text or entry."))
		case a.Entry == "" && workflow.Blank(a.Text):
			refuse(problem.Validation(at+".text", "An ask says what is still to do in text."))
		case a.Entry == "":
			asks = append(asks, Asked{Words: a.Text})
		default:
			own, err := ownEntry(c, t.tk.ID, a.Entry)
			if err != nil {
				return nil, err
			}
			if own == nil {
				p := problem.InvalidReference(fmt.Sprintf("Entry %s has no words of yours on %s, or you took it back or replaced it since.", a.Entry, key),
					"Name an entry of your own on this ticket, or write what is still to do in text.")
				p.Field = at + ".entry"
				refuse(p)
				continue
			}
			asks = append(asks, *own)
		}
	}
	if len(plan.probs) > 0 {
		return plan, nil
	}
	owner, err := toDoOwner(c.Ctx, c.Q, c.WS, t.tk.ID, c.Actor)
	if err != nil {
		return nil, err
	}
	ref := &Ref{ID: t.tk.ID, Key: key, WS: c.WS, Type: t.tk.Type, State: t.tk.State, Category: t.sp.category(t.tk.State), Version: t.tk.Version}
	add, p, err := src.Ask(c, ref, owner, asks)
	if err != nil {
		return nil, err
	}
	if p != nil {
		p.Field = "asks"
		refuse(p)
	}
	plan.add = add
	return plan, nil
}

// ownEntry is the caller's own entry id of the ticket, nil when it is not
// theirs, not this ticket's, taken back or replaced, or has no words. An
// answer to a decision that took one of its options has them in its comment.
func ownEntry(c *core.Cmd, ticketID, id string) (*Asked, error) {
	a := &Asked{Entry: id}
	var author, on, state, fields string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT body, fields, COALESCE(decision_id, ''), author_id, ticket_id, state FROM entry WHERE workspace_id = ? AND id = ?`, c.WS, id).
		Scan(&a.Words, &fields, &a.Decision, &author, &on, &state)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, err
	}
	if a.Decision != "" && workflow.Blank(a.Words) {
		var f api.DecisionEntryFields
		if err := json.Unmarshal([]byte(fields), &f); err != nil {
			return nil, fmt.Errorf("entry %s's fields: %w", id, err)
		}
		a.Words = f.Comment
	}
	gone := slices.Contains([]string{api.EntryWithdrawn, api.EntrySuperseded, api.EntryOverridden, api.EntryReclassified}, state)
	if (author != c.Actor.ID || on != ticketID || gone) && !guardAskOwnEntry.Off() || workflow.Blank(a.Words) {
		return nil, nil
	}
	return a, nil
}

// toDoOwner is the handle of who is left with what an approver still wants
// of ticket id: the agent the ticket is left with, whom approved_unmoved
// reminds too (ticketsAgent), unless it is disabled and reads nothing, else
// the first person assigned who may write,
// else a, who approves it.
func toDoOwner(ctx context.Context, q store.Queryer, ws int64, id string, a *core.Actor) (string, error) {
	var owner string
	err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT o.handle FROM actor o WHERE o.disabled_at IS NULL AND o.id = `+ticketsAgent+`),
		(SELECT h.handle FROM ticket_assignee s JOIN actor h ON h.id = s.actor_id
			JOIN membership m ON m.workspace_id = s.workspace_id AND m.actor_id = s.actor_id
			WHERE s.workspace_id = t.workspace_id AND s.ticket_id = t.id AND h.kind = 'human' AND h.disabled_at IS NULL AND m.access <> 'viewer'
			ORDER BY s.assigned_at, s.actor_id LIMIT 1), '')
		FROM ticket t WHERE t.workspace_id = ? AND t.id = ?`, ws, id).Scan(&owner)
	if err != nil {
		return "", err
	}
	if owner == "" && a != nil {
		owner = a.Handle
	}
	return owner, nil
}

// toDoOwnerOf is ticket.get's to_do_owner: toDoOwner while the ticket's
// state has an approval that takes asks; "" in any other, read from
// nothing.
func toDoOwnerOf(ctx context.Context, q store.Queryer, ws int64, sp *space, tk *row, a *core.Actor) (string, error) {
	of := sp.forType(tk.Type)
	s, ok := of.StateByName(tk.State)
	if !ok || !s.OpensApproval() || !slices.ContainsFunc(of.Workflow.Transitions, func(e workflow.Transition) bool {
		return slices.Contains(e.From, tk.State) && sp.takesAsks(tk.Type, tk.State, e.To)
	}) {
		return "", nil
	}
	return toDoOwner(ctx, q, ws, tk.ID, a)
}
