package item_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// settle sends item.settle as c with the entries given.
func (w *world) settle(c *apitest.Client, key string, entries ...body) *apitest.Response {
	w.t.Helper()
	items := make([]any, len(entries))
	for i, e := range entries {
		items[i] = e
	}
	return c.Call("item.settle", apitest.P{"key": key}, body{"idempotency_key": w.key("settle"), "items": items})
}

// TestSettleItems: keep re-owns an item to the settler's acting role and
// always raises its touched_seq; done and dropped close it, a drop with a
// reason; another's item is refused whole; the acknowledgement is counts,
// within 200 bytes (F3, CM2D-G2).
func TestSettleItems(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		a := w.item(w.impl, tk, body{"text": "Add the migration"})
		b := w.item(w.impl, tk, body{"text": "Write the changelog"})
		d := w.item(w.impl, tk, body{"text": "Drop the old flag"})
		w.settle(w.rev, tk, body{"id": a.Item.ID, "to": "done"}).WantProblem(t, http.StatusForbidden, problem.CodeNotItemOwner)
		// handoff.write's settle is item.settle's: another's item is refused there too.
		w.handoff(w.rev, tk, body{"stopped_at": "Reviewed.", "settle": []any{body{"id": a.Item.ID, "to": "done"}}}).
			WantProblem(t, http.StatusForbidden, problem.CodeNotItemOwner)
		w.settle(w.impl, tk, body{"id": d.Item.ID, "to": "dropped"}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		if v := w.getItem(tk, a.Item.ID); v.State != "open" || v.Version != 1 {
			t.Fatalf("after the refusals: %+v", v)
		}
		res := w.settle(w.impl, tk, body{"id": a.Item.ID, "to": "keep"}, body{"id": b.Item.ID, "to": "done"},
			body{"id": d.Item.ID, "to": "dropped", "reason": "Not needed"}).WantStatus(t, http.StatusOK)
		if len(res.Body) > 200 {
			t.Errorf("the acknowledgement is %d bytes: %s", len(res.Body), res.Body)
		}
		var out api.ItemSettleOut
		res.JSON(t, &out)
		if out.Settled != 3 || out.Moved != 0 || out.Ticket.Key != tk || out.EventSeq == 0 {
			t.Errorf("acknowledgement %+v", out)
		}
		kept := w.getItem(tk, a.Item.ID)
		if kept.Owner != "role:implementer" || kept.State != "open" {
			t.Errorf("kept: %+v", kept)
		}
		if v := w.getItem(tk, b.Item.ID); v.State != "done" || v.Confidence != "assumed" {
			t.Errorf("done without evidence: %+v", v)
		}
		if v := w.getItem(tk, d.Item.ID); v.State != "dropped" || v.DropReason != "Not needed" {
			t.Errorf("dropped: %+v", v)
		}
		// keep of an item its role already owns still records.
		w.settle(w.impl, tk, body{"id": a.Item.ID, "to": "keep"}).WantStatus(t, http.StatusOK)
		if v := w.getItem(tk, a.Item.ID); v.TouchedSeq <= kept.TouchedSeq || v.Version != kept.Version+1 {
			t.Errorf("a second keep: %+v after %+v", v, kept)
		}
		w.Check(t)
	})
}

// TestSettleMoveAtomic: moved drops the item here and adds it on the named
// ticket, naming its source, in one command; a ticket of no use is refused
// and nothing changes (settle_move).
func TestSettleMoveAtomic(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk, other := w.ticket(w.impl, nil), w.ticket(w.impl, nil)
		a := w.item(w.impl, tk, body{"text": "Port the fixture", "done_when": "It loads on both engines"})
		move := body{"id": a.Item.ID, "to": "moved", "reason": "Belongs with the fixture work"}
		w.settle(w.impl, tk, move).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeRequiredFieldsMissing)
		for _, bad := range []string{tk, "ZZ-1", strings.Split(tk, "-")[0] + "-999"} {
			move["ticket"] = bad
			w.settle(w.impl, tk, move).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		}
		// A ticket of another workspace the settler belongs to is refused
		// too: its number names a ticket here, which the move must not reach.
		both := w.Agent("impl-2", "box-c", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		var pb api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PB}, body{"idempotency_key": w.key("create"), "title": "Setup page: a step missing",
			"summary": body{"goal": "The setup page names each step."}}).WantStatus(t, http.StatusCreated).JSON(t, &pb)
		b := w.item(both, tk, body{"text": "Check the setup page"})
		w.settle(both, tk, body{"id": b.Item.ID, "to": "moved", "reason": "Belongs with the setup work", "ticket": pb.Ticket.Key}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if n := w.count("SELECT COUNT(*) FROM item WHERE source_item IN (?, ?)", a.Item.ID, b.Item.ID); n != 0 {
			t.Fatalf("after the refusals, %d moved", n)
		}
		move["ticket"] = other
		var out api.ItemSettleOut
		w.settle(w.impl, tk, move).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Settled != 1 || out.Moved != 1 {
			t.Errorf("acknowledgement %+v", out)
		}
		if v := w.getItem(tk, a.Item.ID); v.State != "dropped" || !strings.HasPrefix(v.DropReason, "moved to "+other) {
			t.Errorf("here: %+v", v)
		}
		if n := w.count(`SELECT COUNT(*) FROM item i JOIN ticket t ON t.id = i.ticket_id WHERE i.source_item = ? AND i.state = 'open'
			AND i.text = 'Port the fixture' AND i.done_when = 'It loads on both engines' AND i.owner = 'impl-1'
			AND t.number = ?`, a.Item.ID, strings.Split(other, "-")[1]); n != 1 {
			t.Errorf("on %s: %d items moved from %s", other, n, a.Item.ID)
		}
		w.Check(t)
	})
}

// TestHandoffSettlesItems: an agent's move along a settle_items edge is
// refused while its own open items are untouched since the ticket entered
// its state, listing them with a fix_call to item.settle; another's items
// do not count; once settled, the move passes (settle_items, F3). A
// handoff.write that settles them and moves passes in one command, its
// own hand-off never unsettling them (handoff_settled_since).
func TestHandoffSettlesItems(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		mine := w.item(w.impl, tk, body{"text": "Add the migration"})
		w.item(w.impl, tk, body{"text": "Review the schema", "owner": "role:reviewer"})
		w.walk(tk, "in-progress")
		p := w.try(w.impl, tk, "in-review", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeItemsUnsettled)
		if p.FixCall == nil || p.FixCall.Path != "/v1/tickets/"+tk+"/items/settle" {
			t.Errorf("fix_call %+v", p.FixCall)
		}
		if items, _ := p.Extra["items"].([]any); len(items) != 1 || !strings.Contains(fmt.Sprint(items), mine.Item.ID) {
			t.Errorf("items %v", p.Extra["items"])
		}
		w.settle(w.impl, tk, body{"id": mine.Item.ID, "to": "keep"}).WantStatus(t, http.StatusOK)
		w.move(w.impl, tk, "in-review", nil)
		tk2 := w.ticket(w.impl, nil)
		next := w.item(w.impl, tk2, body{"text": "Wire the totals"})
		w.walk(tk2, "in-progress")
		v, sv := w.version(tk2)
		w.handoff(w.impl, tk2, body{"stopped_at": "Totals wired.", "settle": []any{body{"id": next.Item.ID, "to": "keep"}},
			"summary":    body{"expected_version": sv, "status": "Ready for review."},
			"transition": body{"expected_version": v, "to": "in-review", "fields": reviewFields()}}).WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}

// TestUnsettledRefusalFits: 25 unsettled items at the write limits give a
// refusal within 1.5 KB that lists at most 20, each cut, and counts the
// rest under omitted (CM2D-G7, CB1-G4).
func TestUnsettledRefusalFits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		tk := w.ticket(w.impl, nil)
		for i := 0; i < 25; i++ {
			w.item(w.impl, tk, body{"text": fmt.Sprintf("%02d", i) + strings.Repeat("x", 198), "done_when": strings.Repeat("y", 200)})
		}
		w.walk(tk, "in-progress")
		r := w.try(w.impl, tk, "in-review", nil)
		p := r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeItemsUnsettled)
		items, _ := p.Extra["items"].([]any)
		omitted, _ := p.Extra["omitted"].(map[string]any)
		n, _ := omitted["items"].(float64)
		t.Logf("the refusal lists %d of 25 items at the write limits in %d bytes", len(items), len(r.Body))
		if len(r.Body) > 1536 || len(items) == 0 || len(items) > 20 || len(items)+int(n) != 25 {
			t.Errorf("the refusal is %d bytes with %d items listed and %v omitted", len(r.Body), len(items), omitted)
		}
	})
}

// TestSettleRemapNotWork: a remap is not work (ruling 7, B3-G1), so items
// settled before a remap stay settled (settled_substantive).
func TestSettleRemapNotWork(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["states"] = append(wf["states"].([]any), map[string]any{"name": "building", "category": "active"})
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"in-progress"}, "to": "building"})
		})
		tk := w.ticket(w.impl, nil)
		mine := w.item(w.impl, tk, body{"text": "Add the migration"})
		w.walk(tk, "in-progress")
		w.move(w.impl, tk, "building", nil)
		w.settle(w.impl, tk, body{"id": mine.Item.ID, "to": "keep"}).WantStatus(t, http.StatusOK)
		var got api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		cfg := got.Config
		var states []workflow.State
		for _, s := range cfg.Workflow.States {
			if s.Name != "building" {
				states = append(states, s)
			}
		}
		var edges []workflow.Transition
		for _, e := range cfg.Workflow.Transitions {
			if e.To != "building" {
				edges = append(edges, e)
			}
		}
		cfg.Workflow.States, cfg.Workflow.Transitions = states, edges
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": cfg,
			"state_map": map[string]string{"building": "in-progress"}}).WantStatus(t, http.StatusOK)
		w.move(w.impl, tk, "in-review", nil)
		w.Check(t)
	})
}
