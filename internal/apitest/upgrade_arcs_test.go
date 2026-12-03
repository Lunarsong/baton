package apitest

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/check"
	"baton/internal/store"
	"baton/internal/testenv"
)

// slice3World is slice 3's world, at migration 11007, which the arcs step
// upgrades (arcs plan, section 7): made by scripts/make-upgrade-fixture.sh
// at slice 3's confirmed head 22649da8, which its meta names, from that
// commit's demo/slice-3.sh --keep and scripts/upgrade-worlds/arcs.sh
// (R296). Its entry_mention table holds no row.
var slice3World = &fixtureSpec{path: "testdata/3-world.json", migration: 11007,
	tables:   append(append([]string{}, slice2dWorld.tables...), "claim", "saved_view", "entry_mention"),
	deferred: slice4World.deferred,
	// The arcs step's migrations (plan section 3; R260's mark).
	next: []int64{11100, 11101, 11102}}

// slice3Ready is what scripts/upgrade-worlds/arcs.sh printed at slice 3:
// the ready_for=me of a fresh session in PA, by role.
var slice3Ready = map[string][]string{"implementer": {"PA-3"}, "reviewer": {"PA-3"}}

// TestUpgradeFromSlice3World (arcs plan, section 7; R258, R260): on slice
// 3's world, baton migrate --plan lists the arcs step's migrations, which
// write no event; the first start writes slice 3's server.restarted and one
// config.changed by the system per workspace the migration marked; the
// chains, every check, arc_off_board and baton audit verify pass; no focus
// is set, so every ticket is loose work in Now, and a fresh session of each
// role reads the ready list slice 3 gave it; no ticket changes type, so no
// arc is invented; members read no arcs level and admins edit; and every
// connection keeps its permissions. AT, whose config names the types arc
// and arc-2, gets the arc type arc-3 at the first start (ruling 9; R260).
func TestUpgradeFromSlice3World(t *testing.T) {
	fx := readFixture(t, slice3World)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// The migrations add no event. The start adds slice 3's
		// server.restarted, as any start with live claims does, and one
		// config.changed by the system per workspace the migration marked:
		// AT, whose tickets have the type arc (R260); nothing else, and no
		// mark is left. Every stream holds the fixture's events unchanged
		// up to its head.
		var restarts, marks int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM event WHERE type = 'server.restarted'").Scan(&restarts); err != nil {
			t.Fatal(err)
		}
		for _, row := range fx.Tables["event"] {
			if text(row, "type") == "server.restarted" {
				restarts--
			}
		}
		var changed []string
		for _, row := range fx.Tables["workspace"] {
			var n int
			if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM event WHERE workspace_id = ? AND seq > ? AND type = 'config.changed'
				AND actor_id = 'system'`, w.WS(text(row, "key")), num(t, row, "event_seq")).Scan(&n); err != nil {
				t.Fatal(err)
			}
			for range n {
				changed = append(changed, text(row, "key"))
			}
		}
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM arc_type_upgrade").Scan(&marks); err != nil {
			t.Fatal(err)
		}
		if events-restarts-len(changed) != len(fx.Tables["event"]) || len(fx.Tables["event"]) != fx.Meta.Events || restarts > 1 ||
			!reflect.DeepEqual(changed, []string{"AT"}) || marks != 0 {
			t.Fatalf("after loading there are %d events, %d of them a server.restarted the fixture lacks and %d a config.changed by the "+
				"system, of %v, want AT's alone; the fixture holds %d; %d marks are left, want none", events, restarts, len(changed), changed,
				fx.Meta.Events, marks)
		}
		for _, row := range fx.Tables["workspace"] {
			key := text(row, "key")
			var hash string
			if err := q.QueryRowContext(ctx, "SELECT hash FROM event WHERE workspace_id = ? AND seq = ?", w.WS(key), num(t, row, "event_seq")).
				Scan(&hash); err != nil || hash != text(row, "head_hash") {
				t.Fatalf("%s's event at the fixture's head %d has the hash %q (%v); the fixture's is %q", key, num(t, row, "event_seq"), hash, err,
					text(row, "head_hash"))
			}
		}
		verifyChains(t, q)
		w.Check(t)
		board := func(_ context.Context, ws string) ([]string, error) {
			var out api.BoardGetOut
			w.Lead().Call("board.get", P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys []string
			for _, col := range out.Columns {
				for _, c := range col.Cards {
					keys = append(keys, c.Key)
				}
			}
			return keys, nil
		}
		if err := check.Run(ctx, q, []check.Check{check.ArcOffBoard(board)}); err != nil {
			t.Errorf("arc_off_board: %v", err)
		}

		// No focus is set: no row, and each workspace's focus.get reads
		// version 0 with no arc placed.
		var focusRows int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM focus").Scan(&focusRows); err != nil {
			t.Fatal(err)
		}
		if focusRows != 0 {
			t.Errorf("after the upgrade %d focus rows exist, want none", focusRows)
		}
		for _, row := range fx.Tables["workspace"] {
			var f api.FocusGetOut
			w.Lead().Call("focus.get", P{"ws": text(row, "key")}, nil).WantStatus(t, http.StatusOK).JSON(t, &f)
			if f.Version != 0 || len(f.Now) != 0 || len(f.Next) != 0 || len(f.Paused) != 0 {
				t.Errorf("focus.get %s: version %d, now %v, next %v, paused %v; want none set", text(row, "key"), f.Version, f.Now, f.Next, f.Paused)
			}
		}

		// No ticket changes type, and none is added: no arc is invented.
		types := map[string]string{}
		rows, err := q.QueryContext(ctx, "SELECT id, type FROM ticket")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id, typ string
			if err := rows.Scan(&id, &typ); err != nil {
				t.Fatal(err)
			}
			types[id] = typ
		}
		rows.Close()
		want := map[string]string{}
		for _, row := range fx.Tables["ticket"] {
			want[text(row, "id")] = text(row, "type")
		}
		if !reflect.DeepEqual(types, want) {
			t.Errorf("after the upgrade the tickets' types are %v, the fixture's %v", types, want)
		}

		// Members read no arcs level and admins edit.
		var levelled int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE arcs <> ''").Scan(&levelled); err != nil {
			t.Fatal(err)
		}
		if levelled != 0 {
			t.Errorf("after the upgrade %d memberships hold an arcs level, want none", levelled)
		}
		var members api.MemberListOut
		w.Lead().Call("member.list", P{"ws": PA}, nil).WantStatus(t, http.StatusOK).JSON(t, &members)
		admins := 0
		for _, m := range members.Members {
			wantArcs := ""
			if m.Access == "admin" {
				wantArcs, admins = "edit", admins+1
			}
			if m.Arcs != wantArcs {
				t.Errorf("member.list PA: %s (%s) reads arcs %q, want %q", m.Handle, m.Access, m.Arcs, wantArcs)
			}
		}
		if admins == 0 || len(members.Members) != 5 {
			t.Errorf("member.list PA: %d members, %d admins; the fixture's PA has 5 with lead its admin", len(members.Members), admins)
		}

		// Every connection keeps its permissions.
		scopes := map[string]string{}
		rows, err = q.QueryContext(ctx, "SELECT id, scopes FROM connection")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id, s string
			if err := rows.Scan(&id, &s); err != nil {
				t.Fatal(err)
			}
			scopes[id] = s
		}
		rows.Close()
		wantScopes := map[string]string{}
		for _, row := range fx.Tables["connection"] {
			wantScopes[text(row, "id")] = text(row, "scopes")
		}
		if !reflect.DeepEqual(scopes, wantScopes) {
			t.Errorf("after the upgrade the connections' scopes are %v, the fixture's %v", scopes, wantScopes)
		}

		w.Audit(t)
		residueScanMigrated(t, engine, w.cfg.DSN(), "slice 3 world")

		// With no focus every ticket is loose work in Now: a fresh session
		// of each role reads the ready list slice 3 gave one, and beside it
		// the reviews needs.get's Review lists for it (R353).
		for _, a := range []struct{ handle, host, role string }{{"impl-1", "box-x", "implementer"}, {"rev-1", "box-y", "reviewer"}} {
			c := w.Agent(a.handle, a.host, a.role)
			var out api.TicketListOut
			c.CallQuery("ticket.list", P{"ws": PA}, url.Values{"ready_for": {"me"}}, nil).WantStatus(t, http.StatusOK).JSON(t, &out)
			var keys, reviews, owed []string
			for _, tk := range out.Tickets {
				if tk.Why == "review it with review.submit" || tk.Why == "review it through a second session" {
					reviews = append(reviews, tk.Key)
				} else {
					keys = append(keys, tk.Key)
				}
			}
			if !reflect.DeepEqual(keys, slice3Ready[a.role]) {
				t.Errorf("%s's fresh %s session reads ready_for=me %v; slice 3 gave %v", a.handle, a.role, keys, slice3Ready[a.role])
			}
			var nm api.NeedsGetOut
			c.Call("needs.get", nil, nil).WantStatus(t, http.StatusOK).JSON(t, &nm)
			for _, s := range nm.Sections {
				for _, r := range s.Rows {
					if s.Section == api.SectionReview && r.Workspace == PA {
						owed = append(owed, r.Ticket)
					}
				}
			}
			slices.Sort(reviews)
			slices.Sort(owed)
			if !slices.Equal(reviews, owed) {
				t.Errorf("%s's ready_for=me holds the reviews %v; needs.get's Review %v", a.handle, reviews, owed)
			}
		}

		// Ruling 9 (R258's B3-G2; R260): AT's config named arc and arc-2
		// before arcs, so its arc type is the first free name, and its
		// tickets of those types stay tickets, on its board.
		t.Run("arc type of a world that named arc", func(t *testing.T) {
			var cfg api.ConfigGetOut
			w.Lead().Call("config.get", P{"ws": "AT"}, nil).WantStatus(t, http.StatusOK).JSON(t, &cfg)
			if got := cfg.Config.ArcType(); got != "arc-3" {
				t.Errorf("AT's arc type is %q, want arc-3, the first name its types leave free", got)
			}
			keys, _ := board(ctx, "AT")
			if slices.Sort(keys); !reflect.DeepEqual(keys, []string{"AT-1", "AT-2", "AT-3"}) {
				t.Errorf("AT's board cards %v, want AT-1, AT-2 and AT-3, tickets as they were", keys)
			}
		})
	})
}
