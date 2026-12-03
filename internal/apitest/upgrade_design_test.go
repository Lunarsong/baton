package apitest

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"

	"baton/internal/api"
	"baton/internal/store"
	"baton/internal/testenv"
)

// arcsWorld is the arcs step's world, at migration 11200, which the
// design-docs step upgrades (design-docs plan, sections 3 and 7): made by
// scripts/make-upgrade-fixture.sh at the arcs step's commit af72d1cb, which
// its meta names, from that commit's demo/arcs.sh --keep and
// scripts/upgrade-worlds/design.sh. It names no first migration: the
// upgrade applies every migration the tree holds above 11200, a hotfix
// batch's that installs before design documents included, and the test
// asserts the design-docs step's are among them.
var arcsWorld = &fixtureSpec{path: "testdata/arcs-world.json", migration: 11200,
	tables:   append(append([]string{}, slice3World.tables...), "focus", "arc_type_upgrade", "agent_check"),
	deferred: slice3World.deferred,
	next:     []int64{}}

// designDocsMigrations are the design-docs step's migrations (plan,
// section 3).
var designDocsMigrations = []int64{11300, 11301, 11302, 11303, 11304}

// TestUpgradeFromArcsWorld (design-docs plan, sections 3 and 7; R316 H,
// R321, R322): on the arcs step's world, the migrations write no event and
// 11304 marks DT and DU, the workspaces with tickets of the type design; the
// app starts on the migrated database, so a marked workspace no longer
// stops the store; the first start writes one config.changed by the system
// in each marked workspace and nowhere else, and leaves no mark; DT, whose
// types name design and design-2, gets the design type design-3, and DU,
// whose config dropped design, gets design-2; the old tickets keep their
// types; the chains and every check pass; and a document filed in DT is a
// ticket of design-3.
func TestUpgradeFromArcsWorld(t *testing.T) {
	fx := readFixture(t, arcsWorld)
	if known := knownMigrations(t, arcsWorld.migration); !isSubsequence(designDocsMigrations, known) {
		t.Fatalf("the migrations above %05d are %v, which do not hold the design-docs step's %v in order", arcsWorld.migration, known,
			designDocsMigrations)
	}
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w, events := upgradedWorld(t, engine, fx)
		q := w.Store().R

		// The migrations add no event. The start adds the arcs world's
		// server.restarted, as any start with live claims does, and one
		// config.changed by the system per marked workspace; no mark is
		// left. Every stream holds the fixture's events unchanged up to its
		// head.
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
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM design_type_upgrade").Scan(&marks); err != nil {
			t.Fatal(err)
		}
		if events-restarts-len(changed) != len(fx.Tables["event"]) || len(fx.Tables["event"]) != fx.Meta.Events || restarts > 1 ||
			!reflect.DeepEqual(changed, []string{"DT", "DU"}) || marks != 0 {
			t.Fatalf("after loading there are %d events, %d of them a server.restarted the fixture lacks and %d a config.changed by the "+
				"system, of %v, want DT's and DU's alone; the fixture holds %d; %d marks are left, want none", events, restarts, len(changed),
				changed, fx.Meta.Events, marks)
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

		// Each marked workspace has the first free design type; the others
		// have none.
		want := map[string]string{"BASIC": "", PA: "", "DT": "design-3", "DU": "design-2"}
		for key, name := range want {
			var raw string
			if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", key).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			var cfg struct {
				DesignType string `json:"design_type"`
			}
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil || cfg.DesignType != name {
				t.Errorf("%s's config has the design type %q (%v), want %q", key, cfg.DesignType, err, name)
			}
		}

		// The old tickets keep their types: design is a type of its own.
		ticketType := func(ws string, number int) string {
			var got string
			if err := q.QueryRowContext(ctx, "SELECT type FROM ticket WHERE workspace_id = ? AND number = ?", w.WS(ws), number).
				Scan(&got); err != nil {
				t.Errorf("%s-%d: %v", ws, number, err)
			}
			return got
		}
		for _, tk := range []struct {
			ws     string
			number int
			typ    string
		}{{"DT", 1, "design"}, {"DT", 2, "design"}, {"DT", 3, "design-2"}, {"DT", 4, "task"}, {"DU", 1, "design"}} {
			if got := ticketType(tk.ws, tk.number); got != tk.typ {
				t.Errorf("%s-%d has the type %q, want %q", tk.ws, tk.number, got, tk.typ)
			}
		}

		// A document filed in DT is a ticket of DT's design type.
		var ack api.DocAck
		w.Lead().Call("doc.create", P{"ws": "DT"}, map[string]any{"idempotency_key": "upgrade-doc", "title": "Checkout redesign",
			"text": "# Checkout redesign\n\nOne page for the guest basket.\n"}).WantStatus(t, http.StatusCreated).JSON(t, &ack)
		if ack.Doc != "DT-5" || ticketType("DT", 5) != "design-3" {
			t.Errorf("the document %s filed in DT has the type %q, want DT-5 of design-3", ack.Doc, ticketType("DT", 5))
		}
		w.Check(t)
	})
}

// isSubsequence reports whether every element of want appears in got, in
// order.
func isSubsequence(want, got []int64) bool {
	i := 0
	for _, v := range got {
		if i < len(want) && v == want[i] {
			i++
		}
	}
	return i == len(want) && slices.IsSorted(got)
}
