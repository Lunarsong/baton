package needs_test

import (
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// rowsOn is c's Done for you rows on ticket key.
func rowsOn(t *testing.T, c *apitest.Client, key string) []api.FinishedRow {
	t.Helper()
	rows, _ := doneRows(t, c)
	var on []api.FinishedRow
	for _, r := range rows {
		if r.Ticket == key {
			on = append(on, r)
		}
	}
	return on
}

// TestDoneForYouAnyHuman (the 02 Dec ruling, part 4): a wait owed by any
// person is no one person's. A coordinator's cancel of one shows in Done
// for you to lead, an admin, and to no other member, and tells no member.
func TestDoneForYouAnyHuman(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		ann := w.Human("ann", apitest.Member, apitest.PA)
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []any{"lead-coord"}, "powers": body{"cancel_wait": true}}
		})
		tk := w.ticket(apitest.PA, "Owed by anyone")
		var added api.WaitAddOut
		w.lead.Call("wait.add", apitest.P{"key": tk}, body{"kind": "actor", "target": "pat", "reason": "Pat's sign-off."}).
			WantStatus(t, http.StatusCreated).JSON(t, &added)
		var ml api.MemberListOut
		w.lead.Call("member.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &ml)
		for _, m := range ml.Members {
			if m.Handle == "pat" {
				w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "pat"}, body{"expected_version": m.Version}).WantStatus(t, http.StatusOK)
			}
		}
		var got api.WaitGetOut
		w.lead.Call("wait.get", apitest.P{"key": tk, "id": added.Wait.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if got.Wait.OwedBy.Party != "any_human" {
			t.Fatalf("the wait is owed by %+v, want any_human", got.Wait.OwedBy)
		}
		lc.Call("wait.cancel", apitest.P{"key": tk, "id": added.Wait.ID}, body{"idempotency_key": w.key("cancel"),
			"expected_version": got.Wait.Version, "reason": "Nobody owes it now."}).WantSuccess(t)
		if rows := rowsOn(t, w.lead, tk); len(rows) != 1 {
			t.Fatalf("lead, an admin, sees Done for you %+v on %s, want the cancel once", rows, tk)
		}
		if rows := rowsOn(t, ann, tk); len(rows) != 0 {
			t.Fatalf("ann, a member, sees Done for you %+v for a wait owed by any person", rows)
		}
		for _, n := range notifications(t, ann).Notifications {
			if n.Kind == "coordinator_acted" {
				t.Fatalf("ann is told %+v of a wait owed by any person", n)
			}
		}
	})
}

// TestDoneForYouHolder (the 02 Dec ruling, part 4): the holder of a claim
// a coordinator breaks was owed it: pat, no admin and no assignee, sees the
// break in Done for you.
func TestDoneForYouHolder(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lc := w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide"))
		w.editConfig(func(c map[string]any) {
			c["coordinators"] = body{"agents": []any{"lead-coord"}, "powers": body{"break_claim": true}}
		})
		tk := w.ticket(apitest.PA, "Held by pat")
		var held api.ClaimOut
		w.pat.Call("claim.take", apitest.P{"key": tk}, body{}).WantSuccess(t).JSON(t, &held)
		var g api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		for _, a := range g.Ticket.Assignees {
			w.lead.Call("ticket.update", apitest.P{"key": tk}, body{"expected_version": g.Ticket.Version, "assignees": []string{}}).WantStatus(t, http.StatusOK)
			t.Logf("pat's claim assigned %s; unassigned", a)
			break
		}
		lc.Call("claim.break", apitest.P{"key": tk}, body{"expected_claim_id": held.Claim, "expected_claim_version": held.Version,
			"reason": "Stopped for now."}).WantSuccess(t)
		if rows := rowsOn(t, w.pat, tk); len(rows) != 1 || rows[0].Actor != "lead-coord" {
			t.Fatalf("pat, the holder, sees Done for you %+v on %s, want lead-coord's break once", rows, tk)
		}
	})
}
