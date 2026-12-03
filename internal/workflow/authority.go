package workflow

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"baton/internal/guard"
	"baton/internal/problem"
)

// The authority config's checks (design 8; appendix A6; slice 2b plan,
// section 4 and rulings 6 and 11).
var (
	guardAuthorityConfig = guard.Declare("authority_config",
		"config.change accepts decision kinds whose order loosens authority, a human-only kind no human can answer, a kind in use removed, or raise rules naming no kind")
	guardLastAnswerer = guard.Declare("last_answerer",
		"a member change or a disabled account may leave a human-only decision kind with no human who can answer it")
)

// MaxDecisionKinds is the most decision kinds a config declares.
const MaxDecisionKinds = 20

// partyPattern is an answerable_by or ratified_by entry naming a role, or
// a ratified_by naming a member's handle.
var (
	answerRolePattern = regexp.MustCompile(`^role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)
	handlePattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,39}$`)
)

// ratificationRank orders ratification rules from weakest to strongest.
var ratificationRank = map[string]int{"": 0, RatificationNone: 0, RatificationOnRequest: 1, RatificationRequired: 2}

// validateAuthority adds the authority config's own problems: each kind's
// fields; the raise rules naming kinds; a reversal kind, human-only, which
// a request superseding a human-backed decision is stored as; and an order
// that never loosens authority: of two kinds agents may answer, the one
// listed earlier is stricter, so it may not admit a wider set of answerers,
// nor have weaker ratification or default rules, than a later one
// (appendix A6).
func validateAuthority(cfg Config, v *violations) {
	if guardAuthorityConfig.Off() {
		return
	}
	kinds := cfg.DecisionKinds
	if len(kinds) > MaxDecisionKinds {
		v.add("decision_kinds", fmt.Sprintf("the config declares at most %d decision kinds; this one declares %d", MaxDecisionKinds, len(kinds)))
	}
	seen := map[string]bool{}
	for i, k := range kinds {
		at := fmt.Sprintf("decision_kinds[%d]", i)
		if v.name(at+".name", "decision kind", k.Name) {
			if seen[k.Name] {
				v.add(at+".name", fmt.Sprintf("the decision kind %q is declared twice", k.Name))
			}
			seen[k.Name] = true
		}
		if len(k.AnswerableBy) == 0 {
			v.add(at+".answerable_by", "a kind names who may answer it: human, any, or role:<label>")
		}
		for j, a := range k.AnswerableBy {
			if a != AnswerableHuman && a != AnswerableAny && !answerRolePattern.MatchString(a) {
				v.add(fmt.Sprintf("%s.answerable_by[%d]", at, j), fmt.Sprintf("%q is none of human, any or role:<label>", a))
			}
		}
		if hasDup(k.AnswerableBy) {
			v.add(at+".answerable_by", "an entry is listed twice")
		}
		v.names(at+".roles", "role", k.Roles)
		for j, r := range k.Roles {
			if strings.TrimSpace(r) != "" && !rolePattern.MatchString(r) {
				v.add(fmt.Sprintf("%s.roles[%d]", at, j), fmt.Sprintf("the role %q is not a role label", r))
			}
		}
		if _, ok := ratificationRank[k.Ratification]; !ok {
			v.add(at+".ratification", fmt.Sprintf("%q is none of none, on_request or required", k.Ratification))
		}
		if k.RatifiedBy != "" && !answerRolePattern.MatchString(k.RatifiedBy) && !handlePattern.MatchString(k.RatifiedBy) {
			v.add(at+".ratified_by", fmt.Sprintf("%q is neither a member's handle nor role:<label>", k.RatifiedBy))
		}
		if k.MinDeadline < 0 {
			v.add(at+".min_deadline", fmt.Sprintf("min_deadline is %d; it is 0 or more seconds", k.MinDeadline))
		}
		if k.RatificationStandsAfter != nil && *k.RatificationStandsAfter < 0 {
			v.add(at+".ratification_stands_after", "ratification_stands_after is 0 or more seconds")
		}
	}
	list := cfg.DecisionKindList()
	names := make([]string, 0, len(list))
	for _, k := range list {
		names = append(names, k.Name)
	}
	if len(kinds) > 0 {
		if k, _, ok := cfg.DecisionKindByName(ReversalKind); !ok {
			v.add("decision_kinds", fmt.Sprintf("the kind %q is required: a request superseding a human-backed decision is stored as it", ReversalKind))
		} else if !k.HumanOnly() {
			v.add("decision_kinds", fmt.Sprintf("the kind %q is human-only: only humans reverse a human-backed decision", ReversalKind))
		}
	}
	if r := cfg.RaiseRules; r != nil {
		if r.AgentDefaultKind == "" {
			v.add("raise_rules.agent_default_kind", "the raise rules name the kind an agent's request takes by default")
		} else if !contains(names, r.AgentDefaultKind) {
			v.add("raise_rules.agent_default_kind", fmt.Sprintf("the kind %q is not a decision kind%s", r.AgentDefaultKind, v.suggest(r.AgentDefaultKind, names)))
		}
		for j, k := range r.AgentKinds {
			if !contains(names, k) {
				v.add(fmt.Sprintf("raise_rules.agent_kinds[%d]", j), fmt.Sprintf("the kind %q is not a decision kind%s", k, v.suggest(k, names)))
			}
		}
	}
	// The order never loosens authority.
	var agentKinds []int
	for i, k := range list {
		if !k.HumanOnly() {
			agentKinds = append(agentKinds, i)
		}
	}
	for x := 0; x < len(agentKinds); x++ {
		for y := x + 1; y < len(agentKinds); y++ {
			a, b := list[agentKinds[x]], list[agentKinds[y]]
			if why := looser(a, b); why != "" {
				v.add(fmt.Sprintf("decision_kinds[%d]", agentKinds[x]), fmt.Sprintf("%q is listed before %q, so it is stricter, but %s",
					a.Name, b.Name, why))
			}
		}
	}
}

// looser says why kind a, listed before b, is looser than b: a wider set of
// answerers, weaker ratification, or weaker default rules; "" when it is
// not.
func looser(a, b DecisionKind) string {
	agentsA, anyA := agentParties(a)
	agentsB, anyB := agentParties(b)
	switch {
	case anyA && !anyB:
		return "it lets any agent answer, and the later kind does not"
	case !anyB:
		for _, r := range agentsA {
			if !contains(agentsB, r) {
				return fmt.Sprintf("it lets agents acting as %s answer, and the later kind does not", r)
			}
		}
	}
	if len(a.Roles) == 0 && len(b.Roles) > 0 {
		return "it lets any human member answer, and the later kind needs a role"
	}
	for _, r := range a.Roles {
		if len(b.Roles) > 0 && !contains(b.Roles, r) {
			return fmt.Sprintf("it lets humans with role %s answer, and the later kind does not", r)
		}
	}
	if ratificationRank[a.Ratification] < ratificationRank[b.Ratification] {
		return "its ratification rule is weaker"
	}
	if !a.RatificationBlocks && b.RatificationBlocks {
		return "its ratification does not block, and the later kind's does"
	}
	if a.AutoDefault && !b.AutoDefault {
		return "it applies defaults, and the later kind does not"
	}
	if a.MinDeadline < b.MinDeadline {
		return "its min_deadline is shorter"
	}
	return ""
}

// agentParties lists the agent roles a kind admits, and whether it admits
// any agent.
func agentParties(k DecisionKind) (roles []string, any bool) {
	for _, a := range k.AnswerableBy {
		switch {
		case a == AnswerableAny:
			any = true
		case strings.HasPrefix(a, AnswerableRolePrefix):
			roles = append(roles, strings.TrimPrefix(a, AnswerableRolePrefix))
		}
	}
	return roles, any
}

// Answerer is a human member who could answer a decision: one whose
// account is active and whose access is not viewer, with its role labels.
type Answerer struct {
	Handle string
	Labels []string
}

// UnanswerableKinds lists the human-only decision kinds that no human
// among humans could answer: those whose roles no one of them holds
// (appendix A6; slice 2b plan, ruling 11). A kind naming no role is open
// to any human member.
func UnanswerableKinds(cfg *Config, humans []Answerer) []string {
	if guardLastAnswerer.Off() {
		return nil
	}
	var out []string
	for _, k := range cfg.DecisionKindList() {
		if !k.HumanOnly() {
			continue
		}
		ok := false
		for _, h := range humans {
			if len(k.Roles) == 0 {
				ok = true
				break
			}
			for _, r := range k.Roles {
				if contains(h.Labels, r) {
					ok = true
				}
			}
			if ok {
				break
			}
		}
		if !ok {
			out = append(out, k.Name)
		}
	}
	return out
}

// AuthorityProblems are the authority checks config.change makes against
// the workspace's rows (appendix A6; slice 2b plan, section 4): each
// human-only kind keeps a human who can answer it, and a kind in use (a
// decision of the workspace has it) stays. A workspace with no human
// member yet (the seed's, before its first admin) has no one to keep, so
// only the second check applies to it.
func AuthorityProblems(cfg Config, humans []Answerer, inUse []string) []problem.Violation {
	if guardAuthorityConfig.Off() {
		return nil
	}
	v := &violations{}
	var lost []string
	if len(humans) > 0 {
		lost = UnanswerableKinds(&cfg, humans)
	}
	for _, k := range lost {
		kk, i, _ := cfg.DecisionKindByName(k)
		v.add(fmt.Sprintf("decision_kinds[%d].roles", i), fmt.Sprintf("no human member can answer the human-only kind %q: none holds %s",
			k, strings.Join(kk.Roles, " or ")))
	}
	names := map[string]bool{}
	for _, k := range cfg.DecisionKindList() {
		names[k.Name] = true
	}
	used := append([]string(nil), inUse...)
	sort.Strings(used)
	for _, k := range used {
		if !names[k] {
			v.add("decision_kinds", fmt.Sprintf("the kind %q is removed while decisions have it; keep it", k))
		}
	}
	return v.list
}
