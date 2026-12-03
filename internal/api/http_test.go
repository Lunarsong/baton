package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pb33f/libopenapi"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/httpapi"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
	"baton/internal/watermark"
)

// The committed description, relative to this package's directory.
var committed = filepath.Join("..", "..", "api", "openapi.json")

// leadID is the fake caller's actor: an operator, and admin with role
// owner of PA (served inserts both rows).
const leadID = "p_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"

// lead is the fake identifier: every credential is lead's, of the kind its
// bearer token names (callAs picks one the operation accepts), so that each
// call passes stages 1 to 3 and reaches its operation's stub.
type lead struct{}

func (lead) Identify(_ context.Context, _ store.Queryer, c core.CredentialInput) (*core.Actor, error) {
	kind := core.KindHuman
	if c.Bearer == "agent:"+core.CredSessionToken || c.Bearer == core.CredConnectionToken {
		kind = core.KindAgent
	}
	cred := strings.TrimPrefix(c.Bearer, "agent:")
	a := &core.Actor{ID: leadID, Handle: "lead", Kind: kind, Cred: cred, Operator: true}
	if kind == core.KindAgent && cred == core.CredSessionToken {
		// An agent session acts in a role it holds in PA, as every agent
		// session's write in a workspace must (fyi.read).
		a.Roles = map[int64]string{1: "owner"}
	}
	return a, nil
}

func (lead) Recheck(context.Context, *core.Cmd) error { return nil }

// credentialFor returns the bearer token that makes lead's credential one
// the operation accepts, preferring a web session; "" for an operation
// that takes none (auth.login).
func credentialFor(s *registry.Spec) string {
	for _, k := range []struct {
		kind  registry.Cred
		token string
	}{
		{registry.Web, core.CredWebSession}, {registry.CLISession, core.CredSessionToken},
		{registry.AgentSession, "agent:" + core.CredSessionToken}, {registry.Connection, core.CredConnectionToken},
		{registry.Personal, core.CredPersonalToken}, {registry.Link, core.CredSetupLink}, {registry.Code, core.CredEnrolmentCode},
		{registry.Request, core.CredEnrolmentRequest},
	} {
		if s.Creds.Has(k.kind) {
			return k.token
		}
	}
	return ""
}

func declared(t *testing.T) *registry.Registry {
	t.Helper()
	r := registry.New()
	api.Register(r)
	return r
}

// served starts the API on a fresh database with a stub bound to every
// operation (answer decides each call, as in httpapi.BindStubs) and the
// workspace PA, whose key the examples use.
func served(t *testing.T, engine store.Engine, answer func(*registry.Spec) error) (*httptest.Server, *registry.Registry) {
	t.Helper()
	st := testenv.Open(t, engine, func(o *store.Options) { o.NonDurable = true })
	r := declared(t)
	if err := httpapi.BindStubs(r, answer); err != nil {
		t.Fatal(err)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("the registry with every stub bound: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO workspace (id, key, name, config, created_at, created_by, updated_at, updated_by)
		 VALUES (1, 'PA', 'Project A', '{}', 0, 'test', 0, 'test')`,
		`INSERT INTO actor (id, kind, handle, operator, created_at, created_by, updated_at, updated_by)
		 VALUES ('` + leadID + `', 'human', 'lead', 1, 0, 'test', 0, 'test')`,
		`INSERT INTO membership (workspace_id, actor_id, access, role_labels, created_at, created_by, updated_at, updated_by)
		 VALUES (1, '` + leadID + `', 'admin', '["owner"]', 0, 'test', 0, 'test')`,
	} {
		if _, err := st.W.ExecContext(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	hub := watermark.New()
	eng, err := core.New(context.Background(), st, r, hub, lead{}, nil, core.Config{})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(deps.Deps{Store: st, Core: eng, Watermark: hub}, r))
	t.Cleanup(srv.Close)
	return srv, r
}

// call sends one operation's example request.
func call(t *testing.T, srv *httptest.Server, s *registry.Spec) *http.Response {
	t.Helper()
	params, body := apitest.Example(s)
	path := s.Path
	for k, v := range params {
		path = strings.ReplaceAll(path, "{"+k+"}", v)
	}
	var rd io.Reader
	contentType := "application/json"
	switch {
	case s.Raw == registry.RawMultipart:
		var form []byte
		_, form, contentType = apitest.ExampleForm(s)
		rd = bytes.NewReader(form)
	case body != nil:
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(s.Method, srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if rd != nil {
		req.Header.Set("Content-Type", contentType)
	}
	// A credential the operation accepts, so that stages 1 to 3 pass (the
	// fake identifier makes any token lead's), except for an operation that
	// takes none (auth.login), which instead must come from the server's own
	// origin: the browser's same-origin marker passes that check.
	if tok := credentialFor(s); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func readAll(t *testing.T, res *http.Response) string {
	t.Helper()
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestNoSchemaLinkInResponses calls every operation, with a stub that
// succeeds bound to each, and checks that no response carries Huma's
// $schema link, in its body or as a Link header; nor does a refusal Huma
// makes itself, nor the description (plan section 2: CreateHooks = nil).
func TestNoSchemaLinkInResponses(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		srv, r := served(t, engine, func(*registry.Spec) error { return nil })
		for _, s := range r.Specs() {
			res := call(t, srv, s)
			if _, stream := s.In.(api.EventStreamIn); stream {
				// The stream never ends: its headers are checked, and its
				// body is closed unread.
				res.Body.Close()
				if ct := res.Header.Get("Content-Type"); res.StatusCode != http.StatusOK || ct != "text/event-stream" || res.Header.Get("Link") != "" {
					t.Errorf("%s: %d, Content-Type %q, Link %q; want 200 text/event-stream with no Link", s.Name, res.StatusCode, ct, res.Header.Get("Link"))
				}
				continue
			}
			body := readAll(t, res)
			if res.StatusCode != s.SuccessStatus() {
				t.Errorf("%s: %d %s, want %d from its stub", s.Name, res.StatusCode, body, s.SuccessStatus())
				continue
			}
			// A file answer's type is its file's: an empty one is
			// application/octet-stream.
			want := "application/json"
			if s.Raw == registry.RawFile {
				want = "application/octet-stream"
			}
			if ct := res.Header.Get("Content-Type"); ct != want {
				t.Errorf("%s: Content-Type %q, want %q", s.Name, ct, want)
			}
			if strings.Contains(body, "$schema") || res.Header.Get("Link") != "" {
				t.Errorf("%s: a $schema link in %s (Link: %q)", s.Name, body, res.Header.Get("Link"))
			}
		}
		// A body Huma refuses itself, before any handler.
		res, err := srv.Client().Post(srv.URL+"/v1/workspaces/PA/tickets", "application/json", strings.NewReader(`{"title":5,"bogus":true}`))
		if err != nil {
			t.Fatal(err)
		}
		body := readAll(t, res)
		if res.StatusCode < 400 || res.StatusCode >= 500 || strings.Contains(body, "$schema") || res.Header.Get("Link") != "" {
			t.Errorf("a malformed body: %d %s (Link: %q)", res.StatusCode, body, res.Header.Get("Link"))
		}
		res, err = srv.Client().Get(srv.URL + "/v1/openapi.json")
		if err != nil {
			t.Fatal(err)
		}
		if doc := readAll(t, res); res.StatusCode != 200 || strings.Contains(doc, "$schema") {
			t.Errorf("GET /v1/openapi.json: %d, $schema present: %v", res.StatusCode, strings.Contains(doc, "$schema"))
		}
	})
}

// TestStubsReachedAndNotBuilt checks that a call reaches its operation's
// stub through the whole stack, and that the default stub refuses with 500
// internal, saying the handler is not built yet.
func TestStubsReachedAndNotBuilt(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		srv, r := served(t, engine, nil)
		for _, name := range []string{"ticket.create", "ticket.get", "session.start", "auth.login"} {
			s, _ := r.Spec(name)
			res := call(t, srv, s)
			body := readAll(t, res)
			if res.StatusCode != 500 || !strings.Contains(body, `"code":"internal"`) || !strings.Contains(body, name+" is declared, but its handler is not built yet.") {
				t.Errorf("%s: %d %s", name, res.StatusCode, body)
			}
			if ct := res.Header.Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("%s: Content-Type %q", name, ct)
			}
		}
	})
}

// TestNoDocsRoute checks that Huma serves no documentation page, which
// would load remote scripts, and no schema files. Under /v1/, any path no
// operation serves, and an operation's path with another method, gets the
// 404 of plan section 2's status table. Outside /v1/ every path is the
// UI's (plan section 2: index.html, or the "not built" page here), so
// /docs and /schemas/... answer the UI's HTML, never Huma's page or a
// schema.
func TestNoDocsRoute(t *testing.T) {
	r := declared(t)
	srv := httptest.NewServer(httpapi.New(deps.Deps{}, r))
	defer srv.Close()
	for _, path := range []string{"/v1/docs", "/v1/schemas/ProblemDocument.json", "/v1/nothing"} {
		res, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body := readAll(t, res)
		if res.StatusCode != 404 || !strings.Contains(body, `"code":"not_found"`) || !strings.Contains(body, "GET /v1/openapi.json") {
			t.Errorf("GET %s: %d %.120s", path, res.StatusCode, body)
		}
	}
	for _, path := range []string{"/docs", "/schemas/ProblemDocument.json"} {
		res, err := srv.Client().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body := readAll(t, res)
		lower := strings.ToLower(body)
		if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
			strings.Contains(lower, "stoplight") || strings.Contains(lower, "<script") || strings.Contains(body, "$schema") {
			t.Errorf("GET %s: %d %s %.120s, want the UI's page", path, res.StatusCode, res.Header.Get("Content-Type"), body)
		}
	}
	res, err := srv.Client().Get(srv.URL + "/v1/setup")
	if err != nil {
		t.Fatal(err)
	}
	if body := readAll(t, res); res.StatusCode != 404 || !strings.Contains(body, `"code":"not_found"`) {
		t.Errorf("GET /v1/setup (a POST route): %d %s", res.StatusCode, body)
	}
}

// TestServedDescriptionIsOpenAPI checks that the server serves exactly
// httpapi.OpenAPI's bytes at GET /v1/openapi.json.
func TestServedDescriptionIsOpenAPI(t *testing.T) {
	r := declared(t)
	want, err := httpapi.OpenAPI(r)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(httpapi.New(deps.Deps{}, declared(t)))
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL + "/v1/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, res); got != string(want) {
		t.Errorf("served %d bytes, httpapi.OpenAPI %d", len(got), len(want))
	}
}

// TestEveryOperationMounted checks that internal/httpapi mounts every
// operation with its declared types, and no other: the routed ones and
// those only the server's jobs run, whose mounts bind their stubs.
func TestEveryOperationMounted(t *testing.T) {
	r := declared(t)
	api.RegisterSystem(r)
	if err := httpapi.CheckMounts(r); err != nil {
		t.Fatal(err)
	}
}

// indented is the committed form of a description: two-space indents and a
// final newline.
func indented(t *testing.T, doc []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := json.Indent(&b, doc, "", "  "); err != nil {
		t.Fatal(err)
	}
	b.WriteByte('\n')
	return b.Bytes()
}

// TestOpenAPIMatchesCommit checks that api/openapi.json is the registry's
// description; scripts/gen-api.sh regenerates it.
func TestOpenAPIMatchesCommit(t *testing.T) {
	doc, err := httpapi.OpenAPI(declared(t))
	if err != nil {
		t.Fatal(err)
	}
	have, err := os.ReadFile(committed)
	if err != nil {
		t.Fatalf("%v: run scripts/gen-api.sh", err)
	}
	if !bytes.Equal(indented(t, doc), have) {
		t.Fatalf("api/openapi.json differs from the registry's description: run scripts/gen-api.sh and commit it")
	}
}

// TestOpenAPIIsValid31 parses the description with an OpenAPI parser and
// builds its 3.1 model, which resolves every reference (plan section 12,
// P1's acceptance).
func TestOpenAPIIsValid31(t *testing.T) {
	doc, err := httpapi.OpenAPI(declared(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"generated": doc, "committed": readCommitted(t)} {
		d, err := libopenapi.NewDocument(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if v := d.GetSpecInfo().Version; v != "3.1.0" {
			t.Errorf("%s: OpenAPI %q, want 3.1.0", name, v)
		}
		model, err := d.BuildV3Model()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		n := 0
		for _, item := range model.Model.Paths.PathItems.FromOldest() {
			n += item.GetOperations().Len()
		}
		if n != len(api.Specs()) {
			t.Errorf("%s: %d operations, want %d", name, n, len(api.Specs()))
		}
		if idx := model.Index; idx != nil {
			if missing := idx.GetReferenceIndexErrors(); len(missing) > 0 {
				t.Errorf("%s: unresolved references: %v", name, missing)
			}
		}
	}
}

func readCommitted(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(committed)
	if err != nil {
		t.Fatalf("%v: run scripts/gen-api.sh", err)
	}
	return b
}

// TestTransitionVersionRequired (BAT-125, R367): the description says
// ticket.transition's expected_version is required, as the server holds
// it, and so does the committed api/openapi.json.
func TestTransitionVersionRequired(t *testing.T) {
	doc, err := httpapi.OpenAPI(declared(t))
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{"httpapi.OpenAPI": doc, "api/openapi.json": committed} {
		var d struct {
			Components struct {
				Schemas map[string]struct {
					Required   []string `json:"required"`
					Properties map[string]struct {
						Type any `json:"type"`
					} `json:"properties"`
				} `json:"schemas"`
			} `json:"components"`
		}
		if err := json.Unmarshal(b, &d); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, body := range []string{"TicketTransitionBody", "ViewDeleteBody"} {
			req := d.Components.Schemas[body].Required
			if !strings.Contains(","+strings.Join(req, ",")+",", ",expected_version,") {
				t.Errorf("%s: %s requires %v; want expected_version among them", name, body, req)
			}
			// Required, and a number: null is no version (400, as before).
			if typ := d.Components.Schemas[body].Properties["expected_version"].Type; typ != "integer" {
				t.Errorf("%s: %s's expected_version is %v; want integer, not nullable", name, body, typ)
			}
		}
	}
}
