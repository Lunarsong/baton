package needs_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// TestNeedsReviewArc (BAT-113): a ticket's Review row follows its own
// type's workflow (ForType). PA's ticket workflow ticks review_by_other on
// its edge out of in-review. Its arc workflow is the seed's with review_by_other on
// checking's accept, and an in-review state of its own that no review edge
// leaves. coord-1's Review rows, an agent that may submit a review (R346),
// hold the arc in checking and the ticket in in-review, never the arc in
// in-review.
func TestNeedsReviewArc(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		w.ReviewByOther(t, apitest.PA)
		editConfig(t, w, func(cfg *workflow.Config) {
			arc := workflow.ArcWorkflowSeed()
			arc.States = append(arc.States, workflow.State{Name: "in-review", Category: workflow.CategoryReview, Label: "In review"})
			arc.Transitions = append(arc.Transitions, workflow.Transition{From: []string{"in-review"}, To: "checking"})
			for i, e := range arc.Transitions {
				if slices.Contains(e.From, "checking") && e.To == "done" {
					arc.Transitions[i].Guards.ReviewByOther = true
				}
			}
			cfg.ArcWorkflow = &arc
		})
		ctx := context.Background()
		place := func(key, state string) {
			t.Helper()
			n, _ := strconv.Atoi(strings.TrimPrefix(key, apitest.PA+"-"))
			if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET state = ? WHERE workspace_id = ? AND number = ?",
				state, w.WS(apitest.PA), n); err != nil {
				t.Fatal(err)
			}
		}
		arc := func(title, state string) string {
			t.Helper()
			var out api.TicketCreateOut
			w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, body{"idempotency_key": w.key("arc"), "type": "arc", "title": title}).
				WantStatus(t, http.StatusCreated).JSON(t, &out)
			place(out.Ticket.Key, state)
			return out.Ticket.Key
		}
		checking := arc("Checkout redesign", "checking")
		arcInReview := arc("Search rewrite", "in-review")
		ticket := w.ticket(apitest.PA, "Gift card balance in the header")
		place(ticket, "in-review")

		got := map[string]string{}
		for _, r := range section(t, needs(t, w.coord, nil), api.SectionReview).Rows {
			got[r.Ticket] = r.State
		}
		want := map[string]string{checking: "checking", ticket: "in-review"}
		if len(got) != len(want) || got[checking] != "checking" || got[ticket] != "in-review" {
			t.Fatalf("coord-1's Review rows %v; want %v, and none for the arc %s in in-review", got, want, arcInReview)
		}
	})
}
