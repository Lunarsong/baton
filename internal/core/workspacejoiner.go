package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"

	"baton/internal/store"
)

// WorkspaceJoiner lets the agent that proposed a workspace into it, for
// workspace.create, whose package may not import identity (BAT-4): in the
// approval's own command, after the workspace is made.
type WorkspaceJoiner interface {
	// Join makes agent, by id, an agent member of the workspace key, which
	// c holds the lock of, with roles, and its connection, by id, hold the
	// workspace, as connection.add_workspace does. c holds the instance
	// stream.
	Join(c *Cmd, key, agent, connection string, roles []string) error
}

var workspaceJoiner atomic.Pointer[WorkspaceJoiner]

// UseWorkspaceJoiner registers the workspace joiner; internal/app wires
// identity's and refuses to start without one. nil unregisters it (tests).
func UseWorkspaceJoiner(j WorkspaceJoiner) {
	if j == nil {
		workspaceJoiner.Store(nil)
		return
	}
	workspaceJoiner.Store(&j)
}

// Joiner returns the registered workspace joiner, or nil.
func Joiner() WorkspaceJoiner {
	j := workspaceJoiner.Load()
	if j == nil {
		return nil
	}
	return *j
}

// JoinScopes returns what agent's connection holds, and so what the agent
// may do in a workspace it joins over it, and whether it can join at all:
// agent is an active agent, and the connection its own, enrolled, not
// revoked and not expired at now. It is the one reading for filing the
// proposal of a workspace its proposer joins, reading it and approving it.
func JoinScopes(ctx context.Context, q store.Queryer, agent, connection string, now int64) ([]string, bool, error) {
	var text string
	err := q.QueryRowContext(ctx, `SELECT c.scopes FROM connection c JOIN actor a ON a.id = c.agent_id
		WHERE c.id = ? AND a.id = ? AND a.kind = ? AND a.disabled_at IS NULL AND c.enrolled_at IS NOT NULL AND c.revoked_at IS NULL
		AND (c.expires_at IS NULL OR c.expires_at > ?)`, connection, agent, KindAgent, now).Scan(&text)
	if store.IsNoRows(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var scopes []string
	if err := json.Unmarshal([]byte(text), &scopes); err != nil {
		return nil, false, fmt.Errorf("connection %s scopes: %w", connection, err)
	}
	return scopes, true, nil
}
