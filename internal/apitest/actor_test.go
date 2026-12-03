package apitest_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestActorShownAsConnection: every read that decodes a stored actor
// record shows an agent's id and its connection under the API's own keys,
// as the record holds them. An agent's ticket.created read through
// event.read with full=true, ticket.get with full=true, and decision.get's
// raised.by, changed.by and answer each show the agent's id, its
// connection and its session token; the compact forms (an entry's created
// by, event.read without full) show its handle, kind, credential and host
// label without the ids. A refusal that asks for a connection token names
// it connection_token.
func TestActorShownAsConnection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.NewReal(t, engine)
		lead := w.Lead()
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithScopes("read", "write", "decide"))
		rev := w.Agent("rev-1", "box-r", "reviewer", apitest.WithScopes("read", "write", "decide"))
		full := func(what string, a api.Actor, c *apitest.Client) {
			t.Helper()
			if a.ID != w.ActorID(c.Handle) || a.Connection != c.ConnectionID || a.Kind != "agent" || a.Credential != "session_token" ||
				a.Session != c.SessionID || a.Handle != c.Handle || a.HostLabel != c.HostLabel {
				t.Errorf("%s: the actor %+v, want %s (%s) on connection %s, session %s, with a session token", what, a, c.Handle,
					w.ActorID(c.Handle), c.ConnectionID, c.SessionID)
			}
		}
		compact := func(what string, a api.Actor, c *apitest.Client) {
			t.Helper()
			if a.ID != "" || a.Connection != "" || a.Kind != "agent" || a.Credential != "session_token" || a.Handle != c.Handle ||
				a.HostLabel != c.HostLabel {
				t.Errorf("%s: the compact actor %+v, want %s's handle, kind, credential and host label without ids", what, a, c.Handle)
			}
		}

		var ticket api.TicketCreateOut
		impl.Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:ticket:actor", "title": "Checkout flow: wrong total",
			"summary": map[string]any{"goal": "Order totals follow the decided rule."}}).WantStatus(t, http.StatusCreated).JSON(t, &ticket)
		var events api.EventReadOut
		lead.Call("event.read", apitest.P{"ws": apitest.PA, "full": "true", "types": "ticket.created"}, nil).WantStatus(t, http.StatusOK).
			JSON(t, &events)
		if len(events.Events) != 1 {
			t.Fatalf("event.read lists %d ticket.created events", len(events.Events))
		}
		full("event.read?full=true", events.Events[0].Actor, impl)
		var brief api.EventReadOut
		lead.Call("event.read", apitest.P{"ws": apitest.PA, "types": "ticket.created"}, nil).WantStatus(t, http.StatusOK).JSON(t, &brief)
		compact("event.read", brief.Events[0].Actor, impl)

		var got api.TicketGetOut
		lead.Call("ticket.get", apitest.P{"key": ticket.Ticket.Key, "full": "true"}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		full("ticket.get created_by", got.Ticket.CreatedBy, impl)

		var entry api.EntryAppendOut
		impl.Call("entry.append", apitest.P{"key": ticket.Ticket.Key}, map[string]any{"idempotency_key": "PA:entry:actor", "type": "note",
			"body": "The total is computed before the discount."}).WantStatus(t, http.StatusCreated).JSON(t, &entry)
		var read api.EntryGetOut
		lead.Call("entry.get", apitest.P{"key": ticket.Ticket.Key, "id": entry.Entry.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &read)
		compact("entry.get created.by", read.Entry.Created.By, impl)

		var raised api.DecisionRaiseOut
		impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": "PA:raise:actor", "kind": "technical",
			"addressee": "rev-1", "question": "With a discount code and a gift card, which applies first?",
			"options": []any{map[string]any{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
				map[string]any{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": map[string]any{"option": "A", "reason": "Matches the terms; smallest change."}}).
			WantStatus(t, http.StatusCreated).JSON(t, &raised)
		var d api.DecisionGetOut
		lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		rev.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, map[string]any{"expected_version": d.Decision.Version, "kind": "option",
			"option": "A", "idempotency_key": "PA:answer:actor"}).WantStatus(t, http.StatusCreated)
		lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		full("decision.get raised.by", d.Decision.Raised.By, impl)
		full("decision.get changed.by", d.Decision.Changed.By, rev)
		if len(d.Decision.Answers) != 1 {
			t.Fatalf("decision.get lists %d answers", len(d.Decision.Answers))
		}
		full("decision.get's answer", d.Decision.Answers[0].By, rev)

		// A refusal names the credential an operation takes: session.start
		// from an agent's session asks for its connection token.
		p := impl.Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "implementer"},
			"install_id": impl.InstallID, "host_label": impl.HostLabel, "client_version": "1.0.0"}).WantProblem(t, http.StatusForbidden, "access_required")
		if p.WhoCan == nil || p.WhoCan.Credential != "connection_token" {
			t.Errorf("session.start from an agent's session: who_can %+v, want the credential connection_token", p.WhoCan)
		}
		w.Check(t)
	})
}
