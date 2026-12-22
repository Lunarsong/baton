package apitest

import (
	"context"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/app"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// slice2dWorld is slice 2d's world, at migration 08201, which the owner's
// Baton runs when slice 3 is installed (slice 3 plan, section 10): made by
// scripts/make-upgrade-fixture.sh at slice 2d's confirmed commit, which its
// meta names, from that commit's demo/slice-2d.sh --keep. The demo leaves
// six tickets in progress, none claimed, since 2d has no claims.
var slice2dWorld = &fixtureSpec{path: "testdata/2d-world.json", migration: 8201,
	tables:   append(append([]string{}, slice4World.tables...), "session_seq"),
	deferred: slice4World.deferred,
	// The hotfix batches' 08202 (R253) and 08203 (R254), then slice 3's
	// migrations (plan section 3).
	next: []int64{8202, 8203, 11000, 11001, 11002, 11003, 11004, 11005, 11006, 11007}}

// world08203 is the world at migration 08203, the level the hotfix
// batches leave a Baton at before slice 3 is installed: made by
// scripts/make-upgrade-fixture.sh at the commit its meta names, from that
// commit's demo/slice-2d.sh --keep and scripts/upgrade-worlds/08203.sh,
// which adds a note that mentions impl-1, so entry_mention holds a row.
var world08203 = &fixtureSpec{path: "testdata/08203-world.json", migration: 8203,
	tables:   append(append([]string{}, slice2dWorld.tables...), "entry_mention"),
	deferred: slice2dWorld.deferred,
	next:     []int64{11000, 11001, 11002, 11003, 11004, 11005, 11006, 11007}}

// TestUpgradeFrom2dWorld: a Baton at 08201, slice 2d's level, takes the
// hotfix batches' 08202 and 08203, then slice 3's 11000 to 11007.
func TestUpgradeFrom2dWorld(t *testing.T) { upgradeToSlice3(t, slice2dWorld, "slice 2d world") }

// TestUpgradeFrom08203World: a Baton at 08203 takes slice 3's 11000 to
// 11007 alone, and its mention arrives whole.
func TestUpgradeFrom08203World(t *testing.T) { upgradeToSlice3(t, world08203, "08203 world") }

// upgradeToSlice3: on the world spec holds, baton migrate --plan lists
// exactly the migrations above its own, spec's next first, and no event is
// written; the chains and every check pass; entry_mention holds the
// fixture's rows; no claim exists, so the tickets in progress arrive
// unheld; an agent's summary edit on one is refused with claim_required
// until it claims it, then passes; baton audit verify passes; and the
// residue scan finds nothing on the migrated database (plan section 9's
// Upgrading entry).
func upgradeToSlice3(t *testing.T, spec *fixtureSpec, name string) {
	fx := readFixture(t, spec)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// No event is added: every stream's head is the fixture's.
		if events != len(fx.Tables["event"]) || events != fx.Meta.Events {
			t.Fatalf("after loading there are %d events; the fixture holds %d", events, fx.Meta.Events)
		}
		for _, row := range fx.Tables["workspace"] {
			key := text(row, "key")
			if h := streamHead(t, q, w.WS(key)); h.seq != num(t, row, "event_seq") || h.hash != text(row, "head_hash") {
				t.Fatalf("%s's head is %+v; the fixture's is %d", key, h, num(t, row, "event_seq"))
			}
		}
		verifyChains(t, q)
		w.Check(t)

		// 11000 and 11001: no claim or saved view yet.
		for _, table := range []string{"claim", "saved_view"} {
			var n int
			if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 0 {
				t.Errorf("after the upgrade %s holds %d rows", table, n)
			}
		}

		// 08203's mentions arrive as the fixture holds them.
		var mentions int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM entry_mention").Scan(&mentions); err != nil {
			t.Fatal(err)
		}
		if mentions != len(fx.Tables["entry_mention"]) {
			t.Errorf("after the upgrade entry_mention holds %d rows; the fixture holds %d", mentions, len(fx.Tables["entry_mention"]))
		}

		// The tickets in progress arrive unheld.
		var list api.TicketListOut
		w.Lead().Call("ticket.list", P{"ws": PA, "state": "in-progress"}, nil).WantStatus(t, http.StatusOK).JSON(t, &list)
		if len(list.Tickets) != 6 {
			t.Fatalf("PA lists %d tickets in progress; the fixture holds 6", len(list.Tickets))
		}
		for _, row := range list.Tickets {
			if row.Holder != "" {
				t.Errorf("%s arrives held (%q)", row.Key, row.Holder)
			}
		}

		// An agent must claim one before editing it.
		key := list.Tickets[0].Key
		agent := w.Agent("impl-u", "box-u", "implementer", OnWorkspaces(PA))
		var sum api.SummaryGetOut
		w.Lead().Call("summary.get", P{"key": key}, nil).WantStatus(t, http.StatusOK).JSON(t, &sum)
		edit := map[string]any{"expected_version": sum.Summary.Version, "notes": sum.Summary.Notes + "\n\nPicked up after the upgrade."}
		agent.Call("summary.update", P{"key": key}, edit).WantProblem(t, http.StatusConflict, problem.CodeClaimRequired)
		agent.ClaimFirst(t, key, "")
		agent.Call("summary.update", P{"key": key}, edit).WantStatus(t, http.StatusOK)
		w.Check(t)

		st := w.OpenReadOnly(t)
		r, err := app.AuditVerify(ctx, st, w.Config())
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range r.Streams {
			if s.Err != nil {
				t.Errorf("baton audit verify: %s: %v", s.Name, s.Err)
			}
		}
		for _, c := range r.Checks {
			if c.Err != nil {
				t.Errorf("baton audit verify: %s: %v", c.Name, c.Err)
			}
		}
		residueScanMigrated(t, engine, w.cfg.DSN(), name)
	})
}
