package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/config"
)

// newMigrate is `baton migrate [--plan]`: it applies, or with --plan only
// lists, the pending migrations, under the instance lock, so it refuses while
// a server runs on the same database (G2). Either way it names what the
// database holds that an admin must fix, with the fix.
func newMigrate(g *Globals) *cobra.Command {
	cfg := config.Default()
	var plan bool
	cmd := &cobra.Command{
		Use:   "migrate --data DIR [--database-url URL] [--plan]",
		Short: "Apply the pending migrations, or list them with --plan",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := cfg.Resolve(false); err != nil {
				return Exit(ExitRefused, err)
			}
			res, err := app.Migrate(cmd.Context(), cfg, plan)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if g.JSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(res)
			}
			verb := "applied"
			if plan {
				verb = "pending"
			}
			for _, m := range res.Migrations {
				fmt.Fprintf(out, "%05d  %s\n", m.Version, m.Source)
			}
			if res.Backup != "" {
				fmt.Fprintf(out, "copied the database to %s first\n", res.Backup)
			}
			fmt.Fprintf(out, "%d migrations %s; %d in all\n", len(res.Migrations), verb, res.Known)
			// What an admin must fix goes to standard error, beside the list.
			for _, w := range res.Warnings {
				fmt.Fprintf(cmd.ErrOrStderr(), "baton migrate: workspace %s: %s.\n  Fix: %s.\n", w.Workspace, w.Detail, w.Fix)
			}
			return nil
		},
	}
	cfg.BindStore(cmd.Flags())
	cmd.Flags().BoolVar(&plan, "plan", false, "list the pending migrations without applying them")
	return cmd
}
