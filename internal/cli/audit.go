package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/config"
	"baton/internal/guard"
)

var guardAuditReadOnly = guard.Declare("cli_audit_read_only", "baton audit verify takes the instance lock, so it refuses to run beside a server")

// auditStream is one stream's result in `baton audit verify`.
type auditStream struct {
	// Stream is "instance" or the workspace's key.
	Stream string `json:"stream"`
	// Events is how many events verified: the stream's head, since
	// sequence numbers have no gaps; 0 when the stream does not verify.
	Events int64 `json:"events"`
	// HeadHash is the verified head's hash, which an upgrade's report
	// names; empty when the stream does not verify.
	HeadHash string `json:"head_hash,omitempty"`
	Error    string `json:"error,omitempty"`
}

// auditCheck is one check's result in `baton audit verify`: the
// foundation's and every module's (app.AuditChecks). Its name says what a
// violation is, so a check that holds found none.
type auditCheck struct {
	Check string `json:"check"`
	Error string `json:"error,omitempty"`
}

// auditResult is what `baton audit verify` prints.
type auditResult struct {
	OK      bool          `json:"ok"`
	Streams []auditStream `json:"streams"`
	Checks  []auditCheck  `json:"checks"`
}

// newAudit is `baton audit`, with `verify`.
func newAudit(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "audit",
		Short: "Check the event log and every row against it",
	}
	cmd.AddCommand(newAuditVerify(g))
	return cmd
}

// newAuditVerify is `baton audit verify --data DIR [--database-url URL]`:
// it verifies every event chain head first (E7): each event's payload hash,
// its link to the one before, its chain hash, gap-free sequence numbers,
// and its actor columns against its actor JSON; then it runs every check
// the server's modules state, the foundation's included: E7's insert-only
// checks, the idempotency records, and each module's rows against their
// events. It reads one snapshot and only reads (R115a, ruling 8).
func newAuditVerify(g *Globals) *cobra.Command {
	cfg := config.Default()
	cmd := &cobra.Command{
		Use:   "verify --data DIR [--database-url URL]",
		Short: "Verify every event chain, then every check of the rows against the events",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := cfg.Resolve(false); err != nil {
				return Exit(ExitRefused, err)
			}
			res, err := auditVerify(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			if g.JSON {
				if err := printJSON(w, res); err != nil {
					return err
				}
			} else {
				for _, s := range res.Streams {
					if s.Error != "" {
						fmt.Fprintf(w, "%s: DOES NOT VERIFY: %s\n", s.Stream, s.Error)
					} else {
						fmt.Fprintf(w, "%s: %d events verify, head %s\n", s.Stream, s.Events, s.HeadHash)
					}
				}
				for _, c := range res.Checks {
					if c.Error != "" {
						fmt.Fprintf(w, "%s: DOES NOT VERIFY: %s\n", c.Check, c.Error)
					} else {
						fmt.Fprintf(w, "%s: none\n", c.Check)
					}
				}
			}
			if !res.OK {
				return errors.New("an event chain or a check does not verify")
			}
			if !g.JSON {
				fmt.Fprintln(w, "every chain and every check verifies")
			}
			return nil
		},
	}
	cfg.BindStore(cmd.Flags())
	return cmd
}

// auditVerify opens the store read-only and runs app.AuditVerify: in one
// snapshot, each stream in turn (the instance stream, then each workspace
// by id), then every check.
func auditVerify(ctx context.Context, cfg config.Config) (*auditResult, error) {
	if cfg.Engine() == "sqlite" {
		// Opening a missing SQLite file would make an empty database.
		if _, err := os.Stat(cfg.DSN()); errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("no database in %s", cfg.Data)
		}
	}
	// Read-only: no instance lock, so it runs beside a running server
	// (plan section 7). One read-only transaction holds every read, so a
	// write committing meanwhile never shows as a break (E7).
	if guardAuditReadOnly.Off() { // guard off: the instance lock
		locked, err := app.OpenStore(ctx, cfg, true)
		if err != nil {
			return nil, err
		}
		defer locked.Close()
	}
	st, err := app.OpenStoreReadOnly(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer st.Close()

	rep, err := app.AuditVerify(ctx, st)
	if err != nil {
		return nil, err
	}
	res := &auditResult{OK: rep.OK()}
	for _, s := range rep.Streams {
		r := auditStream{Stream: s.Name, Events: s.Events, HeadHash: s.HeadHash}
		if s.Err != nil {
			r.Error = s.Err.Error()
		}
		res.Streams = append(res.Streams, r)
	}
	for _, c := range rep.Checks {
		ac := auditCheck{Check: c.Name}
		if c.Err != nil {
			ac.Error = c.Err.Error()
		}
		res.Checks = append(res.Checks, ac)
	}
	return res, nil
}
