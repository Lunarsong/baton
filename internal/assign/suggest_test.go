package assign_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// giftcard is one of the similar tickets the tests' history holds: the same
// file and nearly the same words.
func giftcard(n int) filing {
	titles := []string{"Gift card balance is stale after a refund", "Gift card balance shows the old amount after a refund",
		"Refunded gift card keeps its stale balance", "Gift card balance not updated when a refund lands"}
	return filing{Title: titles[n%len(titles)], Type: "task", Goal: "The gift card balance reads the ledger after every refund.",
		Paths: []string{"giftcards/balance.go"}}
}

// next is the new ticket every test suggests for.
var next = giftcard(3)

// unrelated are tickets of other areas, filed first, so the giftcard
// tickets' shared words and file stand out as a board's would.
var unrelated = []filing{
	{Title: "Export columns in the wrong order", Type: "task", Goal: "The nightly export follows its header.", Paths: []string{"exports/orders.go"}},
	{Title: "Shipping label prints twice", Type: "bug", Goal: "One label per parcel.", Paths: []string{"shipping/label.go"}},
	{Title: "Discount code rejected at checkout", Type: "bug", Goal: "Valid codes apply.", Paths: []string{"discounts/codes.go"}},
	{Title: "Password reset mail never arrives", Type: "bug", Goal: "Reset links are sent.", Paths: []string{"accounts/reset.go"}},
	{Title: "Inventory count drifts after returns", Type: "task", Goal: "Stock matches the warehouse.", Paths: []string{"inventory/stock.go"}},
	{Title: "Receipt footer shows the wrong address", Type: "bug", Goal: "The footer reads the store's address.", Paths: []string{"receipts/footer.go"}},
}

// history files unrelated tickets, then three similar ones (giftcard),
// letting worked make each similar one; it returns their keys.
func (w *world) history(worked func(key string), assignees ...string) []string {
	w.t.Helper()
	for _, f := range unrelated {
		w.file(f)
	}
	var ks []string
	for i := range 3 {
		f := giftcard(i)
		f.Assignees = assignees
		k := w.file(f)
		if worked != nil {
			worked(k)
		}
		ks = append(ks, k)
	}
	return ks
}

func (w *world) want(what string, v api.AssignedView, to, reason, detail string) {
	w.t.Helper()
	if v.To != to || v.Reason != reason || v.Detail != detail {
		w.t.Fatalf("%s: got %+v, want to %q reason %s detail %q", what, v, to, reason, detail)
	}
}

// TestSuggestEligible: the board picks only an agent whose role may start
// the ticket's type, that is enabled, started a session in the last 7 days,
// is under its claim limit and has fewer than 5 open assigned tickets; and
// each cause is the reason when the leader is left out.
func TestSuggestEligible(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		setup := func() *world {
			w := newWorld(t, engine)
			w.agent("impl-1", "implementer")
			w.agent("rev-1", "reviewer")
			w.startersOnly("implementer")
			return w
		}
		w := setup()
		ks := w.history(func(k string) { w.claimed("impl-1", k) })
		v := w.suggest(w.lead, next.suggestion()).AssignedView
		w.want("worked on all three", v, "impl-1", api.AssignSimilar, "")
		if !v.Sure || v.N != 3 || len(v.Tickets) != 3 {
			t.Fatalf("worked on all three: got %+v, want sure with n 3 and 3 tickets of %v", v, ks)
		}

		// Its claim limit: a live claim held against a limit of 1.
		w.setConfig(func(cfg map[string]any) { cfg["limits"] = map[string]any{"agents": map[string]any{"impl-1": 1}} })
		other := w.file(filing{Title: "Export columns in the wrong order", Type: "task", Goal: "Columns follow the header."})
		w.agents["impl-1"].Call("claim.take", apitest.P{"key": other}, body{}).WantSuccess(t)
		w.want("at its claim limit", w.suggest(w.lead, next.suggestion()).AssignedView, "", api.AssignBusy, api.AssignDetailClaims)
		w.agents["impl-1"].Call("claim.release", apitest.P{"key": other}, body{}).WantSuccess(t)
		w.want("its claim released", w.suggest(w.lead, next.suggestion()).AssignedView, "impl-1", api.AssignSimilar, "")

		// Five open tickets assigned to it. The fifth its own claim assigned
		// stops counting when its release moves it back to Ready (R483).
		w.w.FlowMovesOn(t, apitest.PA)
		for i := range 6 {
			f := filing{Title: "Receipt footer typo " + strings.Repeat("x", i+1), Type: "task", Goal: "The footer reads right."}
			if i != 4 {
				f.Assignees = []string{"impl-1"}
				// In Ready, as a ticket filed with assign auto is.
				w.exec("UPDATE ticket SET state = 'ready' WHERE workspace_id = ? AND number = ?", w.w.WS(apitest.PA), number(t, w.file(f)))
				continue
			}
			key, impl := w.file(f), w.agents["impl-1"]
			w.lead.Call("ticket.transition", apitest.P{"key": key}, body{"expected_version": 1, "to": "ready"}).WantSuccess(t)
			impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
			impl.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": key + "-ho", "stopped_at": "Stopped.", "release": true}).WantSuccess(t)
			w.want("its claim's ticket released", w.suggest(w.lead, next.suggestion()).AssignedView, "impl-1", api.AssignSimilar, "")
		}
		w.want("five open tickets", w.suggest(w.lead, next.suggestion()).AssignedView, "", api.AssignBusy, api.AssignDetailOpen)

		// Disabled.
		w.exec("UPDATE actor SET disabled_at = 1 WHERE handle = ?", "impl-1")
		w.want("disabled", w.suggest(w.lead, next.suggestion()).AssignedView, "", api.AssignNoAgent, api.AssignDetailDisabled)

		// Away: no session started in the last 7 days.
		w = setup()
		w.history(func(k string) { w.claimed("impl-1", k) })
		w.w.Clock.Advance(8 * 24 * time.Hour)
		w.want("away", w.suggest(w.lead, next.suggestion()).AssignedView, "", api.AssignNoAgent, api.AssignDetailAway)

		// Its role may not start work: only the reviewer handed off.
		w = setup()
		w.history(func(k string) { w.handedOff("rev-1", k) })
		v = w.suggest(w.lead, next.suggestion()).AssignedView
		w.want("only a reviewer", v, "", api.AssignNoAgent, api.AssignDetailRole)
		if v.Best != "rev-1" || v.N != 3 {
			t.Fatalf("only a reviewer: got %+v, want best rev-1 with n 3", v)
		}
	})
}

// TestPickNotFedByItself: an assignee whose only tie to a ticket is an
// uncleared automatic pick has not worked on it; a cleared pick, or a
// claim beside it, is work.
func TestPickNotFedByItself(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agent("impl-2", "implementer")
		ks := w.history(nil, "impl-2")
		for _, k := range ks {
			w.exec(`INSERT INTO ticket_auto_assign (ticket_id, workspace_id, to_actor_id, reason, picked_at)
				SELECT id, workspace_id, ?, 'similar', 1 FROM ticket WHERE workspace_id = ? AND number = ?`,
				w.w.ActorID("impl-2"), w.w.WS(apitest.PA), number(t, k))
		}
		w.want("picked automatically, untouched", w.suggest(w.lead, next.suggestion()).AssignedView, "", api.AssignNoHistory, "unworked")

		w.exec("UPDATE ticket_auto_assign SET cleared_at = 2 WHERE ticket_id = (SELECT id FROM ticket WHERE workspace_id = ? AND number = ?)",
			w.w.WS(apitest.PA), number(t, ks[0]))
		w.claimed("impl-2", ks[1])
		v := w.suggest(w.lead, next.suggestion()).AssignedView
		if v.N != 2 || strings.Join(v.Tickets, ",") == "" || contains(v.Tickets, ks[2]) {
			t.Fatalf("one pick cleared, one claimed: got %+v, want n 2 without %s", v, ks[2])
		}
	})
}

// TestSuggestScope: an agent that worked on PA's tickets and is no longer
// PA's member is not picked in PA, though it is PB's member.
func TestSuggestScope(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.agents["impl-1"] = w.w.Agent("impl-1", "host-impl-1", "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		w.history(func(k string) { w.claimed("impl-1", k) })
		w.want("a member", w.suggest(w.lead, next.suggestion()).AssignedView, "impl-1", api.AssignSimilar, "")
		w.exec("DELETE FROM membership WHERE workspace_id = ? AND actor_id = ?", w.w.WS(apitest.PA), w.w.ActorID("impl-1"))
		w.want("PB's member only", w.suggest(w.lead, next.suggestion()).AssignedView, "", api.AssignNoAgent, api.AssignDetailDisabled)
	})
}

// TestSuggestNotLogged: assignee.suggest's text is not in the server's log.
func TestSuggestNotLogged(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		var log bytes.Buffer
		w := newWorld(t, engine, apitest.WithLog(&log))
		w.suggest(w.lead, body{"text": "Quokka ledger drift in the zebra export"})
		if strings.Contains(log.String(), "Quokka") {
			t.Fatalf("the server's log holds assignee.suggest's text:\n%s", log.String())
		}
	})
}

func number(t *testing.T, key string) string {
	t.Helper()
	i := strings.LastIndexByte(key, '-')
	if i < 0 {
		t.Fatalf("not a key: %s", key)
	}
	return key[i+1:]
}
