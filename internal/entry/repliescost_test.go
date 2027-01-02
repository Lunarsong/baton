package entry_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/entry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// rowsRead counts the rows that the statements with of in them bring.
type rowsRead struct {
	store.Queryer
	t    *testing.T
	of   string
	rows int
}

func (r *rowsRead) QueryContext(ctx context.Context, q string, a ...any) (*sql.Rows, error) {
	if strings.Contains(q, r.of) {
		rows, err := r.Queryer.QueryContext(ctx, q, a...)
		if err != nil {
			r.t.Fatal(err)
		}
		for rows.Next() {
			r.rows++
		}
		if err := rows.Close(); err != nil {
			r.t.Fatal(err)
		}
	}
	return r.Queryer.QueryContext(ctx, q, a...)
}

// TestRepliesReadsWhatItShows (BAT-338): the replies on the tickets a person
// filed bring one entry a ticket, the newest that counts, of the RepliesMax
// tickets with the newest ones, and on SQLite walk each ticket's entries back
// from the newest.
func TestRepliesReadsWhatItShows(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		impl, ctx := w.Agent("impl-1", "host-1", "implementer"), context.Background()
		n := 0
		note := func(key, text string) {
			t.Helper()
			n++
			impl.Call("entry.append", apitest.P{"key": key}, map[string]any{"idempotency_key": fmt.Sprint("note-", n), "type": "note", "body": text}).WantSuccess(t)
		}
		var keys []string
		for i := range entry.RepliesMax + 2 {
			var out api.TicketCreateOut
			w.Lead().Call("ticket.create", apitest.P{"ws": apitest.PA}, map[string]any{"idempotency_key": fmt.Sprint("ticket-", i), "title": fmt.Sprintf("Receipt %d", i),
				"summary": map[string]any{"goal": "The total is right."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
			keys = append(keys, out.Ticket.Key)
			note(out.Ticket.Key, "The first reading.")
		}
		// The first ticket has the newest entry of all; the next two are the oldest then.
		for _, text := range []string{"The second reading.", "The third reading.", "The last reading."} {
			note(keys[0], text)
		}
		pr := &rowsRead{Queryer: w.Store().R, t: t, of: "FROM top CROSS JOIN entry e"}
		got, err := entry.Replies(ctx, pr, w.ActorID(apitest.LeadHandle), nil, []int64{w.WS(apitest.PA)}, store.NewSince(0), 0, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != entry.RepliesMax || got[0].Ticket != keys[0] || got[0].What != "The last reading." || got[1].Ticket != keys[len(keys)-1] || got[len(got)-1].Ticket != keys[3] {
			t.Errorf("%d replies, %+v to %+v; want %d: %s's last, then %s's down to %s's", len(got), got[0], got[len(got)-1], entry.RepliesMax, keys[0], keys[len(keys)-1], keys[3])
		}
		if pr.rows != entry.RepliesMax {
			t.Errorf("the read brings %d entries for %d replies; want one each", pr.rows, len(got))
		}
		if engine == store.SQLite {
			p := &testenv.Planned{Queryer: w.Store().R, T: t}
			if _, err := entry.Replies(ctx, p, w.ActorID(apitest.LeadHandle), map[string]bool{"e_1": true}, []int64{w.WS(apitest.PA)}, store.NewSince(0), 0, true); err != nil {
				t.Fatal(err)
			}
			p.Want(`^SEARCH x USING INDEX entry_ticket_seq \(workspace_id=\? AND ticket_id=\? AND created_seq>\?\)`, `^SCAN (e|x|t|k|a|r)\b|^SEARCH [ext] .*\(workspace_id=\?\)`)
		}
	})
}
