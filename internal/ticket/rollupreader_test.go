package ticket_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// holding raises, as lead, a decision that asks to and holds the ticket
// kid, with any further fields of the request, and returns its key.
func (w *world) holding(kid, to, urgency string, fields body) string {
	w.t.Helper()
	f := body{"blocks": []string{kid}, "urgency": urgency}
	for k, v := range fields {
		f[k] = v
	}
	var dec api.DecisionRaiseOut
	w.lead.Call("decision.raise", apitest.P{"ws": apitest.PA}, body{"kind": "technical", "addressee": to,
		"question": "With a discount code and a gift card, which applies first?",
		"options": []any{body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
			body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler"}},
		"recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."},
		"fields":         f}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &dec)
	return dec.Decision.Key
}

// TestRollupNamesTheReadersDecision (BAT-259; guard
// rollup_reader_decision): of the open decisions a blocked child waits on,
// the rollup names the most urgent the reader can answer, as their Decide
// lists it: asked of them, of a role they hold or of any person; an
// agent's by its handle or its acting role. A reader whom none asks, and a
// viewer, who answers none, reads the most urgent of them all.
func TestRollupNamesTheReadersDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev, vic := w.Human("dev-1", apitest.Member, apitest.PA), w.Human("vic", apitest.Viewer, apitest.PA)
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		rev := w.Agent("rev-1", "box-b", "reviewer", apitest.WithScopes("read", "write", "decide"))
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write", "decide"))
		people := []*apitest.Client{w.lead, dev, dee, vic}
		arc := w.arcIn("building", "Checkout redesign")
		kid := w.child(arc, "Gift card totals")
		named := func(when string, want ...string) {
			t.Helper()
			for i, c := range append(slices.Clone(people), rev, impl) {
				who := []string{"lead", "dev-1", "dee", "vic", "rev-1", "impl-1"}[i]
				got := w.get(c, arc, nil).Rollup.Blocked
				if len(got) != 1 || got[0] != (api.ArcBlockedChild{Key: kid, Decision: want[i]}) {
					t.Errorf("%s: %s reads blocked %+v; want %s waiting on %s", when, who, got, kid, want[i])
				}
				var s api.Snapshot
				c.CallQuery("snapshot.get", apitest.P{"key": arc}, nil, nil).WantStatus(t, http.StatusOK).JSON(t, &s)
				if !slices.Equal(s.Rollup.Blocked, got) {
					t.Errorf("%s: %s reads %+v in the snapshot; want ticket.get's %+v", when, who, s.Rollup.Blocked, got)
				}
				if i >= len(people) {
					continue
				}
				// Every decision here holds the one ticket, so whoever has
				// any in their Decide reads one of those.
				var n api.NeedsGetOut
				c.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &n)
				var decide []string
				for _, sec := range n.Sections {
					if sec.Section == api.SectionDecide {
						for _, r := range sec.Rows {
							decide = append(decide, r.Object)
						}
					}
				}
				if len(decide) > 0 && !slices.Contains(decide, want[i]) {
					t.Errorf("%s: %s's Decide lists %v; want %s, which the rollup names, among them", when, who, decide, want[i])
				}
			}
		}
		urgent := w.holding(kid, "dev-1", "urgent", nil)
		named("one asked of dev-1", urgent, urgent, urgent, urgent, urgent, urgent)
		leads := w.holding(kid, "lead", "normal", nil)
		named("then a less urgent one asked of lead", leads, urgent, urgent, urgent, urgent, urgent)
		designers := w.holding(kid, "role:designer", "low", nil)
		named("then a low one asked of dee's role", leads, urgent, designers, urgent, urgent, urgent)
		reviewers := w.holding(kid, "role:reviewer", "normal", nil)
		named("then one asked of the agent's acting role", leads, urgent, designers, urgent, reviewers, urgent)
		anyone := w.holding(kid, "any_human", "high", nil)
		named("then a high one asked of any person", anyone, urgent, anyone, urgent, reviewers, urgent)
		more := w.holding(kid, "lead", "high", nil)
		named("then a second high one, asked of lead", anyone, urgent, anyone, urgent, reviewers, urgent)
		var got api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": anyone}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		w.lead.Call("decision.withdraw", apitest.P{"key": anyone}, body{"expected_version": got.Decision.Version, "reason": "Settled in review."}).
			WantStatus(t, http.StatusOK)
		named("once any person's is withdrawn", more, urgent, designers, urgent, reviewers, urgent)
	})
}

// TestRollupMostUrgentTickets (BAT-259; guard rollup_urgent_tickets): of
// more blocked children than the rollup lists, it lists those with the
// most urgent decisions, the reader's own first, an overdue one before the
// rest, and by number at a tie; one that waits on no decision comes last.
// The rest are counted.
func TestRollupMostUrgentTickets(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		sam := w.Human("sam", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout redesign")
		onPerson := w.child(arc, "Receipts")
		w.lead.Call("wait.add", apitest.P{"key": onPerson}, body{"idempotency_key": "rollup-" + onPerson, "kind": "actor",
			"target": "dev-1"}).WantStatus(t, http.StatusCreated)
		var kids, decs []string
		hold := func(title, to, urgency string, fields body) {
			t.Helper()
			kids = append(kids, w.child(arc, title))
			decs = append(decs, w.holding(kids[len(kids)-1], to, urgency, fields))
		}
		hold("Gift card totals", "dev-1", "normal", nil)
		hold("Refunds", "dev-1", "normal", nil)
		hold("Discount codes", "dev-1", "normal", body{"default": body{"option": "A", "on_deadline": "escalate",
			"deadline": w.Clock.NowMs() + (24 * time.Hour).Milliseconds()}})
		hold("Shipping costs", "dev-1", "normal", nil)
		hold("Tax lines", "dev-1", "normal", nil)
		hold("Currency rounding", "dev-1", "urgent", nil)
		hold("Order emails", "lead", "low", nil)
		listed := func(when, who string, c *apitest.Client, want ...int) {
			t.Helper()
			got := w.get(c, arc, nil).Rollup
			var rows []api.ArcBlockedChild
			for _, i := range want {
				rows = append(rows, api.ArcBlockedChild{Key: kids[i], Decision: decs[i]})
			}
			if !slices.Equal(got.Blocked, rows) || got.BlockedCount != 3 || got.Hill != "uphill" {
				t.Errorf("%s: %s reads %+v and %d more, %s; want %+v and 3 more, uphill", when, who, got.Blocked, got.BlockedCount, got.Hill, rows)
			}
		}
		listed("before the deadline", "lead", w.lead, 6, 5, 0, 1, 2)
		listed("before the deadline", "dev-1", dev, 5, 0, 1, 2, 3)
		listed("before the deadline", "sam", sam, 5, 0, 1, 2, 3)
		w.Advance(24 * time.Hour)
		listed("at the deadline", "lead", w.lead, 6, 2, 5, 0, 1)
		listed("at the deadline", "dev-1", dev, 2, 5, 0, 1, 3)
	})
}

// TestRollupReaderDelegatedAndShared (BAT-259): the rollup reads what is
// the reader's by Decide's own rule. A decision delegated to them is
// theirs, and no longer the delegator's; one shared with them to decide is
// theirs; one they are asked only to weigh in on is not, since they may
// not answer it. An agent's are those of the role it acts in, not of
// another it holds.
func TestRollupReaderDelegatedAndShared(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		dee, sam := w.Human("dee", apitest.Member, apitest.PA), w.Human("sam", apitest.Member, apitest.PA)
		arc := w.arcIn("building", "Checkout redesign")
		kid := w.child(arc, "Gift card totals")
		named := func(when, who string, c *apitest.Client, want string) {
			t.Helper()
			if got := w.get(c, arc, nil).Rollup.Blocked; len(got) != 1 || got[0] != (api.ArcBlockedChild{Key: kid, Decision: want}) {
				t.Errorf("%s: %s reads blocked %+v; want %s waiting on %s", when, who, got, kid, want)
			}
		}
		version := func(key string) int64 {
			t.Helper()
			var got api.DecisionGetOut
			w.lead.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
			return got.Decision.Version
		}
		share := func(key, level string) {
			t.Helper()
			w.lead.Call("decision.share", apitest.P{"key": key}, body{"idempotency_key": "share-" + key, "expected_version": version(key),
				"to": []string{"sam"}, "level": level}).WantStatus(t, http.StatusOK)
		}
		urgent := w.holding(kid, "dev-1", "urgent", nil)
		leads := w.holding(kid, "lead", "normal", nil)
		named("asked of lead", "lead", w.lead, leads)
		named("asked of lead", "dee", dee, urgent)
		w.lead.Call("decision.answer", apitest.P{"key": leads}, body{"expected_version": version(leads), "kind": "delegate", "delegate_to": "dee",
			"idempotency_key": "delegate-1"}).WantStatus(t, http.StatusCreated)
		named("delegated to dee", "dee", dee, leads)
		named("delegated to dee", "lead", w.lead, urgent)

		low := w.holding(kid, "dev-1", "low", nil)
		share(low, "weigh_in")
		named("sam asked to weigh in", "sam", sam, urgent)
		other := w.holding(kid, "dev-1", "low", nil)
		share(other, "decide")
		named("another shared with sam to decide", "sam", sam, other)

		rev := w.Agent("rev-1", "box-b", "reviewer", apitest.WithScopes("read", "write", "decide"))
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE membership SET role_labels = '[\"reviewer\", \"implementer\"]' WHERE actor_id = ?",
			w.ActorID("rev-1")); err != nil {
			t.Fatal(err)
		}
		w.holding(kid, "role:implementer", "low", nil)
		named("one asked of a role the agent holds and does not act in", "rev-1", rev, urgent)
		reviewers := w.holding(kid, "role:reviewer", "low", nil)
		named("one asked of the role it acts in", "rev-1", rev, reviewers)
	})
}
