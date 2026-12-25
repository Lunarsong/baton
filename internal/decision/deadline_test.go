package decision_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// withDefault is a raise's fields with a default at after from now.
func (w *world) withDefault(after time.Duration, action string, more body) body {
	f := body{"default": body{"option": "A", "deadline": w.Clock.NowMs() + after.Milliseconds(), "on_deadline": action}}
	for k, v := range more {
		f[k] = v
	}
	return f
}

// tick runs the deadline job once.
func (w *world) tick() { w.t.Helper(); w.RunJob(w.t, decision.JobName) }

// TestDefaultAppliedAsSystem (appendix A6; ruling R48): past its deadline,
// a request agents may answer gets its default, applied by the deadline
// job as the system: an answer with no words, the default option, kind
// default; the decision is defaulted, its waits close and its entries are
// the system's. Guard default_system.
func TestDefaultAppliedAsSystem(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket()
		key := w.raise(w.impl, w.request("technical", "role:reviewer", []string{tk}, w.withDefault(4*time.Hour, "apply_default", nil))).Decision.Key
		w.Clock.Advance(4*time.Hour + time.Second)
		w.tick()
		v := w.get(w.lead, key)
		a := v.EffectiveAnswer
		if v.State != api.DecisionDefaulted || a == nil || a.Kind != api.AnswerDefault || a.Option != "A" || a.Text != "" || a.Comment != "" ||
			a.By.Kind != "system" || a.HumanBacked {
			t.Fatalf("defaulted: %s %+v", v.State, a)
		}
		ev := w.lastEvent("decision.defaulted")
		if ev["kind"] != "default" || ev["text"] != nil {
			t.Fatalf("decision.defaulted: %v", ev)
		}
		if actor := w.text("SELECT actor_kind FROM event WHERE type = 'decision.defaulted'"); actor != "system" {
			t.Fatalf("decision.defaulted's actor is %s", actor)
		}
		es := w.entries(tk)
		if len(es) != 1 || es[0].AuthorKind != "system" {
			t.Fatalf("the default's entries: %+v", es)
		}
		w.move(w.impl, tk, "in-progress", nil).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestHumanOnlyEscalates (appendix A6): apply_default on a request only
// humans may answer is stored as escalate, and the reply says so; past the
// deadline the job escalates it, never defaulting it: it stays open and
// blocking, and the workspace's admins may then answer it, though they
// lack the kind's role. Guards escalate_not_default and escalate_admins.
func TestHumanOnlyEscalates(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		admin := w.Human("ops-1", apitest.Admin, "PA") // an admin without role owner
		tk := w.ticket()
		out := w.raise(w.impl, w.request("product-direction", "role:owner", []string{tk}, w.withDefault(time.Hour, "apply_default", nil)))
		if len(out.Changed) != 1 || out.Changed[0] != (api.RaiseChange{Field: "on_deadline", Sent: "apply_default", Stored: "escalate", Why: "human_only"}) {
			t.Fatalf("raise: %+v", out)
		}
		key := out.Decision.Key
		w.answer(admin, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		w.Clock.Advance(time.Hour + time.Second)
		w.tick()
		v := w.get(w.lead, key)
		if v.State != api.DecisionOpen || v.EscalatedAt == 0 || len(v.Answers) != 0 || v.OnDeadlineSent != "apply_default" {
			t.Fatalf("escalated: %s escalated_at %d answers %d", v.State, v.EscalatedAt, len(v.Answers))
		}
		if ev := w.lastEvent("decision.escalated"); ev["key"] != key {
			t.Fatalf("decision.escalated: %v", ev)
		}
		w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		// A second tick changes nothing.
		version := v.Version
		w.tick()
		if w.get(w.lead, key).Version != version {
			t.Fatal("a second tick changed the escalated decision")
		}
		w.answered(admin, key, body{"kind": "option", "option": "A"})
		w.Check(t)
	})
}

// TestDeadlineServerClock (ruling R48): the deadline command judges a
// deadline by the server's own time under the lock: nothing at the
// deadline's millisecond before, the default just after. Guard
// deadline_clock.
func TestDeadlineServerClock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.raise(w.impl, w.request("technical", "role:reviewer", nil, w.withDefault(4*time.Hour, "apply_default", nil))).Decision.Key
		w.Clock.Advance(4*time.Hour - time.Millisecond)
		w.tick()
		if v := w.get(w.lead, key); v.State != api.DecisionOpen {
			t.Fatalf("a millisecond early: %s", v.State)
		}
		w.Clock.Advance(time.Millisecond)
		w.tick()
		if v := w.get(w.lead, key); v.State != api.DecisionDefaulted {
			t.Fatalf("at the deadline: %s", v.State)
		}
		w.Check(t)
	})
}

// TestDeadlineRestartSafe (ruling R48): one command per due decision, each
// re-checking under the lock, so two ticks racing, or a stale read after
// the first, apply a deadline once; a tick with nothing due takes no lock
// and writes nothing; and a deadline that passed while the server was
// stopped applies at the first tick, recording both times. Guard
// deadline_once.
func TestDeadlineRestartSafe(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k1 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, w.withDefault(4*time.Hour, "apply_default", nil))).Decision.Key
		k2 := w.raise(w.impl, w.request("scope", "role:owner", nil, w.withDefault(4*time.Hour, "escalate", nil))).Decision.Key
		// Nothing due: no lock, no write.
		locks := w.count("SELECT lock_count FROM workspace WHERE key = 'PA'")
		w.tick()
		if n := w.count("SELECT lock_count FROM workspace WHERE key = 'PA'"); n != locks {
			t.Fatalf("a tick with nothing due took %d locks", n-locks)
		}
		// The server was stopped past the deadline: the first tick applies.
		w.Clock.Idle(9 * time.Hour)
		app := w.App.Deps
		var wg sync.WaitGroup
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := decision.RunDeadlines(context.Background(), app.Core, app.Store, app.Clock); err != nil {
					t.Errorf("tick: %v", err)
				}
			}()
		}
		wg.Wait()
		// A stale read: the command again, for each.
		for _, k := range []string{k1, k2} {
			r, err := app.Core.ExecuteAs(context.Background(), "decision.deadline", core.System(""), &api.DecisionDeadlineIn{Key: k})
			if err != nil {
				t.Fatal(err)
			}
			if out := r.Value.(*api.DecisionDeadlineOut); out.Applied != "none" {
				t.Fatalf("a stale command on %s applied %s", k, out.Applied)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM decision_answer"); n != 1 {
			t.Fatalf("%d answers: the default applied more than once", n)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type IN ('decision.defaulted', 'decision.escalated')"); n != 2 {
			t.Fatalf("%d deadline events; want one each", n)
		}
		ev := w.lastEvent("decision.defaulted")
		deadline, applied := ev["deadline"].(float64), ev["applied_at"].(float64)
		if int64(applied)-int64(deadline) < (5 * time.Hour).Milliseconds() {
			t.Fatalf("decision.defaulted records the deadline %v and applied_at %v", deadline, applied)
		}
		w.Check(t)
	})
}

// TestConfigChangeAppliesFromNextAnswer (appendix A6, design 8): an
// authority change applies to open requests from the next answer on: an
// agent's answer after technical becomes human-only is refused, and each
// answer records the config version it was judged under. Guard
// config_version.
func TestConfigChangeAppliesFromNextAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// The config as at the raises: technical, with a longer deadline.
		w.changeConfig(func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if c.DecisionKinds[i].Name == "technical" {
					c.DecisionKinds[i].MinDeadline = 5 * 3600
				}
			}
		})
		k1 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		k2 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, nil)).Decision.Key
		before := w.config().ConfigVersion
		a1 := w.answered(w.rev, k1, body{"kind": "option", "option": "A"})
		w.changeConfig(func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				if c.DecisionKinds[i].Name == "technical" {
					c.DecisionKinds[i].AnswerableBy = []string{workflow.AnswerableHuman}
					c.DecisionKinds[i].Ratification = ""
				}
			}
		})
		after := w.config().ConfigVersion
		w.answer(w.rev, k2, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		a2 := w.answered(w.lead, k2, body{"kind": "option", "option": "B"})
		for _, c := range []struct {
			id   string
			want int64
		}{{a1.Answer, before}, {a2.Answer, after}} {
			if n := int64(w.count("SELECT config_version FROM decision_answer WHERE id = ?", c.id)); n != c.want {
				t.Errorf("answer %s judged under config version %d; want %d", c.id, n, c.want)
			}
		}
		w.Check(t)
	})
}

// TestRatificationStands (appendix A6; ruling R46): a non-blocking
// ratification stands, not ratified, after the kind's
// ratification_stands_after (7 days in the seed), recorded as
// ratification.stood by the system, and leaves the Ratify queue. Guard
// ratification_stood.
func TestRatificationStands(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"requires_ratification": true})).Decision.Key
		w.answered(w.rev, key, body{"kind": "option", "option": "A"})
		queue := func() []api.DecisionRow {
			return w.list(w.lead, url.Values{"waiting_on": {"me"}}).Decisions
		}
		if q := queue(); len(q) != 1 || q[0].Key != key || q[0].WaitingFor != "ratify" {
			t.Fatalf("lead's queue: %+v", q)
		}
		w.Clock.Advance(7*24*time.Hour - time.Second)
		w.tick()
		if v := w.get(w.lead, key); v.Ratification != api.RatificationPending {
			t.Fatalf("before 7 days: %s", v.Ratification)
		}
		w.Clock.Advance(time.Second)
		w.tick()
		if v := w.get(w.lead, key); v.Ratification != api.RatificationStood || v.State != api.DecisionAnswered {
			t.Fatalf("after 7 days: %s %s", v.State, v.Ratification)
		}
		if ev := w.lastEvent("ratification.stood"); ev["key"] != key {
			t.Fatalf("ratification.stood: %v", ev)
		}
		// It is addressed to the decision's raiser, and to no one else.
		var to string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COALESCE(MIN(a.party), '') || ' ' || COUNT(a.party) || ' ' || MIN(d.raised_by) FROM decision d
			JOIN event e ON e.workspace_id = d.workspace_id AND e.object_id = d.id AND e.type = 'ratification.stood'
			LEFT JOIN event_audience a ON a.workspace_id = e.workspace_id AND a.seq = e.seq`).Scan(&to); err != nil {
			t.Fatal(err)
		}
		if f := strings.Split(to, " "); len(f) != 3 || f[1] != "1" || f[0] != "actor:"+f[2] {
			t.Errorf("ratification.stood's audience, its rows and the raiser: %q; want the raiser alone", to)
		}
		if q := queue(); len(q) != 0 {
			t.Fatalf("lead's queue after it stood: %+v", q)
		}
		w.Check(t)
	})
}

// TestDefaultNeverSupersedesHumanBacked (appendix A6; review r-1): a
// request superseding an agent's answer is raised as the kind sent, since
// nothing human-backs that answer yet; once a human ratifies it, it is
// human-backed, and only a later reversal supersedes it. The reversal
// authority is checked again at every answer, the deadline job's default
// included: past its deadline the request escalates, applying no default,
// and the ratified decision stays in force. Guard default_reversal.
func TestDefaultNeverSupersedesHumanBacked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"requires_ratification": true})).Decision.Key
		w.answered(w.rev, d1, body{"kind": "option", "option": "A"})
		out := w.raise(w.impl, w.request("technical", "role:reviewer", nil, w.withDefault(4*time.Hour, "apply_default", body{"supersedes": d1})))
		d2 := out.Decision.Key
		if out.Decision.Kind != "technical" || len(out.Changed) != 0 {
			t.Fatalf("raised over an agent's answer: kind %s, changed %+v", out.Decision.Kind, out.Changed)
		}
		w.answered(w.lead, d1, body{"kind": "ratify"})
		if v := w.get(w.lead, d1); !v.HumanBacked || v.Ratification != api.RatificationRatified {
			t.Fatalf("d1 after lead's ratification: human_backed %v, ratification %s", v.HumanBacked, v.Ratification)
		}
		// An agent's answer meets the reversal check at answer time.
		w.answer(w.rev, d2, body{"kind": "option", "option": "B"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnlyDecision)
		// So does the system's default.
		w.Clock.Advance(4*time.Hour + time.Second)
		w.tick()
		v2, v1 := w.get(w.lead, d2), w.get(w.lead, d1)
		if v2.State != api.DecisionOpen || v2.EscalatedAt == 0 || len(v2.Answers) != 0 {
			t.Fatalf("d2 past its deadline: %s, escalated_at %d, %d answers; want open, escalated, none", v2.State, v2.EscalatedAt, len(v2.Answers))
		}
		if !v1.InForce || v1.SupersededBy != "" || v1.State != api.DecisionAnswered {
			t.Fatalf("d1 after d2's deadline: %s, in force %v, superseded by %q; want answered, in force", v1.State, v1.InForce, v1.SupersededBy)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type IN ('decision.defaulted', 'decision.superseded')"); n != 0 {
			t.Fatalf("%d defaulted or superseded events; want none", n)
		}
		ev := w.lastEvent("decision.escalated")
		if ev["key"] != d2 || !strings.Contains(fmt.Sprint(ev["why"]), d1) {
			t.Fatalf("decision.escalated: %v; want d2's, naming %s", ev, d1)
		}
		w.Check(t)
	})
}

// TestReclassifiedRatificationNotDue (ruling R48; review r-5): a decision
// reclassified while its answer waited on a non-blocking ratification
// takes no ratification, so the deadline job never reads it as due: past
// the 7 days a tick takes no lock and writes nothing, as a tick with
// nothing due must. Guard deadline_reclassified.
func TestReclassifiedRatificationNotDue(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		d1 := w.raise(w.impl, w.request("technical", "role:reviewer", nil, body{"requires_ratification": true})).Decision.Key
		w.answered(w.rev, d1, body{"kind": "option", "option": "A"})
		w.reclassify(w.lead, d1, "scope").WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, d1); v.Ratification != api.RatificationPending || v.RatificationDue == 0 || v.ReclassifiedTo == "" {
			t.Fatalf("d1 reclassified: ratification %s due %d reclassified to %q", v.Ratification, v.RatificationDue, v.ReclassifiedTo)
		}
		w.Clock.Advance(8 * 24 * time.Hour)
		locks, events := w.count("SELECT lock_count FROM workspace WHERE key = 'PA'"), w.count("SELECT COUNT(*) FROM event")
		w.tick()
		w.tick()
		if n := w.count("SELECT lock_count FROM workspace WHERE key = 'PA'"); n != locks {
			t.Fatalf("two ticks with nothing due took %d locks", n-locks)
		}
		if n := w.count("SELECT COUNT(*) FROM event"); n != events {
			t.Fatalf("two ticks with nothing due wrote %d events", n-events)
		}
		w.Check(t)
	})
}

// TestNoDefaultWhereNoAgentMayAnswer (appendix A6; review r-6): a default
// applies only where an agent other than the raiser could
// answer the request as addressed. A process request addressed to role
// reviewer admits no reviewer agent (process admits coordinators) and
// addresses no coordinator; a technical request to role implementer, held
// by the raiser alone, has no one else to answer it. Each is stored
// escalate, shows as human-only with who_can naming no agent role, sits in
// a human's queue, and past its deadline escalates, applying no default.
// Guard agents_can.
func TestNoDefaultWhereNoAgentMayAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cases := []struct {
			kind, addressee string
			after           time.Duration
			refused         *apitest.Client
			code            string
		}{
			{"process", "role:reviewer", 24 * time.Hour, w.rev, problem.CodeHumanOnlyDecision},
			{"technical", "role:implementer", 4 * time.Hour, w.impl, problem.CodeSelfAnswer},
		}
		var keys []string
		for _, c := range cases {
			out := w.raise(w.impl, w.request(c.kind, c.addressee, nil, w.withDefault(c.after, "apply_default", nil)))
			if len(out.Changed) != 1 || out.Changed[0] != (api.RaiseChange{Field: "on_deadline", Sent: "apply_default", Stored: "escalate", Why: "human_only"}) {
				t.Fatalf("a %s request to %s: changed %+v; want apply_default stored as escalate", c.kind, c.addressee, out.Changed)
			}
			key := out.Decision.Key
			keys = append(keys, key)
			v := w.get(w.lead, key)
			if !v.HumanOnly || len(v.WhoCan.Roles) != 0 || v.WhoCan.Kind != "human" {
				t.Fatalf("%s (%s to %s): human_only %v, who_can %+v; want human-only, naming no agent role", key, c.kind, c.addressee, v.HumanOnly, v.WhoCan)
			}
			w.answer(c.refused, key, body{"kind": "option", "option": "A"}).WantProblem(t, http.StatusForbidden, c.code)
		}
		queue := map[string]bool{}
		for _, r := range w.list(w.lead, url.Values{"waiting_on": {"me"}}).Decisions {
			queue[r.Key] = true
		}
		w.Clock.Advance(24*time.Hour + time.Second)
		w.tick()
		for i, key := range keys {
			if !queue[key] {
				t.Errorf("%s is not in lead's queue", key)
			}
			v := w.get(w.lead, key)
			if v.State != api.DecisionOpen || v.EscalatedAt == 0 || len(v.Answers) != 0 {
				t.Errorf("%s (%s to %s) past its deadline: %s, escalated_at %d, %d answers; want open and escalated", key, cases[i].kind,
					cases[i].addressee, v.State, v.EscalatedAt, len(v.Answers))
			}
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'decision.defaulted'"); n != 0 {
			t.Fatalf("%d defaults applied; want none", n)
		}
		w.Check(t)
	})
}

// TestAmendedDefaultAppliesAfterEscalation (review r-9): an amendment
// giving an escalated request a new default restarts its deadline: the
// escalation is cleared, recorded in decision.amended, and past the new
// deadline the job applies the new default. Guard amend_unescalates.
func TestAmendedDefaultAppliesAfterEscalation(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.raise(w.impl, w.request("technical", "role:reviewer", nil, w.withDefault(4*time.Hour, "escalate", nil))).Decision.Key
		w.Clock.Advance(4*time.Hour + time.Second)
		w.tick()
		if v := w.get(w.lead, key); v.EscalatedAt == 0 {
			t.Fatalf("%s past its deadline was not escalated", key)
		}
		deadline := w.Clock.NowMs() + (6 * time.Hour).Milliseconds()
		w.impl.Call("decision.amend", apitest.P{"key": key}, body{"expected_version": w.get(w.lead, key).Version,
			"fields": body{"default": body{"option": "B", "deadline": deadline, "on_deadline": "apply_default"}}}).WantStatus(t, http.StatusOK)
		if v := w.get(w.lead, key); v.EscalatedAt != 0 || v.Default == nil || v.Default.Deadline != deadline {
			t.Fatalf("amended: escalated_at %d, default %+v; want the escalation cleared and the new deadline", v.EscalatedAt, v.Default)
		}
		if ev := w.lastEvent("decision.amended"); ev["unescalated"] != true {
			t.Fatalf("decision.amended: %v; want unescalated", ev)
		}
		w.Clock.Advance(6*time.Hour + time.Second)
		w.tick()
		if v := w.get(w.lead, key); v.State != api.DecisionDefaulted || v.EffectiveAnswer == nil || v.EffectiveAnswer.Option != "B" {
			t.Fatalf("past the amended deadline: %s, %+v; want defaulted to B", v.State, v.EffectiveAnswer)
		}
		w.Check(t)
	})
}

// TestDelegatedDeadlineEscalates (appendix A6; review r-8): a delegated
// decision keeps its deadline. Past it, with the delegate silent, the job
// escalates it, applying no default: it stays delegated and blocking, it
// reaches the admins' queue, and they may take it back with an answer. A decision
// an agent raised cannot be delegated to that agent, or to
// a role only it holds, since no session of it may send the final. Guards
// delegated_escalates and delegate_not_raiser.
func TestDelegatedDeadlineEscalates(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		admin := w.Human("ops-1", apitest.Admin, "PA") // an admin without role owner
		tk := w.ticket()
		key := w.raise(w.impl, w.request("scope", "role:owner", []string{tk}, w.withDefault(4*time.Hour, "escalate", nil))).Decision.Key
		for _, to := range []string{"impl-1", "role:implementer"} {
			p := w.answer(w.lead, key, body{"kind": "delegate", "delegate_to": to}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
			if p.Field != "delegate_to" {
				t.Fatalf("delegating to %s: %+v", to, p)
			}
		}
		w.answered(w.lead, key, body{"kind": "delegate", "delegate_to": "role:reviewer"})
		w.Clock.Advance(4*time.Hour + time.Second)
		w.tick()
		v := w.get(w.lead, key)
		if v.State != api.DecisionDelegated || v.EscalatedAt == 0 || !v.Overdue {
			t.Fatalf("delegated past its deadline: %s, escalated_at %d, overdue %v; want delegated and escalated", v.State, v.EscalatedAt, v.Overdue)
		}
		if ev := w.lastEvent("decision.escalated"); ev["key"] != key || !strings.Contains(fmt.Sprint(ev["why"]), "role:reviewer") {
			t.Fatalf("decision.escalated: %v", ev)
		}
		w.move(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		// It reaches the admins' queue, to be taken back.
		queue := map[string]string{}
		for _, r := range w.list(admin, url.Values{"waiting_on": {"me"}}).Decisions {
			queue[r.Key] = r.WaitingFor
		}
		if queue[key] != "answer" {
			t.Fatalf("ops-1's queue after the escalation: %v; want %s to answer", queue, key)
		}
		a := w.answered(admin, key, body{"kind": "option", "option": "A"})
		if len(a.Unblocked) != 1 || a.Unblocked[0] != tk {
			t.Fatalf("the admin's answer unblocked %v", a.Unblocked)
		}
		w.Check(t)
	})
}
