package identity_test

import (
	"context"
	"testing"

	"baton/internal/apitest"
	"baton/internal/check"
	"baton/internal/clock"
	"baton/internal/identity"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestIdentityChecksCatchRowsWithoutEvents: each identity rows-against-
// events check holds on a world built through the real operations, and
// fails once a row is written behind the operations' back in the way it
// names.
func TestIdentityChecksCatchRowsWithoutEvents(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := realWorld(t, engine)
		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-1", "box-b", "implementer")
		w.Agent("impl-2", "box-c", "implementer") // a live session to disable
		pending := addConnection(t, w.Lead(), "impl-1", "box-p", []string{apitest.PA}, "lead", nil)

		var checks []check.Check
		for _, m := range w.App.Modules {
			if m.Name == "identity" {
				checks = m.Checks
			}
		}
		if len(checks) == 0 {
			t.Fatal("the identity module registers no checks")
		}
		ctx := context.Background()
		for _, c := range checks {
			if c.Group != identity.Group {
				t.Errorf("check %q is in group %q, want %q", c.Name, c.Group, identity.Group)
			}
			if err := c.Run(ctx, w.Store().R); err != nil {
				t.Fatalf("check %q fails on the real world: %v", c.Name, err)
			}
		}

		now := w.Clock.NowMs()
		lead := w.ActorID(apitest.LeadHandle)
		pid := clock.NewID(clock.ActorPrefix)
		exec(t, w, `INSERT INTO actor (id, kind, handle, created_at, created_by, updated_at, updated_by)
			VALUES (?, 'agent', 'ghost', ?, 'system', ?, 'system')`, pid, now, now)
		exec(t, w, `INSERT INTO actor (id, kind, handle, created_at, created_by, updated_at, updated_by)
			VALUES (?, 'human', 'ghost-p', ?, 'system', ?, 'system')`, clock.NewID(clock.ActorPrefix), now, now)
		mid := clock.NewID(clock.ConnectionPrefix)
		exec(t, w, `INSERT INTO connection (id, agent_id, host_label, responsible_human, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, 'box-q', ?, ?, 'system', ?, 'system')`, mid, w.ActorID("impl-1"), lead, now, now)
		exec(t, w, "UPDATE connection SET enrolled_at = ?, install_id = ? WHERE id = ?", now, newInstall(), pending.Connection.ID)
		exec(t, w, "UPDATE connection SET revoked_at = ? WHERE id = ?", now, b.ConnectionID)
		sid := clock.NewID(clock.SessionPrefix)
		exec(t, w, `INSERT INTO session (id, kind, actor_id, started_at, expires_at, created_at, created_by, updated_at, updated_by)
			VALUES (?, 'web', ?, ?, ?, ?, 'system', ?, 'system')`, sid, lead, now, now+1, now, now)
		exec(t, w, "UPDATE session SET ended_at = ?, end_reason = 'ended' WHERE id = ?", now, a.SessionID)
		exec(t, w, "UPDATE actor SET disabled_at = ? WHERE id = ?", now, w.ActorID("impl-2"))
		exec(t, w, "UPDATE credential SET workspaces = 'null' WHERE connection_id = ? AND kind = 'connection_token'", a.ConnectionID)
		exec(t, w, "UPDATE credential SET scopes = 'null' WHERE connection_id = ? AND kind = 'connection_token'", b.ConnectionID)

		want := map[string]bool{
			"a credential whose workspaces are not a JSON list":      true,
			"a credential whose scopes are not a JSON list":          true,
			"a person without their person.created":                  true,
			"an agent without its agent.created":                     true,
			"a connection without its connection.added":              true,
			"an enrolled connection without its connection.enrolled": true,
			"a revoked connection without its connection.revoked":    true,
			"a session without its session.started":                  true,
			"an ended session without its session.ended":             true,
			"a live credential of an ended session":                  true,
			"a live session of a disabled person or agent":           true,
			"a live session of a revoked connection":                 true,
		}
		for _, c := range checks {
			err := c.Run(ctx, w.Store().R)
			if want[c.Name] && err == nil {
				t.Errorf("check %q passes a row written without its event", c.Name)
			}
			delete(want, c.Name)
		}
		for name := range want {
			t.Errorf("no check %q", name)
		}
	})
}
