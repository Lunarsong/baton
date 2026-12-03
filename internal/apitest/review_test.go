package apitest_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"baton/internal/apitest"
	"baton/internal/httpapi"
	"baton/internal/store"
	"baton/internal/testenv"
)

// TestRealEnvBuildsThroughOperations pins the switch P11's acceptance runs
// the API suite with: with BATON_APITEST_REAL=1, New builds its world as
// NewReal does, through the operations, so its people and agents have
// their person.created and agent.created events; without it, New inserts rows (finding
// tests-apitest-real-not-run-by-check-all; scripts/check-all.sh runs the
// API suite with the switch on).
func TestRealEnvBuildsThroughOperations(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		created := func(w *apitest.World) int {
			var n int
			if err := w.Store().R.QueryRowContext(context.Background(),
				"SELECT COUNT(*) FROM event WHERE workspace_id = 0 AND type IN ('person.created', 'agent.created')").Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		t.Setenv(apitest.RealEnv, "")
		if w := apitest.New(t, engine); w.Real() || created(w) != 0 {
			t.Errorf("without %s: Real() %v, %d person.created and agent.created events; want an inserted world", apitest.RealEnv, w.Real(), created(w))
		}
		t.Setenv(apitest.RealEnv, "1")
		w := apitest.New(t, engine)
		if !w.Real() || created(w) == 0 {
			t.Fatalf("with %s=1: Real() %v, %d person.created and agent.created events; want the world built through the operations",
				apitest.RealEnv, w.Real(), created(w))
		}
	})
}

// TestHealthCarriesSecurityHeaders: /healthz and /readyz carry the security
// headers, form-action 'self' in the content security policy included, but
// skip the host check, which a container runtime's or load balancer's probe
// would fail; every other path refuses an unknown host (finding
// security-csp-and-health-gaps).
func TestHealthCarriesSecurityHeaders(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, engine store.Engine) {
		w := apitest.New(t, engine)
		getOn := func(host, path string) *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = host
			rec := httptest.NewRecorder()
			w.App.Handler().ServeHTTP(rec, req)
			return rec
		}
		get := func(path string) *httptest.ResponseRecorder { return getOn("probe.internal.example", path) }
		for _, path := range []string{"/healthz", "/readyz"} {
			rec := get(path)
			h := rec.Header()
			if rec.Code != http.StatusOK || h.Get("Content-Security-Policy") != httpapi.ContentSecurityPolicy ||
				h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "DENY" {
				t.Errorf("%s: %d with headers %v", path, rec.Code, h)
			}
		}
		if !strings.Contains(httpapi.ContentSecurityPolicy, "form-action 'self'") {
			t.Errorf("the policy %q lets a form post off the origin", httpapi.ContentSecurityPolicy)
		}
		if rec := get("/"); rec.Code != http.StatusBadRequest {
			t.Errorf("/ for an unknown host: %d; want 400", rec.Code)
		}
		// public_url is http://127.0.0.1:<port>: a UI page asked for on
		// localhost is redirected there, the health routes never are.
		alias := "localhost:" + w.URL[strings.LastIndexByte(w.URL, ':')+1:]
		for _, path := range []string{"/healthz", "/readyz"} {
			if rec := getOn(alias, path); rec.Code != http.StatusOK {
				t.Errorf("%s on %s: %d %v; want 200", path, alias, rec.Code, rec.Header())
			}
		}
		if rec := getOn(alias, "/w/PA/board"); rec.Code != http.StatusPermanentRedirect || rec.Header().Get("Location") != w.URL+"/w/PA/board" {
			t.Errorf("/w/PA/board on %s: %d to %q; want 308 to %s/w/PA/board", alias, rec.Code, rec.Header().Get("Location"), w.URL)
		}
	})
}
