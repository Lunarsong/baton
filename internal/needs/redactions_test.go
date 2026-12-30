package needs_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// redactedNote writes a note on a new ticket of ws and redacts its words.
func (w *world) redactedNote(ws string) string {
	w.t.Helper()
	t, key := w.t, w.ticket(ws, "The October export leaves out refunds")
	var e api.EntryAppendOut
	w.lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note", "body": "Zephyrquartz is the token."}).
		WantStatus(t, http.StatusCreated).JSON(t, &e)
	targets := []any{body{"object": "entry", "id": e.Entry.ID, "field": "body"}}
	var plan api.RedactionPlanOut
	var out api.RedactionApplyOut
	w.lead.Call("redaction.plan", apitest.P{"ws": ws}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
	w.lead.Call("redaction.apply", apitest.P{"ws": ws}, body{"targets": targets, "reason": "a token", "as_of_seq": plan.AsOfSeq,
		"idempotency_key": w.key("redact")}).WantStatus(t, http.StatusCreated).JSON(t, &out)
	return out.Redaction.ID
}

// TestCountsSayRedactions: the counts read says how many redactions there
// were in the workspaces its caller is in, one more after each, so that an
// open page learns that words were taken out. It counts none of a workspace
// the caller is not in, nor of an archived one; and no other read has it.
// TestNeedsUnderLoad reads it on a server too busy for the rest. Guard
// needs_redactions.
func TestCountsSayRedactions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		alone := w.Human("noa", apitest.Viewer, apitest.PA)
		counted := func(c *apitest.Client) int64 {
			t.Helper()
			return needs(t, c, url.Values{"fields": {"counts"}}).Redactions
		}
		says := func(when string, lead, noa int64) {
			t.Helper()
			if l, n := counted(w.lead), counted(alone); l != lead || n != noa {
				t.Errorf("%s: lead, in PA and PB, reads %d redactions and noa, in PA, %d; want %d and %d", when, l, n, lead, noa)
			}
		}
		// The newest one's id, as its event names it, and later ones' after it.
		last := func(when string, c *apitest.Client, id string) {
			t.Helper()
			if got := needs(t, c, url.Values{"fields": {"counts"}}).LastRedaction; got != id {
				t.Errorf("%s: the newest redaction is said to be %q; want %q", when, got, id)
			}
		}
		says("before any", 0, 0)
		last("before any", w.lead, "")
		first := w.redactedNote(apitest.PA)
		says("after one in PA", 1, 1)
		last("after one in PA", w.lead, first)
		second := w.redactedNote(apitest.PB)
		says("after one in PB", 2, 1)
		last("after one in PB, to lead", w.lead, second)
		last("after one in PB, to noa, who is not in it", alone, first)
		third := w.redactedNote(apitest.PA)
		says("after another in PA", 3, 2)
		last("after another in PA", alone, third)
		if first >= second || second >= third {
			t.Errorf("the ids %s, %s and %s do not grow", first, second, third)
		}
		if n := needs(t, w.lead, nil).Redactions; n != 0 {
			t.Errorf("the whole read says %d redactions; want none said", n)
		}
		w.lead.Call("workspace.archive", apitest.P{"ws": apitest.PB}, body{}).WantStatus(t, http.StatusOK)
		says("with PB archived", 2, 2)
	})
}
