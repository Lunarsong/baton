package apitest_test

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestReadabilityRows (R464, R465, R469, R472; BAT-212) is one story
// through the real operations. lead files a project, an effort in it and a
// task in the effort: board.get names the task card's arc and lists the
// effort with its parent, then the project. impl-1 notes the task, asks
// lead a question on it and raises a high decision for lead that blocks
// it. In lead's Waiting on you, Decide's row and Answer's name the effort; FYI's
// reply on the task is the note, with the task's type and state, and never
// the question again; Start here is the high decision; the read lists the
// effort and the project once. impl-1 claims the task and waits on the
// question; with the decision answered, the question is the start: it
// blocks the task, and impl-1, holding it, waits on it.
func TestReadabilityRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "decide"))
		n := 0
		idem := func(tag string) string {
			n++
			return fmt.Sprintf("rows-%s-%d", tag, n)
		}
		create := func(b map[string]any) string {
			t.Helper()
			b["idempotency_key"] = idem("create")
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		project := create(map[string]any{"type": "arc", "title": "Checkout"})
		effort := create(map[string]any{"type": "arc", "title": "Gift cards", "parent": project})
		task := create(map[string]any{"title": "Gift card totals", "parent": effort})
		arcs := []api.ArcBrief{{Key: effort, Title: "Gift cards", Parent: project}, {Key: project, Title: "Checkout"}}

		var b api.BoardGetOut
		lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
		cardArc := ""
		for _, col := range b.Columns {
			for _, c := range col.Cards {
				if c.Key == task {
					cardArc = c.Arc
				}
			}
		}
		if cardArc != effort || !reflect.DeepEqual(b.Arcs, arcs) {
			t.Errorf("board.get: %s's card in arc %q, arcs %+v; want %s, then %+v", task, cardArc, b.Arcs, effort, arcs)
		}

		w.Advance(time.Minute)
		impl.Call("entry.append", apitest.P{"key": task}, map[string]any{"idempotency_key": idem("note"), "type": "note",
			"body": "Totals are drawn."}).WantStatus(t, http.StatusCreated)
		w.Advance(time.Minute)
		var q api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": task}, map[string]any{"idempotency_key": idem("question"), "type": "question",
			"body": "Which total does the receipt show?", "fields": map[string]any{"addressee": apitest.LeadHandle}}).
			WantStatus(t, http.StatusCreated).JSON(t, &q)
		w.Advance(time.Minute)
		var d api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": idem("raise"), "kind": "technical",
			"addressee": apitest.LeadHandle, "question": "With a discount code and a gift card, which applies first?",
			"options": []any{map[string]any{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms"},
				map[string]any{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": map[string]any{"option": "A", "reason": "Matches the terms; smallest change."},
			"fields":         map[string]any{"urgency": api.UrgencyHigh, "blocks": []string{task}}}).WantStatus(t, http.StatusCreated).JSON(t, &d)
		decision := d.Decision.Key

		var tk api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": task}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		needs := func() api.NeedsGetOut {
			t.Helper()
			var out api.NeedsGetOut
			lead.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out
		}
		out := needs()
		got := map[string]string{}
		for _, s := range out.Sections {
			for _, r := range s.Rows {
				got[s.Section+" "+r.Kind] = r.Object + " " + r.Ticket + " in " + r.Arc
			}
			for _, r := range s.Checks {
				if r.Source == api.CheckReply {
					got[s.Section+" reply "+r.EntryType] = r.Ticket + " in " + r.Arc + ": " + r.TicketType + " " + r.State
				}
			}
		}
		want := map[string]string{
			"decide decision": decision + " " + task + " in " + effort,
			"answer question": q.Entry.ID + " " + task + " in " + effort,
			"fyi reply note":  task + " in " + effort + ": " + tk.Ticket.Type + " " + tk.Ticket.State,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("lead's needs.get rows: %v; want %v", got, want)
		}
		if s := out.Start; s == nil || s.Why != "urgency" || s.Row.Object != decision || s.Row.Arc != effort {
			t.Errorf("Start here: %+v; want the high decision %s, in %s", s, decision, effort)
		}
		if !reflect.DeepEqual(out.Arcs, arcs) {
			t.Errorf("needs.get's arcs: %+v; want %+v", out.Arcs, arcs)
		}

		impl.Call("claim.take", apitest.P{"key": task}, map[string]any{}).WantSuccess(t)
		impl.Call("wait.add", apitest.P{"key": task}, map[string]any{"idempotency_key": idem("wait"), "kind": "question",
			"target": q.Entry.ID}).WantStatus(t, http.StatusCreated)
		var dg api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": decision}, nil).WantStatus(t, http.StatusOK).JSON(t, &dg)
		lead.Call("decision.answer", apitest.P{"key": decision}, map[string]any{"expected_version": dg.Decision.Version, "kind": "option",
			"option": "A", "idempotency_key": idem("answer")}).WantStatus(t, http.StatusCreated)
		if s := needs().Start; s == nil || s.Why != "holds" || s.Holds != task || s.Waiting != "impl-1" || s.Row.Object != q.Entry.ID {
			t.Errorf("Start here once the decision is answered: %+v; want impl-1's question %s, holding up %s", s, q.Entry.ID, task)
		}
	})
}
