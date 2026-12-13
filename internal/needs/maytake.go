package needs

import (
	"context"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/ticket"
)

// mayTake fills each of person a's own Decide and Approve rows (a
// decision, a ticket's approval, a proposal) with the agents that may take
// it too for people, by handle (BAT-D55 A; the 13 Dec ruling 3): each of
// its workspace's coordinator agents (decision.CoordinatorAgents), judged
// by the read its act's own check makes: decision.CoordinatorOwed,
// ticket.CoordinatorApproveCheck (read once per approval) and
// proposal.CoordinatorOwed, as the agent would act with each role it
// holds. An agent's rows get none, nor a
// workspace with no coordinator agent.
func mayTake(ctx context.Context, q store.Queryer, a *core.Actor, spaces []space, rows []api.OwedRow, now int64) error {
	if a.Kind != core.KindHuman {
		return nil
	}
	ids := map[string]int64{}
	for _, s := range spaces {
		ids[s.key] = s.id
	}
	byWS := map[string][]int{}
	for i, r := range rows {
		if takeKey(r) != "" && ids[r.Workspace] != 0 {
			byWS[r.Workspace] = append(byWS[r.Workspace], i)
		}
	}
	for key, idx := range byWS {
		ws := ids[key]
		agents, err := decision.CoordinatorAgents(ctx, q, ws)
		if err != nil {
			return err
		}
		if len(agents) == 0 {
			continue
		}
		kinds := map[string]bool{}
		for _, i := range idx {
			kinds[rows[i].Kind] = true
		}
		checks := map[int]*ticket.ApproveCheck{}
		for _, i := range idx {
			if rows[i].Kind == "approval" {
				k, err := ticket.CoordinatorApproveCheck(ctx, q, ws, rows[i].Ticket)
				if err != nil {
					return err
				}
				checks[i] = k
			}
		}
		takes := map[string][]string{}
		add := func(k, handle string) {
			if !slices.Contains(takes[k], handle) {
				takes[k] = append(takes[k], handle)
			}
		}
		for _, ag := range agents {
			var owed []api.OwedRow
			if kinds["decision"] {
				d, err := decision.CoordinatorOwed(ctx, q, ag, []int64{ws})
				if err != nil {
					return err
				}
				owed = append(owed, d...)
			}
			if kinds["proposal"] {
				p, err := proposal.CoordinatorOwed(ctx, q, ag, []int64{ws}, now, ticket.WorkedOn)
				if err != nil {
					return err
				}
				owed = append(owed, p...)
			}
			for _, r := range owed {
				add(takeKey(r), ag.Handle)
			}
			for _, i := range idx {
				if rows[i].Kind != "approval" {
					continue
				}
				ok, err := checks[i].Admits(ctx, q, ag)
				if err != nil {
					return err
				}
				if ok {
					add(takeKey(rows[i]), ag.Handle)
				}
			}
		}
		for _, i := range idx {
			rows[i].MayTake = takes[takeKey(rows[i])]
		}
	}
	return nil
}

// takeKey names a row a coordinator may take, by kind and object: "" for
// any other row.
func takeKey(r api.OwedRow) string {
	switch {
	case r.Section == api.SectionDecide && r.Kind == "decision":
		return "decision/" + r.Object
	case r.Section == api.SectionApprove && r.Kind == "proposal":
		return "proposal/" + r.Object
	case r.Section == api.SectionApprove && r.Kind == "approval" && r.Ticket != "":
		return "approval/" + r.Ticket
	}
	return ""
}
