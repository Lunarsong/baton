package ticket_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// wakeCast is who may hear of a review in TestReviewWakes, by handle.
type wakeCast map[string]*apitest.Client

// woken are the handles whose addressed read after seq has the event of
// typ that put key where it is: what their baton wait wakes on. Its why
// says whether it asks for a review: not to the holder or an assignee, own.
func (w *world) woken(cast wakeCast, after int64, typ, key string, own []string) []string {
	w.t.Helper()
	var out []string
	for h, c := range cast {
		var page api.EventReadOut
		c.CallQuery("event.read", apitest.P{"ws": apitest.PA}, url.Values{"after": {fmt.Sprint(after)}, "addressed_to": {"me"}, "limit": {"500"}}, nil).
			WantStatus(w.t, http.StatusOK).JSON(w.t, &page)
		if i := slices.IndexFunc(page.Events, func(e api.Event) bool { return e.Type == typ && e.Object == key }); i >= 0 {
			out = append(out, h)
			want := "a review for you"
			if slices.Contains(own, h) || typ == "ticket.created" {
				want = "your ticket"
			}
			if got := page.Events[i].Why; got != want {
				w.t.Errorf("%s's %s of %s says %q, want %q", h, typ, key, got, want)
			}
		}
	}
	sort.Strings(out)
	return out
}

// reviewers are the handles whose needs.get lists key to review.
func (w *world) reviewers(cast wakeCast, key string) []string {
	w.t.Helper()
	var out []string
	for h, c := range cast {
		var n api.NeedsGetOut
		c.CallQuery("needs.get", nil, url.Values{"section": {api.SectionReview}}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &n)
		for _, sec := range n.Sections {
			if slices.ContainsFunc(sec.Rows, func(r api.OwedRow) bool { return r.Kind == "review" && r.Ticket == key }) {
				out = append(out, h)
			}
		}
	}
	sort.Strings(out)
	return out
}

// lines counts the rows of c's Dashboard and of its bell.
func (w *world) lines(c *apitest.Client) [2]int {
	w.t.Helper()
	var n api.NeedsGetOut
	c.Call("needs.get", nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &n)
	var bell api.NotificationListOut
	c.Call("notification.list", nil, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &bell)
	rows := 0
	for _, s := range n.Sections {
		rows += len(s.Rows) + len(s.Checks) + len(s.Asked)
	}
	return [2]int{rows, len(bell.Notifications)}
}

func (w *world) head() int64 {
	w.t.Helper()
	var n int64
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT event_seq FROM workspace WHERE key = 'PA'").Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

// reviewBy sets PA's review edges: review_by_other to kind, naming roles.
func (w *world) reviewBy(kind any, roles ...string) {
	w.t.Helper()
	w.ReviewByOtherAs(w.t, apitest.PA, kind)
	w.AssignOnClaimOff(w.t, apitest.PA)
	w.StoreConfig(apitest.PA, func(cfg map[string]any) {
		for _, e := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			if g, ok := e.(map[string]any)["guards"].(map[string]any); ok && g["review_by_other"] != nil && g["review_by_other"] != false {
				g["allowed_roles"] = roles
			}
		}
	})
}

// TestReviewWakes (BAT-240): the event of a move into review is addressed
// to those needs.get then lists the review for, and to no one else but the
// ticket's holder and assignees, by whichever way the ticket gets there.
// The agreement has two cells that differ, both named here: the mover,
// whose own move it is, hears nothing as a reviewer; and an agent that
// holds the reviewing role while its session acts in another is woken
// though its list has no row, as the feed wakes it for every role it
// holds. Guard review_addressed.
func TestReviewWakes(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		cast := wakeCast{"lead": w.lead, "impl-1": impl,
			"rev-1": w.Agent("rev-1", "box-r", "reviewer"), "rev-2": w.Agent("rev-2", "box-s", "reviewer"),
			"mute-1": w.Agent("mute-1", "box-m", "reviewer", apitest.WithScopes("read")),
			"pat":    w.Human("pat", apitest.Member, apitest.PA), "vic": w.Human("vic", apitest.Viewer, apitest.PA),
			"rita": w.HumanWithRoles("rita", apitest.Member, []string{"reviewer"}, apitest.PA)}
		w.Agent("both-1", "box-b", "reviewer")
		cast["both-1"] = w.Agent("both-1", "box-c", "implementer")

		verified := body{"head_revision": "4f2a9c1e", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}
		// inWork is a new ticket in progress, moved there by lead.
		inWork := func(assignees ...string) string {
			key := w.create(w.lead, apitest.PA, body{"assignees": assignees})
			w.move(w.lead, key, "ready", nil)
			w.move(w.lead, key, "in-progress", nil)
			return key
		}
		var own []string // whose ticket the next move's is
		// check compares the woken with the listed, less the mover, plus
		// the extra handles named.
		check := func(name, typ, key string, after int64, mover string, listed, extra []string) {
			t.Helper()
			sort.Strings(listed)
			if got := w.reviewers(cast, key); !slices.Equal(got, listed) {
				t.Errorf("%s: needs.get lists the review for %v, want %v", name, got, listed)
			}
			want := append(slices.DeleteFunc(slices.Clone(listed), func(h string) bool { return h == mover }), extra...)
			sort.Strings(want)
			if got := w.woken(cast, after, typ, key, own); !slices.Equal(got, want) {
				t.Errorf("%s: the move wakes %v, want %v", name, got, want)
			}
		}
		const moved = "ticket.transitioned"

		// The review edges name a role.
		w.reviewBy(true, "reviewer")
		key := inWork()
		w.appendEntry(cast["rev-2"], key, body{"type": "evidence", "body": "Totals checked.", "fields": body{"evidence_key": "totals"}})
		at := w.head()
		w.move(w.lead, key, "in-review", body{"fields": verified})
		check("by role, rev-2 having written", moved, key, at, "lead", []string{"rev-1", "rita"}, []string{"both-1"})

		// Sent back by a reviewer and asked again: it wakes again, the
		// reviewer who sent it back included.
		w.Advance(time.Minute)
		w.move(cast["rita"], key, "in-progress", body{"reason": "One case is missing."})
		w.Advance(time.Minute)
		at = w.head()
		// The people the review does not wait on get no new line of it: not
		// on the Dashboard, nor in the bell. rita has the review's row, as
		// her role gives her, and nothing in the bell.
		people := []string{"lead", "pat", "vic", "rita"}
		before := map[string][2]int{}
		for _, h := range people {
			before[h] = w.lines(cast[h])
		}
		w.move(w.lead, key, "in-review", body{"fields": verified})
		check("asked again", moved, key, at, "lead", []string{"rev-1", "rev-2", "rita"}, []string{"both-1"})
		before["rita"] = [2]int{before["rita"][0] + 1, before["rita"][1]}
		for _, h := range people {
			if got := w.lines(cast[h]); got != before[h] {
				t.Errorf("%s has %d Dashboard rows and %d in the bell after the move, want %v", h, got[0], got[1], before[h])
			}
		}

		// The mover holds the role: its own move never wakes it.
		key, at = inWork(), w.head()
		w.move(cast["rita"], key, "in-review", body{"fields": verified})
		check("moved by a reviewer", moved, key, at, "rita", []string{"rev-1", "rev-2"}, []string{"both-1"})

		// A hand-off's move, by the ticket's holder, which hears of its
		// own ticket as its holder.
		key = inWork()
		impl.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(t)
		at, own = w.head(), []string{"impl-1"}
		v, sv := w.version(key), w.summaryVersion(key)
		impl.Call("handoff.write", apitest.P{"key": key}, body{"idempotency_key": "PA:wake:handoff", "stopped_at": "The totals are right.",
			"summary":    body{"expected_version": sv, "status": "Ready for review."},
			"transition": body{"to": "in-review", "expected_version": v, "fields": verified}}).WantSuccess(t)
		check("a hand-off", moved, key, at, "impl-1", []string{"rev-1", "rev-2", "rita"}, []string{"both-1", "impl-1"})

		// Many moved in one call.
		own = nil
		a, b := inWork(), inWork()
		at = w.head()
		one := func(k string) body {
			w.update(w.lead, k, body{"fields": verified}).WantStatus(t, http.StatusOK)
			return body{"key": k, "expected_version": w.version(k)}
		}
		w.lead.Call("ticket.transition_many", nil, body{"idempotency_key": "PA:wake:many", "to": "in-review", "tickets": []any{one(a), one(b)}}).
			WantStatus(t, http.StatusOK)
		for _, k := range []string{a, b} {
			check("many moved", moved, k, at, "lead", []string{"rev-1", "rev-2", "rita"}, []string{"both-1"})
		}

		// Assigned to someone else as well: an assignee is asked to
		// review, and a person with neither the role nor the ticket hears
		// nothing.
		key, own = inWork("pat"), []string{"pat"}
		at = w.head()
		w.move(w.lead, key, "in-review", body{"fields": verified})
		check("assigned", moved, key, at, "lead", []string{"pat", "rev-1", "rev-2", "rita"}, []string{"both-1"})

		// The edges name no role: every agent that can review and did not
		// write it, and no person.
		w.reviewBy(true)
		key, own = inWork(), nil
		at = w.head()
		w.move(w.lead, key, "in-review", body{"fields": verified})
		check("no role", moved, key, at, "lead", []string{"both-1", "impl-1", "rev-1", "rev-2"}, nil)
		// Under "session" the agents that wrote it review it, through a
		// second session; the one that moved it knows.
		w.reviewBy("session")
		key = inWork()
		w.appendEntry(cast["rev-2"], key, body{"type": "evidence", "body": "Totals checked.", "fields": body{"evidence_key": "totals"}})
		at = w.head()
		w.move(w.lead, key, "in-review", body{"fields": verified})
		check("session", moved, key, at, "lead", []string{"rev-2"}, nil)

		// A state taken out of the workflow, its tickets sent to review.
		w.reviewBy(true, "reviewer")
		key, at = inWork(), w.head()
		w.remapToReview("in-progress")
		check("a state remapped", "ticket.state_remapped", key, at, "lead", []string{"rev-1", "rev-2", "rita"}, []string{"both-1"})

		// A workflow whose tickets start in review.
		w.StoreConfig(apitest.PA, func(cfg map[string]any) { cfg["workflow"].(map[string]any)["initial"] = "in-review" })
		at = w.head()
		key = w.create(w.lead, apitest.PA, body{"fields": verified})
		check("created in review", "ticket.created", key, at, "lead", []string{"rev-1", "rev-2", "rita"}, []string{"both-1"})
	})
	// With no agent that can review, it falls to the people, a viewer never.
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		cast := wakeCast{"lead": w.lead, "pat": w.Human("pat", apitest.Member, apitest.PA), "vic": w.Human("vic", apitest.Viewer, apitest.PA)}
		w.reviewBy(true)
		key := w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, key, "ready", nil)
		w.move(w.lead, key, "in-progress", nil)
		at := w.head()
		w.move(w.lead, key, "in-review", body{"fields": body{"head_revision": "4f2a9c1e",
			"verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "50 of 50 passed"}}}})
		listed, woken := w.reviewers(cast, key), w.woken(cast, at, "ticket.transitioned", key, nil)
		if want := []string{"pat"}; !slices.Equal(listed, want) || !slices.Equal(woken, want) {
			t.Errorf("no agent can review: needs.get lists it for %v, the move wakes %v; want %v", listed, woken, want)
		}
	})
}

// remapToReview takes state out of PA's workflow through config.change,
// its tickets sent to in-review.
func (w *world) remapToReview(state string) {
	w.t.Helper()
	var got struct {
		ConfigVersion int64          `json:"config_version"`
		Config        map[string]any `json:"config"`
	}
	w.lead.Call("config.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &got)
	wf := got.Config["workflow"].(map[string]any)
	named := func(v any) bool { return v.(map[string]any)["name"] == state }
	wf["states"] = slices.DeleteFunc(wf["states"].([]any), named)
	var edges []any
	for _, e := range wf["transitions"].([]any) {
		m := e.(map[string]any)
		m["from"] = slices.DeleteFunc(m["from"].([]any), func(v any) bool { return v == state })
		if m["to"] != state && len(m["from"].([]any)) > 0 {
			edges = append(edges, m)
		}
	}
	wf["transitions"] = edges
	if cols, ok := got.Config["columns"].(map[string]any); ok {
		delete(cols, state)
	}
	r := w.lead.Call("config.change", apitest.P{"ws": apitest.PA}, body{"expected_version": got.ConfigVersion, "config": got.Config, "state_map": body{state: "in-review"}})
	if r.Status != http.StatusOK {
		w.t.Fatalf("config.change: %d %s", r.Status, strings.TrimSpace(string(r.Body)))
	}
}
