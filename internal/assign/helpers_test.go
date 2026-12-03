package assign_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/similar"
	"baton/internal/store"
)

type body = map[string]any

// world is a test's server: PA, with lead filing and the agents by handle.
type world struct {
	t      *testing.T
	w      *apitest.World
	lead   *apitest.Client
	agents map[string]*apitest.Client
}

func newWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *world {
	w := apitest.New(t, engine, opts...)
	return &world{t: t, w: w, lead: w.Lead(), agents: map[string]*apitest.Client{}}
}

// agent adds an agent member of PA acting in role.
func (w *world) agent(handle, role string) *apitest.Client {
	c := w.w.Agent(handle, "host-"+handle, role)
	w.agents[handle] = c
	return c
}

// startersOnly lets only role start work in PA: the move from ready into
// in-progress names it, as an admin's config would.
func (w *world) startersOnly(role string) {
	w.t.Helper()
	w.setConfig(func(cfg map[string]any) {
		for _, x := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
			e := x.(map[string]any)
			if e["to"] == "in-progress" {
				g, _ := e["guards"].(map[string]any)
				if g == nil {
					g = map[string]any{}
					e["guards"] = g
				}
				g["allowed_roles"] = []any{role}
			}
		}
	})
}

// setConfig replaces PA's config, as config.change would: edit receives
// the stored config as JSON and changes it in place.
func (w *world) setConfig(edit func(cfg map[string]any)) {
	w.t.Helper()
	ctx := context.Background()
	var raw string
	if err := w.w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", apitest.PA).Scan(&raw); err != nil {
		w.t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		w.t.Fatal(err)
	}
	edit(cfg)
	b, err := canon.Marshal(cfg)
	if err != nil {
		w.t.Fatal(err)
	}
	w.exec("UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?", string(b), apitest.PA)
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.w.Store().W.ExecContext(context.Background(), q, args...); err != nil {
		w.t.Fatal(err)
	}
}

// filing is a ticket lead files: its text and signals.
type filing struct {
	Title, Type, Goal, Notes, Error string
	Paths, Tests, Assignees         []string
}

func (f filing) create() body {
	summary := body{"goal": f.Goal}
	if f.Notes != "" {
		summary["notes"] = f.Notes
	}
	b := body{"title": f.Title, "type": f.Type, "summary": summary}
	sig := body{}
	if len(f.Paths) > 0 {
		sig["paths"] = f.Paths
	}
	if len(f.Tests) > 0 {
		sig["tests"] = f.Tests
	}
	if s, fp := similar.Fingerprint(f.Error); fp != "" {
		sig["error"] = body{"signature": s, "fingerprint": fp}
	}
	if len(sig) > 0 {
		b["signals"] = sig
	}
	if len(f.Assignees) > 0 {
		b["assignees"] = f.Assignees
	}
	return b
}

// suggestion is assignee.suggest's query for the filing as New ticket
// sends it: its text, signals and type.
func (f filing) suggestion() body {
	text := f.Title + "\n" + f.Goal
	if f.Notes != "" {
		text += "\n" + f.Notes
	}
	b := body{"text": text, "type": f.Type}
	if len(f.Paths) > 0 {
		b["paths"] = f.Paths
	}
	if len(f.Tests) > 0 {
		b["tests"] = f.Tests
	}
	if _, fp := similar.Fingerprint(f.Error); fp != "" {
		b["error"] = fp
	}
	return b
}

// file files f as lead and returns its key.
func (w *world) file(f filing) string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": apitest.PA}, f.create()).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// suggest is assignee.suggest as c asks it.
func (w *world) suggest(c *apitest.Client, b body) api.AssigneeSuggestOut {
	w.t.Helper()
	var out api.AssigneeSuggestOut
	c.Call("assignee.suggest", apitest.P{"ws": apitest.PA}, b).WantSuccess(w.t).JSON(w.t, &out)
	return out
}

// claimed is a claim an agent takes on key and releases.
func (w *world) claimed(handle, key string) {
	w.t.Helper()
	c := w.agents[handle]
	c.Call("claim.take", apitest.P{"key": key}, body{}).WantSuccess(w.t)
	c.Call("claim.release", apitest.P{"key": key}, body{}).WantSuccess(w.t)
}

// handedOff is an agent's hand-off on key.
func (w *world) handedOff(handle, key string) {
	w.t.Helper()
	w.agents[handle].Call("entry.append", apitest.P{"key": key},
		body{"idempotency_key": "handoff-" + handle + "-" + key, "type": "handoff", "fields": body{"stopped_at": "Stopped after the change; checks green."}}).WantStatus(w.t, http.StatusCreated)
}
