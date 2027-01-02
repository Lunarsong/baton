package needs_test

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// checkReads is what each read of a person's Check, known by of's words in
// its statement, looks its rows up by on SQLite, which keeps no statistics
// (by), and the step that reads rows it then throws away (never).
var checkReads = map[string]struct {
	of        string
	by, never *regexp.Regexp
}{
	// Each ticket's claims once, and the open decisions and waits once.
	"working": {"AS holder", regexp.MustCompile(`(?s)LIST SUBQUERY \d+\n.*SEARCH d USING INDEX decision_state_deadline`),
		regexp.MustCompile(`SEARCH n USING INDEX claim_ticket|SEARCH da USING INDEX decision_about_ticket`)},
	"hand-offs": {"e.type = 'handoff'", regexp.MustCompile(`SEARCH t USING INDEX ticket_state \(workspace_id=\? AND state=\?\)`), nil},
	// The approved tickets first, then each one's move in, waits and findings.
	"approved": {"AS agent", regexp.MustCompile(`(?s)SEARCH t USING INDEX ticket_state \(workspace_id=\? AND state=\?\).*SEARCH v USING INDEX sqlite_autoindex_event_1 \(workspace_id=\? AND seq=\?\).*SEARCH w USING INDEX wait_ticket_state \(workspace_id=\? AND ticket_id=\? AND state=\?\).*SEARCH f USING INDEX entry_ticket_type_state`),
		regexp.MustCompile(`SCAN (t|c|v|w|f|d|da|qn|s|m)\b`)},
	"claim flags": {"COALESCE(lc.end_reason, '')", regexp.MustCompile(`SEARCH t USING INDEX ticket_state \(workspace_id=\? AND state=\?\)`), nil},
	"stale":       {"SELECT t.id, t.number, t.state, a.handle, a.id FROM ticket", regexp.MustCompile(`(?s)SEARCH t USING INDEX ticket_state \(workspace_id=\? AND state=\?\).*SEARCH ta USING COVERING INDEX \w+ \(workspace_id=\? AND ticket_id=\? AND actor_id=\?\)`), nil},
	// The person's workspace grants first, then each one's few events.
	"workspaces made": {"FROM workspace_grant g CROSS JOIN event", regexp.MustCompile(`(?s)SEARCH g USING INDEX workspace_grant_giver \(giver=\?\).*SEARCH e USING INDEX event_object \(`), nil},
	"review":          {"FROM ticket_assignee x WHERE", regexp.MustCompile(`SEARCH t USING INDEX ticket_state \(workspace_id=\? AND state=\?\)`), nil},
}

// TestCheckReadsWhatItShows: the reads of a person's Check and Review visit
// the rows they answer with, not every ticket, claim or decision of the
// workspace. PostgreSQL's plans, which follow its statistics, are logged.
func TestCheckReadsWhatItShows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA)
		// An active ticket assigned to impl-1, which lead answers for, has
		// Check read the claim flags for its stale rows.
		var made api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cost"), "title": "Receipts",
			"summary": body{"goal": "The total is right."}, "assignees": []string{"impl-1"}}).WantStatus(t, http.StatusCreated).JSON(t, &made)
		w.move(w.lead, made.Ticket.Key, "ready", nil)
		w.impl.Call("claim.take", apitest.P{"key": made.Ticket.Key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		pr, now := &planReads{Queryer: w.Store().R}, w.Clock.NowMs()
		if err := needspkg.CheckReads(context.Background(), pr, lead, now); err != nil {
			t.Fatal(err)
		}
		if _, err := ticket.Review(context.Background(), pr, &core.Actor{ID: w.ActorID("impl-1"), Handle: "impl-1", Kind: core.KindAgent}, []int64{w.WS(apitest.PA)}, now); err != nil {
			t.Fatal(err)
		}
		trees := 0
		for _, s := range pr.stmts {
			// The projects and what is under them, read for the paused work.
			if strings.Contains(strings.Join(strings.Fields(s), " "), "parent_id FROM ticket WHERE workspace_id = ? AND (") {
				trees++
			}
			// working_unheld makes a person no Check row (BAT-D50 B).
			if strings.Contains(s, "k.code = '"+api.BehindUnheld+"'") {
				t.Errorf("Check reads the reason no row of it gives:\n%s", s)
			}
			for _, words := range []string{"d.context", "d.evidence", "d.search_text"} {
				if strings.Contains(s, "FROM event e") && strings.Contains(s, words) {
					t.Errorf("Check reads %s of every decision it looks at, which no row says:\n%s", words, s)
				}
			}
		}
		if trees != 1 {
			t.Errorf("Check walks the workspace's tickets %d times for its projects and what is under them; want once", trees)
		}
		for name, r := range checkReads {
			n := 0
			for i, s := range pr.stmts {
				if !strings.Contains(s, r.of) {
					continue
				}
				n++
				// No row of these is of a finished ticket, and most tickets are finished.
				if slices.Contains(pr.args[i], any("done")) {
					t.Errorf("the read of %s reads the finished tickets too:\n%s\n%v", name, s, pr.args[i])
				}
				plan := strings.Join(queryPlan(t, w.Store().R, engine, s, pr.args[i]), "\n")
				if engine != store.SQLite {
					t.Logf("%s: %s, plan of\n%s\n%s", engine, name, s, plan)
				} else if !r.by.MatchString(plan) || r.never != nil && r.never.MatchString(plan) {
					t.Errorf("the read of %s visits rows it does not answer with:\n%s\nits plan:\n%s", name, s, plan)
				}
			}
			if n == 0 {
				t.Errorf("no read of %s in %d statements", name, len(pr.stmts))
			}
		}
		// The flags of tickets named read those tickets, not every one in their states.
		// Three, for which SQLite would take the states' index were they named too.
		var ids []string
		for _, title := range []string{"Discounts", "Gift cards", "Refunds"} {
			var x api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cost"), "title": title,
				"summary": body{"goal": title + " are right."}}).WantStatus(t, http.StatusCreated).JSON(t, &x)
			var id string
			if err := w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?",
				w.WS(apitest.PA), numberOf(t, x.Ticket.Key)).Scan(&id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		one, named := &planReads{Queryer: w.Store().R}, 0
		if _, err := ticket.HeldOf(context.Background(), one, w.WS(apitest.PA), ids, now); err != nil {
			t.Fatal(err)
		}
		for i, s := range one.stmts {
			if !strings.Contains(s, "AS holder") {
				continue
			}
			named++
			plan := strings.Join(queryPlan(t, w.Store().R, engine, s, one.args[i]), "\n")
			if engine == store.SQLite && !strings.Contains(plan, "SEARCH t USING INDEX sqlite_autoindex_ticket_2 (workspace_id=? AND id=?)") {
				t.Errorf("the flags of tickets named do not find them by id:\n%s\nits plan:\n%s", s, plan)
			}
		}
		if named != 1 {
			t.Errorf("the flags of tickets named read their holders %d times; want once", named)
		}
	})
}
