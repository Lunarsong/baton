package doc_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"baton/internal/apitest"
	"baton/internal/doc"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestDesignTypeUpgrade (design-docs plan, section 3; R321): the start's
// design_type.upgrade runs in each workspace migration 11304 marked. PA,
// with tickets of the type design, no design_type, and types that name
// design-2, and a ticket of the type design-3 that types no longer list,
// gets design-4, the first free one (R341), in one config.changed by
// the system, and its mark is cleared; its old tickets keep their type,
// state and version. PB, marked though its config already names a
// design type, loses its mark and nothing else. The start passes with
// workspaces marked, and a second start finds none and writes nothing.
func TestDesignTypeUpgrade(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		ctx := context.Background()
		w := apitest.New(t, engine)
		q := w.Store().R
		type config struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		read := func(ws string) config {
			var c config
			w.Lead().Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(t, http.StatusOK).JSON(t, &c)
			return c
		}
		change := func(ws string, edit func(map[string]any)) {
			c := read(ws)
			edit(c.Config)
			w.Lead().Call("config.change", apitest.P{"ws": ws}, body{"expected_version": c.ConfigVersion, "config": c.Config}).
				WantStatus(t, http.StatusOK)
		}
		change(apitest.PA, func(c map[string]any) { c["types"] = append(c["types"].([]any), "design-2") })
		change(apitest.PB, func(c map[string]any) { c["design_type"] = "spec" })
		old := []string{w.DesignTicket(t, apitest.PA, "Checkout design"), w.DesignTicket(t, apitest.PA, "Search design")}
		retype := func(key, typ string) {
			t.Helper()
			if _, err := w.Store().W.ExecContext(ctx, "UPDATE ticket SET type = ? WHERE workspace_id = ? AND number = ?", typ, w.WS(apitest.PA),
				key[len(apitest.PA)+1:]); err != nil {
				t.Fatal(err)
			}
		}
		held := w.DesignTicket(t, apitest.PA, "Held design")
		retype(held, "design-3")
		type row struct {
			typ, state string
			version    int64
		}
		tickets := func() map[string]row {
			out := map[string]row{}
			for _, key := range old {
				var r row
				number, err := strconv.ParseInt(key[len(apitest.PA)+1:], 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				if err := q.QueryRowContext(ctx, "SELECT type, state, version FROM ticket WHERE workspace_id = ? AND number = ?",
					w.WS(apitest.PA), number).Scan(&r.typ, &r.state, &r.version); err != nil {
					t.Fatal(err)
				}
				out[key] = r
			}
			return out
		}
		before, pa, basic := tickets(), read(apitest.PA), read(apitest.PB)
		for _, ws := range []string{apitest.PA, apitest.PB} {
			if _, err := w.Store().W.ExecContext(ctx, "INSERT INTO design_type_upgrade (workspace_id) VALUES (?)", w.WS(ws)); err != nil {
				t.Fatal(err)
			}
		}
		var events int
		count := func(what string, query string, args ...any) int {
			var n int
			if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			return n
		}
		events = count("events", "SELECT COUNT(*) FROM event")

		start := doc.Module().Start
		if err := start(ctx, w.App.Deps); err != nil {
			t.Fatalf("the start with PA and PB marked: %v", err)
		}
		if n := count("marks", "SELECT COUNT(*) FROM design_type_upgrade"); n != 0 {
			t.Errorf("%d marks left after the start, want none", n)
		}
		after := read(apitest.PA)
		if after.Config["design_type"] != "design-4" || after.ConfigVersion != pa.ConfigVersion+1 {
			t.Errorf("PA's config after the upgrade: design_type %v at version %d; want design-4 at %d", after.Config["design_type"],
				after.ConfigVersion, pa.ConfigVersion+1)
		}
		if got := read(apitest.PB); got.Config["design_type"] != "spec" || got.ConfigVersion != basic.ConfigVersion {
			t.Errorf("PB's config after the upgrade: design_type %v at version %d; want spec at %d, unchanged", got.Config["design_type"],
				got.ConfigVersion, basic.ConfigVersion)
		}
		if n := count("config.changed", `SELECT COUNT(*) FROM event WHERE type = 'config.changed' AND actor_id = 'system' AND workspace_id = ?`,
			w.WS(apitest.PA)); n != 1 || count("events", "SELECT COUNT(*) FROM event") != events+1 {
			t.Errorf("PA has %d config.changed by the system, and the start wrote %d events; want one of each", n,
				count("events", "SELECT COUNT(*) FROM event")-events)
		}
		if got := tickets(); len(got) != 2 || got[old[0]] != before[old[0]] || got[old[1]] != before[old[1]] || got[old[0]].typ != "design" {
			t.Errorf("the old tickets after the upgrade: %v, want them as they were, %v", got, before)
		}

		events = count("events", "SELECT COUNT(*) FROM event")
		if err := start(ctx, w.App.Deps); err != nil || count("events", "SELECT COUNT(*) FROM event") != events {
			t.Errorf("a second start: %v, and %d events written; want none", err, count("events", "SELECT COUNT(*) FROM event")-events)
		}
		retype(held, "design")
		w.Check(t)
	})
}
