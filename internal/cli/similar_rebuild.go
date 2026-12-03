package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/config"
)

// newSimilarRebuild is `baton similar rebuild`: the find step's derived
// rows rebuilt offline, beside the data directory, as migrate runs
// (find-step plan, section 3).
func newSimilarRebuild(g *Globals) *cobra.Command {
	cfg := config.Default()
	cmd := &cobra.Command{
		Use:   "rebuild --data DIR [--database-url URL]",
		Short: "Rebuild every ticket's profile and signal rows from their sources, with the server stopped",
		Long: `Rebuild what ticket.similar ranks on from its sources: every ticket's
profile (the terms of its title, summary and current entries) and the
signal rows of its own signals and labels, as the commands write them.
Rows a merge copied in are kept. It writes no event, so the event chains
are unchanged. It prints how many tickets it rebuilt.

The server must be stopped first: the rebuild opens the database under the
instance lock, as baton migrate does, and is refused while a server holds
it. Start the server again once it is done.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := cfg.Resolve(false); err != nil {
				return Exit(ExitRefused, err)
			}
			n, err := app.SimilarRebuild(cmd.Context(), cfg)
			switch {
			case isInstanceLocked(err):
				return Exit(ExitRefused, fmt.Errorf("%w. Fix: stop the server, run baton similar rebuild, then start the server again", err))
			case err != nil:
				return err
			case g.JSON:
				return json.NewEncoder(cmd.OutOrStdout()).Encode(struct {
					Tickets int `json:"tickets"`
				}{n})
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "rebuilt the profile and signal rows of %d tickets\n", n)
			return err
		},
	}
	cfg.BindStore(cmd.Flags())
	return cmd
}
