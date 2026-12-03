package identity

import (
	"context"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
)

func (s *svc) bindAgent(r *registry.Registry) {
	// A proposal of agent.create is refused a reserved handle when it is
	// filed (BAT-131, R364). Whether a handle is taken stays with the
	// approval, so a proposal tells an agent nothing of which handles
	// exist (finding r-24).
	core.UseProposedCheck("agent.create", func(_ *core.Cmd, in any) ([]*problem.Problem, error) {
		return proposedProblems(reservedHandle(in.(*api.AgentCreateIn).Body.Handle)), nil
	})
	core.BindWrite(r, "agent.create", core.Write[api.AgentCreateIn, struct{}, api.AgentCreateOut]{
		Load: func(c *core.Cmd, in *api.AgentCreateIn) (*struct{}, error) {
			return &struct{}{}, checkNewHandle(c, in.Body.Handle)
		},
		Apply: func(c *core.Cmd, in *api.AgentCreateIn, _ *struct{}) (*api.AgentCreateOut, error) {
			p, err := s.createActor(c, core.KindAgent, in.Body.Handle, in.Body.DisplayName, false, "")
			if err != nil {
				return nil, err
			}
			seq, err := s.emitCreated(c, p, nil)
			if err != nil {
				return nil, err
			}
			return &api.AgentCreateOut{Agent: api.AgentCreated{Handle: p.Handle, Version: p.Version}, EventSeq: seq}, nil
		},
	})

	core.BindRead(r, "agent.list", func(ctx context.Context, c *core.ReadCmd, in *api.AgentListIn) (*api.AgentListOut, error) {
		out := &api.AgentListOut{Agents: []api.AgentView{}}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			admin, err := s.adminScope(ctx, c, q, "agent.list")
			if err != nil {
				return err
			}
			var match *actorMatch
			if in.Q != "" {
				if match, err = agentMatch(ctx, c, q, admin, in.Q); err != nil {
					return err
				}
			}
			var inWS int64
			if in.In != "" {
				if inWS, err = adminWorkspace(ctx, c, q, admin, in.In); err != nil {
					return err
				}
			}
			rows, total, err := actorPage(ctx, c, q, admin, core.KindAgent, in.Workspace, in.Cursor, in.Limit, match)
			if err != nil {
				return err
			}
			places, err := agentPlaces(ctx, c, q, admin, rows, inWS)
			if err != nil {
				return err
			}
			out.Total = total
			limit := in.Limit
			if limit <= 0 {
				limit = 20
			}
			page := make([]api.AgentView, 0, len(rows))
			for _, p := range rows {
				v := p.agentView()
				if pl := places[p.ID]; pl != nil {
					v.Hosts, v.Workspaces = pl.hosts, pl.workspaces
					if inWS > 0 {
						v.InWorkspace = &pl.in
					}
				}
				fitAgentRow(&v)
				page = append(page, v)
			}
			more := len(page) > limit
			if more {
				page = page[:limit]
			}
			// The page stops at core.PageBudget bytes as well as at limit
			// (appendix C2; slice 1 ruling R14).
			fitPage(len(page), func(k int) {
				out.Agents, out.NextCursor = page[:k], ""
				if k < len(page) || more {
					out.NextCursor = page[k-1].Handle
				}
			}, func() int { return core.EncodedLen(out) })
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	})

	core.BindRead(r, "agent.get", func(ctx context.Context, c *core.ReadCmd, in *api.AgentGetIn) (*api.AgentGetOut, error) {
		var out *api.AgentGetOut
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			admin, err := s.adminScope(ctx, c, q, "agent.get")
			if err != nil {
				return err
			}
			p, err := visibleActor(ctx, c, q, admin, core.KindAgent, in.Handle)
			if err != nil {
				return err
			}
			out = &api.AgentGetOut{Agent: p.agentView()}
			return nil
		})
		return out, err
	})

	core.BindWrite(r, "agent.update", core.Write[api.AgentUpdateIn, actorUpdate, api.AgentUpdateOut]{
		Load: func(c *core.Cmd, in *api.AgentUpdateIn) (*actorUpdate, error) {
			return loadUpdate(c, core.KindAgent, in.Handle, in.Body.Disabled, nil)
		},
		Version: func(c *core.Cmd, in *api.AgentUpdateIn, t *actorUpdate) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.p.Version, t.p.agentView())
		},
		Rules: func(c *core.Cmd, in *api.AgentUpdateIn, t *actorUpdate, v *core.Violations) {
			if in.Body.DisplayName == "" && in.Body.Disabled == nil {
				v.Add(problem.Validation("body", "Name what changes: display_name or disabled."))
			}
		},
		Apply: func(c *core.Cmd, in *api.AgentUpdateIn, t *actorUpdate) (*api.AgentUpdateOut, error) {
			n, seq, err := s.applyUpdate(c, t, in.Body.DisplayName, nil, in.Body.Disabled)
			if err != nil {
				return nil, err
			}
			p := t.p
			return &api.AgentUpdateOut{Agent: api.AgentUpdated{Handle: p.Handle, Version: p.Version, Disabled: p.DisabledAt.Valid},
				SessionsEnded: n, EventSeq: seq}, nil
		},
	})
}
