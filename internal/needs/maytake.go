package needs

import (
	"context"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/identity"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/ticket"
)

// mayTake fills each of person a's own Decide and Approve rows (a
// decision, a ticket's approval, a proposal) with the agents that may take
// it too for people, by handle (BAT-D55 A; the 13 Dec ruling 3): each of
// its workspace's coordinator agents (decision.CoordinatorAgents), judged
// by the read its act's own check makes: decision.CoordinatorTakes,
// ticket.CoordinatorApproveCheck (read once per approval) and
// proposal.CoordinatorPending (read once per workspace), as the agent would act with each role it
// holds through one of its live connections, whose scopes and workspaces
// limit it (identity.ConnectionActors, read once for them all). An agent
// with no live connection is on none. An agent's rows get none, nor a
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
	byKey := map[string][]*core.Actor{}
	var who []string
	for key := range byWS {
		agents, err := decision.CoordinatorAgents(ctx, q, ids[key])
		if err != nil {
			return err
		}
		byKey[key] = agents
		for _, ag := range agents {
			if !slices.Contains(who, ag.ID) {
				who = append(who, ag.ID)
			}
		}
	}
	conns, err := identity.ConnectionActors(ctx, q, who, now)
	if err != nil {
		return err
	}
	for key, idx := range byWS {
		ws, agents := ids[key], byKey[key]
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
		pending := proposal.CoordinatorPending(ws, now)
		for _, ag := range agents {
			var as []*core.Actor
			for _, c := range conns[ag.ID] {
				a := *c
				a.Roles = ag.Roles
				as = append(as, &a)
			}
			if kinds["decision"] {
				keys, err := decision.CoordinatorTakes(ctx, q, as, ws)
				if err != nil {
					return err
				}
				for _, k := range keys {
					add("decision/"+k, ag.Handle)
				}
			}
			if kinds["proposal"] {
				keys, err := pending.CoordinatorTakes(ctx, q, as)
				if err != nil {
					return err
				}
				for _, k := range keys {
					add("proposal/"+k, ag.Handle)
				}
			}
			for _, i := range idx {
				if rows[i].Kind != "approval" {
					continue
				}
				ok, err := checks[i].Admits(ctx, q, as...)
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
