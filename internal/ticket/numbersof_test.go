package ticket_test

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/ticket"
)

// numbersOf reads as many tickets as it is asked for, over several
// statements, each by its own id: a ticket at each statement's edge, none of
// another workspace, and none for an id that names no ticket.
func TestNumbersOf(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, eng)
		create := func(ws string, n int) (ids []string, want map[string]string) {
			want = map[string]string{}
			for i := range n {
				var out api.TicketCreateOut
				w.Lead().Call("ticket.create", apitest.P{"ws": ws}, map[string]any{"idempotency_key": fmt.Sprintf("numbers-%s-%d", ws, i),
					"title": fmt.Sprintf("Ticket %d", i), "summary": map[string]any{"goal": "A number."}}).WantStatus(t, http.StatusCreated).JSON(t, &out)
				_, number, _ := core.SplitTicketKey(out.Ticket.Key)
				id, err := ticket.LoadByKey(ctx, w.Store().R, w.WS(ws), out.Ticket.Key)
				if err != nil {
					t.Fatal(err)
				}
				var state string
				if err := w.Store().R.QueryRowContext(ctx, "SELECT state FROM ticket WHERE id = ?", id).Scan(&state); err != nil {
					t.Fatal(err)
				}
				ids, want[id] = append(ids, id), fmt.Sprintf("%d %s", number, state)
			}
			return ids, want
		}
		mine, want := create(apitest.PA, 6)
		others, _ := create(apitest.PB, 1)
		ids := make([]string, 1200)
		for i := range ids {
			ids[i] = fmt.Sprintf("t_none%d", i)
		}
		for i, at := range []int{0, 499, 500, 999, 1000, 1199} {
			ids[at] = mine[i]
		}
		ids[700] = others[0]
		got, err := ticket.NumbersOf(ctx, w.Store().R, w.WS(apitest.PA), ids)
		if err != nil || !maps.Equal(got, want) {
			t.Errorf("1,200 ids: %v, %v; want %v", got, err, want)
		}
		if got, err := ticket.NumbersOf(ctx, w.Store().R, w.WS(apitest.PA), nil); err != nil || len(got) != 0 {
			t.Errorf("no ids: %v, %v; want none", got, err)
		}
	})
}
