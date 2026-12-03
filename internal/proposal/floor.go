package proposal

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/workflow"
)

// What no agent may propose, beyond notProposable's admin access, operator
// flag and humans (rulings R82a, R82b and 9; finding r-17). Each is checked
// when the proposal is made and again, against what is in force then, when
// a human approves it.
var (
	guardProposalOwnConnection = guard.Declare("proposal_own_connection",
		"a connection.add proposal may name another agent, whose enrolment code its proposer then collects, acting as that agent")
	guardProposalConfigFloor = guard.Declare("proposal_config_floor",
		"a config.change proposal may lower the human-only floor together with other changes: a human_only move, human_only_fields, a field's writable_by, awaits_human, a kind's authority, answers_need_web or provisioning_grants, or remove a human_only move, a people-only field or an awaits_human state, or add an open move into or out of a state only human_only moves enter or leave, or make the initial state one only human_only moves enter or one that awaits a human, in the workflow or the arc workflow")
	guardProposalFloorReason = guard.Declare("proposal_floor_reason",
		"a config.change proposal that lowers the human-only floor is made and approved without a reason")
	guardProposalConnectionScopes = guard.Declare("proposal_connection_scopes",
		"a connection proposal may give propose or provision, which only a human gives, on the web")
)

// floorCap is how many floor changes a refusal names in its detail; every
// one is in violations, fitted to the envelope.
const floorCap = 3

var guardCoordAgentTarget = guard.Declare("coord_agent_target",
	"a member proposal giving a person a coordinator role is refused as an agent's is")

// floorProblem refuses, with 422 not_proposable, a proposal that would give
// what only a human gives:
//
//   - a connection.add for any agent but its proposer (ruling R82a): the
//     proposer collects the code, so the connection would let it act as that
//     agent; a human adds a connection for another agent, or grants one;
//   - a connection.add or connection.update giving propose or provision the
//     connection does not hold (ruling 9, R82e, finding r-17);
//   - a config.change lowering the human-only floor against the config in
//     force (ruling R82b; workflow.FloorChanges) together with any other
//     change, or without a reason, or turning on what only a person turns
//     on (personOnly). A lowering alone, with its reason, is proposable:
//     an admin approves it on the web, one at a time (ruling R444).
//
// proposer is the proposer's handle; ws and wsKey the proposal's
// workspace; params the operation's path parameters; reason the
// proposal's.
func floorProblem(ctx context.Context, q store.Queryer, proposer string, ws int64, wsKey, op string, d *decoded, params map[string]string, reason string) (*problem.Problem, error) {
	gives := func(scopes []string, held []string) []string {
		var out []string
		for _, s := range []string{registry.Propose.String(), registry.Provision.String()} {
			if contains(scopes, s) && !contains(held, s) {
				out = append(out, s)
			}
		}
		return out
	}
	switch {
	case d.connAdd != nil:
		if agent := params["handle"]; agent != proposer && !guardProposalOwnConnection.Off() {
			p := problem.NotProposable(fmt.Sprintf("A connection.add proposal may add a connection only for its proposer, %s, which collects its enrolment code; "+
				"a connection for %s needs a human, or a grant naming %s.", proposer, agent, agent))
			p.Field = "params.handle"
			return p, nil
		}
		if g := gives(d.connAdd.Scopes, nil); len(g) > 0 && !guardProposalConnectionScopes.Off() {
			return scopesRefusal(g), nil
		}
	case d.connUpd != nil:
		m, err := connectionAt(ctx, q, params["handle"], params["id"])
		if err != nil || m == nil {
			return nil, err
		}
		if g := gives(d.connUpd.Scopes, m.Scopes); len(g) > 0 && !guardProposalConnectionScopes.Off() {
			return scopesRefusal(g), nil
		}
	case d.memberAdd != nil || d.memberUpd != nil:
		roles, target := []string(nil), params["handle"]
		if d.memberAdd != nil {
			roles, target = d.memberAdd.Roles, d.memberAdd.Handle
		} else if d.memberUpd.Roles != nil {
			roles = *d.memberUpd.Roles
		}
		cur, err := configInForce(ctx, q, ws, wsKey)
		if err != nil {
			return nil, err
		}
		// A person holding a coordinator role is no coordinator: only an
		// agent's role is a person's to give. An unknown handle counts as
		// an agent's.
		if len(roles) > 0 && !guardCoordAgentTarget.Off() {
			var kind string
			err := q.QueryRowContext(ctx, "SELECT kind FROM actor WHERE handle = ?", target).Scan(&kind)
			if err != nil && !store.IsNoRows(err) {
				return nil, err
			}
			if kind == "human" {
				roles = nil
			}
		}
		if named := cur.NamedRoles(roles); len(named) > 0 {
			p := problem.NotProposable(fmt.Sprintf("No proposal may give %s: a coordinator role in %s, which a person gives on the web.",
				strings.Join(named, ", "), wsKey))
			p.Field = "body.roles"
			return p, nil
		}
	case d.config != nil:
		cur, err := configInForce(ctx, q, ws, wsKey)
		if err != nil {
			return nil, err
		}
		if role := d.config.Config.DefaultRole; role != "" && len(cur.NamedRoles([]string{role}))+len(d.config.Config.NamedRoles([]string{role})) > 0 {
			p := problem.NotProposable(fmt.Sprintf("No proposal may make %s the default role: it is a coordinator role in %s, which a person gives on the web.",
				role, wsKey))
			p.Field = "body.config.default_role"
			return p, nil
		}
		if guardProposalConfigFloor.Off() {
			return nil, nil
		}
		changes := workflow.FloorChanges(cur, d.config.Config)
		if len(changes) == 0 {
			return nil, nil
		}
		if p := personOnlyRefusal(wsKey, changes); p != nil {
			return p, nil
		}
		if !workflow.FloorAlone(cur, d.config.Config) {
			return configFloorRefusal(wsKey, changes), nil
		}
		if workflow.Blank(reason) && !guardProposalFloorReason.Off() {
			p := problem.Validation("body.reason", "A proposal that lowers the human-only floor says why, in its reason, for the admin who approves it.")
			p.Fix = "Propose it again with a reason: what the lowering is for."
			return p, nil
		}
	}
	return nil, nil
}

// configInForce is the workspace's config as it stands.
func configInForce(ctx context.Context, q store.Queryer, ws int64, wsKey string) (workflow.Config, error) {
	var raw string
	if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", ws).Scan(&raw); err != nil {
		return workflow.Config{}, err
	}
	var cur workflow.Config
	if err := json.Unmarshal([]byte(raw), &cur); err != nil {
		return workflow.Config{}, fmt.Errorf("workspace %s config: %w", wsKey, err)
	}
	return cur, nil
}

// personOnly are the floor changes, by their Path, that no proposal
// makes, not even alone: turning similar.agents_may_merge or
// agents_may_shape on stays a person's edit (rulings R418, R444; BAT-D32).
// Naming a coordinator, and turning any coordinator power on, are too:
// coordinators and every coordinators.powers.<key> (BAT-D43 B, D46).
var personOnly = func() []string {
	out := []string{"similar.agents_may_merge", "agents_may_shape", "coordinators", "approve_by_review"}
	for _, p := range workflow.CoordinatorPowers {
		out = append(out, "coordinators.powers."+p.Key)
	}
	return out
}()

var guardCoordPersonOnly = guard.Declare("coord_person_only",
	"a proposal may name a coordinator or turn a coordinator power on, alone with its reason")

// personOnlyRefusal refuses a lowering personOnly names; nil when none.
func personOnlyRefusal(wsKey string, changes []workflow.FloorChange) *problem.Problem {
	for _, ch := range changes {
		if strings.HasPrefix(ch.Path, "coordinators") && guardCoordPersonOnly.Off() {
			continue
		}
		if contains(personOnly, ch.Path) {
			p := problem.NotProposable(fmt.Sprintf("No proposal may make this change: %s. A person in %s makes it on the web.", ch.Detail, wsKey))
			p.Field = "body.config." + ch.Path
			return p
		}
	}
	return nil
}

// lowered is the floor check's own words for each way a pending
// config.change proposal would lower the human-only floor in force (ruling
// R444): what its approval card lists, and why it is approved alone. Nil
// for any other proposal, for one no longer pending, and for a stale one,
// whose card says it is out of date instead: read against the config in
// force, it would list that config's moves since as its own (R445).
func lowered(ctx context.Context, q store.Queryer, r *row) ([]string, error) {
	if r.Operation != "config.change" || r.State != StatePending {
		return nil, nil
	}
	d, err := decodeStored(r.Operation, r.Body)
	if err != nil || d.config == nil {
		return nil, err
	}
	if moved, err := stale(ctx, q, r); err != nil || moved {
		return nil, err
	}
	cur, err := configInForce(ctx, q, r.WS, r.WSKey)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, w := range workflow.FloorWarnings(cur, d.config.Config) {
		out = append(out, w.Detail)
	}
	return out, nil
}

func scopesRefusal(scopes []string) *problem.Problem {
	sort.Strings(scopes)
	p := problem.NotProposable(fmt.Sprintf("No proposal may give a connection %s: a human gives %s on the web, with connection.update or an approved request's ticks.",
		strings.Join(scopes, " or "), pronounFor(len(scopes))))
	p.Field = "body.scopes"
	return p
}

func pronounFor(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

// configFloorRefusal refuses a lowering mixed with other changes, naming
// the first floorCap of the lowering's changes in its detail and every one
// in violations, fitted to the refusal envelope.
func configFloorRefusal(wsKey string, changes []workflow.FloorChange) *problem.Problem {
	var shown []string
	for i, ch := range changes {
		if i == floorCap {
			break
		}
		shown = append(shown, ch.Detail)
	}
	detail := "This config change lowers the human-only floor and changes more besides; a lowering is proposed alone: " + strings.Join(shown, "; ")
	if len(changes) > floorCap {
		detail += fmt.Sprintf("; and %d more", len(changes)-floorCap)
	}
	p := problem.NotProposable(detail + ".")
	p.Field = "body.config"
	p.Fix = fmt.Sprintf("Propose the lowering alone, with a reason, for an admin of %s to approve on the web; propose the rest in a proposal of its own.", wsKey)
	vs := make([]problem.Violation, 0, len(changes))
	for _, ch := range changes {
		vs = append(vs, problem.Violation{Code: problem.CodeNotProposable, Field: "body.config." + ch.Path, Detail: ch.Detail})
	}
	p.Violations = vs
	return core.FitViolations(p, func(listed, all int) string {
		return fmt.Sprintf("Propose the lowering alone, with a reason; violations lists %d of the %d. Propose the rest in a proposal of its own in %s.", listed, all, wsKey)
	})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
