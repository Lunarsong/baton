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
	"baton/internal/lint"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The address somebody had let pass the rule against addresses, which a
// redaction then takes out of a ticket.
const address = "Rosa.Quill@customer.example"

// allowText adds an allow entry to PA and returns its id.
func allowText(t *testing.T, w *apitest.World, rule, kind, pattern string) string {
	t.Helper()
	var out api.LintAllowAddOut
	w.Lead().Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": rule, "kind": kind, "pattern": pattern, "reason": "A customer", "idempotency_key": lint.PatternHash(pattern)}).
		WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Allow.ID
}

// addressTicket is a ticket whose goal holds the address, with its target.
func addressTicket(t *testing.T, w *apitest.World) any {
	t.Helper()
	var tk api.TicketCreateOut
	w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Receipts", "summary": body{"goal": "Send the receipts to " + address + " again.", "notes": "Nothing is allowed here."}}).
		WantStatus(t, http.StatusCreated).JSON(t, &tk)
	return body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}
}

// addressTicket2 is another text with the name alone, which nothing else holds.
func addressTicket2(t *testing.T, w *apitest.World) any {
	t.Helper()
	var tk api.TicketCreateOut
	w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Quill", "summary": body{"goal": "Quill asked twice."}}).
		WantStatus(t, http.StatusCreated).JSON(t, &tk)
	return body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}
}

// planned and applied are the two answers that name what keeps the words, with
// each answer as it was sent.
func planned(t *testing.T, w *apitest.World, targets ...any) (api.RedactionPlanOut, string) {
	t.Helper()
	var out api.RedactionPlanOut
	r := w.Lead().Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK)
	r.JSON(t, &out)
	return out, string(r.Body)
}

func applied(t *testing.T, w *apitest.World, asOf int64, targets ...any) (api.RedactionAck, string) {
	t.Helper()
	var out api.RedactionApplyOut
	r := w.Lead().Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "an address", "idempotency_key": fmt.Sprint("x", asOf), "as_of_seq": asOf}).WantStatus(t, http.StatusCreated)
	r.JSON(t, &out)
	return out.Redaction, string(r.Body)
}

// An allow entry made of an address keeps it on the Lint page, where every
// member reads it: the plan and the redaction of a text that held it name the
// entry, by its id and the rule it passes, never by its text. One for any
// address, one that the text doesn't hold and a removed one are not named.
// Guards redact_kept_by_allow, redact_plan_lint, redact_allow_by_id.
func TestWordsAnAllowedTextKeeps(t *testing.T) {
	redact.RuleLook(t, time.Hour) // whatever the computer's speed
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		want := []string{
			allowText(t, w, "email", "literal", strings.ToLower(address)),
			allowText(t, w, "email", "re2", `(?i)\brosa\.quill@customer\.example\b`),
			allowText(t, w, "email", "literal", "never: send the receipts to "+strings.ToLower(address)+" again."),
		}
		slices.Sort(want)
		not := []string{
			allowText(t, w, "email", "re2", `[a-z]+@partner\.example`),
			allowText(t, w, "email", "re2", `(?i)[a-z.]+@customer\.[a-z]+`),
			allowText(t, w, "email", "literal", "help@partner.example"),
			allowText(t, w, "email", "literal", address), // removed below
		}
		w.Lead().Call("lint_allow.remove", apitest.P{"ws": apitest.PA, "id": not[3]}, body{"reason": "Not needed", "expected_version": 1, "idempotency_key": "r"}).WantStatus(t, http.StatusOK)
		target := addressTicket(t, w)

		plan, sentPlan := planned(t, w, target)
		ack, sentAck := applied(t, w, plan.AsOfSeq, target)
		for name, got := range map[string][]api.RedactionAllow{"plan": plan.LintAllow, "redaction": ack.LintAllow} {
			if len(got) == 0 || got[0].Rule != "email" {
				t.Errorf("the %s does not say which rule the entry's text passes: %+v", name, got)
			}
		}
		for _, o := range plan.Occurrences {
			if o.Object == "lint_allow" && o.ID != not[3] {
				t.Errorf("the plan offers to redact active allow entry %s, which only an edit changes", o.ID)
			}
		}
		for name, sent := range map[string]string{"plan": sentPlan, "redaction": sentAck} {
			_, list, _ := strings.Cut(sent, `"lint_allow":`)
			list, _, _ = strings.Cut(list, "]")
			for _, id := range want {
				if !strings.Contains(list, id) {
					t.Errorf("the %s does not name allow entry %s, which holds the address: %s", name, id, sent)
				}
			}
			for _, id := range not {
				if strings.Contains(list, id) {
					t.Errorf("the %s names allow entry %s, which does not hold the address, or is removed: %s", name, id, sent)
				}
			}
			if !strings.Contains(sent, `"lint_allow_count":3`) {
				t.Errorf("the %s does not count 3 allow entries: %s", name, sent)
			}
			if strings.Contains(strings.ToLower(sent), "quill") {
				t.Errorf("the %s quotes an allowed text: %s", name, sent)
			}
		}
	})
}

// An allow entry or lint rule removed before keeps the words in its row, where
// no operation changes them: the plan offers its pattern as another place,
// whatever its length, and ticking it takes them out. One that holds none of
// the words is not offered. Guard redact_kept_removed.
func TestRemovedLintOfferedToRedact(t *testing.T) {
	redact.RuleLook(t, time.Hour)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		entry := allowText(t, w, "email", "literal", address)
		other := allowText(t, w, "email", "literal", "help@partner.example")
		target := addressTicket(t, w)
		rule := addRule(t, w, "a-name", "literal", "Quill")
		for _, p := range []struct{ op, id string }{{"lint_allow.remove", entry}, {"lint_allow.remove", other}, {"lint_rule.remove", rule.ID}} {
			w.Lead().Call(p.op, apitest.P{"ws": apitest.PA, "id": p.id}, body{"reason": "Not needed", "expected_version": 1, "idempotency_key": p.id}).WantStatus(t, http.StatusOK)
		}
		plan, sent := planned(t, w, target)
		if plan.LintAllowCount != 0 || plan.LintRulesCount != 0 {
			t.Errorf("the plan names what is removed as if it could be edited: %s", sent)
		}
		want := []string{"lint_rule " + rule.ID + " pattern [0 5]", "lint_allow " + entry + " pattern [0 27]"}
		var got []string
		targets := []any{target}
		for _, o := range plan.Occurrences {
			got = append(got, fmt.Sprintln(o.Object, o.ID, o.Field, o.Span))
			got[len(got)-1] = strings.TrimSpace(got[len(got)-1])
			targets = append(targets, body{"object": o.Object, "id": o.ID, "field": o.Field})
		}
		if !slices.Equal(got, want) || plan.OccurrencesCount != len(want) {
			t.Fatalf("the plan offers %d other places, %q, want %q", plan.OccurrencesCount, got, want)
		}
		// Named as targets, they are not offered as other places as well.
		all, sent := planned(t, w, targets...)
		for _, o := range all.Occurrences {
			if o.ID == entry || o.ID == rule.ID {
				t.Errorf("the plan offers a target as another place: %s", sent)
			}
		}
		ack, _ := applied(t, w, plan.AsOfSeq, targets...)
		for _, op := range []string{"lint_rule.get", "lint_allow.get"} {
			id := entry
			if op == "lint_rule.get" {
				id = rule.ID
			}
			r := string(w.Lead().Call(op, apitest.P{"ws": apitest.PA, "id": id}, nil).WantStatus(t, http.StatusOK).Body)
			if strings.Contains(strings.ToLower(r), "quill") || !strings.Contains(r, ack.Marker) {
				t.Errorf("%s still reads the words: %s", op, r)
			}
		}
		// Redacted, it is not offered again to who redacts the same words elsewhere.
		if again, sent := planned(t, w, addressTicket2(t, w)); again.OccurrencesCount != 0 {
			t.Errorf("a removed entry already redacted is offered again: %s", sent)
		}
		w.Check(t)
		w.Audit(t)
	})
}

// No page lists a removed rule or allow entry, so the plan offers each that
// holds the words before other texts that do, which may be more than it names.
func TestRemovedLintOfferedAmongMany(t *testing.T) {
	redact.RuleLook(t, time.Hour)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		allowText(t, w, "email", "literal", "@customer.example")
		want := []string{addRule(t, w, "a-name", "literal", "Quill").ID, allowText(t, w, "email", "literal", address)}
		for i, op := range []string{"lint_rule.remove", "lint_allow.remove"} {
			w.Lead().Call(op, apitest.P{"ws": apitest.PA, "id": want[i]}, body{"reason": "Not needed", "expected_version": 1, "idempotency_key": op}).WantStatus(t, http.StatusOK)
		}
		// The entry holds this target's whole text, so the plan's search for
		// that finds it too: it is offered once.
		var tk api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Receipts", "summary": body{"goal": address}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		target := body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}
		for range api.RedactionPlacesMax {
			addressTicket(t, w)
		}
		plan, sent := planned(t, w, target)
		var got []string
		for _, o := range plan.Occurrences {
			if o.Object == "lint_rule" || o.Object == "lint_allow" {
				got = append(got, o.ID)
			}
		}
		// Each other ticket is its summary's row and its event.
		if all := 2*api.RedactionPlacesMax + len(want); !slices.Equal(got, want) || len(plan.Occurrences) != api.RedactionPlacesMax || plan.OccurrencesCount != all {
			t.Errorf("of %d other places the plan offers the removed %q, want %q: %s", plan.OccurrencesCount, got, want, sent)
		}
	})
}

// The plan and the redaction name at most five rules and five allow entries,
// count all of them, and say nothing of another workspace's.
func TestLintNamedAtMostFive(t *testing.T) {
	redact.RuleLook(t, time.Hour)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		target := addressTicket(t, w)
		for _, ws := range []string{apitest.PA, apitest.PB} {
			for i := range api.RedactionRulesMax + 1 {
				p := strings.ToLower(address[i:])
				w.Lead().Call("lint_rule.add", apitest.P{"ws": ws}, body{"rule": fmt.Sprint("a-", i), "kind": "literal", "pattern": p, "reason": "A name", "idempotency_key": fmt.Sprint(ws, i)}).WantStatus(t, http.StatusCreated)
				w.Lead().Call("lint_allow.add", apitest.P{"ws": ws}, body{"rule": "email", "kind": "literal", "pattern": p, "reason": "A customer", "idempotency_key": fmt.Sprint(ws, "allow", i)}).WantStatus(t, http.StatusCreated)
			}
		}
		plan, _ := planned(t, w, target)
		ack, _ := applied(t, w, plan.AsOfSeq, target)
		for name, got := range map[string][4]int{
			"plan":      {len(plan.LintRules), plan.LintRulesCount, len(plan.LintAllow), plan.LintAllowCount},
			"redaction": {len(ack.LintRules), ack.LintRulesCount, len(ack.LintAllow), ack.LintAllowCount},
		} {
			if want := [4]int{api.RedactionRulesMax, api.RedactionRulesMax + 1, api.RedactionRulesMax, api.RedactionRulesMax + 1}; got != want {
				t.Errorf("the %s names and counts rules and allow entries as %v, want %v", name, got, want)
			}
		}
	})
}
