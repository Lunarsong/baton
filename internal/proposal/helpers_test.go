package proposal_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/store"
)

// body is a request body.
type body = map[string]any

// world is an API world with helpers for proposals: lead (an operator,
// admin and owner of PA and PB, signed in on the web), coord-1 (a
// coordinator agent on box-k whose connection has the propose scope) and
// impl-1 (an implementer on box-a without it).
type world struct {
	*apitest.World
	t     *testing.T
	lead  *apitest.Client
	coord *apitest.Client
	impl  *apitest.Client
	keys  int
}

func newWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *world {
	t.Helper()
	w := apitest.New(t, engine, opts...)
	return &world{World: w, t: t, lead: w.Lead(),
		coord: w.Agent("coord-1", "box-k", "coordinator", apitest.WithScopes("read", "write", "propose")),
		impl:  w.Agent("impl-1", "box-a", "implementer")}
}

func (w *world) key(tag string) string {
	w.keys++
	return fmt.Sprintf("%s:%d", tag, w.keys)
}

// config reads PA's config as JSON values, and its version.
func (w *world) config(ws string) (map[string]any, int64) {
	w.t.Helper()
	var out struct {
		ConfigVersion int64          `json:"config_version"`
		Config        map[string]any `json:"config"`
	}
	w.lead.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Config, out.ConfigVersion
}

// labelsConfig is ws's config with label added to its labels, and the
// version it changes.
func (w *world) labelsConfig(ws, label string) (map[string]any, int64) {
	w.t.Helper()
	cfg, v := w.config(ws)
	labels, _ := cfg["labels"].([]any)
	cfg["labels"] = append(append([]any(nil), labels...), label)
	return cfg, v
}

// propose sends proposal.create as c in ws and returns the response.
func (w *world) propose(c *apitest.Client, ws, op string, params map[string]string, b body) *apitest.Response {
	w.t.Helper()
	req := body{"idempotency_key": w.key("propose"), "operation": op, "body": b, "reason": "Reviews need their own label."}
	if params != nil {
		req["params"] = params
	}
	return c.Call("proposal.create", apitest.P{"ws": ws}, req)
}

// proposed proposes and returns the new proposal's key.
func (w *world) proposed(c *apitest.Client, ws, op string, params map[string]string, b body) string {
	w.t.Helper()
	var out api.ProposalCreateOut
	w.propose(c, ws, op, params, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	if out.Proposal.Key == "" || out.Proposal.Version != 1 {
		w.t.Fatalf("proposal.create: %+v", out)
	}
	return out.Proposal.Key
}

// get reads a proposal whole as c.
func (w *world) get(c *apitest.Client, key string) api.ProposalView {
	w.t.Helper()
	var out struct {
		Proposal struct {
			api.ProposalView
			Body json.RawMessage `json:"body"`
		} `json:"proposal"`
	}
	c.Call("proposal.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	v := out.Proposal.ProposalView
	v.Body = out.Proposal.Body
	return v
}

// approval is the body an approval sends: the proposal's body as
// proposal.get shows it, with the proposal's key and a key of its own.
func (w *world) approval(key string) body {
	w.t.Helper()
	v := w.get(w.lead, key)
	var b body
	if err := json.Unmarshal(v.Body.(json.RawMessage), &b); err != nil {
		w.t.Fatalf("%s body: %v", key, err)
	}
	b["proposal"] = key
	b["idempotency_key"] = w.key("approve")
	return b
}

// params are the path parameters an approval sends: the proposal's, as
// proposal.get shows them.
func (w *world) params(key string) apitest.P {
	w.t.Helper()
	p := apitest.P{}
	for k, v := range w.get(w.lead, key).Params {
		p[k] = v
	}
	return p
}

// count runs a counting query.
func (w *world) count(q string, args ...any) int64 {
	w.t.Helper()
	var n int64
	if err := w.Store().R.QueryRowContext(context.Background(), q, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// text runs a query returning one string.
func (w *world) text(q string, args ...any) string {
	w.t.Helper()
	var s string
	if err := w.Store().R.QueryRowContext(context.Background(), q, args...).Scan(&s); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return s
}

// events lists the types of a stream's events after seq, in order.
func (w *world) events(stream, after int64) []string {
	w.t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), "SELECT type FROM event WHERE workspace_id = ? AND seq > ? ORDER BY seq", stream, after)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// head is a stream's last sequence number.
func (w *world) head(stream int64) int64 {
	return w.count("SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ?", stream)
}

// payload reads an event's payload by its stream and type, the latest.
func (w *world) payload(stream int64, typ string, v any) int64 {
	w.t.Helper()
	var seq int64
	var p string
	err := w.Store().R.QueryRowContext(context.Background(), "SELECT seq, payload FROM event WHERE workspace_id = ? AND type = ? ORDER BY seq DESC LIMIT 1",
		stream, typ).Scan(&seq, &p)
	if err != nil {
		w.t.Fatalf("%s in stream %d: %v", typ, stream, err)
	}
	if err := json.Unmarshal([]byte(p), v); err != nil {
		w.t.Fatal(err)
	}
	return seq
}
