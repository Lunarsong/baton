package ticket

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardBehindMove = guard.Declare("behind_move",
		"an agent's Not moved rows, in its digest and its needs.get, do not say the move each needs (R382, R384)")
	guardAgentBehind = guard.Declare("needs_agent_behind",
		"an agent's needs.get lists none of its own Not moved tickets in its Check (R382, R384)")
)

// MoveInto is the first state of category cat that a ticket of type typ
// moves into from state, by its own workflow's transitions in their order,
// leaving out an edge only a person may take; "" when there is none. It is
// the move claim.take's claimed_unmoved warning names, and the move an
// agent's Not moved row says it needs (R382, R384).
func MoveInto(cfg *workflow.Config, typ, state, cat string) string {
	own := cfg.ForType(typ)
	for _, e := range own.Workflow.Transitions {
		if e.Guards.HumanOnly || e.To == state || !slices.Contains(e.From, state) {
			continue
		}
		if s, ok := own.StateByName(e.To); ok && s.Category == cat {
			return e.To
		}
	}
	return ""
}

// MovesToWork are the moves that take a ticket of type typ in a backlog or
// ready state into work: the move into the first active state its workflow
// moves it to from state, after one into a ready state when it has no such
// move of its own (Basic's backlog). nil when there is none.
func MovesToWork(cfg *workflow.Config, typ, state string) []string {
	if to := MoveInto(cfg, typ, state, workflow.CategoryActive); to != "" {
		return []string{to}
	}
	if ready := MoveInto(cfg, typ, state, workflow.CategoryReady); ready != "" {
		if to := MoveInto(cfg, typ, ready, workflow.CategoryActive); to != "" {
			return []string{ready, to}
		}
	}
	return nil
}

// NotMovedMove is the move a ticket of type typ in state needs for one Not
// moved reason, in a few words, by the states' keys as the API speaks them:
// the agent's own rows in its digest and needs.get (R382, R384). A reason
// no move clears says what does.
func NotMovedMove(cfg *workflow.Config, typ, state, code string, toDo int) string {
	if guardBehindMove.Off() {
		return ""
	}
	switch code {
	case api.BehindWorking, api.BehindClaimed:
		m := MovesToWork(cfg, typ, state)
		if len(m) == 0 {
			return ""
		}
		w := "move it to " + strings.Join(m, ", then ")
		if code == api.BehindClaimed {
			w += ", or release it"
		}
		return w
	case api.BehindItemsSettled:
		// An approved ticket whose last item is settled closes (BAT-187).
		if e, ok := cfg.ForType(typ).ClosingMove(state); ok && !guardApprovedToDo.Off() {
			return "move it to " + e.To
		}
		if to := MoveInto(cfg, typ, state, workflow.CategoryReview); to != "" {
			return "move it to " + to
		}
	case api.BehindHandoff:
		return "nobody picked it up: take it, or tell a person"
	case api.BehindItemsUntouched:
		return "settle its items, or release it"
	case api.BehindUnheld:
		return "claim it if you are working on it"
	case api.BehindDone:
		if to := MoveInto(cfg, typ, state, workflow.CategoryReview); to != "" {
			return "move it to " + to + ", or say what is left"
		}
		if m := MovesToWork(cfg, typ, state); len(m) > 0 {
			return "move it to " + strings.Join(m, ", then ") + " and on to review, or say what is left"
		}
	case api.BehindApproved:
		if e, ok := cfg.ForType(typ).ClosingMove(state); ok {
			return approvedMove(e.To, toDo)
		}
	}
	return ""
}

// approvedMove is what an approved ticket with toDo open items needs before
// it goes to to: they are done and settled first. With none, what an answer
// or a note on it still asks for is an item first (BAT-187).
func approvedMove(to string, toDo int) string {
	switch {
	case toDo == 1:
		return "do its open item, settle it, then move it to " + to
	case toDo > 1:
		return fmt.Sprintf("do its %d open items, settle them, then move it to %s", toDo, to)
	}
	return "move it to " + to + "; if more was asked, add that as an item first"
}

// BehindRows are an agent's own Not moved tickets in the workspaces named,
// as its needs.get's Check rows, oldest first: the tickets its digest's
// behind part lists (BehindMine), each with its newest reason, the state it
// stands in and the move it needs, at once, not after Check's day (R382,
// R384). Without words, the rows leave out the ticket's key, as Check's
// do. A ticket moved is no longer behind, so its row is gone.
func BehindRows(ctx context.Context, q store.Queryer, a *core.Actor, workspaces []int64, now int64, words bool) ([]api.CheckRow, error) {
	var out []api.CheckRow
	if guardAgentBehind.Off() {
		return out, nil
	}
	for _, ws := range workspaces {
		sp, err := loadSpace(ctx, q, ws)
		if err != nil {
			return nil, err
		}
		ids, flags, err := behindMine(ctx, q, ws, &sp.Config, a, now)
		if err != nil {
			return nil, err
		}
		var tickets map[string]numbered
		if words {
			if tickets, err = numbersOf(ctx, q, ws, ids); err != nil {
				return nil, err
			}
		}
		for _, id := range ids {
			f := flags[id]
			m := f.newestMark()
			r := api.CheckRow{ID: fmt.Sprintf("e%d.%d", ws, m.Seq), At: m.At, Source: api.CheckBehind, Workspace: sp.Key}
			if words {
				t := tickets[id]
				// Each names its agent, and the state where the reason is
				// about it, as Check's rows do (WorkedWords, HandoffWords,
				// DoneWords); working_unheld has a row here alone, and an
				// approved ticket's names the ticket (ApprovedWords).
				what, ok := behindWords[f.Newest]
				switch {
				case f.Newest == api.BehindHandoff:
					what = HandoffWords(f.By)
				case f.Newest == api.BehindWorking:
					what = WorkedWords(f.By, sp.Config.StateLabel(t.state))
				case f.Newest == api.BehindUnheld:
					what = UnheldWords(f.By, sp.Config.StateLabel(t.state))
				case f.Newest == api.BehindDone:
					what = DoneWords(f.By, sp.Config.StateLabel(t.state))
				case f.Newest == api.BehindApproved:
					what = ApprovedWords(fmt.Sprintf("%s-%d", sp.Key, t.number), m.ToDo)
				case !ok:
					what = "Not moved: " + f.Newest
				}
				r.Ticket, r.Code, r.What, r.Read = fmt.Sprintf("%s-%d", sp.Key, t.number), f.Newest, what, "ticket.get"
				r.State, r.SpanS, r.ToDo = t.state, (now-m.At)/1000, m.ToDo
				r.Move = NotMovedMove(&sp.Config, t.typ, t.state, f.Newest, m.ToDo)
			}
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(x, y api.CheckRow) int { return cmp.Or(cmp.Compare(x.At, y.At), cmp.Compare(x.ID, y.ID)) })
	return out, nil
}
