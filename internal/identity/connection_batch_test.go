package identity_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// itemProblem decodes a batch result's problem document.
func itemProblem(t *testing.T, r api.ConnectionUpdateBatchResult) problem.Problem {
	t.Helper()
	var p problem.Problem
	b, _ := json.Marshal(r.Problem)
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatalf("item %d's problem: %s", r.Index, b)
	}
	return p
}

// TestConnectionUpdateBatch (BAT-38; rulings R45, R46): Team's grid saves
// many connections' permissions in one connection.update_batch, each item
// its own connection.update. Each item is authorized as itself: an admin of
// PA alone changes a PA connection, and the same batch's connection that
// also lists PB fails alone with 403 access_required. A connection changed
// meanwhile fails alone with 409 version_conflict and the others change,
// a removal ending that connection's live sessions (sessions_ended). The
// same batch again changes nothing twice: each item's key is the batch's,
// "#" and its index. The batch takes web credentials only.
func TestConnectionUpdateBatch(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()
		qa := w.Human("qa", apitest.Admin, apitest.PA)
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-2", "box-b", "implementer")
		both := w.Agent("rev-1", "box-c", "reviewer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		item := func(handle, id string, version int64, scopes []string, confirm ...string) body {
			it := body{"handle": handle, "id": id, "expected_version": version, "scopes": scopes}
			if len(confirm) > 0 {
				it["confirm"] = confirm
			}
			return it
		}
		send := func(c *apitest.Client, key string, items ...body) api.ConnectionUpdateBatchOut {
			t.Helper()
			var out api.ConnectionUpdateBatchOut
			c.Call("connection.update_batch", nil, body{"idempotency_key": key, "updates": items}).WantStatus(t, http.StatusOK).JSON(t, &out)
			if len(out.Results) != len(items) {
				t.Fatalf("%d results for %d items: %+v", len(out.Results), len(items), out.Results)
			}
			return out
		}

		// Each item authorized as itself.
		av, _ := connectionVersion(t, lead, a.ConnectionID)
		bothV, _ := connectionVersion(t, lead, both.ConnectionID)
		out := send(qa, "ui-q1",
			item("impl-1", a.ConnectionID, av, []string{"read", "write", "attach", "decide"}, "decide"),
			item("rev-1", both.ConnectionID, bothV, []string{"read", "write", "attach"}))
		if r := out.Results[0]; r.Status != http.StatusOK || r.Key != a.ConnectionID || r.Ack == nil || r.Ack.Connection.Version != av+1 {
			t.Errorf("qa's PA item: %+v", r)
		}
		if r := out.Results[1]; r.Status != http.StatusForbidden || r.Index != 1 || r.Key != both.ConnectionID ||
			itemProblem(t, r).Code != problem.CodeAccessRequired {
			t.Errorf("qa's PA and PB item: %+v", r)
		}
		if _, s := connectionVersion(t, lead, a.ConnectionID); strings.Join(s, ",") != "attach,decide,read,write" {
			t.Errorf("impl-1's scopes after qa's batch: %v", s)
		}
		if v, s := connectionVersion(t, lead, both.ConnectionID); v != bothV || strings.Join(s, ",") != "read,write" {
			t.Errorf("rev-1's connection after the refused item: version %d, scopes %v", v, s)
		}

		// A connection changed meanwhile fails alone; the other changes.
		bv, _ := connectionVersion(t, lead, b.ConnectionID)
		batch := []body{
			item("impl-1", a.ConnectionID, av, []string{"read"}),
			item("impl-2", b.ConnectionID, bv, []string{"read"}),
		}
		out = send(lead, "ui-l1", batch...)
		if r := out.Results[0]; r.Status != http.StatusConflict || itemProblem(t, r).Code != problem.CodeVersionConflict {
			t.Errorf("the stale item: %+v", r)
		}
		if r := out.Results[1]; r.Status != http.StatusOK || r.Ack == nil || r.Ack.SessionsEnded != 1 {
			t.Errorf("impl-2's item: %+v", r)
		}
		if _, s := connectionVersion(t, lead, a.ConnectionID); strings.Join(s, ",") != "attach,decide,read,write" {
			t.Errorf("impl-1's scopes after its stale item: %v", s)
		}
		if _, s := connectionVersion(t, lead, b.ConnectionID); strings.Join(s, ",") != "read" {
			t.Errorf("impl-2's scopes after the batch: %v", s)
		}
		if sessionEnd(t, w, b.SessionID) == "" {
			t.Error("the removal left impl-2's session live")
		}

		// The same batch again changes nothing twice.
		updated := one[int64](t, w, "SELECT COUNT(*) FROM event WHERE type = 'connection.updated' AND object_id = ?", b.ConnectionID)
		ended := one[int64](t, w, "SELECT COUNT(*) FROM event WHERE type = 'session.ended'")
		out = send(lead, "ui-l1", batch...)
		if out.Results[0].Status != http.StatusConflict || out.Results[1].Status != http.StatusOK || out.Results[1].Ack == nil ||
			out.Results[1].Ack.Connection.Version != bv+1 {
			t.Errorf("the retry: %+v", out.Results)
		}
		if n := one[int64](t, w, "SELECT COUNT(*) FROM event WHERE type = 'connection.updated' AND object_id = ?", b.ConnectionID); n != updated {
			t.Errorf("connection.updated for impl-2: %d after the retry, %d before", n, updated)
		}
		if n := one[int64](t, w, "SELECT COUNT(*) FROM event WHERE type = 'session.ended'"); n != ended {
			t.Errorf("session.ended: %d after the retry, %d before", n, ended)
		}

		// Web credentials only: an agent's session is refused whole.
		v, _ := connectionVersion(t, lead, a.ConnectionID)
		a.Call("connection.update_batch", nil, body{"idempotency_key": "agent-1",
			"updates": []body{item("impl-1", a.ConnectionID, v, []string{"read", "write", "attach", "decide", "propose"}, "propose")}}).
			WantProblem(t, http.StatusForbidden, problem.CodeHumanOnly)
		if v2, _ := connectionVersion(t, lead, a.ConnectionID); v2 != v {
			t.Errorf("the agent's batch changed the connection: version %d, then %d", v, v2)
		}
		w.Check(t)
	})
}
