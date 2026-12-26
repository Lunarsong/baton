package core

import (
	"context"
	"encoding/json"
	"slices"

	"baton/internal/store"
)

// PersonOf is agent's person in ws at now: the responsible human of the
// agent's newest live connection to ws among those whose human is an
// enabled member who may write there; none when no live connection has
// such a human. Live is confirmed by its human, enrolled, not revoked,
// not expired, and listing ws. Pick-up sends an agent's unanswered
// question to that person, and member.get says by it whether the agent
// has a live connection at all.
func PersonOf(ctx context.Context, q store.Queryer, ws, now int64, agent string) (string, error) {
	rows, err := q.QueryContext(ctx, `SELECT c.responsible_human, c.workspaces FROM connection c
		JOIN actor p ON p.id = c.responsible_human AND p.disabled_at IS NULL
		JOIN membership m ON m.workspace_id = ? AND m.actor_id = p.id AND m.access <> 'viewer'
		WHERE c.agent_id = ? AND c.revoked_at IS NULL AND c.responsible_confirmed_at IS NOT NULL AND c.enrolled_at IS NOT NULL
		AND (c.expires_at IS NULL OR c.expires_at > ?) ORDER BY c.created_at DESC, c.id DESC`, ws, agent, now)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id, spaces string
		var ids []int64
		if err := rows.Scan(&id, &spaces); err != nil {
			return "", err
		}
		if json.Unmarshal([]byte(spaces), &ids) == nil && slices.Contains(ids, ws) {
			return id, nil
		}
	}
	return "", rows.Err()
}
