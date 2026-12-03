package workspace_test

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestLintAllowNoEffect: an allow entry for a secret rule, stored before
// lint_allow.add refused one, stays stored and reads no_effect, which the
// Lint page shows as "No effect: secrets never pass" (R209, BAT-55); an
// entry for a path rule does not.
func TestLintAllowNoEffect(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		var kept, old api.LintAllowAddOut
		lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": "abs-path", "kind": "literal", "pattern": "/opt/tool/",
			"reason": "The tool's own directory."}).WantStatus(t, http.StatusCreated).JSON(t, &kept)
		lead.Call("lint_allow.add", apitest.P{"ws": apitest.PA}, body{"rule": "abs-path", "kind": "literal", "pattern": "-----BEGIN",
			"reason": "Stored before secrets were refused."}).WantStatus(t, http.StatusCreated).JSON(t, &old)
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE lint_allow SET rule = 'private-key' WHERE id = ?", old.Allow.ID); err != nil {
			t.Fatal(err)
		}
		var list api.LintAllowListOut
		lead.Call("lint_allow.list", apitest.P{"ws": apitest.PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		seen := map[string]bool{}
		for _, a := range list.Allow {
			seen[a.ID] = true
			if want := a.ID == old.Allow.ID; a.NoEffect != want {
				t.Errorf("%s (%s) reads no_effect %v, want %v", a.ID, a.Rule, a.NoEffect, want)
			}
		}
		if !seen[kept.Allow.ID] || !seen[old.Allow.ID] {
			t.Errorf("lint_allow.list lists %v, want both entries", seen)
		}
		var one api.LintAllowGetOut
		lead.Call("lint_allow.get", apitest.P{"ws": apitest.PA, "id": old.Allow.ID}, nil).WantStatus(t, http.StatusOK).JSON(t, &one)
		if !one.Allow.NoEffect {
			t.Errorf("lint_allow.get of a private-key entry reads %+v, want no_effect", one.Allow)
		}
	})
}
