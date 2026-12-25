package ticket_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// TestHumanOnlyTransitionRefusesTokens: a human-only edge (wont-fix,
// approve) refuses an agent's session and a human's CLI session with 403
// human_only and who_can naming a web session and lead, before the version
// and the rules; lead's web session makes the move (guard floor_edge).
func TestHumanOnlyTransitionRefusesTokens(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-b", "implementer")
		cli := w.humanCLI("dev-1", apitest.PA)
		key := w.create(agent, apitest.PA, nil)

		// The move carries a reason but not the field wont-fix requires:
		// stage 7 refuses it before stage 10 would.
		for _, c := range []*apitest.Client{agent, cli} {
			p := w.try(c, key, "wont-fix", body{"reason": "Duplicate"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			if p.WhoCan.Credential != "web_session" || p.WhoCan.Kind != "human" || !contains(p.WhoCan.Actors, "lead") {
				t.Errorf("%s: who_can %+v; want a human's web session, naming lead", c.Handle, *p.WhoCan)
			}
			if !strings.Contains(p.Detail, "Moving "+key+" to Won't fix is human-only in PA") || !strings.Contains(p.Detail, c.Handle) {
				t.Errorf("%s: detail %q", c.Handle, p.Detail)
			}
		}
		if p := w.try(agent, key, "wont-fix", body{"reason": "Duplicate"}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly); !strings.Contains(p.Detail, "impl-1 is an agent") || !strings.Contains(p.Detail, "box-b") {
			t.Errorf("detail %q does not say an agent on box-b asked", p.Detail)
		}
		w.wantUnchanged(key, 1)

		// approve: human-only, and nothing else to refuse.
		w.walk(agent, key, "awaiting-approval")
		v := w.version(key)
		for _, c := range []*apitest.Client{agent, cli} {
			w.try(c, key, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		w.wantUnchanged(key, v)
		w.move(w.lead, key, "approved", nil)

		// lead's web session makes a human-only move, attributed to it.
		other := w.create(agent, apitest.PA, nil)
		w.move(w.lead, other, "wont-fix", enter("wont-fix"))
		by := w.get(w.lead, other, nil).Ticket.Changed.By
		if by.Handle != "lead" || by.Kind != "human" || by.Credential != "web_session" {
			t.Errorf("the move's actor is %+v; want lead, human, web_session", by)
		}
	})
}

// TestAllowedRolesGuard: an edge with allowed_roles refuses a mover that
// acts with none of them, agent or human, with 403 role_not_held naming the
// roles and who holds them (guard allowed_roles).
func TestAllowedRolesGuard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			guards, _ := edge(t, cfg, "in-review", "awaiting-approval")["guards"].(map[string]any)
			guards["allowed_roles"] = []any{"reviewer"}
		})
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		qa := w.HumanWithRoles("qa-1", apitest.Member, []string{"reviewer"}, apitest.PA)

		key := w.create(impl, apitest.PA, nil)
		w.walk(impl, key, "in-review")
		// impl took the claim to enter in-progress; it lets go for review.
		impl.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		v := w.version(key)
		for _, c := range []*apitest.Client{impl, dev} {
			p := w.try(c, key, "awaiting-approval", nil).WantProblem(t, http.StatusForbidden, problem.CodeRoleNotHeld)
			if !reflect.DeepEqual(p.WhoCan.Roles, []string{"reviewer"}) || !contains(p.WhoCan.Actors, "rev-1") || !contains(p.WhoCan.Actors, "qa-1") {
				t.Errorf("%s: who_can %+v; want the role reviewer, naming rev-1 and qa-1", c.Handle, *p.WhoCan)
			}
		}
		w.wantUnchanged(key, v)
		w.move(rev, key, "awaiting-approval", nil)

		other := w.create(impl, apitest.PA, nil)
		w.walk(impl, other, "in-review")
		w.move(qa, other, "awaiting-approval", nil)
	})
}

// TestAllowedRolesOnHumanOnlyEdge: an edge that is both human-only and
// limited to allowed_roles needs both: a member in a web session without
// the role gets 403 role_not_held, an agent 403 human_only whose who_can
// names only the humans holding the role, and a human with the role makes
// the move (guard allowed_roles; review finding
// semantics-allowed-roles-bypassed-on-human-only-edge).
func TestAllowedRolesOnHumanOnlyEdge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			guards, _ := edge(t, cfg, "awaiting-approval", "approved")["guards"].(map[string]any)
			guards["allowed_roles"] = []any{"owner"}
		})
		impl := w.Agent("impl-1", "box-a", "implementer")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		key := w.create(impl, apitest.PA, nil)
		w.walk(impl, key, "awaiting-approval")
		v := w.version(key)

		p := w.try(dev, key, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeRoleNotHeld)
		if !reflect.DeepEqual(p.WhoCan.Roles, []string{"owner"}) || !contains(p.WhoCan.Actors, "lead") || contains(p.WhoCan.Actors, "dev-1") {
			t.Errorf("dev-1: who_can %+v; want the role owner, naming lead and not dev-1", *p.WhoCan)
		}
		p = w.try(impl, key, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if !reflect.DeepEqual(p.WhoCan.Roles, []string{"owner"}) || !contains(p.WhoCan.Actors, "lead") || contains(p.WhoCan.Actors, "dev-1") {
			t.Errorf("impl-1: who_can %+v; want the role owner, naming lead and not dev-1", *p.WhoCan)
		}
		w.wantUnchanged(key, v)
		w.move(w.lead, key, "approved", nil)
	})
}

// TestTransitionNotAllowedListsTargets: a move along no edge is 422
// transition_not_allowed, alone, naming the allowed targets with what each
// needs and which of its guards would pass as pending; nothing changes
// (guard edge_exists).
func TestTransitionNotAllowedListsTargets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)

		want := []workflow.Target{
			{To: "ready", Needs: []string{}},
			{To: "wont-fix", HumanOnly: true, Needs: []string{"fields.wont_fix_reason"}},
		}
		r := w.try(agent, key, "done", body{"fields": body{"merged_revision": "abcdef1"}})
		p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		var got struct {
			From    string            `json:"from"`
			To      string            `json:"to"`
			Allowed []workflow.Target `json:"allowed"`
		}
		r.JSON(t, &got)
		if got.From != "backlog" || got.To != "done" || !reflect.DeepEqual(got.Allowed, want) {
			t.Errorf("from %q, to %q, allowed %s; want backlog, done, %s", got.From, got.To, jsonOf(t, got.Allowed), jsonOf(t, want))
		}
		if p.Detail != key+" cannot move from backlog to done." || p.Fix != "Move "+key+" to one of the allowed states." {
			t.Errorf("detail %q, fix %q", p.Detail, p.Fix)
		}
		if len(p.Violations) != 0 {
			t.Errorf("a missing edge is reported alone; got violations %+v", p.Violations)
		}
		w.wantUnchanged(key, 1)

		// ticket.get lists the same moves.
		if next := w.get(agent, key, nil).NextTransitions; !reflect.DeepEqual(next, want) {
			t.Errorf("next_transitions %s; want %s", jsonOf(t, next), jsonOf(t, want))
		}
		// An unknown state is refused the same way.
		w.try(agent, key, "nowhere", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		w.wantUnchanged(key, 1)
	})
}

// TestRequiredFieldsAllReportedAtOnce: a move that misses the target's
// required fields is 422 required_fields_missing listing every one with its
// type, beside any other broken rule, with one fix_call that corrects them
// all; resent with them, the move is made (guard required_fields).
func TestRequiredFieldsAllReportedAtOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-progress")
		v := w.version(key)

		sum := body{"expected_version": float64(w.summaryVersion(key)), "status": "Ready for review."}
		p := w.try(agent, key, "in-review", body{"summary": sum}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if p.Detail != "Moving "+key+" to in-review needs 2 fields." || p.Fix != "Resend once with both fields." {
			t.Errorf("detail %q, fix %q", p.Detail, p.Fix)
		}
		wantViolations(t, p, "required_fields_missing fields.head_revision", "required_fields_missing fields.verification")
		if p.Violations[0].Type != "revision: 7 to 40 hex characters" || p.Violations[1].Type != "table: check | result | evidence" {
			t.Errorf("violation types %q, %q", p.Violations[0].Type, p.Violations[1].Type)
		}
		wantFix := body{"expected_version": float64(v), "to": "in-review", "fields": body{"head_revision": "…",
			"verification": []any{body{"check": "…", "result": "…", "evidence": "…"}}}, "summary": sum}
		if p.FixCall == nil || p.FixCall.Method != http.MethodPost || p.FixCall.Path != "/v1/tickets/"+key+"/transition" ||
			!reflect.DeepEqual(p.FixCall.Body, wantFix) {
			t.Errorf("fix_call %s; want POST /v1/tickets/%s/transition with %s", jsonOf(t, p.FixCall), key, jsonOf(t, wantFix))
		}

		// A field of the wrong type is reported beside the missing one.
		p = w.try(agent, key, "in-review", body{"fields": body{"head_revision": "not hex"}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing fields.verification", "validation_failed fields.head_revision")
		w.wantUnchanged(key, v)

		out := w.move(agent, key, "in-review", enter("in-review"))
		if out.Ticket.Version != v+1 {
			t.Errorf("version %d after the move; want %d", out.Ticket.Version, v+1)
		}
		got := w.get(agent, key, query("full", "true")).Ticket
		if got.State != "in-review" || got.Fields["head_revision"] != "a1b2c3d" {
			t.Errorf("after the move: state %s, fields %v", got.State, got.Fields)
		}
	})
}

// TestReopenNeedsReason: an edge with requires_reason refuses a move
// without one as a required_fields_missing violation on "reason", whose
// fix_call adds it; the reason is recorded in the event (guard
// requires_reason).
func TestReopenNeedsReason(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, key, "wont-fix", enter("wont-fix"))
		v := w.version(key)

		p := w.try(w.lead, key, "ready", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		wantViolations(t, p, "required_fields_missing reason")
		if p.Detail != "Moving "+key+" to ready needs a reason." {
			t.Errorf("detail %q", p.Detail)
		}
		if b, _ := p.FixCall.Body.(map[string]any); b == nil || b["reason"] != "…" || b["to"] != "ready" {
			t.Errorf("fix_call %s does not add the reason", jsonOf(t, p.FixCall))
		}
		w.try(w.lead, key, "ready", body{"reason": "   "}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		w.wantUnchanged(key, v)

		w.move(w.lead, key, "ready", body{"reason": "The duplicate was closed by mistake"})
		e := w.lastEvent(key)
		if e.Type != ticket.EventTransitioned || e.Payload["reason"] != "The duplicate was closed by mistake" ||
			e.Payload["from"] != "wont-fix" || e.Payload["to"] != "ready" {
			t.Errorf("event %s %v", e.Type, e.Payload)
		}
	})
}

// TestBlockedListsEachWait: with made-up open waits, a move past them is
// 409 blocked listing each wait, beside any other broken rule; only a human
// in a web session may confirm past them, and the event records the waits
// confirmed (guard no_open_waits).
func TestBlockedListsEachWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		waits := []workflow.Wait{
			{ID: "w_1", Kind: "decision", Target: "PA-D7", OwedBy: map[string]any{"role": "owner", "actors": []any{"lead"}}, Since: 1},
			{ID: "w_2", Kind: "ticket", Target: "PA-3", Since: 2},
		}
		ticket.SetFacts(t, func(context.Context, store.Queryer, int64, string) (workflow.Facts, error) {
			return workflow.Facts{OpenWaits: waits}, nil
		})
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		cli := w.humanCLI("dev-1", apitest.PA)
		key := w.create(agent, apitest.PA, nil)
		w.move(agent, key, "ready", nil)        // backlog → ready has no no_open_waits
		agent.ClaimFirst(t, key, "in-progress") // a first claim assigns the agent (R367)
		v := w.version(key)

		for _, c := range []*apitest.Client{agent, w.lead} {
			r := w.try(c, key, "in-progress", nil)
			p := r.WantProblem(t, http.StatusConflict, problem.CodeBlocked)
			var got struct {
				Waits []workflow.Wait `json:"waits"`
			}
			r.JSON(t, &got)
			if jsonOf(t, got.Waits) != jsonOf(t, waits) {
				t.Errorf("%s: waits %s; want %s", c.Handle, jsonOf(t, got.Waits), jsonOf(t, waits))
			}
			if p.Detail != key+" has 2 open waits that stop the move to in-progress." || !strings.Contains(p.Fix, "confirm_open_waits") {
				t.Errorf("%s: detail %q, fix %q", c.Handle, p.Detail, p.Fix)
			}
		}
		// Only a human's web session confirms.
		for _, c := range []*apitest.Client{agent, cli} {
			w.try(c, key, "in-progress", body{"confirm_open_waits": true}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		w.wantUnchanged(key, v)

		w.move(w.lead, key, "in-progress", body{"confirm_open_waits": true})
		var confirmed []workflow.Wait
		if err := json.Unmarshal([]byte(jsonOf(t, w.lastEvent(key).Payload["confirmed_waits"])), &confirmed); err != nil {
			t.Fatal(err)
		}
		if jsonOf(t, confirmed) != jsonOf(t, waits) {
			t.Errorf("the event records confirmed_waits %s; want %s", jsonOf(t, confirmed), jsonOf(t, waits))
		}

		// Every broken rule at once: missing fields come first, the waits
		// beside them.
		r := w.try(agent, key, "in-review", nil)
		p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if len(p.Violations) < 3 || p.Violations[2].Code != problem.CodeBlocked {
			t.Errorf("violations %+v; want both fields, then the waits", p.Violations)
		}
		if _, ok := p.Extra["waits"]; !ok {
			t.Errorf("the refusal does not list the waits: %s", r.Body)
		}
	})
}

// TestPendingGuardsSlice3: the ledger is empty, so a move records, in its
// event, pending_guards as [] and its acknowledgement none. The claim, the
// lease, the review by another actor and the WIP limits that count claims
// are real (slice 3 plan, section 4), as are a required summary field, the
// summary edit, the column WIP limit and the approval wait of a state that
// awaits a human, and an agent's summary edit of an active ticket records
// none on summary.updated.
func TestPendingGuardsSlice3(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)

		steps := []struct {
			c       *apitest.Client
			to      string
			pending []string
		}{
			{agent, "ready", nil},
			{agent, "in-progress", nil},
			{agent, "in-review", nil},
			{agent, "awaiting-approval", nil},
			{w.lead, "approved", nil},
			{agent, "done", nil},
		}
		for _, s := range steps {
			out := w.move(s.c, key, s.to, enter(s.to))
			if !reflect.DeepEqual(out.PendingGuards, s.pending) {
				t.Errorf("→ %s by %s: pending_guards %q; want %q", s.to, s.c.Handle, out.PendingGuards, s.pending)
			}
			es := w.events(key)
			e := es[len(es)-1]
			want := []any{}
			for _, g := range s.pending {
				want = append(want, g)
			}
			if !reflect.DeepEqual(e.Payload["pending_guards"], want) {
				t.Errorf("→ %s: the event records pending_guards %v; want %v", s.to, e.Payload["pending_guards"], want)
			}
		}
		// The move into in-review carried the agent's summary edit of an
		// active ticket, under its claim: summary.updated records no lease.
		var lease []any
		for _, e := range w.summaryEvents(key) {
			lease = append(lease, e.Payload["pending_guards"])
		}
		if len(lease) != 1 || jsonOf(t, lease[0]) != `[]` {
			t.Errorf("summary.updated records pending_guards %v; want one edit recording []", lease)
		}

		// A human's move records none either.
		other := w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, other, "ready", nil)
		if out := w.move(w.lead, other, "in-progress", nil); len(out.PendingGuards) != 0 {
			t.Errorf("lead → in-progress: pending_guards %q; want none", out.PendingGuards)
		}
		// next_transitions shows each target's pending guards for the
		// caller.
		third := w.create(agent, apitest.PA, nil)
		w.move(agent, third, "ready", nil)
		next := w.get(agent, third, nil).NextTransitions
		if len(next) == 0 || next[0].To != "in-progress" || len(next[0].Pending) != 0 {
			t.Errorf("next_transitions %s", jsonOf(t, next))
		}
	})
}

// TestReviewByOther: the move into awaiting-approval needs a READY review
// by an actor that held no claim on the ticket since its work began
// (slice 3 plan, ruling 5). The holder's own review, a NOT-READY one and
// none at all are refused review_required, naming who may confirm past
// it; a reviewer whose claim ended before the work began counts, and the
// move names the review. A person in a web session may confirm past it,
// which the move records and the card shows as self-reviewed until a
// later move passes on a review; nobody else may. Guard: review_by_other.
func TestReviewByOther(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA)
		agent := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-b", "reviewer")
		cli := w.humanCLI("ops", apitest.PA)
		raw := func(c *apitest.Client, key string, extra body) *apitest.Response {
			b := body{"expected_version": w.version(key), "to": "awaiting-approval"}
			for k, v := range extra {
				b[k] = v
			}
			return c.Call("ticket.transition", apitest.P{"key": key}, b)
		}
		review := func(c *apitest.Client, key, verdict string) {
			c.Call("review.submit", apitest.P{"key": key}, body{"verdict": verdict, "body": "Checked the change."}).WantSuccess(t)
		}
		refused := func(why, key string) {
			t.Helper()
			p := raw(agent, key, nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired)
			if !strings.Contains(p.Fix, "someone who has not held the ticket") || !strings.Contains(p.Fix, "READY review (review.submit)") ||
				!strings.Contains(p.Fix, "confirm_review") || p.WhoCan == nil {
				t.Errorf("%s: fix %q, who_can %v", why, p.Fix, p.WhoCan)
			}
		}

		// rev-1 holds the ticket while it is ready, and releases it before
		// impl-1's work begins.
		key := w.create(agent, apitest.PA, nil)
		w.move(agent, key, "ready", nil)
		rev.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
		rev.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		w.Clock.Advance(time.Minute)
		w.walk(agent, key, "in-review")
		refused("no review", key)
		// A reviewer's note that says so is not a review (BAT-51).
		rev.Call("entry.append", apitest.P{"key": key}, body{"type": "note", "body": "PASS: checked the change.", "idempotency_key": "PA:pass:" + key}).WantSuccess(t)
		refused("a note that says PASS", key)
		if next := w.get(agent, key, nil).NextTransitions; !strings.Contains(jsonOf(t, next), `"to":"awaiting-approval","needs":["review"]`) {
			t.Errorf("next_transitions do not name the review: %s", jsonOf(t, next))
		}
		review(agent, key, "READY")
		refused("the holder's own review", key)
		review(rev, key, "NOT-READY")
		refused("a NOT-READY review", key)
		review(rev, key, "READY")
		raw(agent, key, nil).WantStatus(t, http.StatusOK)
		e := w.lastEvent(key)
		if id, _ := e.Payload["review"].(string); id == "" || e.Payload["self_reviewed"] != nil {
			t.Errorf("the move records review %v, self_reviewed %v", e.Payload["review"], e.Payload["self_reviewed"])
		}

		// A person confirms past it on the web; an agent and a person on
		// the CLI may not.
		other := w.create(agent, apitest.PA, nil)
		w.walk(agent, other, "in-review")
		for _, c := range []*apitest.Client{agent, cli} {
			raw(c, other, body{"confirm_review": true}).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		}
		raw(w.lead, other, body{"confirm_review": true}).WantStatus(t, http.StatusOK)
		if e := w.lastEvent(other); e.Payload["self_reviewed"] != true {
			t.Errorf("the confirmed move records self_reviewed %v", e.Payload["self_reviewed"])
		}
		selfReviewed := func() map[string]bool {
			var b api.BoardGetOut
			w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
			out := map[string]bool{}
			for _, col := range b.Columns {
				for _, k := range col.Cards {
					out[k.Key] = k.SelfReviewed
				}
			}
			return out
		}
		if got := selfReviewed(); !got[other] || got[key] {
			t.Errorf("self-reviewed cards: %v; want %s alone", got, other)
		}
		// Rejected, then passed on a review: the mark ends.
		w.move(w.lead, other, "in-review", nil)
		review(rev, other, "READY")
		raw(agent, other, nil).WantStatus(t, http.StatusOK)
		if got := selfReviewed(); got[other] {
			t.Errorf("%s is still self-reviewed after a review", other)
		}
		w.Check(t)
	})
}

// TestTransitionVersionAndAck: a transition needs the ticket's version
// (428 without, 409 when stale) and is acknowledged with the new version.
func TestTransitionVersionAndAck(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		agent.Call("ticket.transition", apitest.P{"key": key}, body{"to": "ready"}).
			WantProblem(t, http.StatusPreconditionRequired, problem.CodeVersionRequired)
		out := w.move(agent, key, "ready", nil)
		if out.Ticket != (api.TicketRef{Key: key, Version: 2}) || out.EventSeq == 0 {
			t.Errorf("ack %+v", out)
		}
		p := agent.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "in-progress"}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if len(p.EventsSince) != 1 || p.EventsSince[0].Type != ticket.EventTransitioned {
			t.Errorf("events_since %+v", p.EventsSince)
		}
		got := w.get(agent, key, nil).Ticket
		if got.State != "ready" || got.Category != "ready" || got.StateEnteredAt == 0 {
			t.Errorf("after the move: %+v", got)
		}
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
