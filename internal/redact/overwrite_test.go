package redact_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// stale sends a save begun before a redaction: refused 409 text_redacted,
// naming the place, the marker and what to send, and none of the words sent;
// then, with over_redacted, under the same key, it is saved.
func stale(t *testing.T, field, fix string, send func(over bool) *apitest.Response) {
	t.Helper()
	r := send(false)
	p := r.WantProblem(t, http.StatusConflict, problem.CodeTextRedacted)
	if p.Field != field || !strings.Contains(p.Detail, `redacted by lead, `) || !strings.Contains(p.Detail, "a name") || !strings.Contains(p.Fix, fix) {
		t.Errorf("text_redacted: field %q, want %q; detail %q; fix %q, want %q in it", p.Field, field, p.Detail, p.Fix, fix)
	}
	if strings.Contains(string(r.Body), "Zephyrquartz") {
		t.Errorf("the refusal repeats the words: %s", r.Body)
	}
	send(true).WantSuccess(t)
}

// with is b, with over_redacted when the writer has seen the redaction.
func with(b body, over bool) body {
	out := body{}
	for k, v := range b {
		out[k] = v
	}
	if over {
		out["over_redacted"] = true
	}
	return out
}

const asked = `"over_redacted": true`

// A document's save, and the approval of an edit proposed before the
// redaction, exact and with the approver's own edits (BAT-318). Guard
// redaction_overwrite.
func TestSaveOverRedactedDocument(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		text := "# Refunds\n\nZephyrquartz is the account.\n\n## Limits\n\nTen a day.\n"
		later := strings.Replace(text, "Ten", "Six", 1)
		// made is a document whose version's text is redacted after an agent
		// proposed an edit of it.
		made := func(name string) (apitest.P, string) {
			var doc api.DocAck
			lead.Call("doc.create", ws, body{"idempotency_key": name, "title": name, "text": text}).WantSuccess(t).JSON(t, &doc)
			path := apitest.P{"ws": apitest.PA, "doc": doc.Doc}
			var prop api.DocProposeOut
			w.Agent("plan-1", "box-l", "coordinator").Call("doc.propose", path, body{"idempotency_key": "p-" + name, "read": 1,
				"sections": []string{"h2"}, "text": later, "reason": "Fewer a day."}).WantStatus(t, http.StatusCreated).JSON(t, &prop)
			var version string
			if err := w.Store().R.QueryRowContext(t.Context(), `SELECT v.id FROM document_version v JOIN ticket t ON t.id = v.ticket_id
				WHERE t.title = ?`, name).Scan(&version); err != nil {
				t.Fatal(err)
			}
			redacts(t, w, "x-"+name, body{"object": "document_version", "id": version, "field": "text"})
			return path, prop.Proposal
		}
		save := func(path apitest.P, b body) func(bool) *apitest.Response {
			return func(over bool) *apitest.Response { return lead.Call("doc.save", path, with(b, over)) }
		}
		saved, _ := made("Saved")
		stale(t, "text", asked, save(saved, body{"idempotency_key": "s", "expected_version": 1, "text": later}))
		// The version saved over it is not redacted: the next save is any save.
		lead.Call("doc.save", saved, body{"expected_version": 2, "text": text}).WantSuccess(t)

		edited, key := made("Edited")
		stale(t, "text", asked, save(edited, body{"proposal": key, "edited": true, "expected_version": 1, "text": later}))

		approved, key := made("Approved")
		stale(t, "text", "Read "+key+": if it holds none", save(approved, body{"proposal": key, "expected_version": 1, "text": later}))

		// The document was saved since the redaction: every section of the
		// proposal differs from the marker, so its words reach no version.
		moved, key := made("Moved")
		var read api.DocReadOut
		lead.Call("doc.read", moved, nil).WantSuccess(t).JSON(t, &read)
		lead.Call("doc.save", moved, with(body{"expected_version": 1, "text": read.Text + "\n\n## Owners\n\nThe desk.\n"}, true)).WantSuccess(t)
		lead.Call("doc.save", moved, body{"proposal": key, "expected_version": 1, "text": later}).WantProblem(t, http.StatusConflict, problem.CodeDocChanged)
		w.Check(t)
	})
}

// A summary's edit, sent alone, with a move and with a hand-off, over the
// fields its ticket was created with and one set since (BAT-318). What
// another field says, a text cleared and a line typed like a marker are not
// refused. Guard redaction_overwrite.
func TestSaveOverRedactedSummary(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		n := 0
		made := func(fields ...string) apitest.P {
			n++
			name := "Receipts " + string(rune('A'+n))
			var tk api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "t" + string(rune('A'+n)), "title": name,
				"summary": body{"goal": "Zephyrquartz pays."}}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
			at := apitest.P{"key": tk.Ticket.Key}
			lead.Call("summary.update", at, body{"expected_version": 1, "next_step": "Ask Zephyrquartz."}).WantSuccess(t)
			var targets []any
			for _, f := range fields {
				targets = append(targets, body{"object": "summary", "id": tk.Ticket.Key, "field": f})
			}
			if len(targets) > 0 {
				redacts(t, w, "x"+string(rune('A'+n)), targets...)
			}
			return at
		}
		update := func(at apitest.P, b body) func(bool) *apitest.Response {
			return func(over bool) *apitest.Response { return lead.Call("summary.update", at, with(b, over)) }
		}
		at := made("goal")
		update(at, body{"expected_version": 2, "status": "Half done.", "next_step": "Ask again."})(false).WantSuccess(t)
		stale(t, "goal", asked, update(at, body{"idempotency_key": "g", "expected_version": 3, "goal": "Zephyrquartz pays once."}))
		at = made("next_step")
		stale(t, "next_step", asked, update(at, body{"expected_version": 2, "next_step": "Ask Zephyrquartz twice."}))
		at = made("next_step")
		update(at, body{"expected_version": 2, "next_step": ""})(false).WantSuccess(t)
		at = made("goal", "next_step")
		p := update(at, body{"expected_version": 2, "goal": "Zephyrquartz.", "next_step": "Ask."})(false).WantProblem(t, http.StatusConflict, problem.CodeTextRedacted)
		if !strings.Contains(p.Detail, "goal, next_step were redacted") {
			t.Errorf("two fields: %q", p.Detail)
		}
		at = made()
		update(at, body{"expected_version": 2, "goal": "redacted by hand, all of it"})(false).WantSuccess(t)
		update(at, body{"expected_version": 3, "goal": "Receipts by post."})(false).WantSuccess(t)
		// The same line where another field was redacted.
		at = made("next_step")
		update(at, body{"expected_version": 2, "goal": "redacted by hand, all of it"})(false).WantSuccess(t)
		update(at, body{"expected_version": 3, "goal": "Receipts by post."})(false).WantSuccess(t)
		// The rest of its fields, one a list.
		at = made()
		was := body{"expected_version": 2, "status": "Zephyrquartz waits.", "notes": "Zephyrquartz is slow.",
			"status_evidence": []any{body{"url": "https://ci.example/zephyrquartz"}, body{"url": "https://ci.example/9"}}}
		update(at, was)(false).WantSuccess(t)
		var targets []any
		for _, f := range []string{"status", "notes", "status_evidence[0].url"} {
			targets = append(targets, body{"object": "summary", "id": at["key"], "field": f})
		}
		redacts(t, w, "rest", targets...)
		update(at, body{"expected_version": 3, "status_evidence": []any{body{"url": "https://ci.example/9"}}})(false).WantSuccess(t)
		stale(t, "status", asked, update(at, body{"expected_version": 4, "status": was["status"]}))
		stale(t, "notes", asked, update(at, body{"expected_version": 5, "notes": was["notes"]}))
		at = made()
		update(at, was)(false).WantSuccess(t)
		redacts(t, w, "list", body{"object": "summary", "id": at["key"], "field": "status_evidence[0].url"})
		stale(t, "status_evidence", asked, update(at, body{"expected_version": 3, "status_evidence": was["status_evidence"]}))

		at = made("goal")
		edit := body{"expected_version": 2, "goal": "Zephyrquartz pays once."}
		stale(t, "summary.goal", asked+" in summary", func(over bool) *apitest.Response {
			return lead.Call("handoff.write", at, body{"idempotency_key": "h", "stopped_at": "All read.", "summary": with(edit, over)})
		})
		at = made("goal")
		stale(t, "summary.goal", asked+" in summary", func(over bool) *apitest.Response {
			return lead.Call("ticket.transition", at, body{"idempotency_key": "m", "expected_version": 1, "to": "ready", "summary": with(edit, over)})
		})
		at = made("goal")
		stale(t, "summary.goal", asked+" in summary", func(over bool) *apitest.Response {
			return lead.Call("handoff.write", at, body{"idempotency_key": "hm", "stopped_at": "All read.", "summary": with(edit, over),
				"transition": body{"expected_version": 1, "to": "ready"}})
		})
		w.Check(t)
	})
}

// A ticket's title, a field and its signals, an item's texts, one moved from
// another ticket included, and a decision's (BAT-318). Guard redaction_overwrite.
func TestSaveOverRedactedRecords(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		send := func(op string, at apitest.P, b body) func(bool) *apitest.Response {
			return func(over bool) *apitest.Response { return lead.Call(op, at, with(b, over)) }
		}
		var tk api.TicketCreateOut
		lead.Call("ticket.create", ws, body{"idempotency_key": "t", "title": "Pay Zephyrquartz", "fields": body{"result_ref": "Zephyrquartz-7"},
			"signals": body{"tests": []string{"TestZephyrquartz"}}}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		key := apitest.P{"key": tk.Ticket.Key}
		var it, moved api.ItemAddOut
		lead.Call("item.add", key, body{"idempotency_key": "i", "text": "Call Zephyrquartz", "done_when": "Zephyrquartz agrees"}).
			WantStatus(t, http.StatusCreated).JSON(t, &it)
		item, at := it.Item.ID, apitest.P{"key": tk.Ticket.Key, "id": it.Item.ID}
		ticket := func(field string) body { return body{"object": "ticket", "id": tk.Ticket.Key, "field": field} }
		redacts(t, w, "x1", ticket("title"), ticket("fields.result_ref"), ticket("signals.tests[0]"),
			body{"object": "item", "id": item, "field": "text"}, body{"object": "item", "id": item, "field": "done_when"})

		lead.Call("ticket.update", key, body{"expected_version": 1, "priority": "high"}).WantSuccess(t)
		stale(t, "title", asked, send("ticket.update", key, body{"idempotency_key": "u1", "expected_version": 2, "title": "Pay Zephyrquartz now"}))
		stale(t, "signals", asked, send("ticket.update", key, body{"expected_version": 3, "signals": body{"tests": []string{"TestZephyrquartz", "TestB"}}}))
		stale(t, "fields.result_ref", asked, send("ticket.update", key, body{"expected_version": 4, "fields": body{"result_ref": "Zephyrquartz-8"}}))

		lead.Call("item.update", at, body{"expected_version": 1, "fields": body{"position": 1, "detail": "By phone."}}).WantSuccess(t)
		stale(t, "fields.done_when", asked, send("item.update", at, body{"expected_version": 2, "fields": body{"done_when": "Zephyrquartz has agreed"}}))
		var listed api.ItemAddOut
		proof := []any{body{"url": "https://ci.example/zephyrquartz"}}
		lead.Call("item.add", key, body{"idempotency_key": "i3", "text": "Call back", "detail": "Zephyrquartz is in at noon.", "evidence": proof}).
			WantStatus(t, http.StatusCreated).JSON(t, &listed)
		redacts(t, w, "x4", body{"object": "item", "id": listed.Item.ID, "field": "detail"}, body{"object": "item", "id": listed.Item.ID, "field": "evidence[0].url"})
		la := apitest.P{"key": tk.Ticket.Key, "id": listed.Item.ID}
		stale(t, "fields.detail", asked, send("item.update", la, body{"expected_version": 1, "fields": body{"detail": "Zephyrquartz is in at one."}}))
		stale(t, "fields.evidence", asked, send("item.update", la, body{"expected_version": 2, "fields": body{"evidence": proof}}))
		// An item moved to another ticket, its words redacted there.
		var other api.TicketCreateOut
		lead.Call("ticket.create", ws, body{"idempotency_key": "t2", "title": "Pay later"}).WantStatus(t, http.StatusCreated).JSON(t, &other)
		lead.Call("item.add", key, body{"idempotency_key": "i2", "text": "Write to Zephyrquartz"}).WantStatus(t, http.StatusCreated).JSON(t, &moved)
		lead.Call("item.settle", key, body{"idempotency_key": "s", "items": []any{body{"id": moved.Item.ID, "to": "moved", "ticket": other.Ticket.Key, "reason": "Later."}}}).WantSuccess(t)
		var items api.ItemListOut
		lead.Call("item.list", apitest.P{"key": other.Ticket.Key}, nil).WantSuccess(t).JSON(t, &items)
		there := items.Items[0]
		redacts(t, w, "x3", body{"object": "item", "id": there.ID, "field": "text"})
		stale(t, "fields.text", asked, send("item.update", apitest.P{"key": other.Ticket.Key, "id": there.ID},
			body{"expected_version": there.Version, "fields": body{"text": "Write to Zephyrquartz again"}}))
		// One moved once it was redacted: a marker copied is any text.
		lead.Call("item.settle", key, body{"idempotency_key": "s2", "items": []any{body{"id": item, "to": "moved", "ticket": other.Ticket.Key, "reason": "Later."}}}).WantSuccess(t)
		lead.Call("item.list", apitest.P{"key": other.Ticket.Key}, nil).WantSuccess(t).JSON(t, &items)
		if there = items.Items[len(items.Items)-1]; !strings.HasPrefix(there.Text, "redacted by lead") {
			t.Fatalf("the item moved reads %q", there.Text)
		}
		lead.Call("item.update", apitest.P{"key": other.Ticket.Key, "id": there.ID}, body{"expected_version": there.Version, "fields": body{"text": "Call the desk"}}).WantSuccess(t)

		var d api.DecisionRaiseOut
		looks := []any{body{"url": "https://design.example/pay", "label": "Zephyrquartz's page", "kind": "page"}}
		raiser := w.Agent("impl-1", "box-a", "implementer")
		raiser.Call("decision.raise", ws, body{"idempotency_key": "d", "question": "Does Zephyrquartz go first?",
			"options":        []any{body{"key": "A", "label": "Yes", "explanation": "Zephyrquartz waits."}, body{"key": "B", "label": "No"}},
			"recommendation": body{"option": "A", "reason": "Zephyrquartz asked."}, "addressee": "role:owner",
			"fields": body{"context": "Zephyrquartz is a payer.", "blocks": []string{tk.Ticket.Key}, "evidence": proof, "looks": looks}}).WantStatus(t, http.StatusCreated).JSON(t, &d)
		decision := func(field string) body { return body{"object": "decision", "id": d.Decision.Key, "field": field} }
		redacts(t, w, "x2", decision("question"), decision("options[0].explanation"), decision("recommendation.reason"), decision("context"),
			decision("evidence[0].url"), decision("looks[0].label"))
		dk, v := apitest.P{"key": d.Decision.Key}, d.Decision.Version
		amend := func(field string, b body) {
			t.Helper()
			b["expected_version"] = v
			stale(t, field, asked, func(over bool) *apitest.Response { return raiser.Call("decision.amend", dk, with(b, over)) })
			v++
		}
		raiser.Call("decision.amend", dk, body{"expected_version": v, "fields": body{"urgency": "high"}}).WantSuccess(t)
		v++
		amend("question", body{"question": "Does Zephyrquartz go last?"})
		amend("options", body{"options": []any{body{"key": "A", "label": "Yes", "explanation": "Zephyrquartz waits long."}, body{"key": "B", "label": "No"}}})
		amend("recommendation", body{"recommendation": body{"option": "B", "reason": "Zephyrquartz asked."}})
		amend("fields.context", body{"fields": body{"context": "Zephyrquartz pays."}})
		amend("fields.evidence", body{"fields": body{"evidence": proof}})
		amend("fields.looks", body{"fields": body{"looks": looks}})
		w.Check(t)
	})
}

// An item's change proposed before a redaction of the item (BAT-318): the
// approval sends the change as proposed, and its approver says over_redacted,
// which the proposer cannot say for them.
// Guard redaction_overwrite.
func TestApproveOverRedactedItem(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		var tk api.TicketCreateOut
		lead.Call("ticket.create", ws, body{"idempotency_key": "t", "title": "Pay the desk"}).WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var it api.ItemAddOut
		lead.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": "i", "text": "Call Zephyrquartz"}).WantStatus(t, http.StatusCreated).JSON(t, &it)
		change := body{"expected_version": 1, "fields": body{"text": "Call Zephyrquartz twice"}}
		var prop api.ProposalCreateOut
		w.Agent("plan-1", "box-l", "coordinator", apitest.WithScopes("read", "write", "propose")).Call("proposal.create", ws, body{"idempotency_key": "p",
			"operation": "item.update", "reason": "Clearer.", "params": body{"key": tk.Ticket.Key, "id": it.Item.ID}, "body": with(change, true)}).
			WantStatus(t, http.StatusCreated).JSON(t, &prop)
		redacts(t, w, "x", body{"object": "item", "id": it.Item.ID, "field": "text"})
		change["proposal"] = prop.Proposal.Key
		stale(t, "fields.text", "Read "+prop.Proposal.Key+": if it holds none", func(over bool) *apitest.Response {
			return lead.Call("item.update", apitest.P{"key": tk.Ticket.Key, "id": it.Item.ID}, with(change, over))
		})
		var payload string
		if err := w.Store().R.QueryRowContext(t.Context(), "SELECT payload FROM event WHERE type = 'item.updated'").Scan(&payload); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(payload, `"over_redacted":true`) || !strings.Contains(payload, `"proposal":"`+prop.Proposal.Key+`"`) {
			t.Errorf("the event of the approved change: %s; want it to say over_redacted and to name its proposal", payload)
		}
		w.Check(t)
	})
}
