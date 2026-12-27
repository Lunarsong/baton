package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// getConfig is config.get: the workspace's config and its version.
func getConfig(ctx context.Context, c *core.ReadCmd, in *api.ConfigGetIn) (*api.ConfigGetOut, error) {
	var out *api.ConfigGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		w, err := loadWorkspace(ctx, q, c.WS)
		if err != nil {
			return err
		}
		cfg := workflow.Normalise(w.Config)
		out = &api.ConfigGetOut{Workspace: w.Key, ConfigVersion: w.ConfigVersion, Config: cfg, ArcWorkflowEffective: cfg.ArcWorkflowOf(),
			AgentRulesDefault: workflow.SeedAgentRules}
		return nil
	})
	return out, err
}

// configTarget is what config.change's phases share.
type configTarget struct {
	ws *wsRow
	// tickets counts the workspace's tickets by state, under the lock.
	tickets map[string]int
	cfg     workflow.Config
	cfgJSON string
	// problems is every problem the config has, read in Load by the one
	// check path config.validate takes too.
	problems []problem.Violation
}

// compactConfig is the config's place in a version conflict's current.
type compactConfig struct {
	Workspace     string `json:"workspace"`
	ConfigVersion int64  `json:"config_version"`
}

// checkConfig is config.change's and config.validate's one check path
// (slice 2d plan, ruling 10): what a state map and the occupied states
// break, the config's validation, the names it adds that hide a character,
// and the authority's problems. The state
// map's problems are never switched off, so a map is never applied
// unchecked.
func checkConfig(ctx context.Context, q store.Queryer, ws int64, old, cfg workflow.Config, m workflow.StateMap, tickets map[string]int, gv grantView) ([]problem.Violation, error) {
	vs := workflow.StateProblems(old, cfg, m, tickets)
	arcs, err := arcProblems(ctx, q, ws, old, cfg)
	if err != nil {
		return nil, err
	}
	vs = append(vs, arcs...)
	docs, err := designTypeInUse(ctx, q, ws, old, cfg)
	if err != nil {
		return nil, err
	}
	vs = append(vs, docs...)
	if guardConfigValidate.Off() {
		return vs, nil
	}
	vs = append(append(vs, workflow.Validate(cfg)...), workflow.HiddenNames(old, cfg)...)
	arcTaken, err := arcTypeTaken(ctx, q, ws, old, cfg)
	if err != nil {
		return nil, err
	}
	vs = append(vs, arcTaken...)
	taken, err := designTypeTaken(ctx, q, ws, old, cfg)
	if err != nil {
		return nil, err
	}
	vs = append(vs, taken...)
	auth, err := authorityProblems(ctx, q, ws, cfg)
	if err != nil {
		return nil, err
	}
	vs = append(vs, auth...)
	named, err := coordinatorMembers(ctx, q, ws, cfg, gv)
	if err != nil {
		return nil, err
	}
	vs = append(vs, named...)
	if check := goesToCheck.Load(); check != nil {
		goes, err := (*check)(ctx, q, ws, cfg)
		if err != nil {
			return nil, err
		}
		vs = append(vs, goes...)
	}
	return vs, nil
}

// readConfigTarget is config.change's target: the workspace, its tickets
// by state, and what the new config and state map break (checkConfig),
// read without naming the command's target. config.change's Load and the
// check of a proposal of it (checkProposedConfig) both read it.
func readConfigTarget(c *core.Cmd, in *api.ConfigChangeIn) (*configTarget, error) {
	w, err := loadWorkspace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	tickets, err := ticketsByState(c.Ctx, c.Q, c.WS, w.Config.ArcType(), w.Config.DesignType())
	if err != nil {
		return nil, err
	}
	t := &configTarget{ws: w, tickets: tickets, cfg: workflow.Normalise(in.Body.Config)}
	gv, err := grantViewOf(c.Ctx, c.Q, c.Actor, c.WS, c.Now)
	if err != nil {
		return nil, err
	}
	if t.problems, err = checkConfig(c.Ctx, c.Q, c.WS, w.Config, t.cfg, in.Body.StateMap, tickets, gv); err != nil {
		return nil, err
	}
	return t, nil
}

// checkProposedConfig is config.change's check of a proposal of it, run
// when the proposal is filed (R364): config.change's own target and rules,
// so a proposal is refused what its approval would be, in config.change's
// words. A violation of the config is named under config, as the
// proposal's body holds it; a violation of the state map keeps its name.
func checkProposedConfig(rules func(*core.Cmd, *api.ConfigChangeIn, *configTarget, *core.Violations)) core.ProposedCheck {
	return func(c *core.Cmd, in any) ([]*problem.Problem, error) {
		x, ok := in.(*api.ConfigChangeIn)
		if !ok {
			return nil, fmt.Errorf("a config.change proposal's input is %T", in)
		}
		t, err := readConfigTarget(c, x)
		if err != nil {
			return nil, err
		}
		v := &core.Violations{}
		rules(c, x, t, v)
		var out []*problem.Problem
		for _, p := range v.Problems() {
			q := *p
			q.Violations = append([]problem.Violation(nil), p.Violations...)
			for i := range q.Violations {
				if f := q.Violations[i].Field; f != "" && f != "state_map" && !strings.HasPrefix(f, "state_map.") {
					q.Violations[i].Field = "config." + f
				}
			}
			out = append(out, core.OnApproval(&q))
		}
		return out, nil
	}
}

// WriteConfig records a workspace's next config, pl.Config, as
// config_version from+1: its config.changed event, then the workspace row,
// written only at config_version from. The one config, normalised, is both
// the event's payload and the stored config, so the config's replay
// rebuilds what is stored. config.change and the arc type's upgrade at the
// first start both write through it (R262).
func WriteConfig(c *core.Cmd, key string, from int64, pl ConfigChanged) (int64, error) {
	pl.ConfigVersion, pl.Config = from+1, workflow.Normalise(pl.Config)
	s, err := configJSON(pl.Config)
	if err != nil {
		return 0, err
	}
	seq, err := c.Emit(core.EventIn{Type: EventConfigChanged, ObjectType: ObjectConfig, ObjectID: key, VersionAfter: pl.ConfigVersion, Payload: pl})
	if err != nil {
		return 0, err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE workspace SET config = ?, config_version = ?, version = version + 1, updated_at = ?, updated_by = ?
		WHERE id = ? AND config_version = ?`, s, pl.ConfigVersion, c.Now, c.Actor.ID, c.WS, from)
	if err := oneRow(res, err, "Workspace "+key); err != nil {
		return 0, err
	}
	return seq, nil
}

// changeHandler is config.change: an admin replaces the config, whole,
// against config_version. Every problem in the new config is reported at
// once (422 config_invalid). In the same command, each ticket in a removed
// state moves to the state state_map names, and turning awaits_human on or
// off for a state that holds tickets adds or cancels their approval waits
// (slice 2d plan, section 2; rulings 7 to 9). A config equal to the stored
// one changes nothing and records no event.
func changeHandler() core.Write[api.ConfigChangeIn, configTarget, api.ConfigChangeOut] {
	return core.Write[api.ConfigChangeIn, configTarget, api.ConfigChangeOut]{
		Load: func(c *core.Cmd, in *api.ConfigChangeIn) (*configTarget, error) {
			t, err := readConfigTarget(c, in)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ObjectConfig, t.ws.Key)
			return t, nil
		},
		Version: func(c *core.Cmd, in *api.ConfigChangeIn, t *configTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.ws.ConfigVersion, compactConfig{Workspace: t.ws.Key, ConfigVersion: t.ws.ConfigVersion})
		},
		Rules: func(c *core.Cmd, in *api.ConfigChangeIn, t *configTarget, v *core.Violations) {
			if len(t.problems) > 0 {
				v.Add(configRefusal(c, t.problems, t.cfg))
				return
			}
			s, err := configJSON(t.cfg)
			if err != nil {
				p := problem.Validation("config", "The config cannot be stored: "+err.Error())
				v.Add(p)
				return
			}
			t.cfgJSON = s
		},
		Apply: func(c *core.Cmd, in *api.ConfigChangeIn, t *configTarget) (*api.ConfigChangeOut, error) {
			w := t.ws
			if t.cfgJSON == w.ConfigJSON {
				seq, err := lastEventSeq(c.Ctx, c.Q, c.WS, ObjectConfig, w.Key)
				if err != nil {
					return nil, err
				}
				return &api.ConfigChangeOut{Workspace: w.Key, ConfigVersion: w.ConfigVersion, EventSeq: seq}, nil
			}
			remaps, toggles := remapsOf(w.Config, t.cfg, in.Body.StateMap, t.tickets), toggled(w.Config, t.cfg, in.Body.StateMap, t.tickets)
			remap, awaits := RemapperHook(), AwaitsHumanHook()
			// Fail closed (slice 2d plan, section 4): a state map or an
			// occupied awaits_human edit with nothing to apply its effects
			// is refused, never stored without them.
			if !guardRemapHook.Off() {
				if len(remaps) > 0 && remap == nil {
					return nil, errNoRemapHook
				}
				if len(toggles) > 0 && awaits == nil {
					return nil, errNoAwaitsHumanHook
				}
			}
			next := w.ConfigVersion + 1
			moving := 0
			for _, r := range remaps {
				moving += t.tickets[r[0]]
			}
			pl := ConfigChanged{ConfigVersion: next, Config: t.cfg, Remapped: moving}
			if len(in.Body.StateMap) > 0 {
				pl.StateMap = in.Body.StateMap
			}
			seq, err := WriteConfig(c, w.Key, w.ConfigVersion, pl)
			if err != nil {
				return nil, err
			}
			out := &api.ConfigChangeOut{Workspace: w.Key, ConfigVersion: next, EventSeq: seq}
			// The remaps, then the awaits_human edits, each by the admin
			// (or the approving human) in this command: the stored config
			// is the new one, so the approval waits follow its edges.
			for _, r := range remaps {
				if remap == nil {
					break
				}
				from, _ := w.Config.StateByName(r[0])
				to, _ := t.cfg.StateByName(r[1])
				moved, err := remap(c, from, to, next)
				if err != nil {
					return nil, err
				}
				out.Remapped += len(moved)
				for _, m := range moved {
					out.WaitsAdded += len(m.WaitsAdded)
					out.WaitsCancelled += len(m.WaitsCancelled)
				}
			}
			for _, s := range toggles {
				if awaits == nil {
					break
				}
				added, cancelled, err := awaits(c, s.Name, s.AwaitsHuman)
				if err != nil {
					return nil, err
				}
				out.WaitsAdded += len(added)
				out.WaitsCancelled += len(cancelled)
			}
			return out, nil
		},
	}
}

// errNoAwaitsHumanHook and errNoRemapHook answer a config change whose
// effects nothing applies: an internal error, so tickets are never left
// in a removed state or without their approval waits.
var (
	errNoAwaitsHumanHook = errors.New("workspace: no awaits_human hook is registered, so an occupied state's approval waits cannot be added or cancelled")
	errNoRemapHook       = errors.New("workspace: no remap hook is registered, so the tickets in a removed state cannot be moved")
)

// remapsOf lists the state map's entries that move tickets, as from and
// to, by from.
func remapsOf(old, next workflow.Config, m workflow.StateMap, tickets map[string]int) [][2]string {
	var out [][2]string
	for from, to := range m {
		if _, kept := next.StateByName(from); !kept && tickets[from] > 0 {
			out = append(out, [2]string{from, to})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// toggled lists the kept states whose awaits_human the new config turns on
// or off while tickets are in them once the map applies, in the new
// config's order.
func toggled(old, next workflow.Config, m workflow.StateMap, tickets map[string]int) []workflow.State {
	after := workflow.After(next, m, tickets)
	var out []workflow.State
	for _, s := range next.Workflow.States {
		if o, kept := old.StateByName(s.Name); kept && o.AwaitsHuman != s.AwaitsHuman && after[s.Name] > 0 {
			out = append(out, s)
		}
	}
	return out
}

// stateCodes are the violations a state map and the occupied states raise.
var stateCodes = map[string]bool{workflow.ProblemStateInUse: true, workflow.ProblemRemapInvalid: true, workflow.ProblemRemapTerminal: true,
	workflow.ProblemRemapTooLarge: true, workflow.ProblemCategoryInUse: true, workflow.ProblemDeadEndInUse: true}

// configRefusal is config.change's refusal of a config with problems:
// 422 approval_no_exit when every problem is a state that awaits a human
// with no human-only edge out (P-06), else 422 config_invalid listing
// them all, fitted to the 1.5 KB envelope. When a state map or the
// occupied states raise a problem, the refusal carries one fix_call, to
// config.validate, and who_can names the admins (R174's CM2D-G6).
func configRefusal(c *core.Cmd, vs []problem.Violation, cfg workflow.Config) *problem.Problem {
	var states []string
	for _, x := range vs {
		if x.Code != problem.CodeApprovalNoExit {
			return fitConfigInvalid(stateFix(c, problem.ConfigInvalid(vs)), c.WSKey)
		}
	}
	for _, s := range cfg.Workflow.States {
		if s.OpensApproval() && len(cfg.ApprovingEdges(s.Name)) == 0 {
			states = append(states, s.Name)
		}
	}
	p := problem.ApprovalNoExit(fmt.Sprintf("The config leaves %d %s that %s a human with no human-only edge out to approve or reject: %s.",
		len(vs), plural(len(vs), "state", "states"), plural(len(vs), "awaits", "await"), vs[0].Detail), states)
	p.Violations = vs
	p.Fix = "Give each a human-only edge out to a state that is neither done nor closed (approve, reject), or turn awaits_human off."
	return p
}

// stateFix gives a config_invalid refusal with a state problem its
// fix_call and who_can.
func stateFix(c *core.Cmd, p *problem.Problem) *problem.Problem {
	var first *problem.Violation
	for i := range p.Violations {
		if stateCodes[p.Violations[i].Code] {
			first = &p.Violations[i]
			break
		}
	}
	if first == nil {
		return p
	}
	body := map[string]any{"config": "…"}
	if first.Code == workflow.ProblemStateInUse {
		body["state_map"] = map[string]string{first.Field[len("workflow.states."):]: "…"}
	}
	p.FixCall = &problem.FixCall{Method: http.MethodPost, Path: "/v1/workspaces/" + c.WSKey + "/config/validate", Body: body}
	who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin"}})
	p.WhoCan = &who
	return p
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// fitConfigInvalid fits a config_invalid refusal to the 1.5 KB envelope
// (appendix C2; slice 1 ruling R14: the envelope wins over "every problem
// at once"), as core.FitViolations does: the violations it cannot hold are
// left out and counted under "omitted", and its fix names config.validate,
// which lists every one.
func fitConfigInvalid(p *problem.Problem, ws string) *problem.Problem {
	if guardConfigFit.Off() {
		return p
	}
	return core.FitViolations(p, func(listed, all int) string {
		return fmt.Sprintf("Correct every problem and resend. violations lists %d of the %d; config.validate (POST /v1/workspaces/%s/config/validate, with the same config) lists every one.",
			listed, all, ws)
	})
}

// ticketsByState counts the workspace's tickets in each state of the
// ticket workflow: arcs, of type arc, read the arc workflow, so its
// changes never move them (guard occupied_leaves_arcs), and documents, of
// the design type, read the design workflow's one state (R323; guard
// occupied_leaves_docs).
func ticketsByState(ctx context.Context, q store.Queryer, ws int64, arc, design string) (map[string]int, error) {
	query, args := "SELECT state, COUNT(*) FROM ticket WHERE workspace_id = ?", []any{ws}
	if !guardOccupiedLeavesArcs.Off() {
		query, args = query+" AND type <> ?", append(args, arc)
	}
	if !guardOccupiedLeavesDocs.Off() {
		query, args = query+" AND type <> ?", append(args, design)
	}
	rows, err := q.QueryContext(ctx, query+" GROUP BY state", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var state string
		var n int
		if err := rows.Scan(&state, &n); err != nil {
			return nil, err
		}
		counts[state] = n
	}
	return counts, rows.Err()
}

// oneRow checks that a conditional update changed exactly one row. Under
// the workspace lock it always does; any other count is a bug.
func oneRow(res interface{ RowsAffected() (int64, error) }, err error, what string) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%s: a conditional update changed %d rows under the lock", what, n)
	}
	return nil
}

// coordinatorMembers checks that each agent the coordinators setting names
// is an agent that is a member of the workspace now: a person's handle is
// coordinator_not_agent, any other handle coordinator_not_member.
func coordinatorMembers(ctx context.Context, q store.Queryer, ws int64, cfg workflow.Config, gv grantView) ([]problem.Violation, error) {
	if cfg.Coordinators == nil {
		return nil, nil
	}
	var out []problem.Violation
	for i, h := range cfg.Coordinators.Agents {
		var kind string
		err := q.QueryRowContext(ctx, `SELECT a.kind FROM actor a JOIN membership m ON m.actor_id = a.id AND m.workspace_id = ?
			WHERE a.handle = ?`, ws, h).Scan(&kind)
		at := fmt.Sprintf("coordinators.agents[%d]", i)
		switch {
		case store.IsNoRows(err):
			out = append(out, problem.Violation{Code: workflow.ProblemCoordinatorNotMember, Field: at,
				Detail: fmt.Sprintf("%s is not a member of this workspace; a coordinator is an agent that is one", h)})
		case err != nil:
			return nil, err
		case kind != "agent":
			out = append(out, problem.Violation{Code: workflow.ProblemCoordinatorNotAgent, Field: at,
				Detail: fmt.Sprintf("%s is a person; a coordinator is an agent, and a person may do what it would anyway", h)})
		}
	}
	live, err := grantsCarrying(ctx, q, ws, gv.now, cfg.Coordinators.Roles)
	if err != nil {
		return nil, err
	}
	for i, r := range cfg.Coordinators.Roles {
		if g, ok := live[r]; ok {
			named := "a provisioning grant"
			if gv.sees(g) {
				named = "the grant " + g.id
			}
			out = append(out, problem.Violation{Code: ProblemCoordinatorRoleGrantLive, Field: fmt.Sprintf("coordinators.roles[%d]", i),
				Detail: fmt.Sprintf("%s carries %s, and its use would make an agent a coordinator without a person choosing it; revoke the grant first", named, r)})
		}
	}
	return out, nil
}

// ProblemCoordinatorRoleGrantLive is the violation of a coordinator role
// that a live provisioning grant in the workspace carries.
const ProblemCoordinatorRoleGrantLive = "coordinator_role_grant_live"

var guardCoordRoleGrantLive = guard.Declare("coord_role_grant_live",
	"config names a coordinator role that a live provisioning grant still carries")

// carrier is a live grant that carries a coordinator role: its id, its
// grantee and who granted it.
type carrier struct{ id, grantee, grantedBy string }

// grantView is who reads config's problems: now, which says which grants
// are live, and the reader, who is told a grant's id only when it may read
// the grant (grant.list's rule, restated for a grant that lists this
// workspace): on the web, an operator, an admin of the workspace or the
// grant's granter; off it, the grantee.
type grantView struct {
	now   int64
	actor *core.Actor
	admin bool
}

// grantViewOf is the grant view of actor reading ws's config at now.
func grantViewOf(ctx context.Context, q store.Queryer, actor *core.Actor, ws, now int64) (grantView, error) {
	gv := grantView{now: now, actor: actor}
	if actor == nil || actor.Cred != core.CredWebSession || actor.Operator {
		return gv, nil
	}
	var access string
	err := q.QueryRowContext(ctx, "SELECT access FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, actor.ID).Scan(&access)
	if err != nil && !store.IsNoRows(err) {
		return gv, err
	}
	gv.admin = access == "admin"
	return gv, nil
}

// sees reports whether the reader may read the grant g.
func (gv grantView) sees(g carrier) bool {
	a := gv.actor
	switch {
	case a == nil:
		return false
	case a.Cred != core.CredWebSession:
		return a.ID == g.grantee
	default:
		return a.Operator || gv.admin || a.ID == g.grantedBy
	}
}

// grantsCarrying maps each of roles to a live grant (unrevoked, unexpired
// at now and not used up) that lists the workspace and carries the role:
// its use would give the role without an admin choosing the agent
// (BAT-D43 B).
func grantsCarrying(ctx context.Context, q store.Queryer, ws, now int64, roles []string) (map[string]carrier, error) {
	if len(roles) == 0 || guardCoordRoleGrantLive.Off() {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT id, grantee, granted_by, workspaces, roles FROM provisioning_grant
		WHERE revoked_at IS NULL AND used_count < max_count AND expires_at > ? ORDER BY id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]carrier{}
	for rows.Next() {
		var g carrier
		var wsJSON, rolesJSON string
		if err := rows.Scan(&g.id, &g.grantee, &g.grantedBy, &wsJSON, &rolesJSON); err != nil {
			return nil, err
		}
		var in []int64
		var carries []string
		if err := json.Unmarshal([]byte(wsJSON), &in); err != nil {
			return nil, fmt.Errorf("grant %s: workspaces: %w", g.id, err)
		}
		if err := json.Unmarshal([]byte(rolesJSON), &carries); err != nil {
			return nil, fmt.Errorf("grant %s: roles: %w", g.id, err)
		}
		if !slices.Contains(in, ws) {
			continue
		}
		for _, r := range roles {
			if _, ok := out[r]; !ok && slices.Contains(carries, r) {
				out[r] = g
			}
		}
	}
	return out, rows.Err()
}
