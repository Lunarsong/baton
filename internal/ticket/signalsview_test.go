package ticket_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestTicketGetSignals: ticket.get returns a ticket's signals whole with
// full=true, and none in the compact view; view=current has the error's
// fingerprint, the first 3 paths and signal_counts (R434). Once the
// signature is redacted, view=current shows no fingerprint, since the
// client's is of the text redacted.
func TestTicketGetSignals(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		paths := []string{"shop/a.go", "shop/b.go", "shop/c.go", "shop/d.go", "shop/e.go"}
		const sig, fp = "AssertionError: total <n> != <n> | applyGiftCard totals.go", "9f2c41d0a7b3e811"
		var created api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "sig:get", "title": "Totals drift with a gift card",
			"signals": body{"paths": paths, "error": body{"signature": sig, "fingerprint": fp}, "tests": []string{"TestTotals", "TestGiftCard"},
				"commits": []string{"4e1f0a2"}}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		key := created.Ticket.Key

		full := w.get(w.lead, key, url.Values{"full": {"true"}}).Ticket
		if s := full.Signals; s == nil || !slices.Equal(s.Paths, paths) || s.Error == nil || s.Error.Signature != sig || s.Error.Fingerprint != fp ||
			len(s.Tests) != 2 || len(s.Commits) != 1 || full.SignalCounts != nil {
			t.Errorf("full=true: signals %+v, counts %+v; want them whole, with no counts", s, full.SignalCounts)
		}
		if compact := w.get(w.lead, key, nil).Ticket; compact.Signals != nil || compact.SignalCounts != nil {
			t.Errorf("the compact view: signals %+v, counts %+v; want none", compact.Signals, compact.SignalCounts)
		}
		current := func() api.TicketView {
			t.Helper()
			return w.get(w.lead, key, url.Values{"view": {"current"}}).Ticket
		}
		cur := current()
		if s := cur.Signals; s == nil || !slices.Equal(s.Paths, paths[:3]) || s.Error == nil || *s.Error != (api.SignalError{Fingerprint: fp}) ||
			s.Tests != nil || s.Commits != nil || cur.SignalCounts == nil || *cur.SignalCounts != (api.SignalCounts{Paths: 5, Tests: 2, Commits: 1}) {
			t.Errorf("view=current: signals %+v, counts %+v; want the fingerprint, 3 paths and counts 5, 2 and 1", s, cur.SignalCounts)
		}

		targets := []any{body{"object": "ticket", "id": key, "field": "signals.error.signature"}}
		var plan api.RedactionPlanOut
		w.lead.Call("redaction.plan", apitest.P{"ws": apitest.PA}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
		w.lead.Call("redaction.apply", apitest.P{"ws": apitest.PA}, body{"targets": targets, "reason": "a customer's name",
			"as_of_seq": plan.AsOfSeq}).WantStatus(t, http.StatusCreated)
		if s := w.get(w.lead, key, url.Values{"full": {"true"}}).Ticket.Signals; s == nil || s.Error == nil || !strings.HasPrefix(s.Error.Signature, "redacted by ") {
			t.Fatalf("full=true after the redaction: signals %+v; want the signature the marker", s)
		}
		if cur := current(); cur.Signals == nil || cur.Signals.Error != nil || len(cur.Signals.Paths) != 3 {
			t.Errorf("view=current after the redaction: signals %+v; want 3 paths and no fingerprint", cur.Signals)
		}
		w.Check(t)
	})
}
