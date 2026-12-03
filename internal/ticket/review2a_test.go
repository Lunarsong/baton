package ticket_test

import (
	"net/http"
	"reflect"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// The fixes after slice 2a's independent review, through the API.

// u builds a text from code points, so that the invisible characters these
// tests need are named by number in the source.
func u(rs ...rune) string { return string(rs) }

// TestInvisibleTextFillsNothing: a goal of white space or invisible
// characters (U+200B, U+00A0 with U+3000) is no goal, whether the ticket
// was created with it or an edit sets it, so the ticket cannot enter ready
// with nothing to show as its goal; and a hand-off whose stopped_at is a
// space or U+200B is refused, so it cannot satisfy requires_handoff with an
// empty line. Guard: visible_text.
func TestInvisibleTextFillsNothing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		for _, goal := range []string{u(0x200b), u(0xa0, 0x3000)} {
			key := w.create(agent, apitest.PA, body{"summary": body{"goal": goal}})
			p := w.try(agent, key, "ready", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			wantViolations(t, p, "required_fields_missing summary.goal")
			if got := w.get(w.lead, key, nil).Ticket.State; got != "backlog" {
				t.Errorf("a ticket whose goal is %q is in %s", goal, got)
			}
		}
		key := w.create(agent, apitest.PA, nil)
		w.move(agent, key, "ready", nil)
		p := agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"goal": u(0x200b)})).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing summary.goal")
		if got := w.summaryOf(key).Goal; got != "Order totals follow the decided rule for discount codes with gift cards." {
			t.Errorf("the goal after the refused edit: %q", got)
		}

		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			edgeOf(t, cfg, "in-review", "in-progress").Guards.RequiresHandoff = true
		})
		w.walk(agent, key, "in-review")
		for _, stopped := range []string{" ", u(0x200b), u(0x3000)} {
			p := w.tryEntry(agent, key, body{"type": "handoff", "fields": body{"stopped_at": stopped}}).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			if p.Field != "fields.stopped_at" {
				t.Errorf("a hand-off stopped at %q: field %q", stopped, p.Field)
			}
		}
		w.try(agent, key, "in-progress", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		w.appendEntry(agent, key, body{"type": "handoff", "fields": body{"stopped_at": "Review found F3; back to work."}})
		w.move(agent, key, "in-progress", nil)
		w.Check(t)
	})
}

// TestWhitespaceEditIsNoEdit: a summary edit that changes only white space
// or invisible characters (notes from empty to a space, a trailing space
// or U+200B after the status) changes nothing: it records no revision and
// does not satisfy requires_summary_edit, so an agent cannot pass the guard
// with it. A change of line breaks is an edit, since markdown renders it
// (a list rather than one line). Guard: whitespace_edit.
func TestWhitespaceEditIsNoEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.move(agent, key, "ready", nil)
		w.move(agent, key, "in-progress", body{"summary": w.sumBody(key, body{"status": "- rounding - receipts"})})
		before := w.summaryOf(key)
		for _, edit := range []body{{"notes": " "}, {"status": "- rounding - receipts "}, {"status": "- rounding - receipts" + u(0x200b)},
			{"next_step": u(0xa0)}} {
			var out api.SummaryUpdateOut
			agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, edit)).WantStatus(t, http.StatusOK).JSON(t, &out)
			if !out.Unchanged || out.EventSeq != 0 || out.Summary.Version != before.Version {
				t.Errorf("the edit %s: %s; want unchanged at version %d", jsonOf(t, edit), jsonOf(t, out), before.Version)
			}
		}
		if got := w.summaryOf(key); got.Status != before.Status || got.Notes != "" || got.Version != before.Version {
			t.Errorf("the summary after edits of white space: %s", jsonOf(t, got))
		}
		in := enter("in-review")
		in["summary"] = nil
		w.try(agent, key, "in-review", in).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSummaryEditRequired)
		// The same words as a list: an edit.
		var out api.SummaryUpdateOut
		agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "- rounding\n- receipts"})).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Unchanged || out.Summary.Version != before.Version+1 {
			t.Errorf("a change of line breaks: %s", jsonOf(t, out))
		}
		w.move(agent, key, "in-review", in)
		w.Check(t)
	})
}

// TestRequiredTagAndEvidence: a state may require the status's confidence
// tag and evidence (summary.status_confidence, summary.status_evidence),
// as config validation accepts: a move without them is refused naming
// both, with a fix_call whose values the API takes; once the summary has
// them the move is made. In that state summary.update cannot clear them:
// not with status_confidence "none", not with a new status that leaves
// them behind, not with empty evidence. Elsewhere "none" clears the tag
// and keeps the status. Guard: summary_tag_fields.
func TestRequiredTagAndEvidence(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// A ticket already in ready when the state starts requiring them is
		// flagged, not blocked.
		early := w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, early, "ready", nil)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			for i := range cfg.Workflow.States {
				if cfg.Workflow.States[i].Name == "ready" {
					cfg.Workflow.States[i].RequiredFields = append(cfg.Workflow.States[i].RequiredFields, "summary.status_confidence", "summary.status_evidence")
				}
			}
		})
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		p := w.try(agent, key, "ready", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing summary.status_confidence", "required_fields_missing summary.status_evidence")
		fix, _ := p.FixCall.Body.(map[string]any)
		sum, _ := fix["summary"].(map[string]any)
		ev, _ := sum["status_evidence"].([]any)
		if sum["status_confidence"] != "inferred" || len(ev) != 1 {
			t.Errorf("fix_call %s; want a tag the API takes and one evidence reference", jsonOf(t, p.FixCall))
		}
		// The fix_call's shape, filled in, is accepted.
		w.move(agent, key, "ready", body{"summary": w.sumBody(key, body{"status": "Reproduced on the staging basket.", "status_confidence": "inferred",
			"status_evidence": []any{body{"url": "https://ci.example.org/runs/4411"}}})})
		if got := w.get(w.lead, key, nil).Ticket.State; got != "ready" {
			t.Fatalf("the ticket is in %s", got)
		}
		for _, edit := range []body{
			{"status_confidence": "none"},
			{"status": "Reproduced on two baskets."},
			{"status_evidence": []any{}},
		} {
			p := agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, edit)).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			found := false
			for _, v := range p.Violations {
				found = found || v.Field == "summary.status_confidence" || v.Field == "summary.status_evidence"
			}
			if !found {
				t.Errorf("the edit %s in ready: %s; want the tag or the evidence named", jsonOf(t, edit), jsonOf(t, p.Violations))
			}
		}
		if s := w.summaryOf(key); s.StatusConfidence != "inferred" || len(s.StatusEvidence) != 1 {
			t.Errorf("the summary after refused edits: %s", jsonOf(t, s))
		}
		cv := w.get(w.lead, early, query("view", "current")).Current
		if cv == nil || !reflect.DeepEqual(cv.Flags.FieldsMissing, []string{"summary.status_confidence", "summary.status_evidence"}) {
			t.Errorf("the early ticket's view: %s; want its tag and evidence flagged", jsonOf(t, cv))
		}
		agent.Call("summary.update", apitest.P{"key": early}, w.sumBody(early, body{"next_step": "Tag the status."})).WantStatus(t, http.StatusOK)
		// In backlog, which requires neither, "none" clears the tag alone.
		other := w.create(agent, apitest.PA, body{"summary": body{"goal": "Receipts list the discount.", "status": "Drafted.", "status_confidence": "assumed"}})
		agent.Call("summary.update", apitest.P{"key": other}, w.sumBody(other, body{"status_confidence": "none"})).WantStatus(t, http.StatusOK)
		if s := w.summaryOf(other); s.StatusConfidence != "" || s.Status != "Drafted." {
			t.Errorf("after status_confidence none: %s", jsonOf(t, s))
		}
		w.Check(t)
	})
}

// TestHumanConfirmsPastColumnWIP: a human in a web session may move a
// ticket into a column at its WIP limit after confirming (design 4.2), and
// the move's event records the limit passed; without the confirmation the
// move is refused, its who_can naming humans in a web session; an agent
// asking to confirm is refused human_only (a human's token too: stage 7's
// floor, and TestColumnWIP in internal/workflow). Creating
// a ticket is no move into the initial column: a column limit counts
// tickets moving in, so a create into a full backlog is made. Guards:
// wip_confirm_floor, wip_confirm_recorded.
func TestHumanConfirmsPastColumnWIP(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Columns = map[string]workflow.Column{"in-progress": {WIP: 1}, "backlog": {WIP: 1}}
		})
		agent := w.Agent("impl-1", "box-a", "implementer")
		a, b := w.create(agent, apitest.PA, nil), w.create(agent, apitest.PA, nil)
		if got := w.get(w.lead, b, nil).Ticket.State; got != "backlog" {
			t.Fatalf("the second ticket created into a full backlog is in %s", got)
		}
		w.walk(w.lead, a, "in-progress")
		w.move(agent, b, "ready", nil)
		p := w.try(agent, b, "in-progress", body{"confirm_wip": true}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if p.WhoCan == nil || p.WhoCan.Credential != "web_session" {
			t.Errorf("an agent's confirmation: who_can %+v", p.WhoCan)
		}
		p = w.try(w.lead, b, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		if p.WhoCan == nil || p.WhoCan.Kind != "human" || p.WhoCan.Credential != "web_session" {
			t.Errorf("wip_limit_reached: who_can %+v; want humans in a web session", p.WhoCan)
		}
		if got := w.get(w.lead, b, nil).Ticket.State; got != "ready" {
			t.Fatalf("after the refusals the ticket is in %s", got)
		}
		w.move(w.lead, b, "in-progress", body{"confirm_wip": true})
		ev := w.lastEvent(b)
		got, _ := ev.Payload["confirmed_wip"].(map[string]any)
		if ev.Type != "ticket.transitioned" || got["state"] != "in-progress" || got["limit"] != float64(1) || got["count"] != float64(1) {
			t.Errorf("the move's event %s; want confirmed_wip naming in-progress, its limit 1 and the 1 ticket in it", jsonOf(t, ev.Payload))
		}
		w.Check(t)
	})
}

// TestBlockedNamesOnlyWriters: a blocked refusal's who_can names only
// people who can still close what is open: a question's addressee who has
// since become a viewer is left out, and its asker, who may withdraw it,
// is named. Guard: blocked_names_writers.
func TestBlockedNamesOnlyWriters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			edgeOf(t, cfg, "backlog", "ready").Guards.NoOpen = &workflow.NoOpen{Questions: true}
		})
		w.Human("dev-1", apitest.Member, apitest.PA)
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(impl, apitest.PA, nil)
		w.appendEntry(impl, key, body{"type": "question", "body": "Which rounding mode applies?", "fields": body{"addressee": "dev-1"}})
		var m struct {
			Member struct {
				Version int64 `json:"version"`
			} `json:"member"`
		}
		w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": "dev-1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &m)
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev-1"}, body{"expected_version": m.Member.Version, "access": "viewer"}).
			WantStatus(t, http.StatusOK)
		p := w.try(impl, key, "ready", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		if p.WhoCan == nil || contains(p.WhoCan.Actors, "dev-1") || !contains(p.WhoCan.Actors, "impl-1") {
			t.Errorf("who_can %+v; want the asker, and not the addressee who is now a viewer", p.WhoCan)
		}
		w.Check(t)
	})
}
