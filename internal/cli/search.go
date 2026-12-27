package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/api"
)

// newSearch is `baton search`: search.query from the command line.
func newSearch(g *Globals) *cobra.Command {
	var q api.SearchBody
	var open, closed bool
	cmd := &cobra.Command{
		Use:   "search WORDS... [--ws WS] [--open|--closed] [--limit N] [--cursor C]",
		Short: "Find the tickets that have every word given, closed ones too",
		Long: `Find the tickets that have every word given, each anywhere in the ticket: its
title, summary, entries, steps and fields (search.query), in every workspace
you are in, closed tickets too. Case and accents do not count. A word of up to
three letters is found at the start of a word, a longer one also inside, and a
ticket's key puts that ticket first; then come the tickets whose title has the
words, then the rest, each the one changed last first. The text of
documents, the questions and options of decisions, and archived workspaces are
not looked in.

Each row shows the ticket's key, state and title; beneath it where the words
are, for an entry who wrote it and when, and the sentence around a word. The
words need no quotes: baton search gift card is baton search "gift card".
--json prints the answer whole. It exits 0 also when no ticket has the words.
The server neither stores nor logs them.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			q.Words = strings.TrimSpace(strings.Join(args, " "))
			switch {
			case q.Words == "":
				return Exit(ExitRefused, errors.New("nothing to search for. Fix: give the words to find, as baton search gift card"))
			case q.WS != "" && !workspaceKeyPattern.MatchString(q.WS):
				return Exit(ExitRefused, fmt.Errorf("--ws %q is no workspace key. Fix: name it by its key, as PA", q.WS))
			case open && closed:
				return Exit(ExitRefused, errors.New("--open and --closed leave no ticket. Fix: give one of them, or neither for both"))
			case open:
				q.Status = api.SearchOpen
			case closed:
				q.Status = api.SearchClosed
			}
			spec, _ := operations().Spec("search.query")
			c, dir, err := heldClient(g, spec)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
			defer cancel()
			out, res, err := c.Search(ctx, q)
			switch {
			case res == nil:
				return requestFailed("search.query", requestTimeout, err)
			case !res.OK():
				if g.JSON && res.Problem != nil {
					_ = printBody(cmd.OutOrStdout(), g, res.Body)
				}
				return refused(res, dir)
			case err != nil:
				return unreadable(res, err, "")
			case g.JSON:
				return printBody(cmd.OutOrStdout(), g, res.Body)
			}
			return printSearch(cmd.OutOrStdout(), &q, out)
		},
	}
	f := cmd.Flags()
	f.StringVar(&q.WS, "ws", "", "only this workspace's tickets; every workspace you are in when not given")
	f.BoolVar(&open, "open", false, "only tickets that are not done or closed")
	f.BoolVar(&closed, "closed", false, "only tickets that are done or closed")
	f.IntVar(&q.Limit, "limit", 0, "how many tickets to list, at most 20; 10 when not given")
	f.StringVar(&q.Cursor, "cursor", "", "go on after the page that ended with this cursor")
	return cmd
}

// printSearch prints search.query's rows, a line each (key, state, title),
// each followed by where the words are, indented; then, in words, that there
// are more, and that the server's texts are not whole yet.
func printSearch(w io.Writer, q *api.SearchBody, out *api.SearchQueryOut) error {
	var b strings.Builder
	width := 0
	for _, r := range out.Rows {
		width = max(width, len(r.Key))
	}
	for _, r := range out.Rows {
		st := r.State
		if r.ClosedAs != "" && r.ClosedAs != r.State {
			st += " (" + r.ClosedAs + ")"
		}
		fmt.Fprintf(&b, "%-*s  %s  %s\n%*s%s\n", width, r.Key, st, r.Title, width+2, "", foundIn(r))
	}
	switch {
	case len(out.Rows) > 0 || out.NextCursor != "":
	case out.Filling:
		b.WriteString("nothing found yet\n")
	default:
		among := "ticket in your workspaces"
		if q.WS != "" {
			among = "ticket in " + q.WS
		}
		if q.Status != "" {
			among = q.Status + " " + among
		}
		fmt.Fprintf(&b, "no %s has all of these words", among)
		if len(strings.Fields(q.Words)) > 1 {
			b.WriteString("; try fewer of them, since a ticket must have each")
		}
		b.WriteString("\n")
	}
	if out.NextCursor != "" {
		fmt.Fprintf(&b, "More tickets have these words. For the next ones, run the same search with --cursor %s\n", out.NextCursor)
	}
	if out.Filling {
		b.WriteString("The server still prepares its texts for searching after an upgrade, so a ticket that has the words may be missing: search again in some minutes.\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// foundIn says where a row's words are, by whom and when they were written,
// and the sentence around one.
func foundIn(r api.SearchRow) string {
	s := oneLine(r.EntryState + " " + r.Type + " " + r.In)
	if r.By != "" {
		s += " by " + r.By
	}
	if r.At != 0 {
		s += ", " + time.UnixMilli(r.At).UTC().Format("2006-01-02 15:04 UTC")
	}
	if r.Text != "" {
		s += ": " + r.Text
	}
	return s
}
