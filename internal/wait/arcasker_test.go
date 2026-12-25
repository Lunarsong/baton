package wait_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// shaper is a world with people and agents at each level of the projects
// permission: lead (an admin), sam and ines may approve projects, ops may
// only propose them; plan-1 plans, coord-2 may approve and coord-1 may not.
type shaper struct {
	*world
	sam, ines, ops         *apitest.Client
	planner, approver, bot *apitest.Client
}

func newShaper(t *testing.T, engine store.Engine) *shaper {
	w := &shaper{world: newWorld(t, engine)}
	w.sam, w.ines, w.ops = w.person("sam", "edit"), w.person("ines", "edit"), w.person("ops", "propose")
	w.planner = w.Agent("plan-1", "box-p", "planner", apitest.WithScopes("read", "write", "arcs", "propose"))
	w.approver = w.Agent("coord-2", "box-l", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
	w.bot = w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "arcs"), apitest.RunBy("sam"))
	return w
}

// person adds a member at a level of the projects permission.
func (w *shaper) person(handle, level string) *apitest.Client {
	w.t.Helper()
	c := w.Human(handle, apitest.Member, apitest.PA)
	w.member(handle, "arcs", level)
	return c
}

// member sets one column of a person's membership.
func (w *shaper) member(handle, column, value string) {
	w.t.Helper()
	w.sql("UPDATE membership SET "+column+" = ? WHERE workspace_id = ? AND actor_id = ?", value, w.WS(apitest.PA), w.ActorID(handle))
}

func (w *shaper) sql(query string, args ...any) {
	w.t.Helper()
	if _, err := w.Store().W.ExecContext(context.Background(), query, args...); err != nil {
		w.t.Fatal(err)
	}
}

// idea creates a project in Idea, as lead.
func (w *shaper) idea() string { return w.ticket(w.lead, body{"type": "arc"}) }

// put sets a project's state in its row, with no event.
func (w *shaper) put(key, state string) {
	w.t.Helper()
	w.sql("UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?", state, w.WS(apitest.PA), strings.TrimPrefix(key, apitest.PA+"-"))
}

// plan has by press Shape this on a new project, and plan-1 send its plan
// for approval.
func (w *shaper) plan(by *apitest.Client) string {
	w.t.Helper()
	key := w.idea()
	w.move(by, key, "to-shape", nil)
	w.submit(key)
	return key
}

// submit has plan-1 send key's plan for approval.
func (w *shaper) submit(key string) {
	w.t.Helper()
	w.put(key, "shaping")
	w.move(w.planner, key, "plan-review", nil)
}

// whose says what each of the clients reads of key's approval: their row,
// with why it is theirs, or the quiet line's row; and the counts beside.
func (w *shaper) whose(key string, who ...*apitest.Client) string {
	w.t.Helper()
	var all []string
	for _, c := range who {
		says := "nothing"
		if r := w.approveRow(c, key); r != nil {
			says = strings.Join(slices.DeleteFunc([]string{r.For, "of " + r.OwedBy, "asked by " + r.AskedBy, "shared by " + r.SharedBy},
				func(s string) bool { return strings.HasSuffix(s, " by ") || s == "" }), ", ")
			if r.Lean {
				says += ", their view"
			}
		}
		var out api.NeedsGetOut
		c.CallQuery("needs.get", nil, nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
		for _, s := range out.Sections {
			if s.Section == api.SectionApprove {
				if s.Count != out.Counts.Approve || (s.Count == 0) != (says == "nothing") {
					w.t.Errorf("%s: Approve counts %d, the counts %d, and the row says %q", c.Handle, s.Count, out.Counts.Approve, says)
				}
				if s.Others > 0 {
					says += fmt.Sprintf(" + %d on %s", s.Others, strings.Join(s.OthersOf, ","))
				}
			}
		}
		all = append(all, c.Handle+": "+says)
	}
	return strings.Join(all, "; ")
}

func (w *shaper) want(what, got, want string) {
	w.t.Helper()
	if got != want {
		w.t.Errorf("%s:\n got %s\nwant %s", what, got, want)
	}
}

// approval is what key's own read says of its approval: whom it waits on,
// who asked, whom it is shared with, and whose the waits block says it is.
func (w *shaper) approval(key string) string {
	w.t.Helper()
	var out api.TicketGetOut
	w.ops.CallQuery("ticket.get", apitest.P{"key": key}, map[string][]string{"view": {"current"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	a := out.Current.Approval
	if a == nil {
		return "none"
	}
	// wait.get, which a page reads when the view was cut for size, says the same.
	var whole api.WaitGetOut
	w.ops.Call("wait.get", apitest.P{"key": key, "id": a.Wait}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &whole)
	if x := whole.Wait; x.AskedBy != a.AskedBy || x.OwedBy.Party != a.OwedBy.Party || len(x.Shared) != len(a.Shared) {
		w.t.Errorf("%s: wait.get says %s, asked by %q, %d shares; the view says %s, %q, %d", key, x.OwedBy.Party, x.AskedBy, len(x.Shared), a.OwedBy.Party, a.AskedBy, len(a.Shared))
	}
	s := fmt.Sprintf("%s %v asked by %q", a.OwedBy.Party, a.OwedBy.Actors, a.AskedBy)
	for _, x := range a.Shared {
		s += fmt.Sprintf(" %s:%s by %s", x.To, x.Level, x.By)
	}
	return s
}

// TestArcApprovalAsker (BAT-245, BAT-D124 A): a project's plan is given to
// approve to the person who last pressed Shape this. The other people who
// may approve lose the row and its count and read the quiet line; one who
// may not reads nothing; an agent that may approve still owes it. The
// outcome at the end is the same person's. Someone else asked for the plan
// again, and it is theirs. Guards arc_approval_asker, arc_asker_agents.
func TestArcApprovalAsker(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newShaper(t, engine)
		key := w.plan(w.sam)
		samOwes := "lead: nothing + 1 on sam; sam: you, of sam, asked by sam; ines: nothing + 1 on sam; ops: nothing"
		everyone := func() string { return w.whose(key, w.lead, w.sam, w.ines, w.ops) }
		w.want("the plan sam asked for", everyone(), samOwes)
		w.want("the plan's own read", w.approval(key), `sam [sam coord-2] asked by "sam"`)
		for _, c := range []struct {
			who  *apitest.Client
			want bool
		}{{w.approver, true}, {w.bot, false}, {w.planner, false}} {
			if got := w.approveRow(c.who, key) != nil; got != c.want {
				t.Errorf("%s has the plan to approve: %v, want %v", c.who.Handle, got, c.want)
			}
		}
		// The digest a session opens with lists it as needs.get does.
		for _, c := range []struct {
			who  *apitest.Client
			want bool
		}{{w.approver, true}, {w.bot, false}} {
			var d api.Digest
			c.who.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			got := false
			for _, r := range d.Owed.Rows {
				got = got || r.Ticket == key && r.Why == api.SectionApprove
			}
			if got != c.want {
				t.Errorf("%s's digest lists the plan to approve: %v, want %v", c.who.Handle, got, c.want)
			}
		}
		// Sent back by another, and sent again: still sam's.
		w.move(w.ines, key, "shaping", body{"reason": "Refunds are left out."})
		w.submit(key)
		w.want("the plan sent again", everyone(), samOwes)
		// ines may approve it, though it is sam's; and the outcome is sam's.
		w.move(w.ines, key, "building", nil)
		w.want("a plan approved", everyone(), "lead: nothing; sam: nothing; ines: nothing; ops: nothing")
		w.move(w.lead, key, "checking", nil)
		w.want("the outcome", everyone(), samOwes)
		// An idea again, which ines asks a plan for: hers.
		w.move(w.lead, key, "dropped", body{"reason": "Not this quarter."})
		w.put(key, "idea")
		w.move(w.ines, key, "to-shape", nil)
		w.submit(key)
		w.want("a plan ines asked for last", everyone(),
			"lead: nothing + 1 on ines; sam: nothing + 1 on ines; ines: you, of ines, asked by ines; ops: nothing")
	})
}

// TestArcApprovalAskerGone: when the one who asked can no longer approve
// projects, is a viewer, is disabled or has left, and when nobody asked,
// everyone who may approve is asked. Guard arc_asker_approves.
func TestArcApprovalAskerGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newShaper(t, engine)
		key := w.plan(w.sam)
		all := "lead: you, of arcs_approvers; ines: you, of arcs_approvers; ops: nothing"
		gone := func(why string) {
			t.Helper()
			w.want(why, w.whose(key, w.lead, w.ines, w.ops), all)
		}
		w.member("sam", "arcs", "propose")
		gone("sam may only propose projects")
		w.member("sam", "arcs", "edit")
		w.want("sam may approve again", w.whose(key, w.lead), "lead: nothing + 1 on sam")
		w.member("sam", "access", "viewer")
		gone("sam is a viewer")
		w.member("sam", "access", "member")
		w.sql("UPDATE actor SET disabled_at = 1 WHERE handle = 'sam'")
		gone("sam is disabled")
		w.sql("UPDATE actor SET disabled_at = NULL WHERE handle = 'sam'")
		w.sql("DELETE FROM membership WHERE workspace_id = ? AND actor_id = ?", w.WS(apitest.PA), w.ActorID("sam"))
		gone("sam has left")
		// A project no one pressed Shape this on.
		key = w.idea()
		w.submit(key)
		w.want("nobody asked", w.whose(key, w.lead, w.ines, w.ops),
			"lead: you, of arcs_approvers; ines: you, of arcs_approvers; ops: nothing")
		// Nor does dropping an idea ask for its plan.
		key = w.idea()
		w.move(w.ines, key, "dropped", body{"reason": "Not this quarter."})
		w.submit(key)
		if got, want := w.approval(key), `arcs_approvers [coord-2 ines lead] asked by ""`; got != want {
			t.Errorf("an idea ines dropped, planned after all: %s, want %s", got, want)
		}
	})
}

// TestArcApprovalAskerAgent: a plan an agent asked for is its responsible
// person's, and the row names the agent, never the planner that sent the
// plan; a plan asked for by approving an agent's proposal is the person's
// who approved it.
func TestArcApprovalAskerAgent(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newShaper(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["agents_may_shape"] = true })
		key := w.plan(w.bot)
		w.want("the plan sam's agent asked for", w.whose(key, w.lead, w.sam), "lead: nothing + 1 on sam; sam: person, of sam, asked by coord-1")
		w.want("the plan's own read", w.approval(key), `sam [sam coord-2] asked by "coord-1"`)

		proposed := w.idea()
		v, _ := w.version(proposed)
		var p api.ProposalCreateOut
		w.planner.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "ticket.transition",
			"params": body{"key": proposed}, "body": body{"to": "to-shape", "expected_version": v}, "reason": "It is ready to plan."}).
			WantStatus(t, http.StatusCreated).JSON(t, &p)
		w.move(w.ines, proposed, "to-shape", body{"proposal": p.Proposal.Key})
		w.submit(proposed)
		w.want("the plan ines asked for on a proposal", w.whose(proposed, w.ines), "ines: you, of ines, asked by ines + 1 on sam")
	})
}

// TestArcApprovalAlone: where no other person may approve projects, the
// approval reads as it did, naming nobody: a workspace of one person reads
// nothing new, whatever agents may approve. Guard arc_asker_alone.
func TestArcApprovalAlone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newShaper(t, engine)
		w.member("sam", "arcs", "propose")
		w.member("ines", "arcs", "none")
		key := w.plan(w.lead)
		w.want("the only one who may approve", w.whose(key, w.lead, w.sam, w.ines), "lead: you, of arcs_approvers; sam: nothing; ines: nothing")
		w.want("its own read", w.approval(key), `arcs_approvers [coord-2 lead] asked by ""`)
	})
}

// TestArcApprovalShare (BAT-245): the one who asked for a plan shares its
// approval, and the outcome's, as a ticket's is shared. To approve, the
// one it is shared with gets the row as their own, the one who asked keeps
// theirs, and whoever approves settles it for both; one who may not
// approve projects, or a role, is refused. Asked only to weigh in, they
// lean and may not approve. One it does not wait on, who may approve,
// shares nothing. Guards approval_share_owes, approval_share_may,
// approval_share_who and approval_weigh_in_only.
func TestArcApprovalShare(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newShaper(t, engine)
		pat := w.person("dee", "edit")
		share := func(c *apitest.Client, key, level string, to ...string) *apitest.Response {
			t.Helper()
			return c.Call("approval.share", apitest.P{"key": key}, body{"idempotency_key": w.key("share"), "to": to, "level": level})
		}
		for _, state := range []string{"plan-review", "checking"} {
			next := map[string]string{"plan-review": "building", "checking": "done"}[state]
			key := w.plan(w.sam)
			if state == "checking" {
				w.move(w.sam, key, "building", nil)
				w.move(w.planner, key, "checking", nil)
			}
			share(pat, key, "approve", "ines").WantProblem(t, http.StatusForbidden, problem.CodeNotWaitParty)
			share(w.sam, key, "approve", "ops").WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNoEligibleAnswerer)
			share(w.sam, key, "approve", "role:planner").WantStatus(t, http.StatusUnprocessableEntity)
			share(w.sam, key, "approve", "ines").WantStatus(t, http.StatusOK)
			share(w.sam, key, "weigh_in", "dee").WantStatus(t, http.StatusOK)
			w.want(state+", shared", w.whose(key, w.sam, w.ines, pat, w.lead),
				"sam: you, of sam, asked by sam; ines: you, of sam, asked by sam, shared by sam; "+
					"dee: you, of dee, asked by sam, shared by sam, their view; lead: nothing + 1 on sam")
			w.want(state+"'s own read", w.approval(key), `sam [sam coord-2] asked by "sam" ines:approve by sam dee:weigh_in by sam`)
			w.try(pat, key, next, nil).WantProblem(t, http.StatusForbidden, problem.CodeWeighInOnly)
			pat.Call("approval.lean", apitest.P{"key": key}, body{"idempotency_key": w.key("lean"), "lean": "approve", "line": "It covers refunds."}).WantStatus(t, http.StatusOK)
			// One it is shared with who may no longer approve projects is not asked, until they may again.
			w.member("ines", "arcs", "propose")
			w.want(state+", ines may only propose", w.whose(key, w.sam, w.ines), "sam: you, of sam, asked by sam; ines: nothing")
			w.member("ines", "arcs", "edit")
			w.move(w.ines, key, next, nil)
			w.want(state+", approved by ines", w.whose(key, w.sam, w.ines, pat, w.lead), "sam: nothing; ines: nothing; dee: nothing; lead: nothing")
		}
	})
}
