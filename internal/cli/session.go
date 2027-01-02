package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

var guardAndMore = guard.Declare("cli_and_more", "the client prints a list an answer cut to its budget as if it were whole, without saying how many it left out")

var guardSessionReplace = guard.Declare("cli_session_replace", "baton session start and baton enroll replace a held session that is still live without ending it, leaving its token live with no local record")

var guardEdge401Kept = guard.Declare("cli_edge_401_kept", "baton session end, session start and enroll take a 401 that is not Baton's (Access's sign-in) to mean the held session has ended, and forget a session that may still be live")

var guardUnreadableKept = guard.Declare("cli_unreadable_kept", "baton session start --replace and enroll --replace take a success they cannot read, from ending the held session, to mean it has ended, and forget a session that may still be live")

// leftEnds says when a session left live with no record here ends, as the
// server ends it: unseen for api.SessionUnseen with no live claim held (the
// sweep and every call spare a holder), or at api.SessionLife; and how to
// end it sooner.
// Its token is lost, so baton session end cannot.
var leftEnds = fmt.Sprintf("it ends once unseen for %d minutes, unless it holds a live claim, and at %d hours at the latest; its human or an admin can end it sooner with session.revoke",
	int(api.SessionUnseen.Minutes()), int(api.SessionLife.Hours()))

// sessionLeft is what a session start whose outcome is unknown may leave
// behind.
var sessionLeft = "; a session may have started with no record here: " + leftEnds

// sessionEnded reports whether res says that the session whose token was
// sent has ended: Baton's 401, with its problem document. A 401 with none
// is Cloudflare Access's sign-in, which says nothing of the session.
func sessionEnded(res *client.Response) bool {
	return res.Status == http.StatusUnauthorized && (res.Problem != nil || guardEdge401Kept.Off())
}

// workspacePattern is api.PatternWorkspace.
var workspacePattern = regexp.MustCompile(api.PatternWorkspace)

// The credential kinds that start a session, as session.json records them.
const (
	credConnection = "connection_token"
	credPersonal   = "personal_token"
)

// sessionShown is what the session commands print: never the token.
type sessionShown struct {
	// Session is session.start's answer, or session.get's, with the
	// permissions behind the session, for `session show`.
	Session    api.SessionDetail `json:"session"`
	Server     string            `json:"server"`
	Credential string            `json:"credential"`
	ConfigDir  string            `json:"config_dir"`
	EventSeq   int64             `json:"event_seq,omitempty"`
	// Expired is set by `session show` when the session's 24 hours have
	// passed by this host's clock.
	Expired bool `json:"expired,omitempty"`
	// FromFile is set by `session show` when the session shown is the copy
	// session.json holds, saying why: the server was not reached, or did
	// not answer with the session.
	FromFile string `json:"from_file,omitempty"`
	// Digest is the session-start digest session.start answered, the only
	// read of the session's first window, and DigestOmitted says the
	// server left it out (slice 2d plan, sections 2 and 9).
	Digest        *api.Digest             `json:"digest,omitempty"`
	DigestOmitted bool                    `json:"digest_omitted,omitempty"`
	AgentRules    []api.SessionAgentRules `json:"agent_rules,omitempty"`
	// Coordinating is session.start's, as the server sent it: where the
	// agent may act for people, and with which powers.
	Coordinating []api.SessionCoordinating `json:"coordinating,omitempty"`
	ArcGuide     string                    `json:"arc_guide,omitempty"`
	// EndedSession is the session the directory held, which --replace
	// ended.
	EndedSession string `json:"ended_session,omitempty"`
	// Rotation is what --rotate did with the held session's claims.
	Rotation *rotation `json:"rotation,omitempty"`
	// Before are the ids of the sessions a rotation left, and Next the
	// command that finishes it, for `session show`.
	Before []string `json:"before,omitempty"`
	Next   string   `json:"next,omitempty"`
}

// newSession is `baton session start|end|show`.
func newSession(g *Globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "session",
		Short: "Start, end or show this configuration directory's session",
		Long: `An agent's writes need a session: baton session start exchanges the
connection token for a session token, valid at most 24 hours from this
address, kept owner-only in <config>/session.json. baton call uses it.
With --name NAME, the session is kept in <config>/session-NAME.json beside
the first, which stays live, and a command acts as it with --session NAME:
a review lane's second session.`,
	}
	cmd.PersistentFlags().StringVar(&g.Session, "name", "", "the session's name, to keep it beside the first (the same as --session)")
	cmd.AddCommand(newSessionStart(g), newSessionEnd(g), newSessionShow(g))
	return cmd
}

// parseRoles reads --role WS=ROLE flags into acting_roles.
func parseRoles(roles []string) (map[string]string, error) {
	if len(roles) == 0 {
		return nil, fmt.Errorf("--role WS=ROLE is required: the role to act in, per workspace, such as --role PA=implementer")
	}
	out := map[string]string{}
	for _, r := range roles {
		ws, role, ok := strings.Cut(r, "=")
		if !ok || !workspacePattern.MatchString(ws) || !labelPattern.MatchString(role) {
			return nil, fmt.Errorf("--role %q must be WS=ROLE, such as PA=implementer", r)
		}
		if _, dup := out[ws]; dup {
			return nil, fmt.Errorf("--role names %s twice: a session acts in one role per workspace", ws)
		}
		out[ws] = role
	}
	return out, nil
}

// newSessionStart is `baton session start --role WS=ROLE... [--model M]
// [--harness H] [--token-file FILE --host-label LABEL] [--replace]`.
func newSessionStart(g *Globals) *cobra.Command {
	var roles []string
	var model, harness, harnessVersion, tokenFile, hostLabel, server, caFile string
	var plainHTTP, replace, rotate bool
	cmd := &cobra.Command{
		Use:   "start --role WS=ROLE... [--model M] [--harness H] [--token-file FILE --host-label LABEL --server URL] [--replace | --rotate]",
		Short: "Start a session: an agent run with the connection token, or a human CLI session with a personal token",
		Long: `Start a session and keep its token owner-only in <config>/session.json.

With the connection token that baton enroll stored, it starts an agent run: the
install id and host label come from the enrolment, and each --role must be a
role label the agent holds in that workspace.

With --token-file FILE, it starts a human CLI session with the personal token
in FILE, which never passes the human-only floor. Its install id (made here
if this directory has none) and --host-label are reported, not enrolled.

The directory holds one session. If it holds one that the server says is
still live, start refuses before starting another, so that no session token
is left live unrecorded: end it with baton session end, or pass --replace to
end it first. One that has ended is replaced. --replace refuses while the held
session holds claims, which ending it would leave to be revoked.

--rotate replaces an agent run's session and keeps its claims: it starts the
new session and stores it, resumes each claim the held session holds with a
resume: true takeover, then ends the held session. It needs a --role for each
workspace the held session acts in, but for one that is no longer the agent's.
A claim it cannot resume is named, and the command exits non-zero.

On a slow line a claim may get no answer, though it is asked for twice. The
held session then stays live with that claim, and its token stays in
<config>/session.json: the command says what is left, exits non-zero and names
the command that finishes it, the same --rotate again. That one takes the
claims left and ends the session before in the session just started, and
starts no other, unless the server no longer takes that one from here, it is
12 hours old, or other roles are asked for. Run it soon: a claim that nobody
renews lapses.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			acting, err := parseRoles(roles)
			if err != nil {
				return err
			}
			d, err := g.configDir()
			if err != nil {
				return err
			}
			personal := tokenFile != ""
			if err := d.open(personal); err != nil {
				return err
			}
			unlock, err := d.lock()
			if err != nil {
				return err
			}
			defer unlock()
			body := api.SessionStartBody{ActingRoles: acting, ClientVersion: Version, Model: model, Harness: harness, HarnessVersion: harnessVersion}
			var token, srv, ca, kind string
			if personal {
				if !labelPattern.MatchString(hostLabel) {
					return fmt.Errorf("--host-label is required with --token-file, as letters, digits, '.', '_' and '-': it is reported as this host's label")
				}
				if token, err = readTokenFile(tokenFile); err != nil {
					return err
				}
				if body.InstallID, _, err = d.installIDForTokenSession(); err != nil {
					return err
				}
				ca = caFile
				given := server != ""
				if server == "" {
					// The server this host enrolled with, and the
					// certificate authority it trusts there.
					if creds, found, _ := d.credentials(); found {
						server = creds.Server
						if ca == "" {
							ca = creds.CAFile
						}
					}
				}
				if server == "" {
					return fmt.Errorf("--server is required with --token-file")
				}
				if srv, err = client.ParseServer(server); err != nil {
					return fmt.Errorf("--server: %w", err)
				}
				if given {
					// The enrolled server passed this check at enrolment.
					if err := client.CheckPlainHTTP(srv, plainHTTP); err != nil {
						return fmt.Errorf("--server: %w", err)
					}
				}
				if ca != "" {
					if ca, err = filepath.Abs(ca); err != nil {
						return err
					}
				}
				body.HostLabel, kind = hostLabel, credPersonal
			} else {
				creds, found, err := d.credentials()
				if err != nil {
					return err
				}
				if !found {
					return Exit(ExitAuth, fmt.Errorf("%s holds no connection token: run baton enroll first, or pass --token-file for a human CLI session", d.path))
				}
				if server != "" {
					if s, err := client.ParseServer(server); err != nil || !sameServer(creds.Server, s) {
						return fmt.Errorf("--server %s is not the server this host enrolled with (%s)", server, creds.Server)
					}
				}
				token, srv, ca, kind = creds.ConnectionToken, creds.Server, creds.CAFile, credConnection
				body.InstallID, body.HostLabel = creds.InstallID, creds.Connection.HostLabel
				if hostLabel != "" {
					body.HostLabel = hostLabel
				}
			}
			var ended string
			var held *sessionState
			switch {
			case rotate && replace:
				return fmt.Errorf("pass --rotate or --replace, not both: --rotate keeps the held session's claims, --replace ends it first")
			case rotate && personal:
				return fmt.Errorf("--rotate resumes claims on this host's connection, so it starts an agent run with the connection token baton enroll stored, not with --token-file")
			case rotate:
				if held, err = rotateHeld(cmd.Context(), g, d, srv, acting); held != nil && held.finishable(acting, time.Now()) {
					if done, err := finishHere(cmd, g, d, held, acting); done {
						return err
					}
				}
			default:
				ended, err = releaseHeld(cmd, g, d, replace, "replaced by baton session start --replace", "no session was started")
			}
			if err != nil {
				return err
			}
			c, err := newClient(g, d.path, client.Options{Server: srv, CAFile: ca, Name: clientName(), Token: token})
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
			defer cancel()
			out, res, err := c.StartSession(ctx, body)
			if res == nil {
				// The request may have reached the server: a session may
				// have started, as after an answer that cannot be read.
				return fmt.Errorf("starting a session at %s: %w%s", srv, err, sessionLeft)
			}
			if err != nil {
				if res.OK() {
					return unreadable(res, err, sessionLeft)
				}
				return reportRefusal(cmd.OutOrStdout(), g, res)
			}
			if out.SessionToken == "" || out.Session.ID == "" {
				return fmt.Errorf("the server's answer holds no session or session token")
			}
			st := sessionState{Server: srv, CAFile: ca, Credential: kind, Session: out.Session, SessionToken: out.SessionToken}
			if held != nil {
				// The held session's token stays beside the new one's until
				// that session has ended.
				st.Before, st.Left, st.Unread, st.RotatedAt = held.all(), held.Left, held.Unread, time.Now().UnixMilli()
			}
			if err := d.writeSession(&st); err != nil {
				return endUnstored(cmd, g, d.path, srv, ca, out.Session.ID, out.SessionToken, err)
			}
			var rotated *rotation
			if held != nil {
				// A3's order: the new session is stored; resume the held
				// session's claims, then end it.
				f := &finishing{g: g, d: d, st: &st, c: c.WithToken(out.SessionToken), next: rotateCommand(g, acting)}
				rotated = f.run(cmd.Context())
				ended = rotated.endedSession()
			}
			failed := rotated.err("the new session is started and stored")
			shown := sessionShown{Session: api.SessionDetail{SessionView: out.Session}, Server: srv, Credential: kind, ConfigDir: d.path, EventSeq: out.EventSeq, EndedSession: ended,
				Digest: out.Digest, DigestOmitted: out.DigestOmitted, AgentRules: out.AgentRules, Coordinating: out.Coordinating, ArcGuide: out.ArcGuide, Rotation: rotated}
			if g.JSON {
				if err := printJSON(cmd.OutOrStdout(), shown); err != nil {
					return err
				}
				return failed
			}
			if rotated != nil {
				fmt.Fprint(cmd.OutOrStdout(), rotated.endedText())
			} else if ended != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Session %s, held before, ended.\n", ended)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Session %s started: %s.\nIts token is stored owner-only in %s; baton call uses it.\n",
				out.Session.ID, describeSession(out.Session), d.file(d.sessionFile()))
			fmt.Fprint(cmd.OutOrStdout(), rotated.resumedText())
			fmt.Fprint(cmd.OutOrStdout(), digestText(out.Digest, out.DigestOmitted))
			fmt.Fprint(cmd.OutOrStdout(), agentRulesText(out.AgentRules))
			fmt.Fprint(cmd.OutOrStdout(), coordinatingText(out.Coordinating))
			fmt.Fprint(cmd.OutOrStdout(), arcGuideText(out.ArcGuide))
			return failed
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&roles, "role", nil, "WS=ROLE: the role to act in, per workspace (repeatable; at least one)")
	f.StringVar(&model, "model", "", "the model, as reported")
	f.StringVar(&harness, "harness", "", "the harness, as reported")
	f.StringVar(&harnessVersion, "harness-version", "", "the harness's version, as reported")
	f.StringVar(&tokenFile, "token-file", "", "start a human CLI session with the personal token in FILE")
	f.StringVar(&hostLabel, "host-label", "", "this host's label: required with --token-file, where it is reported")
	f.StringVar(&server, "server", "", "the server's public URL: required with --token-file unless this host is enrolled")
	f.StringVar(&caFile, "ca-file", "", "with --token-file: PEM file of a private certificate authority to trust")
	f.BoolVar(&plainHTTP, "allow-plain-http", false, "with --server: accept an http:// server that is not on this host (tokens then cross the network unencrypted)")
	f.BoolVar(&replace, "replace", false, "end the session this directory holds first, if it is still live")
	f.BoolVar(&rotate, "rotate", false, "start a new session, resume the held session's claims in it, then end the held session")
	return cmd
}

// describeSession says who acts where: "impl-1 on box-a, acting as
// PA=implementer, until 2026-10-11 10:42 UTC".
func describeSession(s api.SessionView) string {
	who := s.Actor
	if s.HostLabel != "" {
		on := " on "
		if s.HostLabelReported {
			on = " via token on "
		}
		who += on + s.HostLabel
	}
	var roles []string
	for ws, r := range s.ActingRoles {
		roles = append(roles, ws+"="+r)
	}
	sort.Strings(roles)
	out := who + ", acting as " + andMore(roles, s.ActingRolesCount)
	if s.ExpiresAt > 0 {
		out += ", until " + time.UnixMilli(s.ExpiresAt).UTC().Format("2006-01-02 15:04 UTC")
	}
	return out
}

// newSessionEnd is `baton session end [--reason TEXT] [--abandon]`. A
// refusal (handoff_required, while the session holds a claim on an active
// ticket with no hand-off) is reported with its fix, and the file stays.
func newSessionEnd(g *Globals) *cobra.Command {
	var reason string
	var abandon bool
	cmd := &cobra.Command{
		Use:   "end [--reason TEXT] [--abandon]",
		Short: "End this configuration directory's session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			d, err := g.configDir()
			if err != nil {
				return err
			}
			if err := d.open(false); err != nil {
				return err
			}
			unlock, err := d.lock()
			if err != nil {
				return err
			}
			defer unlock()
			st, found, err := d.session()
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("no session is held in %s", d.path)
			}
			if err := endBefore(cmd.Context(), g, d, st, api.SessionEndBody{Reason: reason, Abandon: abandon}); err != nil {
				return err
			}
			c, err := newClient(g, d.path, client.Options{Server: st.Server, CAFile: st.CAFile, Name: clientName(), Token: st.SessionToken})
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
			defer cancel()
			out, res, err := c.EndSession(ctx, st.Session.ID, api.SessionEndBody{Reason: reason, Abandon: abandon})
			if res == nil {
				return fmt.Errorf("ending the session at %s: %w", st.Server, err)
			}
			w := cmd.OutOrStdout()
			switch {
			case err == nil:
				if err := d.remove(d.sessionFile()); err != nil {
					return err
				}
				if g.JSON {
					return printJSON(w, out)
				}
				fmt.Fprintf(w, "Session %s ended.\n", out.Session.ID)
				return nil
			case res.OK():
				// A success that did not decode: whether the session
				// ended is unknown, so the file stays.
				return unreadable(res, err, fmt.Sprintf("; whether session %s ended is unknown, so %s keeps it", st.Session.ID, d.file(d.sessionFile())))
			case sessionEnded(res):
				// The session or its token had already ended: the file holds
				// nothing usable, and what was asked holds. Access's sign-in
				// says nothing of the session, which may still be live, so
				// the file stays and the refusal below says so.
				if err := d.remove(d.sessionFile()); err != nil {
					return err
				}
				why := "401"
				if p := res.Problem; p != nil {
					why = p.Code
					if r, ok := p.Extra["end_reason"].(string); ok && r != "" {
						why += ", " + r
					}
				}
				ended := api.SessionEndOut{Session: api.SessionEnded{ID: st.Session.ID, EndReason: why}}
				if g.JSON {
					return printJSON(w, ended)
				}
				fmt.Fprintf(w, "Session %s had already ended (%s).\n", st.Session.ID, why)
				return nil
			}
			return reportRefusal(w, g, res)
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "why, as recorded")
	cmd.Flags().BoolVar(&abandon, "abandon", false, "end the session though it holds a claim on an active ticket with no hand-off, which is then stranded")
	return cmd
}

// newSessionShow is `baton session show`: the session this directory holds,
// without its token, as its server answers it (session.get), with the
// permissions behind it. When the server is not reached, or does not
// answer with the session, it shows the copy session.json holds and says
// why.
func newSessionShow(g *Globals) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show this configuration directory's session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			d, err := g.configDir()
			if err != nil {
				return err
			}
			if err := d.open(false); err != nil {
				return err
			}
			st, found, err := d.session()
			if err != nil {
				return err
			}
			if !found {
				return fmt.Errorf("no session is held in %s: run baton session start", d.path)
			}
			shown := sessionShown{Session: api.SessionDetail{SessionView: st.Session}, Server: st.Server, Credential: st.Credential, ConfigDir: d.path,
				Expired: st.Session.ExpiresAt > 0 && time.Now().UnixMilli() >= st.Session.ExpiresAt}
			for _, s := range st.Before {
				shown.Before, shown.Next = append(shown.Before, s.Session.ID), rotateCommand(g, st.Session.ActingRoles)
			}
			if shown.FromFile, err = heldFromServer(cmd, g, d, st, &shown.Session); err != nil {
				return err
			}
			if g.JSON {
				return printJSON(cmd.OutOrStdout(), shown)
			}
			w, s := cmd.OutOrStdout(), shown.Session
			state := "started"
			if shown.Expired {
				state = "expired"
			}
			fmt.Fprintf(w, "Session %s (%s, %s with a %s) at %s: %s.\n",
				s.ID, s.Kind, state, strings.ReplaceAll(st.Credential, "_", " "), st.Server, describeSession(s.SessionView))
			switch {
			case shown.FromFile != "":
				fmt.Fprintf(w, "This is the copy %s holds, without its permissions: %s.\n", d.file(d.sessionFile()), shown.FromFile)
			case len(s.Scopes) == 0:
				fmt.Fprintf(w, "The server did not name its permissions.\n")
			case len(s.SessionScopes) > 0:
				fmt.Fprintf(w, "Permissions: %s. This session holds %s; the next session holds them all.\n",
					strings.Join(s.Scopes, ", "), strings.Join(s.SessionScopes, ", "))
			default:
				fmt.Fprintf(w, "Permissions: %s.\n", strings.Join(s.Scopes, ", "))
			}
			if shown.FromFile == "" && len(s.OtherWorkspaces) > 0 {
				fmt.Fprintf(w, "Its connection also holds %s, where this session does not act; to act there too: baton session start --replace, with a --role WS=ROLE for each workspace.\n",
					strings.Join(s.OtherWorkspaces, ", "))
			}
			if shown.Next != "" {
				fmt.Fprintf(w, "Session %s, held before, may still be live and hold claims: run %s to take them and end it.\n", strings.Join(shown.Before, " and "), shown.Next)
			}
			return nil
		},
	}
}

// heldFromServer reads the held session from its server with its own token
// (session.get), with the permissions behind it, into into. Otherwise it
// returns why the copy session.json holds stands: the server was not
// reached, or did not answer with the session. A configuration that cannot
// send is an error, as for every command that sends.
func heldFromServer(cmd *cobra.Command, g *Globals, d *configDir, st *sessionState, into *api.SessionDetail) (string, error) {
	c, err := newClient(g, d.path, client.Options{Server: st.Server, CAFile: st.CAFile, Name: clientName(), Token: st.SessionToken})
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
	defer cancel()
	out, res, err := c.GetSession(ctx, st.Session.ID)
	switch {
	case res == nil:
		return fmt.Sprintf("%s was not reached (%v)", st.Server, err), nil
	case err == nil && out.Session.ID == st.Session.ID:
		*into = out.Session
		return "", nil
	case res.Problem != nil:
		why := res.Problem.Code
		if r, ok := res.Problem.Extra["end_reason"].(string); ok && r != "" {
			why += ", " + r
		}
		return fmt.Sprintf("%s answered %d (%s)", st.Server, res.Status, why), nil
	}
	return fmt.Sprintf("%s answered %d %s without the session", st.Server, res.Status, http.StatusText(res.Status)), nil
}

// releaseOne makes way for a new session or enrolment in a directory that
// holds session held (releaseHeld), so that a session token is never left live with no
// local record. A held session the server has ended (its token gets
// Baton's 401) is forgotten silently; a 401 that is not Baton's, Cloudflare
// Access's sign-in, says nothing of the session, and is refused. With
// replace, the held session is ended on the server first, once its claims
// have been read and there is none, and forgotten
// only when Baton's answer says so: one that does not decode is refused.
// Without replace, one that may still be live is refused, with a fix that
// names baton session end. A session.json that cannot be read is refused
// too, since it may hold a live token. notDone says what the command then
// did not do, for the refusals: "no session was started". It returns the
// id of the session it ended, if any.
func releaseOne(cmd *cobra.Command, g *Globals, d *configDir, held *sessionState, replace bool, reason, notDone string) (ended string, err error) {
	id := held.Session.ID
	c, err := newClient(g, d.path, client.Options{Server: held.Server, CAFile: held.CAFile, Name: clientName(), Token: held.SessionToken})
	if err != nil {
		return "", fmt.Errorf("%s holds session %s, which cannot be reached at %s: %w; %s", d.path, id, held.Server, err, notDone)
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), requestTimeout)
	defer cancel()
	var res *client.Response
	what := "checking whether it is still live"
	if replace {
		// Its claims, read under its own token. A session that is refused
		// them (it has ended, or its address changed) is ended all the same;
		// any other answer than the list leaves it, since ending it could
		// lose a claim unsaid.
		what = "reading the claims it holds"
		var keys []string
		if keys, res, err = heldKeys(ctx, c, held); err == nil {
			if err := replaceRefusal(d, held, keys, notDone); err != nil {
				return "", err
			}
		}
		if err == nil || res != nil && !res.OK() && (callerRefused(res) || settled(res)) {
			what = "ending it"
			_, res, err = c.EndSession(ctx, id, api.SessionEndBody{Reason: reason})
		}
	} else {
		// Any read the session's token may make: the server refuses the
		// token of an ended, expired or revoked session with 401, and
		// answers anything else only to a live one.
		spec, _ := operations().Spec("session.list")
		res, err = c.Do(ctx, client.Request{Method: spec.Method, Path: spec.Path, Query: url.Values{"live": {"true"}, "limit": {"1"}}})
		if err == nil {
			err = res.Err()
		}
	}
	switch {
	case res == nil || !res.OK() && !sessionEnded(res):
		if res == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return "", fmt.Errorf("%w; run this again when the server answers, or remove %s if that server is gone for good; %s",
				requestFailed(fmt.Sprintf("%s holds session %s: %s at %s", d.path, id, what, held.Server), requestTimeout, err),
				d.file(d.sessionFile()), notDone)
		}
		if res.Edge != nil {
			// Something in front of Baton answered, not Baton: the session
			// may still be live.
			ee := edgeError(res, d.path)
			return "", Exit(ExitCode(ee), fmt.Errorf("%s holds session %s, which may still be live: %v; %s", d.path, id, ee, notDone))
		}
		if replace && what != "ending it" {
			return "", Exit(exitCode(res), fmt.Errorf("%s holds session %s, and %s got %v: run this again, or end it with baton session end; %s",
				d.path, id, what, err, notDone))
		}
		if replace {
			return "", Exit(exitCode(res), fmt.Errorf("%s holds session %s, and ending it was refused (%v): have its human or an admin revoke it, then run this again; %s",
				d.path, id, err, notDone))
		}
		if res.Problem != nil && res.Problem.Code == "connection_mismatch" {
			// The address changed since the session started: only
			// session.end is sent from another address (appendix A3).
			return "", Exit(exitCode(res), fmt.Errorf("%s holds session %s, which may still be live, bound to the address it started from (checking it got %v): pass --replace to end it from here, which any address may do, or end it with baton session end; %s",
				d.path, id, err, notDone))
		}
		return "", Exit(exitCode(res), fmt.Errorf("%s holds session %s, which may still be live (checking it got %v): end it with baton session end, or pass --replace to end it first, or have its human or an admin revoke it; %s",
			d.path, id, err, notDone))
	case res.OK() && err != nil && !guardUnreadableKept.Off():
		// Ending it answered a success this CLI cannot read: whether it
		// ended is unknown.
		return "", Exit(ExitFailure, fmt.Errorf("%s holds session %s, which may still be live: %v; %s",
			d.path, id, unreadable(res, err, ""), notDone))
	case res.OK() && !replace:
		return "", Exit(ExitRefused, fmt.Errorf("%s holds session %s, which is still live: end it with baton session end, or pass --replace to end it first; %s",
			d.path, id, notDone))
	case res.OK():
		ended = id
	}
	return ended, nil
}

var guardEndUnstored = guard.Declare("cli_end_unstored", "baton session start returns an error when it cannot store the token of the session it started, leaving that session live with no local record")

// endUnstoredTimeout bounds the attempt to end a session whose token could
// not be stored.
const endUnstoredTimeout = 10 * time.Second

// endUnstored answers a session start whose new token could not be stored
// (a full disk, a read-only directory): it ends that session with the
// token it holds in memory, so that none is left live with no local record
// (finding cli-write-failure-orphan), and says whether that worked; when
// it did not, it names the session to revoke.
func endUnstored(cmd *cobra.Command, g *Globals, dir, srv, ca, id, token string, stored error) error {
	if guardEndUnstored.Off() {
		return fmt.Errorf("storing the session token: %w", stored)
	}
	c, err := newClient(g, dir, client.Options{Server: srv, CAFile: ca, Name: clientName(), Token: token})
	if err == nil {
		ctx, cancel := context.WithTimeout(cmd.Context(), endUnstoredTimeout)
		defer cancel()
		var res *client.Response
		if _, res, err = c.EndSession(ctx, id, api.SessionEndBody{Reason: "its token could not be stored"}); err == nil {
			return fmt.Errorf("storing the session token failed (%v), so session %s, just started, was ended and no token is left live: make the configuration directory writable and run this again",
				stored, id)
		}
		if res != nil && res.Problem != nil {
			err = res.Problem
		}
	}
	return fmt.Errorf("storing the session token failed (%v), and ending session %s, just started, failed too (%v): it stays live with no local record: %s",
		stored, id, err, leftEnds)
}

// andMore joins a list an answer cut to its budget, saying how many more
// there are when count says the list holds only the first of them
// (appendix C2; slice 1 ruling R14).
func andMore(list []string, count int) string {
	out := strings.Join(list, ", ")
	if n := count - len(list); n > 0 && !guardAndMore.Off() {
		if out != "" {
			out += ", "
		}
		out += fmt.Sprintf("and %d more", n)
	}
	return out
}
