package seed_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"baton/internal/app"
	"baton/internal/check"
	"baton/internal/clock"
	"baton/internal/config"
	"baton/internal/seed"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/workflow"
)

// instance is one data directory and database that a test starts the app
// on, possibly more than once.
type instance struct {
	t   *testing.T
	cfg config.Config
}

func newInstance(t *testing.T, engine store.Engine) *instance {
	t.Helper()
	cfg := config.Default()
	cfg.Data = t.TempDir()
	cfg.NonDurable = true
	if engine == store.Postgres {
		cfg.DatabaseURL = testenv.DSN(t, engine)
	}
	return &instance{t: t, cfg: cfg}
}

// start runs the app's start-up, the seed's included, and returns the app;
// the caller closes it before the next start.
func (in *instance) start(demo bool) *app.App {
	in.t.Helper()
	cfg := in.cfg
	cfg.Demo = demo
	a, err := app.New(context.Background(), cfg, app.Options{Clock: clock.NewFake(clock.TestEpoch),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		in.t.Fatalf("the app does not start: %v", err)
	}
	return a
}

type wsRow struct {
	key, name, config string
	configVersion     int64
	members           int
}

func workspaces(t *testing.T, q store.Queryer) []wsRow {
	t.Helper()
	ctx := context.Background()
	rows, err := q.QueryContext(ctx, `SELECT key, name, config, config_version,
		(SELECT COUNT(*) FROM membership m WHERE m.workspace_id = w.id) FROM workspace w ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []wsRow
	for rows.Next() {
		var r wsRow
		if err := rows.Scan(&r.key, &r.name, &r.config, &r.configVersion, &r.members); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

type seedEvent struct {
	ws               int64
	typ, cred, actor string
}

func allEvents(t *testing.T, q store.Queryer) []seedEvent {
	t.Helper()
	rows, err := q.QueryContext(context.Background(), "SELECT workspace_id, type, actor FROM event ORDER BY workspace_id, seq")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []seedEvent
	for rows.Next() {
		var e seedEvent
		var actor string
		if err := rows.Scan(&e.ws, &e.typ, &actor); err != nil {
			t.Fatal(err)
		}
		var a map[string]any
		if err := json.Unmarshal([]byte(actor), &a); err != nil {
			t.Fatal(err)
		}
		e.cred, _ = a["credential"].(string)
		e.actor, _ = a["kind"].(string)
		out = append(out, e)
	}
	return out
}

func decodeConfig(t *testing.T, s string) workflow.Config {
	t.Helper()
	var c workflow.Config
	if err := json.Unmarshal([]byte(s), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// runChecks runs every invariant check of the app, the rows-against-events
// checks of every module included: every row the seed wrote came from an
// operation.
func runChecks(t *testing.T, a *app.App) {
	t.Helper()
	if err := check.Run(context.Background(), a.Deps.Store.R, a.Checks()); err != nil {
		t.Errorf("checks: %v", err)
	}
}

// TestFirstStartSeedsNoWorkspace (R364): the first start of an empty
// instance makes no workspace and records no event: setup names the first
// one. A restart without --demo writes nothing either. Guard: seed_no_basic.
func TestFirstStartSeedsNoWorkspace(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		in := newInstance(t, engine)
		a := in.start(false)
		if ws := workspaces(t, a.Deps.Store.R); len(ws) != 0 {
			t.Errorf("the first start made %d workspaces, want none", len(ws))
		}
		if evs := allEvents(t, a.Deps.Store.R); len(evs) != 0 {
			t.Errorf("the first start recorded %d events, want none", len(evs))
		}
		runChecks(t, a)
		a.Close()
		a = in.start(false)
		defer a.Close()
		if ws := workspaces(t, a.Deps.Store.R); len(ws) != 0 {
			t.Errorf("after a restart: %d workspaces, want none", len(ws))
		}
	})
}

// TestSeedOnlyOnEmptyInstance: the seed runs only when the instance has no
// workspace, so a restart with --demo neither fails on PA's taken key nor
// adds a workspace, and records no event. Guard: seed_empty.
func TestSeedOnlyOnEmptyInstance(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		in := newInstance(t, engine)
		a := in.start(true)
		evs := len(allEvents(t, a.Deps.Store.R))
		a.Close()
		cfg := in.cfg
		cfg.Demo = true
		a, err := app.New(context.Background(), cfg, app.Options{Clock: clock.NewFake(clock.TestEpoch),
			Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
		if err != nil {
			t.Fatalf("the second start fails: %v", err)
		}
		defer a.Close()
		if ws := workspaces(t, a.Deps.Store.R); len(ws) != 1 {
			t.Errorf("after the second start: %+v", ws)
		}
		if n := len(allEvents(t, a.Deps.Store.R)); n != evs {
			t.Errorf("the second start recorded %d events, want none", n-evs)
		}
	})
}

// TestDemoSeedsProjectA: with --demo, an empty instance gets Project
// A, PA, whose config declares the labels checkout and docs, with six
// neutral tickets across the states, each with a goal (slice 2a), so the
// next ticket is PA-7. Every event is the seed's, and every check holds.
func TestDemoSeedsProjectA(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		in := newInstance(t, engine)
		a := in.start(true)
		defer a.Close()
		q := a.Deps.Store.R
		ws := workspaces(t, q)
		if len(ws) != 1 || ws[0].key != "PA" || ws[0].name != "Project A" || ws[0].members != 0 {
			t.Fatalf("workspaces %+v", ws)
		}
		cfg := decodeConfig(t, ws[0].config)
		if !reflect.DeepEqual(cfg.Labels, []string{"checkout", "docs"}) || ws[0].configVersion != 2 {
			t.Errorf("PA's labels %v at config_version %d", cfg.Labels, ws[0].configVersion)
		}
		if vs := workflow.Validate(cfg); len(vs) > 0 {
			t.Errorf("PA's config does not validate: %+v", vs)
		}

		rows, err := q.QueryContext(context.Background(), `SELECT t.number, t.title, t.state, t.type, t.priority, t.fields,
			(SELECT COUNT(*) FROM ticket_label l WHERE l.ticket_id = t.id), s.goal FROM ticket t JOIN workspace w ON w.id = t.workspace_id
			JOIN summary s ON s.workspace_id = t.workspace_id AND s.ticket_id = t.id
			WHERE w.key = 'PA' ORDER BY t.number`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		want := seed.Dump().Demo[0].Tickets
		n := 0
		for rows.Next() {
			var number int64
			var title, state, typ, priority, fields, goal string
			var labels int
			if err := rows.Scan(&number, &title, &state, &typ, &priority, &fields, &labels, &goal); err != nil {
				t.Fatal(err)
			}
			if n >= len(want) {
				t.Fatalf("more tickets than the seed's %d", len(want))
			}
			w := want[n]
			n++
			if number != int64(n) || title != w.Title || state != w.State || typ != w.Type || priority != w.Priority || labels != len(w.Labels) {
				t.Errorf("PA-%d: %q in %s (%s, %s, %d labels); want %+v", number, title, state, typ, priority, labels, w)
			}
			if len(w.Fields) > 0 && !strings.Contains(fields, `"head_revision":"`) {
				t.Errorf("PA-%d's fields %s", number, fields)
			}
			// Slice 2a: every demo ticket has a goal, so one in ready (or
			// past it) is never "fields missing for its state".
			if w.Goal == "" || goal != w.Goal {
				t.Errorf("PA-%d's goal %q; want the seed's %q", number, goal, w.Goal)
			}
		}
		if n != 6 {
			t.Errorf("%d tickets, want 6", n)
		}
		states := map[string]bool{}
		for _, tk := range want {
			states[tk.State] = true
		}
		if len(states) != 5 {
			t.Errorf("the demo tickets span %d states, want 5", len(states))
		}
		var next int64
		if err := q.QueryRowContext(context.Background(), "SELECT next_ticket_no FROM workspace WHERE key = 'PA'").Scan(&next); err != nil || next != 7 {
			t.Errorf("PA's next ticket number %d (%v), want 7", next, err)
		}
		for _, e := range allEvents(t, q) {
			if e.actor != "system" || e.cred != "seed" {
				t.Errorf("%s by %s/%s", e.typ, e.actor, e.cred)
			}
		}
		runChecks(t, a)
	})
}

// TestDumpIsTheSeed: `baton seed dump` prints what the seed writes: the
// Basic config, and Project A's config and tickets; and it holds only the
// neutral names the seed uses.
func TestDumpIsTheSeed(t *testing.T) {
	d := seed.Dump()
	if d.Basic.Key != "BASIC" || !reflect.DeepEqual(d.Basic.Config, workflow.Normalise(workflow.Basic())) || len(d.Basic.Tickets) != 0 {
		t.Errorf("basic %+v", d.Basic)
	}
	if len(d.Demo) != 1 || d.Demo[0].Key != "PA" || d.Demo[0].Name != "Project A" || len(d.Demo[0].Tickets) != 6 {
		t.Fatalf("demo %+v", d.Demo)
	}
	for _, c := range []workflow.Config{d.Basic.Config, d.Demo[0].Config} {
		if vs := workflow.Validate(c); len(vs) > 0 {
			t.Errorf("a seeded config does not validate: %+v", vs)
		}
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Errorf("the dump holds null: %s", b)
	}
	// Every label a ticket names is declared, and every ticket's state is
	// a state of the workflow.
	for _, tk := range d.Demo[0].Tickets {
		for _, l := range tk.Labels {
			if !contains(d.Demo[0].Config.Labels, l) {
				t.Errorf("%q names the undeclared label %q", tk.Title, l)
			}
		}
		if _, ok := d.Demo[0].Config.StateByName(tk.State); !ok {
			t.Errorf("%q is in the unknown state %q", tk.Title, tk.State)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
