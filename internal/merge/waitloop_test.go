package merge_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestMergeLoopsWarn (BAT-287; guard wait_loop_warned): a merge that moves a
// wait, and an unmerge that returns one, are made though the tickets then
// wait on each other for ever through a project; the answer says each step
// and the wait whose end breaks it. Once that wait has ended, the same
// merge undone and made again says nothing.
func TestMergeLoopsWarn(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		project := func() string {
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("project"), "title": apitest.NextTitle(t),
				"type": "arc"}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		in := func(k, p string) { w.link(k, body{"kind": "child-of", "target": p}) }
		merge := func(dup, of string) []problem.Violation {
			t.Helper()
			var out api.TicketMarkDuplicateOut
			w.merge(w.lead, dup, of).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Warnings
		}
		unmerge := func(dup string) []problem.Violation {
			t.Helper()
			var out api.TicketTransitionOut
			w.unmerge(w.lead, dup).WantStatus(t, http.StatusOK).JSON(t, &out)
			return out.Warnings
		}
		said := func(what string, got []problem.Violation, words, of, on string) {
			t.Helper()
			want := words + ": they wait on each other for ever. Withdraw " + of + "'s wait on " + on + " to end this: baton call wait.withdraw key=" + of + " id="
			if len(got) != 1 || got[0].Code != ticket.WarnWaitLoop || !strings.HasPrefix(got[0].Detail, want) {
				t.Errorf("%s: warnings %+v; want one\n %s", what, got, want)
			}
		}
		none := func(what string, got []problem.Violation) {
			t.Helper()
			if len(got) != 0 {
				t.Errorf("%s: warnings %+v; want none", what, got)
			}
		}
		held := func(p, k string) string { return p + " is a project, finished only when " + k + " is" }
		end := func(key, id string) {
			t.Helper()
			w.lead.Call("wait.withdraw", apitest.P{"key": key, "id": id}, body{"idempotency_key": w.key("end"), "reason": "It would never end."}).WantSuccess(t)
		}

		// The duplicate's own wait, moved onto a ticket of the project.
		p, of, dup, x := project(), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl)
		in(of, p)
		w.waitOn(dup, x)
		on := w.waitOn(x, p)
		said("a wait moved", merge(dup, of), of+" waits on "+x+", "+x+" waits on "+p+", and "+held(p, of), x, p)
		none("the merge undone", unmerge(dup))
		said("a wait moved again", merge(dup, of), of+" waits on "+x+", "+x+" waits on "+p+", and "+held(p, of), x, p)
		unmerge(dup)
		end(x, on)
		none("the merge, with the wait ended", merge(dup, of))

		// A wait on the duplicate, retargeted to a ticket that waits on the
		// project of the ticket that waits.
		p, of, dup, x = project(), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl)
		in(x, p)
		w.waitOn(x, dup)
		w.waitOn(of, p)
		said("a wait retargeted", merge(dup, of), of+" waits on "+p+", "+held(p, x)+", and "+x+" waits on "+of, x, of)

		// An unmerge returns the duplicate's wait on a ticket that has come
		// to wait on its project.
		p, of, dup, x = project(), w.ticket(w.impl), w.ticket(w.impl), w.ticket(w.impl)
		in(dup, p)
		w.waitOn(dup, x)
		none("a merge out of the project", merge(dup, of))
		w.waitOn(x, p)
		said("an unmerge", unmerge(dup), dup+" waits on "+x+", "+x+" waits on "+p+", and "+held(p, dup), x, p)

		// And its wait on a project it has come to be part of.
		p, of, dup = project(), w.ticket(w.impl), w.ticket(w.impl)
		w.waitOn(dup, p)
		none("a merge of a ticket that waits on a project", merge(dup, of))
		in(dup, p)
		said("an unmerge into the project", unmerge(dup), dup+" waits on "+p+", and "+held(p, dup), dup, p)
		w.Check(t)
	})
}
