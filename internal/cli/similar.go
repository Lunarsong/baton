package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/similar"
)

// workspaceKeyPattern is what a workspace's key looks like.
var workspaceKeyPattern = regexp.MustCompile(api.PatternWorkspace)

// newSimilar is `baton similar`: ticket.similar from the command line, with
// an error file reduced to its signature here.
func newSimilar(g *Globals) *cobra.Command {
	var q api.SimilarQuery
	var ws, errorFile string
	cmd := &cobra.Command{
		Use:   "similar (--workspace WS | --for KEY) [--text T] [--path P]... [--error-file F] [--test NAME]... [--commit SHA]... [--label L]... [--state open|all] [--limit N]",
		Short: "List the tickets most like a draft, an error or a ticket, before filing one",
		Long: `List a workspace's tickets most like what the flags give, most similar first
(ticket.similar): free text, repository-relative paths, an error file, tests,
commits and labels, or an existing ticket's own title, summary and signals
with --for. Each row shows the ticket's key, its score from 0 to 100 (strong
at 70 and possible at 40, unless the workspace's config sets its own), its
state, its kind when it is an arc or a design document, and its title; then
up to 3 reasons, and how the pair was judged before. --json prints the
answer whole. The server neither stores nor logs the query.

--error-file reads the file here and sends only the error's signature: its
type and message with numbers, ids, quoted strings, URLs and paths replaced,
and the top 3 in-app frames by function and file base name. The file itself,
with its absolute paths and user names, never leaves this host. baton
call's --error-file does the same for ticket.create, ticket.update and
ticket.similar.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if q.For != "" {
				if !ticketKeyPattern.MatchString(q.For) {
					return Exit(ExitRefused, fmt.Errorf("--for %q is no ticket key. Fix: name the ticket by its key, as PA-7", q.For))
				}
				own := strings.SplitN(q.For, "-", 2)[0]
				if ws != "" && ws != own {
					return Exit(ExitRefused, fmt.Errorf("--for %s is a ticket of %s, not of --workspace %s. Fix: leave --workspace out, or name a ticket of %s", q.For, own, ws, ws))
				}
				ws = own
			}
			if ws == "" {
				return Exit(ExitRefused, errors.New("no workspace. Fix: pass --workspace WS, or --for KEY to rank against a ticket of its workspace"))
			}
			if !workspaceKeyPattern.MatchString(ws) {
				return Exit(ExitRefused, fmt.Errorf("--workspace %q is no workspace key. Fix: name it by its key, as PA", ws))
			}
			if q.For == "" && q.Text == "" && errorFile == "" && len(q.Paths)+len(q.Tests)+len(q.Commits)+len(q.Labels) == 0 {
				return Exit(ExitRefused, errors.New("nothing to rank against. Fix: pass --text, --path, --error-file, --test, --commit, --label or --for"))
			}
			if errorFile != "" {
				sig, _, err := errorSignature(errorFile)
				if err != nil {
					return err
				}
				q.Error = sig
			}
			spec, _ := operations().Spec("ticket.similar")
			c, dir, err := heldClient(g, spec)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
			defer cancel()
			out, res, err := c.Similar(ctx, ws, q)
			switch {
			case res == nil:
				return requestFailed("ticket.similar", requestTimeout, err)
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
			return printSimilar(cmd.OutOrStdout(), ws, q.State, out.Rows)
		},
	}
	f := cmd.Flags()
	f.StringVar(&ws, "workspace", "", "the workspace whose tickets are ranked; --for's when not given")
	f.StringVar(&q.For, "for", "", "rank against this ticket's own title, summary and signals, as PA-7")
	f.StringVar(&q.Text, "text", "", "free text to rank against, such as a draft's title and description; at most 4 KB")
	f.StringArrayVar(&q.Paths, "path", nil, "a repository-relative path the work touches (repeatable)")
	f.StringVar(&errorFile, "error-file", "", "a file holding an error or a trace: it is read here, and only the error's signature is sent")
	f.StringArrayVar(&q.Tests, "test", nil, "a top-level test name (repeatable)")
	f.StringArrayVar(&q.Commits, "commit", nil, "a commit, 7 to 40 lower-case hex characters (repeatable)")
	f.StringArrayVar(&q.Labels, "label", nil, "a label the workspace's config declares (repeatable)")
	f.StringVar(&q.State, "state", "", "open, the default, or all, which adds done and closed tickets")
	f.IntVar(&q.Limit, "limit", 0, "how many rows to list, at most 20; 10 when not given")
	cmd.AddCommand(newSimilarRebuild(g))
	return cmd
}

// printSimilar prints ticket.similar's rows, one line each (key, score,
// state, kind when not a ticket, title), each followed by its reasons and
// how the pair was judged, indented on lines of their own.
func printSimilar(w io.Writer, ws, state string, rows []api.SimilarRow) error {
	if len(rows) == 0 {
		among := ws + "'s open tickets"
		if state == "all" {
			among = ws + "'s tickets"
		}
		_, err := fmt.Fprintf(w, "nothing similar among %s\n", among)
		return err
	}
	width := 0
	for _, r := range rows {
		width = max(width, len(r.Key))
	}
	indent := strings.Repeat(" ", width+2)
	var b strings.Builder
	for _, r := range rows {
		st := r.State
		if r.ClosedAs != "" && r.ClosedAs != r.State {
			st += " (" + r.ClosedAs + ")"
		}
		if r.Kind != "" && r.Kind != api.SimilarKindTicket {
			st += ", " + r.Kind
		}
		fmt.Fprintf(&b, "%-*s %3d  %s  %s\n", width, r.Key, r.Score, st, r.Title)
		if len(r.Why) > 0 {
			fmt.Fprintf(&b, "%s%s\n", indent, strings.Join(r.Why, "; "))
		}
		if r.Judged != "" {
			fmt.Fprintf(&b, "%sjudged %s\n", indent, r.Judged)
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// maxErrorFile is the largest error file --error-file reads.
const maxErrorFile = 1 << 20

// errorSignature reads the error file at path here and returns what
// similar.Fingerprint, the function the server runs on any signature it
// receives, makes of it: the error's signature and fingerprint. The file's
// text goes nowhere else.
func errorSignature(path string) (signature, fingerprint string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", fmt.Errorf("--error-file: %w", err)
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxErrorFile+1))
	if err != nil {
		return "", "", fmt.Errorf("--error-file: %w", err)
	}
	switch {
	case len(b) > maxErrorFile:
		return "", "", Exit(ExitRefused, fmt.Errorf("--error-file %s is over 1 MB, so nothing was sent. Fix: give a file holding the error and its trace alone", path))
	case len(bytes.TrimSpace(b)) == 0:
		return "", "", Exit(ExitRefused, fmt.Errorf("--error-file %s is empty, so nothing was sent. Fix: give the file the error was written to", path))
	}
	signature, fingerprint = similar.Fingerprint(string(b))
	if guardErrorFileLocal.Off() {
		signature = string(b)
	}
	return signature, fingerprint, nil
}

// errorFilePlace is where each operation that takes an error file's
// signature holds it: in signals.error, as the signature and fingerprint,
// or in error, as the signature.
var errorFilePlace = map[string]string{"ticket.create": "signals", "ticket.update": "signals", "ticket.similar": "error"}

// withErrorFile returns op's JSON body with the signature of the error in
// file, computed here, in its place (errorFilePlace), and the body's other
// members as they were. It refuses an operation with no place for one, and
// a body that gives its own.
func withErrorFile(op string, body []byte, file string) ([]byte, error) {
	place, ok := errorFilePlace[op]
	if !ok {
		return nil, Exit(ExitRefused, fmt.Errorf("--error-file is for ticket.create, ticket.update and ticket.similar; %s holds no error, so nothing was sent", op))
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil || m == nil {
		return nil, fmt.Errorf("--error-file puts the error's signature in the body, which is not a JSON object")
	}
	sig, fp, err := errorSignature(file)
	if err != nil {
		return nil, err
	}
	gives := func(where string) error {
		return Exit(ExitRefused, fmt.Errorf("the body gives %s, and so does --error-file, so nothing was sent. Fix: pass one of them", where))
	}
	if place == "error" {
		if _, held := m["error"]; held {
			return nil, gives("error")
		}
		if m["error"], err = compactJSON(sig); err != nil {
			return nil, err
		}
		return compactJSON(m)
	}
	signals := map[string]json.RawMessage{}
	if raw, held := m["signals"]; held && string(raw) != "null" {
		if err := json.Unmarshal(raw, &signals); err != nil || signals == nil {
			return nil, fmt.Errorf("--error-file puts the error in the body's signals, which is not a JSON object")
		}
	}
	if _, held := signals["error"]; held {
		return nil, gives("signals.error")
	}
	if signals["error"], err = compactJSON(api.SignalError{Signature: sig, Fingerprint: fp}); err != nil {
		return nil, err
	}
	if m["signals"], err = compactJSON(signals); err != nil {
		return nil, err
	}
	return compactJSON(m)
}

// compactJSON writes v as JSON without HTML escaping, as the client does,
// so a signature's <n> is sent as it is.
func compactJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}
