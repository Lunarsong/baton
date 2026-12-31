package workflow

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"baton/internal/guard"
	"baton/internal/problem"
)

// Coordinators names the agents that may do, for people, what Baton
// otherwise keeps for people (BAT-D39 C, D43 B, D46): by handle, or by a
// role they act with. Powers turns each of CoordinatorPowers on or off for
// every coordinator in the workspace; a key left out reads as its default.
// Absent, or with both lists empty, no agent is a coordinator, whatever
// Powers says. Naming one, or turning a power on, lowers the floor
// (FloorChanges) and no proposal makes it (proposal's personOnly).
type Coordinators struct {
	Agents []string        `json:"agents,omitempty" maxItems:"20" doc:"Agent handles, each a member of the workspace; at most 20"`
	Roles  []string        `json:"roles,omitempty" maxItems:"10" doc:"Role labels an agent acts with, none of them default_role; at most 10, each at most 40 characters"`
	Powers map[string]bool `json:"powers,omitempty" doc:"A power's key to on or off; a key left out reads as its default. The keys and defaults: close, review_moves, reopen, other_moves, decisions, questions, proposals, pass_wip, pass_waits, pass_review and own_work on; cancel_wait, close_external, break_claim and pass_roles off"`
}

// The coordinator powers' keys (settings/powers.md).
const (
	PowerClose         = "close"
	PowerReviewMoves   = "review_moves"
	PowerReopen        = "reopen"
	PowerOtherMoves    = "other_moves"
	PowerDecisions     = "decisions"
	PowerQuestions     = "questions"
	PowerProposals     = "proposals"
	PowerPassWIP       = "pass_wip"
	PowerPassWaits     = "pass_waits"
	PowerPassReview    = "pass_review"
	PowerCancelWait    = "cancel_wait"
	PowerCloseExternal = "close_external"
	PowerBreakClaim    = "break_claim"
	PowerPassRoles     = "pass_roles"
	PowerOwnWork       = "own_work"
)

// CoordinatorPower is one of the switches on Config's Coordinators card.
type CoordinatorPower struct {
	Key     string
	Group   string
	Default bool
	// Words name what the power lets a coordinator do, to follow "may
	// now" in a floor warning.
	Words string
	Doc   string
}

// CoordinatorPowers is the one table of the powers, in the card's order:
// config.validate, the floor, the API doc, the web card and the guide read
// it. With the defaults, 11 of the 15 are on (BAT-D52 A).
var CoordinatorPowers = []CoordinatorPower{
	{PowerClose, "Moves kept for people", true, "close work", "Drop a project, or mark a ticket Won't fix with its reason."},
	{PowerReviewMoves, "Moves kept for people", true, "approve and send back", "Approve or send back a ticket awaiting approval; send a project back from Plan review, Building or Checking."},
	{PowerReopen, "Moves kept for people", true, "reopen and restore", "Reopen a done or Won't fix ticket or a done project, and restore a dropped project to where it was."},
	{PowerOtherMoves, "Moves kept for people", true, "make other people-only moves", "Make any other move the workflows keep for people, such as Shape this or an admin's own people-only edges."},
	{PowerDecisions, "Answering", true, "answer decisions", "Answer any decision, including kinds people answer and those addressed to a person."},
	{PowerQuestions, "Answering", true, "answer questions", "Answer a question asked of any person."},
	{PowerProposals, "Answering", true, "approve proposals", "Approve or deny proposals of ticket moves, project moves, item edits, documents and the focus."},
	{PowerPassWIP, "Passing guards", true, "pass a full column", "Confirm a move into a column at its limit; the move records the limit and the count."},
	{PowerPassWaits, "Passing guards", true, "pass open waits", "Confirm a move while the ticket has open waits; the move records them."},
	{PowerPassReview, "Passing guards", true, "pass review by someone else", "Confirm a move that skips the required review by someone else; the move records it."},
	{PowerCancelWait, "Unblocking", false, "cancel a wait", "Cancel a wait someone asked for."},
	{PowerCloseExternal, "Unblocking", false, "close an external wait", "Close by hand a wait on something outside Baton."},
	{PowerBreakClaim, "Unblocking", false, "break a claim", "End another session's claim, a person's or an agent's, without taking it, giving a reason."},
	{PowerPassRoles, "Role gates", false, "pass role gates", "Make a move or answer a decision kind that names a role the coordinator does not hold."},
	{PowerOwnWork, "Own work", true, "approve their own work", "Approve its own proposals, and approve or send back tickets it held or moved into review."},
}

// The limits on the Coordinators card's lists.
const (
	MaxCoordinatorAgents = 20
	MaxCoordinatorRoles  = 10
)

// The config_invalid violation codes for the coordinators setting. The
// workspace's config.change checks that each named agent is one of its
// members (coordinator_not_agent, coordinator_not_member).
const (
	ProblemCoordinatorNotAgent     = "coordinator_not_agent"
	ProblemCoordinatorNotMember    = "coordinator_not_member"
	ProblemCoordinatorDefaultRole  = "coordinator_default_role"
	ProblemCoordinatorPowerUnknown = "coordinator_power_unknown"
)

var (
	guardCoordNamed = guard.Declare("coord_named",
		"an agent the coordinators setting names neither by handle nor by role is a coordinator")
	guardCoordPowerOff = guard.Declare("coord_power_off",
		"a coordinator power switched off is in force")
	guardCoordPowerDefault = guard.Declare("coord_power_default",
		"a coordinator power left out of the setting reads as on, whatever its default")
	guardCoordEdgePower = guard.Declare("coord_edge_power",
		"every people-only move needs the other_moves power, whatever it does")
)

// Named says the setting names at least one coordinator.
func (c *Coordinators) Named() bool {
	return c != nil && (len(c.Agents) > 0 || len(c.Roles) > 0)
}

// Coordinator says the agent with handle, acting with role ("" for none)
// in the workspace, is one of its coordinators. The caller checks that the
// actor is an agent.
func (c Config) Coordinator(handle, role string) bool {
	k := c.Coordinators
	if !k.Named() {
		return false
	}
	if guardCoordNamed.Off() {
		return true
	}
	return slices.Contains(k.Agents, handle) || (role != "" && slices.Contains(k.Roles, role))
}

var guardCoordRemoveName = guard.Declare("coord_remove_name",
	"a member removed, by member.remove or a grant's cascade, keeps its handle in the coordinators setting")

// WithoutAgent is the config with handle taken out of coordinators.agents,
// and whether the setting named it: a member that leaves a workspace, by
// member.remove or a grant's cascade, leaves the setting too, so adding the
// agent back, by a grant or an enrolment, does not make it a coordinator
// again (design section 1).
func (c Config) WithoutAgent(handle string) (Config, bool) {
	k := c.Coordinators
	if k == nil || !slices.Contains(k.Agents, handle) || guardCoordRemoveName.Off() {
		return c, false
	}
	next := *k
	next.Agents = slices.DeleteFunc(slices.Clone(k.Agents), func(h string) bool { return h == handle })
	c.Coordinators = &next
	return c, true
}

var guardCoordRolePaths = guard.Declare("coord_role_paths",
	"a member proposal, a grant or default_role gives an agent a role the coordinators setting names")

// NamedRoles are the roles among roles that the coordinators setting names
// (BAT-D43 B): giving one to an agent is a person's act on the web, so a
// member proposal, a grant and a default_role proposal that give one are
// refused. Nil when none.
func (c Config) NamedRoles(roles []string) []string {
	if c.Coordinators == nil || guardCoordRolePaths.Off() {
		return nil
	}
	var out []string
	for _, r := range roles {
		if slices.Contains(c.Coordinators.Roles, r) {
			out = append(out, r)
		}
	}
	return out
}

// PowerRoles are the role labels that c gives an agent more by than their
// name: those that make it a coordinator, that take over a claim or decline
// another's finding, that answer or are asked a kind of decision, or that are asked whom to assign.
func (c Config) PowerRoles() []string {
	var out []string
	add := func(roles ...string) {
		for _, r := range roles {
			if r != "" && !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	role := func(entry string) string {
		r, ok := strings.CutPrefix(entry, AnswerableRolePrefix)
		if !ok {
			return ""
		}
		return r
	}
	if c.Coordinators != nil {
		add(c.Coordinators.Roles...)
	}
	add(c.ClaimTakeoverRoles()...)
	if c.Grants != nil {
		add(c.Grants.FindingDecline...)
	}
	if c.Assign != nil {
		add(role(c.Assign.UnsureTo))
	} else {
		add(role(AssignDefaults.UnsureTo))
	}
	for _, k := range c.DecisionKindList() {
		add(k.Roles...)
		add(role(k.RatifiedBy))
		for _, a := range k.AnswerableBy {
			add(role(a))
		}
	}
	return out
}

// PowerOn says the coordinator power key is on: its value in the setting,
// or else its default. An unknown key is off.
func (c Config) PowerOn(key string) bool {
	p, ok := powerByKey(key)
	if !ok {
		return false
	}
	if c.Coordinators != nil {
		if on, set := c.Coordinators.Powers[key]; set {
			return on || guardCoordPowerOff.Off()
		}
	}
	return p.Default || guardCoordPowerDefault.Off()
}

func powerByKey(key string) (CoordinatorPower, bool) {
	for _, p := range CoordinatorPowers {
		if p.Key == key {
			return p, true
		}
	}
	return CoordinatorPower{}, false
}

// EdgePower is the power that opens a people-only move from one state to
// another of the workflow w (design section 5), read on the move's own
// from-state, since one edge may list several, and by the states' shape,
// never their labels; first match wins:
//   - into a closed state: close (Won't fix, drop);
//   - out of a done or closed state: reopen (reopen, restore);
//   - out of a state with an approval, or back to a state listed earlier:
//     review_moves (approve, reject, every send back);
//   - any other: other_moves (Shape this, an admin's own people-only
//     edges).
func EdgePower(w Workflow, from, to string) string {
	if guardCoordEdgePower.Off() {
		return PowerOtherMoves
	}
	fi, ti := -1, -1
	var f, t State
	for i, s := range w.States {
		if s.Name == from {
			fi, f = i, s
		}
		if s.Name == to {
			ti, t = i, s
		}
	}
	switch {
	case ti >= 0 && t.Category == CategoryClosed:
		return PowerClose
	case fi >= 0 && (f.Category == CategoryDone || f.Category == CategoryClosed):
		return PowerReopen
	case fi >= 0 && (f.OpensApproval() || (ti >= 0 && ti < fi)):
		return PowerReviewMoves
	}
	return PowerOtherMoves
}

// validateCoordinators checks the setting's shape: the lists' lengths and
// patterns, no role equal to default_role, and only known power keys.
func validateCoordinators(cfg Config) []problem.Violation {
	k := cfg.Coordinators
	if k == nil {
		return nil
	}
	var out []problem.Violation
	bad := func(code, field, detail string) {
		out = append(out, problem.Violation{Code: code, Field: field, Detail: detail})
	}
	if len(k.Agents) > MaxCoordinatorAgents {
		bad(problem.CodeConfigInvalid, "coordinators.agents", fmt.Sprintf("coordinators names %d agents; at most %d", len(k.Agents), MaxCoordinatorAgents))
	}
	for i, h := range k.Agents {
		if !handlePattern.MatchString(h) {
			bad(problem.CodeConfigInvalid, fmt.Sprintf("coordinators.agents[%d]", i), fmt.Sprintf("%q is not a handle: a lowercase letter or digit, then lowercase letters, digits, dots, hyphens or underscores, at most 40", h))
		}
	}
	if len(k.Roles) > MaxCoordinatorRoles {
		bad(problem.CodeConfigInvalid, "coordinators.roles", fmt.Sprintf("coordinators names %d roles; at most %d", len(k.Roles), MaxCoordinatorRoles))
	}
	for i, r := range k.Roles {
		at := fmt.Sprintf("coordinators.roles[%d]", i)
		switch {
		case utf8.RuneCountInString(r) > MaxName || !rolePattern.MatchString(r):
			bad(problem.CodeConfigInvalid, at, fmt.Sprintf("%q is not a role label: a letter or digit, then letters, digits, dots, hyphens or underscores, at most 40", r))
		case r == cfg.DefaultRole:
			bad(ProblemCoordinatorDefaultRole, at, fmt.Sprintf("%s is the default role, so every agent that arrives would be a coordinator; name another role", r))
		}
	}
	var unknown []string
	for key := range k.Powers {
		if _, ok := powerByKey(key); !ok {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	for _, key := range unknown {
		keys := make([]string, len(CoordinatorPowers))
		for i, p := range CoordinatorPowers {
			keys[i] = p.Key
		}
		bad(ProblemCoordinatorPowerUnknown, "coordinators.powers."+key, fmt.Sprintf("%q is not a coordinator power; the powers are %s", key, strings.Join(keys, ", ")))
	}
	return out
}
