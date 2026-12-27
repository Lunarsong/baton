package wait_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// allKinds makes PA's ready → in-progress edge name every wait kind, so a
// wait of any kind stops the move.
func allKinds(w *world) {
	w.setConfig(apitest.PA, func(cfg map[string]any) {
		edgeOf(w.t, cfg, "ready", "in-progress")["guards"].(map[string]any)["no_open_waits"] =
			[]any{"decision", "ticket", "question", "approval", "actor", "role", "external"}
	})
}

// blockedBy says which waits a 409 blocked names, by kind, and who owes
// each.
func blockedBy(t *testing.T, p *problem.Problem) map[string]string {
	t.Helper()
	var waits []struct {
		Kind   string `json:"kind"`
		Target string `json:"target"`
		OwedBy struct {
			Party string `json:"party"`
		} `json:"owed_by"`
	}
	b, _ := json.Marshal(p.Extra["waits"])
	if err := json.Unmarshal(b, &waits); err != nil {
		t.Fatalf("the refusal's waits: %v", err)
	}
	out := map[string]string{}
	for _, x := range waits {
		out[x.Kind] = x.OwedBy.Party
	}
	return out
}

// TestBlockedUntilWaitCloses (slice 2c plan, sections 4 and 7): on a
// workflow whose edge names every kind, a ticket blocked on a ticket, an
// actor, a role or an external event is refused the move, the refusal
// naming who owes each; once each closes (the target done, the actor's
// and the role's waits closed by a party, the external one by a human),
// the same move is made. On Basic, whose edges name decision, ticket and
// approval only, an actor wait stops no move. Guards no_open_waits_kinds
// and ticket_wait_close.
func TestBlockedUntilWaitCloses(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// On Basic an actor wait stops no move.
		basic := w.ticket(w.impl, nil)
		w.move(w.impl, basic, "ready", nil)
		w.added(w.impl, basic, body{"kind": "actor", "target": "rev-1", "reason": "Needs rev-1's sign-off"})
		w.move(w.impl, basic, "in-progress", nil)

		allKinds(w)
		tk := w.ticket(w.impl, nil)
		w.move(w.impl, tk, "ready", nil)
		target := w.ticket(w.rev, body{"assignees": []string{"rev-1"}})
		ticketWait := w.added(w.impl, tk, body{"kind": "ticket", "target": target})
		actorWait := w.added(w.impl, tk, body{"kind": "actor", "target": "rev-1"})
		roleWait := w.added(w.impl, tk, body{"kind": "role", "target": "reviewer"})
		extWait := w.added(w.impl, tk, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "run.completed", "status": "success"}})
		p := w.try(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		got := blockedBy(t, p)
		want := map[string]string{"ticket": "rev-1", "actor": "rev-1", "role": "role:reviewer", "external": "lead"}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("the refusal names %s as owing the %s wait; want %s (all: %v)", got[k], k, v, got)
			}
		}
		// Each closes.
		w.walkTo(target, "done")
		if v := w.getWait(tk, ticketWait.Wait.ID); v.State != "satisfied" || v.SatisfiedBySeq == 0 {
			t.Fatalf("the ticket wait after its target's close: %+v", v)
		}
		for _, x := range []struct {
			c  *apitest.Client
			id string
		}{{w.rev, actorWait.Wait.ID}, {w.rev, roleWait.Wait.ID}, {w.lead, extWait.Wait.ID}} {
			v := w.getWait(tk, x.id)
			x.c.Call("wait.close", apitest.P{"key": tk, "id": x.id}, body{"expected_version": v.Version}).WantStatus(t, http.StatusOK)
		}
		w.move(w.impl, tk, "in-progress", nil)
		w.Check(t)
	})
}

// walkTo moves a ticket to done or wont-fix: done along the Basic path, as
// impl-1 with lead's approval.
func (w *world) walkTo(key, state string) {
	w.t.Helper()
	if state == "wont-fix" {
		w.move(w.lead, key, "wont-fix", nil)
		return
	}
	w.walk(key, state)
}

// TestTicketWaitFollowsTarget (P-01): a ticket wait is satisfied in the
// command that closes its target, and reopened by the command that reopens
// it; added on a target already done, it is made satisfied by that close at
// once. Guards ticket_wait_close and ticket_wait_reopen.
func TestTicketWaitFollowsTarget(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		ack := w.added(w.impl, a, body{"kind": "ticket", "target": b})
		w.walk(b, "done")
		v := w.getWait(a, ack.Wait.ID)
		if v.State != "satisfied" {
			t.Fatalf("after %s's close: %+v", b, v)
		}
		var closeSeq int64
		var bt api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": b}, nil).WantStatus(t, http.StatusOK).JSON(t, &bt)
		closeSeq = bt.Ticket.Changed.Seq
		if v.SatisfiedBySeq == 0 || v.SatisfiedBySeq > closeSeq {
			t.Errorf("satisfied by seq %d; the close is at %d", v.SatisfiedBySeq, closeSeq)
		}
		// Added on a closed target: made satisfied at once, by its close.
		c := w.ticket(w.impl, nil)
		late := w.added(w.impl, c, body{"kind": "ticket", "target": b})
		if !late.AlreadySatisfied || late.Wait.State != "satisfied" || late.BySeq != v.SatisfiedBySeq {
			t.Errorf("a wait on a closed ticket: %+v; want already satisfied by seq %d", late, v.SatisfiedBySeq)
		}
		// The reopen reopens a's wait, the newest its close satisfied.
		out := w.move(w.lead, b, "ready", body{"reason": "More to do"})
		v = w.getWait(a, ack.Wait.ID)
		if v.State != "open" {
			t.Fatalf("after %s's reopen: %+v", b, v)
		}
		if out.Waits == nil || out.Waits.Count < 1 {
			t.Errorf("the reopen's acknowledgement names no wait: %+v", out)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'wait.reopened' AND object_id = ?", ack.Wait.ID); n != 1 {
			t.Errorf("%d wait.reopened events", n)
		}
		w.Check(t)
	})
}

// TestTicketWaitOnAProject (guard wait_own_workflow): a ticket's wait on a
// project stands while the project is in any state of its own workflow that
// is open, though the tickets' workflow has no such state, and one on a
// finished project is satisfied at once; a project's own wait on a ticket
// opens again when that ticket reopens.
func TestTicketWaitOnAProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newShaper(t, engine)
		project := w.idea()
		for _, state := range []string{"idea", "building", "checking"} {
			w.put(project, state)
			key := w.ticket(w.impl, nil)
			if ack := w.added(w.impl, key, body{"kind": "ticket", "target": project}); ack.AlreadySatisfied || ack.Wait.State != "open" {
				t.Errorf("a wait on a project in %s: %+v; want it open", state, ack)
			}
		}
		w.put(project, "done")
		if ack := w.added(w.impl, w.ticket(w.impl, nil), body{"kind": "ticket", "target": project}); !ack.AlreadySatisfied {
			t.Errorf("a wait on a finished project: %+v; want it satisfied at once", ack)
		}

		w.put(project, "building")
		target := w.ticket(w.impl, nil)
		own := w.added(w.lead, project, body{"kind": "ticket", "target": target})
		w.walk(target, "done")
		if v := w.getWait(project, own.Wait.ID); v.State != "satisfied" {
			t.Fatalf("the project's wait after %s's close: %+v", target, v)
		}
		w.move(w.lead, target, "ready", body{"reason": "More to do"})
		if v := w.getWait(project, own.Wait.ID); v.State != "open" {
			t.Errorf("the project's wait after %s's reopen is %s; want open", target, v.State)
		}
	})
}

// TestTicketWaitFollowsAProject: the ticket waits on a project close when
// the project is dropped, or its outcome accepted, and open again when it is
// restored or reopened, whatever the config names the projects' type.
func TestTicketWaitFollowsAProject(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, typ := range []string{"arc", "initiative"} {
			w := newShaper(t, engine)
			w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["arc_type"] = typ })
			project, key := w.ticket(w.lead, body{"type": typ}), w.ticket(w.impl, nil)
			on := w.added(w.impl, key, body{"kind": "ticket", "target": project})
			want := func(when, state string) {
				t.Helper()
				if v := w.getWait(key, on.Wait.ID); v.State != state {
					t.Errorf("type %s, %s: the wait on it is %s, want %s", typ, when, v.State, state)
				}
			}
			why := body{"reason": "Not this season"}
			want("in Idea", "open")
			w.move(w.lead, project, "dropped", why)
			want("dropped", "satisfied")
			w.move(w.lead, project, "idea", why)
			want("restored", "open")
			w.put(project, "checking")
			w.move(w.lead, project, "done", nil)
			want("accepted", "satisfied")
			w.move(w.lead, project, "building", why)
			want("reopened", "open")
		}
	})
}

// TestTicketWaitOnADocument: a document's one state is an open one, and it
// has no moves, so a wait on it is satisfied at once and holds nothing.
func TestTicketWaitOnADocument(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newShaper(t, engine)
		doc := w.ticket(w.lead, nil)
		w.put(doc, "document")
		w.sql("UPDATE ticket SET type = 'design' WHERE state = 'document'")
		if ack := w.added(w.impl, w.ticket(w.impl, nil), body{"kind": "ticket", "target": doc}); !ack.AlreadySatisfied {
			t.Errorf("a wait on a document: %+v; want it satisfied at once", ack)
		}
	})
}

// TestReopenCycleNamesAnOpenWait (P-01; 2c's review round 2, S1): a reopen
// whose ticket wait would close a cycle of ticket waits is refused with a
// fix_call that cancels an open wait on the cycle's path, not the satisfied
// wait reopening, which wait.cancel refuses as no longer open. A closing
// ticket's own waits are cancelled (I17), so no command leaves the
// reopening ticket a wait out: the test opens one again under its events,
// and so runs no invariant check after.
func TestReopenCycleNamesAnOpenWait(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b, c := w.ticket(w.impl, nil), w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		aOnB := w.added(w.impl, a, body{"kind": "ticket", "target": b})
		bOnC := w.added(w.impl, b, body{"kind": "ticket", "target": c})
		// b's close satisfies a's wait on it and cancels b's own.
		w.move(w.lead, b, "wont-fix", nil)
		if v := w.getWait(b, bOnC.Wait.ID); v.State != "cancelled" {
			t.Fatalf("b's own wait after its close: %+v", v)
		}
		w.added(w.impl, c, body{"kind": "ticket", "target": a})
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE wait SET state = 'open', cancel_reason = NULL, closed_at = NULL,
			closed_by = NULL WHERE id = ?`, bOnC.Wait.ID); err != nil {
			t.Fatal(err)
		}
		open := w.getWait(b, bOnC.Wait.ID)

		// Reopening a's wait on b would close a → b → c → a.
		p := w.try(w.lead, b, "ready", body{"reason": "More to do"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDependencyCycle)
		if !strings.Contains(p.Detail, aOnB.Wait.ID) {
			t.Errorf("the refusal's detail names not the wait reopening: %q", p.Detail)
		}
		want := "/v1/tickets/" + b + "/waits/" + bOnC.Wait.ID + "/cancel"
		if p.FixCall == nil || p.FixCall.Method != http.MethodPost || p.FixCall.Path != want {
			t.Fatalf("the refusal's fix_call is %+v; want POST %s, b's open wait on c", p.FixCall, want)
		}
		if !strings.Contains(p.Fix, bOnC.Wait.ID) {
			t.Errorf("the refusal's fix names not the open wait: %q", p.Fix)
		}
		fb, _ := json.Marshal(p.FixCall.Body)
		var fix struct {
			ExpectedVersion int64 `json:"expected_version"`
		}
		if err := json.Unmarshal(fb, &fix); err != nil || fix.ExpectedVersion != open.Version {
			t.Fatalf("the fix_call's body %s; want expected_version %d", fb, open.Version)
		}

		// The fix_call is one a person on the web may make, and then the reopen goes through.
		w.lead.Call("wait.cancel", apitest.P{"key": b, "id": bOnC.Wait.ID}, body{"expected_version": fix.ExpectedVersion, "reason": "Breaks a cycle"}).
			WantStatus(t, http.StatusOK)
		w.move(w.lead, b, "ready", body{"reason": "More to do"})
		if v := w.getWait(a, aOnB.Wait.ID); v.State != "open" {
			t.Fatalf("a's wait on b after b's reopen: %+v", v)
		}
	})
}

// TestApprovalWaitLifecycle (P-06; ruling 29): a move into a state that
// awaits a human opens an approval wait, owed by whoever sent the ticket
// for approval (an agent's responsible person, R406) when an approving
// edge names no roles, else by their roles; created into such a
// state, a ticket gets one too. A human's move along a human-only edge
// satisfies it; never cancelled by hand; a config whose state awaits a human
// with no human-only edge out is refused. Guards approval_wait and
// approval_no_exit.
func TestApprovalWaitLifecycle(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "in-review")
		out := w.move(w.impl, tk, "awaiting-approval", nil)
		if out.Waits == nil || out.Waits.Count != 1 {
			t.Fatalf("the move into awaiting-approval opened %+v", out.Waits)
		}
		open := w.waits(tk, "open")
		if len(open) != 1 || open[0].Kind != "approval" || open[0].Target != "awaiting-approval" || open[0].OwedBy != "lead" {
			t.Fatalf("the approval wait: %+v", open)
		}
		// Never cancelled by hand, nor closed, withdrawn or added.
		id := open[0].ID
		w.lead.Call("wait.cancel", apitest.P{"key": tk, "id": id}, body{"expected_version": 1, "reason": "Not needed"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedWaitKind)
		if p := w.lead.Call("wait.close", apitest.P{"key": tk, "id": id}, body{"expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedWaitKind); !strings.HasPrefix(p.Detail, "An approval wait closes itself: ") {
			t.Errorf("closing an approval wait: %q", p.Detail)
		}
		w.addWait(w.impl, tk, body{"kind": "approval", "target": "awaiting-approval"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedWaitKind)
		// An agent cannot approve; lead's approval satisfies it.
		w.try(w.impl, tk, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		w.move(w.lead, tk, "approved", nil)
		if v := w.getWait(tk, id); v.State != "satisfied" {
			t.Fatalf("after the approval: %+v", v)
		}
		// Approve and reject naming different roles: owed by their union,
		// the first named as the party.
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			edgeOf(t, cfg, "awaiting-approval", "approved")["guards"].(map[string]any)["allowed_roles"] = []any{"owner"}
			edgeOf(t, cfg, "awaiting-approval", "in-review")["guards"].(map[string]any)["allowed_roles"] = []any{"approver"}
		})
		t2 := w.ticket(w.impl, nil)
		w.walk(t2, "awaiting-approval")
		v := w.getWait(t2, w.waits(t2, "open")[0].ID)
		if v.OwedBy.Party != "role:owner" || !contains(v.OwedBy.Actors, "lead") {
			t.Errorf("owed by %+v; want role:owner, naming lead", v.OwedBy)
		}
		// A move out by a human along the human-only reject edge
		// satisfies it too.
		ana := w.HumanWithRoles("ana", apitest.Member, []string{"approver"}, apitest.PA)
		w.move(ana, t2, "in-review", body{"reason": "Needs more tests"})
		if v := w.getWait(t2, v.ID); v.State != "satisfied" {
			t.Errorf("after the reject: %+v", v)
		}
		// Created into a state that awaits a human: its approval wait.
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["workflow"].(map[string]any)["initial"] = "awaiting-approval"
		})
		var created api.TicketCreateOut
		w.impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("c"), "title": "Created waiting"}).
			WantStatus(t, http.StatusCreated).JSON(t, &created)
		if created.Waits == nil || created.Waits.Count != 1 || len(w.waits(created.Ticket.Key, "open")) != 1 {
			t.Errorf("created into awaiting-approval: %+v", created)
		}
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["workflow"].(map[string]any)["initial"] = "backlog" })
		// A config leaving a state that awaits a human without a
		// human-only edge out is refused.
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		raw, _ := json.Marshal(cfg.Config)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		for _, x := range m["workflow"].(map[string]any)["transitions"].([]any) {
			e := x.(map[string]any)
			for _, f := range e["from"].([]any) {
				if f == "awaiting-approval" && e["to"] != "wont-fix" {
					g, _ := e["guards"].(map[string]any)
					if g != nil {
						delete(g, "human_only")
					}
				}
			}
		}
		p := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": m}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeApprovalNoExit)
		if states, _ := p.Extra["states"].([]any); len(states) != 1 || states[0] != "awaiting-approval" {
			t.Errorf("approval_no_exit names %v", p.Extra["states"])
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

// TestAwaitsHumanOnAddsWaits (ruling 28): turning awaits_human on for a
// state that holds tickets gives each its approval wait, by the admin, in
// the same command, counted in waits_added. Guard awaits_human_on_waits.
// TestAwaitsHumanEditRefused below: turning it off is refused while the
// state holds tickets. Guard awaits_human_occupied.
func TestAwaitsHumanOnAddsWaits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		w.walk(a, "approved")
		w.walk(b, "approved")
		var cfg api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
		raw, _ := json.Marshal(cfg.Config)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		for _, x := range m["workflow"].(map[string]any)["states"].([]any) {
			if s := x.(map[string]any); s["name"] == "approved" {
				s["awaits_human"] = true
			}
		}
		// approved needs a human-only edge out that approves, to a state
		// neither done nor closed, to await a human: Basic's send back.
		var out api.ConfigChangeOut
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": m}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.WaitsAdded != 2 {
			t.Fatalf("waits_added %d; want 2", out.WaitsAdded)
		}
		for _, k := range []string{a, b} {
			if open := w.waits(k, "open"); len(open) != 1 || open[0].Kind != "approval" || open[0].Target != "approved" {
				t.Errorf("%s: %+v", k, open)
			}
		}
		w.Check(t)
	})
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// TestQuestionWaitClosesOnAnswer (A5): a wait on an addressed question is
// owed by its addressee and satisfied in the command of the addressee's
// answer; a reply by someone else does not close it; a question with no
// addressee cannot be waited on. Withdrawing a question cancels its waits.
// Guard question_wait.
func TestQuestionWaitClosesOnAnswer(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		q := w.question(w.impl, tk, "lead")
		p := w.addWait(w.impl, tk, body{"kind": "question", "target": w.question(w.impl, tk, "")}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Fix, "Address the question first") {
			t.Errorf("the fix: %q", p.Fix)
		}
		ack := w.added(w.impl, tk, body{"kind": "question", "target": q})
		if v := w.getWait(tk, ack.Wait.ID); v.OwedBy.Party != "lead" {
			t.Errorf("owed by %+v; want lead", v.OwedBy)
		}
		// A reply by rev-1 leaves it open; lead's answer satisfies it.
		w.rev.Call("entry.append", apitest.P{"key": tk}, body{"idempotency_key": w.key("r"), "type": "answer", "body": "I think A.",
			"fields": body{"target": q}}).WantStatus(t, http.StatusCreated)
		if v := w.getWait(tk, ack.Wait.ID); v.State != "open" {
			t.Fatalf("after a reply: %+v", v)
		}
		var ans api.EntryAppendOut
		w.lead.Call("entry.append", apitest.P{"key": tk}, body{"type": "answer", "body": "A.", "fields": body{"target": q}}).
			WantStatus(t, http.StatusCreated).JSON(t, &ans)
		if v := w.getWait(tk, ack.Wait.ID); v.State != "satisfied" || v.SatisfiedBySeq != ans.EventSeq {
			t.Errorf("after lead's answer at seq %d: %+v", ans.EventSeq, v)
		}
		// Withdrawn: its waits are cancelled.
		q2 := w.question(w.impl, tk, "role:reviewer")
		ack2 := w.added(w.impl, tk, body{"kind": "question", "target": q2})
		w.impl.Call("entry.set_state", apitest.P{"key": tk, "id": q2}, body{"expected_version": 1, "state": "withdrawn", "reason": "Settled"}).
			WantStatus(t, http.StatusOK)
		if v := w.getWait(tk, ack2.Wait.ID); v.State != "cancelled" {
			t.Errorf("after the withdrawal: %+v", v)
		}
		w.Check(t)
	})
}

// TestWaitCloseParties (R83h): an actor or role wait is closed by hand by
// either party, the one it waits on or the one it is owed to; anyone else
// gets 403 not_wait_party with who_can; an external wait is closed by a
// human only. Guard wait_party.
func TestWaitCloseParties(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		other := w.Agent("impl-2", "box-c", "implementer")
		tk := w.ticket(w.impl, nil)
		a := w.added(w.impl, tk, body{"kind": "actor", "target": "rev-1"})
		p := other.Call("wait.close", apitest.P{"key": tk, "id": a.Wait.ID}, body{"expected_version": 1}).
			WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		if p.WhoCan == nil || !contains(p.WhoCan.Actors, "rev-1") || !contains(p.WhoCan.Actors, "impl-1") {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		w.impl.Call("wait.close", apitest.P{"key": tk, "id": a.Wait.ID}, body{"expected_version": 1, "reason": "Done"}).WantStatus(t, http.StatusOK)
		r := w.added(w.impl, tk, body{"kind": "role", "target": "reviewer"})
		other.Call("wait.close", apitest.P{"key": tk, "id": r.Wait.ID}, body{"expected_version": 1}).
			WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		w.rev.Call("wait.close", apitest.P{"key": tk, "id": r.Wait.ID}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		e := w.added(w.impl, tk, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "run.completed"}})
		w.impl.Call("wait.close", apitest.P{"key": tk, "id": e.Wait.ID}, body{"expected_version": 1}).
			WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
		w.lead.Call("wait.close", apitest.P{"key": tk, "id": e.Wait.ID}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		if v := w.getWait(tk, e.Wait.ID); v.State != "satisfied" || v.Closed == nil || v.Closed.By.Handle != "lead" {
			t.Errorf("the external wait closed: %+v", v)
		}
		w.Check(t)
	})
}

// TestReservedWaitKinds: decision and approval waits are never added by
// hand, a kind that closes itself is never closed by hand, naming what
// closes it, and an approval wait is never cancelled by hand. Guard
// reserved_wait_kind.
func TestReservedWaitKinds(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk, other := w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		w.addWait(w.impl, tk, body{"kind": "decision", "target": "PA-D1"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedWaitKind)
		ack := w.added(w.impl, tk, body{"kind": "ticket", "target": other})
		p := w.impl.Call("wait.close", apitest.P{"key": tk, "id": ack.Wait.ID}, body{"expected_version": 1}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReservedWaitKind)
		if !strings.HasPrefix(p.Detail, "A ticket wait closes itself: it closes when "+other+" is done") {
			t.Errorf("the refusal: %s", p.Detail)
		}
		for _, c := range []struct {
			b    body
			want string
		}{
			{body{"kind": "actor"}, "An actor wait names its target."},
			{body{"kind": "actor", "target": "rev-1", "condition": body{"ref": "9c41e7a", "event": "run.completed", "status": "success"}}, "Only an external wait takes a condition; an actor wait names its target."},
		} {
			if p := w.addWait(w.impl, tk, c.b).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Detail != c.want {
				t.Errorf("wait.add of %v: %q, want %q", c.b, p.Detail, c.want)
			}
		}
		w.Check(t)
	})
}

// TestIdenticalWaitReturned: an identical open wait is returned with
// existing true and recorded once. Guard wait_existing.
func TestIdenticalWaitReturned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		first := w.added(w.impl, tk, body{"kind": "actor", "target": "rev-1"})
		head := w.head(apitest.PA)
		again := w.added(w.impl, tk, body{"kind": "actor", "target": "rev-1"})
		if !again.Existing || again.Wait.ID != first.Wait.ID || w.head(apitest.PA) != head {
			t.Errorf("the second add: %+v (head %d → %d)", again, head, w.head(apitest.PA))
		}
		w.Check(t)
	})
}

// TestWaitWithdrawByAdder (ruling 7): the one who added a wait withdraws
// it, with a reason; anyone else gets 403 not_raiser naming the adder.
// Guard wait_withdraw.
func TestWaitWithdrawByAdder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		ack := w.added(w.impl, tk, body{"kind": "actor", "target": "rev-1"})
		p := w.rev.Call("wait.withdraw", apitest.P{"key": tk, "id": ack.Wait.ID}, body{"idempotency_key": w.key("wr"), "reason": "Not mine"}).
			WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		if p.WhoCan == nil || !contains(p.WhoCan.Actors, "impl-1") {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		w.impl.Call("wait.withdraw", apitest.P{"key": tk, "id": ack.Wait.ID}, body{"idempotency_key": w.key("w"), "reason": "Added on the wrong ticket"}).WantStatus(t, http.StatusOK)
		if v := w.getWait(tk, ack.Wait.ID); v.State != "cancelled" || v.CancelReason != "Added on the wrong ticket" {
			t.Errorf("withdrawn: %+v", v)
		}
		w.Check(t)
	})
}

// TestWaitWithdrawKeyedForAgents (2c's review round 1, S6): wait.withdraw
// carries no version, so an agent must send an idempotency key, and its
// retry of a withdrawal that was made replays the answer, recording
// nothing more, rather than meeting the wait it already withdrew.
func TestWaitWithdrawKeyedForAgents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		ack := w.added(w.impl, tk, body{"kind": "actor", "target": "rev-1"})
		w.impl.Call("wait.withdraw", apitest.P{"key": tk, "id": ack.Wait.ID}, body{"reason": "Added on the wrong ticket"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeIdempotencyKeyRequired)
		if v := w.getWait(tk, ack.Wait.ID); v.State != "open" {
			t.Fatalf("a withdrawal refused for its key changed the wait: %+v", v)
		}
		in := body{"idempotency_key": w.key("withdraw"), "reason": "Added on the wrong ticket"}
		first := w.impl.Call("wait.withdraw", apitest.P{"key": tk, "id": ack.Wait.ID}, in)
		first.WantStatus(t, http.StatusOK)
		head := w.head(apitest.PA)
		again := w.impl.Call("wait.withdraw", apitest.P{"key": tk, "id": ack.Wait.ID}, in)
		again.WantStatus(t, http.StatusOK)
		var a, b map[string]any
		if json.Unmarshal(first.Body, &a) != nil || json.Unmarshal(again.Body, &b) != nil || b["replayed"] != true {
			t.Fatalf("the retry answered %s; want the first answer replayed", again.Body)
		}
		delete(b, "replayed")
		if fmt.Sprint(a) != fmt.Sprint(b) {
			t.Errorf("the retry answered %s; want the first answer replayed, %s", again.Body, first.Body)
		}
		if got := w.head(apitest.PA); got != head {
			t.Errorf("the retry recorded events: the head went from %d to %d", head, got)
		}
		w.Check(t)
	})
}

// TestExternalClosedByHand (R83h; ruling 29): an external wait an agent
// adds is owed by the agent's responsible human, and closed by hand by a
// human; the view's waits block cuts its condition to 100 characters in
// all, the reference first.
func TestExternalClosedByHand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		ref := strings.Repeat("r", 120)
		ack := w.added(w.impl, tk, body{"kind": "external", "condition": body{"ref": ref, "event": strings.Repeat("e", 40), "status": "success"}})
		v := w.getWait(tk, ack.Wait.ID)
		if v.OwedBy.Party != "lead" || v.Condition == nil || v.Condition.Ref != ref {
			t.Errorf("the external wait: %+v", v)
		}
		var out api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		cw := out.Current.Waits
		if cw == nil || cw.Count != 1 || len(cw.Waits) != 1 || cw.Waits[0].Condition == nil {
			t.Fatalf("the view's waits: %+v", cw)
		}
		c := cw.Waits[0].Condition
		if n := len([]rune(c.Ref + c.Event + c.Status)); n != 100 || c.Event != strings.Repeat("e", 40) || !cw.Waits[0].Truncated {
			t.Errorf("the view's condition is %d characters: %+v", n, c)
		}
		w.lead.Call("wait.close", apitest.P{"key": tk, "id": ack.Wait.ID}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestOwedMatchesBlocked (ruling 29): who owes a wait agrees in a blocked
// refusal, wait.list, wait.get, the view, owed.list, the board's
// owed_by_me and for_you, and ticket.list's owed_by_me: a ticket wait on an assigned ticket is owed by
// its assignee, on an unassigned one by the one who asked (an agent's
// responsible human); an actor wait by its actor, a role wait by the
// role's holders, an external wait an agent added by its responsible
// human; an approval wait by any human when an approving edge names no
// roles, else by the holders of the union of their roles, never by the role
// an edge back into the state names, and never by an agent, whatever role
// it holds. A person no longer a member owes nothing: an actor wait on them
// falls to any human, a ticket wait on a ticket assigned to them alone to
// the one who asked. Guard owed_from_target.
func TestOwedMatchesBlocked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		w.move(w.impl, tk, "ready", nil)
		assigned := w.ticket(w.impl, body{"assignees": []string{"pat"}})
		unassigned := w.ticket(w.impl, nil)
		a1 := w.added(w.impl, tk, body{"kind": "ticket", "target": assigned})
		a2 := w.added(w.impl, tk, body{"kind": "ticket", "target": unassigned})
		want := map[string]string{a1.Wait.ID: "pat", a2.Wait.ID: "lead"}
		for _, r := range w.waits(tk, "open") {
			if r.OwedBy != want[r.ID] {
				t.Errorf("wait.list: %s owed by %s; want %s", r.ID, r.OwedBy, want[r.ID])
			}
			if v := w.getWait(tk, r.ID); v.OwedBy.Party != want[r.ID] {
				t.Errorf("wait.get: %s owed by %+v", r.ID, v.OwedBy)
			}
		}
		var out api.TicketGetOut
		w.lead.CallQuery("ticket.get", apitest.P{"key": tk}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		for _, b := range out.Current.Waits.Waits {
			if b.OwedBy != want[b.ID] {
				t.Errorf("the view: %s owed by %s", b.ID, b.OwedBy)
			}
		}
		p := w.try(w.impl, tk, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		var blocked []struct {
			ID     string `json:"id"`
			OwedBy struct {
				Party string `json:"party"`
			} `json:"owed_by"`
		}
		_ = json.Unmarshal(mustJSON(p.Extra["waits"]), &blocked)
		for _, b := range blocked {
			if b.OwedBy.Party != want[b.ID] {
				t.Errorf("the refusal: %s owed by %s", b.ID, b.OwedBy.Party)
			}
		}
		// The owed lists and the board read the same source.
		agree := func(c *apitest.Client, party, key, id, section string) {
			t.Helper()
			if got := w.owedWaits(w.lead, party)[id]; got != section {
				t.Errorf("owed.list by %s: %s in %q; want %q", party, id, got, section)
			}
			if c == nil {
				return
			}
			if got, _ := w.boardOwed(c); got[key] != section {
				t.Errorf("board.get as %s: %s owed_by_me %q; want %q", c.Handle, key, got[key], section)
			}
			var list api.TicketListOut
			c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
			for _, r := range list.Tickets {
				if r.Key == key && r.OwedByMe != section {
					t.Errorf("ticket.list as %s: %s owed_by_me %q; want %q", c.Handle, key, r.OwedByMe, section)
				}
			}
		}
		agree(w.pat, "actor:pat", tk, a1.Wait.ID, api.SectionUnblock)
		agree(w.lead, "actor:lead", tk, a2.Wait.ID, api.SectionUnblock)
		if got := w.owedWaits(w.lead, "actor:pat")[a2.Wait.ID]; got != "" {
			t.Errorf("owed.list by pat holds lead's wait %s in %q", a2.Wait.ID, got)
		}

		// An actor, a role and an external wait, each on its own ticket.
		other := func() string {
			k := w.ticket(w.impl, nil)
			w.move(w.impl, k, "ready", nil)
			return k
		}
		ta, tr, te := other(), other(), other()
		aw := w.added(w.impl, ta, body{"kind": "actor", "target": "rev-1"})
		rw := w.added(w.impl, tr, body{"kind": "role", "target": "reviewer"})
		ew := w.added(w.impl, te, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "deployed", "status": "success"}})
		for _, c := range []struct {
			key, id, party, owner string
			by                    *apitest.Client
		}{
			{ta, aw.Wait.ID, "rev-1", "actor:rev-1", w.rev},
			{tr, rw.Wait.ID, "role:reviewer", "role:reviewer", w.rev},
			{te, ew.Wait.ID, "lead", "actor:lead", w.lead},
		} {
			if v := w.getWait(c.key, c.id); v.OwedBy.Party != c.party {
				t.Errorf("wait.get: %s owed by %+v; want %s", c.id, v.OwedBy, c.party)
			}
			if rows := w.waits(c.key, "open"); len(rows) != 1 || rows[0].OwedBy != c.party {
				t.Errorf("wait.list of %s: %+v; want one owed by %s", c.key, rows, c.party)
			}
			var v api.TicketGetOut
			w.lead.CallQuery("ticket.get", apitest.P{"key": c.key}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
			if cw := v.Current.Waits; cw == nil || len(cw.Waits) != 1 || cw.Waits[0].OwedBy != c.party {
				t.Errorf("the view of %s: %+v; want one owed by %s", c.key, cw, c.party)
			}
			agree(c.by, c.owner, c.key, c.id, api.SectionUnblock)
		}
		if got, _ := w.boardOwed(w.pat); got[ta] != "" || got[tr] != "" || got[te] != "" {
			t.Errorf("board.get as pat: owes %q, %q, %q; want nothing", got[ta], got[tr], got[te])
		}

		// An approval wait on Basic's approving edges, which name no roles:
		// whoever sent the ticket for approval owes it, impl-1's
		// responsible person lead (R406); pat, who may approve it, does
		// not; an agent never.
		ap := w.ticket(w.impl, nil)
		w.walk(ap, "awaiting-approval")
		apw := w.waits(ap, "open")
		if len(apw) != 1 || apw[0].Kind != "approval" || apw[0].OwedBy != "lead" {
			t.Fatalf("the approval wait of %s: %+v", ap, apw)
		}
		agree(w.lead, "actor:lead", ap, apw[0].ID, api.SectionApprove)
		agree(w.pat, "actor:pat", ap, apw[0].ID, "")
		if got, _ := w.boardOwed(w.rev); got[ap] != "" {
			t.Errorf("board.get as rev-1: owes %s in %q; an agent never owes an approval", ap, got[ap])
		}

		// An approval state whose approving edges name different roles:
		// the holders of either owe it, and no one else.
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			edgeOf(t, cfg, "awaiting-approval", "approved")["guards"].(map[string]any)["allowed_roles"] = []any{"approver"}
			edgeOf(t, cfg, "awaiting-approval", "in-review")["guards"].(map[string]any)["allowed_roles"] = []any{"owner"}
		})
		ana := w.HumanWithRoles("ana", apitest.Member, []string{"approver"}, apitest.PA)
		ap2 := w.ticket(w.impl, nil)
		w.walk(ap2, "awaiting-approval")
		apw2 := w.waits(ap2, "open")
		if len(apw2) != 1 || apw2[0].OwedBy != "role:approver" {
			t.Fatalf("the approval wait of %s: %+v; want one owed by role:approver", ap2, apw2)
		}
		agree(ana, "role:approver", ap2, apw2[0].ID, api.SectionApprove)
		agree(w.lead, "role:owner", ap2, apw2[0].ID, api.SectionApprove)
		if got, _ := w.boardOwed(w.pat); got[ap2] != "" {
			t.Errorf("board.get as pat, who holds neither role: owes %s in %q", ap2, got[ap2])
		}
		if got := w.owedWaits(w.lead, "actor:pat")[apw2[0].ID]; got != "" {
			t.Errorf("owed.list by pat holds %s in %q", apw2[0].ID, got)
		}

		// An edge back into the state approves nothing, so the role it
		// names owes nothing; and an agent holding an approving edge's
		// role never owes an approval.
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"awaiting-approval"}, "to": "awaiting-approval",
				"label": "ask again", "guards": map[string]any{"human_only": true, "allowed_roles": []any{"auditor"}}})
		})
		aud := w.HumanWithRoles("aud", apitest.Member, []string{"auditor"}, apitest.PA)
		agentApprover := w.Agent("appr-1", "box-p", "approver")
		if apw2 = w.waits(ap2, "open"); len(apw2) != 1 || apw2[0].OwedBy != "role:approver" {
			t.Fatalf("with an edge back into the state, the approval wait of %s: %+v; want one owed by role:approver", ap2, apw2)
		}
		agree(aud, "actor:aud", ap2, apw2[0].ID, "")
		agree(agentApprover, "actor:appr-1", ap2, apw2[0].ID, "")
		agree(ana, "role:approver", ap2, apw2[0].ID, api.SectionApprove)

		// Assigning the target moves who owes it.
		var tv api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": unassigned}, nil).WantStatus(t, http.StatusOK).JSON(t, &tv)
		w.lead.Call("ticket.update", apitest.P{"key": unassigned}, body{"expected_version": tv.Ticket.Version, "assignees": []string{"rev-1"}}).
			WantStatus(t, http.StatusOK)
		if v := w.getWait(tk, a2.Wait.ID); v.OwedBy.Party != "rev-1" {
			t.Errorf("after assigning %s: owed by %+v", unassigned, v.OwedBy)
		}

		// A person no longer a member owes nothing: a wait on them falls to
		// any human, and a ticket wait on a ticket assigned to them alone
		// to the one who asked.
		tp := other()
		pw := w.added(w.impl, tp, body{"kind": "actor", "target": "pat"})
		var ml api.MemberListOut
		w.lead.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		var pv int64
		for _, m := range ml.Members {
			if m.Handle == "pat" {
				pv = m.Version
			}
		}
		w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "pat"}, body{"expected_version": pv}).WantStatus(t, http.StatusOK)
		for _, c := range []struct{ key, id, party string }{{tp, pw.Wait.ID, "any_human"}, {tk, a1.Wait.ID, "lead"}} {
			if v := w.getWait(c.key, c.id); v.OwedBy.Party != c.party {
				t.Errorf("after pat left: wait.get of %s owed by %+v; want %s", c.id, v.OwedBy, c.party)
			}
			for _, r := range w.waits(c.key, "open") {
				if r.ID == c.id && r.OwedBy != c.party {
					t.Errorf("after pat left: wait.list of %s: %s owed by %s; want %s", c.key, r.ID, r.OwedBy, c.party)
				}
			}
			var v api.TicketGetOut
			w.lead.CallQuery("ticket.get", apitest.P{"key": c.key}, url.Values{"view": {"current"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &v)
			for _, b := range v.Current.Waits.Waits {
				if b.ID == c.id && b.OwedBy != c.party {
					t.Errorf("after pat left: the view of %s: %s owed by %s; want %s", c.key, b.ID, b.OwedBy, c.party)
				}
			}
			agree(w.lead, "actor:lead", c.key, c.id, api.SectionUnblock)
		}
		w.Check(t)
	})
}

// TestWaitTargetsChecked (slice 2c plan, section 2): wait.add refuses a
// target that names nothing a ticket of this workspace can wait on, and
// records nothing: a ticket of another workspace (422 invalid_reference),
// a role no member who can act holds (422 no_eligible_answerer, naming who
// can change the roles), and an actor who is not a member (422
// not_member). Guard wait_targets.
func TestWaitTargetsChecked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		before := w.head(apitest.PA)
		w.addWait(w.impl, tk, body{"kind": "ticket", "target": "PB-1"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		p := w.addWait(w.impl, tk, body{"kind": "role", "target": "auditor"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
		if p.WhoCan == nil || len(p.WhoCan.Actors) == 0 {
			t.Errorf("no_eligible_answerer names no one who can give the role: %+v", p.WhoCan)
		}
		w.addWait(w.impl, tk, body{"kind": "actor", "target": "stranger"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotMember)
		if after := w.head(apitest.PA); after != before {
			t.Errorf("the refused adds recorded %d events", after-before)
		}
		if n := w.count("SELECT COUNT(*) FROM wait"); n != 0 {
			t.Errorf("the refused adds stored %d waits", n)
		}
		w.Check(t)
	})
}

// TestTicketListWaitFilters (ruling 22; P-18, P-23): ticket.list's
// waiting_on lists the tickets with an open wait the party owes (me,
// actor:<handle>, its roles' waits with it, or role:<label>), and blocked_on=human those with an open
// wait only a person can close: an approval wait, an actor wait on a
// person, a role wait no agent's role holds; never an actor wait on an
// agent or a role an agent holds. On Basic, whose edges name decision,
// ticket and approval waits, an actor wait stops no move.
func TestTicketListWaitFilters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.HumanWithRoles("ana", apitest.Member, []string{"auditor"}, apitest.PA)
		ready := func() string {
			k := w.ticket(w.impl, nil)
			w.move(w.impl, k, "ready", nil)
			return k
		}
		onAgent, onPerson, onAgentRole, onPersonRole := ready(), ready(), ready(), ready()
		w.added(w.impl, onAgent, body{"kind": "actor", "target": "rev-1"})
		w.added(w.impl, onPerson, body{"kind": "actor", "target": "pat"})
		w.added(w.impl, onAgentRole, body{"kind": "role", "target": "reviewer"})
		w.added(w.impl, onPersonRole, body{"kind": "role", "target": "auditor"})
		ap := w.ticket(w.impl, nil)
		w.walk(ap, "awaiting-approval")
		listed := func(c *apitest.Client, q url.Values) []string {
			t.Helper()
			q.Set("limit", "200")
			var out api.TicketListOut
			c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			keys := []string{}
			for _, r := range out.Tickets {
				keys = append(keys, r.Key)
			}
			return keys
		}
		same := func(what string, got []string, want ...string) {
			t.Helper()
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("%s lists %v; want %v", what, got, want)
			}
		}
		// rev-1 holds reviewer, so it owes the role wait too.
		same("waiting_on=actor:rev-1", listed(w.lead, url.Values{"waiting_on": {"actor:rev-1"}}), onAgent, onAgentRole)
		same("waiting_on=me as rev-1", listed(w.rev, url.Values{"waiting_on": {"me"}}), onAgent, onAgentRole)
		// The approval is owed by lead, impl-1's responsible person, who
		// sent it for approval (R406); pat may give it but does not owe it.
		same("waiting_on=actor:pat", listed(w.lead, url.Values{"waiting_on": {"actor:pat"}}), onPerson)
		same("waiting_on=actor:lead", listed(w.lead, url.Values{"waiting_on": {"actor:lead"}}), ap)
		same("waiting_on=role:reviewer", listed(w.lead, url.Values{"waiting_on": {"role:reviewer"}}), onAgentRole)
		same("waiting_on=actor:nobody", listed(w.lead, url.Values{"waiting_on": {"actor:nobody"}}))
		same("blocked_on=human", listed(w.lead, url.Values{"blocked_on": {"human"}}), onPerson, onPersonRole, ap)
		// Each row names its first open wait's kind.
		var out api.TicketListOut
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"limit": {"200"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		for _, r := range out.Tickets {
			want := map[string]string{onAgent: "actor", onPerson: "actor", onAgentRole: "role", onPersonRole: "role", ap: "approval"}[r.Key]
			if r.Wait != want {
				t.Errorf("ticket.list: %s's wait is %q; want %q", r.Key, r.Wait, want)
			}
		}
		// Basic names no actor waits on its edges: the move is made.
		w.move(w.impl, onAgent, "in-progress", nil)
		w.Check(t)
	})
}
