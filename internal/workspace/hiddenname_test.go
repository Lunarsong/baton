package workspace_test

import (
	"net/http"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWorkspaceNameHidden (BAT-4): a workspace is not made with a name that
// holds a control character, a bidi override or a zero-width character; the
// joiners of an emoji and of a script stay allowed.
func TestWorkspaceNameHidden(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		create := func(key, name string) *apitest.Response {
			return lead.Call("workspace.create", nil, map[string]any{"key": key, "name": name, "admin": apitest.LeadHandle})
		}
		for _, name := range []string{"Pro\u202eject", "Pro\u2066ject", "Pro\u200bject", "Pro\u2060ject", "\ufeffProject", "Pro\nject", "Pro\u0085ject"} {
			if p := create("NEW", name).WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed); p.Field != "name" {
				t.Errorf("%q: field %q", name, p.Field)
			}
		}
		create("NEW", "Family \U0001F469\u200d\U0001F467").WantStatus(t, http.StatusCreated)
		create("NEWB", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645").WantStatus(t, http.StatusCreated)
	})
}
