package check_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestArcOffBoard (arcs plan, section 3; R258; guards arc_off_board and
// board_leaves_arcs): lead files the arc PA-1, in done, and the ticket
// PA-2. arc_off_board passes board.get as built, whose cards hold PA-2 and
// not the arc, and names the arc on a board that shows it.
func TestArcOffBoard(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		file := func(n int, typ, title string) string {
			b := map[string]any{"title": title, "idempotency_key": fmt.Sprintf("PA:test:%d", n),
				"summary": map[string]any{"goal": "Order totals follow the decided rule for discount codes with gift cards."}}
			if typ != "" {
				b["type"] = typ
			}
			var out api.TicketCreateOut
			lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, b).WantStatus(t, http.StatusCreated).JSON(t, &out)
			return out.Ticket.Key
		}
		arc := file(1, "arc", "Checkout redesign")
		bug := file(2, "", "Checkout flow: wrong total")
		// The arc in done, a state name Basic's workflow shares, which a
		// board that let arcs in would show as a card in its done column.
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET state = 'done' WHERE workspace_id = ? AND type = 'arc'",
			w.WS(apitest.PA)); err != nil {
			t.Fatal(err)
		}
		board := func(_ context.Context, ws string) ([]string, error) {
			var out api.BoardGetOut
			lead.Call("board.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys []string
			for _, col := range out.Columns {
				for _, c := range col.Cards {
					keys = append(keys, c.Key)
				}
			}
			return keys, nil
		}
		if keys, _ := board(ctx, apitest.PA); !slices.Contains(keys, bug) {
			t.Fatalf("board.get's cards %v: want %s", keys, bug)
		}
		if err := check.Run(ctx, w.Store().R, []check.Check{check.ArcOffBoard(board)}); err != nil {
			t.Errorf("board.get as built: %v", err)
		}
		shown := func(ctx context.Context, ws string) ([]string, error) {
			keys, err := board(ctx, ws)
			return append(keys, arc), err
		}
		err := check.Run(ctx, w.Store().R, []check.Check{check.ArcOffBoard(shown)})
		if err == nil || !strings.Contains(err.Error(), arc+", an arc, is among PA's board.get cards") {
			t.Errorf("a board.get showing %s: %v, want the arc named", arc, err)
		}
	})
}
