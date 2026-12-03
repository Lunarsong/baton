package proposal_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// arcs creates n arcs in PA as lead, by key.
func (w *world) arcs(n int) []string {
	w.t.Helper()
	var keys []string
	for i := 0; i < n; i++ {
		var out api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc",
			"title": "An arc the focus ranks"}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
		keys = append(keys, out.Ticket.Key)
	}
	return keys
}

// focusOf reads PA's focus row: its version and the proposal it names.
func (w *world) focusOf() (int64, string) {
	w.t.Helper()
	ws := w.WS(apitest.PA)
	return w.count("SELECT COALESCE(MAX(version), 0) FROM focus WHERE workspace_id = ?", ws),
		w.text("SELECT COALESCE(MAX(proposal), '') FROM focus WHERE workspace_id = ?", ws)
}

// TestAgentProposesFocus (arcs plan, sections 2, 4 and 7; R218, arcs
// B1-G6; guard focus_propose_only): coord-f at the arcs permission's
// propose only level dry-runs a focus, is refused saving it directly, and
// proposes it; an agent below propose only is refused proposing,
// scope_missing naming arcs_propose (R256). The proposal reads as the
// focus it sets, waits under Approve for a person at edit and not for a
// member below it, and is stale once the focus moves. lead's changed body
// is proposal_mismatch; dev, a member at edit, approves the identical
// body, and the focus row and its focus.changed name the proposal, so
// focus replay rebuilds the row.
func TestAgentProposesFocus(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(2)
		dev := w.Human("dev", apitest.Member, apitest.PA)
		other := w.Human("ann", apitest.Member, apitest.PA)
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev"}, body{"expected_version": 1, "arcs": "edit"}).
			WantStatus(t, http.StatusOK)
		coord := w.Agent("coord-f", "box-f", "coordinator", apitest.WithScopes("read", "write", "propose", "arcs_propose"))
		f := body{"expected_version": 0, "next": []body{{"arc": k[0]}, {"arc": k[1]}}}
		coord.Call("focus.validate", apitest.P{"ws": apitest.PA}, f).WantStatus(t, http.StatusOK)
		coord.Call("focus.change", apitest.P{"ws": apitest.PA}, f).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)

		// Below propose only: coord-1 holds propose but no arcs level, and
		// a focus proposal's scope is arcs_propose (R256), checked at
		// stage 2a.
		p := w.propose(w.coord, apitest.PA, "focus.change", nil, f).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		if !strings.HasPrefix(p.Detail, "proposal.create of focus.change needs the arcs_propose scope;") {
			t.Errorf("coord-1's refusal: %s", p.Detail)
		}
		key := w.proposed(coord, apitest.PA, "focus.change", nil, f)
		if got := w.get(w.lead, key).What; got != "Set PA's focus: Now none; Next "+k[0]+", "+k[1]+"; paused none" {
			t.Errorf("the proposal's line: %q", got)
		}
		owed := func(c *apitest.Client) bool {
			var out api.OwedListOut
			c.Call("owed.list", apitest.P{"section": "approve"}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Rows {
				if r.Object == key {
					return true
				}
			}
			return false
		}
		// coord-f's responsible person lead owes it (R406); dev, at edit,
		// may approve it and finds it under Approve's quiet line.
		quiet := func(c *apitest.Client) bool {
			var out api.NeedsGetOut
			c.CallQuery("needs.get", nil, url.Values{"section": {"approve"}, "others": {"true"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, s := range out.Sections {
				for _, r := range s.Rows {
					if r.Object == key {
						return true
					}
				}
			}
			return false
		}
		if !owed(w.lead) || owed(dev) || owed(other) || !quiet(dev) || quiet(other) {
			t.Errorf("Approve: lead owes %s %v; dev at edit owes it %v, sees it quietly %v; ann below it owes it %v, sees it %v", key,
				owed(w.lead), owed(dev), quiet(dev), owed(other), quiet(other))
		}
		other.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusNotFound)
		dev.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK)

		changed := w.approval(key)
		changed["next"] = []body{{"arc": k[1]}}
		w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, changed).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		other.Call("focus.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if v, _ := w.focusOf(); v != 0 || w.get(w.lead, key).State != "pending" {
			t.Fatalf("after the refusals: focus version %d, %s %s", v, key, w.get(w.lead, key).State)
		}
		dev.Call("focus.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
		if v, named := w.focusOf(); v != 1 || named != key {
			t.Errorf("the focus row: version %d, proposal %q; want 1, %s", v, named, key)
		}
		if got := w.get(w.lead, key); got.State != "approved" {
			t.Errorf("%s after dev's approval: %s", key, got.State)
		}
		payload := w.text("SELECT payload FROM event WHERE workspace_id = ? AND type = 'focus.changed'", w.WS(apitest.PA))
		var pl struct{ Proposal, ProposedBy string }
		if err := json.Unmarshal([]byte(payload), &pl); err != nil || pl.Proposal != key {
			t.Errorf("focus.changed: %s (%v)", payload, err)
		}
		// focus.get's history names the proposal and its proposer for the
		// version its approval wrote, by its approver (R257 G3), and
		// neither for a change made directly.
		history := func() []string {
			t.Helper()
			var g api.FocusGetOut
			w.lead.Call("focus.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
			var out []string
			for _, v := range g.History {
				out = append(out, fmt.Sprintf("%d by %s, proposal %q by %q", v.Version, v.By, v.Proposal, v.Proposer))
			}
			return out
		}
		approved := fmt.Sprintf("1 by dev, proposal %q by %q", key, "coord-f")
		if got := history(); !slices.Equal(got, []string{approved}) {
			t.Errorf("focus.get's history after dev approved %s: %q; want %q", key, got, approved)
		}

		// A second proposal over version 0 is stale once the focus moved.
		stale := w.proposed(coord, apitest.PA, "focus.change", nil, body{"expected_version": 1, "next": []body{{"arc": k[1]}}})
		w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, body{"expected_version": 1, "idempotency_key": w.key("move")}).WantStatus(t, http.StatusOK)
		if !w.get(w.lead, stale).Stale {
			t.Errorf("%s is not stale after the focus moved", stale)
		}
		if got, want := history(), []string{`2 by lead, proposal "" by ""`, approved}; !slices.Equal(got, want) {
			t.Errorf("focus.get's history after lead's own change: %q; want %q", got, want)
		}
		w.Check(t)
	})
}

// TestFocusProposerNeedsNoPropose (R256, arcs B1-G35; plan section 2): a
// focus proposal needs the arcs permission at propose only or above, not
// the propose scope, as proposal.create reads the operation before it
// checks scopes. coord-a, holding arcs_propose and no propose, proposes a
// focus, and dev, a member at edit, approves it: its proposer still stands
// behind it while a live connection holds an arcs level. Every other
// operation keeps the propose scope: coord-a's config.change proposal is
// refused scope_missing naming propose.
func TestFocusProposerNeedsNoPropose(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(1)
		dev := w.Human("dev", apitest.Member, apitest.PA)
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "dev"}, body{"expected_version": 1, "arcs": "edit"}).
			WantStatus(t, http.StatusOK)
		coord := w.Agent("coord-a", "box-a", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))

		cfg, v := w.labelsConfig(apitest.PA, "design")
		p := w.propose(coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}).
			WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		if !strings.HasPrefix(p.Detail, "proposal.create needs the propose scope;") {
			t.Errorf("coord-a's config.change refusal: %s", p.Detail)
		}
		key := w.proposed(coord, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[0]}}})
		if got := w.get(dev, key); got.ProposerGone {
			t.Errorf("%s reads proposer gone while coord-a's connection holds arcs_propose", key)
		}
		dev.Call("focus.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
		if v, named := w.focusOf(); v != 1 || named != key {
			t.Errorf("the focus row: version %d, proposal %q; want 1, %s", v, named, key)
		}
		w.Check(t)
	})
}

// TestPersonProposesFocusOnWeb (R259, arcs B2-G13; plan section 2): ann,
// a member at the arcs permission's propose only level, proposes a focus
// change from the web, and dev, a member at edit, approves it: a person
// stands behind a focus proposal while a member at propose only or above,
// with no connection, and not once lowered below it. Every other operation
// keeps its rules: ann's web session proposing config.change is refused
// access_required, as before, and bo, a member below propose only, is
// refused arcs_permission_required. The agent's path is
// TestAgentProposesFocus's.
func TestPersonProposesFocusOnWeb(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(1)
		dev := w.Human("dev", apitest.Member, apitest.PA)
		ann := w.Human("ann", apitest.Member, apitest.PA)
		bo := w.Human("bo", apitest.Member, apitest.PA)
		for handle, level := range map[string]string{"dev": "edit", "ann": "propose"} {
			w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, body{"expected_version": 1, "arcs": level}).
				WantStatus(t, http.StatusOK)
		}
		f := body{"expected_version": 0, "next": []body{{"arc": k[0]}}}

		cfg, v := w.labelsConfig(apitest.PA, "design")
		p := w.propose(ann, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}).
			WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		if p.Detail != "proposal.create does not accept a web session." {
			t.Errorf("ann's config.change proposal on the web: %s", p.Detail)
		}
		w.propose(bo, apitest.PA, "focus.change", nil, f).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)

		key := w.proposed(ann, apitest.PA, "focus.change", nil, f)
		if got := w.get(dev, key); got.ProposerGone {
			t.Errorf("%s reads proposer gone while ann is at propose only", key)
		}
		dev.Call("focus.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
		if v, named := w.focusOf(); v != 1 || named != key {
			t.Errorf("the focus row: version %d, proposal %q; want 1, %s", v, named, key)
		}

		// Lowered below propose only, ann no longer stands behind her
		// open proposal.
		second := w.proposed(ann, apitest.PA, "focus.change", nil, body{"expected_version": 1})
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "ann"}, body{"expected_version": 2, "arcs": "none"}).
			WantStatus(t, http.StatusOK)
		if got := w.get(dev, second); !got.ProposerGone {
			t.Errorf("%s does not read proposer gone once ann is below propose only", second)
		}
		w.Check(t)
	})
}

// TestPersonWithdrawsFocusOnWeb (R262, R264): ann, a member at the arcs
// permission's propose only level, reads her own focus proposal on the web
// in any state, lists it, and withdraws it while it is open; denying it
// stays with who may approve it. Someone else's focus proposal she neither
// reads, lists nor withdraws, and a proposal of any other operation is
// refused to her web session as stage 1 refuses an operation that does not
// list it: access_required. cy, its proposer, reads hers once approved and
// may no longer withdraw it.
func TestPersonWithdrawsFocusOnWeb(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(2)
		dev := w.Human("dev", apitest.Member, apitest.PA)
		ann := w.Human("ann", apitest.Member, apitest.PA)
		cy := w.Human("cy", apitest.Member, apitest.PA)
		for handle, level := range map[string]string{"dev": "edit", "ann": "propose", "cy": "propose"} {
			w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": handle}, body{"expected_version": 1, "arcs": level}).
				WantStatus(t, http.StatusOK)
		}
		listed := func(c *apitest.Client, state string) string {
			var out api.ProposalListOut
			c.CallQuery("proposal.list", nil, url.Values{"state": {state}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys []string
			for _, r := range out.Proposals {
				keys = append(keys, r.Key)
			}
			return strings.Join(keys, " ")
		}
		mine := w.proposed(ann, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[0]}}})
		theirs := w.proposed(cy, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[1]}}})
		cfg, v := w.labelsConfig(apitest.PA, "design")
		other := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})

		if got := w.get(ann, mine); got.Operation != "focus.change" || got.State != "pending" {
			t.Errorf("ann reads %s as %s, %s", mine, got.Operation, got.State)
		}
		if got := listed(ann, "pending"); got != mine {
			t.Errorf("ann lists %q; want %s alone", got, mine)
		}
		ann.Call("proposal.get", apitest.P{"key": theirs}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		ann.Call("proposal.get", apitest.P{"key": other}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)

		p := ann.Call("proposal.withdraw", apitest.P{"key": other}, body{"expected_version": 1}).
			WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		if p.Detail != "proposal.withdraw does not accept a web session." {
			t.Errorf("ann's withdrawal of %s on the web: %s", other, p.Detail)
		}
		ann.Call("proposal.withdraw", apitest.P{"key": theirs}, body{"expected_version": 1}).
			WantProblem(t, http.StatusForbidden, problem.CodeNotRaiser)
		ann.Call("proposal.deny", apitest.P{"key": mine}, body{"reason": "Not now"}).
			WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
		ann.Call("proposal.withdraw", apitest.P{"key": mine}, body{"expected_version": 1, "reason": "Superseded"}).WantStatus(t, http.StatusOK)
		if got := w.get(ann, mine); got.State != "withdrawn" {
			t.Errorf("ann reads %s after its withdrawal as %s", mine, got.State)
		}
		if got := listed(ann, "withdrawn"); got != mine {
			t.Errorf("ann lists %q withdrawn; want %s alone", got, mine)
		}
		ann.Call("proposal.withdraw", apitest.P{"key": mine}, body{"expected_version": 2}).
			WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)

		dev.Call("focus.change", apitest.P{"ws": apitest.PA}, w.approval(theirs)).WantStatus(t, http.StatusOK)
		got := w.get(cy, theirs)
		if got.State != "approved" {
			t.Errorf("cy reads %s after its approval as %s", theirs, got.State)
		}
		cy.Call("proposal.withdraw", apitest.P{"key": theirs}, body{"expected_version": got.Version}).
			WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		w.Check(t)
	})
}

// TestFocusProposerWithdraws (R257): proposal.withdraw and proposal.collect
// need the scope their proposal's create needed, read once the proposal is.
// coord-a, at arcs_propose without propose, withdraws its own focus
// proposal, and collecting one gets the handler's refusal, not
// scope_missing. impl-1, with neither, is refused scope_missing naming
// arcs_propose for a focus proposal; for any other, propose
// (TestProposalLists).
func TestFocusProposerWithdraws(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(2)
		coord := w.Agent("coord-a", "box-a", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		k1 := w.proposed(coord, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[0]}}})
		k2 := w.proposed(coord, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[1]}}})

		p := w.impl.Call("proposal.withdraw", apitest.P{"key": k1}, body{"expected_version": 1}).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		if !strings.HasPrefix(p.Detail, "proposal.withdraw of focus.change needs the arcs_propose scope;") {
			t.Errorf("impl-1's withdrawal: %s", p.Detail)
		}
		coord.Call("proposal.withdraw", apitest.P{"key": k1}, body{"expected_version": 1, "reason": "Superseded"}).WantStatus(t, http.StatusOK)
		if got := w.get(coord, k1); got.State != "withdrawn" {
			t.Errorf("%s after its withdrawal: %s", k1, got.State)
		}
		p = coord.Call("proposal.collect", apitest.P{"key": k2}, body{}).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if !strings.Contains(p.Detail, "only an approved connection.add has an enrolment code to collect") {
			t.Errorf("coord-a's collect: %s", p.Detail)
		}
		w.Check(t)
	})
}

// TestFocusProposalChecked (R256, arcs B1-G37; guard proposed_rules): a
// focus proposal is checked by the focus's rules when it is made. One that
// lists an arc twice and names one that does not exist is refused 422
// focus_invalid, storing nothing, with the violations focus.change gives
// the same focus, each field under body. as the proposal names it.
func TestFocusProposalChecked(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(1)
		coord := w.Agent("coord-a", "box-a", "coordinator", apitest.WithScopes("read", "write", "arcs_propose"))
		f := body{"expected_version": 0, "next": []body{{"arc": k[0]}, {"arc": k[0]}, {"arc": "PA-999"}}}

		direct := w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, f).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		p := w.propose(coord, apitest.PA, "focus.change", nil, f).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		if len(direct.Violations) < 2 || len(p.Violations) != len(direct.Violations) {
			t.Fatalf("violations: proposed %+v; focus.change %+v", p.Violations, direct.Violations)
		}
		for i, v := range direct.Violations {
			if got := p.Violations[i]; got.Code != v.Code || got.Field != "body."+v.Field || got.Detail != v.Detail {
				t.Errorf("violation %d: proposed %+v; focus.change %+v", i, got, v)
			}
		}
		var list api.ProposalListOut
		coord.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Proposals) != 0 {
			t.Errorf("coord-a's refused proposal is stored: %+v", list.Proposals)
		}
		w.Check(t)
	})
}

// TestFocusApproverReads (R256, arcs B1-G36): an agent at the arcs
// permission's edit and approve level reads and lists the focus.change
// proposals it may approve, and no others: not coord-f's config.change
// proposal. An agent at edit alone reads neither, and coord-f, their
// proposer, still lists both.
func TestFocusApproverReads(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(1)
		coord := w.Agent("coord-f", "box-f", "coordinator", apitest.WithScopes("read", "write", "propose", "arcs_propose"))
		editor := w.Agent("edit-1", "box-e", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		approver := w.Agent("appr-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		key := w.proposed(coord, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[0]}}})
		cfg, v := w.labelsConfig(apitest.PA, "design")
		cfgKey := w.proposed(coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})

		listed := func(c *apitest.Client) string {
			var out api.ProposalListOut
			c.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys []string
			for _, r := range out.Proposals {
				keys = append(keys, r.Key)
			}
			return strings.Join(keys, " ")
		}
		if got := listed(approver); got != key {
			t.Errorf("appr-1 lists %q; want %s alone", got, key)
		}
		if got := w.get(approver, key); got.Operation != "focus.change" || got.State != "pending" {
			t.Errorf("appr-1 reads %s as %s, %s", key, got.Operation, got.State)
		}
		approver.Call("proposal.get", apitest.P{"key": cfgKey}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		if got := listed(editor); got != "" {
			t.Errorf("edit-1 lists %q; want none", got)
		}
		editor.Call("proposal.get", apitest.P{"key": key}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		if got := listed(coord); got != key+" "+cfgKey && got != cfgKey+" "+key {
			t.Errorf("coord-f lists %q; want %s and %s", got, key, cfgKey)
		}
		w.Check(t)
	})
}

// TestFocusApproverOwed (R257): an agent at the arcs permission's edit and
// approve finds the focus proposals it may approve under Approve, in
// needs.get and in its digest's owed rows, each named by key; not a
// config.change proposal, and an agent at edit finds none.
func TestFocusApproverOwed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(1)
		coord := w.Agent("coord-f", "box-f", "coordinator", apitest.WithScopes("read", "write", "propose", "arcs_propose"))
		editor := w.Agent("edit-1", "box-e", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		approver := w.Agent("appr-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		key := w.proposed(coord, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[0]}}})
		cfg, v := w.labelsConfig(apitest.PA, "design")
		w.proposed(coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})

		owed := func(c *apitest.Client) (needs, digest string) {
			var n api.NeedsGetOut
			c.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
			var keys []string
			for _, s := range n.Sections {
				for _, r := range s.Rows {
					if r.Kind == "proposal" {
						keys = append(keys, s.Section+" "+r.Object)
						// The row names its operation and reason in fields,
						// so the page reads no meaning from what's words
						// (R279, B-B3 and C-S2).
						if r.Operation != "focus.change" || r.Reason != "Reviews need their own label." {
							t.Errorf("%s's row: operation %q, reason %q; want focus.change and the proposal's reason", r.Object, r.Operation, r.Reason)
						}
					}
				}
			}
			var d api.Digest
			c.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			var rows []string
			for _, r := range d.Owed.Rows {
				if r.Proposal != "" {
					rows = append(rows, r.Why+" "+r.Proposal)
				}
			}
			return strings.Join(keys, ", "), strings.Join(rows, ", ")
		}
		if n, d := owed(approver); n != "approve "+key || d != "approve "+key {
			t.Errorf("appr-1's needs.get lists %q and its digest %q; want approve %s in each", n, d, key)
		}
		if n, d := owed(editor); n != "" || d != "" {
			t.Errorf("edit-1's needs.get lists %q and its digest %q; want none", n, d)
		}
		w.Check(t)
	})
}

// TestAgentApprovesFocusOnly (R218, arcs B1-G6; brief-cont32's ruling;
// guard proposal_floor): an agent whose session holds arcs_approve
// approves a focus.change proposal, and one at edit is refused,
// arcs_permission_required needed approve, the proposal left pending.
// The same arcs_approve agent is refused approving every other proposable
// operation: config.change with its pending proposal, and each other one
// named with it, 403 human_only: core refuses a floor write to an agent at
// stage 2a, and the hook refuses item.update, which is not one; the hook's
// own exception is held to the approval table's operations by
// TestAgentApprovesOnlyTableOperations.
func TestAgentApprovesFocusOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.arcs(1)
		coord := w.Agent("coord-f", "box-f", "coordinator", apitest.WithScopes("read", "write", "propose", "arcs_propose"))
		editor := w.Agent("edit-1", "box-e", "coordinator", apitest.WithScopes("read", "write", "arcs"))
		approver := w.Agent("appr-1", "box-p", "coordinator", apitest.WithScopes("read", "write", "arcs_approve"))
		key := w.proposed(coord, apitest.PA, "focus.change", nil, body{"expected_version": 0, "next": []body{{"arc": k[0]}}})

		p := editor.Call("focus.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeArcsPermissionRequired)
		if p.Extra["needed"] != "approve" || p.WhoCan == nil {
			t.Errorf("edit-1's refusal: needed %v, who_can %+v", p.Extra["needed"], p.WhoCan)
		}
		if v, _ := w.focusOf(); v != 0 || w.get(w.lead, key).State != "pending" {
			t.Fatalf("after edit-1's refusal: focus version %d, %s %s", v, key, w.get(w.lead, key).State)
		}
		approver.Call("focus.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
		if v, named := w.focusOf(); v != 1 || named != key || w.get(w.lead, key).State != "approved" {
			t.Errorf("after appr-1's approval: focus version %d naming %q, %s %s", v, named, key, w.get(w.lead, key).State)
		}

		cfg, v := w.labelsConfig(apitest.PA, "design")
		cfgKey := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		approver.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(cfgKey)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		// item.update is proposable and not a floor write (BAT-65): it
		// names an item appr-1 owns, so its own checks pass to the hook.
		var tk api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("t"), "title": "Totals wrong"}).
			WantStatus(t, http.StatusCreated).JSON(t, &tk)
		var it api.ItemAddOut
		w.lead.Call("item.add", apitest.P{"key": tk.Ticket.Key}, body{"idempotency_key": w.key("i"), "text": "Reproduce the bug", "owner": "appr-1"}).
			WantStatus(t, http.StatusCreated).JSON(t, &it)
		others := 0
		for _, s := range api.Specs() {
			// doc.save is the approval table's other row
			// (TestDocProposalApprovers).
			if !s.Proposable || s.Name == "focus.change" || s.Name == "config.change" || s.Name == "doc.save" {
				continue
			}
			params, example := apitest.Example(&s)
			if s.Name == "item.update" {
				params = apitest.P{"key": tk.Ticket.Key, "id": it.Item.ID}
			}
			if s.Name == "ticket.transition" {
				params = apitest.P{"key": tk.Ticket.Key}
			}
			b, ok := example.(map[string]any)
			if !ok {
				t.Fatalf("%s's example body: %T", s.Name, example)
			}
			b["proposal"] = cfgKey
			approver.Call(s.Name, params, b).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			others++
		}
		if others < 8 || w.get(w.lead, cfgKey).State != "pending" {
			t.Errorf("%d other proposable operations; %s is %s", others, cfgKey, w.get(w.lead, cfgKey).State)
		}
		if _, now := w.config(apitest.PA); now != v {
			t.Errorf("config version %d, was %d", now, v)
		}
		w.Check(t)
	})
}
