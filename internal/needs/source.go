package needs

import (
	"context"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

// source is the ticket package's way into what a viewer owes: board.get's
// owed_by_me and its columns' for_you, and ticket.list's owed_by_me, read
// from the same rows as owed.list and needs.get.
type source struct{}

var guardOwedLean = guard.Declare("owed_lean",
	"a row asking only the viewer's view marks its ticket's owed_by_me with the action, so the board's For you chip opens the approval's review step, whose move is refused")

var guardOwedLeanOn = guard.Declare("owed_lean_on",
	"a lean names no subject, so the board's For you chip cannot tell a lean on a decision from one on the ticket's approval and opens what the card's first wait is")

// sectionRank orders the sections a viewer would act on a ticket in; a
// leaning, asked only their view, comes after every action.
var sectionRank = map[string]int{api.SectionDecide: 0, api.SectionRatify: 1, api.SectionApprove: 2, api.SectionAnswer: 3,
	api.SectionUnblock: 4, api.OwedLean: 5}

// OwedByMe gives each ticket named that the viewer owes something on the
// first section it would act on it in: decide, ratify, approve, answer or
// unblock, or lean for a row asking only their view (a Decide or Approve
// row with lean: R406 part 4), whose action they may not take. A row
// stands for its ticket and for the tickets of the waits it names (a
// decision's blocked tickets). A lean names the decision it is on, so the
// card's For you opens the decision's card, or the ticket for its
// approval.
func (source) OwedByMe(ctx context.Context, q store.Queryer, ws int64, viewer core.Actor, ticketIDs []string) (map[string]ticket.OwedMark, error) {
	out := map[string]ticket.OwedMark{}
	if len(ticketIDs) == 0 || viewer.ID == "" {
		return out, nil
	}
	var key string
	if err := q.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", ws).Scan(&key); err != nil {
		return nil, err
	}
	p := api.Party{Kind: "actor", Actor: viewer.ID, Handle: viewer.Handle, Human: viewer.Kind == core.KindHuman, Workspaces: []int64{ws},
		Acting: entry.ActingRoles(&viewer)}
	// A ticket's rows never fall due away, so the time is not read: an
	// enrolment request or a proposal names no ticket.
	rows, err := owedRows(ctx, q, p, api.OwedDirBy, 0)
	if err != nil {
		return nil, errorf("owed_by_me", err)
	}
	wanted := map[string]bool{}
	for _, id := range ticketIDs {
		wanted[id] = true
	}
	byNumber := map[int64]string{}
	var waitIDs []string
	for _, r := range rows {
		if n, ok := numberOf(key, r.Ticket); ok {
			byNumber[n] = ""
		}
		waitIDs = append(waitIDs, r.Waits...)
	}
	ids, err := ticketIDsOf(ctx, q, ws, byNumber)
	if err != nil {
		return nil, err
	}
	waitTickets, err := ticketsOfWaits(ctx, q, ws, waitIDs)
	if err != nil {
		return nil, err
	}
	mark := func(id string, o ticket.OwedMark) {
		if !wanted[id] {
			return
		}
		if cur, ok := out[id]; !ok || sectionRank[o.Section] < sectionRank[cur.Section] {
			out[id] = o
		}
	}
	for _, r := range rows {
		o := ticket.OwedMark{Section: r.Section}
		if r.Lean && !guardOwedLean.Off() {
			o.Section = api.OwedLean // asked their view: the weigh-in, never the move (review 38d, F1)
			if r.Kind == "decision" && !guardOwedLeanOn.Off() {
				o.LeanOn = r.Object // the decision's key; an approval's lean names none
			}
		}
		if n, ok := numberOf(key, r.Ticket); ok {
			mark(ids[n], o)
		}
		for _, w := range r.Waits {
			mark(waitTickets[w], o)
		}
	}
	return out, nil
}

// Parties gives, by wait id, the party each open wait named is owed by.
func (source) Parties(ctx context.Context, q store.Queryer, ws int64, waits []ticket.OpenWait) (map[string]string, error) {
	return wait.Parties(ctx, q, ws, waits)
}

// Owes gives, by wait id, how each open wait named is viewer a's, each
// kind by the rule its own source lists needs.get's rows by: a decision by
// Decide's and Ratify's, a question by Answer's, the rest by Approve's and
// Unblock's. A kind with no wait named reads nothing.
func (source) Owes(ctx context.Context, q store.Queryer, ws int64, cfg *workflow.Config, a *core.Actor, waits []ticket.OpenWait) (map[string]ticket.Owing, error) {
	out := map[string]ticket.Owing{}
	if a == nil || a.ID == "" {
		return out, nil
	}
	var decisions, questions []string
	var others []ticket.OpenWait
	for _, w := range waits {
		switch w.Kind {
		case api.WaitKindDecision:
			decisions = append(decisions, w.Target)
		case api.WaitKindQuestion:
			questions = append(questions, w.Target)
		default:
			others = append(others, w)
		}
	}
	var asked map[string]ticket.Owing
	var answers, owed map[string]bool
	var err error
	if len(decisions) > 0 {
		if asked, err = decision.Owes(ctx, q, ws, cfg, a, decisions); err != nil {
			return nil, errorf("owes: decisions", err)
		}
	}
	if len(questions) > 0 {
		if answers, err = entry.AnswersOf(ctx, q, ws, a, questions); err != nil {
			return nil, errorf("owes: questions", err)
		}
	}
	if len(others) > 0 {
		if owed, err = wait.Owes(ctx, q, ws, a, others); err != nil {
			return nil, errorf("owes: waits", err)
		}
	}
	for _, w := range waits {
		switch {
		case w.Kind == api.WaitKindDecision:
			if o := asked[w.Target]; o != ticket.OwesNothing {
				out[w.ID] = o
			}
		case w.Kind == api.WaitKindQuestion && answers[w.Target], owed[w.ID]:
			out[w.ID] = ticket.OwesWait
		}
	}
	return out, nil
}

// numberOf reads a ticket key's number in workspace key.
func numberOf(key, ticket string) (int64, bool) {
	rest, ok := strings.CutPrefix(ticket, key+"-")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(rest, 10, 64)
	return n, err == nil
}

// ticketIDsOf reads the ids of the tickets numbered.
func ticketIDsOf(ctx context.Context, q store.Queryer, ws int64, numbers map[int64]string) (map[int64]string, error) {
	if len(numbers) == 0 {
		return numbers, nil
	}
	args := []any{ws}
	for n := range numbers {
		args = append(args, n)
	}
	rows, err := q.QueryContext(ctx, "SELECT number, id FROM ticket WHERE workspace_id = ? AND number IN (?"+
		strings.Repeat(", ?", len(numbers)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var id string
		if err := rows.Scan(&n, &id); err != nil {
			return nil, err
		}
		numbers[n] = id
	}
	return numbers, rows.Err()
}

// ticketsOfWaits reads the tickets the waits named belong to.
func ticketsOfWaits(ctx context.Context, q store.Queryer, ws int64, waitIDs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(waitIDs) == 0 {
		return out, nil
	}
	args := []any{ws}
	for _, id := range waitIDs {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, "SELECT id, ticket_id FROM wait WHERE workspace_id = ? AND id IN (?"+
		strings.Repeat(", ?", len(waitIDs)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, t string
		if err := rows.Scan(&id, &t); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}
