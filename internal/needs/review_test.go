package needs_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestNeedsReview (R226): Review holds the tickets in a review state that
// wait on the caller, assigned to it or by a role the review edges name,
// never one it wrote or held since work began. pat, assigned to two
// tickets in in-review, has both: impl-1's, which blocks another ticket,
// and lead's, each saying who moved it in, its state, when it goes stale
// and what it blocks; once the first is 72 hours in review it is overdue
// and first. impl-1, which held the first, and lead, who moved the second
// in, have none. rev-1, a reviewer, has both once the review edge names
// its role, each owed by role:reviewer. Review counts in the one count and
// pages alone. Guard needs_review.
func TestNeedsReview(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA)
		rev := w.Agent("rev-1", "box-r", "reviewer")
		create := func(title string, assignees ...string) string {
			t.Helper()
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("review"), "title": title,
				"summary": body{"goal": "The total is right."}, "assignees": assignees}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		toReview := body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}}

		byImpl := create("Export coupons as CSV", "impl-1", "pat")
		w.move(w.lead, byImpl, "ready", nil)
		w.impl.Call("claim.take", apitest.P{"key": byImpl}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
		w.move(w.impl, byImpl, "in-review", body{"fields": toReview["fields"], "summary": body{"expected_version": 1, "status": "Ready for review."}})
		blocked := create("Send the CSV by email")
		w.impl.Call("wait.add", apitest.P{"key": blocked}, body{"idempotency_key": w.key("wait"), "kind": "ticket", "target": byImpl,
			"reason": "Needs the export."}).WantStatus(t, http.StatusCreated)
		w.Advance(time.Hour)
		byLead := create("Gift card balance in the header", "lead", "pat")
		for _, to := range []string{"ready", "in-progress"} {
			w.move(w.lead, byLead, to, nil)
		}
		w.move(w.lead, byLead, "in-review", toReview)

		review := func(c *apitest.Client) api.NeedsSection {
			t.Helper()
			return section(t, needs(t, c, nil), api.SectionReview)
		}
		rows := review(w.pat).Rows
		if len(rows) != 2 || rows[0].Ticket != byImpl || rows[1].Ticket != byLead {
			t.Fatalf("pat's Review: %+v, want %s then %s", rows, byImpl, byLead)
		}
		const stale = 72 * time.Hour
		if r := rows[0]; r.Kind != "review" || r.Section != api.SectionReview || r.Workspace != apitest.PA || r.State != "in-review" ||
			r.What != "Export coupons as CSV" || r.By != "impl-1" || r.OwedBy != "" || r.Cost != "blocks "+blocked ||
			r.Since == 0 || r.DueAt != r.Since+stale.Milliseconds() || r.Overdue || r.Read != "ticket.get" {
			t.Errorf("impl-1's ticket in pat's Review: %+v", r)
		}
		if r := rows[1]; r.By != "lead" || r.Cost != "" || r.DueAt != r.Since+stale.Milliseconds() {
			t.Errorf("lead's ticket in pat's Review: %+v", r)
		}
		for name, c := range map[string]*apitest.Client{"impl-1": w.impl, "lead": w.lead, "rev-1": rev} {
			if rows := review(c).Rows; len(rows) != 0 {
				t.Errorf("%s's Review: %+v, want none", name, rows)
			}
		}

		// The review edge names the reviewer role: rev-1 reviews both.
		reviewRoles(t, w, "reviewer")
		if rows := review(rev).Rows; len(rows) != 2 || rows[0].OwedBy != "role:reviewer" || rows[1].OwedBy != "role:reviewer" {
			t.Errorf("rev-1's Review once the edge names its role: %+v", rows)
		}

		w.Advance(stale - 30*time.Minute)
		out := needs(t, w.pat, nil)
		rows = section(t, out, api.SectionReview).Rows
		if len(rows) != 2 || rows[0].Ticket != byImpl || !rows[0].Overdue || rows[1].Overdue {
			t.Errorf("pat's Review 71.5 hours on: %+v, want %s overdue and first", rows, byImpl)
		}
		n := out.Counts
		if n.Review != 2 || n.Total != n.Decide+n.Ratify+n.Approve+n.Answer+n.Unblock+n.Review+n.Check {
			t.Errorf("pat's counts: %+v, want review 2 in the total", n)
		}
		if s := section(t, needs(t, w.pat, url.Values{"section": {api.SectionReview}}), api.SectionReview); s.Count != 2 || len(s.Rows) != 2 {
			t.Errorf("Review paged alone: %+v", s)
		}
	})
}

// TestNeedsReviewPeople (R346, BAT-123), on the basic workflow, whose
// review edge names no role: a review never falls to a person by default.
// A ticket in review with no assignee but who wrote it waits, under true,
// on the workspace's agents whose connections may submit a review (hold
// write, review.submit's scope), never one that wrote it, and on its
// people only when no such agent is left; under "session", on the agents
// that wrote it, which review through a second session (R305), as under
// true once none of them may review (R358), and on no one when only a
// person did. solo, which impl-1 claimed and moved in with no assignee,
// and the unassigned ticket lead moved in never reach lead, the owner-like
// admin, or pat; under true they wait on coord-1 and rev-1, and lead's on
// impl-1 too; under "session" solo waits on impl-1 alone, and on coord-1
// and rev-1 once impl-1 lacks write, is disabled, has an expired connection
// or is gone from PA, and on impl-1 alone again once it is back. lead's
// ticket assigned to pat waits on pat, an assigned person, and vic, a
// viewer, has none. Once no agent left may review solo (exp-1's connection
// has expired, rvk-1's is revoked, oth-1's lists PB alone, vw-1 is PA's
// viewer, each holding write, and coord-1's and rev-1's lack write), solo
// waits on pat and lead, owed by any_human (R233). Once the review edge
// names a role, rev-1, which holds it, is offered none while it lacks
// write (BAT-159), and all three once it holds write again; pat holds its
// assignment.
// At each step the readers agents read agree with needs.get (R353): an
// agent's digest, its owed and ready parts, and everyone's ticket.list
// ready_for=me list the same reviews, each saying what to do: impl-1's solo
// under "session" through a second session, every other with
// review.submit. Guards review_people_default, review_agents,
// review_session_writer, review_session_gone, review_people,
// review_any_human, ready_review and review_role_able.
func TestNeedsReviewPeople(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, kind := range []any{true, "session"} {
			t.Run(fmt.Sprint(kind), func(t *testing.T) {
				w := newWorld(t, engine)
				w.ReviewByOtherAs(t, apitest.PA, kind)
				// Review routing, with no assignee made by a claim
				// (R368); TestNeedsReviewClaimAssigned has that path.
				w.AssignOnClaimOff(t, apitest.PA)
				rev := w.Agent("rev-1", "box-r", "reviewer")
				vic := w.Human("vic", apitest.Viewer, apitest.PA)
				create := func(title string, assignees ...string) string {
					t.Helper()
					var out api.TicketCreateOut
					w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("review"), "title": title,
						"summary": body{"goal": "The total is right."}, "assignees": assignees}).WantStatus(t, http.StatusCreated).JSON(t, &out)
					return out.Ticket.Key
				}
				toReview := body{"fields": body{"head_revision": "4f2a9c1e",
					"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}}
				byLead := func(key string) {
					t.Helper()
					for _, to := range []string{"ready", "in-progress"} {
						w.move(w.lead, key, to, nil)
					}
					w.move(w.lead, key, "in-review", toReview)
				}

				solo := create("Coupon codes in the receipt")
				w.move(w.lead, solo, "ready", nil)
				w.impl.Call("claim.take", apitest.P{"key": solo}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
				w.move(w.impl, solo, "in-review", body{"fields": toReview["fields"], "summary": body{"expected_version": 1, "status": "Ready for review."}})
				asked := create("Gift card balance in the header", "lead", "pat")
				byLead(asked)
				w.Advance(time.Hour)
				unassigned := create("Totals rounded per line")
				byLead(unassigned)

				clients := map[string]*apitest.Client{"pat": w.pat, "lead": w.lead, "vic": vic, "impl-1": w.impl, "coord-1": w.coord, "rev-1": rev}
				review := func(c *apitest.Client) []api.OwedRow {
					t.Helper()
					return section(t, needs(t, c, nil), api.SectionReview).Rows
				}
				// The readers agents read hold the same reviews as needs.get
				// (R353): the digest's owed and ready parts and ticket.list
				// ready_for=me, each row saying what to do: an agent reviews
				// its own work through a second session, anyone else with
				// review.submit.
				reviews := []string{solo, asked, unassigned}
				do := func(name, key string) string {
					if kind == "session" && name == "impl-1" && key == solo {
						return "review it through a second session"
					}
					return "review it with review.submit"
				}
				readers := func(name string, c *apitest.Client) map[string][]string {
					t.Helper()
					out := map[string][]string{"ready_for=me": {}}
					add := func(reader, key, why string) {
						if slices.Contains(reviews, key) {
							out[reader] = append(out[reader], key)
							if why != do(name, key) {
								t.Errorf("%s's %s row %s says %q, want %q", name, reader, key, why, do(name, key))
							}
						}
					}
					// A person signed in on the web reads no digest.
					if !slices.Contains([]string{"pat", "lead", "vic"}, name) {
						out["the digest's owed"], out["the digest's ready"] = []string{}, []string{}
						var d api.Digest
						c.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
						for _, r := range d.Owed.Rows {
							add("the digest's owed", r.Ticket, r.Why)
						}
						// owed.list lists no review: an owed part that holds one names needs.get.
						owes := slices.ContainsFunc(d.Owed.Rows, func(r api.DigestRow) bool { return slices.Contains(reviews, r.Ticket) })
						if want := map[bool]string{false: "owed.list", true: "needs.get"}[owes]; d.Owed.Call != want {
							t.Errorf("%s's digest's owed part names %q, want %q", name, d.Owed.Call, want)
						}
						for _, r := range d.ReadyForMe.Rows {
							add("the digest's ready", r.Ticket, r.Why)
						}
					}
					var rl api.TicketListOut
					c.Call("ticket.list", apitest.P{"ws": apitest.PA, "ready_for": "me"}, nil).WantStatus(t, http.StatusOK).JSON(t, &rl)
					for _, r := range rl.Tickets {
						add("ready_for=me", r.Key, r.Why)
					}
					return out
				}
				// check reads the clients want names: an agent that can no
				// longer read is left out.
				check := func(when string, want map[string][]string) {
					t.Helper()
					for name := range want {
						c := clients[name]
						got := []string{}
						for _, r := range review(c) {
							got = append(got, r.Ticket)
						}
						slices.Sort(got)
						exp := append([]string{}, want[name]...)
						slices.Sort(exp)
						if !slices.Equal(got, exp) {
							t.Errorf("%s's Review %s: %v, want %v", name, when, got, exp)
						}
						for reader, keys := range readers(name, c) {
							slices.Sort(keys)
							if !slices.Equal(keys, exp) {
								t.Errorf("%s's %s %s: %v, want needs.get's %v", name, reader, when, keys, exp)
							}
						}
					}
				}
				none := []string{}
				if kind == true {
					check("under true", map[string][]string{"pat": {asked}, "lead": none, "vic": none,
						"impl-1": {unassigned}, "coord-1": {solo, unassigned}, "rev-1": {solo, unassigned}})
				} else {
					check("under session", map[string][]string{"pat": {asked}, "lead": none, "vic": none,
						"impl-1": {solo}, "coord-1": none, "rev-1": none})
				}
				// pat's is its assignment, owed by no party (R233).
				if rows := review(w.pat); len(rows) != 1 || rows[0].OwedBy != "" || rows[0].By != "lead" {
					t.Errorf("pat's Review: %+v, want %s alone, by lead, owed by no party", rows, asked)
				}
				if n := needs(t, w.pat, nil).Counts; n.Review != 1 {
					t.Errorf("pat's Review count: %d, want 1", n.Review)
				}

				exec := func(query string, args ...any) {
					t.Helper()
					if _, err := w.Store().W.ExecContext(context.Background(), query, args...); err != nil {
						t.Fatal(err)
					}
				}
				impl := w.ActorID("impl-1")
				if kind == "session" {
					// solo's writing agent can no longer review (R358): solo
					// falls to the agents that may review, as under true, each
					// way impl-1 drops out. Gone from PA, impl-1 reads no more.
					for _, d := range []struct {
						how, drop, back string
						args            []any
					}{
						{"lacks write", `UPDATE connection SET scopes = '["read"]' WHERE agent_id = ?`,
							`UPDATE connection SET scopes = '["read","write","decide"]' WHERE agent_id = ?`, []any{impl}},
						{"is disabled", `UPDATE actor SET disabled_at = 1 WHERE id = ?`, `UPDATE actor SET disabled_at = NULL WHERE id = ?`, []any{impl}},
						{"has an expired connection", `UPDATE connection SET expires_at = 1 WHERE agent_id = ?`, `UPDATE connection SET expires_at = NULL WHERE agent_id = ?`, []any{impl}},
						{"is gone from PA", `DELETE FROM membership WHERE actor_id = ? AND workspace_id = ?`, "", []any{impl, w.WS(apitest.PA)}},
					} {
						exec(d.drop, d.args...)
						want := map[string][]string{"pat": {asked}, "lead": none, "vic": none, "coord-1": {solo}, "rev-1": {solo}}
						if d.how == "lacks write" {
							want["impl-1"] = none
						}
						check("once impl-1 "+d.how, want)
						if d.back != "" {
							exec(d.back, d.args...)
						}
					}
					// Back in PA, impl-1 may review solo again, and it alone does.
					exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, version, created_at, created_by, updated_at, updated_by)
						SELECT workspace_id, ?, access, role_labels, 1, created_at, created_by, updated_at, updated_by FROM membership WHERE actor_id = ? AND workspace_id = ?`,
						impl, w.ActorID("coord-1"), w.WS(apitest.PA))
					check("once impl-1 is back in PA", map[string][]string{"pat": {asked}, "lead": none, "vic": none, "impl-1": {solo}, "coord-1": none, "rev-1": none})
					exec(`DELETE FROM membership WHERE actor_id = ? AND workspace_id = ?`, impl, w.WS(apitest.PA))
				}

				// No agent left may review solo, and solo falls to the people:
				// impl-1 wrote it (under "session" it is gone), and each other
				// agent holding write can't review: exp-1's connection has
				// expired, rvk-1's is revoked, oth-1's lists PB alone and vw-1
				// is PA's viewer; coord-1's and rev-1's lack write.
				for _, h := range []string{"exp-1", "rvk-1", "oth-1", "vw-1"} {
					w.Agent(h, "box-"+h, "reviewer")
				}
				exec(`UPDATE connection SET expires_at = ? WHERE agent_id = ?`, w.Clock.NowMs(), w.ActorID("exp-1"))
				exec(`UPDATE connection SET revoked_at = ? WHERE agent_id = ?`, w.Clock.NowMs(), w.ActorID("rvk-1"))
				exec(`UPDATE connection SET workspaces = ? WHERE agent_id = ?`, fmt.Sprintf("[%d]", w.WS(apitest.PB)), w.ActorID("oth-1"))
				exec(`UPDATE membership SET access = 'viewer' WHERE actor_id = ? AND workspace_id = ?`, w.ActorID("vw-1"), w.WS(apitest.PA))
				exec(`UPDATE connection SET scopes = ? WHERE agent_id IN (SELECT id FROM actor WHERE handle IN (?, ?))`, `["read"]`, "coord-1", "rev-1")
				want := map[string][]string{"pat": {solo, asked}, "lead": {solo}, "vic": none, "impl-1": {unassigned}, "coord-1": none, "rev-1": none}
				if kind == "session" {
					delete(want, "impl-1")
				}
				check("once no agent left may review solo", want)
				if rows := review(w.lead); len(rows) != 1 || rows[0].OwedBy != api.PartyAnyHuman || rows[0].By != "impl-1" {
					t.Errorf("lead's Review once no agent left may review solo: %+v, want %s by impl-1, owed by %s", rows, solo, api.PartyAnyHuman)
				}

				// The review edge names a role: the fallback ends. rev-1 holds
				// it, but can't submit a review while it lacks write, so it is
				// offered none (BAT-159); with write again it holds all three.
				reviewRoles(t, w, "reviewer")
				want = map[string][]string{"pat": {asked}, "lead": none, "vic": none, "impl-1": none, "coord-1": none, "rev-1": none}
				if kind == "session" {
					delete(want, "impl-1")
				}
				check("once the edge names a role rev-1 holds without write", want)
				exec(`UPDATE connection SET scopes = ? WHERE agent_id = ?`, `["read","write","decide"]`, w.ActorID("rev-1"))
				want["rev-1"] = []string{solo, asked, unassigned}
				check("once the edge names a role", want)
			})
		}
	})
}

// reviewRoles sets the allowed_roles of PA's review edges.
func reviewRoles(t *testing.T, w *world, roles ...string) {
	t.Helper()
	editConfig(t, w, func(cfg *workflow.Config) {
		for i, e := range cfg.Workflow.Transitions {
			if e.Guards.ReviewKind() != "" {
				cfg.Workflow.Transitions[i].Guards.AllowedRoles = roles
			}
		}
	})
}

// editConfig edits PA's config, writing the workspace's config directly,
// as internal/wait's helpers do.
func editConfig(t *testing.T, w *world, edit func(*workflow.Config)) {
	t.Helper()
	ctx := context.Background()
	var raw string
	if err := w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", apitest.PA).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var cfg workflow.Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	edit(&cfg)
	b, err := canon.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Store().W.ExecContext(ctx, "UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?",
		string(b), apitest.PA); err != nil {
		t.Fatal(err)
	}
}

// TestNeedsReviewTwoWorkspaces (hotfix batch 25's follow-up): pat, a
// member of PA and PB assigned to a ticket in review in each, counts both
// in Review and reads both rows; a read narrowed to PA lists PA's row
// alone while the count stays at both.
func TestNeedsReviewTwoWorkspaces(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		toReview := body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}}
		inReview := map[string]string{}
		for _, ws := range []string{apitest.PA, apitest.PB} {
			w.ReviewByOther(t, ws)
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key("review"), "title": "Export coupons as CSV",
				"summary": body{"goal": "The total is right."}, "assignees": []string{"lead", "pat"}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			for _, to := range []string{"ready", "in-progress"} {
				w.move(w.lead, out.Ticket.Key, to, nil)
			}
			w.move(w.lead, out.Ticket.Key, "in-review", toReview)
			inReview[ws] = out.Ticket.Key
		}
		out := needs(t, w.pat, nil)
		var got []string
		for _, r := range section(t, out, api.SectionReview).Rows {
			got = append(got, r.Workspace+" "+r.Ticket)
		}
		slices.Sort(got)
		if want := []string{apitest.PA + " " + inReview[apitest.PA], apitest.PB + " " + inReview[apitest.PB]}; out.Counts.Review != 2 || !slices.Equal(got, want) {
			t.Errorf("pat's Review over two workspaces: count %d, rows %v; want 2, %v", out.Counts.Review, got, want)
		}
		out = needs(t, w.pat, url.Values{"workspace": {apitest.PA}})
		if rows := section(t, out, api.SectionReview).Rows; out.Counts.Review != 2 || len(rows) != 1 || rows[0].Ticket != inReview[apitest.PA] {
			t.Errorf("pat's Review narrowed to PA: count %d, rows %+v; want 2 and %s alone", out.Counts.Review, rows, inReview[apitest.PA])
		}
	})
}
