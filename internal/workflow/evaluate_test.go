package workflow

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"baton/internal/problem"
)

// The evaluator's unit tests cover every guard with made-up facts (plan
// section 5): slice 1's tables hold no waits, findings, items, questions or
// claims, so the ticket package's API tests cannot reach these refusals yet.
// Each test that guardcases.txt names fails with its guard switched off.

func ticketIn(state string, fields map[string]any) Ticket {
	if fields == nil {
		fields = map[string]any{}
	}
	// The summary's goal is filled, so a move is judged on what each test
	// sets up; TestSummaryRequired leaves it out.
	return Ticket{Key: "PA-7", State: state, Type: "task", Fields: fields,
		Summary: map[string]string{"goal": "Order totals follow the decided rule."}}
}

func codes(vs []problem.Violation) []string {
	out := []string{}
	for _, v := range vs {
		out = append(out, v.Code+":"+v.Field)
	}
	return out
}

func targets(ts []Target) []string {
	out := []string{}
	for _, t := range ts {
		out = append(out, t.To)
	}
	return out
}

// TestTransitionNotAllowedListsTargets: a move along no edge is refused
// alone with 422 transition_not_allowed, listing the moves the ticket's
// state allows, each with what it needs and what would pass as pending, in
// the shape plan section 5 shows. Guard: edge_exists.
func TestTransitionNotAllowedListsTargets(t *testing.T) {
	cfg := Basic()
	// Missing fields and a missing reason are not reported beside a
	// missing edge: it is reported alone.
	r := Evaluate(cfg, ticketIn("backlog", nil), Move{To: "done"}, agent, Facts{OpenWaits: []Wait{{ID: "w_1", Kind: "decision"}}})
	if r.Code != problem.CodeTransitionNotAllowed {
		t.Fatalf("backlog → done: code %q, want transition_not_allowed (violations %v)", r.Code, codes(r.Violations))
	}
	if r.Edge != nil || r.HumanOnly || len(r.Blocked) > 0 || len(r.Missing) > 0 {
		t.Errorf("a missing edge is reported alone: edge %v, human-only %v, blocked %v, missing %v", r.Edge, r.HumanOnly, r.Blocked, r.Missing)
	}
	if got := codes(r.Violations); !reflect.DeepEqual(got, []string{"transition_not_allowed:to"}) {
		t.Errorf("violations %v, want only transition_not_allowed on to", got)
	}
	want := []Target{
		{To: "ready", Needs: []string{}},
		{To: "wont-fix", HumanOnly: true, Needs: []string{"fields.wont_fix_reason"}},
	}
	if !reflect.DeepEqual(r.Allowed, want) {
		t.Errorf("allowed:\n got %+v\nwant %+v", r.Allowed, want)
	}
	ps := r.Problems(cfg, 3)
	if len(ps) != 1 {
		t.Fatalf("%d problems, want 1", len(ps))
	}
	b, err := json.Marshal(ps[0])
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["status"] != float64(422) || doc["code"] != "transition_not_allowed" || doc["from"] != "backlog" || doc["to"] != "done" {
		t.Errorf("refusal %s", b)
	}
	if doc["detail"] != "PA-7 cannot move from Backlog to Done." || !strings.Contains(doc["fix"].(string), "allowed states") {
		t.Errorf("detail or fix: %s", b)
	}
	allowed, _ := json.Marshal(doc["allowed"])
	if string(allowed) != `[{"needs":[],"to":"ready"},{"human_only":true,"needs":["fields.wont_fix_reason"],"to":"wont-fix"}]` {
		t.Errorf("allowed as sent: %s", allowed)
	}

	// A state the workflow does not have gets a "did you mean".
	r = Evaluate(cfg, ticketIn("in-progress", nil), Move{To: "in_review"}, humanWeb, Facts{})
	if r.Code != problem.CodeTransitionNotAllowed || !strings.Contains(r.Violations[0].Detail, `did you mean "in-review"`) {
		t.Errorf("in_review: %q %v", r.Code, r.Violations)
	}
	// Staying put is not a move either.
	if r := Evaluate(cfg, ticketIn("ready", nil), Move{To: "ready"}, humanWeb, Facts{}); r.Code != problem.CodeTransitionNotAllowed {
		t.Errorf("ready → ready: %q", r.Code)
	}
	// From a closed state only the human-only reopen is allowed.
	r = Evaluate(cfg, ticketIn("wont-fix", nil), Move{To: "backlog"}, humanWeb, Facts{})
	if got := targets(r.Allowed); r.Code != problem.CodeTransitionNotAllowed || !reflect.DeepEqual(got, []string{"ready"}) {
		t.Errorf("wont-fix → backlog: %q, allowed %v", r.Code, got)
	}
	if !r.Allowed[0].HumanOnly || !reflect.DeepEqual(r.Allowed[0].Needs, []string{"reason"}) || r.Allowed[0].Label != "reopen" {
		t.Errorf("reopen target %+v", r.Allowed[0])
	}
}

// TestRequiredFieldsAllReportedAtOnce: entering a state with required
// fields reports every missing one in one refusal, each with its type, and
// one fix_call that adds them all; fields the move sends or the ticket
// already has count as filled. Guard: required_fields.
func TestRequiredFieldsAllReportedAtOnce(t *testing.T) {
	cfg := Basic()
	edited := Facts{SummaryEdited: true, HoldsClaim: true}
	r := Evaluate(cfg, ticketIn("in-progress", nil), Move{To: "in-review"}, agent, edited)
	if r.Code != problem.CodeRequiredFieldsMissing {
		t.Fatalf("code %q, want required_fields_missing", r.Code)
	}
	wantV := []problem.Violation{
		{Code: problem.CodeRequiredFieldsMissing, Field: "fields.head_revision", Type: "revision: 7 to 40 hex characters"},
		{Code: problem.CodeRequiredFieldsMissing, Field: "fields.verification", Type: "table: check | result | evidence"},
	}
	if !reflect.DeepEqual(r.Violations, wantV) {
		t.Errorf("violations:\n got %+v\nwant %+v", r.Violations, wantV)
	}
	if !reflect.DeepEqual(r.Missing, []string{"fields.head_revision", "fields.verification"}) {
		t.Errorf("missing %v", r.Missing)
	}
	ps := r.Problems(cfg, 5)
	if len(ps) != 1 {
		t.Fatalf("%d problems, want 1", len(ps))
	}
	p := ps[0]
	if p.Status != 422 || p.Detail != "Moving PA-7 to in-review needs 2 fields." || p.Fix != "Resend once with both." {
		t.Errorf("refusal %d %q %q", p.Status, p.Detail, p.Fix)
	}
	fc, _ := json.Marshal(p.FixCall)
	if string(fc) != `{"method":"POST","path":"/v1/tickets/PA-7/transition","body":{"expected_version":5,"fields":{"head_revision":"…","verification":[{"check":"…","evidence":"…","result":"…"}]},"to":"in-review"}}` {
		t.Errorf("fix_call %s", fc)
	}

	// One sent with the move: only the other is missing.
	r = Evaluate(cfg, ticketIn("in-progress", nil), Move{To: "in-review", Fields: map[string]any{"head_revision": "9c41e7a"}}, agent, edited)
	if got := codes(r.Violations); !reflect.DeepEqual(got, []string{"required_fields_missing:fields.verification"}) {
		t.Errorf("with head_revision sent: %v", got)
	}
	// Both on the ticket already, or sent: the move passes.
	have := map[string]any{"head_revision": "9c41e7a", "verification": []any{map[string]any{"check": "unit tests", "result": "pass", "evidence": "CI run 12"}}}
	if r := Evaluate(cfg, ticketIn("in-progress", have), Move{To: "in-review"}, agent, edited); !r.OK() {
		t.Errorf("with both on the ticket: %q %v", r.Code, codes(r.Violations))
	}
	// A blank value, an empty table, or a field the move clears does not
	// count as filled.
	r = Evaluate(cfg, ticketIn("in-progress", have), Move{To: "in-review",
		Fields: map[string]any{"head_revision": "  ", "verification": nil}}, agent, edited)
	if got := codes(r.Violations); len(got) != 2 {
		t.Errorf("blank and cleared fields: %v, want both missing", got)
	}
	if r := Evaluate(cfg, ticketIn("in-progress", map[string]any{"head_revision": "9c41e7a", "verification": []any{}}),
		Move{To: "in-review"}, agent, edited); len(r.Violations) != 1 {
		t.Errorf("an empty table counts as filled: %v", codes(r.Violations))
	}
	// next_transitions says what each move needs.
	next := Next(cfg, ticketIn("in-progress", map[string]any{"head_revision": "9c41e7a"}), agent, Facts{SummaryEdited: true, HoldsClaim: true})
	if len(next) != 3 || next[0].To != "in-review" || !reflect.DeepEqual(next[0].Needs, []string{"fields.verification"}) ||
		next[2].To != "ready" || len(next[2].Needs) != 0 {
		t.Errorf("next %+v", next)
	}
}

// TestReopenNeedsReason: an edge with requires_reason refuses a move
// without one, as a required_fields_missing violation on "reason" reported
// with the other broken rules, whose fix_call adds it. Guard:
// requires_reason.
func TestReopenNeedsReason(t *testing.T) {
	cfg := Basic()
	for _, reason := range []string{"", "   "} {
		r := Evaluate(cfg, ticketIn("done", nil), Move{To: "ready", Reason: reason}, humanWeb, Facts{})
		if r.Code != problem.CodeRequiredFieldsMissing {
			t.Fatalf("reopen with reason %q: code %q", reason, r.Code)
		}
		want := []problem.Violation{{Code: problem.CodeRequiredFieldsMissing, Field: "reason", Type: "text: at most 200 characters"}}
		if !reflect.DeepEqual(r.Violations, want) {
			t.Errorf("violations %+v", r.Violations)
		}
		if !r.HumanOnly || r.HumanRule != "Moving PA-7 to ready" {
			t.Errorf("reopen is human-only: %v %q", r.HumanOnly, r.HumanRule)
		}
		ps := r.Problems(cfg, 9)
		if len(ps) != 1 || ps[0].Detail != "Moving PA-7 to ready needs a reason." {
			t.Fatalf("problems %+v", ps)
		}
		fc, _ := json.Marshal(ps[0].FixCall)
		if string(fc) != `{"method":"POST","path":"/v1/tickets/PA-7/transition","body":{"expected_version":9,"reason":"…","to":"ready"}}` {
			t.Errorf("fix_call %s", fc)
		}
	}
	if r := Evaluate(cfg, ticketIn("wont-fix", nil), Move{To: "ready", Reason: "The duplicate was closed by mistake."}, humanWeb, Facts{}); !r.OK() {
		t.Errorf("reopen with a reason: %q %v", r.Code, codes(r.Violations))
	}
	// A reason is reported with the edge's other broken rules at once.
	cfg.Workflow.States[1].RequiredFields = []string{"summary.goal", "merged_revision"}
	r := Evaluate(cfg, ticketIn("done", nil), Move{To: "ready"}, humanWeb, Facts{})
	if got := codes(r.Violations); !reflect.DeepEqual(got, []string{"required_fields_missing:fields.merged_revision", "required_fields_missing:reason"}) {
		t.Errorf("violations %v", got)
	}
	if ps := r.Problems(cfg, 9); len(ps) != 1 || ps[0].Detail != "Moving PA-7 to ready needs 1 field and a reason." {
		t.Errorf("problems %+v", ps)
	}
}

// TestItemsUnsettledBeforeBlocked (R183): a move that leaves the agent's
// items open and is held by an open wait answers items_unsettled, which
// the mover can fix, and still lists the wait.
func TestItemsUnsettledBeforeBlocked(t *testing.T) {
	cfg := Basic()
	have := map[string]any{"head_revision": "9c41e7a", "verification": []any{map[string]any{"check": "c", "result": "r", "evidence": "e"}}}
	f := Facts{OpenWaits: []Wait{{ID: "w_1", Kind: "ticket", Target: "PA-3", Since: 1000}}, SummaryEdited: true, UnsettledItems: 2, HoldsClaim: true}
	r := Evaluate(cfg, ticketIn("in-progress", have), Move{To: "in-review"}, agent, f)
	if r.Code != problem.CodeItemsUnsettled || !reflect.DeepEqual(codes(r.Violations), []string{"items_unsettled:items", "blocked:waits"}) {
		t.Fatalf("code %q (%v), want items_unsettled, then blocked", r.Code, codes(r.Violations))
	}
	// Without the claim, claim_required comes first: the mover fixes it
	// before its items (slice 3 plan, section 2).
	f.HoldsClaim = false
	r = Evaluate(cfg, ticketIn("in-progress", have), Move{To: "in-review"}, agent, f)
	if r.Code != problem.CodeClaimRequired || !reflect.DeepEqual(codes(r.Violations), []string{"claim_required:claim", "items_unsettled:items", "blocked:waits"}) {
		t.Fatalf("without the claim: code %q (%v), want claim_required, items_unsettled, then blocked", r.Code, codes(r.Violations))
	}
	if ViolationRank(problem.CodeClaimRequired) != ViolationRank(problem.CodeHandoffRequired)+1 ||
		ViolationRank(problem.CodeItemsUnsettled) != ViolationRank(problem.CodeClaimRequired)+1 || ViolationRank(problem.CodeBlocked) != ViolationRank(problem.CodeItemsUnsettled)+1 {
		t.Errorf("claim_required ranks %d and items_unsettled %d, between handoff_required (%d) and blocked (%d)", ViolationRank(problem.CodeClaimRequired),
			ViolationRank(problem.CodeItemsUnsettled), ViolationRank(problem.CodeHandoffRequired), ViolationRank(problem.CodeBlocked))
	}
}

// TestBlockedListsEachWait: open waits of the kinds an edge's no_open_waits
// names stop the move with 409 blocked, listing each wait; a human in a web
// session may confirm past them, which the result records for the event;
// nobody else can. Facts are made up: slice 1 has no waits. Guard:
// no_open_waits.
func TestBlockedListsEachWait(t *testing.T) {
	cfg := Basic()
	have := map[string]any{"head_revision": "9c41e7a", "verification": []any{map[string]any{"check": "c", "result": "r", "evidence": "e"}}}
	waits := []Wait{
		{ID: "w_1", Kind: "decision", Target: "PA-D7", OwedBy: map[string]any{"role": "owner", "actors": []string{"lead"}}, Since: 1000},
		{ID: "w_2", Kind: "question", Target: "impl-2", Since: 1001}, // not a kind the edge names
		{ID: "w_3", Kind: "ticket", Target: "PA-3", Since: 1002},
	}
	f := Facts{OpenWaits: waits, SummaryEdited: true, HoldsClaim: true}
	r := Evaluate(cfg, ticketIn("in-progress", have), Move{To: "in-review"}, agent, f)
	if r.Code != problem.CodeBlocked {
		t.Fatalf("code %q, want blocked (%v)", r.Code, codes(r.Violations))
	}
	if !reflect.DeepEqual(r.Blocked, []Wait{waits[0], waits[2]}) {
		t.Errorf("blocked %+v, want the decision and ticket waits", r.Blocked)
	}
	ps := r.Problems(cfg, 5)
	if len(ps) != 1 || ps[0].Status != 409 || ps[0].Code != problem.CodeBlocked {
		t.Fatalf("problems %+v", ps)
	}
	if ps[0].Detail != "PA-7 has 2 open waits that stop the move to In review." || !strings.Contains(ps[0].Fix, "confirm_open_waits") {
		t.Errorf("refusal %q %q", ps[0].Detail, ps[0].Fix)
	}
	b, _ := json.Marshal(ps[0].Extra["waits"])
	if !strings.Contains(string(b), `"id":"w_1"`) || !strings.Contains(string(b), `"id":"w_3"`) || strings.Contains(string(b), "w_2") {
		t.Errorf("waits as sent: %s", b)
	}

	// A human in a web session confirms past them, on the record.
	r = Evaluate(cfg, ticketIn("in-progress", have), Move{To: "in-review", ConfirmOpenWaits: true}, humanWeb, f)
	if !r.OK() || !reflect.DeepEqual(r.Confirmed, []Wait{waits[0], waits[2]}) || len(r.Blocked) != 0 {
		t.Errorf("confirmed by a human: %q, confirmed %v, blocked %v", r.Code, r.Confirmed, r.Blocked)
	}
	// An agent, or a human through a token, cannot.
	for _, who := range []Mover{agent, humanCLI} {
		r = Evaluate(cfg, ticketIn("in-progress", have), Move{To: "in-review", ConfirmOpenWaits: true}, who, f)
		if r.Code != problem.CodeBlocked || len(r.Confirmed) != 0 {
			t.Errorf("confirmed by %s (web %v): %q, confirmed %v", who.Kind, who.Web, r.Code, r.Confirmed)
		}
	}
	// Missing fields come first, with the waits still reported.
	r = Evaluate(cfg, ticketIn("in-progress", nil), Move{To: "in-review"}, agent, f)
	if r.Code != problem.CodeRequiredFieldsMissing {
		t.Errorf("missing fields and waits: code %q", r.Code)
	}
	if got := codes(r.Violations); !reflect.DeepEqual(got, []string{"required_fields_missing:fields.head_revision",
		"required_fields_missing:fields.verification", "blocked:waits"}) {
		t.Errorf("violations %v", got)
	}
	if ps := r.Problems(cfg, 5); len(ps) != 2 || ps[0].Code != problem.CodeRequiredFieldsMissing || ps[1].Code != problem.CodeBlocked {
		t.Errorf("problems %v", ps)
	}
	// An edge without no_open_waits ignores waits.
	if r := Evaluate(cfg, ticketIn("in-review", nil), Move{To: "in-progress"}, agent, f); !r.OK() {
		t.Errorf("in-review → in-progress with waits: %q", r.Code)
	}
	// The approval wait of an awaits_human state does not stop the move
	// out of it, which satisfies it (appendix A5); other waits still do.
	approval := Facts{OpenWaits: []Wait{{ID: "w_9", Kind: "approval", Since: 5}}}
	if r := Evaluate(cfg, ticketIn("awaiting-approval", nil), Move{To: "approved"}, humanWeb, approval); !r.OK() {
		t.Errorf("approve with its own approval wait open: %q %v", r.Code, codes(r.Violations))
	}
	approval.OpenWaits = append(approval.OpenWaits, Wait{ID: "w_10", Kind: "decision", Since: 6})
	if r := Evaluate(cfg, ticketIn("awaiting-approval", nil), Move{To: "approved"}, humanWeb, approval); r.Code != problem.CodeBlocked ||
		len(r.Blocked) != 1 || r.Blocked[0].ID != "w_10" {
		t.Errorf("approve with a decision wait open: %q %v", r.Code, r.Blocked)
	}
	// One wait: singular wording.
	r = Evaluate(cfg, ticketIn("ready", nil), Move{To: "in-progress"}, humanWeb, Facts{OpenWaits: waits[:1]})
	if ps := r.Problems(cfg, 2); len(ps) != 1 || ps[0].Detail != "PA-7 has 1 open wait that stops the move to In progress." {
		t.Errorf("one wait: %+v", ps)
	}
}

// TestNoOpenFindingsBlock: an edge's no_open guard refuses the move while
// findings of the named severities, items or questions are open, reported
// with the other broken rules. Facts are made up: slice 1 has none. Guard:
// no_open.
func TestNoOpenFindingsBlock(t *testing.T) {
	cfg := Basic()
	f := Facts{OpenFindings: map[string]int{"blocker": 2, "minor": 3}, ReviewedByOther: true}
	r := Evaluate(cfg, ticketIn("in-review", nil), Move{To: "awaiting-approval"}, agent, f)
	if r.Code != problem.CodeBlocked || !reflect.DeepEqual(r.Open, map[string]int{"findings.blocker": 2}) {
		t.Fatalf("code %q, open %v", r.Code, r.Open)
	}
	ps := r.Problems(cfg, 4)
	if len(ps) != 1 || ps[0].Detail != "PA-7 has 2 blocker findings open that stop the move to Awaiting approval." {
		t.Errorf("problems %+v", ps)
	}
	// Only the named severities count.
	if r := Evaluate(cfg, ticketIn("in-review", nil), Move{To: "awaiting-approval"}, agent, Facts{OpenFindings: map[string]int{"minor": 3}, ReviewedByOther: true}); !r.OK() {
		t.Errorf("minor findings only: %q", r.Code)
	}
	// Items and questions, where the edge names them.
	cfg.Workflow.Transitions[3].Guards.NoOpen = &NoOpen{Items: true, Questions: true}
	r = Evaluate(cfg, ticketIn("in-review", nil), Move{To: "in-progress"}, agent, Facts{OpenItems: 1, OpenQuestions: 2, UnverifiedItems: 4, HoldsClaim: true})
	if r.Code != problem.CodeBlocked || r.Violations[0].Detail != "PA-7 has 1 item and 2 questions open that stop the move to In progress." {
		t.Errorf("items and questions: %q %v", r.Code, r.Violations)
	}
	// true counts a done item without evidence as closed; "unverified"
	// counts it as open (F2), as the Basic seed's move into
	// awaiting-approval does.
	if r := Evaluate(cfg, ticketIn("in-review", nil), Move{To: "in-progress"}, agent, Facts{UnverifiedItems: 4, HoldsClaim: true}); !r.OK() {
		t.Errorf("items true, done without evidence: %q %v", r.Code, r.Violations)
	}
	cfg.Workflow.Transitions[3].Guards.NoOpen = &NoOpen{Items: NoOpenItemsUnverified}
	r = Evaluate(cfg, ticketIn("in-review", nil), Move{To: "in-progress"}, agent, Facts{UnverifiedItems: 1, HoldsClaim: true})
	if r.Code != problem.CodeBlocked || r.Open[OpenItemsUnverified] != 1 ||
		r.Violations[0].Detail != "PA-7 has 1 item done without evidence that stops the move to In progress." {
		t.Errorf("unverified: %q %v %v", r.Code, r.Open, r.Violations)
	}
	r = Evaluate(cfg, ticketIn("in-review", nil), Move{To: "in-progress"}, agent, Facts{OpenItems: 2, UnverifiedItems: 1, HoldsClaim: true})
	if r.Code != problem.CodeBlocked || r.Violations[0].Detail != "PA-7 has 2 items open, and 1 item done without evidence that stop the move to In progress." {
		t.Errorf("open and unverified: %q %v", r.Code, r.Violations)
	}
	// The seed puts it on the move into awaiting-approval.
	basic := Basic()
	if on, unverified := basic.Workflow.Transitions[4].Guards.NoOpen.ItemsRule(); !on || !unverified {
		t.Errorf("the seed's in-review → awaiting-approval: no_open.items %v", basic.Workflow.Transitions[4].Guards.NoOpen.Items)
	}
}

// TestNoOpenItemsValues: no_open.items is true, false or "unverified";
// anything else is a config problem.
func TestNoOpenItemsValues(t *testing.T) {
	for _, c := range []struct {
		items any
		ok    bool
	}{{true, true}, {false, true}, {nil, true}, {NoOpenItemsUnverified, true}, {"all", false}, {float64(1), false}} {
		cfg := Basic()
		cfg.Workflow.Transitions[3].Guards.NoOpen = &NoOpen{Items: c.items}
		var bad []string
		for _, x := range Validate(cfg) {
			bad = append(bad, x.Field)
		}
		if got := len(bad) == 0; got != c.ok {
			t.Errorf("items %v: problems at %v", c.items, bad)
		}
	}
}

// TestPendingGuardsSlice3 pins the pending ledger empty (slice 3 plan,
// section 4): the claim, the lease and the WIP limits that count claims
// are judged at stage 8, stage 10 and claim.take, and the review by
// another actor at stage 10, so a move records none of them. The summary,
// summary-edit and hand-off guards, the column WIP limit and the approval
// wait of a state that awaits a human are real too.
func TestPendingGuardsSlice3(t *testing.T) {
	if PendingGuards == nil || len(PendingGuards) != 0 {
		t.Fatalf("the pending ledger is %#v; want []", PendingGuards)
	}

	// A workflow that uses every guard on one edge, into an active state
	// that awaits a human, with a column limit and a required summary
	// field: every guard is met, and the move records nothing pending.
	cfg := Basic()
	cfg.Workflow.States[3].RequiredFields = []string{"summary.status", "head_revision"}
	cfg.Workflow.States[3].AwaitsHuman = true
	cfg.Workflow.States[3].Category = CategoryActive
	cfg.Columns = map[string]Column{"in-review": {WIP: 3}}
	e := &cfg.Workflow.Transitions[2] // in-progress → in-review
	e.Guards = Guards{RequiresClaim: true, RequiresSummaryEdit: true, RequiresHandoff: true, ReviewByOther: true}
	tk := ticketIn("in-progress", map[string]any{"head_revision": "9c41e7a"})
	tk.Summary = map[string]string{"status": "F3 fixed in 9c41e7a."}
	f := Facts{SummaryEdited: true, HandoffSince: true, InState: map[string]int{"in-review": 2}, HoldsClaim: true, ReviewedByOther: true}
	for _, who := range []Mover{agent, humanWeb, humanCLI} {
		r := Evaluate(cfg, tk, Move{To: "in-review"}, who, f)
		if !r.OK() {
			t.Fatalf("%s: refused %q %v", who.Kind, r.Code, codes(r.Violations))
		}
		if r.Pending == nil || len(r.Pending) != 0 {
			t.Errorf("%s (web %v): pending %#v, want []", who.Kind, who.Web, r.Pending)
		}
		if next := Next(cfg, tk, who, f); len(next[0].Pending) != 0 {
			t.Errorf("%s: next_transitions pending %v, want none", who.Kind, next[0].Pending)
		}
	}
	for _, real := range []string{"summary", "summary.status", "requires_summary_edit", "requires_handoff", "requires_claim", "review_by_other", "wip", "lease"} {
		if contains(PendingGuards, real) {
			t.Errorf("%s is real from slice 2a, but still in the ledger", real)
		}
	}
	// A move with no pending guard records an empty list, not null.
	r := Evaluate(cfg, ticketIn("approved", map[string]any{"merged_revision": "9c41e7a"}), Move{To: "done"}, agent, Facts{})
	if !r.OK() || r.Pending == nil || len(r.Pending) != 0 {
		t.Errorf("approved → done: %q, pending %#v", r.Code, r.Pending)
	}
}

// TestReviewByOther: an edge that requires review_by_other binds every
// mover (slice 3 plan, ruling 5). Without a qualifying review the move is
// refused review_required, ranked after items_unsettled and before an
// open wait, and next_transitions names "review"; with one it passes; a
// person in a web session may confirm past it, which the result marks
// self-reviewed, and nobody else may. Guard: review_by_other.
func TestReviewByOther(t *testing.T) {
	cfg := Basic()
	for i, e := range cfg.Workflow.Transitions {
		if e.To == "awaiting-approval" { // Basic ships with it off (R302)
			cfg.Workflow.Transitions[i].Guards.ReviewByOther = true
		}
	}
	tk := filledTicket(cfg, "in-review")
	for _, who := range []Mover{agent, humanWeb, humanCLI} {
		r := Evaluate(cfg, tk, Move{To: "awaiting-approval"}, who, Facts{HoldsClaim: true})
		if r.Code != problem.CodeReviewRequired {
			t.Errorf("%s (web %v) without a review: %q %v, want review_required", who.Kind, who.Web, r.Code, codes(r.Violations))
		}
		if next := Next(cfg, tk, who, Facts{HoldsClaim: true}); !hasTarget(next, "awaiting-approval", "review") {
			t.Errorf("%s: next_transitions %+v do not name the review", who.Kind, next)
		}
		if r := Evaluate(cfg, tk, Move{To: "awaiting-approval"}, who, Facts{HoldsClaim: true, ReviewedByOther: true}); !r.OK() || r.SelfReviewed {
			t.Errorf("%s with a review: %q %v, self-reviewed %v", who.Kind, r.Code, codes(r.Violations), r.SelfReviewed)
		}
		r = Evaluate(cfg, tk, Move{To: "awaiting-approval", ConfirmReview: true}, who, Facts{HoldsClaim: true})
		if mayConfirm := who.Kind == KindHuman && who.Web; r.OK() != mayConfirm || r.SelfReviewed != mayConfirm {
			t.Errorf("%s (web %v) confirming: %q, self-reviewed %v", who.Kind, who.Web, r.Code, r.SelfReviewed)
		}
	}
	// An edge without the guard asks for no review.
	if r := Evaluate(cfg, filledTicket(cfg, "in-review"), Move{To: "in-progress"}, agent, Facts{HoldsClaim: true}); !r.OK() {
		t.Errorf("in-review → in-progress: %q", r.Code)
	}
	// Its place in stage 10's order: after blocked, since a READY review
	// comes once the blocking findings are closed, and before a full
	// column.
	f := Facts{HoldsClaim: true, OpenFindings: map[string]int{"blocker": 1}}
	if r := Evaluate(cfg, tk, Move{To: "awaiting-approval"}, agent, f); !reflect.DeepEqual(codes(r.Violations), []string{"blocked:no_open", "review_required:review"}) ||
		r.Code != problem.CodeBlocked {
		t.Errorf("an open blocker without a review: %q %v, want blocked, then review_required", r.Code, codes(r.Violations))
	}
	if ViolationRank(problem.CodeReviewRequired) != ViolationRank(problem.CodeBlocked)+1 ||
		ViolationRank(problem.CodeWIPLimitReached) != ViolationRank(problem.CodeReviewRequired)+1 {
		t.Errorf("review_required ranks %d, between blocked (%d) and wip_limit_reached (%d)", ViolationRank(problem.CodeReviewRequired),
			ViolationRank(problem.CodeBlocked), ViolationRank(problem.CodeWIPLimitReached))
	}
}

// hasTarget reports whether next lists a move to state that needs need.
func hasTarget(next []Target, state, need string) bool {
	for _, tg := range next {
		if tg.To == state {
			return contains(tg.Needs, need)
		}
	}
	return false
}

// TestAuthorityGuardsReported: the edge's human_only and allowed_roles
// guards are reported for stage 7, which the ticket package checks before
// the version; the evaluator itself refuses nothing for them.
func TestAuthorityGuardsReported(t *testing.T) {
	cfg := Basic()
	cfg.Workflow.Transitions[3].Guards.AllowedRoles = []string{"reviewer", "owner"}
	r := Evaluate(cfg, ticketIn("in-review", nil), Move{To: "in-progress"}, agent, Facts{HoldsClaim: true})
	if !r.OK() || !reflect.DeepEqual(r.AllowedRoles, []string{"reviewer", "owner"}) || r.HumanOnly {
		t.Errorf("allowed roles: %q %v %v", r.Code, r.AllowedRoles, r.HumanOnly)
	}
	have := map[string]any{"head_revision": "9c41e7a", "verification": []any{map[string]any{"check": "c", "result": "r", "evidence": "e"}}}
	r = Evaluate(cfg, ticketIn("awaiting-approval", have), Move{To: "in-review"}, agent, Facts{HoldsClaim: true})
	if !r.OK() || !r.HumanOnly || r.HumanRule != "Moving PA-7 to in-review" || r.Edge.Label != "reject" {
		t.Errorf("reject: %q %v %q %+v", r.Code, r.HumanOnly, r.HumanRule, r.Edge)
	}
	if r.AllowedRoles != nil {
		t.Errorf("no allowed roles on reject: %v", r.AllowedRoles)
	}
}

// TestNextNamesRoles: a move's targets, as next_transitions and a
// transition_not_allowed refusal list them, name the edge's allowed_roles,
// so a mover is not told a target needs nothing and then refused
// role_not_held (finding semantics-allowed-targets-omit-roles).
func TestNextNamesRoles(t *testing.T) {
	cfg := Basic()
	cfg.Workflow.Transitions[3].Guards.AllowedRoles = []string{"reviewer", "owner"}
	for _, tg := range Next(cfg, ticketIn("in-review", nil), agent, Facts{}) {
		switch tg.To {
		case "in-progress":
			if !reflect.DeepEqual(tg.Roles, []string{"reviewer", "owner"}) {
				t.Errorf("in-progress: roles %v; want the edge's allowed_roles", tg.Roles)
			}
		default:
			if tg.Roles != nil {
				t.Errorf("%s: roles %v; the edge has none", tg.To, tg.Roles)
			}
		}
	}
}

// TestApprovingEdges (slice 2c plan, ruling 29): the edges that approve a
// ticket in a state that awaits a human are its human-only edges out to a
// state neither done nor closed, in the config's order; the wait is owed by
// any human when one of them names no roles, else by their roles' union.
// A state that awaits a human with none is a config problem,
// approval_no_exit (P-06). Guard approval_no_exit.
func TestApprovingEdges(t *testing.T) {
	cfg := Basic()
	var labels []string
	for _, e := range cfg.ApprovingEdges("awaiting-approval") {
		labels = append(labels, e.Label)
	}
	if !reflect.DeepEqual(labels, []string{"approve", "reject"}) {
		t.Fatalf("Basic's approving edges: %v", labels)
	}
	if anyHuman, roles := cfg.ApprovalOwedBy("awaiting-approval"); !anyHuman || roles != nil {
		t.Errorf("Basic's approval: any_human %v, roles %v", anyHuman, roles)
	}
	// Different roles on approve and reject: their union.
	cfg.Workflow.Transitions[5].Guards.AllowedRoles = []string{"owner"}
	cfg.Workflow.Transitions[6].Guards.AllowedRoles = []string{"reviewer", "owner"}
	if anyHuman, roles := cfg.ApprovalOwedBy("awaiting-approval"); anyHuman || !reflect.DeepEqual(roles, []string{"owner", "reviewer"}) {
		t.Errorf("roles on both edges: any_human %v, roles %v", anyHuman, roles)
	}
	if vs := Validate(cfg); len(vs) > 0 {
		t.Fatalf("roles on both edges: %+v", vs)
	}
	// Neither approve nor reject human-only: only wont-fix leaves, which
	// closes the ticket.
	cfg = Basic()
	cfg.Workflow.Transitions[5].Guards.HumanOnly = false
	cfg.Workflow.Transitions[6].Guards.HumanOnly = false
	var got []problem.Violation
	for _, x := range Validate(cfg) {
		if x.Code == problem.CodeApprovalNoExit {
			got = append(got, x)
		}
	}
	if len(got) != 1 || got[0].Field != "workflow.states[4].awaits_human" {
		t.Fatalf("no approving edge: %+v", got)
	}
}

// TestApprovalOwedByForward: a workspace that opens Approve to agents
// (awaiting-approval → approved no longer human-only) keeps Approve as the
// forward move, and its wait is owed by Approve's roles with Reject's, as
// the web's approval card asks. Guard approval_owed_forward.
func TestApprovalOwedByForward(t *testing.T) {
	cfg := Basic()
	cfg.Workflow.Transitions[5].Guards.HumanOnly = false
	cfg.Workflow.Transitions[5].Guards.AllowedRoles = []string{"lead"}
	cfg.Workflow.Transitions[6].Guards.AllowedRoles = []string{"approver"}
	if fwd, ok := cfg.ForwardApproval("awaiting-approval"); !ok || fwd.To != "approved" {
		t.Fatalf("the forward move: %+v %v", fwd, ok)
	}
	if anyHuman, roles := cfg.ApprovalOwedBy("awaiting-approval"); anyHuman || !reflect.DeepEqual(roles, []string{"approver", "lead"}) {
		t.Errorf("Approve open to agents: any_human %v, roles %v", anyHuman, roles)
	}
	// A move back is never the forward one; a closed state neither.
	if _, ok := cfg.ForwardApproval("done"); ok {
		t.Errorf("done has a forward approving move")
	}
	if vs := Validate(cfg); len(vs) > 0 {
		t.Fatalf("Approve open to agents: %+v", vs)
	}
}
