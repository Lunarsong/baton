package identity_test

import (
	"net/http"
	"net/url"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCursorOutlivesItsRow: session.list's and connection.list's cursors are
// keysets, so a page carries on after the cursor's row even when that row
// has left the list between pages: a session that ended under live=true, a
// connection an admin removed from the workspace filtered on. The client is
// never told the list is complete while rows go unlisted (slice 1 ruling
// R14; finding budgets-03). Guard keyset_cursor.
func TestCursorOutlivesItsRow(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		lead := w.Lead()

		// Four agent sessions on one connection, besides the lead's own.
		a := w.Agent("impl-1", "box-a", "implementer")
		for i := 0; i < 3; i++ {
			startSession(t, w, a, implementerInPA)
		}
		var first api.SessionListOut
		lead.CallQuery("session.list", nil, url.Values{"live": {"true"}, "limit": {"1"}}, nil).WantSuccess(t).JSON(t, &first)
		if len(first.Sessions) != 1 || first.NextCursor == "" {
			t.Fatalf("session.list live, limit 1: %d sessions, cursor %q", len(first.Sessions), first.NextCursor)
		}
		total := first.Total
		// The cursor's session ends between pages.
		lead.Call("session.revoke", apitest.P{"id": first.Sessions[0].ID}, body{"reason": "Rotated"}).WantSuccess(t)
		seen := map[string]bool{first.Sessions[0].ID: true}
		for cursor := first.NextCursor; cursor != ""; {
			var page api.SessionListOut
			lead.CallQuery("session.list", nil, url.Values{"live": {"true"}, "limit": {"1"}, "cursor": {cursor}}, nil).WantSuccess(t).JSON(t, &page)
			for _, s := range page.Sessions {
				if seen[s.ID] {
					t.Fatalf("session.list lists %s twice", s.ID)
				}
				seen[s.ID] = true
			}
			if len(page.Sessions) == 0 && page.NextCursor != "" {
				t.Fatal("an empty page with a cursor")
			}
			cursor = page.NextCursor
		}
		if len(seen) != total {
			t.Errorf("session.list's pages listed %d of the %d live sessions, after the cursor's session ended", len(seen), total)
		}

		// Three connections in PA and PB; the first listed in PB leaves it
		// between pages, by an admin of PB alone.
		for _, h := range []string{"impl-2", "impl-3", "impl-4"} {
			w.Agent(h, "box-"+h, "implementer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		}
		dev := w.Human("dev-1", apitest.Admin, apitest.PB)
		q := url.Values{"workspace": {apitest.PB}, "limit": {"1"}}
		var m1 api.ConnectionListOut
		lead.CallQuery("connection.list", nil, q, nil).WantSuccess(t).JSON(t, &m1)
		if len(m1.Connections) != 1 || m1.NextCursor == "" || m1.Total != 3 {
			t.Fatalf("connection.list in PB, limit 1: %d connections of %d, cursor %q", len(m1.Connections), m1.Total, m1.NextCursor)
		}
		dev.Call("connection.revoke", apitest.P{"id": m1.Connections[0].ID}, body{"reason": "Leaving PB"}).WantStatus(t, http.StatusOK)
		listed := map[string]bool{m1.Connections[0].ID: true}
		for cursor := m1.NextCursor; cursor != ""; {
			q.Set("cursor", cursor)
			var page api.ConnectionListOut
			lead.CallQuery("connection.list", nil, q, nil).WantSuccess(t).JSON(t, &page)
			for _, m := range page.Connections {
				if listed[m.ID] {
					t.Fatalf("connection.list lists %s twice", m.ID)
				}
				listed[m.ID] = true
			}
			cursor = page.NextCursor
		}
		if len(listed) != 3 {
			t.Errorf("connection.list's pages listed %d of the 3 connections in PB, after the cursor's connection left PB", len(listed))
		}

		// A cursor no list gave is refused.
		lead.CallQuery("session.list", nil, url.Values{"cursor": {"not-a-cursor"}}, nil).WantProblem(t, http.StatusBadRequest, "validation_failed")
		lead.CallQuery("connection.list", nil, url.Values{"cursor": {"m_00000000000000000000000000"}}, nil).
			WantProblem(t, http.StatusBadRequest, "validation_failed")
	})
}
