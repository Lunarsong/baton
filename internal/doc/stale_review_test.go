package doc_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestBatonAsksAgainAfterExpiry (R336): a proposal past its expiry reads
// expired, so it no longer covers its sections, and Baton asks for them
// again.
func TestBatonAsksAgainAfterExpiry(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1, d2 := w.raise(), w.raise()
		mine := w.create(w.plan, staleText(d1, d2))
		w.answer(d1)
		w.answer(d2)
		w.plan.Call("doc.propose", apitest.P{"ws": apitest.PA, "doc": mine}, body{"idempotency_key": w.key("propose"), "read": 1,
			"sections": []string{"h2"}, "text": strings.Replace(staleText(d1, d2), "As "+d1+" says.", "Email, as "+d1+" says.", 1),
			"reason": "Guests get an email receipt."}).WantStatus(t, http.StatusCreated)
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, []string{mine + "/h3/"}) {
			t.Fatalf("while its proposal waits plan-1's doc.stale = %v, want h3 alone", rows)
		}
		if n := docsNotice(t, w.plan); n != "docs: Baton asks you to update 1 section in PA (doc.stale)" {
			t.Fatalf("while its proposal waits plan-1's docs notice = %q, want 1 section", n)
		}
		w.Advance(proposal.Life + time.Minute)
		w.plan = w.Agent("plan-1", "box-m", "coordinator", apitest.WithScopes("read", "write")) // a session ends at 24 hours
		if rows, _ := staleOf(t, w.plan); !slices.Equal(rows, sorted(mine+"/h2/", mine+"/h3/")) {
			t.Errorf("after its proposal expires plan-1's doc.stale = %v, want h2 and h3 again", rows)
		}
		if n := docsNotice(t, w.plan); n != "docs: Baton asks you to update 2 sections in PA (doc.stale)" {
			t.Errorf("after its proposal expires plan-1's docs notice = %q, want 2 sections, as doc.stale lists", n)
		}
		w.Check(t)
	})
}

// TestDocListUpdatingTail: with needs=updating, a page whose rows are all
// left out still names the last row it examined as its cursor, so the
// next page reaches the older documents that need an update.
func TestDocListUpdatingTail(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		d1 := w.raise()
		old := w.create(w.plan, "# Old\n\nThe design.\n\n## Flow\n\nAs "+d1+" says.\n")
		for i := 0; i < 51; i++ {
			create(t, w.lead, w.key("doc"), "Plain", "# Plain\n\nNothing named.\n")
		}
		w.answer(d1)
		var first, second api.DocListOut
		w.lead.CallQuery("doc.list", apitest.P{"ws": apitest.PA}, map[string][]string{"needs": {"updating"}}, nil).
			WantSuccess(t).JSON(t, &first)
		if len(first.Docs) != 0 || first.Next == "" {
			t.Fatalf("doc.list needs=updating's first page = %d rows, next %q, want none and a cursor", len(first.Docs), first.Next)
		}
		w.lead.CallQuery("doc.list", apitest.P{"ws": apitest.PA}, map[string][]string{"needs": {"updating"}, "cursor": {first.Next}}, nil).
			WantSuccess(t).JSON(t, &second)
		if len(second.Docs) != 1 || second.Docs[0].Key != old || second.Next != "" {
			t.Errorf("doc.list needs=updating's second page = %+v, next %q, want %s alone and no cursor", second.Docs, second.Next, old)
		}
		w.Check(t)
	})
}

// TestTicketCloseMarksSection (design-docs plan, section 3): a ticket's
// move into a closed state marks the section that names it, and a save of
// that section clears the mark.
func TestTicketCloseMarksSection(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newStaleWorld(t, engine)
		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Receipts"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		text := "# Guest checkout\n\nThe design.\n\n## Flow\n\nAs " + tk.Ticket.Key + " builds.\n\n## Receipt\n\nBy email.\n"
		doc := w.create(w.lead, text)
		w.lead.Call("ticket.transition", apitest.P{"key": tk.Ticket.Key}, body{"expected_version": tk.Ticket.Version, "to": "wont-fix",
			"fields": body{"wont_fix_reason": "Not needed."}}).WantSuccess(t)
		if f := w.flags(doc); len(f) != 1 || !f["h2"] {
			t.Fatalf("after %s's close the outline flags %v, want h2 alone", tk.Ticket.Key, f)
		}
		save(t, w.lead, doc, 1, strings.Replace(text, " builds.", " was dropped.", 1))
		if f := w.flags(doc); len(f) != 0 {
			t.Errorf("after h2's save the outline flags %v, want none", f)
		}
		w.Check(t)
	})
}
