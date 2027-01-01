package attach_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/attach"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestAdminStorage: admin.storage gives an operator the store's kind, free
// space and floor, and each workspace's stored bytes against its quota,
// which an upload moves (ruling 35; R157). An admin who is no operator, and
// a token, are refused. At the write limits, 48 more workspaces named with
// 80 characters in a three-byte script, a six-byte escape and quote-heavy
// text, each row is within 360 bytes, its name cut and marked truncated,
// each page within 8 KB, and following the cursors lists every workspace
// once. Guards storage_row_fit and page_bytes.
func TestAdminStorage(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		read := func(c *apitest.Client, cursor string, limit int) (*apitest.Response, api.AdminStorageOut) {
			t.Helper()
			q := map[string][]string{"limit": {fmt.Sprint(limit)}}
			if cursor != "" {
				q["cursor"] = []string{cursor}
			}
			r := c.CallQuery("admin.storage", nil, q, nil).WantStatus(t, http.StatusOK)
			var out api.AdminStorageOut
			r.JSON(t, &out)
			return r, out
		}
		_, before := read(w.lead, "", 20)
		if before.Store.Kind != "disk" || before.Store.FreeBytes == nil || *before.Store.FreeBytes <= 0 || before.Store.MinFreeBytes <= 0 {
			t.Errorf("the store's figures: %+v", before.Store)
		}
		data := pngBytes(t, 40, 30)
		w.uploaded(w.impl, w.ticket(), "a.png", data)
		_, after := read(w.lead, "", 20)
		var pa *api.WorkspaceStorage
		for i := range after.Workspaces {
			if after.Workspaces[i].Workspace == apitest.PA {
				pa = &after.Workspaces[i]
			}
		}
		if pa == nil || pa.StoredBytes != int64(len(data)) || pa.QuotaBytes != workflow.DefaultAttachmentQuota ||
			after.Store.StoredBytes != before.Store.StoredBytes+int64(len(data)) {
			t.Errorf("PA after an upload of %d bytes: %+v, in all %d", len(data), pa, after.Store.StoredBytes)
		}
		// An operator's alone, on the web.
		w.Human("adm", apitest.Admin, apitest.PA).Call("admin.storage", nil, nil).WantStatus(t, http.StatusForbidden)
		w.impl.Call("admin.storage", nil, nil).WantStatus(t, http.StatusForbidden)

		// At the write limits.
		scripts := []string{"漢", "\x01", "\"\\<&"}
		for i := 0; i < 48; i++ {
			name := []rune(fmt.Sprintf("n%02d ", i))
			for f := []rune(scripts[i%3]); len(name) < 80; {
				name = append(name, f[len(name)%len(f)])
			}
			key := fmt.Sprintf("WS%08d", i)
			w.lead.Call("workspace.create", nil, body{"key": key, "name": key, "admin": "lead"}).WantStatus(t, http.StatusCreated)
			// A new name holds no control character; one made by an older build may.
			if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE workspace SET name = ? WHERE key = ?", string(name), key); err != nil {
				t.Fatal(err)
			}
		}
		seen, pages, largest, cut := map[string]int{}, []int{}, 0, 0
		total := 0
		for cursor := ""; len(pages) < 20; {
			r, out := read(w.lead, cursor, 200)
			pages = append(pages, len(r.Body))
			total = out.Total
			if len(r.Body) > core.PageBudget || len(out.Workspaces) == 0 {
				t.Fatalf("a page of %d bytes with %d rows", len(r.Body), len(out.Workspaces))
			}
			var raw struct {
				Workspaces []json.RawMessage `json:"workspaces"`
			}
			_ = json.Unmarshal(r.Body, &raw)
			for i, row := range raw.Workspaces {
				largest = max(largest, len(row))
				if len(row) > core.RowBudget {
					t.Errorf("a row of %d bytes: %.120s", len(row), row)
				}
				ws := out.Workspaces[i]
				seen[ws.Workspace]++
				if strings.HasPrefix(ws.Workspace, "WS") && ws.Truncated {
					cut++
				}
			}
			if out.NextCursor == "" {
				break
			}
			cursor = out.NextCursor
		}
		t.Logf("admin.storage at limit 200: %d workspaces in pages of %v bytes, the largest row %d bytes, %d names cut", len(seen), pages,
			largest, cut)
		if len(seen) != total || total < 50 {
			t.Errorf("listed %d of %d workspaces", len(seen), total)
		}
		for k, n := range seen {
			if n != 1 {
				t.Errorf("%s listed %d times", k, n)
			}
		}
	})
}

// TestOldTextStateNamesWhatStandsFirst: what somebody has to do is named before
// the last failure, which it may have followed and which no later try mends.
func TestOldTextStateNamesWhatStandsFirst(t *testing.T) {
	short := &store.SpaceError{}
	for _, c := range []struct {
		state store.ClearState
		want  string
	}{
		{store.ClearState{}, api.OldTextSoon},
		{store.ClearState{FailingSince: 1}, api.OldTextFailing},
		{store.ClearState{FailingSince: 1, Short: short}, api.OldTextNoSpace},
		{store.ClearState{FailingSince: 1, Short: short, ByHand: true}, api.OldTextByHand},
	} {
		if got := attach.OldTextState(c.state); got != c.want {
			t.Errorf("%+v: %s, want %s", c.state, got, c.want)
		}
	}
}

// TestWorkspaceStorage: workspace.storage gives a workspace's admin its
// stored bytes against its quota, which an upload moves (ruling 35; R158);
// a member who is no admin, an agent's token, and an admin of another
// workspace are refused. Its answer is within WorkspaceStorageMax with
// every member at its widest. Guard access_level.
func TestWorkspaceStorage(t *testing.T) {
	widest := core.EncodedLen(api.WorkspaceStorageOut{Workspace: "ABCDEFGHIJ", StoredBytes: math.MaxInt64, QuotaBytes: math.MaxInt64,
		OldText: api.RedactionOldText{State: api.OldTextFailing, NotCleared: new(1_000_000), RuleEdits: 1_000_000, FailingSince: 9_999_999_999_999}, AsOfSeq: math.MaxInt64})
	if widest > api.WorkspaceStorageMax {
		t.Errorf("workspace.storage at its widest takes %d bytes, past %d", widest, api.WorkspaceStorageMax)
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		admin := w.Human("adm", apitest.Admin, apitest.PA)
		read := func() (*apitest.Response, api.WorkspaceStorageOut) {
			t.Helper()
			r := admin.Call("workspace.storage", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK)
			var out api.WorkspaceStorageOut
			r.JSON(t, &out)
			return r, out
		}
		_, before := read()
		data := pngBytes(t, 40, 30)
		w.uploaded(w.impl, w.ticket(), "a.png", data)
		r, after := read()
		t.Logf("workspace.storage: %d bytes (%d at its widest)", len(r.Body), widest)
		if after.Workspace != apitest.PA || after.StoredBytes != before.StoredBytes+int64(len(data)) ||
			after.QuotaBytes != workflow.DefaultAttachmentQuota || after.AsOfSeq <= before.AsOfSeq || len(r.Body) > api.WorkspaceStorageMax {
			t.Errorf("PA after an upload of %d bytes: %+v (before %+v), %d bytes", len(data), after, before, len(r.Body))
		}
		w.pat.Call("workspace.storage", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusForbidden)
		w.impl.Call("workspace.storage", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusForbidden)
		w.Human("adm-b", apitest.Admin, apitest.PB).Call("workspace.storage", apitest.P{"ws": apitest.PA}, nil).
			WantStatus(t, http.StatusNotFound)
	})
}
