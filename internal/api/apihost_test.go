package api_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/httpapi"
	"baton/internal/registry"
)

// credentialFree reports whether an operation takes no Baton credential:
// its kinds are only a link, an enrolment code, an enrolment request or
// none, or it takes a link, none or an enrolment request at all. None of
// those is a web session, a session token, a connection token or a
// personal token, so a Cloudflare Access service token alone would reach
// it on the API hostname.
func credentialFree(c registry.Cred) bool {
	const free = registry.Link | registry.Code | registry.Request | registry.None
	return c&^free == 0 || c&(registry.Link|registry.None|registry.Request) != 0
}

func isOpen(method, path string) bool {
	for _, r := range api.APIHostOpen {
		if r.Method == method && r.Path == path {
			return true
		}
	}
	return false
}

// unblocked lists the credential-free operations of specs that no pattern
// of the API hostname's block list covers and that are not exactly an
// APIHostOpen route, each with the message that says what to do.
func unblocked(specs []registry.Spec) []string {
	var out []string
	for _, s := range specs {
		if s.SystemOnly || s.Method == "" || !credentialFree(s.Creds) {
			continue
		}
		if api.BlockedOnAPIHost(s.Path) || isOpen(s.Method, s.Path) {
			continue
		}
		out = append(out, fmt.Sprintf("%s (%s %s) takes no Baton credential and is not on the API hostname's block list: add its path to APIHostBlocked and to the README's block list, and have the owner add it to the API hostname's people-only application in Access",
			s.Name, s.Method, s.Path))
	}
	sort.Strings(out)
	return out
}

// TestAPIHostBlockList keeps the API hostname's block list complete (plan
// section 2.5). On that hostname Access admits any request carrying a
// named service token, so every operation that takes no Baton credential
// must sit under a blocked path, except the exact routes APIHostOpen
// names; nothing a session, connection or personal token may call is
// blocked, so agents on other hosts lose nothing to the list; and the
// README's Cloudflare section quotes the list and the open routes, so the
// instructions the owner follows in the dashboard cannot drift from it. A
// self-test shows the checker reports a new such operation.
func TestAPIHostBlockList(t *testing.T) {
	specs := api.Specs()

	// 1. Every credential-free operation is blocked, or exactly open.
	for _, msg := range unblocked(specs) {
		t.Error(msg)
	}

	// 2. Nothing a token may call is blocked.
	tokens := registry.Session | registry.Connection | registry.Personal
	for _, s := range specs {
		if s.Creds&tokens != 0 && api.BlockedOnAPIHost(s.Path) {
			t.Errorf("%s (%s %s) takes a session, connection or personal token, and the API hostname's block list covers it, so agents on other hosts cannot call it", s.Name, s.Method, s.Path)
		}
	}

	// 3. No blocked pattern covers an open route, and each open route is
	// a credential-free operation's.
	for _, r := range api.APIHostOpen {
		if api.BlockedOnAPIHost(r.Path) {
			t.Errorf("the open route %s is under the block list", r)
		}
		found := false
		for _, s := range specs {
			if s.Method == r.Method && s.Path == r.Path {
				found = credentialFree(s.Creds)
			}
		}
		if !found {
			t.Errorf("the open route %s is no credential-free operation's", r)
		}
	}
	// Every route served beside the registry's operations is one of the
	// four forms Huma serves the API's public description in, which take
	// no credential, hold no data and are allowed, or "/", the not-found
	// answer. So a route mounted outside the registry fails here until
	// this list, the README and the dashboard name it.
	r := registry.New()
	api.Register(r)
	api.RegisterSystem(r)
	routes, err := httpapi.Routes(r)
	if err != nil {
		t.Fatal(err)
	}
	ops := map[string]bool{}
	for _, s := range specs {
		ops[s.Method+" "+s.Path] = true
	}
	var outside []string
	for _, p := range routes {
		if !ops[p] {
			outside = append(outside, p)
		}
	}
	description := []string{"/v1/openapi.json", "/v1/openapi.yaml", "/v1/openapi-3.0.json", "/v1/openapi-3.0.yaml"}
	beside := []string{"/"}
	for _, p := range description {
		beside = append(beside, "GET "+p)
		if api.BlockedOnAPIHost(p) {
			t.Errorf("%s, the API's public description, is under the block list", p)
		}
	}
	if !sameSet(outside, beside) {
		t.Errorf("the routes served beside the registry's operations are %v; want %v. A route that takes no Baton credential must be on the API hostname's block list, or named here, in the README's block-list paragraph and in the dashboard", outside, beside)
	}
	if len(routes) != len(ops)+len(beside) {
		t.Errorf("%d routes served for %d operations and %d others", len(routes), len(ops), len(beside))
	}
	// The matcher: a pattern ending /* covers what is below it, and one
	// without covers that path only.
	for path, want := range map[string]bool{
		"/v1/auth/login": true, "/v1/auth/session": true, "/v1/setup": true, "/v1/setup/x": false,
		"/v1/password-links/accept": true, "/v1/enrolment-requests": true, "/v1/enrolment-requests/self": true,
		"/v1/enrolment-requests-x": false, "/v1/enroll": false, "/v1/workspaces": false, "/v1/authx": false,
	} {
		if got := api.BlockedOnAPIHost(path); got != want {
			t.Errorf("BlockedOnAPIHost(%q) = %v, want %v", path, got, want)
		}
	}

	// 4. The README quotes the list and the open routes.
	blocked, open := readmeBlockList(t)
	if !sameSet(blocked, api.APIHostBlocked) {
		t.Errorf("README.md's block-list sentence names %v; APIHostBlocked is %v", blocked, api.APIHostBlocked)
	}
	var want []string
	for _, r := range api.APIHostOpen {
		want = append(want, r.String())
	}
	if !sameSet(open, want) {
		t.Errorf("README.md's next sentence names the open routes %v; APIHostOpen is %v", open, want)
	}

	// 5. The checker reports exactly the operations made up for it: a
	// link's, one under an open route's path with another method, and an
	// enrolment request's whose path only starts like a blocked one.
	madeUp := []registry.Spec{
		{Name: "link.made_up", Method: "POST", Path: "/v1/made-up-links/accept", Creds: registry.Link},
		{Name: "none.made_up", Method: "GET", Path: "/v1/enroll", Creds: registry.None},
		{Name: "request.made_up", Method: "GET", Path: "/v1/enrolment-requests-made-up", Creds: registry.Request},
	}
	got := unblocked(append(append([]registry.Spec(nil), specs...), madeUp...))
	if len(got) != len(madeUp) {
		t.Fatalf("the checker reported %d operations, want the %d made up: %v", len(got), len(madeUp), got)
	}
	for i, s := range []string{"link.made_up (POST /v1/made-up-links/accept)", "none.made_up (GET /v1/enroll)", "request.made_up (GET /v1/enrolment-requests-made-up)"} {
		if !strings.HasPrefix(got[i], s+" takes no Baton credential and is not on the API hostname's block list: add its path to APIHostBlocked") {
			t.Errorf("the checker's report %d: %s; want %s first", i, got[i], s)
		}
	}
}

var (
	codeSpan  = regexp.MustCompile("`([^`]+)`")
	sentences = regexp.MustCompile(`\.\s+`)
)

// readmeBlockList reads the README's Cloudflare section: the /v1/ paths in
// code font in the block-list sentence (the first after "**The
// people-only paths.**"), and the routes, by method and path, in the
// sentence after it.
func readmeBlockList(t *testing.T) (blocked, open []string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(b), "\n## Behind a Cloudflare tunnel with Access\n")
	if !ok {
		t.Fatal(`README.md has no section "Behind a Cloudflare tunnel with Access"`)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	const label = "**The people-only paths.**"
	var para string
	for _, line := range strings.Split(section, "\n") {
		if i := strings.Index(line, label); i >= 0 {
			para = line[i+len(label):]
		}
	}
	if para == "" {
		t.Fatalf("README.md's Cloudflare section has no paragraph %s", label)
	}
	parts := sentences.Split(strings.TrimSpace(para), 3)
	if len(parts) < 2 {
		t.Fatalf("README.md's %s paragraph has no sentence after the block list: %q", label, para)
	}
	for _, m := range codeSpan.FindAllStringSubmatch(parts[0], -1) {
		if strings.HasPrefix(m[1], "/v1/") {
			blocked = append(blocked, m[1])
		}
	}
	for _, m := range codeSpan.FindAllStringSubmatch(parts[1], -1) {
		if method, path, ok := strings.Cut(m[1], " "); ok && strings.HasPrefix(path, "/v1/") && method == strings.ToUpper(method) {
			open = append(open, m[1])
		}
	}
	return blocked, open
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}
