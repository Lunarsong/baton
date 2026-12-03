package ticket_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// manyOut is ticket.transition_many's reply: a result per item, in order.
type manyOut struct {
	Results []struct {
		Index  int    `json:"index"`
		Key    string `json:"key"`
		Status int    `json:"status"`
		Ack    *struct {
			Ticket struct {
				Key     string `json:"key"`
				State   string `json:"state"`
				Version int64  `json:"version"`
			} `json:"ticket"`
			Replayed bool `json:"replayed"`
		} `json:"ack"`
		Problem *struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
			Fix    string `json:"fix"`
		} `json:"problem"`
	} `json:"results"`
}

// awaiting walks n tickets of PA to awaiting-approval as lead.
func (w *world) awaiting(n int) []string {
	w.t.Helper()
	keys := make([]string, n)
	for i := range keys {
		keys[i] = w.create(w.lead, apitest.PA, nil)
		w.walk(w.lead, keys[i], "awaiting-approval")
	}
	return keys
}

func manyBody(key, to string, items ...body) body {
	list := make([]any, len(items))
	for i, it := range items {
		list[i] = it
	}
	return body{"idempotency_key": key, "to": to, "tickets": list}
}

// TestTransitionManyEachAlone: ticket.transition_many approves each ticket
// as ticket.transition would alone. A ticket with an open blocker finding
// is refused with its code, detail and fix; one read at an old
// version is refused 409; the tickets after the refusals still move, each
// with its own ticket.transitioned event. The same call again replays the
// approvals and moves nothing twice.
func TestTransitionManyEachAlone(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.awaiting(4)
		w.appendEntry(w.lead, k[1], body{"type": "finding", "body": "Zero-value lines round to -0.00.", "fields": body{"severity": "blocker"}})
		item := func(key string, v int64) body { return body{"key": key, "expected_version": v} }
		req := manyBody("ui-many-1", "approved", item(k[0], w.version(k[0])), item(k[1], w.version(k[1])), item(k[2], 1), item(k[3], w.version(k[3])))
		var out manyOut
		w.lead.Call("ticket.transition_many", nil, req).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Results) != 4 {
			t.Fatalf("results: %+v", out.Results)
		}
		got := []int{out.Results[0].Status, out.Results[1].Status, out.Results[2].Status, out.Results[3].Status}
		if got[0] != 200 || got[1] < 400 || got[2] != http.StatusConflict || got[3] != 200 {
			t.Fatalf("statuses %v, want 200, a refusal, 409, 200", got)
		}
		if p := out.Results[1].Problem; p == nil || p.Code == "" || p.Detail == "" || p.Fix == "" {
			t.Fatalf("the waited ticket's refusal has no code, detail or fix: %+v", p)
		}
		for i, want := range []string{"approved", "awaiting-approval", "awaiting-approval", "approved"} {
			if st := w.get(w.lead, k[i], nil).Ticket.State; st != want {
				t.Errorf("%s is in %s, want %s", k[i], st, want)
			}
		}
		for _, key := range []string{k[0], k[3]} {
			n := 0
			for _, e := range w.events(key) {
				if e.Type == "ticket.transitioned" && e.Payload["to"] == "approved" {
					n++
				}
			}
			if n != 1 {
				t.Errorf("%s has %d approval events, want 1", key, n)
			}
		}
		v0 := w.version(k[0])
		var again manyOut
		w.lead.Call("ticket.transition_many", nil, req).WantStatus(t, http.StatusOK).JSON(t, &again)
		if a := again.Results[0].Ack; again.Results[0].Status != 200 || a == nil || !a.Replayed || a.Ticket.Version != out.Results[0].Ack.Ticket.Version {
			t.Fatalf("the replay's first item: %+v", again.Results[0])
		}
		if again.Results[1].Status != got[1] || again.Results[1].Problem == nil || again.Results[1].Problem.Code != out.Results[1].Problem.Code {
			t.Fatalf("the replay's refused item: %+v", again.Results[1])
		}
		if w.version(k[0]) != v0 {
			t.Fatalf("the replay moved %s again", k[0])
		}
	})
}

// TestTransitionManyAgentsRefused: an agent gets no move its workflow
// refuses it: awaiting-approval to approved is human-only, so each item is
// its 403 and no ticket moves.
func TestTransitionManyAgentsRefused(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.awaiting(2)
		impl := w.Agent("impl-1", "box-a", "implementer")
		var out manyOut
		impl.Call("ticket.transition_many", nil, manyBody("agent-many", "approved",
			body{"key": k[0], "expected_version": w.version(k[0])}, body{"key": k[1], "expected_version": w.version(k[1])})).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		for i, r := range out.Results {
			if r.Status != http.StatusForbidden || r.Problem == nil || r.Problem.Code != "human_only" {
				t.Errorf("item %d: %+v, want 403 human_only", i, r)
			}
			if st := w.get(w.lead, k[i], nil).Ticket.State; st != "awaiting-approval" {
				t.Errorf("%s moved to %s", k[i], st)
			}
		}
	})
}

// TestTransitionManyLimits: up to 200 tickets in one call, with a key of
// up to 124 characters so that the 200th item's key, the batch's plus
// "#199", stays within 128; 201 tickets, or a 125-character key, are the
// call's 400.
func TestTransitionManyLimits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		items := func(n int) []body {
			out := make([]body, n)
			for i := range out {
				out[i] = body{"key": fmt.Sprintf("PA-%d", 9000+i), "expected_version": 1}
			}
			return out
		}
		long := strings.Repeat("k", 124)
		var out manyOut
		w.lead.Call("ticket.transition_many", nil, manyBody(long, "approved", items(200)...)).WantStatus(t, http.StatusOK).JSON(t, &out)
		if len(out.Results) != 200 || out.Results[199].Status != http.StatusNotFound {
			t.Fatalf("200 items: %d results, the last %+v", len(out.Results), out.Results[len(out.Results)-1])
		}
		w.lead.Call("ticket.transition_many", nil, manyBody("too-many", "approved", items(201)...)).WantStatus(t, http.StatusBadRequest)
		w.lead.Call("ticket.transition_many", nil, manyBody(long+"k", "approved", items(1)...)).WantStatus(t, http.StatusBadRequest)
		if registry.MaxBatchItems != 50 {
			t.Fatalf("the default batch cap is %d, want 50", registry.MaxBatchItems)
		}
	})
}

// TestTransitionManyOutsider: a person with no access to PA moves none of
// its tickets through the batch: each item is the 404 ticket.transition
// alone answers them, an unknown key's, and no ticket moves or records an
// event.
func TestTransitionManyOutsider(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		k := w.awaiting(2)
		events := len(w.events(k[0])) + len(w.events(k[1]))
		outsider := w.Human("pb-only", apitest.Admin, apitest.PB)
		alone := outsider.Call("ticket.transition", apitest.P{"key": k[0]}, body{"expected_version": w.version(k[0]), "to": "approved"}).
			WantProblem(t, http.StatusNotFound, "not_found")
		var out manyOut
		outsider.Call("ticket.transition_many", nil, manyBody("outsider-many", "approved",
			body{"key": k[0], "expected_version": w.version(k[0])}, body{"key": k[1], "expected_version": w.version(k[1])})).
			WantStatus(t, http.StatusOK).JSON(t, &out)
		for i, r := range out.Results {
			want := strings.Replace(alone.Detail, k[0], k[i], 1)
			if r.Status != http.StatusNotFound || r.Problem == nil || r.Problem.Code != "not_found" || r.Problem.Detail != want {
				t.Errorf("item %d: %+v, want the 404 %q", i, r, want)
			}
			if st := w.get(w.lead, k[i], nil).Ticket.State; st != "awaiting-approval" {
				t.Errorf("%s moved to %s", k[i], st)
			}
		}
		if n := len(w.events(k[0])) + len(w.events(k[1])); n != events {
			t.Errorf("%d events after the outsider's batch, want %d", n, events)
		}
	})
}
