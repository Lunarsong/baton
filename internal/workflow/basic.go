package workflow

// BasicName is the seed workflow's name (design 5): neutral and editable.
const BasicName = "Basic"

// DuplicateState is the closed state a merged ticket is in (find-step
// plan, section 3): ticket.mark_duplicate alone moves a ticket into it, so
// no edge leads there, and the unmerge, duplicate to ready with a reason,
// leaves it.
const DuplicateState = "duplicate"

// DuplicateLabel is its label.
const DuplicateLabel = "Duplicate"

// BasicClaimLimit is the Basic seed's limits.workspace (BAT-D102): the
// most claims the workspace's agents hold at once. A person's claim is
// never counted.
const BasicClaimLimit = 6

// waitsStopWork are the wait kinds the Basic seed's no_open_waits names on
// every forward edge into an active, review or done state (design 5, I16).
var waitsStopWork = []string{"decision", "ticket", "approval"}

// noBlockerFindings is the Basic seed's no_open guard: no open blocker
// findings (design 5).
func noBlockerFindings() *NoOpen { return &NoOpen{Findings: []string{"blocker"}} }

// readyForApproval is the Basic seed's no_open guard into
// awaiting-approval: no open blocker findings, and no item open or done
// without evidence (F2; slice 2c plan, section 4).
func readyForApproval() *NoOpen {
	return &NoOpen{Findings: []string{"blocker"}, Items: NoOpenItemsUnverified}
}

// toClose is the Basic seed's no_open guard into done: no open blocker
// findings and no open item, so what an approver still asked for (BAT-187)
// is done, or dropped with a reason, before the ticket is closed.
func toClose() *NoOpen { return &NoOpen{Findings: []string{"blocker"}, Items: true} }

// Basic returns the Basic seed config (design 5, plan section 5): nine
// states, each with a label in words (BAT-75), the edges between them with their guards, the fields those states
// require, two types, four priorities, no labels, priority human-only after
// creation, work in progress counted by claims (BAT-D102): at most
// BasicClaimLimit agents' claims held in the workspace at once and no column
// limit, the default severities and no grants (slice 2a plan, ruling 9).
// Each call returns a fresh value.
//
//	backlog → ready                       enter: summary.goal
//	ready → in-progress                   requires_claim for agents; claim limits; no_open_waits
//	in-progress → in-review               enter: head_revision, verification; requires_summary_edit and settle_items for agents; no_open_waits
//	in-review → in-progress               any member
//	in-review → awaiting-approval         no_open blocker findings, items "unverified"; no_open_waits
//	awaiting-approval → approved          human_only ("approve"); no_open blocker findings; no_open_waits
//	awaiting-approval → in-review         human_only ("reject")
//	approved → done                       enter: merged_revision, or result_ref; no_open blocker findings, items; no_open_waits
//	any open state → wont-fix             human_only; enter: wont_fix_reason
//	done → ready, wont-fix → ready        human_only ("reopen"); requires_reason
//	duplicate → ready                     any member ("unmerge"); requires_reason; only ticket.mark_duplicate enters duplicate
//	ready → in-review                     as in-progress → in-review, with no claim: a finished ticket goes straight to review
//	in-progress → ready                   any member ("back to ready"); the move a lapsed claim's release makes
func Basic() Config {
	return Config{
		Workflow: Workflow{
			Initial: "backlog",
			States: []State{
				{Name: "backlog", Label: "Backlog", Category: CategoryBacklog},
				{Name: "ready", Label: "Ready", Category: CategoryReady, RequiredFields: []string{"summary.goal"}},
				{Name: "in-progress", Label: "In progress", Category: CategoryActive},
				{Name: "in-review", Label: "In review", Category: CategoryReview, RequiredFields: []string{"head_revision", "verification"}},
				{Name: "awaiting-approval", Label: "Awaiting approval", Category: CategoryReview, AwaitsHuman: true},
				{Name: "approved", Label: "Approved", Category: CategoryReview},
				{Name: "done", Label: "Done", Category: CategoryDone, RequiredOneOf: [][]string{{"merged_revision"}, {"result_ref"}}},
				{Name: "wont-fix", Label: "Won't fix", Category: CategoryClosed, RequiredFields: []string{"wont_fix_reason"}},
				{Name: DuplicateState, Label: DuplicateLabel, Category: CategoryClosed},
			},
			Transitions: []Transition{
				{From: []string{"backlog"}, To: "ready"},
				{From: []string{"ready"}, To: "in-progress",
					Guards: Guards{RequiresClaim: true, NoOpenWaits: waits()}},
				{From: []string{"in-progress"}, To: "in-review",
					Guards: Guards{RequiresSummaryEdit: true, SettleItems: true, NoOpenWaits: waits()}},
				{From: []string{"in-review"}, To: "in-progress"},
				{From: []string{"in-review"}, To: "awaiting-approval",
					Guards: Guards{NoOpen: readyForApproval(), NoOpenWaits: waits()}},
				{From: []string{"awaiting-approval"}, To: "approved", Label: "approve",
					Guards: Guards{HumanOnly: true, NoOpen: noBlockerFindings(), NoOpenWaits: waits()}},
				{From: []string{"awaiting-approval"}, To: "in-review", Label: "reject",
					Guards: Guards{HumanOnly: true}},
				{From: []string{"approved"}, To: "done",
					Guards: Guards{NoOpen: toClose(), NoOpenWaits: waits()}},
				{From: []string{"backlog", "ready", "in-progress", "in-review", "awaiting-approval", "approved"}, To: "wont-fix",
					Guards: Guards{HumanOnly: true}},
				{From: []string{"done", "wont-fix"}, To: "ready", Label: "reopen",
					Guards: Guards{HumanOnly: true, RequiresReason: true}},
				{From: []string{DuplicateState}, To: "ready", Label: "unmerge",
					Guards: Guards{RequiresReason: true}},
				{From: []string{"ready"}, To: "in-review",
					Guards: Guards{RequiresSummaryEdit: true, SettleItems: true, NoOpenWaits: waits()}},
				{From: []string{"in-progress"}, To: "ready", Label: "back to ready"},
				{From: []string{"approved"}, To: "in-review", Label: "send back",
					Guards: Guards{HumanOnly: true, RequiresReason: true}},
			},
		},
		Fields: map[string]Field{
			"head_revision":    {Type: FieldRevision},
			"verification":     {Type: FieldTable, Columns: []string{"check", "result", "evidence"}},
			"merged_revision":  {Type: FieldRevision},
			"result_ref":       {Type: FieldReference},
			"wont_fix_reason":  {Type: FieldText, Max: ReasonMax, WritableBy: WritableByHuman},
			"approval_comment": {Type: FieldText, Max: 2000, WritableBy: WritableByHuman},
		},
		Types:            []string{"task", "bug"},
		Priorities:       []string{"urgent", "high", "normal", "low"},
		Labels:           []string{},
		HumanOnlyFields:  []string{"priority"},
		Limits:           &Limits{Workspace: BasicClaimLimit},
		Severities:       append([]string(nil), DefaultSeverities...),
		Grants:           &Grants{},
		AgentRules:       SeedAgentRules,
		DefaultRole:      DefaultRoleSeed,
		ClaimMoves:       on(),
		ReleaseMovesBack: on(),
	}
}

func waits() []string { return append([]string(nil), waitsStopWork...) }

// on is a setting turned on.
func on() *bool { t := true; return &t }
