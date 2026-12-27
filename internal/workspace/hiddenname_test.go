package workspace_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestWorkspaceNameHidden (BAT-4): a workspace is not made with a name that
// holds a control character, a formatting character (Unicode's category Cf)
// or a blank letter, and the refusal names the character by its code; the
// joiners of an emoji and of a script stay allowed.
func TestWorkspaceNameHidden(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		lead := w.Lead()
		create := func(key, name string) *apitest.Response {
			return lead.Call("workspace.create", nil, map[string]any{"key": key, "name": name, "admin": apitest.LeadHandle})
		}
		for _, r := range []rune{'\n', 0x7f, 0x85, 0xad, 0x61c, 0x180e, 0x200b, 0x200e, 0x200f, 0x202a, 0x202e, 0x2060, 0x2061,
			0x2066, 0x2069, 0xfeff, 0xfff9, 0xe0001, 0xe0020, 0xe0061, 0xe007f,
			0x115f, 0x1160, 0x2800, 0x3164, 0xffa0} {
			code := fmt.Sprintf("U+%04X,", r)
			p := create("NEW", "Pro"+string(r)+"ject").WantProblem(t, http.StatusBadRequest, problem.CodeValidationFailed)
			if p.Field != "name" || !strings.Contains(p.Detail, code) {
				t.Errorf("%s field %q, detail %q", code, p.Field, p.Detail)
			}
		}
		create("NEW", "Family \U0001F469\u200d\U0001F467").WantStatus(t, http.StatusCreated)
		create("NEWB", "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645").WantStatus(t, http.StatusCreated)
	})
}
