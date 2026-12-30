package redact_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The event of a save over a redaction's marker says over_redacted, for a
// summary, a decision and a document, whose events do not hold the marker
// either; the event of one that says it over nothing redacted does not, nor
// does another event of the same command (BAT-318).
func TestOverRedactedInTheEvent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead, ws := w.Lead(), apitest.P{"ws": apitest.PA}
		// says reports, of the workspace's newest event of a type, whether it
		// says over_redacted.
		says := func(typ string) bool {
			t.Helper()
			var payload string
			if err := w.Store().R.QueryRowContext(t.Context(), "SELECT payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq DESC LIMIT 1",
				w.WS(apitest.PA), typ).Scan(&payload); err != nil {
				t.Fatal(typ, err)
			}
			return strings.Contains(payload, `"over_redacted":true`)
		}
		want := func(what, typ string, over bool) {
			t.Helper()
			if got := says(typ); got != over {
				t.Errorf("%s: %s says over_redacted %v, want %v", what, typ, got, over)
			}
		}

		var tk api.TicketCreateOut
		lead.Call("ticket.create", ws, body{"idempotency_key": "t", "title": "Receipts", "summary": body{"goal": "Zephyrquartz pays."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		key := apitest.P{"key": tk.Ticket.Key}
		lead.Call("summary.update", key, body{"expected_version": 1, "next_step": "Ask them.", "over_redacted": true}).WantSuccess(t)
		want("a summary with nothing redacted", "summary.updated", false)
		redacts(t, w, "x1", body{"object": "summary", "id": tk.Ticket.Key, "field": "goal"})
		lead.Call("summary.update", key, body{"expected_version": 2, "next_step": "Ask the desk.", "over_redacted": true}).WantSuccess(t)
		want("a summary whose marker is left", "summary.updated", false)
		lead.Call("summary.update", key, body{"expected_version": 3, "goal": "The desk pays.", "over_redacted": true}).WantSuccess(t)
		want("a summary written over", "summary.updated", true)
		if es := ticketEvents(t, lead, tk.Ticket.Key, lastSeq(t, w, apitest.PA)-1); len(es) != 1 || !strings.Contains(fmt.Sprint(es[0].Data), "over_redacted:true") {
			t.Errorf("event.read of the summary written over: %+v", es)
		}

		var d api.DecisionRaiseOut
		raiser := w.Agent("impl-1", "box-a", "implementer")
		raiser.Call("decision.raise", ws, body{"idempotency_key": "d", "question": "Does Zephyrquartz go first?",
			"options":        []any{body{"key": "A", "label": "Yes", "explanation": "Zephyrquartz waits."}, body{"key": "B", "label": "No"}},
			"recommendation": body{"option": "A", "reason": "Zephyrquartz asked."}, "addressee": "role:owner",
			"fields": body{"context": "Zephyrquartz is a payer.", "blocks": []string{tk.Ticket.Key}}}).WantStatus(t, http.StatusCreated).JSON(t, &d)
		dk := apitest.P{"key": d.Decision.Key}
		redacts(t, w, "x2", body{"object": "decision", "id": d.Decision.Key, "field": "question"})
		raiser.Call("decision.amend", dk, body{"expected_version": 1, "question": "Does the desk pay?", "over_redacted": true}).WantSuccess(t)
		want("a decision written over", "decision.amended", true)
		raiser.Call("decision.amend", dk, body{"expected_version": 2, "question": "Does the desk pay at once?", "over_redacted": true}).WantSuccess(t)
		want("a decision amended again", "decision.amended", false)

		var doc api.DocAck
		lead.Call("doc.create", ws, body{"idempotency_key": "doc", "title": "Refunds", "text": "# Refunds\n\nZephyrquartz pays.\n"}).WantSuccess(t).JSON(t, &doc)
		path := apitest.P{"ws": apitest.PA, "doc": doc.Doc}
		var version string
		if err := w.Store().R.QueryRowContext(t.Context(), "SELECT id FROM document_version WHERE text LIKE '%Zephyrquartz%'").Scan(&version); err != nil {
			t.Fatal(err)
		}
		redacts(t, w, "x3", body{"object": "document_version", "id": version, "field": "text"})
		lead.Call("doc.save", path, body{"expected_version": 1, "text": "# Refunds\n\nThe desk pays.\n", "over_redacted": true}).WantSuccess(t)
		want("a document written over", "doc.saved", true)
		lead.Call("doc.save", path, body{"expected_version": 2, "text": "# Refunds\n\nThe desk pays at once.\n", "over_redacted": true}).WantSuccess(t)
		want("a document saved again", "doc.saved", false)

		// A move that writes over its ticket's summary: the summary's event
		// alone says so.
		redacts(t, w, "x4", body{"object": "summary", "id": tk.Ticket.Key, "field": "next_step"})
		var at api.TicketGetOut
		lead.CallQuery("ticket.get", key, nil, nil).WantSuccess(t).JSON(t, &at)
		lead.Call("ticket.transition", key, body{"expected_version": at.Ticket.Version, "to": "ready",
			"summary": body{"expected_version": 4, "next_step": "Close it.", "over_redacted": true}}).WantSuccess(t)
		want("a move", "summary.updated", true)
		want("a move", "ticket.transitioned", false)
		w.Check(t)
	})
}
