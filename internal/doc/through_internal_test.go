package doc

import (
	"context"
	"errors"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestStillRightThroughFailsClosed (R363): doc.still_right's through check
// fails closed. When the workspace's last seq can't be read, here with no
// workspace row and with the read's context cancelled, the mark is refused
// 500 internal, not let through.
func TestStillRightThroughFailsClosed(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		s := testenv.Open(t, engine)
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		in := &api.DocStillRightIn{Doc: "PA-1", Body: api.DocStillRightBody{Section: "h2", Through: 1}}
		tg := &target{d: &docRow{Current: 1}, cur: &versionRow{Sections: []Section{{ID: "h2"}}}}
		for what, ctx := range map[string]context.Context{"no workspace row": context.Background(), "a cancelled read": cancelled} {
			var v core.Violations
			stillRight.Rules(&core.Cmd{Ctx: ctx, Q: s.W, WS: 1 << 40, WSKey: "PA"}, in, tg, &v)
			var p *problem.Problem
			if err := v.Err(); !errors.As(err, &p) || p.Code != problem.CodeInternal {
				t.Errorf("%s: the mark answered %v, want 500 internal", what, err)
			}
		}
	})
}
