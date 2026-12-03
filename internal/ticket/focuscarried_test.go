package ticket_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/focus"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestFocusCarriedWarnings (R255, B1-G33): what other writes cause in a
// stored focus, and nothing refuses, is a warning: an admin lowering
// limits.workspace below Now's minimums, and a parent move taking an
// exception out of its paused arc. focus_valid leaves both out; focus.get
// shows both as warnings; focus.validate of a body that keeps them is
// valid and warns. A change that raises the
// minimums, or lists a new exception outside its arc, is still refused
// (R221 G12), as is an approval placing an arc in Now
// (TestApprovePlaceOverCapacity).
func TestFocusCarriedWarnings(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, big, other := w.arcIn("building", "Checkout redesign"), w.arcIn("building", "Search revamp"), w.arcIn("building", "Billing export")
		kept := w.create(w.lead, apitest.PA, body{"type": "arc", "title": "Search filters", "parent": big})
		w.setState(kept, "building")
		keep := body{"now": []body{{"arc": a, "at_least": 2}}, "paused": []body{{"arc": big, "except": []string{kept}}}}
		w.changeFocus(keep)

		w.setConfig(apitest.PA, func(cfg map[string]any) { cfg["limits"] = map[string]any{"workspace": 1} })
		w.lead.Call("link.add", apitest.P{"key": kept}, body{"kind": "child-of", "target": other}).WantStatus(t, http.StatusCreated)
		focusValid := func() error {
			t.Helper()
			for _, c := range w.App.Checks() {
				if strings.Contains(c.Name, "(focus_valid)") {
					return c.Run(context.Background(), w.Store().R)
				}
			}
			t.Fatal("no focus_valid check")
			return nil
		}
		if err := focusValid(); err != nil {
			t.Errorf("focus_valid after the capacity is lowered and the exception moved: %v", err)
		}

		codes := func(vs []problem.Violation) map[string]string {
			out := map[string]string{}
			for _, v := range vs {
				out[v.Code] = v.Field
			}
			return out
		}
		// The exceptions out of a paused arc are one warning for the arc
		// (R259, B3-G7); a refusal still points at each.
		want := map[string]string{focus.ProblemMinimumsOverCapacity: "now", focus.ProblemExceptionNotInside: "paused[0].except"}
		if g := codes(w.focus().Warnings); len(g) != 2 || g[focus.ProblemMinimumsOverCapacity] != "now" || g[focus.ProblemExceptionNotInside] != "paused[0].except" {
			t.Errorf("focus.get's warnings: %v; want %v", g, want)
		}

		var v api.FocusValidateOut
		keep["next"] = []body{{"arc": other}}
		w.lead.Call("focus.validate", apitest.P{"ws": apitest.PA}, keep).WantStatus(t, http.StatusOK).JSON(t, &v)
		if g := codes(v.Warnings); !v.Valid || len(v.Violations) != 0 || g[focus.ProblemMinimumsOverCapacity] != "now" || g[focus.ProblemExceptionNotInside] != "paused[0].except" {
			t.Errorf("focus.validate of a body keeping both: valid %v, violations %v, warnings %v; want valid, warning %v", v.Valid, v.Violations, g, want)
		}
		keep["expected_version"] = w.focus().Version
		w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, keep).WantStatus(t, http.StatusOK)

		// Raising the minimums, or a new exception outside its arc, is
		// still refused.
		raised := body{"expected_version": w.focus().Version, "now": []body{{"arc": a, "at_least": 3}},
			"paused": []body{{"arc": big, "except": []string{kept}}}}
		p := w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, raised).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		wantViolations(t, p, focus.ProblemMinimumsOverCapacity+" now")
		outside := body{"expected_version": w.focus().Version, "paused": []body{{"arc": other, "except": []string{a}}}}
		p = w.lead.Call("focus.change", apitest.P{"ws": apitest.PA}, outside).WantProblem(t, http.StatusUnprocessableEntity, problem.CodeFocusInvalid)
		wantViolations(t, p, focus.ProblemExceptionNotInside+" paused[0].except[0]")
		if err := focusValid(); err != nil {
			t.Errorf("focus_valid after the change keeping both: %v", err)
		}
	})
}
