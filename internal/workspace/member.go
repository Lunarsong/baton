package workspace

import (
	"context"
	"encoding/json"
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// listMembers is member.list: the workspace's members, by handle, a page
// at a time. A page holds up to limit rows or core.PageBudget bytes,
// whichever comes first, and at least one; its next_cursor carries on from
// the last row it holds (appendix C2; slice 1 ruling R14). Each row is cut
// to core.RowBudget (memberRow).
func listMembers(ctx context.Context, c *core.ReadCmd, in *api.MemberListIn) (*api.MemberListOut, error) {
	out := &api.MemberListOut{Workspace: c.WSKey, Members: []api.MemberView{}}
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		*out = api.MemberListOut{Workspace: c.WSKey, Members: []api.MemberView{}}
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE workspace_id = ?", c.WS).Scan(&out.Total); err != nil {
			return err
		}
		rows, err := q.QueryContext(ctx, `SELECT p.handle, p.kind, p.display_name, m.access, m.role_labels, m.version, m.arcs, p.disabled_at IS NOT NULL
			FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle > ?
			ORDER BY p.handle LIMIT ?`, c.WS, in.Cursor, limit+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		var list []api.MemberView
		for rows.Next() {
			var m api.MemberView
			var roles, arcs string
			if err := rows.Scan(&m.Handle, &m.Kind, &m.DisplayName, &m.Access, &roles, &m.Version, &arcs, &m.Disabled); err != nil {
				return err
			}
			m.Arcs = arcsLevel(m.Kind, m.Access, arcs)
			if err := json.Unmarshal([]byte(roles), &m.Roles); err != nil {
				return fmt.Errorf("membership role_labels: %w", err)
			}
			m.Roles = nonNil(m.Roles)
			fitMemberRow(&m)
			list = append(list, m)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		more := len(list) > limit
		if more {
			list = list[:limit]
		}
		page := func(p *api.MemberListOut, k int) {
			p.Members, p.NextCursor = list[:k], ""
			if k < len(list) || more {
				p.NextCursor = list[k-1].Handle
			}
		}
		n := core.FitPage(len(list), core.PageBudget, func(k int) int {
			p := *out
			page(&p, k)
			return core.EncodedLen(&p)
		})
		page(out, n)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// fitMemberRow cuts a member.list row to core.RowBudget and marks it
// truncated (appendix C2; slice 1 ruling R14): first the display name to
// core.DisplayBytes, then the role labels to the first that fit, with
// roles_count saying how many there are. member.get returns the member
// whole. At the write limits (an 80-character display name, 20 role labels
// of 40 characters) the row then holds the handle, access and version.
func fitMemberRow(m *api.MemberView) {
	if guardMemberRowFit.Off() {
		return
	}
	size := func() int { return core.EncodedLen(m) }
	core.Fit(size, core.RowBudget, &m.Truncated,
		func() { core.Cut(&m.DisplayName, core.DisplayBytes) },
		func() { fitRoles(&m.Roles, &m.RolesCount, size) })
}

// fitRoles keeps the first role labels with which size() is within
// core.RowBudget, setting *count to how many there are when it keeps fewer.
func fitRoles(roles *[]string, count *int, size func() int) {
	all := len(*roles)
	*count = all
	if core.KeepFitting(roles, core.RowBudget, size) == all {
		*count = 0
	}
}

// getMember is member.get: one member, whole; an agent's says whether it
// has a live connection to the workspace, as pick-up judges it.
func getMember(ctx context.Context, c *core.ReadCmd, in *api.MemberGetIn) (*api.MemberGetOut, error) {
	var out *api.MemberGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		m, err := loadMember(ctx, q, c.WS, in.Handle)
		if err != nil {
			return err
		}
		if m == nil {
			return problem.NotFound(fmt.Sprintf("Member %s of %s", in.Handle, c.WSKey))
		}
		out = &api.MemberGetOut{Workspace: c.WSKey, Member: api.MemberView{Handle: m.P.Handle, Kind: m.P.Kind,
			DisplayName: m.P.DisplayName, Access: m.Access, Arcs: arcsLevel(m.P.Kind, m.Access, m.Arcs), Roles: nonNil(m.Roles), Version: m.Version, Disabled: m.P.Disabled}}
		if m.P.Kind != kindAgent {
			return nil
		}
		person, err := core.PersonOf(ctx, q, c.WS, c.Now, m.P.ID)
		live := person != "" || guardMemberLive.Off()
		out.Member.LiveConnection = &live
		return err
	})
	return out, err
}

// accessFits checks that an access level suits the actor's kind:
// humans are admin, member or viewer, agents are agent or admin (design 6;
// BAT-D48 B). Only an admin gives Admin, so an agent's first Admin is a
// person's: no proposal, grant or enrolment gives it.
func accessFits(kind, access string) *problem.Problem {
	if guardAccessFits.Off() {
		return nil
	}
	switch {
	case access != AccessAdmin && access != AccessMember && access != AccessViewer && access != AccessAgent:
		return problem.Validation("access", fmt.Sprintf("The access %q is not one of admin, member, viewer, agent.", access))
	case kind == kindAgent && access != AccessAgent && access != AccessAdmin:
		p := problem.Validation("access", fmt.Sprintf("An agent's access is agent or admin, not %s.", access))
		p.Fix = "Send access agent, or admin, for an agent."
		return p
	case kind != kindAgent && access == AccessAgent:
		p := problem.Validation("access", "A human's access is admin, member or viewer, not agent.")
		p.Fix = "Send access admin, member or viewer for a human."
		return p
	}
	return nil
}

// lastAdmin refuses a change that would leave the workspace with no human
// admin whose account is active (422 last_admin).
func lastAdmin(c *core.Cmd, t *memberTarget, what string) *problem.Problem {
	m := t.m
	if m.Access != AccessAdmin || m.P.Kind != kindHuman || t.otherAdmins > 0 || guardLastAdmin.Off() {
		return nil
	}
	return problem.LastAdmin(fmt.Sprintf("%s would leave %s with no human admin: %s is its last.", what, c.WSKey, m.P.Handle))
}

// compactMember is a membership in a version conflict's current.
type compactMember struct {
	Handle  string   `json:"handle"`
	Access  string   `json:"access"`
	Roles   []string `json:"roles"`
	Version int64    `json:"version"`
}

func compact(m *member) compactMember {
	return compactMember{Handle: m.P.Handle, Access: m.Access, Roles: nonNil(m.Roles), Version: m.Version}
}

// addTarget is what member.add's phases share.
type addTarget struct {
	p        *actor
	existing *member
	roles    []string
	// version is the new membership's version: 1, or one past its last
	// event when the actor was a member before.
	version int64
}

// addHandler is member.add: an admin adds an actor with an access level
// and free role labels. An unknown actor gets 422 invalid_reference.
func addHandler() core.Write[api.MemberAddIn, addTarget, api.MemberAddOut] {
	return core.Write[api.MemberAddIn, addTarget, api.MemberAddOut]{
		Load: func(c *core.Cmd, in *api.MemberAddIn) (*addTarget, error) {
			t := &addTarget{roles: normRoles(in.Body.Roles)}
			p, err := actorByHandle(c.Ctx, c.Q, in.Body.Handle)
			if err != nil || p == nil {
				return t, err
			}
			t.p = p
			if t.existing, err = loadMember(c.Ctx, c.Q, c.WS, p.Handle); err != nil {
				return nil, err
			}
			last, _, err := lastMemberEvent(c.Ctx, c.Q, c.WS, p.ID)
			if err != nil {
				return nil, err
			}
			t.version = last + 1
			c.SetTarget(ObjectMember, p.ID)
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.MemberAddIn, t *addTarget, v *core.Violations) {
			b := &in.Body
			switch {
			case t.p == nil:
				p := problem.InvalidReference(fmt.Sprintf("No person or agent has the handle %s.", b.Handle),
					"Name an existing person or agent; an operator creates people with person.create, and an operator or an admin of the workspace agents with agent.create.")
				p.Field = "handle"
				v.Add(p)
				return
			case t.p.Disabled:
				p := problem.InvalidReference(fmt.Sprintf("%s's account is disabled.", b.Handle), "Name a person or an agent whose account is active.")
				p.Field = "handle"
				v.Add(p)
				return
			case t.existing != nil:
				p := problem.Validation("handle", fmt.Sprintf("%s is already a member of %s, with %s access.", b.Handle, c.WSKey, t.existing.Access))
				p.Fix = "Change the membership with member.update instead."
				v.Add(p)
				return
			}
			v.Add(accessFits(t.p.Kind, b.Access))
		},
		Apply: func(c *core.Cmd, in *api.MemberAddIn, t *addTarget) (*api.MemberAddOut, error) {
			b, by := &in.Body, c.Actor.ID
			seq, err := c.Emit(core.EventIn{Type: EventMemberAdded, ObjectType: ObjectMember, ObjectID: t.p.ID, VersionAfter: t.version,
				Payload: MemberAdded{Member: t.p.ID, Handle: t.p.Handle, Kind: t.p.Kind, Access: b.Access, Roles: t.roles}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO membership (workspace_id, actor_id, access, role_labels, version,
				created_at, created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				c.WS, t.p.ID, b.Access, rolesJSON(t.roles), t.version, c.Now, by, c.Now, by); err != nil {
				return nil, err
			}
			return &api.MemberAddOut{Member: api.MemberRef{Workspace: c.WSKey, Handle: t.p.Handle, Version: t.version}, EventSeq: seq}, nil
		},
	}
}

// memberTarget is what member.update's and member.remove's phases share.
type memberTarget struct {
	m *member
	// otherAdmins counts the workspace's other active human admins.
	otherAdmins int
	// access, roles and arcs are the membership after an update.
	access string
	roles  []string
	arcs   string
}

// loadMemberTarget loads the membership a path names, or refuses with the
// 404 of an unknown handle.
func loadMemberTarget(c *core.Cmd, handle string) (*memberTarget, error) {
	t, err := readMemberTarget(c, handle)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, problem.NotFound(fmt.Sprintf("Member %s of %s", handle, c.WSKey))
	}
	c.SetTarget(ObjectMember, t.m.P.ID, fmt.Sprintf("The membership of %s in %s", handle, c.WSKey))
	return t, nil
}

// readMemberTarget reads the membership of handle, nil when there is none,
// without naming it as the command's target.
func readMemberTarget(c *core.Cmd, handle string) (*memberTarget, error) {
	m, err := loadMember(c.Ctx, c.Q, c.WS, handle)
	if err != nil || m == nil {
		return nil, err
	}
	n, err := otherHumanAdmins(c.Ctx, c.Q, c.WS, m.P.ID)
	if err != nil {
		return nil, err
	}
	return &memberTarget{m: m, otherAdmins: n, access: m.Access, roles: m.Roles, arcs: m.Arcs}, nil
}

// checkProposedMember is member.update's or member.remove's proposed check
// (BAT-131, R364): the operation's own rules, run on the membership as it
// stands when the proposal is filed, each worded as the approval that
// would fail. A handle that is no member is the proposal's place to name
// (invalid_reference).
func checkProposedMember[I any](rules func(*core.Cmd, *I, *memberTarget, *core.Violations)) core.ProposedCheck {
	return func(c *core.Cmd, in any) ([]*problem.Problem, error) {
		x, ok := in.(*I)
		if !ok {
			return nil, fmt.Errorf("a member proposal's input is %T", in)
		}
		var handle string
		switch m := in.(type) {
		case *api.MemberUpdateIn:
			handle = m.Handle
		case *api.MemberRemoveIn:
			handle = m.Handle
		}
		t, err := readMemberTarget(c, handle)
		if err != nil || t == nil {
			return nil, err
		}
		v := &core.Violations{}
		rules(c, x, t, v)
		var out []*problem.Problem
		for _, p := range v.Problems() {
			out = append(out, core.OnApproval(p))
		}
		return out, nil
	}
}

// updateHandler is member.update: an admin changes a member's access, role
// labels or, for a person, arcs permission (BAT-D40), against the
// membership's version. A change that would leave no human admin gets 422
// last_admin. Values equal to the current ones change nothing and record
// no event.
func updateHandler() core.Write[api.MemberUpdateIn, memberTarget, api.MemberUpdateOut] {
	return core.Write[api.MemberUpdateIn, memberTarget, api.MemberUpdateOut]{
		Load: func(c *core.Cmd, in *api.MemberUpdateIn) (*memberTarget, error) {
			return loadMemberTarget(c, in.Handle)
		},
		Version: func(c *core.Cmd, in *api.MemberUpdateIn, t *memberTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.m.Version, compact(t.m))
		},
		Rules: func(c *core.Cmd, in *api.MemberUpdateIn, t *memberTarget, v *core.Violations) {
			b := &in.Body
			if b.Access == "" && b.Roles == nil && b.Arcs == "" {
				v.Add(problem.Validation("body", "The update names nothing to change: send access, roles or arcs."))
				return
			}
			if b.Arcs != "" {
				if t.m.P.Kind != kindHuman {
					v.Add(problem.Validation("arcs", fmt.Sprintf("%s is an agent: an agent's arcs permission is its connection's arcs_propose, arcs or arcs_approve, changed through connection.update.", t.m.P.Handle)))
					return
				}
				t.arcs = b.Arcs
				if t.arcs == "none" {
					t.arcs = ""
				}
			}
			if b.Access != "" {
				if p := accessFits(t.m.P.Kind, b.Access); p != nil {
					v.Add(p)
					return
				}
				t.access = b.Access
			}
			if b.Roles != nil {
				t.roles = normRoles(*b.Roles)
			}
			// An admin holds edit by its access (BAT-D40), as its row
			// shows it: an "edit" sent for one keeps the level stored.
			if t.access == AccessAdmin && t.arcs == "edit" {
				t.arcs = t.m.Arcs
			}
			// A viewer holds no arcs permission (R279's A-F5, R282): a
			// level sent for a viewer is refused, and making a person who
			// holds one a viewer clears it, so member.updated records arcs
			// none with the level it was.
			if t.access == AccessViewer && t.arcs != "" && !guardViewerArcs.Off() {
				if b.Arcs == "" {
					t.arcs = ""
				} else {
					p := problem.Validation("arcs", fmt.Sprintf("%s would be a viewer holding the arcs permission at %s, and a viewer holds none.", t.m.P.Handle, t.arcs))
					p.Fix = "Leave arcs out or send none with access viewer; to give the arcs permission, make the person a member first."
					v.Add(p)
					return
				}
			}
			if t.access != AccessAdmin {
				v.Add(lastAdmin(c, t, fmt.Sprintf("Changing %s's access to %s", t.m.P.Handle, t.access)))
			}
			if t.m.P.Kind == kindHuman {
				id, access, roles := t.m.P.ID, t.access, t.roles
				p, err := lastAnswerer(c, "Changing "+t.m.P.Handle+"'s membership", "", func(pid, a string, l []string) (string, []string) {
					if pid == id {
						return access, roles
					}
					return a, l
				})
				if err != nil {
					v.Add(problem.Internal(err.Error()))
				}
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.MemberUpdateIn, t *memberTarget) (*api.MemberUpdateOut, error) {
			m := t.m
			ref := api.MemberRef{Workspace: c.WSKey, Handle: m.P.Handle, Version: m.Version}
			if t.access == m.Access && sameList(t.roles, m.Roles) && t.arcs == m.Arcs {
				_, seq, err := lastMemberEvent(c.Ctx, c.Q, c.WS, m.P.ID)
				if err != nil {
					return nil, err
				}
				return &api.MemberUpdateOut{Member: ref, EventSeq: seq}, nil
			}
			next := m.Version + 1
			seq, err := c.Emit(core.EventIn{Type: EventMemberUpdated, ObjectType: ObjectMember, ObjectID: m.P.ID, VersionAfter: next,
				Payload: MemberUpdated{Member: m.P.ID, Handle: m.P.Handle, Access: t.access, Roles: nonNil(t.roles), Arcs: t.arcs,
					Was: MemberState{Access: m.Access, Roles: nonNil(m.Roles), Arcs: m.Arcs}}})
			if err != nil {
				return nil, err
			}
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE membership SET access = ?, role_labels = ?, arcs = ?, version = ?, updated_at = ?, updated_by = ?
				WHERE workspace_id = ? AND actor_id = ? AND version = ?`,
				t.access, rolesJSON(t.roles), t.arcs, next, c.Now, c.Actor.ID, c.WS, m.P.ID, m.Version)
			if err := oneRow(res, err, "Member "+m.P.Handle); err != nil {
				return nil, err
			}
			ref.Version = next
			return &api.MemberUpdateOut{Member: ref, EventSeq: seq}, nil
		},
	}
}

// dropCoordinator takes a removed member's handle out of
// coordinators.agents, in the same command, at a config version of its
// own (config.changed; workflow.Config.WithoutAgent).
func dropCoordinator(c *core.Cmd, handle string) error {
	var raw string
	var version int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT config, config_version FROM workspace WHERE id = ?", c.WS).Scan(&raw, &version); err != nil {
		return err
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return fmt.Errorf("workspace %s config: %w", c.WSKey, err)
	}
	next, named := cfg.WithoutAgent(handle)
	if !named {
		return nil
	}
	_, err := WriteConfig(c, c.WSKey, version, ConfigChanged{Config: next})
	return err
}

// removeHandler is member.remove: an admin removes an actor from the
// workspace, against the membership's version. Removing the last human
// admin gets 422 last_admin. The actor's sessions keep no acting role
// there: every write rechecks membership under the lock, so their next
// write there is refused, and reads get the 404 of a workspace outside
// their scope.
func removeHandler() core.Write[api.MemberRemoveIn, memberTarget, api.MemberRemoveOut] {
	return core.Write[api.MemberRemoveIn, memberTarget, api.MemberRemoveOut]{
		Load: func(c *core.Cmd, in *api.MemberRemoveIn) (*memberTarget, error) {
			return loadMemberTarget(c, in.Handle)
		},
		Version: func(c *core.Cmd, in *api.MemberRemoveIn, t *memberTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.m.Version, compact(t.m))
		},
		Rules: func(c *core.Cmd, in *api.MemberRemoveIn, t *memberTarget, v *core.Violations) {
			v.Add(lastAdmin(c, t, "Removing "+t.m.P.Handle))
			if t.m.P.Kind == kindHuman {
				p, err := lastAnswerer(c, "Removing "+t.m.P.Handle, t.m.P.ID, nil)
				if err != nil {
					v.Add(problem.Internal(err.Error()))
				}
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.MemberRemoveIn, t *memberTarget) (*api.MemberRemoveOut, error) {
			m := t.m
			seq, err := c.Emit(core.EventIn{Type: EventMemberRemoved, ObjectType: ObjectMember, ObjectID: m.P.ID, VersionAfter: m.Version + 1,
				Payload: MemberRemoved{Member: m.P.ID, Handle: m.P.Handle, Reason: in.Body.Reason,
					Was: MemberState{Access: m.Access, Roles: nonNil(m.Roles)}}})
			if err != nil {
				return nil, err
			}
			res, err := c.Q.ExecContext(c.Ctx, "DELETE FROM membership WHERE workspace_id = ? AND actor_id = ? AND version = ?",
				c.WS, m.P.ID, m.Version)
			if err := oneRow(res, err, "Member "+m.P.Handle); err != nil {
				return nil, err
			}
			if err := dropCoordinator(c, m.P.Handle); err != nil {
				return nil, err
			}
			return &api.MemberRemoveOut{Member: api.MemberRemoved{Workspace: c.WSKey, Handle: m.P.Handle, Removed: true}, EventSeq: seq}, nil
		},
	}
}
