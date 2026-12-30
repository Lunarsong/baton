package decision

import (
	"context"
	"errors"
	"fmt"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/workflow"
)

var (
	guardDefaultSystem = guard.Declare("default_system",
		"an applied default is recorded as the raiser's answer, with the recommendation's reason as its words, not as a system answer with none")
	guardEscalateNotDefault = guard.Declare("escalate_not_default",
		"the deadline job applies the default to a request only humans may answer, instead of escalating it")
	guardDeadlineClock = guard.Declare("deadline_clock",
		"the deadline job judges a deadline by the time it read candidates, not the command's server time under the lock")
	guardDeadlineOnce = guard.Declare("deadline_once",
		"the deadline command applies a deadline without re-checking, under the lock, that the decision is still open, due and not escalated")
	guardRatificationStood = guard.Declare("ratification_stood",
		"a non-blocking ratification never stands, so it waits in the Ratify queue for ever")
	guardDeadlineReclassified = guard.Declare("deadline_reclassified",
		"the deadline job reads a reclassified decision's pending ratification as due on every tick, taking the workspace's lock to apply nothing")
	guardDelegatedEscalates = guard.Declare("delegated_escalates",
		"a delegated decision's deadline never applies, so a silent delegate blocks its tickets for ever without escalating")
	guardDefaultReversal = guard.Declare("default_reversal",
		"the deadline job's default supersedes a decision a human ratified after the raise, without the reversal authority")
)

// The deadline job (slice 2b plan, section 4; rulings R46 and R48). It
// follows the session sweep's shape: it reads candidates without the lock,
// then runs one decision.deadline command per due decision, as the system,
// and that command re-checks under the lock that the decision is still
// open, past its deadline and not escalated, so a stale read or a second
// tick changes nothing. A tick with nothing due takes no lock and writes
// nothing.

// candidate is a decision the job read as due: its workspace and key.
type candidate struct {
	ws        int64
	key, kind string
	// own is an agent's record of its own decision (record_own.go).
	own bool
}

// dueCandidates reads, without the lock, the decisions due at now: open or
// delegated, past a deadline whose action is apply_default or escalate,
// and not escalated; or with a non-blocking ratification past its due time, unless
// the decision is marked reclassified: its answer is out of force and
// takes no ratification, so it would be read on every tick for ever, each
// taking the lock to apply nothing (ruling R48).
func dueCandidates(ctx context.Context, q store.Queryer, now int64) ([]candidate, error) {
	reclassified := "AND d.reclassified_to_id IS NULL"
	if guardDeadlineReclassified.Off() {
		reclassified = ""
	}
	waiting := "('open', 'delegated')"
	if guardDelegatedEscalates.Off() {
		waiting = "('open')"
	}
	rows, err := q.QueryContext(ctx, `SELECT d.workspace_id, w.key, d.number, d.kind,
		CASE WHEN d.source IS NOT NULL AND d.raised_by_kind = 'agent' THEN 1 ELSE 0 END FROM decision d JOIN workspace w ON w.id = d.workspace_id
		WHERE (d.state IN `+waiting+` AND d.deadline IS NOT NULL AND d.deadline <= ? AND d.escalated_at IS NULL
			AND d.on_deadline IN ('apply_default', 'escalate'))
		OR (d.ratification = 'pending' AND d.ratification_due IS NOT NULL AND d.ratification_due <= ? `+reclassified+`)
		ORDER BY d.workspace_id, d.number`, now, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []candidate
	for rows.Next() {
		var c candidate
		var wsKey string
		var n, own int64
		if err := rows.Scan(&c.ws, &wsKey, &n, &c.kind, &own); err != nil {
			return nil, err
		}
		c.key, c.own = keyOf(wsKey, n), own == 1
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return stillOpenToAgents(ctx, q, out)
}

// deadlineJob is the job's Run: one command per due decision.
func deadlineJob(d deps.Deps) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		return RunDeadlines(ctx, d.Core, d.Store, d.Clock)
	}
}

// RunDeadlines runs one tick of the deadline job.
func RunDeadlines(ctx context.Context, e *core.Engine, st *store.Store, clk clock.Clock) error {
	list, err := dueCandidates(ctx, st.R, clk.NowMs())
	if err != nil {
		return err
	}
	var errs []error
	for _, c := range list {
		if _, err := e.ExecuteAs(ctx, "decision.deadline", core.System(""), &api.DecisionDeadlineIn{Key: c.key}); err != nil {
			errs = append(errs, fmt.Errorf("applying %s's deadline: %w", c.key, err))
		}
	}
	return errors.Join(errs...)
}

// deadlineTarget is what decision.deadline's phases share.
type deadlineTarget struct {
	at *answerTarget
}

func deadlineHandler() core.Write[api.DecisionDeadlineIn, deadlineTarget, api.DecisionDeadlineOut] {
	return core.Write[api.DecisionDeadlineIn, deadlineTarget, api.DecisionDeadlineOut]{
		Load: func(c *core.Cmd, in *api.DecisionDeadlineIn) (*deadlineTarget, error) {
			at, err := loadAnswerTarget(c, in.Key)
			if err != nil {
				return nil, err
			}
			return &deadlineTarget{at: at}, nil
		},
		Apply: func(c *core.Cmd, in *api.DecisionDeadlineIn, t *deadlineTarget) (*api.DecisionDeadlineOut, error) {
			return deadlineApply(c, t.at)
		},
	}
}

// deadlineApply applies what is due, re-checked under the lock at the
// command's own time: a ratification that stands; else a default where
// the effective authority lets agents answer (a system answer with no
// words), or an escalation to the role's humans and the admins. It never
// refuses: a decision no longer due answers applied none.
func deadlineApply(c *core.Cmd, t *answerTarget) (*api.DecisionDeadlineOut, error) {
	d := t.d
	now := c.Now
	if guardDeadlineClock.Off() {
		now = c.Engine().Clock().NowMs() - 60_000
	}
	out := &api.DecisionDeadlineOut{Decision: d.Key(), Applied: "none"}
	// A non-blocking ratification stands, not ratified (appendix A6).
	if d.Ratification == api.RatificationPending && d.RatificationDue > 0 && d.RatificationDue <= now && !guardRatificationStood.Off() &&
		d.ReclassifiedToID == "" && (!d.own() || openToAgents(&t.sp.Config, d.Kind)) {
		version := d.Version + 1
		seq, err := c.Emit(core.EventIn{Type: EventStood, ObjectType: ObjectType, ObjectID: d.ID, VersionAfter: version,
			Payload: stoodPayload{Key: d.Key(), Answer: d.EffectiveAnswerID, Due: d.RatificationDue}, Audience: raiserOf(d)})
		if err != nil {
			return nil, err
		}
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET ratification = 'stood', version = ?, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ? AND version = ? AND ratification = 'pending'`, version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
		if err := oneRow(res, err, d.Key()); err != nil {
			return nil, err
		}
		out.Applied, out.EventSeq = "stood", seq
		return out, nil
	}
	// A delegated decision keeps its deadline: past it, the delegate has not
	// answered, and it escalates, never taking the default a human chose
	// to delegate instead of (review r-8).
	delegated := d.State == api.DecisionDelegated && !guardDelegatedEscalates.Off()
	due := (d.State == api.DecisionOpen || delegated) && d.Deadline > 0 && d.Deadline <= now && d.EscalatedAt == 0 &&
		(d.OnDeadline == api.OnDeadlineApplyDefault || d.OnDeadline == api.OnDeadlineEscalate)
	if !due && !guardDeadlineOnce.Off() {
		return out, nil
	}
	if d.State != api.DecisionOpen && d.State != api.DecisionDefaulted && !delegated {
		return out, nil
	}
	// A default applies only where agents may answer, the kind allows it,
	// the addressee is not the raiser, and the deadline is past
	// the kind's min_deadline (appendix A6); otherwise the request
	// escalates.
	k := t.j.auth.Kind
	apply := d.State == api.DecisionOpen && d.OnDeadline == api.OnDeadlineApplyDefault && canDefault(t.j.auth, d.to(), d.RaisedBy, t.j.mems) &&
		d.Deadline >= d.CreatedAt+k.MinDeadline*1000 && d.option(d.DefaultOption) != nil
	if guardEscalateNotDefault.Off() && d.OnDeadline != "" && d.option(d.DefaultOption) != nil {
		apply = true
	}
	// A default superseding a decision another answer superseded first
	// cannot apply: it escalates.
	if apply && t.sup != nil && (t.sup.SupersededByID != "" || (t.sup.ReclassifiedToID != "" && t.sup.ReclassifiedToID != d.ID) ||
		t.sup.EffectiveAnswerID != t.supAnswer) {
		apply = false
	}
	// Nor can one superseding a decision that has become human-backed since
	// the raise (a human ratified it): only a later reversal supersedes a
	// human-backed answer, and the reversal authority is checked again at
	// every answer, the system's default included (appendix A6). A ratify
	// leaves the effective answer as it was, so the check above misses it.
	reversal := false
	if apply && t.sup != nil && d.Kind != workflow.ReversalKind && !guardDefaultReversal.Off() {
		supEff, err := answerByID(c.Ctx, c.Q, c.WS, t.sup.EffectiveAnswerID)
		if err != nil {
			return nil, err
		}
		if humanBacked(t.sup, supEff) {
			apply, reversal = false, true
		}
	}
	if apply {
		a := &answer{ID: clock.NewID(AnswerIDPrefix), DecisionID: d.ID, Kind: api.AnswerDefault, Option: d.DefaultOption,
			Evidence: []api.EvidenceRef{}, ConfigVersion: t.sp.ConfigVersion, Addressee: d.Addressee, By: c.Actor.ID,
			ByKind: c.Actor.Kind, Credential: c.Actor.Cred, At: c.Now}
		if guardDefaultSystem.Off() && d.Rec != nil {
			a.By, a.ByKind, a.Text = d.RaisedBy, d.RaisedByKind, d.Rec.Reason
		}
		s, err := settle(c, t, a, settleOpts{event: EventDefaulted, deadline: d.Deadline, appliedAt: c.Now})
		if err != nil {
			return nil, err
		}
		out.Applied, out.EventSeq = "defaulted", s.seq
		return out, nil
	}
	if d.State != api.DecisionOpen && !delegated {
		return out, nil
	}
	why := "on_deadline is escalate"
	switch {
	case delegated:
		why = fmt.Sprintf("delegated to %s, which has not answered by the deadline", d.DelegatedTo)
	case reversal:
		why = fmt.Sprintf("no default applies: it supersedes %s, which a human has backed since, so only a reversal may supersede it", t.sup.Key())
	case d.OnDeadline == api.OnDeadlineApplyDefault:
		why = "no default applies: only humans may answer it, or its kind applies none"
	}
	version := d.Version + 1
	tickets, err := ticketIDsOf(t)
	if err != nil {
		return nil, err
	}
	seq, err := emit(c, d, EventEscalated, version, tickets, escalatedPayload{Key: d.Key(), Deadline: d.Deadline, AppliedAt: c.Now,
		Sent: d.OnDeadline, Why: why})
	if err != nil {
		return nil, err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET escalated_at = ?, version = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`, c.Now, version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
	if err := oneRow(res, err, d.Key()); err != nil {
		return nil, err
	}
	out.Applied, out.EventSeq = "escalated", seq
	return out, nil
}

// ticketIDsOf lists the tickets a decision's open waits block.
func ticketIDsOf(t *answerTarget) ([]string, error) {
	var out []string
	for _, w := range t.opens {
		out = append(out, w.TicketID)
	}
	return out, nil
}
