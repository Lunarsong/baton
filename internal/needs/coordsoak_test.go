package needs_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	needspkg "baton/internal/needs"
	"baton/internal/problem"
	"baton/internal/secevent"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// soakAct is one act a coordinator did for people in the soak, as the
// soak recorded it when it made it: who did it, the marked events it
// wrote, and the people it was done for, besides the admins.
type soakAct struct {
	what, by string
	seqs     map[int64]bool
	owed     []string
}

// soak is the coordinators' day (the C2 soak of the coordinator powers'
// build plan): its world, its people and the ledger of the acts done.
type soak struct {
	*world
	t             *testing.T
	ann, rev, vic *apitest.Client
	lc, nc        *apitest.Client
	people        map[string]*apitest.Client
	admins        map[string]bool
	acts          []*soakAct
	start         int64
}

// did runs f, which makes one act as coordinator by, and records the
// act, done for the people named in owed. The act must write at least one
// marked event.
func (s *soak) did(what, by string, owed []string, f func()) {
	s.t.Helper()
	from := headSeq(s.t, s.world, apitest.PA)
	f()
	got := markedSince(s.t, s.world, apitest.PA, from)
	if len(got) == 0 {
		s.t.Errorf("%s by %s wrote no event marked as_coordinator", what, by)
	}
	a := &soakAct{what: what, by: by, seqs: map[int64]bool{}, owed: owed}
	for _, e := range got {
		a.seqs[e.seq] = true
	}
	s.acts = append(s.acts, a)
}

// unmarked runs f, which a coordinator's own work or a refused act makes,
// and checks it wrote no marked event and no floor_passed record.
func (s *soak) unmarked(what string, f func()) {
	s.t.Helper()
	from, passed := headSeq(s.t, s.world, apitest.PA), s.passed()
	f()
	if got := s.passed(); got != passed {
		s.t.Errorf("%s wrote %d floor_passed records, want none", what, got-passed)
	}
	if got := markedSince(s.t, s.world, apitest.PA, from); len(got) != 0 {
		s.t.Errorf("%s wrote marked events %+v, want none", what, got)
	}
}

// passed counts the floor_passed records so far.
func (s *soak) passed() int64 {
	var n int64
	for _, b := range s.App.Deps.SecEvents.(*secevent.Stream).Pending() {
		if b.Code == core.CodeFloorPassed {
			n += b.Count
		}
	}
	return n
}

// refused runs a call a fixed rule or a switched-off power keeps from a
// coordinator: it must be refused with status (and code, when one is
// given), and write no event, in PA or on the instance's stream.
func (s *soak) refused(what string, status int, code string, call func() *apitest.Response) {
	s.t.Helper()
	heads := func() [2]int64 {
		var in int64
		if err := s.Store().R.QueryRowContext(s.t.Context(), `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?`, store.InstanceStream).Scan(&in); err != nil {
			s.t.Fatal(err)
		}
		return [2]int64{headSeq(s.t, s.world, apitest.PA), in}
	}
	s.unmarked(what, func() {
		before := heads()
		r := call()
		if after := heads(); after != before {
			s.t.Errorf("%s wrote events: PA's and the instance's heads %v, want %v", what, after, before)
		}
		if r.Status != status {
			s.t.Errorf("%s: status %d, want %d: %s", what, r.Status, status, r.Body)
			return
		}
		var p problem.Problem
		if err := json.Unmarshal(r.Body, &p); err != nil || code != "" && p.Code != code {
			s.t.Errorf("%s: %s, want code %s", what, r.Body, code)
		}
		s.t.Logf("%s: refused %d %s", what, r.Status, p.Code)
	})
}

// create creates a ticket in PA as lead, assigned to who, and returns its key.
func (s *soak) create(title string, extra body, who ...string) string {
	s.t.Helper()
	b := body{"idempotency_key": s.key("soak:ticket"), "title": title, "summary": body{"goal": "The total is right."}}
	if len(who) > 0 {
		b["assignees"] = who
	}
	for k, v := range extra {
		b[k] = v
	}
	var out api.TicketCreateOut
	s.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(s.t, http.StatusCreated).JSON(s.t, &out)
	return out.Ticket.Key
}

// version is ticket key's version.
func (s *soak) version(key string) int64 {
	s.t.Helper()
	var g api.TicketGetOut
	s.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &g)
	return g.Ticket.Version
}

// assign makes who key's assignees, as lead, and returns key.
func (s *soak) assign(key string, who ...string) string {
	s.t.Helper()
	s.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": s.version(key), "assignees": who}).WantStatus(s.t, http.StatusOK)
	return key
}

// try sends a move of key to to as c, with extra.
func (s *soak) try(c *apitest.Client, key, to string, extra body) *apitest.Response {
	s.t.Helper()
	b := body{"expected_version": s.version(key), "to": to, "idempotency_key": s.key("soak:move")}
	for k, v := range extra {
		b[k] = v
	}
	return c.Call("ticket.transition", apitest.P{"key": key}, b)
}

// claim takes a claim on key as c and returns it.
func (s *soak) claim(c *apitest.Client, key string) api.ClaimOut {
	s.t.Helper()
	var out api.ClaimOut
	c.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(s.t).JSON(s.t, &out)
	return out
}

// propose has c propose a Won't fix of key and returns the proposal's key.
func (s *soak) propose(c *apitest.Client, key string) string {
	s.t.Helper()
	var out api.ProposalCreateOut
	c.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": s.key("soak:propose"), "operation": "ticket.transition",
		"params": map[string]string{"key": key}, "reason": "A duplicate of an earlier ticket.",
		"body": body{"to": "wont-fix", "expected_version": s.version(key), "fields": body{"wont_fix_reason": "A duplicate."}}}).
		WantStatus(s.t, http.StatusCreated).JSON(s.t, &out)
	return out.Proposal.Key
}

// approveProposal approves proposal key as c: its move, sent with the
// proposal's own params and body.
func (s *soak) approveProposal(c *apitest.Client, key string) *apitest.Response {
	s.t.Helper()
	var out struct {
		Proposal struct {
			Params map[string]string `json:"params"`
			Body   json.RawMessage   `json:"body"`
		} `json:"proposal"`
	}
	s.lead.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &out)
	var b body
	if err := json.Unmarshal(out.Proposal.Body, &b); err != nil {
		s.t.Fatal(err)
	}
	b["proposal"], b["idempotency_key"] = key, s.key("soak:approve")
	p := apitest.P{}
	for k, v := range out.Proposal.Params {
		p[k] = v
	}
	return c.Call("ticket.transition", p, b)
}

// reply answers decision key as c with b.
func (s *soak) reply(c *apitest.Client, key string, b body) *apitest.Response {
	s.t.Helper()
	var d api.DecisionGetOut
	s.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &d)
	b["expected_version"], b["idempotency_key"] = d.Decision.Version, s.key("soak:answer")
	return c.Call("decision.answer", apitest.P{"key": key}, b)
}

// view is c's session.start view of where it coordinates, acting as role.
func (s *soak) view(c *apitest.Client, role string) []api.SessionCoordinating {
	s.t.Helper()
	var out api.SessionStartOut
	c.Connection().Call("session.start", nil, body{"acting_roles": map[string]string{apitest.PA: role},
		"install_id": c.InstallID, "host_label": c.HostLabel, "client_version": "1.0.0"}).WantSuccess(s.t).JSON(s.t, &out)
	return out.Coordinating
}

// mayTake is the may_take line of pat's Decide row for decision key.
func (s *soak) mayTake(key string) []string {
	s.t.Helper()
	var out api.NeedsGetOut
	s.pat.Call("needs.get", apitest.P{"section": api.SectionDecide}, nil).WantStatus(s.t, http.StatusOK).JSON(s.t, &out)
	for _, sec := range out.Sections {
		for _, r := range sec.Rows {
			if sec.Section == api.SectionDecide && r.Object == key {
				return r.MayTake
			}
		}
	}
	s.t.Fatalf("pat's needs.get has no Decide row for %s", key)
	return nil
}

// name sets PA's coordinators: lead-coord by handle, every agent acting
// as dispatcher by role, with powers (nil: every default).
func (s *soak) name(powers body) {
	s.t.Helper()
	s.editConfig(func(c map[string]any) {
		co := body{"agents": []any{"lead-coord"}, "roles": []any{"dispatcher"}}
		if powers != nil {
			co["powers"] = powers
		}
		c["coordinators"] = co
	})
}

// TestCoordinatorSoak (BAT-D39 C; the C2 soak): two coordinators, one
// named by handle and one by role, on the default powers, which read 11
// of 15 on from the server's table, work through a day for people: drops
// and Won't fix, a restore, approvals and send backs, answers to
// decisions and a question, proposals approved and denied, their own
// proposal, and the three guards passed; probe adds the acts beside
// them, most of which no power opens. A cancelled wait and a broken
// claim are refused until an admin turns their powers on, then made. An
// admin turns decisions off mid-run: the next answer is refused and pat's
// may_take no longer names the coordinators, while the day goes on. At
// the end every act is marked as a coordinator's and listed once in
// Finished's By coordinators for each person it was done for, every act
// for the admin, and for no one else; nothing else is marked; one
// floor_passed record stands per act; and no act reaches a fixed rule.
func TestCoordinatorSoak(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		s := &soak{world: w, t: t,
			ann: w.Human("ann", apitest.Member, apitest.PA),
			rev: w.HumanWithRoles("rev", apitest.Member, []string{"reviewer"}, apitest.PA),
			vic: w.Human("vic", apitest.Viewer, apitest.PA),
			lc:  w.Agent("lead-coord", "box-c", "planner", apitest.WithScopes("read", "write", "decide", "propose", "arcs")),
			nc:  w.Agent("night-coord", "box-n", "dispatcher", apitest.WithScopes("read", "write", "decide", "propose", "arcs")),
		}
		s.people = map[string]*apitest.Client{"lead": w.lead, "pat": w.pat, "ann": s.ann, "rev": s.rev, "vic": s.vic}
		s.admins = map[string]bool{"lead": true}
		members := []string{"pat", "ann", "rev"}
		w.ReviewByOther(t, apitest.PA)

		// The defaults: 11 of the table's 15 on, as each coordinator's
		// session.start reads them once an admin names it.
		var defaults []string
		for _, p := range workflow.CoordinatorPowers {
			if p.Default {
				defaults = append(defaults, p.Key)
			}
		}
		if len(workflow.CoordinatorPowers) != 15 || api.CoordinatorPowerCount != 15 || len(defaults) != 11 {
			t.Fatalf("the server's table: %d powers (count %d), %d on by default; want 15, 11 on", len(workflow.CoordinatorPowers), api.CoordinatorPowerCount, len(defaults))
		}
		s.name(nil)
		for role, c := range map[string]*apitest.Client{"planner": s.lc, "dispatcher": s.nc} {
			if v := s.view(c, role); len(v) != 1 || !v[0].Coordinator || v[0].Admin || !slices.Equal(v[0].CoordinatorPowers, defaults) {
				t.Fatalf("acting as %s, session.start's coordinating %+v; want PA, not admin, with the defaults %v", role, v, defaults)
			}
		}
		s.start = headSeq(t, w, apitest.PA)
		drop, back := body{"reason": "No budget this quarter."}, body{"reason": "Budget came back."}

		// Close: a Won't fix and a project's drop.
		wf := s.create("Round the receipt total", nil, "pat")
		s.did("Won't fix of "+wf, "lead-coord", []string{"pat"}, func() {
			s.try(s.lc, wf, "wont-fix", body{"fields": body{"wont_fix_reason": "A duplicate."}}).WantStatus(t, http.StatusOK)
		})
		arc := s.create("Gift cards at the till", body{"type": "arc"}, "ann")
		w.move(w.lead, arc, "to-shape", nil)
		s.did("drop of "+arc, "night-coord", []string{"ann"}, func() { s.try(s.nc, arc, "dropped", drop).WantStatus(t, http.StatusOK) })
		// Reopen: a restore, only to where the project was dropped from.
		s.refused("a restore off restore_to", http.StatusUnprocessableEntity, problem.CodeTransitionNotAllowed,
			func() *apitest.Response { return s.try(s.lc, arc, "idea", back) })
		s.did("restore of "+arc, "lead-coord", []string{"ann"}, func() { s.try(s.lc, arc, "to-shape", back).WantStatus(t, http.StatusOK) })

		// Review moves: an approval and a send back of rev's tickets.
		ok := s.assign(w.awaitingApproval(apitest.PA, "Show the gift card balance"), "rev")
		s.did("approval of "+ok, "night-coord", []string{"rev"}, func() { s.try(s.nc, ok, "approved", nil).WantStatus(t, http.StatusOK) })
		sent := s.assign(w.awaitingApproval(apitest.PA, "Split the bill"), "rev")
		s.did("send back of "+sent, "lead-coord", []string{"rev"}, func() {
			s.try(s.lc, sent, "in-review", body{"fields": body{"head_revision": "a1b2c3d",
				"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}).WantStatus(t, http.StatusOK)
		})

		// Decisions: answers for pat and for rev. pat's row names both
		// coordinators as ones that may take it.
		d1 := w.raise(w.impl, apitest.PA, "pat", nil)
		if got := s.mayTake(d1); !slices.Contains(got, "lead-coord") || !slices.Contains(got, "night-coord") {
			t.Errorf("pat's Decide row for %s: may_take %v, want lead-coord and night-coord", d1, got)
		}
		s.did("answer to "+d1, "lead-coord", []string{"pat"}, func() {
			s.reply(s.lc, d1, body{"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		})
		d2 := w.raise(w.impl, apitest.PA, "rev", nil)
		s.did("answer to "+d2, "night-coord", []string{"rev"}, func() {
			s.reply(s.nc, d2, body{"kind": "option", "option": "B"}).WantStatus(t, http.StatusCreated)
		})

		// Questions: an answer to a question asked of any_human, on ann's ticket.
		qt := s.create("Which total does the receipt show?", nil, "ann")
		q := w.ask(w.impl, qt, "any_human")
		s.did("answer to the question on "+qt, "night-coord", []string{"ann"}, func() {
			s.nc.Call("entry.append", apitest.P{"key": qt}, body{"idempotency_key": s.key("soak:reply"), "type": "answer",
				"body": "The total after the gift card.", "fields": body{"target": q}}).WantStatus(t, http.StatusCreated)
		})

		// Proposals: one approved, one denied, for the members who could
		// have approved them; and lead-coord's own, approved by itself.
		p1 := s.propose(w.coord, s.create("Old coupon banner", nil))
		s.did("approval of "+p1, "night-coord", members, func() { s.approveProposal(s.nc, p1).WantStatus(t, http.StatusOK) })
		p2 := s.propose(w.coord, s.create("Receipt font", nil))
		s.did("deny of "+p2, "lead-coord", members, func() {
			s.lc.Call("proposal.deny", apitest.P{"key": p2}, body{"idempotency_key": s.key("soak:deny"), "reason": "Not this quarter."}).WantStatus(t, http.StatusOK)
		})
		own := s.propose(s.lc, s.create("Stale coupon copy", nil))
		s.did("lead-coord's approval of its own "+own, "lead-coord", members, func() { s.approveProposal(s.lc, own).WantStatus(t, http.StatusOK) })

		// The guards, each on a move the agent may make itself, so the
		// mark is the guard's: open waits, then a full column, then a
		// review by someone else.
		plain := s.create("Plain work", nil, "pat")
		w.move(w.lead, plain, "ready", nil)
		s.claim(s.nc, plain)
		s.unmarked("night-coord's own move of "+plain, func() { s.try(s.nc, plain, "in-progress", nil).WantStatus(t, http.StatusOK) })
		waited := s.create("Waiting on a decision", nil, "ann")
		w.move(w.lead, waited, "ready", nil)
		w.raise(w.impl, apitest.PA, "pat", nil, waited)
		s.claim(s.lc, waited)
		s.try(s.lc, waited, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeBlocked)
		s.did("move past open waits of "+waited, "lead-coord", []string{"ann"}, func() {
			s.try(s.lc, waited, "in-progress", body{"confirm_open_waits": true}).WantStatus(t, http.StatusOK)
		})
		unreviewed := s.create("Unreviewed", nil, "ann")
		w.move(w.lead, unreviewed, "ready", nil)
		w.move(w.lead, unreviewed, "in-progress", nil)
		w.move(w.lead, unreviewed, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
		w.editConfig(func(c map[string]any) { c["columns"] = body{"in-progress": body{"wip": 2}} })
		full := s.create("One too many", nil, "pat")
		w.move(w.lead, full, "ready", nil)
		s.claim(s.nc, full)
		s.try(s.nc, full, "in-progress", nil).WantProblem(t, http.StatusConflict, problem.CodeWIPLimitReached)
		s.did("move past a full column of "+full, "night-coord", []string{"pat"}, func() {
			s.try(s.nc, full, "in-progress", body{"confirm_wip": true}).WantStatus(t, http.StatusOK)
		})
		s.try(s.lc, unreviewed, "awaiting-approval", nil).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeReviewRequired)
		s.did("move without a review by someone else of "+unreviewed, "lead-coord", []string{"ann"}, func() {
			s.try(s.lc, unreviewed, "awaiting-approval", body{"confirm_review": true}).WantStatus(t, http.StatusOK)
		})

		// The fixed rules, whatever the switches say.
		rat := w.raise(w.impl, apitest.PA, "pat", body{"requires_ratification": true})
		s.did("answer to "+rat, "lead-coord", []string{"pat"}, func() {
			s.reply(s.lc, rat, body{"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		})
		pending := func(when string) {
			t.Helper()
			var d api.DecisionGetOut
			w.lead.Call("decision.get", apitest.P{"key": rat}, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			if d.Decision.Ratification != api.RatificationPending {
				t.Errorf("%s %s: ratification %q, want %q", rat, when, d.Decision.Ratification, api.RatificationPending)
			}
		}
		pending("after lead-coord's answer")
		s.refused("night-coord's ratification of "+rat, http.StatusForbidden, problem.CodeHumanOnlyDecision,
			func() *apitest.Response { return s.reply(s.nc, rat, body{"kind": "ratify", "comment": "Agreed."}) })
		pending("after night-coord's refused ratification")
		mine := w.raise(s.lc, apitest.PA, "pat", nil)
		s.refused("lead-coord's answer to its own "+mine, http.StatusForbidden, problem.CodeSelfAnswer,
			func() *apitest.Response { return s.reply(s.lc, mine, body{"kind": "option", "option": "A"}) })
		s.refused("night-coord's override of "+d1, http.StatusForbidden, problem.CodeHumanOnlyDecision,
			func() *apitest.Response {
				return s.reply(s.nc, d1, body{"kind": "override", "option": "B", "reasoning": "Second thoughts."})
			})
		s.refused("night-coord's delegation of "+mine, http.StatusForbidden, problem.CodeHumanOnlyDecision,
			func() *apitest.Response {
				return s.reply(s.nc, mine, body{"kind": "delegate", "delegate_to": "role:reviewer", "comment": "Decide on the tests."})
			})
		s.refused("lead-coord's priority on "+plain, http.StatusForbidden, problem.CodeHumanOnly,
			func() *apitest.Response {
				return s.lc.Call("ticket.update", apitest.P{"key": plain}, body{"expected_version": s.version(plain), "priority": "high"})
			})
		s.refused("lead-coord's config change", http.StatusForbidden, problem.CodeHumanOnly,
			func() *apitest.Response {
				var got api.ConfigGetOut
				w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
				got.Config.Coordinators = &workflow.Coordinators{Agents: []string{"lead-coord", "night-coord"}}
				return s.lc.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config})
			})

		// The unblockers start off: refused, then made once an admin
		// turns them on.
		held := s.create("Waiting on rev", nil)
		var added api.WaitAddOut
		w.lead.Call("wait.add", apitest.P{"key": held}, body{"kind": "actor", "target": "rev", "reason": "Rev's sign-off."}).
			WantStatus(t, http.StatusCreated).JSON(t, &added)
		cancel := func() *apitest.Response {
			return s.lc.Call("wait.cancel", apitest.P{"key": held, "id": added.Wait.ID}, body{"idempotency_key": s.key("soak:cancel"),
				"expected_version": added.Wait.Version, "reason": "Nobody needs it."})
		}
		claimed := s.create("Held by impl-1", nil, "pat")
		w.move(w.lead, claimed, "ready", nil)
		c := s.claim(w.impl, claimed)
		breakIt := func() *apitest.Response {
			return s.nc.Call("claim.break", apitest.P{"key": claimed}, body{"idempotency_key": s.key("soak:break"),
				"expected_claim_id": c.Claim, "expected_claim_version": c.Version, "reason": "Needed elsewhere."})
		}
		s.refused("lead-coord's cancel with cancel_wait off", http.StatusForbidden, problem.CodeHumanOnly, cancel)
		s.refused("night-coord's break with break_claim off", http.StatusForbidden, problem.CodeHumanOnly, breakIt)
		s.name(body{"cancel_wait": true, "break_claim": true})
		s.did("cancel of a wait on "+held, "lead-coord", []string{"rev"}, func() { cancel().WantSuccess(t) })
		s.did("break of impl-1's claim on "+claimed, "night-coord", []string{"pat"}, func() { breakIt().WantSuccess(t) })
		s.probe(members)

		// Mid-run, an admin turns decisions off: the next answer is
		// refused, pat's may_take names neither coordinator, and the
		// coordinators' views say so. The day goes on.
		d3 := w.raise(w.impl, apitest.PA, "pat", nil)
		if got := s.mayTake(d3); len(got) != 2 {
			t.Errorf("pat's Decide row for %s with decisions on: may_take %v, want both coordinators", d3, got)
		}
		s.name(body{"cancel_wait": true, "break_claim": true, "decisions": false})
		s.refused("lead-coord's answer with decisions off", http.StatusForbidden, problem.CodeHumanOnlyDecision,
			func() *apitest.Response { return s.reply(s.lc, d3, body{"kind": "option", "option": "A"}) })
		s.refused("night-coord's answer with decisions off", http.StatusForbidden, problem.CodeHumanOnlyDecision,
			func() *apitest.Response { return s.reply(s.nc, d3, body{"kind": "option", "option": "B"}) })
		if got := s.mayTake(d3); slices.Contains(got, "lead-coord") || slices.Contains(got, "night-coord") {
			t.Errorf("pat's Decide row for %s with decisions off: may_take %v, want neither coordinator", d3, got)
		}
		for role, c := range map[string]*apitest.Client{"planner": s.lc, "dispatcher": s.nc} {
			if v := s.view(c, role); len(v) != 1 || slices.Contains(v[0].CoordinatorPowers, workflow.PowerDecisions) || len(v[0].CoordinatorPowers) != 12 {
				t.Errorf("acting as %s with decisions off: session.start's coordinating %+v; want 12 powers, not decisions", role, v)
			}
		}
		late := s.create("Late duplicate", nil, "ann")
		s.did("Won't fix of "+late+" after the switch", "lead-coord", []string{"ann"}, func() {
			s.try(s.lc, late, "wont-fix", body{"fields": body{"wont_fix_reason": "A duplicate."}}).WantStatus(t, http.StatusOK)
		})

		s.check()

		// Twenty hours on, an answer to a decision that a ticket waits on,
		// which writes the ticket a decision entry, and one to a question:
		// a read of the acts since then starts past the day's.
		w.Advance(20 * time.Hour)
		s.name(body{"cancel_wait": true, "break_claim": true, "decisions": true})
		lt := s.create("Which font does the receipt use?", nil, "ann")
		lateKey := w.raise(w.impl, apitest.PA, "pat", nil, lt)
		s.did("late answer to "+lateKey, "lead-coord", []string{"pat"}, func() {
			s.reply(s.lc, lateKey, body{"kind": "option", "option": "A"}).WantStatus(t, http.StatusCreated)
		})
		lq := w.ask(w.impl, lt, "any_human")
		s.did("late answer to the question on "+lt, "night-coord", []string{"ann"}, func() {
			s.nc.Call("entry.append", apitest.P{"key": lt}, body{"idempotency_key": s.key("soak:late"), "type": "answer",
				"body": "The one the menu uses.", "fields": body{"target": lq}}).WantStatus(t, http.StatusCreated)
		})
		s.scan()
	})
}

// check ends the soak: nothing but the ledger's acts is marked; each act
// is listed once in Finished's By coordinators for each person it was
// done for and for every admin, and for no one else, as its coordinator's;
// and one floor_passed record stands per act.
func (s *soak) check() {
	t := s.t
	t.Helper()
	bySeq := map[int64]*soakAct{}
	for _, a := range s.acts {
		for seq := range a.seqs {
			bySeq[seq] = a
		}
	}
	for _, e := range markedSince(t, s.world, apitest.PA, s.start) {
		if bySeq[e.seq] == nil {
			t.Errorf("marked event %d %s is no act of the day's", e.seq, e.typ)
		}
	}
	ws := s.WS(apitest.PA)
	for who, c := range s.people {
		rows, _ := doneRows(t, c)
		seen := map[*soakAct]int{}
		for _, r := range rows {
			var rws, seq int64
			if _, err := fmt.Sscanf(r.ID, "e%d.%d", &rws, &seq); err != nil || rws != ws || bySeq[seq] == nil {
				t.Errorf("%s's Finished lists %+v, no act of the day's", who, r)
				continue
			}
			a := bySeq[seq]
			seen[a]++
			if r.Actor != a.by {
				t.Errorf("%s's Finished row for %s names %q, want %s", who, a.what, r.Actor, a.by)
			}
		}
		for _, a := range s.acts {
			want := 0
			if s.admins[who] || slices.Contains(a.owed, who) {
				want = 1
			}
			if seen[a] != want {
				t.Errorf("%s sees %s by %s %d times in Finished's By coordinators, want %d", who, a.what, a.by, seen[a], want)
			}
		}
	}
	if passed := s.passed(); passed != int64(len(s.acts)) {
		t.Errorf("%d floor_passed records, want one per act: %d", passed, len(s.acts))
	}
	s.scan()
}

// scan checks needs.get's read of the acts' events against every marked
// event of an agent's in the workspace, whatever its type, from each one's time
// and from the moment after: the read, which starts near its days and
// takes an appended entry's event from the answers, leaves none out. The
// acts are read once for Check and Finished both.
func (s *soak) scan() {
	t := s.t
	t.Helper()
	ctx, q := context.Background(), s.Store().R
	seqs := func(query string, args ...any) (out []int64) {
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var seq int64
			if err := rows.Scan(&seq); err != nil {
				t.Fatal(err)
			}
			out = append(out, seq)
		}
		return out
	}
	lead := &core.Actor{ID: s.ActorID(apitest.LeadHandle), Handle: apitest.LeadHandle, Kind: core.KindHuman}
	marked := markedSince(t, s.world, apitest.PA, 0)
	if len(marked) == 0 {
		t.Fatal("no marked events")
	}
	days := (api.CheckDays * 24 * time.Hour).Milliseconds()
	for _, e := range marked {
		var at int64
		if err := q.QueryRowContext(ctx, "SELECT at FROM event WHERE workspace_id = ? AND seq = ?", s.WS(apitest.PA), e.seq).Scan(&at); err != nil {
			t.Fatal(err)
		}
		for _, since := range []int64{at, at + 1} {
			pr := &planReads{Queryer: q}
			if err := needspkg.ActsTwice(ctx, pr, lead, since+days); err != nil {
				t.Fatal(err)
			}
			// PA's events of the acts' types, and every workspace's answers.
			events, answers := 0, 0
			var got []int64
			for i, stmt := range pr.stmts {
				switch {
				case strings.Contains(stmt, "FROM entry n"):
					answers++
				case strings.Contains(stmt, "e.payload LIKE ?") && pr.args[i][0] == s.WS(apitest.PA):
					events++
				default:
					continue
				}
				got = append(got, seqs("SELECT seq FROM ("+stmt+") acts WHERE workspace_id = ? ORDER BY seq DESC", append(slices.Clone(pr.args[i]), s.WS(apitest.PA))...)...)
			}
			if events == 1 && answers == 1 {
				slices.SortFunc(got, func(a, b int64) int { return cmp.Compare(b, a) })
				// Each kind of act, but the waits an act satisfied on its
				// way and the version an approved edit saved, which are no
				// act of their own.
				want := seqs(`SELECT seq FROM event WHERE workspace_id = ? AND at >= ? AND actor_kind = 'agent' AND payload LIKE ?
					AND type NOT IN ('wait.satisfied', 'doc.saved') ORDER BY seq DESC LIMIT 200`,
					s.WS(apitest.PA), since, `%"as_coordinator":true%`)
				if !slices.Equal(got, want) {
					t.Errorf("the acts since %d are read from the events %v; marked since then: %v", since, got, want)
				}
			}
			if events != 1 || answers != 1 {
				t.Errorf("needs.get reads PA's acts %d times and the answers %d, want once for Check and Finished both", events, answers)
			}
		}
	}
}
