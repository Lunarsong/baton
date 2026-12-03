package cli

import (
	"github.com/spf13/cobra"

	"baton/internal/seed"
)

// seedData returns the Basic workflow every new workspace starts with and
// what --demo adds (Project A, its labels and tickets), as JSON-ready
// data, without opening a database.
var seedData = func() any { return seed.Dump() }

// newSeed is `baton seed`, with `dump`.
func newSeed(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "seed",
		Short: "The Basic workflow and the data --demo starts with",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "dump",
		Short: "Print the Basic and --demo seed as JSON, for the names check; opens no database",
		Long: `Print the Basic workflow every new workspace starts with, under the key
BASIC, and Project A, which --demo adds, as JSON: their keys, names, configs
and tickets. It opens no database. The names check scans this output.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_ = g
			return printJSON(cmd.OutOrStdout(), seedData())
		},
	})
	return cmd
}
