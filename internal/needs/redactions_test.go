package needs_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCountsSayRedactions: the counts read says how many redactions there
// were in the workspaces its caller is in, one more after each, so that an
// open page learns that words were taken out. It counts none of a workspace
// the caller is not in, nor of an archived one; it is there on a server too
// busy for the rest; and no other read has it. Guard needs_redactions.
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
		redact := func(ws string) {
			t.Helper()
			key := w.ticket(ws, "The October export leaves out refunds")
			var e api.EntryAppendOut
			w.lead.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note", "body": "Zephyrquartz is the token."}).
				WantStatus(t, http.StatusCreated).JSON(t, &e)
			targets := []any{body{"object": "entry", "id": e.Entry.ID, "field": "body"}}
			var plan api.RedactionPlanOut
			w.lead.Call("redaction.plan", apitest.P{"ws": ws}, body{"targets": targets}).WantStatus(t, http.StatusOK).JSON(t, &plan)
			w.lead.Call("redaction.apply", apitest.P{"ws": ws}, body{"targets": targets, "reason": "a token", "as_of_seq": plan.AsOfSeq,
				"idempotency_key": w.key("redact")}).WantStatus(t, http.StatusCreated)
		}
		says("before any", 0, 0)
		redact(apitest.PA)
		says("after one in PA", 1, 1)
		redact(apitest.PB)
		says("after one in PB", 2, 1)
		redact(apitest.PA)
		says("after another in PA", 3, 2)
		if n := needs(t, w.lead, nil).Redactions; n != 0 {
			t.Errorf("the whole read says %d redactions; want none said", n)
		}
		t.Run("busy", func(t *testing.T) {
			needspkg.SlowPart(t, engine, "review")
			out := needsOnce(t, w.lead, url.Values{"fields": {"counts"}})
			if len(out.Unread) == 0 || out.Redactions != 3 {
				t.Errorf("a busy server's counts leave out %v and say %d redactions; want some left out and 3", out.Unread, out.Redactions)
			}
		})
		w.lead.Call("workspace.archive", apitest.P{"ws": apitest.PB}, body{}).WantStatus(t, http.StatusOK)
		says("with PB archived", 2, 2)
	})
}
