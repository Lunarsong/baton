package entry_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/entry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMentions (BAT-67; R214; R417): lead's note names @impl-1 and
// @Dev-2 (dev-2, whatever its capitals), members of PA; @nobody, no
// actor; @rev-9, an agent of PB alone;
// `@impl-1` in code; and @lead, the author. The note is kept with one
// unknown_mention warning naming @nobody and @rev-9. Its event names the
// two members and is addressed to them, so impl-1's addressed_to=me read,
// what `baton wait --addressed-to-me` long-polls, finds it and rev-9's
// does not; entry_mention records both. A mention moves nothing: the
// ticket stays where it was. Guards mention_audience and mention_warning.
func TestMentions(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		impl := w.Agent("impl-1", "box-a", "implementer")
		w.Human("dev-2", apitest.Member, apitest.PA)
		rev := w.Agent("rev-9", "box-r", "reviewer", apitest.OnWorkspaces(apitest.PB))
		key := w.ticket(w.lead, apitest.PA)
		var before api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &before)
		var out api.EntryAppendOut
		w.try(w.lead, key, body{"type": "note", "body": "Over to @impl-1 and @Dev-2; @nobody and @rev-9 are not in PA.\n\nNot `@impl-1` again, nor @lead."}).
			WantStatus(t, http.StatusCreated).JSON(t, &out)
		var warn []string
		for _, v := range out.Warnings {
			if v.Code == entry.UnknownMentionCode {
				warn = append(warn, v.Field+": "+v.Detail)
			}
		}
		if len(warn) != 1 || !strings.HasPrefix(warn[0], "body: @nobody, @rev-9 name no member of PA") {
			t.Fatalf("the note's unknown_mention warnings: %q; want one naming @nobody and @rev-9", warn)
		}
		// The parties its event is addressed to, and the members recorded.
		q := w.Store().R
		read := func(query string, args ...any) []string {
			t.Helper()
			rows, err := q.QueryContext(context.Background(), query, args...)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var got []string
			for rows.Next() {
				var s string
				if err := rows.Scan(&s); err != nil {
					t.Fatal(err)
				}
				got = append(got, s)
			}
			return got
		}
		mentioned := read("SELECT a.handle FROM entry_mention m JOIN actor a ON a.id = m.actor_id WHERE m.entry_id = ? ORDER BY a.handle", out.Entry.ID)
		parties := read("SELECT party FROM event_audience WHERE workspace_id = ? AND seq = ?", w.WS(apitest.PA), out.EventSeq)
		if !slices.Equal(mentioned, []string{"dev-2", "impl-1"}) || len(parties) != 2 {
			t.Fatalf("the note records %q and is addressed to %q; want dev-2 and impl-1, both", mentioned, parties)
		}
		// impl-1's wait wakes for it, with the handles in the event; rev-9's does not.
		since := url.Values{"addressed_to": {"me"}, "full": {"true"}, "wait": {"1"}, "after": {fmt.Sprintf("%s:%d", apitest.PA, out.EventSeq-1)}}
		var got api.EventListOut
		impl.CallQuery("event.list", nil, since, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		if len(got.Events) != 1 || got.Events[0].Object != out.Entry.ID || !strings.Contains(fmt.Sprint(got.Events[0].Data), "mentions:[impl-1 dev-2]") {
			t.Fatalf("impl-1's addressed_to=me read: %+v; want the note, naming impl-1 and dev-2", got.Events)
		}
		since.Set("after", fmt.Sprintf("%s:0", apitest.PB))
		got = api.EventListOut{}
		rev.CallQuery("event.list", nil, since, nil).WantStatus(t, http.StatusOK).JSON(t, &got)
		for _, e := range got.Events {
			if e.Object == out.Entry.ID {
				t.Fatalf("rev-9, of PB alone, read lead's note: %+v", e)
			}
		}
		var after api.TicketGetOut
		w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &after)
		if after.Ticket.State != before.Ticket.State || len(after.Ticket.Assignees) != len(before.Ticket.Assignees) {
			t.Fatalf("the mention moved the ticket: %s, assignees %v; was %s, %v", after.Ticket.State, after.Ticket.Assignees, before.Ticket.State, before.Ticket.Assignees)
		}
	})
}
