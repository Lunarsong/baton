package claim

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var (
	guardParkWait = guard.Declare("park_wait",
		"claim.release parks a ticket with no open wait, so nothing unblocks it")
	guardReleaseHandoff = guard.Declare("release_handoff",
		"claim.release leaves an active state with no hand-off under the claim")
	guardHandoffRelease = guard.Declare("handoff_release",
		"handoff.write's release and park are accepted and the writer's claim kept")
	guardTakeoverAuthority = guard.Declare("takeover_authority",
		"claim.takeover lets any agent take any claim, a person's among them, before the claim read is checked")
	guardTakeoverHealth = guard.Declare("takeover_health",
		"claim.takeover lets an agent take a healthy holder's claim without force")
	guardTakeoverPersonForced = guard.Declare("takeover_person_forced",
		"a person's takeover of a holder that still renews is not recorded as forced")
)

// The claim events that end a claim by another command (appendix A4, E2).
const (
	EventReleased  = "claim.released"
	EventTakenOver = "claim.taken_over"
	EventBroken    = "claim.broken"
)

// health is a holder's health in claim_held and not_holder (A4): times and
// flags, never the progress note, which the snapshot carries (R200 CM3-G6).
type health struct {
	RenewedAt  int64 `json:"last_renewed_at"`
	ProgressAt int64 `json:"last_progress_at,omitempty"`
	Missed     bool  `json:"missed_renewals,omitempty"`
	Idle       bool  `json:"idle,omitempty"`
	ExpiresAt  int64 `json:"expires_at"`
}

// healthOf judges r at now. A holder has missed two renewals once two
// thirds of its lease passed since the last; an agent's is idle once it
// stopped at an idle limit, or half the idle limit passed since its run's
// last activity (A4's clock, which progress, the holder's own changes and
// quiet_until move).
func healthOf(r *row, now int64, tm workflow.Timings) health {
	h := health{RenewedAt: r.RenewedAt, ExpiresAt: r.ExpiresAt, ProgressAt: r.ProgressAt.Int64}
	h.Missed = now >= r.RenewedAt+2*r.TTLS*1000/3
	h.Idle = !r.Human && (r.IdleStop.Valid || now-r.runActive() >= int64(tm.IdleLimitS)*1000/2)
	return h
}

func (h health) unhealthy() bool { return h.Missed || h.Idle }

// liveOf is the first live claim among rows, nil when none is.
func liveOf(rows []row, now int64) *row {
	for i := range rows {
		if rows[i].live(now) {
			return &rows[i]
		}
	}
	return nil
}

// endClaim ends r, still active at the version read, in state with its
// reason. ok is false when another command ended or changed it first.
func endClaim(c *core.Cmd, r *row, state, reason string) (ok bool, err error) {
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE claim SET state = ?, ended_at = ?, ended_by = ?, end_reason = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND state = 'active' AND version = ?`,
		state, c.Now, c.Actor.ID, reason, c.Now, c.Actor.ID, c.WS, r.ID, r.Version)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// claimChanged is the 409 of a claim read that no longer stands: the
// current claim, or none.
func claimChanged(key string, cur *row, now int64) *problem.Problem {
	if cur == nil {
		return problem.New(problem.CodeClaimChanged, key+" has no live claim now.", "Read the ticket again; claim it if it is free.")
	}
	p := problem.New(problem.CodeClaimChanged, fmt.Sprintf("%s's claim is now %s at version %d.", key, cur.ID, cur.Version), "")
	return p.With("claim", map[string]any{"handle": cur.Handle, "claim": cur.ID, "version": cur.Version,
		"last_progress_at": cur.ProgressAt.Int64, "progress_note": cur.ProgressNote.String, "expires_in_s": (cur.ExpiresAt - now) / 1000})
}

// releaseTarget is what claim.release reads under the lock.
type releaseTarget struct {
	ref      *ticket.Ref
	cfg      *workflow.Config
	mine     *row // the caller's session's live claim
	live     *row // the ticket's live claim, whoever holds it
	handoff  bool // a hand-off under mine
	openWait int
}

// releaseHandler is claim.release: it ends the caller's live claim (A4): from an active state a
// hand-off under the claim comes first; park needs an open wait, and the
// ticket keeps its state until its last wait closes. handoff.write's
// release and park call it after their move.
func releaseHandler() core.Write[api.ClaimReleaseIn, releaseTarget, api.ClaimOut] {
	return core.Write[api.ClaimReleaseIn, releaseTarget, api.ClaimOut]{
		Load: func(c *core.Cmd, in *api.ClaimReleaseIn) (*releaseTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ticket.ObjectType, ref.ID, ref.Key)
			return loadRelease(c, ref, in.Body.Park)
		},
		Rules: func(c *core.Cmd, in *api.ClaimReleaseIn, t *releaseTarget, v *core.Violations) {
			checkRelease(c, t, in.Body.Park, v)
		},
		Apply: func(c *core.Cmd, in *api.ClaimReleaseIn, t *releaseTarget) (*api.ClaimOut, error) {
			return release(c, t, in.Body.Park)
		},
	}
}

// ReleasePart is handoff.write's release and park (A4), a part of that
// command: it reads the caller's claim as the command loads, refuses as
// claim.release does, with the hand-off the command writes as the one under
// the claim, and ends the claim after the command's move, unless that move
// closed the ticket and so ended it (EndOnClose).
func ReleasePart(c *core.Cmd, ref *ticket.Ref, park bool) (*core.Part, error) {
	h := core.Write[api.ClaimReleaseIn, releaseTarget, api.ClaimOut]{
		Load: func(c *core.Cmd, in *api.ClaimReleaseIn) (*releaseTarget, error) {
			t, err := loadRelease(c, ref, park)
			if err != nil {
				return nil, err
			}
			t.handoff = true
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.ClaimReleaseIn, t *releaseTarget, v *core.Violations) {
			checkRelease(c, t, park, v)
		},
		Apply: func(c *core.Cmd, in *api.ClaimReleaseIn, t *releaseTarget) (*api.ClaimOut, error) {
			if guardHandoffRelease.Off() {
				return nil, nil
			}
			now, err := ticket.LoadRef(c, ref.Key)
			if err != nil {
				return nil, err
			}
			if now.Category == workflow.CategoryDone || now.Category == workflow.CategoryClosed {
				return nil, nil
			}
			return release(c, t, park)
		},
	}
	return core.LoadPart(c, h, &api.ClaimReleaseIn{Key: ref.Key, Body: api.ClaimReleaseBody{Park: park}})
}

func loadRelease(c *core.Cmd, ref *ticket.Ref, park bool) (*releaseTarget, error) {
	t := &releaseTarget{ref: ref}
	var err error
	if t.cfg, err = config(c, c.WS); err != nil {
		return nil, err
	}
	cur, err := active(c.Ctx, c.Q, c.WS, ref.ID)
	if err != nil {
		return nil, err
	}
	if t.live = liveOf(cur, c.Now); t.live != nil && (t.live.SessionID == c.Actor.SessionID || guardHolderCheck.Off()) {
		t.mine = t.live
	}
	if t.mine != nil && ref.Category == workflow.CategoryActive {
		var n int
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'handoff'
			AND author_session_id = ? AND created_at >= ?`, c.WS, ref.ID, t.mine.SessionID, t.mine.TakenAt).Scan(&n); err != nil {
			return nil, err
		}
		t.handoff = n > 0
	}
	if park {
		if err := c.Q.QueryRowContext(c.Ctx, `SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND ticket_id = ? AND state = 'open'`,
			c.WS, ref.ID).Scan(&t.openWait); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func checkRelease(c *core.Cmd, t *releaseTarget, park bool, v *core.Violations) {
	if t.mine == nil {
		p := problem.New(problem.CodeNotHolder, fmt.Sprintf("Your session holds no live claim on %s.", t.ref.Key), "")
		if t.live != nil {
			p = p.With("holder_health", healthOf(t.live, c.Now, t.cfg.TimingSet()))
		}
		v.Add(p)
		return
	}
	if t.ref.Category == workflow.CategoryActive && !t.handoff && !guardReleaseHandoff.Off() {
		p := problem.New(problem.CodeHandoffRequired, fmt.Sprintf("%s is in %s, an active state, and no hand-off was written under this claim.",
			t.ref.Key, t.ref.StateLabel()), "Write a hand-off that ends the claim, as the fix_call does (handoff.write with release, or park).")
		p.Field = "handoff"
		p.FixCall = handoffFix(t.ref.Key, t.ref.StateEnteredSeq, park)
		v.Add(p)
	}
	if park && t.openWait == 0 && !guardParkWait.Off() {
		p := problem.New(problem.CodeParkNeedsWait, fmt.Sprintf("%s has no open wait to park on.", t.ref.Key), "")
		p.Field = "park"
		v.Add(p)
	}
}

// releasedPayload is claim.released's payload. MovedTo is the state a
// person's move took the ticket to, ending the claim (EndOnMove).
type releasedPayload struct {
	Claim   string `json:"claim"`
	Ticket  string `json:"ticket"`
	Session string `json:"session"`
	Parked  bool   `json:"parked,omitempty"`
	Closed  bool   `json:"ticket_closed,omitempty"`
	MovedTo string `json:"moved_to,omitempty"`
}

func release(c *core.Cmd, t *releaseTarget, park bool) (*api.ClaimOut, error) {
	reason := StateReleased
	if park {
		reason = "parked"
	}
	// The move back is made under the claim, as its holder's: a move ends
	// only others' claims (EndOnMove).
	back, backVersion, err := releaseMovesBack(c, t, park)
	if err != nil {
		return nil, err
	}
	ok, err := endClaim(c, t.mine, StateReleased, reason)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, problem.New(problem.CodeNotHolder, t.ref.Key+"'s claim ended before it was released.", "")
	}
	seq, err := c.Emit(core.EventIn{Type: EventReleased, ObjectType: ObjectType, ObjectID: t.mine.ID, VersionAfter: t.mine.Version + 1,
		TicketIDs: []string{t.ref.ID}, Payload: releasedPayload{Claim: t.mine.ID, Ticket: t.ref.Key, Session: t.mine.SessionID, Parked: park}})
	if err != nil {
		return nil, err
	}
	out := &api.ClaimOut{Claim: t.mine.ID, Version: t.mine.Version + 1, EventSeq: seq, Ticket: t.ref.Version}
	if back != "" {
		out.Ticket, out.MovedTo = backVersion, back
	}
	return out, nil
}

// takeoverTarget is what claim.takeover reads under the lock.
type takeoverTarget struct {
	ref    *ticket.Ref
	cfg    *workflow.Config
	cur    []row
	live   *row
	resume bool // the holder's own actor and connection resume it
	forced bool // a healthy holder's claim is taken: by an agent with force, or by a person
	run    run  // the new claim's run
}

// takeoverHandler is claim.takeover (A4). With no live claim it is a plain
// claim, naming the dead claim it ended in previous. Otherwise it is
// checked in A4's order: authority, so a refusal reveals nothing of the
// claim; then the claim read; then the holder's health, which binds every
// agent session but a resume on the holder's connection, unless forced.
// Either way a new claim on a ticket with no assignee assigns its claimer,
// as claim.take's does (assignClaimer).
func takeoverHandler() core.Write[api.ClaimTakeoverIn, takeoverTarget, api.ClaimOut] {
	return core.Write[api.ClaimTakeoverIn, takeoverTarget, api.ClaimOut]{
		Load: func(c *core.Cmd, in *api.ClaimTakeoverIn) (*takeoverTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ticket.ObjectType, ref.ID, ref.Key)
			t := &takeoverTarget{ref: ref}
			if t.cfg, err = config(c, c.WS); err != nil {
				return nil, err
			}
			if t.cur, err = active(c.Ctx, c.Q, c.WS, ref.ID); err != nil {
				return nil, err
			}
			t.live = liveOf(t.cur, c.Now)
			if t.live != nil {
				t.resume = in.Body.Resume && t.live.ActorID == c.Actor.ID && t.live.ConnectionID.Valid &&
					t.live.ConnectionID.String == c.Actor.ConnectionID
			}
			if t.live == nil || t.live.SessionID != c.Actor.SessionID {
				if t.run, err = runOf(c, ref.ID, t.cfg.TimingSet()); err == nil && t.live == nil {
					t.run, err = afterLapse(c, t.cfg, ref, t.run)
				}
			}
			return t, err
		},
		Rules: func(c *core.Cmd, in *api.ClaimTakeoverIn, t *takeoverTarget, v *core.Violations) {
			if t.ref.Category == workflow.CategoryDone || t.ref.Category == workflow.CategoryClosed {
				v.Add(problem.New(problem.CodeTicketClosed, fmt.Sprintf("%s is %s, so it cannot be claimed.", t.ref.Key, t.ref.StateLabel()), ""))
				return
			}
			live := t.live
			if live == nil {
				if t.run.idle != "" {
					v.Add(idleProblem(t.ref.Key, t.run.idle, t.cfg.TimingSet()))
				}
				return
			}
			agent := c.Actor.Kind != core.KindHuman
			if agent && !guardTakeoverAuthority.Off() {
				if live.Human {
					who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession,
						Access: []string{"admin", "member"}})
					v.Add(c.Refuse(problem.HumanOnly(fmt.Sprintf("%s is claimed by a person; only a person takes it over.", t.ref.Key), who)))
					return
				}
				roles := t.cfg.ClaimTakeoverRoles()
				if live.ActorID != c.Actor.ID && !contains(roles, c.Actor.Roles[c.WS]) {
					who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Roles: roles})
					v.Add(c.Refuse(problem.RoleNotHeld(fmt.Sprintf("Taking over another agent's claim on %s needs a role granted claim.takeover.",
						t.ref.Key), who)))
					return
				}
			}
			if in.Body.ExpectedClaimID != live.ID || in.Body.ExpectedClaimVersion != live.Version {
				v.Add(claimChanged(t.ref.Key, live, c.Now))
				return
			}
			if agent && !t.resume && live.SessionID != c.Actor.SessionID {
				h := healthOf(live, c.Now, t.cfg.TimingSet())
				switch {
				case h.unhealthy():
				case in.Body.Force:
					t.forced = true
				case !guardTakeoverHealth.Off():
					v.Add(claimHeld(t.ref.Key, live, c.Now, t.cfg))
				}
			}
			// A person takes over at once; from a holder that still renews
			// the takeover is forced, recorded as an agent's is (R226, B2-G5).
			if !agent && live.SessionID != c.Actor.SessionID && !guardTakeoverPersonForced.Off() {
				t.forced = !healthOf(live, c.Now, t.cfg.TimingSet()).unhealthy()
			}
			if v.Len() == 0 && live.SessionID != c.Actor.SessionID && t.run.idle != "" {
				v.Add(idleProblem(t.ref.Key, t.run.idle, t.cfg.TimingSet()))
			}
		},
		Apply: func(c *core.Cmd, in *api.ClaimTakeoverIn, t *takeoverTarget) (*api.ClaimOut, error) {
			if t.live != nil && t.live.SessionID == c.Actor.SessionID {
				return &api.ClaimOut{Claim: t.live.ID, Version: t.live.Version, ExpiresAt: t.live.ExpiresAt, Ticket: t.ref.Version,
					Unchanged: true}, nil
			}
			out, err := takeOver(c, in, t)
			if err == nil {
				err = assignClaimer(c, t.ref, t.cfg, out)
			}
			return out, err
		},
	}
}

// takeOver starts claim.takeover's new claim: a plain claim when no claim
// is live, otherwise the live one ended as taken over.
func takeOver(c *core.Cmd, in *api.ClaimTakeoverIn, t *takeoverTarget) (*api.ClaimOut, error) {
	if t.live == nil {
		return plainClaim(c, t.ref, t.cfg, t.cur, int64(in.Body.TTLS), t.run)
	}
	ok, err := endClaim(c, t.live, StateTakenOver, "taken_over")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, claimChanged(t.ref.Key, nil, c.Now)
	}
	r := newClaim(c, t.ref.ID, t.cfg, int64(in.Body.TTLS), t.run)
	r.Forced, r.Resumed = t.forced, t.resume
	if ok, err = insert(c, r, t.live.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, problem.New(problem.CodeClaimHeld, t.ref.Key+" was claimed by another session first.", "")
	}
	if err := checkWIP(c, t.cfg, r); err != nil {
		return nil, err
	}
	if err := checkArcs(c, t.ref); err != nil {
		return nil, err
	}
	seq, err := c.Emit(core.EventIn{Type: EventTakenOver, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: 1,
		TicketIDs: []string{t.ref.ID}, Payload: takenOverPayload{Claim: r.ID, Previous: t.live.ID, Ticket: t.ref.Key,
			From: sideOf(t.live), To: sideOf(r), Reason: in.Body.Reason, Forced: r.Forced, Resumed: r.Resumed,
			ExpiresAt: r.ExpiresAt}})
	if err != nil {
		return nil, err
	}
	return &api.ClaimOut{Claim: r.ID, Version: 1, ExpiresAt: r.ExpiresAt, EventSeq: seq, Ticket: t.ref.Version,
		Previous: t.live.ID}, nil
}

// holderIdentity names one side of a takeover.
type holderIdentity struct {
	Session    string `json:"session"`
	Actor      string `json:"actor"`
	Connection string `json:"connection,omitempty"`
	Role       string `json:"acting_role,omitempty"`
	Human      bool   `json:"human,omitempty"`
}

func sideOf(r *row) holderIdentity {
	return holderIdentity{Session: r.SessionID, Actor: r.ActorID, Connection: r.ConnectionID.String, Role: r.Role, Human: r.Human}
}

// takenOverPayload is claim.taken_over's payload, naming both identities.
type takenOverPayload struct {
	Claim     string         `json:"claim"`
	Previous  string         `json:"previous"`
	Ticket    string         `json:"ticket"`
	From      holderIdentity `json:"from"`
	To        holderIdentity `json:"to"`
	Reason    string         `json:"reason"`
	Forced    bool           `json:"forced,omitempty"`
	Resumed   bool           `json:"resumed,omitempty"`
	ExpiresAt int64          `json:"expires_at"`
}

// plainClaim is a takeover that found no live claim: the dead claims are
// ended as claim.take ends them, and the new claim names the last in
// previous. It belongs to rn.
func plainClaim(c *core.Cmd, ref *ticket.Ref, cfg *workflow.Config, cur []row, ttlS int64, rn run) (*api.ClaimOut, error) {
	var previous string
	for i := range cur {
		if err := endDead(c, ref, &cur[i]); err != nil {
			return nil, err
		}
		previous = cur[i].ID
	}
	r := newClaim(c, ref.ID, cfg, ttlS, rn)
	ok, err := insert(c, r, previous)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, problem.New(problem.CodeClaimHeld, ref.Key+" was claimed by another session first.", "")
	}
	if err := checkWIP(c, cfg, r); err != nil {
		return nil, err
	}
	if err := checkArcs(c, ref); err != nil {
		return nil, err
	}
	seq, err := c.Emit(core.EventIn{Type: EventTaken, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: 1,
		TicketIDs: []string{ref.ID}, Payload: takenPayload{Claim: r.ID, Ticket: ref.Key, Session: r.SessionID,
			Role: r.Role, Human: r.Human, TTLS: r.TTLS, ExpiresAt: r.ExpiresAt}})
	if err != nil {
		return nil, err
	}
	return &api.ClaimOut{Claim: r.ID, Version: 1, ExpiresAt: r.ExpiresAt, EventSeq: seq, Ticket: ref.Version, Previous: previous}, nil
}

// breakTarget is what claim.break reads under the lock.
type breakTarget struct {
	ref  *ticket.Ref
	live *row
	wait *wait.Planned
}

// breakHandler is claim.break: a person ends another session's claim
// without taking it, with a reason, and may add a wait in the same command
// (the Break dialog's wait).
func breakHandler() core.Write[api.ClaimBreakIn, breakTarget, api.ClaimOut] {
	return core.Write[api.ClaimBreakIn, breakTarget, api.ClaimOut]{
		Load: func(c *core.Cmd, in *api.ClaimBreakIn) (*breakTarget, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ticket.ObjectType, ref.ID, ref.Key)
			t := &breakTarget{ref: ref}
			cur, err := active(c.Ctx, c.Q, c.WS, ref.ID)
			if err != nil {
				return nil, err
			}
			t.live = liveOf(cur, c.Now)
			if in.Body.Wait != nil {
				if t.wait, err = wait.PlanAdd(c, ref, in.Body.Wait); err != nil {
					return nil, err
				}
			}
			return t, nil
		},
		// A person on the web, or a coordinator under break_claim
		// (BAT-D46); anyone else gets the floor's refusal.
		Authorize: func(c *core.Cmd, in *api.ClaimBreakIn, t *breakTarget) error {
			cfg, err := config(c, c.WS)
			if err != nil {
				return err
			}
			return c.ForPeople(cfg, workflow.PowerBreakClaim)
		},
		Rules: func(c *core.Cmd, in *api.ClaimBreakIn, t *breakTarget, v *core.Violations) {
			if t.live == nil || in.Body.ExpectedClaimID != t.live.ID || in.Body.ExpectedClaimVersion != t.live.Version {
				v.Add(claimChanged(t.ref.Key, t.live, c.Now))
			}
			if t.wait != nil {
				t.wait.Check(c, v)
			}
		},
		Apply: func(c *core.Cmd, in *api.ClaimBreakIn, t *breakTarget) (*api.ClaimOut, error) {
			ok, err := endClaim(c, t.live, StateBroken, "broken")
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, claimChanged(t.ref.Key, nil, c.Now)
			}
			seq, err := c.Emit(core.EventIn{Type: EventBroken, ObjectType: ObjectType, ObjectID: t.live.ID, VersionAfter: t.live.Version + 1,
				TicketIDs: []string{t.ref.ID}, Payload: brokenPayload{Claim: t.live.ID, Ticket: t.ref.Key, Holder: sideOf(t.live),
					Reason: in.Body.Reason, AsCoordinator: c.ActedForPeople()}})
			if err != nil {
				return nil, err
			}
			if t.wait != nil {
				if _, err := t.wait.Add(c); err != nil {
					return nil, err
				}
			}
			return &api.ClaimOut{Claim: t.live.ID, Version: t.live.Version + 1, EventSeq: seq, Ticket: t.ref.Version}, nil
		},
	}
}

// brokenPayload is claim.broken's payload.
type brokenPayload struct {
	Claim  string         `json:"claim"`
	Ticket string         `json:"ticket"`
	Holder holderIdentity `json:"holder"`
	Reason string         `json:"reason"`
	// AsCoordinator marks a claim a coordinator broke for people
	// (BAT-D39 C).
	AsCoordinator bool `json:"as_coordinator,omitempty"`
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
