package redact_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// A lint rule made of a secret, to refuse it, keeps the secret in the
// database: a redaction of a text that held it names the rule, by its id
// alone. A rule that says what any key looks like, one that matches nothing
// there, a removed one and another workspace's are not named. Guard
// redact_kept_by_rule.
func TestWordsALintRuleKeeps(t *testing.T) {
	const word = "Partner-Staging.7"
	redact.RuleLook(t, time.Hour) // whatever the computer's speed
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		// What was written before the rules were, in each of two texts.
		var tk api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Receipts", "summary": body{"goal": "The receipts match on " + word + " alone.", "notes": "Key qk_0123456789 is in use."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		add := func(ws, rule, kind, pattern string, confidential bool) string {
			t.Helper()
			var out api.LintRuleAddOut
			lead.Call("lint_rule.add", apitest.P{"ws": ws}, body{"rule": rule, "kind": kind, "pattern": pattern, "confidential": confidential, "reason": "A name", "idempotency_key": ws + rule}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Rule.ID
		}
		add(apitest.PA, "a-literal", "literal", strings.ToLower(word), true)
		add(apitest.PA, "b-expression", "re2", `(?i)\bpartner-staging\.7\b`, false)
		add(apitest.PA, "c-sentence", "literal", "never: the receipts match on "+strings.ToLower(word)+" alone.", false)
		add(apitest.PA, "d-any-key", "re2", `qk_[0-9]{10}`, false)
		add(apitest.PA, "e-other", "literal", "quillfeather", false)
		removed := add(apitest.PA, "f-removed", "literal", word, false)
		lead.Call("lint_rule.remove", apitest.P{"ws": apitest.PA, "id": removed}, body{"reason": "Not needed", "expected_version": 1, "idempotency_key": "r"}).WantStatus(t, http.StatusOK)

		redact := func(field string) (api.RedactionAck, string) {
			t.Helper()
			targets := []any{body{"object": "summary", "id": tk.Ticket.Key, "field": field}}
			var plan api.RedactionPlanOut
			lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			var out api.RedactionApplyOut
			r := lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a name", "idempotency_key": "x" + field, "as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated)
			r.JSON(t, &out)
			return out.Redaction, string(r.Body)
		}
		ack, sent := redact("goal")
		if want := []string{"a-literal", "b-expression", "c-sentence"}; !slices.Equal(ack.LintRules, want) || ack.LintRulesCount != len(want) {
			t.Errorf("the redaction names %d rules, %v, want %v", ack.LintRulesCount, ack.LintRules, want)
		}
		if strings.Contains(strings.ToLower(sent), "partner") {
			t.Errorf("the answer quotes a pattern: %s", sent)
		}
		if ack, _ := redact("notes"); len(ack.LintRules) != 0 || ack.LintRulesCount != 0 {
			t.Errorf("a redaction of what no rule holds names %d, %v", ack.LintRulesCount, ack.LintRules)
		}
	})
}

// With no time left for the expressions of a workspace's rules, a redaction
// goes on, and names the literals.
func TestRulesPastTheirTime(t *testing.T) {
	redact.RuleLook(t, 0)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		target := busyTicket(t, w, "Receipts")[0]
		for kind, pattern := range map[string]string{"literal": "fjörd", "re2": `(?i)fjörd`} {
			w.Lead().Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "a-" + kind, "kind": kind, "pattern": pattern, "reason": "A name", "idempotency_key": kind}).WantStatus(t, http.StatusCreated)
		}
		var plan api.RedactionPlanOut
		w.Lead().Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": []any{target}}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		var out api.RedactionApplyOut
		w.Lead().Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": []any{target}, "reason": "a name", "idempotency_key": "x", "as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		if got := out.Redaction.LintRules; !slices.Equal(got, []string{"a-literal"}) {
			t.Errorf("the redaction names %v, want the literal alone", got)
		}
	})
}

// The answer of a redaction stays within its size with every rule it names at
// its longest.
func TestAckWithLongRuleNames(t *testing.T) {
	ack := api.RedactionAck{ID: "rd_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Marker: strings.Repeat("m", api.RedactionMarkerMax), LintRulesCount: 1_000_000,
		Counts:  api.RedactionCounts{Rows: 1_000_000, Events: 1_000_000, Copies: 1_000_000, Responses: 1_000_000, Files: 1_000_000, Pictures: 1_000_000},
		OldText: api.RedactionOldText{State: api.OldTextFailing, NotCleared: new(1_000_000), RuleEdits: 1_000_000, FailingSince: 9_999_999_999_999}}
	for i := range api.RedactionRulesMax {
		ack.LintRules = append(ack.LintRules, fmt.Sprint(i)+strings.Repeat("r", 39))
	}
	if n := core.EncodedLen(api.RedactionApplyOut{Redaction: ack, EventSeq: 1 << 60}); n > api.RedactionAckMax {
		t.Errorf("%d bytes with no observer's line, want at most %d", n, api.RedactionAckMax)
	}
}
