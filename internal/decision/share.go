package decision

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
	"baton/internal/workflow"
)

// Sharing (R406 part 4). Whoever a decision reaches (a person it asks, or
// its delegate), its raiser and an admin may share it with people and
// roles, at one of two levels:
//
//   - decide: each becomes one it asks (an addressee), checked as raise
//     checks one (it must be able to answer the kind, refused 422
//     no_eligible_answerer naming who may), at most 10 in all. With
//     confirm, a person's share makes the sharer ratify the answer anyone
//     else gives, human-backed or not, and its waits stay open until the
//     sharer ratifies or overrides it ("they choose, I confirm").
//   - weigh_in: each leans toward an option with a line on why, or
//     toward Other with their own words (decision.lean; R422), one
//     leaning per person, replaced until the decision
//     is answered, when the leanings close and the answer's event lists
//     them. Someone whose only link to it is a weigh-in may not answer it
//     (403 weigh_in_only); anyone it asks answers as before.
//
// Sharing grants nothing the kind refuses, so neither op is on the
// human-only floor. A party is shared with once per decision; a weigh-in
// shared to decide becomes one it asks. Shares and leanings live in
// shared_with and leaning, keyed by subject, which approvals share.

var (
	guardShareWho = guard.Declare("share_who",
		"anyone who can write shares a decision, not only its raiser, a person it asks, its delegate or an admin")
	guardShareDecide = guard.Declare("share_decide",
		"a share to decide records the share but asks no one more, so those it names neither count it nor answer it as asked")
	guardWeighInOnly = guard.Declare("weigh_in_only",
		"someone asked only to weigh in answers a decision whenever the kind admits them, as if the share asked them to decide")
	guardLeanClosed = guard.Declare("lean_closed",
		"a leaning is taken after the decision is answered, so the leanings the decider saw change after the answer")
	guardConfirmRatifies = guard.Declare("confirm_ratifies",
		"a share with confirm leaves a person's answer unratified, so the sharer never confirms what the others chose")
	guardLeanRow = guard.Declare("lean_row",
		"a person asked to weigh in gets no Decide row, so nobody sees they are asked their view")
	guardCardShares = guard.Declare("card_shares",
		"a card keeps every share and leaning whole, so a decision shared with many, each leaning with a line, passes 8 KB")
	guardReplayShares = guard.Declare("replay_shares",
		"replay leaves the shares out, so a share whose row its events do not say goes unseen")
	guardReplayLeanings = guard.Declare("replay_leanings",
		"replay leaves the leanings out, so a leaning whose option, line or words its event does not say goes unseen")
	guardWeighInEscalated = guard.Declare("weigh_in_escalated",
		"an admin asked to weigh in is refused an answer after escalation too, so if they are the only admin, escalation cannot settle it")
	guardConfirmAdds = guard.Declare("confirm_adds",
		"a share to decide with confirm that asks no one new answers 200 and stores no confirm, so the sharer's confirm is dropped unsaid")
)

// The subjects and levels a share has.
const (
	subjectDecision = "decision"
	levelDecide     = "decide"
	levelWeighIn    = "weigh_in"
)

// The share's and the leaning's events.
const (
	EventShared = "decision.shared"
	EventLeaned = "decision.leaned"
)

// LeaningIDPrefix prefixes a leaning's id.
const LeaningIDPrefix = "dl"

// share is one share of a decision as stored, with the sharer's handle.
type share struct {
	Party, Level, By, ByHandle string
	ByKind, Confirm            bool
	At, Seq                    int64
}

// leaning is one person's leaning as stored, with their handle: an
// option and a line, or Other's words with no option (R422).
type leaning struct {
	ID, Actor, Handle, Option, Line, Other string
	At, Seq                                int64
}

// withShares reads the shares and leanings of list's decisions, all of
// workspace ws, into each.
func withShares(ctx context.Context, q store.Queryer, ws int64, list ...*row) error {
	if len(list) == 0 {
		return nil
	}
	by := map[string]*row{}
	ids := make([]any, 0, len(list)+2)
	ids = append(ids, ws, subjectDecision)
	for _, d := range list {
		by[d.ID] = d
		d.Shares, d.Leanings = nil, nil
		ids = append(ids, d.ID)
	}
	in := placeholders(len(list))
	rows, err := q.QueryContext(ctx, `SELECT s.subject_id, s.party, s.level, s.shared_by, COALESCE(a.handle, ''), s.by_kind, s.confirm, s.created_at, s.created_seq
		FROM shared_with s LEFT JOIN actor a ON a.id = s.shared_by
		WHERE s.workspace_id = ? AND s.subject = ? AND s.subject_id IN (`+in+`) ORDER BY s.created_seq, s.party`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var s share
		var byKind, confirm int64
		if err := rows.Scan(&id, &s.Party, &s.Level, &s.By, &s.ByHandle, &byKind, &confirm, &s.At, &s.Seq); err != nil {
			return err
		}
		s.ByKind, s.Confirm = byKind == 1, confirm == 1
		by[id].Shares = append(by[id].Shares, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	lr, err := q.QueryContext(ctx, `SELECT l.subject_id, l.id, l.actor_id, a.handle, COALESCE(l.option_key, ''), l.line, l.other, l.updated_at, l.seq
		FROM leaning l JOIN actor a ON a.id = l.actor_id
		WHERE l.workspace_id = ? AND l.subject = ? AND l.subject_id IN (`+in+`) ORDER BY l.created_at, l.id`, ids...)
	if err != nil {
		return err
	}
	defer lr.Close()
	for lr.Next() {
		var id string
		var l leaning
		if err := lr.Scan(&id, &l.ID, &l.Actor, &l.Handle, &l.Option, &l.Line, &l.Other, &l.At, &l.Seq); err != nil {
			return err
		}
		by[id].Leanings = append(by[id].Leanings, l)
	}
	return lr.Err()
}

// weighsIn lists the parties asked to weigh in, in share order.
func (d *row) weighsIn() []string {
	var out []string
	for _, s := range d.Shares {
		if s.Level == levelWeighIn {
			out = append(out, s.Party)
		}
	}
	return out
}

// leaned reports whether actor has a leaning on the decision.
func (d *row) leaned(actor string) bool {
	return slices.ContainsFunc(d.Leanings, func(l leaning) bool { return l.Actor == actor })
}

// confirmer is the share with confirm whose sharer ratifies the answer:
// the first one; nil when none asks it.
func (d *row) confirmer() *share {
	for i, s := range d.Shares {
		if s.Level == levelDecide && s.Confirm {
			return &d.Shares[i]
		}
	}
	return nil
}

// weighInOnly reports whether the parties names matches reach d only
// through a weigh-in: a weigh-in share names them, and nobody it asks (a
// handle, a role they hold, any_human for a person the kind's authority
// admits) or its delegate does, and escalation does not let them answer
// (escalated: an admin once d has escalated; R406 part 1 keeps escalation
// as it is). A weigh-in narrows only the path where others may answer.
// person is a person the authority admits: one it does not, shared to
// weigh in on a decision asked of any_human, weighs in (R427).
func weighInOnly(d *row, names func(string) bool, person, escalated bool) bool {
	if guardWeighInOnly.Off() || !slices.ContainsFunc(d.weighsIn(), names) {
		return false
	}
	if escalated && !guardWeighInEscalated.Off() {
		return false
	}
	for _, a := range d.to() {
		if names(a) || a == anyHuman && person {
			return false
		}
	}
	return d.DelegatedTo == "" || !names(d.DelegatedTo)
}

// escalatedAdmin reports whether escalation lets m answer d whatever a
// weigh-in says: d has escalated and m is an admin, a person who writes,
// whom the authority then admits (humanMay) and R50 never refuses
// (othersMay).
func escalatedAdmin(d *row, m *member) bool {
	return d.EscalatedAt > 0 && m != nil && m.Kind == core.KindHuman && m.writes() && m.Access == "admin" && !guardEscalateAdmins.Off()
}

// weighInOnly is the caller's: asked to weigh in, not asked to decide, and
// no admin of an escalated decision.
func (j *judge) weighInOnly() bool {
	return weighInOnly(j.d, j.names, j.admitted(), j.human() && escalatedAdmin(j.d, j.me))
}

// asksWeighInOnly is the caller's leaning right: asked to weigh in and not
// asked to decide. An admin escalation lets answer may still lean.
func (j *judge) asksWeighInOnly() bool { return weighInOnly(j.d, j.names, j.admitted(), false) }

// admitted reports whether the caller is a person the kind's authority
// admits before any escalation: one whom any_human asks.
func (j *judge) admitted() bool { return j.human() && j.auth.humanMay(j.me, false) }

// weighInRefusal is 403 weigh_in_only, naming who decides, recorded in
// the security-event stream.
func (j *judge) weighInRefusal() error {
	who := j.whoCan()
	p := problem.New(problem.CodeWeighInOnly, fmt.Sprintf("%s asks %s to weigh in, not to answer: lean toward an option with a line on why, or toward Other in your own words, and %s decides.",
		j.d.Key(), j.c.Actor.Handle, core.AndList(j.d.to())), "Send decision.lean with the option and a line on why, or with other and your own words.")
	p.WhoCan = &who
	return j.c.Refuse(p)
}

// sharedPayload is decision.shared: whom the share added, at which level,
// whether the sharer confirms, and everyone it then asks.
type sharedPayload struct {
	Key        string   `json:"key"`
	To         []string `json:"to"`
	Level      string   `json:"level"`
	Confirm    bool     `json:"confirm,omitempty"`
	Addressees []string `json:"addressees"`
}

// leanedPayload is decision.leaned: the option and the line on why, or
// Other's words (R422).
type leanedPayload struct {
	Key    string `json:"key"`
	Option string `json:"option,omitempty"`
	Line   string `json:"line,omitempty"`
	Other  string `json:"other,omitempty"`
}

// mayShare reports whether the caller may share the decision: its raiser,
// a person who can write and whom it asks (or any person, asked of
// any_human) or who is its delegate, or an admin.
func (j *judge) mayShare() bool {
	d := j.d
	if d.RaisedBy == j.c.Actor.ID || guardShareWho.Off() {
		return true
	}
	if !j.human() || j.me == nil || !j.me.writes() {
		return false
	}
	return j.me.Access == "admin" || j.addressed() || slices.Contains(d.to(), anyHuman) || d.DelegatedTo != "" && j.names(d.DelegatedTo)
}

// shareFault says why entry is no one to share with: not a person or a
// role held by a member who can write; "" when it is.
func shareFault(entry string, mems []*member) (string, string) {
	if label, ok := strings.CutPrefix(entry, rolePrefix); ok {
		for _, m := range mems {
			if m.writes() && m.holds(label) {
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
		case !m.writes():
			return problem.CodeNoEligibleAnswerer, fmt.Sprintf("%s cannot write: a viewer, or a disabled person.", entry)
		}
		return "", ""
	}
	return problem.CodeNotMember, fmt.Sprintf("%s is not a member of the workspace.", entry)
}

// shareTarget is decision.share's: the decision, and what the share adds.
type shareTarget struct {
	*lifeTarget
	added    []string // the parties added at the level
	upgraded []string // weigh-ins shared to decide
	to       []string // whom it asks after the share
}

func shareHandler() core.Write[api.DecisionShareIn, shareTarget, api.DecisionShareOut] {
	return core.Write[api.DecisionShareIn, shareTarget, api.DecisionShareOut]{
		Load: func(c *core.Cmd, in *api.DecisionShareIn) (*shareTarget, error) {
			t, err := loadLife(c, in.Key)
			if err != nil {
				return nil, err
			}
			return &shareTarget{lifeTarget: t}, nil
		},
		Authorize: func(c *core.Cmd, in *api.DecisionShareIn, t *shareTarget) error {
			if t.j.mayShare() {
				return nil
			}
			return notRaiser(c, t.d, "a person it asks, its delegate or an admin shares")
		},
		Rules: func(c *core.Cmd, in *api.DecisionShareIn, t *shareTarget, v *core.Violations) {
			shareRules(c, &in.Body, t, v)
		},
		Version: func(c *core.Cmd, in *api.DecisionShareIn, t *shareTarget) error {
			if !t.d.pending() {
				return closedRefusal(c, &answerTarget{d: t.d, eff: t.eff})
			}
			return c.CheckVersion(in.Body.ExpectedVersion, t.d.Version, compactDecision(t.d))
		},
		Apply: func(c *core.Cmd, in *api.DecisionShareIn, t *shareTarget) (*api.DecisionShareOut, error) {
			return shareApply(c, &in.Body, t)
		},
	}
}

// shareRules checks whom the share names and works out whom it adds: each
// a person who can write or a role such a member holds, never the raiser;
// to decide, everyone it then asks may answer it, as raise checks them.
func shareRules(c *core.Cmd, b *api.DecisionShareBody, t *shareTarget, v *core.Violations) {
	d, mems := t.d, t.j.mems
	field := func(i int) string { return fmt.Sprintf("to[%d]", i) }
	if b.Confirm && b.Level != levelDecide {
		p := problem.New(problem.CodeValidationFailed, "confirm goes with level decide: the sharer ratifies the answer those shared with give.", "Send level decide, or leave confirm out.")
		p.Field = "confirm"
		v.Add(p)
	}
	if b.Confirm && !t.j.human() {
		v.Add(problem.HumanOnlyDecision(fmt.Sprintf("confirm makes the sharer ratify %s's answer, and ratifying is a person's; %s.", d.Key(), c.Actor.Describe()), t.j.whoCan()))
	}
	raiser := raiserHandle(mems, d.RaisedBy)
	weigh := d.weighsIn()
	to := slices.Clone(d.to())
	for i, e := range b.To {
		if code, detail := shareFault(e, mems); code != "" {
			p := problem.New(code, detail, "Share it with a person who can write, or a role such a member holds.")
			p.Field = field(i)
			v.Add(p)
			continue
		}
		if e == raiser {
			p := problem.New(problem.CodeValidationFailed, fmt.Sprintf("%s raised %s; share it with someone else.", e, d.Key()), "Leave the raiser out.")
			p.Field = field(i)
			v.Add(p)
			continue
		}
		switch {
		case slices.Contains(to, e):
			// Asked to decide already: nothing to add at either level.
		case b.Level == levelWeighIn && slices.Contains(weigh, e):
		case b.Level == levelWeighIn:
			t.added = append(t.added, e)
		default:
			if slices.Contains(weigh, e) {
				t.upgraded = append(t.upgraded, e)
			}
			t.added = append(t.added, e)
			if !guardShareDecide.Off() {
				to = append(to, e)
			}
		}
	}
	// I confirm ratifies the answer of someone the share asks: a share that
	// asks no one new has no one whose answer to confirm, and would store
	// nothing (review 38d, F5).
	if b.Confirm && b.Level == levelDecide && len(t.added) == 0 && v.Len() == 0 && !guardConfirmAdds.Off() {
		p := problem.New(problem.CodeConfirmAddsNoOne, fmt.Sprintf("Everyone named is asked %s already, so the share adds no one, and confirm needs someone new: you confirm the answer of someone the share asks.", d.Key()),
			fmt.Sprintf("Name someone %s does not ask yet, or share without confirm.", d.Key()))
		p.Field = "confirm"
		v.Add(p)
	}
	if b.Level == levelWeighIn && len(weigh)+len(t.added) > maxAddressees {
		p := problem.New(problem.CodeValidationFailed, fmt.Sprintf("%s would ask %d to weigh in; at most %d are asked.", d.Key(), len(weigh)+len(t.added), maxAddressees),
			"Share it with a role instead of each of its holders.")
		p.Field = "to"
		v.Add(p)
	}
	if b.Level != levelDecide || v.Len() > 0 {
		return
	}
	if len(to) > maxAddressees {
		p := problem.New(problem.CodeValidationFailed, fmt.Sprintf("%s would ask %d; a decision asks at most %d.", d.Key(), len(to), maxAddressees),
			"Share it with a role instead of each of its holders.")
		p.Field = "to"
		v.Add(p)
		return
	}
	// Everyone it then asks may answer it, under the authority it would
	// have (R406): a person added makes it human-only, so an agent asked
	// is named, as raise names one.
	a := effective(&t.sp.Config, d.Kind, to, mems)
	for _, e := range to {
		if p := addresseeMayNot(c, "to", a, e, d.RaisedBy, mems); p != nil {
			if i := slices.Index(b.To, e); i >= 0 {
				p.Field = field(i)
			}
			v.Add(p)
		}
	}
	t.to = to
}

func shareApply(c *core.Cmd, b *api.DecisionShareBody, t *shareTarget) (*api.DecisionShareOut, error) {
	d := t.d
	out := &api.DecisionShareOut{Added: []string{}}
	if len(t.added) > 0 {
		version := d.Version + 1
		if b.Level == levelDecide && t.to != nil {
			d.Addressees = t.to
			if len(d.Addressees) > 0 {
				d.Addressee = d.Addressees[0]
			}
		}
		// The new parties are the event's audience too.
		for _, e := range t.added {
			if !slices.ContainsFunc(d.Shares, func(s share) bool { return s.Party == e }) {
				d.Shares = append(d.Shares, share{Party: e, Level: b.Level})
			}
		}
		seq, err := emit(c, d, EventShared, version, nil, sharedPayload{Key: d.Key(), To: t.added, Level: b.Level, Confirm: b.Confirm,
			Addressees: d.to()})
		if err != nil {
			return nil, err
		}
		if b.Level == levelDecide {
			err = updateRequest(c, d, version)
		} else {
			err = bumpVersion(c, d, version)
		}
		if err != nil {
			return nil, err
		}
		for _, e := range t.added {
			if slices.Contains(t.upgraded, e) {
				_, err = c.Q.ExecContext(c.Ctx, `UPDATE shared_with SET level = ?, shared_by = ?, by_kind = 0, confirm = ?, version = version + 1, updated_at = ?, updated_by = ?
					WHERE workspace_id = ? AND subject = ? AND subject_id = ? AND party = ?`,
					levelDecide, c.Actor.ID, boolInt(b.Confirm), c.Now, c.Actor.ID, c.WS, subjectDecision, d.ID, e)
			} else {
				_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO shared_with (workspace_id, subject, subject_id, party, level, shared_by, by_kind, confirm,
					created_at, created_by, created_seq, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?)`,
					c.WS, subjectDecision, d.ID, e, b.Level, c.Actor.ID, boolInt(b.Confirm), c.Now, c.Actor.ID, seq, c.Now, c.Actor.ID)
			}
			if err != nil {
				return nil, err
			}
		}
		out.Added, out.EventSeq = t.added, seq
		if err := withShares(c.Ctx, c.Q, c.WS, d); err != nil {
			return nil, err
		}
	}
	out.Decision = refOf(d)
	out.Addressees = d.to()
	out.WeighsIn = append([]string{}, d.weighsIn()...)
	return out, nil
}

// bumpVersion stores a new version of d, nothing else changed.
func bumpVersion(c *core.Cmd, d *row, version int64) error {
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET version = ?, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
		version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
	if err := oneRow(res, err, d.Key()); err != nil {
		return err
	}
	d.Version = version
	return nil
}

// decision.lean

func leanHandler() core.Write[api.DecisionLeanIn, lifeTarget, api.DecisionLeanOut] {
	return core.Write[api.DecisionLeanIn, lifeTarget, api.DecisionLeanOut]{
		Load: func(c *core.Cmd, in *api.DecisionLeanIn) (*lifeTarget, error) { return loadLife(c, in.Key) },
		// Someone asked to weigh in, and only that: whoever it asks
		// decides, and leans no further.
		Authorize: func(c *core.Cmd, in *api.DecisionLeanIn, t *lifeTarget) error {
			if t.j.asksWeighInOnly() {
				return nil
			}
			who := problem.WhoCan{Actors: []string{}}
			addParties(&who, t.d.weighsIn())
			if len(t.d.weighsIn()) == 0 {
				return c.Refuse(problem.NotAddressee(fmt.Sprintf("%s asks no one to weigh in; %s may share it to ask someone's view.", t.d.Key(), c.Actor.Handle), who))
			}
			return c.Refuse(problem.NotAddressee(fmt.Sprintf("%s asks %s to weigh in; %s is not one of them.", t.d.Key(), core.AndList(t.d.weighsIn()), c.Actor.Handle), who))
		},
		Rules: func(c *core.Cmd, in *api.DecisionLeanIn, t *lifeTarget, v *core.Violations) {
			b := &in.Body
			// An option with its line, or other with the words, never
			// both (R422).
			refuse := func(field, detail, fix string) {
				p := problem.Validation(field, detail)
				p.Fix = fix
				v.Add(p)
			}
			switch {
			case b.Option == "" && b.Other == "":
				refuse("option", "A leaning names an option, or gives other with your own words.",
					"Send option (one of "+t.d.Key()+"'s keys) with a line on why, or other with your own words.")
				return
			case b.Option != "" && b.Other != "":
				refuse("other", "A leaning is an option or other, never both.",
					"Send option with a line on why, or other with your own words alone.")
				return
			case b.Other != "" && b.Line != "":
				refuse("line", "Other's words say why; a line goes with an option.",
					"Leave line out, and put the why in other.")
				return
			case b.Other != "" && workflow.Blank(b.Other):
				refuse("other", "Other gives your own words; these are blank.", "Write your words in other, or lean toward an option.")
				return
			case len(b.Other) > api.DecisionTextMax:
				p := problem.TooLarge(fmt.Sprintf("other is %d bytes; it is at most %d bytes of UTF-8.", len(b.Other), api.DecisionTextMax))
				p.Field = "other"
				p.Fix = "Shorten your words to 4,096 bytes."
				v.Add(p)
				return
			case b.Other != "":
				return
			}
			if t.d.option(in.Body.Option) == nil {
				var keys []string
				for _, o := range t.d.Options {
					keys = append(keys, o.Key)
				}
				p := problem.New(problem.CodeInvalidReference, fmt.Sprintf("%s has no option %s; its options are %s.", t.d.Key(), in.Body.Option, core.AndList(keys)),
					"Lean toward one of its options, or send other with your own words.")
				p.Field = "option"
				v.Add(p)
			}
		},
		// Leanings close with the answer.
		Version: func(c *core.Cmd, in *api.DecisionLeanIn, t *lifeTarget) error {
			if !t.d.pending() && !guardLeanClosed.Off() {
				return closedRefusal(c, &answerTarget{d: t.d, eff: t.eff})
			}
			return nil
		},
		Apply: func(c *core.Cmd, in *api.DecisionLeanIn, t *lifeTarget) (*api.DecisionLeanOut, error) {
			return leanApply(c, &in.Body, t)
		},
	}
}

func leanApply(c *core.Cmd, b *api.DecisionLeanBody, t *lifeTarget) (*api.DecisionLeanOut, error) {
	d := t.d
	out := &api.DecisionLeanOut{Decision: d.Key(), Option: b.Option, Other: b.Other != ""}
	var prev *leaning
	for i, l := range d.Leanings {
		if l.Actor == c.Actor.ID {
			prev = &d.Leanings[i]
		}
	}
	// The leaning the caller holds already is not recorded again (BAT-209).
	if prev != nil && prev.Option == b.Option && prev.Line == b.Line && prev.Other == b.Other && !guardLeanUnchanged.Off() {
		out.Unchanged = true
		return out, nil
	}
	seq, err := emit(c, d, EventLeaned, d.Version, nil, leanedPayload{Key: d.Key(), Option: b.Option, Line: b.Line, Other: b.Other})
	if err != nil {
		return nil, err
	}
	// Other's leaning has no option (R422).
	var option any = b.Option
	if b.Other != "" {
		option = nil
	}
	if prev != nil {
		out.Replaced, out.ReplacedOther = prev.Option, prev.Other != ""
		_, err = c.Q.ExecContext(c.Ctx, `UPDATE leaning SET option_key = ?, line = ?, other = ?, seq = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ?`, option, b.Line, b.Other, seq, c.Now, c.Actor.ID, c.WS, prev.ID)
	} else {
		_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO leaning (id, workspace_id, subject, subject_id, actor_id, option_key, line, other, seq, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, clock.NewID(LeaningIDPrefix), c.WS, subjectDecision, d.ID, c.Actor.ID, option, b.Line, b.Other, seq,
			c.Now, c.Actor.ID, c.Now, c.Actor.ID)
	}
	if err != nil {
		return nil, err
	}
	out.EventSeq = seq
	return out, nil
}

// shareFor is the share at level that names party p: a person by handle,
// or a role they hold (an agent's, the role it acts in); nil when none
// does.
func shareFor(d *row, level string, p *party, mems []*member) *share {
	var me *member
	for _, m := range mems {
		if m.ID == p.actor {
			me = m
		}
	}
	for i, s := range d.Shares {
		if s.Level != level {
			continue
		}
		label, isRole := strings.CutPrefix(s.Party, rolePrefix)
		switch {
		case !isRole && s.Party == p.handle,
			isRole && p.kind == core.KindAgent && p.acting != nil && p.acting[d.WS] == label,
			isRole && (p.kind != core.KindAgent || p.acting == nil) && me != nil && me.holds(label):
			return &d.Shares[i]
		}
	}
	return nil
}

// sharedView is decision.get's shares, oldest first.
func sharedView(d *row) []api.DecisionShare {
	var out []api.DecisionShare
	for _, s := range d.Shares {
		out = append(out, api.DecisionShare{To: s.Party, Level: s.Level, By: s.ByHandle, ByKind: s.ByKind, Confirm: s.Confirm, At: s.At})
	}
	return out
}

// leaningsView is decision.get's leanings, and the answer's event's.
func leaningsView(d *row) []api.DecisionLeaning {
	var out []api.DecisionLeaning
	for _, l := range d.Leanings {
		out = append(out, api.DecisionLeaning{By: l.Handle, Option: l.Option, Line: l.Line, Other: l.Other, At: l.At})
	}
	return out
}
