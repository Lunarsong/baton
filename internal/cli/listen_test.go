package cli_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/apitest"
	"baton/internal/cli"
	"baton/internal/store"
	"baton/internal/testenv"
)

// baton listen and baton inbox (BAT-D110 A). A stand-in serves session
// starts and event.list, so each test can end the listener's session, refuse
// its start, or hand it a page of events.

// listenFake stands in for session.start, session.get, session.end and
// event.list.
type listenFake struct {
	*httptest.Server
	mu sync.Mutex
	// sessions maps a session token to its index, from 1, in starts.
	sessions map[string]int
	ended    map[int]bool
	starts   []listenStart
	polls    []string     // each event.list call's bearer token
	looks    atomic.Int32 // the reads of Answer, a wait's looks
	// pages are the events each session's next poll returns, by index.
	pages map[int][][]int
	// endAfter ends session i at its first poll once its pages are spent.
	endAfter map[int]bool
	// refuse answers a start with a 401 of this code, or with a sign-in
	// page that is no problem document for "page"; refusals are when.
	refuse   string
	refusals []time.Time
	// deny is the refusal of a start in these roles, nil for none.
	deny  func(roles map[string]string) map[string]any
	calls int
	// paths are every call's path and query, in order.
	paths []string
	// epoch is the epoch every page names.
	epoch string
	// cut makes the next page say that PA's place is not in the history.
	cut bool
}

type listenStart struct {
	at   time.Time
	auth string
	body api.SessionStartBody
}

func newListenFake(t *testing.T) *listenFake {
	t.Helper()
	f := &listenFake{sessions: map[string]int{}, ended: map[int]bool{}, pages: map[int][][]int{}, endAfter: map[int]bool{}, epoch: "ep1"}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func (f *listenFake) serve(w http.ResponseWriter, r *http.Request) {
	auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	f.mu.Lock()
	f.calls++
	f.paths = append(f.paths, r.URL.Path+"?"+r.URL.RawQuery)
	idx := f.sessions[auth]
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/sessions":
		if f.refuse != "" {
			code := f.refuse
			f.refusals = append(f.refusals, time.Now())
			f.mu.Unlock()
			if code == "page" {
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("<html><body>Sign in</body></html>"))
				return
			}
			problem401(w, code)
			return
		}
		var in api.SessionStartBody
		_ = json.NewDecoder(r.Body).Decode(&in)
		if f.deny != nil {
			if doc := f.deny(in.ActingRoles); doc != nil {
				f.refusals = append(f.refusals, time.Now())
				f.mu.Unlock()
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(doc["status"].(int))
				_ = json.NewEncoder(w).Encode(doc)
				return
			}
		}
		f.starts = append(f.starts, listenStart{at: time.Now(), auth: auth, body: in})
		n := len(f.starts)
		token := fmt.Sprintf("bt_s_listen%d", n)
		f.sessions[token] = n
		f.mu.Unlock()
		writeWaitJSON(w, http.StatusCreated, api.SessionStartOut{SessionToken: token,
			Session: api.SessionView{ID: fmt.Sprintf("s_01JA6Z3E4M7Q8R2S5T6V7W%04d", n), Kind: "agent_run", Actor: "impl-1", HostLabel: "box-a",
				ActingRoles: in.ActingRoles, StartedAt: 1, ExpiresAt: 2}})
		return
	case strings.HasPrefix(r.URL.Path, "/v1/sessions/"):
		ended := idx == 0 || f.ended[idx]
		if r.Method == http.MethodPost && !ended {
			f.ended[idx] = true
		}
		f.mu.Unlock()
		if ended {
			problem401(w, "session_ended")
			return
		}
		writeWaitJSON(w, http.StatusOK, map[string]any{"session": map[string]any{"id": "s_x", "kind": "agent_run", "actor": "impl-1"}})
		return
	case strings.HasPrefix(r.URL.Path, "/v1/workspaces/") && strings.HasSuffix(r.URL.Path, "/tickets"):
		ended := idx == 0 || f.ended[idx]
		f.mu.Unlock()
		if ended {
			problem401(w, "session_ended")
			return
		}
		writeWaitJSON(w, http.StatusOK, map[string]any{"tickets": []any{}})
		return
	case r.URL.Path == "/v1/needs":
		f.mu.Unlock()
		if r.URL.Query().Get("section") == "answer" {
			f.looks.Add(1)
		}
		writeWaitJSON(w, http.StatusOK, map[string]any{"counts": map[string]any{"review": 0}})
		return
	case r.URL.Path != "/v1/events":
		f.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	f.polls = append(f.polls, auth)
	if idx == 0 || f.ended[idx] {
		f.mu.Unlock()
		problem401(w, "session_ended")
		return
	}
	// A page is spent once a poll's after is past its last event, so a
	// poll that repeats its after is served the same events again.
	after := r.URL.Query().Get("after")
	_, n, _ := strings.Cut(after, ":")
	done, _ := strconv.Atoi(n)
	for len(f.pages[idx]) > 0 && f.pages[idx][0][len(f.pages[idx][0])-1] <= done {
		f.pages[idx] = f.pages[idx][1:]
	}
	epoch := f.epoch
	if f.cut {
		f.cut = false
		f.mu.Unlock()
		writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": "restarted-1", "events": []any{}, "next_after": "PA:1-5e6f7a8b", "has_more": false, "restarted": []string{"PA"}})
		return
	}
	if after == "" {
		after = "PA:0"
	}
	if pages := f.pages[idx]; len(pages) > 0 {
		f.mu.Unlock()
		var page []int
		for _, seq := range pages[0] {
			if seq > done {
				page = append(page, seq)
			}
		}
		var events []any
		for _, seq := range page {
			events = append(events, map[string]any{"workspace": "PA", "seq": seq, "at": 1700000000000 + seq, "type": "question.asked",
				"object_type": "entry", "object": "PA-7", "actor": map[string]any{"handle": "lead", "kind": "human"}, "why": "a question to you",
				"data": map[string]any{"text": "Which first?"}})
		}
		writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": epoch, "events": events, "next_after": fmt.Sprintf("PA:%d", page[len(page)-1]), "has_more": false})
		return
	}
	if f.endAfter[idx] {
		f.ended[idx] = true
		f.mu.Unlock()
		problem401(w, "session_ended")
		return
	}
	f.mu.Unlock()
	select {
	case <-time.After(100 * time.Millisecond):
	case <-r.Context().Done():
		return
	}
	writeWaitJSON(w, http.StatusOK, map[string]any{"epoch": epoch, "events": []any{}, "next_after": after, "has_more": false})
}

func (f *listenFake) snapshot() (starts []listenStart, polls []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]listenStart(nil), f.starts...), append([]string(nil), f.polls...)
}

// seqs is from..to.
func seqs(from, to int) []int {
	var out []int
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

// enrolledConfig makes a configuration directory holding a connection token
// for server, as baton enroll leaves it, and no session.
func enrolledConfig(t *testing.T, server string) string {
	t.Helper()
	dir := newConfigDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeCredentials(t, dir, server, "bt_c_conn1")
	return dir
}

func writeCredentials(t *testing.T, dir, server, token string) {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"server": server, "install_id": "01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "connection_token": token,
		"connection": map[string]any{"id": "c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "agent": "impl-1", "host_label": "box-a", "workspaces": []string{"PA"}, "responsible": "lead", "version": 2}})
	writePrivate(t, filepath.Join(dir, "credentials.json"), string(b))
}

// listening is a baton listen running in the background until stop.
type listening struct {
	stop   context.CancelFunc
	done   chan result
	stderr *syncBuffer
}

func startListen(t *testing.T, args ...string) *listening {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	l := &listening{stop: cancel, done: make(chan result, 1), stderr: &syncBuffer{}}
	go func() {
		var out syncBuffer
		root := cli.NewRoot(&out, l.stderr)
		root.SetArgs(args)
		err := root.ExecuteContext(ctx)
		l.done <- result{code: cli.ExitCode(err), stdout: out.String(), stderr: l.stderr.String() + fmt.Sprint(err)}
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-l.done:
		case <-time.After(5 * time.Second):
		}
	})
	return l
}

// end stops the listener and returns how it ended.
func (l *listening) end(t *testing.T) result {
	t.Helper()
	l.stop()
	select {
	case r := <-l.done:
		l.done <- r
		return r
	case <-time.After(5 * time.Second):
		t.Fatal("baton listen did not return within 5 s of being stopped")
	}
	return result{}
}

// inboxLines reads the inbox file of session name.
func inboxLines(t *testing.T, cfg, name string) []map[string]any {
	t.Helper()
	f, err := os.Open(filepath.Join(cfg, "inbox", name+".jsonl"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var m map[string]any
		decode(t, sc.Text(), &m)
		out = append(out, m)
	}
	return out
}

// eventLines are the inbox's event lines.
func eventLines(t *testing.T, cfg, name string) []map[string]any {
	var out []map[string]any
	for _, l := range inboxLines(t, cfg, name) {
		if l["kind"] == "event" {
			out = append(out, l)
		}
	}
	return out
}

// until polls cond for up to 10 s.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// fast are the listener's hidden timings, shortened.
var fast = []string{"--restart-every", "300ms", "--slice", "2s", "--park-check", "50ms"}

func listenArgs(cfg string, more ...string) []string {
	return append(append([]string{"--config-dir", cfg, "listen", "--role", "PA=implementer"}, fast...), more...)
}

// TestListenSecondReaderRefused: while one baton listen holds its session's
// inbox lock, a second for the same session refuses at once with exit 2,
// sending nothing, so it can never advance the cursor the first reads from;
// baton listen status says the listener runs; once the first stops, a new
// one starts.
func TestListenSecondReaderRefused(t *testing.T) {
	f := newListenFake(t)
	cfg := enrolledConfig(t, f.URL)
	first := startListen(t, listenArgs(cfg)...)
	until(t, "the first listener's poll", func() bool { _, p := f.snapshot(); return len(p) > 0 })
	_, before := f.snapshot()
	// Bounded, so a second listener that does not refuse fails here
	// rather than listening until go test's own time-out.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := runCtx(t, ctx, nil, listenArgs(cfg)...)
	if r.code != cli.ExitRefused || !strings.Contains(r.stderr, "another baton listen") {
		t.Fatalf("a second listener: exit %d\nstderr: %s", r.code, r.stderr)
	}
	starts, _ := f.snapshot()
	if len(starts) != 1 {
		t.Fatalf("%d session starts; the second listener must start none", len(starts))
	}
	st := mustRun(t, "--config-dir", cfg, "listen", "status")
	if !strings.Contains(st.stdout, "Listener: running") {
		t.Fatalf("listen status while it runs: %s", st.stdout)
	}
	if r := first.end(t); r.code != 0 {
		t.Fatalf("the first listener, stopped: exit %d: %s", r.code, r.stderr)
	}
	_, after := f.snapshot()
	if len(after) < len(before) {
		t.Fatal("polls went missing")
	}
	again := startListen(t, listenArgs(cfg)...)
	n := len(after)
	until(t, "a new listener's poll", func() bool { _, p := f.snapshot(); return len(p) > n })
	if r := again.end(t); r.code != 0 {
		t.Fatalf("a new listener: exit %d: %s", r.code, r.stderr)
	}
}

// TestListenRestartsSession: baton listen starts its own session (harness
// baton-listen, the --role given), polls with that session's token only,
// keeps every event of a page in the inbox (more than baton wait prints),
// and when the server ends its session starts another, no sooner than
// --restart-every after the last start, and goes on appending. The listener
// counts from its own start, which the fake server hears of later, so the time
// is taken from before the listener ran.
func TestListenRestartsSession(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 30)}
	f.endAfter[1] = true
	f.pages[2] = [][]int{seqs(31, 32)}
	cfg := enrolledConfig(t, f.URL)
	began := time.Now()
	l := startListen(t, listenArgs(cfg)...)
	until(t, "32 events in the inbox", func() bool { return len(eventLines(t, cfg, "listen")) >= 32 })
	if r := l.end(t); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	starts, polls := f.snapshot()
	if len(starts) != 2 {
		t.Fatalf("%d session starts; want 2", len(starts))
	}
	for i, s := range starts {
		if s.auth != "bt_c_conn1" || s.body.Harness != "baton-listen" || s.body.ActingRoles["PA"] != "implementer" {
			t.Fatalf("start %d: %+v", i+1, s)
		}
	}
	if gap := starts[1].at.Sub(began); gap < 300*time.Millisecond {
		t.Fatalf("restarted %s after the listener began; want at least --restart-every after its first start", gap)
	}
	for _, p := range polls {
		if !strings.HasPrefix(p, "bt_s_listen") {
			t.Fatalf("a poll sent %q, not the listener's session token", p)
		}
	}
	lines := eventLines(t, cfg, "listen")
	if len(lines) != 32 {
		t.Fatalf("%d event lines; want 32", len(lines))
	}
	for i, l := range lines {
		if l["seq"] != float64(i+1) || l["n"] != float64(i+1) || l["ws"] != "PA" || l["why"] != "a question to you" ||
			l["actor"] != "lead" || !strings.HasPrefix(l["line"].(string), "PA:"+strconv.Itoa(i+1)+" question.asked PA-7 by lead") {
			t.Fatalf("line %d: %v", i+1, l)
		}
	}
	if d, _ := lines[0]["data"].(map[string]any); d["text"] != "Which first?" {
		t.Fatalf("an event's data was not kept: %v", lines[0])
	}
	if _, err := os.Stat(filepath.Join(cfg, "session-listen.json")); err != nil {
		t.Fatalf("the listener's session is not held under its name: %v", err)
	}
}

// TestListenWaitsToRestart: with its session ended and a long --restart-every,
// baton listen says that it waits, and starts no second session, however fast
// or slow the computer is.
func TestListenWaitsToRestart(t *testing.T) {
	f := newListenFake(t)
	f.endAfter[1] = true
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg, "--restart-every", "1h")...)
	sessions := func() int { starts, _ := f.snapshot(); return len(starts) }
	waits := func() bool {
		return strings.Contains(mustRun(t, "--config-dir", cfg, "listen", "status").stdout, "waiting to start a session")
	}
	until(t, "the listener's wait, or a second session", func() bool { return sessions() > 1 || waits() })
	if n := sessions(); n != 1 || !waits() {
		t.Fatalf("%d session starts within --restart-every; want 1, and the listener waiting", n)
	}
	if r := l.end(t); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if n := sessions(); n != 1 {
		t.Fatalf("%d session starts; want 1", n)
	}
}

// TestListenParksOnRevoked: when its session start is refused with a 401
// for a revoked or unknown connection token, baton listen writes that as the inbox's
// last line and makes no more calls, without exiting, until credentials.json
// changes; then it starts a session again.
func TestListenParksOnRevoked(t *testing.T) {
	for _, code := range []string{"token_revoked", "unauthenticated"} {
		t.Run(code, func(t *testing.T) { parksOn(t, code) })
	}
}

func parksOn(t *testing.T, code string) {
	f := newListenFake(t)
	f.refuse = code
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg)...)
	until(t, "the revoked line", func() bool {
		ls := inboxLines(t, cfg, "listen")
		return len(ls) > 0 && ls[len(ls)-1]["kind"] == "revoked"
	})
	n := f.requests()
	time.Sleep(400 * time.Millisecond)
	if m := f.requests(); m != n {
		t.Fatalf("parked, it still sent %d calls", m-n)
	}
	select {
	case r := <-l.done:
		t.Fatalf("parked, it exited %d: %s", r.code, r.stderr)
	default:
	}
	f.mu.Lock()
	f.refuse = ""
	f.mu.Unlock()
	time.Sleep(20 * time.Millisecond) // a new modification time
	writeCredentials(t, cfg, f.URL, "bt_c_conn2")
	until(t, "a start with the new token", func() bool {
		s, _ := f.snapshot()
		return len(s) == 1 && s[0].auth == "bt_c_conn2"
	})
	if r := l.end(t); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

// TestListenParksWhileHeld: a listener whose session the server ended, and
// whose start of the next is refused for a revoked token, parks too.
func TestListenParksWhileHeld(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 2)}
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg)...)
	until(t, "event 2 in the inbox", func() bool { return len(eventLines(t, cfg, "listen")) == 2 })
	f.mu.Lock()
	f.ended[1], f.refuse = true, "token_revoked"
	f.mu.Unlock()
	until(t, "the revoked line", func() bool {
		ls := inboxLines(t, cfg, "listen")
		return len(ls) > 0 && ls[len(ls)-1]["kind"] == "revoked"
	})
	n := f.requests()
	time.Sleep(400 * time.Millisecond)
	if m := f.requests(); m != n {
		t.Fatalf("parked, it still sent %d calls", m-n)
	}
	l.end(t)
}

// TestListenRenewsNoClaims (BAT-247): baton listen never renews claims,
// though the configuration directory holds the agent's own session: a
// claim lives while its agent works, and a listener waiting is no work.
func TestListenRenewsNoClaims(t *testing.T) {
	f := newListenFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	f.mu.Lock()
	f.pages[len(f.starts)+1] = [][]int{seqs(1, 2)}
	f.mu.Unlock()
	l := startListen(t, listenArgs(cfg)...)
	until(t, "event 2 in the inbox", func() bool { return len(eventLines(t, cfg, "listen")) == 2 })
	l.end(t)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range f.paths {
		if strings.HasPrefix(p, "/v1/claims") || strings.Contains(p, "claimed_by") {
			t.Errorf("the listener called %s", p)
		}
	}
}

// requests counts every call the stand-in received.
func (f *listenFake) requests() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// TestInboxCap: the inbox keeps at most --inbox-cap lines, dropping the
// oldest and saying how many with a dropped line whose n is the last
// dropped line's, so a reader's offset still holds.
func TestInboxCap(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 30)}
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg, "--inbox-cap", "10")...)
	until(t, "event 30 in the inbox", func() bool {
		ls := eventLines(t, cfg, "listen")
		return len(ls) > 0 && ls[len(ls)-1]["seq"] == float64(30)
	})
	l.end(t)
	ls := inboxLines(t, cfg, "listen")
	if len(ls) > 11 || ls[0]["kind"] != "dropped" || ls[len(ls)-1]["n"] != float64(30) {
		t.Fatalf("%d lines: first %v, last %v", len(ls), ls[0], ls[len(ls)-1])
	}
	if d := ls[0]["dropped"].(float64); int(d)+len(ls)-1 != 30 || ls[0]["n"] != float64(30-len(ls)+1) {
		t.Fatalf("the dropped line %v with %d lines after it", ls[0], len(ls)-1)
	}
}

// writeInbox writes inbox lines n from..to for session listen.
func writeInbox(t *testing.T, cfg string, from, to int) {
	t.Helper()
	dir := filepath.Join(cfg, "inbox")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "listen.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for n := from; n <= to; n++ {
		fmt.Fprintf(f, `{"n":%d,"kind":"event","seq":%d,"ws":"PA","at":1,"type":"question.asked","object":"PA-7","actor":"lead","line":"PA:%d question.asked PA-7 by lead"}`+"\n", n, n, n)
	}
}

// TestInboxListAndAck: baton inbox list prints every line; --new only those
// past the reader's offset; ack moves that reader's offset alone, to the
// last line or --through; a line still being written is not read.
func TestInboxListAndAck(t *testing.T) {
	cfg := newConfigDir(t)
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	writeInbox(t, cfg, 1, 3)
	in := func(args ...string) []string {
		return outLines(mustRun(t, append([]string{"--config-dir", cfg, "inbox"}, args...)...).stdout)
	}
	if got := in("list"); len(got) != 3 || !strings.Contains(got[0], `"n":1`) {
		t.Fatalf("list: %v", got)
	}
	if got := in("list", "--new"); len(got) != 3 {
		t.Fatalf("list --new before any ack: %v", got)
	}
	in("ack", "--through", "2")
	if got := in("list", "--new"); len(got) != 1 || !strings.Contains(got[0], `"n":3`) {
		t.Fatalf("list --new after ack --through 2: %v", got)
	}
	in("ack")
	if got := in("list", "--new"); len(got) != 0 {
		t.Fatalf("list --new after ack: %v", got)
	}
	if got := in("list", "--new", "--reader", "hook"); len(got) != 3 {
		t.Fatalf("another reader's list --new: %v", got)
	}
	writeInbox(t, cfg, 4, 4)
	f, err := os.OpenFile(filepath.Join(cfg, "inbox", "listen.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(f, `{"n":5,"kind":"ev`)
	f.Close()
	if got := in("list", "--new"); len(got) != 1 || !strings.Contains(got[0], `"n":4`) {
		t.Fatalf("list --new with a line half written: %v", got)
	}
	text := mustRun(t, "--config-dir", cfg, "inbox", "list", "--new", "--json=false")
	if strings.TrimSpace(text.stdout) != "PA:4 question.asked PA-7 by lead" {
		t.Fatalf("list in text: %q", text.stdout)
	}
}

// TestInboxFollow: baton inbox follow prints the reader's unread lines,
// then each line as it is appended, marking each read as it prints it, so
// a follow started again prints nothing twice.
func TestInboxFollow(t *testing.T) {
	cfg := newConfigDir(t)
	if err := os.MkdirAll(cfg, 0o700); err != nil {
		t.Fatal(err)
	}
	writeInbox(t, cfg, 1, 2)
	follow := func() (*syncBuffer, context.CancelFunc, chan struct{}) {
		ctx, cancel := context.WithCancel(context.Background())
		out, done := &syncBuffer{}, make(chan struct{})
		go func() {
			defer close(done)
			root := cli.NewRoot(out, &syncBuffer{})
			root.SetArgs([]string{"--config-dir", cfg, "inbox", "follow", "--every", "20ms"})
			_ = root.ExecuteContext(ctx)
		}()
		return out, cancel, done
	}
	out, cancel, done := follow()
	until(t, "the two unread lines", func() bool { return len(outLines(out.String())) == 2 })
	writeInbox(t, cfg, 3, 3)
	until(t, "the appended line", func() bool { return len(outLines(out.String())) == 3 })
	cancel()
	<-done
	writeInbox(t, cfg, 4, 4)
	out, cancel, done = follow()
	until(t, "line 4", func() bool { return len(outLines(out.String())) >= 1 })
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	if got := outLines(out.String()); len(got) != 1 || !strings.Contains(got[0], `"n":4`) {
		t.Fatalf("a follow started again printed %v", got)
	}
}

// TestListenThroughTheApp: on each engine, a listener holding the agent's
// session keeps a person's answer to the agent's decision in its inbox,
// with the answer's words verbatim, and baton inbox list --new prints it.
func TestListenThroughTheApp(t *testing.T) {
	testenv.ForEach(t, func(t *testing.T, eng store.Engine) {
		w := apitest.New(t, eng)
		impl := w.Agent("impl-1", "box-a", "implementer", apitest.WithBinding("off"))
		key := raiseFor(t, impl, 1)
		cfg := agentConfig(t, w, impl)
		b, err := os.ReadFile(filepath.Join(cfg, "session.json"))
		if err != nil {
			t.Fatal(err)
		}
		writePrivate(t, filepath.Join(cfg, "session-listen.json"), string(b))
		l := startListen(t, append([]string{"--config-dir", cfg, "listen"}, fast...)...)
		until(t, "the listener's first poll", func() bool { return strings.Contains(l.stderr.String(), "starting at each workspace's head") })
		time.Sleep(500 * time.Millisecond)
		answer(t, w, key, answerWords)
		var got map[string]any
		until(t, "the answer in the inbox", func() bool {
			for _, e := range eventLines(t, cfg, "listen") {
				if e["type"] == "decision.answered" {
					got = e
					return true
				}
			}
			return false
		})
		if r := l.end(t); r.code != 0 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
		if d, _ := got["data"].(map[string]any); d["text"] != answerWords || got["object"] != key || got["ws"] != "PA" {
			t.Fatalf("the inbox line: %v", got)
		}
		out := mustRun(t, "--config-dir", cfg, "inbox", "list", "--new").stdout
		if !strings.Contains(out, `"decision.answered"`) {
			t.Fatalf("inbox list --new: %s", out)
		}
	})
}

// TestListenRotatesBeforeSessionLife: a session kept --rotate-after is
// replaced with a new one before the server ends it, polls go on with the
// new one, and nothing it writes (the inbox, its state, the log) holds a
// token or is readable by others.
func TestListenRotatesBeforeSessionLife(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 2)}
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg, "--rotate-after", "2s", "--log", filepath.Join(cfg, "inbox", "listen.log"))...)
	until(t, "a poll with a second session", func() bool {
		_, polls := f.snapshot()
		return strings.Contains(strings.Join(polls, " "), "bt_s_listen2")
	})
	if r := l.end(t); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	starts, _ := f.snapshot()
	if gap := starts[1].at.Sub(starts[0].at); gap < 2*time.Second {
		t.Fatalf("replaced %s after it started; want --rotate-after", gap)
	}
	files, _ := filepath.Glob(filepath.Join(cfg, "inbox", "*"))
	if !strings.Contains(strings.Join(files, " "), "listen.jsonl") {
		t.Fatalf("no inbox to check among %v", files)
	}
	for _, p := range files {
		b, err := os.ReadFile(p)
		fi, _ := os.Stat(p)
		if err != nil || strings.Contains(string(b), "bt_s_") || strings.Contains(string(b), "bt_c_") ||
			runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0 {
			t.Fatalf("%s: %v, mode %v, holds a token: %q", p, err, fi.Mode(), b)
		}
	}
}

// TestInboxTornLine: a last line left half-written (a stop mid-write, a
// full disk) stays apart from the next event, which is kept whole.
func TestInboxTornLine(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 2)}
	cfg := enrolledConfig(t, f.URL)
	writeInbox(t, cfg, 1, 1)
	torn, err := os.OpenFile(filepath.Join(cfg, "inbox", "listen.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	torn.WriteString(`{"n":2,"kind":"event","seq":`)
	torn.Close()
	l := startListen(t, listenArgs(cfg)...)
	kept := func() []string { return outLines(mustRun(t, "--config-dir", cfg, "inbox", "list").stdout) }
	until(t, "event 2 in the inbox", func() bool { ls := kept(); return len(ls) > 0 && strings.Contains(ls[len(ls)-1], `"seq":2,`) })
	l.end(t)
	if ls := kept(); len(ls) != 3 || !strings.Contains(ls[1], `"n":2,"kind":"event","seq":1,`) {
		t.Fatalf("the inbox after a torn line: %q", ls)
	}
}

// TestListenSinkFailureKeepsCursor: when the inbox cannot be written, the
// cursor stays where it was, so the listener's next poll asks for the same
// events again and they reach the inbox once it can be written.
func TestListenSinkFailureKeepsCursor(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("an owner-read-only file is still writable here")
	}
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 2)}
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg)...)
	until(t, "event 2 in the inbox", func() bool { return len(eventLines(t, cfg, "listen")) == 2 })
	path := filepath.Join(cfg, "inbox", "listen.jsonl")
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.pages[1] = append(f.pages[1], seqs(3, 4))
	f.mu.Unlock()
	until(t, "a second refused write of events 3 and 4", func() bool {
		return strings.Count(l.stderr.String(), "permission denied") >= 2
	})
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	until(t, "events 3 and 4 in the inbox", func() bool { return len(eventLines(t, cfg, "listen")) == 4 })
	l.end(t)
	if ls := eventLines(t, cfg, "listen"); ls[2]["seq"] != float64(3) || ls[3]["seq"] != float64(4) {
		t.Fatalf("the inbox's events after the refused writes: %v", ls)
	}
}

// writeRaw appends lines, as given, to session listen's inbox.
func writeRaw(t *testing.T, cfg string, lines ...string) {
	t.Helper()
	dir := filepath.Join(cfg, "inbox")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(dir, "listen.jsonl"), strings.Join(lines, "\n")+"\n")
}

// heardLine is an event line n heard ago.
func heardLine(n int, ago time.Duration) string {
	return fmt.Sprintf(`{"n":%d,"kind":"event","seq":%d,"ws":"PA","line":"PA:%d","heard":%d}`, n, n, n, time.Now().Add(-ago).UnixMilli())
}

// TestInboxKeepsSevenDays: the next line written drops the lines heard
// more than 7 days before it, with a dropped line in their place; a
// leading dropped line, heard when it was written, does not make the
// oldest line look new after a restart.
func TestInboxKeepsSevenDays(t *testing.T) {
	const day = 24 * time.Hour
	for _, tc := range []struct {
		name  string
		lines []string
		// drop is the dropped line's dropped and n.
		drop, dropN, keptFrom int
	}{
		{"plain", []string{heardLine(1, 9*day), heardLine(2, 8*day), heardLine(3, day)}, 2, 2, 3},
		{"after a dropped line", []string{
			fmt.Sprintf(`{"n":2,"kind":"dropped","dropped":2,"line":"2 older lines were dropped","heard":%d}`, time.Now().UnixMilli()),
			heardLine(3, 9*day), heardLine(4, 8*day), heardLine(5, day)}, 4, 4, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newListenFake(t)
			f.pages[1] = [][]int{seqs(100, 100)}
			cfg := enrolledConfig(t, f.URL)
			writeRaw(t, cfg, tc.lines...)
			l := startListen(t, listenArgs(cfg)...)
			until(t, "event 100 in the inbox", func() bool {
				ls := eventLines(t, cfg, "listen")
				return len(ls) > 0 && ls[len(ls)-1]["seq"] == float64(100)
			})
			l.end(t)
			ls := inboxLines(t, cfg, "listen")
			if len(ls) != 3 || ls[0]["kind"] != "dropped" || ls[0]["dropped"] != float64(tc.drop) || ls[0]["n"] != float64(tc.dropN) ||
				ls[1]["n"] != float64(tc.keptFrom) {
				t.Fatalf("the inbox after a line heard 8 days on: %v", ls)
			}
		})
	}
}

// TestListenAccessSignInRetries: a session start refused for an Access
// sign-in, or any 401 but a revoked or unknown token, is tried again after
// --restart-every, doubling, with no revoked line; it starts once the
// refusal ends, with the same credentials.
func TestListenAccessSignInRetries(t *testing.T) {
	for _, code := range []string{"access_required", "page"} {
		t.Run(code, func(t *testing.T) { retriesOn(t, code) })
	}
}

func retriesOn(t *testing.T, code string) {
	f := newListenFake(t)
	f.refuse = code
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg)...)
	until(t, "three refused starts", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.refusals) >= 3 })
	f.mu.Lock()
	r := append([]time.Time(nil), f.refusals...)
	f.refuse = ""
	f.mu.Unlock()
	if g1, g2 := r[1].Sub(r[0]), r[2].Sub(r[1]); g1 < 250*time.Millisecond || g2 < 550*time.Millisecond {
		t.Fatalf("tried again after %s, then %s; want --restart-every (300ms), then twice it", g1, g2)
	}
	until(t, "a start once the refusal ended", func() bool { s, _ := f.snapshot(); return len(s) == 1 && s[0].auth == "bt_c_conn1" })
	l.end(t)
	for _, line := range inboxLines(t, cfg, "listen") {
		if line["kind"] == "revoked" {
			t.Fatalf("an Access sign-in parked it: %v", line)
		}
	}
}

// TestListenEpochGap: when the server's epoch changes, the listener writes
// a gap line, since the events between its cursor and the new head are not
// read, then goes on.
func TestListenEpochGap(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 2)}
	cfg := enrolledConfig(t, f.URL)
	l := startListen(t, listenArgs(cfg)...)
	until(t, "event 2 in the inbox", func() bool { return len(eventLines(t, cfg, "listen")) == 2 })
	f.mu.Lock()
	f.epoch = "ep2"
	f.mu.Unlock()
	until(t, "a gap line after event 2", func() bool {
		ls := inboxLines(t, cfg, "listen")
		return len(ls) == 3 && ls[2]["kind"] == "gap" && ls[2]["n"] == float64(3)
	})
	l.end(t)
}

// TestInboxNumbersGoOn: an inbox deleted between two runs goes on from the
// state file's line number; with the state file gone too, from past every
// reader's offset; never from 1 again.
func TestInboxNumbersGoOn(t *testing.T) {
	f := newListenFake(t)
	f.pages[1] = [][]int{seqs(1, 3)}
	cfg := enrolledConfig(t, f.URL)
	inbox := filepath.Join(cfg, "inbox", "listen.jsonl")
	runTo := func(seq int) []map[string]any {
		t.Helper()
		l := startListen(t, listenArgs(cfg)...)
		until(t, fmt.Sprintf("event %d in the inbox", seq), func() bool {
			ls := eventLines(t, cfg, "listen")
			return len(ls) > 0 && ls[len(ls)-1]["seq"] == float64(seq)
		})
		l.end(t)
		return inboxLines(t, cfg, "listen")
	}
	runTo(3)
	for _, tc := range []struct {
		name string
		gone []string
	}{
		{"the state file's", []string{inbox}},
		{"past the reader's offset", []string{inbox, filepath.Join(cfg, "inbox", "listen.state.json")}},
	} {
		if tc.name != "the state file's" {
			mustRun(t, "--config-dir", cfg, "inbox", "ack")
		}
		before := inboxLines(t, cfg, "listen")
		last := before[len(before)-1]["n"].(float64)
		seq := int(before[len(before)-1]["seq"].(float64)) + 1
		for _, p := range tc.gone {
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
		}
		f.mu.Lock()
		f.pages[1] = append(f.pages[1], seqs(seq, seq))
		f.mu.Unlock()
		if ls := runTo(seq); ls[0]["n"] != last+1 {
			t.Fatalf("%s: the first line after the inbox was deleted: %v; want n %v", tc.name, ls[0], last+1)
		}
	}
}
