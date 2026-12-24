package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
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
// lists it: asked of them or of a role they hold, else of any person,
// however urgent that one is (guard rollup_by_name); an agent's by its
// handle or its acting role. A reader whom none asks, and a viewer, who
// answers none, reads the most urgent of them all.
func TestRollupNamesTheReadersDecision(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev, vic := w.Human("dev-1", apitest.Member, apitest.PA), w.Human("vic", apitest.Viewer, apitest.PA)
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		sam := w.Human("sam", apitest.Member, apitest.PA)
		rev := w.Agent("rev-1", "box-b", "reviewer", apitest.WithScopes("read", "write", "decide"))
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write", "decide"))
		people := []*apitest.Client{w.lead, dev, dee, vic, sam}
		arc := w.arcIn("building", "Checkout redesign")
		kid := w.child(arc, "Gift card totals")
		named := func(when string, want ...string) {
			t.Helper()
			for i, c := range append(slices.Clone(people), rev, impl) {
				who := []string{"lead", "dev-1", "dee", "vic", "sam", "rev-1", "impl-1"}[i]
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
		named("one asked of dev-1", urgent, urgent, urgent, urgent, urgent, urgent, urgent)
		leads := w.holding(kid, "lead", "normal", nil)
		named("then a less urgent one asked of lead", leads, urgent, urgent, urgent, urgent, urgent, urgent)
		designers := w.holding(kid, "role:designer", "low", nil)
		named("then a low one asked of dee's role", leads, urgent, designers, urgent, urgent, urgent, urgent)
		reviewers := w.holding(kid, "role:reviewer", "normal", nil)
		named("then one asked of the agent's acting role", leads, urgent, designers, urgent, urgent, reviewers, urgent)
		anyone := w.holding(kid, "any_human", "high", nil)
		named("then a high one asked of any person", leads, urgent, designers, urgent, anyone, reviewers, urgent)
		more := w.holding(kid, "lead", "high", nil)
		named("then a high one asked of lead", more, urgent, designers, urgent, anyone, reviewers, urgent)
		var got api.DecisionGetOut
		w.lead.Call("decision.get", apitest.P{"key": anyone}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		w.lead.Call("decision.withdraw", apitest.P{"key": anyone}, body{"expected_version": got.Decision.Version, "reason": "Settled in review."}).
			WantStatus(t, http.StatusOK)
		named("once any person's is withdrawn", more, urgent, designers, urgent, urgent, reviewers, urgent)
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

// TestRollupListsWhatTheReaderOwes (BAT-259; guard rollup_reader_waits):
// after the decisions a reader is asked to answer come the other waits they
// owe, oldest first: a question, an approval, a wait on them, an answer
// they ratify; then other people's decisions, however urgent. A ticket held
// by one of those and by someone else's decision shows the reader theirs.
// What a reader owes is what the ticket list marks for them (owed_by_me).
func TestRollupListsWhatTheReaderOwes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		dev, sam := w.Human("dev-1", apitest.Member, apitest.PA), w.Human("sam", apitest.Member, apitest.PA)
		vic := w.Human("vic", apitest.Viewer, apitest.PA)
		dee := w.HumanWithRoles("dee", apitest.Member, []string{"designer"}, apitest.PA)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write", "decide"))
		rev := w.Agent("rev-1", "box-b", "reviewer", apitest.WithScopes("read", "write", "decide"))
		w.changeConfig(apitest.PA, func(c *workflow.Config) {
			for i := range c.DecisionKinds {
				c.DecisionKinds[i].RatificationBlocks = true
			}
		})
		outside := w.create(w.lead, apitest.PA, body{"title": "Payments page copy"})
		arc := w.arcIn("building", "Checkout redesign")
		waits := func(kid, kind, target string) {
			t.Helper()
			w.lead.Call("wait.add", apitest.P{"key": kid}, body{"idempotency_key": "rollup-" + kid + kind, "kind": kind, "target": target,
				"reason": "The page waits on it."}).WantStatus(t, http.StatusCreated)
		}
		asks := func(kid, to string) {
			t.Helper()
			q := w.appendEntry(w.lead, outside, body{"type": "question", "body": "Which page does the email link?", "fields": body{"addressee": to}})
			waits(kid, "question", q.Entry.ID)
		}
		var kids, decs []string
		for i, title := range []string{"Receipts", "Discount codes", "Shipping costs", "Gift card totals", "Currency rounding", "Order emails",
			"Refund notices", "Tax lines", "Card art", "Page speed", "Basket copy", "Price labels"} {
			kids, decs = append(kids, w.child(arc, title)), append(decs, "")
			if i < 5 {
				decs[i] = w.holding(kids[i], "dev-1", "low", nil)
			}
		}
		decs[6] = w.holding(kids[6], "dev-1", "urgent", nil)
		asks(kids[6], "sam") // the older of sam's two, on the later ticket
		asks(kids[5], "sam")
		w.walk(w.lead, kids[7], "awaiting-approval")
		asks(kids[8], "role:designer")
		waits(kids[9], "actor", "impl-1")
		decs[10] = w.holding(kids[10], "sam", "low", nil)
		decs[11] = w.holding(kids[11], "role:reviewer", "urgent", body{"requires_ratification": true})
		rev.Call("decision.answer", apitest.P{"key": decs[11]}, body{"expected_version": 1, "kind": "option", "option": "A", "idempotency_key": "answer-1"}).
			WantStatus(t, http.StatusCreated)

		// A row names a decision by its ticket's place, or who owes the wait.
		type row struct {
			kid int
			by  string
		}
		for _, r := range []struct {
			c    *apitest.Client
			who  string
			want []row
		}{
			{sam, "sam", []row{{10, ""}, {6, "sam"}, {5, "sam"}, {0, ""}, {1, ""}}},
			{w.lead, "lead", []row{{7, "lead"}, {11, ""}, {6, ""}, {0, ""}, {1, ""}}},
			{dee, "dee", []row{{8, "role:designer"}, {6, ""}, {0, ""}, {1, ""}, {2, ""}}},
			{impl, "impl-1", []row{{9, "impl-1"}, {6, ""}, {0, ""}, {1, ""}, {2, ""}}},
			{dev, "dev-1", []row{{6, ""}, {0, ""}, {1, ""}, {2, ""}, {3, ""}}},
			{vic, "vic", []row{{6, ""}, {0, ""}, {1, ""}, {2, ""}, {3, ""}}},
			{rev, "rev-1", []row{{6, ""}, {0, ""}, {1, ""}, {2, ""}, {3, ""}}},
		} {
			var want []api.ArcBlockedChild
			for _, x := range r.want {
				b := api.ArcBlockedChild{Key: kids[x.kid], OwedBy: x.by}
				if x.by == "" {
					b.Decision = decs[x.kid]
				}
				want = append(want, b)
			}
			got := w.get(r.c, arc, nil).Rollup
			if !slices.Equal(got.Blocked, want) || got.BlockedCount != 7 || got.Hill != "uphill" {
				t.Errorf("%s reads %+v and %d more, %s; want %+v and 7 more, uphill", r.who, got.Blocked, got.BlockedCount, got.Hill, want)
			}
			var list api.TicketListOut
			r.c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"parent": {arc}, "limit": {"200"}}, nil).
				WantStatus(t, http.StatusOK).JSON(t, &list)
			owed := map[string]bool{}
			for _, k := range list.Tickets {
				if k.OwedByMe != "" && k.OwedByMe != "lean" {
					owed[k.Key] = true
				}
			}
			for i, b := range got.Blocked {
				if owed[b.Key] != (i < len(owed)) {
					t.Errorf("%s's row %d is %s, owed %v; want the %d the list marks theirs before the rest", r.who, i, b.Key, owed[b.Key], len(owed))
				}
			}
		}
	})
}

// TestRollupNamedBeforeAnyones (BAT-259; guard rollup_by_name): what asks
// the reader by name or role comes before what any person may do, a question
// of theirs before anyone's urgent decision; of anyone's, decisions first,
// then other waits; then other people's. A ticket held by both shows theirs.
func TestRollupNamedBeforeAnyones(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Human("dev-1", apitest.Member, apitest.PA)
		sam := w.Human("sam", apitest.Member, apitest.PA)
		outside := w.create(w.lead, apitest.PA, body{"title": "Payments page copy"})
		arc := w.arcIn("building", "Checkout redesign")
		asks := func(kid, to string) {
			t.Helper()
			q := w.appendEntry(w.lead, outside, body{"type": "question", "body": "Which page does the email link?", "fields": body{"addressee": to}})
			w.lead.Call("wait.add", apitest.P{"key": kid}, body{"idempotency_key": "named-" + kid, "kind": "question", "target": q.Entry.ID,
				"reason": "The page waits on it."}).WantStatus(t, http.StatusCreated)
		}
		var kids []string
		for _, title := range []string{"Receipts", "Discount codes", "Shipping costs", "Gift card totals", "Currency rounding"} {
			kids = append(kids, w.child(arc, title))
		}
		devs := w.holding(kids[0], "dev-1", "urgent", nil)
		asks(kids[1], "any_human")
		anyones := w.holding(kids[2], "any_human", "urgent", nil)
		w.holding(kids[3], "any_human", "urgent", nil)
		asks(kids[3], "sam")
		sams := w.holding(kids[4], "sam", "low", nil)
		want := []api.ArcBlockedChild{{Key: kids[4], Decision: sams}, {Key: kids[3], OwedBy: "sam"}, {Key: kids[2], Decision: anyones},
			{Key: kids[1], OwedBy: "any_human"}, {Key: kids[0], Decision: devs}}
		if got := w.get(sam, arc, nil).Rollup.Blocked; !slices.Equal(got, want) {
			t.Errorf("sam reads %+v; want %+v", got, want)
		}
	})
}

// TestRollupReaderDelegatedAndShared (BAT-259): the rollup reads what is
// the reader's by Decide's own rule. A decision delegated to them is
// theirs, and no longer the delegator's; one shared with them to decide is
// theirs; one they are asked only to weigh in on is not, since they may
// not answer it. An agent's are those of the role it acts in, not of
// another it holds, a question's and a role wait's too.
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
		q := w.appendEntry(w.lead, w.create(w.lead, apitest.PA, body{"title": "Payments page copy"}), body{"type": "question",
			"body": "Which page does the email link?", "fields": body{"addressee": "role:implementer"}})
		for kind, target := range map[string]string{"question": q.Entry.ID, "role": "implementer"} {
			w.lead.Call("wait.add", apitest.P{"key": kid}, body{"idempotency_key": "rollup-" + kind, "kind": kind, "target": target,
				"reason": "The page waits on it."}).WantStatus(t, http.StatusCreated)
		}
		named("a decision, a question and a wait on a role the agent holds and does not act in", "rev-1", rev, urgent)
		reviewers := w.holding(kid, "role:reviewer", "low", nil)
		named("one asked of the role it acts in", "rev-1", rev, reviewers)
	})
}
