package httpapi_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// A1: an agent's create without an idempotency key is refused with 422
// idempotency_key_required, naming the field, before anything is stored; a
// human's create needs none.
func TestAgentCreateNeedsKey(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		p := w.create("PA", req{bearer: sessImpl}, "Checkout flow", "").want(t, 422, problem.CodeIdempotencyKeyRequired).problem(t)
		if p.Field != "idempotency_key" || p.Retryable {
			t.Errorf("field %q, retryable %v", p.Field, p.Retryable)
		}
		if n := w.count("SELECT COUNT(*) FROM ticket"); n != 0 {
			t.Fatalf("%d tickets stored", n)
		}
		w.create("PA", req{bearer: sessImpl}, "Checkout flow", "PA:key:1").want(t, 201, "")
		w.create("PA", req{cookie: webLead}, "Checkout flow", "").want(t, 201, "")
		w.create("PA", req{bearer: cliLead}, "Checkout flow", "").want(t, 201, "")
	})
}

// Section 3: an update without expected_version gets 428 version_required,
// and a stale one 409 version_conflict with the current ticket and the
// events since, each naming its actor.
func TestUpdateWithoutVersionIs428(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := ticketKey(t, w.create("PA", req{bearer: sessImpl}, "Checkout flow", "PA:v:1").want(t, 201, ""))
		update := func(body map[string]any) resp {
			return w.do(req{method: http.MethodPatch, path: "/v1/tickets/" + key, bearer: sessImpl, body: body})
		}
		update(map[string]any{"title": "Checkout flow: wrong total"}).want(t, 428, problem.CodeVersionRequired)
		var title string
		if err := w.st.R.QueryRowContext(bg, "SELECT title FROM ticket").Scan(&title); err != nil || title != "Checkout flow" {
			t.Fatalf("after the 428 the title is %q (%v)", title, err)
		}
		update(map[string]any{"title": "Checkout flow: wrong total", "expected_version": 1}).want(t, 200, "")
		p := update(map[string]any{"title": "Checkout flow: stale", "expected_version": 1}).want(t, 409, problem.CodeVersionConflict).problem(t)
		if p.Current == nil || len(p.EventsSince) != 1 || p.EventsSince[0].Actor["host_label"] != "box-a" || !p.EventsSince[0].Yours {
			t.Errorf("current %v, events since %+v", p.Current, p.EventsSince)
		}
	})
}

// Section 3: a keyed replay of a response that showed a secret once
// returns the stored response without it, saying it was withheld and which
// operation issues a new one; the idempotency record never holds it.
func TestReplayWithholdsSecret(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine, withBind(func(r *registry.Registry) {
			core.BindWrite(r, "token.create", core.Write[api.TokenCreateIn, struct{}, api.TokenCreateOut]{
				Apply: func(c *core.Cmd, in *api.TokenCreateIn, _ *struct{}) (*api.TokenCreateOut, error) {
					id := clock.NewID(clock.CredentialPrefix)
					seq, err := c.Emit(core.EventIn{Type: "credential.issued", ObjectType: "credential", ObjectID: id, VersionAfter: 1,
						Payload: map[string]any{"kind": "personal_token", "label": in.Body.Label}})
					if err != nil {
						return nil, err
					}
					return &api.TokenCreateOut{Token: api.TokenView{ID: id, Label: in.Body.Label, Workspaces: in.Body.Workspaces, Scopes: in.Body.Scopes,
						IssuedAt: c.Now}, PersonalToken: clock.NewToken("p"), EventSeq: seq}, nil
				},
			})
		}))
		body := map[string]any{"idempotency_key": "tok:laptop", "label": "laptop CLI", "workspaces": []string{"PA"}, "scopes": []string{"read", "write"}, "expires_in_days": 30}
		first := w.do(req{method: http.MethodPost, path: "/v1/me/tokens", cookie: webLead, body: body}).want(t, 201, "")
		var out api.TokenCreateOut
		first.json(t, &out)
		if !strings.HasPrefix(out.PersonalToken, "bt_p_") {
			t.Fatalf("the first response: %s", first.body)
		}
		again := w.do(req{method: http.MethodPost, path: "/v1/me/tokens", cookie: webLead, body: body}).want(t, 200, "")
		var replay struct {
			api.TokenCreateOut
			Replayed bool     `json:"replayed"`
			Withheld []string `json:"withheld"`
			Fix      string   `json:"fix"`
		}
		again.json(t, &replay)
		if !replay.Replayed || len(replay.Withheld) != 1 || replay.Withheld[0] != "personal_token" || !strings.Contains(replay.Fix, "token.create") {
			t.Errorf("the replay: %s", again.body)
		}
		if bytes.Contains(again.body, []byte("bt_")) || replay.Token.ID != out.Token.ID {
			t.Errorf("the replay shows a secret, or another token: %s", again.body)
		}
		if n := w.containing("bt_", "SELECT response_body FROM idempotency"); n != 0 {
			t.Errorf("%d idempotency records hold a secret", n)
		}
		if n := w.count("SELECT COUNT(*) FROM event WHERE type = 'credential.issued'"); n != 1 {
			t.Errorf("%d tokens issued, want 1", n)
		}
	})
}

// Appendix B, plan section 4: an object outside the caller's scope gets
// exactly the body of an unknown key's 404, over HTTP: a workspace that
// does not exist, then exists with the caller no member of it, and a
// ticket in it.
func TestOutOfScopeIsNotFound(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		calls := []struct {
			name string
			q    req
		}{
			{"ticket.get", req{method: http.MethodGet, path: "/v1/tickets/PC-1", bearer: sessImpl}},
			{"ticket.update", req{method: http.MethodPatch, path: "/v1/tickets/PC-1", bearer: sessImpl, body: map[string]any{"expected_version": 1, "title": "t"}}},
			{"ticket.create", req{method: http.MethodPost, path: "/v1/workspaces/PC/tickets", bearer: sessImpl, body: map[string]any{"title": "t", "idempotency_key": "PC:t:1"}}},
			{"board.get", req{method: http.MethodGet, path: "/v1/workspaces/PC/board", bearer: sessImpl}},
			{"board.get by a web session", req{method: http.MethodGet, path: "/v1/workspaces/PC/board", cookie: webDev}},
		}
		unknown := map[string]resp{}
		for _, c := range calls {
			unknown[c.name] = w.do(c.q).want(t, 404, problem.CodeNotFound)
		}
		cfg := ""
		if err := w.st.R.QueryRowContext(bg, "SELECT config FROM workspace WHERE key = 'PA'").Scan(&cfg); err != nil {
			t.Fatal(err)
		}
		w.exec(`INSERT INTO workspace (id, key, name, config, config_version, next_ticket_no, created_at, created_by, updated_at, updated_by)
			VALUES (3, 'PC', 'Project C', ?, 1, 1, 0, 'system', 0, 'system')`, cfg)
		w.exec(`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
			VALUES (3, ?, 'admin', '["owner"]', 0, 'system', 0, 'system')`, w.ids["lead"])
		w.create("PC", req{cookie: webLead}, "Project C's", "").want(t, 201, "")
		for _, c := range calls {
			got := w.do(c.q).want(t, 404, problem.CodeNotFound)
			if !bytes.Equal(got.body, unknown[c.name].body) || got.header.Get("Content-Type") != unknown[c.name].header.Get("Content-Type") {
				t.Errorf("%s: outside the caller's scope:\n%s\nunknown:\n%s", c.name, got.body, unknown[c.name].body)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM ticket WHERE workspace_id = 3"); n != 1 {
			t.Errorf("PC holds %d tickets, want 1", n)
		}
	})
}
