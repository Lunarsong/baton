package item_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// behindOf reads a ticket's R106 flag from the view, the snapshot and its
// board card, and fails unless the three agree.
func (w *world) behindOf(key string) *api.Behind {
	w.t.Helper()
	var view api.TicketGetOut
	w.lead.CallQuery("ticket.get", apitest.P{"key": key}, url.Values{"view": {"current"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &view)
	var snap api.Snapshot
	w.lead.Call("snapshot.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &snap)
	var board api.BoardGetOut
	w.lead.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &board)
	card, cardBy := "", ""
	for _, col := range board.Columns {
		for _, c := range col.Cards {
			if c.Key == key {
				card, cardBy = c.Behind, c.BehindBy
			}
		}
	}
	b := view.Current.Flags.Behind
	switch {
	case (b == nil) != (snap.Flags.Behind == nil), b != nil && (!slices.Equal(b.Reasons, snap.Flags.Behind.Reasons) || b.By != snap.Flags.Behind.By):
		w.t.Fatalf("%s: the view's flag %+v and the snapshot's %+v differ", key, b, snap.Flags.Behind)
	case b == nil && card != "", b != nil && card == "":
		w.t.Fatalf("%s: the view's flag %+v and the card's %q differ", key, b, card)
	case b != nil && b.By != cardBy:
		w.t.Fatalf("%s: the view's flag names %q and the card %q", key, b.By, cardBy)
	}
	return b
}

// behindMine lists the keys ticket.list behind=me gives c.
func (w *world) behindMine(c *apitest.Client) []string {
	w.t.Helper()
	var out api.TicketListOut
	c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"behind": {"me"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	keys := []string{}
	for _, r := range out.Tickets {
		keys = append(keys, r.Key)
	}
	return keys
}

// TestBehindReasons (R106; guard behind_flag): each of 2d's three reasons
// appears on the view, the snapshot and the card, lists under ticket.list
// behind=me for the agent that made it, and clears when the ticket moves.
// A remap is neither work nor a move (R176, B3-G1): a ticket behind stays
// behind with the same since_seq, and one that is not stays so. A day
// after an agent made a ticket behind, its responsible person gets a Check
// row.
func TestBehindReasons(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["states"] = append(wf["states"].([]any), map[string]any{"name": "building", "category": "active"})
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"in-progress"}, "to": "building"})
		})
		want := func(key, reason string) *api.Behind {
			t.Helper()
			b := w.behindOf(key)
			if reason == "" {
				if b != nil {
					t.Fatalf("%s is flagged %+v; want none", key, b)
				}
				return nil
			}
			if b == nil || !slices.Equal(b.Reasons, []string{reason}) || b.Since == 0 {
				t.Fatalf("%s is flagged %+v; want %s", key, b, reason)
			}
			return b
		}

		// working_unmoved is work, not conversation (R183): on a backlog
		// ticket, an agent's answer to a person's question and its own
		// question leave it unflagged; on a ready one, its note flags it.
		worked := w.ticket(w.lead, nil)
		q := w.question(w.lead, worked, "impl-1")
		w.impl.Call("entry.append", apitest.P{"key": worked}, body{"idempotency_key": w.key("answer"), "type": "answer",
			"body": "The discounted total.", "fields": body{"target": q}}).WantStatus(t, http.StatusCreated)
		want(worked, "")
		w.question(w.impl, worked, "")
		want(worked, "")
		w.walk(worked, "ready")
		want(worked, "")
		// impl-1 took the claim since the ticket entered ready, so its note
		// is work (R381); released, the claim leaves no reason of its own.
		w.take(w.impl, worked)
		w.impl.Call("claim.release", apitest.P{"key": worked}, body{}).WantSuccess(t)
		want(worked, "")
		w.impl.Call("entry.append", apitest.P{"key": worked}, body{"idempotency_key": w.key("note"), "type": "note",
			"body": "The rounding is reproduced."}).WantStatus(t, http.StatusCreated)
		want(worked, api.BehindWorking)
		if got := w.behindMine(w.impl); !slices.Equal(got, []string{worked}) {
			t.Fatalf("impl-1's behind=me is %v; want [%s]", got, worked)
		}
		if got := w.behindMine(w.rev); len(got) != 0 {
			t.Fatalf("another agent's behind=me is %v; want none", got)
		}
		w.move(w.impl, worked, "in-progress", nil)
		want(worked, "")

		// items_settled_unmoved: every item settled, the ticket unmoved.
		settled := w.ticket(w.impl, nil)
		w.walk(settled, "in-progress")
		it := w.item(w.impl, settled, body{"text": "Add the migration"})
		want(settled, "")
		w.settle(w.impl, settled, body{"id": it.Item.ID, "to": "done"}).WantStatus(t, http.StatusOK)
		want(settled, api.BehindItemsSettled)
		w.move(w.impl, settled, "in-review", nil)
		// The move ends items_settled_unmoved; impl-1 keeps its claim in
		// the review state until it releases it (R211), a hold that is its
		// own to end: it is told, and the ticket is not Not moved (R482).
		want(settled, "")
		w.impl.Call("claim.release", apitest.P{"key": settled}, body{}).WantSuccess(t)
		want(settled, "")

		// handoff_unmoved: a hand-off more than a day old in an active
		// state, nobody having claimed it since; a remap within active keeps it and its since_seq, and
		// leaves a ticket that is not behind unflagged.
		handed := w.ticket(w.impl, nil)
		w.walk(handed, "in-progress")
		w.move(w.impl, handed, "building", nil)
		quiet := w.ticket(w.impl, nil)
		w.walk(quiet, "in-progress")
		w.move(w.impl, quiet, "building", nil)
		w.handoff(w.impl, handed, body{"stopped_at": "The migration is written; its test is next.", "release": true}).WantStatus(t, http.StatusCreated)
		want(handed, "")
		w.Advance(ticket.HandoffUnmovedAfter + time.Minute)
		before := want(handed, api.BehindHandoff)
		var got api.ConfigGetOut
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		cfg := got.Config
		cfg.Workflow.States = slices.DeleteFunc(cfg.Workflow.States, func(s workflow.State) bool { return s.Name == "building" })
		cfg.Workflow.Transitions = slices.DeleteFunc(cfg.Workflow.Transitions, func(e workflow.Transition) bool { return e.To == "building" })
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": cfg,
			"state_map": map[string]string{"building": "in-progress"}}).WantStatus(t, http.StatusOK)
		if after := want(handed, api.BehindHandoff); after.Since != before.Since {
			t.Fatalf("the remap moved since_seq from %d to %d", before.Since, after.Since)
		}
		want(quiet, "")

		// A day later, the lead, impl-1's responsible person, has a Check
		// row for it.
		w.Advance(ticket.BehindCheckAfter)
		var needs api.NeedsGetOut
		w.lead.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
		found := false
		for _, s := range needs.Sections {
			for _, r := range s.Checks {
				// It says the state the ticket stands in and how long it has been behind (needs-3.html; BAT-104).
				found = found || (r.Source == api.CheckBehind && r.Ticket == handed && r.Code == api.BehindHandoff && r.Actor == "impl-1" &&
					r.State == "in-progress" && r.SpanS >= int64(ticket.BehindCheckAfter/time.Second))
			}
		}
		if !found {
			t.Fatalf("no Check row for %s: %+v", handed, needs.Sections)
		}
		// A counts-only read counts it (R212 item 3).
		var counts api.NeedsGetOut
		w.lead.CallQuery("needs.get", nil, url.Values{"fields": {"counts"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &counts)
		if counts.Counts.Check != needs.Sections[0].Count || counts.Counts != needs.Counts {
			t.Fatalf("fields=counts counts %+v; the Check page %d rows, counts %+v", counts.Counts, needs.Sections[0].Count, needs.Counts)
		}
		w.move(w.lead, handed, "in-review", nil)
		want(handed, "")
		w.Check(t)
	})
}

// TestClaimedUnmovedCheckRow (R313, BAT-112; fake clock): a claimed but
// unmoved ticket's Check row falls due half the workspace's idle limit
// after the badge's mark, while the claim is live: an hour with A4's idle
// limit, ten minutes under an idle_limit_s of 1,200; never a minute
// before.
func TestClaimedUnmovedCheckRow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		hasRow := func(key string) bool {
			t.Helper()
			var needs api.NeedsGetOut
			w.lead.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
			for _, s := range needs.Sections {
				for _, r := range s.Checks {
					if r.Source == api.CheckBehind && r.Ticket == key && r.Code == api.BehindClaimed && r.Actor == "impl-1" {
						return true
					}
				}
			}
			return false
		}
		due := func(key string, after time.Duration) {
			t.Helper()
			w.take(w.impl, key)
			w.wantBehind(key, api.BehindClaimed)
			w.Advance(after - time.Minute)
			if hasRow(key) {
				t.Fatalf("%s has a Check row %v after its claim; want none before %v", key, after-time.Minute, after)
			}
			w.Advance(time.Minute)
			if !hasRow(key) {
				t.Fatalf("%s has no Check row %v after its claim", key, after)
			}
			// The claim is still live: the badge still shows.
			w.wantBehind(key, api.BehindClaimed)
			w.impl.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
			if hasRow(key) {
				t.Fatalf("%s keeps its Check row after the claim's release", key)
			}
		}
		due(w.ticket(w.lead, nil), workflow.DefaultIdleLimitS*time.Second/2)
		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["timings"] = map[string]any{"idle_limit_s": 1200} })
		due(w.ticket(w.lead, nil), 10*time.Minute)
		w.Check(t)
	})
}

// TestClaimedUnmovedCheckRowEarliest (R313, BAT-112; fake clock): a held
// ticket that an agent's note also flags working_unmoved, a newer reason,
// falls due at the earliest of its reasons' due times, half the idle limit
// after the claim, and its row names claimed_unmoved. After the release
// only the note's reason is left, a day out.
func TestClaimedUnmovedCheckRowEarliest(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, nil)
		w.take(w.impl, key)
		w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note",
			"body": "The rounding is reproduced."}).WantStatus(t, http.StatusCreated)
		if b := w.behindOf(key); b == nil || !slices.Equal(b.Reasons, []string{api.BehindWorking, api.BehindClaimed}) {
			t.Fatalf("%s is flagged %+v; want working_unmoved and claimed_unmoved", key, b)
		}
		row := func() *api.CheckRow {
			t.Helper()
			var needs api.NeedsGetOut
			w.lead.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
			for _, s := range needs.Sections {
				for _, r := range s.Checks {
					if r.Source == api.CheckBehind && r.Ticket == key {
						return &r
					}
				}
			}
			return nil
		}
		half := workflow.DefaultIdleLimitS * time.Second / 2
		w.Advance(half - time.Minute)
		if r := row(); r != nil {
			t.Fatalf("%s has a Check row %v after its claim: %+v; want none before %v", key, half-time.Minute, r, half)
		}
		w.Advance(time.Minute)
		if r := row(); r == nil || r.Code != api.BehindClaimed || r.Actor != "impl-1" {
			t.Fatalf("%s's Check row %v after its claim is %+v; want impl-1's, for claimed_unmoved", key, half, r)
		}
		w.impl.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		if r := row(); r != nil {
			t.Fatalf("%s keeps a Check row after the claim's release: %+v; want none until a day after the note", key, r)
		}
		w.Check(t)
	})
}
