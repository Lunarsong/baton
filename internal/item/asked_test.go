package item_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// wrote appends a note of c's on ticket key and returns its id.
func (w *world) wrote(c *apitest.Client, key, words string) string {
	w.t.Helper()
	var out api.EntryAppendOut
	c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note", "body": words}).
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Entry.ID
}

// openItems are ticket key's open items, whole, by position.
func (w *world) openItems(key string) []api.ItemView {
	w.t.Helper()
	var out api.ItemListOut
	w.lead.CallQuery("item.list", apitest.P{"key": key}, url.Values{"state": {"open"}, "limit": {"100"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var items []api.ItemView
	for _, r := range out.Items {
		items = append(items, w.getItem(key, r.ID))
	}
	return items
}

// toDoOwner is ticket.get's to_do_owner as c reads it.
func (w *world) toDoOwner(c *apitest.Client, key string) string {
	w.t.Helper()
	var out api.TicketGetOut
	c.CallQuery("ticket.get", apitest.P{"key": key}, url.Values{"view": {"current"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.ToDoOwner
}

// sourceOf is the entry item id was asked in, and who asked it.
func (w *world) sourceOf(id string) (entry, by string) {
	w.t.Helper()
	if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COALESCE(i.source_entry_id, ''), a.handle FROM item i
		JOIN actor a ON a.id = i.created_by WHERE i.id = ?`, id).Scan(&entry, &by); err != nil {
		w.t.Fatal(err)
	}
	return entry, by
}

func asks(list ...body) body {
	out := make([]any, len(list))
	for i, a := range list {
		out[i] = a
	}
	return body{"asks": out}
}

// TestApproveAsks (BAT-187): what an approver ticks or writes as they
// approve is an open item of the ticket from that command on. A ticked note
// and a ticked answer to a decision give their words and are named as the
// source; words past an item's limit stand whole in its detail. The items
// are the agent's whom the ticket names as to_do_owner before the approval
// and whom approved_unmoved reminds an hour later; the card counts them, and
// Done waits until they are settled. The same words, ticked twice, written
// again or open already, are one item.
func TestApproveAsks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, nil)
		w.walk(key, "in-review")
		if got := w.toDoOwner(w.lead, key); got != "" {
			t.Errorf("in review to_do_owner is %q; want none, as no approval is due", got)
		}
		d := w.raise(w.impl, "product-direction", "lead", body{"blocks": []string{key}, "context": "The terms page says one thing and the cart another."})
		w.answer(d)
		w.move(w.impl, key, "awaiting-approval", nil)
		note := w.wrote(w.lead, key, "> The HTML email masks the code.\n\nCan the plain-text email\nhide the code too?")
		w.item(w.rev, key, body{"text": "Name the sender", "owner": "rev-1"})
		var list api.EntryListOut
		w.lead.CallQuery("entry.list", apitest.P{"key": key}, url.Values{"type": {"decision"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Entries) != 1 || list.Entries[0].Author != "lead" {
			t.Fatalf("the answered decision left %+v on the ticket; want one entry of lead's", list.Entries)
		}
		if got := w.toDoOwner(w.lead, key); got != "impl-1" {
			t.Errorf("awaiting approval to_do_owner is %q; want impl-1, who holds it", got)
		}
		long := strings.Repeat("Ünïcode ", 40) + "end"
		out := w.move(w.lead, key, "approved", asks(body{"entry": note}, body{"entry": list.Entries[0].ID}, body{"entry": note},
			body{"text": long}, body{"text": " name  the SENDER "}))
		if out.Items == nil || out.Items.Count != 4 {
			t.Errorf("the approval's acknowledgement has items %+v; want the 3 it added and the one it asked for again", out.Items)
		}
		items := w.openItems(key)
		if len(items) != 4 {
			t.Fatalf("%d open items; want Name the sender and the 3 asked: %+v", len(items), items)
		}
		quoted := "Can the plain-text email hide the code too? > The HTML email masks the code."
		if it := items[1]; it.Text != quoted || it.Detail != "" || it.Owner != "impl-1" {
			t.Errorf("the ticked note is %+v; want its words, the writer's own first, and impl-1's", it)
		} else if from, by := w.sourceOf(it.ID); from != note || by != "lead" {
			t.Errorf("the ticked note's item is from entry %q, asked by %s; want %s, by lead", from, by, note)
		}
		if it := items[2]; it.SourceDecision != d || it.Text != "As the terms say." {
			t.Errorf("the ticked answer is %+v; want its words, from %s", it, d)
		}
		if it := items[3]; utf8.RuneCountInString(it.Text) > api.ItemTextMax || !strings.HasSuffix(it.Text, "…") || it.Detail != long {
			t.Errorf("the long ask is %+v; want its start as the text and all of it in the detail", it)
		}
		if c := w.cardOf(key); c.ToDo != 4 {
			t.Errorf("the card says %d to do; want 4", c.ToDo)
		}
		if got := w.toDoOwner(w.lead, key); got != "" {
			t.Errorf("approved, to_do_owner is %q; want none", got)
		}
		w.try(w.impl, key, "done", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		w.impl.Call("claim.release", apitest.P{"key": key}, body{})
		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		if row := w.behindRow(w.impl, key); row == nil || row.ToDo != 4 {
			t.Errorf("an hour later the items' owner reads %+v; want the reminder with 4 to do", row)
		}
		for _, it := range items {
			w.settle(w.lead, key, body{"id": it.ID, "to": "done"}).WantStatus(t, http.StatusOK)
		}
		w.move(w.impl, key, "done", nil)
	})
}

// TestApproveAsksOwner (BAT-187): the asks go to the agent the ticket is
// left with, assigned or its last holder; with none, or a disabled one, to the first person
// assigned who may write; with no one, to the approver.
func TestApproveAsksOwner(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("pat", apitest.Member, apitest.PA)
		w.Human("vic", apitest.Viewer, apitest.PA)
		w.Agent("rev-2", "box-d", "reviewer")
		alone := func(assignees ...string) string {
			key := w.ticket(w.lead, nil)
			if len(assignees) > 0 {
				v, _ := w.version(key)
				w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": v, "assignees": assignees}).WantStatus(t, http.StatusOK)
			}
			for _, to := range []string{"ready", "in-review", "awaiting-approval"} {
				w.move(w.lead, key, to, nil)
			}
			return key
		}
		held := w.ticket(w.lead, nil)
		w.walk(held, "awaiting-approval")
		v, _ := w.version(held)
		w.lead.Call("ticket.update", apitest.P{"key": held}, body{"expected_version": v, "assignees": []string{}}).WantStatus(t, http.StatusOK)
		left := alone("rev-2", "pat")
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE actor SET disabled_at = 1 WHERE handle = 'rev-2'`); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ name, key, want string }{
			{"a disabled agent and a person assigned", left, "pat"},
			{"its last holder, with no one assigned", held, "impl-1"},
			{"an agent and a person assigned", alone("pat", "rev-1"), "rev-1"},
			{"people assigned", alone("vic", "pat"), "pat"},
			{"no one", alone(), "lead"},
		} {
			if got := w.toDoOwner(w.lead, c.key); got != c.want {
				t.Errorf("%s: to_do_owner is %q; want %s", c.name, got, c.want)
			}
			w.move(w.lead, c.key, "approved", asks(body{"text": "Say what a refund costs"}))
			if items := w.openItems(c.key); len(items) != 1 || items[0].Owner != c.want {
				t.Errorf("%s: the items are %+v; want one of %s's", c.name, items, c.want)
			}
		}
	})
}

// TestApproveAsksRefused (BAT-187; guards asks_approval, ask_own_entry): an
// ask is refused, and the ticket not moved, on a reject, a close and a move
// onward, naming another author's entry, one of another ticket or one its
// author took back or replaced, with both
// or neither of text and entry, and past the open items a ticket may have.
// A move of many tickets takes none.
func TestApproveAsksRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key, other := w.ticket(w.lead, nil), w.ticket(w.lead, nil)
		w.walk(key, "in-review")
		line := body{"text": "Say what a refund costs"}
		refused := func(to, field string, status int, code string, a ...body) {
			t.Helper()
			was, _ := w.version(key)
			p := w.try(w.lead, key, to, asks(a...)).WantProblem(t, status, code)
			if p.Field != field {
				t.Errorf("to %s with %v: refused on %q; want %s", to, a, p.Field, field)
			}
			if v, _ := w.version(key); v != was {
				t.Errorf("to %s with %v: refused, yet the ticket is at version %d, was %d", to, a, v, was)
			}
		}
		refused("awaiting-approval", "asks", http.StatusBadRequest, problem.CodeValidationFailed, line)
		w.move(w.impl, key, "awaiting-approval", nil)
		refused("in-review", "asks", http.StatusBadRequest, problem.CodeValidationFailed, line)
		refused("wont-fix", "asks", http.StatusBadRequest, problem.CodeValidationFailed, line)
		theirs, elsewhere := w.wrote(w.impl, key, "The totals round half up."), w.wrote(w.lead, other, "Round the total down.")
		refused("approved", "asks[1].entry", http.StatusUnprocessableEntity, problem.CodeInvalidReference, line, body{"entry": theirs})
		refused("approved", "asks[0].entry", http.StatusUnprocessableEntity, problem.CodeInvalidReference, body{"entry": elsewhere})
		back, replaced := w.wrote(w.lead, key, "Print the totals twice."), w.wrote(w.lead, key, "Print the totals in red.")
		w.lead.Call("entry.set_state", apitest.P{"key": key, "id": back}, body{"expected_version": 1, "state": "withdrawn"}).WantStatus(t, http.StatusOK)
		w.lead.Call("entry.set_state", apitest.P{"key": key, "id": replaced}, body{"expected_version": 1, "state": "superseded", "superseded_by": w.wrote(w.lead, key, "Print the totals in bold.")}).
			WantStatus(t, http.StatusOK)
		refused("approved", "asks[0].entry", http.StatusUnprocessableEntity, problem.CodeInvalidReference, body{"entry": back})
		refused("approved", "asks[0].entry", http.StatusUnprocessableEntity, problem.CodeInvalidReference, body{"entry": replaced})
		refused("approved", "asks[0]", http.StatusBadRequest, problem.CodeValidationFailed, body{"entry": elsewhere, "text": "Round it"})
		refused("approved", "asks[0]", http.StatusBadRequest, problem.CodeValidationFailed, body{})
		refused("approved", "asks[0].text", http.StatusBadRequest, problem.CodeValidationFailed, body{"text": "  "})
		for i := range api.ItemsOpenMax - 1 {
			w.item(w.lead, key, body{"text": fmt.Sprintf("Check column number %d of the report", i+1), "owner": "impl-1"})
		}
		refused("approved", "asks", http.StatusUnprocessableEntity, problem.CodeTooManyItems, line, body{"text": "Name the sender"})
		v, _ := w.version(key)
		w.lead.Call("ticket.transition_many", nil, body{"idempotency_key": "ui-many", "to": "approved", "asks": []any{line},
			"tickets": []any{body{"key": key, "expected_version": v}}}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if n := len(w.openItems(key)); n != api.ItemsOpenMax-1 {
			t.Errorf("after the refusals the ticket has %d open items; want %d", n, api.ItemsOpenMax-1)
		}
		w.move(w.lead, key, "approved", asks(line))
		w.move(w.lead, key, "done", body{"confirm_open_waits": false, "to": "wont-fix", "fields": body{"wont_fix_reason": "The report goes"}})
		if items := w.openItems(key); len(items) != 0 {
			t.Errorf("won't fix leaves %d items open; want none", len(items))
		}
	})
}

// TestApproveAsksOnProposal (BAT-187): where a person's move approves with
// no state that waits for it, an agent's proposal of that move carries no
// asks, and the person who approves it adds their own.
func TestApproveAsksOnProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), body{"from": []any{"in-review"}, "to": "approved", "guards": body{"human_only": true}})
		})
		key := w.ticket(w.lead, nil)
		w.walk(key, "in-review")
		v, _ := w.version(key)
		var p api.ProposalCreateOut
		asker := w.Agent("impl-2", "box-c", "implementer", apitest.WithScopes("read", "write", "propose"))
		asker.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "ticket.transition", "reason": "The checks pass.",
			"params": body{"key": key}, "body": body{"expected_version": v, "to": "approved", "asks": []any{body{"text": "Round the total down"}}}}).WantStatus(t, http.StatusCreated).JSON(t, &p)
		w.move(w.lead, key, "approved", body{"proposal": p.Proposal.Key, "asks": []any{body{"text": "Name the sender"}}})
		if items := w.openItems(key); len(items) != 1 || items[0].Owner != "impl-1" || items[0].Text != "Name the sender" {
			t.Errorf("the approver's ask is %+v; want one item of impl-1's", items)
		}
	})
}

// TestApproveAsksRedacted (BAT-187; guard redact_items_made): an item made of
// an entry holds the entry's words, on one line and cut to an item's length,
// so the plan of a redaction of the entry offers the item's text and its
// detail, each once; redacted with the entry, the words are nowhere.
func TestApproveAsksRedacted(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for name, c := range map[string]struct {
			words string
			want  []string
		}{
			"a short note":            {"Code 0123", []string{"text"}},
			"a note that quotes":      {"> It masks the code.\n\nThe code is\nzephyrquartz-0123456789.", []string{"text"}},
			"a note longer than that": {"The code is zephyrquartz-0123456789." + strings.Repeat(" Mask it\nin the plain-text email.", 8), []string{"text", "detail"}},
		} {
			key := w.ticket(w.lead, nil)
			w.walk(key, "awaiting-approval")
			note := w.wrote(w.lead, key, c.words)
			w.move(w.lead, key, "approved", asks(body{"entry": note}))
			it := w.openItems(key)[0]
			targets := []any{body{"object": "entry", "id": note, "field": "body"}}
			var plan api.RedactionPlanOut
			w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			var offered []string
			for _, o := range plan.Occurrences {
				if o.Object == "item" && o.ID == it.ID && o.Seq == 0 {
					offered = append(offered, o.Field)
					targets = append(targets, body{"object": "item", "id": it.ID, "field": o.Field})
				}
			}
			if !slices.Equal(offered, c.want) {
				t.Errorf("%s: the plan offers the item's %v; want %v: %+v", name, offered, c.want, plan.Occurrences)
			}
			w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("redact"), "targets": targets, "as_of_seq": plan.AsOfSeq,
				"reason": "The code is a customer's."}).WantStatus(t, http.StatusCreated)
			if got := w.getItem(key, it.ID); strings.Contains(got.Text+got.Detail, "0123") {
				t.Errorf("%s: redacted, the item still says %q, %q", name, got.Text, got.Detail)
			}
		}
	})
}

// TestAskedStopsDone (BAT-187; guard asked_items_close): where the workflow
// lets an approved ticket close with items open, what its approver asked for
// still stops Done, for its agent and for a person: the refusal names those
// items alone, one that stood open before among them when it was asked for
// again. An item that nobody asked for stops nothing, whoever added it or
// worked on it since the approval, and is dropped with the close. Won't do is
// a way out, and so is closing the ticket as won't fix.
func TestAskedStopsDone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			delete(edgeOf(t, cfg, "approved", "done")["guards"].(map[string]any), "no_open")
		})
		key, left, quiet := w.ticket(w.lead, nil), w.ticket(w.lead, nil), w.ticket(w.lead, nil)
		for _, k := range []string{key, left, quiet} {
			w.walk(k, "awaiting-approval")
			w.item(w.rev, k, body{"text": "Rename the helper", "owner": "rev-1"})
		}
		w.item(w.rev, key, body{"text": "Name the sender", "owner": "rev-1"})
		w.move(w.lead, key, "approved", asks(body{"text": "Hide the code in the plain-text email too"}, body{"text": "name the sender"}))
		w.move(w.lead, left, "approved", asks(body{"text": "Say what a refund costs"}))
		w.move(w.lead, quiet, "approved", nil)

		items := w.openItems(key)
		if len(items) != 3 {
			t.Fatalf("%d open items; want the two that stood and the one asked for: %+v", len(items), items)
		}
		for _, c := range []*apitest.Client{w.impl, w.lead} {
			r := w.try(c, key, "done", nil)
			r.WantProblem(t, http.StatusConflict, problem.CodeBlocked)
			var got struct {
				Open  map[string]int        `json:"open"`
				Items []ticket.BlockingItem `json:"items"`
			}
			r.JSON(t, &got)
			var names []string
			for _, it := range got.Items {
				names = append(names, it.Text)
			}
			if got.Open["items"] != 2 || !slices.Equal(names, []string{"Name the sender", "Hide the code in the plain-text email too"}) {
				t.Errorf("the refusal has %d open, %q; want the two asked for", got.Open["items"], names)
			}
		}
		w.settle(w.impl, key, body{"id": items[2].ID, "to": "done"}).WantStatus(t, http.StatusOK)
		w.settle(w.lead, key, body{"id": items[1].ID, "to": "dropped", "reason": "It has one."}).WantStatus(t, http.StatusOK)
		w.move(w.impl, key, "done", nil)
		if it := w.getItem(key, items[0].ID); it.State != api.ItemDropped {
			t.Errorf("the item nobody asked for is %s after the close; want it dropped", it.State)
		}
		w.move(w.lead, left, "wont-fix", body{"reason": "The shop closes."})
		mine := w.item(w.impl, quiet, body{"text": "Look at the refunds page too", "owner": "impl-1"}).Item.ID
		w.settle(w.impl, quiet, body{"id": mine, "to": "keep"}).WantStatus(t, http.StatusOK)
		w.item(w.rev, quiet, body{"text": "Another agent's own", "owner": "rev-1"})
		w.move(w.impl, quiet, "done", nil)
	})
}
