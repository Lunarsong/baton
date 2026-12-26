package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"baton/internal/app"
	"baton/internal/config"
)

// newServe is `baton serve`: it takes the instance lock, migrates, starts
// every module (the first-start seed, the setup link), and serves until
// SIGINT or SIGTERM. A second server on the same database refuses to start,
// and so does a start with the wall clock more than 60 s behind the newest
// event, unless --accept-clock-behind is given (G1).
func newServe(g *Globals) *cobra.Command {
	cfg := config.Default()
	var acceptClockBehind bool
	cmd := &cobra.Command{
		Use:   "serve --data DIR [--database-url URL] [--listen ADDR] [--public-url URL] [--trusted-proxy CIDR]... [--trusted-proxy-header x-forwarded-for|forwarded|cf-connecting-ip] [--max-poll-wait SECONDS] [--read-timeout SECONDS] [--sqlite-map MB] [--write-rate N] [--request-rate N] [--cli-dir DIR] [--cli-download-rate N]",
		Short: "Serve Baton: the API and the web UI",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_ = g
			if err := cfg.Resolve(true); err != nil {
				return Exit(ExitRefused, err)
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			a, err := app.New(ctx, cfg, app.Options{Logger: slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil)), AcceptClockBehind: acceptClockBehind})
			if err != nil {
				return err
			}
			defer a.Close()
			ln, err := net.Listen("tcp", cfg.Listen)
			if err != nil {
				return fmt.Errorf("listen on %s: %w", cfg.Listen, err)
			}
			a.Logger.Info("serving", "engine", cfg.Engine(), "listen", ln.Addr().String(), "public_url", cfg.PublicURL)
			if err := a.Serve(ctx, ln); err != nil && !errors.Is(err, context.Canceled) {
				return err
			}
			a.Logger.Info("stopped")
			return nil
		},
	}
	cfg.BindServe(cmd.Flags())
	cmd.Flags().BoolVar(&acceptClockBehind, "accept-clock-behind", false,
		"serve even though the wall clock is more than 60 s behind the newest event (set the time instead when you can)")
	return cmd
}
