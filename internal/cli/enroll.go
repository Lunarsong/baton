package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

// labelPattern is api.PatternLabel: a host label or a role label.
var labelPattern = regexp.MustCompile(api.PatternLabel)

// requestTimeout bounds one request of the client commands other than a
// long-poll.
const requestTimeout = 60 * time.Second

// uploadTimeout bounds baton attach and baton doc import, whose files may
// take the server's two minutes to arrive (httpapi.UploadTimeout) before
// its write begins.
var uploadTimeout = 150 * time.Second

// enrolled is what `baton enroll` prints: never the token.
type enrolled struct {
	Connection api.ConnectionEnrolled `json:"connection"`
	Server     string                 `json:"server"`
	InstallID  string                 `json:"install_id"`
	ConfigDir  string                 `json:"config_dir"`
	EventSeq   int64                  `json:"event_seq"`
	// EndedSession is the session the directory held, which --replace
	// ended.
	EndedSession string `json:"ended_session,omitempty"`
	// Extended: a request added its workspaces to the connection this
	// directory holds; without --replace its token is kept.
	Extended bool `json:"extended,omitempty"`
}

// newEnroll is `baton enroll --server URL --code CODE --host-label LABEL
// [--ca-file FILE] [--replace]`: it makes this configuration directory's
// install id once, exchanges the code for a connection token bound to it, and
// keeps the token owner-only in credentials.json (plan section 4).
//
// With --request instead of --code, the host asks to be let in, and a
// human approves it on the web (slice 2b follow-up plan, 1a): enroll
// prints the user code and the approval page, polls at the interval the
// server gives, and once approved picks the token up and stores it as
// above. The request code, which polls and picks up, is kept only in
// memory: never printed, never written.
func newEnroll(g *Globals) *cobra.Command {
	var server, code, hostLabel, caFile string
	var plainHTTP, replace bool
	var rq enrolRequestFlags
	cmd := &cobra.Command{
		Use:   "enroll --server URL --host-label LABEL (--code CODE | --request --agent HANDLE --role WS=ROLE...) [--ca-file FILE] [--replace]",
		Short: "Enrol this host as a connection, with the code an admin added it with, or ask a human to let it in",
		Long: `Enrol this host as a connection: exchange the one-time code an admin got
from adding the connection for a connection token, bound to this
configuration directory's install id. The host label must be the one the
admin entered. The token is kept owner-only in <config>/credentials.json and
never printed. A server's own page for agents, SERVER/agents, gives these
steps with its address, and its CLI builds when it serves them.

With --request, no admin has added the connection yet: the host asks to be
let in. enroll prints a user code and the approval page's address; a human
with the authority to add what it asks for opens the page on the web, types
the code the host shows, and approves, narrows or denies it. enroll polls at
the interval the server gives and, once approved, picks the connection token
up from this directory and stores it as above. The request's own code never
leaves memory. Denied, it exits 2 with the reason; expired, 3.

A host already enrolled that asks with --request, from the same
configuration directory and --server, for another workspace's role has the
approval added to its connection. The request sends the directory's
connection token as proof that the host holds that connection; the server
checks it and keeps nothing of it. The host keeps its connection token, or
with --replace, which sends the token as proof again, gets a new one for
the same connection, and the old one is revoked.

With no --scope the request asks for read, write and attach, which the
approver sees, ticked, and may untick. --scope asks for exactly the
permissions it names, so name attach too for an agent that attaches files
or imports documents with pictures.

  baton enroll --request --server URL --host-label box-k --agent coord-1 \
    --new-agent --role PA=coordinator --scope read,write,attach,decide \
    --note "Coordinator for Project A"

A session this directory holds belongs to the enrolment it replaces. If the
server says it is still live, enroll refuses before using the code or asking
anyone, so that no session token is left live unrecorded: end it with baton
session end, or pass --replace to end it first. One that has ended is
forgotten.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			srv, err := client.ParseServer(server)
			if err != nil {
				return fmt.Errorf("--server: %w", err)
			}
			if err := client.CheckPlainHTTP(srv, plainHTTP); err != nil {
				return fmt.Errorf("--server: %w", err)
			}
			code = strings.TrimSpace(code)
			var ask *api.EnrolmentRequestBody
			switch {
			case rq.request && code != "":
				return fmt.Errorf("--code and --request are two ways to enrol: pass one")
			case rq.request:
				if ask, err = rq.body(hostLabel); err != nil {
					return err
				}
			case code == "":
				return fmt.Errorf("--code is required: the enrolment code shown when the connection was added (or --request, to ask a human to let it in)")
			case rq.given(cmd):
				return fmt.Errorf("--agent, --new-agent, --workspace, --role, --scope, --binding and --note go with --request")
			}
			if !labelPattern.MatchString(hostLabel) {
				return fmt.Errorf("--host-label %q must be the label the admin entered: letters, digits, '.', '_' and '-', at most 40", hostLabel)
			}
			if caFile != "" {
				if caFile, err = filepath.Abs(caFile); err != nil {
					return err
				}
			}
			d, err := g.configDir()
			if err != nil {
				return err
			}
			if err := d.open(true); err != nil {
				return err
			}
			unlock, err := d.lock()
			if err != nil {
				return err
			}
			defer unlock()
			installID, _, err := d.installID(true)
			if err != nil {
				return err
			}
			// The connection token this directory holds for this server
			// proves the host holds its connection (R202): sent with the
			// request, and with a pickup taking a new token, never to
			// another server. It is read before anything is ended or sent,
			// and a failed read is reported, never taken as no token held
			// (R205).
			var held *credentials
			if ask != nil {
				h, found, err := d.credentials()
				if err != nil {
					return fmt.Errorf("reading the connection token this directory holds, which a request sends as proof: %w; nothing was sent", err)
				}
				if found && sameServer(h.Server, srv) && h.InstallID == installID {
					held = h
				}
			}
			// Before the code, which works once, is sent; for a request,
			// before a human is asked.
			notDone := "the enrolment code was not sent"
			if ask != nil {
				notDone = "nobody was asked"
			}
			// The connection the directory holds, which this one may replace;
			// a damaged file names none.
			before, _, _ := d.credentials()
			if ask != nil && before != nil && before.Connection.Agent != ask.Agent {
				notDone += fmt.Sprintf(". This directory is %s's: to enrol %s beside it, pass --config-dir DIR, a directory of its own", before.Connection.Agent, ask.Agent)
			}
			ended, err := releaseHeld(cmd, g, d, replace, "host enrolled again", notDone)
			if err != nil {
				return err
			}
			c, err := newClient(g, d.path, client.Options{Server: srv, CAFile: caFile, Name: clientName()})
			if err != nil {
				return err
			}
			pick := api.ConnectionEnrollBody{InstallID: installID, HostLabel: hostLabel, ClientVersion: Version, Replace: replace}
			if ask != nil {
				ask.InstallID = installID
				if held != nil {
					ask.Proof = held.ConnectionToken
					if replace {
						pick.Proof = held.ConnectionToken
					}
				}
				if code, err = askToEnrol(cmd, g, srv, caFile, *ask, d); err != nil {
					return err
				}
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
			defer cancel()
			out, res, err := c.Enroll(ctx, code, pick)
			if res == nil {
				return fmt.Errorf("enrolling at %s: %w", srv, err)
			}
			if err != nil {
				if res.OK() {
					return unreadable(res, err, "; the enrolment code may be spent, and the connection enrolled with a token nothing holds: ask its responsible human or an admin to revoke it (connection.revoke), and to add the connection again for a new code")
				}
				return reportRefusal(cmd.OutOrStdout(), g, res)
			}
			token := out.ConnectionToken
			if out.Extended && token == "" {
				// The request added its workspaces to the connection this
				// directory holds, which keeps its token (BAT-25).
				held, found, err := d.credentials()
				if err != nil || !found || held.Connection.ID != out.Connection.ID {
					return fmt.Errorf("connection %s (%s) now lists %s, but this directory does not hold its token: run this again with --replace for a new one",
						out.Connection.ID, out.Connection.HostLabel, andMore(out.Connection.Workspaces, out.Connection.WorkspacesCount))
				}
				token = held.ConnectionToken
			}
			if token == "" {
				return fmt.Errorf("the server's answer holds no connection token")
			}
			if err := d.writeJSON(credentialsFile, credentials{
				Server: srv, CAFile: caFile, InstallID: installID, Connection: out.Connection, ConnectionToken: token,
			}); err != nil {
				// The code is spent and the connection enrolled: its token
				// cannot end itself, so name what does (finding
				// cli-write-failure-orphan).
				return fmt.Errorf("storing the connection token failed (%v): the enrolment code is spent and connection %s (%s) is enrolled with a token nothing holds; ask its responsible human or an admin to revoke it (connection.revoke), and to add the connection again for a new code",
					err, out.Connection.ID, out.Connection.HostLabel)
			}
			// The same agent's earlier connection on this server was revoked
			// before this one could be enrolled here: no word is owed.
			if before != nil && (before.Connection.Agent != out.Connection.Agent || !sameServer(before.Server, srv)) {
				was, at := before.Connection, ""
				if !sameServer(before.Server, srv) {
					at = " at " + before.Server
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "This directory was %s's, as %s in %s%s. It is now %s's, as %s, and the token it held for the first is gone.\nTo run both here, enrol the first again with --config-dir DIR, a directory of its own. This did not revoke the first's connection: its human or an admin can.\n",
					was.Agent, was.HostLabel, andMore(was.Workspaces, was.WorkspacesCount), at, out.Connection.Agent, out.Connection.HostLabel)
			}
			e := enrolled{Connection: out.Connection, Server: srv, InstallID: installID, ConfigDir: d.path, EventSeq: out.EventSeq, EndedSession: ended,
				Extended: out.Extended}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), e)
			}
			if ended != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Session %s, held before, ended.\n", ended)
			}
			if out.Extended {
				kept := "The connection token is unchanged, in %s."
				if out.ConnectionToken != "" {
					kept = "A new connection token is stored owner-only in %s; the old one is revoked."
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Extended %s's connection %s for %s (workspaces %s; responsible: %s).\n"+kept+"\nNext: baton session start --role WS=ROLE\n",
					out.Connection.HostLabel, out.Connection.ID, out.Connection.Agent, andMore(out.Connection.Workspaces, out.Connection.WorkspacesCount),
					out.Connection.Responsible, d.file(credentialsFile))
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Enrolled %s as %s for %s (workspaces %s; responsible: %s).\nThe connection token is stored owner-only in %s.\nNext: baton session start --role WS=ROLE\n",
				out.Connection.HostLabel, out.Connection.ID, out.Connection.Agent, andMore(out.Connection.Workspaces, out.Connection.WorkspacesCount), out.Connection.Responsible,
				d.file(credentialsFile))
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&server, "server", "", "the server's public URL, as the enrol command names it (required)")
	f.StringVar(&code, "code", "", "the one-time enrolment code (required without --request)")
	f.StringVar(&hostLabel, "host-label", "", "this host's label, exactly as the admin entered it (required)")
	f.StringVar(&caFile, "ca-file", "", "PEM file of a private certificate authority to trust")
	f.BoolVar(&plainHTTP, "allow-plain-http", false, "accept an http:// server that is not on this host (tokens then cross the network unencrypted)")
	f.BoolVar(&replace, "replace", false, "end the session this directory holds first, if it is still live; when a request adds to this directory's connection, take a new connection token for it")
	rq.flags(cmd)
	return cmd
}

// enrolScopes are the scopes enrolment.request accepts, read from the enum
// its body's schema validates against, so --scope's help cannot drift from
// the server.
func enrolScopes() []string {
	f, _ := reflect.TypeOf(api.EnrolmentRequestBody{}).FieldByName("Scopes")
	return strings.Split(f.Tag.Get("enum"), ",")
}

// enrolRequestFlags are `baton enroll --request`'s flags.
type enrolRequestFlags struct {
	request    bool
	agent      string
	newAgent   bool
	workspaces []string
	roles      []string
	scopes     []string
	binding    string
	note       string
}

func (r *enrolRequestFlags) flags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.BoolVar(&r.request, "request", false, "ask a human to let this host in as a connection, rather than use a code an admin got")
	f.StringVar(&r.agent, "agent", "", "with --request: the agent the connection is for (required)")
	f.BoolVar(&r.newAgent, "new-agent", false, "with --request: the approval creates the agent; without it, the agent must exist")
	f.StringSliceVar(&r.workspaces, "workspace", nil, "with --request: a workspace to join (repeatable, or comma-separated); with no --role there, it asks for the workspace's default role")
	f.StringArrayVar(&r.roles, "role", nil, "with --request: WS=ROLE, the agent's role in a workspace (repeatable); names the workspace too")
	f.StringSliceVar(&r.scopes, "scope", []string{"read", "write", "attach"}, "with --request: the connection's permissions (scopes), exactly those named: "+strings.Join(enrolScopes(), ", "))
	f.StringVar(&r.binding, "binding", "", "with --request: the address binding asked for, subnet (the default), exact or off")
	f.StringVar(&r.note, "note", "", "with --request: a note for the approver, plain text, at most 300 characters")
}

// given reports whether any request flag was set.
func (r *enrolRequestFlags) given(cmd *cobra.Command) bool {
	for _, n := range []string{"agent", "new-agent", "workspace", "role", "scope", "binding", "note"} {
		if cmd.Flags().Changed(n) {
			return true
		}
	}
	return false
}

// handlePattern is a person's or an agent's handle.
var handlePattern = regexp.MustCompile(api.PatternHandle)

// body builds enrolment.request's body from the flags; the install id is
// added once the configuration directory is open.
func (r *enrolRequestFlags) body(hostLabel string) (*api.EnrolmentRequestBody, error) {
	if !handlePattern.MatchString(r.agent) {
		return nil, fmt.Errorf("--agent %q must be the agent's handle: lower-case letters, digits, '.', '_' and '-', at most 40", r.agent)
	}
	role := map[string]string{}
	var order []string
	add := func(ws string) error {
		if !workspacePattern.MatchString(ws) {
			return fmt.Errorf("%q is not a workspace key such as PA", ws)
		}
		if _, ok := role[ws]; !ok {
			role[ws] = ""
			order = append(order, ws)
		}
		return nil
	}
	for _, ws := range r.workspaces {
		if err := add(strings.TrimSpace(ws)); err != nil {
			return nil, fmt.Errorf("--workspace: %w", err)
		}
	}
	for _, wr := range r.roles {
		ws, label, ok := strings.Cut(wr, "=")
		ws, label = strings.TrimSpace(ws), strings.TrimSpace(label)
		if !ok || label == "" {
			return nil, fmt.Errorf("--role %q must be WS=ROLE, such as PA=coordinator", wr)
		}
		if err := add(ws); err != nil {
			return nil, fmt.Errorf("--role: %w", err)
		}
		if role[ws] != "" && role[ws] != label {
			return nil, fmt.Errorf("--role names two roles in %s (%s and %s): an agent's connection acts in one role per workspace", ws, role[ws], label)
		}
		if !labelPattern.MatchString(label) {
			return nil, fmt.Errorf("--role %q: the role must be letters, digits, '.', '_' and '-', at most 40", wr)
		}
		role[ws] = label
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("--request needs a workspace: --workspace WS, or --role WS=ROLE to name the agent's role there")
	}
	b := &api.EnrolmentRequestBody{HostLabel: hostLabel, ClientVersion: Version, Agent: r.agent, NewAgent: r.newAgent,
		AddressBinding: r.binding, Note: r.note}
	for _, ws := range order {
		// A workspace with no --role asks for its default role, which the
		// approver sees and may change.
		b.Workspaces = append(b.Workspaces, api.EnrolmentWorkspace{Workspace: ws, Role: role[ws]})
	}
	seen := map[string]bool{}
	for _, sc := range r.scopes {
		sc = strings.TrimSpace(sc)
		if sc == "" || seen[sc] {
			continue
		}
		seen[sc] = true
		b.Scopes = append(b.Scopes, sc)
	}
	if len(b.Scopes) == 0 {
		all := enrolScopes()
		return nil, fmt.Errorf("--scope names no scope: %s or %s", strings.Join(all[:len(all)-1], ", "), all[len(all)-1])
	}
	if n := len([]rune(r.note)); n > 300 {
		return nil, fmt.Errorf("--note is %d characters; at most 300", n)
	}
	return b, nil
}

// The request's polling (RFC 8628, section 3.5).
const (
	// requestWaitMax bounds how long enroll waits for a human: a request
	// lives 10 minutes by the server's clock, and the server's answer
	// ends the wait before this does.
	requestWaitMax = 15 * time.Minute
	// pollErrorsMax is how many polls in a row may fail in transport
	// before enroll gives up.
	pollErrorsMax = 5
	// slowDown is what a poll refused as early adds to the interval.
	slowDown = 5
)

// pollUnit is one second of the server's interval; tests shorten it.
var pollUnit = time.Second

var (
	guardRequestCodeMemory = guard.Declare("cli_request_code_memory",
		"enroll --request writes the request's code into the configuration directory, where it outlives the command")
	guardPollWait = guard.Declare("cli_poll_wait",
		"enroll --request polls at once, without the interval the server gives or the slow-down an early poll earns")
)

// waiting is what enroll --request prints as soon as it has asked: never
// the request's code.
type waiting struct {
	Request                 api.EnrolmentRequestRef `json:"request"`
	UserCode                string                  `json:"user_code"`
	VerificationURI         string                  `json:"verification_uri"`
	VerificationURIComplete string                  `json:"verification_uri_complete"`
	ExpiresAt               int64                   `json:"expires_at"`
	Interval                int                     `json:"interval"`
}

// askToEnrol sends enrolment.request, prints the user code and the
// approval page, and polls enrolment.status until a human approves the
// request, which it returns the code of, for connection.enroll. A denial,
// an expiry or another refusal is the error to exit with.
func askToEnrol(cmd *cobra.Command, g *Globals, srv, caFile string, ask api.EnrolmentRequestBody, d *configDir) (string, error) {
	// No automatic retries: a refused request is reported, and the polls
	// keep their own pace.
	c, err := newClient(g, d.path, client.Options{Server: srv, CAFile: caFile, Name: clientName(), MaxAttempts: 1})
	if err != nil {
		return "", err
	}
	// The request names no origin: the server accepts a device's
	// enrolment.request without one, as a command-line client sends it, and
	// holds only one naming another origin, as a browser's would, to its
	// own (ruling R82f). So --server may be any name the server answers
	// to.
	ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
	res, err := c.Call(ctx, "enrolment.request", nil, ask)
	cancel()
	if err != nil {
		return "", requestFailed("asking to enrol at "+srv, requestTimeout, err)
	}
	if !res.OK() {
		return "", reportRefusal(cmd.OutOrStdout(), g, res)
	}
	out, err := client.Decode[api.EnrolmentRequestOut](res)
	if err != nil {
		return "", unreadable(res, err, "")
	}
	code := out.RequestCode
	if code == "" {
		return "", fmt.Errorf("the server's answer holds no request code")
	}
	if guardRequestCodeMemory.Off() {
		b, _ := json.Marshal(map[string]string{"request_code": code})
		_ = os.WriteFile(d.file("request.json"), b, 0o600)
	}
	w := waiting{Request: out.Request, UserCode: out.UserCode, VerificationURI: out.VerificationURI,
		VerificationURIComplete: out.VerificationURIComplete, ExpiresAt: out.ExpiresAt, Interval: out.Interval}
	stdout := cmd.OutOrStdout()
	if g.JSON {
		// One line, at once, so a script reads the code while enroll waits.
		b, err := json.Marshal(w)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(stdout, "%s\n", b)
	} else {
		fmt.Fprintf(stdout, "Asked to enrol %s for %s.\nTo approve, a human opens %s\nor %s and types the code %s.\nWaiting for approval (the request expires at %s)...\n",
			ask.HostLabel, ask.Agent, out.VerificationURIComplete, out.VerificationURI, out.UserCode,
			time.UnixMilli(out.ExpiresAt).Local().Format("15:04:05"))
	}
	// A command that waits for this directory meanwhile says this.
	_ = d.writeFile(lockNoteFile, lockNote(waitsUntil(time.UnixMilli(out.ExpiresAt), time.Now()),
		fmt.Sprintf("baton enroll --request waits there for a human to approve %s at %s, and the directory is then %s's. To go on without it, stop that command. To run another agent, pass --config-dir DIR, a directory of its own.",
			ask.Agent, out.VerificationURI, ask.Agent)))
	defer func() { _ = d.remove(lockNoteFile) }()
	if err := pollApproval(cmd.Context(), c.WithToken(code), out.Interval, cmd, g); err != nil {
		return "", err
	}
	return code, nil
}

// waitsUntil is when a wait begun at now for a request ends at the latest,
// by this computer's clock: the request's expiry, by the server's, unless
// the two clocks are so far apart that it is past already, or later than
// pollApproval waits; then it is when pollApproval stops.
func waitsUntil(expires, now time.Time) time.Time {
	if last := now.Add(requestWaitMax); !expires.After(now) || expires.After(last) {
		return last
	}
	return expires
}

// pollApproval polls enrolment.status with the request's code until the
// request is approved. It waits the interval the server gives between
// polls, adds 5 s when a poll is refused as early, and stops on a denial,
// an expiry or any other refusal.
func pollApproval(parent context.Context, c *client.Client, interval int, cmd *cobra.Command, g *Globals) error {
	ctx, cancel := context.WithTimeout(parent, requestWaitMax)
	defer cancel()
	if interval <= 0 {
		interval = 5
	}
	wait := time.Duration(interval) * pollUnit
	failures := 0
	for {
		if guardPollWait.Off() {
			wait = 0
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return requestFailed("waiting for a human to approve the request", requestWaitMax, ctx.Err())
		case <-t.C:
		}
		res, err := c.Call(ctx, "enrolment.status", nil, nil)
		if err != nil {
			if ctx.Err() != nil {
				return requestFailed("waiting for a human to approve the request", requestWaitMax, err)
			}
			if failures++; failures >= pollErrorsMax {
				return fmt.Errorf("polling the request failed %d times in a row: %w", failures, err)
			}
			wait = time.Duration(interval) * pollUnit
			continue
		}
		failures = 0
		switch {
		case res.OK():
			st, err := client.Decode[api.EnrolmentStatusOut](res)
			if err != nil {
				return unreadable(res, err, "")
			}
			if st.State == "approved" {
				return nil
			}
			if st.Interval > 0 {
				interval = st.Interval
			}
			wait = time.Duration(interval) * pollUnit
		case res.Status == http.StatusTooManyRequests:
			// Polled early (RFC 8628's slow_down): 5 s more from now on,
			// and at least the wait the server names.
			interval += slowDown
			wait = time.Duration(interval) * pollUnit
			if p := res.Problem; p != nil && p.RetryAfterMs > 0 {
				wait = max(wait, time.Duration(p.RetryAfterMs)*time.Millisecond*pollUnit/time.Second)
			}
		case res.Problem != nil && res.Problem.Retryable:
			wait = time.Duration(interval) * pollUnit
			if res.Problem.RetryAfterMs > 0 {
				wait = max(wait, time.Duration(res.Problem.RetryAfterMs)*time.Millisecond*pollUnit/time.Second)
			}
		default:
			return reportRefusal(cmd.OutOrStdout(), g, res)
		}
	}
}
