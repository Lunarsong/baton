package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// baton hooks (BAT-D110 A): Claude Code hooks that read the inbox baton
// listen keeps, merged into a settings file beside any other hooks.
const (
	// hooksReader is the inbox reader the hooks read as, so a Monitor's
	// follow and the hooks each see every line.
	hooksReader = "claude-code"
	// hooksTimeout is each hook's limit in seconds, as Claude Code reads it.
	hooksTimeout = 10
)

// hooksEvents are the events the hooks run at, in the order they are added.
var hooksEvents = []string{"SessionStart", "UserPromptSubmit", "PostToolUse", "Stop"}

// hooksHome and hooksCwd are the user's home directory and the directory
// baton hooks runs in. Tests replace them.
var (
	hooksHome = os.UserHomeDir
	hooksCwd  = os.Getwd
)

// jsonMember is one member of a JSON object, kept as written.
type jsonMember struct {
	key string
	val json.RawMessage
}

// jsonObject is a JSON object whose members keep their order and bytes.
type jsonObject []jsonMember

func parseObject(b []byte) (jsonObject, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := t.(json.Delim); !ok || d != '{' {
		return nil, errors.New("not a JSON object")
	}
	o := jsonObject{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		o = append(o, jsonMember{t.(string), v})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("more than one JSON value")
	}
	return o, nil
}

func (o jsonObject) get(key string) (json.RawMessage, bool) {
	for _, f := range o {
		if f.key == key {
			return f.val, true
		}
	}
	return nil, false
}

// set returns the jsonObject with key's value replaced, or appended; a nil
// value removes the key. It never changes o.
func (o jsonObject) set(key string, v json.RawMessage) jsonObject {
	out := make(jsonObject, 0, len(o)+1)
	found := false
	for _, f := range o {
		if f.key == key {
			found = true
			if v == nil {
				continue
			}
			f.val = v
		}
		out = append(out, f)
	}
	if !found && v != nil {
		out = append(out, jsonMember{key, v})
	}
	return out
}

// compact is the jsonObject as JSON, with its members' bytes as they were.
func (o jsonObject) compact() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(f.key)
		b.Write(k)
		b.WriteByte(':')
		b.Write(f.val)
	}
	b.WriteByte('}')
	return b.Bytes()
}

// jsonList is values as a JSON array, their bytes as they were.
func jsonList(values []json.RawMessage) json.RawMessage {
	b := []byte{'['}
	for i, v := range values {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, v...)
	}
	return append(b, ']')
}

// rawJSON is v as JSON with no HTML escaping, so && stays as written.
func rawJSON(v any) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return bytes.TrimSpace(b.Bytes())
}

// ours says whether a hook is one baton hooks writes: in exec form, its
// args hold the words; in shell form, its command line does.
func ours(command string, args []string) bool {
	line := strings.Join(append([]string{command}, args...), " ")
	return strings.Contains(line, "inbox read --hook ") && strings.Contains(line, "--reader "+hooksReader)
}

// settingsFile is a Claude Code settings file as baton hooks reads it.
type settingsFile struct {
	path   string
	exists bool
	mode   os.FileMode
	// old is the file as read; was is it as baton hooks writes it, unchanged.
	old, was []byte
	// indent is the file's indent, which baton hooks writes it with.
	indent string
	top    jsonObject
	hooks  jsonObject
}

// indentOf is the indent of b's first indented line: a tab, or its
// spaces; two spaces when no line is indented.
func indentOf(b []byte) string {
	for _, l := range bytes.Split(b, []byte("\n"))[1:] {
		if rest := bytes.TrimLeft(l, " \t"); len(rest) == 0 || len(rest) == len(l) {
			continue
		}
		if l[0] == '\t' {
			return "\t"
		}
		return string(l[:len(l)-len(bytes.TrimLeft(l, " "))])
	}
	return "  "
}

func readSettings(path string) (*settingsFile, error) {
	s := &settingsFile{path: path, mode: 0o600, indent: "  "}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		s.path = real
	}
	b, err := os.ReadFile(s.path)
	switch {
	case os.IsNotExist(err):
		return s, nil
	case err != nil:
		return nil, err
	}
	if fi, err := os.Stat(s.path); err == nil {
		s.mode = fi.Mode().Perm()
	}
	s.exists, s.old, s.was, s.indent = true, b, b, indentOf(b)
	if len(bytes.TrimSpace(b)) == 0 {
		return s, nil
	}
	refuse := func(why string) error {
		return Exit(ExitRefused, fmt.Errorf("%s %s, so baton hooks leaves it as it is: fix it, or move it away, and run this again", path, why))
	}
	if s.top, err = parseObject(b); err != nil {
		return nil, refuse("is not a JSON object (" + err.Error() + ")")
	}
	if h, ok := s.top.get("hooks"); ok {
		if s.hooks, err = parseObject(h); err != nil {
			return nil, refuse(`has a "hooks" that is not a JSON object`)
		}
		for _, f := range s.hooks {
			var groups []json.RawMessage
			if json.Unmarshal(f.val, &groups) != nil {
				return nil, refuse(fmt.Sprintf("has hooks for %s that are not a list", f.key))
			}
		}
	}
	s.was = s.render()
	return s, nil
}

// strip takes baton's hooks out of every event, leaving every other hook,
// group and event as written, and says which events held them.
func (s *settingsFile) strip() []string {
	held := []string{}
	for _, f := range s.hooks {
		var groups []json.RawMessage
		_ = json.Unmarshal(f.val, &groups)
		kept, found := []json.RawMessage{}, false
		for _, g := range groups {
			gobj, err := parseObject(g)
			var entries []json.RawMessage
			if hs, ok := gobj.get("hooks"); err != nil || !ok || json.Unmarshal(hs, &entries) != nil {
				kept = append(kept, g)
				continue
			}
			left := []json.RawMessage{}
			for _, e := range entries {
				var h struct {
					Command string   `json:"command"`
					Args    []string `json:"args"`
				}
				if json.Unmarshal(e, &h) == nil && ours(h.Command, h.Args) {
					found = true
					continue
				}
				left = append(left, e)
			}
			switch {
			case len(left) == len(entries):
				kept = append(kept, g)
			case len(left) > 0:
				kept = append(kept, gobj.set("hooks", jsonList(left)).compact())
			}
		}
		if !found {
			continue
		}
		held = append(held, f.key)
		if len(kept) == 0 {
			s.hooks = s.hooks.set(f.key, nil)
		} else {
			s.hooks = s.hooks.set(f.key, jsonList(kept))
		}
	}
	return held
}

// add appends a group for each event whose hook runs exe with args(event),
// in exec form: Claude Code starts exe directly with the args as its
// argument list, so no shell reads them on any platform.
func (s *settingsFile) add(exe string, args func(event string) []string) {
	for _, ev := range hooksEvents {
		type entry struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Timeout int      `json:"timeout"`
		}
		group := struct {
			Matcher string  `json:"matcher,omitempty"`
			Hooks   []entry `json:"hooks"`
		}{Hooks: []entry{{"command", exe, args(ev), hooksTimeout}}}
		if ev == "PostToolUse" {
			group.Matcher = "*"
		}
		var groups []json.RawMessage
		if v, ok := s.hooks.get(ev); ok {
			_ = json.Unmarshal(v, &groups)
		}
		s.hooks = s.hooks.set(ev, jsonList(append(groups, rawJSON(group))))
	}
}

// render is the file's content as baton hooks writes it.
func (s *settingsFile) render() []byte {
	top := s.top.set("hooks", nil)
	if len(s.hooks) > 0 {
		top = s.top.set("hooks", s.hooks.compact())
	}
	var b bytes.Buffer
	if err := json.Indent(&b, top.compact(), "", s.indent); err != nil {
		return top.compact()
	}
	b.WriteByte('\n')
	return b.Bytes()
}

// write puts content in place. It keeps the file as it was in
// <file>.baton.bak when no backup exists yet or the file held no baton
// hooks, so the backup is the file before baton's hooks went in.
func (s *settingsFile) write(content []byte, heldOurs bool) error {
	if s.exists {
		bak := s.path + ".baton.bak"
		if _, err := os.Stat(bak); os.IsNotExist(err) || !heldOurs {
			if err := os.WriteFile(bak, s.old, s.mode); err != nil {
				return fmt.Errorf("keeping a backup: %w", err)
			}
		}
	} else if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(s.path, content); err != nil {
		return err
	}
	return os.Chmod(s.path, s.mode)
}

// lineDiff prints b with the lines removed from a (-) and added (+) marked.
func lineDiff(out io.Writer, a, b []byte) {
	x, y := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	if len(x)*len(y) > 4_000_000 {
		for _, l := range y {
			fmt.Fprintln(out, "+ "+l)
		}
		return
	}
	// lcs[i][j] is the length of the longest common subsequence of x[i:]
	// and y[j:].
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			fmt.Fprintln(out, "  "+x[i])
			i, j = i+1, j+1
		case j < len(y) && (i == len(x) || lcs[i][j+1] >= lcs[i+1][j]):
			fmt.Fprintln(out, "+ "+y[j])
			j++
		default:
			fmt.Fprintln(out, "- "+x[i])
			i++
		}
	}
}

// newHooks is `baton hooks`.
func newHooks(g *Globals) *cobra.Command {
	var project string
	var user, dryRun, stopWithoutWaiter bool
	cmd := &cobra.Command{
		Use:   "hooks install|uninstall|status claude-code",
		Short: "Add Claude Code hooks that read baton listen's inbox, or take them out",
		Long: `Add Claude Code hooks that run baton inbox read --hook, as the inbox reader
"claude-code", or take them out. SessionStart, UserPromptSubmit and
PostToolUse add the unread inbox lines to the agent's context, after what
Baton told the session as its claims were renewed; Stop keeps a session from
stopping, once, while either is still to show. With
--stop-without-waiter, for an unattended agent, Stop also blocks while no
baton inbox follow or wait runs. PostToolUse also renews the live claims of
the session the agent's baton calls use, at most once a minute, so a claim
lasts while the agent works and lapses once it stops; otherwise the hooks
read the local inbox only, with no call to the server.

The hooks go in <project>/.claude/settings.local.json: the current
directory's, or --project DIR's; --user puts them in ~/.claude/settings.json,
where every session shares the one inbox reader, so a line reaches only the
session whose hook reads it first: for agents, install per project. Each
hook runs this program with this --config-dir (and --session, when given),
in Claude Code's exec form: the program is the hook's command and each word
one of its args, so no shell reads a path on any platform. A hook in shell
form whose command line runs inbox read --hook as --reader claude-code
counts as baton's too. baton hooks merges them beside any other hooks and
settings, which it keeps as they were. It keeps the file's indent, a tab or its spaces (two
for a new file), and writes one member or item to a line; the change it
prints is against the file as it was, so a line laid out anew shows. It
keeps the file as it was before baton's hooks in <file>.baton.bak. Install
again to update them.

Other harnesses have no installer: call baton inbox read --hook EVENT from
their own hooks, or run baton inbox wait.`,
	}
	cmd.PersistentFlags().StringVar(&project, "project", "", "the project directory whose .claude/settings.local.json to change (default: the current directory)")
	cmd.PersistentFlags().BoolVar(&user, "user", false, "change ~/.claude/settings.json, for every project; its sessions share one inbox reader, so install per project for agents")
	cmd.PersistentFlags().BoolVar(&dryRun, "dry-run", false, "print the change and write nothing")

	target := func(args []string) (*settingsFile, error) {
		if args[0] != "claude-code" {
			return nil, Exit(ExitRefused, fmt.Errorf("baton hooks knows claude-code, not %q: from another harness's hooks call baton inbox read --hook EVENT, or wait with baton inbox wait", args[0]))
		}
		if user && project != "" {
			return nil, Exit(ExitRefused, errors.New("give --project or --user, not both"))
		}
		if user {
			home, err := hooksHome()
			if err != nil {
				return nil, fmt.Errorf("finding the home directory: %w", err)
			}
			return readSettings(filepath.Join(home, ".claude", "settings.json"))
		}
		dir := project
		if dir == "" {
			d, err := hooksCwd()
			if err != nil {
				return nil, fmt.Errorf("finding the current directory: %w", err)
			}
			dir = d
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		return readSettings(filepath.Join(abs, ".claude", "settings.local.json"))
	}
	apply := func(cmd *cobra.Command, s *settingsFile, held []string, verb string) error {
		out := cmd.OutOrStdout()
		after := s.render()
		if bytes.Equal(s.was, after) {
			fmt.Fprintf(out, "Baton's hooks are already %s in %s; nothing changed.\n", verb, s.path)
			return nil
		}
		fmt.Fprintf(out, "%s:\n", s.path)
		lineDiff(out, s.old, after)
		if dryRun {
			fmt.Fprintln(out, "Nothing written (--dry-run).")
			return nil
		}
		if err := s.write(after, len(held) > 0); err != nil {
			return err
		}
		fmt.Fprintf(out, "Baton's hooks are %s in %s.\n", verb, s.path)
		return nil
	}

	install := &cobra.Command{
		Use:   "install claude-code [--project DIR | --user] [--dry-run] [--stop-without-waiter]",
		Short: "Add the hooks, or update them",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := target(args)
			if err != nil {
				return err
			}
			d, _, err := listenDir(g)
			if err != nil {
				return err
			}
			exe, err := os.Executable()
			if err != nil {
				return fmt.Errorf("finding this program: %w", err)
			}
			if real, err := filepath.EvalSymlinks(exe); err == nil {
				exe = real
			}
			words := []string{"--config-dir", d.path}
			if g.Session != "" {
				words = append(words, "--session", g.Session)
			}
			held := s.strip()
			s.add(exe, func(ev string) []string {
				w := append(append([]string{}, words...), "inbox", "read", "--hook", ev, "--reader", hooksReader)
				if ev == "Stop" && stopWithoutWaiter {
					w = append(w, "--stop-without-waiter")
				}
				return w
			})
			return apply(cmd, s, held, "installed")
		},
	}
	uninstall := &cobra.Command{
		Use:   "uninstall claude-code [--project DIR | --user] [--dry-run]",
		Short: "Take the hooks out, leaving every other hook",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := target(args)
			if err != nil {
				return err
			}
			held := s.strip()
			if len(held) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Baton's hooks are not installed in %s; nothing changed.\n", s.path)
				return nil
			}
			return apply(cmd, s, held, "uninstalled")
		},
	}
	status := &cobra.Command{
		Use:   "status claude-code [--project DIR | --user]",
		Short: "Say whether the hooks are installed, and at which events",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := target(args)
			if err != nil {
				return err
			}
			held := s.strip()
			if g.JSON {
				_, err := cmd.OutOrStdout().Write(jsonBytes(map[string]any{"file": s.path, "installed": len(held) > 0, "events": held}))
				return err
			}
			if len(held) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "Baton's hooks are not installed in %s.\n", s.path)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Baton's hooks are installed in %s, at %s.\n", s.path, strings.Join(held, ", "))
			return nil
		},
	}
	install.Flags().BoolVar(&stopWithoutWaiter, "stop-without-waiter", false, "the Stop hook also blocks a stop while no baton inbox follow, inbox wait or baton wait runs (for an unattended agent, not a person's session)")
	cmd.AddCommand(install, uninstall, status)
	return cmd
}
