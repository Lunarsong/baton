package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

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
	// NotChecked says that error is why the check could not be made, not a
	// break it found.
	NotChecked bool `json:"not_checked,omitempty"`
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
// events. It reads one snapshot and only reads (R115a, ruling 8). Last it
// checks the attachments' files in the store that the server's own storage
// flags name.
func newAuditVerify(g *Globals) *cobra.Command {
	cfg := config.Default()
	cmd := &cobra.Command{
		Use:   "verify --data DIR [--database-url URL] [--storage disk|s3 ...]",
		Short: "Verify every event chain, every check of the rows against the events, and the stored files",
		Long: `Verify every event chain, then run every check of the rows against the events
that wrote them, in one read-only snapshot. Then check the attachments' files:
each one an attachment needs is stored, with its size (its content is not read),
and so are the thumbnails made of it; none is left that a redaction or a
withdrawal deleted, but for one under 10 minutes old, which an upload may have
just stored. It writes nothing, and may run beside the server.

Give it the --storage flags the server was started with, and the environment
variables they name; with none, it looks for the files in blobs/ in --data. Files
it cannot check, because their store does not answer or is not the one named, are
reported as NOT CHECKED.

It exits 0 only when everything was checked and verifies.`,
		Args: cobra.NoArgs,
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
					if c.NotChecked {
						fmt.Fprintf(w, "%s: NOT CHECKED: %s\n", c.Check, strings.TrimPrefix(c.Error, "not checked: "))
					} else if c.Error != "" {
						fmt.Fprintf(w, "%s: DOES NOT VERIFY: %s\n", c.Check, c.Error)
					} else {
						fmt.Fprintf(w, "%s: none\n", c.Check)
					}
				}
			}
			if !res.OK {
				if res.onlyNotChecked() {
					return errors.New("the stored files were not checked; everything else verifies")
				}
				return errors.New("an event chain or a check does not verify")
			}
			if !g.JSON {
				fmt.Fprintln(w, "every chain and every check verifies")
			}
			return nil
		},
	}
	cfg.BindStore(cmd.Flags())
	cfg.BindStorage(cmd.Flags())
	return cmd
}

// onlyNotChecked reports whether nothing failed but checks that could not
// be made.
func (r *auditResult) onlyNotChecked() bool {
	for _, s := range r.Streams {
		if s.Error != "" {
			return false
		}
	}
	for _, c := range r.Checks {
		if c.Error != "" && !c.NotChecked {
			return false
		}
	}
	return true
}

// auditVerify opens the store read-only and runs app.AuditVerify: in one
// snapshot, each stream in turn (the instance stream, then each workspace
// by id), then every check, the stored files' last.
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

	rep, err := app.AuditVerify(ctx, st, cfg)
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
		ac := auditCheck{Check: c.Name, NotChecked: c.NotChecked}
		if c.Err != nil {
			ac.Error = c.Err.Error()
		}
		res.Checks = append(res.Checks, ac)
	}
	return res, nil
}
