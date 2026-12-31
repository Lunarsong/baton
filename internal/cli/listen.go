package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/client"
	"baton/internal/guard"
)

var guardListenGone = guard.Declare("listen_gone",
	"baton listen whose --role names a workspace archived, or no longer the agent's, or a role it no longer holds there, has every session start refused, so the agent hears nothing of its other workspaces")

// The listener's defaults (BAT-D110 A).
const (
	// listenName is the session, and the inbox, baton listen uses with no
	// --session.
	listenName = "listen"
	// listenHarness is the harness its sessions report.
	listenHarness = "baton-listen"
	// listenLogMax is the size past which the --log file is emptied when
	// the listener starts.
	listenLogMax = 1 << 20
	// listenAuthWaitMax is the longest a listener waits between two
	// session starts refused for a sign-in, not a revoked token.
	listenAuthWaitMax = time.Hour
)

// listenOptions are baton listen's flags.
type listenOptions struct {
	wait  waitOptions
	roles []string
	log   string
	// restartEvery is the least time between two session starts after the
	// server ended one; rotateAfter is how long a session is kept before a
	// new one replaces it, under the server's 24 hours; slice is the
	// longest one wait runs before the listener looks at the time again;
	// parkCheck is how often a parked listener looks at credentials.json.
	restartEvery, rotateAfter, slice, parkCheck time.Duration
	inboxCap                                    int
}

// newListen is `baton listen`, with install, uninstall and status.
func newListen(g *Globals) *cobra.Command {
	o := listenOptions{}
	cmd := &cobra.Command{
		Use:   "listen --role WS=ROLE... [--addressed-to-me | --all] [--types LIST] [--actor-kind KIND] [--exclude-self] [--log FILE]",
		Short: "Keep every event that concerns this agent in a local inbox, from login to logout",
		Long: `Listen for what concerns this agent and keep each event, one JSON line each,
in <config>/inbox/<session>.jsonl, the inbox. It runs until it is stopped:
as a per-user service (baton listen install), or under any supervisor.

It holds its own named session, "listen" unless --session names another,
which it starts with the connection token baton enroll stored, in the roles
--role names, reporting harness baton-listen. That session never claims. Its
long-polls keep it seen and listening, so Team shows this host as hearing.

It is the only reader of its own cursor, kept apart from baton wait's: a
lock file, <config>/inbox/<session>.lock, makes a second baton listen for
the same session refuse with exit 2 instead of reading from it. Each event
is written to the inbox before the cursor moves past it, so a stop never
loses one; one may be written twice.

When the server ends its session, it starts another, at most once per 10
minutes; before 23 hours it replaces it with a new one. While the server is
down it tries again after 5 s, doubling to 5 minutes. When a session start is
refused because its connection token was revoked or is not known (401
token_revoked or unauthenticated), it writes that as the inbox's last line
and parks: it stays running and makes no calls until credentials.json changes
(baton enroll --replace). Any other refusal of its authentication, an Access
sign-in among them, it writes to the log and tries again after 10 minutes,
doubling to an hour; any other refusal after 10 minutes. A --role whose
workspace is archived, or no longer the agent's, or which the agent no longer
holds there, it leaves out at once and starts in the others, and says so in
the inbox; each later start tries every --role again. When the server's
data was put back from an older backup, so that the listener's place is not in
its history, it writes a gap line that names the workspaces, since events
before it may be missing, and goes on from their heads. It never exits on its
own, so a service manager never restarts it in a loop.

The inbox keeps the last 10,000 lines and 7 days: older lines are dropped,
and one line says how many. Read it with baton inbox. Each line is
{"n", "kind", "seq", "ws", "at", "type", "object", "why", "actor", "line",
"data", "heard"}: n numbers the inbox's lines from 1 and never repeats; kind
is event, revoked, gap or dropped; line is the one-line text baton wait prints;
data is the event's data as the server sent it, an answer's words included.

--addressed-to-me (the default), --all, --types, --actor-kind and
--exclude-self choose the events, as baton wait's do. --log appends what it
says (starts, back-offs, refusals) to FILE instead of standard error.
It exits 0 when stopped, and 2 when another listener holds the lock or it has
no session and no --role to start one.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runListen(cmd, g, &o)
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&o.roles, "role", nil, "WS=ROLE: a role its session acts in, per workspace (repeatable)")
	f.BoolVar(&o.wait.addressed, "addressed-to-me", false, "what concerns the agent, in every workspace its session acts in (the default)")
	f.BoolVar(&o.wait.all, "all", false, "any event in the session's workspaces")
	f.StringArrayVar(&o.wait.types, "types", nil, "only these event types or prefixes (ticket.*), comma-separated (repeatable)")
	f.StringVar(&o.wait.actorKind, "actor-kind", "", "only events by actors of this kind: human, agent or system")
	f.BoolVar(&o.wait.excludeSelf, "exclude-self", false, "leave out the agent's own events")
	f.StringVar(&o.log, "log", "", "append what it says to FILE instead of standard error")
	f.DurationVar(&o.restartEvery, "restart-every", 10*time.Minute, "")
	f.DurationVar(&o.rotateAfter, "rotate-after", 23*time.Hour, "")
	f.DurationVar(&o.slice, "slice", 5*time.Minute, "")
	f.DurationVar(&o.parkCheck, "park-check", 30*time.Second, "")
	f.IntVar(&o.inboxCap, "inbox-cap", inboxCap, "")
	for _, h := range []string{"restart-every", "rotate-after", "slice", "park-check", "inbox-cap"} {
		_ = f.MarkHidden(h)
	}
	cmd.AddCommand(newListenInstall(g), newListenUninstall(g), newListenStatus(g))
	return cmd
}

// listenDir resolves the configuration directory with the listener's
// session name.
func listenDir(g *Globals) (*configDir, *Globals, error) {
	lg := *g
	if lg.Session == "" {
		lg.Session = listenName
	}
	d, err := lg.configDir()
	return d, &lg, err
}

// listener is one running baton listen.
type listener struct {
	g      *Globals
	o      *listenOptions
	d      *configDir
	mode   *waitMode
	inbox  *inboxWriter
	stderr io.Writer
	// started is when its session was started, by it or before it ran.
	started time.Time
	// lastStart is when it last tried to start one; authWait is how long
	// it waits after a start refused for a sign-in, doubling.
	lastStart time.Time
	authWait  time.Duration
	// state and since are what its state file says, and since when.
	state string
	since int64
	// without names the workspaces its last session started without; told
	// is that as its state file last held it, so that a listener run again
	// does not tell its agent a second time.
	without, told string
	// lookAt is when its waits next look for what comes by time (look): each
	// slice is a wait of its own.
	lookAt time.Time
}

func runListen(cmd *cobra.Command, g *Globals, o *listenOptions) error {
	d, lg, err := listenDir(g)
	if err != nil {
		return err
	}
	if o.wait.decision != "" || o.wait.ticket != "" {
		return Exit(ExitRefused, errors.New("baton listen takes --addressed-to-me or --all"))
	}
	m, err := o.wait.mode()
	if err != nil {
		return err
	}
	m.key = "listen " + d.name + " " + m.key
	if _, err := parseRoles(o.roles); len(o.roles) > 0 && err != nil {
		return Exit(ExitRefused, err)
	}
	if err := d.open(false); err != nil {
		return err
	}
	dir := filepath.Join(d.path, inboxDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	unlock, busy, err := tryLock(filepath.Join(dir, d.name+".lock"))
	if err != nil {
		return err
	}
	if busy {
		return Exit(ExitRefused, fmt.Errorf("another baton listen holds %s's inbox in %s (its lock is %s): one listener reads each session's events; stop that one first, or give this one another --session",
			d.name, d.path, filepath.Join(dir, d.name+".lock")))
	}
	defer unlock()
	_, found, err := d.session()
	if err != nil {
		return err
	}
	if !found && len(o.roles) == 0 {
		return Exit(ExitRefused, fmt.Errorf("%s holds no %s session, and no --role was given to start one: pass a --role WS=ROLE for each workspace it listens in", d.path, d.name))
	}
	stderr := cmd.ErrOrStderr()
	if o.log != "" {
		f, err := openLog(o.log)
		if err != nil {
			return err
		}
		defer f.Close()
		stderr = f
	}
	in, err := openInbox(filepath.Join(dir, d.name+".jsonl"), o.inboxCap, inboxFloor(dir, d.name))
	if err != nil {
		return err
	}
	l := &listener{g: lg, o: o, d: d, mode: m, inbox: in, stderr: stderr, told: heldState(dir, d.name).Without}
	if found {
		// A session held before it ran is replaced 23 hours from now at
		// the latest; the server's end comes first if it is older.
		l.started = time.Now()
	}
	l.say("listening as session %s in %s (pid %d)", d.name, d.path, os.Getpid())
	return l.run(cmd.Context())
}

// openLog opens the --log file for appending, emptied first when it has
// grown past listenLogMax.
func openLog(path string) (*os.File, error) {
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > listenLogMax {
		flags |= os.O_TRUNC
	}
	return os.OpenFile(path, flags, 0o600)
}

// say writes a line to the log, stamped.
func (l *listener) say(format string, args ...any) {
	fmt.Fprintf(l.stderr, "%s baton listen: %s\n", time.Now().UTC().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

// run listens until ctx ends.
func (l *listener) run(ctx context.Context) error {
	needStart := false
	for ctx.Err() == nil {
		spec, _ := operations().Spec("event.list")
		cred, err := chooseCredential(l.g, spec)
		if err == nil && cred.kind != "session token" {
			needStart = true
		}
		if needStart || err != nil {
			if !l.start(ctx) {
				continue
			}
			needStart = false
			continue
		}
		c, err := newClient(l.g, cred.dir, client.Options{Server: cred.server, CAFile: cred.caFile, Name: clientName(), Token: cred.token})
		if err != nil {
			l.say("%v; trying again in %s", err, l.o.restartEvery)
			sleepCtx(ctx, l.o.restartEvery)
			continue
		}
		rotate := time.Duration(-1)
		if !l.started.IsZero() {
			rotate = time.Until(l.started.Add(l.o.rotateAfter))
			if rotate <= 0 {
				l.say("its session is %s old: replacing it", time.Since(l.started).Round(time.Second))
				needStart = true
				continue
			}
		}
		w := &waiter{g: l.g, mode: l.mode, c: c, dir: l.d, server: cred.server, stdout: io.Discard, stderr: l.stderr,
			timeout: l.o.slice, sink: l.keep, lookAt: l.lookAt}
		if rotate > 0 && rotate < w.timeout {
			w.timeout = rotate
		}
		w.told = func(line string) {
			if err := l.inbox.add(inboxLine{Kind: "gap", Line: line}); err != nil {
				l.say("writing the inbox: %v", err)
			}
			l.writeState(l.state)
		}
		w.self = l.d.selfHandle(cred.kind)
		l.writeState("listening")
		err = w.run(ctx)
		l.lookAt = w.lookAt
		switch {
		case ctx.Err() != nil:
		case err == nil, ExitCode(err) == ExitNothing:
		case w.ended != nil && w.ended.Status == 401:
			l.say("the server refused its session (%v): starting another", err)
			needStart = true
		default:
			if w.epochChanged {
				if err := l.inbox.add(inboxLine{Kind: "gap", Line: "The server's epoch changed (it runs on other data), so events before this line may be missing: read what is new and what waits on you with baton needs. baton listen goes on from each workspace's head"}); err != nil {
					l.say("writing the inbox: %v", err)
				}
				l.writeState(l.state)
			}
			if names := strings.Join(w.restarted, ", "); names != "" {
				if err := l.inbox.add(inboxLine{Kind: "gap", Line: fmt.Sprintf("The server's data was put back from an older backup, so events of %s before this line may be missing: read what is new and what waits on you with baton needs. baton listen goes on from the head of %s", names, names)}); err != nil {
					l.say("writing the inbox: %v", err)
				}
				l.writeState(l.state)
			}
			l.say("%v; trying again in %s", err, l.o.restartEvery)
			sleepCtx(ctx, l.o.restartEvery)
		}
	}
	return nil
}

// start starts the listener's session, no sooner than --restart-every
// after its last try, replacing the one held. It reports whether one
// started. A start refused for a revoked or unknown token parks the
// listener; one refused for a sign-in (Access's) is tried again after
// authWait, doubling.
func (l *listener) start(ctx context.Context) bool {
	if !l.lastStart.IsZero() {
		if wait := time.Until(l.lastStart.Add(max(l.o.restartEvery, l.authWait))); wait > 0 {
			l.writeState("waiting to start a session")
			if !sleepCtx(ctx, wait) {
				return false
			}
		}
	}
	l.lastStart = time.Now()
	if len(l.o.roles) == 0 {
		l.say("no --role was given, so it cannot start a session; trying again in %s", l.o.restartEvery)
		return false
	}
	code, err := l.startSession(ctx)
	switch {
	case err == nil:
		l.started, l.authWait = time.Now(), 0
		l.say("started its session")
		return true
	case ctx.Err() != nil:
		return false
	case ExitCode(err) == ExitAuth && (code == "token_revoked" || code == "unauthenticated"):
		l.authWait = 0
		l.park(ctx, err)
		return false
	case ExitCode(err) == ExitAuth:
		l.authWait = min(max(2*l.authWait, l.o.restartEvery), listenAuthWaitMax)
		l.say("starting its session was refused for its sign-in: %v; trying again in %s", err, l.authWait)
		return false
	default:
		l.say("starting its session failed: %v; trying again in %s", err, l.o.restartEvery)
		return false
	}
}

// startSession starts the listener's session in its roles. A role whose
// workspace is archived, or no longer the agent's, or which the agent does
// not hold there, is left out and the start tried again at once, while any
// role is left, so that the others are still heard (BAT-303); the next start
// tries them all again. The inbox says so, unless the wait does: one held
// before a workspace went says that it is gone. It returns the last refusal's
// code.
func (l *listener) startSession(ctx context.Context) (string, error) {
	roles, gone, inbox := l.o.roles, []string(nil), l.started.IsZero()
	for {
		r, err := l.tryStart(ctx, roles)
		key := goneKey(r.Code, r.Detail, r.Workspace)
		if r.Code == "role_not_held" {
			key, _ = r.Workspace.(string) // absent from an older server's
			inbox = true
		}
		left := slices.DeleteFunc(slices.Clone(roles), func(role string) bool { return strings.HasPrefix(role, key+"=") })
		if len(left) > 0 && len(left) < len(roles) && !guardListenGone.Off() {
			roles, gone = left, append(gone, key)
			continue
		}
		if names := strings.Join(gone, ", "); err == nil {
			line := fmt.Sprintf("its session starts without %s, and hears nothing from there: archived, no longer yours, or you do not hold the role that --role names there. Each later start tries every --role again", names)
			if names != "" && names != l.without {
				l.say("%s", line)
			}
			if inbox && names != "" && names != l.told {
				if err := l.inbox.add(inboxLine{Kind: "gap", Line: "baton listen: " + line}); err != nil {
					l.say("writing the inbox: %v", err)
				}
			}
			l.without, l.told = names, names
		}
		return r.Code, err
	}
}

// startRefusal is what the listener reads of a refused start's problem
// document, which session start prints under --json; empty when it printed
// none (an Access sign-in page).
type startRefusal struct {
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Workspace any    `json:"workspace"`
}

// tryStart runs baton session start --replace for the listener's session,
// in roles.
func (l *listener) tryStart(ctx context.Context, roles []string) (startRefusal, error) {
	sg := *l.g
	sg.JSON = true
	cmd := newSessionStart(&sg)
	args := []string{"--harness", listenHarness, "--replace"}
	for _, r := range roles {
		args = append(args, "--role", r)
	}
	cmd.SetArgs(args)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(l.stderr)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	err := cmd.ExecuteContext(ctx)
	var r startRefusal
	if err != nil {
		_ = json.Unmarshal(out.Bytes(), &r)
	}
	return r, err
}

// park writes why it stopped as the inbox's last line, then makes no
// calls until credentials.json changes.
func (l *listener) park(ctx context.Context, why error) {
	msg := fmt.Sprintf("baton listen parked: %v. It makes no calls until this host's connection token changes (baton enroll --replace)", why)
	l.say("%s", msg)
	if err := l.inbox.add(inboxLine{Kind: "revoked", Line: msg}); err != nil {
		l.say("writing the inbox: %v", err)
	}
	l.writeState("parked")
	path := l.d.file(credentialsFile)
	was := fileMark(path)
	for sleepCtx(ctx, l.o.parkCheck) {
		if fileMark(path) != was {
			l.say("credentials.json changed: starting a session")
			l.lastStart, l.authWait = time.Time{}, 0
			return
		}
	}
}

// fileMark is what tells a file's change: its size and modification time.
func fileMark(path string) string {
	fi, err := os.Stat(path)
	if err != nil {
		return "absent"
	}
	return fmt.Sprintf("%d %d", fi.Size(), fi.ModTime().UnixNano())
}

// keep appends a wake's events to the inbox.
func (l *listener) keep(events []waitEvent) error {
	lines := make([]inboxLine, 0, len(events))
	for _, e := range events {
		who := e.Actor.Handle
		if who == "" {
			who = e.Actor.Kind
		}
		lines = append(lines, inboxLine{Kind: "event", Seq: e.Seq, WS: e.Workspace, At: e.At, Type: e.Type, Object: e.Object,
			Why: e.Why, Actor: who, Line: e.line(who), Data: e.Data})
	}
	if err := l.inbox.add(lines...); err != nil {
		return err
	}
	l.writeState(l.state)
	return nil
}

// listenState is what <session>.state.json says of a running listener.
type listenState struct {
	State   string `json:"state"`
	Since   int64  `json:"since"`
	PID     int    `json:"pid"`
	Session string `json:"session,omitempty"`
	// Next is the n the inbox's next line takes, so a deleted inbox's
	// lines are not numbered again.
	Next int64 `json:"next,omitempty"`
	// Without names the workspaces its session started without.
	Without string `json:"without,omitempty"`
}

// heldState is what session name's state file in dir says; empty with none.
func heldState(dir, name string) (st listenState) {
	if b, err := os.ReadFile(filepath.Join(dir, name+".state.json")); err != nil || json.Unmarshal(b, &st) != nil {
		return listenState{}
	}
	return st
}

// writeState records the listener's state, for baton listen status.
func (l *listener) writeState(state string) {
	if state != l.state {
		l.state, l.since = state, time.Now().UnixMilli()
	}
	s := listenState{State: state, Since: l.since, PID: os.Getpid(), Next: l.inbox.next, Without: l.told}
	if held, found, _ := l.d.session(); found {
		s.Session = held.Session.ID
	}
	if err := writeFileAtomic(filepath.Join(l.d.path, inboxDir, l.d.name+".state.json"), jsonBytes(s)); err != nil {
		l.say("writing its state: %v", err)
	}
}

// inboxFloor is the highest line n session name's inbox in dir may have
// held: one below its state file's next, or its readers' highest offset.
func inboxFloor(dir, name string) int64 {
	floor := max(heldState(dir, name).Next-1, 0)
	offsets, _ := filepath.Glob(filepath.Join(dir, name+".*.offset"))
	for _, p := range offsets {
		if n, err := (inboxFiles{offset: p}).readOffset(); err == nil {
			floor = max(floor, n)
		}
	}
	return floor
}

// sleepCtx sleeps d, reporting false when ctx ended first.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}
