package ticket_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// body is a request body.
type body = map[string]any

// world is an API world with helpers for tickets.
type world struct {
	*apitest.World
	t    *testing.T
	lead *apitest.Client
	keys int
}

func newWorld(t *testing.T, engine store.Engine) *world {
	t.Helper()
	w := apitest.New(t, engine)
	return &world{World: w, t: t, lead: w.Lead()}
}

// create creates a ticket as c, with an idempotency key when the body has
// none, and returns its key. Its summary has a goal unless the body names
// a summary (nil for none), so that it may enter ready (slice 2a).
func (w *world) create(c *apitest.Client, ws string, b body) string {
	w.t.Helper()
	if b == nil {
		b = body{}
	}
	if _, ok := b["title"]; !ok {
		b["title"] = apitest.NextTitle(w.t)
	}
	if _, ok := b["summary"]; !ok {
		b["summary"] = body{"goal": "Order totals follow the decided rule for discount codes with gift cards."}
	}
	if _, ok := b["idempotency_key"]; !ok {
		w.keys++
		b["idempotency_key"] = fmt.Sprintf("%s:test:%d", ws, w.keys)
	}
	r := c.Call("ticket.create", apitest.P{"ws": ws}, b).WantStatus(w.t, http.StatusCreated)
	var out api.TicketCreateOut
	r.JSON(w.t, &out)
	if out.Ticket.Version != 1 {
		w.t.Fatalf("ticket.create: version %d, want 1", out.Ticket.Version)
	}
	return out.Ticket.Key
}

// get reads a ticket as c.
func (w *world) get(c *apitest.Client, key string, q url.Values) api.TicketGetOut {
	w.t.Helper()
	r := c.CallQuery("ticket.get", apitest.P{"key": key}, q, nil).WantStatus(w.t, http.StatusOK)
	var out api.TicketGetOut
	r.JSON(w.t, &out)
	return out
}

// version reads a ticket's version as lead.
func (w *world) version(key string) int64 {
	w.t.Helper()
	return w.get(w.lead, key, nil).Ticket.Version
}

// try sends a transition as c at the ticket's current version. An agent's
// move into in-review carries the summary edit requires_summary_edit asks
// for (slice 2a) unless extra names a summary (nil for none).
func (w *world) try(c *apitest.Client, key, to string, extra body) *apitest.Response {
	w.t.Helper()
	c.ClaimFirst(w.t, key, to)
	c.ReviewFirst(w.t, w.lead, key, to)
	b := body{"expected_version": w.version(key), "to": to}
	if _, ok := extra["summary"]; !ok && to == "in-review" && c.Kind == "agent" {
		w.keys++
		b["summary"] = body{"expected_version": w.summaryVersion(key), "status": fmt.Sprintf("Ready for review (%d).", w.keys)}
	}
	for k, v := range extra {
		if v == nil {
			continue
		}
		b[k] = v
	}
	return c.Call("ticket.transition", apitest.P{"key": key}, b)
}

// summaryVersion reads a ticket's summary version as lead.
func (w *world) summaryVersion(key string) int64 {
	w.t.Helper()
	var out api.SummaryGetOut
	w.lead.Call("summary.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Summary.Version
}

// appendEntry appends an entry as c, with an idempotency key when the body
// has none, and returns the acknowledgement.
func (w *world) appendEntry(c *apitest.Client, key string, b body) api.EntryAppendOut {
	w.t.Helper()
	if _, ok := b["idempotency_key"]; !ok {
		w.keys++
		b["idempotency_key"] = fmt.Sprintf("%s:entry:%d", key, w.keys)
	}
	var out api.EntryAppendOut
	c.Call("entry.append", apitest.P{"key": key}, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out
}

// move makes a transition as c, which must succeed, and returns the
// acknowledgement.
func (w *world) move(c *apitest.Client, key, to string, extra body) api.TicketTransitionOut {
	w.t.Helper()
	r := w.try(c, key, to, extra).WantStatus(w.t, http.StatusOK)
	var out api.TicketTransitionOut
	r.JSON(w.t, &out)
	return out
}

// update sends a ticket.update as c at the ticket's current version.
func (w *world) update(c *apitest.Client, key string, b body) *apitest.Response {
	w.t.Helper()
	if _, ok := b["fields"]; ok {
		c.ClaimFirst(w.t, key, "")
	}
	if _, ok := b["expected_version"]; !ok {
		b["expected_version"] = w.version(key)
	}
	return c.Call("ticket.update", apitest.P{"key": key}, b)
}

// basicPath is the Basic workflow's forward path.
var basicPath = []string{"backlog", "ready", "in-progress", "in-review", "awaiting-approval", "approved", "done"}

// enter is what a move into a Basic state must carry.
func enter(to string) body {
	switch to {
	case "in-review":
		return body{"fields": body{"head_revision": "a1b2c3d", "verification": []any{body{"check": "unit tests", "result": "pass", "evidence": "run 12"}}}}
	case "done":
		return body{"fields": body{"merged_revision": "d4e5f6a7"}}
	case "wont-fix":
		return body{"fields": body{"wont_fix_reason": "Duplicate of an earlier ticket"}}
	}
	return nil
}

// walk moves a ticket along the Basic forward path to state as c, from
// wherever it is on the path; lead makes the human-only moves.
func (w *world) walk(c *apitest.Client, key, state string) {
	w.t.Helper()
	cur := w.get(w.lead, key, nil).Ticket.State
	i := index(basicPath, cur)
	j := index(basicPath, state)
	if i < 0 || j < 0 || j < i {
		w.t.Fatalf("walk %s: from %s to %s is not forward on the Basic path", key, cur, state)
	}
	for _, to := range basicPath[i+1 : j+1] {
		mover := c
		if to == "approved" {
			mover = w.lead
		}
		w.move(mover, key, to, enter(to))
	}
}

func index(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// event is one stored event.
type event struct {
	Seq     int64
	Type    string
	Payload map[string]any
	Actor   map[string]any
}

// events reads a ticket's events, oldest first, from the event table.
func (w *world) events(key string) []event {
	w.t.Helper()
	ws, number := splitKey(w.t, key)
	ctx := context.Background()
	var id string
	if err := w.Store().R.QueryRowContext(ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", w.WS(ws), number).Scan(&id); err != nil {
		w.t.Fatalf("ticket %s: %v", key, err)
	}
	rows, err := w.Store().R.QueryContext(ctx, "SELECT seq, type, payload, actor FROM event WHERE workspace_id = ? AND object_id = ? ORDER BY seq",
		w.WS(ws), id)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		var payload, actor string
		if err := rows.Scan(&e.Seq, &e.Type, &payload, &actor); err != nil {
			w.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(payload), &e.Payload); err != nil {
			w.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(actor), &e.Actor); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

// summaryEvents reads a ticket's summary.updated events, oldest first.
func (w *world) summaryEvents(key string) []event {
	w.t.Helper()
	ws, number := splitKey(w.t, key)
	ctx := context.Background()
	var id string
	if err := w.Store().R.QueryRowContext(ctx, "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", w.WS(ws), number).Scan(&id); err != nil {
		w.t.Fatalf("ticket %s: %v", key, err)
	}
	return w.objectEvents(ws, ticket.SummaryObjectID(id))
}

// objectEvents reads an object's events, oldest first.
func (w *world) objectEvents(ws, object string) []event {
	w.t.Helper()
	rows, err := w.Store().R.QueryContext(context.Background(), "SELECT seq, type, payload, actor FROM event WHERE workspace_id = ? AND object_id = ? ORDER BY seq",
		w.WS(ws), object)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		var payload, actor string
		if err := rows.Scan(&e.Seq, &e.Type, &payload, &actor); err != nil {
			w.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(payload), &e.Payload); err != nil {
			w.t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(actor), &e.Actor); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

// lastEvent is a ticket's newest event.
func (w *world) lastEvent(key string) event {
	w.t.Helper()
	es := w.events(key)
	if len(es) == 0 {
		w.t.Fatalf("%s has no events", key)
	}
	return es[len(es)-1]
}

func splitKey(t testing.TB, key string) (string, int64) {
	t.Helper()
	i := strings.LastIndexByte(key, '-')
	n, err := strconv.ParseInt(key[i+1:], 10, 64)
	if i < 0 || err != nil {
		t.Fatalf("bad key %q", key)
	}
	return key[:i], n
}

// setConfig replaces a workspace's config: edit receives the config as JSON
// and changes it in place. In a world built through the real operations it
// goes through config.change by lead, the workspace's admin on the web, at
// the config_version config.get reads, so the config.changed events rebuild
// it; otherwise the stored row is updated, as config.change would.
func (w *world) setConfig(ws string, edit func(cfg map[string]any)) {
	w.t.Helper()
	if w.Real() {
		var got struct {
			ConfigVersion int64          `json:"config_version"`
			Config        map[string]any `json:"config"`
		}
		w.lead.Call("config.get", apitest.P{"ws": ws}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &got)
		edit(got.Config)
		w.lead.Call("config.change", apitest.P{"ws": ws}, body{"expected_version": got.ConfigVersion, "config": got.Config}).
			WantStatus(w.t, http.StatusOK)
		return
	}
	ctx := context.Background()
	var raw string
	if err := w.Store().R.QueryRowContext(ctx, "SELECT config FROM workspace WHERE key = ?", ws).Scan(&raw); err != nil {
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
	if _, err := w.Store().W.ExecContext(ctx, "UPDATE workspace SET config = ?, config_version = config_version + 1 WHERE key = ?",
		string(b), ws); err != nil {
		w.t.Fatal(err)
	}
}

// edge returns the config's transition into to from from, for setConfig.
func edge(t testing.TB, cfg map[string]any, from, to string) map[string]any {
	t.Helper()
	for _, x := range cfg["workflow"].(map[string]any)["transitions"].([]any) {
		e := x.(map[string]any)
		if e["to"] != to {
			continue
		}
		for _, f := range e["from"].([]any) {
			if f == from {
				return e
			}
		}
	}
	t.Fatalf("the config has no edge %s → %s", from, to)
	return nil
}

// state returns the config's state named name, for setConfig.
func state(t testing.TB, cfg map[string]any, name string) map[string]any {
	t.Helper()
	for _, x := range cfg["workflow"].(map[string]any)["states"].([]any) {
		s := x.(map[string]any)
		if s["name"] == name {
			return s
		}
	}
	t.Fatalf("the config has no state %s", name)
	return nil
}

// humanCLI adds a human member of each workspace named with a human CLI
// session, started from a personal token, and returns the session's
// client: a human who writes with a token and never passes the floor
// (plan section 4). Its install id and host label are self-reported. In a
// world built through the real operations (BATON_APITEST_REAL=1) the
// session is started as the CLI starts it, token.create on the person's
// web session and then session.start with the personal token, acting as
// implementer, so the identity checks find its events; otherwise its rows
// are inserted, as the rest of that world's are.
func (w *world) humanCLI(handle string, workspaces ...string) *apitest.Client {
	w.t.Helper()
	if w.Real() {
		const addr = "10.200.0.10"
		roles := map[string]string{}
		for _, ws := range workspaces {
			roles[ws] = "implementer"
		}
		web := w.HumanWithRoles(handle, apitest.Member, []string{"implementer"}, workspaces...)
		var tok api.TokenCreateOut
		web.Call("token.create", nil, body{"label": "cli", "workspaces": workspaces, "scopes": []string{"read", "write"},
			"expires_in_days": 365}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &tok)
		var s api.SessionStartOut
		w.Token(tok.PersonalToken).From(addr).Call("session.start", nil, body{"acting_roles": roles,
			"install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "host_label": "box-d", "client_version": "1.0.0"}).
			WantStatus(w.t, http.StatusCreated).JSON(w.t, &s)
		c := w.Token(s.SessionToken).From(addr)
		c.Handle, c.Kind, c.SessionID = handle, "human", s.Session.ID
		if err := w.Store().R.QueryRowContext(context.Background(), "SELECT credential_id FROM session WHERE id = ?", s.Session.ID).Scan(&c.CredentialID); err != nil {
			w.t.Fatal(err)
		}
		return c
	}
	w.Human(handle, apitest.Member, workspaces...)
	ctx := context.Background()
	pid := w.ActorID(handle)
	now := w.Clock.NowMs()
	var ids []any
	for _, ws := range workspaces {
		ids = append(ids, w.WS(ws))
	}
	wsJSON := string(canon.MustMarshal(ids))
	const addr = "10.200.0.10"
	personal, pcid := clock.NewToken("p"), clock.NewID(clock.CredentialPrefix)
	session, scid, sid := clock.NewToken("s"), clock.NewID(clock.CredentialPrefix), clock.NewID(clock.SessionPrefix)
	day := (24 * time.Hour).Milliseconds()
	exec := func(q string, args ...any) {
		w.t.Helper()
		if _, err := w.Store().W.ExecContext(ctx, q, args...); err != nil {
			w.t.Fatalf("%v\n%s", err, q)
		}
	}
	exec(`INSERT INTO credential (id, kind, actor_id, label, scopes, workspaces, issued_by, issued_at, expires_at, secret_hash,
		created_at, created_by, updated_at, updated_by)
		VALUES (?, 'personal_token', ?, 'cli', '["read","write"]', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		pcid, pid, wsJSON, pid, now, now+365*day, clock.TokenHash(personal), now, pid, now, pid)
	exec(`INSERT INTO credential (id, kind, actor_id, session_id, scopes, workspaces, issued_by, issued_at, expires_at, secret_hash,
		bound_address, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'session_token', ?, ?, '["read","write"]', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		scid, pid, sid, wsJSON, pid, now, now+day, clock.TokenHash(session), addr, now, pid, now, pid)
	exec(`INSERT INTO session (id, kind, actor_id, credential_id, started_at, expires_at, address, client, client_version,
		reported_install_id, reported_host_label, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'human_cli', ?, ?, ?, ?, ?, 'cli', 'apitest', ?, 'box-d', ?, ?, ?, ?)`,
		sid, pid, scid, now, now+day, addr, clock.Secret(16), now, pid, now, pid)
	c := w.Token(session).From(addr)
	c.Handle, c.Kind, c.SessionID, c.CredentialID = handle, "human", sid, scid
	return c
}

// wantUnchanged fails the test if a ticket's version moved from v.
func (w *world) wantUnchanged(key string, v int64) {
	w.t.Helper()
	if got := w.version(key); got != v {
		w.t.Fatalf("%s is at version %d after a refusal; want %d", key, got, v)
	}
}

// wantViolations fails the test unless the problem lists exactly these
// violations, as code and field, in order.
func wantViolations(t testing.TB, p *problem.Problem, want ...string) {
	t.Helper()
	var got []string
	for _, v := range p.Violations {
		got = append(got, v.Code+" "+v.Field)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("violations %q; want %q", got, want)
	}
}

// jsonOf re-encodes a decoded value as JSON, for comparisons.
func jsonOf(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// query builds query values from name, value pairs.
func query(pairs ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		q.Add(pairs[i], pairs[i+1])
	}
	return q
}
