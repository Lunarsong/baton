package decision_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// hostile is a human's words that a normaliser would change: a combining
// mark, CRLF, a zero-width space, an emoji, doubled spaces and a trailing
// space.
const (
	hostileText    = "A, but list the discount above the gift card\r\non the réceipt  ​🎁 "
	hostileComment = "Check the email receipt too.\r\n\r\n\t(café, ​, 🧾)  "
)

// TestPhoneChangeUnblocksVerbatim is acceptance A1 (slice 2b plan, section
// 7): an agent raises a decision blocking a ticket, so its move is refused
// naming the decision and who owes it; a human answers "change" with a
// comment from a phone; the ticket unblocks and the move is made; and the
// agent's long-poll, the decision and the ticket's decision entry hold the
// text and the comment byte for byte, as compact events carry an answer's
// words (appendix A9). Guards answer_closes_waits and the feed's
// verbatim_feed.
func TestPhoneChangeUnblocksVerbatim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		raised := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, nil))
		key := raised.Decision.Key
		if raised.Decision.State != api.DecisionOpen || raised.WaitsCreatedCount != 1 || raised.WaitsCreated[0].Ticket != tk {
			t.Fatalf("raise: %+v", raised)
		}

		// The move is refused, naming the decision and who owes it.
		p := w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		var waits []struct {
			Target string `json:"target"`
			OwedBy struct {
				Party  string   `json:"party"`
				Actors []string `json:"actors"`
			} `json:"owed_by"`
		}
		extra(t, p, "waits", &waits)
		if len(waits) != 1 || waits[0].Target != key || waits[0].OwedBy.Party != "role:owner" ||
			strings.Join(waits[0].OwedBy.Actors, ",") != apitest.LeadHandle {
			t.Fatalf("blocked names %+v; want %s owed by role:owner (lead)", waits, key)
		}

		// The agent long-polls for decision events.
		var head api.EventReadOut
		w.impl.Call("event.read", apitest.P{"ws": "PA", "after": "0", "limit": "1"}, nil).WantStatus(t, http.StatusOK).JSON(t, &head)
		polled := make(chan *apitest.Response, 1)
		go func() {
			polled <- w.impl.Call("event.read", apitest.P{"ws": "PA", "after": fmt.Sprint(head.HeadSeq), "wait": "30",
				"types": "decision.*"}, nil)
		}()

		// lead answers change, with a comment, from a phone.
		ack := w.answered(w.lead, key, body{"kind": "change", "option": "A", "text": hostileText, "comment": hostileComment,
			"client_hint": "phone, 390x844"})
		if ack.Decision.State != api.DecisionAnswered || ack.UnblockedCount != 1 || ack.Unblocked[0] != tk || ack.EntriesCreatedCount != 1 {
			t.Fatalf("answer ack: %+v", ack)
		}

		// The feed carries the words byte for byte.
		r := <-polled
		r.WantStatus(t, http.StatusOK)
		var page api.EventReadOut
		r.JSON(t, &page)
		found := false
		for _, e := range page.Events {
			if e.Type != "decision.answered" {
				continue
			}
			b, _ := json.Marshal(e.Data)
			var data struct {
				Kind, Option, Text, Comment string
				Unblocked                   []string
			}
			if err := json.Unmarshal(b, &data); err != nil {
				t.Fatal(err)
			}
			if data.Text != hostileText || data.Comment != hostileComment || data.Kind != "change" || data.Option != "A" ||
				strings.Join(data.Unblocked, ",") != tk {
				t.Fatalf("the feed's answer is %+v; want the words byte for byte", data)
			}
			found = true
		}
		if !found {
			t.Fatalf("the long-poll saw no decision.answered: %s", r.Body)
		}

		// The decision and the entry hold them byte for byte.
		v := w.get(w.impl, key)
		if v.EffectiveAnswer == nil || v.EffectiveAnswer.Text != hostileText || v.EffectiveAnswer.Comment != hostileComment ||
			!v.EffectiveAnswer.HumanBacked || v.EffectiveAnswer.ClientHint != "phone, 390x844" || v.EffectiveAnswer.Client != "web" {
			t.Fatalf("decision.get's answer: %+v", v.EffectiveAnswer)
		}
		e := w.entry(tk, ack.EntriesCreated[0].Entry)
		if e.Type != api.EntryDecision || e.Body != hostileText || e.Decision == nil || e.Decision.Comment != hostileComment ||
			e.Decision.Decision != key || e.Decision.AnswerKind != "change" || !e.Decision.HumanBacked {
			t.Fatalf("the decision entry: %+v %+v", e, e.Decision)
		}
		if got := w.text("SELECT body FROM entry WHERE id = ?", e.ID); got != hostileText {
			t.Fatalf("the stored body is %q", got)
		}
		if got := w.text("SELECT comment FROM decision_answer WHERE id = ?", ack.Answer); got != hostileComment {
			t.Fatalf("the stored comment is %q", got)
		}

		// The ticket unblocked: the move is made.
		w.move(w.impl, tk, "in-progress", nil).WantStatus(t, http.StatusOK)
		if s := w.state(tk); s != "in-progress" {
			t.Fatalf("%s is %s", tk, s)
		}
		if n := w.count("SELECT COUNT(*) FROM wait WHERE state = 'open'"); n != 0 {
			t.Fatalf("%d waits still open", n)
		}
		w.Check(t)
	})
}

// TestAgentAsksAgentHumanRatifies is acceptance A2 (appendix F18): an agent
// asks another agent, which answers in its own name (actor, connection,
// session); asked of a role, the first valid answer wins and a later one
// gets decision_closed quoting it verbatim; the asker's responsible human
// ratifies on the web, which no agent and no token can. Guards
// role_first_wins and ratify_floor.
func TestAgentAsksAgentHumanRatifies(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev2 := w.Agent("rev-2", "box-d", "reviewer", apitest.WithScopes("read", "write", "decide"))
		t1, t2 := w.ticket(), w.ticket()

		// Agent asks agent, with ratification.
		d1 := w.raise(w.impl, w.request("technical", "rev-1", []string{t1}, body{"requires_ratification": true})).Decision.Key
		ack := w.answered(w.rev, d1, body{"kind": "option", "option": "B", "comment": "Agree; cap the cache at three zoom levels."})
		if ack.Decision.Ratification != api.RatificationPending || ack.Decision.RatifiedBy != apitest.LeadHandle || ack.UnblockedCount != 1 ||
			ack.AnsweredBy == nil || ack.AnsweredBy.Handle != "rev-1" || ack.AnsweredBy.HostLabel != "box-c" || ack.AnsweredBy.Session != w.rev.SessionID {
			t.Fatalf("rev-1's answer: %+v %+v", ack, ack.AnsweredBy)
		}
		v := w.get(w.lead, d1)
		a := v.EffectiveAnswer
		if a == nil || a.By.Handle != "rev-1" || a.By.Kind != "agent" || a.By.Connection != w.rev.ConnectionID || a.By.Session != w.rev.SessionID ||
			a.HumanBacked || v.HumanBacked {
			t.Fatalf("the answer's identity: %+v", a)
		}

		// Asked of a role: the first valid answer wins; the second learns
		// so in one round trip, with the answer verbatim.
		d2 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{t2}, nil)).Decision.Key
		version := w.get(w.lead, d2).Version
		w.answered(w.rev, d2, body{"expected_version": version, "kind": "change", "option": "A", "text": hostileText})
		p := w.answer(rev2, d2, body{"expected_version": version, "kind": "option", "option": "B"}).
			WantProblem(t, http.StatusConflict, problem.CodeDecisionClosed)
		var quoted api.DecisionAnswerBrief
		extra(t, p, "answer", &quoted)
		if quoted.Text != hostileText || quoted.Kind != "change" || quoted.By.Handle != "rev-1" {
			t.Fatalf("decision_closed quotes %+v", quoted)
		}
		if n := w.count("SELECT COUNT(*) FROM decision_answer WHERE decision_id = (SELECT id FROM decision WHERE number = 2)"); n != 1 {
			t.Fatalf("%s has %d answers; the losing racer's is not one", d2, n)
		}

		// Only the asker's responsible human ratifies, on the web.
		w.answer(w.rev, d1, body{"kind": "ratify"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		w.answer(rev2, d1, body{"kind": "ratify"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		token := w.humanCLI("lead")
		w.answer(token, d1, body{"kind": "ratify"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		r := w.answered(w.lead, d1, body{"kind": "ratify", "comment": "Agreed."})
		if r.Decision.Ratification != api.RatificationRatified || r.Decision.State != api.DecisionAnswered {
			t.Fatalf("ratified: %+v", r.Decision)
		}
		if v := w.get(w.lead, d1); !v.HumanBacked || v.Ratification != api.RatificationRatified {
			t.Fatalf("after ratification: human_backed %v, ratification %s", v.HumanBacked, v.Ratification)
		}
		w.Check(t)
	})
}

// TestHumanOnlyRefusedWithWhoCan is acceptance A3 (appendix F11): an
// agent's answer to a human-only request is refused with who_can and
// changes nothing, a case per seed kind: the four human-only kinds, and
// the two kinds agents answer made human-only by their addressee (a
// technical one addressed to lead included). Guards effective_authority
// and addressee_human_only.
func TestHumanOnlyRefusedWithWhoCan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cases := []struct {
			kind, addressee string
			roles           []string
			// byAddressee: the kind admits agents; the addressee makes the
			// request human-only.
			byAddressee bool
		}{
			{"reversal", "rev-1", []string{"owner"}, false},
			{"product-direction", "rev-1", []string{"owner"}, false},
			{"merge", "rev-1", nil, false},
			{"scope", "role:reviewer", nil, false},
			{"process", "lead", nil, true},
			{"technical", "lead", nil, true},
			{"technical", "role:owner", nil, true},
			{"technical", "any_human", nil, true},
		}
		for _, c := range cases {
			tk := w.ticket()
			key := w.raise(w.lead, w.request(c.kind, c.addressee, []string{tk}, nil)).Decision.Key
			before := w.get(w.lead, key)
			head := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'")
			p := w.answer(w.rev, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
			if p.WhoCan == nil || p.WhoCan.Kind != "human" || p.WhoCan.Credential != "web_session" ||
				strings.Join(p.WhoCan.Roles, ",") != strings.Join(c.roles, ",") || !contains(p.WhoCan.Actors, apitest.LeadHandle) {
				t.Errorf("%s to %s: who_can %+v", c.kind, c.addressee, p.WhoCan)
			}
			who := "humans"
			if len(c.roles) > 0 {
				who = "humans with role " + strings.Join(c.roles, " or ")
			}
			want := fmt.Sprintf("%s is a '%s' decision; in PA only %s may answer it.", key, c.kind, who)
			if c.byAddressee {
				want = fmt.Sprintf("%s is a '%s' decision addressed to %s, so in PA only %s may answer it.", key, c.kind, c.addressee, who)
			}
			if p.Detail != want {
				t.Errorf("%s to %s: detail %q; want %q", c.kind, c.addressee, p.Detail, want)
			}
			after := w.get(w.lead, key)
			if after.Version != before.Version || after.State != api.DecisionOpen || len(after.Answers) != 0 {
				t.Errorf("%s to %s: the refused answer changed the decision: %+v", c.kind, c.addressee, after)
			}
			if n := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'"); n != head {
				t.Errorf("%s to %s: the refused answer recorded %d events", c.kind, c.addressee, n-head)
			}
			if s := w.state(tk); s != "ready" {
				t.Errorf("%s: %s is %s", key, tk, s)
			}
		}
		// The refusals reach the security-event stream (appendix A3).
		w.RunJob(t, "secevent.flush")
		n := w.count("SELECT COALESCE(SUM(count), 0) FROM security_event WHERE code = 'human_only_decision' AND credential_id = ?",
			w.rev.CredentialID)
		if n != len(cases) {
			t.Errorf("the security-event stream recorded %d human_only_decision refusals of rev-1; want %d", n, len(cases))
		}
		// An agent that itself holds the role owner is addressed by a
		// request to role:owner, which is human-only all the same.
		owner := w.Agent("own-1", "box-e", "owner", apitest.WithScopes("read", "write", "decide"))
		tk := w.ticket()
		key := w.raise(w.lead, w.request("technical", "role:owner", []string{tk}, nil)).Decision.Key
		w.answer(owner, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		if v := w.get(w.lead, key); v.State != api.DecisionOpen || !v.HumanOnly {
			t.Errorf("%s to role:owner: state %s, human_only %v", key, v.State, v.HumanOnly)
		}
		w.Check(t)
	})
}

// TestAgentCannotRecordOwnerDecision is acceptance S5: an agent's
// decision.record and its decision entry are refused, and so is a human's
// record without the kind's authority; a human's answer from a token is
// refused while answers_need_web is on, and once an admin turns it off is
// recorded "via token", never human-backed, so a later request superseding
// it is not a reversal. Guards record_floor and token_not_backed.
func TestAgentCannotRecordOwnerDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		record := body{"idempotency_key": w.key("record"), "kind": "product-direction", "question": "Which receipts list the discount first?",
			"answer": body{"text": "Every receipt: the discount above the gift card."}, "source": "Planning call", "fields": body{"tickets": []string{tk}}}
		w.impl.Call("decision.record", apitest.P{"ws": "PA"}, record).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.impl.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("entry"), "type": "decision", "body": "Discount first."}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedEntryType)
		dev := w.Human("dev-1", apitest.Member, "PA")
		dev.Call("decision.record", apitest.P{"ws": "PA"}, record).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		if n := w.count("SELECT COUNT(*) FROM decision"); n != 0 {
			t.Fatalf("%d decisions were recorded", n)
		}

		// A human's token answers nothing while answers_need_web is on.
		token := w.humanCLI("lead")
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, nil)).Decision.Key
		w.answer(token, d1, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)

		// An admin turns it off, on the record; the token's answer is then
		// recorded via token, never human-backed.
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": "PA"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		off := false
		cfg.Config.AnswersNeedWeb = &off
		w.lead.Call("config.change", apitest.P{"ws": "PA"}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config}).
			WantStatus(t, http.StatusOK)
		ack := w.answered(token, d1, body{"kind": "option", "option": "A", "comment": "From the laptop CLI."})
		v := w.get(w.lead, d1)
		if v.EffectiveAnswer == nil || v.EffectiveAnswer.HumanBacked || !v.EffectiveAnswer.ViaToken || v.HumanBacked ||
			w.count("SELECT human_backed FROM decision_answer WHERE id = ?", ack.Answer) != 0 {
			t.Fatalf("a token's answer: %+v; human_backed %v", v.EffectiveAnswer, v.HumanBacked)
		}
		// A later request superseding it keeps its kind: it is no reversal.
		later := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, body{"supersedes": d1}))
		if later.Decision.Kind != "technical" || len(later.Changed) != 0 {
			t.Fatalf("superseding a token's answer: %+v", later)
		}
		// Still, a token answers no human-only request.
		d3 := w.raise(w.impl, w.request("scope", "role:owner", nil, nil)).Decision.Key
		w.answer(token, d3, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.Check(t)
	})
}

// TestLintRefusesNeverRewrites is I13 (slice 2b plan, section 7): an
// answer whose words the lint refuses stores nothing (no answer, no event,
// no entry, the decision as it was) and is never rewritten: the refusal
// names each match and its fix, alone and as a batch's item, and the
// human's edited words are then stored byte for byte. Guard answer_lint.
func TestLintRefusesNeverRewrites(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		key := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, nil)).Decision.Key
		before := w.get(w.lead, key)
		head := w.count("SELECT event_seq FROM workspace WHERE key = 'PA'")
		bad := "See the trace at /home/alice/traces/run3."
		p := w.answer(w.lead, key, body{"kind": "change", "option": "A", "text": bad, "comment": "Phone draft."}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRedactionLint)
		var matches []struct {
			Field string `json:"field"`
			Rule  string `json:"rule"`
			Fix   string `json:"fix"`
		}
		extra(t, p, "matches", &matches)
		if len(matches) == 0 || matches[0].Field != "text" || matches[0].Fix == "" {
			t.Fatalf("matches %+v", matches)
		}
		// As a batch's item: the item is refused, the batch answers 200.
		var batch api.DecisionAnswerBatchOut
		w.lead.Call("decision.answer_batch", nil, body{"idempotency_key": w.key("batch"), "answers": []any{
			body{"decision": key, "expected_version": before.Version, "kind": "other", "text": "Fine.", "comment": bad}}}).
			WantStatus(t, http.StatusOK).JSON(t, &batch)
		if len(batch.Results) != 1 || batch.Results[0].Status != http.StatusUnprocessableEntity {
			t.Fatalf("batch: %+v", batch.Results)
		}
		after := w.get(w.lead, key)
		if after.Version != before.Version || len(after.Answers) != 0 || after.State != api.DecisionOpen ||
			w.count("SELECT event_seq FROM workspace WHERE key = 'PA'") != head || w.count("SELECT COUNT(*) FROM entry WHERE type = 'decision'") != 0 {
			t.Fatalf("a refused answer stored something: %+v", after)
		}
		// The human edits the words; they are stored as sent.
		edited := "See the trace of run 3, attached to " + tk + ".\r\n  Thanks "
		ack := w.answered(w.lead, key, body{"kind": "change", "option": "A", "text": edited, "comment": "Phone draft."})
		if got := w.text("SELECT text FROM decision_answer WHERE id = ?", ack.Answer); got != edited {
			t.Fatalf("stored %q; sent %q", got, edited)
		}
		w.Check(t)
	})
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
