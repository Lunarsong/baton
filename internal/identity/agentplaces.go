package identity

import (
	"context"
	"fmt"
	"strings"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
)

// maxMatchHosts is how many live connections' host labels agent.list's q
// reads at most; when more contain its text, q is refused.
const maxMatchHosts = 500

// adminWorkspace resolves a workspace key that person.list and agent.list
// take: its id, when it exists and the caller is an operator or
// administers it; else 404, as for one that does not exist.
func adminWorkspace(ctx context.Context, c *core.ReadCmd, q store.Queryer, admin map[int64]bool, key string) (int64, error) {
	all, err := workspaces(ctx, q)
	if err != nil {
		return 0, err
	}
	ids, _ := byKey(all, []string{key})
	if len(ids) == 0 || (!c.Actor.Operator && !admin[ids[0]]) {
		return 0, problem.NotFound("Workspace " + key)
	}
	return ids[0], nil
}

// actorMatch narrows actorPage to the actors whose handle contains text, or
// whose id ids lists.
type actorMatch struct {
	text string
	ids  []string
}

// agentPlace is what agent.list adds to an agent's row (BAT-60): the host
// labels of its live connections and the workspaces it is a member of, as
// far as the caller may see them, and whether it is a member of the
// workspace agent.list's in names.
type agentPlace struct {
	hosts, workspaces []string
	in                bool
}

// likeEscape escapes LIKE's wildcards and its escape character, for a
// pattern with ESCAPE '\'.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// seesHost reports whether the caller may see a connection holding the
// workspaces ws: an operator any, an admin one holding a workspace they
// administer (as connection.list).
func seesHost(c *core.ReadCmd, admin map[int64]bool, ws []int64) bool {
	if c.Actor.Operator {
		return true
	}
	for _, id := range ws {
		if admin[id] {
			return true
		}
	}
	return false
}

// agentMatch is agent.list's q: the agents whose handle contains text, or
// that have a live connection the caller sees whose host label contains it,
// ignoring case. A host label the caller may not see matches nothing. It
// reads at most maxMatchHosts host labels, refusing text more contain.
func agentMatch(ctx context.Context, c *core.ReadCmd, q store.Queryer, admin map[int64]bool, text string) (*actorMatch, error) {
	m := &actorMatch{text: text}
	rows, err := q.QueryContext(ctx, `SELECT agent_id, workspaces FROM connection WHERE revoked_at IS NULL
		AND LOWER(host_label) LIKE ? ESCAPE '\' ORDER BY agent_id LIMIT ?`, "%"+likeEscape(strings.ToLower(text))+"%", maxMatchHosts+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for n := 1; rows.Next(); n++ {
		if n > maxMatchHosts {
			// The refusal names no count: a caller who is not an operator
			// learns nothing of how many connections exist.
			p := problem.Validation("q", fmt.Sprintf("%q is too broad to search by; type more of a handle or host label.", text))
			p.Fix = "Type more of the handle or host label."
			return nil, p
		}
		var id, wsText string
		if err := rows.Scan(&id, &wsText); err != nil {
			return nil, err
		}
		var ws []int64
		if err := unmarshal(wsText, &ws); err != nil {
			return nil, err
		}
		if !seen[id] && seesHost(c, admin, ws) {
			seen[id] = true
			m.ids = append(m.ids, id)
		}
	}
	return m, rows.Err()
}

// agentPlaces reads the hosts and workspaces of a page of agents, by id.
// An operator sees every workspace and live connection; anyone else the
// workspaces they belong to (R109e) and the connections holding one they
// administer. inWS, when not 0, is the workspace whose membership each
// place says, from every membership before any is hidden or cut.
func agentPlaces(ctx context.Context, c *core.ReadCmd, q store.Queryer, admin map[int64]bool, page []*actorRow, inWS int64) (map[string]*agentPlace, error) {
	out := map[string]*agentPlace{}
	if len(page) == 0 {
		return out, nil
	}
	ids := make([]any, len(page))
	for i, p := range page {
		ids[i] = p.ID
		out[p.ID] = &agentPlace{}
	}
	in := "(?" + strings.Repeat(", ?", len(ids)-1) + ")"
	mine := map[int64]bool{}
	if !c.Actor.Operator {
		ms, err := membershipsOf(ctx, q, c.Actor.ID)
		if err != nil {
			return nil, err
		}
		for _, m := range ms {
			mine[m.WS] = true
		}
	}
	rows, err := q.QueryContext(ctx, `SELECT m.actor_id, m.workspace_id, w.key FROM membership m JOIN workspace w ON w.id = m.workspace_id
		WHERE m.actor_id IN `+in+` ORDER BY w.key`, ids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var actor, key string
		var ws int64
		if err := rows.Scan(&actor, &ws, &key); err != nil {
			return nil, err
		}
		if inWS > 0 && ws == inWS {
			out[actor].in = true
		}
		if c.Actor.Operator || mine[ws] {
			out[actor].workspaces = append(out[actor].workspaces, key)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	hosts, err := q.QueryContext(ctx, `SELECT agent_id, host_label, workspaces FROM connection WHERE revoked_at IS NULL
		AND agent_id IN `+in+` ORDER BY host_label`, ids...)
	if err != nil {
		return nil, err
	}
	defer hosts.Close()
	for hosts.Next() {
		var actor, host, wsText string
		if err := hosts.Scan(&actor, &host, &wsText); err != nil {
			return nil, err
		}
		var ws []int64
		if err := unmarshal(wsText, &ws); err != nil {
			return nil, err
		}
		pl := out[actor]
		if seesHost(c, admin, ws) && !contains(pl.hosts, host) {
			pl.hosts = append(pl.hosts, host)
		}
	}
	return out, hosts.Err()
}
