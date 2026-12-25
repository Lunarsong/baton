package merge_test

import (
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
	"baton/internal/workflow"
)

type body = map[string]any

// world is an API world, through apitest, which links every guard the
// merge's guardcases name (R424): a lead, a member, an implementer agent.
type world struct {
	*apitest.World
	t         *testing.T
	lead, pat *apitest.Client
	impl      *apitest.Client
	keys      int
}

func newWorld(t *testing.T, engine store.Engine) *world {
	t.Helper()
	w := apitest.New(t, engine)
	return &world{World: w, t: t, lead: w.Lead(), pat: w.Human("pat", apitest.Member, apitest.PA), impl: w.Agent("impl-1", "box-a", "implementer")}
}

func (w *world) key(what string) string {
	w.keys++
	return fmt.Sprintf("test:%s:%d", what, w.keys)
}

// ticket files a ticket in PA as c and returns its key.
func (w *world) ticket(c *apitest.Client) string {
	w.t.Helper()
	var out api.TicketCreateOut
	c.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("create"), "title": apitest.NextTitle(w.t),
		"summary": body{"goal": "Order totals follow the decided rule."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

func (w *world) get(key string) api.TicketGetOut {
	w.t.Helper()
	var out api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// merge sends ticket.mark_duplicate as c at dup's current version.
func (w *world) merge(c *apitest.Client, dup, of string) *apitest.Response {
	w.t.Helper()
	return c.Call("ticket.mark_duplicate", apitest.P{"key": dup}, body{"idempotency_key": w.key("merge"), "expected_version": w.get(dup).Ticket.Version,
		"of": of, "reason": "Same failure as " + of})
}

// waitOn adds a ticket wait of key on target as the lead.
func (w *world) waitOn(key, target string) string {
	w.t.Helper()
	var out api.WaitAddOut
	w.lead.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": w.key("wait"), "kind": "ticket", "target": target}).
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Wait.ID
}

// waits lists a ticket's waits in state.
func (w *world) waits(key, state string) []api.WaitRow {
	w.t.Helper()
	var out api.WaitListOut
	w.lead.CallQuery("wait.list", apitest.P{"key": key}, url.Values{"state": {state}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Waits
}

// setConfig changes PA's config (apitest.World.SetConfig).
func (w *world) setConfig(edit func(cfg map[string]any)) {
	w.t.Helper()
	w.SetConfig(apitest.PA, edit)
}

func (w *world) agentsMayMerge() {
	w.setConfig(func(cfg map[string]any) { cfg["similar"] = map[string]any{"agents_may_merge": true} })
}

// TestMergeWaitsNotSatisfied: a person's merge retargets the wait another
// ticket has on the duplicate onto the ticket it goes into, open and
// unsatisfied, and moves the duplicate's own wait there; the unmerge
// moves both back. Guard: dup_waits_retarget.
func TestMergeWaitsNotSatisfied(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, other, third := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		on := w.waitOn(other, dup)
		own := w.waitOn(dup, third)
		var out api.TicketMarkDuplicateOut
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Of != of || out.Waits != 2 || out.Ticket.Key != dup {
			t.Errorf("the reply: %+v; want of %s, 2 waits", out, of)
		}
		if got := w.get(dup).Ticket.State; got != workflow.DuplicateState {
			t.Errorf("%s is %s; want %s", dup, got, workflow.DuplicateState)
		}
		if open := w.waits(other, "open"); len(open) != 1 || open[0].ID != on || open[0].Target != of {
			t.Errorf("%s's open waits after the merge: %+v; want %s on %s, open, never satisfied", other, open, on, of)
		}
		if open := w.waits(of, "open"); len(open) != 1 || open[0].ID != own {
			t.Errorf("%s's open waits after the merge: %+v; want %s moved there", of, open, own)
		}
		w.Check(t)
		v := w.get(dup).Ticket.Version
		w.pat.Call("ticket.transition", apitest.P{"key": dup}, body{"idempotency_key": w.key("unmerge"), "expected_version": v, "to": "ready",
			"reason": "Not the same failure after all"}).WantStatus(t, http.StatusOK)
		if open := w.waits(other, "open"); len(open) != 1 || open[0].Target != dup {
			t.Errorf("%s's open waits after the unmerge: %+v; want its wait back on %s", other, open, dup)
		}
		if open := w.waits(dup, "open"); len(open) != 1 || open[0].ID != own {
			t.Errorf("%s's open waits after the unmerge: %+v; want %s back", dup, open, own)
		}
		w.Check(t)
	})
}

// TestDuplicateMergeOnly: a plain move into duplicate is refused
// use_mark_duplicate, even along an edge a config draws into it. Guard:
// use_mark_duplicate.
func TestDuplicateMergeOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dup := w.ticket(w.lead)
		w.setConfig(func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"backlog"}, "to": workflow.DuplicateState})
		})
		p := w.lead.Call("ticket.transition", apitest.P{"key": dup}, body{"idempotency_key": w.key("move"), "expected_version": w.get(dup).Ticket.Version,
			"to": workflow.DuplicateState}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeUseMarkDuplicate)
		if p.FixCall == nil || !strings.HasSuffix(p.FixCall.Path, "/duplicate") {
			t.Errorf("the refusal's fix call: %+v; want ticket.mark_duplicate", p.FixCall)
		}
		// An arc is never merged, nor merged into (R413.4).
		var arc api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": workflow.ArcTypeDefault,
			"title": apitest.NextTitle(t), "summary": body{"goal": "Checkout totals are right end to end."}}).WantStatus(t, http.StatusCreated).JSON(t, &arc)
		w.merge(w.lead, dup, arc.Ticket.Key).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeMergeKind)
		w.merge(w.lead, arc.Ticket.Key, dup).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeMergeKind)
	})
}

// TestAgentsMayMerge: an agent's merge is refused merge_not_allowed while
// similar.agents_may_merge is off, as it is when absent, and goes through
// once on; turning it on lowers the floor, so no proposal may make it.
// Guards: merge_switch, floor_merge_switch.
func TestAgentsMayMerge(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup := w.ticket(w.impl), w.ticket(w.impl)
		p := w.merge(w.impl, dup, of).WantProblem(t, http.StatusForbidden, problem.CodeMergeNotAllowed)
		if p.WhoCan == nil {
			t.Error("merge_not_allowed carries no who_can")
		}
		w.agentsMayMerge()
		w.merge(w.impl, dup, of).WantStatus(t, http.StatusOK)
		cur := workflow.Basic()
		next := workflow.Basic()
		next.Similar = &workflow.Similar{AgentsMayMerge: true}
		found := false
		for _, c := range workflow.FloorChanges(cur, next) {
			found = found || c.Path == "similar.agents_may_merge"
		}
		if !found {
			t.Error("turning similar.agents_may_merge on is no floor change")
		}
	})
}

// TestAgentMergeOpenQuestion (R415): an agent's merge of a duplicate with
// an open question to a person is refused open_question_to_person, naming
// both; a person's merge of it goes through and closes the question.
// Guard: dup_agent_question.
func TestAgentMergeOpenQuestion(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agentsMayMerge()
		of, dup := w.ticket(w.impl), w.ticket(w.impl)
		var q api.EntryAppendOut
		w.impl.Call("entry.append", apitest.P{"key": dup}, body{"idempotency_key": w.key("question"), "type": "question", "body": "Which total is right?",
			"fields": body{"addressee": "pat"}}).WantStatus(t, http.StatusCreated).JSON(t, &q)
		p := w.merge(w.impl, dup, of).WantProblem(t, http.StatusConflict, problem.CodeOpenQuestionToPerson)
		if !strings.Contains(p.Detail, "pat") || !strings.Contains(p.Detail, q.Entry.ID) {
			t.Errorf("the refusal: %q; want the question %s and pat named", p.Detail, q.Entry.ID)
		}
		var out api.TicketMarkDuplicateOut
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Questions != 1 {
			t.Errorf("the person's merge closed %d questions; want 1", out.Questions)
		}
		w.Check(t)
	})
}

// TestMergeRetargetHeld (R437): a ticket that waits on both the duplicate
// and the ticket it goes into keeps its wait on that ticket, and its wait
// on the duplicate is cancelled "merged into" it, never a 500; the unmerge
// reopens it. A retargeted wait whose waiter holds a wait on the duplicate
// again by the unmerge stays off it: cancelled "unmerged", never a 500.
// Keep: red before the retarget checked the waiter's waits (both 500).
func TestMergeRetargetHeld(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		of, dup, x := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		onDup, onOf := w.waitOn(x, dup), w.waitOn(x, of)
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		var why string
		w.query("SELECT COALESCE(cancel_reason, '') FROM wait WHERE id = ?", []any{onDup}, &why)
		if _, st := w.wait(onDup); st != "cancelled" || why != "merged into "+of {
			t.Errorf("%s's wait on %s is %s (%q) after the merge; want cancelled, merged into %s", x, dup, st, why, of)
		}
		if open := w.waits(x, "open"); len(open) != 1 || open[0].ID != onOf {
			t.Errorf("%s's open waits after the merge: %+v; want only %s, on %s", x, open, onOf, of)
		}
		w.Check(t)
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		open := map[string]string{}
		for _, o := range w.waits(x, "open") {
			open[o.ID] = o.Target
		}
		if len(open) != 2 || open[onDup] != dup || open[onOf] != of {
			t.Errorf("%s's open waits after the unmerge: %v; want %s on %s reopened and %s on %s", x, open, onDup, dup, onOf, of)
		}
		w.Check(t)

		// y's wait on a goes onto b; y waits on a again, satisfied by a's
		// close and reopened by the unmerge's move, so the retarget back
		// finds it.
		b, a, y := w.ticket(w.lead), w.ticket(w.lead), w.ticket(w.lead)
		moved := w.waitOn(y, a)
		w.merge(w.lead, a, b).WantStatus(t, http.StatusOK)
		again := w.waitOn(y, a)
		r := w.unmerge(w.lead, a)
		if r.Status != http.StatusOK {
			t.Errorf("%s's unmerge with %s waiting on it again: %d %s; want 200", a, y, r.Status, r.Body)
		}
		w.query("SELECT COALESCE(cancel_reason, '') FROM wait WHERE id = ?", []any{moved}, &why)
		if _, st := w.wait(moved); st != "cancelled" || why != "unmerged" {
			t.Errorf("%s's retargeted wait is %s (%q) after the unmerge; want cancelled, unmerged", y, st, why)
		}
		if open := w.waits(y, "open"); len(open) != 1 || open[0].ID != again || open[0].Target != a {
			t.Errorf("%s's open waits after the unmerge: %+v; want only %s, on %s", y, open, again, a)
		}
		w.Check(t)
	})
}

// TestMergeClosedNamesLabel (BAT-75): a merge of a closed ticket, and one
// into it, name the closed ticket and its state by the label.
func TestMergeClosedNamesLabel(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		shut, open := w.ticket(w.lead), w.ticket(w.lead)
		w.lead.Call("ticket.transition", apitest.P{"key": shut}, body{"idempotency_key": w.key("move"), "expected_version": w.get(shut).Ticket.Version,
			"to": "wont-fix", "fields": body{"wont_fix_reason": "No budget this quarter"}}).WantStatus(t, http.StatusOK)
		if p := w.merge(w.lead, shut, open).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTicketClosed); p.Detail != shut+" is Won't fix, a closed state: only an open ticket is merged." {
			t.Errorf("a closed ticket merged: %q", p.Detail)
		}
		if p := w.merge(w.lead, open, shut).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeDuplicateOfClosed); p.Detail != shut+" is Won't fix, a closed state: a ticket is merged only into an open one." {
			t.Errorf("merged into a closed ticket: %q", p.Detail)
		}
	})
}
