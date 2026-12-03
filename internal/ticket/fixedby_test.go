package ticket_test

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// fixedRows lists c's Check rows of source fixed_by, each line of one
// fixer's rows read as its rows.
func fixedRows(t *testing.T, c *apitest.Client) []api.CheckRow {
	t.Helper()
	read := func(group string) []api.CheckRow {
		q := url.Values{"section": {api.SectionCheck}}
		if group != "" {
			q.Set("group", group)
		}
		var out api.NeedsGetOut
		c.CallQuery("needs.get", nil, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
		var rows []api.CheckRow
		for _, s := range out.Sections {
			if s.Section == api.SectionCheck {
				rows = append(rows, s.Checks...)
			}
		}
		return rows
	}
	var rows []api.CheckRow
	for _, r := range read("") {
		switch {
		case r.Source != ticket.CheckFixedBy:
		case r.Group != "":
			rows = append(rows, read(r.Group)...)
		default:
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Ticket < rows[j].Ticket })
	return rows
}

// TestFixedBy (R413.2; find-step plan, section 6; appendix B): when the
// fixer reaches done, each open ticket linked fixed-by it is at once a
// Check row of source fixed_by, "PA-7 is done and may have fixed PA-12",
// opening the fixed ticket, naming the fixer in target, for the fixed
// ticket's people: the person responsible for its agent assignee, its
// human assignee, else the workspace's admins; nobody else. There is none
// before the fixer is done; Not moved's reasons are not involved. A row
// leaves when its link is removed (Not fixed). Guard check_fixed_by.
func TestFixedBy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		pat := w.Human("pat", apitest.Member, apitest.PA)
		fixer := w.create(w.lead, apitest.PA, nil)
		byAgent := w.create(w.lead, apitest.PA, body{"assignees": []string{"impl-1"}})
		byPat := w.create(w.lead, apitest.PA, body{"assignees": []string{"pat"}})
		nobody := w.create(w.lead, apitest.PA, nil)
		links := map[string]string{}
		for _, k := range []string{byAgent, byPat, nobody} {
			var out api.LinkAddOut
			impl.Call("link.add", apitest.P{"key": k}, body{"idempotency_key": "fixed:" + k, "kind": "fixed-by", "target": fixer,
				"reason": "The rounding fix covers this total."}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			links[k] = out.Link.ID
		}
		if rows := fixedRows(t, w.lead); len(rows) != 0 {
			t.Errorf("fixed_by rows before %s is done: %+v; want none", fixer, rows)
		}
		w.walk(w.lead, fixer, "done")
		want := func(c *apitest.Client, keys ...string) {
			t.Helper()
			rows := fixedRows(t, c)
			if len(rows) != len(keys) {
				t.Fatalf("%s's fixed_by rows: %+v; want %v", c.Handle, rows, keys)
			}
			sort.Strings(keys)
			for i, r := range rows {
				if r.Ticket != keys[i] || r.Target != fixer || r.What != ticket.FixedByWords(fixer, keys[i]) || r.Read != "ticket.get" || r.Workspace != apitest.PA ||
					r.Object != links[keys[i]] {
					t.Errorf("%s's fixed_by row: %+v; want %s, target %s, %q, read ticket.get, object %s (its link)",
						c.Handle, r, keys[i], fixer, ticket.FixedByWords(fixer, keys[i]), links[keys[i]])
				}
			}
		}
		want(w.lead, byAgent, nobody)
		want(pat, byPat)
		// Not fixed removes the link the row names, with no lookup.
		pat.Call("link.remove", apitest.P{"key": byPat, "id": fixedRows(t, pat)[0].Object}, body{"idempotency_key": "notfixed:" + byPat, "expected_version": 1}).
			WantStatus(t, http.StatusOK)
		want(pat)
		w.Check(t)
		// Aged past Check's window, the fixer's done and the links are no
		// longer due: the rows leave (R458).
		age := (api.CheckDays*24*time.Hour + time.Minute).Milliseconds()
		for _, q := range []string{"UPDATE link SET created_at = created_at - ?", "UPDATE ticket SET state_entered_at = state_entered_at - ?"} {
			if _, err := w.Store().W.ExecContext(context.Background(), q, age); err != nil {
				t.Fatal(err)
			}
		}
		want(w.lead)
	})
}
