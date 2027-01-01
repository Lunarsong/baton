package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/config"
)

// newRedaction is `baton redaction`, with `clear`.
func newRedaction(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "redaction",
		Short: "Clear redacted text from the database's files",
	}
	cmd.AddCommand(newRedactionClear(g))
	return cmd
}

// newRedactionClear is `baton redaction clear`: what a server does by itself
// after a redaction, for a database too large to be cleared beside people.
func newRedactionClear(g *Globals) *cobra.Command {
	cfg := config.Default()
	cmd := &cobra.Command{
		Use:   "clear --data DIR",
		Short: "Clear the old text of redactions from the SQLite database's files, with the server stopped",
		Long: `Clear the old text of redactions from the SQLite database's files. A
redaction puts a marker in the place of a text, and the text itself stays in
the unused parts of the database file until the file is written anew. So does
the old pattern of a lint rule or allowed text edited after a redaction. A
server does that by itself soon after either, unless the database is so
large that people's saves would wait too long, or clearing it fails: then
Server admin gives this command.

The redactions stay as they are, and so does everything else. Copies made
before are not reached: backups/ in the data directory, and your own.

It says first how much free space it needs, and at the end how long it took.
Interrupted, or out of space, it has changed nothing: run it again.

The server must be stopped first: the command opens the database under the
instance lock, as baton migrate does, and is refused while a server holds
it. Start the server again once it is done.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := cfg.Resolve(false); err != nil {
				return Exit(ExitRefused, err)
			}
			res, err := app.RedactionClear(cmd.Context(), cfg, func(n, edits int, st app.ClearState) {
				fmt.Fprintf(cmd.ErrOrStderr(), "clearing the %s from the database, %s; for a time this needs %s free in %s and %s in %s\n",
					oldTextOf(n, edits), sizeText(st.Size), sizeText(st.Needs[0].Need), st.Needs[0].Dir, sizeText(st.Needs[1].Need), st.Needs[1].Dir)
			})
			var short *app.ClearSpaceError
			switch {
			case isInstanceLocked(err):
				return Exit(ExitRefused, fmt.Errorf("%w. Fix: stop the server, run baton redaction clear, then start the server again", err))
			case errors.Is(err, app.ErrMigrateFirst):
				return Exit(ExitRefused, fmt.Errorf("%w. Fix: run baton migrate with the same --data first", err))
			case errors.Is(err, app.ErrClearSQLiteOnly):
				return Exit(ExitRefused, fmt.Errorf("%w. Fix: the README's Security notes say what a database administrator can run", err))
			case errors.As(err, &short):
				return Exit(ExitRefused, fmt.Errorf("%s has %s free, and clearing the database needs %s there for a time; nothing has changed. Fix: free the space, then run it again", short.Dir, sizeText(short.Free), sizeText(short.Need)))
			case errors.Is(err, app.ErrLogKept):
				return Exit(ExitRefused, fmt.Errorf("%w. Fix: end that program, such as a backup or baton audit verify, then run it again", err))
			case err != nil:
				return err
			case g.JSON:
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			case res.Redactions == 0:
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "nothing to clear: the old text of every redaction is gone from the database's files")
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "cleared the %s in %s; the database was %s and is %s\n",
				oldTextOf(res.Redactions, res.RuleEdits), (time.Duration(res.TookMs) * time.Millisecond).Round(100*time.Millisecond), sizeText(res.SizeBefore), sizeText(res.Size))
			return err
		},
	}
	cfg.BindStore(cmd.Flags())
	return cmd
}

// oldTextOf says what a clear takes out of the files, as Server admin says
// what is there (web's whatHolds): edits of n redactions count again only
// since a lint rule or allow entry was edited.
func oldTextOf(n, edits int) string {
	var of []string
	if n > edits {
		of = append(of, fmt.Sprintf("%d %s", n-edits, plural(n-edits, "redaction")))
	}
	if edits > 0 {
		of = append(of, "edited lint rules or allowed texts")
	}
	return "old text of " + strings.Join(of, " and ")
}

// sizeText is a size as Server admin gives it (web's bytesText): in
// thousands, so that the page and the terminal name one file alike.
func sizeText(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d %s", n, plural(int(n), "byte"))
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v, u := float64(n)/1000, 0
	for v >= 1000 && u < len(units)-1 {
		v, u = v/1000, u+1
	}
	if v >= 100 || u == 0 {
		return fmt.Sprintf("%.0f %s", math.Floor(v+0.5), units[u])
	}
	return strconv.FormatFloat(math.Floor(v*10+0.5)/10, 'f', -1, 64) + " " + units[u]
}
