package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

var (
	guardWaitAnswer = guard.Declare("wait_answer",
		"baton wait prints an answer's event without its words, so an agent reads the decision again to learn what was answered")
	guardWaitCursor = guard.Declare("wait_cursor",
		"baton wait keeps no cursor, so what happens while no wait runs is never reported")
	guardWaitDefault = guard.Declare("wait_default",
		"baton wait with no filter wakes on every event of the caller's workspaces, not only those addressed to it")
	guardWaitAll = guard.Declare("wait_all",
		"baton wait prints every event of a burst, however many")
	guardWaitTimeout = guard.Declare("wait_timeout",
		"baton wait's --timeout exits 1, as any time-out does, so a script cannot tell a quiet wait from a failure")
	guardWaitFatal = guard.Declare("wait_fatal",
		"baton wait retries a 401 as it retries a server that is down, so a wait whose session ended spins")
	guardWaitNotInSession = guard.Declare("wait_not_in_session",
		"baton wait whose saved cursor names a workspace the session no longer acts in exits on event.list's 403 every time, so an agent that narrowed its session cannot wait")
	guardWaitGone = guard.Declare("wait_gone",
		"baton wait whose saved cursor names a workspace archived, or no longer the agent's, exits on event.list's 404 every time, so the agent hears nothing of its other workspaces")
	guardWaitGonePlace = guard.Declare("wait_gone_place",
		"baton wait whose saved cursor names only workspaces archived, or no longer the agent's, keeps it, so every later wait is refused too, also once the agent has joined another workspace")
	guardWaitFirstRun = guard.Declare("wait_first_run",
		"baton wait with no saved cursor reads each workspace from its first event, reporting old history")
	guardWaitBackoff = guard.Declare("wait_backoff",
		"baton wait retries a server that is down at the same interval each time, never longer")
	guardWaitEdge = guard.Declare("wait_edge",
		"baton wait asks a long-poll of all its --timeout at once, past what Cloudflare waits for, and ends on an edge's error page instead of backing off")
	guardWaitUnreadable = guard.Declare("wait_unreadable",
		"baton wait backs off and tries again on a success of Baton's it cannot read as a page, which no wait fixes, so it never ends")
	guardWaitFirstObject = guard.Declare("wait_first_object",
		"baton wait --decision or --ticket with no saved cursor starts at the workspace's head, so an answer or a move made before it started is never reported")
)

// The limits of baton wait (slice 2c plan, rulings 25 and 34; R93).
const (
	// waitCallMax is the longest wait one call asks for, under the 100 s
	// Cloudflare waits for an answer, whatever the server's own cap.
	waitCallMax = 90 * time.Second
	// waitLines is how many events one wake prints before a count.
	waitLines = 20
	// waitBatch is how long --all gathers a burst before it prints.
	waitBatch = 2 * time.Second
	// waitLimit is the page size asked for.
	waitLimit = 50
	// cursorsFile holds the saved cursors, one per kind of wait, and
	// cursorsKept is how many it keeps, the least recently used going
	// first.
	cursorsFile = "wait-cursors.json"
	cursorsKept = 20
)

// The back-off from a server that is down: from waitBackoffBase, doubling to
// waitBackoffMax, each wait within a tenth either way. Tests shorten them.
var (
	waitBackoffBase = 5 * time.Second
	waitBackoffMax  = 5 * time.Minute
)

// ticketWaitTypes are what --ticket wakes on: a move, or a wait closing.
var ticketWaitTypes = "ticket.transitioned,wait.satisfied,wait.closed,wait.cancelled"

// waitOptions are baton wait's flags.
type waitOptions struct {
	addressed, all   bool
	decision, ticket string
	types            []string
	actorKind        string
	excludeSelf      bool
	timeout          time.Duration
}

// waitMode is what one baton wait reads: event.list across the caller's
// workspaces, or event.read on the one workspace a decision or ticket is in.
type waitMode struct {
	// op is event.list or event.read; ws is event.read's workspace.
	op, ws string
	// query holds the filters, sent with every call.
	query url.Values
	// key names the mode and its filters: the saved cursor's key.
	key string
	// focused prints what the first page holds; --all gathers a burst.
	focused bool
	// decision and ticket are the one object --decision or --ticket waits on.
	decision, ticket string
}

var (
	waitDecisionKey = regexp.MustCompile(api.PatternDecision)
	waitTicketKey   = regexp.MustCompile(api.PatternTicket)
)

// mode checks the flags and returns what the wait reads.
func (o *waitOptions) mode() (*waitMode, error) {
	n := 0
	for _, set := range []bool{o.addressed, o.all, o.decision != "", o.ticket != ""} {
		if set {
			n++
		}
	}
	if n > 1 {
		return nil, Exit(ExitRefused, errors.New("give one of --addressed-to-me, --decision, --ticket and --all"))
	}
	m := &waitMode{op: "event.list", query: url.Values{}, focused: true}
	switch {
	case o.decision != "":
		if !waitDecisionKey.MatchString(o.decision) {
			return nil, Exit(ExitRefused, fmt.Errorf("--decision %q is not a decision key such as PA-D7", o.decision))
		}
		m.op, m.ws, m.key, m.decision = "event.read", o.decision[:strings.Index(o.decision, "-D")], "decision "+o.decision, o.decision
		m.query.Set("decision", o.decision)
	case o.ticket != "":
		if !waitTicketKey.MatchString(o.ticket) {
			return nil, Exit(ExitRefused, fmt.Errorf("--ticket %q is not a ticket key such as PA-7", o.ticket))
		}
		m.op, m.ws, m.key, m.ticket = "event.read", o.ticket[:strings.LastIndex(o.ticket, "-")], "ticket "+o.ticket, o.ticket
		m.query.Set("ticket", o.ticket)
		if len(o.types) == 0 {
			m.query.Add("types", ticketWaitTypes)
		}
	case o.all || !o.addressed && guardWaitDefault.Off():
		m.key, m.focused = "all", false
	default:
		m.key = "addressed-to-me"
		m.query.Set("addressed_to", "me")
	}
	var types []string
	for _, list := range o.types {
		for _, t := range strings.Split(list, ",") {
			if t = strings.TrimSpace(t); t != "" {
				types = append(types, t)
			}
		}
	}
	if len(types) > 0 {
		sort.Strings(types)
		m.query.Set("types", strings.Join(types, ","))
		m.key += " types=" + strings.Join(types, ",")
	}
	switch o.actorKind {
	case "":
	case "human", "agent", "system":
		m.query.Set("actor_kind", o.actorKind)
		m.key += " actor_kind=" + o.actorKind
	default:
		return nil, Exit(ExitRefused, fmt.Errorf("--actor-kind is human, agent or system, not %q", o.actorKind))
	}
	if o.excludeSelf {
		m.query.Set("exclude_self", "true")
		m.key += " exclude_self"
	}
	return m, nil
}

// newWait is `baton wait`.
func newWait(g *Globals) *cobra.Command {
	var o waitOptions
	cmd := &cobra.Command{
		Use:   "wait [--addressed-to-me | --decision KEY | --ticket KEY | --all] [--types LIST] [--actor-kind KIND] [--exclude-self] [--timeout DURATION]",
		Short: "Wait until something that concerns this agent happens, print it and exit",
		Long: `Wait until something happens, print it and exit 0. Run in the background,
its exit is what wakes an agent; it holds a long-poll on the server. With
--addressed-to-me it also reads what waits for your answer, every 15 minutes at
the latest: a question that names no one may come to you by time, as the agent
that had it is gone, with no event.

It waits on one of:

  --addressed-to-me  what concerns the caller, in every workspace its
                     session acts in: tickets assigned to it, questions and
                     decisions addressed to it or its role, entries that
                     mention it (@handle), tickets that enter review and
                     wait on it, waits it owes or that are owed to it, and
                     items it or its role owns; for a coordinator that
                     answers for people, questions to any person too. The
                     default.
  --decision KEY     the decision's answer, or any change of its state.
  --ticket KEY       the ticket's moves, and its waits closing.
  --all              any event in the caller's workspaces: for
                     coordinators and people, not for an ordinary agent.

--types (event types or prefixes such as ticket.*, comma-separated),
--actor-kind (human, agent or system) and --exclude-self narrow any of them.

It prints each event on a line, as JSON off a terminal, an answer's words
verbatim; at most 20, then a count of the rest and where to read them. --all
gathers a burst for up to 2 s first. With --addressed-to-me each line says why
it woke (in JSON, "why"): a question to you, a question to any person, which
you may answer, an answer to your question, a reply to you (a note that replies
to your entry), a correction of an answer or a reply to you, of a question to
you or one you answered, or of an entry that mentions you, or that such a
correction was taken back, a mention, an assignment, a review for you, a question that names
no one and is now yours to answer (its line has no number in the feed); else
your ticket, a decision, a wait, an item or a proposal. Each time it exits, exit 8 included,
run baton needs: it says what is new and what waits, with the command for each.

It keeps a cursor for each kind of wait in the configuration directory, so a
wait started again reports at once what happened while none ran. With no
saved cursor, it starts at each workspace's head and says so on standard
error. When the server's data was put back from an older backup, so that a
cursor is not in its history, it says so and exits 2, once: the next wait
goes on from the head. Run baton needs once it has started, for what came before; the note
says so, or names the call that lists it on a server older than that command.
--decision and --ticket first read their object, so nothing done before
the wait began is missed: a decision no longer open reports its last change
at once (its answer, with the words); a ticket whose last change someone
else made reports it at once when it is a move or a wait closing.

It sends the session token held here (--session NAME for a named one), so
that session counts as seen and listening while the wait is held. With no
session held under that name it sends the connection token, which keeps no
session seen: a session unseen for ` + strconv.Itoa(int(api.SessionUnseen.Minutes())) + ` minutes ends unless it holds a live
claim.

Each call asks the server to hold it at most 90 s, and never longer than
--timeout leaves, so no call outlives what Cloudflare waits for. While the
server is down, or an edge in front of it answers with its error page, it
tries again after 5 s, doubling to 5 minutes, saying so on standard error
only. It exits with:

  0  something happened, printed
  8  it waited until --timeout and nothing happened
  4  authentication (401: the session ended, the token was revoked), and
     Cloudflare Access's sign-in; it never retries one
  2  any other refusal that sending again cannot fix, a 409 and a 410
     included, and a 403 page from Cloudflare: Access's refusal, or a
     firewall rule's
  1  any other failure: a 524 that cut its long-poll, any other answer
     that is not Baton's, a success it cannot read as its answer (the
     server's API and this CLI's differ), or a local one`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			m, err := o.mode()
			if err != nil {
				return err
			}
			spec, ok := operations().Spec(m.op)
			if !ok {
				return fmt.Errorf("no operation %s in this build", m.op)
			}
			cred, err := chooseCredential(g, spec)
			if err != nil {
				return err
			}
			noteConnectionRead(cmd.ErrOrStderr(), "baton wait", cred, spec)
			if cred.server == "" || cred.token == "" {
				return Exit(ExitAuth, errors.New("no session or connection token held here: enrol this host and start a session first (baton enroll, then baton session start)"))
			}
			c, err := newClient(g, cred.dir, client.Options{Server: cred.server, CAFile: cred.caFile, Name: clientName(), Token: cred.token})
			if err != nil {
				return err
			}
			w := &waiter{g: g, mode: m, c: c, dir: &configDir{path: cred.dir, name: g.Session, stderr: g.stderr}, server: cred.server,
				stdout: cmd.OutOrStdout(), stderr: cmd.ErrOrStderr(), timeout: o.timeout}
			w.self = w.dir.selfHandle(cred.kind)
			return w.run(cmd.Context())
		},
	}
	f := cmd.Flags()
	f.BoolVar(&o.addressed, "addressed-to-me", false, "what concerns the caller, in every workspace it acts in (the default)")
	f.StringVar(&o.decision, "decision", "", "a decision's answer or change of state (PA-D7)")
	f.StringVar(&o.ticket, "ticket", "", "a ticket's moves and its waits closing (PA-7)")
	f.BoolVar(&o.all, "all", false, "any event in the caller's workspaces")
	f.StringArrayVar(&o.types, "types", nil, "only these event types or prefixes (ticket.*), comma-separated (repeatable)")
	f.StringVar(&o.actorKind, "actor-kind", "", "only events by actors of this kind: human, agent or system")
	f.BoolVar(&o.excludeSelf, "exclude-self", false, "leave out the caller's own events")
	f.DurationVar(&o.timeout, "timeout", 0, "give up after this long and exit 8 (default: wait until something happens)")
	return cmd
}

// waiter is one baton wait.
type waiter struct {
	g      *Globals
	mode   *waitMode
	c      *client.Client
	dir    *configDir
	server string
	stdout io.Writer
	stderr io.Writer
	// timeout is --timeout; 0 waits until something happens.
	timeout time.Duration
	// self is the caller's handle, as its session or connection names it.
	self string
	// sink, when set, receives every event of a wake, in place of print:
	// baton listen keeps them all in its inbox before the cursor moves.
	sink func([]waitEvent) error
	// told, when set, takes each line tell says: baton listen's agent reads
	// its inbox, not its log.
	told func(line string)
	// lookAt is when it next looks for what comes by time (look), and looked
	// whether it did since it last saved its place.
	lookAt time.Time
	looked bool
	// ended is the answer that ended the wait, when one did.
	ended *client.Response
	// epochChanged is whether the wait ended because the server's epoch
	// changed, which voids its cursor.
	epochChanged bool
	// restarted are the workspaces, by key, whose place the server's history
	// did not hold, when the wait ended on that.
	restarted []string
}

// waitEvent is an event as baton wait prints it: the API's, with its data
// kept as the server sent it, byte for byte. One that came by time has no
// seq (cameEvent).
type waitEvent struct {
	Workspace  string          `json:"workspace,omitempty"`
	Seq        int64           `json:"seq,omitempty"`
	At         int64           `json:"at"`
	Type       string          `json:"type"`
	ObjectType string          `json:"object_type"`
	Object     string          `json:"object"`
	Version    int64           `json:"version,omitempty"`
	Tickets    []string        `json:"tickets,omitempty"`
	Actor      api.Actor       `json:"actor"`
	Data       json.RawMessage `json:"data,omitempty"`
	// Why is why an event addressed to the caller woke it.
	Why string `json:"why,omitempty"`
}

// waitPage is one page, in either read's form: next_after is always
// "WS:seq,...".
type waitPage struct {
	Epoch     string      `json:"epoch"`
	Events    []waitEvent `json:"events"`
	NextAfter string      `json:"-"`
	Restarted []string    `json:"-"`
	HasMore   bool        `json:"has_more"`
}

// savedCursor is one kind of wait's place.
type savedCursor struct {
	Server string `json:"server"`
	Epoch  string `json:"epoch"`
	After  string `json:"after"`
	// Mark is the mark of After's one place in event.read's modes, kept
	// apart from it: an older baton sends that After as a number.
	Mark string `json:"mark,omitempty"`
	// Agent is whose place it is, by handle, in baton needs' file.
	Agent string `json:"agent,omitempty"`
	// Replies are, in baton needs' file, the replies shown last to the
	// agent's own open questions, by question.
	Replies map[string]string `json:"replies,omitempty"`
	// Asked are the questions that name no one this wait told of, by id
	// (look), and nil until it first looks: a question that comes when it
	// holds none is new, and one there at the first look is not.
	Asked *[]string `json:"asked,omitempty"`
	// Look is when the next look is due, in UTC milliseconds. looked says
	// that Asked and Look are from a look since the last save (beside).
	Look   int64 `json:"look,omitempty"`
	looked bool
	// Used is when the cursor was last saved, in UTC milliseconds.
	Used int64 `json:"used"`
}

// run waits, prints what happened, and returns the error to exit with.
func (w *waiter) run(ctx context.Context) error {
	var deadline time.Time
	if w.timeout > 0 {
		deadline = time.Now().Add(w.timeout)
	}
	cur, found, err := w.loadCursor()
	if err != nil {
		return err
	}
	if !found {
		if guardWaitFirstRun.Off() {
			if cur.After, err = w.fromStart(ctx); err != nil {
				return err
			}
		} else if after, note := w.firstFrom(ctx); after != "" {
			cur.After = after
			fmt.Fprintf(w.stderr, "baton wait: no saved cursor for %s here: %s\n", w.mode.key, note)
		} else {
			what := "each workspace's head"
			if w.mode.op == "event.read" {
				what = w.mode.ws + "'s head"
			}
			fmt.Fprintf(w.stderr, "baton wait: no saved cursor for %s here: starting at %s; read what you already owe with %s\n",
				w.mode.key, what, w.owedHint(ctx))
		}
	}
	w.lookNext(cur)
	backoff := time.Duration(0)
	var lastFail string
	narrowed := false    // the cursor dropped workspaces the session does not act in
	unnamed := ""        // the workspace last found gone that the cursor did not name
	var came []waitEvent // the questions found by a look, not told of yet
	heard := false       // the server answered this wait's feed
	for {
		left := time.Duration(-1)
		if !deadline.IsZero() {
			left = max(time.Until(deadline), 0)
			if left < time.Second && (found || lastFail != "") && !(heard && w.due()) {
				// Too little is left for a call: wait it out, then end. A
				// first run's first call is still made, though starting took
				// all its time, so that it leaves a cursor to carry on from.
				select {
				case <-time.After(left):
				case <-ctx.Done():
					return requestFailed("baton wait", w.timeout, ctx.Err())
				}
				return w.nothing(lastFail)
			}
		}
		wait := w.callWait(left)
		if w.due() {
			// The feed is read first, at once: it says whether the server
			// answers, and an event it holds is told of before a look.
			if !heard {
				wait = 0
			} else if came = w.look(ctx, &cur); len(came) == 0 {
				// Saved now, as the next call may hold for long. A place that
				// cannot be saved ends the wait after that call, not before it.
				_ = w.saveCursor(cur)
				continue
			}
		}
		if len(came) > 0 && !guardWaitLookEvent.Off() {
			// One just asked has an event too, which is told of in its place.
			wait = 0
		} else if len(came) > 0 {
			return w.tellOf(came, &cur, cur.After)
		}
		p, res, err := w.fetch(ctx, cur.After, w.untilLook(wait))
		var why string
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return requestFailed("baton wait", w.timeout, ctx.Err())
			}
			var bad *unreadableAnswer
			if errors.As(err, &bad) && !guardWaitUnreadable.Off() {
				return unreadable(bad.res, bad.err, "")
			}
			why = "the server did not answer: " + err.Error()
		case res != nil && !res.OK():
			if bare := withoutMarks(cur.After, res); bare != "" {
				cur.After = bare
				continue
			}
			if after, left, ok := w.inSession(cur.After, res); ok && !narrowed {
				// The session no longer acts in some of the cursor's
				// workspaces: wait on the rest (R224).
				narrowed, cur.After = true, after
				names, them := strings.Join(left, ", "), "it"
				if len(left) > 1 {
					them = "them"
				}
				fmt.Fprintf(w.stderr, "baton wait: this session does not act in %s, so the wait goes on without %s; to wait on %s again, start a session that also acts there (baton session start --replace, with a --role for each workspace), then run baton wait\n",
					names, them, names)
				if found {
					if err := w.saveCursor(cur); err != nil {
						return err
					}
				}
				continue
			}
			after, key := w.withoutGone(cur.After, res)
			if key != "" && after == cur.After && key != unnamed {
				// A first wait, or one in a workspace joined since: the place
				// does not name it yet, so the same place is asked for once
				// more (BAT-303).
				unnamed = key
				w.tell(fmt.Sprintf(goneLine, key))
				continue
			}
			if key != "" && after == "" && found && !guardWaitGonePlace.Off() {
				// It would be refused at every wait (BAT-303).
				_ = w.forgetCursor()
				err := w.end(res)
				return Exit(ExitCode(err), fmt.Errorf("%w This wait's saved place named only what is gone, so it was removed: read what you owe with %s, then run baton wait again, which starts at each workspace's head", err, w.owedHint(ctx)))
			}
			if after != "" && after != cur.After {
				// Each turn leaves one workspace out, so these end (BAT-303).
				cur.After = after
				w.tell(fmt.Sprintf(goneLine, key))
				if found {
					if err := w.saveCursor(cur); err != nil {
						return err
					}
				}
				continue
			}
			if p := res.Problem; found && p != nil && p.Code == "validation_failed" && p.Field == "after" {
				// A server that knows no restarted refuses a place past its
				// head, and would refuse this one at every wait.
				for _, part := range strings.Split(cur.After, ",") {
					key, _, _ := strings.Cut(part, ":")
					w.restarted = append(w.restarted, key)
				}
				_ = w.forgetCursor()
				return Exit(ExitRefused, fmt.Errorf("the server refused this wait's saved place, %s, which is not in its history: its data was put back from an older backup, so events may be missing. The place was removed. Fix: read what you owe with %s, then run baton wait again, which starts at each workspace's head", cur.After, w.owedHint(ctx)))
			}
			if !w.retryable(res) {
				return w.end(res)
			}
			why = describe(res)
		}
		if why != "" {
			lastFail = why
			backoff = w.nextBackoff(backoff, res)
			sleep := backoff
			if !deadline.IsZero() {
				sleep = min(sleep, time.Until(deadline))
			}
			fmt.Fprintf(w.stderr, "baton wait: %s; trying again in %s\n", why, sleep.Round(time.Millisecond))
			select {
			case <-time.After(sleep):
			case <-ctx.Done():
				return requestFailed("baton wait", w.timeout, ctx.Err())
			}
			continue
		}
		backoff, lastFail, heard = 0, "", true
		if len(p.Restarted) > 0 {
			// The other workspaces' places stand, and these are at their heads.
			w.restarted, cur.After = p.Restarted, p.NextAfter
			if err := w.saveCursor(cur); err != nil {
				return err
			}
			names := strings.Join(p.Restarted, ", ")
			return Exit(ExitRefused, fmt.Errorf("the server's data was put back from an older backup: this wait's place in %s is not in its history, so events there may be missing. Fix: read what you owe with %s, then run baton wait again, which goes on from the head of %s", names, w.owedHint(ctx), names))
		}
		if found && cur.Epoch != "" && p.Epoch != cur.Epoch {
			_ = w.forgetCursor()
			w.epochChanged = true
			return Exit(ExitRefused, fmt.Errorf("the server's epoch changed since this wait's cursor was saved: it runs on other data, so the cursor is void and was removed. Fix: read what you owe with %s, then run baton wait again, which starts at each workspace's head", w.owedHint(ctx)))
		}
		if cur.After != "" {
			for _, part := range strings.Split(p.NextAfter, ",") {
				if key, _, _ := strings.Cut(part, ":"); key != "" && !strings.Contains(","+cur.After, ","+key+":") {
					w.tell(key + " is new to this wait, or back in it, and is heard from its latest event on: read what you owe there with baton needs")
				}
			}
		}
		before := cur.After
		cur.Epoch, found = p.Epoch, true
		if len(p.Events) == 0 && len(came) > 0 {
			cur.After = p.NextAfter
			return w.tellOf(came, &cur, before)
		}
		if len(p.Events) == 0 {
			cur.After = p.NextAfter
			if w.due() {
				continue // the look saves it
			}
			if err := w.saveCursor(cur); err != nil {
				return err
			}
			continue
		}
		events := p.Events
		cur.After = p.NextAfter
		if !w.mode.focused && !p.HasMore {
			// --all gathers a burst: what follows within waitBatch of the
			// first event joins this wake.
			start := time.Now()
			for len(events) < waitLimit && time.Since(start) < waitBatch {
				more, res, err := w.fetch(ctx, cur.After, time.Second)
				if err != nil || res != nil && !res.OK() || more == nil || more.Epoch != cur.Epoch {
					break
				}
				events = append(events, more.Events...)
				cur.After = more.NextAfter
				if more.HasMore {
					break
				}
			}
		}
		if w.mode.looks() && cur.Asked == nil {
			w.look(ctx, &cur)
		}
		if len(came) > 0 {
			w.lookAt = time.Time{} // found, and not told of: the next wait looks
		}
		return w.tellOf(events, &cur, before)
	}
}

// tellOf hands over the events of one wake, read from the cursor before,
// and saves the place after them.
func (w *waiter) tellOf(events []waitEvent, cur *savedCursor, before string) error {
	var err error
	if w.sink != nil {
		err = w.sink(events)
	} else {
		err = w.print(events, before)
	}
	if err != nil {
		return err
	}
	cur.tell(events)
	return w.saveCursor(*cur)
}

// callWait is the wait one call asks for: at most waitCallMax, and never
// more than what --timeout leaves (left; negative for no --timeout), in
// whole seconds.
func (w *waiter) callWait(left time.Duration) time.Duration {
	d := waitCallMax
	if guardWaitEdge.Off() {
		d = 600 * time.Second
		if left >= 0 && left < d {
			d = left
		}
		return d.Truncate(time.Second)
	}
	if left >= 0 && left < d {
		d = left
	}
	return max(d.Truncate(time.Second), time.Second)
}

// fetch makes one call: event.list or event.read after the cursor, held
// at most wait. An answer that is not a page is returned as res; a page
// read is returned with res nil; a success of Baton's that does not read
// as a page is an *unreadableAnswer. For event.read with no cursor yet, it
// reads the workspace's head and returns it as an empty page, which run
// carries on from.
func (w *waiter) fetch(ctx context.Context, after string, wait time.Duration) (*waitPage, *client.Response, error) {
	q := url.Values{}
	for k, v := range w.mode.query {
		q[k] = append([]string(nil), v...)
	}
	q.Set("limit", strconv.Itoa(waitLimit))
	path := "/v1/events"
	if w.mode.op == "event.read" {
		path = "/v1/workspaces/" + w.mode.ws + "/events"
		if after == "" {
			return w.head(ctx)
		}
		_, at, _ := api.ParsePlace(after)
		q.Set("after", strconv.FormatInt(at.Seq, 10))
		if at.Mark != "" {
			q.Set("mark", at.Mark)
		}
	} else if after != "" {
		q.Set("after", after)
	}
	q.Set("wait", strconv.Itoa(int(wait/time.Second)))
	cctx, cancel := context.WithTimeout(ctx, wait+pollMargin)
	defer cancel()
	res, err := w.c.Do(cctx, client.Request{Method: http.MethodGet, Path: path, Query: q})
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, err
	}
	if !res.OK() {
		return nil, res, nil
	}
	// A wait may last for hours: what a poll tells the session is said now.
	w.g.notices.say(w.stderr)
	p, _, err := w.decode(res.Body)
	if err != nil {
		return nil, nil, &unreadableAnswer{res: res, err: err}
	}
	return p, nil, nil
}

// unreadableAnswer is a success of Baton's, in JSON, that does not read as
// the page asked for: the server's API and this CLI's differ, which no
// wait fixes, so baton wait ends on it with exit 1, as every command does
// (appendix A11).
type unreadableAnswer struct {
	res *client.Response
	err error
}

func (e *unreadableAnswer) Error() string { return e.err.Error() }

// firstFrom is where a first run of --decision or --ticket starts, read
// from its object, with what to say on standard error; "" when the mode
// has no object or the read fails, and the wait then starts at the head.
// An agent raises a decision and then waits on it, or acts on a ticket and
// then waits for its next move: what happened between the two is reported.
//   - A decision still open is waited on from the event its read saw, so
//     an answer given after the read is reported.
//   - A decision no longer open is read from just before its last change,
//     which the first call reports at once: its answer, with the words.
//   - A ticket is read from just before its last change, unless the caller
//     made it, so another's move made since is reported at once; a change
//     the --ticket filter does not wake on is passed over.
func (w *waiter) firstFrom(ctx context.Context) (after, note string) {
	if guardWaitFirstObject.Off() || w.mode.decision == "" && w.mode.ticket == "" {
		return "", ""
	}
	path := "/v1/decisions/" + w.mode.decision
	if w.mode.ticket != "" {
		path = "/v1/tickets/" + w.mode.ticket
	}
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := w.c.Do(cctx, client.Request{Method: http.MethodGet, Path: path})
	if err != nil || !res.OK() {
		return "", ""
	}
	var got struct {
		Decision *struct {
			State   string      `json:"state"`
			Changed api.Changed `json:"changed"`
		} `json:"decision"`
		Ticket *struct {
			State   string      `json:"state"`
			Changed api.Changed `json:"changed"`
		} `json:"ticket"`
		AsOfSeq int64 `json:"as_of_seq"`
	}
	if json.Unmarshal(res.Body, &got) != nil {
		return "", ""
	}
	at := func(seq int64) string { return fmt.Sprintf("%s:%d", w.mode.ws, max(seq, 0)) }
	switch {
	case got.Decision != nil && w.mode.decision != "":
		if got.Decision.State == api.DecisionOpen {
			return at(got.AsOfSeq), fmt.Sprintf("%s is open: waiting from %s's event %d, where the read found it", w.mode.decision, w.mode.ws, got.AsOfSeq)
		}
		return at(got.Decision.Changed.Seq - 1), fmt.Sprintf("%s is %s already: reporting its last change", w.mode.decision, got.Decision.State)
	case got.Ticket != nil && w.mode.ticket != "":
		if by := got.Ticket.Changed.By.Handle; by == "" || by == w.self {
			return at(got.AsOfSeq), fmt.Sprintf("%s's last change is yours: waiting from %s's event %d", w.mode.ticket, w.mode.ws, got.AsOfSeq)
		}
		return at(got.Ticket.Changed.Seq - 1), fmt.Sprintf("%s's last change is %s's: reporting it if it is a move or a wait closing, then waiting", w.mode.ticket, got.Ticket.Changed.By.Handle)
	}
	return "", ""
}

// owedHint names where to read what the agent already owes: baton needs,
// when the server's needs.get takes since. An older server's refuses it:
// there it is needs.get when what is owed includes a review, which
// owed.list never lists (R358), as needs.get's counts say, and when they
// can't say (the read failed, or left Review unread); owed.list only when
// they count no review.
func (w *waiter) owedHint(ctx context.Context) string {
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	counts := func(q url.Values) (*client.Response, error) {
		q.Set("fields", "counts")
		return w.c.Do(cctx, client.Request{Method: http.MethodGet, Path: "/v1/needs", Query: q})
	}
	res, err := counts(url.Values{"since": {api.SinceSession}})
	if err != nil || !takesNoSince(res) {
		return "baton needs"
	}
	res, err = counts(url.Values{})
	var out api.NeedsGetOut
	if err == nil && res.OK() && json.Unmarshal(res.Body, &out) == nil && out.Counts.Review == 0 && !slices.Contains(out.Unread, api.SectionReview) {
		return "baton call owed.list dir=by party=me"
	}
	return "baton call needs.get, which lists your reviews"
}

// head reads event.read's workspace's head, for a first run: an empty page
// whose next_after is the head.
func (w *waiter) head(ctx context.Context) (*waitPage, *client.Response, error) {
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := w.c.Do(cctx, client.Request{Method: http.MethodGet, Path: "/v1/workspaces/" + w.mode.ws + "/events",
		Query: url.Values{"after": {"0"}, "limit": {"1"}}})
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, err
	}
	if !res.OK() {
		return nil, res, nil
	}
	var p api.EventReadOut
	if err := json.Unmarshal(res.Body, &p); err != nil {
		return nil, nil, &unreadableAnswer{res: res, err: fmt.Errorf("event.read's answer: %w", err)}
	}
	// One event at most is on the page: the head's mark comes with the next.
	return &waitPage{Epoch: p.Epoch, NextAfter: fmt.Sprintf("%s:%d", w.mode.ws, p.HeadSeq)}, nil, nil
}

// decode reads a page of either form.
func (w *waiter) decode(body []byte) (*waitPage, *client.Response, error) {
	var p struct {
		waitPage
		NextAfter json.RawMessage `json:"next_after"`
		NextMark  string          `json:"next_mark"`
		Restarted json.RawMessage `json:"restarted"`
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, nil, fmt.Errorf("%s's answer: %w", w.mode.op, err)
	}
	out := p.waitPage
	if w.mode.op == "event.read" {
		var n int64
		if err := json.Unmarshal(p.NextAfter, &n); err != nil {
			return nil, nil, fmt.Errorf("event.read's next_after: %w", err)
		}
		out.NextAfter = w.mode.ws + ":" + api.Place{Seq: n, Mark: p.NextMark}.String()
		if string(p.Restarted) == "true" {
			out.Restarted = []string{w.mode.ws}
		}
		for i := range out.Events {
			out.Events[i].Workspace = w.mode.ws
		}
	} else if err := json.Unmarshal(p.NextAfter, &out.NextAfter); err != nil {
		return nil, nil, fmt.Errorf("event.list's next_after: %w", err)
	} else if p.Restarted != nil {
		if err := json.Unmarshal(p.Restarted, &out.Restarted); err != nil {
			return nil, nil, fmt.Errorf("event.list's restarted: %w", err)
		}
	}
	return &out, nil, nil
}

// fromStart is the cursor at each workspace's first event, which a first
// run uses only with its guard off.
func (w *waiter) fromStart(ctx context.Context) (string, error) {
	if w.mode.op == "event.read" {
		return w.mode.ws + ":0", nil
	}
	cctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	res, err := w.c.Do(cctx, client.Request{Method: http.MethodGet, Path: "/v1/events", Query: url.Values{"wait": {"1"}, "limit": {"1"}}})
	if err != nil || !res.OK() {
		return "", nil
	}
	p, _, err := w.decode(res.Body)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, part := range strings.Split(p.NextAfter, ",") {
		key, _, _ := strings.Cut(part, ":")
		parts = append(parts, key+":0")
	}
	return strings.Join(parts, ","), nil
}

// withoutMarks is after with its places' marks left out, when res may
// refuse them, as a server that knows none does; "" when it does not, or
// after has none.
func withoutMarks(after string, res *client.Response) string {
	bare := api.BarePlaces(after)
	if bare == after || res.Problem == nil || res.Problem.Code != "validation_failed" {
		return ""
	}
	return bare
}

// inSession reads event.list's 403 workspace_not_in_session for the
// cursor after (R224): an agent that narrowed its session on purpose has a
// saved cursor still naming the workspaces it left. It returns the cursor
// less the workspaces outside the refusal's session_workspaces, those
// workspaces' keys, and true when it left any out; event.read's refusal,
// which names the one workspace asked for, is never read so.
func (w *waiter) inSession(after string, res *client.Response) (string, []string, bool) {
	p := res.Problem
	if guardWaitNotInSession.Off() || w.mode.op != "event.list" || after == "" || p == nil || p.Code != "workspace_not_in_session" {
		return "", nil, false
	}
	list, ok := p.Extra["session_workspaces"].([]any)
	if !ok {
		return "", nil, false
	}
	acts := map[string]bool{}
	for _, k := range list {
		if s, ok := k.(string); ok {
			acts[s] = true
		}
	}
	var kept, left []string
	for _, c := range strings.Split(after, ",") {
		if k, _, _ := strings.Cut(c, ":"); acts[k] {
			kept = append(kept, c)
		} else {
			left = append(left, k)
		}
	}
	return strings.Join(kept, ","), left, len(left) > 0
}

// withoutGone reads event.list's 404 of a workspace that the cursor after
// names, or a workspace it read from its head, archived or no longer the
// caller's: it returns the cursor less that workspace, "" when it names no
// other, and the workspace's key: "" for every other answer.
func (w *waiter) withoutGone(after string, res *client.Response) (string, string) {
	p := res.Problem
	if guardWaitGone.Off() || w.mode.op != "event.list" || p == nil {
		return "", ""
	}
	key := goneKey(p.Code, p.Detail, p.Extra["workspace"])
	if key == "" {
		return "", ""
	}
	kept := slices.DeleteFunc(strings.Split(after, ","), func(c string) bool { return strings.HasPrefix(c, key+":") })
	return strings.Join(kept, ","), key
}

// goneLine says that a wait goes on without a workspace.
const goneLine = "%s was not found: it was archived, or it is no longer yours. The wait goes on without it"

// tell says that a workspace is no longer heard, or is heard again, on
// standard error and, in baton listen, in the inbox.
func (w *waiter) tell(line string) {
	fmt.Fprintf(w.stderr, "baton wait: %s\n", line)
	if w.told != nil {
		w.told(line)
	}
}

// goneText is how an older server's refusals name a workspace that is gone.
var goneText = regexp.MustCompile(`^(?:Workspace (\S+) was not found|The workspace (\S+) is archived)\.$`)

// goneKey is the key of the workspace that a refusal of this code, detail
// and workspace member says is archived, or not the caller's; an older
// server names it in the detail alone. It is "" for any other refusal.
func goneKey(code, detail string, workspace any) string {
	if code != "not_found" && code != "workspace_archived" {
		return ""
	}
	if key, ok := workspace.(string); ok {
		return key
	}
	m := goneText.FindStringSubmatch(detail)
	if m == nil {
		return ""
	}
	return m[1] + m[2]
}

// retryable reports whether an answer that is not a page is the server, or
// what is in front of it, being away: a retryable refusal, Baton's own 5xx,
// or an edge's error page the client's retries did not get past. A 524 on
// the long-poll is not: with each call's wait under Cloudflare's limit it
// means an edge that cuts sooner, which waiting again cannot fix.
func (w *waiter) retryable(res *client.Response) bool {
	if e := res.Edge; e != nil {
		if guardWaitEdge.Off() {
			return false
		}
		return e.Kind == client.EdgeErrorPage && res.Status != 524
	}
	if res.Status == http.StatusUnauthorized {
		return guardWaitFatal.Off()
	}
	if res.Problem != nil && res.Problem.Retryable {
		return true
	}
	return res.Status >= 500 || guardWaitFatal.Off()
}

// end is the error an answer that ends the wait makes.
func (w *waiter) end(res *client.Response) error {
	w.ended = res
	err := refused(res, w.dir.path)
	code := waitExitCode(res)
	if guardWaitEdge.Off() && res.Edge != nil {
		code = exitCode(res)
	}
	return Exit(code, errors.Unwrap(err))
}

// nextBackoff is the next wait before trying again: waitBackoffBase, then
// twice the last, at most waitBackoffMax, within a tenth either way; and
// never less than a retryable refusal's retry_after_ms.
func (w *waiter) nextBackoff(last time.Duration, res *client.Response) time.Duration {
	d := waitBackoffBase
	if last > 0 && !guardWaitBackoff.Off() {
		d = min(2*nominal(last), waitBackoffMax)
	}
	d = time.Duration(float64(d) * (0.9 + 0.2*rand.Float64()))
	if res != nil && res.Problem != nil && res.Problem.RetryAfterMs > 0 {
		d = max(d, time.Duration(res.Problem.RetryAfterMs)*time.Millisecond)
	}
	return d
}

// nominal undoes the jitter: the step of the doubling that d is within a
// tenth of.
func nominal(d time.Duration) time.Duration {
	n := waitBackoffBase
	for n < waitBackoffMax && float64(d) > 1.1*float64(n) {
		n *= 2
	}
	return min(n, waitBackoffMax)
}

// describe says what an answer that is not a page was, for standard error.
func describe(res *client.Response) string {
	if e := res.Edge; e != nil {
		return fmt.Sprintf("%s answered with its %d page, not Baton", map[bool]string{true: "Cloudflare", false: "a proxy in front of Baton"}[e.Cloudflare], res.Status)
	}
	if p := res.Problem; p != nil {
		return fmt.Sprintf("the server answered %d %s", p.Status, p.Code)
	}
	return fmt.Sprintf("the server answered %d", res.Status)
}

// nothing is the end of a wait whose --timeout ran out.
func (w *waiter) nothing(lastFail string) error {
	msg := fmt.Sprintf("waited %s; nothing happened", w.timeout)
	if lastFail != "" {
		msg += " (the last call failed: " + lastFail + ")"
	}
	if guardWaitTimeout.Off() {
		return Exit(ExitTimeout, errors.New(msg))
	}
	return Exit(ExitNothing, errors.New(msg))
}

// print writes the events of one wake: at most waitLines, then a count of
// the rest and where to read them (before, the cursor the wake started
// from).
func (w *waiter) print(events []waitEvent, before string) error {
	shown := events
	if len(shown) > waitLines && !guardWaitAll.Off() {
		shown = shown[:waitLines]
	}
	for _, e := range shown {
		if guardWaitAnswer.Off() {
			e.Data = nil
		}
		if err := w.printEvent(e); err != nil {
			return err
		}
	}
	rest := len(events) - len(shown)
	if rest == 0 {
		return nil
	}
	read := "baton call " + w.mode.op
	if w.mode.op == "event.read" {
		_, at, _ := api.ParsePlace(before)
		read += fmt.Sprintf(" ws=%s after=%d", w.mode.ws, at.Seq)
	} else if before != "" {
		read += " after=" + before
	}
	if w.g.JSON {
		return printLine(w.stdout, map[string]any{"more": rest, "read": read})
	}
	_, err := fmt.Fprintf(w.stdout, "… and %d more: %s\n", rest, read)
	return err
}

// printEvent writes one event: a line of JSON, or a line of text with an
// answer's data under it.
func (w *waiter) printEvent(e waitEvent) error {
	if w.g.JSON {
		return printLine(w.stdout, e)
	}
	who := e.Actor.Handle
	if who == "" {
		who = e.Actor.Kind
	}
	line := e.line(who)
	if len(e.Data) > 0 {
		line += "\n  " + string(e.Data)
	}
	_, err := fmt.Fprintln(w.stdout, line)
	return err
}

// line is e in a line of text, by who: where it is in the feed, when it has
// a place there, what it is, and why it woke the wait.
func (e *waitEvent) line(who string) string {
	at := e.Workspace
	if e.Seq > 0 {
		at += ":" + strconv.FormatInt(e.Seq, 10)
	}
	line := fmt.Sprintf("%s %s %s by %s", at, e.Type, e.Object, who)
	if e.Why != "" {
		line += ": " + e.Why
	}
	return line
}

// printLine writes v as one line of JSON, with no HTML escaping, so an
// answer's words are printed as sent.
func printLine(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// loadCursor reads this kind of wait's saved cursor for the server.
func (w *waiter) loadCursor() (savedCursor, bool, error) {
	if guardWaitCursor.Off() {
		return savedCursor{Server: w.server}, false, nil
	}
	all := map[string]savedCursor{}
	if _, err := w.dir.readJSON(cursorsFile, &all); err != nil {
		return savedCursor{}, false, err
	}
	c, ok := all[w.mode.key]
	if !ok || c.Server != w.server || c.After == "" {
		return savedCursor{Server: w.server}, false, nil
	}
	if c.Mark != "" {
		c.After, c.Mark = c.After+"-"+c.Mark, ""
	}
	return c, true, nil
}

// saveCursor saves this kind of wait's cursor, under the configuration
// directory's lock, keeping the cursorsKept used last.
func (w *waiter) saveCursor(c savedCursor) error {
	if guardWaitCursor.Off() {
		return nil
	}
	c.Server = w.server
	if w.mode.op == "event.read" {
		c.After, c.Mark, _ = strings.Cut(c.After, "-")
	}
	if w.mode.looks() {
		c.Look, c.looked, w.looked = max(w.lookAt.UnixMilli(), 0), w.looked, false
	}
	return w.dir.keepCursor(cursorsFile, w.mode.key, c)
}

// forgetCursor removes this kind of wait's cursor.
func (w *waiter) forgetCursor() error {
	return w.dir.editCursors(cursorsFile, func(all map[string]savedCursor) { delete(all, w.mode.key) })
}

// keepCursor saves c under key in file, with the time, and drops all but
// the cursorsKept used last.
func (d *configDir) keepCursor(file, key string, c savedCursor) error {
	return d.editCursors(file, func(all map[string]savedCursor) {
		c.beside(all[key])
		c.Used = time.Now().UnixMilli()
		all[key] = c
		if len(all) > cursorsKept {
			keys := make([]string, 0, len(all))
			for k := range all {
				keys = append(keys, k)
			}
			sort.Slice(keys, func(i, j int) bool { return all[keys[i]].Used > all[keys[j]].Used })
			for _, k := range keys[cursorsKept:] {
				delete(all, k)
			}
		}
	})
}

// editCursors edits file's cursors under the configuration directory's lock.
func (d *configDir) editCursors(file string, edit func(map[string]savedCursor)) error {
	unlock, err := d.lock()
	if err != nil {
		return err
	}
	defer unlock()
	all := map[string]savedCursor{}
	if _, err := d.readJSON(file, &all); err != nil {
		return err
	}
	edit(all)
	return d.writeJSON(file, all)
}

// selfHandle is the caller's handle: its session's actor, or its
// connection's agent; "" when neither names one.
func (d *configDir) selfHandle(kind string) string {
	if kind == "session token" {
		if s, _, err := d.session(); err == nil && s != nil {
			return s.Session.Actor
		}
	}
	if c, _, err := d.credentials(); err == nil && c != nil {
		return c.Connection.Agent
	}
	return ""
}
