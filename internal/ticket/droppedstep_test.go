package ticket_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRollupOnDroppedStep (R405): a ticket made from a step the plan has
// since dropped counts under the rollup's on_dropped_step, apart from
// added_after_plan, as the arc page lists it; moved onto an open step it
// counts under neither.
func TestRollupOnDroppedStep(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		f := w.fromItemArc()
		counts := func() (on, added float64) {
			t.Helper()
			raw, err := json.Marshal(w.rollup(f.arc))
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			on, _ = got["on_dropped_step"].(float64)
			added, _ = got["added_after_plan"].(float64)
			return on, added
		}
		if on, added := counts(); on != 0 || added != 0 {
			t.Errorf("before the drop: on_dropped_step %v, added_after_plan %v; want 0, 0", on, added)
		}
		w.lead.Call("item.update", apitest.P{"key": f.arc, "id": f.a}, body{"expected_version": 1, "state": "dropped", "reason": "The plan was rewritten."}).
			WantStatus(t, http.StatusOK)
		if on, added := counts(); on != 1 || added != 0 {
			t.Errorf("its step dropped: on_dropped_step %v, added_after_plan %v; want 1, 0", on, added)
		}
		w.moveStep(w.lead, f.child, f.b).WantStatus(t, http.StatusOK)
		if on, added := counts(); on != 0 || added != 0 {
			t.Errorf("moved onto an open step: on_dropped_step %v, added_after_plan %v; want 0, 0", on, added)
		}
	})
}
