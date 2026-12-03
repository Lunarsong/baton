package item_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// readyFor lists the keys ticket.list ready_for=me gives c.
func (w *world) readyFor(c *apitest.Client) []string {
	w.t.Helper()
	var out api.TicketListOut
	c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	keys := []string{}
	for _, r := range out.Tickets {
		keys = append(keys, r.Key)
	}
	if out.Total != len(keys) {
		w.t.Fatalf("ready_for=me: total %d for %d rows", out.Total, len(keys))
	}
	return keys
}

// TestReadyForMe (slice 2d plan, ruling 5; guard ready_for): ticket.list
// ready_for=me lists a ready ticket its caller is assigned, or one with no
// assignee that its role may take; and an active ticket with no open wait
// that it is assigned, or whose newest hand-off was written in its role.
// Nothing in a backlog or review state is ready.
func TestReadyForMe(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		// Hand-off roles, with no assignee made by a claim (R368);
		// TestReadyForMeClaimAssigned has that path.
		w.AssignOnClaimOff(t, apitest.PA)
		want := func(c *apitest.Client, keys ...string) {
			t.Helper()
			if keys == nil {
				keys = []string{}
			}
			if got := w.readyFor(c); !slices.Equal(got, keys) {
				t.Fatalf("%s's ready_for=me is %v; want %v", c.Handle, got, keys)
			}
		}
		w.ticket(w.lead, nil) // in backlog, never ready
		open := w.ticket(w.lead, nil)
		w.walk(open, "ready")
		mine := w.ticket(w.lead, body{"assignees": []string{"impl-1"}})
		w.walk(mine, "ready")
		want(w.impl, open, mine)
		want(w.rev, open)

		// A ticket with an open wait is not ready, in a ready state as in an
		// active one, whoever it is for (R180, B1R-G2); the digest below
		// leaves them out too.
		for _, extra := range []body{nil, {"assignees": []string{"impl-1"}}} {
			waiting := w.ticket(w.lead, extra)
			w.walk(waiting, "ready")
			w.added(w.impl, waiting, body{"kind": "external", "condition": body{"ref": "5d2e8f1", "event": "run.completed", "status": "success"}})
		}
		want(w.impl, open, mine)
		want(w.rev, open)

		// Active, assigned: ready until a wait opens on it.
		w.walk(mine, "in-progress")
		want(w.impl, mine, open)
		w.added(w.impl, mine, body{"kind": "external", "condition": body{"ref": "9c41e7a", "event": "run.completed", "status": "success"}})
		want(w.impl, open)

		// Active, unassigned: ready for the role of its newest hand-off.
		// impl-1 claimed it to move it in, so it is ready for impl-1 as its
		// holder (ruling 20) until its hand-off releases the claim (R211).
		handed := w.ticket(w.lead, nil)
		w.walk(handed, "in-progress")
		want(w.impl, handed, open)
		w.handoff(w.impl, handed, body{"stopped_at": "The migration is written; its test is next.", "release": true}).WantStatus(t, http.StatusCreated)
		want(w.impl, handed, open)
		want(w.rev, open)
		handed2 := w.ticket(w.lead, nil)
		w.walk(handed2, "in-progress")
		w.handoff(w.impl, handed2, body{"stopped_at": "The refund path is found; nothing changed yet.", "release": true}).WantStatus(t, http.StatusCreated)
		want(w.impl, handed, handed2, open)

		// The work in hand first, then the new work, as the digest lists
		// them, each row with why it is ready, and a page of one carries
		// on in that order, within the work in hand and across to the new
		// work (R179, CB1-G10, CB1-G11).
		var d api.Digest
		w.impl.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
		digest := []string{}
		for _, r := range d.ReadyForMe.Rows {
			digest = append(digest, r.Ticket)
		}
		paged, whys, cursor := []string{}, []string{}, ""
		for page := 0; page < 5; page++ {
			q := url.Values{"ready_for": {"me"}, "limit": {"1"}}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			var out api.TicketListOut
			w.impl.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, r := range out.Tickets {
				paged, whys = append(paged, r.Key), append(whys, r.Why)
			}
			if cursor = out.NextCursor; cursor == "" {
				break
			}
		}
		inHand := "active, no open wait, last hand-off's role implementer"
		wantWhy, wantKeys := []string{inHand, inHand, "ready, unassigned, role implementer"}, []string{handed, handed2, open}
		if !slices.Equal(digest, wantKeys) || !slices.Equal(paged, digest) || !slices.Equal(whys, wantWhy) {
			t.Fatalf("the digest's ready rows %v; ready_for=me a page at a time %v, why %q; want %v, %v, why %q",
				digest, paged, whys, wantKeys, wantKeys, wantWhy)
		}
		var all api.TicketListOut
		w.impl.Call("ticket.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &all)
		for _, r := range all.Tickets {
			if r.Why != "" {
				t.Fatalf("ticket.list without ready_for sends why on %s: %q", r.Key, r.Why)
			}
		}
		// impl-1 claims each again to move it out of in-progress, and
		// releases it once it is in review (R211).
		for _, key := range []string{handed, handed2} {
			w.move(w.impl, key, "in-review", nil)
			w.impl.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(t)
		}
		want(w.impl, open)

		// An edge that names the roles which may take a ready ticket.
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			for _, e := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
				if e := e.(map[string]any); e["to"] == "in-progress" && slices.Contains(e["from"].([]any), any("ready")) {
					g, _ := e["guards"].(map[string]any)
					if g == nil {
						g = map[string]any{}
						e["guards"] = g
					}
					g["allowed_roles"] = []any{"implementer"}
				}
			}
		})
		want(w.impl, open)
		want(w.rev)
		w.Check(t)
	})
}
