package merge_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/similar"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestProfilesFollowEntries (R461): every write of a current entry keeps
// its ticket's profile equal to its sources (similar_consistent): the
// merge's note on the ticket it goes into, the unmerge's note on the
// duplicate, a plain note and its withdrawal, a review, a decision's entry.
// Keep: red before the entry writers indexed (the merge left of's profile
// behind its note, the unmerge dup's too; a plain note its ticket's), on
// both engines.
func TestProfilesFollowEntries(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx := context.Background()
		// Each step is checked alone: a stale profile is rebuilt before the
		// next.
		consistent := func(after string) {
			t.Helper()
			if err := similar.Consistent(ctx, w.Store().R, true); err != nil {
				t.Errorf("after %s: %v", after, err)
				if _, err := similar.Rebuild(ctx, w.Store(), false); err != nil {
					t.Fatal(err)
				}
			}
		}
		of, dup := w.ticket(w.lead), w.ticket(w.lead)
		consistent("the creates")
		w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK)
		consistent("the merge")
		w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK)
		consistent("the unmerge")

		var note api.EntryAppendOut
		w.lead.Call("entry.append", apitest.P{"key": dup}, body{"idempotency_key": w.key("note"), "type": "note",
			"body": "Totals drift by a cent on refunds."}).WantStatus(t, http.StatusCreated).JSON(t, &note)
		consistent("a plain note")
		w.lead.Call("entry.set_state", apitest.P{"key": dup, "id": note.Entry.ID}, body{"expected_version": note.Entry.Version,
			"state": "withdrawn", "reason": "Not this ticket's"}).WantStatus(t, http.StatusOK)
		consistent("its withdrawal")
		w.impl.Call("review.submit", apitest.P{"key": dup}, body{"idempotency_key": w.key("review"), "verdict": "NOT-READY",
			"body": "Rounding still drifts on partial refunds."}).WantStatus(t, http.StatusOK)
		consistent("a review")
		// A reviewer agent's answer, which a person's override collapses.
		rev := w.Agent("rev-1", "box-c", "reviewer", apitest.WithScopes("read", "write", "decide"))
		var raised api.DecisionRaiseOut
		w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
			"addressee": "role:reviewer", "question": "On a refund, which applies first?", "fields": body{"about": []string{dup}},
			"options":        []any{body{"key": "A", "label": "Rounding first"}, body{"key": "B", "label": "Gift card first"}},
			"recommendation": body{"option": "A"}}).WantStatus(t, http.StatusCreated).JSON(t, &raised)
		answer := func(c *apitest.Client, b body) {
			t.Helper()
			var d api.DecisionGetOut
			w.lead.Call("decision.get", apitest.P{"key": raised.Decision.Key}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			b["expected_version"], b["idempotency_key"] = d.Decision.Version, w.key("answer")
			c.Call("decision.answer", apitest.P{"key": raised.Decision.Key}, b).WantStatus(t, http.StatusCreated)
		}
		answer(rev, body{"kind": "option", "option": "A", "text": "Apply the gift card after the refund rounding."})
		consistent("a decision's entry")
		answer(w.lead, body{"kind": "override", "option": "B", "text": "Gift card first after all."})
		consistent("an override, which collapses the first answer's entry")
		var sum api.SummaryGetOut
		w.lead.Call("summary.get", apitest.P{"key": dup}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		w.lead.Call("summary.update", apitest.P{"key": dup}, body{"expected_version": sum.Summary.Version,
			"goal": "Partial refunds round the way the receipt does."}).WantStatus(t, http.StatusOK)
		consistent("a summary edit")
		// A design document's ticket has its profile from its create.
		w.lead.Call("doc.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("doc"), "title": "Refund rounding: the design",
			"text": "# Refund rounding\n\nThe refund rounds half up before the gift card applies.\n"}).WantStatus(t, http.StatusCreated)
		consistent("a design document's create")
		w.Check(t)
	})
}
