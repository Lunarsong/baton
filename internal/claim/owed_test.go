package claim_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestOwedByHolder (R109g #5): a ticket wait on a held ticket is owed by
// its holder in place of its assignees, in wait.list and in the holder's
// owed list, where it is an Unblock row; once the claim ends, it is owed by
// the assignees again. Guard owed_by_holder.
func TestOwedByHolder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		a := w.Agent("impl-1", "host-1", "implementer")
		lead := w.Lead()
		var target api.TicketCreateOut
		lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": "owed-target", "title": "The ticket waited on",
			"summary": body{"goal": "A ticket another waits on."}, "assignees": []string{lead.Handle}}).
			WantStatus(t, http.StatusCreated).JSON(t, &target)
		waiting := newTicket(t, w, 1)
		var added api.WaitAddOut
		lead.Call("wait.add", apitest.P{"key": waiting}, body{"idempotency_key": "owed-wait", "kind": "ticket",
			"target": target.Ticket.Key}).WantStatus(t, http.StatusCreated).JSON(t, &added)
		owedBy := func() string {
			t.Helper()
			var out api.WaitListOut
			lead.CallQuery("wait.list", apitest.P{"key": waiting}, url.Values{"state": {"open"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Waits {
				if r.ID == added.Wait.ID {
					return r.OwedBy
				}
			}
			t.Fatalf("wait.list misses %s", added.Wait.ID)
			return ""
		}
		section := func(party string) string {
			t.Helper()
			var out api.OwedListOut
			lead.CallQuery("owed.list", nil, url.Values{"dir": {"by"}, "party": {party}, "limit": {"200"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Rows {
				for _, id := range r.Waits {
					if id == added.Wait.ID {
						return r.Section
					}
				}
			}
			return ""
		}
		if got := owedBy(); got != lead.Handle {
			t.Fatalf("before the claim the wait is owed by %q, want its assignee %q", got, lead.Handle)
		}
		take(a, target.Ticket.Key, nil).WantSuccess(t)
		if got := owedBy(); got != "impl-1" {
			t.Errorf("while impl-1 holds its target the wait is owed by %q, want the holder", got)
		}
		if got := section("actor:impl-1"); got != api.SectionUnblock {
			t.Errorf("the holder's owed list has the wait in %q, want %q", got, api.SectionUnblock)
		}
		if got := section("actor:" + lead.Handle); got != "" {
			t.Errorf("the assignee's owed list still has the wait, in %q", got)
		}
		a.Call("claim.release", apitest.P{"key": target.Ticket.Key}, body{}).WantSuccess(t)
		if got := owedBy(); got != lead.Handle {
			t.Errorf("after the release the wait is owed by %q, want its assignee %q", got, lead.Handle)
		}
	})
}
