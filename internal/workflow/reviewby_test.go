package workflow

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestReviewByOtherValues pins review_by_other's values (R305): true and
// "session" read back as written, each with its kind, off reads as no kind;
// anything else is the config's own violation.
func TestReviewByOtherValues(t *testing.T) {
	for _, c := range []struct {
		raw, kind, refused string
	}{
		{`true`, ReviewByActor, ""},
		{`"session"`, ReviewBySession, ""},
		{`false`, "", ""},
		{`"actor"`, "", `review_by_other is true, false or "session", not "actor"`},
		{`1`, "", `review_by_other is true, false or "session"`},
		// Values no == can compare: ReviewKind's switch reads them as no
		// kind, without a panic.
		{`["session"]`, "", `review_by_other is true, false or "session"`},
		{`{"session":true}`, "", `review_by_other is true, false or "session"`},
	} {
		cfg := Basic()
		var g Guards
		if err := json.Unmarshal([]byte(`{"review_by_other":`+c.raw+`}`), &g); err != nil {
			t.Fatalf("%s: %v", c.raw, err)
		}
		if got := g.ReviewKind(); got != c.kind {
			t.Errorf("%s: kind %q, want %q", c.raw, got, c.kind)
		}
		cfg.Workflow.Transitions[0].Guards = g
		var said []string
		for _, v := range Validate(cfg) {
			said = append(said, v.Field+": "+v.Detail)
		}
		if got := strings.Join(said, "; "); c.refused == "" && got != "" || c.refused != "" && !strings.Contains(got, ".guards.review_by_other: "+c.refused) {
			t.Errorf("%s: violations %q, want %q", c.raw, got, c.refused)
		}
		if c.refused != "" {
			continue
		}
		b, err := json.Marshal(g)
		if err != nil {
			t.Fatal(err)
		}
		if want := `{"review_by_other":` + c.raw + `}`; string(b) != want {
			t.Errorf("%s: written back as %s, want %s", c.raw, b, want)
		}
	}
}
