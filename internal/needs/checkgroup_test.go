package needs_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestCheckGroup (R403): a person's Check rows of one agent and situation
// make one line: impl-1's five hand-offs nobody picked up are one line,
// counted once, naming its tickets, whose id and time are its newest
// ticket's, so Acknowledge these n passes them all. needs.get's group
// lists the tickets with their titles and states, and the counts stay the
// lines'. A situation with one ticket reads as its row. Acknowledging the
// group alone leaves docs-1's row; a hand-off after it comes back as its
// own row. The agent's own Check is unchanged. Guards check_group and
// check_group_mark.
func TestCheckGroup(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.Agent("docs-1", "box-d", "implementer")
		assigned := func(title, agent string) string {
			t.Helper()
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("group"), "title": title,
				"summary": body{"goal": "The total is right."}, "assignees": []string{agent}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			w.move(w.lead, out.Ticket.Key, "ready", nil)
			return out.Ticket.Key
		}
		handOff := func(impl *apitest.Client, title string) string {
			t.Helper()
			k := assigned(title, "impl-1")
			take := body{"move_to": "in-progress", "expected_version": 2}
			if impl != w.impl {
				// In progress holds six, its WIP limit: lead moves it in past it.
				w.move(w.lead, k, "in-progress", body{"confirm_wip": true})
				take = body{}
			}
			impl.Call("claim.take", apitest.P{"key": k}, take).WantSuccess(t)
			impl.Call("handoff.write", apitest.P{"key": k}, body{"idempotency_key": w.key("handoff"),
				"stopped_at": "The parser is half done.", "release": true}).WantSuccess(t)
			return k
		}
		// docs-1's ticket is left alone an hour before the hand-offs, so its
		// row comes before their line: acknowledging the line alone must
		// still leave it, which Check's one cursor would not.
		left := assigned("Left alone", "docs-1")
		w.move(w.lead, left, "in-progress", nil)
		w.Advance(time.Hour)
		var handed []string
		titles := map[string]string{}
		for i := range 5 {
			title := fmt.Sprintf("Hand-off %d", i+1)
			k := handOff(w.impl, title)
			handed, titles[k] = append(handed, k), title
		}
		w.Advance(25 * time.Hour)

		rows := func() []api.CheckRow {
			t.Helper()
			return section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks
		}
		counted := func() int {
			t.Helper()
			return needs(t, w.lead, url.Values{"fields": {"counts"}}).Counts.Check
		}
		got := rows()
		if len(got) != 2 || counted() != 2 {
			t.Fatalf("lead's Check: %d lines, counted %d, want 2 and 2: %+v", len(got), counted(), got)
		}
		var g, s api.CheckRow
		for _, r := range got {
			if r.Source == api.CheckBehind {
				g = r
			} else {
				s = r
			}
		}
		if g.Group == "" || g.Count != 5 || g.Code != api.BehindHandoff || g.Actor != "impl-1" || g.Workspace != apitest.PA || g.StaleAt == 0 ||
			!slices.Equal(slices.Sorted(slices.Values(g.Tickets)), handed) || g.What != "impl-1 handed off 5 tickets that nobody picked up" || g.Ticket != "" {
			t.Fatalf("impl-1's hand-offs: %+v, want one line of 5, naming %v", g, handed)
		}
		if s.Source != api.CheckStale || s.Ticket != left || s.Group != "" || s.Count != 0 {
			t.Fatalf("docs-1's one ticket: %+v, want its own row", s)
		}

		// Show: the group's tickets, oldest first, with their titles and
		// states; the counts stay the lines'.
		shown := needs(t, w.lead, url.Values{"section": {api.SectionCheck}, "group": {g.Group}})
		ms := section(t, shown, api.SectionCheck)
		if len(ms.Checks) != 5 || ms.Count != 5 || shown.Counts.Check != 2 {
			t.Fatalf("the group's tickets: %d rows, count %d, counted %d: %+v", len(ms.Checks), ms.Count, shown.Counts.Check, ms.Checks)
		}
		// They fall due in one millisecond here, so they come in Check's
		// order, by id: the order of the line's keys.
		newest := ms.Checks[0]
		for i, m := range ms.Checks {
			if m.Ticket != g.Tickets[i] || m.Title != titles[m.Ticket] || m.State != "in-progress" || m.Source != api.CheckBehind || m.Group != "" {
				t.Fatalf("the group's ticket %d: %+v, want %s, %q, in-progress", i, m, g.Tickets[i], titles[g.Tickets[i]])
			}
			if m.At > newest.At || m.At == newest.At && m.ID > newest.ID {
				newest = m
			}
		}
		if g.At != newest.At || g.ID != newest.ID {
			t.Fatalf("the line's place is %d %s; its newest ticket's %d %s", g.At, g.ID, newest.At, newest.ID)
		}

		// The agent's own Check is a row per ticket, as before.
		impl := w.impl.SecondSession(t, "implementer")
		mine := section(t, needs(t, impl, url.Values{"section": {api.SectionCheck}}), api.SectionCheck).Checks
		if len(mine) != 5 || mine[0].Group != "" || mine[0].Move == "" {
			t.Fatalf("impl-1's own Check: %+v", mine)
		}

		// Acknowledging the group alone leaves docs-1's row.
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "group": g.Group, "at": g.At, "id": g.ID}).WantStatus(t, http.StatusOK)
		after := rows()
		if len(after) != 1 || after[0].Ticket != left || counted() != 1 {
			t.Fatalf("after acknowledging the group: %d lines, counted %d, want docs-1's alone: %+v", len(after), counted(), after)
		}
		if n := section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}, "group": {g.Group}}), api.SectionCheck).Count; n != 0 {
			t.Fatalf("an acknowledged group still lists %d tickets", n)
		}

		// A hand-off after it comes back as its own row; the five stay
		// acknowledged.
		late := handOff(impl, "Hand-off 6")
		w.Advance(25 * time.Hour)
		after = rows()
		if len(after) != 2 || counted() != 2 {
			t.Fatalf("after a sixth hand-off: %d lines, counted %d, want 2: %+v", len(after), counted(), after)
		}
		for _, r := range after {
			if r.Source == api.CheckBehind && (r.Ticket != late || r.Group != "" || r.Count != 0) {
				t.Fatalf("the sixth hand-off: %+v, want its own row", r)
			}
		}

		// A group names no other workspace's or caller's tickets: an
		// unknown group lists none, and a malformed one is refused.
		if n := section(t, needs(t, w.lead, url.Values{"section": {api.SectionCheck}, "group": {"g999.stale.a_x"}}), api.SectionCheck).Count; n != 0 {
			t.Fatalf("an unknown group lists %d tickets", n)
		}
		w.lead.CallQuery("needs.get", nil, url.Values{"group": {g.Group}}, nil).WantProblem(t, http.StatusBadRequest, "validation_failed")
		w.lead.Call("read_marker.set", nil, body{"scope": "fyi", "workspace": apitest.PA, "seq": 1, "group": g.Group}).WantProblem(t, http.StatusBadRequest, "validation_failed")
	})
}

// TestCheckGroupCursor (R403, P-15): Check's cursor passes a line by its
// newest ticket, and Acknowledge these n marks each line it passes. impl-1
// and impl-2 hand off two tickets each in PA, and impl-1 two in PB,
// interleaved an hour apart: three lines, one per agent, situation and
// workspace, each of 2, and impl-1's stale ticket in PB is a row of its
// own. Acknowledging the first page, of one line, leaves the other lines
// whole, though their older tickets are older than the
// line acknowledged. A ticket joining the acknowledged line later comes
// back alone, its first two staying acknowledged. Guards
// check_group_cursor and check_cursor_marks_lines.
func TestCheckGroupCursor(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl2 := w.Agent("impl-2", "box-b", "implementer")
		handOff := func(c *apitest.Client, ws, handle, title string) string {
			t.Helper()
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key("cursor"), "title": title,
				"summary": body{"goal": "The total is right."}, "assignees": []string{handle}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			w.move(w.lead, out.Ticket.Key, "ready", nil)
			c.Call("claim.take", apitest.P{"key": out.Ticket.Key}, body{"move_to": "in-progress", "expected_version": 2}).WantSuccess(t)
			c.Call("handoff.write", apitest.P{"key": out.Ticket.Key}, body{"idempotency_key": w.key("ho"), "stopped_at": "Half done.", "release": true}).WantSuccess(t)
			w.Advance(time.Hour)
			return out.Ticket.Key
		}
		a1 := handOff(w.impl, apitest.PA, "impl-1", "A1")
		b1 := handOff(impl2, apitest.PA, "impl-2", "B1")
		c1 := handOff(w.impl, apitest.PB, "impl-1", "C1")
		a2 := handOff(w.impl, apitest.PA, "impl-1", "A2")
		b2 := handOff(impl2, apitest.PA, "impl-2", "B2")
		c2 := handOff(w.impl, apitest.PB, "impl-1", "C2")
		var left api.TicketCreateOut
		w.lead.Call("ticket.create", apitest.P{"ws": apitest.PB}, body{"idempotency_key": w.key("cursor"), "title": "S1",
			"summary": body{"goal": "The total is right."}, "assignees": []string{"impl-1"}}).WantStatus(t, http.StatusCreated).JSON(t, &left)
		w.move(w.lead, left.Ticket.Key, "ready", nil)
		w.move(w.lead, left.Ticket.Key, "in-progress", nil)
		w.Advance(25 * time.Hour)
		check := func(q url.Values) api.NeedsSection {
			t.Helper()
			q.Set("section", api.SectionCheck)
			return section(t, needs(t, w.lead, q), api.SectionCheck)
		}
		type line struct {
			actor, ws string
			tickets   []string
		}
		lines := func() []line {
			t.Helper()
			var out []line
			for _, r := range check(url.Values{}).Checks {
				ks := r.Tickets
				if r.Group == "" {
					ks = []string{r.Ticket}
				}
				out = append(out, line{r.Actor, r.Workspace, slices.Sorted(slices.Values(ks))})
			}
			return out
		}
		// One line per agent, situation and workspace: a second agent in
		// the same situation, the same agent in a second workspace, and its
		// stale ticket there (a second situation), are lines of their own.
		want := []line{{"impl-1", apitest.PA, []string{a1, a2}}, {"impl-2", apitest.PA, []string{b1, b2}}, {"impl-1", apitest.PB, []string{c1, c2}}, {"impl-1", apitest.PB, []string{left.Ticket.Key}}}
		eq := func(a, b line) bool { return a.actor == b.actor && a.ws == b.ws && slices.Equal(a.tickets, b.tickets) }
		if got := lines(); !slices.EqualFunc(got, want, eq) {
			t.Fatalf("lead's Check: %+v, want a line per agent, situation and workspace: %+v", got, want)
		}

		// Acknowledge these 1, on a first page of one line: impl-1's PA line.
		first := check(url.Values{"limit": {"1"}})
		if len(first.Checks) != 1 || first.More != 3 || first.Checks[0].Actor != "impl-1" || first.Checks[0].Workspace != apitest.PA {
			t.Fatalf("the first page of one line: %+v", first)
		}
		shown := first.Checks[0]
		w.lead.Call("read_marker.set", nil, body{"scope": "check", "at": shown.At, "id": shown.ID}).WantStatus(t, http.StatusOK)
		if got := lines(); !slices.EqualFunc(got, want[1:], eq) {
			t.Fatalf("P-15: after Acknowledge these 1, Check shows %+v, want the lines not shown whole: %+v", got, want[1:])
		}
		if n := check(url.Values{"group": {shown.Group}}).Count; n != 0 {
			t.Fatalf("the acknowledged line still lists %d tickets", n)
		}

		// A ticket joining the acknowledged line comes back alone: the
		// cursor marked the line it passed. impl-1's first session has
		// reached its 24 hours.
		a3 := handOff(w.impl.SecondSession(t, "implementer"), apitest.PA, "impl-1", "A3")
		w.Advance(25 * time.Hour)
		if got, want := lines(), append(want[1:], line{"impl-1", apitest.PA, []string{a3}}); !slices.EqualFunc(got, want, eq) {
			t.Fatalf("after impl-1's third hand-off in PA: %+v, want %+v", got, want)
		}
	})
}
