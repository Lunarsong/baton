package proposal_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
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

// TestProposalChangesNothing (follow-up plan, section 4: "Propose"): a
// proposal writes itself and its proposal.created, and nothing else. Its
// config, actor and member proposals leave the config, the actors
// and the memberships as they were, the instance stream untouched, and
// each proposal pending at version 1 until a human approves it. Guard
// proposal_inert.
func TestProposalChangesNothing(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa := w.WS(apitest.PA)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		configBefore := w.text("SELECT config FROM workspace WHERE id = ?", pa)
		actors := w.count("SELECT COUNT(*) FROM actor")
		members := w.text("SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", pa, w.ActorID("impl-1"))
		connections := w.count("SELECT COUNT(*) FROM connection")
		instance, paHead := w.head(0), w.head(pa)

		keys := []string{
			w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}),
			w.proposed(w.coord, apitest.PA, "agent.create", nil, body{"handle": "coord-2"}),
			w.proposed(w.coord, apitest.PA, "member.update", map[string]string{"handle": "impl-1"},
				body{"expected_version": 1, "roles": []string{"implementer", "reviewer"}}),
		}
		if !slices.Equal(keys, []string{"PA-P1", "PA-P2", "PA-P3"}) {
			t.Fatalf("keys %v", keys)
		}
		if got := w.text("SELECT config FROM workspace WHERE id = ?", pa); got != configBefore {
			t.Fatalf("the config changed")
		}
		if n := w.count("SELECT COUNT(*) FROM actor"); n != actors {
			t.Fatalf("%d actors, were %d", n, actors)
		}
		if n := w.count("SELECT COUNT(*) FROM actor WHERE handle = 'coord-2'"); n != 0 {
			t.Fatalf("coord-2 exists before any approval")
		}
		if got := w.text("SELECT role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?", pa, w.ActorID("impl-1")); got != members {
			t.Fatalf("impl-1's roles changed: %s", got)
		}
		if n := w.count("SELECT COUNT(*) FROM connection"); n != connections {
			t.Fatalf("connections changed")
		}
		if ev := w.events(0, instance); len(ev) != 0 {
			t.Fatalf("instance events %v", ev)
		}
		if ev := w.events(pa, paHead); !slices.Equal(ev, []string{"proposal.created", "proposal.created", "proposal.created"}) {
			t.Fatalf("PA events %v", ev)
		}
		for _, k := range keys {
			p := w.get(w.lead, k)
			if p.State != "pending" || p.Version != 1 || p.Decided != nil || p.Proposed.By.Handle != "coord-1" ||
				p.Proposed.By.Credential != "session_token" || p.Proposed.By.HostLabel != "box-k" {
				t.Fatalf("%s: %+v", k, p)
			}
		}
		// The first approval is what applies it.
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval("PA-P1")).WantStatus(t, http.StatusOK)
		if got := w.text("SELECT config FROM workspace WHERE id = ?", pa); !strings.Contains(got, `"design"`) {
			t.Fatalf("the approved config: %s", got)
		}
		w.Check(t)
	})
}

// TestAgentCannotApproveWithProposal (follow-up plan, section 4): approval
// is the operation itself, whose floor and access are unchanged. The
// proposing agent sending it with the proposal is refused 403 human_only,
// exactly (subtest agent), and a member who is no admin as access_required
// (subtest member), both before the proposal is read: it stays pending,
// and nothing is applied. Guards floor_op, cred_kind and access_level
// (core's); with those off, the hook's own check (proposal_floor) still
// refuses the agent.
func TestAgentCannotApproveWithProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev", apitest.Member, apitest.PA)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		unchanged := func(t *testing.T) {
			t.Helper()
			if _, now := w.config(apitest.PA); now != v {
				t.Fatalf("config version %d, was %d", now, v)
			}
			if got := w.get(w.lead, key); got.State != "pending" || got.Version != 1 {
				t.Fatalf("%s after the refusals: %+v", key, got)
			}
		}
		t.Run("agent", func(t *testing.T) {
			// Human-only exactly (plan section 4): core's floor refuses it
			// first, and with core's checks off the hook refuses it the
			// same way.
			w.coord.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
			// The hook itself refuses an approver who is not a human on
			// the web, whatever reaches it.
			pr := w.coord.Call("agent.create", nil, body{"handle": "coord-2", "proposal": key})
			if pr.Status != http.StatusForbidden {
				t.Fatalf("coord-1's agent.create: %d %s", pr.Status, pr.Body)
			}
			if n := w.count("SELECT COUNT(*) FROM actor WHERE handle = 'coord-2'"); n != 0 {
				t.Fatalf("coord-2 was created")
			}
			unchanged(t)
		})
		t.Run("member", func(t *testing.T) {
			dev.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusForbidden, problem.CodeAccessRequired)
			unchanged(t)
		})
		w.Check(t)
	})
}

// TestProposalBodyMustMatch (follow-up plan, section 4): an approval whose
// body is not the one proposed, or whose operation is another, is 422
// proposal_mismatch, and applies nothing; the body as proposed applies.
// Guard proposal_mismatch.
func TestProposalBodyMustMatch(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		changed := w.approval(key)
		other, _ := w.labelsConfig(apitest.PA, "security")
		changed["config"] = other
		p := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, changed).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		if p.Extra["proposal"] != key {
			t.Fatalf("mismatch names %v", p.Extra["proposal"])
		}
		if _, now := w.config(apitest.PA); now != v {
			t.Fatalf("a changed body was applied: config version %d", now)
		}
		// Another operation naming the proposal.
		w.lead.Call("agent.create", nil, body{"handle": "coord-2", "proposal": key, "idempotency_key": w.key("pc")}).
			WantProblem(t, http.StatusUnprocessableEntity, problem.CodeProposalMismatch)
		if n := w.count("SELECT COUNT(*) FROM actor WHERE handle = 'coord-2'"); n != 0 {
			t.Fatalf("coord-2 was created")
		}
		// An unknown proposal.
		b := w.approval(key)
		b["proposal"] = "PA-P9"
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeInvalidReference)
		if got := w.get(w.lead, key); got.State != "pending" {
			t.Fatalf("%s: %s", key, got.State)
		}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantStatus(t, http.StatusOK)
		if cfgNow, now := w.config(apitest.PA); now != v+1 || !slices.Contains(cfgNow["labels"].([]any), any("design")) {
			t.Fatalf("approved: version %d, labels %v", now, cfgNow["labels"])
		}
		w.Check(t)
	})
}

// TestProposalApprovalRunsAsHuman (follow-up plan, section 7): an approval
// runs as the approving human, and records proposal.approved naming the
// proposer and the operation's own event, for a workspace operation
// (config.change) and an instance one (agent.create). Guard
// proposal_attribution.
func TestProposalApprovalRunsAsHuman(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa := w.WS(apitest.PA)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		k1 := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		k2 := w.proposed(w.coord, apitest.PA, "agent.create", nil, body{"handle": "coord-2", "display_name": "Coordinator two"})
		var ch api.ConfigChangeOut
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(k1)).WantStatus(t, http.StatusOK).JSON(t, &ch)
		var pc api.AgentCreateOut
		w.lead.Call("agent.create", nil, w.approval(k2)).WantStatus(t, http.StatusCreated).JSON(t, &pc)
		if pc.Agent.Handle != "coord-2" {
			t.Fatalf("agent.create: %+v", pc)
		}
		coordID := w.ActorID("coord-1")
		for _, c := range []struct {
			key, stream, typ string
			seq              int64
			ws               int64
		}{{k1, "PA", "config.changed", ch.EventSeq, pa}, {k2, "instance", "agent.created", pc.EventSeq, 0}} {
			// The operation's event is the human's.
			actor := w.text("SELECT actor FROM event WHERE workspace_id = ? AND seq = ? AND type = ?", c.ws, c.seq, c.typ)
			var a api.Actor
			if err := json.Unmarshal([]byte(actor), &a); err != nil || a.Handle != apitest.LeadHandle || a.Credential != "web_session" {
				t.Fatalf("%s's %s actor: %s", c.key, c.typ, actor)
			}
			// proposal.approved names the proposer and that event.
			var pl struct {
				Key, Operation, Proposer, ProposedBy, ResultStream, ResultType string
				ResultSeq                                                      int64
			}
			var rows []string
			r, err := w.Store().R.QueryContext(context.Background(), "SELECT payload FROM event WHERE workspace_id = ? AND type = 'proposal.approved' ORDER BY seq", pa)
			if err != nil {
				t.Fatal(err)
			}
			for r.Next() {
				var s string
				_ = r.Scan(&s)
				rows = append(rows, s)
			}
			r.Close()
			found := false
			for _, s := range rows {
				var x map[string]any
				_ = json.Unmarshal([]byte(s), &x)
				if x["key"] != c.key {
					continue
				}
				found = true
				pl.Key, _ = x["key"].(string)
				pl.Proposer, _ = x["proposer"].(string)
				pl.ProposedBy, _ = x["proposed_by"].(string)
				pl.ResultStream, _ = x["result_stream"].(string)
				pl.ResultType, _ = x["result_type"].(string)
				f, _ := x["result_seq"].(float64)
				pl.ResultSeq = int64(f)
			}
			if !found || pl.Proposer != "coord-1" || pl.ProposedBy != coordID || pl.ResultStream != c.stream || pl.ResultSeq != c.seq ||
				pl.ResultType != c.typ {
				t.Fatalf("%s's proposal.approved: %+v (want %s seq %d)", c.key, pl, c.stream, c.seq)
			}
			got := w.get(w.lead, c.key)
			if got.State != "approved" || got.Decided == nil || got.Decided.By.Handle != apitest.LeadHandle || got.ResultSeq != c.seq || got.Version != 2 {
				t.Fatalf("%s: %+v", c.key, got)
			}
		}
		w.Check(t)
	})
}

// TestProposalConsumedOnce (follow-up plan, section 4: approve and deny
// share the lock, so the second gets request_closed): a proposal is
// approved once; a later approval, or one after a denial or a withdrawal,
// is 409 request_closed and applies nothing; of two racing approvals one
// applies. Guard proposal_once.
func TestProposalConsumedOnce(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		pa := w.WS(apitest.PA)
		// Approve, then approve again: the hook refuses it before the
		// version check would.
		cfg0, v0 := w.labelsConfig(apitest.PA, "docs-site")
		k1 := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v0, "config": cfg0})
		again := w.approval(k1)
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(k1)).WantStatus(t, http.StatusOK)
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, again).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		w.lead.Call("proposal.deny", apitest.P{"key": k1}, body{"reason": "Too late"}).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		// Deny, then approve.
		cfg, v := w.labelsConfig(apitest.PA, "design")
		k2 := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		ab := w.approval(k2)
		w.lead.Call("proposal.deny", apitest.P{"key": k2}, body{"reason": "Not before the release"}).WantStatus(t, http.StatusOK)
		p := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, ab).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		if p.Extra["state"] != "denied" {
			t.Fatalf("state %v", p.Extra["state"])
		}
		if _, now := w.config(apitest.PA); now != v {
			t.Fatalf("a denied proposal was applied")
		}
		// Withdraw, then approve.
		k3 := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		ab = w.approval(k3)
		w.impl.Call("proposal.withdraw", apitest.P{"key": k3}, body{"expected_version": 1}).WantStatus(t, http.StatusForbidden)
		w.coord.Call("proposal.withdraw", apitest.P{"key": k3}, body{"expected_version": 1, "reason": "Superseded"}).WantStatus(t, http.StatusOK)
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, ab).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		if _, now := w.config(apitest.PA); now != v {
			t.Fatalf("a withdrawn proposal was applied")
		}
		// Two racing approvals of one proposal: one applies, the other is
		// refused by the hook (stage 7) before its stale version would be.
		cfg4, v4 := w.labelsConfig(apitest.PA, "release")
		k4 := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v4, "config": cfg4})
		a1, a2 := w.approval(k4), w.approval(k4)
		var wg sync.WaitGroup
		res := make([]*apitest.Response, 2)
		for i, b := range []body{a1, a2} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res[i] = w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, b)
			}()
		}
		wg.Wait()
		ok, closed := 0, 0
		for _, r := range res {
			switch {
			case r.Status == http.StatusOK:
				ok++
			case r.Status == http.StatusConflict && strings.Contains(string(r.Body), problem.CodeRequestClosed):
				closed++
			default:
				t.Fatalf("a racing approval: %d %s", r.Status, r.Body)
			}
		}
		if _, now := w.config(apitest.PA); ok != 1 || closed != 1 || now != v4+1 ||
			w.count("SELECT COUNT(*) FROM event WHERE workspace_id = ? AND type = 'proposal.approved'", pa) != 2 {
			t.Fatalf("%d approvals applied, %d closed; config version %d", ok, closed, now)
		}
		w.Check(t)
	})
}

// TestNotProposable (follow-up plan, section 4 and ruling 6): no proposal
// may give admin access (422 not_proposable), and an operation outside the
// proposable set, person.create among them, is refused by the schema; none
// is stored. Guard proposable_set.
func TestNotProposable(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		for _, c := range []struct {
			op     string
			params map[string]string
			b      body
		}{
			{"member.update", map[string]string{"handle": "impl-1"}, body{"expected_version": 1, "access": "admin"}},
			{"member.add", nil, body{"handle": "impl-1", "access": "admin"}},
		} {
			w.propose(w.coord, apitest.PA, c.op, c.params, c.b).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeNotProposable)
		}
		for _, op := range []string{"ticket.create", "person.create"} {
			r := w.propose(w.coord, apitest.PA, op, nil, body{"title": "x", "handle": "pat"})
			if r.Status != http.StatusBadRequest && r.Status != http.StatusUnprocessableEntity {
				t.Fatalf("%s: %d %s", op, r.Status, r.Body)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
			t.Fatalf("%d proposals stored", n)
		}
		w.Check(t)
	})
}

// TestProposeScope (follow-up plan, ruling 9): proposing needs the propose
// scope, which write does not imply: impl-1's session, with read and
// write, gets 403 scope_missing; coord-1's proposes. Guards token_scope
// and propose_scope (core's).
func TestProposeScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		w.propose(w.impl, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg}).
			WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		if n := w.count("SELECT COUNT(*) FROM proposal"); n != 0 {
			t.Fatalf("impl-1 proposed")
		}
		w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		w.Check(t)
	})
}

// TestStaleConfigProposal (follow-up plan, section 2): a config proposal
// names the version it changes. Once the config moves, the card and the
// row say stale, and approving it is a version conflict that applies
// nothing; the proposal stays pending for a human to deny. A versioned
// operation proposed without expected_version is 428. Guard
// proposal_version.
func TestStaleConfigProposal(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		w.propose(w.coord, apitest.PA, "config.change", nil, body{"config": cfg}).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		if p := w.get(w.lead, key); p.Stale {
			t.Fatalf("stale before the config moved")
		}
		moved, _ := w.labelsConfig(apitest.PA, "security")
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": v, "config": moved}).WantStatus(t, http.StatusOK)
		if p := w.get(w.lead, key); !p.Stale || p.State != "pending" {
			t.Fatalf("after the move: stale %v, state %s", p.Stale, p.State)
		}
		var list api.ProposalListOut
		w.lead.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Proposals) != 1 || !list.Proposals[0].Stale {
			t.Fatalf("list: %+v", list)
		}
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, w.approval(key)).WantProblem(t, http.StatusConflict, problem.CodeVersionConflict)
		cfgNow, now := w.config(apitest.PA)
		if now != v+1 || slices.Contains(cfgNow["labels"].([]any), any("design")) {
			t.Fatalf("the stale proposal applied: version %d", now)
		}
		if p := w.get(w.lead, key); p.State != "pending" || p.Version != 1 {
			t.Fatalf("after the conflict: %+v", p)
		}
		w.lead.Call("proposal.deny", apitest.P{"key": key}, body{"reason": "Stale"}).WantStatus(t, http.StatusOK)
		w.Check(t)
	})
}

// TestConfigDiff (follow-up plan, section 2): a config proposal's card
// lists its changes path by path against the config in force, before and
// after. Guard proposal_diff.
func TestConfigDiff(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		labels := cfg["labels"].([]any)
		n := len(labels) - 1
		cfg["priorities"] = []any{"low", "normal", "high", "urgent", "critical"}
		before, _ := w.config(apitest.PA)
		key := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		p := w.get(w.lead, key)
		var paths []string
		for _, d := range p.Diff {
			paths = append(paths, d.Path)
			if d.Path == "labels["+itoa(n)+"]" && (d.Before != nil || d.After != "design") {
				t.Fatalf("labels: %+v", d)
			}
		}
		want := []string{"labels[" + itoa(n) + "]"}
		bp := before["priorities"].([]any)
		for i := range cfg["priorities"].([]any) {
			if i >= len(bp) || bp[i] != cfg["priorities"].([]any)[i] {
				want = append(want, "priorities["+itoa(i)+"]")
			}
		}
		if !slices.Equal(paths, want) {
			t.Fatalf("diff paths %v, want %v", paths, want)
		}
		w.Check(t)
	})
}

func itoa(n int) string { return strconv.Itoa(n) }

// TestProposalLists (follow-up plan, section 2): on the web proposal.list
// lists what the caller could approve, soonest expiry first; a session its
// actor's own. proposal.get is the proposer's, or on the web of who
// could approve it: a member or a viewer of the workspace gets the 404 of
// an unknown key (guard proposal_read_scope; finding r-14). A deny needs
// who could approve it (403 access_required); a withdrawal its proposer
// (403 not_raiser).
func TestProposalLists(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev", apitest.Member, apitest.PA)
		cfg, v := w.labelsConfig(apitest.PA, "design")
		k1 := w.proposed(w.coord, apitest.PA, "config.change", nil, body{"expected_version": v, "config": cfg})
		k2 := w.proposed(w.coord, apitest.PA, "agent.create", nil, body{"handle": "coord-2"})
		var list api.ProposalListOut
		w.lead.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 2 || list.Proposals[0].Key != k1 || list.Proposals[1].Key != k2 || list.Proposals[0].Proposer != "coord-1" ||
			list.Proposals[0].What != "Change PA's config: labels" || list.Proposals[1].What != "Create the agent coord-2" {
			t.Fatalf("lead's list: %+v", list)
		}
		dev.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 0 {
			t.Fatalf("dev may approve none: %+v", list)
		}
		w.coord.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 2 {
			t.Fatalf("coord-1's own: %+v", list)
		}
		w.impl.Call("proposal.list", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 0 {
			t.Fatalf("impl-1's own: %+v", list)
		}
		w.impl.Call("proposal.get", apitest.P{"key": k1}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		dev.Call("proposal.get", apitest.P{"key": k1}, nil).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		w.Human("vic", apitest.Viewer, apitest.PA).Call("proposal.get", apitest.P{"key": k1}, nil).
			WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		w.lead.Call("proposal.get", apitest.P{"key": k1}, nil).WantStatus(t, http.StatusOK)
		// Who may not read it gets the 404 of an unknown key from a deny too
		// (R251).
		if p := dev.Call("proposal.deny", apitest.P{"key": k1}, body{"reason": "No"}).WantProblem(t, http.StatusNotFound, problem.CodeNotFound); p.Detail != "Proposal "+k1+" was not found." {
			t.Errorf("the deny's refusal: %q", p.Detail)
		}
		w.impl.Call("proposal.withdraw", apitest.P{"key": k1}, body{"expected_version": 1}).WantProblem(t, http.StatusForbidden, problem.CodeScopeMissing)
		w.lead.Call("proposal.deny", apitest.P{"key": k1}, body{"reason": "Not before the release"}).WantStatus(t, http.StatusOK)
		p := w.get(w.coord, k1)
		if p.State != "denied" || p.DenyReason != "Not before the release" || p.Decided == nil || p.Decided.By.Handle != apitest.LeadHandle {
			t.Fatalf("denied: %+v", p)
		}
		w.coord.Call("proposal.list", apitest.P{"state": "denied"}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if list.Total != 1 || list.Proposals[0].Key != k1 {
			t.Fatalf("coord-1's denied: %+v", list)
		}
		w.Check(t)
	})
}

// TestConnectionCodeToProposerOnly (follow-up plan, ruling 7): lead's approval
// of a connection.add proposal adds the connection and withholds its enrolment
// code; only the proposer's session collects it, once, within an hour of
// the approval, in at most 1 KB, and the code enrols the connection. A collect
// an hour after the approval is 409 request_closed; so is a second
// collect. Another agent with the propose scope gets the 404 of an unknown
// proposal, and lead on the web is refused. Guard collect_once.
func TestConnectionCodeToProposerOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		other := w.Agent("coord-2", "box-j", "coordinator", apitest.WithScopes("read", "write", "propose"))
		coord1 := map[string]string{"handle": "coord-1"}
		add := func(host string) body {
			return body{"host_label": host, "workspaces": []string{apitest.PA}, "scopes": []string{"read", "write"},
				"responsible": apitest.LeadHandle}
		}
		collect := func(c *apitest.Client, key string) *apitest.Response {
			return c.Call("proposal.collect", apitest.P{"key": key}, body{"idempotency_key": w.key("collect")})
		}

		// An hour after its approval, the code can no longer be collected.
		late := w.proposed(w.coord, apitest.PA, "connection.add", coord1, add("box-n"))
		w.lead.Call("connection.add", w.params(late), w.approval(late)).WantStatus(t, http.StatusCreated)
		w.Advance(61 * time.Minute)
		collect(w.coord, late).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)

		key := w.proposed(w.coord, apitest.PA, "connection.add", coord1, add("box-m"))
		r := w.lead.Call("connection.add", w.params(key), w.approval(key)).WantStatus(t, http.StatusCreated)
		var added api.ConnectionAddOut
		r.JSON(t, &added)
		if added.EnrolmentCode != "" || added.EnrollCommand != "" || strings.Contains(string(r.Body), "bt_") || added.Connection.ID == "" {
			t.Fatalf("the approval's answer: %s", r.Body)
		}
		collect(other, key).WantProblem(t, http.StatusNotFound, problem.CodeNotFound)
		if lr := collect(w.lead, key); lr.Status < 400 || strings.Contains(string(lr.Body), "bt_") {
			t.Fatalf("lead's collect: %d %s", lr.Status, lr.Body)
		}
		r = collect(w.coord, key).WantStatus(t, http.StatusCreated)
		if len(r.Body) > 1024 {
			t.Errorf("proposal.collect's answer is %d bytes; the budget is 1 KB", len(r.Body))
		}
		var got api.ProposalCollectOut
		r.JSON(t, &got)
		if got.Connection.ID != added.Connection.ID || !strings.HasPrefix(got.EnrolmentCode, "bt_") || !strings.Contains(got.EnrollCommand, got.EnrolmentCode) ||
			!strings.Contains(got.EnrollCommand, "box-m") {
			t.Fatalf("the collected code: %s", r.Body)
		}
		collect(w.coord, key).WantProblem(t, http.StatusConflict, problem.CodeRequestClosed)
		if p := w.get(w.coord, key); p.CollectedAt == 0 || p.State != "approved" {
			t.Fatalf("after the collect: %+v", p)
		}
		// The code enrols the connection.
		w.Token(got.EnrolmentCode).Call("connection.enroll", nil, body{"install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "host_label": "box-m", "client_version": "1.0.0"}).
			WantStatus(t, http.StatusCreated)
		w.Check(t)
	})
}
