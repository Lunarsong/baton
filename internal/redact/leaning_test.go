package redact_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRedactLeanings (R406 part 4): a leaning's line is a redaction target
// whether its subject is a decision or an approval, whose subject id is a
// wait's: the plan finds the row and its subject's events (decision.leaned;
// approval.leaned, of the wait), names the decision's or the ticket's key,
// and the apply takes the word out of every table, so decision.get and
// wait.get read the marker; a lint scan hit on the line names the same key
// first; a plan for text also in an approval's leaning line names that
// leaning among the targets its approval.leaned needs; and every check
// passes after (the approval replay over the redacted
// approval.leaned included).
func TestRedactLeanings(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ctx := context.Background()
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		leaningOf := func(subject string) string {
			t.Helper()
			var id string
			if err := w.Store().R.QueryRowContext(ctx, "SELECT id FROM leaning WHERE subject = ?", subject).Scan(&id); err != nil {
				t.Fatalf("the %s leaning: %v", subject, err)
			}
			return id
		}
		redact := func(word, id, place string, n int) string {
			t.Helper()
			if got := tablesHolding(t, w, engine, word); len(got) == 0 {
				t.Fatalf("%s is nowhere before the redaction", word)
			}
			target := []any{body{"object": "leaning", "id": id, "field": "line"}}
			var plan api.RedactionPlanOut
			lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			var rows []string
			for _, p := range plan.Places {
				if p.Kind == "row" {
					rows = append(rows, p.Object+":"+p.Ticket)
				}
			}
			if strings.Join(rows, ",") != "leaning:"+place || plan.Counts.Events != n {
				t.Errorf("the plan's rows %v, counts %+v; want leaning:%s and %d event(s)", rows, plan.Counts, place, n)
			}
			var applied api.RedactionApplyOut
			lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a key in the line",
				"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:" + id}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
			if got := tablesHolding(t, w, engine, word); len(got) > 0 {
				t.Errorf("%s is still in %v", word, got)
			}
			return applied.Redaction.Marker
		}

		// A decision's leaning.
		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1", "question": "Which applies first?",
			"options":        []any{body{"key": "A", "label": "Discount first"}, body{"key": "B", "label": "Gift card first"}},
			"recommendation": body{"option": "A"}, "addressee": "role:owner"}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		key := raised.Decision.Key
		var got api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		lead.Call("decision.share", apitest.P{"key": key}, body{"idempotency_key": "s:1", "expected_version": got.Decision.Version,
			"to": []string{"dee"}, "level": "weigh_in"}).WantStatus(t, http.StatusOK)
		dee.Call("decision.lean", apitest.P{"key": key}, body{"idempotency_key": "l:1", "option": "B",
			"line": "B: the Zephyrquartz7731 key on build-17.corp.example.org rotates first."}).WantStatus(t, http.StatusOK)

		// An approval's leaning: a ticket in backlog, which comes to await
		// a human, has an open approval wait; lead, who sent it, asks dee
		// to weigh in.
		var tk api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t:1", "title": "Checkout totals for Ravenstoneglade8841"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var cfg api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		raw, _ := json.Marshal(cfg.Config)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		wf := m["workflow"].(map[string]any)
		for _, x := range wf["states"].([]any) {
			if s := x.(map[string]any); s["name"] == "backlog" {
				s["awaits_human"] = true
			}
		}
		wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"backlog"}, "to": "in-review",
			"label": "approve", "guards": map[string]any{"human_only": true}})
		var changed api.ConfigChangeOut
		lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": m}).
			WantStatus(t, http.StatusOK).JSON(t, &changed)
		if changed.WaitsAdded != 1 {
			t.Fatalf("waits_added %d; want 1", changed.WaitsAdded)
		}
		lead.Call("approval.share", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "s:2", "to": []string{"dee"}, "level": "weigh_in"}).
			WantStatus(t, http.StatusOK)
		dee.Call("approval.lean", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "l:2", "lean": "send_back",
			"line": "Send it back: Checkout totals for Ravenstoneglade8841 has the Quillbrightmoss5520 token on build-17.corp.example.org."}).WantStatus(t, http.StatusOK)
		id, onDecision := leaningOf("approval"), leaningOf("decision")

		// A rule added later finds both lines, each named by its place's key.
		lead.Call("lint_rule.add", apitest.P{"ws": apitest.PA}, body{"rule": "internal-host", "kind": "literal", "pattern": "corp.example.org",
			"confidential": true, "reason": "Internal hosts stay out."}).WantStatus(t, http.StatusCreated)
		want := map[string]string{id: tk.Ticket.Key, onDecision: key}
		for after := ""; ; {
			q := url.Values{"scope": {"rows"}, "limit": {"200"}}
			if after != "" {
				q["after"] = []string{after}
			}
			var out api.LintScanOut
			lead.CallQuery("lint.scan", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, h := range out.Hits {
				if k, ok := want[h.ID]; ok && h.Object == "leaning" {
					if h.Ticket != k {
						t.Errorf("the scan's hit on leaning %s names %q; want %s", h.ID, h.Ticket, k)
					}
					delete(want, h.ID)
				}
			}
			if out.Next == "" {
				break
			}
			after = out.Next
		}
		if len(want) > 0 {
			t.Errorf("the scan found no hit on the leanings %v", want)
		}

		// The ticket's title is in dee's line too: a plan for the title
		// names approval.leaned, of the wait, as an occurrence that needs
		// her leaning's line beside it.
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": []any{body{"object": "ticket", "id": tk.Ticket.Key, "field": "title"}}}).
			WantStatus(t, http.StatusOK).JSON(t, &plan)
		var needs []string
		for _, o := range plan.Occurrences {
			for _, n := range o.Needs {
				needs = append(needs, o.Object+" needs "+n.Object+":"+n.ID+":"+n.Field)
			}
		}
		if !slices.Contains(needs, "wait needs leaning:"+id+":line") {
			t.Errorf("the title's occurrences need %v; want approval.leaned's to need leaning:%s:line (occurrences %+v)", needs, id, plan.Occurrences)
		}

		// A decision's row, as an answer's, is on no ticket.
		marker := redact("Zephyrquartz7731", onDecision, "", 1)
		lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if len(got.Decision.Leanings) != 1 || got.Decision.Leanings[0].Line != marker || got.Decision.Leanings[0].Option != "B" {
			t.Errorf("decision.get's leanings after: %+v (marker %q)", got.Decision.Leanings, marker)
		}
		marker = redact("Quillbrightmoss5520", id, tk.Ticket.Key, 1)
		var waitID string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT subject_id FROM leaning WHERE id = ?", id).Scan(&waitID); err != nil {
			t.Fatal(err)
		}
		var wv api.WaitGetOut
		lead.Call("wait.get", apitest.P{"key": tk.Ticket.Key, "id": waitID}, nil).WantStatus(t, http.StatusOK).JSON(t, &wv)
		if len(wv.Wait.Leanings) != 1 || wv.Wait.Leanings[0].Line != marker || wv.Wait.Leanings[0].Lean != "send_back" {
			t.Errorf("wait.get's leanings after: %+v (marker %q)", wv.Wait.Leanings, marker)
		}
		w.Check(t)
	})
}

// TestRedactLeaningOther (R422): an Other leaning's words are a redaction
// target, field other: the plan finds the row and the decision's events
// that carry them (decision.leaned, and the answer's leanings), and the
// apply takes the word out of every table, so decision.get reads the
// marker in its words, and every check passes after.
func TestRedactLeaningOther(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ctx := context.Background()
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1", "question": "Which applies first?",
			"options":        []any{body{"key": "A", "label": "Discount first"}, body{"key": "B", "label": "Gift card first"}},
			"recommendation": body{"option": "A"}, "addressee": "role:owner"}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		key := raised.Decision.Key
		var got api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		lead.Call("decision.share", apitest.P{"key": key}, body{"idempotency_key": "s:1", "expected_version": got.Decision.Version,
			"to": []string{"dee"}, "level": "weigh_in"}).WantStatus(t, http.StatusOK)
		dee.Call("decision.lean", apitest.P{"key": key}, body{"idempotency_key": "l:1",
			"other": "Neither: the Zephyrquartz7731 key on build-17.corp.example.org\nrotates before either applies."}).WantStatus(t, http.StatusOK)
		lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		lead.Call("decision.answer", apitest.P{"key": key}, body{"idempotency_key": "a:1", "expected_version": got.Decision.Version,
			"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		var id string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT id FROM leaning WHERE subject = 'decision'").Scan(&id); err != nil {
			t.Fatal(err)
		}
		if got := tablesHolding(t, w, engine, "Zephyrquartz7731"); len(got) == 0 {
			t.Fatal("the word is nowhere before the redaction")
		}
		target := []any{body{"object": "leaning", "id": id, "field": "other"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		if plan.Counts.Events != 2 {
			t.Errorf("the plan's counts %+v; want 2 events, decision.leaned and decision.answered", plan.Counts)
		}
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a key in the words",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:1"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if got := tablesHolding(t, w, engine, "Zephyrquartz7731"); len(got) > 0 {
			t.Errorf("the word is still in %v", got)
		}
		lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if l := got.Decision.Leanings; len(l) != 1 || l[0].Other != applied.Redaction.Marker || l[0].Option != "" {
			t.Errorf("decision.get's leanings after: %+v (marker %q)", l, applied.Redaction.Marker)
		}
		w.Check(t)
	})
}

// TestRedactLookWhy (R467): why to look at a decision's link is a redaction
// target of its own, looks[0].why: the apply takes its words out of the
// decision and of the events that carry them, and leaves the link.
func TestRedactLookWhy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer")
		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "d:1", "question": "Which applies first?",
			"options":        []any{body{"key": "A", "label": "Discount first"}, body{"key": "B", "label": "Gift card first"}},
			"recommendation": body{"option": "A"}, "addressee": "role:owner",
			"fields": body{"looks": []any{body{"url": "https://design.example.org/checkout", "label": "Checkout mock-up", "kind": "design", "why": "Shows the Zephyrquartz7731 key in use"}}},
		}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		var id string
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM decision").Scan(&id); err != nil {
			t.Fatal(err)
		}
		target := []any{body{"object": "decision", "id": id, "field": "looks[0].why"}}
		var plan api.RedactionPlanOut
		lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": target}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		var applied api.RedactionApplyOut
		lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": target, "reason": "a key in the words",
			"as_of_seq": plan.AsOfSeq, "idempotency_key": "r:1"}).WantStatus(t, http.StatusCreated).JSON(t, &applied)
		if got := tablesHolding(t, w, engine, "Zephyrquartz7731"); len(got) > 0 {
			t.Errorf("the word is still in %v", got)
		}
		var got api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if l := got.Decision.Looks; len(l) != 1 || l[0].Why != applied.Redaction.Marker || l[0].Label != "Checkout mock-up" {
			t.Errorf("the link after: %+v (marker %q)", l, applied.Redaction.Marker)
		}
		w.Check(t)
	})
}
