package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestLongQuestionFix (BAT-119): decision.raise and decision.amend refused
// for a question over its 300 characters, counted as characters, say in
// their fix where the rest goes: fields.context, in the words of the
// question_cut warning. Another field over its limit, or a question over
// its limit beside another field at fault, keeps the schema refusal's own
// fix, so every schema refusal still fits its envelope.
func TestLongQuestionFix(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		long := strings.Repeat("é", 300) + "?"
		raise := func(question, reason, addressee string) map[string]any {
			return map[string]any{"question": question, "addressee": addressee,
				"options":        []map[string]any{{"key": "A", "label": "First"}, {"key": "B", "label": "Second"}},
				"recommendation": map[string]any{"option": "A", "reason": reason}}
		}
		for _, c := range []struct {
			what, method, path string
			body               map[string]any
			field              string
			named              bool
		}{
			{"a raise", http.MethodPost, "/v1/workspaces/PA/decisions", raise(long, "Smallest.", "role:owner"), "question", true},
			{"an amendment", http.MethodPatch, "/v1/decisions/PA-D1", map[string]any{"expected_version": 1, "question": long}, "question", true},
			{"a raise with a long reason", http.MethodPost, "/v1/workspaces/PA/decisions", raise("Which first?", strings.Repeat("r", 301), "role:owner"), "recommendation.reason", false},
			{"a raise with a bad addressee too", http.MethodPost, "/v1/workspaces/PA/decisions", raise(long, "Smallest.", "Not A Handle"), "", false},
			{"a record", http.MethodPost, "/v1/workspaces/PA/decisions/record", map[string]any{"kind": "scope", "question": long,
				"answer": map[string]any{"text": "First."}, "source": "A call"}, "question", false},
		} {
			r := w.do(req{method: c.method, path: c.path, cookie: webLead, body: c.body})
			r.want(t, http.StatusBadRequest, problem.CodeValidationFailed)
			p := r.problem(t)
			if c.field != "" && p.Field != c.field {
				t.Errorf("%s: refused on %q; want %q", c.what, p.Field, c.field)
			}
			if named := strings.Contains(p.Fix, api.QuestionFix); named != c.named {
				t.Errorf("%s: the fix %q names fields.context: %v; want %v", c.what, p.Fix, named, c.named)
			}
		}
	})
}
