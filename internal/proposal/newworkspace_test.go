package proposal_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// wsWorld is a world with a second operator, ops, a member of PA.
type wsWorld struct {
	*world
	ops *apitest.Client
}

func newWSWorld(t *testing.T, engine store.Engine) *wsWorld {
	t.Helper()
	w := newWorld(t, engine)
	ops := w.Human("ops", apitest.Member, apitest.PA)
	x := &wsWorld{world: w, ops: ops}
	x.operator("ops", true)
	return x
}

// operator gives or takes a person's right to run the server.
func (w *wsWorld) operator(handle string, on bool) {
	w.t.Helper()
	var p api.PersonGetOut
	w.lead.Call("person.get", apitest.P{"handle": handle}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &p)
	w.lead.Call("person.update", apitest.P{"handle": handle}, body{"expected_version": p.Person.Version, "operator": on}).
		WantStatus(w.t, http.StatusOK)
}

// disable disables a person's account.
func (w *wsWorld) disable(handle string) {
	w.t.Helper()
	var p api.PersonGetOut
	w.lead.Call("person.get", apitest.P{"handle": handle}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &p)
	w.lead.Call("person.update", apitest.P{"handle": handle}, body{"expected_version": p.Person.Version, "disabled": true}).
		WantStatus(w.t, http.StatusOK)
}

// leave takes a person out of PA; leaving is that call, ready to send.
func (w *wsWorld) leave(handle string) {
	w.t.Helper()
	w.leaving(handle)().WantSuccess(w.t)
}

func (w *wsWorld) leaving(handle string) func() *apitest.Response {
	w.t.Helper()
	at := apitest.P{"ws": apitest.PA, "handle": handle}
	var m api.MemberGetOut
	w.lead.Call("member.get", at, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &m)
	return func() *apitest.Response {
		return w.lead.Call("member.remove", at, body{"expected_version": m.Member.Version})
	}
}

// listedGone says whether who's list says that no one can approve key.
func (w *wsWorld) listedGone(who *apitest.Client, key string) bool {
	w.t.Helper()
	var out api.ProposalListOut
	who.Call("proposal.list", nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	for _, p := range out.Proposals {
		if p.Key == key {
			return p.ApproverGone
		}
	}
	w.t.Fatalf("%s's list has no %s", who.Handle, key)
	return false
}

// waiting returns once n statements wait on a lock of PostgreSQL's.
func (w *wsWorld) waiting(n int64) {
	w.t.Helper()
	for end := time.Now().Add(20 * time.Second); w.count("SELECT COUNT(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()") != n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			w.t.Errorf("%d statements waiting on a lock: not within 20 s", n)
			return
		}
	}
}

func newSpace(key, name, admin string) body { return body{"key": key, "name": name, "admin": admin} }

// owed says who's Approve list holds key.
func (w *wsWorld) owed(who *apitest.Client, key string) bool {
	w.t.Helper()
	r := who.CallQuery("needs.get", nil, url.Values{}, nil).WantStatus(w.t, http.StatusOK)
	return strings.Contains(string(r.Body), `"`+key+`"`)
}

// TestWorkspaceProposed (BAT-4): coord-1's proposal of a workspace makes
// nothing; ops, the operator it names, a plain member of PA, has it on
// their Approve list and approves it in one call, and its three events name
// the proposal and its proposer. The agents, an admin of PA who runs no
// server, and lead, an operator it does not name, can't approve it; lead
// reads it and may deny it, the admin does not read it.
func TestWorkspaceProposed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		dan := w.Human("dan", apitest.Admin, apitest.PA)
		key := w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "New port", "ops"))
		// One whose proposer joins nothing is stored, and so hashed, with no join.
		if b := w.text("SELECT body FROM proposal"); b != `{"admin":"ops","key":"NEW","name":"New port"}` {
			t.Errorf("stored as %s", b)
		}
		if n := w.count("SELECT COUNT(*) FROM workspace WHERE key = 'NEW'"); n != 0 {
			t.Fatalf("the proposal made the workspace")
		}
		if v := w.get(w.ops, key); v.What != "Create the workspace NEW, New port" || !v.MayApprove {
			t.Errorf("ops reads %q, may_approve %v", v.What, v.MayApprove)
		}
		if w.get(w.lead, key).MayApprove {
			t.Errorf("lead, whom it does not name, may approve it")
		}
		for who, want := range map[*apitest.Client]bool{w.ops: true, w.lead: false, dan: false} {
			if got := w.owed(who, key); got != want {
				t.Errorf("%s's Approve list holds it %v, want %v", who.Handle, got, want)
			}
		}
		dan.Call("proposal.get", apitest.P{"key": key}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		send := w.approval(key)
		w.coord.Call("workspace.create", nil, send).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		dan.Call("workspace.create", nil, send).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		p := w.lead.Call("workspace.create", nil, send).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		if p.WhoCan == nil || fmt.Sprint(p.WhoCan.Actors) != "[ops]" {
			t.Errorf("lead's refusal names %+v, want ops", p.WhoCan)
		}
		for field, v := range map[string]string{"key": "NEW2", "name": "Newer port", "admin": "lead"} {
			other := w.approval(key)
			other[field] = v
			w.ops.Call("workspace.create", nil, other).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		}
		w.ops.Call("workspace.create", nil, send).WantStatus(t, http.StatusCreated)
		ws := w.count("SELECT id FROM workspace WHERE key = 'NEW'")
		coord := w.ActorID("coord-1")
		for _, e := range []struct {
			stream int64
			typ    string
		}{{0, "workspace.created"}, {ws, "config.changed"}, {ws, "member.added"}} {
			var got struct {
				Proposal   string `json:"proposal"`
				ProposedBy string `json:"proposed_by"`
			}
			w.payload(e.stream, e.typ, &got)
			if got.Proposal != key || got.ProposedBy != coord {
				t.Errorf("%s names %+v, want %s and coord-1", e.typ, got, key)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM membership WHERE workspace_id = ? AND actor_id = ?", ws, coord); n != 0 {
			t.Errorf("coord-1 is in the workspace it proposed")
		}
		if v := w.get(w.ops, key); v.State != "approved" || v.WorkspaceFacts != nil {
			t.Errorf("after the approval: state %s, facts %+v", v.State, v.WorkspaceFacts)
		}
		second := w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW3", "Third", "ops"))
		w.lead.Call("proposal.deny", apitest.P{"key": second}, body{"reason": "Not yet."}).WantStatus(t, http.StatusOK)
		w.Audit(t)
	})
}

// TestWorkspaceProposalAdminGone (BAT-4): once the person a proposal names
// no longer runs the server, or is disabled, no one may approve it, which
// its proposer and another operator read on it; that operator, trying, is
// told to deny it so that it is proposed again; and it stays open to be
// denied.
func TestWorkspaceProposalAdminGone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		key := w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "New port", "ops"))
		readers := map[*apitest.Client]bool{w.lead: true, w.coord: true}
		for who := range readers {
			if w.get(who, key).ApproverGone || w.listedGone(who, key) {
				t.Errorf("%s reads that ops is gone, who is not", who.Handle)
			}
		}
		w.operator("ops", false)
		for who := range readers {
			if !w.get(who, key).ApproverGone || !w.listedGone(who, key) {
				t.Errorf("%s does not read that no one can approve it", who.Handle)
			}
		}
		send := w.approval(key)
		w.ops.Call("workspace.create", nil, send).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		if p := w.lead.Call("workspace.create", nil, send).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired); len(p.WhoCan.Actors) != 0 ||
			!strings.Contains(p.Detail, "no one can approve it") || !strings.Contains(p.Fix, "proposes the workspace again") {
			t.Errorf("lead is told %q, %q, who_can %v", p.Detail, p.Fix, p.WhoCan.Actors)
		}
		if w.owed(w.ops, key) {
			t.Errorf("ops is still owed it")
		}
		w.lead.Call("proposal.deny", apitest.P{"key": key}, body{"reason": "ops no longer runs this."}).WantStatus(t, http.StatusOK)
		w.Human("off", apitest.Member, apitest.PA)
		w.operator("off", true)
		key = w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "New port", "off"))
		w.disable("off")
		for who := range readers {
			if !w.get(who, key).ApproverGone || !w.listedGone(who, key) {
				t.Errorf("%s does not read that off, disabled, can't approve it", who.Handle)
			}
		}
	})
}

// TestWorkspaceProposalAdminLeft (BAT-4): the person a proposal names must
// be a member of its workspace when it is approved, as when it was filed.
// Once they have left it, its proposer, another operator and they themselves
// read that no one can approve it; both operators, trying, are told so in
// the same words, and nothing is made. Back in the workspace, they approve it.
func TestWorkspaceProposalAdminLeft(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		key := w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "New port", "ops"))
		w.leave("ops")
		for _, who := range []*apitest.Client{w.coord, w.lead, w.ops} {
			if v := w.get(who, key); !v.ApproverGone || v.MayApprove || !w.listedGone(who, key) {
				t.Errorf("%s reads approver_gone %v, may_approve %v, and in the list %v", who.Handle, v.ApproverGone, v.MayApprove, w.listedGone(who, key))
			}
		}
		send := w.approval(key)
		for _, who := range []*apitest.Client{w.lead, w.ops} {
			r := who.Call("workspace.create", nil, send)
			if r.Status != http.StatusForbidden {
				t.Errorf("%s's approval: %d, want 403", who.Handle, r.Status)
				continue
			}
			if p := r.WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired); len(p.WhoCan.Actors) != 0 ||
				!strings.Contains(p.Detail, "has left PA, so no one can approve it") || !strings.Contains(p.Fix, "proposes the workspace again") {
				t.Errorf("%s is told %q, %q, who_can %v", who.Handle, p.Detail, p.Fix, p.WhoCan.Actors)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM workspace WHERE key = 'NEW'"); n != 0 {
			t.Fatalf("the workspace was made")
		}
		w.lead.Call("member.add", apitest.P{"ws": apitest.PA}, body{"handle": "ops", "access": "member"}).WantSuccess(t)
		if v := w.get(w.ops, key); v.ApproverGone || !v.MayApprove {
			t.Errorf("back in PA, ops reads approver_gone %v, may_approve %v", v.ApproverGone, v.MayApprove)
		}
		w.ops.Call("workspace.create", nil, send).WantStatus(t, http.StatusCreated)
	})
}

// TestWorkspaceProposalAdminLeaves (BAT-4): ops's approval, sent while their
// removal from PA is under way on PostgreSQL, waits for PA's lock, then
// reads that they have left: it is refused, and nothing is made. A lock on
// the table holds the removal back, PA's lock taken, until both wait.
func TestWorkspaceProposalAdminLeaves(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		if engine != store.Postgres {
			t.Skip("SQLite's one writer puts the two in turn: TestWorkspaceProposalAdminLeft")
		}
		w := newWSWorld(t, engine)
		send := w.approval(w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "New port", "ops")))
		leave := w.leaving("ops")
		tx, err := w.Store().W.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(context.Background(), "LOCK TABLE membership IN SHARE MODE"); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		var left, r *apitest.Response
		wg.Go(func() { left = leave() })
		w.waiting(1)
		wg.Go(func() { r = w.ops.Call("workspace.create", nil, send) })
		w.waiting(2)
		if err := tx.Commit(); err != nil {
			t.Error(err)
		}
		wg.Wait()
		left.WantSuccess(t)
		if p := r.WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired); !strings.Contains(p.Detail, "has left PA") {
			t.Errorf("ops is told %q", p.Detail)
		}
		if n := w.count("SELECT COUNT(*) FROM workspace WHERE key = 'NEW'"); n != 0 {
			t.Error("the workspace was made")
		}
	})
}

// TestWorkspaceProposalRefused (BAT-4): what is wrong with a proposed
// workspace is said when it is filed. An admin who couldn't approve it gets
// one answer, a stranger's handle the same but for the handle; a key is
// refused as used only when the agent sees the workspace that has it, as a
// member whose own connection lists it; and a used key it does not see is
// told to the approver alone, whose failed approval leaves the proposal open.
func TestWorkspaceProposalRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		w.Human("dan", apitest.Admin, apitest.PA)
		w.Human("far", apitest.Admin, apitest.PB)
		w.operator("far", true)
		w.Human("off", apitest.Member, apitest.PA)
		w.operator("off", true)
		w.disable("off")
		answers := map[string]bool{}
		for _, h := range []string{"dan", "far", "off", "impl-1", "nobody"} {
			p := w.propose(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "New port", h)).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
			if p.Field != "body.admin" {
				t.Errorf("%s: field %q", h, p.Field)
			}
			answers[strings.ReplaceAll(p.Detail+p.Fix, h, "X")] = true
		}
		if len(answers) != 1 {
			t.Errorf("the refusals differ: %v", answers)
		}
		p := w.propose(w.coord, apitest.PA, "workspace.create", nil, newSpace(apitest.PA, "Again", "ops")).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if p.Field != "body.key" {
			t.Errorf("a key it sees: field %q", p.Field)
		}
		w.propose(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW", "Ne\u200bw", "ops")).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)

		key := w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace(apitest.PB, "Second", "ops"))
		if f := w.get(w.ops, key).WorkspaceFacts; f == nil || !f.KeyInUse {
			t.Errorf("ops's card: %+v, want the key in use", f)
		}
		if f := w.get(w.coord, key).WorkspaceFacts; f != nil {
			t.Errorf("coord-1 reads %+v", f)
		}
		w.ops.Call("workspace.create", nil, w.approval(key)).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		if v := w.get(w.ops, key); v.State != "pending" {
			t.Errorf("a failed approval left it %s", v.State)
		}
		w.lead.Call("member.add", apitest.P{"ws": apitest.PB}, body{"handle": "coord-1", "access": "agent", "roles": []string{"coordinator"}}).WantSuccess(t)
		w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace(apitest.PB, "Second", "ops"))
	})
}

// TestWorkspaceProposalsBounded (BAT-4): an agent proposes three workspaces
// in 24 hours, withdrawn ones counted, wherever it proposes them; another
// agent has its own three, and a day later there is room again.
func TestWorkspaceProposalsBounded(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		two := w.Agent("coord-2", "box-z", "coordinator", apitest.WithScopes("read", "write", "propose"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
		for i := range 3 {
			key := w.proposed(two, apitest.PA, "workspace.create", nil, newSpace(fmt.Sprintf("NEW%d", i), "New port", "lead"))
			two.Call("proposal.withdraw", apitest.P{"key": key}, body{"expected_version": 1}).WantStatus(t, http.StatusOK)
		}
		for _, ws := range []string{apitest.PA, apitest.PB} {
			w.propose(two, ws, "workspace.create", nil, newSpace("NEW4", "New port", "lead")).
				WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		}
		w.proposed(two, apitest.PA, "agent.create", nil, body{"handle": "helper"})
		w.proposed(w.coord, apitest.PA, "workspace.create", nil, newSpace("NEW4", "New port", "lead"))
		// A day on, in the rows alone: a session lasts no longer than that.
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE proposal SET created_at = created_at - ? WHERE proposed_by = ?",
			(24*time.Hour + time.Minute).Milliseconds(), w.ActorID("coord-2")); err != nil {
			t.Fatal(err)
		}
		w.proposed(two, apitest.PA, "workspace.create", nil, newSpace("NEW4", "New port", "lead"))
	})
}

// TestWorkspaceProposalsAtOnce (BAT-4): an agent that has proposed two
// workspaces proposes one in PA and one in PB at once, each under its own
// workspace's lock: one is made, the other refused as the fourth. On
// PostgreSQL a lock on the table holds back every insert until both
// requests wait, so neither's proposal is there for the other to count.
func TestWorkspaceProposalsAtOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWSWorld(t, engine)
		two := w.Agent("coord-2", "box-z", "coordinator", apitest.WithScopes("read", "write", "propose"), apitest.OnWorkspaces(apitest.PA, apitest.PB))
		for i := range 2 {
			w.proposed(two, apitest.PA, "workspace.create", nil, newSpace(fmt.Sprintf("NEW%d", i), "New port", "lead"))
		}
		release := func() {}
		if engine == store.Postgres {
			tx, err := w.Store().W.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			if _, err := tx.ExecContext(context.Background(), "LOCK TABLE proposal IN SHARE MODE"); err != nil {
				t.Fatal(err)
			}
			release = func() {
				t.Helper()
				w.waiting(2)
				if err := tx.Commit(); err != nil {
					t.Error(err)
				}
			}
		}
		var wg sync.WaitGroup
		res := make([]*apitest.Response, 2)
		for i, ws := range []string{apitest.PA, apitest.PB} {
			b := body{"idempotency_key": w.key("once"), "operation": "workspace.create", "body": newSpace("NEW"+ws, "New port", "lead"), "reason": "Needed."}
			wg.Go(func() { res[i] = two.Call("proposal.create", apitest.P{"ws": ws}, b) })
		}
		release()
		wg.Wait()
		made := 0
		for _, r := range res {
			if r.Status == http.StatusCreated {
				made++
			} else {
				r.WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM proposal WHERE operation = 'workspace.create'"); made != 1 || n != 3 {
			t.Errorf("%d of the two made, %d proposals in the day; want 1 and 3", made, n)
		}
	})
}

// TestWorkspaceRefusalSaysPropose (BAT-4): an agent that calls
// workspace.create is told to propose it, or, without the propose scope,
// how it gets one; no call is offered, since it could not be whole.
func TestWorkspaceRefusalSaysPropose(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for who, want := range map[*apitest.Client]string{w.coord: "Propose it with proposal.create", w.impl: "needs the propose scope"} {
			p := who.Call("workspace.create", nil, newSpace("NEW", "New port", "lead")).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			if !strings.Contains(p.Fix, want) || p.FixCall != nil {
				t.Errorf("%s: fix %q, call %+v", who.Handle, p.Fix, p.FixCall)
			}
		}
	})
}
