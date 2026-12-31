package identity

import (
	"fmt"

	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
)

// Joiner is core's workspace joiner (core.WorkspaceJoiner): approving a
// workspace an agent proposed lets the agent in with it. internal/app wires
// it.
type Joiner struct{}

// Join makes agent a member of the workspace key and its connection hold
// it. The approval has checked, under the lock c holds, that the connection
// is the proposer's and live; one that is not is an error here, and nothing
// of the approval stands.
func (Joiner) Join(c *core.Cmd, key, agent, connection string, roles []string) error {
	all, err := workspaces(c.Ctx, c.Q)
	if err != nil {
		return err
	}
	ids, _ := byKey(all, []string{key})
	a, err := actorBy(c.Ctx, c.Q, "id", agent)
	if err != nil {
		return err
	}
	m, err := connectionByID(c.Ctx, c.Q, connection)
	if err != nil {
		return err
	}
	if len(ids) != 1 || a == nil || a.Kind != core.KindAgent || a.DisabledAt.Valid || m == nil || m.AgentID != a.ID || !m.EnrolledAt.Valid || m.RevokedAt.Valid {
		return fmt.Errorf("joining %s: no live connection %s of agent %s", key, connection, agent)
	}
	_, err = (*svc)(nil).join(c, m, all, ids[0], a, roles, func() *problem.Problem {
		// workspace.create reads no version, so it answers as the approval's
		// own check of the connection does.
		p := problem.RequestClosed(fmt.Sprintf("%s's connection %s on %s was revoked or changed meanwhile.", a.Handle, clock.ShortID(m.ID), m.HostLabel), "join_changed")
		p.Fix = "Read the proposal again."
		return p
	})
	return err
}

// join makes agent a an agent member of ws with roles, or adds the ones it
// lacks, and connection m hold ws. connection.updated records the
// workspace and the roles the agent holds there after it, for the agent's
// notice at its next session start (R215). It returns that event's sequence.
func (s *svc) join(c *core.Cmd, m *connection, all map[int64]workspace, ws int64, a *actorRow, roles []string, conflict func() *problem.Problem) (int64, error) {
	if _, _, _, err := s.grantMembership(c, ws, a, roles, "", ""); err != nil {
		return 0, err
	}
	var labels string
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, a.ID).Scan(&labels); err != nil {
		return 0, err
	}
	var held []string
	if err := unmarshal(labels, &held); err != nil {
		return 0, err
	}
	key := all[ws].Key
	return holdWorkspaces(c, m, all, []int64{ws}, map[string]any{"added": []string{key}, "roles": map[string]any{key: held}}, conflict)
}
