package needs_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/decision"
	"baton/internal/store"
	"baton/internal/testenv"
)

// quietLine is a section's count, its rows as kind and object, the For of
// each row, and its quiet line, in one string.
func quietLine(t *testing.T, out api.NeedsGetOut, name string) string {
	t.Helper()
	s := section(t, out, name)
	var fors []string
	for _, r := range s.Rows {
		fors = append(fors, r.For+"/"+r.OwedBy)
	}
	return fmt.Sprintf("%d %v %v; %d of %v", s.Count, names(s.Rows), fors, s.Others, s.OthersOf)
}

// setOthersMayAnswer sets PA's others_may_answer as lead.
func (w *world) setOthersMayAnswer(on bool) {
	w.t.Helper()
	w.editConfig(func(c map[string]any) { c["others_may_answer"] = on })
}

// editConfig changes PA's config as lead.
func (w *world) editConfig(edit func(map[string]any)) {
	w.t.Helper()
	var cfg struct {
		ConfigVersion int64          `json:"config_version"`
		Config        map[string]any `json:"config"`
	}
	w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &cfg)
	edit(cfg.Config)
	w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": cfg.ConfigVersion, "config": cfg.Config,
		"idempotency_key": w.key("config")}).WantStatus(w.t, http.StatusOK)
}

// approveRoles names the roles PA's human-only edges out of
// awaiting-approval allow: its approving edges.
func (w *world) approveRoles(roles ...string) {
	w.t.Helper()
	w.editConfig(func(c map[string]any) {
		wf := c["workflow"].(map[string]any)
		for _, x := range wf["transitions"].([]any) {
			e := x.(map[string]any)
			if g, _ := e["guards"].(map[string]any); g == nil || g["human_only"] != true || !slices.Contains(e["from"].([]any), any("awaiting-approval")) {
				continue
			}
			g, _ := e["guards"].(map[string]any)
			if g == nil {
				g = map[string]any{}
			}
			g["allowed_roles"] = roles
			e["guards"] = g
		}
	})
}

// TestNeedsMeWhoSeesWhat (R406, BAT-184): Decide counts a decision only
// for those it is addressed to, each row saying whom it is for; others who
// may still answer it get the quiet line, uncounted, and nothing while
// others_may_answer is off. An approval is owed by whoever sent the ticket
// for approval (an agent's responsible person) unless its edge names
// roles; a proposal by its sender's person, unless its move names roles;
// anyone else who may approve gets the quiet line. owed.list and the
// counts agree. Guards owed_addressed, approval_asker and proposal_asker.
func TestNeedsMeWhoSeesWhat(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dLead := w.raise(w.impl, apitest.PA, apitest.LeadHandle, nil)
		dPat := w.raise(w.impl, apitest.PA, "pat", nil)
		dAny := w.raise(w.impl, apitest.PA, "any_human", nil)
		approval := w.awaitingApproval(apitest.PA, "Round invoice totals per line")
		tk := w.ticket(apitest.PA, "Login fails on the old browser")
		var g api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		var prop api.ProposalCreateOut
		w.coord.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "ticket.transition",
			"params": body{"key": tk}, "body": body{"to": "wont-fix", "expected_version": g.Ticket.Version, "fields": body{"wont_fix_reason": "A duplicate."}},
			"reason": "A duplicate."}).WantStatus(t, http.StatusCreated).JSON(t, &prop)

		lead, pat := needs(t, w.lead, nil), needs(t, w.pat, nil)
		for _, c := range []struct{ who, got, want string }{
			{"lead's Decide", quietLine(t, lead, api.SectionDecide),
				fmt.Sprintf("2 [decision %s decision %s] [you/lead you/any_human]; 1 of [pat]", dLead, dAny)},
			{"pat's Decide", quietLine(t, pat, api.SectionDecide),
				fmt.Sprintf("2 [decision %s decision %s] [you/pat you/any_human]; 1 of [lead]", dPat, dAny)},
			{"lead's Approve", quietLine(t, lead, api.SectionApprove),
				fmt.Sprintf("2 [proposal %s approval %s] [person/ you/lead]; 0 of []", prop.Proposal.Key, approval)},
			{"pat's Approve", quietLine(t, pat, api.SectionApprove), "0 [] []; 2 of [lead]"},
		} {
			if c.got != c.want {
				t.Errorf("%s: %s; want %s", c.who, c.got, c.want)
			}
		}
		// Two people's counts: each counts only what is asked of them.
		if l, p := lead.Counts, pat.Counts; l.Decide != 2 || l.Approve != 2 || p.Decide != 2 || p.Approve != 0 {
			t.Errorf("counts: lead %+v, pat %+v", l, p)
		}
		// needs.get's others pages Approve's quiet line, whose Show opens it
		// in place, never counted: each row for lead. Sent without its
		// section, it is refused.
		var po api.NeedsGetOut
		w.pat.CallQuery("needs.get", nil, map[string][]string{"section": {"approve"}, "others": {"true"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &po)
		if got, want := quietLine(t, po, api.SectionApprove), fmt.Sprintf("0 [proposal %s approval %s] [/lead /lead]; 2 of [lead]", prop.Proposal.Key, approval); got != want ||
			po.Counts.Approve != 0 {
			t.Errorf("pat's needs.get others: %s, counts %+v; want %s", got, po.Counts, want)
		}
		w.pat.CallQuery("needs.get", nil, map[string][]string{"others": {"true"}}, nil).WantStatus(t, http.StatusBadRequest)
		// owed.list and decision.list's waiting_on=me agree; others lists
		// the quiet ones alone.
		if o := owed(t, w.pat, nil); len(o.Rows) != 2 {
			t.Errorf("pat's owed.list: %v", names(o.Rows))
		}
		list := func(c *apitest.Client, others string) string {
			var out api.DecisionListOut
			c.CallQuery("decision.list", nil, map[string][]string{"waiting_on": {"me"}, "others": {others}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys []string
			for _, r := range out.Decisions {
				keys = append(keys, r.Key+":"+r.WaitingFor)
			}
			return strings.Join(keys, " ")
		}
		if got, want := list(w.pat, "false")+" | "+list(w.pat, "true"), dPat+":answer "+dAny+":answer | "+dLead+":answer"; got != want {
			t.Errorf("pat's decision.list waiting_on=me, then others: %s; want %s", got, want)
		}

		// With others_may_answer off, nobody sees a decision they would be
		// refused on; approvals keep their quiet line.
		w.setOthersMayAnswer(false)
		if got, want := quietLine(t, needs(t, w.pat, nil), api.SectionDecide), fmt.Sprintf("2 [decision %s decision %s] [you/pat you/any_human]; 0 of []", dPat, dAny); got != want {
			t.Errorf("pat's Decide with others_may_answer off: %s; want %s", got, want)
		}
		if got := list(w.pat, "true"); got != "" {
			t.Errorf("pat's others with others_may_answer off: %s", got)
		}
		w.setOthersMayAnswer(true)

		// A role's decision counts for its holders, "as" the role; an
		// approval whose edge names a role is owed by its holders, and no
		// one else is shown it.
		rev := w.HumanWithRoles("rae", apitest.Member, []string{"reviewer"}, apitest.PA)
		dRole := w.raise(w.impl, apitest.PA, "role:reviewer", nil)
		w.approveRoles("reviewer")
		rae := needs(t, rev, nil)
		if got, want := quietLine(t, rae, api.SectionDecide), fmt.Sprintf("2 [decision %s decision %s] [you/any_human role/role:reviewer]; 2 of [lead pat]", dAny, dRole); got != want {
			t.Errorf("rae's Decide: %s; want %s", got, want)
		}
		if got, want := quietLine(t, rae, api.SectionApprove), fmt.Sprintf("1 [approval %s] [role/role:reviewer]; 1 of [lead]", approval); got != want {
			t.Errorf("rae's Approve: %s; want %s", got, want)
		}
		if got, want := quietLine(t, needs(t, w.lead, nil), api.SectionApprove), fmt.Sprintf("1 [proposal %s] [person/]; 0 of []", prop.Proposal.Key); got != want {
			t.Errorf("lead's Approve with the edge naming reviewer: %s; want %s", got, want)
		}

		// An edge naming two roles: each holder's row names the role they
		// hold, rae's the second; pat, who holds neither, is shown it nowhere.
		w.approveRoles("owner", "reviewer")
		for _, c := range []struct{ who, got, want string }{
			{"rae's Approve", quietLine(t, needs(t, rev, nil), api.SectionApprove), fmt.Sprintf("1 [approval %s] [role/role:reviewer]; 1 of [lead]", approval)},
			{"lead's Approve", quietLine(t, needs(t, w.lead, nil), api.SectionApprove),
				fmt.Sprintf("2 [proposal %s approval %s] [person/ role/role:owner]; 0 of []", prop.Proposal.Key, approval)},
			{"pat's Approve", quietLine(t, needs(t, w.pat, nil), api.SectionApprove), "0 [] []; 1 of [lead]"},
		} {
			if c.got != c.want {
				t.Errorf("%s with the edge naming owner and reviewer: %s; want %s", c.who, c.got, c.want)
			}
		}

		// Escalated with others_may_answer off, a decision asked of one person
		// is the admins' too, as R50 refuses anyone else: lead counts the one
		// asked of pat, and pat never the one asked of lead.
		w.setOthersMayAnswer(false)
		late := body{"default": body{"option": "A", "deadline": w.Clock.NowMs() + (25 * time.Hour).Milliseconds(), "on_deadline": "escalate"}}
		toLead, toPat := w.raise(w.impl, apitest.PA, apitest.LeadHandle, late), w.raise(w.impl, apitest.PA, "pat", late)
		w.Clock.Advance(25*time.Hour + time.Second)
		w.RunJob(t, decision.JobName)
		l, p := fmt.Sprint(names(section(t, needs(t, w.lead, nil), api.SectionDecide).Rows)), fmt.Sprint(names(section(t, needs(t, w.pat, nil), api.SectionDecide).Rows))
		if !strings.Contains(l, toLead) || !strings.Contains(l, toPat) || strings.Contains(p, toLead) || !strings.Contains(p, toPat) {
			t.Errorf("escalated, others_may_answer off: lead's Decide %s, pat's %s; want both in lead's, %s alone in pat's", l, p, toPat)
		}

		// Delegated, then escalated with the delegate silent: the one it was
		// asked of and the admins may take it back and the delegate keeps its
		// final; with others_may_answer off nobody else is shown it, as R50
		// refuses them.
		// impl-1's session has reached its 24-hour limit; impl-2 raises it.
		sam := w.Human("sam", apitest.Member, apitest.PA)
		impl2 := w.Agent("impl-2", "box-b", "implementer", apitest.WithScopes("read", "write", "decide"))
		late = body{"default": body{"option": "A", "deadline": w.Clock.NowMs() + (25 * time.Hour).Milliseconds(), "on_deadline": "escalate"}}
		del := w.raise(impl2, apitest.PA, "pat", late)
		// Asked of the reviewers and pat, pat second, it is refused alike.
		var both api.DecisionRaiseOut
		impl2.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
			"addressees": []string{"role:reviewer", "pat"}, "question": "Which rounding applies to a refund?",
			"options": []any{body{"key": "A", "label": "Per line", "explanation": "Round each line.", "trade_off": "Matches the invoice"},
				body{"key": "B", "label": "On the total", "explanation": "Round the total.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the invoice."}, "fields": late}).WantStatus(t, http.StatusCreated).JSON(t, &both)
		var dg api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": del}, nil).WantStatus(t, http.StatusOK).JSON(t, &dg)
		w.pat.Call("decision.answer", apitest.P{"key": del}, body{"expected_version": dg.Decision.Version, "kind": "delegate", "delegate_to": "rae",
			"idempotency_key": w.key("delegate")}).WantStatus(t, http.StatusCreated)
		w.Clock.Advance(25*time.Hour + time.Second)
		w.RunJob(t, decision.JobName)
		for _, c := range []struct {
			who  string
			c    *apitest.Client
			want bool
		}{{"lead", w.lead, true}, {"pat", w.pat, true}, {"rae", rev, true}, {"sam", sam, false}} {
			rows := names(section(t, needs(t, c.c, nil), api.SectionDecide).Rows)
			if got := slices.Contains(rows, "decision "+del); got != c.want {
				t.Errorf("delegated to rae, escalated, others_may_answer off: %s in %s's Decide %v; want %v", del, c.who, got, c.want)
			}
			if got := slices.Contains(rows, "decision "+both.Decision.Key); got != c.want {
				t.Errorf("asked of role:reviewer and pat, escalated, others_may_answer off: in %s's Decide %v; want %v", c.who, got, c.want)
			}
		}
	})
}

// TestNeedsMeAskerWhoMayNotApprove (R406): an approval or a proposal whose
// asker may no longer approve it (made a viewer) is owed again by every
// person who may approve it, so neither waits uncounted on someone who
// cannot act on it.
func TestNeedsMeAskerWhoMayNotApprove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		sam := w.Human("sam", apitest.Member, apitest.PA)
		bot := w.Agent("coord-s", "box-s", "coordinator", apitest.RunBy("sam"), apitest.WithScopes("read", "write", "propose"))
		approval := w.ticket(apitest.PA, "Round invoice totals per line")
		w.move(w.lead, approval, "ready", nil)
		w.move(w.lead, approval, "in-progress", nil)
		w.move(w.lead, approval, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
		w.lead.ReviewFirst(t, w.pat, approval, "awaiting-approval")
		w.move(sam, approval, "awaiting-approval", nil)
		tk := w.ticket(apitest.PA, "Login fails on the old browser")
		var g api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": tk}, nil).WantStatus(t, http.StatusOK).JSON(t, &g)
		var prop api.ProposalCreateOut
		bot.Call("proposal.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("propose"), "operation": "ticket.transition",
			"params": body{"key": tk}, "body": body{"to": "wont-fix", "expected_version": g.Ticket.Version, "fields": body{"wont_fix_reason": "A duplicate."}},
			"reason": "A duplicate."}).WantStatus(t, http.StatusCreated).JSON(t, &prop)
		if got := quietLine(t, needs(t, w.lead, nil), api.SectionApprove); got != "0 [] []; 2 of [sam]" {
			t.Errorf("lead's Approve while sam may approve both: %s", got)
		}
		var m api.MemberGetOut
		w.lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": "sam"}, nil).WantStatus(t, http.StatusOK).JSON(t, &m)
		w.lead.Call("member.update", apitest.P{"ws": apitest.PA, "handle": "sam"}, body{"expected_version": m.Member.Version, "access": "viewer"}).
			WantStatus(t, http.StatusOK)
		want := fmt.Sprintf("[proposal %s approval %s]", prop.Proposal.Key, approval)
		for _, c := range []struct {
			who string
			c   *apitest.Client
		}{{"lead", w.lead}, {"pat", w.pat}} {
			s := section(t, needs(t, c.c, nil), api.SectionApprove)
			if got := fmt.Sprint(names(s.Rows)); got != want || s.Count != 2 || s.Others != 0 {
				t.Errorf("%s's Approve once sam is a viewer: %s; want 2 %s, none on the quiet line", c.who, quietLine(t, needs(t, c.c, nil), api.SectionApprove), want)
			}
		}
	})
}

// TestNeedsMeSeveralAddressees (R406 part 2): a decision addressed to lead
// and a role counts in Decide for lead and for each of the role's holders,
// each row naming its own part (owed_by) and the list whole (addressees);
// pat, who may answer, gets the quiet line naming them both. Once one of
// them answers it, it leaves every Decide. Guard addressed_each.
func TestNeedsMeSeveralAddressees(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		rev := w.HumanWithRoles("rae", apitest.Member, []string{"reviewer"}, apitest.PA)
		var out api.DecisionRaiseOut
		w.impl.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("raise"), "kind": "technical",
			"addressees": []string{apitest.LeadHandle, "role:reviewer"}, "question": "With a discount code and a gift card, which applies first?",
			"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms"},
				body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
			"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
		key := out.Decision.Key
		decide := func(c *apitest.Client) (string, []string) {
			t.Helper()
			n := needs(t, c, nil)
			s := section(t, n, api.SectionDecide)
			var all []string
			for _, r := range s.Rows {
				all = append(all, r.Addressees...)
			}
			return quietLine(t, n, api.SectionDecide), all
		}
		for _, c := range []struct {
			who  string
			c    *apitest.Client
			want string
		}{
			{"lead", w.lead, fmt.Sprintf("1 [decision %s] [you/lead]; 0 of []", key)},
			{"rae", rev, fmt.Sprintf("1 [decision %s] [role/role:reviewer]; 0 of []", key)},
			{"pat", w.pat, "0 [] []; 1 of [lead role:reviewer]"},
		} {
			got, all := decide(c.c)
			if c.who != "pat" && !slices.Equal(all, []string{apitest.LeadHandle, "role:reviewer"}) {
				t.Errorf("%s's row's addressees: %v", c.who, all)
			}
			if got != c.want {
				t.Errorf("%s's Decide: %s; want %s", c.who, got, c.want)
			}
		}
		w.answer(rev, key)
		for _, c := range []*apitest.Client{w.lead, rev} {
			if got, _ := decide(c); got != "0 [] []; 0 of []" {
				t.Errorf("Decide after rae's answer: %s", got)
			}
		}
	})
}
