package workspace

import (
	"context"
	"fmt"
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

const (
	// agentCheckWindow is how far back agent_check.counts counts: 7 days,
	// in milliseconds.
	agentCheckWindow = 7 * 24 * 60 * 60 * 1000
	// agentCheckPlaces is how many of an agent's warned writes of each
	// code its row lists, newest first.
	agentCheckPlaces = 10
)

// countAgentChecks is agent_check.counts (R297, R306): each agent's
// agent-check warnings kept in the workspace over the last 7 days, counted
// by code, with the 10 newest places of each code, so every count has a
// link. The counts are exact; the reply keeps to core.PageBudget (8 KB),
// the page_bytes guard, by keeping fewer places of each code, the newest,
// down to one (R310), and only then by leaving out the agents at the end,
// counted under cut.
func countAgentChecks(ctx context.Context, c *core.ReadCmd, in *api.AgentCheckCountsIn) (*api.AgentCheckCountsOut, error) {
	since := c.Now - agentCheckWindow
	out := &api.AgentCheckCountsOut{Since: since, Agents: []api.AgentCheckCount{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		byID := map[string]*api.AgentCheckCount{}
		var order []string
		rows, err := q.QueryContext(ctx, `SELECT k.actor_id, a.handle, k.code, COUNT(*) FROM agent_check k JOIN actor a ON a.id = k.actor_id
			WHERE k.workspace_id = ? AND k.created_at >= ? GROUP BY k.actor_id, a.handle, k.code`, c.WS, since)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, handle, code string
			var n int
			if err := rows.Scan(&id, &handle, &code, &n); err != nil {
				return err
			}
			row := byID[id]
			if row == nil {
				row = &api.AgentCheckCount{Agent: handle, Places: []api.AgentCheckPlace{}}
				byID[id] = row
				order = append(order, id)
			}
			switch code {
			case problem.CodePicturesNotInDecision:
				row.Pictures += n
			case problem.CodeAnswerAsNote:
				row.Answers += n
			case problem.CodeDoneWhenPullRequest, "step_measure", "plan_long", "steps_alike", "steps_without_tickets", "ticket_without_step":
				// ticket's arc warnings (R408), named here as workspace
				// does not import ticket (TestImportGraph);
				// TestArcChecksCounted pins them.
				row.Plans += n
			case problem.CodeOutsideTracker:
				row.Trackers += n
			case problem.CodePossibleDuplicate:
				// The find check's warnings and refusals (R414).
				row.Duplicates += n
			default:
				row.Asks += n
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		places, err := q.QueryContext(ctx, `SELECT k.actor_id, k.code, k.object, k.object_id, k.created_at, COALESCE(t.number, 0), COALESCE(d.number, 0)
			FROM (SELECT actor_id, code, object, object_id, ticket_id, created_at,
				ROW_NUMBER() OVER (PARTITION BY actor_id, code ORDER BY created_at DESC, object_id DESC) AS n
				FROM agent_check WHERE workspace_id = ? AND created_at >= ?) k
			LEFT JOIN ticket t ON t.id = k.ticket_id
			LEFT JOIN decision d ON k.object = 'decision' AND d.id = k.object_id
			WHERE k.n <= ? ORDER BY k.created_at DESC, k.object_id DESC`, c.WS, since, agentCheckPlaces)
		if err != nil {
			return err
		}
		defer places.Close()
		for places.Next() {
			var p api.AgentCheckPlace
			var actor, objectID string
			var ticket, decision int64
			if err := places.Scan(&actor, &p.Code, &p.Object, &objectID, &p.At, &ticket, &decision); err != nil {
				return err
			}
			row := byID[actor]
			if row == nil {
				continue
			}
			if ticket > 0 {
				p.Ticket = fmt.Sprintf("%s-%d", c.WSKey, ticket)
			}
			switch p.Object {
			case "entry":
				p.Entry = objectID
			case "item":
				p.Item = objectID
			case "decision":
				if decision > 0 {
					p.Decision = fmt.Sprintf("%s-D%d", c.WSKey, decision)
				}
			}
			row.Places = append(row.Places, p)
		}
		if err := places.Err(); err != nil {
			return err
		}
		for _, id := range order {
			out.Agents = append(out.Agents, *byID[id])
		}
		sort.SliceStable(out.Agents, func(i, j int) bool {
			a, b := out.Agents[i], out.Agents[j]
			if x, y := a.Asks+a.Pictures+a.Answers+a.Plans+a.Trackers+a.Duplicates, b.Asks+b.Pictures+b.Answers+b.Plans+b.Trackers+b.Duplicates; x != y {
				return x > y
			}
			return a.Agent < b.Agent
		})
		// Each agent's n newest places of each code, newest first.
		keep := func(n int) []api.AgentCheckCount {
			rows := make([]api.AgentCheckCount, len(out.Agents))
			for i, a := range out.Agents {
				rows[i] = a
				rows[i].Places = []api.AgentCheckPlace{}
				per := map[string]int{}
				for _, p := range a.Places {
					if per[p.Code]++; per[p.Code] <= n {
						rows[i].Places = append(rows[i].Places, p)
					}
				}
			}
			return rows
		}
		all := keep(core.FitPage(agentCheckPlaces, core.PageBudget, func(n int) int {
			p := *out
			p.Agents = keep(n)
			return core.EncodedLen(&p)
		}))
		k := core.FitPage(len(all), core.PageBudget, func(k int) int {
			p := *out
			p.Agents, p.Cut = all[:k], len(all)-k
			return core.EncodedLen(&p)
		})
		out.Agents, out.Cut = all[:k], len(all)-k
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
