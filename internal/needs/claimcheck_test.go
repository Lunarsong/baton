package needs_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestCheckClaimRows (R226): Check carries an agent's claims to the person
// its connection answers to, lead: pat's takeover of its claim by force
// (lead's own is not lead's to check), a session that ended holding a
// ticket in an active state that nobody holds since, a claim that lapsed
// on one (R230; a claim stopped at the idle limit included, never one
// stopped at 8 hours nor one claimed again since),
// a claim stopped at 8
// hours, and an active ticket assigned to it that nobody holds, unchanged
// for the workspace's stale_active_s (24 hours, then 2 days once the
// workspace says so; R230). The tickets whose only assignee is the agent
// their claims made so (R367) have no stale row: the claims' rows say it
// (R368). Each row names the agent and the ticket and carries what the
// web words its why from. pat, who answers for no agent, has none, and
// read_marker.set takes each row's id. Guards check_claims and
// check_stale_claimed.
func TestCheckClaimRows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl2 := w.Agent("impl-2", "box-b", "implementer")
		// PA's stored config has no edge from in-progress back to ready, as
		// a workspace made before the seed had one.
		editConfig(t, w, func(cfg *workflow.Config) {
			cfg.Workflow.Transitions = slices.DeleteFunc(cfg.Workflow.Transitions, func(e workflow.Transition) bool {
				return e.To == "ready" && slices.Equal(e.From, []string{"in-progress"})
			})
		})
		claimOn := func(c *apitest.Client, key string, b body) api.ClaimOut {
			t.Helper()
			var out api.ClaimOut
			c.Call("claim.take", apitest.P{"key": key}, b).WantSuccess(t).JSON(t, &out)
			return out
		}
		inProgress := func(c *apitest.Client, key string) api.ClaimOut {
			t.Helper()
			w.move(w.lead, key, "ready", nil)
			return claimOn(c, key, body{"move_to": "in-progress", "expected_version": 2})
		}

		forced, own := w.ticket(apitest.PA, "Taken by force"), w.ticket(apitest.PA, "Taken by its person")
		held := claimOn(w.impl, forced, body{})
		w.pat.Call("claim.takeover", apitest.P{"key": forced}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"force": true, "reason": "Needed for the release."}).WantSuccess(t)
		held = claimOn(w.impl, own, body{})
		w.lead.Call("claim.takeover", apitest.P{"key": own}, body{"expected_claim_id": held.Claim, "expected_claim_version": 1,
			"force": true, "reason": "Mine now."}).WantSuccess(t)

		stranded := w.ticket(apitest.PA, "Stranded")
		inProgress(impl2, stranded)
		impl2.Call("session.end", apitest.P{"id": impl2.SessionID}, body{"abandon": true}).WantSuccess(t)

		stopped := w.ticket(apitest.PA, "Stopped")
		held = inProgress(w.impl, stopped)
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE claim SET idle_stop = 'no_change', idle_stopped_at = ? WHERE id = ?`,
			w.Clock.NowMs(), held.Claim); err != nil {
			t.Fatal(err)
		}

		// impl-1's claims lapse and the reaper ends them (R230): the
		// lapsed tickets are stranded; the stopped one's lapse makes no
		// second row, and coord-1 claims the picked-up one again.
		lapsed, pickedUp, quiet := w.ticket(apitest.PA, "Lapsed"), w.ticket(apitest.PA, "Picked up"), w.ticket(apitest.PA, "Quiet")
		inProgress(w.impl, lapsed)
		inProgress(w.impl, pickedUp)
		idle := inProgress(w.impl, quiet)
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE claim SET idle_stop = 'no_progress', idle_stopped_at = ? WHERE id = ?`,
			w.Clock.NowMs(), idle.Claim); err != nil {
			t.Fatal(err)
		}
		w.Advance(20 * time.Minute)
		w.RunJob(t, "claim.reap")
		claimOn(w.coord, pickedUp, body{})

		var created api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("stale"), "title": "Left alone",
			"summary": body{"goal": "The total is right."}, "assignees": []string{"impl-1"}}).WantStatus(t, http.StatusCreated).JSON(t, &created)
		stale := created.Ticket.Key
		inProgress(w.impl, stale)
		w.Advance(23 * time.Hour)
		bySource := func(c *apitest.Client) map[string][]api.CheckRow {
			t.Helper()
			out := map[string][]api.CheckRow{}
			for _, r := range section(t, needs(t, c, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
				out[r.Source] = append(out[r.Source], r)
			}
			return out
		}
		if rows := bySource(w.lead)[api.CheckStale]; len(rows) != 0 {
			t.Fatalf("a stale row before the workspace's stale_active_s, 24 hours: %+v", rows)
		}
		w.Advance(2 * time.Hour)

		got := bySource(w.lead)
		one := func(source string) api.CheckRow {
			t.Helper()
			if len(got[source]) != 1 {
				t.Fatalf("lead's %s rows: %+v, want one (all: %+v)", source, got[source], got)
			}
			return got[source][0]
		}
		if r := one(api.CheckClaimForced); r.Ticket != forced || r.Actor != "impl-1" || r.By != "pat" || r.Reason != "Needed for the release." ||
			r.Workspace != apitest.PA || r.Read != "ticket.get" || r.What != "pat took over "+forced+" from impl-1 while it was still renewing" {
			t.Errorf("the forced takeover: %+v", r)
		}
		strandedOn := map[string]api.CheckRow{}
		for _, r := range got[api.CheckClaimStranded] {
			strandedOn[r.Ticket] = r
		}
		// In a stored config with no edge back to ready, a lapsed ticket
		// stays where it was, the config is unchanged, and its person is
		// asked to look at it (BAT-239); the stopped one has its own row.
		if len(got[api.CheckClaimStranded]) != 3 || strandedOn[stranded].Code != "abandoned" || strandedOn[lapsed].Code != "lease" || strandedOn[quiet].Code != "lease" {
			t.Fatalf("lead's claim_stranded rows: %+v, want those of %s, %s and %s", got[api.CheckClaimStranded], stranded, lapsed, quiet)
		}
		if st := w.state(lapsed); st != "in-progress" {
			t.Errorf("the lapsed ticket, with no edge back, is in %s, want in-progress", st)
		}
		var lg api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": lapsed}, nil).WantStatus(t, http.StatusOK).JSON(t, &lg)
		for _, n := range lg.NextTransitions {
			if n.To == "ready" {
				t.Errorf("the stored config gained a move back to ready: %+v", lg.NextTransitions)
			}
		}
		if r := strandedOn[stranded]; r.Actor != "impl-2" || r.State != "in-progress" || r.Code != "abandoned" ||
			r.What != "impl-2 ended its session still holding "+stranded+", and nobody is working on it" {
			t.Errorf("the stranded ticket: %+v", r)
		}
		if r := one(api.CheckClaimStopped); r.Ticket != stopped || r.Actor != "impl-1" || r.Code != "no_change" || r.ID != "k"+held.Claim {
			t.Errorf("the stopped claim: %+v", r)
		}
		// Its span is a field too, so the web never reads it from the words
		// (R233); the words say it as the web does.
		if r := one(api.CheckStale); r.Ticket != stale || r.Actor != "impl-1" || r.State != "in-progress" || r.SpanS != 86400 ||
			r.What != stale+" has not changed in 1 day, and nobody is working on it" {
			t.Errorf("the stale ticket: %+v", r)
		}

		// The workspace's stale_active_s moves the row, as it moves the
		// board's stale badge: 2 days.
		editConfig(t, w, func(cfg *workflow.Config) {
			if cfg.Timings == nil {
				cfg.Timings = &workflow.Timings{}
			}
			cfg.Timings.StaleActiveS = 2 * 86400
		})
		if rows := bySource(w.lead)[api.CheckStale]; len(rows) != 0 {
			t.Errorf("a stale row 25 hours on, at 2 days: %+v", rows)
		}
		w.Advance(24 * time.Hour)
		if rows := bySource(w.lead)[api.CheckStale]; len(rows) != 1 || rows[0].SpanS != 2*86400 || rows[0].What != stale+" has not changed in 2 days, and nobody is working on it" {
			t.Errorf("the stale row 49 hours on, at 2 days: %+v", rows)
		}
		for _, source := range []string{api.CheckClaimForced, api.CheckClaimStranded, api.CheckClaimStopped, api.CheckStale} {
			if rows := bySource(w.pat)[source]; len(rows) != 0 {
				t.Errorf("pat, who answers for no agent, has %s rows: %+v", source, rows)
			}
			r := got[source][0]
			w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": r.At, "id": r.ID}).WantStatus(t, http.StatusOK)
		}
	})
}

// TestStaleRowFieldNamedClaim (R370): a person's assignment that also sets
// a ticket field named claim to some words is a person's choice, not a
// claim's, so the agent it assigned keeps its stale row. claimAssigned
// reads the assigning event's own claim, never words in its fields.
func TestStaleRowFieldNamedClaim(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		editConfig(t, w, func(cfg *workflow.Config) {
			cfg.Fields["claim"] = workflow.Field{Type: workflow.FieldText, Max: 200}
		})
		key := w.ticket(apitest.PA, "Assigned beside a field named claim")
		w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": 1, "assignees": []string{"impl-1"},
			"fields": body{"claim": "Taken from the old board"}}).WantSuccess(t)
		w.move(w.lead, key, "ready", nil)
		w.impl.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 3}).WantSuccess(t)
		w.Advance(25 * time.Hour)
		var rows []api.CheckRow
		for _, r := range section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
			if r.Source == api.CheckStale {
				rows = append(rows, r)
			}
		}
		if len(rows) != 1 || rows[0].Ticket != key || rows[0].Actor != "impl-1" {
			t.Fatalf("lead's stale rows: %+v, want one for %s, impl-1's", rows, key)
		}
	})
}

// TestStaleRowOfEachActiveState: a ticket left alone in any of its
// workflow's active states makes one stale row, naming the first by handle
// of its assignees whose agent the person still answers for; one in no
// active state makes none.
func TestStaleRowOfEachActiveState(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("docs-1", "box-d", "implementer")
		w.Agent("able-1", "box-e", "implementer")
		w.exec("UPDATE connection SET revoked_at = 1 WHERE agent_id = ?", w.ActorID("able-1"))
		editConfig(t, w, func(cfg *workflow.Config) {
			cfg.Workflow.States = append(cfg.Workflow.States, workflow.State{Name: "in-test", Category: workflow.CategoryActive})
			cfg.Workflow.Transitions = append(cfg.Workflow.Transitions, workflow.Transition{From: []string{"in-progress"}, To: "in-test"},
				workflow.Transition{From: []string{"in-test"}, To: "in-review"})
		})
		want := map[string]string{}
		for _, state := range []string{"in-progress", "in-test", "in-review", "ready"} {
			key := w.ticket(apitest.PA, "Left alone, "+state)
			w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": 1, "assignees": []string{"impl-1", "docs-1", "able-1"}}).WantSuccess(t)
			w.exec("UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?", state, w.WS(apitest.PA), numberOf(t, key))
			if state == "in-progress" || state == "in-test" {
				want[key] = "docs-1 " + state
			}
		}
		w.Advance(25 * time.Hour)
		got := map[string]string{}
		check := func(group string) []api.CheckRow {
			t.Helper()
			q := url.Values{"section": {api.SectionCheck}}
			if group != "" {
				q.Set("group", group)
			}
			return section(t, needs(t, w.lead, q), api.SectionCheck).Checks
		}
		for _, r := range check("") {
			if r.Source == api.CheckStale {
				for _, m := range check(r.Group) {
					got[m.Ticket] = m.Actor + " " + m.State
				}
			}
		}
		if !maps.Equal(got, want) {
			t.Fatalf("lead's stale rows: %v, want %v", got, want)
		}
	})
}

// state is a ticket's state, read by lead.
func (w *world) state(key string) string {
	w.t.Helper()
	var g api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &g)
	return g.Ticket.State
}

// TestLapseReleases (BAT-247, BAT-D50 B, BAT-D121): in a new workspace,
// whose Basic seed has the edge from in-progress back to ready, a claim
// that lapsed is a release once its ticket was quiet for 4 hours. The reaper,
// as the system, moves its ticket back to ready, keeping its assignee,
// with a note that says how long the agent worked; its agent reads the
// claim.expired addressed to it, saying where the ticket is and what to
// do; and its person gets no Check row. A ticket waiting on a person's
// question is not stranded: it stays, and only the question's own row
// stands. A session's end or expiry makes a stranded row after those hours, except
// under a wait, and moves nothing: the reaper finds an expired session's
// claim revoked, not lapsed. The person who filed the ticket is not told of a lapse:
// its note makes no FYI row, though another note of the system's does.
// Guards lapse_moves and lapse_waits.
func TestLapseReleases(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl2, impl3 := w.Agent("impl-2", "box-b", "implementer"), w.Agent("impl-3", "box-c", "implementer")
		inProgress := func(c *apitest.Client, key string) {
			t.Helper()
			w.move(w.lead, key, "ready", nil)
			c.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		}
		asked := func(c *apitest.Client, key string) {
			t.Helper()
			var q api.EntryAppendOut
			c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("question"), "type": "question", "body": "Which total is right?",
				"fields": body{"addressee": "lead"}}).WantStatus(t, http.StatusCreated).JSON(t, &q)
			c.Call("wait.add", apitest.P{"key": key}, body{"idempotency_key": w.key("wait"), "kind": "question", "target": q.Entry.ID}).
				WantStatus(t, http.StatusCreated)
		}
		start := headSeq(t, w, apitest.PA)
		back, waiting := w.ticket(apitest.PA, "Worked, then left"), w.ticket(apitest.PA, "Asked the lead")
		inProgress(w.impl, back)
		inProgress(w.impl, waiting)
		asked(w.impl, waiting)
		for range 4 {
			w.Advance(10 * time.Minute)
			w.impl.Call("claim.renew", nil, body{"tickets": []string{back, waiting}}).WantSuccess(t)
		}
		// impl-2 asks too, then its session ends: its ticket waits on the
		// lead, so it is not stranded either.
		parked, ended := w.ticket(apitest.PA, "Ended while asking"), w.ticket(apitest.PA, "Expired mid-work")
		inProgress(impl2, parked)
		asked(impl2, parked)
		// impl-3's session expires a minute after it takes its ticket,
		// within its claim's lease.
		inProgress(impl3, ended)
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE session SET expires_at = ? WHERE id = ?`,
			w.Clock.NowMs()+60_000, impl3.SessionID); err != nil {
			t.Fatal(err)
		}
		impl2.Call("session.end", apitest.P{"id": impl2.SessionID}, body{"abandon": true}).WantSuccess(t)
		// For the workspace's 4 hours each is only quiet: nothing moves, and
		// the lead's Check has no stranded row (BAT-D121, BAT-238). The
		// lead passes it meanwhile, which hides none that comes later.
		w.Advance(20 * time.Minute)
		w.RunJob(t, "claim.reap")
		if st := w.state(back); st != "in-progress" {
			t.Errorf("the ticket is in %s as its claim lapses, want in-progress", st)
		}
		for _, r := range section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
			t.Errorf("lead's Check has a row while the tickets are only quiet: %+v", r)
		}
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": w.Clock.NowMs(), "id": "e0.0"}).WantSuccess(t)
		w.Advance(4*time.Hour - 2*time.Minute)
		w.RunJob(t, "claim.reap")

		if st := w.state(back); st != "ready" {
			t.Errorf("the lapsed ticket is in %s, want ready", st)
		}
		var g api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": back}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		if len(g.Ticket.Assignees) != 1 || g.Ticket.Assignees[0] != "impl-1" {
			t.Errorf("the lapsed ticket's assignees: %+v, want impl-1 kept", g.Ticket.Assignees)
		}
		var by, kind, note string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT e.author_id, e.author_kind, e.body FROM entry e
			JOIN ticket t ON t.id = e.ticket_id WHERE t.title = ? AND e.type = 'note'`, "Worked, then left").Scan(&by, &kind, &note); err != nil {
			t.Fatalf("the lapse's note: %v", err)
		}
		if by != "system" || kind != "system" || note != "Claim lapsed after 40 minutes of work, then quiet for 4 h 3 min; back in Ready." {
			t.Errorf("the lapse's note: %s (%s): %q", by, kind, note)
		}
		var mover string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT e.actor_id FROM event e JOIN ticket t ON t.id = e.object_id
			WHERE t.title = ? AND e.type = 'ticket.transitioned' AND e.seq > ? ORDER BY e.seq DESC LIMIT 1`, "Worked, then left", start).Scan(&mover); err != nil {
			t.Fatalf("the lapse's move: %v", err)
		}
		if mover != "system" {
			t.Errorf("the lapse's move was made by %s, want system", mover)
		}
		for _, k := range []string{waiting, parked} {
			if st := w.state(k); st != "in-progress" {
				t.Errorf("%s, waiting on the lead's answer, is in %s, want in-progress", k, st)
			}
		}
		if st := w.state(ended); st != "in-progress" {
			t.Errorf("%s, whose session expired, is in %s, want in-progress", ended, st)
		}

		// impl-1 hears both lapses, each saying what to do.
		var page api.EventReadOut
		w.impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {fmt.Sprint(start)}, "addressed_to": {"me"},
			"limit": {"500"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		whys := map[string]bool{}
		for _, e := range page.Events {
			if e.Type == "claim.expired" {
				whys[e.Why] = true
			}
		}
		for w := range whys {
			if strings.HasPrefix(w, back+": you lost it: back in ready, quiet since ") {
				whys[back] = true
			}
		}
		for _, want := range []string{
			back,
			"your claim on " + waiting + " lapsed: claim it again if you are still on it, or leave it",
		} {
			if !whys[want] {
				t.Errorf("impl-1's addressed_to=me lacks %q: %v", want, whys)
			}
		}

		var stranded []string
		for _, r := range section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks {
			if r.Source == api.CheckClaimStranded {
				stranded = append(stranded, r.Ticket)
			}
		}
		if !slices.Equal(stranded, []string{ended}) {
			t.Errorf("lead's Check has stranded rows for %v, want %s's alone", stranded, ended)
		}

		// The lead filed the lapsed ticket, and hears nothing of it; a note
		// of the system's other than a lapse's still makes a row.
		noted := w.ticket(apitest.PA, "Noted by the system")
		var wsID int64
		var tid string
		if err := w.Store().R.QueryRowContext(context.Background(), `SELECT workspace_id, id FROM ticket WHERE title = ?`, "Noted by the system").
			Scan(&wsID, &tid); err != nil {
			t.Fatal(err)
		}
		now := w.Clock.NowMs()
		if _, err := w.Store().W.ExecContext(context.Background(), `INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, evidence,
			state, created_seq, author_id, author_kind, author_session_id, author_connection_id, version, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, 'note', ?, '{}', '[]', 'current', ?, 'system', 'system', '', '', 1, ?, 'system', ?, 'system')`,
			"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Z", wsID, tid, "Merged from PA-9.", start+1000, now, now); err != nil {
			t.Fatal(err)
		}
		fyi := map[string]api.CheckRow{}
		for _, r := range section(t, needs(t, w.lead, url.Values{"section": {api.SectionFYI}}), api.SectionFYI).Checks {
			if r.Source == api.CheckReply {
				fyi[r.Ticket] = r
			}
		}
		if r, ok := fyi[back]; ok {
			t.Errorf("lead's FYI has a row for the lapse: %+v", r)
		}
		if r, ok := fyi[noted]; !ok || r.Actor != "" || r.What != "Merged from PA-9." {
			t.Errorf("lead's FYI row for the system's other note: %+v (found %v)", r, ok)
		}
	})
}

// TestLapseMovesByItsAgentsEdge (BAT-247): a lapse moves the ticket back
// to ready only by an edge the claim's agent may take itself, its acting
// role among the edge's allowed_roles, and only when the edge's rules let
// the move through; otherwise the ticket stays where it is, with no note,
// and the agent's claim.expired says only that the claim lapsed.
func TestLapseMovesByItsAgentsEdge(t *testing.T) {
	for _, c := range []struct {
		name   string
		guards workflow.Guards
		moved  bool
	}{
		{"a role the agent lacks", workflow.Guards{AllowedRoles: []string{"reviewer"}}, false},
		{"the agent's own role", workflow.Guards{AllowedRoles: []string{"reviewer", "implementer"}}, true},
		{"a reason the system cannot give", workflow.Guards{RequiresReason: true}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
				w := newWorld(t, engine)
				editConfig(t, w, func(cfg *workflow.Config) {
					for i, e := range cfg.Workflow.Transitions {
						if e.To == "ready" && slices.Contains(e.From, "in-progress") {
							cfg.Workflow.Transitions[i].Guards = c.guards
						}
					}
				})
				start := headSeq(t, w, apitest.PA)
				key := w.ticket(apitest.PA, "Worked, then left")
				w.move(w.lead, key, "ready", nil)
				w.impl.Call("claim.take", apitest.P{"key": key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
				w.Advance(40 * time.Minute)
				w.RunJob(t, "claim.reap")
				w.Advance(4 * time.Hour)
				w.RunJob(t, "claim.reap")

				want, why := "in-progress", key+": quiet since 9 Oct 09:15 UTC, stays in in-progress, a person is asked to look at it. Take it: baton call claim.take key="+key
				if c.moved {
					want, why = "ready", key+": you lost it: back in ready, quiet since 9 Oct 09:15 UTC. Take it: "+api.TakeCommand(key, "in-progress", 5)
				}
				if st := w.state(key); st != want {
					t.Errorf("the lapsed ticket is in %s, want %s", st, want)
				}
				var notes int
				if err := w.Store().R.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM entry e JOIN ticket t ON t.id = e.ticket_id
					WHERE t.title = ? AND e.type = 'note'`, "Worked, then left").Scan(&notes); err != nil {
					t.Fatal(err)
				}
				if c.moved != (notes == 1) || notes > 1 {
					t.Errorf("the lapse wrote %d notes, moved %v", notes, c.moved)
				}
				var page api.EventReadOut
				w.impl.CallQuery("event.read", apitest.P{"ws": apitest.PA}, map[string][]string{"after": {fmt.Sprint(start)}, "addressed_to": {"me"},
					"limit": {"500"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
				var whys []string
				for _, e := range page.Events {
					if e.Type == "claim.expired" {
						whys = append(whys, e.Why)
					}
				}
				if !slices.Equal(whys, []string{why}) {
					t.Errorf("impl-1's claim.expired: %q, want %q", whys, why)
				}
			})
		})
	}
}
