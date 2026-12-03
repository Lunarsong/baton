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

// CoordinatorOwed is Decide's part of coordinator a's needs.get (design
// section 5): the open decisions of the workspaces ws that it answers for
// people while decisions is on, as the answer's judge admits it
// (coordinatorMay): a kind's roles it holds none of only under
// pass_roles, never a decision it raised, and never one that asks it
// only to weigh in, which its answer refuses weigh_in_only (weighInOnly,
// as the judge of an agent's answer calls it). A workspace naming no
// coordinator adds none.
func CoordinatorOwed(ctx context.Context, q store.Queryer, a *core.Actor, ws []int64) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if a == nil || a.Kind != core.KindAgent {
		return out, nil
	}
	for _, w := range ws {
		sp, err := loadSpace(ctx, q, w)
		if err != nil {
			return nil, err
		}
		if !core.MayActFor(a, w, sp.Config, workflow.PowerDecisions) {
			continue
		}
		list, err := pendingIn(ctx, q, w)
		if err != nil {
			return nil, err
		}
		if err := withShares(ctx, q, w, list...); err != nil {
			return nil, err
		}
		mems, err := members(ctx, q, w)
		if err != nil {
			return nil, err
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
			r, err := decisionRow(ctx, q, d, api.SectionDecide)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
	}
	return out, nil
}
