package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"baton/internal/api"
	"baton/internal/client"
	"baton/internal/guard"
)

var (
	guardRotateAgain = guard.Declare("cli_rotate_again", "baton session start --rotate asks for each claim once, so one lost answer leaves a ticket with the session before")
	guardRotateNo    = guard.Declare("cli_rotate_refusal", "baton session start --rotate takes a refused claim for one without an answer, so the session before stays live with nothing to take")
	guardRotateOwn   = guard.Declare("cli_rotate_own_limit", "baton session start --rotate waits for an answer as long as its caller lets it, so one claim without an answer keeps it from the others")
	guardRotateWaits = guard.Declare("cli_rotate_waits", "baton session start --rotate ends the session before though a claim there got no answer, so its ticket goes back to Ready while the agent believes that it holds it")
	guardRotateKept  = guard.Declare("cli_rotate_kept", "baton session start --rotate writes the new session without the token of the one before, so nobody can take what is left there or end it")
	guardRotateHere  = guard.Declare("cli_rotate_here", "baton session start --rotate, run again to finish a rotation, starts another session")
	guardRotateGone  = guard.Declare("cli_rotate_gone", "baton session start --rotate finishes a rotation in the session it started though the server no longer takes that one, so a change of network in between leaves the agent cut off")
	guardRotateNotes = guard.Declare("cli_rotate_notes", "baton session start --rotate records only the tickets that it asked for, so one it did not come to is lost without a word once the session before ends")
	guardRotateSays  = guard.Declare("cli_rotate_says", "baton session start --rotate says nothing of a claim that got no answer and ended before it was asked for again")
	guardRotateAll   = guard.Declare("cli_rotate_all", "baton session end, start and enroll forget the sessions that a rotation left, so their tokens stay live with no record here")
)

// rotateReason is the reason each takeover and the held session's end record.
const rotateReason = "rotated by baton session start --rotate"

// rotateWait bounds each request of a rotation: what bounds any command's.
var rotateWait = requestTimeout

const (
	// rotateSilent is how many claims in a row may get no answer before the
	// rest is left to the next command: one claim that the server cannot
	// answer does not keep the others, and a line that is down ends the
	// command after a few minutes, not after minutes for each ticket.
	rotateSilent = 2
	// rotateFresh is how long after it started a session is as good as a new
	// one: --rotate then finishes what the last one left and starts no other.
	// By then the sessions before it have most likely ended by themselves.
	rotateFresh = api.SessionLife / 2
)

// rotation is what --rotate did, as session start prints it: the claims
// resumed, those not resumed with why, those that may still be held by a
// session before for want of an answer, a session before that is not known
// to have ended, and the command that finishes the rest.
type rotation struct {
	Resumed    []string `json:"resumed,omitempty"`
	NotResumed []string `json:"not_resumed,omitempty"`
	Left       []string `json:"left,omitempty"`
	NotEnded   string   `json:"not_ended,omitempty"`
	Next       string   `json:"next,omitempty"`

	ended []string // the sessions before that have ended
	undid []string // what was not done, for err
}

// err fails a rotation that left a claim not resumed or a session before
// not ended, after what it did is stored and printed: what says of the
// session that the directory holds.
func (r *rotation) err(what string) error {
	if r == nil || len(r.undid) == 0 {
		return nil
	}
	return Exit(ExitFailure, fmt.Errorf("%s, but %s", what, strings.Join(r.undid, "; ")))
}

// endedSession is the one ended last, as ended_session gives it: the
// session held until now.
func (r *rotation) endedSession() string {
	if len(r.ended) == 0 {
		return ""
	}
	return r.ended[len(r.ended)-1]
}

// rotateCommand is the command that finishes a rotation in d, in the roles
// acting.
func rotateCommand(g *Globals, acting map[string]string) string {
	cmd := "baton session start"
	if dir := g.ConfigDir; dir != "" {
		if strings.Contains(dir, " ") {
			dir = `"` + dir + `"`
		}
		cmd += " --config-dir " + dir
	}
	if g.Session != "" {
		cmd += " --name " + g.Session
	}
	for _, ws := range slices.Sorted(maps.Keys(acting)) {
		cmd += " --role " + ws + "=" + acting[ws]
	}
	return cmd + " --rotate"
}

// finishing takes the claims of the sessions before st, the session that d
// holds, and ends them.
type finishing struct {
	g      *Globals
	d      *configDir
	st     *sessionState
	c      *client.Client // acts for st
	next   string         // the command that finishes the rest
	gone   bool           // st can take nothing: callerRefused
	silent int            // claims in a row without an answer
}

// errSilent ends a rotation's list after rotateSilent claims without an
// answer.
var errSilent = errors.New("no answer")

// client is a client for session s, on connections of its own.
func (f *finishing) client(s *sessionState) (*client.Client, error) {
	return newClient(f.g, f.d.path, client.Options{Server: s.Server, CAFile: s.CAFile, Name: clientName(), Token: s.SessionToken})
}

// answerLost reports whether res, a call's answer, is none of Baton's: what
// was asked may have been done or not.
func answerLost(res *client.Response) bool {
	return res == nil || res.Edge != nil || res.Status >= http.StatusInternalServerError
}

// answers decodes res, a success, into v, whose own says whether it then
// holds what was asked for: a network's own page may be JSON too.
func answers(res *client.Response, v any, own func() bool) error {
	if err := json.Unmarshal(res.Body, v); err != nil {
		return err
	}
	if !own() {
		return errors.New("what answered is not Baton")
	}
	return nil
}

// callerRefused reports whether res refuses the session that asks, whatever
// it asks for: it has ended, or its computer changed network, and the server
// takes its token from the address it started from alone.
func callerRefused(res *client.Response) bool {
	return res != nil && (sessionEnded(res) || res.Problem != nil && res.Problem.Code == "connection_mismatch")
}

// settled reports whether res says what became of the claim asked for: done,
// or refused. A refusal of the caller, a rate limit's, or one that says to
// ask again later, says nothing of the claim, which stays where it was.
func settled(res *client.Response) bool {
	if answerLost(res) || guardRotateNo.Off() {
		return false
	}
	p := res.Problem
	return p == nil || !callerRefused(res) && res.Status != http.StatusTooManyRequests && (!p.Retryable || res.Status == http.StatusConflict)
}

// ask makes one call for session s with a limit of its own, and once more
// over a new connection when its answer was lost: a line that came back may
// have left the old connection dead. Only calls that may be made twice are
// asked: a read, a takeover, whose key makes the second the same request,
// and a session's end.
func (f *finishing) ask(ctx context.Context, s *sessionState, c *client.Client, call func(context.Context, *client.Client) (*client.Response, error)) (*client.Response, error) {
	for again := false; ; again = true {
		if c == nil || again {
			fresh, err := f.client(s)
			if err != nil {
				return nil, err
			}
			c = fresh
		}
		cctx, cancel := context.WithTimeout(ctx, rotateWait)
		if guardRotateOwn.Off() {
			cctx, cancel = context.WithCancel(ctx)
		}
		res, err := call(cctx, c)
		cancel()
		if again || !answerLost(res) || ctx.Err() != nil || guardRotateAgain.Off() {
			return res, err
		}
		if f.d.stderr != nil {
			fmt.Fprintf(f.d.stderr, "No answer yet (%v): asking once more. If this is stopped, %s finishes it.\n", cmp.Or(err, errSilent), f.next)
		}
	}
}

// run takes each claim of the sessions before as its row is read, then ends
// those sessions, unless a claim may still be held there for want of an
// answer: ending its session would lose the ticket. Each session before
// stays in d, with its token, until it has ended.
func (f *finishing) run(ctx context.Context) *rotation {
	r := &rotation{}
	old, of := map[string]bool{}, api.SessionView{ActingRoles: map[string]string{}}
	var names []string
	for _, s := range f.st.Before {
		old[s.Session.ID] = true
		names = append(names, s.Session.ID)
		maps.Copy(of.ActingRoles, s.Session.ActingRoles)
	}
	before := strings.Join(names, " and ")
	met := map[string]bool{}
	var why error
	do := func(ctx context.Context, req client.Request) (*client.Response, error) {
		res, err := f.ask(ctx, f.st, f.c, func(ctx context.Context, c *client.Client) (*client.Response, error) { return c.Do(ctx, req) })
		f.gone = f.gone || callerRefused(res)
		return res, err
	}
	all := false
	err := claimedPages(ctx, do, of, func(rows []api.TicketRow, last bool) error {
		all = last
		var ask []string
		for _, row := range rows {
			met[row.Key] = true
			switch {
			case row.Holder != api.RowHolderMe:
				// Noted before any is asked for, so that the next command
				// names it if this one does not come to it.
				if !slices.Contains(f.st.waiting(), row.Key) && !guardRotateNotes.Off() {
					f.st.Unread = append(f.st.Unread, row.Key)
				}
				ask = append(ask, row.Key)
			case slices.Contains(f.st.waiting(), row.Key):
				// Taken by a call whose answer was lost.
				r.Resumed = append(r.Resumed, row.Key)
				f.settle(row.Key)
			}
		}
		if len(ask) > 0 {
			// Whoever stops the command from here on finds the rest there.
			_ = f.store()
		}
		for _, key := range ask {
			w, err := f.take(ctx, r, old, key)
			if why = cmp.Or(w, why); err != nil {
				return err
			}
		}
		return nil
	})
	all = all || err == nil // the last workspace may be gone
	if all {
		for _, key := range f.st.waiting() {
			if !met[key] {
				f.ended(r, key)
			}
		}
	}
	if err != nil && !errors.Is(err, errSilent) {
		why = err
	}
	r.Left = f.st.waiting()
	if len(r.NotResumed) > 0 {
		r.undid = append(r.undid, "these claims were not resumed: "+strings.Join(r.NotResumed, "; "))
	}
	if why != nil && !guardRotateWaits.Off() {
		holds := "claims"
		if len(r.Left) > 0 {
			holds = strings.Join(r.Left, ", ")
			if !all {
				holds += " and perhaps others"
			}
		}
		r.NotEnded, r.Next = f.st.Before[len(f.st.Before)-1].Session.ID, f.next
		r.undid = append(r.undid, fmt.Sprintf("session %s, held before, may still hold %s, for want of an answer (%v): run %s to take what is left before it lapses, and end that session", before, holds, why, f.next))
	} else {
		f.end(ctx, r)
	}
	if err := f.store(); err != nil {
		r.undid = append(r.undid, fmt.Sprintf("%s could not be written (%v), and still holds the token of session %s", f.d.file(f.d.sessionFile()), err, before))
	}
	return r
}

// take takes key's claim over from the session before that holds it, if one
// does, with resume: true. why is the error of a claim that got no answer.
func (f *finishing) take(ctx context.Context, r *rotation, old map[string]bool, key string) (why, err error) {
	call := func(op string, body any) (*client.Response, error) {
		res, err := f.ask(ctx, f.st, f.c, func(ctx context.Context, c *client.Client) (*client.Response, error) {
			return c.Call(ctx, op, map[string]string{"key": key}, body)
		})
		f.gone = f.gone || callerRefused(res)
		if err == nil {
			err = res.Err()
		}
		return res, err
	}
	res, err := call("snapshot.get", nil)
	var snap struct {
		Ticket api.SnapshotTicket `json:"ticket"`
		Claim  api.SnapshotClaim  `json:"claim"`
	}
	if err == nil {
		if err = answers(res, &snap, func() bool { return snap.Ticket.Key != "" }); err != nil {
			res = nil // who holds it is not known
		}
	}
	a := snap.Claim.Active
	if err == nil && (a == nil || !old[a.Session]) {
		// Ended since the list, or another session's of this agent.
		f.silent = 0
		if a == nil {
			f.ended(r, key)
		}
		f.settle(key)
		return nil, nil
	}
	if err == nil {
		f.settle(key)
		f.st.Left = append(f.st.Left, key)
		res, err = call("claim.takeover", api.ClaimTakeoverBody{IdempotencyKey: "rotate:" + f.st.Session.ID + ":" + key,
			ExpectedClaimID: a.ID, ExpectedClaimVersion: a.Version, Reason: rotateReason, Resume: true})
		if err == nil {
			var taken api.ClaimOut
			if err = answers(res, &taken, func() bool { return taken.Claim != "" }); err != nil {
				res = nil // whether it was taken is not known
			}
		}
	}
	switch {
	case err == nil:
		r.Resumed = append(r.Resumed, key)
	case settled(res):
		r.NotResumed = append(r.NotResumed, fmt.Sprintf("%s (%v)", key, err))
	default:
		if f.silent++; f.silent == rotateSilent || f.gone || ctx.Err() != nil {
			return err, errSilent
		}
		return err, nil
	}
	f.silent = 0
	f.settle(key)
	return nil, nil
}

// waiting are the tickets that the sessions before s may still hold.
func (s *sessionState) waiting() []string {
	return slices.Concat(s.Left, s.Unread)
}

// settle drops key from the claims that wait for an answer.
func (f *finishing) settle(key string) {
	is := func(k string) bool { return k == key }
	f.st.Left, f.st.Unread = slices.DeleteFunc(f.st.Left, is), slices.DeleteFunc(f.st.Unread, is)
}

// ended says that key's claim, which waited for an answer, ended meanwhile:
// it lapsed, its session ended, or somebody else took it.
func (f *finishing) ended(r *rotation, key string) {
	why := "its claim ended before it could be resumed: take it again if it is still free"
	if !slices.Contains(f.st.Left, key) {
		why = "a session of this agent held it, and its claim has ended: take it again if you still need it and it is free"
	}
	f.settle(key)
	if !guardRotateSays.Off() {
		r.NotResumed = append(r.NotResumed, key+" ("+why+")")
	}
}

// end ends the sessions before, each with its own token, which any address
// may send, and drops those that have ended.
func (f *finishing) end(ctx context.Context, r *rotation) {
	var live []sessionState
	for _, s := range f.st.Before {
		res, err := f.ask(ctx, &s, nil, func(ctx context.Context, c *client.Client) (*client.Response, error) {
			out, res, err := c.EndSession(ctx, s.Session.ID, api.SessionEndBody{Reason: rotateReason})
			if err == nil && out.Session.ID == "" {
				err = errors.New("what answered is not Baton")
			}
			return res, err
		})
		if res != nil && (err == nil || sessionEnded(res)) {
			r.ended = append(r.ended, s.Session.ID)
			continue
		}
		live = append(live, s)
		r.NotEnded, r.Next = s.Session.ID, f.next
		what, or := "may still be live: ending it got no answer", "to end it"
		if !answerLost(res) {
			what, or = "was not ended", "to try again, or have its human or an admin revoke it"
		}
		r.undid = append(r.undid, fmt.Sprintf("session %s, held before, %s (%v): run %s %s", s.Session.ID, what, err, f.next, or))
	}
	f.st.Before = live
}

// store writes the session with what is left of those before it.
func (f *finishing) store() error {
	if len(f.st.Before) == 0 {
		f.st.Left, f.st.Unread, f.st.RotatedAt = nil, nil, 0
	}
	return f.d.writeSession(f.st)
}

// writeSession writes s as the session d holds, with those before it.
func (d *configDir) writeSession(s *sessionState) error {
	if guardRotateKept.Off() {
		alone := *s
		alone.Before = nil
		s = &alone
	}
	return d.writeJSON(d.sessionFile(), s)
}

// finishable reports whether --rotate, asked for the roles acting at now,
// finishes in s what the last rotation left, and starts no other session.
func (s *sessionState) finishable(acting map[string]string, now time.Time) bool {
	if len(s.Before) == 0 || guardRotateHere.Off() || max(s.Session.ActingRolesCount, len(s.Session.ActingRoles)) != len(acting) {
		return false
	}
	for ws, role := range s.Session.ActingRoles {
		if acting[ws] != role {
			return false
		}
	}
	return s.fresh(now)
}

// fresh reports whether s, which a rotation started, is as good at now as a
// new session.
func (s *sessionState) fresh(now time.Time) bool {
	return now.Sub(time.UnixMilli(s.RotatedAt)) < rotateFresh
}

// finishHere finishes in st, the session that d holds, what the last
// rotation left, and prints what it did; done is false when st can take
// nothing itself (callerRefused), so that another session is to take the rest.
func finishHere(cmd *cobra.Command, g *Globals, d *configDir, st *sessionState, acting map[string]string) (done bool, err error) {
	f := &finishing{g: g, d: d, st: st, next: rotateCommand(g, acting)}
	if f.c, err = f.client(st); err != nil {
		return true, err
	}
	r := f.run(cmd.Context())
	if f.gone && !guardRotateGone.Off() {
		return false, nil
	}
	w, failed := cmd.OutOrStdout(), r.err("session "+st.Session.ID+" goes on")
	if g.JSON {
		if err := printJSON(w, sessionShown{Session: api.SessionDetail{SessionView: st.Session}, Server: st.Server, Credential: st.Credential, ConfigDir: d.path,
			EndedSession: r.endedSession(), Rotation: r}); err != nil {
			return true, err
		}
		return true, failed
	}
	fmt.Fprintf(w, "%sSession %s goes on: %s.\n%s", r.endedText(), st.Session.ID, describeSession(st.Session), r.resumedText())
	return true, failed
}

// endedText and resumedText are what session start says of r.
func (r *rotation) endedText() string {
	var b strings.Builder
	for _, id := range r.ended {
		fmt.Fprintf(&b, "Session %s, held before, ended.\n", id)
	}
	return b.String()
}

func (r *rotation) resumedText() string {
	if r == nil || len(r.Resumed) == 0 {
		return ""
	}
	return fmt.Sprintf("Resumed its claims on %s.\n", strings.Join(r.Resumed, ", "))
}

// releaseHeld makes way for a new session or enrolment in a directory that
// may hold a session, as releaseOne does for each session it holds: those
// that a rotation left first. It returns the id of the session it ended, if
// any, after removing session.json.
func releaseHeld(cmd *cobra.Command, g *Globals, d *configDir, replace bool, reason, notDone string) (ended string, err error) {
	if guardSessionReplace.Off() {
		return "", nil
	}
	held, _, err := d.session()
	if err != nil {
		return "", fmt.Errorf("%w (an admin or its human can revoke a session it held that may still be live); %s", err, notDone)
	}
	if held == nil {
		return "", nil
	}
	for len(held.Before) > 0 && !guardRotateAll.Off() {
		old := &held.Before[0]
		// Whether it still holds these got no answer then, so unless it has
		// ended it is not ended here, where its claims may not be read.
		waits := replace && len(held.waiting()) > 0 && held.fresh(time.Now())
		if _, err = releaseOne(cmd, g, d, old, replace && !waits, reason, notDone); err != nil && waits {
			err = cmp.Or(replaceRefusal(d, old, held.waiting(), notDone), err)
		}
		if err != nil {
			return "", fmt.Errorf("%w. A rotation left that session: %s takes what it still holds, and ends it", err, rotateCommand(g, held.Session.ActingRoles))
		}
		held.Before = held.Before[1:]
		if err := d.writeSession(held); err != nil {
			return "", err
		}
	}
	if ended, err = releaseOne(cmd, g, d, held, replace, reason, notDone); err != nil {
		return "", err
	}
	// Ended now, or before (Baton's 401): the file holds nothing usable.
	if err := d.remove(d.sessionFile()); err != nil {
		return "", err
	}
	return ended, nil
}

// endBefore ends, for baton session end, the sessions that a rotation left
// in st, and forgets each once it has ended. One that is not ended keeps
// the rest as it is, since it may hold a claim that the agent believes is
// st's.
func endBefore(ctx context.Context, g *Globals, d *configDir, st *sessionState, body api.SessionEndBody) error {
	for len(st.Before) > 0 && !guardRotateAll.Off() {
		f := &finishing{g: g, d: d, st: st}
		id := st.Before[0].Session.ID
		c, err := f.client(&st.Before[0])
		if err != nil {
			return err
		}
		cctx, cancel := context.WithTimeout(ctx, rotateWait)
		_, res, err := c.EndSession(cctx, id, body)
		cancel()
		if res == nil || err != nil && !sessionEnded(res) {
			code := ExitFailure
			if res != nil && !res.OK() {
				code = exitCode(res)
			}
			return Exit(code, fmt.Errorf("session %s, held before, was not ended (%w), so session %s was not either: run %s to take its claims first",
				id, err, st.Session.ID, rotateCommand(g, st.Session.ActingRoles)))
		}
		st.Before = st.Before[1:]
		if err := f.store(); err != nil {
			return err
		}
	}
	return nil
}

// all is s and the sessions before it, oldest first, each alone.
func (s *sessionState) all() []sessionState {
	held := *s
	held.Before, held.Left, held.Unread, held.RotatedAt = nil, nil, nil, 0
	return append(slices.Clone(s.Before), held)
}
