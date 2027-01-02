package ticket_test

import (
	"context"
	"fmt"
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

// The slice 2a guards through the API (slice 2a plan, section 4). As A5
// asks, each real guard's test creates the blocking object just after one
// move and checks that the next is refused.

// sumBody is a summary edit at the ticket's summary version.
func (w *world) sumBody(key string, fields body) body {
	b := body{"expected_version": w.summaryVersion(key)}
	for k, v := range fields {
		b[k] = v
	}
	return b
}

// changeConfig changes a workspace's config through config.change, as
// lead, so that its config.changed event records it (a world built
// through the real operations checks the config's events).
func (w *world) changeConfig(ws string, edit func(cfg *workflow.Config)) {
	w.t.Helper()
	var got api.ConfigGetOut
	w.lead.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &got)
	edit(&got.Config)
	w.lead.Call("config.change", apitest.P{"ws": ws}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
		WantStatus(w.t, http.StatusOK)
}

// edgeOf returns the config's edge from one state to another.
func edgeOf(t *testing.T, cfg *workflow.Config, from, to string) *workflow.Transition {
	t.Helper()
	e := cfg.Edge(from, to)
	if e == nil {
		t.Fatalf("the config has no edge %s → %s", from, to)
	}
	return e
}

// summaryOf reads a ticket's summary as lead.
func (w *world) summaryOf(key string) api.SummaryView {
	w.t.Helper()
	var out api.SummaryGetOut
	w.lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Summary
}

// TestReadyNeedsGoal: a ticket without a goal cannot enter ready, for an
// agent or a human: 422 required_fields_missing on summary.goal, naming
// who_can (any writer, the caller included) and a fix_call that adds a
// summary to the move; that fix, resent with a goal, makes the move and
// the edit in one command. Guard: summary_required.
func TestReadyNeedsGoal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, body{"summary": nil})
		for _, c := range []*apitest.Client{agent, w.lead} {
			p := w.try(c, key, "ready", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			wantViolations(t, p, "required_fields_missing summary.goal")
			if p.WhoCan == nil || !contains(p.WhoCan.Actors, "impl-1") || !contains(p.WhoCan.Actors, "lead") {
				t.Errorf("%s: who_can %+v; want the writers, the caller included", c.Handle, p.WhoCan)
			}
			fix, _ := p.FixCall.Body.(map[string]any)
			sum, _ := fix["summary"].(map[string]any)
			if p.FixCall.Path != "/v1/tickets/"+key+"/transition" || sum["goal"] != "…" || sum["expected_version"] != float64(1) {
				t.Errorf("%s: fix_call %s", c.Handle, jsonOf(t, p.FixCall))
			}
		}
		w.wantUnchanged(key, 1)
		out := w.move(agent, key, "ready", body{"summary": body{"expected_version": 1, "goal": "Totals follow the decided rule."}})
		if out.Summary == nil || out.Summary.Version != 2 {
			t.Errorf("ack %+v", out)
		}
		if got := w.summaryOf(key); got.Goal != "Totals follow the decided rule." || got.Version != 2 {
			t.Errorf("summary %+v", got)
		}
		w.Check(t)
	})
}

// TestSummaryCannotEmptyGoal: while a ticket is in a state that requires
// its goal, summary.update cannot empty it; other fields may be emptied,
// and a ticket that reached ready without a goal (before slice 2a) is not
// blocked from other edits. Guard: summary_stays_filled.
func TestSummaryCannotEmptyGoal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.move(agent, key, "ready", nil)
		for _, goal := range []string{"", "   "} {
			p := agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"goal": goal})).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
			wantViolations(t, p, "required_fields_missing summary.goal")
		}
		agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "Started.", "goal": "A sharper goal."})).WantStatus(t, http.StatusOK)
		agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": ""})).WantStatus(t, http.StatusOK)
		// A ticket upgraded into ready without a goal: other edits pass.
		bare := w.create(agent, apitest.PA, nil)
		w.move(agent, bare, "ready", nil)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE summary SET goal = '' WHERE ticket_id = (SELECT id FROM ticket WHERE number = ? AND workspace_id = ?)",
			mustNumber(t, bare), w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		agent.Call("summary.update", apitest.P{"key": bare}, w.sumBody(bare, body{"status": "Upgraded."})).WantStatus(t, http.StatusOK)
	})
}

func mustNumber(t *testing.T, key string) int64 {
	t.Helper()
	_, n := splitKey(t, key)
	return n
}

// TestAgentLeavingActiveNeedsSummaryEdit: an agent leaving in-progress for
// in-review needs a summary edit, in the call or since the ticket entered
// in-progress (ruling 2). An edit carried into in-progress belongs to the
// state it left, and an edit of nothing counts as none (section 11), so
// neither satisfies it; an edit since entering does. A human is not bound.
// Guard: requires_summary_edit.
func TestAgentLeavingActiveNeedsSummaryEdit(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.move(agent, key, "ready", nil)
		w.move(agent, key, "in-progress", body{"summary": w.sumBody(key, body{"status": "Starting."})})
		in := enter("in-review")
		in["summary"] = nil
		p := w.try(agent, key, "in-review", in).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSummaryEditRequired)
		if p.WhoCan == nil || p.WhoCan.Kind != "human" || p.WhoCan.Credential != "web_session" {
			t.Errorf("who_can %+v; want humans in a web session", p.WhoCan)
		}
		if fix, _ := p.FixCall.Body.(map[string]any); fix == nil || fix["summary"] == nil {
			t.Errorf("fix_call %s", jsonOf(t, p.FixCall))
		}
		// An edit of nothing records nothing and counts as none.
		same := enter("in-review")
		same["summary"] = w.sumBody(key, body{"status": "Starting."})
		// Its detail says the text must change (BAT-110).
		if p := w.try(agent, key, "in-review", same).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSummaryEditRequired); !strings.Contains(p.Detail, "repeats the current text") ||
			!strings.Contains(p.Detail, "Leaving In progress for In review needs an edit that changes the text since "+key+" entered In progress.") {
			t.Errorf("an edit of nothing is refused with %q; want it to say the text must change", p.Detail)
		}
		var un api.SummaryUpdateOut
		agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "Starting."})).WantStatus(t, http.StatusOK).JSON(t, &un)
		if !un.Unchanged || un.EventSeq != 0 {
			t.Errorf("an edit of nothing: %+v", un)
		}
		w.try(agent, key, "in-review", in).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeSummaryEditRequired)
		// An edit since entering in-progress satisfies it.
		agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "F3 fixed; ready for review."})).WantStatus(t, http.StatusOK)
		w.move(agent, key, "in-review", in)
		// A human is not bound.
		other := w.create(w.lead, apitest.PA, nil)
		w.walk(w.lead, other, "in-progress")
		w.move(w.lead, other, "in-review", enter("in-review"))
		w.Check(t)
	})
}

// TestHandoffGuard: an edge with requires_handoff refuses an agent without
// a current hand-off newer than the ticket's entry into its state (ruling
// 3), with a fix_call that appends one; a hand-off written before the
// ticket entered the state does not count. A human is not bound. Basic has
// no such edge, so the test adds one. Guard: requires_handoff.
func TestHandoffGuard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			edgeOf(t, cfg, "in-review", "in-progress").Guards.RequiresHandoff = true
		})
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-progress")
		w.appendEntry(agent, key, body{"type": "handoff", "fields": body{"stopped_at": "Before review."}})
		w.move(agent, key, "in-review", enter("in-review"))
		p := w.try(agent, key, "in-progress", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeHandoffRequired)
		if p.FixCall == nil || p.FixCall.Path != "/v1/tickets/"+key+"/handoff" || p.WhoCan == nil || p.WhoCan.Kind != "human" {
			t.Errorf("refusal %s", jsonOf(t, p))
		}
		w.appendEntry(agent, key, body{"type": "handoff", "fields": body{"stopped_at": "Review found F3; back to work."}})
		w.move(agent, key, "in-progress", nil)
		other := w.create(w.lead, apitest.PA, nil)
		w.walk(w.lead, other, "in-review")
		w.move(w.lead, other, "in-progress", nil)
		w.Check(t)
	})
}

// TestOpenFindingsBlock: an open finding of a severity an edge's no_open
// names, added just after the ticket entered in-review, stops the move to
// awaiting-approval: 409 blocked naming it, who_can naming its author, and
// a fix naming entry.list; a finding of another severity does not count,
// and once the blocker is resolved the move is made. Guard:
// no_open_findings.
func TestOpenFindingsBlock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		rev := w.Agent("rev-1", "box-c", "reviewer")
		key := w.create(impl, apitest.PA, nil)
		w.walk(impl, key, "in-review")
		f1 := w.appendEntry(rev, key, body{"type": "finding", "body": "Zero-value lines round to -0.00.", "fields": body{"severity": "blocker"}})
		w.appendEntry(rev, key, body{"type": "finding", "body": "A typo.", "fields": body{"severity": "minor"}})
		r := w.try(impl, key, "awaiting-approval", nil)
		p := r.WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		var got struct {
			Findings []map[string]any `json:"findings"`
		}
		r.JSON(t, &got)
		if len(got.Findings) != 1 || got.Findings[0]["id"] != f1.Entry.ID || got.Findings[0]["number"] != "F1" || got.Findings[0]["author"] != "rev-1" {
			t.Errorf("findings %s", jsonOf(t, got.Findings))
		}
		if p.WhoCan == nil || !contains(p.WhoCan.Actors, "rev-1") || !strings.Contains(p.Fix, "entries?type=finding&state=open") {
			t.Errorf("who_can %+v, fix %q", p.WhoCan, p.Fix)
		}
		var out api.EntrySetStateOut
		impl.Call("entry.set_state", apitest.P{"key": key, "id": f1.Entry.ID}, body{"expected_version": 1, "state": "resolved",
			"resolution": body{"revision": "9c41e7a"}}).WantStatus(t, http.StatusOK).JSON(t, &out)
		w.move(impl, key, "awaiting-approval", nil)
		w.Check(t)
	})
}

// TestOpenQuestionsBlock: an edge naming no_open questions refuses the
// move while one is open: 409 blocked listing it, who_can naming its
// addressee and its asker; once the addressee answers, the move is made.
// Guard: no_open_questions.
func TestOpenQuestionsBlock(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			edgeOf(t, cfg, "in-review", "awaiting-approval").Guards.NoOpen = &workflow.NoOpen{Findings: []string{"blocker"}, Questions: true}
		})
		impl := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(impl, apitest.PA, nil)
		w.walk(impl, key, "in-review")
		q := w.appendEntry(impl, key, body{"type": "question", "body": "Discount or gift card first?", "fields": body{"addressee": "lead"}})
		r := w.try(impl, key, "awaiting-approval", nil)
		p := r.WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		var got struct {
			Questions []map[string]any `json:"questions"`
		}
		r.JSON(t, &got)
		if len(got.Questions) != 1 || got.Questions[0]["id"] != q.Entry.ID || got.Questions[0]["addressee"] != "lead" {
			t.Errorf("questions %s", jsonOf(t, got.Questions))
		}
		if p.WhoCan == nil || !contains(p.WhoCan.Actors, "lead") || !contains(p.WhoCan.Actors, "impl-1") {
			t.Errorf("who_can %+v", p.WhoCan)
		}
		w.appendEntry(w.lead, key, body{"type": "answer", "body": "Discount first.", "fields": body{"target": q.Entry.ID}})
		w.move(impl, key, "awaiting-approval", nil)
		w.Check(t)
	})
}

// TestColumnWIPRefuses: a column's WIP limit counts tickets moving in
// (ruling R34): with in-progress at its limit, another move in is 409
// wip_limit_reached naming the column, its limit and the tickets in it.
// Guard: column_wip.
func TestColumnWIPRefuses(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.changeConfig(apitest.PA, func(cfg *workflow.Config) {
			cfg.Columns = map[string]workflow.Column{"in-progress": {WIP: 1}}
		})
		a, b := w.create(w.lead, apitest.PA, nil), w.create(w.lead, apitest.PA, nil)
		w.walk(w.lead, a, "in-progress")
		w.move(w.lead, b, "ready", nil)
		r := w.try(w.lead, b, "in-progress", nil)
		p := r.WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		var got struct {
			WIP     map[string]any `json:"wip"`
			Tickets []string       `json:"tickets"`
		}
		r.JSON(t, &got)
		if got.WIP["state"] != "in-progress" || got.WIP["limit"] != float64(1) || !reflect.DeepEqual(got.Tickets, []string{a}) {
			t.Errorf("refusal %s", r.Body)
		}
		if p.Field != "wip" {
			t.Errorf("field %q", p.Field)
		}
		w.move(w.lead, a, "in-review", enter("in-review"))
		w.move(w.lead, b, "in-progress", nil)
	})
}

// TestTransitionWithSummaryIsOneCommand: a move carrying a summary edit
// makes both in one command: summary.updated, then ticket.transitioned,
// consecutive in the feed, the summary at its next version; a stale summary
// version refuses the whole move. Guard: transition_summary.
func TestTransitionWithSummaryIsOneCommand(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		w.walk(agent, key, "in-progress")
		v := w.version(key)
		stale := enter("in-review")
		stale["summary"] = body{"expected_version": 9, "status": "Stale."}
		p := w.try(agent, key, "in-review", stale).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		if cur, _ := p.Current.(map[string]any); cur == nil || cur["version"] != float64(1) {
			t.Errorf("current %v", p.Current)
		}
		w.wantUnchanged(key, v)
		mv := enter("in-review")
		mv["summary"] = w.sumBody(key, body{"status": "F3 fixed in 9c41e7a; ready for review.", "next_step": "Review F3."})
		out := w.move(agent, key, "in-review", mv)
		if out.Summary == nil || out.Summary.Version != 2 {
			t.Fatalf("ack %+v", out)
		}
		s := w.summaryOf(key)
		if s.Status != "F3 fixed in 9c41e7a; ready for review." || s.NextStep != "Review F3." || s.Version != 2 {
			t.Errorf("summary %+v", s)
		}
		sum := w.summaryEvents(key)
		if len(sum) != 1 || sum[0].Seq != out.EventSeq-1 || w.lastEvent(key).Seq != out.EventSeq {
			t.Errorf("summary.updated at %v, ticket.transitioned at %d", sum, out.EventSeq)
		}
		w.Check(t)
	})
}

// TestEntryAppearsInChangedSinceScan: an entry's event, and a summary
// edit's, raise the ticket's updated_seq outside its version (E3), so a
// changed_since_seq scan finds the ticket. Guard: entries_bump_ticket.
func TestEntryAppearsInChangedSinceScan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.create(w.lead, apitest.PA, nil), w.create(w.lead, apitest.PA, nil)
		v := w.version(a)
		var before api.TicketListOut
		w.lead.Call("ticket.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &before)
		e := w.appendEntry(w.lead, a, body{"type": "note", "body": "A note."})
		var scan api.TicketListOut
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query("changed_since_seq", fmt.Sprint(before.AsOfSeq)), nil).
			WantStatus(t, http.StatusOK).JSON(t, &scan)
		if len(scan.Tickets) != 1 || scan.Tickets[0].Key != a || scan.Tickets[0].UpdatedSeq != e.EventSeq || scan.Tickets[0].Version != v {
			t.Errorf("after an entry: %s", jsonOf(t, scan.Tickets))
		}
		var s api.SummaryUpdateOut
		w.lead.Call("summary.update", apitest.P{"key": b}, w.sumBody(b, body{"notes": "Notes."})).WantStatus(t, http.StatusOK).JSON(t, &s)
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query("changed_since_seq", fmt.Sprint(e.EventSeq)), nil).
			WantStatus(t, http.StatusOK).JSON(t, &scan)
		if len(scan.Tickets) != 1 || scan.Tickets[0].Key != b || scan.Tickets[0].UpdatedSeq != s.EventSeq {
			t.Errorf("after a summary edit: %s", jsonOf(t, scan.Tickets))
		}
		w.Check(t)
	})
}

// TestSummaryBehind: the first state change, or status, evidence or
// hand-off entry, after the summary's last edit marks it; 30 minutes later
// it is behind, on summary.get, the board's card and the current-state
// view, naming the cause; an edit clears it (ruling 4). Guard:
// summary_behind.
func TestSummaryBehind(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.create(w.lead, apitest.PA, nil)
		if s := w.summaryOf(key); s.Behind != nil {
			t.Fatalf("a new ticket's summary is behind: %+v", s.Behind)
		}
		st := w.appendEntry(w.lead, key, body{"type": "status", "body": "Started."})
		w.appendEntry(w.lead, key, body{"type": "note", "body": "A later note."})
		w.Clock.Advance(29 * time.Minute)
		if s := w.summaryOf(key); s.Behind != nil {
			t.Errorf("29 minutes after the status: behind %+v", s.Behind)
		}
		w.Clock.Advance(2 * time.Minute)
		s := w.summaryOf(key)
		if s.Behind == nil || s.Behind.Cause != "status" || s.Behind.Seq != st.EventSeq {
			t.Fatalf("31 minutes after the status: behind %+v; want status at seq %d", s.Behind, st.EventSeq)
		}
		cv := w.get(w.lead, key, query("view", "current")).Current
		if cv == nil || cv.Flags.SummaryBehind == nil || cv.Flags.SummaryBehind.Cause != "status" {
			t.Errorf("the view's flags %s", jsonOf(t, cv))
		}
		if !cardBehind(t, w, key) {
			t.Errorf("the board's card is not marked")
		}
		w.lead.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "Started; investigating."})).WantStatus(t, http.StatusOK)
		if s := w.summaryOf(key); s.Behind != nil || cardBehind(t, w, key) {
			t.Errorf("after an edit: behind %+v", s.Behind)
		}
		// A state change marks it too.
		w.move(w.lead, key, "ready", nil)
		w.Clock.Advance(31 * time.Minute)
		if s := w.summaryOf(key); s.Behind == nil || s.Behind.Cause != "transition" {
			t.Errorf("after a move: behind %+v", s.Behind)
		}
		w.Check(t)
	})
}

func cardBehind(t *testing.T, w *world, key string) bool {
	t.Helper()
	var b api.BoardGetOut
	w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
	for _, col := range b.Columns {
		for _, c := range col.Cards {
			if c.Key == key {
				return c.SummaryBehind
			}
		}
	}
	t.Fatalf("%s is not on the board", key)
	return false
}

// TestTransitionRefusedWithoutEntrySource: a move judged without an entry
// source is refused, never passed (ruling R33): with an open blocker
// finding on the ticket and the source removed, the move to
// awaiting-approval fails and the ticket stays as it was. Guard:
// entry_source_closed.
func TestTransitionRefusedWithoutEntrySource(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.AllowInternal()
		key := w.create(w.lead, apitest.PA, nil)
		w.walk(w.lead, key, "in-review")
		w.appendEntry(w.lead, key, body{"type": "finding", "body": "A blocker.", "fields": body{"severity": "blocker"}})
		v := w.version(key)
		src := ticket.Entries()
		ticket.UseEntries(nil)
		t.Cleanup(func() { ticket.UseEntries(src) })
		if r := w.try(w.lead, key, "awaiting-approval", nil); r.Status != http.StatusInternalServerError {
			t.Errorf("without an entry source: %d %s; want refused", r.Status, r.Body)
		}
		w.wantUnchanged(key, v)
		ticket.UseEntries(src)
	})
}

// TestVerifiedNeedsEvidence: a verified tag carries evidence (I19; ruling
// 11): on the summary's status, on a ticket.create's summary and on an
// entry, a verified tag without evidence is 422 evidence_required; an
// entry reference must name an entry of the same ticket. Guard:
// verified_evidence.
func TestVerifiedNeedsEvidence(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key, other := w.create(agent, apitest.PA, nil), w.create(agent, apitest.PA, nil)
		p := agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "CI green.", "status_confidence": "verified"})).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeEvidenceRequired)
		if p.Field != "status_confidence" {
			t.Errorf("field %q", p.Field)
		}
		agent.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "PA:verified", "title": "A ticket",
			"summary": body{"status": "Done.", "status_confidence": "verified"}}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeEvidenceRequired)
		w.tryEntry(agent, key, body{"type": "status", "body": "CI green.", "confidence": "verified"}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeEvidenceRequired)
		ev := w.appendEntry(agent, key, body{"type": "evidence", "body": "Runs pass.", "confidence": "inferred", "fields": body{"evidence_key": "runs"}})
		elsewhere := w.appendEntry(agent, other, body{"type": "note", "body": "On another ticket."})
		w.tryEntry(agent, key, body{"type": "status", "body": "CI green.", "confidence": "verified", "evidence": []any{body{"entry": elsewhere.Entry.ID}}}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		w.appendEntry(agent, key, body{"type": "status", "body": "CI green.", "confidence": "verified", "evidence": []any{body{"entry": ev.Entry.ID}}})
		agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "CI green.", "status_confidence": "verified",
			"status_evidence": []any{body{"url": "https://ci.example.org/runs/8812", "url_kind": "ci_run"}}})).WantStatus(t, http.StatusOK)
		if s := w.summaryOf(key); s.StatusConfidence != "verified" || len(s.StatusEvidence) != 1 {
			t.Errorf("summary %+v", s)
		}
		// A new status untags it unless it comes with its own tag.
		agent.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": "Reopened."})).WantStatus(t, http.StatusOK)
		if s := w.summaryOf(key); s.StatusConfidence != "" || len(s.StatusEvidence) != 0 {
			t.Errorf("after a new status: %+v", s)
		}
		w.Check(t)
	})
}

// tryEntry appends an entry as c with a key.
func (w *world) tryEntry(c *apitest.Client, key string, b body) *apitest.Response {
	w.t.Helper()
	w.keys++
	b["idempotency_key"] = fmt.Sprintf("%s:try:%d", key, w.keys)
	return c.Call("entry.append", apitest.P{"key": key}, b)
}

// TestSummaryUpdate: summary.update needs the summary's version (428), names
// only what changes, records one summary.updated with the changed fields,
// and answers a stale version with 409 version_conflict whose current is
// the compact summary (each field cut to 160 characters, the notes left
// out) and whose events_since are the summary's own.
func TestSummaryUpdate(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		key := w.create(agent, apitest.PA, nil)
		agent.Call("summary.update", apitest.P{"key": key}, body{"status": "x"}).WantProblem(t, http.StatusPreconditionRequired, problem.CodeVersionRequired)
		long := strings.Repeat("s", 600)
		var out api.SummaryUpdateOut
		agent.Call("summary.update", apitest.P{"key": key}, body{"expected_version": 1, "status": long, "notes": "Some notes."}).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Summary.Version != 2 || out.EventSeq == 0 || out.Unchanged || out.PendingGuards != nil {
			t.Errorf("ack %+v", out)
		}
		es := w.summaryEvents(key)
		if len(es) != 1 || es[0].Type != "summary.updated" || jsonOf(t, es[0].Payload["set"]) != jsonOf(t, map[string]any{"notes": "Some notes.", "status": long}) {
			t.Errorf("events %+v", es)
		}
		w.move(agent, key, "ready", nil)
		p := agent.Call("summary.update", apitest.P{"key": key}, body{"expected_version": 1, "goal": "Another."}).
			WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		cur, _ := p.Current.(map[string]any)
		if cur == nil || cur["version"] != float64(2) || len([]rune(cur["status"].(string))) != ticket.ConflictChars || cur["notes"] != nil || cur["truncated"] != true {
			t.Errorf("current %v", p.Current)
		}
		if len(p.EventsSince) != 1 || p.EventsSince[0].Type != "summary.updated" {
			t.Errorf("events_since %+v; want the summary's own", p.EventsSince)
		}
		g := w.summaryOf(key)
		if g.Edited == nil || g.Edited.By.Handle != "impl-1" || g.Edited.Seq != out.EventSeq {
			t.Errorf("edited %+v", g.Edited)
		}
		w.Check(t)
	})
}

// TestCurrentView: ticket.get?view=current gives the summary (notes cut to
// 400 characters), the flags (fields missing for its state, for a ticket
// that reached ready without a goal, which is not blocked), the last
// hand-off through its own fields only (ruling R35), the open findings by
// severity, the open questions, the latest evidence per key and the
// activity counts by why entries collapsed.
func TestCurrentView(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		// Notes past the view's cut, so that it cuts them.
		key := w.create(agent, apitest.PA, body{"summary": body{"goal": "Totals are right.", "notes": strings.Repeat("n", ticket.ViewNotesChars+100)}})
		w.move(agent, key, "ready", nil)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE summary SET goal = '' WHERE ticket_id = (SELECT id FROM ticket WHERE number = ? AND workspace_id = ?)",
			mustNumber(t, key), w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		minor := w.appendEntry(agent, key, body{"type": "finding", "body": "A typo.", "fields": body{"severity": "minor"}})
		blocker := w.appendEntry(agent, key, body{"type": "finding", "body": "A blocker.", "fields": body{"severity": "blocker"}})
		newer := w.appendEntry(agent, key, body{"type": "finding", "body": "Another typo.", "fields": body{"severity": "minor"}})
		q := w.appendEntry(agent, key, body{"type": "question", "body": "Which first?", "fields": body{"addressee": "lead"}})
		w.appendEntry(agent, key, body{"type": "evidence", "body": "Runs pass.", "fields": body{"evidence_key": "runs"}})
		ev := w.appendEntry(agent, key, body{"type": "evidence", "body": "Runs pass again.", "fields": body{"evidence_key": "runs"}})
		w.appendEntry(agent, key, body{"type": "note", "body": "Before the hand-off."})
		h := w.appendEntry(agent, key, body{"type": "handoff", "body": strings.Repeat("A long body. ", 500),
			"fields": body{"stopped_at": "Stopped at F1.", "next": []any{"Fix F1", "Ask lead"}}})
		out := w.get(agent, key, query("view", "current"))
		cv := out.Current
		if cv == nil {
			t.Fatalf("no current view: %s", jsonOf(t, out))
		}
		if len([]rune(cv.Summary.Notes)) != ticket.ViewNotesChars || !cv.Summary.Truncated {
			t.Errorf("notes %d characters, truncated %v", len([]rune(cv.Summary.Notes)), cv.Summary.Truncated)
		}
		if !reflect.DeepEqual(cv.Flags.FieldsMissing, []string{"summary.goal"}) {
			t.Errorf("fields_missing %v", cv.Flags.FieldsMissing)
		}
		if cv.LastHandoff == nil || cv.LastHandoff.ID != h.Entry.ID || cv.LastHandoff.StoppedAt != "Stopped at F1." || len(cv.LastHandoff.Next) != 2 {
			t.Errorf("last hand-off %s", jsonOf(t, cv.LastHandoff))
		}
		if strings.Contains(jsonOf(t, out), "A long body.") {
			t.Errorf("the view carries the hand-off's body")
		}
		if got := ids2(cv.OpenFindings); !reflect.DeepEqual(got, []string{blocker.Entry.ID, minor.Entry.ID, newer.Entry.ID}) {
			t.Errorf("open findings %v; want the blocker, then the older typo", got)
		}
		if got := ids2(cv.OpenQuestions); !reflect.DeepEqual(got, []string{q.Entry.ID}) {
			t.Errorf("open questions %v", got)
		}
		if got := ids2(cv.LatestEvidence); !reflect.DeepEqual(got, []string{ev.Entry.ID}) {
			t.Errorf("latest evidence %v", got)
		}
		if cv.Activity.Total != 8 || cv.Activity.Current != 6 || cv.Activity.Collapsed["superseded"] != 1 || cv.Activity.Collapsed["before_handoff"] != 1 {
			t.Errorf("activity %+v", cv.Activity)
		}
		if cv.UsedBytes == 0 || cv.UsedBytes > ticket.ViewBudget {
			t.Errorf("used_bytes %d", cv.UsedBytes)
		}
		// Not blocked: the ticket moves on without a goal.
		w.move(agent, key, "in-progress", nil)
	})
}

func ids2(rows []api.EntryRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}
