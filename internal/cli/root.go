// Package cli holds Baton's command line: the cobra root command and every
// command under it. Slice 1's commands are written by hand (plan section 7);
// slice 5 generates one per operation from the registry.
//
// Local commands open the store or the data directory: serve, migrate,
// admin setup-link and audit verify. Client commands talk to a server
// through internal/client and keep their credentials in the configuration
// directory: enroll, session, call and wait, and cf-access, which keeps the
// Cloudflare Access token they send. ops, seed dump and version need
// neither.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// The environment variables the root reads.
const (
	EnvConfigDir = "BATON_CONFIG_DIR"
)

// Globals are the flags every command takes.
type Globals struct {
	// ConfigDir is the client's configuration directory (--config-dir or
	// BATON_CONFIG_DIR); empty means the operating system's per-user
	// configuration directory plus baton/.
	ConfigDir string
	// Session names the session to act as (--session, or session's
	// --name): "" is the directory's session.json, and a name its own
	// session-NAME.json beside it, as a review lane's second session (R305).
	Session string
	// JSON prints JSON; the default off a terminal.
	JSON bool
	// terminal says whether standard output is a terminal.
	terminal bool
	// stderr is where a command waiting for the directory's lock says so.
	stderr io.Writer
	// notices are what the command's replies told its session.
	notices *noticeBox
}

// exitError carries a command's exit code (appendix A11) to Main.
type exitError struct {
	code int
	err  error
}

// Error is err's message, or names the exit code when there is no err.
func (e *exitError) Error() string {
	if e.err == nil {
		return fmt.Sprintf("failed (exit %d)", e.code)
	}
	return e.err.Error()
}

func (e *exitError) Unwrap() error { return e.err }

// Exit wraps err so that Main exits with code.
func Exit(code int, err error) error { return &exitError{code: code, err: err} }

// NewRoot builds the root command with every subcommand.
func NewRoot(stdout, stderr io.Writer) *cobra.Command {
	term := isTerminal(stdout)
	g := &Globals{ConfigDir: os.Getenv(EnvConfigDir), JSON: !term, terminal: term, stderr: people(stderr), notices: &noticeBox{}}
	root := &cobra.Command{
		Use:           "baton",
		Short:         "Baton: a ticket and Kanban tracker for humans and AI coding agents",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(peopleWriter{stdout, func() bool { return g.JSON }})
	root.SetErr(g.stderr)
	root.PersistentFlags().StringVar(&g.ConfigDir, "config-dir", g.ConfigDir, "client configuration directory (env "+EnvConfigDir+")")
	root.PersistentFlags().StringVar(&g.Session, "session", "", "act as the session started under this name (baton session start --name NAME)")
	root.PersistentFlags().BoolVar(&g.JSON, "json", g.JSON, "print JSON (the default off a terminal)")
	root.AddCommand(
		// Local commands.
		newServe(g), newMigrate(g), newAdmin(g), newAudit(g), newRedaction(g),
		// Client commands.
		newEnroll(g), newSession(g), newCall(g), newNeeds(g), newWait(g), newListen(g), newInbox(g), newHooks(g), newCFAccess(g), newAttach(g), newDownload(g), newLint(g), newDoc(g), newStep(g), newSimilar(g), newSearch(g),
		// Neither.
		newOps(g), newSeed(g), newVersion(g),
	)
	needSubcommand(root)
	sayNotices(root, g.notices)
	return root
}

// needSubcommand makes each command under root that only groups others,
// such as cf-access and session, refuse anything but one of them: a
// mistyped one, or none, exits 1 with a usage error, where cobra would
// print the help and exit 0, which a script reads as success. A mistyped
// one is quoted only when it looks like a command's name, since the
// argument may be a value given where a command belongs, such as the
// Client Secret after baton cf-access.
func needSubcommand(c *cobra.Command) {
	for _, sub := range c.Commands() {
		needSubcommand(sub)
	}
	if !c.HasParent() || !c.HasSubCommands() || c.Runnable() {
		return
	}
	var names []string
	for _, sub := range c.Commands() {
		if sub.IsAvailableCommand() {
			names = append(names, sub.Name())
		}
	}
	if len(names) == 0 {
		return
	}
	list := names[len(names)-1]
	if len(names) > 1 {
		list = strings.Join(names[:len(names)-1], ", ") + " or " + list
	}
	c.Args = func(cmd *cobra.Command, args []string) error {
		switch {
		case len(args) == 0:
			return nil
		case commandName.MatchString(args[0]):
			return fmt.Errorf("unknown command %q for %s: it takes %s", args[0], cmd.CommandPath(), list)
		}
		return fmt.Errorf("unknown command for %s: it takes %s", cmd.CommandPath(), list)
	}
	c.RunE = func(cmd *cobra.Command, _ []string) error {
		return fmt.Errorf("%s needs a command: %s (%s --help says more)", cmd.CommandPath(), list, cmd.CommandPath())
	}
}

// commandName is what a command's name looks like: a lower-case word, or
// words joined by '-'.
var commandName = regexp.MustCompile(`^[a-z][a-z-]{0,19}$`)

// Main runs the command line with args and returns the process's exit code:
// 0 on success, the code an Exit error carries, or 1.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	root := NewRoot(stdout, stderr)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	fmt.Fprintln(root.ErrOrStderr(), "baton:", err)
	return ExitCode(err)
}

// ExitCode returns the exit code a command's error carries: 0 for nil, the
// code an Exit error carries, or 1. An error never exits 0, whatever code
// it carries.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) && ee.code != ExitOK {
		return ee.code
	}
	return 1
}

// isTerminal reports whether w is a character device, such as a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
