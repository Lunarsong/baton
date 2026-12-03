package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/testenv"
)

// credKind is one credential kind and the cast's secret of that kind.
type credKind struct {
	kind   registry.Cred
	name   string
	secret string
	cookie bool
}

var credKinds = []credKind{
	{registry.Web, "web session", webLead, true},
	{registry.AgentSession, "agent session token", sessImpl, false},
	{registry.CLISession, "human CLI session token", cliLead, false},
	{registry.Connection, "connection token", connectionImpl, false},
	{registry.Personal, "personal token", personalLead, false},
	{registry.Link, "setup link", setupLink, false},
	{registry.Code, "enrolment code", enrolCode, false},
}

// tokens are the credential kinds plan section 9 calls live tokens.
const tokens = registry.Session | registry.Connection | registry.Personal

// expectedRefusal is plan section 9's mapping for a credential kind an
// operation does not accept: a link or code presented to any operation but
// its own is 401 unauthenticated; a live token where only a web session
// passes is 403 human_only; any other kind is 403 access_required.
func expectedRefusal(s *registry.Spec, k registry.Cred) (int, string) {
	switch {
	case k == registry.Link || k == registry.Code:
		return 401, problem.CodeUnauthenticated
	case k&tokens != 0 && (s.IsFloor() || s.Creds&^registry.None == registry.Web):
		return 403, problem.CodeHumanOnly
	}
	return 403, problem.CodeAccessRequired
}

// callExample sends an operation's example request (apitest.Example: every
// path parameter and required body member, passing the schema) with q's
// credential, from the server's own origin. A multipart operation's
// example is its form: each body member as a part of its own, an object as
// JSON, then a small file.
func (w *world) callExample(s *registry.Spec, params apitest.P, q req) resp {
	w.t.Helper()
	ex, body := apitest.Example(s)
	for k, v := range params {
		ex[k] = v
	}
	path := s.Path
	for k, v := range ex {
		path = strings.ReplaceAll(path, "{"+k+"}", v)
	}
	q.method, q.path, q.body = s.Method, path, body
	if q.header == nil {
		q.header = map[string]string{}
	}
	if s.Raw == registry.RawMultipart {
		_, form, contentType := apitest.ExampleForm(s)
		q.body, q.raw = nil, form
		q.header["Content-Type"] = contentType
	}
	if _, ok := q.header["Origin"]; !ok {
		q.header["Origin"] = w.url
	}
	return w.do(q)
}

func credReq(c credKind) req {
	if c.cookie {
		return req{cookie: c.secret}
	}
	return req{bearer: c.secret}
}

// The generated wrong-credential test (plan section 9), over HTTP for every
// operation the registry declares: called with no credential, with dead
// ones, and with every credential kind it does not accept, in the mapping's
// order:
//
//   - a missing, unknown, revoked or ended credential, or a link or code
//     presented to an operation that is not its own: 401 (unauthenticated,
//     token_revoked or session_ended);
//   - a live token on an operation that needs a web session: 403
//     human_only;
//   - any other live kind the operation does not accept: 403
//     access_required, whose fix names the credential that would pass;
//   - only then, a workspace or ticket outside the caller's scope: 404
//     not_found.
//
// Every 403 carries who_can. auth.login takes no credential: it ignores
// whatever it is sent.
func TestWrongCredentialsGenerated(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		calls := 0
		for _, s := range w.reg.Specs() {
			anonymous := s.Creds == registry.None
			check := func(what string, r resp, status int, code string) {
				t.Helper()
				calls++
				if r.err != nil {
					t.Fatalf("%s, %s: %v", s.Name, what, r.err)
				}
				if anonymous {
					if r.status >= 400 {
						t.Errorf("%s, %s: %d %s; it takes no credential, so it ignores any", s.Name, what, r.status, r.body)
					}
					return
				}
				if r.status != status || r.code() != code {
					t.Errorf("%s, %s: %d %s, want %d %s", s.Name, what, r.status, r.body, status, code)
					return
				}
				if !s.AllowsError(code) {
					t.Errorf("%s, %s: %s is not in its Errors", s.Name, what, code)
				}
				if status == 403 {
					p := r.problem(t)
					if p.WhoCan == nil || p.Fix == "" {
						t.Errorf("%s, %s: a 403 without who_can or fix: %s", s.Name, what, r.body)
					}
				}
			}
			check("no credential", w.callExample(s, nil, req{}), 401, problem.CodeUnauthenticated)
			check("an unknown token", w.callExample(s, nil, req{bearer: "bt_s_unknown"}), 401, problem.CodeUnauthenticated)
			check("an ended session", w.callExample(s, nil, req{bearer: sessDead}), 401, problem.CodeSessionEnded)
			check("a revoked token", w.callExample(s, nil, req{bearer: connectionDead}), 401, problem.CodeTokenRevoked)
			for _, c := range credKinds {
				if s.Creds.Has(c.kind) {
					continue
				}
				status, code := expectedRefusal(s, c.kind)
				r := w.callExample(s, nil, credReq(c))
				check("a "+c.name, r, status, code)
				if code == problem.CodeAccessRequired && !anonymous && r.code() == code {
					if p := r.problem(t); p.WhoCan == nil || p.WhoCan.Credential == "" {
						t.Errorf("%s, a %s: access_required names no credential that would pass: %s", s.Name, c.name, r.body)
					}
				}
			}
			// Only then: a workspace or ticket that does not exist, for a
			// credential the operation accepts.
			var c *credKind
			for i := range credKinds {
				if s.Creds.Has(credKinds[i].kind) && (credKinds[i].kind == registry.Web || credKinds[i].kind == registry.AgentSession) {
					c = &credKinds[i]
					break
				}
			}
			if c == nil || anonymous {
				continue
			}
			params := apitest.P{}
			switch s.Stream.Kind {
			case registry.StreamWorkspace:
				params[s.Stream.Param] = "ZZ"
			case registry.StreamTicket:
				params[s.Stream.Param] = "ZZ-1"
			default:
				continue
			}
			check("a "+c.name+" on an unknown workspace", w.callExample(s, params, credReq(*c)), 404, problem.CodeNotFound)
		}
		t.Logf("%d calls over %d operations", calls, len(w.reg.Specs()))
		if len(w.reg.Specs()) < 40 {
			t.Errorf("only %d operations are declared", len(w.reg.Specs()))
		}
	})
}

// Plan section 4: every 403 carries who_can, whichever stage or package
// refuses: the floor and a credential's kind at stage 1, a token's scope and
// the caller's access at stage 2a, the acting role under the lock, a
// human-only edge at stage 7, and the same-origin check in the HTTP layer.
func TestEvery403HasWhoCan(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := newWorld(t, engine)
		key := ticketKey(t, w.create("PA", req{cookie: webLead}, "Checkout flow", "").want(t, 201, ""))
		spec := func(name string) *registry.Spec {
			s, ok := w.reg.Spec(name)
			if !ok {
				t.Fatalf("no operation %s", name)
			}
			return s
		}
		cases := []struct {
			name, code string
			r          resp
		}{
			{"an agent on a floor operation", problem.CodeHumanOnly, w.callExample(spec("workspace.create"), nil, req{bearer: sessImpl})},
			{"a CLI session on an admin operation", problem.CodeHumanOnly, w.callExample(spec("member.add"), nil, req{bearer: cliLead})},
			{"a connection token writing", problem.CodeAccessRequired, w.create("PA", req{bearer: connectionImpl}, "t", "PA:who:1")},
			{"a personal token writing", problem.CodeAccessRequired, w.create("PA", req{bearer: personalLead}, "t", "PA:who:2")},
			{"a web session starting a CLI session", problem.CodeAccessRequired, w.callExample(spec("session.start"), nil, req{cookie: webLead})},
			{"a viewer writing", problem.CodeAccessRequired, w.create("PA", req{cookie: webView}, "t", "")},
			{"a member calling an admin operation", problem.CodeAccessRequired, w.callExample(spec("member.add"), nil, req{cookie: webDev})},
			{"a non-operator calling an operator operation", problem.CodeAccessRequired, w.callExample(spec("workspace.create"), nil, req{cookie: webDev})},
			{"a read-only token writing", problem.CodeScopeMissing, w.create("PA", req{bearer: sessImplRO}, "t", "PA:who:3")},
			{"an agent acting in a role it does not hold", problem.CodeRoleNotHeld, w.create("PA", req{bearer: sessNoRole}, "t", "PA:who:4")},
			{"an agent on a human-only edge", problem.CodeHumanOnly, w.do(req{method: http.MethodPost, path: "/v1/tickets/" + key + "/transition",
				bearer: sessImpl, body: map[string]any{"expected_version": 1, "to": "wont-fix", "fields": map[string]any{"wont_fix_reason": "A duplicate"}}})},
			{"a cookie's write from another origin", problem.CodeCSRFFailed, w.create("PA", req{cookie: webLead, header: map[string]string{"Origin": "http://evil.example"}}, "t", "")},
			{"a cookie's write without its CSRF token", problem.CodeCSRFFailed, w.create("PA", req{cookie: webLead, header: map[string]string{"X-CSRF-Token": "csrf:web-dev"}}, "t", "")},
		}
		for _, c := range cases {
			if c.r.status != 403 || c.r.code() != c.code {
				t.Errorf("%s: %d %s, want 403 %s", c.name, c.r.status, c.r.body, c.code)
				continue
			}
			p := c.r.problem(t)
			if p.WhoCan == nil {
				t.Errorf("%s: no who_can: %s", c.name, c.r.body)
				continue
			}
			if p.Fix == "" || p.Retryable {
				t.Errorf("%s: fix %q, retryable %v", c.name, p.Fix, p.Retryable)
			}
		}
		if n := w.count("SELECT COUNT(*) FROM ticket"); n != 1 {
			t.Errorf("%d tickets after the refusals, want 1", n)
		}
	})
}
