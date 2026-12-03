package proposal_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// coordWorld is a move world with lead-coord, an agent at read and write
// that PA's config may name a coordinator.
type coordWorld struct {
	*moveWorld
	lc *apitest.Client
}

func newCoordWorld(t *testing.T, engine store.Engine) *coordWorld {
	t.Helper()
	w := newMoveWorld(t, engine)
	return &coordWorld{moveWorld: w, lc: w.Agent("lead-coord", "box-c", "coordinator", apitest.WithScopes("read", "write", "propose"))}
}

// name names lead-coord PA's coordinator with powers (nil: every default).
func (w *coordWorld) name(powers body) {
	w.t.Helper()
	cfg, v := w.config(apitest.PA)
	c := body{"agents": []any{"lead-coord"}}
	if powers != nil {
		c["powers"] = powers
	}
	cfg["coordinators"] = c
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
		WantStatus(w.t, http.StatusOK)
}

// state is a proposal's state, as the lead reads it.
func (w *coordWorld) state(key string) string { return w.get(w.lead, key).State }

// listed says c's proposal.list holds key.
func (w *coordWorld) listed(c *apitest.Client, key string) bool {
	w.t.Helper()
	var out api.ProposalListOut
	c.Call("proposal.list", apitest.P{}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	for _, r := range out.Proposals {
		if r.Key == key {
			return true
		}
	}
	return false
}

// marked says the workspace's last event of typ carries as_coordinator.
func (w *coordWorld) marked(typ string) bool {
	w.t.Helper()
	var pl struct {
		AsCoordinator bool `json:"as_coordinator"`
	}
	w.payload(w.WS(apitest.PA), typ, &pl)
	return pl.AsCoordinator
}

// same fails the test unless a refusal is want's in its words: status,
// code, detail and who may.
func same(t *testing.T, what string, got, want *problem.Problem) {
	t.Helper()
	if got.Status != want.Status || got.Code != want.Code || got.Detail != want.Detail || !reflect.DeepEqual(got.WhoCan, want.WhoCan) {
		t.Fatalf("%s: %+v, want %+v", what, got, want)
	}
}

// TestCoordinatorProposalNeedsMovePower (design section 5; the 30 Nov
// coordinator call): with proposals on and close off, a coordinator's
// approval of a proposal to Won't fix a ticket is refused with the move's
// own refusal, word for word, and the proposal stays open; with close on
// the same approval commits the move, the move and the approval marked
// as_coordinator.
func TestCoordinatorProposalNeedsMovePower(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.name(body{"close": false})
		direct := w.lc.Call("ticket.transition", apitest.P{"key": w.tk}, wontFix(1)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		got := w.lc.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		same(t, "approval with close off", got, direct)
		if s := w.state(key); s != "pending" {
			t.Fatalf("%s is %s after a refused approval, want pending", key, s)
		}
		w.name(nil)
		w.lc.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		if s := w.state(key); s != "approved" {
			t.Fatalf("%s is %s after the coordinator's approval, want approved", key, s)
		}
		if !w.marked("ticket.transitioned") || !w.marked("proposal.approved") {
			t.Fatalf("the approved move or the approval carries no as_coordinator mark")
		}
	})
}

// TestCoordinatorProposals (the proposals and own_work keys of
// TestCoordinatorPowers): an agent's deny is refused as before any
// coordinator is named, word for word, and so is a coordinator's while
// proposals is off, whose list does not show the proposal; with proposals
// on it lists, approves and denies, marked. Its own proposal needs
// own_work: off, 403 own_work.
func TestCoordinatorProposals(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		a := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		deny := func(c *apitest.Client, key string) *apitest.Response {
			return c.Call("proposal.deny", apitest.P{"key": key}, body{"idempotency_key": w.key("deny"), "reason": "Not this quarter."})
		}
		dark := deny(w.lc, a).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if w.listed(w.lc, a) {
			t.Fatalf("an agent named nowhere lists %s", a)
		}
		w.name(body{"proposals": false})
		same(t, "deny with proposals off", deny(w.lc, a).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly), dark)
		// The move opens under close; the approval is the hook's refusal.
		if p := w.lc.Call("ticket.transition", w.params(a), w.approval(a)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly); !strings.HasPrefix(p.Detail, "Approving "+a+" is human-only") {
			t.Fatalf("approval with proposals off: %s, want the approval's own human_only", p.Detail)
		}
		if w.listed(w.lc, a) {
			t.Fatalf("a coordinator lists %s while proposals is off", a)
		}
		w.name(nil)
		if !w.listed(w.lc, a) || !w.get(w.lc, a).MayApprove {
			t.Fatalf("a coordinator does not list %s, or may not approve it, while proposals is on", a)
		}
		deny(w.impl, a).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		deny(w.lc, a).WantStatus(t, http.StatusOK)
		if w.state(a) != "denied" || !w.marked("proposal.denied") {
			t.Fatalf("%s is %s after a coordinator's deny, or the deny carries no mark", a, w.state(a))
		}

		// Its own proposal: own_work off refuses 403 own_work; on, it
		// approves.
		own := w.proposed(w.lc, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.name(body{"own_work": false})
		if w.get(w.lc, own).MayApprove {
			t.Fatalf("a coordinator may approve its own %s while own_work is off", own)
		}
		w.lc.Call("ticket.transition", w.params(own), w.approval(own)).WantProblem(t, http.StatusForbidden, problem.CodeOwnWork)
		w.name(nil)
		w.lc.Call("ticket.transition", w.params(own), w.approval(own)).WantStatus(t, http.StatusOK)

		// An admin operation's proposal is never a coordinator's: it does
		// not list, and its deny is refused as any agent's.
		adm := w.proposed(w.coord, apitest.PA, "member.add", nil, body{"handle": "impl-new", "access": "agent", "roles": []string{"implementer"}})
		if w.listed(w.lc, adm) {
			t.Fatalf("a coordinator lists %s, a proposal of an admin operation", adm)
		}
		deny(w.lc, adm).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if w.state(adm) != "pending" {
			t.Fatalf("%s is %s after a coordinator's refused deny, want pending", adm, w.state(adm))
		}
	})
}

// TestCoordinatorProposalPassRoles (the pass_roles key at an approval): a
// move's proposal made along an edge naming a role the coordinator holds
// none of is not its to approve while pass_roles is off, as for a person
// without the role (R253); on, it approves, marked.
func TestCoordinatorProposalPassRoles(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.wontFixEdge(func(e, _ map[string]any) { e["allowed_roles"] = []any{"reviewer"} })
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.wontFixEdge(func(e, _ map[string]any) { delete(e, "allowed_roles") })
		w.name(nil)
		if w.get(w.lc, key).MayApprove {
			t.Fatalf("a coordinator without the edge's role may approve %s while pass_roles is off", key)
		}
		p := w.lc.Call("ticket.transition", w.params(key), w.approval(key)).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if p.Detail != key+" names no proposal of ticket.transition that you can approve." {
			t.Fatalf("pass_roles off: %q", p.Detail)
		}
		w.name(body{"pass_roles": true})
		if !w.get(w.lc, key).MayApprove {
			t.Fatalf("a coordinator may not approve %s while pass_roles is on", key)
		}
		w.lc.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		if w.state(key) != "approved" || !w.marked("proposal.approved") {
			t.Fatalf("%s is %s after the coordinator's approval, or the approval carries no mark", key, w.state(key))
		}
	})
}

// approves says c's needs.get Approve section lists key, and counts it.
func (w *coordWorld) approves(c *apitest.Client, key string) bool {
	w.t.Helper()
	var out api.NeedsGetOut
	c.Call("needs.get", apitest.P{"section": api.SectionApprove}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	for _, s := range out.Sections {
		for _, r := range s.Rows {
			if s.Section == api.SectionApprove && r.Object == key {
				if out.Counts.Approve == 0 {
					w.t.Fatalf("%s is listed in Approve, which counts 0", key)
				}
				return true
			}
		}
	}
	return false
}

// TestCoordinatorNeedsApprove (design section 5, needs.get): a
// coordinator's Approve lists the proposals it may approve for people,
// counted for it: none while no coordinator is named or proposals is
// off; with own_work off, neither its own proposal nor a proposal to
// send back a ticket it held since the ticket last entered a ready state.
func TestCoordinatorNeedsApprove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		a := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		own := w.proposed(w.lc, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		// A ticket lead-coord held, then sent back along a people-only edge
		// (review_moves): the send back is its own work.
		cfg, v := w.config(apitest.PA)
		wf := cfg["workflow"].(map[string]any)
		wf["transitions"] = append(wf["transitions"].([]any), body{"from": []any{"in-progress"}, "to": "backlog", "guards": body{"human_only": true}})
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
			WantStatus(t, http.StatusOK)
		held := w.ticket("Held by the coordinator")
		state := func(s string) {
			_, n, _ := strings.Cut(held, "-")
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?", s, w.WS(apitest.PA), n); err != nil {
				t.Fatal(err)
			}
		}
		state("ready")
		w.lc.Call("claim.take", apitest.P{"key": held}, body{}).WantSuccess(t)
		w.lc.Call("claim.release", apitest.P{"key": held}, body{}).WantSuccess(t)
		state("in-progress")
		var tk api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": held}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		approve := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": held}, body{"to": "backlog", "expected_version": tk.Ticket.Version})
		if w.approves(w.lc, a) {
			t.Fatalf("an agent named nowhere lists %s in Approve", a)
		}
		w.name(body{"proposals": false})
		if w.approves(w.lc, a) {
			t.Fatalf("a coordinator lists %s in Approve while proposals is off", a)
		}
		w.name(body{"own_work": false})
		if !w.approves(w.lc, a) || w.approves(w.lc, own) || w.approves(w.lc, approve) {
			t.Fatalf("own_work off: Approve lists %s %v, its own %s %v, its held ticket's %s %v; want true, false, false",
				a, w.approves(w.lc, a), own, w.approves(w.lc, own), approve, w.approves(w.lc, approve))
		}
		w.name(nil)
		if !w.approves(w.lc, own) || !w.approves(w.lc, approve) {
			t.Fatalf("own_work on: Approve lists its own %s %v, its held ticket's %s %v; want both", own, w.approves(w.lc, own), approve, w.approves(w.lc, approve))
		}
		// A people-only move needs its own power: with close off, a proposal
		// to Won't fix leaves Approve.
		w.name(body{"close": false})
		if w.approves(w.lc, a) {
			t.Fatalf("close off: Approve lists %s, a proposal to Won't fix", a)
		}
	})
}

// view is lead-coord's caller's own view: a new session's coordinating
// list, acting as coordinator in PA.
func (w *coordWorld) view() []api.SessionCoordinating {
	w.t.Helper()
	var out api.SessionStartOut
	w.lc.Connection().Call("session.start", nil, map[string]any{"acting_roles": map[string]string{apitest.PA: "coordinator"},
		"install_id": w.lc.InstallID, "host_label": w.lc.HostLabel, "client_version": "1.0.0"}).WantSuccess(w.t).JSON(w.t, &out)
	return out.Coordinating
}

// TestCoordinatorCallerView (design section 8): session.start tells a
// coordinator, per workspace naming it, that it is one and which powers
// are on there.
func TestCoordinatorCallerView(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		w.name(body{"proposals": false})
		want := []api.SessionCoordinating{{Workspace: apitest.PA, Coordinator: true,
			CoordinatorPowers: []string{"close", "review_moves", "reopen", "other_moves", "decisions", "questions", "pass_wip", "pass_waits", "pass_review", "own_work"}}}
		if got := w.view(); !reflect.DeepEqual(got, want) {
			t.Fatalf("session.start's coordinating: %+v, want %+v", got, want)
		}
	})
}

// TestCoordinatorDark (design section 1): in a workspace naming no
// coordinator, an agent's needs.get lists none of people's decisions or
// proposals and its session.start says nothing of coordinating, though
// work it could take as a coordinator waits. An agent's own move there is
// no act for people: nobody's Done for you lists it, no notice carries the
// chip, and no digest has a coordinators line.
func TestCoordinatorDark(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		a := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		var tk api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": w.tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		w.lc.Call("ticket.transition", apitest.P{"key": w.tk}, body{"expected_version": tk.Ticket.Version, "to": "ready",
			"summary": body{"expected_version": 1, "goal": "Login works on Safari."}}).WantStatus(t, http.StatusOK)
		if rows := doneFor(t, w.lead); len(rows) != 0 {
			t.Fatalf("a workspace naming no coordinator: lead's Done for you lists %+v", rows)
		}
		var told api.NotificationListOut
		w.lead.Call("notification.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &told)
		for _, n := range told.Notifications {
			if n.Coordinator || n.Kind == "coordinator_acted" {
				t.Fatalf("a workspace naming no coordinator: lead is told %+v", n)
			}
		}
		var d api.Digest
		w.coord.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		if d.Coordinators != "" {
			t.Fatalf("a workspace naming no coordinator: the digest says %q", d.Coordinators)
		}
		var out api.NeedsGetOut
		w.lc.Call("needs.get", apitest.P{}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		if out.Counts.Decide != 0 || out.Counts.Approve != 0 || w.approves(w.lc, a) {
			t.Fatalf("a workspace naming no coordinator: lead-coord's needs.get counts %d to decide, %d to approve", out.Counts.Decide, out.Counts.Approve)
		}
		if got := w.view(); got != nil {
			t.Fatalf("a workspace naming no coordinator: session.start's coordinating is %+v, want none", got)
		}
	})
}

// doneFor is c's FYI rows from "Done for you by coordinators".
func doneFor(t *testing.T, c *apitest.Client) []api.CheckRow {
	t.Helper()
	var out api.NeedsGetOut
	c.Call("needs.get", apitest.P{"section": api.SectionFYI}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
	var rows []api.CheckRow
	for _, s := range out.Sections {
		for _, r := range s.Checks {
			if r.Source == api.CheckDoneForYou {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

// TestDoneForYouApprovers (design section 3; the 02 Dec ruling): a
// coordinator's approval of a proposal shows in Done for you to pam, a
// member who could have approved it, though she is no admin and no
// assignee of its ticket; vic, a viewer, could not and sees none.
func TestDoneForYouApprovers(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		pam := w.Human("pam", apitest.Member, apitest.PA)
		vic := w.Human("vic", apitest.Viewer, apitest.PA)
		key := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.name(nil)
		w.lc.Call("ticket.transition", w.params(key), w.approval(key)).WantStatus(t, http.StatusOK)
		if rows := doneFor(t, pam); len(rows) != 1 || rows[0].Object != key || rows[0].Actor != "lead-coord" {
			t.Fatalf("pam's Done for you lists %+v, want lead-coord's approval of %s", rows, key)
		}
		if rows := doneFor(t, vic); len(rows) != 0 {
			t.Fatalf("vic, a viewer, sees Done for you %+v", rows)
		}
	})
}

// TestCoordinatorDenyNeedsMove (the L2 review rulings, part 1): a
// coordinator denies only a proposal it could approve. With close off, its
// deny of a proposal to Won't fix a ticket is refused human_only and the
// proposal stays pending; with close on the deny passes, marked. A send
// back of a ticket it held is its own work: with own_work off its deny is
// refused, with own_work on it passes.
func TestCoordinatorDenyNeedsMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newCoordWorld(t, engine)
		deny := func(key string) *apitest.Response {
			return w.lc.Call("proposal.deny", apitest.P{"key": key}, body{"idempotency_key": w.key("deny"), "reason": "Not this quarter."})
		}
		drop := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": w.tk}, wontFix(1))
		w.name(body{"close": false})
		deny(drop).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if s := w.state(drop); s != "pending" {
			t.Fatalf("%s is %s after a deny refused with close off, want pending", drop, s)
		}
		w.name(nil)
		deny(drop).WantSuccess(t)
		if s := w.state(drop); s != "denied" || !w.marked("proposal.denied") {
			t.Fatalf("%s is %s after the coordinator's deny with close on, marked %v; want denied, marked", drop, s, w.marked("proposal.denied"))
		}

		// A ticket lead-coord held, then sent back along a people-only edge
		// (review_moves): the send back is its own work.
		cfg, v := w.config(apitest.PA)
		wf := cfg["workflow"].(map[string]any)
		wf["transitions"] = append(wf["transitions"].([]any), body{"from": []any{"in-progress"}, "to": "backlog", "guards": body{"human_only": true}})
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("cfg"), "expected_version": v, "config": cfg}).
			WantStatus(t, http.StatusOK)
		held := w.ticket("Held by the coordinator")
		state := func(s string) {
			_, n, _ := strings.Cut(held, "-")
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?", s, w.WS(apitest.PA), n); err != nil {
				t.Fatal(err)
			}
		}
		state("ready")
		w.lc.Call("claim.take", apitest.P{"key": held}, body{}).WantSuccess(t)
		w.lc.Call("claim.release", apitest.P{"key": held}, body{}).WantSuccess(t)
		state("in-progress")
		var tk api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": held}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		back := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": held}, body{"to": "backlog", "expected_version": tk.Ticket.Version})
		w.name(body{"own_work": false})
		deny(back).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if s := w.state(back); s != "pending" {
			t.Fatalf("%s is %s after a deny of its own work refused with own_work off, want pending", back, s)
		}
		w.name(nil)
		deny(back).WantSuccess(t)
		if s := w.state(back); s != "denied" {
			t.Fatalf("%s is %s after the coordinator's deny with own_work on, want denied", back, s)
		}

		// A send back of a ticket it never held is not its own work
		// (ticket.WorkedOn, which app wires): with own_work off its deny passes.
		other := w.ticket("Never held")
		_, n, _ := strings.Cut(other, "-")
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE ticket SET state = 'in-progress' WHERE workspace_id = ? AND number = ?", w.WS(apitest.PA), n); err != nil {
			t.Fatal(err)
		}
		w.lead.Call("ticket.get", apitest.P{"key": other}, nil).WantStatus(t, http.StatusOK).JSON(t, &tk)
		sent := w.proposed(w.coord, apitest.PA, "ticket.transition", map[string]string{"key": other}, body{"to": "backlog", "expected_version": tk.Ticket.Version})
		w.name(body{"own_work": false})
		deny(sent).WantSuccess(t)
		if s := w.state(sent); s != "denied" {
			t.Fatalf("%s is %s after a deny of a ticket it never held with own_work off, want denied", sent, s)
		}
	})
}
