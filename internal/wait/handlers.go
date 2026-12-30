package wait

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/registry"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// The operations on waits (slice 2c plan, section 2): wait.add, wait.close,
// wait.withdraw, wait.cancel, wait.get and wait.list, each named under its
// ticket's key.

var (
	guardReservedWaitKind = guard.Declare("reserved_wait_kind",
		"a decision or approval wait may be added by hand, a kind that closes itself closed by hand, or an approval wait cancelled by hand")
	guardWaitParty = guard.Declare("wait_party",
		"anyone closes an actor, role or external wait by hand, an agent an external one included")
	guardWaitWithdraw = guard.Declare("wait_withdraw",
		"anyone withdraws a wait, not only the one who added it")
	guardWaitTargets = guard.Declare("wait_targets",
		"wait.add takes a target that names no ticket, member, role holder or addressed question")
)

// ByHand lists the kinds wait.add adds and wait.withdraw withdraws.
var ByHand = []string{KindTicket, KindQuestion, KindActor, KindRole, KindExternal}

// bind binds the wait operations.
func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "wait.add", addHandler())
	core.BindWrite(r, "wait.close", closeHandler())
	core.BindWrite(r, "wait.withdraw", withdrawHandler())
	core.BindWrite(r, "wait.cancel", cancelHandler())
	core.BindWrite(r, "approval.share", approvalShareHandler())
	core.BindWrite(r, "approval.lean", approvalLeanHandler())
	core.BindRead(r, "wait.get", getWait)
	core.BindRead(r, "wait.list", listWaits)
}

// Planned is a wait.add body resolved under the lock: what wait.add's
// phases share, and what an operation that adds a wait in its own command
// (claim.break's wait) loads, checks and applies as wait.add does.
type Planned struct {
	ref      *ticket.Ref
	in       AddIn
	existing *Wait
	probs    []*problem.Problem
}

func addHandler() core.Write[api.WaitAddIn, Planned, api.WaitAddOut] {
	return core.Write[api.WaitAddIn, Planned, api.WaitAddOut]{
		Load: func(c *core.Cmd, in *api.WaitAddIn) (*Planned, error) {
			ref, err := ticket.LoadRef(c, in.Key)
			if err != nil {
				return nil, err
			}
			return PlanAdd(c, ref, &in.Body)
		},
		Rules: func(c *core.Cmd, in *api.WaitAddIn, t *Planned, v *core.Violations) { t.Check(c, v) },
		Apply: func(c *core.Cmd, in *api.WaitAddIn, t *Planned) (*api.WaitAddOut, error) { return t.Add(c) },
	}
}

// PlanAdd resolves a wait.add body on ref, collecting what is wrong with
// it for Check, and finds an identical open wait, which Add answers.
func PlanAdd(c *core.Cmd, ref *ticket.Ref, b *api.WaitAddBody) (*Planned, error) {
	t := &Planned{ref: ref}
	if err := t.resolve(c, b); err != nil {
		return nil, err
	}
	if len(t.probs) == 0 {
		cond, err := canonCondition(t.in.Condition)
		if err != nil {
			return nil, err
		}
		if t.existing, err = identical(c.Ctx, c.Q, c.WS, ref.ID, t.in.Kind, t.in.Target, cond); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// Check adds wait.add's refusals of the planned wait to v.
func (t *Planned) Check(c *core.Cmd, v *core.Violations) {
	for _, p := range t.probs {
		v.Add(p)
	}
	if len(t.probs) > 0 || t.existing != nil {
		return
	}
	ref := t.ref
	if ref.Category == "done" || ref.Category == "closed" {
		v.Add(problem.TicketClosed(ref.Stands() + ": a closed ticket waits on nothing."))
		return
	}
	if n, err := openCount(c.Ctx, c.Q, c.WS, ref.ID); err != nil {
		v.Add(problem.Internal(err.Error()))
	} else if n >= MaxOpen {
		v.Add(problem.TooManyWaits(fmt.Sprintf("%s already has %d open waits, the most a ticket may have.", ref.Key, n)))
	}
	if t.in.Kind == KindTicket {
		// A wait on a project above is refused before a cycle of waits: no
		// other wait's end would make it one to have.
		p, err := ticket.WaitAbove(c, ref, t.in.Target)
		if err == nil && p == nil {
			p, err = cyclePath(c, ref, t.in.Target)
		}
		if err == nil && p == nil {
			p, err = ticket.WaitLoop(c, ref, t.in.Target)
		}
		if err != nil {
			v.Add(problem.Internal(err.Error()))
		} else if p != nil {
			v.Add(p)
		}
	}
}

// Add adds the planned wait, or answers the identical open one.
func (t *Planned) Add(c *core.Cmd) (*api.WaitAddOut, error) {
	if t.existing != nil {
		w := t.existing
		return &api.WaitAddOut{Wait: ack(w), Existing: true, EventSeq: w.CreatedSeq}, nil
	}
	w, existing, err := AddWith(c, t.ref, t.in)
	if err != nil {
		return nil, err
	}
	out := &api.WaitAddOut{Wait: ack(w), Existing: existing, EventSeq: w.CreatedSeq}
	if w.State == StateSatisfied {
		out.AlreadySatisfied, out.BySeq = true, w.SatisfiedBySeq
	}
	return out, nil
}

// canonCondition is an external wait's condition as its row stores it,
// canonical JSON; "" for none.
func canonCondition(c *api.WaitCondition) (string, error) {
	if c == nil {
		return "", nil
	}
	b, err := canon.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("wait condition: %w", err)
	}
	return string(b), nil
}

// resolve turns wait.add's body into the wait to add, collecting what is
// wrong with it: a reserved kind; a target naming no ticket, member, role
// holder or open addressed question; an external wait without its
// condition, or another kind with one; owed_to naming no member.
func (t *Planned) resolve(c *core.Cmd, b *api.WaitAddBody) error {
	in := AddIn{Kind: b.Kind, Reason: b.Reason}
	bad := func(p *problem.Problem, field string) {
		p.Field = field
		t.probs = append(t.probs, p)
	}
	if (b.Kind == KindDecision || b.Kind == KindApproval) && !guardReservedWaitKind.Off() {
		fix := "A decision wait comes with decision.raise's fields.blocks; raise the decision naming this ticket."
		if b.Kind == KindApproval {
			fix = "An approval wait comes with the move into a state that awaits a human; make that move."
		}
		bad(problem.ReservedWaitKind(fmt.Sprintf("%s waits are added by their own operations, never by wait.add.", b.Kind), fix), "kind")
		t.in = in
		return nil
	}
	if b.Kind == KindExternal {
		if b.Condition == nil {
			bad(problem.Validation("condition", "An external wait names its condition: the reference, the event and, optionally, the status."), "condition")
		}
		if b.Target != "" {
			bad(problem.Validation("target", "An external wait takes no target: its condition says what it waits on."), "target")
		}
		in.Condition = b.Condition
	} else {
		if b.Condition != nil {
			bad(problem.Validation("condition", fmt.Sprintf("Only an external wait takes a condition; %s wait names its target.", core.Article(b.Kind))), "condition")
		}
		if b.Target == "" {
			bad(problem.Validation("target", fmt.Sprintf("%s wait names its target.", core.CapitalArticle(b.Kind))), "target")
			t.in = in
			return nil
		}
	}
	asker, err := Asker(c)
	if err != nil {
		return err
	}
	switch b.Kind {
	case KindTicket:
		ws, _, ok := core.SplitTicketKey(b.Target)
		if !ok || ws != c.WSKey {
			if !guardWaitTargets.Off() {
				bad(problem.InvalidReference(fmt.Sprintf("%s is no ticket of %s: a ticket waits only on a ticket of its own workspace.", b.Target, c.WSKey),
					"Name a ticket of this workspace, as PA-8."), "target")
			}
			break
		}
		target, err := ticket.LoadRef(c, b.Target)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			bad(problem.InvalidReference(fmt.Sprintf("%s is no ticket of %s.", b.Target, c.WSKey), "Name a ticket of this workspace, as PA-8."), "target")
			break
		}
		if err != nil {
			return err
		}
		in.Target, in.Name, in.OwedBy = target.ID, target.Key, asker
		assignees, err := assigneeParties(c.Ctx, c.Q, c.WS, target.ID)
		if err != nil {
			return err
		}
		in.Audience = assignees
	case KindQuestion:
		fn := TargetOf(KindQuestion)
		if fn == nil {
			return fmt.Errorf("wait: no target resolver is registered for question waits")
		}
		id, err := fn(c, b.Target)
		if p := problem.As(err); p != nil {
			bad(p, "target")
			break
		}
		if err != nil {
			return err
		}
		in.Target, in.Name = id, b.Target
		// Addressed to the question's addressee, who owes it.
		named, err := resolve(c.Ctx, c.Q, c.WS, []Wait{{ID: id, Kind: KindQuestion, Target: id}})
		if err != nil {
			return err
		}
		if in.Audience, err = partyAudience(c.Ctx, c.Q, c.WS, named[id].By.Party); err != nil {
			return err
		}
	case KindActor:
		mems, err := loadMembers(c.Ctx, c.Q, c.WS)
		if err != nil {
			return err
		}
		var m *member
		for _, x := range mems {
			if x.Handle == b.Target {
				m = x
			}
		}
		if m == nil {
			bad(problem.New(problem.CodeNotMember, fmt.Sprintf("%s is not a member of %s, so nothing can wait on it here.", b.Target, c.WSKey), ""), "target")
			break
		}
		in.Target, in.Name, in.OwedBy = m.ID, m.Handle, partyActor+m.ID
	case KindRole:
		mems, err := loadMembers(c.Ctx, c.Q, c.WS)
		if err != nil {
			return err
		}
		held := false
		for _, m := range mems {
			held = held || (m.acts() && m.holds(b.Target))
		}
		if !held && !guardWaitTargets.Off() {
			who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Access: []string{"admin"}})
			p := problem.New(problem.CodeNoEligibleAnswerer, fmt.Sprintf("No member of %s who can act holds the role %s.", c.WSKey, b.Target), "")
			p.WhoCan = &who
			bad(p, "target")
			break
		}
		in.Target, in.Name, in.OwedBy = b.Target, partyRole+b.Target, partyRole+b.Target
	case KindExternal:
		in.OwedBy = asker
	}
	in.OwedTo = c.Actor.ID
	if b.OwedTo != "" {
		mems, err := loadMembers(c.Ctx, c.Q, c.WS)
		if err != nil {
			return err
		}
		found := false
		for _, m := range mems {
			if m.Handle == b.OwedTo {
				in.OwedTo, found = m.ID, true
			}
		}
		if !found {
			bad(problem.New(problem.CodeNotMember, fmt.Sprintf("%s is not a member of %s, so nothing can be owed to it here.", b.OwedTo, c.WSKey), ""), "owed_to")
		}
	}
	t.in = in
	return nil
}

// assigneeParties are a ticket's assignees as audience parties.
func assigneeParties(ctx context.Context, q store.Queryer, ws int64, ticketID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, "SELECT actor_id FROM ticket_assignee WHERE workspace_id = ? AND ticket_id = ? ORDER BY actor_id", ws, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, partyActor+id)
	}
	return out, rows.Err()
}

// ack names a wait in an acknowledgement.
func ack(w *Wait) api.WaitAck { return api.WaitAck{ID: w.ID, State: w.State, Version: w.Version} }

// oneTarget is what the operations on one wait share.
type oneTarget struct {
	ref *ticket.Ref
	w   *Wait
	// parties names who may close an actor or role wait by hand.
	named Named
}

// loadOne reads the wait an operation names, of the ticket named: one of
// another ticket is the 404 of an unknown id.
func loadOne(c *core.Cmd, key, id string) (*oneTarget, error) {
	ref, err := ticket.LoadRef(c, key)
	if err != nil {
		return nil, err
	}
	t, err := loadOf(c, ref, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, problem.NotFound("Wait " + id)
	}
	c.SetTarget(ObjectType, id, "Wait "+id)
	return t, nil
}

// loadOf reads the wait id of ticket ref; nil when the ticket has none.
func loadOf(c *core.Cmd, ref *ticket.Ref, id string) (*oneTarget, error) {
	ws, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.id = ?", c.WS, ref.ID, id)
	if err != nil || len(ws) == 0 {
		return nil, err
	}
	named, err := resolve(c.Ctx, c.Q, c.WS, ws)
	if err != nil {
		return nil, err
	}
	return &oneTarget{ref: ref, w: &ws[0], named: named[id]}, nil
}

// notOpen is the refusal of an operation on a wait that is no longer open.
func notOpen(w *Wait) *problem.Problem {
	p := problem.InvalidReference(fmt.Sprintf("Wait %s is %s: only an open wait is closed, withdrawn or cancelled.", w.ID, w.State),
		"Nothing to do: wait.get names how it closed.")
	p.Field = "id"
	return p
}

// ClosedWithTicket is how a question wait closed with its question, closed
// with its ticket (R209): never "answered".
const ClosedWithTicket = "its question closed with the ticket"

// closedWhy says how a closed wait closed when its condition did not close
// it: a question wait closed by its own wait.closed, which only a question
// closed with its ticket records (wait.close refuses a question wait).
func closedWhy(ctx context.Context, q store.Queryer, ws int64, w *Wait) (string, error) {
	if w.Kind != KindQuestion || w.State != StateSatisfied || w.SatisfiedBySeq == 0 || guardClosedWhy.Off() {
		return "", nil
	}
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM event WHERE workspace_id = ? AND seq = ? AND object_id = ? AND type = ?`,
		ws, w.SatisfiedBySeq, w.ID, EventClosed).Scan(&n); err != nil {
		return "", err
	}
	if n == 0 {
		return "", nil
	}
	return ClosedWithTicket, nil
}

var guardClosedWhy = guard.Declare("wait_closed_why",
	"a question wait closed with its ticket says so, as closed_why, in place of what closes it")

// closesWhen says what closes a wait of a kind that closes itself.
func closesWhen(w *Wait, n Named) string {
	switch w.Kind {
	case KindDecision:
		return fmt.Sprintf("closes when %s is answered", nameOf(*w, n))
	case KindTicket:
		return fmt.Sprintf("closes when %s is done or closed", nameOf(*w, n))
	case KindQuestion:
		return fmt.Sprintf("closes when question %s is answered by its addressee", w.Target)
	case KindApproval:
		return fmt.Sprintf("closes with the move out of %s", cmp.Or(n.Label, w.Target))
	}
	return ""
}

// isParty reports whether the command's actor is a party to an actor or a
// role wait: the actor it waits on, a holder of the role (an agent's
// acting role, a human's labels), or the actor it is owed to.
func isParty(c *core.Cmd, w *Wait) (bool, error) {
	if c.Actor.ID == w.OwedTo {
		return true, nil
	}
	switch w.Kind {
	case KindActor:
		return c.Actor.ID == w.Target, nil
	case KindRole:
		if c.Actor.Kind != core.KindHuman {
			return c.Actor.Roles[c.WS] == w.Target, nil
		}
		mems, err := loadMembers(c.Ctx, c.Q, c.WS)
		if err != nil {
			return false, err
		}
		for _, m := range mems {
			if m.ID == c.Actor.ID {
				return m.holds(w.Target), nil
			}
		}
	}
	return false, nil
}

func closeHandler() core.Write[api.WaitCloseIn, oneTarget, api.WaitCloseOut] {
	return core.Write[api.WaitCloseIn, oneTarget, api.WaitCloseOut]{
		Load: func(c *core.Cmd, in *api.WaitCloseIn) (*oneTarget, error) { return loadOne(c, in.Key, in.ID) },
		// Stage 7: an actor or role wait by either party; an external one
		// by a human (R83h).
		Authorize: func(c *core.Cmd, in *api.WaitCloseIn, t *oneTarget) error { return t.mayClose(c, c.ActsForPeople) },
		Version: func(c *core.Cmd, in *api.WaitCloseIn, t *oneTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.w.Version, ack(t.w))
		},
		Rules: func(c *core.Cmd, in *api.WaitCloseIn, t *oneTarget, v *core.Violations) {
			if p := t.closable(); p != nil {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.WaitCloseIn, t *oneTarget) (*api.WaitCloseOut, error) {
			if err := t.closeByHand(c, in.Body.Reason, ""); err != nil {
				return nil, err
			}
			return &api.WaitCloseOut{Wait: ack(t.w), EventSeq: t.w.SatisfiedBySeq}, nil
		},
	}
}

// mayClose refuses (403 not_wait_party) an actor who may not close the wait
// by hand: an actor or role wait is closed by either party, an external one
// by a human, or a coordinator under close_external (BAT-D46), whom
// forPeople admits.
func (t *oneTarget) mayClose(c *core.Cmd, forPeople func(core.Coordinators, string) bool) error {
	w := t.w
	if guardWaitParty.Off() {
		return nil
	}
	switch w.Kind {
	case KindExternal:
		if c.Actor.Kind != core.KindHuman {
			cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return err
			}
			if forPeople(cfg, workflow.PowerCloseExternal) {
				return nil
			}
			who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Access: []string{"admin", "member"}})
			return c.Refuse(problem.NotWaitParty(fmt.Sprintf("An external wait closes by hand only by a human until its event arrives; %s.", c.Actor.Describe()), who))
		}
	case KindActor, KindRole:
		ok, err := isParty(c, w)
		if err != nil {
			return err
		}
		if !ok {
			who := problem.WhoCan{Actors: partyHandles(c, w, t.named)}
			if w.Kind == KindRole {
				who.Roles = []string{w.Target}
			}
			return c.Refuse(problem.NotWaitParty(fmt.Sprintf("Wait %s is between %s and %s; %s is party to neither.",
				w.ID, t.named.By.Party, ownerHandle(c, w), c.Actor.Handle), who))
		}
	}
	return nil
}

// closable is the refusal of closing the wait by hand: a kind that closes
// itself, naming what closes it, or a wait no longer open; nil when it may
// be closed.
func (t *oneTarget) closable() *problem.Problem {
	w := t.w
	switch {
	case w.Kind != KindActor && w.Kind != KindRole && w.Kind != KindExternal && !guardReservedWaitKind.Off():
		p := problem.ReservedWaitKind(fmt.Sprintf("%s wait closes itself: it %s.", core.CapitalArticle(w.Kind), closesWhen(w, t.named)),
			fmt.Sprintf("Nothing was changed: it %s. A human on the web may cancel it with wait.cancel.", closesWhen(w, t.named)))
		if w.Kind == KindApproval {
			p.Fix = fmt.Sprintf("Nothing was changed: it %s; make that move.", closesWhen(w, t.named))
		}
		return p
	case w.State != StateOpen:
		return notOpen(w)
	}
	return nil
}

// closeByHand closes the wait, recording wait.closed with the reason, or
// the entry that closed it (BAT-49).
func (t *oneTarget) closeByHand(c *core.Cmd, reason, entry string) error {
	return closeWait(c, t.w, EventClosed, closedPayload{Ticket: t.ref.Key, Kind: t.w.Kind, Target: t.w.Target, Reason: reason, Entry: entry})
}

// partyHandles names the parties of an actor or role wait: those who owe
// it, and the actor it is owed to.
func partyHandles(c *core.Cmd, w *Wait, n Named) []string {
	out := append([]string(nil), n.By.Actors...)
	if h := ownerHandle(c, w); h != "" && len(out) < core.MaxWhoCan && !contains(out, h) {
		out = append(out, h)
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// ownerHandle is the handle of the actor a wait is owed to.
func ownerHandle(c *core.Cmd, w *Wait) string {
	h, _ := handleOf(c.Ctx, c.Q, w.OwedTo)
	return h
}

func withdrawHandler() core.Write[api.WaitWithdrawIn, oneTarget, api.WaitWithdrawOut] {
	return core.Write[api.WaitWithdrawIn, oneTarget, api.WaitWithdrawOut]{
		Load: func(c *core.Cmd, in *api.WaitWithdrawIn) (*oneTarget, error) { return loadOne(c, in.Key, in.ID) },
		// Stage 7: only the one who added it (ruling 7).
		Authorize: func(c *core.Cmd, in *api.WaitWithdrawIn, t *oneTarget) error {
			w := t.w
			if !contains(ByHand, w.Kind) || guardWaitWithdraw.Off() || w.CreatedBy == c.Actor.ID {
				return nil
			}
			h, _ := handleOf(c.Ctx, c.Q, w.CreatedBy)
			who := problem.WhoCan{Actors: []string{}}
			if h != "" {
				who.Actors = append(who.Actors, h)
			}
			return c.Refuse(problem.NotRaiser(fmt.Sprintf("Only %s, who added wait %s, may withdraw it; a human on the web may cancel it with wait.cancel.",
				orSomeone(h), w.ID), who))
		},
		Rules: func(c *core.Cmd, in *api.WaitWithdrawIn, t *oneTarget, v *core.Violations) {
			w := t.w
			switch {
			case !contains(ByHand, w.Kind) && !guardReservedWaitKind.Off():
				v.Add(problem.ReservedWaitKind(fmt.Sprintf("%s wait is not added by hand, so none withdraws it: it %s.", core.CapitalArticle(w.Kind), closesWhen(w, t.named)),
					"Nothing was changed."))
			case w.State != StateOpen:
				v.Add(notOpen(w))
			}
		},
		Apply: func(c *core.Cmd, in *api.WaitWithdrawIn, t *oneTarget) (*api.WaitWithdrawOut, error) {
			seq, err := cancelOne(c, t.w, in.Body.Reason)
			if err != nil {
				return nil, err
			}
			return &api.WaitWithdrawOut{Wait: ack(t.w), EventSeq: seq}, nil
		},
	}
}

func orSomeone(h string) string {
	if h == "" {
		return "the one"
	}
	return h
}

func cancelHandler() core.Write[api.WaitCancelIn, oneTarget, api.WaitCancelOut] {
	return core.Write[api.WaitCancelIn, oneTarget, api.WaitCancelOut]{
		Load: func(c *core.Cmd, in *api.WaitCancelIn) (*oneTarget, error) { return loadOne(c, in.Key, in.ID) },
		// A person on the web, or a coordinator under cancel_wait
		// (BAT-D46); anyone else gets the floor's refusal.
		Authorize: func(c *core.Cmd, in *api.WaitCancelIn, t *oneTarget) error {
			cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return err
			}
			return c.ForPeople(cfg, workflow.PowerCancelWait)
		},
		Version: func(c *core.Cmd, in *api.WaitCancelIn, t *oneTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.w.Version, ack(t.w))
		},
		// An approval wait is closed only by a move (P-06).
		Rules: func(c *core.Cmd, in *api.WaitCancelIn, t *oneTarget, v *core.Violations) {
			w := t.w
			switch {
			case w.Kind == KindApproval && !guardReservedWaitKind.Off():
				v.Add(problem.ReservedWaitKind(fmt.Sprintf("An approval wait is never cancelled by hand: it %s.", closesWhen(w, t.named)),
					fmt.Sprintf("Nothing was changed: make the move. ticket.get (GET /v1/tickets/%s) lists the moves out of %s.", t.ref.Key, cmp.Or(t.named.Label, w.Target))))
			case w.State != StateOpen:
				v.Add(notOpen(w))
			}
		},
		Apply: func(c *core.Cmd, in *api.WaitCancelIn, t *oneTarget) (*api.WaitCancelOut, error) {
			seq, err := cancelOne(c, t.w, in.Body.Reason)
			if err != nil {
				return nil, err
			}
			return &api.WaitCancelOut{Wait: ack(t.w), EventSeq: seq}, nil
		},
	}
}

// cancelOne cancels one open wait with a reason, recording wait.cancelled,
// then calls the functions OnCancelled registered for its kind; it returns
// the event's sequence number.
func cancelOne(c *core.Cmd, w *Wait, reason string) (int64, error) {
	if err := closeWait(c, w, EventCancelled, closedPayload{Ticket: w.TicketKey, Kind: w.Kind, Target: w.Target, Reason: reason}); err != nil {
		return 0, err
	}
	var seq int64
	if err := c.Q.QueryRowContext(c.Ctx, "SELECT MAX(seq) FROM event WHERE workspace_id = ? AND object_id = ?", c.WS, w.ID).Scan(&seq); err != nil {
		return 0, err
	}
	for _, fn := range onCancelled(w.Kind) {
		if err := fn(c, []Wait{*w}, reason); err != nil {
			return 0, err
		}
	}
	return seq, nil
}

// view is a wait whole, as wait.get gives it.
func view(ctx context.Context, q store.Queryer, ws int64, w *Wait, n Named) (api.WaitView, error) {
	v := api.WaitView{ID: w.ID, Ticket: w.TicketKey, Kind: w.Kind, Target: nameOf(*w, n), Condition: conditionOf(w.Condition), Reason: w.Reason,
		OwedBy: api.OwedBy{Party: n.By.Party, Actors: n.By.Actors, Parties: n.By.Parties}, AskedBy: n.AskedBy, State: w.State, ClosesWhen: closesWhen(w, n),
		SatisfiedBySeq: w.SatisfiedBySeq, CancelReason: w.CancelReason, Version: w.Version}
	if w.Kind == KindExternal {
		v.Target = ""
	}
	if w.DueAt != nil {
		v.DueAt = *w.DueAt
	}
	why, err := closedWhy(ctx, q, ws, w)
	if err != nil {
		return v, err
	}
	if why != "" {
		v.ClosedWhy, v.ClosesWhen = why, ""
	}
	if v.OwedTo, err = handleOf(ctx, q, w.OwedTo); err != nil {
		return v, err
	}
	if v.Added, err = ticket.ChangedAt(ctx, q, ws, w.CreatedSeq, w.CreatedAt); err != nil {
		return v, err
	}
	if w.State != StateOpen {
		var seq int64
		var payload string
		err := q.QueryRowContext(ctx, `SELECT seq, payload FROM event WHERE workspace_id = ? AND object_id = ?
			AND type || '' IN ('wait.satisfied', 'wait.cancelled', 'wait.closed') ORDER BY seq DESC LIMIT 1`, ws, w.ID).Scan(&seq, &payload)
		if err != nil && !store.IsNoRows(err) {
			return v, err
		}
		var pl closedPayload
		_ = json.Unmarshal([]byte(payload), &pl)
		v.Entry = pl.Entry
		closed, err := ticket.ChangedAt(ctx, q, ws, seq, w.ClosedAt)
		if err != nil {
			return v, err
		}
		v.Closed = &closed
	}
	return v, nil
}

// getWait is wait.get: one wait whole.
func getWait(ctx context.Context, c *core.ReadCmd, in *api.WaitGetIn) (*api.WaitGetOut, error) {
	var out *api.WaitGetOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		ws, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.id = ?", c.WS, ref.ID, in.ID)
		if err != nil {
			return err
		}
		if len(ws) == 0 {
			return problem.NotFound("Wait " + in.ID)
		}
		named, err := resolve(ctx, q, c.WS, ws)
		if err != nil {
			return err
		}
		v, err := view(ctx, q, c.WS, &ws[0], named[in.ID])
		if err != nil {
			return err
		}
		if ws[0].Kind == KindApproval {
			// Its shares and the leanings by name (R406 part 4).
			v.Shared = sharesView(named[in.ID])
			ls, err := approvalLeanings(ctx, q, c.WS, in.ID)
			if err != nil {
				return err
			}
			v.Leanings = leaningsView(ls)
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		out = &api.WaitGetOut{Wait: v, AsOfSeq: head}
		return nil
	})
	return out, err
}

// Row is one wait as a row of wait.list shows it, within RowBudget: its
// target cut to 40 characters, then to fit; why is closedWhy's.
func Row(w *Wait, n Named, owedTo, why string) api.WaitRow {
	r := api.WaitRow{ID: w.ID, Kind: w.Kind, Target: nameOf(*w, n), OwedBy: n.By.Party, OwedTo: owedTo, State: w.State,
		ClosedWhy: why, Since: w.CreatedAt, Version: w.Version}
	var cut bool
	r.Target, cut = cutRunes(r.Target, api.WaitTargetCut)
	r.Truncated = cut
	fitRow(&r)
	return r
}

// RowBudget bounds a wait.list row (appendix C2; slice 2c plan, section 5).
const RowBudget = api.WaitRowMax

var guardWaitFit = guard.Declare("wait_fit",
	"wait rows, the view's waits block and the board's first wait are sent whole, whatever their size")

// fitRow cuts a row to RowBudget: the names it carries to core.NameBytes,
// then the target to what is left.
func fitRow(r *api.WaitRow) {
	if guardWaitFit.Off() || core.EncodedLen(r) <= RowBudget {
		return
	}
	for _, s := range []*string{&r.OwedBy, &r.OwedTo} {
		var cut bool
		if *s, cut = core.CutText(*s, core.NameBytes); cut {
			r.Truncated = true
		}
	}
	r.Truncated = true
	for core.EncodedLen(r) > RowBudget && r.Target != "" {
		over := core.EncodedLen(r) - RowBudget
		keep := core.EncodedLen(r.Target) - 2 - over
		if keep < 0 {
			keep = 0
		}
		cut, _ := core.CutText(r.Target, keep)
		if cut == r.Target || keep == 0 {
			r.Target = ""
			break
		}
		r.Target = cut
	}
}

// listWaits is wait.list: a ticket's waits, oldest first, open ones by
// default, in pages of up to limit rows or 8 KB.
func listWaits(ctx context.Context, c *core.ReadCmd, in *api.WaitListIn) (*api.WaitListOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 20
	}
	var after int64
	if in.Cursor != "" {
		var err error
		if after, err = decodeCursor(in.Cursor, in.Key, in.State); err != nil {
			return nil, err
		}
	}
	var out *api.WaitListOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		ref, err := ticket.ReadRef(ctx, q, c.WS, in.Key)
		if err != nil {
			return err
		}
		var head int64
		if err := q.QueryRowContext(ctx, "SELECT event_seq FROM workspace WHERE id = ?", c.WS).Scan(&head); err != nil {
			return err
		}
		query := "SELECT " + columns + from + " WHERE w.workspace_id = ? AND w.ticket_id = ?"
		args := []any{c.WS, ref.ID}
		if st := in.State; st != "" && st != "all" {
			query += " AND w.state = ?"
			args = append(args, st)
		}
		all, err := list(ctx, q, query+" ORDER BY w.created_seq, w.id", args...)
		if err != nil {
			return err
		}
		out = &api.WaitListOut{Waits: []api.WaitRow{}, Total: len(all), AsOfSeq: head}
		start := 0
		for start < len(all) && all[start].CreatedSeq <= after && after > 0 {
			start++
		}
		page := all[start:]
		more := len(page) > limit
		if more {
			page = page[:limit]
		}
		named, err := resolve(ctx, q, c.WS, page)
		if err != nil {
			return err
		}
		rows := make([]api.WaitRow, 0, len(page))
		for i := range page {
			h, err := handleOf(ctx, q, page[i].OwedTo)
			if err != nil {
				return err
			}
			why, err := closedWhy(ctx, q, c.WS, &page[i])
			if err != nil {
				return err
			}
			rows = append(rows, Row(&page[i], named[page[i].ID], h, why))
		}
		fill := func(p *api.WaitListOut, k int) {
			p.Waits, p.NextCursor = rows[:k], ""
			if k < len(rows) || more {
				p.NextCursor = encodeCursor(in.Key, in.State, page[k-1].CreatedSeq)
			}
		}
		n := core.FitPage(len(rows), core.PageBudget, func(k int) int {
			p := *out
			fill(&p, k)
			return core.EncodedLen(&p)
		})
		if n > 0 {
			fill(out, n)
		}
		return nil
	})
	return out, err
}

// The cursor of wait.list: the ticket, the state asked for and the last
// row's created_seq, opaque to the caller.
func encodeCursor(key, state string, seq int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s|%s|%d", key, state, seq)))
}

func decodeCursor(s, key, state string) (int64, error) {
	bad := problem.Validation("cursor", "The cursor is not one this server issued for this ticket and state; start again without it.")
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return 0, bad
	}
	parts := strings.Split(string(raw), "|")
	if len(parts) != 3 || parts[0] != key || parts[1] != state {
		return 0, bad
	}
	var seq int64
	if _, err := fmt.Sscanf(parts[2], "%d", &seq); err != nil || seq < 0 {
		return 0, bad
	}
	return seq, nil
}
