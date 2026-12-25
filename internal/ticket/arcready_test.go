package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// readyKeys is c's ready_for=me in PA, by key.
func (w *world) readyKeys(c *apitest.Client) []string {
	w.t.Helper()
	var out api.TicketListOut
	c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil).
		WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var keys []string
	for _, r := range out.Tickets {
		keys = append(keys, r.Key)
	}
	slices.Sort(keys)
	return keys
}

// TestReadyOnlyNow (arcs plan, section 2's ticket.list row; guards
// ready_only_now and arc_paused_refuses): an agent's ready_for=me offers
// Now's work and loose work; the work under an arc in Next, a paused arc
// or an arc the focus does not list leaves it. A person's list keeps it
// all. The ticket an agent holds stays in its list wherever it is. With
// no ready filter registered, the list is refused.
func TestReadyOnlyNow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		now, next := w.arcIn("building", "Checkout"), w.arcIn("building", "Search")
		paused, later := w.arcIn("building", "Refunds"), w.arcIn("building", "Exports")
		ready := func(arc, title string) string {
			k := w.child(arc, title)
			w.setState(k, "ready")
			return k
		}
		underNow, underNext := ready(now, "Fix the total"), ready(next, "Index the titles")
		underPaused, underLater := ready(paused, "Refund a gift card"), ready(later, "Export to CSV")
		loose := w.create(w.lead, apitest.PA, body{"title": "Loose work"})
		w.setState(loose, "ready")
		sorted := func(keys ...string) []string { slices.Sort(keys); return keys }
		w.changeFocus(body{"now": []body{{"arc": now}}, "next": []body{{"arc": next}}, "paused": []body{{"arc": paused}}})
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		if got, want := w.readyKeys(impl), sorted(underNow, loose); !slices.Equal(got, want) {
			t.Errorf("an agent's ready_for=me %v; want Now's and the loose work, %v", got, want)
		}
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		if got, want := w.readyKeys(dev), sorted(underNow, underNext, underPaused, underLater, loose); !slices.Equal(got, want) {
			t.Errorf("a person's ready_for=me %v; want every ready ticket, %v", got, want)
		}
		// Held before Next took its arc: still the agent's work in hand.
		w.changeFocus(body{"now": []body{{"arc": now}, {"arc": next}}, "paused": []body{{"arc": paused}}})
		impl.Call("claim.take", apitest.P{"key": underNext}, body{}).WantSuccess(t)
		w.changeFocus(body{"now": []body{{"arc": now}}, "next": []body{{"arc": next}}, "paused": []body{{"arc": paused}}})
		if got, want := w.readyKeys(impl), sorted(underNow, underNext, loose); !slices.Equal(got, want) {
			t.Errorf("with %s held, the agent's ready_for=me %v; want %v", underNext, got, want)
		}

		w.AllowInternal()
		f0 := ticket.ArcReadyFilter()
		ticket.UseReadyFilter(nil)
		t.Cleanup(func() { ticket.UseReadyFilter(f0) })
		if r := impl.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"ready_for": {"me"}}, nil); r.Status != http.StatusInternalServerError {
			t.Errorf("without a ready filter: %d %s; want refused", r.Status, r.Body)
		}
		ticket.UseReadyFilter(f0)
	})
}

// TestShapingReadsSession (R231): whether an agent's ready_for=me offers
// an arc in To shape follows its session's scopes, as stage 2a reads
// them, not its connection's: arcs_propose added on the connection reaches
// the session it holds at once (BAT-D123), and a session holding less than
// its connection is offered none.
func TestShapingReadsSession(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		w.move(w.lead, arc, "to-shape", nil)
		impl := w.Agent("impl-1", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		if keys := w.readyKeys(impl); slices.Contains(keys, arc) {
			t.Fatalf("ready_for=me below propose lists %s: %v", arc, keys)
		}
		var version int
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT version FROM connection WHERE id = ?", impl.ConnectionID).
			Scan(&version); err != nil {
			t.Fatal(err)
		}
		w.lead.Call("connection.update", apitest.P{"handle": "impl-1", "id": impl.ConnectionID}, body{"expected_version": version,
			"scopes": []string{"read", "write", "arcs_propose"}, "confirm": []string{"arcs_propose"}}).WantStatus(t, http.StatusOK)
		if keys := w.readyKeys(impl); !slices.Contains(keys, arc) {
			t.Errorf("arcs_propose added: the live session's ready_for=me %v; want %s", keys, arc)
		}
		if _, err := w.Store().W.ExecContext(context.Background(), `UPDATE credential SET scopes = '["read","write"]' WHERE session_id = ?`,
			impl.SessionID); err != nil {
			t.Fatal(err)
		}
		if keys := w.readyKeys(impl); slices.Contains(keys, arc) {
			t.Errorf("a session without its connection's arcs_propose lists %s: %v", arc, keys)
		}
		var started api.SessionStartOut
		impl.Connection().Call("session.start", nil, body{"acting_roles": body{apitest.PA: "coordinator"}, "install_id": impl.InstallID,
			"host_label": impl.HostLabel, "client_version": apitest.ClientVersion}).WantStatus(t, http.StatusCreated).JSON(t, &started)
		if keys := w.readyKeys(impl.Connection().WithToken(started.SessionToken)); !slices.Contains(keys, arc) {
			t.Errorf("the next session's ready_for=me %v; want %s, the session at arcs_propose", keys, arc)
		}
	})
}

// TestDigestShapingAgrees (R234, B1-G21): an agent's digest judges it by
// its session's scopes, as ticket.list does, so its ready part and its
// ready_for=me list the same tickets: an arc in To shape for an agent at
// arcs_propose, and not for one below it.
func TestDigestShapingAgrees(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		arc := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Checkout redesign"})
		w.move(w.lead, arc, "to-shape", nil)
		task := w.create(w.lead, apitest.PA, body{"title": "Fix the total"})
		w.setState(task, "ready")
		for _, c := range []struct {
			handle string
			scopes []string
			want   []string
		}{
			{"impl-1", []string{"read", "write"}, []string{task}},
			{"coord-1", []string{"read", "write", "arcs_propose"}, []string{arc, task}},
		} {
			slices.Sort(c.want)
			a := w.Agent(c.handle, "box-"+c.handle, "coordinator", apitest.WithScopes(c.scopes...))
			var d api.Digest
			a.Call("digest.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &d)
			var digest []string
			for _, r := range d.ReadyForMe.Rows {
				digest = append(digest, r.Ticket)
			}
			slices.Sort(digest)
			if list := w.readyKeys(a); !slices.Equal(digest, c.want) || !slices.Equal(list, c.want) {
				t.Errorf("%s at %v: the digest's ready part %v, ready_for=me %v; want both %v", c.handle, c.scopes, digest, list, c.want)
			}
		}
	})
}
