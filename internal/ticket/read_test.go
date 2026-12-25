package ticket_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// TestTicketGetViews: ticket.get is compact by default (each text cut to
// 280 characters, each table to 10 rows, marked truncated, compact
// actors); full=true returns everything; fields= names the fields;
// max_chars= sets the cut.
func TestTicketGetViews(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		comment := strings.Repeat("Discount codes stack with gift cards. ", 30) // 1,140 characters
		var rows []any
		for i := 0; i < 15; i++ {
			rows = append(rows, body{"check": fmt.Sprintf("check %d", i), "result": "pass", "evidence": "run"})
		}
		key := w.create(w.lead, apitest.PA, body{"title": "Checkout flow: the total is wrong when a discount code and a gift card are combined",
			"fields": body{"approval_comment": comment, "verification": rows, "head_revision": "abc1234"}})

		compact := w.get(w.lead, key, nil).Ticket
		if n := utf8.RuneCountInString(compact.Fields["approval_comment"].(string)); n != ticket.CompactChars {
			t.Errorf("compact approval_comment has %d characters; want %d", n, ticket.CompactChars)
		}
		if n := len(compact.Fields["verification"].([]any)); n != ticket.CompactRows || !compact.Truncated {
			t.Errorf("compact verification has %d rows, truncated %v; want %d, true", n, compact.Truncated, ticket.CompactRows)
		}
		if compact.CreatedBy.ID != "" || compact.CreatedBy.Handle != "lead" || compact.CreatedBy.Credential != "web_session" {
			t.Errorf("compact created_by %+v", compact.CreatedBy)
		}

		full := w.get(w.lead, key, query("full", "true")).Ticket
		if full.Fields["approval_comment"] != comment || len(full.Fields["verification"].([]any)) != 15 || full.Truncated {
			t.Errorf("full view cut something: truncated %v", full.Truncated)
		}
		if full.CreatedBy.ID != w.ActorID("lead") || full.CreatedBy.CredentialID == "" {
			t.Errorf("full created_by %+v lacks the actor and credential ids", full.CreatedBy)
		}

		only := w.get(w.lead, key, query("fields", "head_revision")).Ticket
		if !reflect.DeepEqual(only.Fields, map[string]any{"head_revision": "abc1234"}) || only.Truncated {
			t.Errorf("fields=head_revision: %v, truncated %v", only.Fields, only.Truncated)
		}

		cut := w.get(w.lead, key, query("max_chars", "40")).Ticket
		if n := utf8.RuneCountInString(cut.Fields["approval_comment"].(string)); n != 40 || utf8.RuneCountInString(cut.Title) != 40 || !cut.Truncated {
			t.Errorf("max_chars=40: comment %d characters, title %q, truncated %v", n, cut.Title, cut.Truncated)
		}
		if got := w.get(w.lead, key, query("full", "true", "max_chars", "40")).Ticket; len(got.Fields["verification"].([]any)) != 15 {
			t.Errorf("full with max_chars cut the table's rows")
		}
	})
}

// TestTicketGetSummaryStatus (BAT-52): the read without the view gives the
// summary's status on one line, cut to CompactChars characters and marked
// truncated as a field's text is, whole and as written with full, and cut
// to max_chars; nothing when the summary has no status, and nothing beside
// view=current's own summary. Guard: ticket_summary_status.
func TestTicketGetSummaryStatus(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := w.create(w.lead, apitest.PA, body{"title": "The October export stops at page 3"})
		r := w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK)
		if strings.Contains(string(r.Body), "summary_status") || w.get(w.lead, key, nil).Ticket.Truncated {
			t.Errorf("with no status: %s; want no summary_status", r.Body)
		}
		set := func(status string) {
			t.Helper()
			w.lead.Call("summary.update", apitest.P{"key": key}, w.sumBody(key, body{"status": status})).WantStatus(t, http.StatusOK)
		}
		set("Pages 1 and 2 export.\n\n- Page 3 times out.")
		if g := w.get(w.lead, key, nil).Ticket; g.SummaryStatus != "Pages 1 and 2 export. - Page 3 times out." || g.Truncated {
			t.Errorf("summary_status %q, truncated %v; want the status on one line, uncut", g.SummaryStatus, g.Truncated)
		}
		if g := w.get(w.lead, key, query("view", "current")); g.Ticket.SummaryStatus != "" || g.Current.Summary.Status == "" {
			t.Errorf("view=current: summary_status %q beside its summary's %q; want the summary's alone", g.Ticket.SummaryStatus, g.Current.Summary.Status)
		}
		long := strings.Repeat("Página lista.\n", 40) // 560 characters
		set(long)
		if g := w.get(w.lead, key, nil).Ticket; utf8.RuneCountInString(g.SummaryStatus) != ticket.CompactChars || strings.Contains(g.SummaryStatus, "\n") || !g.Truncated {
			t.Errorf("a long status: %d characters, truncated %v; want %d, true", utf8.RuneCountInString(g.SummaryStatus), g.Truncated, ticket.CompactChars)
		}
		if g := w.get(w.lead, key, query("full", "true")).Ticket; strings.TrimSpace(g.SummaryStatus) != strings.TrimSpace(long) || g.Truncated {
			t.Errorf("full: summary_status %q, truncated %v; want it as written", g.SummaryStatus, g.Truncated)
		}
		if g := w.get(w.lead, key, query("max_chars", "20")).Ticket; utf8.RuneCountInString(g.SummaryStatus) != 20 || !g.Truncated {
			t.Errorf("max_chars=20: summary_status %q, truncated %v", g.SummaryStatus, g.Truncated)
		}
	})
}

// listKeys lists a workspace's tickets as c with q, every page, and
// returns the keys and the first page's total.
func (w *world) list(c *apitest.Client, ws string, q url.Values) ([]string, int) {
	w.t.Helper()
	var keys []string
	total := -1
	cursor := ""
	for page := 0; ; page++ {
		qq := url.Values{}
		for k, v := range q {
			qq[k] = v
		}
		if cursor != "" {
			qq.Set("cursor", cursor)
		}
		var out api.TicketListOut
		c.CallQuery("ticket.list", apitest.P{"ws": ws}, qq, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
		if total < 0 {
			total = out.Total
		}
		for _, r := range out.Tickets {
			keys = append(keys, r.Key)
		}
		if out.NextCursor == "" {
			return keys, total
		}
		if page > 100 {
			w.t.Fatal("ticket.list: over 100 pages")
		}
		cursor = out.NextCursor
	}
}

// TestTicketListFilters: state (repeatable), category, type, label and
// assignee (a handle or me) filter the list, with total counting the
// matches; another workspace's tickets never appear.
func TestTicketListFilters(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		dev := w.Human("dev-1", apitest.Member, apitest.PA)
		k1 := w.create(agent, apitest.PA, nil)
		k2 := w.create(agent, apitest.PA, body{"type": "bug", "labels": []any{"checkout"}, "assignees": []any{"impl-1"}})
		w.move(agent, k2, "ready", nil)
		k3 := w.create(agent, apitest.PA, body{"labels": []any{"docs"}, "assignees": []any{"dev-1"}})
		w.walk(agent, k3, "in-progress")
		k4 := w.create(agent, apitest.PA, body{"type": "bug"})
		w.move(w.lead, k4, "wont-fix", enter("wont-fix"))
		w.create(w.lead, apitest.PB, nil)

		cases := []struct {
			c    *apitest.Client
			q    url.Values
			want []string
		}{
			{agent, nil, []string{k1, k2, k3, k4}},
			{agent, query("state", "backlog"), []string{k1}},
			{agent, url.Values{"state": {"ready", "in-progress"}}, []string{k2, k3}},
			{agent, query("category", "closed"), []string{k4}},
			{agent, query("category", "active"), []string{k3}},
			{agent, query("category", "done"), nil},
			{agent, query("type", "bug"), []string{k2, k4}},
			{agent, query("label", "checkout"), []string{k2}},
			{agent, query("assignee", "dev-1"), []string{k3}},
			{agent, query("assignee", "me"), []string{k2}},
			{dev, query("assignee", "me"), []string{k3}},
			{agent, query("assignee", "nobody"), nil},
			{agent, query("type", "bug", "label", "checkout"), []string{k2}},
		}
		for _, c := range cases {
			keys, total := w.list(c.c, apitest.PA, c.q)
			if !reflect.DeepEqual(keys, c.want) || total != len(c.want) {
				t.Errorf("%s %v: %q, total %d; want %q", c.c.Handle, c.q, keys, total, c.want)
			}
		}
	})
}

// TestTicketListPaging: 20 rows by default, the limit up to 200, a cursor
// per page with as_of_seq held across the pages, and a cursor refused with
// other filters or forged.
func TestTicketListPaging(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		var want []string
		for i := 0; i < 25; i++ {
			want = append(want, w.create(w.lead, apitest.PA, nil))
		}
		var p1, p2 api.TicketListOut
		w.lead.Call("ticket.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &p1)
		if len(p1.Tickets) != ticket.DefaultLimit || p1.Total != 25 || p1.NextCursor == "" {
			t.Fatalf("first page: %d rows, total %d, cursor %q", len(p1.Tickets), p1.Total, p1.NextCursor)
		}
		w.create(w.lead, apitest.PA, nil) // a write between pages
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query("cursor", p1.NextCursor), nil).WantStatus(t, http.StatusOK).JSON(t, &p2)
		if p2.AsOfSeq != p1.AsOfSeq || p2.NextCursor != "" || len(p2.Tickets) != 6 {
			t.Errorf("second page: as_of_seq %d (first %d), %d rows, cursor %q", p2.AsOfSeq, p1.AsOfSeq, len(p2.Tickets), p2.NextCursor)
		}
		if keys, _ := w.list(w.lead, apitest.PA, query("limit", "7")); !reflect.DeepEqual(keys, append(want, "PA-26")) {
			t.Errorf("limit=7: %q", keys)
		}
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query("cursor", p1.NextCursor, "type", "bug"), nil).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
		w.lead.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query("cursor", "bm90IGEgY3Vyc29y"), nil).
			WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
	})
}

// TestChangedSinceScan: while writes run between the pages of a
// changed_since_seq scan, no ticket repeats within the scan, every page
// reports the as_of_seq the first pinned, and every ticket changed during
// the scan appears in the next scan, which starts from that as_of_seq
// (guard scan_pin).
func TestChangedSinceScan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-a", "implementer")
		// changed_since_seq=0 is the same as none, a list in key order; a
		// scan starts after an event.
		w.create(agent, apitest.PA, nil)
		var all []string
		for i := 0; i < 24; i++ {
			all = append(all, w.create(agent, apitest.PA, nil))
		}
		scan := func(since int64, during func(seen []string)) (keys []string, asOf int64) {
			t.Helper()
			cursor := ""
			for {
				q := query("changed_since_seq", fmt.Sprint(since), "limit", "5")
				if cursor != "" {
					q.Set("cursor", cursor)
				}
				var out api.TicketListOut
				agent.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, q, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
				if asOf == 0 {
					asOf = out.AsOfSeq
				} else if out.AsOfSeq != asOf {
					t.Fatalf("a page of the scan reports as_of_seq %d; the first reported %d", out.AsOfSeq, asOf)
				}
				prev := int64(0)
				for _, r := range out.Tickets {
					if r.UpdatedSeq <= since || r.UpdatedSeq > asOf || r.UpdatedSeq < prev {
						t.Fatalf("%s at updated_seq %d in a scan after %d as of %d, after %d", r.Key, r.UpdatedSeq, since, asOf, prev)
					}
					prev = r.UpdatedSeq
					keys = append(keys, r.Key)
				}
				if out.NextCursor == "" {
					return keys, asOf
				}
				cursor = out.NextCursor
				if during != nil {
					during(keys)
				}
			}
		}

		// Between pages, change a ticket the scan has returned and one it
		// has not reached.
		changed := map[string]bool{}
		first, asOf := scan(1, func(seen []string) {
			for _, k := range []string{seen[len(seen)-1], all[len(all)-1-len(changed)/2]} {
				w.update(agent, k, body{"title": "Changed during the scan " + fmt.Sprint(len(changed))}).WantStatus(t, http.StatusOK)
				changed[k] = true
			}
		})
		seen := map[string]int{}
		for _, k := range first {
			seen[k]++
			if seen[k] > 1 {
				t.Errorf("%s repeats within one scan", k)
			}
		}
		for _, k := range all {
			if seen[k] == 0 && !changed[k] {
				t.Errorf("%s, unchanged, is missing from the scan", k)
			}
		}
		next, _ := scan(asOf, nil)
		inNext := map[string]bool{}
		for _, k := range next {
			inNext[k] = true
		}
		for k := range changed {
			if !inNext[k] {
				t.Errorf("%s changed during the scan but is missing from the next one", k)
			}
		}
		if len(next) != len(changed) {
			t.Errorf("the next scan holds %q; want only the %d changed", next, len(changed))
		}

		// Then with a writer changing tickets concurrently, a chain of
		// scans, each starting from the as_of_seq the one before pinned:
		// no scan returns a ticket twice, and each ticket appears in the
		// scan whose window holds its last change.
		concurrentScans(t, w, agent, all, scan)
	})
}

// concurrentScans runs a chain of changed_since_seq scans while a second
// agent session updates tickets as fast as it can, waiting for at least
// one write between pages, then checks the chain against each ticket's
// last change.
func concurrentScans(t *testing.T, w *world, scanner *apitest.Client, keys []string,
	scan func(since int64, during func(seen []string)) ([]string, int64)) {
	t.Helper()
	writer := w.Agent("impl-2", "box-b", "implementer")
	versions := map[string]int64{}
	for _, k := range keys {
		versions[k] = w.version(k)
	}
	var writes atomic.Int64
	failed := make(chan string, 1)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			k := keys[(i*7)%len(keys)]
			r := writer.Call("ticket.update", apitest.P{"key": k},
				body{"expected_version": versions[k], "title": fmt.Sprintf("Changed by a concurrent writer %d", i)})
			var out api.TicketUpdateOut
			if r.Status != http.StatusOK || json.Unmarshal(r.Body, &out) != nil {
				failed <- fmt.Sprintf("ticket.update %s: %d %s", k, r.Status, r.Body)
				return
			}
			versions[k] = out.Ticket.Version
			writes.Add(1)
		}
	}()
	// wait returns once the writer has written again since it was called.
	wait := func([]string) {
		n := writes.Load()
		for end := time.Now().Add(10 * time.Second); writes.Load() == n && time.Now().Before(end); {
			select {
			case msg := <-failed:
				failed <- msg
				return
			case <-stopped:
				return
			case <-time.After(time.Millisecond):
			}
		}
	}
	type window struct {
		since, asOf int64
		keys        []string
	}
	var chain []window
	since := int64(1)
	for i := 0; i < 4; i++ {
		got, asOf := scan(since, wait)
		chain = append(chain, window{since, asOf, got})
		since = asOf
	}
	close(stop)
	<-stopped
	select {
	case msg := <-failed:
		t.Fatalf("the concurrent writer: %s", msg)
	default:
	}
	got, asOf := scan(since, nil)
	chain = append(chain, window{since, asOf, got})
	if writes.Load() < 4 {
		t.Fatalf("the writer wrote %d times during the scans; want at least 4", writes.Load())
	}

	var all api.TicketListOut
	scanner.CallQuery("ticket.list", apitest.P{"ws": apitest.PA}, query("limit", "200"), nil).WantStatus(t, http.StatusOK).JSON(t, &all)
	last := map[string]int64{}
	for _, r := range all.Tickets {
		last[r.Key] = r.UpdatedSeq
	}
	for i, win := range chain {
		in := map[string]int{}
		for _, k := range win.keys {
			if in[k]++; in[k] > 1 {
				t.Errorf("scan %d (after %d, as of %d): %s repeats", i, win.since, win.asOf, k)
			}
		}
		for _, k := range keys {
			if s := last[k]; s > win.since && s <= win.asOf && in[k] == 0 {
				t.Errorf("scan %d (after %d, as of %d) misses %s, last changed at %d", i, win.since, win.asOf, k, s)
			}
		}
	}
	t.Logf("%d concurrent writes across %d scans", writes.Load(), len(chain))
}

// TestBoard: the board lists the workflow's states in config order, each
// with its category, count and WIP limit (shown only), and compact cards
// ordered by priority then number, each with its last change's actor.
func TestBoard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		agent := w.Agent("impl-1", "box-b", "implementer")
		viewer := w.Human("view-1", apitest.Viewer, apitest.PA)
		low := w.create(w.lead, apitest.PA, body{"priority": "low"})
		urgent := w.create(w.lead, apitest.PA, body{"priority": "urgent", "labels": []any{"checkout"}, "assignees": []any{"impl-1"}})
		normal := w.create(agent, apitest.PA, nil)
		moved := w.create(agent, apitest.PA, nil)
		w.walk(agent, moved, "in-progress")

		var b api.BoardGetOut
		viewer.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
		var states []string
		for _, c := range b.Columns {
			states = append(states, c.State)
		}
		if want := []string{"backlog", "ready", "in-progress", "in-review", "awaiting-approval", "approved", "done", "wont-fix", "duplicate"}; !reflect.DeepEqual(states, want) {
			t.Errorf("columns %q; want %q", states, want)
		}
		var configVersion, eventSeq int64
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT config_version, event_seq FROM workspace WHERE key = ?",
			apitest.PA).Scan(&configVersion, &eventSeq); err != nil {
			t.Fatal(err)
		}
		if b.Workspace != "PA" || b.ConfigVersion != configVersion || b.AsOfSeq != eventSeq {
			t.Errorf("board %s v%d as of %d; want PA v%d as of %d", b.Workspace, b.ConfigVersion, b.AsOfSeq, configVersion, eventSeq)
		}
		backlog, active := b.Columns[0], b.Columns[2]
		var order []string
		for _, c := range backlog.Cards {
			order = append(order, c.Key)
		}
		if backlog.Count != 3 || !reflect.DeepEqual(order, []string{urgent, normal, low}) || backlog.Category != "backlog" {
			t.Errorf("backlog: count %d, cards %q; want 3, %q", backlog.Count, order, []string{urgent, normal, low})
		}
		if c := backlog.Cards[0]; !reflect.DeepEqual(c.Labels, []string{"checkout"}) || !reflect.DeepEqual(c.Assignees, []string{"impl-1"}) ||
			c.Changed.By.Handle != "lead" || c.Version != 1 {
			t.Errorf("card %+v", c)
		}
		// The Basic workflow counts work in progress by claims, so its
		// in-progress column has no WIP limit (BAT-D102).
		if active.Count != 1 || active.WIP != 0 || active.Category != "active" || active.Cards[0].Key != moved {
			t.Errorf("in-progress column %+v", active)
		}
		if by := active.Cards[0].Changed.By; by.Handle != "impl-1" || by.HostLabel != "box-b" || by.Session != agent.SessionID || by.Role != "implementer" {
			t.Errorf("the moved card's last change by %+v; want impl-1 on box-b in its session", by)
		}
		if b.Columns[1].Count != 0 || b.Columns[1].Cards == nil {
			t.Errorf("an empty column: %+v", b.Columns[1])
		}
	})
}

// TestBoardHidesDoneAfter7Days: done and closed tickets leave the board 7
// days after entering their state, on the fake clock; the list keeps them
// (guard board_hide).
func TestBoardHidesDoneAfter7Days(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		done := w.create(w.lead, apitest.PA, nil)
		w.walk(w.lead, done, "done")
		closed := w.create(w.lead, apitest.PA, nil)
		w.move(w.lead, closed, "wont-fix", enter("wont-fix"))
		open := w.create(w.lead, apitest.PA, nil)

		// Seven days on, every session of the cast has passed its idle
		// limit, so a human who signs in then reads the board.
		var dev *apitest.Client
		counts := func() (int, int, int) {
			var b api.BoardGetOut
			dev.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
			n := map[string]int{}
			for _, c := range b.Columns {
				n[c.State] = c.Count
			}
			return n["done"], n["wont-fix"], n["backlog"]
		}
		w.Clock.Advance(ticket.BoardKeep - time.Millisecond)
		dev = w.Human("dev-1", apitest.Member, apitest.PA)
		if d, c, o := counts(); d != 1 || c != 1 || o != 1 {
			t.Errorf("just under 7 days: done %d, wont-fix %d, backlog %d; want 1 each", d, c, o)
		}
		w.Clock.Advance(time.Millisecond)
		if d, c, o := counts(); d != 0 || c != 0 || o != 1 {
			t.Errorf("at 7 days: done %d, wont-fix %d, backlog %d; want 0, 0, 1", d, c, o)
		}
		if keys, _ := w.list(dev, apitest.PA, nil); !reflect.DeepEqual(keys, []string{done, closed, open}) {
			t.Errorf("the list after 7 days: %q", keys)
		}
		// Reopened, the ticket is back.
		r := dev.Call("ticket.transition", apitest.P{"key": closed},
			body{"expected_version": w.get(dev, closed, nil).Ticket.Version, "to": "ready", "reason": "Not a duplicate after all"})
		r.WantStatus(t, http.StatusOK)
		var b api.BoardGetOut
		dev.Call("board.get", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &b)
		if b.Columns[1].Count != 1 {
			t.Errorf("the reopened ticket is not on the board")
		}
	})
}
