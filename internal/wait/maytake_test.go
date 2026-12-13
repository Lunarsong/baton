package wait_test

import (
	"net/http"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestMayTakeApproveWeighInOnly (the L3 fold 2): needs.get's may_take on
// a person's Approve row names a coordinator the approve would admit, and
// leaves it out once the approval asks it only to weigh in (a share to a
// role it holds), as the move then refuses it 403 weigh_in_only.
func TestMayTakeApproveWeighInOnly(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		coord := w.Agent("lead-coord", "box-k", "coordinator", apitest.WithScopes("read", "write"))
		w.setConfig(apitest.PA, func(cfg map[string]any) {
			cfg["coordinators"] = map[string]any{"agents": []any{"lead-coord"}}
		})
		tk := w.ticket(w.impl, nil)
		w.walk(tk, "awaiting-approval")
		mayTake := func() []string {
			t.Helper()
			var out api.NeedsGetOut
			w.lead.Call("needs.get", apitest.P{"section": api.SectionApprove}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			for _, s := range out.Sections {
				for _, r := range s.Rows {
					if s.Section == api.SectionApprove && r.Ticket == tk {
						return r.MayTake
					}
				}
			}
			t.Fatalf("lead's needs.get has no Approve row for %s", tk)
			return nil
		}
		if got := mayTake(); !slices.Contains(got, "lead-coord") {
			t.Fatalf("before the share: may_take %q; want lead-coord", got)
		}
		w.lead.Call("approval.share", apitest.P{"key": tk}, body{"idempotency_key": w.key("share"), "to": []string{"role:coordinator"}, "level": "weigh_in"}).
			WantStatus(t, http.StatusOK)
		w.try(coord, tk, "approved", nil).WantProblem(t, http.StatusForbidden, problem.CodeWeighInOnly)
		if got := mayTake(); slices.Contains(got, "lead-coord") {
			t.Fatalf("asked only to weigh in: may_take %q names lead-coord, whom the move refuses", got)
		}
	})
}
