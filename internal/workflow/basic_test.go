package workflow

import (
	"reflect"
	"slices"
	"testing"

	"baton/internal/problem"
)

// basicRow is one row of plan section 5's Basic seed table: an edge, its
// guards, and the guards a move along it records as pending for an agent
// and for a human.
type basicRow struct {
	from         []string
	to           string
	guards       Guards
	label        string
	pendingAgent []string
	pendingHuman []string
}

var stopWork = []string{"decision", "ticket", "approval"}

// basicTable is plan section 5's table, row for row.
var basicTable = []basicRow{
	// backlog → ready | Enter: summary.goal (real from slice 2a)
	{from: []string{"backlog"}, to: "ready",
		pendingAgent: []string{}, pendingHuman: []string{}},
	// ready → in-progress | requires_claim for agents; column WIP 6; claim WIP (at claim.take); no_open_waits
	{from: []string{"ready"}, to: "in-progress", guards: Guards{RequiresClaim: true, NoOpenWaits: stopWork},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// in-progress → in-review | Enter: head_revision, verification; requires_summary_edit (real from slice 2a); no_open_waits
	{from: []string{"in-progress"}, to: "in-review", guards: Guards{RequiresSummaryEdit: true, SettleItems: true, NoOpenWaits: stopWork},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// in-review → in-progress | Any member
	{from: []string{"in-review"}, to: "in-progress",
		pendingAgent: []string{}, pendingHuman: []string{}},
	// in-review → awaiting-approval | no_open blocker findings and items, done ones with evidence (F2); no_open_waits; review_by_other off (R302)
	{from: []string{"in-review"}, to: "awaiting-approval",
		guards:       Guards{NoOpen: &NoOpen{Findings: []string{"blocker"}, Items: NoOpenItemsUnverified}, NoOpenWaits: stopWork},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// awaiting-approval → approved | human_only ("approve"); no_open blocker findings; no_open_waits
	{from: []string{"awaiting-approval"}, to: "approved", label: "approve",
		guards:       Guards{HumanOnly: true, NoOpen: &NoOpen{Findings: []string{"blocker"}}, NoOpenWaits: stopWork},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// awaiting-approval → in-review | human_only ("reject")
	{from: []string{"awaiting-approval"}, to: "in-review", label: "reject", guards: Guards{HumanOnly: true},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// approved → done | Enter: merged_revision, or result_ref; no_open blocker findings, items; no_open_waits
	{from: []string{"approved"}, to: "done",
		guards:       Guards{NoOpen: &NoOpen{Findings: []string{"blocker"}, Items: true}, NoOpenWaits: stopWork},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// any open state → wont-fix | human_only; enter: wont_fix_reason
	{from: []string{"backlog", "ready", "in-progress", "in-review", "awaiting-approval", "approved"}, to: "wont-fix",
		guards: Guards{HumanOnly: true}, pendingAgent: []string{}, pendingHuman: []string{}},
	// done → ready, wont-fix → ready | human_only ("reopen"); requires_reason
	{from: []string{"done", "wont-fix"}, to: "ready", label: "reopen", guards: Guards{HumanOnly: true, RequiresReason: true},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// duplicate → ready | any member ("unmerge"); requires_reason
	{from: []string{DuplicateState}, to: "ready", label: "unmerge", guards: Guards{RequiresReason: true},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// ready → in-review | Enter: head_revision, verification; requires_summary_edit; no_open_waits; no claim (BAT-D102)
	{from: []string{"ready"}, to: "in-review", guards: Guards{RequiresSummaryEdit: true, SettleItems: true, NoOpenWaits: stopWork},
		pendingAgent: []string{}, pendingHuman: []string{}},
	// in-progress → ready | any member ("back to ready"); a lapsed claim's release (BAT-247)
	{from: []string{"in-progress"}, to: "ready", label: "back to ready",
		pendingAgent: []string{}, pendingHuman: []string{}},
	// approved → in-review | human only ("send back"); requires_reason (BAT-249)
	{from: []string{"approved"}, to: "in-review", label: "send back", guards: Guards{HumanOnly: true, RequiresReason: true},
		pendingAgent: []string{}, pendingHuman: []string{}},
}

// TestBasicSeedMatchesDesign checks the Basic seed against design 5's state
// table and every row of plan section 5's edge table: the states and their
// categories, what entering each needs, every edge and its guards exactly,
// what a move along each records as pending, and that any other move is
// refused with the allowed targets listed.
func TestBasicSeedMatchesDesign(t *testing.T) {
	cfg := Basic()
	if vs := Validate(cfg); len(vs) > 0 {
		t.Fatalf("the Basic seed does not validate: %+v", vs)
	}

	// Design 5's states: category, awaits_human and what entering needs.
	wantStates := []State{
		{Name: "backlog", Label: "Backlog", Category: CategoryBacklog},
		{Name: "ready", Label: "Ready", Category: CategoryReady, RequiredFields: []string{"summary.goal"}},
		{Name: "in-progress", Label: "In progress", Category: CategoryActive},
		{Name: "in-review", Label: "In review", Category: CategoryReview, RequiredFields: []string{"head_revision", "verification"}},
		{Name: "awaiting-approval", Label: "Awaiting approval", Category: CategoryReview, AwaitsHuman: true},
		{Name: "approved", Label: "Approved", Category: CategoryReview},
		{Name: "done", Label: "Done", Category: CategoryDone, RequiredOneOf: [][]string{{"merged_revision"}, {"result_ref"}}},
		{Name: "wont-fix", Label: "Won't fix", Category: CategoryClosed, RequiredFields: []string{"wont_fix_reason"}},
		{Name: DuplicateState, Label: "Duplicate", Category: CategoryClosed},
	}
	if !reflect.DeepEqual(cfg.Workflow.States, wantStates) {
		t.Errorf("states:\n got %+v\nwant %+v", cfg.Workflow.States, wantStates)
	}
	if cfg.Workflow.Initial != "backlog" {
		t.Errorf("initial state %q, want backlog", cfg.Workflow.Initial)
	}
	wantFields := map[string]Field{
		"head_revision":    {Type: FieldRevision},
		"verification":     {Type: FieldTable, Columns: []string{"check", "result", "evidence"}},
		"merged_revision":  {Type: FieldRevision},
		"result_ref":       {Type: FieldReference},
		"wont_fix_reason":  {Type: FieldText, Max: 200, WritableBy: "human"},
		"approval_comment": {Type: FieldText, Max: 2000, WritableBy: "human"},
	}
	if !reflect.DeepEqual(cfg.Fields, wantFields) {
		t.Errorf("fields:\n got %+v\nwant %+v", cfg.Fields, wantFields)
	}
	// Appendix E4: priority after creation, and the fields only human-only
	// moves set (the approval's comment, wont-fix's reason).
	if !reflect.DeepEqual(cfg.HumanOnlyFields, []string{"priority"}) {
		t.Errorf("human_only_fields %v, want [priority]", cfg.HumanOnlyFields)
	}
	if !reflect.DeepEqual(cfg.Types, []string{"task", "bug"}) || !reflect.DeepEqual(cfg.Priorities, []string{"urgent", "high", "normal", "low"}) {
		t.Errorf("types %v, priorities %v", cfg.Types, cfg.Priorities)
	}
	if cfg.Labels == nil || len(cfg.Labels) != 0 {
		t.Errorf("labels %#v, want an empty list: the Basic seed declares none", cfg.Labels)
	}
	// BAT-D102: work in progress is counted by claims, not by a column.
	if len(cfg.Columns) != 0 {
		t.Errorf("columns %+v, want none: no column limit", cfg.Columns)
	}
	if cfg.Limits == nil || !reflect.DeepEqual(*cfg.Limits, Limits{Workspace: 6}) {
		t.Errorf("limits %+v, want the workspace's 6 claims", cfg.Limits)
	}
	// Slice 2a plan, ruling 9: the default severities, and no grants.
	if !reflect.DeepEqual(cfg.Severities, []string{"blocker", "major", "minor", "nit"}) || cfg.Grants == nil || len(cfg.Grants.FindingDecline) != 0 {
		t.Errorf("severities %v, grants %+v; want the defaults and none", cfg.Severities, cfg.Grants)
	}

	// "Any open state → wont-fix": the edge starts from exactly the open
	// states.
	var open []string
	for _, s := range cfg.Workflow.States {
		if cfg.IsOpen(s.Name) {
			open = append(open, s.Name)
		}
	}
	if !reflect.DeepEqual(open, basicTable[8].from) {
		t.Errorf("open states %v; the wont-fix row starts from %v", open, basicTable[8].from)
	}

	// Every edge, exactly as the table states it, and no other.
	if len(cfg.Workflow.Transitions) != len(basicTable) {
		t.Errorf("%d edges, want the table's %d", len(cfg.Workflow.Transitions), len(basicTable))
	}
	allowed := map[[2]string]bool{}
	for i, row := range basicTable {
		if i >= len(cfg.Workflow.Transitions) {
			break
		}
		e := cfg.Workflow.Transitions[i]
		if !reflect.DeepEqual(e.From, row.from) || e.To != row.to || e.Label != row.label {
			t.Errorf("edge %d is %v → %s (%q); the table says %v → %s (%q)", i, e.From, e.To, e.Label, row.from, row.to, row.label)
		}
		if !reflect.DeepEqual(e.Guards, row.guards) {
			t.Errorf("edge %v → %s guards:\n got %+v\nwant %+v", row.from, row.to, e.Guards, row.guards)
		}
		for _, from := range row.from {
			allowed[[2]string{from, row.to}] = true
			tk := filledTicket(cfg, from)
			for _, who := range []Mover{agent, humanWeb} {
				m := Move{To: row.to, Reason: "Reopened after a regression in the checkout flow."}
				// The summary edit, the hand-off and the review by another
				// actor are given, so the move is judged on its edge alone.
				r := Evaluate(cfg, tk, m, who, Facts{SummaryEdited: true, HandoffSince: true, HoldsClaim: true, ReviewedByOther: true})
				if !r.OK() {
					t.Errorf("%s → %s by %s: refused with %s %+v", from, row.to, who.Kind, r.Code, r.Violations)
					continue
				}
				want := row.pendingHuman
				if who.Kind == KindAgent {
					want = row.pendingAgent
				}
				if !reflect.DeepEqual(r.Pending, want) {
					t.Errorf("%s → %s by %s: pending %v, want %v", from, row.to, who.Kind, r.Pending, want)
				}
				if r.HumanOnly != row.guards.HumanOnly {
					t.Errorf("%s → %s: human-only %v, want %v", from, row.to, r.HumanOnly, row.guards.HumanOnly)
				}
			}
		}
	}

	// "Any other move gets 422 transition_not_allowed, listing the allowed
	// targets."
	for _, from := range cfg.Workflow.States {
		var targets []string
		for _, row := range basicTable {
			if slices.Contains(row.from, from.Name) {
				targets = append(targets, row.to)
			}
		}
		for _, to := range cfg.Workflow.States {
			if allowed[[2]string{from.Name, to.Name}] {
				continue
			}
			r := Evaluate(cfg, filledTicket(cfg, from.Name), Move{To: to.Name}, humanWeb, Facts{})
			if r.Code != problem.CodeTransitionNotAllowed {
				t.Errorf("%s → %s: %q, want transition_not_allowed", from.Name, to.Name, r.Code)
				continue
			}
			var got []string
			for _, a := range r.Allowed {
				got = append(got, a.To)
			}
			if !reflect.DeepEqual(got, targets) {
				t.Errorf("%s → %s lists %v, want %v", from.Name, to.Name, got, targets)
			}
		}
	}
}

// filledTicket is a ticket in state with every field the Basic seed
// defines filled, so a move is judged on its edge alone.
func filledTicket(cfg Config, state string) Ticket {
	fields := map[string]any{}
	for name, f := range cfg.Fields {
		fields[name] = Placeholder(f)
	}
	fields["head_revision"] = "9c41e7a"
	fields["merged_revision"] = "9c41e7a"
	return Ticket{Key: "PA-1", State: state, Type: "task", Fields: fields,
		Summary: map[string]string{"goal": "Order totals follow the decided rule.", "status": "Fixed.", "next_step": "Review.", "notes": "None."}}
}

var (
	agent    = Mover{Handle: "impl-1", Kind: KindAgent, Roles: []string{"implementer"}}
	humanWeb = Mover{Handle: "lead", Kind: KindHuman, Web: true, Roles: []string{"owner"}}
	humanCLI = Mover{Handle: "lead", Kind: KindHuman, Web: false, Roles: []string{"owner"}}
)
