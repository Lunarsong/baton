package decision

import (
	"context"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardCoordSelfAnswer = guard.Declare("coord_self_answer",
		"a coordinator answers a decision it raised")
	guardCoordKindRoles = guard.Declare("coord_kind_roles",
		"a coordinator answers a decision whose kind names roles it holds none of, whatever pass_roles says")
)

// coordinatorMay reports, marking nothing, whether the caller is a
// coordinator that answers the decision for people (design section 5):
// decisions is on, and it holds a role the kind names, or pass_roles is
// on. It passes HumanOnly, a person addressee and R50 alike; the raiser
// and ratification are judged apart.
func (j *judge) coordinatorMay() bool {
	return j.c.MayActForPeople(j.sp.Config, workflow.PowerDecisions) && j.kindRoles(false)
}

// coordinatorActs opens the answer, marking it as_coordinator, with
// pass_roles too where the kind's roles needed it.
func (j *judge) coordinatorActs() {
	j.c.ActsForPeople(j.sp.Config, workflow.PowerDecisions)
	j.kindRoles(true)
}

// kindRoles says the kind's roles admit the coordinator: it names none,
// or the role it acts with, or pass_roles is on (opened, when act).
func (j *judge) kindRoles(act bool) bool {
	roles := append(append([]string{}, j.auth.Kind.Roles...), j.auth.AgentRoles...)
	if len(roles) == 0 || j.auth.AnyAgent || contains(roles, j.role()) || guardCoordKindRoles.Off() {
		return true
	}
	if act {
		return j.c.ActsForPeople(j.sp.Config, workflow.PowerPassRoles)
	}
	return j.c.MayActForPeople(j.sp.Config, workflow.PowerPassRoles)
}

// CoordinatorAgents are the agents the config of workspace ws names its
// coordinators, by handle or by a role they hold, each as the actor it
// would be acting with that role, with no credential's limits: whoever
// says one may act judges it with those of its live connections
// (needs.get's may_take). A disabled agent is none. An agent holding Admin
// is none unless named, and is judged as named, by the setting's powers
// (core.MayActFor), though its Admin may open more.
func CoordinatorAgents(ctx context.Context, q store.Queryer, ws int64) ([]*core.Actor, error) {
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	mems, err := members(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	var out []*core.Actor
	for _, m := range mems {
		if m.Kind != core.KindAgent || m.Disabled {
			continue
		}
		labels := m.Labels
		if len(labels) == 0 {
			labels = []string{""}
		}
		for _, l := range labels {
			if sp.Config.Coordinator(m.Handle, l) {
				out = append(out, &core.Actor{ID: m.ID, Handle: m.Handle, Kind: core.KindAgent, Roles: map[int64]string{ws: l}})
			}
		}
	}
	return out, nil
}

// CoordinatorOwed is Decide's part of coordinator a's needs.get (design
// section 5): the open decisions of the workspaces ws that it answers for
// people while decisions is on, as the answer's judge admits it
// (coordinatorMay), where a's credential holds the answer's scope: a
// kind's roles it holds none of only under
// pass_roles, never a decision it raised, and never one that asks it
// only to weigh in, which its answer refuses weigh_in_only (weighInOnly,
// as the judge of an agent's answer calls it). A workspace naming no
// coordinator adds none.
func CoordinatorOwed(ctx context.Context, q store.Queryer, a *core.Actor, ws []int64) ([]api.OwedRow, error) {
	var out []api.OwedRow
	err := coordinatorOwed(ctx, q, a, ws, func(d *row) error {
		r, err := decisionRow(ctx, q, d, api.SectionDecide)
		out = append(out, r)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CoordinatorTakes are the keys of the decisions CoordinatorOwed lists in
// workspace ws for one agent acting with one role through any of its
// connections, as, read once and without the rows' own words.
func CoordinatorTakes(ctx context.Context, q store.Queryer, as []*core.Actor, ws int64) ([]string, error) {
	i := slices.IndexFunc(as, func(a *core.Actor) bool { return core.Reaches(a, ws, api.ScopeOf("decision.answer")) })
	if i < 0 {
		return nil, nil
	}
	var out []string
	err := coordinatorOwed(ctx, q, as[i], []int64{ws}, func(d *row) error {
		out = append(out, d.Key())
		return nil
	})
	return out, err
}

// coordinatorOwed calls found with each decision CoordinatorOwed lists.
func coordinatorOwed(ctx context.Context, q store.Queryer, a *core.Actor, ws []int64, found func(*row) error) error {
	if a == nil || a.Kind != core.KindAgent {
		return nil
	}
	for _, w := range ws {
		sp, err := loadSpace(ctx, q, w)
		if err != nil {
			return err
		}
		if !core.MayActFor(a, w, sp.Config, workflow.PowerDecisions) || !core.Reaches(a, w, api.ScopeOf("decision.answer")) {
			continue
		}
		list, err := pendingIn(ctx, q, w)
		if err != nil {
			return err
		}
		if err := withShares(ctx, q, w, list...); err != nil {
			return err
		}
		mems, err := members(ctx, q, w)
		if err != nil {
			return err
		}
		role := a.Roles[w]
		names := func(party string) bool {
			if label, ok := strings.CutPrefix(party, rolePrefix); ok {
				return label == role
			}
			return party != "" && party == a.Handle
		}
		for _, d := range list {
			if d.State != api.DecisionOpen || d.RaisedBy == a.ID && !guardCoordSelfAnswer.Off() || weighInOnly(d, names, false, false) {
				continue
			}
			auth := effective(&sp.Config, d.Kind, d.to(), mems)
			roles := append(append([]string{}, auth.Kind.Roles...), auth.AgentRoles...)
			if len(roles) > 0 && !auth.AnyAgent && !slices.Contains(roles, role) && !guardCoordKindRoles.Off() &&
				!core.MayActFor(a, w, sp.Config, workflow.PowerPassRoles) {
				continue
			}
			if err := found(d); err != nil {
				return err
			}
		}
	}
	return nil
}

// PersonMayOverride says person a may override decision key's answer in
// workspace ws, as an override's authorizeAnswer judges it
// (checkHumanAnswer): in a web session, a member who writes, within the
// decision's effective authority (its kind's roles, or after escalation
// an admin). Finished offers Override only then. A decision not there is
// no one's.
func PersonMayOverride(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, key string) (bool, error) {
	_, n, ok := core.SplitDecisionKey(key)
	if !ok || a == nil || a.Kind != core.KindHuman || a.Cred != core.CredWebSession {
		return false, nil
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return false, err
	}
	d, err := byNumber(ctx, q, ws, n)
	if err != nil || d == nil {
		return false, err
	}
	mems, err := members(ctx, q, ws)
	if err != nil {
		return false, err
	}
	if err := withShares(ctx, q, ws, d); err != nil {
		return false, err
	}
	i := slices.IndexFunc(mems, func(m *member) bool { return m.ID == a.ID })
	if i < 0 {
		return false, nil
	}
	return effective(&sp.Config, d.Kind, d.to(), mems).humanMay(mems[i], d.EscalatedAt > 0), nil
}
