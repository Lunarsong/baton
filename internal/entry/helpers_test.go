package entry_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/store"
)

// body is a request body.
type body = map[string]any

// world is an API world with helpers for entries.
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

func (w *world) key(tag string) string {
	w.keys++
	return fmt.Sprintf("%s:%d", tag, w.keys)
}

// ticket creates a ticket in ws as c, with a goal, and returns its key.
func (w *world) ticket(c *apitest.Client, ws string) string {
	w.t.Helper()
	var out api.TicketCreateOut
	c.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key(ws + ":ticket"), "title": apitest.NextTitle(w.t),
		"summary": body{"goal": "Order totals follow the decided rule."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// try appends an entry as c, with an idempotency key when the body has
// none.
func (w *world) try(c *apitest.Client, key string, b body) *apitest.Response {
	w.t.Helper()
	if _, ok := b["idempotency_key"]; !ok {
		b["idempotency_key"] = w.key(key + ":entry")
	}
	return c.Call("entry.append", apitest.P{"key": key}, b)
}

// add appends an entry as c, which must succeed.
func (w *world) add(c *apitest.Client, key string, b body) api.EntryRef {
	w.t.Helper()
	var out api.EntryAppendOut
	w.try(c, key, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Entry
}

func (w *world) note(c *apitest.Client, key, text string) api.EntryRef {
	w.t.Helper()
	return w.add(c, key, body{"type": "note", "body": text})
}

func (w *world) finding(c *apitest.Client, key, severity, text string) api.EntryRef {
	w.t.Helper()
	return w.add(c, key, body{"type": "finding", "body": text, "fields": body{"severity": severity, "at": "checkout/totals.go:88"}})
}

func (w *world) question(c *apitest.Client, key, addressee, text string) api.EntryRef {
	w.t.Helper()
	b := body{"type": "question", "body": text}
	if addressee != "" {
		b["fields"] = body{"addressee": addressee}
	}
	return w.add(c, key, b)
}

func (w *world) answer(c *apitest.Client, key, question, text string) api.EntryRef {
	w.t.Helper()
	return w.add(c, key, body{"type": "answer", "body": text, "fields": body{"target": question}})
}

// list reads a ticket's entries as c.
func (w *world) list(c *apitest.Client, key string, q url.Values) api.EntryListOut {
	w.t.Helper()
	var out api.EntryListOut
	c.CallQuery("entry.list", apitest.P{"key": key}, q, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// get reads one entry as c.
func (w *world) get(c *apitest.Client, key, id string) api.EntryView {
	w.t.Helper()
	var out api.EntryGetOut
	c.Call("entry.get", apitest.P{"key": key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Entry
}

// set moves an entry as c at its current version, unless the body names
// one.
func (w *world) set(c *apitest.Client, key, id string, b body) *apitest.Response {
	w.t.Helper()
	if _, ok := b["expected_version"]; !ok {
		b["expected_version"] = w.get(w.lead, key, id).Version
	}
	return c.Call("entry.set_state", apitest.P{"key": key, "id": id}, b)
}

// ids lists the ids of rows.
func ids(rows []api.EntryRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func query(pairs ...string) url.Values {
	q := url.Values{}
	for i := 0; i+1 < len(pairs); i += 2 {
		q.Add(pairs[i], pairs[i+1])
	}
	return q
}

func jsonOf(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// ticketID reads a ticket's id.
func (w *world) ticketID(key string) string {
	w.t.Helper()
	ws, n := split(key)
	var id string
	if err := w.Store().R.QueryRowContext(context.Background(), "SELECT id FROM ticket WHERE workspace_id = ? AND number = ?", w.WS(ws), n).
		Scan(&id); err != nil {
		w.t.Fatalf("ticket %s: %v", key, err)
	}
	return id
}

func split(key string) (string, int64) {
	for i := len(key) - 1; i >= 0; i-- {
		if key[i] == '-' {
			var n int64
			fmt.Sscanf(key[i+1:], "%d", &n)
			return key[:i], n
		}
	}
	return key, 0
}

// insertDecision inserts a decision entry on a ticket directly, as slice
// 2b's answers will write them, and returns its id: no operation can.
func (w *world) insertDecision(key string) string {
	w.t.Helper()
	ws, _ := split(key)
	id := clock.NewID("e")
	now := w.Clock.NowMs()
	lead := w.ActorID(apitest.LeadHandle)
	if _, err := w.Store().W.ExecContext(context.Background(), `INSERT INTO entry (id, workspace_id, ticket_id, type, body, fields, evidence,
		state, created_seq, author_id, author_kind, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, 'decision', 'Discount first.', '{}', '[]', 'current', 1, ?, 'human', 1, ?, ?, ?, ?)`,
		id, w.WS(ws), w.ticketID(key), lead, now, lead, now, lead); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// humanCLI adds a human member of each workspace named with a human CLI
// session, started from a personal token, and returns its client: a human
// who writes with a token and never passes the floor.
func (w *world) humanCLI(handle string, workspaces ...string) *apitest.Client {
	w.t.Helper()
	w.Human(handle, apitest.Member, workspaces...)
	ctx := context.Background()
	pid := w.ActorID(handle)
	now := w.Clock.NowMs()
	var wsIDs []any
	for _, ws := range workspaces {
		wsIDs = append(wsIDs, w.WS(ws))
	}
	wsJSON := string(canon.MustMarshal(wsIDs))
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
