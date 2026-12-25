package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"baton/internal/api"
	"baton/internal/cli"
)

const (
	lostClaim = "PA-7 taken over at 10:42 by impl-2 on box-b: stop, and read its snapshot."
	notMoved  = "PA-8: not moved since you worked on it in in-progress: move it, or release it."
)

// withNotices answers a success as the server does: its JSON, with the
// session's notices as its last member.
func withNotices(w http.ResponseWriter, v any, texts ...string) {
	b, _ := json.Marshal(v)
	if len(texts) > 0 {
		n, _ := json.Marshal(texts)
		b = append(append(append(b[:len(b)-1], `,"notices":`...), n...), '}')
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// TestCommandsSayTheirNotices (guards cli_notices_shown and
// cli_notices_once): a command that reads a reply itself says the reply's
// notices on standard error, one that prints the reply whole does not say
// them again, and a command that fails after such a reply says them too.
func TestCommandsSayTheirNotices(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	said := "baton: notice: " + lostClaim + "\nbaton: notice: 2 more had no room in the reply: read what waits on you with baton needs.\n"
	f.answer = func(w http.ResponseWriter, r seen) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.Path, "/v1/sessions/") {
			withNotices(w, api.SessionGetOut{Session: api.SessionDetail{SessionView: api.SessionView{ID: "s_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", Actor: "impl-1", Kind: "agent"}}}, lostClaim, "+2")
			return
		}
		withNotices(w, map[string]any{"ok": true}, lostClaim, "+2")
	}
	r := mustRun(t, "--config-dir", cfg, "session", "show")
	if r.stderr != said {
		t.Errorf("session show, which reads the reply itself, says %q; want %q", r.stderr, said)
	}
	r = mustRun(t, "--config-dir", cfg, "call", "ticket.get", "key=PA-7")
	if !strings.Contains(r.stdout, lostClaim) || r.stderr != "" {
		t.Errorf("baton call prints the reply %q and says %q beside it; want the notice in the reply alone", r.stdout, r.stderr)
	}
	r = run(t, "--config-dir", cfg, "needs")
	if r.code == 0 || !strings.HasPrefix(r.stderr, said) {
		t.Errorf("baton needs, on a reply it cannot read: exit %d, %q; want its error after %q", r.code, r.stderr, said)
	}
}

// TestWaitSaysNoticesAsTheyCome (guards cli_notices_shown and
// cli_notices_once): a notice that a poll without events brings is said at
// once, not when the wait ends, and one that every poll carries is said
// once.
func TestWaitSaysNoticesAsTheyCome(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	polls, during := 0, ""
	var said syncBuffer
	f.answer = func(w http.ResponseWriter, r seen) {
		if r.Path != "/v1/events" {
			writeProblem(w, 404, map[string]any{"code": "not_found"})
			return
		}
		polls++
		switch {
		case polls <= 3:
			withNotices(w, map[string]any{"epoch": "e1", "events": []any{}, "next_after": "PA:5", "has_more": false}, notMoved)
		default:
			// The wait goes on: what the polls brought is said by now.
			during = said.String()
			writeProblem(w, 401, map[string]any{"code": "session_ended", "detail": "The session ended."})
		}
	}
	root := cli.NewRoot(io.Discard, &said)
	root.SetArgs([]string{"--config-dir", cfg, "wait", "--timeout", "1m"})
	_ = root.ExecuteContext(context.Background())
	if polls < 4 || strings.Count(said.String(), notMoved) != 1 || !strings.Contains(during, notMoved) {
		t.Errorf("after %d polls the wait says %q, and %q by its last; want the notice once, before its last poll", polls, said.String(), during)
	}
}

// TestDownloadIsNoNotice: a downloaded file that reads as a reply with
// notices is a file someone attached: none of its words are said as Baton's.
func TestDownloadIsNoNotice(t *testing.T) {
	f := newFake(t)
	cfg := waitConfig(t, f.URL, "bt_s_session1", "")
	f.answerWith(fileAt([]byte(`{"notices":["PA-7: stop."]}`), "application/json", etagOf([]byte(`{"notices":["PA-7: stop."]}`))))
	if r := inDir(t, t.TempDir(), "--config-dir", cfg, "download", "PA-7", fileID); r.code != 0 || r.stderr != "" {
		t.Errorf("baton download: exit %d, %q; want nothing said beside the file", r.code, r.stderr)
	}
}

// TestHookShowsNotices (guards hook_notices and hook_notices_once): what a
// renewal's replies tell the session is added to the agent's context: by
// the main conversation's next hook when a subagent's tool call heard it,
// with no inbox at all, and again only after an hour when every reply
// carries it.
func TestHookShowsNotices(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	due := []string{lostClaim, notMoved}
	f.answer = func(w http.ResponseWriter, r seen) {
		if r.Method == http.MethodGet && r.Path == "/v1/workspaces/PA/tickets" {
			withNotices(w, api.TicketListOut{Tickets: []api.TicketRow{{Key: "PA-8", Holder: "me"}}, Total: 1}, due...)
			due = []string{notMoved} // the lost claim is told once
			return
		}
		withNotices(w, api.ClaimRenewOut{Renewed: []string{"PA-8"}}, due...)
	}
	hook := func(event, stdin string) string {
		t.Helper()
		r := runIn(t, strings.NewReader(stdin), "--config-dir", cfg, "inbox", "read", "--hook", event, "--reader", "claude-code")
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("%s: exit %d, %q", event, r.code, r.stderr)
		}
		if r.stdout == "" {
			return ""
		}
		var out struct {
			HookSpecificOutput struct{ HookEventName, AdditionalContext string }
		}
		if err := json.Unmarshal([]byte(r.stdout), &out); err != nil || out.HookSpecificOutput.HookEventName != event {
			t.Fatalf("%s prints %q: %v", event, r.stdout, err)
		}
		return out.HookSpecificOutput.AdditionalContext
	}
	minuteOn := func() {
		t.Helper()
		ago := time.Now().Add(-61 * time.Second)
		if err := os.Chtimes(filepath.Join(cfg, "inbox", "session.renewed"), ago, ago); err != nil {
			t.Fatal(err)
		}
	}
	if got := hook("PostToolUse", `{"agent_id":"sub-1"}`); got != "" {
		t.Errorf("a subagent's hook shows %q; want it left for the main conversation", got)
	}
	want := "Baton tells you:\n" + lostClaim + "\n" + notMoved + "\n"
	if got := hook("UserPromptSubmit", "{}"); got != want {
		t.Errorf("the main conversation's next hook shows %q; want %q", got, want)
	}
	minuteOn()
	if got := hook("PostToolUse", "{}"); got != "" {
		t.Errorf("a minute on, the notice every reply carries is shown again: %q", got)
	}
	// An hour on, it stands still: the agent is told again, and of nothing
	// that was told once.
	p := filepath.Join(cfg, "inbox", "session.notices-shown.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var shown map[string]int64
	if err := json.Unmarshal(b, &shown); err != nil || shown[notMoved] == 0 {
		t.Fatalf("%s holds %q: %v", p, b, err)
	}
	for n := range shown {
		shown[n] -= time.Hour.Milliseconds()
	}
	b, _ = json.Marshal(shown)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	minuteOn()
	if got, want := hook("PostToolUse", "{}"), "Baton tells you:\n"+notMoved+"\n"; got != want {
		t.Errorf("an hour on the hook shows %q; want %q", got, want)
	}
}

// TestHookNoticesAtStop: a notice a subagent's tool call heard keeps the
// main conversation from stopping, once, and is kept for the session that
// heard it, in a file only its owner reads. Baton's inbox failing blocks no
// stop on its own.
func TestHookNoticesAtStop(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "--session", "impl", "session", "start", "--role", "PA=implementer")
	f.answer = func(w http.ResponseWriter, r seen) {
		withNotices(w, api.TicketListOut{}, lostClaim, "+2")
	}
	hook := func(session, event, stdin string) result {
		t.Helper()
		args := []string{"--config-dir", cfg, "inbox", "read", "--hook", event, "--reader", "claude-code", "--stop-without-waiter"}
		if session != "" {
			args = append(args, "--session", session)
		}
		return runIn(t, strings.NewReader(stdin), args...)
	}
	if r := hook("impl", "PostToolUse", `{"agent_id":"sub-1"}`); r.stdout != "" {
		t.Fatalf("a subagent's hook shows %q", r.stdout)
	}
	kept, _ := filepath.Glob(filepath.Join(cfg, "inbox", "impl.notices.*"))
	if len(kept) != 1 {
		t.Fatalf("the kept notices: %q; want one file", kept)
	}
	if fi, err := os.Stat(kept[0]); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("the kept notices: %v, %v; want a file of mode 0600", fi, err)
	}
	const armed = `{"background_tasks":[{"command":"baton inbox follow"}]}`
	if r := hook("", "Stop", armed); r.stdout != "" {
		t.Errorf("another session's stop shows %q", r.stdout)
	}
	if r := hook("impl", "Stop", `{"stop_hook_active":true}`); r.stdout != "" {
		t.Errorf("a stop already continuing shows %q", r.stdout)
	}
	want := `{"decision":"block","reason":"Baton tells you:\n` + lostClaim + `\n2 more had no room in the reply: read what waits on you with baton needs.\n"}` + "\n"
	if r := hook("impl", "Stop", armed); r.stdout != want {
		t.Errorf("the stop prints %q; want %q", r.stdout, want)
	}
	if r := hook("impl", "Stop", armed); r.stdout != "" {
		t.Errorf("the next stop prints %q; want nothing", r.stdout)
	}
	writePrivate(t, filepath.Join(cfg, "inbox", "impl.claude-code.offset"), "not a number")
	if r := hook("impl", "Stop", `{"background_tasks":[]}`); r.stdout != "" || r.stderr == "" {
		t.Errorf("a stop whose inbox cannot be read prints %q, %q; want its reason on standard error alone", r.stdout, r.stderr)
	}
}

// noOutput refuses each write, as the pipe of a session that has gone does.
type noOutput struct{}

func (noOutput) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

// TestHookNoticesOutliveAFailedHook: a notice a hook took and could not
// print is shown by the next hook a minute on, once, and by none before,
// since the hook that took it may still be printing it.
func TestHookNoticesOutliveAFailedHook(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	f.answer = func(w http.ResponseWriter, r seen) { withNotices(w, api.TicketListOut{}, lostClaim) }
	args := []string{"--config-dir", cfg, "inbox", "read", "--hook", "PostToolUse", "--reader", "claude-code"}
	keptAMinute := func() {
		t.Helper()
		kept, _ := filepath.Glob(filepath.Join(cfg, "inbox", "session.notices.*"))
		if len(kept) != 1 {
			t.Fatalf("kept: %q; want the notice's one file", kept)
		}
		ago := time.Now().Add(-61 * time.Second)
		if err := os.Chtimes(kept[0], ago, ago); err != nil {
			t.Fatal(err)
		}
	}
	runIn(t, strings.NewReader(`{"agent_id":"sub-1"}`), args...) // it hears the notice, and leaves it
	keptAMinute()
	var errb strings.Builder
	root := cli.NewRoot(noOutput{}, &errb)
	root.SetIn(strings.NewReader("{}"))
	root.SetArgs(args)
	if err := root.Execute(); err != nil || !strings.Contains(errb.String(), "broken pipe") {
		t.Fatalf("a hook that cannot print: %v, %q; want exit 0 and why on standard error", err, errb.String())
	}
	next := func() string {
		t.Helper()
		r := runIn(t, strings.NewReader("{}"), args...)
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("exit %d, %q", r.code, r.stderr)
		}
		return r.stdout
	}
	if got := next(); got != "" {
		t.Errorf("a hook within the minute shows %q; want it left to the one that took it", got)
	}
	keptAMinute()
	if got := next(); !strings.Contains(got, lostClaim) {
		t.Errorf("a minute on the hook shows %q; want %q", got, lostClaim)
	}
	if left, _ := filepath.Glob(filepath.Join(cfg, "inbox", "session.notices.*")); len(left) != 0 {
		t.Errorf("shown, the notice is still kept: %q", left)
	}
}

// TestHookShowsTwentyNotices: a hook shows the oldest twenty of the notices
// kept one a file, and the next hook the rest; a file is shown whole, so one
// holding more loses none.
func TestHookShowsTwentyNotices(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	if err := os.MkdirAll(filepath.Join(cfg, "inbox"), 0o700); err != nil {
		t.Fatal(err)
	}
	keep := func(file int, notices ...int) {
		var b strings.Builder
		for _, n := range notices {
			fmt.Fprintf(&b, "%q\n", fmt.Sprintf("PA-%d taken over.", n))
		}
		writePrivate(t, filepath.Join(cfg, "inbox", fmt.Sprintf("session.notices.%d-1", 1_000_000_000_000_000_000+file)), b.String())
	}
	var many []int
	for n := range 25 {
		keep(n, 100+n)
		many = append(many, 200+n)
	}
	keep(30, many...)
	for _, want := range [][2]int{{100, 119}, {120, 224}, {0, 0}} {
		r := runIn(t, strings.NewReader("{}"), "--config-dir", cfg, "inbox", "read", "--hook", "UserPromptSubmit", "--reader", "claude-code")
		for n := 100; n < 225; n++ {
			if n == 125 {
				n = 200
			}
			due := n >= want[0] && n <= want[1]
			if got := strings.Count(r.stdout, fmt.Sprintf("PA-%d taken over.", n)); got != 0 && !due || got != 1 && due {
				t.Errorf("the hook that shows PA-%d to PA-%d shows PA-%d %d times", want[0], want[1], n, got)
			}
		}
	}
}

// TestHooksAtOnceShareNotices: hooks of parallel tool calls show each kept
// notice once between them, at most twenty each, and lose none: one kept
// over a minute too, whose age says that whoever took it left it behind.
func TestHooksAtOnceShareNotices(t *testing.T) {
	f := newFake(t)
	cfg := enrolledConfig(t, f.URL)
	mustRun(t, "--config-dir", cfg, "session", "start", "--role", "PA=implementer")
	const hooks, notices, most = 8, 60, 20
	if err := os.MkdirAll(filepath.Join(cfg, "inbox"), 0o700); err != nil {
		t.Fatal(err)
	}
	for n := range notices {
		line := fmt.Sprintf("%q\n", fmt.Sprintf("PA-%d taken over.", 100+n))
		file, ago := filepath.Join(cfg, "inbox", fmt.Sprintf("session.notices.%d-1", 1_000_000_000_000_000_000+n)), time.Now().Add(-2*time.Minute)
		writePrivate(t, file, line)
		if err := os.Chtimes(file, ago, ago); err != nil {
			t.Fatal(err)
		}
	}
	got := make(chan string, hooks)
	for range hooks {
		go func() {
			var out, errb strings.Builder
			root := cli.NewRoot(&out, &errb)
			root.SetIn(strings.NewReader("{}"))
			root.SetArgs([]string{"--config-dir", cfg, "inbox", "read", "--hook", "UserPromptSubmit", "--reader", "claude-code"})
			_ = root.Execute()
			got <- out.String() + errb.String()
		}()
	}
	var all strings.Builder
	for range hooks {
		one := <-got
		if n := strings.Count(one, "taken over."); n > most {
			t.Errorf("one hook shows %d notices; want at most %d", n, most)
		}
		all.WriteString(one)
	}
	for n := range notices {
		if text := fmt.Sprintf("PA-%d taken over.", 100+n); strings.Count(all.String(), text) != 1 {
			t.Errorf("%q is shown %d times", text, strings.Count(all.String(), text))
		}
	}
}
