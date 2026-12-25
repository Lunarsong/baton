package ticket_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// listKeys lists PA's tickets as c under q, every row's key.
func (w *world) listKeys(c *apitest.Client, q url.Values) ([]string, map[string]api.TicketRow) {
	w.t.Helper()
	q.Set("limit", "200")
	var out api.TicketListOut
	c.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	var keys []string
	rows := map[string]api.TicketRow{}
	for _, r := range out.Tickets {
		keys = append(keys, r.Key)
		rows[r.Key] = r
	}
	slices.Sort(keys)
	return keys, rows
}

func sorted(keys ...string) []string {
	slices.Sort(keys)
	return keys
}

// TestListCreatedBy (BAT-244; guards created_by_filter and row_creator):
// ticket.list created_by=<handle>|me lists the tickets that handle filed,
// arcs and tasks alike, and nothing for an unknown handle. Every row,
// not only an arc's, carries created_by, and it names the same filer as
// ticket.get's created_by and as the filter, which reads the ticket's own
// created_by.
func TestListCreatedBy(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-k", "implementer", apitest.WithScopes("read", "write"))
		task := w.create(impl, apitest.PA, body{"title": "Fix the total"})
		idea := w.create(impl, apitest.PA, body{"type": "arc", "title": "Cache the tax table"})
		mine := w.create(w.lead, apitest.PA, body{"title": "Rotate the password"})
		if got, _ := w.listKeys(w.lead, url.Values{"created_by": {"me"}}); !slices.Contains(got, mine) || slices.Contains(got, task) || slices.Contains(got, idea) {
			t.Errorf("created_by=me as %s lists %v; want %s and neither of impl-1's %s, %s", w.lead.Handle, got, mine, task, idea)
		}
		if got, _ := w.listKeys(w.lead, url.Values{"created_by": {"impl-1"}}); !slices.Equal(got, sorted(task, idea)) {
			t.Errorf("created_by=impl-1 lists %v; want %v", got, sorted(task, idea))
		}
		if got, _ := w.listKeys(impl, url.Values{"created_by": {"me"}}); !slices.Equal(got, sorted(task, idea)) {
			t.Errorf("created_by=me as impl-1 lists %v; want %v", got, sorted(task, idea))
		}
		if got, _ := w.listKeys(w.lead, url.Values{"created_by": {"nobody"}}); len(got) != 0 {
			t.Errorf("created_by=nobody lists %v; want none", got)
		}
		// A page's cursor holds its filer: under another created_by it is refused.
		var page api.TicketListOut
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"created_by": {"impl-1"}, "limit": {"1"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &page)
		if page.NextCursor == "" {
			t.Fatalf("created_by=impl-1 limit=1 has no next_cursor")
		}
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"created_by": {"me"}, "cursor": {page.NextCursor}}, nil).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		_, rows := w.listKeys(w.lead, url.Values{})
		for _, k := range []string{task, idea, mine} {
			r, g := rows[k], w.get(w.lead, k, nil)
			if r.CreatedBy == nil || r.CreatedBy.Handle != g.Ticket.CreatedBy.Handle || r.CreatedBy.Kind != g.Ticket.CreatedBy.Kind {
				t.Errorf("%s's row names created_by %+v; ticket.get names %s/%s", k, r.CreatedBy, g.Ticket.CreatedBy.Handle, g.Ticket.CreatedBy.Kind)
			}
			if r.Category != g.Ticket.Category || r.UpdatedAt == 0 {
				t.Errorf("%s's row has category %q, updated_at %d; want ticket.get's %q and a time", k, r.Category, r.UpdatedAt, g.Ticket.Category)
			}
		}
	})
}

// TestListStatus (BAT-244; guard status_category): ticket.list status=open
// lists the tickets in a state of category backlog, ready, active or
// review; status=done those in done or closed; both, every one. A
// category the status excludes lists nothing.
func TestListStatus(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		back := w.create(w.lead, apitest.PA, body{"title": "Search by email"})
		active := w.create(w.lead, apitest.PA, body{"title": "Fix the total"})
		done := w.create(w.lead, apitest.PA, body{"title": "Rotate the password"})
		closed := w.create(w.lead, apitest.PA, body{"title": "Old export"})
		w.setState(active, "in-progress")
		w.setState(done, "done")
		w.setState(closed, "wont-fix")
		mine := url.Values{"created_by": {"me"}}
		with := func(kv ...string) url.Values {
			q := url.Values{"created_by": {"me"}}
			for i := 0; i < len(kv); i += 2 {
				q.Add(kv[i], kv[i+1])
			}
			return q
		}
		all, _ := w.listKeys(w.lead, mine)
		for _, c := range []struct {
			q    url.Values
			want []string
		}{
			{with("status", "open"), sorted(back, active)},
			{with("status", "done"), sorted(done, closed)},
			{with("status", "open", "status", "done"), all},
			{with("status", "done", "category", "done"), sorted(done)},
			{with("status", "open", "status", "done", "category", "done"), sorted(done)},
			{with("status", "open", "category", "done"), nil},
		} {
			if got, _ := w.listKeys(w.lead, c.q); !slices.Equal(got, c.want) {
				t.Errorf("ticket.list %s lists %v; want %v", c.q.Encode(), got, c.want)
			}
		}
	})
}

// TestListUnknownState (BAT-273; guard state_known): a state the workspace
// does not have, such as a state's label, is refused with the name meant and
// the states there are; an arc's states and a document's are its own too.
func TestListUnknownState(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.create(w.lead, apitest.PA, body{"title": "Fix the total"})
		w.setState(key, "in-progress")
		for _, c := range []struct {
			state []string
			want  string // in the refusal; "" lists
		}{
			{[]string{"in-progress"}, ""},
			{[]string{"done", "to-shape", "document"}, ""},
			{[]string{"In progress"}, `no state "In progress"; did you mean "in-progress"? Its states: backlog, `},
			{[]string{"in-progres"}, `did you mean "in-progress"?`},
			{[]string{"in-progress", "waiting"}, `no state "waiting". Its states: `},
			{[]string{"To shape"}, `did you mean "to-shape"?`},
		} {
			r := w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, url.Values{"state": c.state}, nil)
			if c.want == "" {
				r.WantStatus(t, http.StatusOK)
				continue
			}
			if p := r.WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "state" || !strings.Contains(p.Detail, c.want) {
				t.Errorf("ticket.list state %q refuses %q: %s; want state: … %s", c.state, p.Field, p.Detail, c.want)
			}
		}
	})
}
