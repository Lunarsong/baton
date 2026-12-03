package claim_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestAssignOnClaim (R367, BAT-135): a claim on a ticket with no assignee
// makes the claimer its assignee, as its own ticket.updated by the
// claimer naming the claim, the ticket's version raised and the reply's
// ticket_version the new one; the board and the snapshot read it. A
// person's claim assigns the same way; move_to is checked against the
// version read before the claim. An assigned ticket, a workspace whose
// assign_on_claim is false, a re-claim and a claim refused in its command
// assign no one; config.change refuses a setting that is not a boolean.
func TestAssignOnClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		w.Agent("impl-2", "host-2", "implementer")
		get := func(key string) api.TicketView { t.Helper(); return getTicket(t, lead, key) }
		assigned := func(key string, want string, version int64) { t.Helper(); wantAssigned(t, lead, key, want, version) }
		setConfig := func(f func(*workflow.Config)) { t.Helper(); changeConfig(t, lead, f) }

		// An agent's claim on an unassigned ticket assigns it.
		key := newTicket(t, w, 1)
		var out api.ClaimOut
		take(a, key, nil).WantSuccess(t).JSON(t, &out)
		assigned(key, "impl-1", 2)
		if out.Ticket != 2 {
			t.Fatalf("the claim's ticket_version is %d, want 2, the assignment's", out.Ticket)
		}
		var actor, payload string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT actor_id, payload FROM event WHERE workspace_id = ?
			AND type = 'ticket.updated' AND seq = ?`, w.WS(apitest.PA), out.EventSeq).Scan(&actor, &payload); err != nil {
			t.Fatalf("the assignment's event at the reply's event_seq %d: %v", out.EventSeq, err)
		}
		var p struct {
			Set, Was map[string][]map[string]string
			Claim    string
		}
		if err := json.Unmarshal([]byte(payload), &p); err != nil || actor != w.ActorID("impl-1") || p.Claim != out.Claim ||
			len(p.Set["assignees"]) != 1 || p.Set["assignees"][0]["handle"] != "impl-1" || p.Was["assignees"] == nil || len(p.Was["assignees"]) != 0 {
			t.Fatalf("the assignment's event by %s: %s (%v)", actor, payload, err)
		}
		var snap api.Snapshot
		a.CallQuery("snapshot.get", apitest.P{"key": key}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &snap)
		var board api.BoardGetOut
		lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &board)
		var card api.Card
		for _, col := range board.Columns {
			for _, c := range col.Cards {
				if c.Key == key {
					card = c
				}
			}
		}
		if strings.Join(snap.Ticket.Assignees, ",") != "impl-1" || strings.Join(card.Assignees, ",") != "impl-1" {
			t.Fatalf("the snapshot reads assignees %v and the board %v; want impl-1", snap.Ticket.Assignees, card.Assignees)
		}
		// A re-claim records nothing more.
		take(a, key, nil).WantSuccess(t)
		assigned(key, "impl-1", 2)

		// A person's claim assigns the same way; move_to checks the version read before it.
		key2 := newTicket(t, w, 2)
		take(lead, key2, body{"move_to": "ready", "expected_version": 1}).WantSuccess(t).JSON(t, &out)
		assigned(key2, apitest.LeadHandle, 3)
		if out.Ticket != 3 || get(key2).State != "ready" {
			t.Fatalf("a person's claim with move_to: %+v", out)
		}

		// An assigned ticket keeps its assignee, and gains none.
		key3 := newTicket(t, w, 3)
		lead.Call("ticket.update", apitest.P{"key": key3}, body{"expected_version": 1, "assignees": []string{"impl-2"}}).WantSuccess(t)
		take(a, key3, nil).WantSuccess(t).JSON(t, &out)
		assigned(key3, "impl-2", 2)
		if out.Ticket != 2 {
			t.Fatalf("a claim on an assigned ticket answers ticket_version %d, want 2", out.Ticket)
		}

		// A claim refused in its command (a move it may not make) assigns no one.
		key4 := newTicket(t, w, 4)
		take(a, key4, body{"move_to": "done", "expected_version": 1}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed)
		assigned(key4, "", 1)
		// So is one refused past a limit.
		setConfig(func(c *workflow.Config) { c.Limits = &workflow.Limits{Agents: map[string]int{"impl-1": 2}} })
		take(a, key4, nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		assigned(key4, "", 1)

		// With assign_on_claim false a claim assigns no one.
		off := false
		setConfig(func(c *workflow.Config) { c.Limits, c.AssignOnClaim = nil, &off })
		take(a, key4, nil).WantSuccess(t).JSON(t, &out)
		assigned(key4, "", 1)
		if out.Ticket != 1 {
			t.Fatalf("a claim with assign_on_claim off answers ticket_version %d, want 1", out.Ticket)
		}

		// config.change refuses a setting that is not a boolean.
		var got api.ConfigGetOut
		lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		raw, _ := json.Marshal(got.Config)
		var cfg map[string]any
		_ = json.Unmarshal(raw, &cfg)
		cfg["assign_on_claim"] = "yes"
		if r := lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": cfg}); r.Status < 400 {
			t.Fatalf("config.change took assign_on_claim \"yes\": %d", r.Status)
		}
		w.Check(t)
	})
}

// TestAssignOnTakeover (R368): every way a live claim starts assigns
// through the same function. An agent's claim assigns no one when the
// config lists assignees among its human-only fields, while a person's
// still does; a person's takeover of that agent's live claim makes the
// person the assignee, and a takeover that finds no live claim (a plain
// claim) assigns its claimer, each reply's ticket_version the
// assignment's.
func TestAssignOnTakeover(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		a := w.Agent("impl-1", "host-1", "implementer")
		b := w.Agent("impl-2", "host-2", "implementer")
		humanOnly := func(on bool) {
			t.Helper()
			changeConfig(t, lead, func(c *workflow.Config) {
				c.HumanOnlyFields = []string{"priority"}
				if on {
					c.HumanOnlyFields = append(c.HumanOnlyFields, "assignees")
				}
			})
		}
		var out, held, dead api.ClaimOut

		humanOnly(true)
		key := newTicket(t, w, 1)
		take(a, key, nil).WantSuccess(t).JSON(t, &held)
		wantAssigned(t, lead, key, "", 1)
		key2 := newTicket(t, w, 2)
		take(lead, key2, nil).WantSuccess(t)
		wantAssigned(t, lead, key2, apitest.LeadHandle, 2)
		key3 := newTicket(t, w, 3)
		take(a, key3, body{"ttl_s": 300}).WantSuccess(t).JSON(t, &dead)
		wantAssigned(t, lead, key3, "", 1)

		// A person's takeover of the agent's live claim assigns the person.
		takeover(lead, key, body{"expected_claim_id": held.Claim, "expected_claim_version": 1}).WantSuccess(t).JSON(t, &out)
		wantAssigned(t, lead, key, apitest.LeadHandle, 2)
		if out.Ticket != 2 || out.Previous != held.Claim {
			t.Fatalf("the takeover's reply %+v; want ticket_version 2, the assignment's", out)
		}

		// A takeover that finds no live claim assigns its claimer.
		humanOnly(false)
		w.Clock.Advance(301 * time.Second)
		takeover(b, key3, body{"expected_claim_id": dead.Claim, "expected_claim_version": 1}).WantSuccess(t).JSON(t, &out)
		wantAssigned(t, lead, key3, "impl-2", 2)
		if out.Ticket != 2 || out.Previous != dead.Claim {
			t.Fatalf("the plain claim's reply %+v; want ticket_version 2 and previous %s", out, dead.Claim)
		}
		w.Check(t)
	})
}

func getTicket(t *testing.T, c *apitest.Client, key string) api.TicketView {
	t.Helper()
	var out api.TicketGetOut
	c.Call("ticket.get", apitest.P{"key": key}, nil).WantSuccess(t).JSON(t, &out)
	return out.Ticket
}

// wantAssigned fails unless the ticket's assignees and version are want's.
func wantAssigned(t *testing.T, c *apitest.Client, key, want string, version int64) {
	t.Helper()
	tk := getTicket(t, c, key)
	if strings.Join(tk.Assignees, ",") != want || tk.Version != version {
		t.Fatalf("%s is assigned %v at version %d; want [%s] at %d", key, tk.Assignees, tk.Version, want, version)
	}
}

// changeConfig changes workspace PA's config through config.change.
func changeConfig(t *testing.T, lead *apitest.Client, f func(*workflow.Config)) {
	t.Helper()
	var got api.ConfigGetOut
	lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
	f(&got.Config)
	lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
		WantSuccess(t)
}
