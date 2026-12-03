package apitest_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/app"
	"baton/internal/config"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/testenv"
)

// requireWired skips the test while internal/app does not yet declare the
// API's operations: a world needs the app to serve them. New itself fails
// rather than skips, so that a feature's API test never passes vacuously.
func requireWired(t *testing.T) {
	t.Helper()
	cfg := config.Default()
	cfg.Data = t.TempDir()
	cfg.NonDurable = true
	a, err := app.New(context.Background(), cfg, app.Options{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatalf("the app does not start: %v", err)
	}
	n := len(a.Registry.Specs())
	a.Close()
	if n == 0 {
		t.Fatal("internal/app wires no operation: apitest needs the API contract and the HTTP layer")
	}
}

// TestNewBuildsTheWorld checks that New builds its world on each engine:
// PA and PB with the Basic workflow, PA declaring checkout and docs; lead,
// an operator who is admin with role owner of both; agents on two connections
// with their own install ids, tokens and sessions; another human; and that
// every check the world runs holds (plan section 12, P1's acceptance).
func TestNewBuildsTheWorld(t *testing.T) {
	requireWired(t)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ctx := context.Background()
		q := w.Store().R

		for key, labels := range map[string]string{apitest.PA: `["checkout","docs"]`, apitest.PB: `[]`} {
			var cfg string
			if err := q.QueryRowContext(ctx, "SELECT config FROM workspace WHERE id = ?", w.WS(key)).Scan(&cfg); err != nil {
				t.Fatal(err)
			}
			var c struct {
				Workflow struct {
					Initial string `json:"initial"`
				} `json:"workflow"`
				Labels json.RawMessage `json:"labels"`
			}
			if err := json.Unmarshal([]byte(cfg), &c); err != nil {
				t.Fatal(err)
			}
			if c.Workflow.Initial != "backlog" || string(c.Labels) != labels {
				t.Errorf("%s: initial %q, labels %s", key, c.Workflow.Initial, c.Labels)
			}
		}

		lead := w.ActorID(apitest.LeadHandle)
		var operator int64
		if err := q.QueryRowContext(ctx, "SELECT operator FROM actor WHERE id = ?", lead).Scan(&operator); err != nil || operator != 1 {
			t.Errorf("lead is not an operator: %d %v", operator, err)
		}
		for _, key := range []string{apitest.PA, apitest.PB} {
			var access, roles string
			if err := q.QueryRowContext(ctx, "SELECT access, role_labels FROM membership WHERE workspace_id = ? AND actor_id = ?",
				w.WS(key), lead).Scan(&access, &roles); err != nil || access != "admin" || roles != `["owner"]` {
				t.Errorf("lead in %s: %s %s %v", key, access, roles, err)
			}
		}

		a := w.Agent("impl-1", "box-a", "implementer")
		b := w.Agent("impl-1", "box-b", "implementer")
		if a.SessionID == b.SessionID || a.ConnectionID == b.ConnectionID || a.InstallID == b.InstallID || a.Addr == b.Addr {
			t.Errorf("two connections share an id or an address: %+v %+v", a, b)
		}
		if a.Connection().ConnectionID != a.ConnectionID {
			t.Errorf("the connection client's connection %s, the session's %s", a.Connection().ConnectionID, a.ConnectionID)
		}
		var n int
		if err := q.QueryRowContext(ctx, "SELECT COUNT(*) FROM membership WHERE actor_id = ?", w.ActorID("impl-1")).Scan(&n); err != nil || n != 1 {
			t.Errorf("impl-1 holds %d memberships, want 1 (both connections in PA): %v", n, err)
		}
		w.Human("dev-1", apitest.Member, apitest.PA)
		w.Agent("rev-1", "box-c", "reviewer", apitest.OnWorkspaces(apitest.PA, apitest.PB))
		w.Check(t)
	})
}

// TestCallReachesOperation checks that a call goes through the server, the
// identifier and core to the operation: a stub, until its feature package
// binds a handler, answers 500 internal saying so; and that the identifier
// is on the path, refusing a dead or unknown credential first.
func TestCallReachesOperation(t *testing.T) {
	requireWired(t)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		w.AllowInternal()
		lead := w.Lead()
		a := w.Agent("impl-1", "box-a", "implementer")
		for _, c := range []struct {
			who  *apitest.Client
			op   string
			p    apitest.P
			body any
		}{
			{lead, "ticket.create", apitest.P{"ws": "PA"}, map[string]any{"title": "Checkout flow: wrong total"}},
			{a, "ticket.create", apitest.P{"ws": "PA"}, map[string]any{"idempotency_key": "PA:apitest:create", "title": "Receipts: show the gift card that paid"}},
			{a, "ticket.get", apitest.P{"key": "PA-1"}, nil},
			{a.Connection(), "workspace.list", nil, nil},
		} {
			// The operation answered: its stub's 500, or, once its feature
			// binds a handler, anything but a 5xx; never the router's 404
			// or the identifier's 401.
			r := c.who.Call(c.op, c.p, c.body)
			switch {
			case r.Status == http.StatusInternalServerError:
				p := r.WantProblem(t, 500, problem.CodeInternal)
				if !strings.Contains(p.Detail, c.op+" is declared, but its handler is not built yet.") {
					t.Errorf("%s as %s: %s", c.op, c.who.Handle, r.Body)
				}
			case r.Status >= 500, r.Status == http.StatusUnauthorized,
				strings.Contains(string(r.Body), "The API is described at GET /v1/openapi.json."):
				t.Errorf("%s as %s did not reach the operation: %d %s", c.op, c.who.Handle, r.Status, r.Body)
			}
		}

		// A dead or unknown credential is refused before the operation.
		ended := w.Agent("impl-1", "box-b", "implementer")
		if _, err := w.Store().W.ExecContext(context.Background(), "UPDATE session SET ended_at = ?, end_reason = 'ended' WHERE id = ?",
			w.Clock.NowMs(), ended.SessionID); err != nil {
			t.Fatal(err)
		}
		r := ended.Call("ticket.get", apitest.P{"key": "PA-1"}, nil)
		r.WantProblem(t, 401, problem.CodeSessionEnded)
		w.Token("bt_s_UNKNOWN").Call("ticket.get", apitest.P{"key": "PA-1"}, nil).WantProblem(t, 401, problem.CodeUnauthenticated)
	})
}

// TestIdentifierReadsTheCast checks that the world's identifier, auth's,
// resolves each cast credential to the actor an event records, and refuses ended and revoked ones with plan
// section 4's codes.
func TestIdentifierReadsTheCast(t *testing.T) {
	requireWired(t)
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		ctx := context.Background()
		id := w.App.Deps.Identifier
		q := w.Store().R
		host := strings.TrimPrefix(w.URL, "http://")
		web := func(c *apitest.Client) core.CredentialInput {
			return core.CredentialInput{Method: http.MethodGet, Cookie: c.Secret(), Origin: w.URL, Host: host, Addr: netip.MustParseAddr("127.0.0.1")}
		}
		bearer := func(c *apitest.Client) core.CredentialInput {
			return core.CredentialInput{Method: http.MethodGet, Bearer: c.Secret(), Host: host, Addr: netip.MustParseAddr(c.Addr)}
		}

		lead, err := id.Identify(ctx, q, web(w.Lead()))
		if err != nil {
			t.Fatal(err)
		}
		if lead.Handle != apitest.LeadHandle || lead.Kind != core.KindHuman || lead.Cred != core.CredWebSession || !lead.Operator ||
			lead.SessionID != w.Lead().SessionID {
			t.Errorf("lead: %+v", lead)
		}

		a := w.Agent("impl-1", "box-a", "implementer")
		agent, err := id.Identify(ctx, q, bearer(a))
		if err != nil {
			t.Fatal(err)
		}
		if agent.Handle != "impl-1" || agent.Kind != core.KindAgent || agent.Cred != core.CredSessionToken || agent.HostLabel != "box-a" ||
			agent.SessionID != a.SessionID || agent.ConnectionID != a.ConnectionID || agent.Roles[w.WS(apitest.PA)] != "implementer" ||
			agent.Responsible != apitest.LeadHandle {
			t.Errorf("impl-1 on box-a: %+v", agent)
		}
		connection, err := id.Identify(ctx, q, bearer(a.Connection()))
		if err != nil {
			t.Fatal(err)
		}
		if connection.Cred != core.CredConnectionToken || connection.HostLabel != "box-a" || connection.SessionID != "" {
			t.Errorf("box-a's connection token: %+v", connection)
		}

		// Revoking the connection ends its session and its token.
		if _, err := w.Store().W.ExecContext(ctx, "UPDATE connection SET revoked_at = ? WHERE id = ?", w.Clock.NowMs(), a.ConnectionID); err != nil {
			t.Fatal(err)
		}
		if _, err := id.Identify(ctx, q, bearer(a)); problem.CodeOf(err) != problem.CodeSessionEnded {
			t.Errorf("a session on a revoked connection: %v", err)
		}
		if _, err := id.Identify(ctx, q, bearer(a.Connection())); problem.CodeOf(err) != problem.CodeTokenRevoked {
			t.Errorf("a revoked connection's token: %v", err)
		}
		if _, err := id.Identify(ctx, q, core.CredentialInput{Method: http.MethodGet, Bearer: "bt_s_UNKNOWN", Host: host}); problem.CodeOf(err) != problem.CodeUnauthenticated {
			t.Errorf("an unknown token: %v", err)
		}
	})
}
