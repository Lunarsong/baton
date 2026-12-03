package workflow

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"baton/internal/problem"
)

// TestValidateFindsEveryProblem: Validate reports every problem in a config
// at once, each naming the part at fault, for each rule plan section 5
// lists: names unique and at most 40 characters, categories known, edges
// referencing existing states, guard kinds known, required fields defined
// or in the summary namespace, the initial state existing, human-only
// fields defined. (The API test TestConfigInvalidReportsEveryProblem, in
// internal/workspace, sends such a config through config.change.)
func TestValidateFindsEveryProblem(t *testing.T) {
	long := strings.Repeat("x", 41)
	cfg := Basic()
	cfg.Workflow.Initial = "triage"                                                                      // the initial state exists
	cfg.Workflow.States[1].Category = "someday"                                                          // categories are known
	cfg.Workflow.States = append(cfg.Workflow.States, State{Name: "backlog", Category: CategoryBacklog}) // names are unique
	cfg.Workflow.States[3].RequiredFields = []string{"head_revison"}                                     // required fields are defined
	cfg.Workflow.States[4].RequiredFields = []string{"summary.mood"}                                     // or are summary fields
	cfg.Workflow.Transitions[0].To = "redy"                                                              // edges reference existing states
	cfg.Workflow.Transitions[1].From = []string{"ready", "doing"}                                        // both ends
	cfg.Workflow.Transitions[1].Guards.NoOpenWaits = []string{"approvals"}                               // guard kinds are known
	cfg.Workflow.Transitions[3].Guards.AllowedRoles = []string{"code reviewer"}
	cfg.Fields[long] = Field{Type: FieldText}                  // at most 40 characters
	cfg.Fields["build_url"] = Field{Type: "link"}              // field types are known
	cfg.Fields["outcome"] = Field{Type: FieldEnum}             // an enum lists values
	cfg.Types = []string{"task", "bug", "task"}                // types are unique
	cfg.Priorities = []string{}                                // at least one priority
	cfg.Labels = []string{"checkout", ""}                      // labels are not blank
	cfg.HumanOnlyFields = []string{"priority", "approver_sig"} // human-only fields are defined
	cfg.Columns = map[string]Column{"review": {WIP: -1}}       // columns are states

	got := Validate(cfg)
	want := map[string]string{
		"workflow.states[1].category":                     `the category "someday" is not one of backlog, ready, active, review, done, closed`,
		"workflow.states[9].name":                         `the state "backlog" is declared twice`,
		"workflow.states[3].required_fields[0]":           `the required field "head_revison" is not defined in fields; did you mean "head_revision"?`,
		"workflow.states[4].required_fields[0]":           `the summary has no field "mood"; it has goal, status, status_confidence, status_evidence, next_step, notes`,
		"workflow.initial":                                `the initial state "triage" is not a state`,
		"workflow.transitions[0].to":                      `the state "redy" is not a state; did you mean "ready"?`,
		"workflow.transitions[1].from[1]":                 `the state "doing" is not a state; did you mean "done"?`,
		"workflow.transitions[1].guards.no_open_waits[0]": `the wait kind "approvals" is not one of ticket, decision, question, approval, actor, role, external`,
		"workflow.transitions[3].guards.allowed_roles[0]": `the role "code reviewer" is not a role label: letters, digits, ".", "_" and "-", starting with a letter or digit`,
		"fields." + long:                                  `the field name "` + long + `" is over 40 characters`,
		"fields.build_url.type":                           `the type "link" is not one of text, revision, table, enum, url, reference`,
		"fields.outcome.values":                           "an enum defines no values",
		"types[2]":                                        `the type "task" is listed twice`,
		"priorities":                                      "the config declares no priorities",
		"labels[1]":                                       "a label name is blank",
		"human_only_fields[1]":                            `"approver_sig" is neither a defined field nor one of title, type, priority, labels, assignees`,
		"columns.review":                                  `the column "review" is not a state`,
		"columns.review.wip":                              "the WIP limit is -1; it is 0 (none) or more",
	}
	seen := map[string]bool{}
	for _, v := range got {
		if v.Code != problem.CodeConfigInvalid {
			t.Errorf("%s: code %q", v.Field, v.Code)
		}
		seen[v.Field] = true
		w, ok := want[v.Field]
		if !ok {
			t.Errorf("unexpected violation %s: %s", v.Field, v.Detail)
			continue
		}
		if v.Detail != w {
			t.Errorf("%s:\n got %s\nwant %s", v.Field, v.Detail, w)
		}
	}
	var missed []string
	for f := range want {
		if !seen[f] {
			missed = append(missed, f)
		}
	}
	sort.Strings(missed)
	if len(missed) > 0 {
		t.Errorf("not reported: %v", missed)
	}
	if len(got) != len(want) {
		t.Errorf("%d violations, want %d", len(got), len(want))
	}
}

// TestValidateMoreRules covers the rules beyond plan section 5's list that
// keep a config usable: a move defined twice, a field definition that does
// not fit its type, a blank or empty workflow.
func TestValidateMoreRules(t *testing.T) {
	cfg := Basic()
	cfg.Workflow.Transitions = append(cfg.Workflow.Transitions, Transition{From: []string{"backlog"}, To: "ready", Label: strings.Repeat("y", 41)})
	cfg.Fields["notes_url"] = Field{Type: FieldURL, Max: 10, Columns: []string{"a"}, Values: []string{"b"}, WritableBy: "admin"}
	cfg.Fields["checks"] = Field{Type: FieldTable}
	cfg.Fields["summary.goal"] = Field{Type: FieldText}
	cfg.Fields["long_text"] = Field{Type: FieldText, Max: MaxTextField + 1}
	got := map[string]string{}
	for _, v := range Validate(cfg) {
		got[v.Field] = v.Detail
	}
	for field, detail := range map[string]string{
		"workflow.transitions[14].from[0]": "the move from backlog to ready is already defined by workflow.transitions[0]",
		"workflow.transitions[14].label":   "the label is over 40 characters",
		"fields.notes_url.columns":         "only a table field has columns",
		"fields.notes_url.values":          "only an enum field has values",
		"fields.notes_url.max":             "only a text field has max",
		"fields.notes_url.writable_by":     `writable_by is "admin"; it is "human" or left out`,
		"fields.checks.columns":            "a table defines no columns",
		"fields.summary.goal":              `a field name may not start with "summary.", which names summary fields`,
		"fields.long_text.max":             "max is 16385; it is 1 to 16384, or left out for 4000",
	} {
		if got[field] != detail {
			t.Errorf("%s: got %q, want %q", field, got[field], detail)
		}
	}
	if len(got) != 9 {
		t.Errorf("%d violations, want 9: %v", len(got), got)
	}

	empty := Validate(Config{})
	fields := []string{}
	for _, v := range empty {
		fields = append(fields, v.Field)
	}
	if !reflect.DeepEqual(fields, []string{"workflow.states", "workflow.initial", "types", "priorities"}) {
		t.Errorf("an empty config: %v", fields)
	}
}

// TestSimilarThresholds: Validate refuses a similar block whose possible
// is not at least 1 and below strong, or whose strong is over 100, a
// negative strong or possible among them (R424); a threshold left out
// reads as its default, 70 strong and 40 possible.
func TestSimilarThresholds(t *testing.T) {
	refused := func(possible, strong int) string {
		return fmt.Sprintf("similar's thresholds are possible %d and strong %d; possible is at least 1, below strong, and strong at most 100", possible, strong)
	}
	for _, c := range []struct {
		similar Similar
		want    string
	}{
		{Similar{}, ""},
		{Similar{Strong: 80, Possible: 50}, ""},
		{Similar{Possible: 69}, ""},
		{Similar{Strong: -5}, refused(40, -5)},
		{Similar{Possible: -1}, refused(-1, 70)},
		{Similar{Strong: -80, Possible: -90}, refused(-90, -80)},
		{Similar{Strong: 101}, refused(40, 101)},
		{Similar{Possible: 70}, refused(70, 70)},
	} {
		cfg := Basic()
		s := c.similar
		cfg.Similar = &s
		got := ""
		for _, v := range Validate(cfg) {
			if v.Field == "similar" {
				got = v.Detail
			}
		}
		if got != c.want {
			t.Errorf("%+v: got %q, want %q", c.similar, got, c.want)
		}
	}
}

// TestNamesAreFreeText: within the 40-character limit, names are free text
// in any script; Baton never restricts them.
func TestNamesAreFreeText(t *testing.T) {
	cfg := Basic()
	cfg.Labels = []string{"checkout flow", "Rückgabe", "支払い", "docs/api"}
	cfg.Types = append(cfg.Types, "design brief")
	cfg.Workflow.States[0].Name = "Ideen & Wünsche"
	for i := range cfg.Workflow.Transitions {
		for j, f := range cfg.Workflow.Transitions[i].From {
			if f == "backlog" {
				cfg.Workflow.Transitions[i].From[j] = "Ideen & Wünsche"
			}
		}
	}
	cfg.Workflow.Initial = "Ideen & Wünsche"
	if vs := Validate(cfg); len(vs) > 0 {
		t.Errorf("free-text names refused: %+v", vs)
	}
}

// TestBasicRoundTripsAsJSON: the Basic config survives JSON, as it is
// stored and served, and Normalise leaves no null where a list belongs.
func TestBasicRoundTripsAsJSON(t *testing.T) {
	b, err := json.Marshal(Basic())
	if err != nil {
		t.Fatal(err)
	}
	var back Config
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, Basic()) {
		t.Errorf("round trip:\n got %+v\nwant %+v", back, Basic())
	}
	n, err := json.Marshal(Normalise(Config{Workflow: Workflow{Transitions: []Transition{{To: "x"}}}}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(n), "null") {
		t.Errorf("normalised config holds null: %s", n)
	}
}

// TestValidateBoundsItsWork: config.change validates under the workspace
// lock, so Validate's work on a large config stays close to linear. Every
// unknown name is still reported, but only the first MaxSuggestions get a
// "did you mean", each of which compares the name with every candidate;
// names longer than a config allows are never compared. Without the bound,
// a 591 KB config took 47 s (measured on 2026-10-10). Guard:
// validate_bounded.
func TestValidateBoundsItsWork(t *testing.T) {
	const n = 1500
	cfg := Basic()
	for i := 0; i < n; i++ {
		cfg.Workflow.States = append(cfg.Workflow.States, State{Name: fmt.Sprintf("state-%034d", i), Category: CategoryActive})
		// One edit from a state's name: each would earn a suggestion.
		cfg.Workflow.Transitions = append(cfg.Workflow.Transitions, Transition{From: []string{fmt.Sprintf("stat-%035d", i)}, To: "ready"})
	}
	// A name far over the limit is reported, never compared.
	huge := strings.Repeat("in-review", 50000)
	cfg.Workflow.Transitions = append(cfg.Workflow.Transitions, Transition{From: []string{"ready"}, To: huge})

	start := time.Now()
	vs := Validate(cfg)
	took := time.Since(start)

	unknown, suggested := 0, 0
	for _, v := range vs {
		if strings.Contains(v.Detail, "is not a state") {
			unknown++
		}
		if strings.Contains(v.Detail, "did you mean") {
			suggested++
		}
	}
	if unknown != n+1 {
		t.Errorf("%d unknown states reported, want every one of %d", unknown, n+1)
	}
	if suggested != MaxSuggestions {
		t.Errorf("%d suggestions, want the first %d only", suggested, MaxSuggestions)
	}
	if !strings.Contains(vs[len(vs)-1].Detail, "is not a state") || strings.Contains(vs[len(vs)-1].Detail, "did you mean") {
		t.Errorf("the long name: %.80s", vs[len(vs)-1].Detail)
	}
	// A loose bound, far above the measured time, to catch a quadratic
	// regression without flaking on a slow connection.
	if took > 5*time.Second {
		t.Errorf("Validate took %v on %d states and %d unknown references", took, n, n)
	}

	// Suggestions are still made for the first unknown names.
	small := Basic()
	small.Workflow.Transitions[0].To = "redy"
	if vs := Validate(small); len(vs) != 1 || !strings.Contains(vs[0].Detail, `did you mean "ready"`) {
		t.Errorf("a near name: %+v", vs)
	}
}

// TestClosest: a suggestion is equal but for case, or within two edits and
// shorter than the name by edits; names of very different length, or
// longer than a config allows, are not suggested.
func TestClosest(t *testing.T) {
	among := []string{"in-review", "in-progress", "ready", "done", "a", strings.Repeat("x", MaxName+1)}
	for _, c := range []struct{ s, want string }{
		{"In-Review", "in-review"},
		{"in_review", "in-review"},
		{"inreview", "in-review"},
		{"redy", "ready"},
		{"rdy", "ready"}, // two edits, shorter than the name
		{"b", ""},        // one edit, but no shorter than the name
		{"xy", ""},       // two edits from "a", as long as the name
		{"in-progres", "in-progress"},
		{"don", "done"},
		{"something else", ""},
		{strings.Repeat("x", MaxName+2), ""}, // the candidate is over the limit
		{strings.Repeat("y", 500), ""},
	} {
		if got := Closest(c.s, among); got != c.want {
			t.Errorf("Closest(%.20q) = %q, want %q", c.s, got, c.want)
		}
	}
}

// TestAllowedRolesLimited: an edge's allowed_roles names at most 20 role
// labels, as many as a member may hold, so that a role_not_held refusal is
// bounded (finding budgets-02). Guard allowed_roles_limit.
func TestAllowedRolesLimited(t *testing.T) {
	cfg := Basic()
	var roles []string
	for i := 0; i < MaxAllowedRoles; i++ {
		roles = append(roles, fmt.Sprintf("role-%02d", i))
	}
	cfg.Workflow.Transitions[0].Guards.AllowedRoles = roles
	if vs := Validate(cfg); len(vs) != 0 {
		t.Fatalf("20 allowed roles: %v", vs)
	}
	cfg.Workflow.Transitions[0].Guards.AllowedRoles = append(roles, "role-20")
	vs := Validate(cfg)
	if len(vs) != 1 || vs[0].Field != "workflow.transitions[0].guards.allowed_roles" || !strings.Contains(vs[0].Detail, "at most 20 roles") {
		t.Errorf("21 allowed roles: %v", vs)
	}
}
