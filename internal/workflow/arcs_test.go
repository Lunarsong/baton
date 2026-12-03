package workflow

import (
	"slices"
	"strings"
	"testing"
)

// TestArcTypeTaken (ruling 9; R206, AC-G15): arc_type names none of the
// config's types. Naming one is arc_type_taken on arc_type; a free name
// is valid, and an absent arc_type is not checked against types.
func TestArcTypeTaken(t *testing.T) {
	codes := func(cfg Config) string {
		var out []string
		for _, v := range Validate(cfg) {
			if v.Field == "arc_type" {
				out = append(out, v.Code)
			}
		}
		return strings.Join(out, ",")
	}
	cfg := Basic()
	cfg.ArcTypeName = cfg.Types[0]
	if got := codes(cfg); got != "arc_type_taken" {
		t.Errorf("arc_type %q, one of types: %q, want arc_type_taken", cfg.ArcTypeName, got)
	}
	cfg.ArcTypeName = "arc-2"
	if got := codes(cfg); got != "" {
		t.Errorf("arc_type arc-2, none of types: %q, want none", got)
	}
	cfg = Basic()
	cfg.Types = append(append([]string(nil), cfg.Types...), ArcTypeDefault)
	if got := codes(cfg); got != "" {
		t.Errorf("absent arc_type with a type named %s: %q, want none", ArcTypeDefault, got)
	}
}

// TestArcWorkflowSeed (arcs plan, section 3; BAT-D41, BAT-D44, R188): the
// default arc workflow's states and categories; Plan review and Checking
// owed by the arcs approvers, not awaits_human; Shape this a person's
// move without a reason; the four moves back and Drop a person's, each
// with a reason; and the arc type named arc when absent.
func TestArcWorkflowSeed(t *testing.T) {
	var c Config
	if c.ArcType() != "arc" {
		t.Errorf("arc type %q", c.ArcType())
	}
	wf := c.ArcWorkflowOf()
	want := []struct{ name, category, approvers string }{{"idea", CategoryBacklog, ""}, {"to-shape", CategoryReady, ""},
		{"shaping", CategoryActive, ""}, {"plan-review", CategoryReview, ApproversArcs}, {"building", CategoryActive, ""},
		{"checking", CategoryReview, ApproversArcs}, {"done", CategoryDone, ""}, {"dropped", CategoryClosed, ""}}
	if wf.Initial != "idea" || len(wf.States) != len(want) {
		t.Fatalf("initial %q, %d states", wf.Initial, len(wf.States))
	}
	for i, s := range wf.States {
		if s.Name != want[i].name || s.Category != want[i].category || s.Approvers != want[i].approvers || s.AwaitsHuman {
			t.Errorf("state %d: %+v", i, s)
		}
	}
	moves := map[string]Guards{}
	for _, e := range wf.Transitions {
		for _, f := range e.From {
			moves[f+">"+e.To] = e.Guards
		}
	}
	for _, m := range []string{"plan-review>shaping", "checking>building", "building>shaping", "done>building", "idea>dropped", "checking>dropped"} {
		if g, ok := moves[m]; !ok || !g.HumanOnly || !g.RequiresReason {
			t.Errorf("%s: a person's move with a reason, got %v %+v", m, ok, g)
		}
	}
	if g := moves["idea>to-shape"]; !g.HumanOnly || g.RequiresReason {
		t.Errorf("shape this: %+v", g)
	}
	for _, m := range []string{"plan-review>building", "checking>done"} {
		if g, ok := moves[m]; !ok || g.HumanOnly {
			t.Errorf("%s: an approval an agent at edit and approve may make, got %v %+v", m, ok, g)
		}
	}
}

// TestArcApproversNeedExit (arcs plan, section 3; guard approval_no_exit):
// a state the arcs approvers approve needs an approving edge out, a move
// that is not only a person's, into a state that is not closed. The seed's
// Plan review has Approve plan and its Checking has Accept, into Done.
// Without them each is approval_no_exit on its approvers: a send-back and
// a drop, a person's moves, are not approvals, and nor is a move into a
// closed state.
func TestArcApproversNeedExit(t *testing.T) {
	without := func(labels ...string) Workflow {
		wf := ArcWorkflowSeed()
		var kept []Transition
		for _, e := range wf.Transitions {
			if !slices.Contains(labels, e.Label) {
				kept = append(kept, e)
			}
		}
		wf.Transitions = kept
		return wf
	}
	noExit := func(wf Workflow) string {
		cfg := Basic()
		cfg.ArcWorkflow = &wf
		var out []string
		for _, v := range Validate(cfg) {
			if v.Code == "approval_no_exit" {
				out = append(out, v.Field)
			}
		}
		return strings.Join(out, ",")
	}
	seed := ArcWorkflowSeed()
	if got := noExit(seed); got != "" {
		t.Errorf("the seed: approval_no_exit on %q, want none", got)
	}
	cfg := Config{Workflow: seed}
	for state, want := range map[string]string{"plan-review": "approve plan", "checking": "accept"} {
		var labels []string
		for _, e := range cfg.ApprovingEdges(state) {
			labels = append(labels, e.Label)
		}
		if strings.Join(labels, ",") != want {
			t.Errorf("%s's approving edges %v, want %s alone", state, labels, want)
		}
	}
	if got := noExit(without("approve plan")); got != "arc_workflow.states[3].approvers" {
		t.Errorf("no approve plan: approval_no_exit on %q, want arc_workflow.states[3].approvers", got)
	}
	if got := noExit(without("accept")); got != "arc_workflow.states[5].approvers" {
		t.Errorf("no accept: approval_no_exit on %q, want arc_workflow.states[5].approvers", got)
	}
	wf := without("accept")
	for i, e := range wf.Transitions {
		if e.Label == "drop" {
			wf.Transitions[i].Guards = Guards{}
		}
	}
	if got := noExit(wf); got != "arc_workflow.states[5].approvers" {
		t.Errorf("checking's one open move a drop: approval_no_exit on %q, want arc_workflow.states[5].approvers", got)
	}
}

// TestArcWorkflowValidated (arcs plan, section 2's config.change row;
// B1-G15's ruling; guards arc_workflow_valid and approvers_arc_only): the
// arc workflow is validated as the workflow is, each problem named under
// arc_workflow; its states' approvers is "arcs" or left out; and a ticket
// workflow's state may not set approvers, which is the arc workflow's
// alone.
func TestArcWorkflowValidated(t *testing.T) {
	problems := func(cfg Config) string {
		var out []string
		for _, v := range Validate(cfg) {
			out = append(out, v.Code+" "+v.Field)
		}
		return strings.Join(out, "; ")
	}
	cfg := Basic()
	seed := ArcWorkflowSeed()
	cfg.ArcWorkflow, cfg.ArcTypeName = &seed, "arc-2"
	if got := problems(cfg); got != "" {
		t.Errorf("the seed as arc_workflow, arc_type arc-2: %s, want none", got)
	}
	for _, c := range []struct {
		name string
		edit func(wf *Workflow)
		want string
	}{
		{"an unknown initial state", func(wf *Workflow) { wf.Initial = "ideas" }, "config_invalid arc_workflow.initial"},
		{"a state named twice", func(wf *Workflow) { wf.States[1].Name = "idea" },
			"config_invalid arc_workflow.states[1].name; config_invalid arc_workflow.transitions[0].to; config_invalid arc_workflow.transitions[1].from[0]; config_invalid arc_workflow.transitions[10].from[1]; config_invalid arc_workflow.transitions[12].to"},
		{"an unknown category", func(wf *Workflow) { wf.States[0].Category = "parked" }, "config_invalid arc_workflow.states[0].category"},
		{"a move to no state", func(wf *Workflow) { wf.Transitions[2].To = "review" }, "config_invalid arc_workflow.transitions[2].to"},
		{"approvers other than arcs", func(wf *Workflow) { wf.States[3].Approvers = "people" }, "config_invalid arc_workflow.states[3].approvers"},
		{"no states", func(wf *Workflow) { wf.States, wf.Transitions = nil, nil },
			"config_invalid arc_workflow.states; config_invalid arc_workflow.initial"},
	} {
		wf := ArcWorkflowSeed()
		c.edit(&wf)
		bad := Basic()
		bad.ArcWorkflow = &wf
		if got := problems(bad); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	ticket := Basic()
	ticket.Workflow.States = append([]State(nil), ticket.Workflow.States...)
	ticket.Workflow.States[0].Approvers = ApproversArcs
	if got := problems(ticket); !strings.HasPrefix(got, ProblemApproversArcOnly+" workflow.states[0].approvers") {
		t.Errorf("approvers on a ticket workflow's state: %s, want %s on workflow.states[0].approvers first", got, ProblemApproversArcOnly)
	}
}

// TestConfigRefusesServerFields (R239, B1-G26): a config that defines a
// field named no_gos or from_item, the server's own, is refused, naming
// the field; a field of any other name beside them is not.
func TestConfigRefusesServerFields(t *testing.T) {
	cfg := Basic()
	cfg.Fields[FieldNoGos] = Field{Type: FieldText}
	cfg.Fields[FieldFromItem] = Field{Type: FieldText}
	cfg.Fields["no_gos_note"] = Field{Type: FieldText}
	got := map[string]string{}
	for _, v := range Validate(cfg) {
		got[v.Field] = v.Detail
	}
	for _, name := range []string{FieldNoGos, FieldFromItem} {
		if want := `"` + name + `" is the server's own field; give the field another name`; got["fields."+name] != want {
			t.Errorf("fields.%s: got %q, want %q", name, got["fields."+name], want)
		}
	}
	if len(got) != 2 {
		t.Errorf("%d violations, want 2: %v", len(got), got)
	}
}
