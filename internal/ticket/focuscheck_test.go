package ticket_test

import (
	"context"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestFocusChecks (arcs plan, section 3; R252): the focus's checks,
// registered with the app's, pass on a focus written by an approval's
// place and by focus.change, and ticket_state_known passes the arcs, which
// it leaves to arc_state_known. Each check then reports the violation it
// names, one at a time and undone after: a focus row its events do not
// rebuild (focus replay); a stored focus naming a task (focus_valid); and
// an arc in a state its arc workflow does not have (arc_state_known); and
// focus.change's event carrying a place, which no approval or reopen comes
// right before (focus_after_approval; R255). Guards focus_valid,
// arc_state_known and focus_after_approval.
func TestFocusChecks(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		a, b := w.arcIn("plan-review", "Checkout redesign"), w.arcIn("plan-review", "Search revamp")
		task := w.create(w.lead, apitest.PA, body{"title": "Fix the gift card totals"})
		w.move(w.lead, a, "building", body{"place": "now:1"})
		w.changeFocus(body{"now": []body{{"arc": a}}, "next": []body{{"arc": b}}})

		ctx, ws := context.Background(), w.WS(apitest.PA)
		run := func(name string) error {
			t.Helper()
			for _, c := range w.App.Checks() {
				if strings.Contains(c.Name, "("+name+")") {
					return c.Run(ctx, w.Store().R)
				}
			}
			t.Fatalf("no %s check", name)
			return nil
		}
		exec := func(query string, args ...any) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, query, args...); err != nil {
				t.Fatal(err)
			}
		}
		all := []string{"focus replay", "focus_valid", "arc_state_known", "ticket_state_known", "focus_after_approval"}
		for _, name := range all {
			if err := run(name); err != nil {
				t.Errorf("%s on a focus written by real moves: %v", name, err)
			}
		}
		var stored string
		if err := w.Store().R.QueryRowContext(ctx, "SELECT body FROM focus WHERE workspace_id = ?", ws).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		_, bn := splitKey(t, b)
		for _, c := range []struct {
			check, want string
			do, undo    func()
		}{
			{"focus replay", "the focus.changed events rebuild version 2",
				func() { exec("UPDATE focus SET body = ? WHERE workspace_id = ?", `{"now_max":3}`, ws) },
				func() { exec("UPDATE focus SET body = ? WHERE workspace_id = ?", stored, ws) }},
			{"focus_valid", "not_an_arc at next[0].arc",
				func() {
					exec("UPDATE focus SET body = ? WHERE workspace_id = ?", `{"now_max":3,"next":[{"arc":"`+task+`"}]}`, ws)
				},
				func() { exec("UPDATE focus SET body = ? WHERE workspace_id = ?", stored, ws) }},
			{"arc_state_known", b + ` is an arc in "in-progress"`,
				func() { exec("UPDATE ticket SET state = 'in-progress' WHERE workspace_id = ? AND number = ?", ws, bn) },
				func() { exec("UPDATE ticket SET state = 'plan-review' WHERE workspace_id = ? AND number = ?", ws, bn) }},
		} {
			c.do()
			if err := run(c.check); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: %v; want %q", c.check, err, c.want)
			}
			c.undo()
		}
		for _, name := range all {
			if err := run(name); err != nil {
				t.Errorf("%s after each violation is undone: %v", name, err)
			}
		}

		// Last, as events are append-only: a copy of focus.change's event
		// carrying the approval's arc and place, appended after it, follows
		// a focus.changed, not the arc's move (R255).
		var seq int64
		if err := w.Store().R.QueryRowContext(ctx, "SELECT MAX(seq) FROM event WHERE workspace_id = ? AND type = 'focus.changed'", ws).Scan(&seq); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO event (workspace_id, seq, at, actor_id, actor_kind, actor_session_id, actor_connection_id, actor, type, object_type, object_id,
			version_after, ticket_ids, payload, payload_hash, prev_hash, hash, lint_ruleset_version, idempotency_key, redacted)
			SELECT workspace_id, (SELECT MAX(seq) + 1 FROM event WHERE workspace_id = ?), at, actor_id, actor_kind, actor_session_id, actor_connection_id, actor,
			type, object_type, object_id, version_after, ticket_ids, ?, payload_hash, prev_hash, hash, lint_ruleset_version, '', 0
			FROM event WHERE workspace_id = ? AND seq = ?`, ws, `{"arc":"`+a+`","place":"now #1 (at least 1)","version":3}`, ws, seq)
		if err := run("focus_after_approval"); err == nil || !strings.Contains(err.Error(), ", not that arc's move") {
			t.Errorf("focus_after_approval on a place after focus.change's event: %v", err)
		}
	})
}
