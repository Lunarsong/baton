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
)

// behindRow is c's needs.get Check row for a Not moved ticket, nil when it
// has none.
func (w *world) behindRow(c *apitest.Client, key string) *api.CheckRow {
	w.t.Helper()
	var needs api.NeedsGetOut
	c.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &needs)
	for _, s := range needs.Sections {
		for _, r := range s.Checks {
			if r.Source == api.CheckBehind && r.Ticket == key {
				return &r
			}
		}
	}
	return nil
}

// agentsApprove opens PA's approve move to agents and gives in-review a
// move of its own to done that needs another session's review.
func (w *world) agentsApprove() {
	w.setConfig(apitest.PA, func(cfg map[string]any) {
		delete(edgeOf(w.t, cfg, "awaiting-approval", "approved")["guards"].(map[string]any), "human_only")
		wf := cfg["workflow"].(map[string]any)
		wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"in-review"}, "to": "done", "label": "merged",
			"guards": map[string]any{"review_by_other": "session"}})
	})
}

// TestApprovedUnmoved (BAT-269; guard behind_approved; fake clock): a
// ticket approved and not closed is approved_unmoved an hour after it
// entered the state, not before, under Basic and where agents approve and
// in-review has a reviewed move of its own to done; a ticket in review or
// waiting for its approval never is. Its agent hears it in needs.get, its
// digest and ticket.list behind=me; the person responsible for the agent
// has a Check row a day after the entry. Closing it clears them all.
func TestApprovedUnmoved(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for name, setup := range map[string]func(*world){"Basic": func(*world) {}, "agents approve": (*world).agentsApprove} {
			t.Run(name, func(t *testing.T) {
				w := newWorld(t, engine)
				w.t = t
				setup(w)
				reviewed, waiting, key, closed := w.ticket(w.lead, nil), w.ticket(w.lead, nil), w.ticket(w.lead, nil), w.ticket(w.lead, nil)
				w.walk(reviewed, "in-review")
				w.walk(waiting, "awaiting-approval")
				w.walk(key, "approved")
				w.walk(closed, "approved")
				for _, k := range []string{reviewed, waiting, key, closed} {
					w.impl.Call("claim.release", apitest.P{"key": k}, body{})
				}
				w.Advance(ticket.ApprovedUnmovedAfter - time.Minute)
				if b := w.behindOf(key); b != nil {
					t.Fatalf("%s, approved 59 minutes ago, is flagged %+v; want none", key, b)
				}
				w.Advance(2 * time.Minute)
				if b := w.behindOf(key); b == nil || !slices.Equal(b.Reasons, []string{api.BehindApproved}) || b.By != "impl-1" || b.Since == 0 {
					t.Fatalf("%s, approved over an hour ago, is flagged %+v; want approved_unmoved by impl-1", key, b)
				}
				for _, k := range []string{reviewed, waiting} {
					if b := w.behindOf(k); b != nil {
						t.Errorf("%s, not approved, is flagged %+v; want none", k, b)
					}
				}

				// Its agent closes one of the two: every read of it is clear.
				if w.behindOf(closed) == nil || w.behindRow(w.impl, closed) == nil {
					t.Errorf("%s, approved over an hour ago, has no flag or no row", closed)
				}
				w.move(w.impl, closed, "done", nil)
				if b, r := w.behindOf(closed), w.behindRow(w.impl, closed); b != nil || r != nil {
					t.Errorf("closed, %s is flagged %+v and its agent's row is %+v; want none", closed, b, r)
				}

				if got := w.behindMine(w.impl); !slices.Equal(got, []string{key}) {
					t.Errorf("impl-1's behind=me is %v; want [%s]", got, key)
				}
				if got := w.behindMine(w.rev); len(got) != 0 {
					t.Errorf("another agent's behind=me is %v; want none", got)
				}
				if r := w.behindRow(w.impl, key); r == nil || r.Code != api.BehindApproved || r.What != key+" was approved and is not closed" ||
					r.Move != "move it to done; if more was asked, add that as an item first" || r.State != "approved" {
					t.Errorf("the agent's own row: %+v", r)
				}
				var d api.Digest
				w.impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
				if rows := d.Behind.Rows; len(rows) != 1 || rows[0].Ticket != key || rows[0].Why != api.BehindApproved || rows[0].Move != "move it to done; if more was asked, add that as an item first" {
					t.Errorf("the digest's behind part: %+v", rows)
				}

				if r := w.behindRow(w.lead, key); r != nil {
					t.Errorf("the person's Check has %+v an hour after the approval; want none for a day", r)
				}
				w.Advance(ticket.BehindCheckAfter - time.Hour)
				if r := w.behindRow(w.lead, key); r == nil || r.Code != api.BehindApproved || r.Actor != "impl-1" || r.State != "approved" ||
					r.What != "impl-1 has not closed it since it was approved" {
					t.Errorf("the person's Check row a day after the approval: %+v", r)
				}

				w.move(w.lead, key, "done", nil)
				if r := w.behindRow(w.lead, key); r != nil {
					t.Errorf("closed, the person's Check row is %+v; want none", r)
				}
				w.Check(t)
			})
		}
	})
}

// TestApprovedUnmovedStopped (BAT-269; fake clock): an approved ticket
// whose move to done is stopped is not approved_unmoved until what stops
// it ends: an open question to a person, an open decision about it, an
// open wait of a kind the move names, or an open finding of a severity it
// names. A wait and a finding it does not name leave it flagged.
func TestApprovedUnmovedStopped(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		approved := func() string {
			t.Helper()
			key := w.ticket(w.lead, nil)
			w.walk(key, "approved")
			return key
		}
		finding := func(key, severity string) {
			t.Helper()
			w.rev.Call("entry.append", apitest.P{"key": key}, body{"idempotency_key": w.key("finding"), "type": "finding",
				"body": "The refund total is off by one.", "fields": body{"severity": severity}}).WantStatus(t, http.StatusCreated)
		}
		asked, decided, waits, blocked := approved(), approved(), approved(), approved()
		w.question(w.impl, asked, "lead")
		about := w.raise(w.impl, "scope", "role:owner", body{"about": []string{decided}})
		other := w.ticket(w.lead, nil)
		wait := w.added(w.impl, waits, body{"kind": "ticket", "target": other})
		finding(blocked, "blocker")
		outside, minor := approved(), approved()
		w.added(w.impl, outside, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "run.completed", "status": "success"}})
		finding(minor, "minor")

		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		for what, key := range map[string]string{"an open question to a person": asked, "an open decision about it": decided,
			"an open ticket wait": waits, "an open blocker finding": blocked} {
			if b := w.behindOf(key); b != nil {
				t.Errorf("with %s, it is flagged %+v; want none", what, b)
			}
		}
		for what, key := range map[string]string{"an external wait": outside, "a minor finding": minor} {
			if b := w.behindOf(key); b == nil || !slices.Equal(b.Reasons, []string{api.BehindApproved}) {
				t.Errorf("with %s, which its move to done does not name, it is flagged %+v; want approved_unmoved", what, b)
			}
		}
		w.answer(about)
		w.lead.Call("wait.cancel", apitest.P{"key": waits, "id": wait.Wait.ID}, body{"expected_version": wait.Wait.Version, "reason": "No longer needed."}).
			WantStatus(t, http.StatusOK)
		for _, key := range []string{decided, waits} {
			if b := w.behindOf(key); b == nil || !slices.Equal(b.Reasons, []string{api.BehindApproved}) {
				t.Errorf("%s, stopped by nothing now, is flagged %+v; want approved_unmoved", key, b)
			}
		}

		// A day on, the four are one line of the person's Check.
		w.Advance(ticket.BehindCheckAfter)
		var needs api.NeedsGetOut
		w.lead.CallQuery("needs.get", nil, url.Values{"section": {"check"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &needs)
		var lines []string
		for _, s := range needs.Sections {
			for _, r := range s.Checks {
				if r.Code == api.BehindApproved {
					lines = append(lines, r.What)
				}
			}
		}
		if want := []string{"impl-1 has not closed 4 tickets since they were approved"}; !slices.Equal(lines, want) {
			t.Errorf("the person's Check says %q; want %q", lines, want)
		}
	})
}

// TestApprovedUnmovedWhose (BAT-269; fake clock): an approved ticket no
// agent held is its first agent assignee's and is listed for each agent
// assigned to it; one with no agent has no mark.
func TestApprovedUnmovedWhose(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		byPerson := func(extra body) string {
			t.Helper()
			key := w.ticket(w.lead, extra)
			for _, to := range basicPath[1:6] {
				w.move(w.lead, key, to, nil)
			}
			return key
		}
		w.AssignOnClaimOff(t, apitest.PA)
		nobodys := byPerson(nil)
		assigned := byPerson(body{"assignees": []string{"rev-1", "pat"}})
		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		if b := w.behindOf(nobodys); b != nil {
			t.Errorf("with no agent, it is flagged %+v; want none", b)
		}
		if b := w.behindOf(assigned); b == nil || !slices.Equal(b.Reasons, []string{api.BehindApproved}) || b.By != "rev-1" {
			t.Errorf("assigned to rev-1, it is flagged %+v; want approved_unmoved by rev-1", b)
		}
		if got := w.behindMine(w.rev); !slices.Equal(got, []string{assigned}) {
			t.Errorf("rev-1's behind=me is %v; want [%s]", got, assigned)
		}
		if got := w.behindMine(w.impl); len(got) != 0 {
			t.Errorf("impl-1's behind=me is %v; want none", got)
		}

		// Held by one agent, then by the other, a minute apart: the last to
		// hold it is named, whoever was assigned first; with nobody assigned
		// it is that agent's until it leaves the workspace.
		heldBoth := func(extra body, first, last *apitest.Client) string {
			t.Helper()
			key := w.ticket(w.lead, extra)
			w.move(w.lead, key, "ready", nil)
			for _, c := range []*apitest.Client{first, last} {
				w.Advance(time.Minute)
				c.Call("claim.take", apitest.P{"key": key}, body{"ttl_s": 3600}).WantStatus(t, http.StatusOK)
				c.Call("claim.release", apitest.P{"key": key}, body{}).WantStatus(t, http.StatusOK)
			}
			for _, to := range basicPath[2:6] {
				w.move(w.lead, key, to, nil)
			}
			return key
		}
		both := heldBoth(body{"assignees": []string{"rev-1", "impl-1"}}, w.rev, w.impl)
		alsoBoth := heldBoth(body{"assignees": []string{"rev-1", "impl-1"}}, w.impl, w.rev)
		nobody := heldBoth(nil, w.impl, w.rev)
		persons := heldBoth(nil, w.impl, w.pat)
		later := byPerson(body{"assignees": []string{"rev-1"}})
		w.Advance(time.Minute)
		v, _ := w.version(later)
		w.lead.Call("ticket.update", apitest.P{"key": later}, body{"expected_version": v, "assignees": []string{"rev-1", "impl-1"}}).WantStatus(t, http.StatusOK)
		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		for key, want := range map[string]string{both: "impl-1", alsoBoth: "rev-1", nobody: "rev-1", persons: "impl-1"} {
			if b := w.behindOf(key); b == nil || b.By != want {
				t.Errorf("%s, whose last agent holder is %s, is flagged %+v; want approved_unmoved by it", key, want, b)
			}
		}
		if b := w.behindOf(later); b == nil || b.By != "rev-1" {
			t.Errorf("assigned to rev-1, then to impl-1 too, held by neither, it is flagged %+v; want approved_unmoved by rev-1", b)
		}
		w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "rev-1"}, body{"expected_version": 1, "reason": "Left the project"}).WantStatus(t, http.StatusOK)
		if b := w.behindOf(nobody); b == nil || b.By != "impl-1" {
			t.Errorf("rev-1 removed from the workspace, it is flagged %+v; want approved_unmoved by impl-1, which held it before", b)
		}
	})
}

// TestApprovedUnmovedByItsMove (BAT-269; fake clock): a ticket is
// approved_unmoved by the move that took it into its state, not by the state
// alone: one moved there with no approval, or reopened into it, never is,
// beside one approved into it.
func TestApprovedUnmovedByItsMove(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			wf := cfg["workflow"].(map[string]any)
			wf["transitions"] = append(wf["transitions"].([]any), map[string]any{"from": []any{"in-progress"}, "to": "approved", "label": "no review needed"},
				map[string]any{"from": []any{"done"}, "to": "approved", "label": "reopen", "guards": map[string]any{"human_only": true, "requires_reason": true}})
		})
		approved, skipped, reopened := w.ticket(w.lead, nil), w.ticket(w.lead, nil), w.ticket(w.lead, nil)
		w.walk(approved, "approved")
		w.walk(skipped, "in-progress")
		w.move(w.impl, skipped, "approved", nil)
		w.walk(reopened, "done")
		w.move(w.lead, reopened, "approved", body{"reason": "The totals are wrong again"})
		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		if b := w.behindOf(approved); b == nil || !slices.Equal(b.Reasons, []string{api.BehindApproved}) {
			t.Errorf("approved, it is flagged %+v; want approved_unmoved", b)
		}
		for what, key := range map[string]string{"moved there with no approval": skipped, "reopened": reopened} {
			if b := w.behindOf(key); b != nil {
				t.Errorf("%s, it is flagged %+v; want none", what, b)
			}
		}
	})
}

// TestApprovedUnmovedNotByRemap (BAT-269; fake clock): a ticket whose state
// a config change maps to the approved one was not approved by that: sent
// back to In review from awaiting its approval, it is not approved_unmoved
// when In review's tickets are mapped there.
func TestApprovedUnmovedNotByRemap(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.ticket(w.lead, nil)
		w.walk(key, "awaiting-approval")
		w.move(w.lead, key, "in-review", nil)
		var got struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		wf := got.Config["workflow"].(map[string]any)
		wf["states"] = slices.DeleteFunc(wf["states"].([]any), func(s any) bool { return s.(map[string]any)["name"] == "in-review" })
		// Its moves become In progress's, each once.
		seen, moves := map[string]bool{}, []any{}
		for _, x := range wf["transitions"].([]any) {
			e := x.(map[string]any)
			from := []any{}
			for _, f := range append([]any{e["to"]}, e["from"].([]any)...) {
				if f == "in-review" {
					f = "in-progress"
				}
				from = append(from, f)
			}
			e["to"], from = from[0], slices.DeleteFunc(from[1:], func(f any) bool {
				k := f.(string) + " " + from[0].(string)
				was := seen[k] || f == from[0]
				seen[k] = true
				return was
			})
			if e["from"] = from; len(from) > 0 {
				moves = append(moves, e)
			}
		}
		wf["transitions"] = moves
		w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config,
			"state_map": body{"in-review": "approved"}}).WantStatus(t, http.StatusOK)
		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		if b := w.behindOf(key); b != nil {
			t.Errorf("mapped to approved, never approved, it is flagged %+v; want none", b)
		}
	})
}

// TestApprovedUnmovedReassigned (BAT-269; fake clock): an approved ticket
// is its assignees': the agent it was taken from, and one that held it last
// only to review it, are not told. Given to a person, or its agent removed
// from the workspace, it is marked for nobody; sent back, it is not marked.
func TestApprovedUnmovedReassigned(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		approved := func() string {
			t.Helper()
			key := w.ticket(w.lead, nil)
			w.walk(key, "approved")
			return key
		}
		assign := func(key, to string) {
			t.Helper()
			v, _ := w.version(key)
			w.lead.Call("ticket.update", apitest.P{"key": key}, body{"expected_version": v, "assignees": []string{to}}).WantStatus(t, http.StatusOK)
		}
		given, persons, back, reviewed := approved(), approved(), approved(), w.ticket(w.lead, nil)
		w.walk(reviewed, "in-review")
		w.impl.Call("claim.release", apitest.P{"key": reviewed}, body{}).WantStatus(t, http.StatusOK)
		w.rev.Call("claim.take", apitest.P{"key": reviewed}, body{"ttl_s": 3600}).WantStatus(t, http.StatusOK)
		w.rev.Call("claim.release", apitest.P{"key": reviewed}, body{}).WantStatus(t, http.StatusOK)
		w.move(w.lead, reviewed, "awaiting-approval", nil)
		w.move(w.lead, reviewed, "approved", nil)
		w.Advance(ticket.ApprovedUnmovedAfter + time.Minute)
		for _, key := range []string{given, persons, back, reviewed} {
			if b := w.behindOf(key); b == nil || b.By != "impl-1" {
				t.Errorf("%s, impl-1's, is flagged %+v; want approved_unmoved by impl-1", key, b)
			}
		}
		assign(given, "rev-1")
		assign(persons, "pat")
		w.move(w.lead, back, "in-review", body{"reason": "Not yet"})
		if b := w.behindOf(given); b == nil || b.By != "rev-1" {
			t.Errorf("given to rev-1, it is flagged %+v; want approved_unmoved by rev-1", b)
		}
		for what, key := range map[string]string{"given to a person": persons, "sent back": back} {
			if b := w.behindOf(key); b != nil {
				t.Errorf("%s, it is flagged %+v; want none", what, b)
			}
		}
		if got := w.behindMine(w.impl); !slices.Equal(got, []string{reviewed}) {
			t.Errorf("impl-1's behind=me is %v; want [%s]", got, reviewed)
		}
		if got := w.behindMine(w.rev); !slices.Equal(got, []string{given}) {
			t.Errorf("rev-1's behind=me is %v; want [%s]", got, given)
		}
		w.lead.Call("member.remove", apitest.P{"ws": apitest.PA, "handle": "impl-1"}, body{"expected_version": 1, "reason": "Left the project"}).WantStatus(t, http.StatusOK)
		if b := w.behindOf(reviewed); b != nil {
			t.Errorf("its agent removed from the workspace, it is flagged %+v; want none", b)
		}
	})
}
