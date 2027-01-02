package needs_test

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/digest"
	"baton/internal/entry"
	"baton/internal/identity"
	needspkg "baton/internal/needs"
	"baton/internal/notice"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// eventWalk is a plan step that reads a workspace's events by seq alone,
// every one of them, or the whole table.
var eventWalk = regexp.MustCompile(`^(SEARCH \w+ USING INDEX sqlite_autoindex_event_1 \(workspace_id=\?\)|SCAN (e|event)\b)`)

// TestCheckEventsByIndex (hotfix 46b): Check's reads of a workspace's
// events, the waits', decisions' and claims', find them by an index on
// their type on SQLite, which keeps no statistics, never by walking the
// workspace's every event by seq to skip a sort; on a real instance, whose
// events are nearly all within Check's 30 days, those walks were half of a
// person's needs.get. PostgreSQL's plans, which follow its statistics, are
// logged.
func TestCheckEventsByIndex(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		pr := &planReads{Queryer: w.Store().R}
		if err := needspkg.CheckReads(context.Background(), pr, lead, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		reads := map[string]int{}
		for i, s := range pr.stmts {
			if !strings.Contains(s, "FROM event e") {
				continue
			}
			for _, of := range []string{"wait", "decision", "claim"} {
				if strings.Contains(s, "JOIN "+of+" ") {
					reads[of]++
				}
			}
			plan := queryPlan(t, w.Store().R, engine, s, pr.args[i])
			if engine != store.SQLite {
				t.Logf("%s: plan of\n%s\n%s", engine, s, strings.Join(plan, "\n"))
				continue
			}
			for _, l := range plan {
				if eventWalk.MatchString(l) {
					t.Errorf("a Check read walks the workspace's events (%s):\n%s\nits plan:\n%s", l, s, strings.Join(plan, "\n"))
				}
			}
		}
		for _, of := range []string{"wait", "decision", "claim"} {
			if reads[of] == 0 {
				t.Errorf("Check read no events with their %s; the reads: %d", of, len(pr.stmts))
			}
		}
	})
}

// TestCheckSecurityEventsByCredential (review of hotfix 46b): identity's
// Check read of the refused pickups of the requests a person approved finds
// each request's security events in Check's window by
// security_event_credential on SQLite, which keeps no statistics, never by
// scanning security_event whole for each request the person approved.
// Check reads security_event twice, there and in secevent's refusals of
// the agents a person is responsible for, whose plan is logged with
// PostgreSQL's: it reads security_event first, since credential has no
// index on its connection.
func TestCheckSecurityEventsByCredential(t *testing.T) {
	byIndex := regexp.MustCompile(`(?m)^SEARCH s USING INDEX security_event_credential \(credential_id=\? AND last_at>\?\)`)
	scanned := regexp.MustCompile(`(?m)^SCAN s\b`)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		pr := &planReads{Queryer: w.Store().R}
		if err := needspkg.CheckReads(context.Background(), pr, lead, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		reads := map[string]int{}
		for i, s := range pr.stmts {
			var of string
			switch {
			case !strings.Contains(s, "security_event s"):
				continue
			case strings.Contains(s, "enrolment_request r"):
				of = "identity's refused pickups"
			case strings.Contains(s, "credential c"):
				of = "secevent's refusals"
			default:
				continue
			}
			reads[of]++
			plan := strings.Join(queryPlan(t, w.Store().R, engine, s, pr.args[i]), "\n")
			t.Logf("%s: %s, plan of\n%s\n%s", engine, of, s, plan)
			if engine == store.SQLite && of == "identity's refused pickups" && (!byIndex.MatchString(plan) || scanned.MatchString(plan)) {
				t.Errorf("%s do not find security events by security_event_credential:\n%s\nits plan:\n%s", of, s, plan)
			}
		}
		for _, of := range []string{"identity's refused pickups", "secevent's refusals"} {
			if reads[of] != 1 {
				t.Errorf("Check read %s %d times; want 1", of, reads[of])
			}
		}
	})
}

// workspaceWalk is a plan step that reads a workspace's entries by the
// workspace alone, its events by seq, or its every event of a type since a
// seq: rows of the whole workspace, read for one ticket's answer.
var workspaceWalk = regexp.MustCompile(`INDEX (sqlite_autoindex_event_1|entry_\w+) \(workspace_id=\?( AND seq>\?)?\)|INDEX event_type \(workspace_id=\? AND type=\? AND seq>\?\)`)

// TestNotMovedReadsByTicket (hotfix 46b): Check's Not moved reads, of the
// entries an agent worked on, the summaries it edited, the hand-offs and
// the claim flags, read a ticket's entries by the ticket, and whether a
// claim was held since the ticket entered its state by the claim's own
// events, on SQLite, which keeps no statistics. Walking the workspace's
// every entry, or its every event since the ticket entered its state, for
// each ticket was most of a person's Check on a real instance once the
// event reads were fixed. PostgreSQL's plans are logged.
func TestNotMovedReadsByTicket(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// An active ticket assigned to impl-1, which lead answers for, has
		// Check read the claim flags for its stale rows.
		var created api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("flags"), "title": "Worked on",
			"summary": body{"goal": "The total is right."}, "assignees": []string{"impl-1"}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		w.move(w.lead, created.Ticket.Key, "ready", nil)
		w.impl.Call("claim.take", apitest.P{"key": created.Ticket.Key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		pr := &planReads{Queryer: w.Store().R}
		if err := needspkg.CheckReads(context.Background(), pr, lead, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		reads := map[string]int{}
		for i, s := range pr.stmts {
			var of string
			switch {
			case strings.Contains(s, "x.author_kind = 'agent'") && strings.Contains(s, "CROSS JOIN summary m"):
				of = "worked entries and summary edits"
			case strings.Contains(s, "e.type = 'handoff'"):
				of = "hand-offs"
			case strings.Contains(s, "COALESCE(lc.end_reason, '')"):
				of = "claim flags"
			default:
				continue
			}
			reads[of]++
			plan := queryPlan(t, w.Store().R, engine, s, pr.args[i])
			if engine != store.SQLite {
				t.Logf("%s: plan of\n%s\n%s", engine, s, strings.Join(plan, "\n"))
				continue
			}
			for _, l := range plan {
				if workspaceWalk.MatchString(l) {
					t.Errorf("Not moved's read of %s walks the workspace (%s):\n%s\nits plan:\n%s", of, l, s, strings.Join(plan, "\n"))
				}
			}
		}
		for _, of := range []string{"worked entries and summary edits", "hand-offs", "claim flags"} {
			if reads[of] == 0 {
				t.Errorf("Check made no Not moved read of %s; the reads: %d", of, len(pr.stmts))
			}
		}
	})
}

// TestNotifyDigestEventsByType (hotfix 46b): notification.list's read of a
// workspace's events of its six kinds, and the digest's read of the claims
// taken over or broken in its window, find them by event_type on SQLite,
// which keeps no statistics, never by walking the workspace's events by
// seq to skip a sort; a month of a real workspace's events, or a first
// digest's every one, was walked for each. PostgreSQL's plans are logged.
func TestNotifyDigestEventsByType(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx := core.WithClock(context.Background(), w.Clock.Fake)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		pr := &planReads{Queryer: w.Store().R}
		if err := needspkg.NotifyReads(ctx, pr, lead, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		if _, err := digest.Read(ctx, pr, identity.SessionRef{SessionID: w.impl.SessionID, ActorID: w.ActorID("impl-1")}, nil, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		reads := map[string]int{}
		for i, s := range pr.stmts {
			var of string
			switch {
			case strings.Contains(s, "FROM event") && strings.Contains(s, "ticket_ids, payload"):
				of = "notification.list"
			case strings.Contains(s, "FROM event") && strings.Contains(s, "AND seq <= ?"):
				of = "digest"
			default:
				continue
			}
			reads[of]++
			plan := queryPlan(t, w.Store().R, engine, s, pr.args[i])
			if engine != store.SQLite {
				t.Logf("%s: plan of\n%s\n%s", engine, s, strings.Join(plan, "\n"))
				continue
			}
			if len(plan) == 0 || !strings.HasPrefix(plan[0], "SEARCH event USING INDEX event_type ") {
				t.Errorf("%s's event read does not find its events by type:\n%s\nits plan:\n%s", of, s, strings.Join(plan, "\n"))
			}
		}
		for _, of := range []string{"notification.list", "digest"} {
			if reads[of] == 0 {
				t.Errorf("%s read no events; the reads: %d", of, len(pr.stmts))
			}
		}
	})
}

// TestDashboardReadsNoWorkspaceWhole: the Dashboard's reads that a person
// owes little to, on SQLite, which keeps no statistics, start from what is
// few: coordinators' acts from the events they marked, replies from the
// tickets the person filed and those tickets' entries of the days read,
// their questions from the person's own, a hand-off from its ticket's
// hand-offs, a request's open waits from the waits, a holder's newest entry
// from the ticket's newest, the decisions that ask
// something of someone from those alone, the claims stopped for idleness
// and the refusals from theirs, a stranded ticket from the active tickets,
// and what waits and decisions came to from their events of the days read.
// Each walked the workspace's every entry, event of a type, decision, claim
// or ticket, and together they were most of a person's needs.get on a real
// instance. PostgreSQL's plans follow its statistics and are logged; it
// takes each partial index too, once a whole table's walk is ruled out.
func TestDashboardReadsNoWorkspaceWhole(t *testing.T) {
	since := regexp.MustCompile(`SEARCH e USING INDEX event_type \(workspace_id=\? AND type=\? AND seq>\?\)`)
	want := map[string]*regexp.Regexp{
		"acts":                regexp.MustCompile(`SEARCH e USING INDEX event_as_coordinator \(workspace_id=\? AND seq>\?\)`),
		"replies":             regexp.MustCompile(`(?s)SEARCH t USING INDEX ticket_created_by \(created_by=\? AND workspace_id=\?\).*SEARCH x USING INDEX entry_ticket_seq \(workspace_id=\? AND ticket_id=\? AND created_seq>\?\).*SEARCH e USING INDEX entry_ticket_seq \(workspace_id=\? AND ticket_id=\? AND created_seq=\?\)`),
		"asked":               regexp.MustCompile(`SEARCH e USING INDEX entry_question_author \(author_id=\?`),
		"hand-offs":           regexp.MustCompile(`SEARCH e USING INDEX entry_ticket_type_state \(workspace_id=\? AND ticket_id=\? AND type=\?\)`),
		"open waits":          regexp.MustCompile(`SEARCH w USING INDEX wait_target_state \(workspace_id=\? AND kind=\? AND target=\? AND state=\?\)`),
		"tickets' own":        regexp.MustCompile(`(?s)SEARCH t USING INDEX ticket_state .*SEARCH c USING INDEX claim_ticket \(workspace_id=\? AND ticket_id=\?\).*SEARCH e USING INDEX entry_ticket_seq \(workspace_id=\? AND ticket_id=\? AND created_seq=\?\)`),
		"pending decisions":   regexp.MustCompile(`SEARCH d USING INDEX decision_pending \(workspace_id=\?\)`),
		"idle stops":          regexp.MustCompile(`SEARCH c USING INDEX claim_idle_stop \(workspace_id=\? AND idle_stop=\? AND idle_stopped_at>\?\)`),
		"refusals":            regexp.MustCompile(`SEARCH s USING INDEX security_event_refused \(last_at>\?\)`),
		"stranded":            regexp.MustCompile(`(?s)SEARCH t USING INDEX ticket_state .*SEARCH r USING INDEX claim_ticket .*SEARCH e USING INDEX event_object \(workspace_id=\? AND object_id=\?\)`),
		"waits' ends":         since,
		"decisions' events":   since,
		"approvals by review": since,
	}
	partial := map[string]string{"acts": "event_as_coordinator", "asked": "entry_question_author", "pending decisions": "decision_pending",
		"idle stops": "claim_idle_stop", "refusals": "security_event_refused"}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx, ws := context.Background(), w.WS(apitest.PA)
		lead := &core.Actor{ID: w.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
		pr := &planReads{Queryer: w.Store().R}
		if err := needspkg.CheckReads(ctx, pr, lead, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		c, searched := counted{Queryer: w.Store().R, n: map[string]int{}}, 0
		if err := needspkg.CheckReads(ctx, c, lead, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		for s, n := range c.n {
			if strings.Contains(s, "RECURSIVE b (pos, step)") {
				searched += n
			}
		}
		spaces := 0
		if err := w.Store().R.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE actor_id = ?", lead.ID).Scan(&spaces); err != nil {
			t.Fatal(err)
		}
		if searched != spaces {
			t.Errorf("Check looks %d times for where its days start in %d workspaces; want once in each", searched, spaces)
		}
		if _, err := needspkg.FinishedReads(ctx, pr, lead, w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		me := api.Party{Kind: "actor", Actor: lead.ID, Handle: lead.Handle, Human: true, Workspaces: []int64{ws}}
		if _, err := decision.AskedOf(ctx, pr, me); err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Asked(ctx, pr, me, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := wait.OpenOn(ctx, pr, ws, wait.KindDecision, "d_none"); err != nil {
			t.Fatal(err)
		}
		reads := map[string]int{}
		for i, s := range pr.stmts {
			var of string
			switch {
			case strings.Contains(s, `e.payload LIKE '%"as_coordinator"`):
				of = "acts"
			case strings.Contains(s, "FROM decision d") && strings.Contains(s, "d.ratification = 'pending'"):
				of = "pending decisions"
			case strings.Contains(s, "c.idle_stop = ?"):
				of = "idle stops"
			case strings.Contains(s, "FROM security_event s\n\t\tJOIN credential c"):
				of = "refusals"
			case strings.Contains(s, "COALESCE(r.end_reason, '')"):
				of = "stranded"
			case strings.Contains(s, "JOIN wait x") && strings.Contains(s, "JOIN ticket_assignee a"):
				of = "waits' ends"
			case strings.Contains(s, "JOIN wait x") && strings.Contains(s, "x.kind = ?"):
				of = "approvals by review"
			case strings.Contains(s, "FROM event e") && strings.Contains(s, "JOIN decision d"):
				of = "decisions' events"
			case strings.Contains(s, "FROM top CROSS JOIN entry e"):
				of = "replies"
			case strings.Contains(s, "e.closed_by <> e.author_id"):
				of = "asked"
			case strings.Contains(s, "e.type = 'handoff'"):
				of = "hand-offs"
			case strings.Contains(s, "AND w.target = ? AND w.state = 'open'"):
				of = "open waits"
			case strings.Contains(s, "AS holder"):
				of = "tickets' own"
			default:
				continue
			}
			reads[of]++
			plan := strings.Join(queryPlan(t, w.Store().R, engine, s, pr.args[i]), "\n")
			if engine != store.SQLite {
				t.Logf("%s: %s, plan of\n%s\n%s", engine, of, s, plan)
				if index := partial[of]; index != "" {
					if plan := indexedPlan(t, w.Store(), engine, s, pr.args[i]); !strings.Contains(plan, index) {
						t.Errorf("%s: the read of %s cannot take %s:\n%s\nits plan:\n%s", engine, of, index, s, plan)
					}
				}
				continue
			}
			if !want[of].MatchString(plan) {
				t.Errorf("the read of %s does not start from what is few:\n%s\nits plan:\n%s", of, s, plan)
			}
		}
		for of := range want {
			if reads[of] == 0 {
				t.Errorf("no read of %s; the reads: %d", of, len(pr.stmts))
			}
		}
	})
}

// TestAgentReadsByIndex (BAT-293): when an asker last wrote on a ticket
// where someone answered them is read by entry_ticket_author, its first
// row, never from the ticket's every entry, which is a third of an agent's
// needs.get where its tickets have hundreds; whether the session that asked
// marked the answer itself, by event_object; and the workspaces of the
// notices, asked with every reply to an agent, by its session's claims and
// claim_parked, never from every claim. The first and the last hold on
// PostgreSQL once a whole table's walk is ruled out. On SQLite a lost ticket's last word of
// its agent is found by entry_ticket_author too.
func TestAgentReadsByIndex(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		ctx := context.Background()
		key := w.ticket(apitest.PA, "Refund rows")
		asked := w.ask(w.impl, key, "coord-1")
		w.coord.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("answer"), "type": "answer", "body": "The receipt's.",
			"fields": body{"target": asked}}).WantStatus(t, http.StatusCreated)
		impl := api.Party{Kind: "actor", Actor: w.ActorID("impl-1"), Handle: "impl-1", Workspaces: []int64{w.WS(apitest.PA)}}
		pr := &planReads{Queryer: w.Store().R}
		var unnamed api.EntryAppendOut
		if rows, err := entry.Asked(ctx, pr, impl, 0); err != nil || len(rows) != 1 {
			t.Fatalf("the asker's rows: %d, %v; want its answered question", len(rows), err)
		}
		if _, err := ticket.Lost(ctx, pr, impl.Actor, nil, "", w.Clock.NowMs()); err != nil {
			t.Fatal(err)
		}
		session := w.impl.SessionID
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("ask"), "type": "question", "body": "And the date?"}).
			WantStatus(t, http.StatusCreated).JSON(t, &unnamed)
		w.impl.SecondSession(t, "implementer").Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("answer"), "type": "answer",
			"body": "The sale's.", "fields": body{"target": unnamed.Entry.ID}}).WantStatus(t, http.StatusCreated)
		impl.Session = session
		if rows, err := entry.Asked(ctx, pr, impl, 0); err != nil || len(rows) != 2 {
			t.Fatalf("the asking session's rows: %d, %v; want both its answered questions", len(rows), err)
		}
		if _, err := notice.For(ctx, pr, identity.SessionRef{SessionID: session, ActorID: impl.Actor}, 1000); err != nil {
			t.Fatal(err)
		}
		want := map[string]*regexp.Regexp{
			"asker":               regexp.MustCompile(`(?s)CORRELATED SCALAR SUBQUERY .*SEARCH e USING INDEX entry_ticket_author \(workspace_id=\? AND ticket_id=\? AND author_id=\?\)`),
			"session's own mark":  regexp.MustCompile(`SEARCH v USING INDEX event_object \(workspace_id=\? AND object_id=\?\)`),
			"lost":                regexp.MustCompile(`SEARCH n USING COVERING INDEX entry_ticket_author \(workspace_id=\? AND ticket_id=\? AND author_id=\?\)`),
			"notices' workspaces": regexp.MustCompile(`(?s)SEARCH c USING COVERING INDEX claim_session_state \(workspace_id=\? AND session_id=\?\).*SEARCH c USING COVERING INDEX claim_parked \(actor_id=\? AND workspace_id=\?\)`),
		}
		index := map[string]string{"asker": "entry_ticket_author", "notices' workspaces": "claim_parked"}
		reads := map[string]int{}
		for i, s := range pr.stmts {
			var of string
			switch {
			case strings.Contains(s, "e.author_id = ? AND e.state <> ?"):
				of = "asker"
			case strings.Contains(s, "v.actor_session_id IN (e.author_session_id, ?)"):
				of = "session's own mark"
			case strings.Contains(s, "FROM entry n") && strings.Contains(s, "n.author_id = c.actor_id"):
				of = "lost"
			case strings.Contains(s, "c.end_reason = 'parked'"):
				of = "notices' workspaces"
			default:
				continue
			}
			reads[of]++
			if engine != store.SQLite {
				plan := indexedPlan(t, w.Store(), engine, s, pr.args[i])
				t.Logf("%s: %s, plan of\n%s\n%s", engine, of, s, plan)
				if !strings.Contains(plan, index[of]) {
					t.Errorf("%s: the read of %s cannot take %s:\n%s\nits plan:\n%s", engine, of, index[of], s, plan)
				}
				continue
			}
			plan := strings.Join(queryPlan(t, w.Store().R, engine, s, pr.args[i]), "\n")
			if !want[of].MatchString(plan) || of == "asker" && strings.Contains(plan, "TEMP B-TREE") {
				t.Errorf("the read of %s does not start from what is few:\n%s\nits plan:\n%s", of, s, plan)
			}
		}
		for of := range want {
			if reads[of] == 0 {
				t.Errorf("no read of %s; the reads: %d", of, len(pr.stmts))
			}
		}
	})
}

// indexedPlan is PostgreSQL's plan of stmt where a walk of a whole table is
// ruled out, as its size rules it out in a real workspace: a partial index
// shows in it only when the statement holds the index's own words.
func indexedPlan(t *testing.T, st *store.Store, engine store.Engine, stmt string, args []any) string {
	t.Helper()
	tx, err := st.W.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(context.Background(), "SET LOCAL enable_seqscan = off"); err != nil {
		t.Fatal(err)
	}
	return strings.Join(queryPlan(t, tx, engine, stmt, args), "\n")
}
