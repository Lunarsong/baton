package decision_test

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
	"baton/internal/clock"
	"baton/internal/problem"
	"baton/internal/store"
)

// body is a request body.
type body = map[string]any

// world is an API world with helpers for decisions: lead (an operator,
// admin and owner of PA and PB, signed in on the web), impl-1 (an
// implementer on box-a) and rev-1 (a reviewer on box-c), the two agents
// with the decide scope.
type world struct {
	*apitest.World
	t          *testing.T
	lead       *apitest.Client
	impl, rev  *apitest.Client
	keys       int
	pictures   int
	engineName store.Engine
}

func newWorld(t *testing.T, engine store.Engine, opts ...apitest.Option) *world {
	t.Helper()
	w := apitest.New(t, engine, opts...)
	decide := apitest.WithScopes("read", "write", "decide")
	return &world{World: w, t: t, lead: w.Lead(), impl: w.Agent("impl-1", "box-a", "implementer", decide),
		rev: w.Agent("rev-1", "box-c", "reviewer", decide), engineName: engine}
}

func (w *world) key(tag string) string {
	w.keys++
	return fmt.Sprintf("%s:%d", tag, w.keys)
}

// ticket creates a ticket in PA as lead, with a goal, moves it to ready,
// and returns its key.
func (w *world) ticket() string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": "PA"}, body{"idempotency_key": w.key("PA:ticket"), "title": "Checkout flow: order of discounts",
		"summary": body{"goal": "Totals follow the decided order."}}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	key := out.Ticket.Key
	w.move(w.lead, key, "ready", nil).WantStatus(w.t, http.StatusOK)
	return key
}

// ticketIn creates a ticket in workspace ws as lead and returns its key.
func (w *world) ticketIn(ws string) string {
	w.t.Helper()
	var out api.TicketCreateOut
	w.lead.Call("ticket.create", apitest.P{"ws": ws}, body{"idempotency_key": w.key(ws + ":ticket"), "title": "Receipt layout"}).
		WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out.Ticket.Key
}

// version reads a ticket's version.
func (w *world) version(key string) int64 {
	w.t.Helper()
	var out api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Ticket.Version
}

// state reads a ticket's state.
func (w *world) state(key string) string {
	w.t.Helper()
	var out api.TicketGetOut
	w.lead.Call("ticket.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Ticket.State
}

// move asks c to move a ticket at its current version.
func (w *world) move(c *apitest.Client, key, to string, extra body) *apitest.Response {
	w.t.Helper()
	c.ClaimFirst(w.t, key, to)
	c.ReviewFirst(w.t, w.lead, key, to)
	b := body{"expected_version": w.version(key), "to": to}
	for k, v := range extra {
		b[k] = v
	}
	return c.Call("ticket.transition", apitest.P{"key": key}, b)
}

// closeTicket moves a ticket to wont-fix as lead.
func (w *world) closeTicket(key string) {
	w.t.Helper()
	w.move(w.lead, key, "wont-fix", body{"fields": body{"wont_fix_reason": "Not needed after all."}}).WantStatus(w.t, http.StatusOK)
}

// options are two neutral options.
func options() []any {
	return []any{
		body{"key": "A", "label": "Discount first", "explanation": "Code, then gift card.", "trade_off": "Matches the terms page"},
		body{"key": "B", "label": "Gift card first", "explanation": "Gift card, then code.", "trade_off": "Simpler; contradicts the terms"},
	}
}

// request is a raise body: kind, addressee and the tickets it blocks; more
// fields under fields.
func (w *world) request(kind, addressee string, blocks []string, fields body) body {
	f := body{}
	if len(blocks) > 0 {
		f["blocks"] = blocks
	}
	for k, v := range fields {
		f[k] = v
	}
	b := body{"idempotency_key": w.key("raise"), "question": "With a discount code and a gift card, which applies first?",
		"options": options(), "recommendation": body{"option": "A", "reason": "Matches the terms; smallest change."}, "addressee": addressee}
	if kind != "" {
		b["kind"] = kind
	}
	if len(f) > 0 {
		b["fields"] = f
	}
	return b
}

// tryRaise raises a request in PA as c.
func (w *world) tryRaise(c *apitest.Client, b body) *apitest.Response {
	w.t.Helper()
	return c.Call("decision.raise", apitest.P{"ws": "PA"}, b)
}

// raise raises a request in PA as c, which must succeed.
func (w *world) raise(c *apitest.Client, b body) api.DecisionRaiseOut {
	w.t.Helper()
	var out api.DecisionRaiseOut
	w.tryRaise(c, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out
}

// get reads a decision whole as c.
func (w *world) get(c *apitest.Client, key string) api.DecisionView {
	w.t.Helper()
	var out api.DecisionGetOut
	c.Call("decision.get", apitest.P{"key": key}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Decision
}

// answer sends an answer as c at the decision's current version, unless
// the body names one, with a key unless it has one.
func (w *world) answer(c *apitest.Client, key string, b body) *apitest.Response {
	w.t.Helper()
	if _, ok := b["expected_version"]; !ok {
		b["expected_version"] = w.get(w.lead, key).Version
	}
	if _, ok := b["idempotency_key"]; !ok {
		b["idempotency_key"] = w.key("answer")
	}
	return c.Call("decision.answer", apitest.P{"key": key}, b)
}

// answered sends an answer that must succeed and returns its ack.
func (w *world) answered(c *apitest.Client, key string, b body) api.DecisionAnswerOut {
	w.t.Helper()
	var out api.DecisionAnswerOut
	w.answer(c, key, b).WantStatus(w.t, http.StatusCreated).JSON(w.t, &out)
	return out
}

// list reads decision.list as c.
func (w *world) list(c *apitest.Client, q url.Values) api.DecisionListOut {
	w.t.Helper()
	var out api.DecisionListOut
	c.CallQuery("decision.list", nil, q, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out
}

// entries lists a ticket's decision entries, every state.
func (w *world) entries(key string) []api.EntryRow {
	w.t.Helper()
	var out api.EntryListOut
	w.lead.CallQuery("entry.list", apitest.P{"key": key}, url.Values{"type": {"decision"}, "state": {"all"}}, nil).
		WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Entries
}

// entry reads one entry whole.
func (w *world) entry(key, id string) api.EntryView {
	w.t.Helper()
	var out api.EntryGetOut
	w.lead.Call("entry.get", apitest.P{"key": key, "id": id}, nil).WantStatus(w.t, http.StatusOK).JSON(w.t, &out)
	return out.Entry
}

// count runs a counting query on the database.
func (w *world) count(q string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.Store().R.QueryRowContext(context.Background(), q, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// text reads one text value from the database.
func (w *world) text(q string, args ...any) string {
	w.t.Helper()
	var s string
	if err := w.Store().R.QueryRowContext(context.Background(), q, args...).Scan(&s); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return s
}

// problemOf decodes a response's problem document.
func problemOf(t *testing.T, r *apitest.Response) *problem.Problem {
	t.Helper()
	var p problem.Problem
	if err := json.Unmarshal(r.Body, &p); err != nil {
		t.Fatalf("%s: %d %s: not a problem document: %v", r.Op, r.Status, r.Body, err)
	}
	return &p
}

// extra decodes a problem's extra member into v.
func extra(t *testing.T, p *problem.Problem, name string, v any) {
	t.Helper()
	raw, ok := p.Extra[name]
	if !ok {
		t.Fatalf("%s carries no %s: %+v", p.Code, name, p)
	}
	b, _ := json.Marshal(raw)
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s's %s: %v", p.Code, name, err)
	}
}

// humanCLI gives an existing human member of PA a human CLI session
// started from a personal token with the read, write and decide scopes,
// and returns its client: a human who writes with a token and never
// passes the floor (appendix A3). In a world built through the real
// operations (BATON_APITEST_REAL=1) lead's session is started as the CLI
// starts it, token.create on lead's web session and then session.start
// with the personal token, so the identity checks find its events;
// otherwise its rows are inserted, as the rest of that world's are.
func (w *world) humanCLI(handle string) *apitest.Client {
	w.t.Helper()
	const addr = "10.200.0.10"
	if w.Real() {
		if handle != apitest.LeadHandle {
			w.t.Fatalf("humanCLI on the real operations starts lead's session only, not %s's", handle)
		}
		var tok api.TokenCreateOut
		w.lead.Call("token.create", nil, body{"label": "cli", "workspaces": []string{"PA", "PB"}, "scopes": []string{"read", "write", "decide"},
			"expires_in_days": 365}).WantStatus(w.t, http.StatusCreated).JSON(w.t, &tok)
		var s api.SessionStartOut
		w.Token(tok.PersonalToken).From(addr).Call("session.start", nil, body{"acting_roles": map[string]string{"PA": "owner"},
			"install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "host_label": "box-d", "client_version": "1.0.0"}).
			WantStatus(w.t, http.StatusCreated).JSON(w.t, &s)
		c := w.Token(s.SessionToken).From(addr)
		c.Handle, c.Kind, c.SessionID = handle, "human", s.Session.ID
		c.CredentialID = w.text("SELECT credential_id FROM session WHERE id = ?", s.Session.ID)
		return c
	}
	ctx := context.Background()
	pid := w.ActorID(handle)
	now := w.Clock.NowMs()
	ws := fmt.Sprintf("[%d,%d]", w.WS("PA"), w.WS("PB"))
	personal, pcid := clock.NewToken("p"), clock.NewID(clock.CredentialPrefix)
	session, scid, sid := clock.NewToken("s"), clock.NewID(clock.CredentialPrefix), clock.NewID(clock.SessionPrefix)
	day := (24 * time.Hour).Milliseconds()
	exec := func(q string, args ...any) {
		w.t.Helper()
		if _, err := w.Store().W.ExecContext(ctx, q, args...); err != nil {
			w.t.Fatalf("%v\n%s", err, q)
		}
	}
	scopes := `["read","write","decide"]`
	exec(`INSERT INTO credential (id, kind, actor_id, label, scopes, workspaces, issued_by, issued_at, expires_at, secret_hash,
		created_at, created_by, updated_at, updated_by)
		VALUES (?, 'personal_token', ?, 'cli', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		pcid, pid, scopes, ws, pid, now, now+365*day, clock.TokenHash(personal), now, pid, now, pid)
	exec(`INSERT INTO credential (id, kind, actor_id, session_id, scopes, workspaces, issued_by, issued_at, expires_at, secret_hash,
		bound_address, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'session_token', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		scid, pid, sid, scopes, ws, pid, now, now+day, clock.TokenHash(session), addr, now, pid, now, pid)
	exec(`INSERT INTO session (id, kind, actor_id, credential_id, started_at, expires_at, address, client, client_version,
		reported_install_id, reported_host_label, created_at, created_by, updated_at, updated_by)
		VALUES (?, 'human_cli', ?, ?, ?, ?, ?, 'cli', 'apitest', ?, 'box-d', ?, ?, ?, ?)`,
		sid, pid, scid, now, now+day, addr, clock.Secret(16), now, pid, now, pid)
	c := w.Token(session).From(addr)
	c.Handle, c.Kind, c.SessionID, c.CredentialID = handle, "human", sid, scid
	return c
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
