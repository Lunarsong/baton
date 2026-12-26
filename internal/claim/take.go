package claim

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

var (
	guardClaimLock = guard.Declare("claim_lock",
		"claim.take reads no live claim under the workspace lock, so only the unique index stops a second claim (I5)")
	guardClaimUnique = guard.Declare("claim_unique",
		"claim.take's insert ignores the unique index on a ticket's active claim, which the migration does not create, so only the lock stops a second claim (I5)")
	guardWIPWorkspace  = guard.Declare("wip_workspace", "a claim counts against no workspace limit (I9)")
	guardWIPRole       = guard.Declare("wip_role", "a claim counts against no role's limit (I9)")
	guardWIPAgent      = guard.Declare("wip_agent", "a claim counts against no agent's limit (I9)")
	guardWIPAgentsOnly = guard.Declare("wip_agents_only",
		"a person's claim counts against the workspace's and the roles' claim limits, and is refused past them (slice 3's ruling 3)")
	guardAssignOnClaim = guard.Declare("assign_on_claim",
		"a claim on a ticket with no assignee leaves it with none (R367, BAT-135)")
	guardAssignOnClaimOff = guard.Declare("assign_on_claim_off",
		"a claim assigns the claimer though the workspace's assign_on_claim is false")
)

// Bind binds the claim operations built so far. The rest answer the
// registry's 500 stub until they are built.
func Bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "claim.take", takeHandler())
	core.BindWrite(r, "claim.renew", renewHandler())
	core.BindWrite(r, "claim.release", releaseHandler())
	core.BindWrite(r, "claim.takeover", takeoverHandler())
	core.BindWrite(r, "claim.break", breakHandler())
	core.BindWrite(r, "claim.reap", reapHandler())
}

// takeTarget is what claim.take reads under the lock.
type takeTarget struct {
	ref  *ticket.Ref
	cfg  *workflow.Config
	cur  []row // the ticket's active claims, live or dead
	mine *row  // the caller's session's live claim: a re-claim
	held *row  // another session's live claim
	run  run   // the new claim's run
}

// takeHandler is claim.take (appendix A4): a session's lease on a ticket.
// A re-claim by its holder records nothing; a new claim on a ticket with
// no assignee assigns the claimer (assignClaimer). Active claims found dead are
// ended once, each with its event (I7), before the new claim is inserted;
// the limits are counted after it (I9).
func takeHandler() core.Write[api.ClaimTakeIn, takeTarget, api.ClaimOut] {
	return core.Write[api.ClaimTakeIn, takeTarget, api.ClaimOut]{
		Load: func(c *core.Cmd, in *api.ClaimTakeIn) (*takeTarget, error) {
			if err := moveToShape(c, &in.Body); err != nil {
				return nil, err
			}
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			c.SetTarget(ticket.ObjectType, ref.ID, ref.Key)
			t := &takeTarget{ref: ref}
			if t.cfg, err = config(c, c.WS); err != nil {
				return nil, err
			}
			if t.cur, err = active(c.Ctx, c.Q, c.WS, ref.ID); err != nil {
				return nil, err
			}
			for i := range t.cur {
				r := &t.cur[i]
				if !r.live(c.Now) {
					continue
				}
				if r.SessionID == c.Actor.SessionID {
					t.mine = r
				} else if !guardClaimLock.Off() {
					t.held = r
				}
			}
			if t.mine == nil && t.held == nil {
				if t.run, err = runOf(c, ref.ID, t.cfg.TimingSet()); err == nil {
					t.run, err = afterLapse(c, ref, t.run)
				}
			}
			return t, err
		},
		Rules: func(c *core.Cmd, in *api.ClaimTakeIn, t *takeTarget, v *core.Violations) {
			if t.ref.Category == workflow.CategoryDone || t.ref.Category == workflow.CategoryClosed {
				v.Add(problem.New(problem.CodeTicketClosed, fmt.Sprintf("%s is %s, so it cannot be claimed.", t.ref.Key, t.ref.StateLabel()), ""))
			}
			if t.held != nil {
				v.Add(claimHeld(t.ref.Key, t.held, c.Now, t.cfg))
			} else if t.mine == nil && t.run.idle != "" {
				v.Add(idleProblem(t.ref.Key, t.run.idle, t.cfg.TimingSet()))
			}
		},
		Apply: func(c *core.Cmd, in *api.ClaimTakeIn, t *takeTarget) (*api.ClaimOut, error) {
			if err := takeVersion(c, in, t); err != nil {
				return nil, err
			}
			out, err := takeApply(c, in, t)
			if err == nil && in.Body.MoveTo != "" {
				err = moveTo(c, in, t, out)
			}
			tried := false
			if err == nil {
				tried, err = claimMoves(c, in, t, out)
			}
			if err == nil && !out.Unchanged {
				err = assignClaimer(c, t.ref, t.cfg, out)
			}
			if err == nil && !tried {
				claimedUnmovedWarning(c, in, t, out)
			}
			return out, err
		},
	}
}

// moveToShape checks claim.take's move_to before anything is read: it
// needs the write scope, as ticket.transition does; an agent sends the
// version it read, and a person may leave it out. expected_version alone
// moves nothing: the claim is taken only while the ticket is at it
// (takeVersion).
func moveToShape(c *core.Cmd, b *api.ClaimTakeBody) error {
	if b.MoveTo == "" {
		return nil
	}
	if err := c.NeedScope("claim.take's move_to", registry.Write); err != nil {
		return err
	}
	if b.ExpectedVersion == nil && c.Actor.Kind != core.KindHuman {
		p := problem.VersionRequired()
		p.Detail = "claim.take's move_to carries no expected_version: read the ticket and resend with its version."
		return p
	}
	return nil
}

// takeVersion opens Apply: expected_version without move_to takes the claim
// only while the ticket is at that version, else version_conflict, as a
// ticket write's check answers it. With move_to the move checks it, also in
// Apply, so either way the claim's own refusals (claim_held, ticket_closed,
// idle) answer first.
func takeVersion(c *core.Cmd, in *api.ClaimTakeIn, t *takeTarget) error {
	if in.Body.MoveTo != "" || in.Body.ExpectedVersion == nil {
		return nil
	}
	return ticket.CheckRefVersion(c, in.Body.ExpectedVersion, t.ref.Key)
}

// moveTo makes claim.take's move_to under the claim just taken, as
// ticket.transition makes it, with every one of its rules. A refused move
// takes the claim back with it, since the command is one transaction. A
// person's move without a version is made from the version the command
// read under its lock.
func moveTo(c *core.Cmd, in *api.ClaimTakeIn, t *takeTarget, out *api.ClaimOut) error {
	expected := t.ref.Version
	if in.Body.ExpectedVersion != nil {
		expected = *in.Body.ExpectedVersion
	}
	m, err := ticket.Move(c, t.ref.Key, in.Body.MoveTo, expected, moveToField)
	if err != nil {
		return err
	}
	out.Ticket, out.EventSeq = m.Ticket.Version, m.EventSeq
	return nil
}

// assignClaimer ends every new claim, claim.take's and claim.takeover's
// alike: on a ticket with no assignee the claimer becomes its assignee,
// in the claim's command, unless the workspace's assign_on_claim is false
// (R367, BAT-135; R368). In claim.take it comes after move_to, which
// checks the version the caller read; the reply's ticket_version and
// event_seq are the assignment's.
func assignClaimer(c *core.Cmd, ref *ticket.Ref, cfg *workflow.Config, out *api.ClaimOut) error {
	if guardAssignOnClaim.Off() || (!cfg.AssignOnClaimOn() && !guardAssignOnClaimOff.Off()) {
		return nil
	}
	v, seq, ok, err := ticket.AssignClaimer(c, ref, cfg, out.Claim)
	if ok {
		out.Ticket, out.EventSeq = v, seq
	}
	return err
}

// moveToField names the move's field as claim.take's body does.
func moveToField(f string) string {
	if f == "to" {
		return "move_to"
	}
	return f
}

// takeApply takes the claim, or answers the holder's re-claim unchanged.
func takeApply(c *core.Cmd, in *api.ClaimTakeIn, t *takeTarget) (*api.ClaimOut, error) {
	if t.mine != nil {
		return &api.ClaimOut{Claim: t.mine.ID, Version: t.mine.Version, ExpiresAt: t.mine.ExpiresAt, Ticket: t.ref.Version,
			Unchanged: true}, nil
	}
	for i := range t.cur {
		if r := &t.cur[i]; !r.live(c.Now) {
			if err := endDead(c, t.ref, r); err != nil {
				return nil, err
			}
		}
	}
	r := newClaim(c, t.ref.ID, t.cfg, int64(in.Body.TTLS), t.run)
	ok, err := insert(c, r, "")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, problem.New(problem.CodeClaimHeld, t.ref.Key+" was claimed by another session first.", "")
	}
	if err := checkWIP(c, t.cfg, r); err != nil {
		return nil, err
	}
	if err := checkArcs(c, t.ref); err != nil {
		return nil, err
	}
	seq, err := c.Emit(core.EventIn{Type: EventTaken, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: 1,
		TicketIDs: []string{t.ref.ID}, Payload: takenPayload{Claim: r.ID, Ticket: t.ref.Key, Session: r.SessionID,
			Role: r.Role, Human: r.Human, TTLS: r.TTLS, ExpiresAt: r.ExpiresAt}})
	if err != nil {
		return nil, err
	}
	return &api.ClaimOut{Claim: r.ID, Version: 1, ExpiresAt: r.ExpiresAt, EventSeq: seq, Ticket: t.ref.Version}, nil
}

// The claim events (appendix A4, E2).
const (
	EventTaken   = "claim.taken"
	EventRenewed = "claim.renewed"
	EventExpired = "claim.expired"
	EventRevoked = "claim.revoked"
	// EventReturned is a quiet ticket's move back to ready, its lapsed
	// claim's hours over (BAT-D121).
	EventReturned = "claim.returned"
)

// takenPayload is claim.taken's payload.
type takenPayload struct {
	Claim     string `json:"claim"`
	Ticket    string `json:"ticket"`
	Session   string `json:"session"`
	Role      string `json:"acting_role,omitempty"`
	Human     bool   `json:"human,omitempty"`
	TTLS      int64  `json:"ttl_s"`
	ExpiresAt int64  `json:"expires_at"`
}

// endedPayload is the payload of a claim ended because it was found dead.
type endedPayload struct {
	Claim      string `json:"claim"`
	Ticket     string `json:"ticket"`
	Session    string `json:"session"`
	Actor      string `json:"actor"`
	DetectedBy string `json:"detected_by"`
	ProgressAt int64  `json:"last_progress_at,omitempty"`
	Handoff    bool   `json:"handoff_exists"`
	// MovedTo is the ready state a lapse moved the ticket back to.
	MovedTo string `json:"moved_to,omitempty"`
	// ReturnsTo and ReturnsAt say, of a lapse whose ticket waits quiet,
	// the ready state it goes back to and when, with no sign meanwhile.
	ReturnsTo string `json:"returns_to,omitempty"`
	ReturnsAt int64  `json:"returns_at,omitempty"`
	// Quiet says of a lapse that its ticket stayed in its state, quiet.
	Quiet bool `json:"quiet,omitempty"`
}

// newClaim is the caller's new claim on ticketID. A person's claim, taken
// on the web, lasts the workspace's human claim and has no acting role; an
// agent's lasts ttlS, or the workspace's lease when it names none. It
// belongs to rn, the run runOf found.
func newClaim(c *core.Cmd, ticketID string, cfg *workflow.Config, ttlS int64, rn run) *row {
	tm := cfg.TimingSet()
	r := &row{ID: clock.NewID(IDPrefix), TicketID: ticketID, SessionID: c.Actor.SessionID, ActorID: c.Actor.ID,
		Handle: c.Actor.Handle, State: StateActive, TakenAt: c.Now, RenewedAt: c.Now, Version: 1}
	r.RunStartedAt.Int64, r.RunStartedAt.Valid = rn.started, true
	r.RunActiveAt.Int64, r.RunActiveAt.Valid = rn.active, true
	r.ConnectionID.String, r.ConnectionID.Valid = c.Actor.ConnectionID, c.Actor.ConnectionID != ""
	if c.Actor.Kind == core.KindHuman {
		r.Human, ttlS = true, int64(tm.HumanClaimS)
	} else {
		r.Role = c.Actor.Roles[c.WS]
		if ttlS == 0 {
			ttlS = int64(tm.LeaseS)
		}
	}
	r.TTLS, r.ExpiresAt = ttlS, c.Now+ttlS*1000
	return r
}

// insert adds r as the ticket's active claim. ok is false when the unique
// index found another active claim (I5).
func insert(c *core.Cmd, r *row, replaces string) (ok bool, err error) {
	conflict := ` ON CONFLICT (workspace_id, ticket_id) WHERE state = 'active' DO NOTHING`
	if guardClaimUnique.Off() {
		conflict = ""
	}
	var rep any
	if replaces != "" {
		rep = replaces
	}
	res, err := c.Q.ExecContext(c.Ctx, `INSERT INTO claim (id, workspace_id, ticket_id, session_id, actor_id, connection_id, acting_role,
		human, forced, resumed, state, ttl_s, taken_at, renewed_at, expires_at, run_started_at, run_active_at, replaces, version, created_at,
		created_by, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`+conflict,
		r.ID, c.WS, r.TicketID, r.SessionID, r.ActorID, r.ConnectionID, r.Role, r.Human, r.Forced, r.Resumed, r.TTLS, r.TakenAt, r.RenewedAt, r.ExpiresAt,
		r.RunStartedAt, r.RunActiveAt, rep, c.Now, c.Actor.ID, c.Now, c.Actor.ID)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return false, nil
		}
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// claimHeld is the 409 of a ticket another session holds, naming the
// holder, when its lease runs out and its health (A4).
func claimHeld(key string, r *row, now int64, cfg *workflow.Config) *problem.Problem {
	return heldBy(problem.CodeClaimHeld, key, r, now, cfg)
}

// heldBy is a refusal with code that names r's holder and its health:
// claim_held, or the lease's not_holder and claim_lost.
func heldBy(code, key string, r *row, now int64, cfg *workflow.Config) *problem.Problem {
	who := r.Handle + "'s session"
	if r.Human {
		who = r.Handle
	}
	return problem.New(code, fmt.Sprintf("%s is claimed by %s.", key, who), "").
		With("holder", map[string]any{"handle": r.Handle, "claim": r.ID, "version": r.Version, "expires_at": r.ExpiresAt, "human": r.Human}).
		With("holder_health", healthOf(r, now, cfg.TimingSet()))
}

// checkWIP counts the live claims after the command against the
// workspace's limit, the acting role's and the agent's (I9). A claim ended
// in the command is no longer active, so it is left out. The limits count
// agents' claims only: a person's claim is shown, never counted, so it is
// checked against none (slice 3's ruling 3; R229, B1-G19).
func checkWIP(c *core.Cmd, cfg *workflow.Config, r *row) error {
	agentsOnly := !guardWIPAgentsOnly.Off()
	if r.Human && agentsOnly {
		return nil
	}
	lim := cfg.ClaimLimits()
	live := `SELECT COUNT(*) FROM claim c JOIN session s ON s.id = c.session_id WHERE c.workspace_id = ? AND c.state = 'active'
		AND c.expires_at > ? AND s.ended_at IS NULL AND s.expires_at > ?`
	base := []any{c.WS, c.Now, c.Now}
	if agentsOnly {
		live += ` AND c.human = ?`
		base = append(base, false)
	}
	count := func(extra string, args ...any) (int, error) {
		var n int
		err := c.Q.QueryRowContext(c.Ctx, live+extra, append(append([]any{}, base...), args...)...).Scan(&n)
		return n, err
	}
	type check struct {
		limit       int
		extra, what string
		args        []any
		off         bool
	}
	checks := []check{{lim.Workspace, "", "the workspace's", nil, guardWIPWorkspace.Off()}}
	if r.Role != "" {
		checks = append(checks, check{lim.Roles[r.Role], " AND c.acting_role = ?", "the " + r.Role + " role's", []any{r.Role},
			guardWIPRole.Off()})
	}
	if !r.Human {
		checks = append(checks, check{lim.Agents[r.Handle], " AND c.actor_id = ?", r.Handle + "'s", []any{r.ActorID}, guardWIPAgent.Off()})
	}
	for _, k := range checks {
		if k.limit <= 0 || k.off {
			continue
		}
		n, err := count(k.extra, k.args...)
		if err != nil {
			return err
		}
		if n > k.limit {
			return problem.New(problem.CodeWIPLimitReached, fmt.Sprintf("The claim would make %d held against %s limit of %d.", n, k.what, k.limit),
				"Release a claim first, or ask an admin to raise the limit.").With("limit", k.limit).With("held", n-1)
		}
	}
	return nil
}
