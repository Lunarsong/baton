package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
	"baton/internal/registry"
)

var guardSessionFirst = guard.Declare("cli_session_first", "baton call sends the connection token whenever one is held, even when a session is held")

var guardCallOwnCommand = guard.Declare("cli_call_own_command", "baton call sends session.start and connection.enroll, printing the new token instead of keeping it, past the held-session check")

// ownCommand names the command that makes each operation whose answer is a
// token to keep: baton call would print the token and keep nothing, past
// the check that a held session is ended first (finding
// cli-call-session-start-bypass).
var ownCommand = map[string]string{
	"session.start":     "baton session start",
	"connection.enroll": "baton enroll",
	// The request's code picks the connection token up once a human
	// approves; baton enroll --request keeps it in memory only.
	"enrolment.request": "baton enroll --request",
}

// The operation registry this binary was built with: every spec of the API
// contract, without handlers.
var (
	contractOnce sync.Once
	contract     *registry.Registry
)

// guardRoutedOnly keeps the operations only the server's own jobs run
// (registry.Spec.SystemOnly, such as decision.deadline) out of the CLI's
// registry: no route, tool or CLI command reaches them (slice 2b plan,
// ruling 3).
var guardRoutedOnly = guard.Declare("cli_routed_only",
	"the CLI's operation registry declares the operations only the server's own jobs run (SystemOnly) too")

func operations() *registry.Registry {
	contractOnce.Do(func() {
		contract = registry.New()
		api.Register(contract)
		if guardRoutedOnly.Off() {
			api.RegisterSystem(contract)
		}
	})
	return contract
}

// pollMargin is how much longer than its wait a long-poll may take.
const pollMargin = 30 * time.Second

// newCall is `baton call OPERATION [name=value]... [--body JSON | --body-file
// FILE | --body -]`.
func newCall(g *Globals) *cobra.Command {
	var body, bodyFile, errorFile, server, caFile, outFile string
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:   "call OPERATION [name=value]... [--body JSON | --body-file FILE | --body -] [--error-file F] [--out FILE] [--server URL [--ca-file FILE]]",
		Short: "Call any operation the credential allows and print its JSON answer, or write a file's bytes",
		Long: `Call any operation of the API by name (baton ops lists them; baton ops
NAME describes one's fields). Each name=value fills a path parameter, whose
value is letters, digits, '.', '_' and '-', or adds a query parameter
(repeatable).
The body is JSON from --body, --body-file, or standard input with --body -.
--error-file F reads an error or a trace here and puts only the error's
signature in the body: in signals.error, with its fingerprint, for
ticket.create and ticket.update (whose signals replace the ticket's, so the
body gives the rest of them), and in error for ticket.similar. The file never
leaves this host.

It uses the session token this configuration directory holds, otherwise the
connection token, which only reads here. It does not send session.start or
connection.enroll, whose tokens baton session start and baton enroll keep.
With no credential held, --server names the server, and --ca-file a PEM file
of certificate authorities to trust for this call only. The Cloudflare Access
token that baton cf-access set stored goes to its own https server only.

It prints the JSON answer, a refusal's problem document included, and never
a proxy's page. An operation whose answer is a file's bytes, such as
attachment.content and attachment.thumbnail, writes them to --out FILE, a new
file, then prints what it wrote as JSON; without --out, or with --out -, it
writes them to standard output, and at a terminal it refuses and sends
nothing: pass --out, or use baton download, which names the file. A file is
Baton's only when the answer carries Baton's ETag, naming the file's SHA-256,
which the bytes must match. It retries what the server marks retryable, and a
proxy's error page on a read or a keyed write, and exits with:

  0  success
  1  any other failure, a time-out (--timeout) included: a call whose
     next wait to retry would pass --timeout stops at once and prints
     the last answer; a proxy's page Baton did not send, when the
     request could not be retried (a write without an idempotency key,
     or a long-poll Cloudflare cut); and any other answer that is not
     Baton's, a 200 that is not JSON, or a file without Baton's ETag or
     whose bytes do not match it, included
  2  refused, with a fix (403, and any 422 except the lint), and Access's
     refusal (403)
  3  a version or state conflict (409)
  4  authentication (401), and Access's sign-in
  5  the redaction lint (422 redaction_lint)
  6  retryable: Baton's 429 and 503 marked retryable, and a proxy's
     error page on a read or a keyed write, once the retries are spent:
     four attempts, or 30 s of waiting between them, which it says
  7  claim lost`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			spec, ok := operations().Spec(args[0])
			if !ok {
				return fmt.Errorf("no operation %q: baton ops lists them", args[0])
			}
			if cmdFor, own := ownCommand[spec.Name]; own && !guardCallOwnCommand.Off() {
				return Exit(ExitRefused, fmt.Errorf("baton call does not send %s, whose answer is a token it would print and not keep: use %s, which keeps it owner-only in the configuration directory", spec.Name, cmdFor))
			}
			// baton call sends JSON: an upload's body is a multipart form
			// (registry.RawMultipart), which the server would refuse with
			// 415, so it is refused here and nothing is sent.
			if spec.Raw == registry.RawMultipart {
				return Exit(ExitRefused, fmt.Errorf("baton call sends a JSON body; %s takes a multipart/form-data form, so baton call does not send it", spec.Name))
			}
			// A file answer (registry.RawFile) is bytes: they go to --out,
			// or to standard output off a terminal, never to one.
			file := spec.Raw == registry.RawFile
			if outFile == "-" {
				outFile = "" // standard output, as for baton download
			}
			switch {
			case outFile != "" && !file:
				return fmt.Errorf("--out is for an operation whose answer is a file, such as attachment.content; %s answers JSON", spec.Name)
			case file && outFile == "" && isTTY(cmd.OutOrStdout()):
				return Exit(ExitRefused, fmt.Errorf("%s answers with a file's bytes, which baton call does not write to a terminal, so nothing was sent. Fix: pass --out FILE, or use baton download TICKET ATTACHMENT, which names the file", spec.Name))
			case outFile != "":
				if err := checkTarget(outFile, false, outFix); err != nil {
					return err
				}
			}
			req, err := buildRequest(spec, args[1:])
			if err != nil {
				return err
			}
			req.File = file
			raw, err := readBody(cmd.InOrStdin(), body, bodyFile, cmd.Flags().Changed("body"))
			if err != nil {
				return err
			}
			if raw != nil && !req.takesBody {
				return fmt.Errorf("%s takes no body", spec.Name)
			}
			if req.takesBody {
				if raw == nil {
					raw = []byte("{}")
				}
				req.Body = raw
			}
			if errorFile != "" {
				if req.Body, err = withErrorFile(spec.Name, req.Body, errorFile); err != nil {
					return err
				}
			}

			cred, err := chooseCredential(g, spec)
			if err != nil {
				return err
			}
			noteConnectionRead(cmd.ErrOrStderr(), "baton call", cred, spec)
			srv := cred.server
			if server != "" {
				s, err := client.ParseServer(server)
				if err != nil {
					return fmt.Errorf("--server: %w", err)
				}
				if srv != "" && !sameServer(srv, s) {
					return fmt.Errorf("--server %s is not the server the %s held in %s is for (%s)", s, cred.kind, cred.dir, srv)
				}
				srv = s
			}
			if srv == "" {
				return fmt.Errorf("no server: pass --server, or enrol this host first")
			}
			ca := cred.caFile
			if caFile != "" {
				if cred.kind != "" {
					return fmt.Errorf("--ca-file is for a call with no credential held; the %s in %s names its server's own", cred.kind, cred.dir)
				}
				if ca, err = filepath.Abs(caFile); err != nil {
					return err
				}
			}
			c, err := newClient(g, cred.dir, client.Options{Server: srv, CAFile: ca, Name: clientName(), Token: cred.token})
			if err != nil {
				return err
			}
			limit := timeout
			if w := req.Query.Get("wait"); w != "" {
				if n, err := strconv.Atoi(w); err == nil && n > 0 {
					limit = max(limit, time.Duration(n)*time.Second+pollMargin)
				}
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), limit)
			defer cancel()
			res, err := c.Do(ctx, req.Request)
			if err != nil {
				// The time-out or a cancellation may end a wait to retry:
				// the last answer is printed, for a script to read, but it
				// is not a refusal whose retries were spent. A proxy's
				// page is nothing a script can read, and is not printed.
				if res != nil && res.Edge == nil {
					_ = printBody(cmd.OutOrStdout(), g, res.Body)
				}
				return requestFailed(spec.Method+" "+req.Path, limit, err)
			}
			if file && res.OK() {
				return writeFileAnswer(cmd, res, spec.Name, outFile)
			}
			if res.Edge == nil {
				if err := printBody(cmd.OutOrStdout(), g, res.Body); err != nil {
					return err
				}
			}
			if !res.OK() {
				dir := cred.dir
				if dir == "" {
					dir = g.dirPath()
				}
				return refused(res, dir)
			}
			if !g.JSON {
				printWarnings(cmd.ErrOrStderr(), res.Body)
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&outFile, "out", "", "an operation whose answer is a file: write its bytes to this new file")
	f.StringVar(&body, "body", "", "the JSON body, or - to read it from standard input")
	f.StringVar(&bodyFile, "body-file", "", "a file holding the JSON body")
	f.StringVar(&errorFile, "error-file", "", "a file holding an error or a trace: it is read here, and only the error's signature goes in the body")
	f.StringVar(&server, "server", "", "the server's public URL, when no credential names it")
	f.StringVar(&caFile, "ca-file", "", "with no credential held: PEM file of certificate authorities to trust for this call")
	f.DurationVar(&timeout, "timeout", requestTimeout, "how long to wait for the answer (a long-poll waits its wait plus 30 s)")
	return cmd
}

// outFix is the fix for an --out file of baton call's that exists.
const outFix = "name a new file, or use baton download --out FILE --force to replace it"

// writeFileAnswer writes a file answer of Baton's, checked against its
// ETag, to the new file out, printing what it wrote, or to standard output
// when out is empty. Only attachment.thumbnail's ETag names a size; any
// other operation's names none, so the client checked the bytes' SHA-256.
func writeFileAnswer(cmd *cobra.Command, res *client.Response, op, out string) error {
	thumb := 0
	if op == "attachment.thumbnail" {
		thumb = -1
	}
	f, err := readFileAnswer(res, thumb)
	if err != nil {
		return err
	}
	if out == "" {
		_, err := bare(cmd.OutOrStdout()).Write(f.data)
		return err
	}
	if err := writeNew(out, f.data, false, outFix); err != nil {
		return err
	}
	return printSaved(cmd.OutOrStdout(), out, f)
}

// callRequest is a request built from an operation's spec and arguments.
type callRequest struct {
	client.Request
	takesBody bool
}

// buildRequest fills the spec's path from name=value arguments and makes
// the rest query parameters, refusing a name the operation does not take.
func buildRequest(spec *registry.Spec, args []string) (*callRequest, error) {
	shape, err := registry.InputShape(reflect.TypeOf(spec.In))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", spec.Name, err)
	}
	kinds := map[string]string{}
	for _, p := range shape.Params {
		name, _, _ := strings.Cut(p.Name, ",")
		kinds[name] = p.In
	}
	path := map[string]string{}
	query := url.Values{}
	for _, a := range args {
		name, value, ok := strings.Cut(a, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("argument %q is not name=value", a)
		}
		switch kinds[name] {
		case "path":
			if _, dup := path[name]; dup {
				return nil, fmt.Errorf("%s is given twice", name)
			}
			path[name] = value
		case "query":
			query.Add(name, value)
		default:
			return nil, fmt.Errorf("%s takes no parameter %q; it takes: %s", spec.Name, name, paramList(kinds))
		}
	}
	p, err := client.FillPath(spec.Path, path)
	if pe := (*client.PathValueError)(nil); errors.As(err, &pe) {
		return nil, fmt.Errorf("%s: %w", spec.Name, err)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w (pass it as name=value)", spec.Name, err)
	}
	return &callRequest{Request: client.Request{Method: spec.Method, Path: p, Query: query}, takesBody: shape.Body != nil}, nil
}

func paramList(kinds map[string]string) string {
	if len(kinds) == 0 {
		return "no parameters"
	}
	var out []string
	for n, in := range kinds {
		out = append(out, n+" ("+in+")")
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

// maxBody is the server's limit on a JSON body (plan section 2).
const maxBody = 1 << 20

// readBody returns the body from --body, --body-file or standard input
// (--body -), checked to be one JSON object of at most 1 MiB; nil when none
// was given.
func readBody(stdin io.Reader, body, file string, bodySet bool) ([]byte, error) {
	if bodySet && file != "" {
		return nil, errors.New("give the body with --body or --body-file, not both")
	}
	var raw []byte
	switch {
	case file != "":
		f, err := os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("--body-file: %w", err)
		}
		raw, err = io.ReadAll(io.LimitReader(f, maxBody+1))
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("--body-file: %w", err)
		}
	case bodySet && body == "-":
		b, err := io.ReadAll(io.LimitReader(stdin, maxBody+1))
		if err != nil {
			return nil, fmt.Errorf("reading the body: %w", err)
		}
		raw = b
	case bodySet:
		raw = []byte(body)
	default:
		return nil, nil
	}
	if len(raw) > maxBody {
		return nil, fmt.Errorf("the body is over %d bytes, the server's limit", maxBody)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, fmt.Errorf("the body must be one JSON object: %v", errOrNull(err))
	}
	return raw, nil
}

func errOrNull(err error) error {
	if err == nil {
		return errors.New("got null")
	}
	return err
}

// heldCredential is the token `baton call` sends.
type heldCredential struct {
	// kind is "session token", "connection token" or "" for none.
	kind, token, server, caFile, dir string
}

// chooseCredential picks the token for spec: the session token when one is
// held, otherwise the connection token (plan section 7). The connection
// token is sent instead only to an operation that takes it and no session,
// such as session.start. Without a configuration directory no token is
// sent. The directory is returned whenever it opened, with or without a
// credential, since a host that has stored only its Cloudflare Access
// token sends that from there.
func chooseCredential(g *Globals, spec *registry.Spec) (heldCredential, error) {
	d, err := g.configDir()
	if err != nil {
		return heldCredential{}, err
	}
	if err := d.open(false); err != nil {
		if errors.Is(err, errNoConfig) {
			return heldCredential{}, nil
		}
		return heldCredential{}, err
	}
	sess, _, err := d.session()
	if err != nil {
		return heldCredential{}, err
	}
	creds, _, err := d.credentials()
	if err != nil {
		return heldCredential{}, err
	}
	useSession := sess != nil
	if creds != nil && (guardSessionFirst.Off() || spec.Creds&registry.Session == 0 && spec.Creds.Has(registry.Connection)) {
		useSession = false
	}
	switch {
	case useSession:
		return heldCredential{kind: "session token", token: sess.SessionToken, server: sess.Server, caFile: sess.CAFile, dir: d.path}, nil
	case creds != nil:
		return heldCredential{kind: "connection token", token: creds.ConnectionToken, server: creds.Server, caFile: creds.CAFile, dir: d.path}, nil
	}
	return heldCredential{dir: d.path}, nil
}

// sameServer reports whether held, the server a configuration directory
// holds, is srv, a server ParseServer returned: the same origin, since an
// earlier version stored held as it was given (R205).
func sameServer(held, srv string) bool { return client.SameOrigin(held, srv) }
