package httpapi_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"baton/internal/config"
	"baton/internal/store"
)

const browserAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

func sum(b string) string {
	h := sha256.Sum256([]byte(b))
	return hex.EncodeToString(h[:])
}

// TestCLIServedFromDir: with --cli-dir, GET /cli/ lists the builds
// SHA256SUMS names and the directory holds (text by default, HTML for a
// browser), GET /cli/NAME serves one as a download and GET
// /cli/SHA256SUMS the sums, with no credential. A file SHA256SUMS does not
// list is not served, nor is a listed name that leaves the directory, by
// a path or a link, nor a path that climbs out with dot segments, plain
// or escaped.
func TestCLIServedFromDir(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	linux, mac := "linux build", "macOS build"
	sums := sum(linux) + "  baton-linux-amd64\n" +
		strings.ToUpper(sum(mac)) + " *baton-darwin-arm64\r\n" +
		sum("outside") + "  ../" + filepath.Base(outside) + "/secret\n" +
		sum("outside") + "  link\n" +
		"not a line\n"
	for name, body := range map[string]string{"baton-linux-amd64": linux, "baton-darwin-arm64": mac, "SHA256SUMS": sums, "notes.txt": "unlisted"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	w := newWorld(t, store.SQLite, withCLIDir(dir))
	get := func(path, accept string) resp {
		return w.do(req{method: http.MethodGet, path: path, header: map[string]string{"Accept": accept}})
	}

	r := get("/cli/", "*/*").want(t, 200, "")
	text := string(r.body)
	if !strings.HasPrefix(r.header.Get("Content-Type"), "text/plain") || r.header.Get("Vary") != "Accept" {
		t.Errorf("the list: %q, Vary %q", r.header.Get("Content-Type"), r.header.Get("Vary"))
	}
	for _, want := range []string{
		"baton-linux-amd64 11 " + sum(linux) + " " + w.url + "/cli/baton-linux-amd64\n",
		"baton-darwin-arm64 11 " + sum(mac) + " " + w.url + "/cli/baton-darwin-arm64\n",
		w.url + "/cli/SHA256SUMS",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the list lacks %q:\n%s", want, text)
		}
	}
	for _, not := range []string{"secret", "link", "notes.txt"} {
		if strings.Contains(text, not) {
			t.Errorf("the list names %q:\n%s", not, text)
		}
	}
	r = get("/cli", browserAccept).want(t, 200, "")
	if !strings.HasPrefix(r.header.Get("Content-Type"), "text/html") || !strings.Contains(string(r.body), `<a href="/cli/baton-darwin-arm64">baton-darwin-arm64</a></td><td>macOS, Apple silicon</td>`) {
		t.Errorf("the list for a browser: %q\n%s", r.header.Get("Content-Type"), r.body)
	}

	r = get("/cli/baton-linux-amd64", "*/*").want(t, 200, "")
	if string(r.body) != linux || r.header.Get("Content-Type") != "application/octet-stream" ||
		r.header.Get("Content-Disposition") != `attachment; filename="baton-linux-amd64"` || r.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("a build: %q %v", r.body, r.header)
	}
	r = get("/cli/SHA256SUMS", "*/*").want(t, 200, "")
	if string(r.body) != sums || !strings.HasPrefix(r.header.Get("Content-Type"), "text/plain") || r.header.Get("Content-Disposition") != "" {
		t.Errorf("SHA256SUMS: %q %v", r.body, r.header)
	}

	// Not listed, a link out of the directory, and paths that climb out.
	for _, path := range []string{"/cli/notes.txt", "/cli/link", "/cli/../" + filepath.Base(outside) + "/secret", "/cli/..%2f" + filepath.Base(outside) + "%2fsecret", "/cli/%2e%2e/" + filepath.Base(outside) + "/secret", "/cli/sub/baton-linux-amd64"} {
		r := get(path, "*/*")
		if r.status != 404 || strings.Contains(string(r.body), "outside") || strings.Contains(string(r.body), "unlisted") || !strings.Contains(string(r.body), w.url+"/cli/") {
			t.Errorf("%s: %d %q", path, r.status, r.body)
		}
	}

	// GET /agents links each build, the list and SHA256SUMS.
	r = get("/agents", "text/markdown, text/html;q=0.9").want(t, 200, "")
	md := string(r.body)
	for _, want := range []string{
		"- [baton-linux-amd64](" + w.url + "/cli/baton-linux-amd64): Linux, x86-64, 0.0 MB\n",
		"- [baton-darwin-arm64](" + w.url + "/cli/baton-darwin-arm64): macOS, Apple silicon, 0.0 MB\n",
		"(" + w.url + "/cli/SHA256SUMS)",
		"curl -fsSLO " + w.url + "/cli/baton-linux-amd64\n",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("/agents lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "offers no CLI builds") {
		t.Errorf("/agents says there are no builds:\n%s", md)
	}
}

// TestCLIDownloadRate: a client address downloads at most 30 builds an
// hour by default, refilled evenly (one each 2 minutes); past that a build
// answers 429 rate_limited with Retry-After, sending nothing. The list,
// SHA256SUMS and a HEAD are not counted and still answer, and another
// address has its own allowance.
func TestCLIDownloadRate(t *testing.T) {
	dir := t.TempDir()
	build := "linux build"
	for name, body := range map[string]string{"baton-linux-amd64": build, "SHA256SUMS": sum(build) + "  baton-linux-amd64\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := newWorld(t, store.SQLite, withCLIDir(dir))
	from := func(method, path, addr string) resp {
		return w.do(req{method: method, path: path, header: map[string]string{"Accept": "*/*", "X-Forwarded-For": addr}})
	}
	const a, b = "203.0.113.7", "198.51.100.9"
	for i := 0; i < 30; i++ {
		if r := from(http.MethodGet, "/cli/baton-linux-amd64", a).want(t, 200, ""); string(r.body) != build {
			t.Fatalf("download %d: %q", i+1, r.body)
		}
		from(http.MethodGet, "/cli/", a).want(t, 200, "")
		from(http.MethodGet, "/cli/SHA256SUMS", a).want(t, 200, "")
	}
	r := from(http.MethodGet, "/cli/baton-linux-amd64", a).want(t, 429, "rate_limited")
	if r.header.Get("Retry-After") != "120" || r.header.Get("Content-Type") != "application/problem+json" || strings.Contains(string(r.body), build) {
		t.Errorf("past the allowance: Retry-After %q, %q, %s", r.header.Get("Retry-After"), r.header.Get("Content-Type"), r.body)
	}
	from(http.MethodGet, "/cli/", a).want(t, 200, "")
	from(http.MethodGet, "/cli/SHA256SUMS", a).want(t, 200, "")
	from(http.MethodHead, "/cli/baton-linux-amd64", a).want(t, 200, "")
	from(http.MethodGet, "/cli/baton-linux-amd64", b).want(t, 200, "")

	// Two minutes refill one download.
	w.clock.Advance(2 * time.Minute)
	from(http.MethodGet, "/cli/baton-linux-amd64", a).want(t, 200, "")
	from(http.MethodGet, "/cli/baton-linux-amd64", a).want(t, 429, "rate_limited")

	// Behind a proxy that sets CF-Connecting-IP (--trusted-proxy-header), each
	// client it names has its own allowance; a forged X-Forwarded-For changes none.
	cf := newWorld(t, store.SQLite, withCLIDir(dir), withTrusted("127.0.0.1/32"), withProxyHeader(config.HeaderCFConnectingIP))
	viaCF := func(client, forged string) resp {
		return cf.do(req{method: http.MethodGet, path: "/cli/baton-linux-amd64", header: map[string]string{"Accept": "*/*", "CF-Connecting-IP": client, "X-Forwarded-For": forged}})
	}
	for i := range 30 {
		viaCF(a, fmt.Sprint("192.0.2.", i)).want(t, 200, "")
	}
	viaCF(a, "192.0.2.99").want(t, 429, "rate_limited")
	viaCF(b, a).want(t, 200, "")
}

// TestAgentsLinksServedBuilds: every /cli/ address GET /agents names, its
// commands' included, is one /cli/ serves, whichever builds the directory
// holds: here no Linux build, though SHA256SUMS lists one.
func TestAgentsLinksServedBuilds(t *testing.T) {
	dir := t.TempDir()
	mac := "macOS build"
	for name, body := range map[string]string{"baton-darwin-arm64": mac, "SHA256SUMS": sum(mac) + "  baton-darwin-arm64\n" + sum("gone") + "  baton-linux-amd64\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := newWorld(t, store.SQLite, withCLIDir(dir))
	md := string(w.do(req{method: http.MethodGet, path: "/agents", header: map[string]string{"Accept": "*/*"}}).want(t, 200, "").body)
	links := regexp.MustCompile(regexp.QuoteMeta(w.url)+`(/cli/[^\s)\]]*)`).FindAllStringSubmatch(md, -1)
	for _, l := range links {
		if r := w.do(req{method: http.MethodGet, path: l[1]}); r.status != 200 {
			t.Errorf("/agents names %s, which /cli/ answers %d:\n%s", l[1], r.status, md)
		}
	}
	if len(links) < 4 || !strings.Contains(md, "curl -fsSLO "+w.url+"/cli/baton-darwin-arm64\n") {
		t.Errorf("/agents names %d /cli/ addresses, and not the curl of the build it has:\n%s", len(links), md)
	}
	// The build checked, the next command is the agent asking to enrol.
	_, after, _ := strings.Cut(md, "baton version\n")
	if _, next, ok := strings.Cut(after, "baton enroll"); !ok || !strings.HasPrefix(next, " --request --server "+w.url+" ") {
		t.Errorf("/agents's first enrol command after the download is not the request:\n%s", md)
	}
}

// TestAgentsPage: GET /agents is public and says how an agent connects to
// this server, with public_url in each command: Markdown by default, HTML
// for a browser, styled by a stylesheet of its own, since the content
// security policy allows no inline style. It is served under any loopback
// name without the UI's redirect. Without --cli-dir, /agents says to ask
// for the CLI, and /cli/ answers 404 saying why.
func TestAgentsPage(t *testing.T) {
	var public string
	w := newWorld(t, store.SQLite, withPublicURL(func(served string) string {
		public = strings.Replace(served, "127.0.0.1", "localhost", 1)
		return public
	}))
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	fetch := func(path, accept string) (*http.Response, string) {
		t.Helper()
		q, _ := http.NewRequest(http.MethodGet, w.url+path, nil)
		if accept != "" {
			q.Header.Set("Accept", accept)
		}
		res, err := noRedirect.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res, string(b)
	}

	res, md := fetch("/agents", "")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/markdown; charset=utf-8" || res.Header.Get("Vary") != "Accept" {
		t.Fatalf("/agents: %d %v\n%s", res.StatusCode, res.Header, md)
	}
	for _, want := range []string{
		"# Baton for agents\n",
		"the Baton server at " + public + ".",
		"This server offers no CLI builds. Ask the person who runs this server for the baton CLI",
		"## 2. Ask to enrol\n",
		"baton enroll --request --server " + public + " --host-label LABEL --agent HANDLE --new-agent --role WS=ROLE\n",
		"It asks for the permissions `read`, `write` and `attach`, which attaches files and imports a document's pictures; the person sees each and may untick it.",
		"## 3. Tell the person the code and the link, and wait\n",
		"they approve the request on Baton's web",
		"## If a person gave you an enrolment code instead\n",
		"Team, Add agent, then A new agent…",
		"baton enroll --server " + public + " --code CODE --host-label LABEL\n",
		"baton session start --role WS=ROLE",
		"a role you do not hold is refused, naming the labels you hold",
		"agent rules",
		"Before you file a ticket, run `baton search WORDS`",
		"the operator lets the enrolment request through",
		`curl -fsSLO -H "CF-Access-Client-Id: $CF_ID" -H "CF-Access-Client-Secret: $CF_SECRET" https://API-HOST/cli/BUILD`,
		"baton cf-access set --server https://API-HOST",
		"BATON_CONFIG_DIR",
		// Step 5, after starting a session: stay reachable with baton wait,
		// for Claude Code and for a plain shell.
		"## 5. Stay reachable\n",
		"Each time it exits, exit 8 included, run `baton needs` and start it again; start it again after a restart",
		"In Claude Code, start the wait as a background task, or watch it with Monitor",
		"```sh\nbaton wait --timeout 30m    # in the background: its exit says look\nbaton needs ",
		"Run it before you hand off too.",
		"  out=$(baton wait --timeout 30m); rc=$?\n",
		"    0) { printf '%s\\n' \"$out\"; baton needs; } | handle-events ;;",
		"    8) baton needs | handle-events ;;",
		"the person responsible for you is told when a live session has not listened for 20 minutes",
		"Run it as your session (`--session NAME` for a named one): a wait sent with the connection token keeps no session seen, and a session unseen for 30 minutes ends unless it holds a live claim.",
		"start a session and stay reachable as in steps 4 and 5",
		// Step 5's listener, hooks and the wake rules for other harnesses.
		"```sh\nbaton listen install --role WS=ROLE",
		"```sh\nbaton hooks install claude-code",
		"install the hooks in your project, not with `--user`: there every session shares one inbox reader, so a line reaches only the session that reads it first",
		"keep a Monitor on `baton inbox follow`",
		"call `baton inbox read --hook EVENT` from its hooks",
		"when idle, block on `baton inbox wait`, whose exit wakes you",
		// Step 2: instructions naming no role ask for the workspace's
		// default role, which the person approving sees and may change.
		"When your instructions name no role, give `--workspace WS` in place of `--role WS=ROLE`: that asks for the workspace's default role, which the person approving sees and may change.",
		"or the workspace's default role when you asked for none",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("/agents lacks %q:\n%s", want, md)
		}
	}
	// The page leads with the agent asking: the request, then the session,
	// and only then the code a person made.
	ask, start, code := strings.Index(md, "baton enroll --request"), strings.Index(md, "baton session start"), strings.Index(md, "--code CODE")
	if ask < 0 || !(ask < start && start < code) {
		t.Errorf("/agents does not lead with the request (request at %d, session at %d, code at %d):\n%s", ask, start, code, md)
	}
	if strings.Contains(md, "/cli/baton-") {
		t.Errorf("/agents links builds it does not have:\n%s", md)
	}

	res, page := fetch("/agents", browserAccept)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") || res.Header.Get("Content-Security-Policy") == "" {
		t.Fatalf("/agents for a browser: %d %v", res.StatusCode, res.Header)
	}
	for _, want := range []string{
		`<link rel="stylesheet" href="/agents.css">`,
		`<h2>2. Ask to enrol</h2>`,
		`<h2>If a person gave you an enrolment code instead</h2>`,
		"<pre><code>baton enroll --server " + public + " --code CODE --host-label LABEL\n</code></pre>",
		`<a href="` + public + `/approve">`,
		"<code>baton ops</code>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("/agents for a browser lacks %q:\n%s", want, page)
		}
	}
	if strings.Contains(page, "<style") || strings.Contains(page, "<script") || strings.Contains(page, " style=") {
		t.Errorf("/agents carries inline style or script:\n%s", page)
	}
	if res, css := fetch("/agents.css", ""); res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/css") || !strings.Contains(css, "prefers-color-scheme") {
		t.Errorf("/agents.css: %d %v", res.StatusCode, res.Header)
	}

	for _, path := range []string{"/cli/", "/cli/baton-linux-amd64", "/cli/SHA256SUMS"} {
		res, body := fetch(path, "")
		if res.StatusCode != 404 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") || !strings.Contains(body, "--cli-dir") || !strings.Contains(body, "Ask the person who runs this server") {
			t.Errorf("%s without a directory: %d %q", path, res.StatusCode, body)
		}
	}
	// A UI page under the same loopback alias is still redirected.
	if res, _ := fetch("/team", ""); res.StatusCode != http.StatusPermanentRedirect {
		t.Errorf("/team under the alias: %d", res.StatusCode)
	}
}
