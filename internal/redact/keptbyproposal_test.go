package redact_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/redact"
	"baton/internal/store"
	"baton/internal/testenv"
)

// askAllow has an agent ask for an allowed text in PA, and returns the
// request's key.
func askAllow(t *testing.T, agent *apitest.Client, kind, pattern string) string {
	t.Helper()
	var out api.ProposalCreateOut
	agent.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": fmt.Sprintf("ask-%x", pattern), "operation": "lint_allow.add",
		"params": body{"ws": apitest.PA}, "body": body{"rule": "email", "kind": kind, "pattern": pattern, "reason": "A customer"},
		"reason": "The receipts name the customer."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Proposal.Key
}

// approval is what an approver of the request sends, as proposal.get shows it
// now.
func approval(t *testing.T, w *apitest.World, key string) body {
	t.Helper()
	var pg api.ProposalGetOut
	w.Lead().Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &pg)
	out := body{}
	raw, _ := json.Marshal(pg.Proposal.Body)
	_ = json.Unmarshal(raw, &out)
	out["proposal"], out["idempotency_key"] = key, "approve-"+key
	return out
}

// An agent's request for an allowed text keeps the words in the request,
// whoever decided it and how, and every member reads it: the plan offers each
// that holds some of them, whatever its length, by its key and the rule it is
// for, never by its text, and ticking it takes them out. One that holds none is
// not offered. Guards redact_kept_asked, redact_kept_named, redact_asked_open.
func TestRequestedAllowOfferedToRedact(t *testing.T) {
	redact.RuleLook(t, time.Hour)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		agent := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		low := strings.ToLower(address)
		approved, denied, withdrawn := askAllow(t, agent, "literal", address), askAllow(t, agent, "literal", low), askAllow(t, agent, "literal", "Quill")
		other := askAllow(t, agent, "literal", "help@partner.example")
		open := askAllow(t, agent, "re2", `(?i)\brosa\.quill@customer\.example\b`)
		any := askAllow(t, agent, "re2", `(?i)[a-z.]+@customer\.[a-z]+`)
		old := approval(t, w, open)
		var made api.LintAllowAddOut
		lead.Call("lint_allow.add", ws, approval(t, w, approved)).WantStatus(t, http.StatusCreated).JSON(t, &made)
		lead.Call("proposal.deny", apitest.P{"key": denied}, body{"reason": "Not this one"}).WantStatus(t, http.StatusOK)
		agent.Call("proposal.withdraw", apitest.P{"key": withdrawn}, body{"reason": "Asked again", "expected_version": 1}).WantStatus(t, http.StatusOK)
		lead.Call("lint_allow.remove", apitest.P{"ws": apitest.PA, "id": made.Allow.ID}, body{"reason": "Not needed", "expected_version": 1, "idempotency_key": "r"}).WantStatus(t, http.StatusOK)
		target := addressTicket(t, w)

		plan, sent := planned(t, w, target)
		want := []string{"lint_allow  pattern email false", "proposal " + approved + " body.pattern email false", "proposal " + denied + " body.pattern email false",
			"proposal " + withdrawn + " body.pattern email false", "proposal " + open + " body.pattern email true"}
		var got []string
		targets := []interface{}{target}
		for _, o := range plan.Occurrences {
			got = append(got, fmt.Sprint(o.Object, " ", o.Ticket, " ", o.Field, " ", o.Rule, " ", o.Open))
			targets = append(targets, body{"object": o.Object, "id": o.ID, "field": o.Field})
		}
		if !slices.Equal(got, want) || plan.OccurrencesCount != len(want) {
			t.Fatalf("the plan offers %d other places, %q, want %q (neither %s nor %s): %s", plan.OccurrencesCount, got, want, other, any, sent)
		}
		ack, sentAck := applied(t, w, plan.AsOfSeq, targets...)
		for name, s := range map[string]string{"plan": sent, "redaction": sentAck} {
			if strings.Contains(strings.ToLower(s), "quill") {
				t.Errorf("the %s quotes what a request asks for: %s", name, s)
			}
		}
		for _, key := range []string{approved, denied, withdrawn, open} {
			if b := approval(t, w, key); b["pattern"] != ack.Marker || b["rule"] != "email" {
				t.Errorf("request %s still reads %v", key, b)
			}
		}
		for _, word := range []string{"Quill", "quill"} {
			if held := tablesHolding(t, w, engine, word); len(held) > 0 {
				t.Errorf("after the redaction %s is still in %v", word, held)
			}
		}
		// The open one can only be denied: as it reads now, and as a page
		// opened before shows it, whose approval would write the words back.
		for name, b := range map[string]body{"as it reads now": approval(t, w, open), "as it read before": old} {
			b["idempotency_key"] = strings.ReplaceAll(name, " ", "-")
			if p := lead.Call("lint_allow.add", ws, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch); !strings.Contains(p.Detail, "was redacted") || !strings.HasPrefix(p.Fix, "Deny "+open) {
				t.Errorf("an approval of the request %s: %q, %q", name, p.Detail, p.Fix)
			}
		}
		lead.Call("proposal.deny", apitest.P{"key": open}, body{"reason": "Its text is redacted"}).WantStatus(t, http.StatusOK)
		// Redacted, none is offered again.
		if again, sent := planned(t, w, addressTicket2(t, w)); again.OccurrencesCount != 0 {
			t.Errorf("a request already redacted is offered again: %s", sent)
		}
		w.Check(t)
		w.Audit(t)
	})
}

// A request that holds a target's whole text, which the plan's search for that
// finds as well, is offered once, and not at all where it is a target itself;
// requests come before the texts that the search finds, which may be more than
// the plan names. Past the time for expressions only literals are looked for.
// Guard redact_kept_once.
func TestRequestedAllowOfferedOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		agent := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		key := askAllow(t, agent, "literal", address)
		askAllow(t, agent, "re2", `(?i)\brosa\.quill@customer\.example\b`)
		var tk api.TicketCreateOut
		w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"title": "Receipts", "summary": body{"goal": address}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		target := body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"}
		redact.RuleLook(t, 0)
		asked := func(targets ...interface{}) (out []string) {
			t.Helper()
			plan, _ := planned(t, w, targets...)
			if len(plan.Occurrences) > api.RedactionPlacesMax || plan.OccurrencesCount < len(plan.Occurrences) {
				t.Errorf("the plan names %d other places of %d, at most %d", len(plan.Occurrences), plan.OccurrencesCount, api.RedactionPlacesMax)
			}
			for _, o := range plan.Occurrences {
				if o.Object == "proposal" && o.Seq == 0 {
					out = append(out, o.Ticket)
				}
			}
			return out
		}
		if got := asked(target); !slices.Equal(got, []string{key}) {
			t.Errorf("the plan offers the requests %q, want %s once", got, key)
		}
		for range api.RedactionPlacesMax {
			addressTicket(t, w)
		}
		if got := asked(target); !slices.Equal(got, []string{key}) {
			t.Errorf("among many other texts the plan offers the requests %q, want %s", got, key)
		}
		if got := asked(target, body{"object": "proposal", "id": key, "field": "body.pattern"}); len(got) != 0 {
			t.Errorf("the plan offers a target as another place: %q", got)
		}
	})
}

// Words like a redaction's own in what an agent asks for are no redaction: the
// request is approved as it was sent.
func TestRequestThatReadsLikeAMarker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		agent := w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose"))
		key := askAllow(t, agent, "literal", "redacted by hand")
		w.Lead().Call("lint_allow.add", apitest.P{"ws": apitest.PA}, approval(t, w, key)).WantStatus(t, http.StatusCreated)
	})
}
