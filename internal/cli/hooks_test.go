package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"baton/internal/cli"
)

// baton hooks install|uninstall|status claude-code (BAT-D110 A). Each test
// works in a temporary home and project; no real settings file is read.

// theirs is a settings file holding another tool's hooks and settings.
const theirs = `{
  "permissions": {"allow": ["Bash(go test:*)"]},
  "hooks": {
    "UserPromptSubmit": [
      {"hooks": [{"type": "command", "command": "lint-prompt && echo ok > /dev/null"}]}
    ],
    "PreToolUse": [
      {"matcher": "Bash", "hooks": [{"type": "command", "command": "guard.sh", "timeout": 5}]}
    ]
  },
  "model": "opus"
}
`

// hookCommands are the commands each event's hooks run, in order, each
// followed by its arguments, joined by spaces.
func hookCommands(t *testing.T, path string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for ev, hs := range hookEntries(t, path) {
		for _, h := range hs {
			out[ev] = append(out[ev], strings.Join(append([]string{h.Command}, h.Args...), " "))
		}
	}
	return out
}

// hookEntry is one hook as the settings file holds it.
type hookEntry struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// hookEntries are the hooks each event runs, in order.
func hookEntries(t *testing.T, path string) map[string][]hookEntry {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Hooks map[string][]struct {
			Hooks []hookEntry `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, b)
	}
	out := map[string][]hookEntry{}
	for ev, groups := range s.Hooks {
		for _, g := range groups {
			out[ev] = append(out[ev], g.Hooks...)
		}
	}
	return out
}

// otherKeys is the settings file's content without its hooks.
func otherKeys(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "hooks")
	return m
}

// TestHooksInstallMerges: install adds the four hooks beside another tool's,
// keeping that tool's hooks and settings byte for byte and a backup of the
// file; again it changes nothing; --dry-run writes nothing; status sees it.
func TestHooksInstallMerges(t *testing.T) {
	cfg, project := newConfigDir(t), t.TempDir()
	cli.SetHooksEnv(t, t.TempDir(), project)
	settings := filepath.Join(project, ".claude", "settings.local.json")
	if err := os.MkdirAll(filepath.Join(project, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	writePrivate(t, settings, theirs)
	hooks := func(args ...string) result {
		return mustRun(t, append([]string{"--config-dir", cfg, "hooks"}, args...)...)
	}

	dry := hooks("install", "claude-code", "--dry-run")
	if b, _ := os.ReadFile(settings); string(b) != theirs {
		t.Fatalf("--dry-run wrote the file:\n%s", b)
	}
	if !strings.Contains(dry.stdout, "+") || !strings.Contains(dry.stdout, `"SessionStart",`) {
		t.Fatalf("--dry-run printed no change:\n%s", dry.stdout)
	}
	if _, err := os.Stat(settings + ".baton.bak"); !os.IsNotExist(err) {
		t.Fatalf("--dry-run left a backup: %v", err)
	}

	hooks("install", "claude-code")
	got := hookCommands(t, settings)
	if got["UserPromptSubmit"][0] != "lint-prompt && echo ok > /dev/null" || !reflect.DeepEqual(got["PreToolUse"], []string{"guard.sh"}) {
		t.Fatalf("install changed another tool's hooks: %v", got)
	}
	if b, _ := os.ReadFile(settings); strings.Contains(string(b), `\u00`) || !strings.Contains(string(b), `"timeout": 5`) {
		t.Fatalf("install rewrote another tool's hooks:\n%s", b)
	}
	if want := map[string]any{"permissions": map[string]any{"allow": []any{"Bash(go test:*)"}}, "model": "opus"}; !reflect.DeepEqual(otherKeys(t, settings), want) {
		t.Fatalf("install changed other settings: %v", otherKeys(t, settings))
	}
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "PostToolUse", "Stop"} {
		cmds := got[ev]
		last := ""
		if len(cmds) > 0 {
			last = cmds[len(cmds)-1]
		}
		if !strings.Contains(last, "inbox read --hook "+ev+" --reader claude-code") || !strings.Contains(last, cfg) {
			t.Fatalf("%s's hooks: %v", ev, cmds)
		}
	}
	if b, _ := os.ReadFile(settings + ".baton.bak"); string(b) != theirs {
		t.Fatalf("the backup is not the file as it was:\n%s", b)
	}

	before, _ := os.ReadFile(settings)
	again := hooks("install", "claude-code")
	if after, _ := os.ReadFile(settings); string(after) != string(before) || !strings.Contains(again.stdout, "already") {
		t.Fatalf("a second install changed the file, or did not say so: %s", again.stdout)
	}
	if b, _ := os.ReadFile(settings + ".baton.bak"); string(b) != theirs {
		t.Fatalf("a second install replaced the backup:\n%s", b)
	}
	if st := hooks("status", "claude-code", "--json=false"); !strings.Contains(st.stdout, "SessionStart") || !strings.Contains(st.stdout, settings) {
		t.Fatalf("status: %s", st.stdout)
	}

	// Installed again for a configuration directory whose path needs
	// quoting: baton's hooks are replaced, not added, and the backup stays
	// the file before baton's hooks; uninstalled, the other tool's remain.
	spaced := filepath.Join(t.TempDir(), "Application Support", "baton")
	mustRun(t, "--config-dir", spaced, "hooks", "install", "claude-code")
	got = hookCommands(t, settings)
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "PostToolUse", "Stop"} {
		var mine []string
		for _, c := range got[ev] {
			if strings.Contains(c, "--reader claude-code") {
				mine = append(mine, c)
			}
		}
		if len(mine) != 1 || !strings.Contains(mine[0], "--config-dir "+spaced+" inbox read") {
			t.Fatalf("%s after a reinstall: %v", ev, mine)
		}
	}
	if b, _ := os.ReadFile(settings + ".baton.bak"); string(b) != theirs {
		t.Fatalf("a reinstall replaced the backup:\n%s", b)
	}
	mustRun(t, "--config-dir", spaced, "hooks", "uninstall", "claude-code")
	if got := hookCommands(t, settings); !reflect.DeepEqual(got, map[string][]string{"UserPromptSubmit": {"lint-prompt && echo ok > /dev/null"}, "PreToolUse": {"guard.sh"}}) {
		t.Fatalf("uninstall left %v", got)
	}
	if b, _ := os.ReadFile(settings + ".baton.bak"); string(b) != theirs {
		t.Fatalf("uninstall replaced the backup:\n%s", b)
	}
}

// TestHooksRemove: uninstall takes out only baton's hooks, even from a
// group it shares with another tool's, and leaves the rest as it was.
func TestHooksRemove(t *testing.T) {
	cfg, project := newConfigDir(t), t.TempDir()
	cli.SetHooksEnv(t, t.TempDir(), project)
	settings := filepath.Join(project, ".claude", "settings.local.json")
	mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code")
	// Another tool's hook added to baton's group, by hand.
	var m map[string]any
	b, _ := os.ReadFile(settings)
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	group := m["hooks"].(map[string]any)["Stop"].([]any)[0].(map[string]any)
	group["hooks"] = append(group["hooks"].([]any), map[string]any{"type": "command", "command": "notify-done"})
	b, _ = json.MarshalIndent(m, "", "  ")
	writePrivate(t, settings, string(b))

	mustRun(t, "--config-dir", cfg, "hooks", "uninstall", "claude-code")
	if got := hookCommands(t, settings); !reflect.DeepEqual(got, map[string][]string{"Stop": {"notify-done"}}) {
		t.Fatalf("uninstall left %v", got)
	}
	if st := mustRun(t, "--config-dir", cfg, "--json=false", "hooks", "status", "claude-code"); !strings.Contains(st.stdout, "not installed") {
		t.Fatalf("status after uninstall: %s", st.stdout)
	}
	if r := mustRun(t, "--config-dir", cfg, "hooks", "uninstall", "claude-code"); !strings.Contains(r.stdout, "not installed") {
		t.Fatalf("a second uninstall: %s", r.stdout)
	}
}

// TestHooksExecForm: each hook runs this program directly, with every word
// an argument as given, so a path holding spaces, quotes, $ or % reaches
// it unchanged on any platform; hooks in shell form, whose command line
// runs baton inbox read --hook as reader claude-code, are baton's too.
func TestHooksExecForm(t *testing.T) {
	odd := `it's "a" $HOME %PATH% dir`
	if runtime.GOOS == "windows" {
		odd = `it's a $HOME %PATH% dir`
	}
	cfg, project := filepath.Join(t.TempDir(), odd, "baton"), t.TempDir()
	cli.SetHooksEnv(t, t.TempDir(), project)
	settings := filepath.Join(project, ".claude", "settings.local.json")
	mustRun(t, "--config-dir", cfg, "--session", "listen-2", "hooks", "install", "claude-code", "--stop-without-waiter")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	got := hookEntries(t, settings)
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "PostToolUse", "Stop"} {
		want := hookEntry{"command", exe, []string{"--config-dir", cfg, "--session", "listen-2", "inbox", "read", "--hook", ev, "--reader", "claude-code"}}
		if ev == "Stop" {
			want.Args = append(want.Args, "--stop-without-waiter")
		}
		if len(got[ev]) != 1 || !reflect.DeepEqual(got[ev][0], want) {
			t.Fatalf("%s's hook: %+v, want %+v", ev, got[ev], want)
		}
	}

	shell := filepath.Join(t.TempDir(), "shell")
	if err := os.MkdirAll(filepath.Join(shell, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(shell, ".claude", "settings.local.json")
	writePrivate(t, legacy, `{"hooks": {
  "Stop": [{"hooks": [{"type": "command", "command": "'/opt/my baton/baton' --config-dir '/a b' inbox read --hook Stop --reader claude-code"}, {"type": "command", "command": "notify-done"}]}],
  "PostToolUse": [{"matcher": "*", "hooks": [{"type": "command", "command": "\"C:\\Program Files\\baton.exe\" --config-dir \"C:\\a b\" inbox read --hook PostToolUse --reader claude-code"}]}]
}}
`)
	if st := mustRun(t, "--config-dir", cfg, "hooks", "status", "claude-code", "--project", shell, "--json=false"); !strings.Contains(st.stdout, "settings.local.json, at Stop, PostToolUse.") {
		t.Fatalf("status of hooks in shell form: %s", st.stdout)
	}
	mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--project", shell)
	if got := hookCommands(t, legacy); len(got["Stop"]) != 2 || got["Stop"][0] != "notify-done" || len(got["PostToolUse"]) != 1 || !strings.HasPrefix(got["PostToolUse"][0], exe+" --config-dir ") {
		t.Fatalf("install over hooks in shell form: %v", got)
	}
	mustRun(t, "--config-dir", cfg, "hooks", "uninstall", "claude-code", "--project", shell)
	if got := hookCommands(t, legacy); !reflect.DeepEqual(got, map[string][]string{"Stop": {"notify-done"}}) {
		t.Fatalf("uninstall left %v", got)
	}
}

// TestHooksIndent: install keeps a settings file's indent, a tab or four
// spaces, so uninstall gives the file back byte for byte; the change it
// prints is against the file as read, so a line laid out anew shows.
func TestHooksIndent(t *testing.T) {
	cfg := newConfigDir(t)
	cli.SetHooksEnv(t, t.TempDir(), t.TempDir())
	settings := func(t *testing.T, content string) (string, string) {
		project := t.TempDir()
		p := filepath.Join(project, ".claude", "settings.local.json")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		writePrivate(t, p, content)
		return project, p
	}
	for name, indent := range map[string]string{"tab": "\t", "four spaces": "    "} {
		t.Run(name, func(t *testing.T) {
			was := strings.ReplaceAll("{\n\t\"model\": \"opus\",\n\t\"permissions\": {\n\t\t\"allow\": [\n\t\t\t\"Bash(go test:*)\"\n\t\t]\n\t}\n}\n", "\t", indent)
			project, p := settings(t, was)
			if dry := mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--project", project, "--dry-run"); strings.Contains(dry.stdout, "\n- ") {
				t.Fatalf("the change removes lines from a file it only adds to:\n%s", dry.stdout)
			}
			mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--project", project)
			if b, _ := os.ReadFile(p); !strings.Contains(string(b), "\n"+indent+"\"model\": \"opus\",\n") || !strings.Contains(string(b), "\n"+indent+"\"hooks\": {\n"+indent+indent+"\"SessionStart\": [\n") {
				t.Fatalf("install did not keep the indent %q:\n%s", indent, b)
			}
			mustRun(t, "--config-dir", cfg, "hooks", "uninstall", "claude-code", "--project", project)
			if b, _ := os.ReadFile(p); string(b) != was {
				t.Fatalf("uninstall gave back\n%s\nnot\n%s", b, was)
			}
		})
	}
	t.Run("one line", func(t *testing.T) {
		project, _ := settings(t, `{"model": "opus"}`+"\n")
		if dry := mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--project", project, "--dry-run"); !strings.Contains(dry.stdout, "\n- {\"model\": \"opus\"}\n") {
			t.Fatalf("the change does not show the line laid out anew:\n%s", dry.stdout)
		}
	})
}

// TestHooksInstallTargets: --project DIR and --user choose the file; a file
// that is not a JSON object is refused and left as it was.
func TestHooksInstallTargets(t *testing.T) {
	cfg, home, project := newConfigDir(t), t.TempDir(), t.TempDir()
	cli.SetHooksEnv(t, home, t.TempDir())
	mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--user")
	if got := hookCommands(t, filepath.Join(home, ".claude", "settings.json")); len(got["SessionStart"]) != 1 {
		t.Fatalf("--user: %v", got)
	}
	mustRun(t, "--config-dir", cfg, "--session", "listen-2", "hooks", "install", "claude-code", "--project", project)
	cmd := hookCommands(t, filepath.Join(project, ".claude", "settings.local.json"))["UserPromptSubmit"][0]
	if !strings.Contains(cmd, "--session listen-2") {
		t.Fatalf("--session is not carried into the hook: %s", cmd)
	}
	// --stop-without-waiter goes on the Stop hook only; installed again
	// without it, it comes off.
	strict := filepath.Join(t.TempDir(), "strict")
	mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--project", strict, "--stop-without-waiter")
	if got := hookCommands(t, filepath.Join(strict, ".claude", "settings.local.json")); !strings.HasSuffix(got["Stop"][0], " --stop-without-waiter") || strings.Contains(got["PostToolUse"][0], "waiter") {
		t.Fatalf("--stop-without-waiter: %v", got)
	}
	mustRun(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--project", strict)
	if got := hookCommands(t, filepath.Join(strict, ".claude", "settings.local.json")); len(got["Stop"]) != 1 || strings.Contains(got["Stop"][0], "waiter") {
		t.Fatalf("installed again without --stop-without-waiter: %v", got)
	}
	for _, bad := range []string{"[1,2]", `{"hooks": []}`, `{"hooks": {"Stop": {}}}`, "{not json"} {
		p := filepath.Join(t.TempDir(), ".claude", "settings.local.json")
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		writePrivate(t, p, bad)
		r := run(t, "--config-dir", cfg, "hooks", "install", "claude-code", "--project", filepath.Dir(filepath.Dir(p)))
		if b, _ := os.ReadFile(p); r.code == 0 || string(b) != bad {
			t.Fatalf("%s: exit %d, file now %s", bad, r.code, b)
		}
	}
	if r := run(t, "--config-dir", cfg, "hooks", "install", "cursor"); r.code == 0 || !strings.Contains(r.stderr, "inbox read --hook") {
		t.Fatalf("another harness: exit %d, %s", r.code, r.stderr)
	}
}
