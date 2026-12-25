package item_test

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
)

// TestWorkingUnmovedCountsWork (R381, BAT-161): working_unmoved counts the
// notes of an agent that holds the ticket's claim or took it since the
// ticket entered its state; another agent's notes, and a claim given up
// before the state, count for nothing. A ticket that waits on a person, on
// an open decision about it or an open question to a person or any_human,
// is not flagged; a question to an agent leaves the flag. The Check row
// names the agent and the state.
func TestWorkingUnmovedCountsWork(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		note := func(c *apitest.Client, key, text string) {
			t.Helper()
			c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note", "body": text}).
				WantStatus(t, http.StatusCreated)
		}
		release := func(c *apitest.Client, key string) {
			t.Helper()
			c.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		}
		answer := func(c *apitest.Client, key, question string) {
			t.Helper()
			c.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("answer"), "type": "answer",
				"body": "The discounted total.", "fields": body{"target": question}}).WantStatus(t, http.StatusCreated)
		}

		// rev-1's note on a ready ticket nobody has claimed is conversation.
		chat := w.ticket(w.lead, nil)
		w.walk(chat, "ready")
		note(w.rev, chat, "The wording reads well to me.")
		w.wantBehind(chat, "")

		// impl-1 took the claim in backlog and gave it up there: its note in
		// ready is not work under a claim since the ticket entered ready.
		k := w.ticket(w.lead, nil)
		w.take(w.impl, k)
		release(w.impl, k)
		w.walk(k, "ready")
		note(w.impl, k, "Drafted the wording.")
		w.wantBehind(k, "")

		// Taken in ready, its note is work, released or not.
		w.take(w.impl, k)
		release(w.impl, k)
		note(w.impl, k, "Wrote the second draft.")
		if b := w.wantBehind(k, api.BehindWorking); b.By != "impl-1" {
			t.Fatalf("%s's flag names %q; want impl-1 (R386)", k, b.By)
		}

		sql := func(q string, args ...any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(context.Background(), q, args...); err != nil {
				t.Fatal(err)
			}
		}

		// An open decision about it, delegated or not: it waits on a
		// person, so it is not flagged; answered, the flag is back.
		d := w.raise(w.impl, "scope", apitest.LeadHandle, body{"about": []string{k}})
		w.wantBehind(k, "")
		sql("UPDATE decision SET state = 'delegated' WHERE state = 'open'")
		w.wantBehind(k, "")
		sql("UPDATE decision SET state = 'open' WHERE state = 'delegated'")
		w.answer(d)
		w.wantBehind(k, api.BehindWorking)

		// A wait on a decision still open holds it by itself: a pending
		// ratification keeps the wait open once the decision is answered.
		sql(`INSERT INTO wait (id, workspace_id, ticket_id, kind, target, state, created_seq, created_at, created_by, updated_at, updated_by)
			SELECT 'w_ratify', workspace_id, id, 'decision', 'd_ratify', 'open', 1, 1, created_by, 1, created_by FROM ticket WHERE workspace_id = ? AND ? = '`+apitest.PA+`-' || number`,
			w.WS(apitest.PA), k)
		w.wantBehind(k, "")
		sql("DELETE FROM wait WHERE id = 'w_ratify'")
		w.wantBehind(k, api.BehindWorking)

		// An open question to a person, to any_human or to a role holds it
		// the same way (R386); one to an agent does not.
		q := w.question(w.impl, k, "role:reviewer")
		w.wantBehind(k, "")
		answer(w.rev, k, q)
		w.wantBehind(k, api.BehindWorking)
		q = w.question(w.impl, k, apitest.LeadHandle)
		w.wantBehind(k, "")
		answer(w.lead, k, q)
		w.wantBehind(k, api.BehindWorking)
		q = w.question(w.impl, k, "any_human")
		w.wantBehind(k, "")
		answer(w.lead, k, q)
		w.wantBehind(k, api.BehindWorking)
		w.question(w.impl, k, "rev-1")
		w.wantBehind(k, api.BehindWorking)

		// After a day the lead's Check row names the agent and the state.
		w.Advance(25 * time.Hour)
		var needs api.NeedsGetOut
		w.lead.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
		var what []string
		for _, s := range needs.Sections {
			for _, r := range s.Checks {
				if r.Source == api.CheckBehind && (r.Ticket == k || r.Ticket == chat) {
					what = append(what, r.Ticket+": "+r.What)
				}
			}
		}
		if want := k + ": impl-1 worked on this but hasn't moved it out of ready"; len(what) != 1 || what[0] != want {
			t.Fatalf("the Check rows say %q; want [%q]", what, want)
		}
	})
}

// TestWorkingUnmovedClaimSinceEntry (R386, BAT-161): a claim counts when it
// was live at any moment since the ticket entered its state. Taken before
// the entry and held into it, it counts whether it still holds or has
// ended since, by a takeover too, as one taken after the entry does. A
// claim whose lease ran out before the entry counts for nothing; one whose
// lease ran out after it counts. A claim given up or taken over before the
// entry counts for nothing, though another claim on the ticket, another
// agent's or the one that took it over, acted since.
func TestWorkingUnmovedClaimSinceEntry(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		note := func(key string) {
			t.Helper()
			w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note", "body": "Drafted the wording."}).
				WantStatus(t, http.StatusCreated)
		}

		// Taken in backlog, held into ready, then released there.
		held := w.ticket(w.lead, nil)
		w.take(w.impl, held)
		w.walk(held, "ready")
		w.impl.Call("claim.release", apitest.P{"key": held}, body{}).WantSuccess(t)
		note(held)
		if b := w.wantWorking(held, api.BehindWorking); b.By != "impl-1" {
			t.Fatalf("%s's flag names %q; want impl-1", held, b.By)
		}

		// Its lease ran out in backlog, before the entry.
		lapsed := w.ticket(w.lead, nil)
		w.take(w.impl, lapsed)
		w.Advance(3 * time.Hour)
		w.walk(lapsed, "ready")
		note(lapsed)
		w.wantNotWorking(lapsed)

		// Its lease ran out in ready, after the entry.
		late := w.ticket(w.lead, nil)
		w.take(w.impl, late)
		w.walk(late, "ready")
		w.Advance(3 * time.Hour)
		note(late)
		w.wantWorking(late, api.BehindWorking)

		// Given up in backlog, before the entry; impl-2 took the ticket's
		// claim in ready and gave it up there. Another agent's claim acting
		// since the entry is not impl-1's, so impl-1's note counts for
		// nothing.
		impl2 := w.Agent("impl-2", "box-c", "implementer")
		other := w.ticket(w.lead, nil)
		w.take(w.impl, other)
		w.impl.Call("claim.release", apitest.P{"key": other}, body{}).WantSuccess(t)
		w.walk(other, "ready")
		w.take(impl2, other)
		impl2.Call("claim.release", apitest.P{"key": other}, body{}).WantSuccess(t)
		note(other)
		w.wantNotWorking(other)

		// The same, with impl-2's claim taken over in ready by the lead:
		// that takeover ended impl-2's claim, not impl-1's, so impl-1's
		// note still counts for nothing.
		overOther := w.ticket(w.lead, nil)
		w.take(w.impl, overOther)
		w.impl.Call("claim.release", apitest.P{"key": overOther}, body{}).WantSuccess(t)
		w.walk(overOther, "ready")
		c2 := w.take(impl2, overOther)
		w.lead.Call("claim.takeover", apitest.P{"key": overOther}, body{"expected_claim_id": c2.Claim, "expected_claim_version": c2.Version, "reason": "Taking it on."}).WantSuccess(t)
		note(overOther)
		w.wantNotWorking(overOther)

		// Taken over in backlog by the lead, whose claim was given up in
		// ready: the takeover ended impl-1's claim before the entry, and the
		// claim that replaced it acting since is not impl-1's.
		before := w.ticket(w.lead, nil)
		c := w.take(w.impl, before)
		w.lead.Call("claim.takeover", apitest.P{"key": before}, body{"expected_claim_id": c.Claim, "expected_claim_version": c.Version,
			"reason": "Taking it on."}).WantSuccess(t)
		w.move(w.lead, before, "ready", nil)
		w.lead.Call("claim.release", apitest.P{"key": before}, body{}).WantSuccess(t)
		note(before)
		w.wantNotWorking(before)

		// Taken in backlog, held into ready and taken over there by the
		// lead: the takeover that ended it came after the entry, so impl-1's
		// note counts.
		after := w.ticket(w.lead, nil)
		c = w.take(w.impl, after)
		w.walk(after, "ready")
		note(after)
		w.lead.Call("claim.takeover", apitest.P{"key": after}, body{"expected_claim_id": c.Claim,
			"expected_claim_version": w.count(`SELECT version FROM claim WHERE id = ?`, c.Claim), "reason": "Taking it on."}).WantSuccess(t)
		if b := w.wantWorking(after, api.BehindWorking); b.By != "impl-1" {
			t.Fatalf("%s's flag names %q; want impl-1", after, b.By)
		}

		// Its session ended in backlog with the lease still running: the
		// claim did not outlive the entry, so the agent's note from a new
		// session after the move counts for nothing.
		ended := w.ticket(w.lead, nil)
		w.take(w.impl, ended)
		w.impl.Call("session.end", apitest.P{"id": w.impl.SessionID}, body{}).WantStatus(t, http.StatusOK)
		var s api.SessionStartOut
		w.impl.Connection().Call("session.start", nil, body{"acting_roles": body{apitest.PA: "implementer"}, "install_id": w.impl.InstallID,
			"host_label": w.impl.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &s)
		again := w.impl.WithToken(s.SessionToken)
		w.move(again, ended, "ready", nil)
		again.Call("entry.append", apitest.P{"key": ended}, body{"idempotency_key": w.key("note"), "type": "note", "body": "Drafted the wording."}).
			WantStatus(t, http.StatusCreated)
		w.wantNotWorking(ended)
	})
}

// wantWorking is wantBehind for working_unmoved alone: R386's claim rule,
// whatever else flags the ticket (the flow check's working_unheld, BAT-251,
// for an agent that writes on a ticket it no longer holds).
func (w *world) wantWorking(key, reason string) *api.Behind {
	w.t.Helper()
	b := w.behindOf(key)
	if b == nil || !slices.Contains(b.Reasons, reason) || b.Since == 0 {
		w.t.Fatalf("%s is flagged %+v; want %s among its reasons", key, b, reason)
	}
	return b
}

// wantNotWorking: key is not flagged working_unmoved, whatever else flags it.
func (w *world) wantNotWorking(key string) {
	w.t.Helper()
	if b := w.behindOf(key); b != nil && slices.Contains(b.Reasons, api.BehindWorking) {
		w.t.Fatalf("%s is flagged %+v; want no %s", key, b, api.BehindWorking)
	}
}

// TestWorkingUnmovedNewestSinceEntry (R106, R386): what a ticket's holder
// wrote before the ticket entered its state does not flag it, an entry nor
// a summary edit; since then, the flag's change is the newest of the
// holder's entries and its summary edit.
func TestWorkingUnmovedNewestSinceEntry(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, nil)
		write := func() int64 {
			t.Helper()
			w.impl.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("note"), "type": "note", "body": "Drafted the wording."}).
				WantStatus(t, http.StatusCreated)
			return w.head(apitest.PA)
		}
		edit := func(next string) int64 {
			t.Helper()
			w.impl.Call("summary.update", apitest.P{"key": key}, body{"expected_version": w.count(`SELECT s.version FROM summary s
				JOIN ticket t ON t.workspace_id = s.workspace_id AND t.id = s.ticket_id WHERE t.workspace_id = ? AND t.number = ?`, w.WS(apitest.PA), 1),
				"next_step": next}).WantStatus(t, http.StatusOK)
			return w.head(apitest.PA)
		}
		w.take(w.impl, key)
		write()
		edit("Word the receipt.")
		w.walk(key, "ready")
		w.wantNotWorking(key)
		write()
		if want := write(); w.wantWorking(key, api.BehindWorking).Since != want {
			t.Fatalf("%s is behind since %d; want %d, its holder's newest entry", key, w.wantWorking(key, api.BehindWorking).Since, want)
		}
		if want := edit("Ask again."); w.wantWorking(key, api.BehindWorking).Since != want {
			t.Fatalf("%s is behind since %d; want %d, its holder's summary edit", key, w.wantWorking(key, api.BehindWorking).Since, want)
		}
	})
}
