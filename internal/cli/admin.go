package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/config"
	"baton/internal/guard"
)

var guardSetupLinkFile = guard.Declare("cli_setup_link_file", "baton admin setup-link beside a running server fails on the instance lock instead of reading the link the server wrote")

// appOptions are the options the local commands that start the app use;
// tests replace them.
var appOptions = func(cmd *cobra.Command) app.Options {
	return app.Options{Logger: slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: slog.LevelWarn}))}
}

// setupLinkShown is what `baton admin setup-link` prints.
type setupLinkShown struct {
	SetupLink string `json:"setup_link"`
	// Source is "new" when the command made it, or "server" when it read
	// the link a running server wrote.
	Source string `json:"source"`
}

// newAdmin is `baton admin`, the local administration commands.
func newAdmin(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "admin",
		Short: "Local administration commands, run beside the data directory",
	}
	cmd.AddCommand(newSetupLink(g))
	return cmd
}

// newSetupLink is `baton admin setup-link --data DIR [--database-url URL]
// [--public-url URL]`: a new setup link when no server is running, or the
// running server's current one (plan section 4).
func newSetupLink(g *Globals) *cobra.Command {
	cfg := config.Default()
	cmd := &cobra.Command{
		Use:   "setup-link --data DIR [--database-url URL] [--public-url URL]",
		Short: "Print the setup link that creates the first operator",
		Long: `Print the first-run setup link while no operator exists.

With no server running, it starts Baton on the data as baton serve does,
without serving, which makes a new link starting with --public-url (the
server's public URL; by default baton serve's, http://localhost:8080).
While a server holds the instance lock, it prints the link that server
wrote to <data>/setup-link. On PostgreSQL, pass --database-url as well as
--data.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Resolved as serve resolves it, so a new link names the
			// public URL serve would derive from its default --listen.
			if err := cfg.Resolve(true); err != nil {
				return Exit(ExitRefused, err)
			}
			shown, err := setupLink(cmd.Context(), cfg, appOptions(cmd))
			if err != nil {
				return err
			}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), shown)
			}
			fmt.Fprintln(cmd.OutOrStdout(), shown.SetupLink)
			return nil
		},
	}
	cfg.BindStore(cmd.Flags())
	cmd.Flags().StringVar(&cfg.PublicURL, "public-url", cfg.PublicURL, "the server's public URL, which a new link starts with (default http://localhost:8080)")
	return cmd
}

// setupLink makes or reads the setup link. Starting the app runs every
// module's Start, and the identity module's makes the link and writes it to
// the data directory while no operator exists; so the command reads that
// file either way. "A server is running" means the instance lock is held:
// the lock file beside the SQLite database, or the advisory lock inside the
// PostgreSQL database.
func setupLink(ctx context.Context, cfg config.Config, opts app.Options) (*setupLinkShown, error) {
	source := "new"
	a, err := app.New(ctx, cfg, opts)
	switch {
	case err == nil:
		if err := a.Close(); err != nil {
			return nil, err
		}
	case isInstanceLocked(err) && !guardSetupLinkFile.Off():
		source = "server"
	default:
		return nil, err
	}
	link, err := readSetupLink(cfg.SetupLinkFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Exit(ExitRefused, fmt.Errorf("no setup link in %s: an operator exists, so setup is done; an operator can invite a human or issue a reset link", cfg.SetupLinkFile()))
	}
	if err != nil {
		return nil, err
	}
	return &setupLinkShown{SetupLink: link, Source: source}, nil
}

// readSetupLink reads the link from the file the server writes: its first
// line, which must hold a setup link.
func readSetupLink(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	link, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	link = strings.TrimSpace(link)
	if !strings.Contains(link, "/setup#") {
		return "", fmt.Errorf("%s does not hold a setup link", path)
	}
	return link, nil
}

// isInstanceLocked reports whether opening the store failed because another
// process holds the instance lock. The store's sentinel error is out of the
// command line's reach (plan section 12), so its message is matched; a test
// pins it against the sentinel.
func isInstanceLocked(err error) bool {
	return err != nil && strings.Contains(err.Error(), "holds this database's instance lock")
}
