package wait

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Sharing a ticket's open approval (R406 part 4), an arc's plan or outcome
// among them (BAT-245), on the tables decisions share (shared_with and
// leaning, subject approval, the wait's id):
//   - approval.share: whom the approval is owed by, whoever sent the
//     ticket for approval, or an admin shares it with people and roles,
//     to approve or to weigh in. To approve adds only someone who may
//     already make the move (its allowed_roles, a person: the human-only
//     floor as it stands), who then owes it; it never widens who may
//     approve.
//   - approval.lean: one asked to weigh in leans to approve or send back,
//     with a line on why, replaced until the move is made; the leanings
//     are the wait's, so they close with it.
//   - Someone whose only link to the approval is a weigh-in share is
//     refused the move (403 weigh_in_only), in ticket.transition.
//
// The events are the wait's, listed on its ticket; neither changes the
// wait's row, so its version stays.

var (
	guardApprovalShareWho = guard.Declare("approval_share_who",
		"anyone who can write shares an approval, not only whom it is owed by, whoever sent it for approval or an admin")
	guardApprovalShareOwes = guard.Declare("approval_share_owes",
		"a share to approve records the share but adds no one who owes it, so those it names neither count it nor see it as theirs")
	guardApprovalShareMay = guard.Declare("approval_share_may",
		"a share to approve takes someone the move does not admit, as if sharing widened who may approve")
	guardApprovalWeighInOnly = guard.Declare("approval_weigh_in_only",
		"someone asked only to weigh in on an approval makes the move whenever the edge admits them")
	guardApprovalLeanRow = guard.Declare("approval_lean_row",
		"a person asked to weigh in on an approval gets no Approve row, so nobody sees they are asked their view")
	guardApprovalTouch = guard.Declare("approval_touch",
		"an approval's share or leaning leaves its ticket's updated_seq, though its event names the ticket")
	guardApprovalInView = guard.Declare("approval_in_view",
		"ticket.get's current-state view carries no approval part, so the ticket page reads its open approval with wait.get")
)

// The subject, levels and events of an approval's shares.
const (
	subjectApproval     = "approval"
	levelApprove        = "approve"
	levelWeighIn        = "weigh_in"
	EventApprovalShared = "approval.shared"
	EventApprovalLeaned = "approval.leaned"
	// ApprovalLeaningIDPrefix prefixes an approval leaning's id.
	ApprovalLeaningIDPrefix = "al"
	maxApprovalShares       = 10
)

// apShare is one share of an approval wait, with the sharer's handle.
type apShare struct {
	Party, Level, By, ByHandle string
	At                         int64
}

// apLeaning is one person's leaning on an approval wait.
type apLeaning struct {
	ID, Actor, Handle, Lean, Line string
	At                            int64
}

// approvalShares reads the shares of approval waits ids, by wait.
func approvalShares(ctx context.Context, q store.Queryer, ws int64, ids []string) (map[string][]apShare, error) {
	out := map[string][]apShare{}
	if len(ids) == 0 {
		return out, nil
	}
	args := []any{ws, subjectApproval}
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, `SELECT s.subject_id, s.party, s.level, s.shared_by, COALESCE(a.handle, ''), s.created_at
		FROM shared_with s LEFT JOIN actor a ON a.id = s.shared_by
		WHERE s.workspace_id = ? AND s.subject = ? AND s.subject_id IN (`+placeholders(len(ids))+`) ORDER BY s.created_seq, s.party`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var s apShare
		if err := rows.Scan(&id, &s.Party, &s.Level, &s.By, &s.ByHandle, &s.At); err != nil {
			return nil, err
		}
		out[id] = append(out[id], s)
	}
	return out, rows.Err()
}

// approvalLeanings reads an approval wait's leanings, oldest first.
func approvalLeanings(ctx context.Context, q store.Queryer, ws int64, id string) ([]apLeaning, error) {
	rows, err := q.QueryContext(ctx, `SELECT l.id, l.actor_id, a.handle, COALESCE(l.option_key, ''), l.line, l.updated_at
		FROM leaning l JOIN actor a ON a.id = l.actor_id
		WHERE l.workspace_id = ? AND l.subject = ? AND l.subject_id = ? ORDER BY l.created_at, l.id`, ws, subjectApproval, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []apLeaning
	for rows.Next() {
		var l apLeaning
		if err := rows.Scan(&l.ID, &l.Actor, &l.Handle, &l.Lean, &l.Line, &l.At); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// withShared adds an approval wait's shares to who owes it: the parties
// shared with to approve owe it besides those its edges name.
func withShared(n Named, shares []apShare) Named {
	n.Shared = shares
	if guardApprovalShareOwes.Off() {
		return n
	}
	for _, s := range shares {
		if s.Level != levelApprove {
			continue
		}
		if len(n.Parties) == 0 {
			n.Parties = []string{n.By.Party}
		}
		if !contains(n.Parties, s.Party) {
			n.Parties = append(n.Parties, s.Party)
		}
	}
	return n
}

// names reports whether party (a handle or role:<label>) names m.
func names(party string, m *member) bool {
	if m == nil {
		return false
	}
	if label, ok := strings.CutPrefix(party, partyRole); ok {
		return m.holds(label)
	}
	return party == m.Handle
}

// sharedAt is the share at level that names m, or nil.
func sharedAt(n Named, level string, m *member) *apShare {
	for i, s := range n.Shared {
		if s.Level == level && names(s.Party, m) {
			return &n.Shared[i]
		}
	}
	return nil
}

// approvalWeighInOnly reports whether m reaches the approval only through
// a weigh-in share: one names them, and they do not owe it.
func approvalWeighInOnly(n Named, m *member) bool {
	if guardApprovalWeighInOnly.Off() || m == nil || sharedAt(n, levelWeighIn, m) == nil {
		return false
	}
	return !owes(n, m)
}

// weighInParties lists the parties asked to weigh in, in share order.
func weighInParties(n Named) []string {
	out := []string{}
	for _, s := range n.Shared {
		if s.Level == levelWeighIn {
			out = append(out, s.Party)
		}
	}
	return out
}

// owingParties lists every party that owes the approval.
func owingParties(n Named) []string {
	if len(n.Parties) == 0 {
		return []string{n.By.Party}
	}
	return slices.Clone(n.Parties)
}

// approvalTarget is approval.share's and approval.lean's: the ticket, its
// open approval wait, who owes it, the members and the caller.
type approvalTarget struct {
	w     *Wait
	named Named
	cfg   *workflow.Config
	mems  []*member
	me    *member
	added []string
	up    []string
}

// loadApproval loads the ticket's open approval wait; 422 when it has none.
func loadApproval(c *core.Cmd, key string) (*approvalTarget, error) {
	ref, err := ticket.LoadRef(c, key)
	if err != nil {
		return nil, err
	}
	ws, err := list(c.Ctx, c.Q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.kind = ? AND w.state = 'open'",
		c.WS, ref.ID, KindApproval)
	if err != nil {
		return nil, err
	}
	if len(ws) == 0 {
		p := problem.InvalidReference(fmt.Sprintf("%s waits on no approval: only an open approval is shared or leaned on.", key),
			"Nothing to do: ticket.get names its open waits.")
		p.Field = "key"
		return nil, p
	}
	w := &ws[0]
	c.SetTarget(ObjectType, w.ID, "Wait "+w.ID)
	t := &approvalTarget{w: w}
	if t.named, err = approvalNamed(c.Ctx, c.Q, c.WS, w); err != nil {
		return nil, err
	}
	if t.cfg, err = configFor(c, w.TicketID); err != nil {
		return nil, err
	}
	if t.mems, err = loadMembers(c.Ctx, c.Q, c.WS); err != nil {
		return nil, err
	}
	for _, m := range t.mems {
		if m.ID == c.Actor.ID {
			t.me = m
		}
	}
	return t, nil
}

// approvalNamed is who owes approval wait w, with its shares.
func approvalNamed(ctx context.Context, q store.Queryer, ws int64, w *Wait) (Named, error) {
	named, err := resolve(ctx, q, ws, []Wait{*w})
	if err != nil {
		return Named{}, err
	}
	return named[w.ID], nil
}

// sentIt reports whether the caller sent the ticket for approval: the
// mover it is owed to, or the person it stores as having asked.
func (t *approvalTarget) sentIt(c *core.Cmd) (bool, error) {
	if t.w.OwedTo == c.Actor.ID {
		return true, nil
	}
	asker := t.w.OwedBy
	if asker == "" {
		var err error
		if asker, err = enteredAsker(c.Ctx, c.Q, c.WS, t.w.ID); err != nil {
			return false, err
		}
	}
	return asker == partyActor+c.Actor.ID, nil
}

// whoMayShare names those who may share the approval: whom it is owed by
// and whoever sent it.
func (t *approvalTarget) whoMayShare() problem.WhoCan {
	who := problem.WhoCan{Actors: slices.Clone(t.named.By.Actors)}
	for _, m := range t.mems {
		if m.ID == t.w.OwedTo && !contains(who.Actors, m.Handle) {
			who.Actors = append(who.Actors, m.Handle)
		}
	}
	for _, p := range owingParties(t.named) {
		if label, ok := strings.CutPrefix(p, partyRole); ok {
			who.Roles = append(who.Roles, label)
		}
	}
	return who
}

// edgeRoles lists the allowed_roles of each approving edge out of the
// approval's state that names roles.
func (t *approvalTarget) edgeRoles() [][]string {
	var out [][]string
	for _, e := range t.cfg.ApprovingEdges(t.w.Target) {
		if len(e.Guards.AllowedRoles) > 0 {
			out = append(out, e.Guards.AllowedRoles)
		}
	}
	return out
}

// mayApprove says why the person or role entry may not make the moves the
// approval waits on: "" when they may. A person must be one who acts (the
// approval is a person's) and be admitted by every approving edge that
// names roles; a role must be one each such edge names; the arcs
// approvers approve an arc's plan.
func (t *approvalTarget) mayApprove(entry string) string {
	state := t.cfg.StateLabel(t.w.Target)
	arcs := t.w.OwedBy == partyArcsApprovers
	if label, isRole := strings.CutPrefix(entry, partyRole); isRole {
		if arcs {
			return fmt.Sprintf("The arcs approvers approve %s, not a role.", t.w.TicketKey)
		}
		for _, roles := range t.edgeRoles() {
			if !contains(roles, label) {
				return fmt.Sprintf("A move out of %s is %s's; %s may not make it.", state, strings.Join(roles, " or "), entry)
			}
		}
		for _, m := range t.mems {
			if m.Kind == core.KindHuman && m.acts() && m.holds(label) {
				return ""
			}
		}
		return fmt.Sprintf("No person who can write holds the role %s, and only a person approves.", label)
	}
	for _, m := range t.mems {
		if m.Handle != entry {
			continue
		}
		switch {
		case arcs && !m.approvesArcs():
			return fmt.Sprintf("%s does not approve arcs: the arcs approvers approve %s.", entry, t.w.TicketKey)
		case arcs:
		default:
			for _, roles := range t.edgeRoles() {
				if !slices.ContainsFunc(roles, m.holds) {
					return fmt.Sprintf("A move out of %s is %s's; %s holds none of them.", state, strings.Join(roles, " or "), entry)
				}
			}
		}
	}
	return ""
}

// whoMayApprove names who may make the move: its roles, else the people
// who may.
func (t *approvalTarget) whoMayApprove() problem.WhoCan {
	if er := t.edgeRoles(); t.w.OwedBy != partyArcsApprovers && len(er) > 0 {
		var roles []string
		for _, rs := range er {
			for _, r := range rs {
				if !contains(roles, r) {
					roles = append(roles, r)
				}
			}
		}
		return problem.WhoCan{Actors: []string{}, Roles: roles}
	}
	who := problem.WhoCan{Actors: []string{}}
	for _, m := range t.mems {
		if m.Kind == core.KindHuman && m.acts() && (t.w.OwedBy != partyArcsApprovers || m.approvesArcs()) {
			who.Actors = append(who.Actors, m.Handle)
		}
	}
	return who
}

// shareEntryFault says why entry is no one to share with: not a person or
// a role held by a member who can write; "" when it is.
func shareEntryFault(entry string, mems []*member) (string, string) {
	if label, ok := strings.CutPrefix(entry, partyRole); ok {
		for _, m := range mems {
			if m.acts() && m.holds(label) {
				return "", ""
			}
		}
		return problem.CodeNoEligibleAnswerer, fmt.Sprintf("No member who can write holds the role %s.", label)
	}
	for _, m := range mems {
		if m.Handle != entry {
			continue
		}
		switch {
		case m.Kind != core.KindHuman:
			return problem.CodeValidationFailed, fmt.Sprintf("%s is an agent: share with people and roles; an agent is asked through a role it holds.", entry)
		case !m.acts():
			return problem.CodeNoEligibleAnswerer, fmt.Sprintf("%s cannot write: a viewer, or a disabled person.", entry)
		}
		return "", ""
	}
	return problem.CodeNotMember, fmt.Sprintf("%s is not a member of the workspace.", entry)
}

// approvalSharedPayload is approval.shared: whom the share added, at
// which level, and who owes it after.
type approvalSharedPayload struct {
	Ticket string   `json:"ticket"`
	Wait   string   `json:"wait"`
	State  string   `json:"state"`
	To     []string `json:"to"`
	Level  string   `json:"level"`
	OwedBy []string `json:"owed_by"`
}

// approvalLeanedPayload is approval.leaned.
type approvalLeanedPayload struct {
	Ticket string `json:"ticket"`
	Wait   string `json:"wait"`
	Lean   string `json:"lean"`
	Line   string `json:"line,omitempty"`
}

func approvalShareHandler() core.Write[api.ApprovalShareIn, approvalTarget, api.ApprovalShareOut] {
	return core.Write[api.ApprovalShareIn, approvalTarget, api.ApprovalShareOut]{
		Load: func(c *core.Cmd, in *api.ApprovalShareIn) (*approvalTarget, error) { return loadApproval(c, in.Key) },
		// Whom it is owed by, whoever sent it for approval, or an admin.
		Authorize: func(c *core.Cmd, in *api.ApprovalShareIn, t *approvalTarget) error {
			if guardApprovalShareWho.Off() || owes(t.named, t.me) || t.me != nil && t.me.Kind == core.KindHuman && t.me.Access == "admin" {
				return nil
			}
			sent, err := t.sentIt(c)
			if err != nil || sent {
				return err
			}
			return c.Refuse(problem.NotWaitParty(fmt.Sprintf("%s's approval is shared by whom it is owed by, whoever sent it for approval or an admin; %s is none of them.",
				t.w.TicketKey, c.Actor.Handle), t.whoMayShare()))
		},
		Rules: func(c *core.Cmd, in *api.ApprovalShareIn, t *approvalTarget, v *core.Violations) {
			approvalShareRules(&in.Body, t, v)
		},
		Apply: func(c *core.Cmd, in *api.ApprovalShareIn, t *approvalTarget) (*api.ApprovalShareOut, error) {
			return approvalShareApply(c, &in.Body, t)
		},
	}
}

// approvalShareRules checks whom the share names and works out whom it
// adds: each a person who can write or a role such a member holds; to
// approve, each one who may already make the move. One who owes it
// already, or already weighs in, is left out; a weigh-in shared to
// approve comes to owe it.
func approvalShareRules(b *api.ApprovalShareBody, t *approvalTarget, v *core.Violations) {
	weigh := weighInParties(t.named)
	owing := owingParties(t.named)
	for i, e := range b.To {
		field := fmt.Sprintf("to[%d]", i)
		if code, detail := shareEntryFault(e, t.mems); code != "" {
			p := problem.New(code, detail, "Share it with a person who can write, or a role such a member holds.")
			p.Field = field
			v.Add(p)
			continue
		}
		var m *member
		for _, x := range t.mems {
			if x.Handle == e {
				m = x
			}
		}
		owesIt := contains(owing, e) || m != nil && owes(t.named, m)
		if b.Level == levelApprove && !owesIt && !guardApprovalShareMay.Off() {
			if why := t.mayApprove(e); why != "" {
				p := problem.New(problem.CodeNoEligibleAnswerer, why+" Sharing never widens who may approve.",
					"Share it to approve with someone who may make the move, or ask them to weigh in.")
				p.Field = field
				who := t.whoMayApprove()
				p.WhoCan = &who
				v.Add(p)
				continue
			}
		}
		switch {
		case owesIt:
		case b.Level == levelWeighIn && contains(weigh, e):
		case b.Level == levelWeighIn:
			t.added = append(t.added, e)
		default:
			if contains(weigh, e) {
				t.up = append(t.up, e)
			}
			t.added = append(t.added, e)
		}
	}
	if n := len(t.named.Shared) - len(t.up) + len(t.added); len(t.added) > 0 && n > maxApprovalShares {
		p := problem.New(problem.CodeValidationFailed, fmt.Sprintf("%s's approval would be shared with %d; at most %d.", t.w.TicketKey, n, maxApprovalShares),
			"Share it with a role instead of each of its holders.")
		p.Field = "to"
		v.Add(p)
	}
}

func approvalShareApply(c *core.Cmd, b *api.ApprovalShareBody, t *approvalTarget) (*api.ApprovalShareOut, error) {
	w := t.w
	out := &api.ApprovalShareOut{Ticket: w.TicketKey, Wait: w.ID, Added: []string{}}
	if len(t.added) > 0 {
		shares := slices.Clone(t.named.Shared)
		for _, e := range t.added {
			i := slices.IndexFunc(shares, func(s apShare) bool { return s.Party == e })
			if i >= 0 {
				shares[i].Level = b.Level
			} else {
				shares = append(shares, apShare{Party: e, Level: b.Level, By: c.Actor.ID, ByHandle: c.Actor.Handle, At: c.Now})
			}
		}
		after := withShared(t.named, shares)
		audience := owedTo(w)
		for _, e := range t.added {
			a, err := partyAudience(c.Ctx, c.Q, c.WS, e)
			if err != nil {
				return nil, err
			}
			audience = append(audience, a...)
		}
		seq, err := c.Emit(core.EventIn{Type: EventApprovalShared, ObjectType: ObjectType, ObjectID: w.ID, VersionAfter: w.Version,
			TicketIDs: []string{w.TicketID}, Audience: audience,
			Payload: approvalSharedPayload{Ticket: w.TicketKey, Wait: w.ID, State: w.Target, To: t.added, Level: b.Level, OwedBy: owingParties(after)}})
		if err != nil {
			return nil, err
		}
		// The event names the ticket, so it raises its updated_seq, as a
		// decision's and an entry's do: a changed_since_seq scan finds it.
		if !guardApprovalTouch.Off() {
			if err := ticket.Touch(c, w.TicketID, seq, false); err != nil {
				return nil, err
			}
		}
		for _, e := range t.added {
			if contains(t.up, e) {
				_, err = c.Q.ExecContext(c.Ctx, `UPDATE shared_with SET level = ?, shared_by = ?, version = version + 1, updated_at = ?, updated_by = ?
					WHERE workspace_id = ? AND subject = ? AND subject_id = ? AND party = ?`,
					b.Level, c.Actor.ID, c.Now, c.Actor.ID, c.WS, subjectApproval, w.ID, e)
			} else {
				_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO shared_with (workspace_id, subject, subject_id, party, level, shared_by, by_kind, confirm,
					created_at, created_by, created_seq, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?, ?, ?)`,
					c.WS, subjectApproval, w.ID, e, b.Level, c.Actor.ID, c.Now, c.Actor.ID, seq, c.Now, c.Actor.ID)
			}
			if err != nil {
				return nil, err
			}
		}
		t.named = after
		out.Added, out.EventSeq = t.added, seq
	}
	out.OwedBy = owingParties(t.named)
	out.WeighsIn = weighInParties(t.named)
	return out, nil
}

// approval.lean

func approvalLeanHandler() core.Write[api.ApprovalLeanIn, approvalTarget, api.ApprovalLeanOut] {
	return core.Write[api.ApprovalLeanIn, approvalTarget, api.ApprovalLeanOut]{
		Load: func(c *core.Cmd, in *api.ApprovalLeanIn) (*approvalTarget, error) { return loadApproval(c, in.Key) },
		// Someone asked to weigh in, and only that: whoever owes it
		// decides, and leans no further.
		Authorize: func(c *core.Cmd, in *api.ApprovalLeanIn, t *approvalTarget) error {
			if approvalWeighInOnly(t.named, t.me) {
				return nil
			}
			weigh := weighInParties(t.named)
			who := problem.WhoCan{Actors: []string{}}
			for _, p := range weigh {
				if label, ok := strings.CutPrefix(p, partyRole); ok {
					who.Roles = append(who.Roles, label)
				} else {
					who.Actors = append(who.Actors, p)
				}
			}
			if len(weigh) == 0 {
				return c.Refuse(problem.NotWaitParty(fmt.Sprintf("%s's approval asks no one to weigh in; whom it is owed by may share it to ask someone's view.", t.w.TicketKey), who))
			}
			return c.Refuse(problem.NotWaitParty(fmt.Sprintf("%s's approval asks %s to weigh in; %s is not one of them.", t.w.TicketKey, strings.Join(weigh, ", "), c.Actor.Handle), who))
		},
		Apply: func(c *core.Cmd, in *api.ApprovalLeanIn, t *approvalTarget) (*api.ApprovalLeanOut, error) {
			return approvalLeanApply(c, &in.Body, t)
		},
	}
}

func approvalLeanApply(c *core.Cmd, b *api.ApprovalLeanBody, t *approvalTarget) (*api.ApprovalLeanOut, error) {
	w := t.w
	out := &api.ApprovalLeanOut{Ticket: w.TicketKey, Lean: b.Lean}
	list, err := approvalLeanings(c.Ctx, c.Q, c.WS, w.ID)
	if err != nil {
		return nil, err
	}
	var prev *apLeaning
	for i, l := range list {
		if l.Actor == c.Actor.ID {
			prev = &list[i]
		}
	}
	// The leaning the caller holds already is not recorded again (BAT-209).
	if prev != nil && prev.Lean == b.Lean && prev.Line == b.Line && !guardApprovalLeanUnchanged.Off() {
		out.Unchanged = true
		return out, nil
	}
	seq, err := c.Emit(core.EventIn{Type: EventApprovalLeaned, ObjectType: ObjectType, ObjectID: w.ID, VersionAfter: w.Version,
		TicketIDs: []string{w.TicketID}, Audience: owedTo(w),
		Payload: approvalLeanedPayload{Ticket: w.TicketKey, Wait: w.ID, Lean: b.Lean, Line: b.Line}})
	if err != nil {
		return nil, err
	}
	if !guardApprovalTouch.Off() {
		if err := ticket.Touch(c, w.TicketID, seq, false); err != nil {
			return nil, err
		}
	}
	if prev != nil {
		out.Replaced = prev.Lean
		_, err = c.Q.ExecContext(c.Ctx, `UPDATE leaning SET option_key = ?, line = ?, seq = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ?`, b.Lean, b.Line, seq, c.Now, c.Actor.ID, c.WS, prev.ID)
	} else {
		_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO leaning (id, workspace_id, subject, subject_id, actor_id, option_key, line, seq, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, clock.NewID(ApprovalLeaningIDPrefix), c.WS, subjectApproval, w.ID, c.Actor.ID, b.Lean, b.Line, seq,
			c.Now, c.Actor.ID, c.Now, c.Actor.ID)
	}
	if err != nil {
		return nil, err
	}
	out.EventSeq = seq
	return out, nil
}

// WeighInOnly is ticket.transition's 403 weigh_in_only (R406 part 4): a
// move along an approving edge out of state to to, by someone whose only link
// to the ticket's open approval wait is a weigh-in share.
func (source) WeighInOnly(c *core.Cmd, ticketID, state, to string) (*problem.Problem, error) {
	w, n, only, err := approvalWeighIns(c.Ctx, c.Q, c.WS, ticketID, state, to)
	if err != nil || !slices.ContainsFunc(only, func(m *member) bool { return m.ID == c.Actor.ID }) {
		return nil, err
	}
	who := problem.WhoCan{Actors: slices.Clone(n.By.Actors)}
	for _, p := range owingParties(n) {
		if label, ok := strings.CutPrefix(p, partyRole); ok {
			who.Roles = append(who.Roles, label)
		} else if !contains(who.Actors, p) && p != partyAnyHuman {
			who.Actors = append(who.Actors, p)
		}
	}
	p := problem.New(problem.CodeWeighInOnly, fmt.Sprintf("%s's approval asks %s to weigh in, not to make the move: lean to approve or send back with a line on why, and %s decides.",
		w.TicketKey, c.Actor.Handle, strings.Join(owingParties(n), ", ")), "Send approval.lean with approve or send_back and a line on why.")
	p.WhoCan = &who
	return p, nil
}

// WeighInOnlyActors are the actors WeighInOnly refuses a move along an
// approving edge of ticketID out of state to to, read without a command:
// needs.get's may_take leaves them out (ticket.CoordinatorApproveCheck).
func (source) WeighInOnlyActors(ctx context.Context, q store.Queryer, ws int64, ticketID, state, to string) ([]string, error) {
	_, _, only, err := approvalWeighIns(ctx, q, ws, ticketID, state, to)
	var ids []string
	for _, m := range only {
		ids = append(ids, m.ID)
	}
	return ids, err
}

// approvalWeighIns reads ticketID's open approval wait out of state, when
// to is along one of its approving edges, and the members who reach it
// only through a weigh-in share (approvalWeighInOnly); none otherwise.
func approvalWeighIns(ctx context.Context, q store.Queryer, ws int64, ticketID, state, to string) (*Wait, Named, []*member, error) {
	waits, err := list(ctx, q, "SELECT "+columns+from+" WHERE w.workspace_id = ? AND w.ticket_id = ? AND w.kind = ? AND w.state = 'open' AND w.target = ?",
		ws, ticketID, KindApproval, state)
	if err != nil || len(waits) == 0 {
		return nil, Named{}, nil, err
	}
	w := &waits[0]
	cfg, err := configForTicket(ctx, q, ws, ticketID)
	if err != nil {
		return nil, Named{}, nil, err
	}
	if !slices.ContainsFunc(cfg.ApprovingEdges(state), func(e workflow.Transition) bool { return e.To == to }) {
		return nil, Named{}, nil, nil
	}
	n, err := approvalNamed(ctx, q, ws, w)
	if err != nil || len(n.Shared) == 0 {
		return nil, Named{}, nil, err
	}
	mems, err := loadMembers(ctx, q, ws)
	if err != nil {
		return nil, Named{}, nil, err
	}
	var only []*member
	for _, m := range mems {
		if approvalWeighInOnly(n, m) {
			only = append(only, m)
		}
	}
	return w, n, only, nil
}

// sharesView is wait.get's shares of an approval wait.
func sharesView(n Named) []api.ApprovalShare {
	var out []api.ApprovalShare
	for _, s := range n.Shared {
		out = append(out, api.ApprovalShare{To: s.Party, Level: s.Level, By: s.ByHandle, At: s.At})
	}
	return out
}

// Approval is ticket.get's approval part (R406 part 4): the ticket's
// oldest open approval wait, who owes it whole, its shares and its
// leanings, as wait.get gives them; nil when it has none.
func (source) Approval(ctx context.Context, q store.Queryer, ws int64, ticketID string) (*api.CurrentApproval, error) {
	open, named, err := openApprovals(ctx, q, ws, []string{ticketID})
	if err != nil || len(open) == 0 {
		return nil, err
	}
	w, n := &open[0], named[open[0].ID]
	ls, err := approvalLeanings(ctx, q, ws, w.ID)
	if err != nil {
		return nil, err
	}
	return &api.CurrentApproval{Wait: w.ID, OwedBy: api.OwedBy{Party: n.By.Party, Actors: n.By.Actors, Parties: n.By.Parties}, AskedBy: n.AskedBy,
		Shared: sharesView(n), Leanings: leaningsView(ls)}, nil
}

// ApprovalParties gives, by ticket id, the party the approval that Approval
// reads is owed by, for a page of tickets at once (BAT-293).
func (source) ApprovalParties(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) (map[string]string, error) {
	open, named, err := openApprovals(ctx, q, ws, ticketIDs)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, w := range open {
		out[w.TicketID] = named[w.ID].By.Party
	}
	return out, nil
}

// openApprovals lists the oldest open approval wait of each ticket named
// that has one, and names who owes each, by the wait's id. It starts at the
// tickets, each by its id (ticket.fromArcs says why), then their waits.
func openApprovals(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) ([]Wait, map[string]Named, error) {
	if len(ticketIDs) == 0 || guardApprovalInView.Off() {
		return nil, nil, nil
	}
	args := []any{ws}
	for _, id := range ticketIDs {
		args = append(args, id)
	}
	open, err := list(ctx, q, "SELECT "+columns+" FROM ticket t CROSS JOIN wait w JOIN workspace ws ON ws.id = w.workspace_id"+
		" WHERE +t.workspace_id = ? AND t.id IN ("+placeholders(len(ticketIDs))+") AND w.workspace_id = t.workspace_id AND w.ticket_id = t.id"+
		" AND w.state = 'open' AND w.kind = ? ORDER BY w.created_seq, w.id", append(args, KindApproval)...)
	if err != nil {
		return nil, nil, err
	}
	seen := map[string]bool{}
	open = slices.DeleteFunc(open, func(w Wait) bool {
		later := seen[w.TicketID]
		seen[w.TicketID] = true
		return later
	})
	if len(open) == 0 {
		return nil, nil, nil
	}
	named, err := resolve(ctx, q, ws, open)
	return open, named, err
}

// leaningsView is wait.get's leanings of an approval wait.
func leaningsView(list []apLeaning) []api.ApprovalLeaning {
	var out []api.ApprovalLeaning
	for _, l := range list {
		out = append(out, api.ApprovalLeaning{By: l.Handle, Lean: l.Lean, Line: l.Line, At: l.At})
	}
	return out
}
