package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"baton/internal/api"
	"baton/internal/auth"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// coordinating is session.start's caller's own view for an agent (design
// section 8): each acting workspace whose config names it a coordinator,
// by handle or by its acting role there, with the powers on, or where it
// holds Admin; in key order. A workspace naming no coordinator, where it
// holds no Admin, is left out, so its answer is as before.
func coordinating(c *core.Cmd, roles map[int64]string, all map[int64]workspace) ([]api.SessionCoordinating, error) {
	var out []api.SessionCoordinating
	for id, role := range roles {
		var raw, access string
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT w.config, m.access FROM workspace w JOIN membership m ON m.workspace_id = w.id
			WHERE w.id = ? AND m.actor_id = ?`, id, c.Actor.ID).Scan(&raw, &access); err != nil {
			return nil, err
		}
		var cfg workflow.Config
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, fmt.Errorf("workspace %d: config: %w", id, err)
		}
		v := api.SessionCoordinating{Workspace: all[id].Key, Admin: access == "admin"}
		if cfg.Coordinators.Named() && cfg.Coordinator(c.Actor.Handle, role) {
			v.Coordinator = true
			for _, p := range workflow.CoordinatorPowers {
				if cfg.PowerOn(p.Key) {
					v.CoordinatorPowers = append(v.CoordinatorPowers, p.Key)
				}
			}
		}
		if v.Coordinator || v.Admin {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Workspace < out[j].Workspace })
	return out, nil
}

// ConnectionActors are the agents' live connections at now, by agent id,
// each as the actor its token signs in as (auth.ConnectionActors): what
// needs.get's may_take judges a coordinator's acts by.
func ConnectionActors(ctx context.Context, q store.Queryer, agents []string, now int64) (map[string][]*core.Actor, error) {
	return auth.ConnectionActors(ctx, q, agents, now)
}
