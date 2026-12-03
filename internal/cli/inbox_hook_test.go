package cli_test

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// baton inbox wait and baton inbox read (BAT-D110 A): the local waiter, and
// what a harness's hook injects.

// offsetOf is the reader's offset file's content, "" when there is none.
func offsetOf(t *testing.T, cfg, reader string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg, "inbox", "listen."+reader+".offset"))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// TestInboxWait: baton inbox wait prints only the lines past the reader's
// offset and marks them read; with none it waits for the next line, and at
// its timeout exits 8 having printed nothing.
func TestInboxWait(t *testing.T) {
	cfg := newConfigDir(t)
	writeInbox(t, cfg, 1, 3)
	in := func(args ...string) result {
		return run(t, append([]string{"--config-dir", cfg, "inbox"}, args...)...)
	}
	in("ack", "--through", "2")
	r := in("wait", "--timeout", "5s", "--every", "20ms")
	if got := outLines(r.stdout); r.code != 0 || len(got) != 1 || !strings.Contains(got[0], `"n":3`) {
		t.Fatalf("wait with line 3 unread: exit %d, %q", r.code, r.stdout)
	}
	if got := offsetOf(t, cfg, "default"); got != "3" {
		t.Fatalf("the offset after wait is %q, want 3", got)
	}
	if r := in("wait", "--timeout", "150ms", "--every", "20ms"); r.code != 8 || r.stdout != "" {
		t.Fatalf("wait with nothing unread: exit %d, %q", r.code, r.stdout)
	}
	go func() {
		time.Sleep(150 * time.Millisecond)
		writeInbox(t, cfg, 4, 4)
	}()
	r = in("wait", "--timeout", "5s", "--every", "20ms", "--json=false")
	if strings.TrimSpace(r.stdout) != "PA:4 question.asked PA-7 by lead" || r.code != 0 {
		t.Fatalf("wait for the next line: exit %d, %q", r.code, r.stdout)
	}
	if got := outLines(in("wait", "--reader", "other", "--timeout", "1s").stdout); len(got) != 4 {
		t.Fatalf("another reader's wait: %v", got)
	}
}

// hookOut is what a hook printed, as Claude Code reads it.
type hookOut struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	Specific struct {
		Event   string `json:"hookEventName"`
		Context string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
}

func parseHook(t *testing.T, s string) hookOut {
	t.Helper()
	var h hookOut
	if err := json.Unmarshal([]byte(s), &h); err != nil {
		t.Fatalf("hook output is not JSON: %v\n%s", err, s)
	}
	return h
}

// TestInboxHookOutputs: baton inbox read --hook EVENT prints the unread
// lines in the shape each Claude Code event reads, marks them read, and
// prints nothing when there is nothing; any other event gets plain text.
func TestInboxHookOutputs(t *testing.T) {
	cfg := newConfigDir(t)
	hook := func(stdin, event string) result {
		var in io.Reader = strings.NewReader(stdin)
		return runIn(t, in, "--config-dir", cfg, "inbox", "read", "--hook", event, "--reader", "claude-code")
	}
	if r := hook("{}", "SessionStart"); r.code != 0 || r.stdout != "" {
		t.Fatalf("SessionStart with no inbox: exit %d, %q", r.code, r.stdout)
	}
	writeInbox(t, cfg, 1, 2)
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "PostToolUse"} {
		r := hook(`{"hook_event_name":"`+event+`"}`, event)
		h := parseHook(t, r.stdout)
		if r.code != 0 || h.Specific.Event != event || !strings.Contains(h.Specific.Context, "PA:1 question.asked PA-7 by lead\nPA:2 question.asked PA-7 by lead") || h.Decision != "" {
			t.Fatalf("%s: exit %d, %q", event, r.code, r.stdout)
		}
		if got := offsetOf(t, cfg, "claude-code"); got != "2" {
			t.Fatalf("%s left the offset at %q, want 2", event, got)
		}
		if r := hook("{}", event); r.code != 0 || r.stdout != "" {
			t.Fatalf("%s again: exit %d, %q", event, r.code, r.stdout)
		}
		if err := os.Remove(filepath.Join(cfg, "inbox", "listen.claude-code.offset")); err != nil {
			t.Fatal(err)
		}
	}
	// Plain text for any other hook system.
	if r := hook("", "any"); r.code != 0 || !strings.Contains(r.stdout, "PA:2 question.asked PA-7 by lead\n") || strings.HasPrefix(r.stdout, "{") {
		t.Fatalf("a plain hook: exit %d, %q", r.code, r.stdout)
	}
	// Plain read: prints and acks, for the wake contract's between steps.
	writeInbox(t, cfg, 3, 3)
	if r := run(t, "--config-dir", cfg, "inbox", "read", "--reader", "claude-code", "--json=false"); strings.TrimSpace(r.stdout) != "PA:3 question.asked PA-7 by lead" {
		t.Fatalf("read: exit %d, %q", r.code, r.stdout)
	}
	if got := offsetOf(t, cfg, "claude-code"); got != "3" {
		t.Fatalf("read left the offset at %q", got)
	}

	// A subagent's tool call leaves the lines for the main conversation.
	writeInbox(t, cfg, 4, 4)
	if r := hook(`{"agent_id":"a1","agent_type":"Explore"}`, "PostToolUse"); r.code != 0 || r.stdout != "" || offsetOf(t, cfg, "claude-code") != "3" {
		t.Fatalf("PostToolUse in a subagent: exit %d, %q, offset %s", r.code, r.stdout, offsetOf(t, cfg, "claude-code"))
	}
	// Stop: blocks on unread lines and marks them read.
	r := hook(`{"stop_hook_active":false,"background_tasks":[]}`, "Stop")
	if h := parseHook(t, r.stdout); r.code != 0 || h.Decision != "block" || !strings.Contains(h.Reason, "PA:4 question.asked") {
		t.Fatalf("Stop with a line unread: exit %d, %q", r.code, r.stdout)
	}
	if got := offsetOf(t, cfg, "claude-code"); got != "4" {
		t.Fatalf("Stop left the offset at %q", got)
	}
	// Stop already continuing: never blocks again, and leaves the lines.
	writeInbox(t, cfg, 5, 5)
	if r := hook(`{"stop_hook_active":true,"background_tasks":[]}`, "Stop"); r.code != 0 || r.stdout != "" || offsetOf(t, cfg, "claude-code") != "4" {
		t.Fatalf("Stop with stop_hook_active: exit %d, %q", r.code, r.stdout)
	}
	if err := os.WriteFile(filepath.Join(cfg, "inbox", "listen.claude-code.offset"), []byte("5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Stop with nothing unread lets the session stop, waiter or none. With
	// --stop-without-waiter it asks for a waiter when none is armed, never
	// while stop_hook_active is set, and lets it stop with no task list.
	armed := `{"stop_hook_active":false,"background_tasks":[{"id":"t1","type":"monitor","status":"running","command":"baton inbox follow"}]}`
	none := `{"stop_hook_active":false,"background_tasks":[{"id":"t2","type":"shell","status":"running","command":"tail -f log"}]}`
	strict := func(stdin string) result {
		return runIn(t, strings.NewReader(stdin), "--config-dir", cfg, "inbox", "read", "--hook", "Stop", "--reader", "claude-code", "--stop-without-waiter")
	}
	for name, r := range map[string]result{"armed": hook(armed, "Stop"), "no waiter": hook(none, "Stop"), "armed, strict": strict(armed),
		"strict, continuing": strict(`{"stop_hook_active":true,"background_tasks":[]}`), "strict, no task list": strict(`{"stop_hook_active":false}`)} {
		if r.code != 0 || r.stdout != "" {
			t.Fatalf("Stop, %s: exit %d, %q", name, r.code, r.stdout)
		}
	}
	r = strict(none)
	if h := parseHook(t, r.stdout); r.code != 0 || h.Decision != "block" || !strings.Contains(h.Reason, "baton inbox follow") {
		t.Fatalf("Stop with --stop-without-waiter and no waiter armed: exit %d, %q", r.code, r.stdout)
	}
	// An input it cannot read (cut off at hookInputMax) shows nothing and
	// leaves the lines, since it may be a subagent's.
	writeInbox(t, cfg, 6, 6)
	for _, event := range []string{"PostToolUse", "Stop"} {
		if r := hook(`{"agent_id":"a1","tool_response":"cut`, event); r.code != 0 || r.stdout != "" || r.stderr == "" || offsetOf(t, cfg, "claude-code") != "5" {
			t.Fatalf("%s with an unreadable input: exit %d, %q, offset %s", event, r.code, r.stdout, offsetOf(t, cfg, "claude-code"))
		}
	}
}

// TestInboxHookCapped: a hook shows at most 20 lines, marks only those read,
// and says how many more wait.
func TestInboxHookCapped(t *testing.T) {
	cfg := newConfigDir(t)
	writeInbox(t, cfg, 1, 25)
	r := runIn(t, strings.NewReader("{}"), "--config-dir", cfg, "inbox", "read", "--hook", "UserPromptSubmit")
	h := parseHook(t, r.stdout)
	if !strings.Contains(h.Specific.Context, "PA:20 question.asked") || strings.Contains(h.Specific.Context, "PA:21 question.asked") || !strings.Contains(h.Specific.Context, "5 more") {
		t.Fatalf("capped: %q", h.Specific.Context)
	}
	if got := offsetOf(t, cfg, "default"); got != "20" {
		t.Fatalf("capped offset %q, want 20", got)
	}
	// Long lines: at most 4000 bytes, so two of three 1500-byte lines.
	big, line := newConfigDir(t), `{"n":N,"kind":"event","line":"`+strings.Repeat("x", 1500)+`"}`+"\n"
	if err := os.MkdirAll(filepath.Join(big, "inbox"), 0o700); err != nil {
		t.Fatal(err)
	}
	writePrivate(t, filepath.Join(big, "inbox", "listen.jsonl"), strings.Replace(line, "N", "1", 1)+strings.Replace(line, "N", "2", 1)+strings.Replace(line, "N", "3", 1))
	if r = runIn(t, strings.NewReader("{}"), "--config-dir", big, "inbox", "read", "--hook", "UserPromptSubmit"); offsetOf(t, big, "default") != "2" || !strings.Contains(r.stdout, "1 more") {
		t.Fatalf("capped by bytes: offset %q, %q", offsetOf(t, big, "default"), r.stdout)
	}
}

// TestInboxHookNeverFails: whatever goes wrong, a hook exits 0 with nothing
// on standard output, and says why on standard error, so it never blocks a
// prompt or fails a session's start.
func TestInboxHookNeverFails(t *testing.T) {
	cfg := newConfigDir(t)
	writeInbox(t, cfg, 1, 1)
	if err := os.WriteFile(filepath.Join(cfg, "inbox", "listen.default.offset"), []byte("not a number"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirInbox := newConfigDir(t)
	if err := os.MkdirAll(filepath.Join(dirInbox, "inbox", "listen.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"a corrupt offset":   {"--config-dir", cfg},
		"a bad reader":       {"--config-dir", cfg, "--reader", "Not A Reader"},
		"a bad session":      {"--config-dir", cfg, "--session", "Bad Session"},
		"an unreadable file": {"--config-dir", dirInbox},
	} {
		for _, event := range []string{"SessionStart", "UserPromptSubmit", "Stop"} {
			r := runIn(t, strings.NewReader("{}"), append(args, "inbox", "read", "--hook", event)...)
			if r.code != 0 || r.stdout != "" || r.stderr == "" {
				t.Errorf("%s, %s: exit %d, stdout %q, stderr %q", name, event, r.code, r.stdout, r.stderr)
			}
		}
	}
	// Standard input left open, as a terminal leaves it, does not hold it.
	pr, pw := io.Pipe()
	defer pw.Close()
	start := time.Now()
	r := runIn(t, pr, "--config-dir", newConfigDir(t), "inbox", "read", "--hook", "Stop")
	if r.code != 0 || time.Since(start) > 4*time.Second {
		t.Fatalf("Stop with stdin open: exit %d after %v", r.code, time.Since(start))
	}
}
