package workflow

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"baton/internal/guard"
	"baton/internal/problem"
)

// The arcs step's config (arcs plan, section 3; rulings 9 and R36): the
// arc type's name and its workflow. Absent, they read as ArcTypeDefault
// and ArcWorkflowSeed, so nothing stored is rewritten.

// ArcTypeDefault is the arc type's name when arc_type is absent.
const ArcTypeDefault = "arc"

// The ticket fields the server defines itself (R238, R239; BAT-148): an
// arc's no_gos and pictures, and a child's from_item. A config may not
// define a field of any of these names.
const (
	FieldNoGos    = "no_gos"
	FieldFromItem = "from_item"
	FieldPictures = "pictures"
)

// ApproversArcs is a state's approvers value that opens an approval wait
// owed by the arcs permission's approvers: people at edit and agents at
// edit and approve (R188). It is set in place of awaits_human.
const ApproversArcs = "arcs"

// ArcType is the arc type's name.
func (c *Config) ArcType() string {
	if c.ArcTypeName != "" {
		return c.ArcTypeName
	}
	return ArcTypeDefault
}

// ForType is the config as a ticket of type typ reads it: the arc type's
// moves in the arc workflow, the design type's in the design workflow,
// and every other type's in the config's (arcs plan, section 3; ruling 9;
// R316 B). Every read and write that judges a ticket's states, moves or
// categories reads it through here (R221). c itself is never changed.
func (c *Config) ForType(typ string) *Config {
	switch {
	case typ == c.ArcType():
		arc := *c
		arc.Workflow = c.ArcWorkflowOf()
		return &arc
	case typ == c.DesignType() && !guardDesignOneState.Off():
		doc := *c
		doc.Workflow = DesignWorkflow()
		return &doc
	}
	return c
}

// DesignState is the design workflow's one state.
const DesignState = "document"

// DesignWorkflow is a document's workflow (design-docs plan, section 3;
// R316 B): one state, in the backlog category, and no moves. A document
// changes by its versions, never by a move, so no review, approval wait,
// WIP count, ready list or rollup reads one, and ticket.transition finds
// no move for it.
func DesignWorkflow() Workflow {
	return Workflow{Initial: DesignState,
		States: []State{{Name: DesignState, Category: CategoryBacklog, Label: "Document"}}}
}

// OffBoard says a ticket of type typ never reaches the board: an arc,
// which moves on the Arcs page, and a document, read on Docs (R316 A).
func (c *Config) OffBoard(typ string) bool {
	return slices.Contains(c.OffBoardTypes(), typ)
}

// OffBoardTypes is the types OffBoard names, for a query that leaves their
// tickets out.
func (c *Config) OffBoardTypes() []string {
	return []string{c.ArcType(), c.DesignType()}
}

// ArcWorkflowOf is the arc workflow: the config's, or the seed's.
func (c *Config) ArcWorkflowOf() Workflow {
	if c.ArcWorkflow != nil {
		return *c.ArcWorkflow
	}
	return ArcWorkflowSeed()
}

// ArcWorkflowSeed is the default arc workflow (arcs plan, section 3): a
// brief, shaping by a planner agent, a plan the approvers approve,
// children built by agents and an outcome the approvers accept. Plan
// review and Checking are approved by a person at edit or an agent at edit
// and approve, so they set approvers and not awaits_human. Shape this,
// the four moves back, Drop and the four Restores out of Dropped are a
// person's; all but Shape this need a reason, kept on the event (BAT-D41,
// BAT-D44, R188). A Restore goes only to the state the arc was dropped
// from (ticket.get's restore_to; BAT-D45).
func ArcWorkflowSeed() Workflow {
	return Workflow{
		Initial: "idea",
		States: []State{
			{Name: "idea", Category: CategoryBacklog, Label: "Idea"},
			{Name: "to-shape", Category: CategoryReady, Label: "To shape"},
			{Name: "shaping", Category: CategoryActive, Label: "Shaping"},
			{Name: "plan-review", Category: CategoryReview, Label: "Plan review", Approvers: ApproversArcs},
			{Name: "building", Category: CategoryActive, Label: "Building"},
			{Name: "checking", Category: CategoryReview, Label: "Checking", Approvers: ApproversArcs},
			{Name: "done", Category: CategoryDone, Label: "Done"},
			{Name: "dropped", Category: CategoryClosed, Label: "Dropped"},
		},
		Transitions: []Transition{
			{From: []string{"idea"}, To: "to-shape", Label: "shape this", Guards: Guards{HumanOnly: true}},
			{From: []string{"to-shape"}, To: "shaping", Guards: Guards{RequiresClaim: true}},
			{From: []string{"shaping"}, To: "plan-review", Label: "submit plan"},
			{From: []string{"plan-review"}, To: "building", Label: "approve plan"},
			{From: []string{"plan-review"}, To: "shaping", Label: "send back", Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"building"}, To: "checking", Label: "check"},
			{From: []string{"building"}, To: "shaping", Label: "send back to shaping", Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"checking"}, To: "done", Label: "accept"},
			{From: []string{"checking"}, To: "building", Label: "send back", Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"done"}, To: "building", Label: "reopen", Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"idea", "to-shape", "shaping", "plan-review", "building", "checking"}, To: "dropped", Label: "drop",
				Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"dropped"}, To: "idea", Label: "restore", Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"dropped"}, To: "to-shape", Label: "restore", Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"dropped"}, To: "shaping", Label: "restore", Guards: Guards{HumanOnly: true, RequiresReason: true}},
			{From: []string{"dropped"}, To: "building", Label: "restore", Guards: Guards{HumanOnly: true, RequiresReason: true}},
		},
	}
}

// ProblemArcTypeTaken is the config_invalid violation code for an
// arc_type that names one of the config's types: the arc type is a type
// of its own, apart from every ticket's (ruling 9; R206). An absent
// arc_type reads as ArcTypeDefault; Validate does not check it, and
// config.change refuses types that newly name it (workspace's
// arcTypeTaken; R279's A-F1(a)), while a config whose types already named
// it keeps them, as the upgrade leaves one (R264's D1).
const ProblemArcTypeTaken = "arc_type_taken"

// ProblemApproversArcOnly is the config_invalid violation code for a
// ticket workflow's state that sets approvers: approvers is the arc
// workflow's alone (B1-G15's ruling), since only an arc's approving move is
// gated by the arcs permission, and config.change's effects on an occupied
// state follow awaits_human alone.
const ProblemApproversArcOnly = "approvers_arc_only"

var (
	// guardFloorShapeSwitch is the floor on agents_may_shape (BAT-D32):
	// turning it on lowers the floor, so FloorChanges lists it and no
	// proposal may make it.
	guardFloorShapeSwitch = guard.Declare("floor_shape_switch",
		"turning agents_may_shape on is not a floor change, so a proposal may make it")
	// guardFloorDocsSwitch is the floor on agents_may_save_docs (BAT-D118).
	guardFloorDocsSwitch = guard.Declare("floor_docs_switch",
		"turning agents_may_save_docs on is not a floor change, so a proposal may make it with no reason, beside other changes")
	guardArcWorkflowValid = guard.Declare("arc_workflow_valid",
		"the arc workflow is validated as the workflow is, each problem named under arc_workflow")
	guardApproversArcOnly = guard.Declare("approvers_arc_only",
		"a ticket workflow's state may not set approvers, the arc workflow's alone")
	guardDesignOneState = guard.Declare("design_one_state",
		"a ticket of the design type moves in the config's workflow, not the design workflow's one state")
)

// approversArcOnly refuses approvers on the ticket workflow's states
// (ProblemApproversArcOnly). Validate lists these first.
func approversArcOnly(cfg Config) []problem.Violation {
	if guardApproversArcOnly.Off() {
		return nil
	}
	var out []problem.Violation
	for i, s := range cfg.Workflow.States {
		if s.Approvers != "" {
			out = append(out, problem.Violation{Code: ProblemApproversArcOnly, Field: "workflow.states[" + strconv.Itoa(i) + "].approvers",
				Detail: fmt.Sprintf("the state %q sets approvers, which only the arc workflow's states set; a ticket workflow's state that waits for a person's approval sets awaits_human", s.Name)})
		}
	}
	return out
}

// arcWorkflowProblems validates the arc workflow, when the config sets one,
// as the workflow is (arcs plan, section 2's config.change row): Validate
// runs on the config with the arc workflow in the workflow's place, and
// keeps the workflow's problems alone, each named under arc_workflow. Board
// columns are the ticket workflow's, so they are left out, and a state's
// approvers is "arcs" or left out. An absent arc workflow reads as
// ArcWorkflowSeed, which is valid.
func arcWorkflowProblems(cfg Config) []problem.Violation {
	if cfg.ArcWorkflow == nil || guardArcWorkflowValid.Off() {
		return nil
	}
	arc := cfg
	arc.Workflow, arc.ArcWorkflow, arc.Columns = *cfg.ArcWorkflow, nil, nil
	var out []problem.Violation
	for _, v := range Validate(arc) {
		if v.Code == ProblemApproversArcOnly || !strings.HasPrefix(v.Field, "workflow") {
			continue
		}
		v.Field = "arc_" + v.Field
		out = append(out, v)
	}
	for i, s := range arc.Workflow.States {
		if s.Approvers != "" && s.Approvers != ApproversArcs {
			out = append(out, problem.Violation{Code: problem.CodeConfigInvalid, Field: "arc_workflow.states[" + strconv.Itoa(i) + "].approvers",
				Detail: fmt.Sprintf("approvers is %q; it is %q, the arcs permission's approvers, or left out", s.Approvers, ApproversArcs)})
		}
	}
	return out
}
