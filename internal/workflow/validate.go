package workflow

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"baton/internal/problem"
)

// MaxName is the limit, in characters, on every name a config declares:
// states, fields, types, priorities, labels, roles and table columns
// (appendix C1). Names are otherwise free text: Baton never restricts them.
const MaxName = 40

// FieldTypes lists the field types.
var FieldTypes = []string{FieldText, FieldRevision, FieldTable, FieldEnum, FieldURL, FieldReference}

// SummaryFields are the summary's fields (design 7, appendix E2) that a
// state may require as "summary.<name>".
var SummaryFields = []string{"goal", "status", "status_confidence", "status_evidence", "next_step", "notes"}

// rolePattern is what a role label looks like (member.add's roles): an
// allowed_roles entry outside it could never be held.
var rolePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

// WaitKinds are the kinds of wait (appendix A5) a no_open_waits guard may
// name.
var WaitKinds = []string{"ticket", "decision", "question", "approval", "actor", "role", "external"}

// TicketAttributes are the ticket attributes human_only_fields may name
// besides the fields the config defines (appendix E4: priority after
// creation).
var TicketAttributes = []string{"title", "type", "priority", "labels", "assignees"}

// WritableByHuman is the only value writable_by takes.
const WritableByHuman = "human"

// MaxSeverities is the most finding severities a config declares.
const MaxSeverities = 20

// MaxTableColumns is the most columns a table field may define.
const MaxTableColumns = 20

// MaxAllowedRoles is the most role labels an edge's allowed_roles may name:
// as many as a member may hold (appendix C1), so that a role_not_held
// refusal is bounded (finding budgets-02).
const MaxAllowedRoles = 20

// Validate checks a config and returns every problem at once (422
// config_invalid), each naming the part of the config at fault with a path
// such as "workflow.states[2].category". It checks that:
//   - names (states, fields, types, priorities, labels, table columns, enum
//     values and roles) are not blank, are unique, and are at most 40
//     characters; arc_type, when set, is checked as a type's name is,
//     and names none of the types (arc_type_taken); design_type, when
//     set, is checked as a type's name is;
//   - categories are known;
//   - every edge references existing states, and no move is defined twice;
//   - every guard names known kinds (wait kinds for no_open_waits), and
//     allowed_roles names at most 20 role labels a member can hold;
//   - every required field is defined, or is a summary field;
//   - the initial state exists;
//   - human-only fields are defined fields or ticket attributes;
//   - field definitions are complete for their type;
//   - board columns name existing states, with WIP limits not below zero;
//   - at least one type and one priority are declared;
//   - severities are names, at most 20, and every no_open finding severity
//     is one of them (or of the defaults when the config names none);
//     grants name role labels (slice 2a plan, ruling 9);
//   - no_open.items is true, false or "unverified" (F2), and a state that
//     awaits a human has a human-only edge out to a state neither done nor
//     closed (422 approval_no_exit, P-06);
//   - only the arc workflow's states set approvers (approvers_arc_only),
//     and the arc workflow, when set, passes these same checks, each
//     problem named under arc_workflow.
func Validate(cfg Config) []problem.Violation {
	v := &violations{list: append(approversArcOnly(cfg), validateCoordinators(cfg)...)}
	states := map[string]bool{}
	stateList, fieldList := stateNames(cfg), fieldNames(cfg)
	if n := utf8.RuneCountInString(cfg.AgentRules); n > AgentRulesMax {
		v.add("agent_rules", fmt.Sprintf("the agent rules run to %d characters; at most %d", n, AgentRulesMax))
	}
	if r := cfg.DefaultRole; r != "" && !rolePattern.MatchString(r) {
		v.add("default_role", fmt.Sprintf("the default role %q is not a role label: a letter or digit, then letters, digits, dots, hyphens or underscores, at most 40", r))
	}
	if s := cfg.Similar; s != nil {
		if s.HumanCreate != "" && s.HumanCreate != "panel" && s.HumanCreate != "off" {
			v.add("similar.human_create", fmt.Sprintf("similar.human_create %q is not panel or off", s.HumanCreate))
		}
		// A threshold left out (0) reads as its default; a negative one is
		// checked as sent.
		set := cfg.SimilarSettings()
		if s.Strong < 0 {
			set.Strong = s.Strong
		}
		if s.Possible < 0 {
			set.Possible = s.Possible
		}
		if set.Strong > 100 || set.Possible < 1 || set.Possible >= set.Strong {
			v.add("similar", fmt.Sprintf("similar's thresholds are possible %d and strong %d; possible is at least 1, below strong, and strong at most 100", set.Possible, set.Strong))
		}
	}
	if a := cfg.Assign; a != nil && a.UnsureTo != "" && a.UnsureTo != "none" &&
		!(strings.HasPrefix(a.UnsureTo, "role:") && rolePattern.MatchString(strings.TrimPrefix(a.UnsureTo, "role:"))) {
		v.add("assign.unsure_to", fmt.Sprintf("assign.unsure_to %q is not role:<label> or none", a.UnsureTo))
	}
	if p := cfg.Pickup; p != nil {
		for _, f := range []struct {
			name     string
			v, upper int64
		}{{"question_s", p.QuestionS, 604800}, {"review_s", p.ReviewS, 604800}, {"assigned_s", p.AssignedS, 604800}, {"take_max_s", p.TakeMaxS, 86400}} {
			if f.v != 0 && (f.v < 300 || f.v > f.upper) {
				v.add("pickup."+f.name, fmt.Sprintf("pickup.%s is %d; it is from 300 to %d seconds", f.name, f.v, f.upper))
			}
		}
	}
	validateApproveByReview(cfg, v)
	validateFlow(cfg, v)
	if cfg.AgentChecks != "" && cfg.AgentChecks != "warn" && cfg.AgentChecks != "refuse" {
		v.add("agent_checks", fmt.Sprintf("agent_checks %q is not warn or refuse", cfg.AgentChecks))
	}

	if len(cfg.Workflow.States) == 0 {
		v.add("workflow.states", "the workflow declares no states")
	}
	for i, s := range cfg.Workflow.States {
		at := fmt.Sprintf("workflow.states[%d]", i)
		if v.name(at+".name", "state", s.Name) {
			if states[s.Name] {
				v.add(at+".name", fmt.Sprintf("the state %q is declared twice", s.Name))
			}
			states[s.Name] = true
		}
		if !contains(Categories, s.Category) {
			v.add(at+".category", fmt.Sprintf("the category %q is not one of %s", s.Category, strings.Join(Categories, ", ")))
		}
		seen := map[string]bool{}
		for j, rf := range s.RequiredFields {
			rat := fmt.Sprintf("%s.required_fields[%d]", at, j)
			switch {
			case seen[rf]:
				v.add(rat, fmt.Sprintf("the required field %q is listed twice", rf))
			case IsSummaryField(rf):
				name := strings.TrimPrefix(rf, SummaryPrefix)
				if !contains(SummaryFields, name) {
					v.add(rat, fmt.Sprintf("the summary has no field %q; it has %s", name, strings.Join(SummaryFields, ", ")))
				}
			default:
				if _, ok := cfg.Fields[rf]; !ok {
					v.add(rat, fmt.Sprintf("the required field %q is not defined in fields%s", rf, v.suggest(rf, fieldList)))
				}
			}
			seen[rf] = true
		}
		v.oneOf(cfg, at, s.RequiredOneOf, fieldList)
	}

	if cfg.Workflow.Initial == "" {
		v.add("workflow.initial", "the initial state is not named")
	} else if !states[cfg.Workflow.Initial] {
		v.add("workflow.initial", fmt.Sprintf("the initial state %q is not a state%s", cfg.Workflow.Initial, v.suggest(cfg.Workflow.Initial, stateList)))
	}
	// The editor's limits (slice 2d plan, section 3; ruling 11).
	if n := len(cfg.Workflow.States); n > MaxStates {
		v.add("workflow.states", fmt.Sprintf("the workflow has %d states; at most %d", n, MaxStates))
	}
	if n := len(moves(cfg)); n > MaxMoves {
		v.add("workflow.transitions", fmt.Sprintf("the workflow has %d moves (from and to pairs); at most %d", n, MaxMoves))
	}
	for _, s := range cfg.Workflow.States {
		if utf8.RuneCountInString(s.Label) > MaxStateLabel {
			v.add("workflow.states."+s.Name+".label", fmt.Sprintf("the label is over %d characters", MaxStateLabel))
		}
		if utf8.RuneCountInString(s.Description) > MaxStateDescription {
			v.add("workflow.states."+s.Name+".description", fmt.Sprintf("the description is over %d characters", MaxStateDescription))
		}
	}

	moves := map[[2]string]int{}
	for i, t := range cfg.Workflow.Transitions {
		at := fmt.Sprintf("workflow.transitions[%d]", i)
		if len(t.From) == 0 {
			v.add(at+".from", "the edge starts from no state")
		}
		for j, from := range t.From {
			if !states[from] {
				v.add(fmt.Sprintf("%s.from[%d]", at, j), fmt.Sprintf("the state %q is not a state%s", from, v.suggest(from, stateList)))
				continue
			}
			key := [2]string{from, t.To}
			if first, dup := moves[key]; dup {
				v.add(fmt.Sprintf("%s.from[%d]", at, j), fmt.Sprintf("the move from %s to %s is already defined by workflow.transitions[%d]", from, t.To, first))
			} else {
				moves[key] = i
			}
		}
		if !states[t.To] {
			v.add(at+".to", fmt.Sprintf("the state %q is not a state%s", t.To, v.suggest(t.To, stateList)))
		}
		if utf8.RuneCountInString(t.Label) > MaxName {
			v.add(at+".label", fmt.Sprintf("the label is over %d characters", MaxName))
		}
		g := t.Guards
		v.names(at+".guards.allowed_roles", "role", g.AllowedRoles)
		if len(g.AllowedRoles) > MaxAllowedRoles && !guardAllowedRolesLimit.Off() {
			v.add(at+".guards.allowed_roles", fmt.Sprintf("an edge allows at most %d roles, as many as a member may hold; this one names %d",
				MaxAllowedRoles, len(g.AllowedRoles)))
		}
		for j, r := range g.AllowedRoles {
			if strings.TrimSpace(r) != "" && utf8.RuneCountInString(r) <= MaxName && !rolePattern.MatchString(r) {
				v.add(fmt.Sprintf("%s.guards.allowed_roles[%d]", at, j),
					fmt.Sprintf("the role %q is not a role label: letters, digits, \".\", \"_\" and \"-\", starting with a letter or digit", r))
			}
		}
		for j, k := range g.NoOpenWaits {
			if !contains(WaitKinds, k) {
				v.add(fmt.Sprintf("%s.guards.no_open_waits[%d]", at, j), fmt.Sprintf("the wait kind %q is not one of %s", k, strings.Join(WaitKinds, ", ")))
			}
		}
		if hasDup(g.NoOpenWaits) {
			v.add(at+".guards.no_open_waits", "a wait kind is listed twice")
		}
		switch x := g.ReviewByOther.(type) {
		case nil, bool:
		case string:
			if x != ReviewBySession {
				v.add(at+".guards.review_by_other", fmt.Sprintf("review_by_other is true, false or %q, not %q", ReviewBySession, x))
			}
		default:
			v.add(at+".guards.review_by_other", fmt.Sprintf("review_by_other is true, false or %q", ReviewBySession))
		}
		if g.NoOpen != nil {
			v.names(at+".guards.no_open.findings", "finding severity", g.NoOpen.Findings)
			switch x := g.NoOpen.Items.(type) {
			case nil, bool:
			case string:
				if x != NoOpenItemsUnverified {
					v.add(at+".guards.no_open.items", fmt.Sprintf("items is true, false or %q, not %q", NoOpenItemsUnverified, x))
				}
			default:
				v.add(at+".guards.no_open.items", fmt.Sprintf("items is true, false or %q", NoOpenItemsUnverified))
			}
		}
	}

	for _, name := range fieldList {
		f := cfg.Fields[name]
		at := "fields." + name
		v.name(at, "field", name)
		if strings.HasPrefix(name, SummaryPrefix) {
			v.add(at, fmt.Sprintf("a field name may not start with %q, which names summary fields", SummaryPrefix))
		}
		if name == FieldNoGos || name == FieldFromItem || name == FieldPictures {
			v.add(at, fmt.Sprintf("%q is the server's own field; give the field another name", name))
		}
		if !contains(FieldTypes, f.Type) {
			v.add(at+".type", fmt.Sprintf("the type %q is not one of %s", f.Type, strings.Join(FieldTypes, ", ")))
		}
		switch {
		case f.Type == FieldTable:
			if len(f.Columns) == 0 {
				v.add(at+".columns", "a table defines no columns")
			}
			if len(f.Columns) > MaxTableColumns {
				v.add(at+".columns", fmt.Sprintf("a table defines at most %d columns", MaxTableColumns))
			}
			v.names(at+".columns", "column", f.Columns)
		case len(f.Columns) > 0:
			v.add(at+".columns", "only a table field has columns")
		}
		switch {
		case f.Type == FieldEnum:
			if len(f.Values) == 0 {
				v.add(at+".values", "an enum defines no values")
			}
			v.names(at+".values", "value", f.Values)
		case len(f.Values) > 0:
			v.add(at+".values", "only an enum field has values")
		}
		switch {
		case f.Max < 0 || f.Max > MaxTextField:
			v.add(at+".max", fmt.Sprintf("max is %d; it is 1 to %d, or left out for %d", f.Max, MaxTextField, DefaultTextMax))
		case f.Max > 0 && f.Type != FieldText:
			v.add(at+".max", "only a text field has max")
		}
		if f.WritableBy != "" && f.WritableBy != WritableByHuman {
			v.add(at+".writable_by", fmt.Sprintf("writable_by is %q; it is \"human\" or left out", f.WritableBy))
		}
	}

	if len(cfg.Types) == 0 {
		v.add("types", "the config declares no ticket types")
	}
	v.names("types", "type", cfg.Types)
	if cfg.ArcTypeName != "" && v.name("arc_type", "type", cfg.ArcTypeName) && contains(cfg.Types, cfg.ArcTypeName) {
		v.list = append(v.list, problem.Violation{Code: ProblemArcTypeTaken, Field: "arc_type",
			Detail: fmt.Sprintf("the arc type's name %q is one of types; the arc type is a type of its own, so name it as none of types is named, such as the first free of %q, %q and so on", cfg.ArcTypeName, cfg.ArcTypeName+"-2", cfg.ArcTypeName+"-3")})
	}
	if cfg.DesignTypeName != "" {
		v.name("design_type", "type", cfg.DesignTypeName)
	}
	if len(cfg.Priorities) == 0 {
		v.add("priorities", "the config declares no priorities")
	}
	v.names("priorities", "priority", cfg.Priorities)
	v.names("labels", "label", cfg.Labels)

	for i, h := range cfg.HumanOnlyFields {
		if _, ok := cfg.Fields[h]; !ok && !contains(TicketAttributes, h) {
			v.add(fmt.Sprintf("human_only_fields[%d]", i), fmt.Sprintf("%q is neither a defined field nor one of %s", h, strings.Join(TicketAttributes, ", ")))
		}
	}
	if hasDup(cfg.HumanOnlyFields) {
		v.add("human_only_fields", "a field is listed twice")
	}

	// Slice 2a (ruling 9): severities, most severe first, which no_open's
	// findings name; grants name role labels.
	v.names("severities", "severity", cfg.Severities)
	if len(cfg.Severities) > MaxSeverities {
		v.add("severities", fmt.Sprintf("the config declares at most %d severities; this one declares %d", MaxSeverities, len(cfg.Severities)))
	}
	sevs := cfg.SeverityList()
	for i, t := range cfg.Workflow.Transitions {
		if t.Guards.NoOpen == nil {
			continue
		}
		for j, sev := range t.Guards.NoOpen.Findings {
			if strings.TrimSpace(sev) != "" && !contains(sevs, sev) {
				v.add(fmt.Sprintf("workflow.transitions[%d].guards.no_open.findings[%d]", i, j),
					fmt.Sprintf("the severity %q is not one of the config's severities, %s%s", sev, strings.Join(sevs, ", "), v.suggest(sev, sevs)))
			}
		}
	}
	if cfg.Grants != nil {
		v.names("grants.finding_decline", "role", cfg.Grants.FindingDecline)
		if len(cfg.Grants.FindingDecline) > MaxAllowedRoles {
			v.add("grants.finding_decline", fmt.Sprintf("a grant names at most %d roles", MaxAllowedRoles))
		}
		for j, r := range cfg.Grants.FindingDecline {
			if strings.TrimSpace(r) != "" && utf8.RuneCountInString(r) <= MaxName && !rolePattern.MatchString(r) {
				v.add(fmt.Sprintf("grants.finding_decline[%d]", j),
					fmt.Sprintf("the role %q is not a role label: letters, digits, \".\", \"_\" and \"-\", starting with a letter or digit", r))
			}
		}
	}

	cols := make([]string, 0, len(cfg.Columns))
	for name := range cfg.Columns {
		cols = append(cols, name)
	}
	sort.Strings(cols)
	for _, name := range cols {
		if !states[name] {
			v.add("columns."+name, fmt.Sprintf("the column %q is not a state%s", name, v.suggest(name, stateList)))
		}
		if w := cfg.Columns[name].WIP; w < 0 {
			v.add("columns."+name+".wip", fmt.Sprintf("the WIP limit is %d; it is 0 (none) or more", w))
		}
	}

	// Slice 2b (design 8; appendix A6): the decision kinds, raise rules
	// and the order of authority.
	validateAuthority(cfg, v)
	// Slice 2c (P-06): a state that awaits a human has a human-only edge
	// out that approves.
	approvalNoExit(cfg, v)
	return append(v.list, arcWorkflowProblems(cfg)...)
}

// MaxSuggestions bounds the "did you mean" searches one Validate makes.
// Each compares a name with every candidate, so a search for every unknown
// name would make a large config's validation quadratic: measured on
// 2026-10-10, 47 s for a 591 KB config with 4,000 states and 4,000 unknown
// references. config.change validates under the workspace lock, which on
// SQLite also stops every other write. Past the bound, unknown names are
// still reported, without a suggestion.
const MaxSuggestions = 20

type violations struct {
	list []problem.Violation
	// suggested counts the "did you mean" searches made.
	suggested int
}

// suggest returns `; did you mean "x"?` for an unknown name, while fewer
// than MaxSuggestions searches have been made; "" after that.
func (v *violations) suggest(s string, among []string) string {
	if v.suggested >= MaxSuggestions && !guardValidateBounded.Off() {
		return ""
	}
	v.suggested++
	return didYouMean(s, among)
}

func (v *violations) add(field, detail string) {
	v.list = append(v.list, problem.Violation{Code: problem.CodeConfigInvalid, Field: field, Detail: detail})
}

// oneOf checks a state's required_one_of (R208): at most MaxOneOfSets sets,
// each of 1 to MaxOneOfFields ticket fields the config defines, none listed
// twice in a set or in two sets.
func (v *violations) oneOf(cfg Config, at string, sets [][]string, fieldList []string) {
	if guardOneOfValid.Off() {
		return
	}
	if len(sets) > MaxOneOfSets {
		v.add(at+".required_one_of", fmt.Sprintf("required_one_of has %d sets; at most %d", len(sets), MaxOneOfSets))
	}
	first := map[string]int{} // each field's first set
	for i, set := range sets {
		sat := fmt.Sprintf("%s.required_one_of[%d]", at, i)
		switch {
		case len(set) == 0:
			v.add(sat, "a set names no field; name 1 to 4 fields, or remove the set")
			continue
		case len(set) > MaxOneOfFields:
			v.add(sat, fmt.Sprintf("a set names %d fields; at most %d", len(set), MaxOneOfFields))
		}
		seen := map[string]bool{}
		for j, f := range set {
			fat := fmt.Sprintf("%s[%d]", sat, j)
			k, other := first[f]
			switch {
			case seen[f]:
				v.add(fat, fmt.Sprintf("the field %q is listed twice in the set", f))
			case other:
				v.add(fat, fmt.Sprintf("the field %q is in both required_one_of[%d] and required_one_of[%d]; name each field in one set only", f, k, i))
			case IsSummaryField(f):
				v.add(fat, fmt.Sprintf("%q is a summary field; a set names ticket fields, and required_fields names summary fields", f))
			default:
				if _, ok := cfg.Fields[f]; !ok {
					v.add(fat, fmt.Sprintf("the field %q is not defined in fields%s", f, v.suggest(f, fieldList)))
				}
			}
			seen[f] = true
			if !other {
				first[f] = i
			}
		}
	}
}

// name checks one name: not blank and at most MaxName characters. It
// reports whether the name is usable.
func (v *violations) name(field, what, s string) bool {
	switch {
	case strings.TrimSpace(s) == "":
		v.add(field, "a "+what+" name is blank")
		return false
	case utf8.RuneCountInString(s) > MaxName:
		v.add(field, fmt.Sprintf("the %s name %q is over %d characters", what, s, MaxName))
		return false
	}
	return true
}

// names checks a list of names, each as name does, and that none repeats.
func (v *violations) names(field, what string, list []string) {
	seen := map[string]bool{}
	for i, s := range list {
		at := fmt.Sprintf("%s[%d]", field, i)
		if !v.name(at, what, s) {
			continue
		}
		if seen[s] {
			v.add(at, fmt.Sprintf("the %s %q is listed twice", what, s))
		}
		seen[s] = true
	}
}

func hasDup(list []string) bool {
	seen := map[string]bool{}
	for _, s := range list {
		if seen[s] {
			return true
		}
		seen[s] = true
	}
	return false
}

func stateNames(cfg Config) []string {
	out := make([]string, 0, len(cfg.Workflow.States))
	for _, s := range cfg.Workflow.States {
		out = append(out, s.Name)
	}
	return out
}

func fieldNames(cfg Config) []string {
	out := make([]string, 0, len(cfg.Fields))
	for n := range cfg.Fields {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Normalise returns cfg with its lists and maps present though empty, so
// that its canonical JSON never holds null where a list or an object is
// expected.
func Normalise(cfg Config) Config {
	if cfg.Workflow.States == nil {
		cfg.Workflow.States = []State{}
	}
	if cfg.Workflow.Transitions == nil {
		cfg.Workflow.Transitions = []Transition{}
	}
	for i := range cfg.Workflow.Transitions {
		if cfg.Workflow.Transitions[i].From == nil {
			cfg.Workflow.Transitions[i].From = []string{}
		}
	}
	if cfg.Fields == nil {
		cfg.Fields = map[string]Field{}
	}
	if cfg.Types == nil {
		cfg.Types = []string{}
	}
	if cfg.Priorities == nil {
		cfg.Priorities = []string{}
	}
	if cfg.Labels == nil {
		cfg.Labels = []string{}
	}
	// Slice 2a's fields (ruling 9): a config that predates them reads with
	// their defaults, so every workspace has them from the upgrade on
	// (ruling R36), and the next config change stores them.
	if len(cfg.Severities) == 0 && !guardConfigDefaults.Off() {
		cfg.Severities = append([]string(nil), DefaultSeverities...)
	}
	if cfg.Grants == nil && !guardConfigDefaults.Off() {
		cfg.Grants = &Grants{}
	}
	// Slice 2b's (ruling R36): the seed authority, so config.get shows
	// what a workspace whose config predates slice 2b reads, and the next
	// config change stores it.
	if len(cfg.DecisionKinds) == 0 && !guardAuthorityDefaults.Off() {
		cfg.DecisionKinds = SeedDecisionKinds()
	}
	// A kind's goes_to keeps each name once (R407), in a copy of the kinds,
	// so the caller's are left as sent.
	for i, k := range cfg.DecisionKinds {
		if once := keptOnce(k.GoesTo); len(once) < len(k.GoesTo) {
			kinds := append([]DecisionKind(nil), cfg.DecisionKinds...)
			kinds[i].GoesTo = once
			cfg.DecisionKinds = kinds
		}
		if once := keptOnce(k.WeighsIn); len(once) < len(k.WeighsIn) {
			kinds := append([]DecisionKind(nil), cfg.DecisionKinds...)
			kinds[i].WeighsIn = once
			cfg.DecisionKinds = kinds
		}
	}
	if cfg.RaiseRules == nil && !guardAuthorityDefaults.Off() {
		r := SeedRaiseRules()
		cfg.RaiseRules = &r
	}
	if cfg.AnswersNeedWeb == nil && !guardAuthorityDefaults.Off() {
		on := true
		cfg.AnswersNeedWeb = &on
	}
	return cfg
}

// keptOnce is names with each kept once, in its first place.
func keptOnce(names []string) []string {
	var out []string
	for _, n := range names {
		if !contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}
