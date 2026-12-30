package claim

import (
	"fmt"
	"strconv"
	"time"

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
		"a renewal ignores the 8-hour limit, so progress notes alone keep an agent on a ticket (A4)")
	guardRunContinues = guard.Declare("run_continues",
		"every claim starts a new run, so re-claiming or taking over resets both idle clocks (A4)")
	guardRunAgain = guard.Declare("run_again",
		"an agent that let go of a ticket after its renewals stopped is refused it until run_gap has passed (BAT-311)")
	guardRunTwice = guard.Declare("run_twice",
		"an agent whose runs on a ticket end at an idle limit one after another, with nothing changed on it, takes it back at once each time, so a loop holds it for ever (BAT-311)")
)

// The stops a renewal records on a claim at an idle limit (A4).
const (
	StopNoProgress = "no_progress" // the idle limit, with no progress
	StopNoChange   = "no_change"   // 8 hours with no substantive change
)

// run is the run a new claim belongs to (A4, Runs): when it started and
// was last active, and the limit that refuses the claim, "" when none, with
// what its refusal says: whether a claim of the run still lives, and when
// the caller may claim again with nothing done.
type run struct {
	started, active int64
	idle            string
	live            bool
	until           int64
}

// runOf is the run of a new claim by the caller on a ticket. A person's
// claim starts a new run and is never idle. An agent's continues the run
// of the ticket's previous claim when that claim was the same agent's,
// ended no more than run_gap ago (a live claim being taken over ends now,
// a dead one at its death) and
// nobody else changed the ticket since; else it starts now. When the run it
// would continue is past a limit, the claim is refused while a claim of
// that run lives, and starts a new run once the agent has let go of the
// ticket, however its claim ended (BAT-311); but not twice running: a run
// that itself followed another of the agent's within run_gap, and in which
// nobody, the agent included, changed the ticket, refuses the claim until
// run_gap has passed since it ended. So a program that only renews and
// claims holds a ticket for two runs at most before it stands free.
func runOf(c *core.Cmd, ticketID string, tm workflow.Timings) (run, error) {
	r := run{started: c.Now, active: c.Now}
	if c.Actor.Kind == core.KindHuman {
		return r, nil
	}
	prev, err := rowsWhere(c.Ctx, c.Q, `c.workspace_id = ? AND c.ticket_id = ? ORDER BY c.taken_at DESC, c.id DESC LIMIT 1`, c.WS, ticketID)
	if err != nil || len(prev) == 0 || guardRunContinues.Off() {
		return r, err
	}
	p := &prev[0]
	if p.ActorID != c.Actor.ID || p.Human {
		return r, nil
	}
	ended, live := c.Now, false
	switch {
	case p.State != StateActive:
		ended = p.EndedAt.Int64
	case !p.live(c.Now):
		_, ended = deathOf(p, c.Now)
	default:
		live = true
	}
	gap := int64(tm.RunGapS) * 1000
	if c.Now-ended > gap {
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
	idle := idleStop(c.Now, p.runStart(), p.runActive(), changes, c.Actor.ID, tm)
	if idle != "" && !live && !guardRunAgain.Off() {
		again := len(changes) == 0
		if again {
			if again, err = followed(c, ticketID, p.runStart(), gap); err != nil {
				return r, err
			}
		}
		if !again {
			return r, nil
		}
	}
	r = run{started: p.runStart(), active: p.runActive(), idle: idle, live: live, until: ended + gap}
	if live {
		r.until = p.ExpiresAt
	}
	return r, nil
}

// followed says whether the caller's run on a ticket that started at
// started followed another of its runs there that ended no more than gap
// before.
func followed(c *core.Cmd, ticketID string, started, gap int64) (bool, error) {
	if guardRunTwice.Off() {
		return false, nil
	}
	var n int
	err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM claim WHERE workspace_id = ? AND ticket_id = ? AND actor_id = ?
		AND COALESCE(run_started_at, taken_at) < ? AND ended_at >= ?`, c.WS, ticketID, c.Actor.ID, started, started-gap).Scan(&n)
	return n > 0, err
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

// idleProblem is the 409 of a claim or takeover on ticket key refused by an
// idle limit: when the caller may claim it with nothing done, and what it
// can do itself to claim it sooner.
func idleProblem(key string, r run) *problem.Problem {
	// The minute after it, so a claim sent then is not a moment early.
	at := time.UnixMilli(r.until+59_999).UTC().Format("15:04") + " UTC"
	limit := "with no progress"
	if r.idle == StopNoChange {
		limit = "after 8 hours with no substantive change on it"
	}
	if r.live {
		return problem.New(problem.CodeIdle, fmt.Sprintf("Your claim on %s stopped renewing %s, and lasts until %s.", key, limit, at),
			"Hand it off or release it from the session that holds it, or let it end; then claim the ticket again.")
	}
	return problem.New(problem.CodeIdle, fmt.Sprintf("Your last two runs on %s each ended at an idle limit, the last %s, and nothing changed on it in between, "+
		"so it stands free for others until %s; you may claim it again then.", key, limit, at),
		fmt.Sprintf("To claim it before then, add what you did or found as an evidence entry, your words in body, then claim it again: baton call entry.append key=%s --body '%s'", key,
			api.QuotedJSON(map[string]any{"type": api.EntryEvidence, "body": "",
				"fields": map[string]any{"evidence_key": "found"}, "idempotency_key": key + ":evidence:" + strconv.FormatInt(r.until, 10)})))
}
