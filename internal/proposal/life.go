package proposal

import (
	"fmt"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/workflow"
)

// lifeTarget is the proposal withdraw and deny act on.
type lifeTarget struct{ r *row }

// reasonPayload is proposal.withdrawn's and proposal.denied's payload.
type reasonPayload struct {
	Key    string `json:"key"`
	Reason string `json:"reason,omitempty"`
	// AsCoordinator marks a deny a coordinator gave for people.
	AsCoordinator bool `json:"as_coordinator,omitempty"`
}

func loadLife(c *core.Cmd, key string) (*lifeTarget, error) {
	r, err := byKey(c.Ctx, c.Q, c.WS, c.WSKey, key)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, notFound(key)
	}
	c.SetTarget(ObjectType, r.ID, r.Key())
	return &lifeTarget{r: r}, nil
}

// needCreateScope refuses scope_missing unless the caller's token holds
// the scope the proposal's create needed (api.ProposalScope; R257), which
// stage 2a leaves to the Load of proposal.withdraw and proposal.collect:
// for an operation of the approval table, its row's WithdrawScope (write
// for doc.save). what is the operation, naming a table operation's as
// proposal.create does.
func needCreateScope(c *core.Cmd, what, op string) error {
	need := api.ProposalScope(op)
	if r, ok := Rule(op); ok {
		if s, ok := tokenScope(r.WithdrawScope); ok {
			need = s
		}
	}
	if need != registry.Propose {
		what += " of " + op
	}
	return c.NeedScope(what, need)
}

// decide records a withdrawal or a denial: the state, who and when, the
// reason, and its event.
func decide(c *core.Cmd, r *row, state, event, reason string) (int64, error) {
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE proposal SET state = ?, decided_by = ?, decided_at = ?, decide_reason = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE id = ? AND version = ?`, state, c.Actor.ID, c.Now, reason, c.Now, c.Actor.ID, r.ID, r.Version)
	if err := oneRow(res, err, r.Key()); err != nil {
		return 0, err
	}
	r.Version++
	var aud []string
	if event == EventDenied {
		aud = proposerAudience(r)
	}
	return c.Emit(core.EventIn{Type: event, ObjectType: ObjectType, ObjectID: r.ID, VersionAfter: r.Version,
		Payload: reasonPayload{Key: r.Key(), Reason: reason, AsCoordinator: c.ActedForPeople()}, Audience: aud})
}

// proposerAudience addresses a proposal's denial or approval to its
// proposer (R246), so that the proposer's baton wait (addressed_to=me)
// returns with it.
func proposerAudience(r *row) []string {
	if r.ProposedBy == "" {
		return nil
	}
	return []string{core.AudienceActor + r.ProposedBy}
}

// withdrawHandler is proposal.withdraw: the proposer's actor takes
// back a pending proposal; a person's web session, their own focus change
// alone (R262).
func withdrawHandler() core.Write[api.ProposalWithdrawIn, lifeTarget, api.ProposalWithdrawOut] {
	return core.Write[api.ProposalWithdrawIn, lifeTarget, api.ProposalWithdrawOut]{
		Load: func(c *core.Cmd, in *api.ProposalWithdrawIn) (*lifeTarget, error) {
			t, err := loadLife(c, in.Key)
			if err != nil {
				return nil, err
			}
			if err := webFocusOnly(c, "proposal.withdraw", t.r.Operation); err != nil {
				return nil, err
			}
			return t, needCreateScope(c, "proposal.withdraw", t.r.Operation)
		},
		Authorize: func(c *core.Cmd, in *api.ProposalWithdrawIn, t *lifeTarget) error {
			if t.r.ProposedBy == c.Actor.ID {
				return nil
			}
			h, err := handleOf(c.Ctx, c.Q, t.r.ProposedBy)
			if err != nil {
				return err
			}
			who := problem.WhoCan{Actors: []string{}}
			if h != "" {
				who.Actors = []string{h}
			}
			return problem.NotRaiser(fmt.Sprintf("%s was proposed by %s; only its proposer withdraws it.", t.r.Key(), h), who)
		},
		Version: func(c *core.Cmd, in *api.ProposalWithdrawIn, t *lifeTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.r.Version, t.r.apiRef())
		},
		Rules: func(c *core.Cmd, in *api.ProposalWithdrawIn, t *lifeTarget, v *core.Violations) {
			if !t.r.open(c.Now) {
				v.Add(closed(t.r, c.Now))
			}
		},
		Apply: func(c *core.Cmd, in *api.ProposalWithdrawIn, t *lifeTarget) (*api.ProposalWithdrawOut, error) {
			seq, err := decide(c, t.r, StateWithdrawn, EventWithdrawn, in.Body.Reason)
			if err != nil {
				return nil, err
			}
			return &api.ProposalWithdrawOut{Proposal: t.r.apiRef(), EventSeq: seq}, nil
		},
	}
}

// denyHandler is proposal.deny: a human on the web who could approve the
// proposal, or an operator (ruling R88), refuses it, with a reason the
// proposer reads.
func denyHandler() core.Write[api.ProposalDenyIn, lifeTarget, api.ProposalDenyOut] {
	return core.Write[api.ProposalDenyIn, lifeTarget, api.ProposalDenyOut]{
		Load: func(c *core.Cmd, in *api.ProposalDenyIn) (*lifeTarget, error) {
			return loadLife(c, in.Key)
		},
		// Who may not read the proposal gets the 404 of an unknown key, as
		// proposal.get answers, for every kind of proposal: a deny is no way
		// to probe one (R251). Who reads it but may not deny it, a person's
		// own focus change (R262), is refused access_required, naming who
		// could (R251, R285).
		Authorize: func(c *core.Cmd, in *api.ProposalDenyIn, t *lifeTarget) error {
			// Off the web, only a coordinator that may approve the proposal
			// denies it (coordinatorMayDeny: the edge's roles or pass_roles,
			// own_work for its own, and a move's own power and own_work);
			// anyone else gets the floor's refusal, word for word
			// (ForPeople).
			if c.Actor.Kind != core.KindHuman || c.Actor.Cred != core.CredWebSession {
				coord, err := coordinatorMayDeny(c.Ctx, c.Q, c.Actor, t.r)
				if err != nil {
					return err
				}
				// An agent holding Admin here that may not approve it, one
				// spanning a workspace where it holds none, does not read it
				// either, so hears the 404 of an unknown key.
				if !coord && c.Actor.HoldsAdmin(t.r.WS) {
					return notFound(t.r.Key())
				}
				if !coord {
					return c.ForPeople(nil, "")
				}
				cfg, err := configInForce(c.Ctx, c.Q, c.WS, c.WSKey)
				if err != nil {
					return err
				}
				if !c.ActsForPeople(cfg, workflow.PowerProposals) {
					c.ActsForPeople(poweredOn{cfg}, workflow.PowerProposals)
				}
				return nil
			}
			ok, err := mayReadAndDeny(c.Ctx, c.Q, c.Actor, t.r)
			if err != nil || ok {
				return err
			}
			if reads, err := webReads(c.Ctx, c.Q, c.Actor, t.r); err != nil || reads {
				if err != nil {
					return err
				}
				return c.Refuse(problem.AccessRequired(fmt.Sprintf("Only who could approve %s may deny it, and %s could not.", t.r.Key(), c.Actor.Handle),
					whoCanApprove(c, t.r)))
			}
			return notFound(in.Key)
		},
		Rules: func(c *core.Cmd, in *api.ProposalDenyIn, t *lifeTarget, v *core.Violations) {
			if !t.r.open(c.Now) {
				v.Add(closed(t.r, c.Now))
			}
		},
		Apply: func(c *core.Cmd, in *api.ProposalDenyIn, t *lifeTarget) (*api.ProposalDenyOut, error) {
			seq, err := decide(c, t.r, StateDenied, EventDenied, in.Body.Reason)
			if err != nil {
				return nil, err
			}
			return &api.ProposalDenyOut{Proposal: t.r.apiRef(), EventSeq: seq}, nil
		},
	}
}
