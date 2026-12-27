package workspace_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// The list budgets of appendix C2 (plan section 9; slice 1 ruling R14): a
// row at most 360 bytes, a page at most 8 KB, at the write limits.
const (
	rowBudget  = 360
	pageBudget = 8 * 1024
)

// listed is one page of a list, as sent.
type listed struct {
	body []byte
	rows []json.RawMessage
	next string
}

// pages walks a list operation from its first page to its last with
// limit=200, returning each page as sent.
func pages(t *testing.T, c *apitest.Client, op string, params apitest.P, member string) []listed {
	t.Helper()
	var out []listed
	cursor := ""
	for i := 0; i < 100; i++ {
		q := url.Values{"limit": {"200"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		r := c.CallQuery(op, params, q, nil).WantStatus(t, http.StatusOK)
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(r.Body, &doc); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		var p listed
		p.body = r.Body
		if err := json.Unmarshal(doc[member], &p.rows); err != nil {
			t.Fatalf("%s.%s: %v", op, member, err)
		}
		if raw, ok := doc["next_cursor"]; ok {
			if err := json.Unmarshal(raw, &p.next); err != nil {
				t.Fatal(err)
			}
		}
		out = append(out, p)
		if p.next == "" {
			return out
		}
		if p.next == cursor {
			t.Fatalf("%s: next_cursor %q did not move", op, cursor)
		}
		cursor = p.next
	}
	t.Fatalf("%s: no last page after 100", op)
	return nil
}

// checkPages checks every page and row against its budget, and returns the
// rows in the order paged.
func checkPages(t *testing.T, op string, ps []listed) []json.RawMessage {
	t.Helper()
	var rows []json.RawMessage
	for i, p := range ps {
		if len(p.body) > pageBudget {
			t.Errorf("%s: page %d is %d bytes, over %d", op, i, len(p.body), pageBudget)
		}
		if len(p.rows) == 0 {
			t.Errorf("%s: page %d holds no row", op, i)
		}
		for _, row := range p.rows {
			if len(row) > rowBudget {
				t.Errorf("%s: a %d-byte row, over %d: %s", op, len(row), rowBudget, row)
			}
		}
		rows = append(rows, p.rows...)
	}
	return rows
}

// TestListsAtLimits: member.list and workspace.list hold their budgets at
// the write limits, in Latin, a three-byte script and text JSON escapes
// (appendix C2; slice 1 ruling R14). Thirty members, and a human in
// twenty-six workspaces, each with an 80-character display or workspace
// name and 20 role labels of 40 characters: every row is at most 360
// bytes, its name and role labels cut, with roles_count and truncated;
// every page of up to 200 rows stops at 8 KB, and the cursor reaches every
// row once, in order. member.get and workspace.get return what a row cut,
// whole. Guards: member_row_fit, page_bytes.
func TestListsAtLimits(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		for _, s := range scripts {
			t.Run(s.name, func(t *testing.T) { listsAtLimits(t, engine, s) })
		}
	})
}

func listsAtLimits(t *testing.T, engine store.Engine, s script) {
	w := apitest.New(t, engine)
	lead := w.Lead()
	var roles []string
	for i := 0; i < 20; i++ {
		roles = append(roles, long(fmt.Sprintf("r%02d-", i)))
	}

	// member.list: thirty members of PA beside lead, every other one
	// disabled, which its row says within the budget.
	want := []string{"lead"}
	disabled := map[string]bool{}
	for i := 0; i < 30; i++ {
		h := long(fmt.Sprintf("m%02d-", i))
		w.HumanWithRoles(h, apitest.Member, roles, apitest.PA)
		exec(t, w, "UPDATE actor SET display_name = ? WHERE handle = ?", s.text(fmt.Sprintf("d%02d", i), 80), h)
		if i%2 == 0 {
			exec(t, w, "UPDATE actor SET disabled_at = ? WHERE handle = ?", w.Clock.NowMs(), h)
			disabled[h] = true
		}
		want = append(want, h)
	}
	ps := pages(t, lead, "member.list", apitest.P{"ws": apitest.PA}, "members")
	if len(ps) < 2 {
		t.Errorf("member.list: thirty-one rows at the limits came in %d page, want more than one", len(ps))
	}
	var got []string
	for _, row := range checkPages(t, "member.list", ps) {
		var m api.MemberView
		if err := json.Unmarshal(row, &m); err != nil {
			t.Fatal(err)
		}
		got = append(got, m.Handle)
		if m.Disabled != disabled[m.Handle] {
			t.Errorf("member.list row of %s: disabled %v, want %v", m.Handle, m.Disabled, disabled[m.Handle])
		}
		if m.Handle == "lead" {
			continue
		}
		if !m.Truncated || m.RolesCount != 20 || len(m.Roles) >= 20 || !strings.HasSuffix(m.DisplayName, "…") {
			t.Errorf("member.list row of %s: truncated %v, %d of roles_count %d roles, display name %q", m.Handle, m.Truncated, len(m.Roles), m.RolesCount, m.DisplayName)
		}
		for i, r := range m.Roles {
			if r != roles[i] {
				t.Errorf("member.list row of %s: role %d is %q, want the first ones in order", m.Handle, i, r)
			}
		}
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("member.list paged\n %v\nwant\n %v", got, want)
	}
	var whole api.MemberGetOut
	lead.Call("member.get", apitest.P{"ws": apitest.PA, "handle": want[1]}, nil).WantStatus(t, http.StatusOK).JSON(t, &whole)
	if m := whole.Member; m.Truncated || m.RolesCount != 0 || len(m.Roles) != 20 || m.DisplayName != s.text("d00", 80) || !m.Disabled {
		t.Errorf("member.get of %s: truncated %v, %d roles, display name %q, disabled %v", want[1], m.Truncated, len(m.Roles), m.DisplayName, m.Disabled)
	}

	// workspace.list: a human in twenty-six workspaces besides PA.
	h := long("ws-member-")
	member := w.HumanWithRoles(h, apitest.Member, roles, apitest.PA)
	keys := []string{apitest.PA}
	for i := 0; i < 26; i++ {
		key := fmt.Sprintf("W%09d", i)
		lead.Call("workspace.create", nil, map[string]any{"key": key, "name": s.called(fmt.Sprintf("n%02d", i), 80), "admin": "lead"}).
			WantStatus(t, http.StatusCreated)
		lead.Call("member.add", apitest.P{"ws": key}, map[string]any{"handle": h, "access": "member", "roles": roles}).
			WantStatus(t, http.StatusCreated)
		keys = append(keys, key)
	}
	ps = pages(t, member, "workspace.list", nil, "workspaces")
	if len(ps) < 2 {
		t.Errorf("workspace.list: twenty-seven rows at the limits came in %d page, want more than one", len(ps))
	}
	got = got[:0]
	for _, row := range checkPages(t, "workspace.list", ps) {
		var ws api.WorkspaceSummary
		if err := json.Unmarshal(row, &ws); err != nil {
			t.Fatal(err)
		}
		got = append(got, ws.Key)
		if !ws.Truncated || ws.RolesCount != 20 || len(ws.Roles) >= 20 {
			t.Errorf("workspace.list row of %s: truncated %v, %d of roles_count %d roles", ws.Key, ws.Truncated, len(ws.Roles), ws.RolesCount)
		}
	}
	if strings.Join(got, ",") != strings.Join(keys, ",") {
		t.Errorf("workspace.list paged\n %v\nwant\n %v", got, keys)
	}
	var full api.WorkspaceGetOut
	member.Call("workspace.get", apitest.P{"ws": keys[1]}, nil).WantStatus(t, http.StatusOK).JSON(t, &full)
	if full.Workspace.Name != s.called("n00", 80) || full.Workspace.Membership == nil || len(full.Workspace.Membership.Roles) != 20 {
		t.Errorf("workspace.get of %s: name %q, membership %+v", keys[1], full.Workspace.Name, full.Workspace.Membership)
	}
}
