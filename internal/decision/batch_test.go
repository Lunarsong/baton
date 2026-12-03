package decision_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestBatchAnswersF20 is appendix F20 with ruling R45: a batch from the
// phone answers 200 with a result per item, in order: a fine answer
// (201), one amended since it was read (409 version_conflict naming the
// new question and options), and one the lint refuses (422 redaction_lint,
// storing nothing). Each item is its own command with its own key, the
// batch's plus "#" and the index, so the batch retried replays what was
// applied and answers nothing twice; the answer records its batch. Guard
// batch_items (internal/core's).
func TestBatchAnswersF20(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		d1 := w.raise(w.impl, w.request("scope", "role:owner", nil, nil)).Decision.Key
		d2 := w.raise(w.impl, w.request("scope", "role:owner", nil, nil)).Decision.Key
		d3 := w.raise(w.impl, w.request("scope", "role:owner", nil, nil)).Decision.Key
		w.impl.Call("decision.amend", apitest.P{"key": d2}, body{"expected_version": 1, "question": "Apply the new rounding to all carts, or only new ones?",
			"options":        []any{body{"key": "A", "label": "All carts"}, body{"key": "B", "label": "New carts only"}},
			"recommendation": body{"option": "B"}}).WantStatus(t, http.StatusOK)
		batch := body{"idempotency_key": "ui-b1", "answers": []any{
			body{"decision": d1, "expected_version": 1, "kind": "option", "option": "A"},
			body{"decision": d2, "expected_version": 1, "kind": "change", "option": "B", "text": "B, but only for new carts."},
			body{"decision": d3, "expected_version": 1, "kind": "other", "text": "See the trace at /home/alice/traces/run3."}}}
		send := func() api.DecisionAnswerBatchOut {
			var out api.DecisionAnswerBatchOut
			w.lead.Call("decision.answer_batch", nil, batch).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		out := send()
		if len(out.Results) != 3 {
			t.Fatalf("results %+v", out.Results)
		}
		statuses := []int{out.Results[0].Status, out.Results[1].Status, out.Results[2].Status}
		if statuses[0] != http.StatusCreated || statuses[1] != http.StatusConflict || statuses[2] != http.StatusUnprocessableEntity {
			t.Fatalf("statuses %v", statuses)
		}
		var conflict problem.Problem
		b, _ := json.Marshal(out.Results[1].Problem)
		if err := json.Unmarshal(b, &conflict); err != nil || conflict.Code != problem.CodeVersionConflict {
			t.Fatalf("item 1: %s", b)
		}
		cur, _ := conflict.Current.(map[string]any)
		if cur["question"] != "Apply the new rounding to all carts, or only new ones?" || len(cur["options"].([]any)) != 2 {
			t.Fatalf("item 1's current: %v", conflict.Current)
		}
		b, _ = json.Marshal(out.Results[2].Problem)
		if err := json.Unmarshal(b, &conflict); err != nil || conflict.Code != problem.CodeRedactionLint {
			t.Fatalf("item 2: %s", b)
		}
		if v := w.get(w.lead, d3); v.State != api.DecisionOpen || len(v.Answers) != 0 {
			t.Fatalf("%s after the lint refusal: %s, %d answers", d3, v.State, len(v.Answers))
		}
		v := w.get(w.lead, d1)
		if v.EffectiveAnswer == nil || v.EffectiveAnswer.Batch != "ui-b1" {
			t.Fatalf("%s's answer: %+v", d1, v.EffectiveAnswer)
		}
		// The same batch again: the first item replays, nothing is answered
		// twice.
		w.Clock.Advance(time.Minute)
		again := send()
		if again.Results[0].Status != http.StatusOK || again.Results[1].Status != http.StatusConflict {
			t.Fatalf("the retry: %d, %d", again.Results[0].Status, again.Results[1].Status)
		}
		if n := w.count("SELECT COUNT(*) FROM decision_answer"); n != 1 {
			t.Fatalf("%d answers after the retry", n)
		}
		w.Check(t)
	})
}

// TestTakeIsAdvisory (appendix A2): decision.take marks a decision as
// being answered by the caller for 15 minutes, refusing nothing, outside
// the version; another answers it all the same.
func TestTakeIsAdvisory(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		var out api.DecisionTakeOut
		w.rev.Call("decision.take", apitest.P{"key": key}, body{}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.TakenBy != "rev-1 on box-c" || out.TakenUntil != w.Clock.NowMs()+(15*time.Minute).Milliseconds() {
			t.Fatalf("take: %+v", out)
		}
		v := w.get(w.lead, key)
		if v.TakenBy != "rev-1 on box-c" || v.Version != 1 {
			t.Fatalf("after take: %q, version %d", v.TakenBy, v.Version)
		}
		w.impl.Call("decision.take", apitest.P{"key": key}, body{}).WantStatus(t, http.StatusOK)
		w.answered(w.lead, key, body{"kind": "option", "option": "A"})
		w.Clock.Advance(16 * time.Minute)
		if v := w.get(w.lead, key); v.TakenBy != "" {
			t.Fatalf("the take outlived 15 minutes: %q", v.TakenBy)
		}
		w.Check(t)
	})
}

// TestTakeOnlyByWhoMayAnswer (appendix A2; review r-11): a take from a
// caller who may not answer the decision, an agent on a human-only
// request or the agent that raised it, refuses nothing but is not
// recorded: no event, and every human still reads it as not being
// answered, or as answered by whoever has it. Guard take_admitted.
func TestTakeOnlyByWhoMayAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.raise(w.impl, w.request("product-direction", "role:owner", nil, nil)).Decision.Key
		takes := func() int { return w.count("SELECT COUNT(*) FROM event WHERE type = 'decision.taken'") }
		for _, c := range []*apitest.Client{w.rev, w.impl} {
			var out api.DecisionTakeOut
			c.Call("decision.take", apitest.P{"key": key}, body{}).WantStatus(t, http.StatusOK).JSON(t, &out)
			if out.TakenBy != "" || out.TakenUntil != 0 {
				t.Fatalf("%s's take of a human-only request: %+v; want nothing recorded", c.Handle, out)
			}
		}
		if v := w.get(w.lead, key); v.TakenBy != "" || takes() != 0 {
			t.Fatalf("after the agents' takes: taken by %q, %d decision.taken events; want none", v.TakenBy, takes())
		}
		var out api.DecisionTakeOut
		w.lead.Call("decision.take", apitest.P{"key": key}, body{}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.TakenBy != "lead" || takes() != 1 {
			t.Fatalf("lead's take: %+v, %d events", out, takes())
		}
		// An agent that may not answer is told who has it.
		w.rev.Call("decision.take", apitest.P{"key": key}, body{}).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.TakenBy != "lead" || takes() != 1 {
			t.Fatalf("rev-1's take after lead's: %+v, %d events; want lead's, unchanged", out, takes())
		}
		// Under an idempotency key, as the CLI sends it: the same, and its
		// retry replays the answer, writing nothing either time.
		events := w.count("SELECT COUNT(*) FROM event")
		for i := 0; i < 2; i++ {
			r := w.rev.Call("decision.take", apitest.P{"key": key}, body{"idempotency_key": "take:rev-1"}).WantStatus(t, http.StatusOK)
			var m map[string]any
			r.JSON(t, &m)
			if m["taken_by"] != "lead" || (i == 1 && m["replayed"] != true) {
				t.Fatalf("rev-1's keyed take, try %d: %s", i+1, r.Body)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM event"); n != events || takes() != 1 {
			t.Fatalf("rev-1's keyed takes wrote %d events", n-events)
		}
		w.Check(t)
	})
}

// TestDecisionKeyOutsideScope is ruling R40 through the real handlers: a
// decision's key locates its workspace, so its writes land in PA's stream;
// an actor outside PA, and a token without PA, get exactly the 404 of
// an unknown decision, for a read and an answer alike. Guard
// decision_stream (internal/core's).
func TestDecisionKeyOutsideScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		if n := w.count("SELECT COUNT(*) FROM event WHERE workspace_id = ? AND type = 'decision.raised'", w.WS("PA")); n != 1 {
			t.Fatalf("decision.raised in PA's stream: %d", n)
		}
		outsider := w.Agent("pb-1", "box-p", "reviewer", apitest.OnWorkspaces("PB"), apitest.WithScopes("read", "write", "decide"))
		unknown := w.rev.Call("decision.get", apitest.P{"key": "PA-D99"}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		for _, r := range []*apitest.Response{
			outsider.Call("decision.get", apitest.P{"key": key}, nil),
			outsider.Call("decision.answer", apitest.P{"key": key}, body{"expected_version": 1, "kind": "option", "option": "A"}),
		} {
			p := r.WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
			if p.Detail != "Decision "+key+" was not found." || unknown.Detail != "Decision PA-D99 was not found." {
				t.Fatalf("the outsider's 404: %q", p.Detail)
			}
		}
		if v := w.get(w.lead, key); v.State != api.DecisionOpen {
			t.Fatalf("%s is %s", key, v.State)
		}
	})
}
