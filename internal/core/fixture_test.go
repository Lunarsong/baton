package core_test

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/canon"
	"baton/internal/check"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/watermark"
)

var ctx = context.Background()

// The test operations. core has no operation of its own, so these exercise
// the write path: a keyed create, a versioned update, a read of one object
// and of the event stream, an instance write whose reply carries a secret
// shown once, and a write to several streams.

type ticketCreateIn struct {
	WS   string `path:"ws" lint:"identifier"`
	Body ticketCreateBody
}

type ticketCreateBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
	Title          string `json:"title" lint:"text"`
}

type ticketView struct {
	ID      string `json:"id"`
	Key     string `json:"key"`
	Title   string `json:"title"`
	Version int64  `json:"version"`
}

type ticketOut struct {
	Ticket   ticketView `json:"ticket"`
	EventSeq int64      `json:"event_seq"`
}

type ticketUpdateIn struct {
	Key  string `path:"key" lint:"identifier"`
	Body ticketUpdateBody
}

type ticketUpdateBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier"`
	ExpectedVersion *int64 `json:"expected_version,omitempty"`
	Title           string `json:"title" lint:"text"`
}

type ticketGetIn struct {
	Key string `path:"key"`
}

type eventsIn struct {
	WS    string `path:"ws"`
	After int64  `query:"after"`
	Limit int    `query:"limit"`
}

type eventView struct {
	Seq      int64          `json:"seq"`
	Type     string         `json:"type"`
	ObjectID string         `json:"object_id"`
	Actor    map[string]any `json:"actor"`
}

type eventsOut struct {
	Events  []eventView `json:"events"`
	HeadSeq int64       `json:"head_seq"`
}

type tokenIssueIn struct {
	Body tokenIssueBody
}

type tokenIssueBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier"`
	Label          string `json:"label" lint:"text"`
}

type tokenOut struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Token string `json:"token" secret:"true"`
}

type touchIn struct {
	Body touchBody
}

type touchBody struct {
	// Workspaces are keys, locked in whatever order they are given.
	Workspaces []string `json:"workspaces" lint:"identifier"`
	// Unlocked names a workspace to emit to without locking it: a bug.
	Unlocked string `json:"unlocked,omitempty" lint:"identifier"`
}

type touchOut struct {
	Seqs map[string]int64 `json:"seqs"`
}

type ticketRow struct {
	id, key, title string
	ws, version    int64
}

func compact(t *ticketRow) map[string]any {
	return map[string]any{"id": t.id, "key": t.key, "title": t.title, "version": t.version}
}

// declareTestOps declares and binds the test operations.
func declareTestOps(r *registry.Registry) {
	r.Declare(registry.Spec{Name: "test.ticket_create", Method: "POST", Path: "/v1/workspaces/{ws}/test-tickets", Summary: "Create a test ticket",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: registry.Workspace("ws"), Key: registry.KeyAccepted,
		In: ticketCreateIn{}, Out: ticketOut{}, Status: 201, Events: []string{"ticket.created"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeValidationFailed,
			problem.CodeIdempotencyKeyReused}})
	r.Declare(registry.Spec{Name: "test.ticket_update", Method: "PATCH", Path: "/v1/test-tickets/{key}", Summary: "Update a test ticket",
		Creds: registry.WriteCreds, Access: registry.Writer, Scope: registry.Write, Stream: registry.Ticket("key"), Key: registry.KeyAccepted,
		Versioned: true, In: ticketUpdateIn{}, Out: ticketOut{}, Events: []string{"ticket.updated"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound, problem.CodeValidationFailed,
			problem.CodeIdempotencyKeyReused, problem.CodeVersionRequired, problem.CodeVersionConflict, problem.CodeScopeMissing}})
	r.Declare(registry.Spec{Name: "test.ticket_get", Method: "GET", Path: "/v1/test-tickets/{key}", Summary: "Read a test ticket",
		Creds: registry.ReadCreds, Access: registry.Viewer, Scope: registry.Read, Stream: registry.Ticket("key"),
		In: ticketGetIn{}, Out: ticketView{}, Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound}})
	r.Declare(registry.Spec{Name: "test.events", Method: "GET", Path: "/v1/workspaces/{ws}/test-events", Summary: "Read a test event page",
		Creds: registry.ReadCreds, Access: registry.Viewer, Scope: registry.Read, Stream: registry.Workspace("ws"),
		In: eventsIn{}, Out: eventsOut{}, Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound}})
	r.Declare(registry.Spec{Name: "test.token_issue", Method: "POST", Path: "/v1/test-tokens", Summary: "Issue a test token, shown once",
		Creds: registry.Web, Access: registry.Self, Scope: registry.NoScope, Stream: registry.Instance, Key: registry.KeyAccepted,
		In: tokenIssueIn{}, Out: tokenOut{}, Status: 201, Events: []string{"credential.issued"}, Reissue: "test.token_issue",
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeIdempotencyKeyReused}})
	r.Declare(registry.Spec{Name: "test.touch", Method: "POST", Path: "/v1/test-touch", Summary: "Write to the instance and several workspaces",
		Creds: registry.Web, Access: registry.Operator, Scope: registry.NoScope, Stream: registry.Instance, Key: registry.KeyNone,
		In: touchIn{}, Out: touchOut{}, Events: []string{"test.touched"},
		Errors: []string{problem.CodeUnauthenticated, problem.CodeSessionEnded, problem.CodeNotFound}})

	declareTestOps2b(r)
	declareTestOpsFollowup(r)
	declareTestOps2c(r)
	declareTestOps4(r)
	declareTestOps3(r)

	core.BindWrite(r, "test.ticket_create", core.Write[ticketCreateIn, struct{}, ticketOut]{
		Apply: func(c *core.Cmd, in *ticketCreateIn, _ *struct{}) (*ticketOut, error) {
			// The number is the workspace's highest plus one, read without
			// a row lock of its own: only the lock statement keeps two
			// creates from taking the same number (guard lock).
			var n int64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COALESCE(MAX(number), 0) + 1 FROM ticket WHERE workspace_id = ?", c.WS).Scan(&n); err != nil {
				return nil, err
			}
			id, key := clock.NewID(clock.TicketPrefix), c.WSKey+"-"+strconv.FormatInt(n, 10)
			seq, err := c.Emit(core.EventIn{Type: "ticket.created", ObjectType: "ticket", ObjectID: id, VersionAfter: 1,
				TicketIDs: []string{id}, Payload: map[string]any{"key": key, "title": in.Body.Title}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority,
				state_entered_at, updated_seq, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, 'task', ?, 'backlog', 'normal', ?, ?, ?, ?, ?, ?)`,
				id, c.WS, n, in.Body.Title, c.Now, seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			return &ticketOut{Ticket: ticketView{ID: id, Key: key, Title: in.Body.Title, Version: 1}, EventSeq: seq}, nil
		},
	})
	core.BindWrite(r, "test.ticket_update", core.Write[ticketUpdateIn, ticketRow, ticketOut]{
		Load: func(c *core.Cmd, in *ticketUpdateIn) (*ticketRow, error) {
			t, err := loadTicket(c.Ctx, c.Q, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget("ticket", t.id)
			return t, nil
		},
		Version: func(c *core.Cmd, in *ticketUpdateIn, t *ticketRow) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.version, compact(t))
		},
		Apply: func(c *core.Cmd, in *ticketUpdateIn, t *ticketRow) (*ticketOut, error) {
			if in.Body.Title == unknownOutcomeTitle && unknownOutcome.Load() {
				// A COMMIT that failed, as a test arms it where the engine
				// cannot be made to fail one (TestBatchItemOutcomeUnknown).
				return nil, problem.OutcomeUnknown("test.ticket_update", in.Body.IdempotencyKey != "")
			}
			seq, err := c.Emit(core.EventIn{Type: "ticket.updated", ObjectType: "ticket", ObjectID: t.id, VersionAfter: t.version + 1,
				TicketIDs: []string{t.id}, Payload: map[string]any{"key": t.key, "title": in.Body.Title}})
			if err != nil {
				return nil, err
			}
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE ticket SET title = ?, version = version + 1, updated_seq = ?, updated_at = ?, updated_by = ?
				WHERE id = ? AND version = ?`, in.Body.Title, seq, c.Now, c.Actor.ID, t.id, t.version)
			if err != nil {
				return nil, err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return nil, fmt.Errorf("ticket %s changed under the lock", t.key)
			}
			return &ticketOut{Ticket: ticketView{ID: t.id, Key: t.key, Title: in.Body.Title, Version: t.version + 1}, EventSeq: seq}, nil
		},
	})
	core.BindRead(r, "test.ticket_get", func(ctx context.Context, c *core.ReadCmd, in *ticketGetIn) (*ticketView, error) {
		var out *ticketView
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			t, err := loadTicket(ctx, q, in.Key)
			if err != nil {
				return err
			}
			out = &ticketView{ID: t.id, Key: t.key, Title: t.title, Version: t.version}
			return nil
		})
		return out, err
	})
	core.BindRead(r, "test.events", func(ctx context.Context, c *core.ReadCmd, in *eventsIn) (*eventsOut, error) {
		limit := in.Limit
		if limit <= 0 {
			limit = 50
		}
		out := &eventsOut{Events: []eventView{}}
		err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
			rows, err := q.QueryContext(ctx, "SELECT seq, type, object_id, actor FROM event WHERE workspace_id = ? AND seq > ? ORDER BY seq LIMIT ?",
				c.WS, in.After, limit)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var e eventView
				var actor string
				if err := rows.Scan(&e.Seq, &e.Type, &e.ObjectID, &actor); err != nil {
					return err
				}
				if err := json.Unmarshal([]byte(actor), &e.Actor); err != nil {
					return err
				}
				out.Events = append(out.Events, e)
			}
			if err := rows.Err(); err != nil {
				return err
			}
			out.HeadSeq, _, err = store.StreamHead(ctx, q, c.WS)
			return err
		})
		return out, err
	})
	core.BindWrite(r, "test.token_issue", core.Write[tokenIssueIn, struct{}, tokenOut]{
		Apply: func(c *core.Cmd, in *tokenIssueIn, _ *struct{}) (*tokenOut, error) {
			id, tok := clock.NewID(clock.CredentialPrefix), clock.NewToken("p")
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO credential (id, kind, actor_id, label, issued_by, issued_at, secret_hash,
				created_at, created_by, updated_at, updated_by) VALUES (?, 'personal_token', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, c.Actor.ID, in.Body.Label, c.Actor.ID, c.Now, clock.TokenHash(tok), c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			if _, err := c.Emit(core.EventIn{Type: "credential.issued", ObjectType: "credential", ObjectID: id, VersionAfter: 1,
				Payload: map[string]any{"kind": "personal_token", "label": in.Body.Label}}); err != nil {
				return nil, err
			}
			return &tokenOut{ID: id, Label: in.Body.Label, Token: tok}, nil
		},
	})
	core.BindWrite(r, "test.touch", core.Write[touchIn, []int64, touchOut]{
		Load: func(c *core.Cmd, in *touchIn) (*[]int64, error) {
			var ids []int64
			for _, k := range in.Body.Workspaces {
				id, err := core.WorkspaceID(c.Ctx, c.Q, k)
				if err != nil {
					return nil, problem.NotFound("Workspace " + k)
				}
				ids = append(ids, id)
			}
			if err := c.LockWorkspaces(ids); err != nil {
				return nil, err
			}
			return &ids, nil
		},
		Apply: func(c *core.Cmd, in *touchIn, ids *[]int64) (*touchOut, error) {
			out := &touchOut{Seqs: map[string]int64{}}
			seq, err := c.Emit(core.EventIn{Type: "test.touched", ObjectType: "instance", ObjectID: "instance"})
			if err != nil {
				return nil, err
			}
			out.Seqs["instance"] = seq
			for i, id := range *ids {
				seq, err := c.Emit(core.EventIn{Stream: id, Type: "test.touched", ObjectType: "workspace", ObjectID: in.Body.Workspaces[i]})
				if err != nil {
					return nil, err
				}
				out.Seqs[in.Body.Workspaces[i]] = seq
			}
			if in.Body.Unlocked != "" {
				id, err := core.WorkspaceID(c.Ctx, c.Q, in.Body.Unlocked)
				if err != nil {
					return nil, err
				}
				if _, err := c.Emit(core.EventIn{Stream: id, Type: "test.touched", ObjectType: "workspace", ObjectID: in.Body.Unlocked}); err != nil {
					return nil, err
				}
			}
			return out, nil
		},
	})
}

func loadTicket(ctx context.Context, q store.Queryer, key string) (*ticketRow, error) {
	ws, n, ok := core.SplitTicketKey(key)
	if !ok {
		return nil, problem.NotFound("Ticket " + key)
	}
	t := &ticketRow{key: key}
	err := q.QueryRowContext(ctx, `SELECT t.id, t.workspace_id, t.title, t.version FROM ticket t JOIN workspace w ON w.id = t.workspace_id
		WHERE w.key = ? AND t.number = ?`, ws, n).Scan(&t.id, &t.ws, &t.title, &t.version)
	if store.IsNoRows(err) {
		return nil, problem.NotFound("Ticket " + key)
	}
	return t, err
}

// fakeID identifies bearer tokens by the credential rows the fixture inserts,
// and rechecks them under the lock, as the auth package will: a revoked
// credential is refused with 401 session_ended.
type fakeID struct{}

func (fakeID) Identify(ctx context.Context, q store.Queryer, in core.CredentialInput) (*core.Actor, error) {
	if in.Bearer == "" {
		return nil, problem.Unauthenticated("")
	}
	var a core.Actor
	var kind string
	var revoked *int64
	var roles, scopes, workspaces string
	err := q.QueryRowContext(ctx, `SELECT c.id, c.kind, c.session_id, c.revoked_at, p.id, p.handle, p.kind, p.operator, s.acting_roles,
		COALESCE(s.connection_id, ''), COALESCE(m.host_label, ''), c.scopes, c.workspaces
		FROM credential c JOIN actor p ON p.id = c.actor_id JOIN session s ON s.id = c.session_id
		LEFT JOIN connection m ON m.id = s.connection_id WHERE c.secret_hash = ?`,
		clock.TokenHash(in.Bearer)).Scan(&a.CredentialID, &kind, &a.SessionID, &revoked, &a.ID, &a.Handle, &a.Kind, &a.Operator,
		&roles, &a.ConnectionID, &a.HostLabel, &scopes, &workspaces)
	if store.IsNoRows(err) {
		return nil, problem.Unauthenticated("")
	}
	if err != nil {
		return nil, err
	}
	if revoked != nil {
		return nil, problem.SessionEnded(a.SessionID, "revoked")
	}
	a.Cred = core.CredSessionToken
	if kind == "web_session" {
		a.Cred = core.CredWebSession
	}
	// A token the fixture gave scopes or workspaces carries them (the
	// slice 2b tests); an empty list means no limit, as the fixture's
	// other tokens have.
	if scopes != "[]" {
		if err := json.Unmarshal([]byte(scopes), &a.Scopes); err != nil {
			return nil, err
		}
	}
	if workspaces != "[]" {
		if err := json.Unmarshal([]byte(workspaces), &a.Workspaces); err != nil {
			return nil, err
		}
	}
	var byWS map[string]string
	if err := json.Unmarshal([]byte(roles), &byWS); err != nil {
		return nil, err
	}
	a.Roles = map[int64]string{}
	for ws, r := range byWS {
		id, _ := strconv.ParseInt(ws, 10, 64)
		a.Roles[id] = r
	}
	return &a, nil
}

func (fakeID) Recheck(ctx context.Context, c *core.Cmd) error {
	var revoked *int64
	if err := c.Q.QueryRowContext(ctx, "SELECT revoked_at FROM credential WHERE id = ?", c.Actor.CredentialID).Scan(&revoked); err != nil {
		return err
	}
	if revoked != nil {
		return problem.SessionEnded(c.Actor.SessionID, "revoked")
	}
	return nil
}

// fx is one test's engine on a fresh database, with two workspaces (PA = 1,
// PB = 2), a fake clock, and hooks the test may set before it starts work.
type fx struct {
	t     *testing.T
	eng   store.Engine
	st    *store.Store
	e     *core.Engine
	clock *clock.Fake
	hooks *core.Hooks
	n     atomic.Int64
	// setup is a session token of impl-0 for set-up writes.
	setup string

	skipFinalCheck bool // the test broke the chain on purpose
	allowInternal  int64
}

func newFx(t *testing.T, eng store.Engine, mut ...func(*core.Config)) *fx {
	t.Helper()
	f := &fx{t: t, eng: eng, clock: clock.NewFake(clock.TestEpoch), hooks: &core.Hooks{}}
	f.st = testenv.Open(t, eng)
	reg := registry.New()
	declareTestOps(reg)
	f.must(reg.Validate())
	cfg := core.Config{Clock: f.clock, Hooks: f.hooks, LockTimeout: 5 * time.Second}
	for _, m := range mut {
		m(&cfg)
	}
	e, err := core.New(ctx, f.st, reg, watermark.New(), fakeID{}, nil, cfg)
	f.must(err)
	f.e = e
	t.Cleanup(func() {
		if !f.skipFinalCheck {
			f.checkAll()
		}
		internal, early, msgs := e.Stats.Failures()
		if internal > f.allowInternal {
			t.Errorf("%d internal errors (not refusals), first: %v", internal, msgs[:min(3, len(msgs))])
		}
		if early != 0 {
			t.Errorf("%d busy refusals before the lock budget ran out: %v", early, msgs)
		}
	})
	now := clock.TestEpoch
	for i, k := range []string{"PA", "PB"} {
		_, err := f.st.W.ExecContext(ctx, `INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, '{}', ?, 'system', ?, 'system')`, i+1, k, "Project "+k[1:], now, now)
		f.must(err)
	}
	f.actor("p_lead", "lead", "human", true)
	for _, h := range []string{"impl-0", "impl-1", "impl-2"} {
		f.actor("p_"+h, h, "agent", false)
	}
	f.setup = f.token("impl-0")
	f.must(e.LoadHeads(ctx))
	return f
}

func (f *fx) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) exec(q string, args ...any) {
	f.t.Helper()
	_, err := f.st.W.ExecContext(ctx, q, args...)
	f.must(err)
}

// actor adds an actor and makes it a member of both workspaces.
func (f *fx) actor(id, handle, kind string, operator bool) {
	op := 0
	if operator {
		op = 1
	}
	now := clock.TestEpoch
	f.exec(`INSERT INTO actor (id, kind, handle, operator, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, id, kind, handle, op, now, now)
	access, labels := "agent", `["implementer"]`
	if kind == "human" {
		access, labels = "admin", `["owner"]`
	}
	for _, ws := range []int{1, 2} {
		f.exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, 'system', ?, 'system')`, ws, id, access, labels, now, now)
	}
}

// token starts a session for handle and returns its token: a web session
// for a human, an agent session acting as implementer in both workspaces
// for an agent, on a connection of its own.
func (f *fx) token(handle string) string {
	f.t.Helper()
	pid := "p_" + handle
	var kind string
	f.must(f.st.R.QueryRowContext(ctx, "SELECT kind FROM actor WHERE id = ?", pid).Scan(&kind))
	now := clock.TestEpoch
	cred, sess, tok := clock.NewID(clock.CredentialPrefix), clock.NewID(clock.SessionPrefix), clock.NewToken("s")
	credKind, sessKind, roles, connection := "session_token", "agent_run", `{"1":"implementer","2":"implementer"}`, any(nil)
	if kind == "human" {
		credKind, sessKind, roles = "web_session", "web", `{}`
	} else {
		m := clock.NewID(clock.ConnectionPrefix)
		f.exec(`INSERT INTO connection (id, agent_id, install_id, host_label, responsible_human, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, 'p_lead', ?, 'system', ?, 'system')`, m, pid, clock.Secret(16), "box-"+m[len(m)-4:], now, now)
		connection = m
	}
	f.exec(`INSERT INTO credential (id, kind, actor_id, connection_id, session_id, issued_by, issued_at, secret_hash, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, 'system', ?, ?, ?, 'system', ?, 'system')`, cred, credKind, pid, connection, sess, now, clock.TokenHash(tok), now, now)
	f.exec(`INSERT INTO session (id, kind, actor_id, connection_id, credential_id, acting_roles, started_at, expires_at, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'system', ?, 'system')`, sess, sessKind, pid, connection, cred, roles, now, now+86400000, now, now)
	return tok
}

// revoke revokes the credential behind a token.
func (f *fx) revoke(tok string) {
	f.t.Helper()
	f.exec("UPDATE credential SET revoked_at = ?, revoked_by = 'system' WHERE secret_hash = ?", clock.TestEpoch, clock.TokenHash(tok))
}

func bearer(tok string) core.CredentialInput {
	return core.CredentialInput{Method: "POST", Bearer: tok}
}

func (f *fx) create(tok, ws, title, key string) (*core.Reply, error) {
	return f.e.Execute(ctx, "test.ticket_create", bearer(tok), &ticketCreateIn{WS: ws, Body: ticketCreateBody{IdempotencyKey: key, Title: title}})
}

func (f *fx) update(tok, key string, version int64, title, idem string) (*core.Reply, error) {
	return f.e.Execute(ctx, "test.ticket_update", bearer(tok), &ticketUpdateIn{Key: key, Body: ticketUpdateBody{ExpectedVersion: &version, Title: title, IdempotencyKey: idem}})
}

func (f *fx) events(tok, ws string, after int64) (*eventsOut, error) {
	r, err := f.e.Execute(ctx, "test.events", core.CredentialInput{Method: "GET", Bearer: tok}, &eventsIn{WS: ws, After: after, Limit: 500})
	if err != nil {
		return nil, err
	}
	return r.Value.(*eventsOut), nil
}

// ticket creates a ticket in PA through the set-up session and returns its
// key.
func (f *fx) ticket() string { return f.ticketIn("PA") }

// ticketIn sends the create again while it answers busy, which changes
// nothing: a test with a short write time-out on a loaded host must not fail
// in its set-up.
func (f *fx) ticketIn(ws string) string {
	f.t.Helper()
	idem := fmt.Sprintf("setup:%d", f.n.Add(1))
	r, err := f.create(f.setup, ws, "a ticket", idem)
	for i := 0; i < 20 && err != nil && code(err) == "busy"; i++ {
		time.Sleep(50 * time.Millisecond)
		r, err = f.create(f.setup, ws, "a ticket", idem)
	}
	f.must(err)
	return r.Value.(*ticketOut).Ticket.Key
}

func (f *fx) version(key string) int64 {
	f.t.Helper()
	t, err := loadTicket(ctx, f.st.R, key)
	f.must(err)
	return t.version
}

// code returns a refusal's code, "" for success, or "internal: ..." for any
// other error.
func code(err error) string {
	if err == nil {
		return ""
	}
	if p := problem.As(err); p != nil {
		return p.Code
	}
	return "internal: " + err.Error()
}

func (f *fx) wantCode(err error, want string) *problem.Problem {
	f.t.Helper()
	if got := code(err); got != want {
		f.t.Fatalf("got %q, want %q (%v)", got, want, err)
	}
	return problem.As(err)
}

// count runs a COUNT(*) query on the reader.
func (f *fx) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	f.must(f.st.R.QueryRowContext(ctx, query, args...).Scan(&n))
	return n
}

// containing runs a query for one text column on the reader and counts the
// rows that hold s, compared in Go: exact and case-sensitive on both
// engines. In SQL LIKE, "_" matches any one character and SQLite's LIKE
// ignores case, so '%bt_%' also matches an id holding "BT".
func (f *fx) containing(s, query string, args ...any) int {
	f.t.Helper()
	rows, err := f.st.R.QueryContext(ctx, query, args...)
	f.must(err)
	defer rows.Close()
	n := 0
	for rows.Next() {
		var v string
		f.must(rows.Scan(&v))
		if strings.Contains(v, s) {
			n++
		}
	}
	f.must(rows.Err())
	return n
}

// checkAll verifies every chain and the foundation's invariants, and that
// the test tickets agree with their events.
func (f *fx) checkAll() {
	f.t.Helper()
	checks := append(check.Foundation(),
		check.CountZero("a test ticket without its ticket.created", "tickets",
			`SELECT COUNT(*) FROM ticket t WHERE NOT EXISTS (SELECT 1 FROM event e WHERE e.workspace_id = t.workspace_id
			 AND e.type = 'ticket.created' AND e.object_id = t.id)`),
		check.CountZero("a ticket.created without its ticket", "tickets",
			`SELECT COUNT(*) FROM event e WHERE e.type = 'ticket.created' AND NOT EXISTS (SELECT 1 FROM ticket t WHERE t.id = e.object_id)`),
		check.CountZero("a ticket whose version is not 1 plus its updates", "tickets",
			`SELECT COUNT(*) FROM ticket t WHERE t.version <> 1 + (SELECT COUNT(*) FROM event e WHERE e.workspace_id = t.workspace_id
			 AND e.type = 'ticket.updated' AND e.object_id = t.id)`),
		check.CountZero("a ticket whose updated_seq is not its last event's", "tickets",
			`SELECT COUNT(*) FROM ticket t WHERE t.updated_seq <> (SELECT MAX(e.seq) FROM event e WHERE e.workspace_id = t.workspace_id
			 AND e.object_id = t.id)`),
	)
	if err := check.Run(ctx, f.st.R, checks); err != nil {
		f.t.Errorf("invariants: %v", err)
	}
}

// holdAt pauses the first command named op at a hook until release is closed.
func holdAt(hook *func(string), op string) (held, release chan struct{}) {
	held, release = make(chan struct{}), make(chan struct{})
	var armed atomic.Bool
	armed.Store(true)
	*hook = func(o string) {
		if o == op && armed.CompareAndSwap(true, false) {
			close(held)
			<-release
		}
	}
	return held, release
}

// sleepAt makes the first command named op sleep d at a hook.
func sleepAt(hook *func(string), op string, d time.Duration) {
	var armed atomic.Bool
	armed.Store(true)
	*hook = func(o string) {
		if o == op && armed.CompareAndSwap(true, false) {
			time.Sleep(d)
		}
	}
}

// barrier releases n goroutines together.
type barrier struct {
	n    int
	mu   sync.Mutex
	in   int
	open chan struct{}
}

func newBarrier(n int) *barrier { return &barrier{n: n, open: make(chan struct{})} }

// wait blocks until n callers arrived, or fails after d.
func (b *barrier) wait(d time.Duration) bool {
	b.mu.Lock()
	b.in++
	if b.in == b.n {
		close(b.open)
	}
	b.mu.Unlock()
	select {
	case <-b.open:
		return true
	case <-time.After(d):
		return false
	}
}

// parallel runs fns at once and returns their errors in order.
func parallel(fns ...func() error) []error {
	errs := make([]error, len(fns))
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func codes(errs []error) string {
	var out []string
	for _, e := range errs {
		c := code(e)
		if c == "" {
			c = "ok"
		}
		out = append(out, c)
	}
	return strings.Join(out, ",")
}

// sameResult reports whether two JSON responses are the same result, apart
// from the "replayed" flag a replay adds.
func sameResult(a, b []byte) bool {
	ma, errA := canon.Decode(a)
	mb, errB := canon.Decode(b)
	if errA != nil || errB != nil {
		return false
	}
	for _, m := range []any{ma, mb} {
		if o, ok := m.(map[string]any); ok {
			delete(o, "replayed")
		}
	}
	return reflect.DeepEqual(ma, mb)
}

// replayed reports whether a JSON response carries "replayed": true.
func replayed(b []byte) bool {
	var m map[string]any
	return json.Unmarshal(b, &m) == nil && m["replayed"] == true
}

// problemOf returns err as a problem, failing the test when it is not one.
func problemOf(t *testing.T, err error) *problem.Problem {
	t.Helper()
	p := problem.As(err)
	if p == nil {
		t.Fatalf("not a refusal: %v", err)
	}
	return p
}
