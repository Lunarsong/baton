package problem

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Every code carries its status and a fix, and only busy, rate_limited,
// outcome_unknown and lint_rules_changed may be retryable (plan section
// 4's registry rules; rulings R6 and R12; slice 4 plan, ruling 5). Slice 1
// has 29 codes, slice 2a adds 8, slice 2b 13, its follow-up 9 (follow-up
// plan, section 2; ruling R54), slice 2c 7 (slice 2c plan, section 2),
// slice 4 11 (slice 4 plan, ruling 15), slice 2d 1 (items_unsettled),
// ruling R202 1 (install_id_in_use), slice 3 10 (slice 3 plan), ruling
// R224 1 (workspace_not_in_session), arcs 3 (arcs plan, ruling 10; R221
// removed arc_state_not_initial, which nothing declared), ruling R297 2
// (ask_as_question, pictures_not_in_decision), ruling R305 1
// (too_many_sessions), ruling R306 1 (answer_as_note), design documents 7
// (design-docs plan, section 2; R316 D, R319; B1g's doc_not_marked, R351,
// and not_an_agent), ruling R364 1 (workspace_archived), ruling R404 1
// (pages_need_https), ruling R406 1 (weigh_in_only), review 38d 1
// (confirm_adds_no_one), ruling R408 2 (done_when_pull_request,
// outside_tracker) and the find step 8 (find-step plan, appendix G;
// merged_since, R437) BAT-227 1 (choices_as_question) and the coordinator
// powers 1 (own_work) and BAT-318 1 (text_redacted), none of them
// retryable.
func TestEveryCodeHasStatusFixAndRetryRule(t *testing.T) {
	codes := Codes()
	if len(codes) != 123 {
		t.Fatalf("%d codes: %v", len(codes), codes)
	}
	retryable := map[string]bool{CodeBusy: true, CodeRateLimited: true, CodeOutcomeUnknown: true, CodeLintRulesChanged: true}
	for _, c := range codes {
		i, _ := Lookup(c)
		if http.StatusText(i.Status) == "" || i.Status < 400 {
			t.Errorf("%s: status %d", c, i.Status)
		}
		if strings.TrimSpace(i.Fix) == "" {
			t.Errorf("%s: no fix", c)
		}
		if i.MayRetry != retryable[c] {
			t.Errorf("%s: may retry %v", c, i.MayRetry)
		}
		p := New(c, "detail", "")
		if p.Retryable && !retryable[c] {
			t.Errorf("%s: retryable", c)
		}
	}
	for code, want := range map[string]int{
		CodeAccessRequired: 403, CodeCSRFFailed: 403, CodeConfigInvalid: 422, CodeLastAdmin: 422,
		CodeUnsupportedMediaType: 415, CodeOutcomeUnknown: 500, CodeBusy: 503, CodeVersionRequired: 428, CodeQuestionCorrected: 409, CodeClientTooOld: 426,
		CodeNotAuthor: 403, CodeReservedEntryType: 422, CodeEvidenceRequired: 422, CodeSummaryEditRequired: 422,
		CodeHandoffRequired: 422, CodeNotMember: 422, CodeNoEligibleAnswerer: 422, CodeWIPLimitReached: 409,
		CodeHumanOnlyDecision: 403, CodeNotAddressee: 403, CodeSelfAnswer: 403, CodeNotRaiser: 403,
		CodeSupersessionConflict: 409, CodeDecisionClosed: 409, CodeTicketClosed: 422, CodeTooManyWaits: 422,
		CodeFieldImmutable: 422, CodeDeadlineTooSoon: 422, CodeSupersedesOrUnrelatedRequired: 422,
		CodeReasoningRequired: 422, CodeNotDelegable: 422,
		CodePossibleDuplicate: 422, CodeDuplicateOfClosed: 422, CodeDuplicateStateMissing: 422, CodeUseMarkDuplicate: 422,
		CodeMergeKind: 422, CodeMergeNotAllowed: 403, CodeOpenQuestionToPerson: 409, CodeAlreadyAsked: 409,
		CodeEnrolmentDenied: 403, CodeRequestClosed: 409, CodeNotNarrowing: 422, CodeConfirmationRequired: 422,
		CodeAgentExists: 409, CodeNotProposable: 422, CodeProposalMismatch: 422, CodeGrantsDisabled: 403, CodeGrantExceeded: 403, CodeInstallIDInUse: 409,
		CodeNotWaitParty: 403, CodeReservedWaitKind: 422, CodeDependencyCycle: 422, CodeTooManyItems: 422, CodeTooManyLinks: 422,
		CodeNotItemOwner: 403, CodeApprovalNoExit: 422,
		CodeGone: 410, CodeContentRedacted: 422, CodeLintRulesChanged: 409, CodeLintPatternInvalid: 422, CodeTemplateInvalid: 422,
		CodeRedactionTooLarge: 422, CodeStorageUnavailable: 503, CodeAttachmentInUse: 409, CodeWithdrawWindowClosed: 409,
		CodeQuotaExceeded: 507, CodeStorageFull: 507, CodeTooManySessions: 422,
	} {
		if i, ok := Lookup(code); !ok || i.Status != want {
			t.Errorf("%s: status %d, want %d", code, i.Status, want)
		}
	}
	if OutcomeUnknown("op", false).Retryable || !OutcomeUnknown("op", true).Retryable {
		t.Error("outcome_unknown must be retryable exactly when the request carried a key (R6)")
	}
	defer func() {
		if recover() == nil {
			t.Error("New accepted an unknown code")
		}
	}()
	New("no_such_code", "", "")
}

// Every 403 carries who_can (plan section 4), with actors as a list even
// when it names none.
func TestEvery403HasWhoCan(t *testing.T) {
	who := WhoCan{Kind: "human", Credential: "web_session", Access: []string{"admin", "member"}, Actors: []string{"lead"}}
	for _, p := range []*Problem{
		ConnectionMismatch("d", "", who), RoleNotHeld("d", who), ScopeMissing("write", who), HumanOnly("d", who),
		AccessRequired("d", WhoCan{Credential: "web_session"}), CSRFFailed("d"), NotAuthor("d", who),
		HumanOnlyDecision("d", who), NotAddressee("d", who), SelfAnswer("d", who), NotRaiser("d", who),
		EnrolmentDenied("d", "Not ours", who), GrantsDisabled("d", who), GrantExceeded("d", []Violation{{Code: CodeGrantExceeded, Field: "scopes"}}, who),
		NotWaitParty("d", who), NotItemOwner("d", who),
	} {
		if p.Status != 403 || p.WhoCan == nil {
			t.Errorf("%s: status %d, who_can %v", p.Code, p.Status, p.WhoCan)
			continue
		}
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `"who_can":{`) || !strings.Contains(string(b), `"actors":[`) {
			t.Errorf("%s: %s", p.Code, b)
		}
	}
	if fix := HumanOnly("d", who).Fix; fix != "A human does this in the web UI; ask lead." {
		t.Errorf("fix %q", fix)
	}
}

// A problem document lists its fixed members first, in a fixed order, then
// its extra members by name, and a client reads it back unchanged.
func TestProblemDocument(t *testing.T) {
	p := VersionConflict("PA-7 is at version 3; you sent 2.", map[string]any{"version": 3},
		[]EventRef{{Seq: 9, Type: "ticket.updated", At: 1, Actor: map[string]any{"handle": "impl-1"}, Yours: true}}, "")
	p = p.With("zeta", 1).With("alpha", "a")
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"urn:baton:problem:version_conflict","title":"Conflict","status":409,"code":"version_conflict",` +
		`"detail":"PA-7 is at version 3; you sent 2.","fix":"Merge your change into 'current' and resend with its version.",` +
		`"retryable":false,"current":{"version":3},"events_since":[{"seq":9,"type":"ticket.updated","at":1,"actor":{"handle":"impl-1"},"yours":true}],` +
		`"alpha":"a","resolution":"merge","zeta":1}`
	if string(b) != want {
		t.Fatalf("\n got %s\nwant %s", b, want)
	}
	var back Problem
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	b2, _ := json.Marshal(&back)
	if string(b2) != want {
		t.Fatalf("round trip:\n got %s\nwant %s", b2, want)
	}
	if _, err := json.Marshal(New(CodeNotFound, "d", "").With("code", "x")); err == nil {
		t.Fatal("an extra member shadowed a fixed one")
	}
	if CodeOf(nil) != "" || CodeOf(p) != CodeVersionConflict || CodeOf(json.Unmarshal([]byte("x"), &back)) != CodeInternal {
		t.Fatal("CodeOf")
	}
}
