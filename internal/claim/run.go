package claim

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var (
	guardIdleProgress = guard.Declare("idle_progress",
		"a renewal ignores the idle limit, so a holder that reports no progress renews for ever (A4)")
	guardIdleNoChange = guard.Declare("idle_no_change",
		"a renewal ignores the 8-hour limit, and a stop at it does not bar the agent's next run, so progress notes alone keep an agent on a ticket (A4)")
	guardRunContinues = guard.Declare("run_continues",
		"every claim starts a new run, so re-claiming or taking over resets both idle clocks (A4)")
)

// The stops a renewal records on a claim at an idle limit (A4).
const (
	StopNoProgress = "no_progress" // the idle limit, with no progress
	StopNoChange   = "no_change"   // 8 hours with no substantive change
)

// run is the run a new claim belongs to (A4, Runs): when it started and
// was last active, and the limit that refuses the claim, "" when none.
type run struct {
	started, active int64
	idle            string
}

// runOf is the run of a new claim by the caller on a ticket. A person's
// claim starts a new run and is never idle. An agent's continues the run
// of the ticket's previous claim when that claim was the same agent's,
// ended no more than run_gap ago (a live claim being taken over ends now,
// a dead one at its death) and
// nobody else changed the ticket since; else it starts now. The claim is
// refused when the run it continues is past a limit, or while the agent's
// last stop on the ticket at the 8-hour limit has had no one else's change
// since.
func runOf(c *core.Cmd, ticketID string, tm workflow.Timings) (run, error) {
	r := run{started: c.Now, active: c.Now}
	if c.Actor.Kind == core.KindHuman {
		return r, nil
	}
	if barred, err := stillStopped(c, ticketID); err != nil || barred {
		r.idle = StopNoChange
		return r, err
	}
	prev, err := rowsWhere(c.Ctx, c.Q, `c.workspace_id = ? AND c.ticket_id = ? ORDER BY c.taken_at DESC, c.id DESC LIMIT 1`, c.WS, ticketID)
	if err != nil || len(prev) == 0 || guardRunContinues.Off() {
		return r, err
	}
	p := &prev[0]
	if p.ActorID != c.Actor.ID || p.Human {
		return r, nil
	}
	ended := c.Now
	switch {
	case p.State != StateActive:
		ended = p.EndedAt.Int64
	case !p.live(c.Now):
		_, ended = deathOf(p, c.Now)
	}
	if c.Now-ended > int64(tm.RunGapS)*1000 {
		return r, nil
	}
	changes, err := ticket.SubstantiveChanges(c.Ctx, c.Q, c.WS, ticketID, p.runStart())
	if err != nil {
		return r, err
	}
	for _, ch := range changes {
		if ch.At > ended && ch.By != c.Actor.ID {
			return r, nil
		}
	}
	r.started, r.active = p.runStart(), p.runActive()
	r.idle = idleStop(c.Now, r.started, r.active, changes, c.Actor.ID, tm)
	return r, nil
}

// stillStopped says whether the caller's newest stop on a ticket at the
// 8-hour limit still bars it from a new run: nobody else has changed the
// ticket since, however long ago it was.
func stillStopped(c *core.Cmd, ticketID string) (bool, error) {
	if guardIdleNoChange.Off() {
		return false, nil
	}
	var at int64
	if err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MAX(idle_stopped_at), 0) FROM claim WHERE workspace_id = ? AND ticket_id = ?
		AND actor_id = ? AND idle_stop = ?`, c.WS, ticketID, c.Actor.ID, StopNoChange).Scan(&at); err != nil || at == 0 {
		return false, err
	}
	changes, err := ticket.SubstantiveChanges(c.Ctx, c.Q, c.WS, ticketID, at)
	if err != nil {
		return false, err
	}
	for _, ch := range changes {
		if ch.By != c.Actor.ID {
			return false, nil
		}
	}
	return true, nil
}

// idleStop judges a run at now (A4, Idle rules): no_change once 8 hours
// passed since the later of its start and the ticket's last substantive
// change in it; no_progress once the idle limit passed since the later of
// its start, its last activity and the holder's own changes in it; "" while
// it may renew. changes are the ticket's since the run started.
func idleStop(now, started, active int64, changes []ticket.Change, actor string, tm workflow.Timings) string {
	last, mine := started, max(started, active)
	for _, ch := range changes {
		last = max(last, ch.At)
		if ch.By == actor {
			mine = max(mine, ch.At)
		}
	}
	switch {
	case !guardIdleNoChange.Off() && now-last >= workflow.NoChangeLimitS*1000:
		return StopNoChange
	case !guardIdleProgress.Off() && now-mine >= int64(tm.IdleLimitS)*1000:
		return StopNoProgress
	}
	return ""
}

// renewalClock judges a renewal of r (A4, Idle rules). Its run's last
// activity moves to the latest of what it was, this renewal's progress
// (now, or its quiet_until) and the holder's own changes in the run; a
// person's claim is never idle; a claim that stopped renews no more; else
// idleStop judges the run. It returns the new run_active_at and the stop,
// "" when the claim renews.
func renewalClock(c *core.Cmd, ws int64, r *row, p *api.ClaimProgressIn) (int64, string, error) {
	active := r.runActive()
	if p != nil {
		active = max(active, c.Now, p.QuietUntil)
	}
	if r.Human {
		return active, "", nil
	}
	if r.IdleStop.Valid {
		return active, r.IdleStop.String, nil
	}
	cfg, err := config(c, ws)
	if err != nil {
		return 0, "", err
	}
	changes, err := ticket.SubstantiveChanges(c.Ctx, c.Q, ws, r.TicketID, r.runStart())
	if err != nil {
		return 0, "", err
	}
	for _, ch := range changes {
		if ch.By == r.ActorID {
			active = max(active, ch.At)
		}
	}
	return active, idleStop(c.Now, r.runStart(), active, changes, r.ActorID, cfg.TimingSet()), nil
}

// idleProblem is the 409 of a claim or takeover refused by an idle limit.
func idleProblem(key, stop string, tm workflow.Timings) *problem.Problem {
	if stop == StopNoChange {
		return problem.New(problem.CodeIdle, fmt.Sprintf("Your run on %s stopped after 8 hours with no substantive change on it; "+
			"you claim it again once someone else changes it.", key), "")
	}
	return problem.New(problem.CodeIdle, fmt.Sprintf("Your run on %s stopped after %d minutes with no progress; "+
		"you claim it again once %d minutes have passed since, or another agent may.", key, tm.IdleLimitS/60, tm.RunGapS/60), "")
}
