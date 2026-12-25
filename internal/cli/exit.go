package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"baton/internal/client"
	"baton/internal/guard"
)

var guardExitCodes = guard.Declare("cli_exit_codes", "every refusal exits 1, whatever its status and code")

// The CLI's exit codes (appendix A11). A command with a result per item
// exits with the most severe item's code; slice 1 has none.
const (
	ExitOK        = 0
	ExitFailure   = 1 // any other failure, local ones included
	ExitRefused   = 2 // refused, with a fix: 403, and any 422 except the lint
	ExitConflict  = 3 // a version or state conflict (409)
	ExitAuth      = 4 // authentication (401)
	ExitLint      = 5 // the redaction lint (422 redaction_lint)
	ExitRetryable = 6 // retryable (429, 503), once the retries are spent
	ExitClaimLost = 7 // claim lost: claim_lost, claim_expired, idle or not_holder
	// ExitNothing is baton wait's own: it waited until its --timeout and
	// nothing happened (slice 2c plan, ruling 25).
	ExitNothing = 8
	// ExitTimeout is a request that the command's time-out, or a
	// cancellation, cut short, a wait to retry included. A11 names no code
	// of its own for it, so it is any other failure's; never 6, since the
	// retries were not spent.
	ExitTimeout = ExitFailure
)

// codeRedactionLint is the lint's refusal code. The command line may not
// import internal/problem (plan section 12), so the code is repeated here,
// and a test pins it to problem.CodeRedactionLint.
const codeRedactionLint = "redaction_lint"

// claimLost are the codes of a lost claim (slice 3); they exit 7 whatever
// their status.
var claimLost = map[string]bool{"claim_lost": true, "claim_expired": true, "idle": true, "not_holder": true}

// exitCode maps a server's answer to an exit code (appendix A11). Every
// other refusal the server sends as a problem document (400, 404, 413, 415,
// 426, 428) is a refusal with a fix too, so it exits 2. An answer from
// something in front of Baton (res.Edge) exits by what it is: Access's
// sign-in 4, as a 401 does, and its refusal 2, as a 403 does; an error
// page on a request that could be retried 6, whether or not its retries
// ran; any other 1.
func exitCode(res *client.Response) int {
	if res.OK() {
		return ExitOK
	}
	if guardExitCodes.Off() {
		return ExitFailure
	}
	if e := res.Edge; e != nil {
		switch {
		case e.Kind == client.EdgeSignIn:
			return ExitAuth
		case e.Kind == client.EdgeRefused:
			return ExitRefused
		case e.Kind == client.EdgeErrorPage && res.EdgeRetryable:
			return ExitRetryable
		}
		return ExitFailure
	}
	code, retryable := "", false
	if res.Problem != nil {
		code, retryable = res.Problem.Code, res.Problem.Retryable
	}
	switch {
	case claimLost[code]:
		return ExitClaimLost
	case res.Status == http.StatusUnauthorized:
		return ExitAuth
	case res.Status == http.StatusConflict:
		return ExitConflict
	case code == codeRedactionLint:
		return ExitLint
	case res.Status == http.StatusTooManyRequests || res.Status == http.StatusServiceUnavailable || retryable:
		return ExitRetryable
	case res.Status == http.StatusForbidden || res.Status == http.StatusUnprocessableEntity:
		return ExitRefused
	case res.Problem != nil && res.Status >= 400 && res.Status < 500:
		return ExitRefused
	}
	return ExitFailure
}

// waitExitCode maps an answer that ends baton wait to its exit code
// (appendix A11; slice 2c plan, rulings 25 and 34): any 401, and Access's
// sign-in, 4, as for every command; a 403 page from Cloudflare, Access's
// refusal or a firewall rule's, 2; any other refusal
// not marked retryable 2, a 409 and a 410 included, since sending it again
// cannot fix it (exitCode gives a 409 3); and any other answer that is not
// Baton's, a 524 on the long-poll among them, 1. It is never 6: baton wait
// backs off on a retryable answer and on an edge's error page instead of
// ending.
func waitExitCode(res *client.Response) int {
	if guardExitCodes.Off() {
		return ExitFailure
	}
	if e := res.Edge; e != nil {
		switch e.Kind {
		case client.EdgeSignIn:
			return ExitAuth
		case client.EdgeRefused:
			return ExitRefused
		}
		return ExitFailure
	}
	switch {
	case res.Status == http.StatusUnauthorized:
		return ExitAuth
	case res.Status >= 400 && res.Status < 500:
		return ExitRefused
	}
	return ExitFailure
}

// refused returns the error a refused answer makes: its status, code,
// detail, fix and any ask, exiting with the answer's code. An answer from something
// in front of Baton says so plainly (edgeError); dir is the configuration
// directory, whose Access file its fix reads. A success of Baton's is no
// refusal: given one, it exits 1, saying so.
func refused(res *client.Response, dir string) error {
	if res.Edge != nil {
		return edgeError(res, dir)
	}
	if res.OK() {
		return Exit(ExitFailure, fmt.Errorf("%s answered %s %s with %d %s, which is not the answer this command waits for: the server's API and this CLI's differ. Fix: use a baton build of the server's version",
			res.Server, res.Method, res.Path, res.Status, http.StatusText(res.Status)))
	}
	if p := res.Problem; p != nil {
		msg := fmt.Sprintf("%d %s: %s", p.Status, p.Code, p.Detail)
		if p.Fix != "" {
			msg += " Fix: " + p.Fix
		}
		// scope_missing's sentence for an agent to ask its person (R228).
		if ask, _ := p.Extra["ask"].(string); ask != "" {
			msg += " Ask: " + ask
		}
		if res.Attempts > 1 {
			msg += fmt.Sprintf(" (after %d attempts)", res.Attempts)
		}
		if res.NotRetried != "" {
			msg += " (" + res.NotRetried + ")"
		}
		return Exit(exitCode(res), fmt.Errorf("%s", msg))
	}
	return Exit(exitCode(res), res.Err())
}

// unreadable is the error of a success of Baton's that did not decode as
// its operation's answer (err, from client.Decode): the server's API and
// this CLI's differ. It exits 1. left says what that may leave behind, as
// "; a session may have started with no record here".
func unreadable(res *client.Response, err error, left string) error {
	return Exit(ExitFailure, fmt.Errorf("%s answered %s %s with %d %s, which this CLI could not read as its answer (%v): the server's API and this CLI's differ. Fix: use a baton build of the server's version%s",
		res.Server, res.Method, res.Path, res.Status, http.StatusText(res.Status), err, left))
}

// requestFailed is the error of a request that brought no answer to act on:
// the network failed, or the command's time-out (after timeout) or a
// cancellation ended it, perhaps while it waited to retry a refusal. A
// time-out says so and exits ExitTimeout.
func requestFailed(what string, timeout time.Duration, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return Exit(ExitTimeout, fmt.Errorf("%s: timed out after %s: %w", what, timeout, err))
	case errors.Is(err, context.Canceled):
		return Exit(ExitTimeout, fmt.Errorf("%s: cancelled: %w", what, err))
	}
	return fmt.Errorf("%s: %w", what, err)
}

// printBody writes an answer's body: indented on a terminal, as it came
// otherwise, with a final newline.
func printBody(w io.Writer, g *Globals, body []byte) error {
	if len(body) == 0 {
		return nil
	}
	g.notices.printed(body)
	if g.terminal && !g.JSON && json.Valid(body) {
		var b bytes.Buffer
		if json.Indent(&b, body, "", "  ") == nil {
			body = b.Bytes()
		}
	}
	if _, err := w.Write(body); err != nil {
		return err
	}
	if body[len(body)-1] != '\n' {
		_, err := w.Write([]byte{'\n'})
		return err
	}
	return nil
}

// printJSON writes v as indented JSON.
func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// reportRefusal prints a refusal's problem document when the output is
// JSON, so a script can read it, and returns the error to exit with. A
// proxy's page is never printed.
func reportRefusal(w io.Writer, g *Globals, res *client.Response) error {
	if g.JSON && res.Problem != nil {
		_ = printBody(w, g, res.Body)
	}
	return refused(res, g.dirPath())
}

// dirPath is the configuration directory's path, or "" when there is none
// to name.
func (g *Globals) dirPath() string {
	d, err := g.configDir()
	if err != nil {
		return ""
	}
	return d.path
}
