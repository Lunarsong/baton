package decision

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var (
	guardFieldImmutable = guard.Declare("field_immutable",
		"an amendment may change supersedes, or make the kind less strict")
	guardWithdrawWaits = guard.Declare("withdraw_waits",
		"withdrawing a request leaves its waits open, so the tickets it blocked stay blocked")
	guardReopenMoot = guard.Declare("reopen_moot",
		"decision.reopen reopens a decision that is not moot, or blocks a ticket again without a wait")
	guardReclassifyMarker = guard.Declare("reclassify_marker",
		"reclassifying an answered decision raises its successor but leaves the old answer in force, unmarked")
	guardRecordEntries = guard.Declare("record_entries",
		"a recorded decision writes no decision entry on the tickets it names")
	guardWithdrawAnyHuman = guard.Declare("withdraw_any_human",
		"a human on the web may not withdraw a request addressed to any_human, though any_human addresses them")
	guardTakeAdmitted = guard.Declare("take_admitted",
		"decision.take records a take from a caller who may not answer the decision, so humans read it as being answered by someone who cannot")
	guardAmendUnescalates = guard.Declare("amend_unescalates",
		"an amendment's new default leaves an earlier escalation in place, so the deadline job never applies the new deadline")
	guardAmendAuthority = guard.Declare("amend_authority",
		"an amendment may name an addressee that lets agents answer a request its old addressee kept human-only")
	guardReclassifyMovesWaits = guard.Declare("reclassify_moves_waits",
		"reclassifying an answer whose blocking ratification kept its waits open leaves them on the old decision, which takes no ratification once marked, so its tickets stay blocked for ever")
)

// ReasonWithdrawn and ReasonAmended are the cancel reasons of waits a
// withdrawal or an amendment cancels; neither makes a decision moot.
const (
	ReasonWithdrawn = "decision withdrawn"
	ReasonAmended   = "decision amended"
	// ReasonReclassified cancels the waits a blocking ratification kept
	// open on a decision being reclassified; each moves to the successor.
	ReasonReclassified = "decision reclassified"
)

// lifeTarget is what amend, withdraw, reopen, reclassify and take share.
type lifeTarget struct {
	sp    *space
	d     *row
	j     *judge
	eff   *answer
	opens []wait.Wait
	probs []*problem.Problem
	// amend
	kind    string
	to      []string // whom the amended request asks (R406)
	goesTo  []string // whom a new kind's goes_to added to it (R407)
	weighs  []string // whom a new kind's weighs_in asked to weigh in (R407)
	blocks  []blocked
	about   []*ticket.Ref
	remove  []wait.Wait
	onDead  string
	sentDef bool
	// linked is the pictures_linked warning; aboutLinked says about
	// changed by it, so the amendment stores about (R223.3).
	linked      *problem.Violation
	aboutLinked bool
	// unrelated is the unrelated_to an amendment with unrelated_to_all
	// stores (R197).
	unrelated *[]string
	// reclassify
	successor bool
}

func loadLife(c *core.Cmd, key string) (*lifeTarget, error) {
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	d, err := byKey(c.Ctx, c.Q, c.WS, key)
	if err != nil {
		return nil, err
	}
	c.SetTarget(ObjectType, d.ID, d.Key())
	t := &lifeTarget{sp: sp, d: d}
	if t.j, err = newJudge(c, sp, d); err != nil {
		return nil, err
	}
	if t.eff, err = answerByID(c.Ctx, c.Q, c.WS, d.EffectiveAnswerID); err != nil {
		return nil, err
	}
	if t.opens, err = wait.OpenOn(c.Ctx, c.Q, c.WS, wait.KindDecision, d.ID); err != nil {
		return nil, err
	}
	return t, nil
}

// withCovered is unrelated with the keys of the human-backed decisions in
// force (backed) added, all but the one supersedes names (supID), in
// number order: what unrelated_to_all leaves in force (R197).
func withCovered(unrelated []string, backed []*row, supID string) []string {
	out := append([]string{}, unrelated...)
	add := append([]*row{}, backed...)
	sort.Slice(add, func(i, j int) bool { return add[i].Number < add[j].Number })
	for _, d := range add {
		if d.ID != supID && !contains(out, d.Key()) {
			out = append(out, d.Key())
		}
	}
	return out
}

// unnamedBacked lists the keys of the human-backed decisions in force
// (backed) that neither supersedes (supID) nor unrelated names: an
// amendment's added tickets and a record name each, as a raise does
// (appendix A6; R59). With guard unrelated_each off, naming any decision
// names them all.
func unnamedBacked(backed []*row, supID string, unrelated []string) []string {
	var keys []string
	for _, d := range backed {
		named := supID == d.ID || contains(unrelated, d.Key())
		if guardUnrelatedEach.Off() {
			named = supID != "" || len(unrelated) > 0
		}
		if !named {
			keys = append(keys, d.Key())
		}
	}
	return keys
}

// notRaiser is 403 not_raiser: amending or withdrawing another's request.
func notRaiser(c *core.Cmd, d *row, what string) error {
	h, err := handleOf(c.Ctx, c.Q, d.RaisedBy)
	if err != nil {
		return err
	}
	who := problem.WhoCan{Actors: []string{}}
	if h != "" {
		who.Actors = []string{h}
	}
	return problem.NotRaiser(fmt.Sprintf("%s was raised by %s; only its raiser %s it.", d.Key(), h, what), who)
}

// decision.amend

func amendHandler() core.Write[api.DecisionAmendIn, lifeTarget, api.DecisionAmendOut] {
	return core.Write[api.DecisionAmendIn, lifeTarget, api.DecisionAmendOut]{
		Load: func(c *core.Cmd, in *api.DecisionAmendIn) (*lifeTarget, error) {
			t, err := loadLife(c, in.Key)
			if err != nil {
				return nil, err
			}
			b := &in.Body
			f := api.DecisionAmendFields{}
			if b.Fields != nil {
				f = *b.Fields
			}
			t.kind = t.d.Kind
			if f.Blocks != nil {
				var keep []string
				for _, k := range *f.Blocks {
					keep = append(keep, k)
				}
				var add []string
				for _, k := range keep {
					found := false
					for _, w := range t.opens {
						found = found || w.TicketKey == k
					}
					if !found {
						add = append(add, k)
					}
				}
				for _, w := range t.opens {
					if !contains(keep, w.TicketKey) {
						t.remove = append(t.remove, w)
					}
				}
				if t.blocks, err = loadBlocks(c, "fields.blocks", add, &t.probs); err != nil {
					return nil, err
				}
				// The tickets it adds name each human-backed decision in
				// force on them, as a raise's do (appendix A6; R59): its
				// supersedes, or the unrelated_to it will hold.
				var ids []string
				for _, x := range t.blocks {
					ids = append(ids, x.ref.ID)
				}
				backed, err := inForceBackedOn(c.Ctx, c.Q, c.WS, ids)
				if err != nil {
					return nil, err
				}
				unrelated := t.d.UnrelatedTo
				if f.UnrelatedTo != nil {
					unrelated = *f.UnrelatedTo
				}
				if f.UnrelatedToAll {
					unrelated = withCovered(unrelated, backed, t.d.SupersedesID)
				}
				if keys := unnamedBacked(backed, t.d.SupersedesID, unrelated); len(keys) > 0 && !guardSupersedesRequired.Off() {
					p := problem.SupersedesOrUnrelatedRequired(fmt.Sprintf(
						"The tickets it adds to blocks carry %s, answered by a human: say, for each, that this request leaves it in force (unrelated_to).",
						strings.Join(keys, ", ")), keys)
					p.Field = "fields.unrelated_to"
					p.Fix = "Name each in unrelated_to, or send unrelated_to_all: true for all of them. An amendment never changes supersedes: to replace one, withdraw this request and raise another that supersedes it."
					t.probs = append(t.probs, p)
				}
			}
			// unrelated_to_all names every human-backed decision in force on
			// the tickets it will block: those it adds and those it keeps
			// (R197).
			if f.UnrelatedToAll {
				var ids []string
				for _, x := range t.blocks {
					ids = append(ids, x.ref.ID)
				}
				for _, w := range t.opens {
					gone := false
					for _, r := range t.remove {
						gone = gone || r.ID == w.ID
					}
					if !gone {
						ids = append(ids, w.TicketID)
					}
				}
				backed, err := inForceBackedOn(c.Ctx, c.Q, c.WS, ids)
				if err != nil {
					return nil, err
				}
				base := t.d.UnrelatedTo
				if f.UnrelatedTo != nil {
					base = *f.UnrelatedTo
				}
				u := withCovered(base, backed, t.d.SupersedesID)
				t.unrelated = &u
			}
			if f.Evidence != nil {
				if err := checkEvidence(c, "fields.evidence", *f.Evidence, &t.probs); err != nil {
					return nil, err
				}
			}
			// about and looks are replaced while the decision is open; an
			// option's look names one of the looks it will have.
			if f.About != nil {
				if t.about, err = loadAbout(c, "fields.about", *f.About, &t.probs); err != nil {
					return nil, err
				}
			}
			if f.Looks != nil || b.Options != nil {
				looks, opts := t.d.Looks, t.d.Options
				if f.Looks != nil {
					looks = *f.Looks
				}
				if b.Options != nil {
					opts = b.Options
				}
				checkLooks("fields.looks", looks, opts, "options", &t.probs)
			}
			if err := amendLinkPictures(c, b, f, t); err != nil {
				return nil, err
			}
			if f.UnrelatedTo != nil {
				for i, k := range *f.UnrelatedTo {
					d, err := refByKey(c.Ctx, c.Q, c.WS, c.WSKey, k)
					if err != nil {
						return nil, err
					}
					if d == nil {
						t.probs = append(t.probs, invalidRef(fmt.Sprintf("fields.unrelated_to[%d]", i), fmt.Sprintf("%s is no decision of %s.", k, c.WSKey)))
					}
				}
			}
			return t, nil
		},
		Authorize: func(c *core.Cmd, in *api.DecisionAmendIn, t *lifeTarget) error {
			if t.d.RaisedBy != c.Actor.ID {
				return notRaiser(c, t.d, "amends")
			}
			return nil
		},
		Version: func(c *core.Cmd, in *api.DecisionAmendIn, t *lifeTarget) error {
			if t.d.State != api.DecisionOpen || t.d.EffectiveAnswerID != "" {
				return closedRefusal(c, &answerTarget{d: t.d, eff: t.eff})
			}
			var n int
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM decision_answer WHERE workspace_id = ? AND decision_id = ?", c.WS, t.d.ID).
				Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return problem.DecisionClosed(fmt.Sprintf("%s has an answer; a request is amended only before its first.", t.d.Key()), nil)
			}
			if err := c.CheckVersion(in.Body.ExpectedVersion, t.d.Version, compactDecision(t.d)); err != nil {
				return err
			}
			return checkAmendRedacted(c, &in.Body, t.d)
		},
		Rules: func(c *core.Cmd, in *api.DecisionAmendIn, t *lifeTarget, v *core.Violations) {
			amendRules(c, in, t, v)
		},
		Apply: func(c *core.Cmd, in *api.DecisionAmendIn, t *lifeTarget) (*api.DecisionAmendOut, error) {
			before, question := storedOf(t.d), t.d.Question
			out, err := amendApply(c, in, t)
			if err != nil {
				return nil, err
			}
			changed := in.Body.Fields != nil && in.Body.Fields.Context != nil
			if err := resolveDecision(c, t.d, before, changed, false); err != nil {
				return nil, err
			}
			out.Warnings = withWarning(out.Warnings, t.linked)
			if q := in.Body.Question; q != nil && *q != question {
				out.Warnings = append(out.Warnings, questionCut(*q)...)
			}
			out.Warnings = append(out.Warnings, contextMissing(c, t.d.Context)...)
			out.Warnings = append(out.Warnings, contextLong(c, t.d.Context)...)
			out.Warnings = append(out.Warnings, goesToAdded(t.d.Kind, t.goesTo)...)
			out.Warnings = append(out.Warnings, weighsInAdded(t.d.Kind, t.weighs)...)
			var context *string
			if in.Body.Fields != nil {
				context = in.Body.Fields.Context
			}
			bare, err := ticket.BareWarning(c, bareTexts(context, in.Body.Options))
			if err != nil {
				return nil, err
			}
			out.Warnings = append(out.Warnings, bare...)
			missing, err := picturesNotInDecision(c, t.d)
			if err != nil {
				return nil, err
			}
			if missing, err = ticket.AgentChecked(c, missing, refObjectDecision, t.d.ID, ""); err != nil {
				return nil, err
			}
			out.Warnings = append(out.Warnings, missing...)
			unshown, err := picturesNotInOptions(c, t.d, out.Warnings)
			if err != nil {
				return nil, err
			}
			out.Warnings = append(out.Warnings, unshown...)
			return out, nil
		},
	}
}

// amendLinkPictures adds to about each ticket a picture the amended
// decision holds lives on, of those it will neither block nor be about
// (R223.3): about as sent, or as it stands when none is sent, which the
// amendment then stores. A ticket the amendment drops from about while
// its picture stays joins about again.
func amendLinkPictures(c *core.Cmd, b *api.DecisionAmendBody, f api.DecisionAmendFields, t *lifeTarget) error {
	opts, looks := t.d.Options, t.d.Looks
	if b.Options != nil {
		opts = b.Options
	}
	if f.Looks != nil {
		looks = *f.Looks
	}
	about := t.about
	if f.About == nil {
		cur, err := aboutOf(c.Ctx, c.Q, c.WS, t.d.ID)
		if err != nil {
			return err
		}
		about = nil
		for _, x := range cur {
			about = append(about, &ticket.Ref{ID: x.id, Key: x.key})
		}
	}
	has := keySet(about, blocksKeys(t.blocks))
	for _, w := range t.opens {
		if !containsWait(t.remove, w.ID) {
			has[w.TicketKey] = true
		}
	}
	n := len(about)
	var err error
	if t.linked, err = linkPictures(c, decisionPictures(opts, looks), has, &about); err != nil {
		return err
	}
	if len(about) > n {
		t.about, t.aboutLinked = about, true
	}
	return nil
}

func amendRules(c *core.Cmd, in *api.DecisionAmendIn, t *lifeTarget, v *core.Violations) {
	d, b := t.d, &in.Body
	f := api.DecisionAmendFields{}
	if b.Fields != nil {
		f = *b.Fields
	}
	cfg := &t.sp.Config
	for _, p := range t.probs {
		v.Add(p)
	}
	if f.Supersedes != "" && !guardFieldImmutable.Off() {
		cur, _ := keysOf(c.Ctx, c.Q, c.WS, c.WSKey, []string{d.SupersedesID})
		if f.Supersedes != cur[d.SupersedesID] {
			v.Add(problem.FieldImmutable("fields.supersedes", fmt.Sprintf("%s's supersedes never changes; withdraw it and raise another.", d.Key())))
		}
	}
	if b.Kind != "" && b.Kind != d.Kind {
		k, _, ok := cfg.DecisionKindByName(b.Kind)
		rules := cfg.RaiseRuleSet()
		switch {
		case !ok:
			p := problem.InvalidReference(fmt.Sprintf("%s has no decision kind %q.", c.WSKey, b.Kind), "Use one of the config's decision kinds.")
			p.Field = "kind"
			v.Add(p)
		case !stricter(cfg, b.Kind, d.Kind) && !guardFieldImmutable.Off():
			v.Add(problem.FieldImmutable("kind", fmt.Sprintf("%s is a '%s' decision; an amendment only makes the kind stricter, and '%s' is not.",
				d.Key(), d.Kind, b.Kind)))
		case c.Actor.Kind == core.KindAgent && !k.HumanOnly() && !contains(rules.AgentKinds, b.Kind) && !guardRaiseRules.Off():
			v.Add(problem.FieldImmutable("kind", fmt.Sprintf("Agents may raise only %s of the kinds agents answer; '%s' is not one.",
				strings.Join(rules.AgentKinds, " and "), b.Kind)))
		default:
			t.kind = b.Kind
		}
	}
	var extra []*problem.Problem
	opts := d.Options
	if b.Options != nil {
		opts = b.Options
	}
	rec := d.Rec
	if b.Recommendation != nil {
		rec = b.Recommendation
	}
	var def *api.DecisionDefault
	if f.Default != nil {
		def = f.Default
	} else if d.OnDeadline != "" && b.Options != nil {
		def = &api.DecisionDefault{Option: d.DefaultOption, Deadline: d.Deadline, OnDeadline: d.OnDeadline}
	}
	if b.Options != nil || b.Recommendation != nil || f.Default != nil {
		checkOptions(opts, rec, def, &extra)
	}
	if f.Context != nil {
		checkText("fields.context", *f.Context, &extra)
	}
	// Whom it asks: the list it names, else as it stands (R406).
	t.to = d.to()
	field, faults := "addressee", len(extra)
	// An addressee alone that is the first, as an older client resends
	// it, changes nothing.
	if next := addresseesOf(b.Addressee, b.Addressees, &extra); next != nil && !slices.Equal(next, t.to) &&
		(len(b.Addressees) > 0 || b.Addressee != d.Addressee) {
		t.to = next
		if len(b.Addressees) > 0 {
			field = "addressees"
		}
		for i, a := range next {
			if p := checkAddressee(c, addresseeField(field, i, len(b.Addressees)), a, t.j.mems); p != nil {
				extra = append(extra, p)
			}
		}
	}
	addressFault := len(extra) > faults
	if (t.kind != d.Kind || !slices.Equal(t.to, d.to())) && !addressFault {
		// A new kind, or a new list of whom it asks, brings the kind's
		// goes_to (R407), as a raise's.
		t.to, t.goesTo = withGoesTo(cfg, t.kind, t.to, d.RaisedBy, t.j.mems)
		// And its weighs_in, past those it is shared with already.
		t.weighs = d.unshared(withWeighsIn(cfg, t.kind, t.to, d.RaisedBy, t.j.mems))
	}
	auth := effective(cfg, t.kind, t.to, t.j.mems)
	// Amending only tightens who may answer (design 8): a request made
	// human-only by whom it asks stays human-only, whoever an amendment
	// names (it may narrow the list or add people to it), unless its kind
	// keeps it so.
	if !slices.Equal(t.to, d.to()) && !guardAmendAuthority.Off() {
		if was := effective(cfg, d.Kind, d.to(), t.j.mems); was.HumanOnly && !auth.HumanOnly {
			extra = append(extra, problem.FieldImmutable(field, fmt.Sprintf(
				"%s is addressed to %s, so only humans may answer it; an amendment only tightens who may answer, and a '%s' request to %s would let agents answer it.",
				d.Key(), core.AndList(d.to()), t.kind, core.AndList(t.to))))
		}
	}
	if f.Default != nil && auth.Known {
		checkDeadline(auth.Kind, f.Default.Deadline, d.CreatedAt, "fields.default.deadline", &extra)
	}
	if auth.Known && !eligible(auth, t.to, d.RaisedBy, t.j.mems) {
		extra = append(extra, noEligible(c, field, fmt.Sprintf("No member of %s could answer a '%s' request to %s.", c.WSKey, t.kind, core.AndList(t.to))))
	} else if !addressFault {
		// Re-addressed, or made a stricter kind, it asks only those who may
		// answer it (R406), each of them. One it already asked is kept while
		// the kind is left as it is and the amendment removes no one; an
		// amendment that narrows the list checks each it keeps.
		keeps := t.kind == d.Kind
		for _, a := range d.to() {
			keeps = keeps && slices.Contains(t.to, a)
		}
		for i, a := range t.to {
			if keeps && slices.Contains(d.to(), a) {
				continue
			}
			if p := addresseeMayNot(c, addresseeField(field, i, len(b.Addressees)), auth, a, d.RaisedBy, t.j.mems); p != nil {
				extra = append(extra, p)
			}
		}
	}
	for _, p := range extra {
		v.Add(p)
	}
}

// checkAmendRedacted refuses text_redacted an amendment that writes over a
// text of the request a redaction replaced, unless it says over_redacted.
func checkAmendRedacted(c *core.Cmd, b *api.DecisionAmendBody, d *row) error {
	var rs []core.Rewrite
	if b.Question != nil {
		rs = append(rs, core.Rewrite{Field: "question", Old: d.Question, New: *b.Question})
	}
	if b.Options != nil {
		rs = append(rs, core.Rewrite{Field: "options", Old: d.Options, New: b.Options})
	}
	if b.Recommendation != nil && d.Rec != nil {
		rs = append(rs, core.Rewrite{Field: "recommendation", Old: d.Rec, New: b.Recommendation})
	}
	if f := b.Fields; f != nil {
		if f.Context != nil {
			rs = append(rs, core.Rewrite{Field: "fields.context", Old: d.Context, New: *f.Context})
		}
		if f.Evidence != nil {
			rs = append(rs, core.Rewrite{Field: "fields.evidence", Old: d.Evidence, New: *f.Evidence})
		}
		if f.Looks != nil {
			rs = append(rs, core.Rewrite{Field: "fields.looks", Old: d.Looks, New: *f.Looks})
		}
	}
	return c.CheckRedacted(core.Rewrites{What: d.Key(), Over: b.OverRedacted, Event: EventAmended, Record: c.RedactedEvent(d.ID), Texts: rs})
}

func amendApply(c *core.Cmd, in *api.DecisionAmendIn, t *lifeTarget) (*api.DecisionAmendOut, error) {
	d, b := t.d, &in.Body
	f := api.DecisionAmendFields{}
	if b.Fields != nil {
		f = *b.Fields
	}
	pl := amendedPayload{Key: d.Key()}
	if t.kind != d.Kind {
		d.Kind, pl.Kind = t.kind, t.kind
	}
	if b.Question != nil && *b.Question != d.Question {
		d.Question, pl.Question = *b.Question, b.Question
	}
	if f.Context != nil && *f.Context != d.Context {
		d.Context, pl.Context = *f.Context, f.Context
	}
	if b.Options != nil {
		d.Options, pl.Options = b.Options, b.Options
	}
	if b.Recommendation != nil {
		r := *b.Recommendation
		d.Rec, pl.Recommendation = &r, &r
	}
	if t.to != nil && !slices.Equal(t.to, d.to()) {
		d.Addressees = t.to
		d.Addressee, pl.Addressee, pl.Addressees = t.to[0], t.to[0], t.to
	}
	if f.Urgency != "" && f.Urgency != d.Urgency {
		d.Urgency, pl.Urgency = f.Urgency, f.Urgency
	}
	if f.Evidence != nil {
		ev := nonNilRefs(*f.Evidence)
		d.Evidence, pl.Evidence = ev, &ev
	}
	if f.RequiresRatification != nil {
		d.RequiresRatification, pl.RequiresRatification = *f.RequiresRatification, f.RequiresRatification
	}
	switch {
	case t.unrelated != nil:
		u := nonNil(*t.unrelated)
		d.UnrelatedTo, pl.UnrelatedTo, pl.UnrelatedToAll = u, &u, true
	case f.UnrelatedTo != nil:
		u := nonNil(*f.UnrelatedTo)
		d.UnrelatedTo, pl.UnrelatedTo = u, &u
	}
	if f.Looks != nil {
		l := nonNilLooks(*f.Looks)
		d.Looks, pl.Looks = l, &l
	}
	if f.About != nil || t.aboutLinked {
		k := nonNil(refKeys(t.about))
		pl.About = &k
	}
	if f.Default != nil {
		d.DefaultOption, d.Deadline, d.OnDeadline, d.OnDeadlineSent = f.Default.Option, f.Default.Deadline, f.Default.OnDeadline, ""
		// A new default restarts the deadline: an escalation the old one
		// made is cleared, or the job would never apply the new one.
		if d.EscalatedAt > 0 && !guardAmendUnescalates.Off() {
			d.EscalatedAt, pl.Unescalated = 0, true
		}
	}
	// What a default does is judged again under the amended kind and
	// addressee: apply_default where no default can apply is stored as
	// escalate (appendix A6).
	auth := effective(&t.sp.Config, d.Kind, d.to(), t.j.mems)
	sent := d.OnDeadline
	if d.OnDeadlineSent != "" {
		sent = d.OnDeadlineSent
	}
	if sent == api.OnDeadlineApplyDefault {
		if canDefault(auth, d.to(), d.RaisedBy, t.j.mems) {
			d.OnDeadline, d.OnDeadlineSent = api.OnDeadlineApplyDefault, ""
		} else {
			d.OnDeadline, d.OnDeadlineSent = api.OnDeadlineEscalate, api.OnDeadlineApplyDefault
		}
	}
	if f.Default != nil || pl.Kind != "" || pl.Addressee != "" {
		if d.OnDeadline != "" {
			pl.Default = &api.DecisionDefault{Option: d.DefaultOption, Deadline: d.Deadline, OnDeadline: d.OnDeadline}
		}
		s := d.OnDeadlineSent
		pl.OnDeadlineSent = &s
	}
	var keys []string
	var ticketIDs []string
	for _, w := range t.opens {
		if !containsWait(t.remove, w.ID) {
			keys = append(keys, w.TicketKey)
		}
		ticketIDs = append(ticketIDs, w.TicketID)
	}
	for _, x := range t.blocks {
		keys = append(keys, x.ref.Key)
		ticketIDs = append(ticketIDs, x.ref.ID)
	}
	if f.Blocks != nil {
		k := nonNil(keys)
		pl.Blocks = &k
	}
	version := d.Version + 1
	if len(t.weighs) > 0 {
		pl.WeighsIn = t.weighs
		d.Shares = append(d.Shares, kindShares(t.weighs)...) // the event's audience too
	}
	seq, err := emit(c, d, EventAmended, version, ticketIDs, pl)
	if err != nil {
		return nil, err
	}
	if err := insertKindShares(c, d, t.weighs, seq); err != nil {
		return nil, err
	}
	answers, err := answersOf(c.Ctx, c.Q, c.WS, d.ID)
	if err != nil {
		return nil, err
	}
	d.SearchText = searchText(d, answers)
	if err := updateRequest(c, d, version); err != nil {
		return nil, err
	}
	if f.About != nil || t.aboutLinked {
		if err := writeAbout(c, d, t.about); err != nil {
			return nil, err
		}
	}
	out := &api.DecisionAmendOut{WaitsCreated: []api.WaitRef{}, WaitsCancelled: []api.WaitRef{}, EventSeq: seq}
	for _, w := range t.remove {
		cw, err := wait.Cancel(c, wait.KindDecision, d.ID, []string{w.TicketID}, ReasonAmended)
		if err != nil {
			return nil, err
		}
		for _, x := range cw {
			out.WaitsCancelled = append(out.WaitsCancelled, api.WaitRef{Ticket: x.TicketKey, Wait: x.ID})
		}
	}
	for _, x := range t.blocks {
		w, err := wait.Add(c, x.ref, wait.KindDecision, d.ID, nil)
		if err != nil {
			return nil, err
		}
		out.WaitsCreated = append(out.WaitsCreated, api.WaitRef{Ticket: x.ref.Key, Wait: w.ID})
	}
	out.Decision = refOf(d)
	out.Warnings = pictureWarnings(d.Options)
	whole := agentWhole(c, &out.Warnings)
	fitAmend(out)
	out.Warnings = append(out.Warnings, whole...)
	return out, nil
}

func containsWait(list []wait.Wait, id string) bool {
	for _, w := range list {
		if w.ID == id {
			return true
		}
	}
	return false
}

// updateRequest writes an amended request's columns and its new version.
func updateRequest(c *core.Cmd, d *row, version int64) error {
	opts := string(canon.MustMarshal(optionValues(d.Options)))
	var rec any
	if d.Rec != nil {
		rec = string(canon.MustMarshal(recValue(d.Rec)))
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET kind = ?, question = ?, context = ?, options = ?, recommendation = ?,
		default_option = ?, deadline = ?, on_deadline = ?, on_deadline_sent = ?, escalated_at = ?, addressee = ?, addressees = ?, urgency = ?,
		evidence = ?, requires_ratification = ?, unrelated_to = ?, search_text = ?, looks = ?, version = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`,
		d.Kind, d.Question, d.Context, opts, rec, nullable(d.DefaultOption), nullableInt(d.Deadline), nullable(d.OnDeadline),
		nullable(d.OnDeadlineSent), nullableInt(d.EscalatedAt), d.Addressee, string(canon.MustMarshal(stringValues(d.to()))), d.Urgency,
		string(canon.MustMarshal(evidenceValues(d.Evidence))),
		boolInt(d.RequiresRatification), string(canon.MustMarshal(stringValues(d.UnrelatedTo))), d.SearchText,
		string(canon.MustMarshal(lookValues(d.Looks))), version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
	if err := oneRow(res, err, d.Key()); err != nil {
		return err
	}
	d.Version = version
	return nil
}

// decision.withdraw

func withdrawHandler() core.Write[api.DecisionWithdrawIn, lifeTarget, api.DecisionWithdrawOut] {
	return core.Write[api.DecisionWithdrawIn, lifeTarget, api.DecisionWithdrawOut]{
		Load: func(c *core.Cmd, in *api.DecisionWithdrawIn) (*lifeTarget, error) { return loadLife(c, in.Key) },
		// The raiser, or a human it is addressed to, on the web (appendix
		// A2).
		Authorize: func(c *core.Cmd, in *api.DecisionWithdrawIn, t *lifeTarget) error {
			if t.d.RaisedBy == c.Actor.ID {
				return nil
			}
			if t.j.web() && t.j.addressed() {
				return nil
			}
			// any_human addresses every human member who can write.
			if t.j.web() && slices.Contains(t.d.to(), anyHuman) && t.j.me != nil && t.j.me.writes() && !guardWithdrawAnyHuman.Off() {
				return nil
			}
			return notRaiser(c, t.d, "or a human it is addressed to, on the web, withdraws")
		},
		Version: func(c *core.Cmd, in *api.DecisionWithdrawIn, t *lifeTarget) error {
			if !t.d.pending() {
				return closedRefusal(c, &answerTarget{d: t.d, eff: t.eff})
			}
			return c.CheckVersion(in.Body.ExpectedVersion, t.d.Version, compactDecision(t.d))
		},
		Apply: func(c *core.Cmd, in *api.DecisionWithdrawIn, t *lifeTarget) (*api.DecisionWithdrawOut, error) {
			return withdrawApply(c, in, t)
		},
	}
}

func withdrawApply(c *core.Cmd, in *api.DecisionWithdrawIn, t *lifeTarget) (*api.DecisionWithdrawOut, error) {
	d := t.d
	pl := withdrawnPayload{Key: d.Key(), Reason: in.Body.Reason, Cancelled: []string{}}
	var ticketIDs []string
	for _, w := range t.opens {
		pl.Cancelled = append(pl.Cancelled, w.TicketKey)
		ticketIDs = append(ticketIDs, w.TicketID)
	}
	// A reclassification's successor, withdrawn, puts the old answer back
	// in force (appendix A6).
	var old *row
	var err error
	if d.SupersedesID != "" {
		if old, err = byID(c.Ctx, c.Q, c.WS, d.SupersedesID); err != nil {
			return nil, err
		}
		if old != nil && old.ReclassifiedToID == d.ID {
			pl.Restored = old.Key()
		} else {
			old = nil
		}
	}
	version := d.Version + 1
	seq, err := emit(c, d, EventWithdrawn, version, ticketIDs, pl)
	if err != nil {
		return nil, err
	}
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET state = 'withdrawn', version = ?, updated_at = ?, updated_by = ?
		WHERE workspace_id = ? AND id = ? AND version = ?`, version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
	if err := oneRow(res, err, d.Key()); err != nil {
		return nil, err
	}
	d.State, d.Version = api.DecisionWithdrawn, version
	out := &api.DecisionWithdrawOut{WaitsCancelled: []api.WaitRef{}, Restored: pl.Restored, EventSeq: seq}
	if !guardWithdrawWaits.Off() {
		ws, err := wait.Cancel(c, wait.KindDecision, d.ID, nil, ReasonWithdrawn)
		if err != nil {
			return nil, err
		}
		for _, w := range ws {
			out.WaitsCancelled = append(out.WaitsCancelled, api.WaitRef{Ticket: w.TicketKey, Wait: w.ID})
		}
	}
	if old != nil {
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET reclassified_to_id = NULL, version = version + 1, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ? AND reclassified_to_id = ?`, c.Now, c.Actor.ID, c.WS, old.ID, d.ID)
		if err := oneRow(res, err, old.Key()); err != nil {
			return nil, err
		}
		if err := entry.SetDecisionEntries(c, old.ID, api.EntryCurrent, ""); err != nil {
			return nil, err
		}
		// A blocking ratification still pending blocks again the tickets
		// whose waits the reclassification moved to the successor.
		if old.Ratification == api.RatificationPending {
			if err := rewaitReclassified(c, old); err != nil {
				return nil, err
			}
		}
	}
	out.Decision = refOf(d)
	fitWithdraw(out)
	return out, nil
}

// rewaitReclassified adds back a wait on old, whose reclassification's
// successor was withdrawn, for each open ticket whose wait on old the
// reclassification cancelled: old's pending ratification blocks them again.
func rewaitReclassified(c *core.Cmd, old *row) error {
	all, err := wait.OfTarget(c.Ctx, c.Q, c.WS, wait.KindDecision, old.ID)
	if err != nil {
		return err
	}
	open := map[string]bool{}
	for _, w := range all {
		if w.State == wait.StateOpen {
			open[w.TicketID] = true
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].TicketKey < all[j].TicketKey })
	for _, w := range all {
		if w.State != wait.StateCancelled || w.CancelReason != ReasonReclassified || open[w.TicketID] {
			continue
		}
		open[w.TicketID] = true
		r, err := ticket.LoadRef(c, w.TicketKey)
		if err != nil {
			return err
		}
		if r.Category == workflow.CategoryDone || r.Category == workflow.CategoryClosed {
			continue
		}
		if _, err := wait.Add(c, r, wait.KindDecision, old.ID, nil); err != nil {
			return err
		}
	}
	return nil
}

// decision.reopen

func reopenHandler() core.Write[api.DecisionReopenIn, lifeTarget, api.DecisionReopenOut] {
	return core.Write[api.DecisionReopenIn, lifeTarget, api.DecisionReopenOut]{
		Load: func(c *core.Cmd, in *api.DecisionReopenIn) (*lifeTarget, error) {
			t, err := loadLife(c, in.Key)
			if err != nil {
				return nil, err
			}
			if t.blocks, err = loadBlocks(c, "blocks", in.Body.Blocks, &t.probs); err != nil {
				return nil, err
			}
			return t, nil
		},
		// The raiser, or a human (appendix A6).
		Authorize: func(c *core.Cmd, in *api.DecisionReopenIn, t *lifeTarget) error {
			if t.d.RaisedBy == c.Actor.ID || c.Actor.Kind == core.KindHuman {
				return nil
			}
			return notRaiser(c, t.d, "or a human reopens")
		},
		Version: func(c *core.Cmd, in *api.DecisionReopenIn, t *lifeTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.d.Version, compactDecision(t.d))
		},
		Rules: func(c *core.Cmd, in *api.DecisionReopenIn, t *lifeTarget, v *core.Violations) {
			d := t.d
			if d.State != api.DecisionMoot && !guardReopenMoot.Off() {
				v.Add(notAllowed(fmt.Sprintf("%s is %s; only a moot decision is reopened.", d.Key(), d.State), "Nothing to reopen."))
				return
			}
			for _, p := range t.probs {
				v.Add(p)
			}
			// A passed deadline needs a new one (slice 2b plan, section 2).
			k, _, _ := t.sp.Config.DecisionKindByName(d.Kind)
			dl := in.Body.Deadline
			var extra []*problem.Problem
			switch {
			case dl > 0:
				checkDeadline(k, dl, c.Now, "deadline", &extra)
			case d.Deadline > 0 && d.Deadline <= c.Now && d.OnDeadline != api.OnDeadlineKeepWaiting:
				earliest := c.Now + k.MinDeadline*1000
				p := problem.DeadlineTooSoon(fmt.Sprintf("%s's deadline has passed; reopening it needs a new one, no earlier than %d.", d.Key(), earliest), earliest)
				p.Field = "deadline"
				p.Fix = fmt.Sprintf("Resend with a deadline no earlier than %d (UTC milliseconds).", earliest)
				extra = append(extra, p)
			}
			for _, p := range extra {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.DecisionReopenIn, t *lifeTarget) (*api.DecisionReopenOut, error) {
			d := t.d
			pl := reopenedPayload{Key: d.Key(), Blocks: []string{}, Deadline: in.Body.Deadline, Reason: in.Body.Reason}
			var ids []string
			for _, x := range t.blocks {
				pl.Blocks = append(pl.Blocks, x.ref.Key)
				ids = append(ids, x.ref.ID)
			}
			version := d.Version + 1
			seq, err := emit(c, d, EventReopened, version, ids, pl)
			if err != nil {
				return nil, err
			}
			deadline := d.Deadline
			if in.Body.Deadline > 0 {
				deadline = in.Body.Deadline
			}
			res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET state = 'open', deadline = ?, escalated_at = NULL, version = ?,
				updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
				nullableInt(deadline), version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
			if err := oneRow(res, err, d.Key()); err != nil {
				return nil, err
			}
			d.State, d.Deadline, d.EscalatedAt, d.Version = api.DecisionOpen, deadline, 0, version
			out := &api.DecisionReopenOut{WaitsCreated: []api.WaitRef{}, EventSeq: seq}
			for _, x := range t.blocks {
				w, err := wait.Add(c, x.ref, wait.KindDecision, d.ID, nil)
				if err != nil {
					return nil, err
				}
				out.WaitsCreated = append(out.WaitsCreated, api.WaitRef{Ticket: x.ref.Key, Wait: w.ID})
			}
			out.Decision = refOf(d)
			fitReopen(out)
			return out, nil
		},
	}
}

// decision.take

func takeHandler() core.Write[api.DecisionTakeIn, lifeTarget, api.DecisionTakeOut] {
	return core.Write[api.DecisionTakeIn, lifeTarget, api.DecisionTakeOut]{
		Load: func(c *core.Cmd, in *api.DecisionTakeIn) (*lifeTarget, error) { return loadLife(c, in.Key) },
		// Advisory: it refuses nothing, and is outside the version (E3).
		// It is recorded only for a caller who may answer the decision as
		// it stands: every human reads a take as "being answered by", so
		// one from a caller the authority refuses would mislead them. Such
		// a caller is told who has it, if anyone, and nothing is written.
		Apply: func(c *core.Cmd, in *api.DecisionTakeIn, t *lifeTarget) (*api.DecisionTakeOut, error) {
			d := t.d
			if !t.j.mayAnswer() && !guardTakeAdmitted.Off() {
				out := &api.DecisionTakeOut{Decision: d.Key()}
				if d.TakenUntil > c.Now {
					out.TakenBy, out.TakenUntil = d.TakenBy, d.TakenUntil
				}
				return out, nil
			}
			who := c.Actor.Handle
			if c.Actor.HostLabel != "" {
				who += " on " + c.Actor.HostLabel
			}
			until := c.Now + TakeFor.Milliseconds()
			seq, err := emit(c, d, EventTaken, d.Version, nil, takenPayload{Key: d.Key(), TakenBy: who, TakenUntil: until})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, "UPDATE decision SET taken_by = ?, taken_until = ? WHERE workspace_id = ? AND id = ?",
				who, until, c.WS, d.ID); err != nil {
				return nil, err
			}
			return &api.DecisionTakeOut{Decision: d.Key(), TakenBy: who, TakenUntil: until, EventSeq: seq}, nil
		},
	}
}

// decision.reclassify

func reclassifyHandler() core.Write[api.DecisionReclassifyIn, lifeTarget, api.DecisionReclassifyOut] {
	return core.Write[api.DecisionReclassifyIn, lifeTarget, api.DecisionReclassifyOut]{
		Load: func(c *core.Cmd, in *api.DecisionReclassifyIn) (*lifeTarget, error) { return loadLife(c, in.Key) },
		// The new kind's authority (appendix A6): a human on the web whom
		// the stricter kind admits.
		Authorize: func(c *core.Cmd, in *api.DecisionReclassifyIn, t *lifeTarget) error {
			nk := effective(&t.sp.Config, in.Body.Kind, t.d.to(), t.j.mems)
			if !nk.humanMay(t.j.me, false) {
				rj := *t.j
				rj.auth = nk
				return rj.humanOnlyDecision(fmt.Sprintf("Reclassifying %s as '%s' needs that kind's authority: in %s only %s may.",
					t.d.Key(), in.Body.Kind, c.WSKey, rolesText(nk.Kind.Roles)))
			}
			return nil
		},
		Version: func(c *core.Cmd, in *api.DecisionReclassifyIn, t *lifeTarget) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.d.Version, compactDecision(t.d))
		},
		Rules: func(c *core.Cmd, in *api.DecisionReclassifyIn, t *lifeTarget, v *core.Violations) {
			d, cfg := t.d, &t.sp.Config
			if _, _, ok := cfg.DecisionKindByName(in.Body.Kind); !ok {
				p := problem.InvalidReference(fmt.Sprintf("%s has no decision kind %q.", c.WSKey, in.Body.Kind), "Use one of the config's decision kinds.")
				p.Field = "kind"
				v.Add(p)
				return
			}
			if !stricter(cfg, in.Body.Kind, d.Kind) && !guardFieldImmutable.Off() {
				v.Add(problem.FieldImmutable("kind", fmt.Sprintf("%s is a '%s' decision; reclassifying only makes the kind stricter, and '%s' is not.",
					d.Key(), d.Kind, in.Body.Kind)))
				return
			}
			switch {
			case d.pending():
				// Changed in place, it still asks only those who may answer
				// its new kind (R406), each of them, as decision.amend does.
				nk := effective(cfg, in.Body.Kind, d.to(), t.j.mems)
				for _, a := range d.to() {
					if p := addresseeMayNot(c, "kind", nk, a, d.RaisedBy, t.j.mems); p != nil {
						v.Add(p)
					}
				}
			case d.ReclassifiedToID != "":
				v.Add(conflictWith(c, d, d.ReclassifiedToID, "is already marked reclassified"))
			case d.SupersededByID != "":
				v.Add(conflictWith(c, d, d.SupersededByID, "is superseded"))
			case d.State == api.DecisionAnswered || d.State == api.DecisionDefaulted:
				if humanBacked(d, t.eff) {
					v.Add(notAllowed(fmt.Sprintf("%s's answer is human-backed: it cannot be reclassified, only reversed.", d.Key()),
						"Raise a later decision that supersedes it; it is stored as a reversal."))
					return
				}
				t.successor = true
			default:
				v.Add(notAllowed(fmt.Sprintf("%s is %s; there is nothing to reclassify.", d.Key(), d.State), "Nothing to do."))
			}
		},
		Apply: func(c *core.Cmd, in *api.DecisionReclassifyIn, t *lifeTarget) (*api.DecisionReclassifyOut, error) {
			return reclassifyApply(c, in, t)
		},
	}
}

func reclassifyApply(c *core.Cmd, in *api.DecisionReclassifyIn, t *lifeTarget) (*api.DecisionReclassifyOut, error) {
	d := t.d
	from, to := d.Kind, in.Body.Kind
	out := &api.DecisionReclassifyOut{WaitsCreated: []api.WaitRef{}}
	if !t.successor {
		// An open decision changes kind in place; what its default does is
		// judged again.
		d.Kind = to
		// The new kind brings its goes_to (R407).
		asks, added := withGoesTo(&t.sp.Config, to, d.to(), d.RaisedBy, t.j.mems)
		var addressees []string
		if len(added) > 0 {
			d.Addressees, addressees = asks, asks
		}
		// And its weighs_in, past those it is shared with already.
		weighs := d.unshared(withWeighsIn(&t.sp.Config, to, d.to(), d.RaisedBy, t.j.mems))
		d.Shares = append(d.Shares, kindShares(weighs)...)
		out.Warnings = append(goesToAdded(to, added), weighsInAdded(to, weighs)...)
		auth := effective(&t.sp.Config, to, d.to(), t.j.mems)
		if d.OnDeadline == api.OnDeadlineApplyDefault && !canDefault(auth, d.to(), d.RaisedBy, t.j.mems) {
			d.OnDeadline, d.OnDeadlineSent = api.OnDeadlineEscalate, api.OnDeadlineApplyDefault
		}
		var ids []string
		for _, w := range t.opens {
			ids = append(ids, w.TicketID)
		}
		version := d.Version + 1
		seq, err := emit(c, d, EventReclassified, version, ids, reclassifiedPayload{Key: d.Key(), From: from, To: to,
			OnDeadline: d.OnDeadline, OnDeadlineSent: d.OnDeadlineSent, Addressees: addressees, WeighsIn: weighs})
		if err != nil {
			return nil, err
		}
		if err := insertKindShares(c, d, weighs, seq); err != nil {
			return nil, err
		}
		answers, err := answersOf(c.Ctx, c.Q, c.WS, d.ID)
		if err != nil {
			return nil, err
		}
		d.SearchText = searchText(d, answers)
		if err := updateRequest(c, d, version); err != nil {
			return nil, err
		}
		out.Decision, out.EventSeq = refOf(d), seq
		fitReclassify(out)
		return out, nil
	}
	// An answered decision: in one command, a successor of the stricter
	// kind in the caller's name, the marker that takes the old answer out
	// of force, and a wait on the successor for each ticket the old answer
	// unblocked that is still open (appendix A6).
	nk, _, _ := t.sp.Config.DecisionKindByName(to)
	addressee := anyHuman
	if len(nk.Roles) > 0 {
		addressee = rolePrefix + nk.Roles[0]
	}
	s := &row{ID: clock.NewID(IDPrefix), WS: c.WS, WSKey: c.WSKey, Kind: to, Question: d.Question, Context: d.Context, Options: d.Options,
		Addressee: addressee, Urgency: d.Urgency, Evidence: d.Evidence, Looks: d.Looks, State: api.DecisionOpen, UnrelatedTo: []string{},
		SupersedesID: d.ID, SupersedesVersion: d.Version, Version: 1, CreatedAt: c.Now, UpdatedAt: c.Now}
	if t.eff != nil && t.eff.Option != "" {
		s.Rec = &api.DecisionRecommendation{Option: t.eff.Option, Reason: "The answer reclassified from " + d.Key() + "."}
	} else if d.Rec != nil {
		r := *d.Rec
		s.Rec = &r
	}
	// The tickets the old answer unblocked that are still open.
	sat, err := wait.OfTarget(c.Ctx, c.Q, c.WS, wait.KindDecision, d.ID)
	if err != nil {
		return nil, err
	}
	var refs []*ticket.Ref
	seen := map[string]bool{}
	sort.SliceStable(sat, func(i, j int) bool { return sat[i].TicketKey < sat[j].TicketKey })
	for _, w := range sat {
		if w.State != wait.StateSatisfied || seen[w.TicketID] {
			continue
		}
		seen[w.TicketID] = true
		r, err := ticket.LoadRef(c, w.TicketKey)
		if err != nil {
			return nil, err
		}
		if r.Category == workflow.CategoryDone || r.Category == workflow.CategoryClosed {
			continue
		}
		refs = append(refs, r)
	}
	// And those it still blocks: a pending ratification of a kind whose
	// ratification blocks kept their waits open. Marked reclassified, the
	// old decision takes no ratification, so each such wait moves to the
	// successor, cancelled here and added there (appendix A6).
	if !guardReclassifyMovesWaits.Off() && len(t.opens) > 0 {
		moved, err := wait.Cancel(c, wait.KindDecision, d.ID, nil, ReasonReclassified)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(moved, func(i, j int) bool { return moved[i].TicketKey < moved[j].TicketKey })
		for _, w := range moved {
			if seen[w.TicketID] {
				continue
			}
			seen[w.TicketID] = true
			r, err := ticket.LoadRef(c, w.TicketKey)
			if err != nil {
				return nil, err
			}
			refs = append(refs, r)
		}
	}
	// The successor first (the marker names it), raised in the caller's
	// name with its waits.
	// It asks the kind's goes_to too (R407).
	asks, added := withGoesTo(&t.sp.Config, to, []string{addressee}, c.Actor.ID, t.j.mems)
	s.Addressees = asks
	// And its weighs_in, as a raise's.
	weighs := withWeighsIn(&t.sp.Config, to, asks, c.Actor.ID, t.j.mems)
	s.Shares = kindShares(weighs)
	rt := &raiseTarget{sp: t.sp, mems: t.j.mems, kind: to, sup: d, to: asks, goesTo: added, weighs: weighs, auth: effective(&t.sp.Config, to, asks, t.j.mems)}
	// The successor is about what the old decision was about.
	about, err := aboutOf(c.Ctx, c.Q, c.WS, d.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range about {
		r, err := ticket.LoadRef(c, x.key)
		if err != nil {
			return nil, err
		}
		rt.about = append(rt.about, r)
	}
	ack, err := raiseApply(c, s, rt, refs, d)
	if err != nil {
		return nil, err
	}
	if err := insertKindShares(c, s, weighs, ack.EventSeq); err != nil {
		return nil, err
	}
	if err := copyRefs(c, d.ID, s.ID, s.CreatedSeq); err != nil {
		return nil, err
	}
	// Then the marker, by a conditional update, which takes the old answer
	// out of force at once.
	version := d.Version
	if !guardReclassifyMarker.Off() {
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET reclassified_to_id = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ? AND superseded_by_id IS NULL AND reclassified_to_id IS NULL AND state IN ('answered', 'defaulted')`,
			s.ID, c.Now, c.Actor.ID, c.WS, d.ID)
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n != 1 {
			return nil, fmt.Errorf("%s: the reclassification marker changed %d rows under the lock", d.Key(), n)
		}
		version++
	}
	var ids []string
	for _, r := range refs {
		ids = append(ids, r.ID)
	}
	carried, err := ticketsCarrying(c.Ctx, c.Q, c.WS, []string{d.ID})
	if err != nil {
		return nil, err
	}
	for _, x := range carried {
		ids = append(ids, x.id)
	}
	seq, err := emit(c, d, EventReclassified, version, ids, reclassifiedPayload{Key: d.Key(), From: from, To: to, ReclassifiedTo: s.Key()})
	if err != nil {
		return nil, err
	}
	d.Version = version
	if !guardReclassifyMarker.Off() {
		d.ReclassifiedToID = s.ID
		if err := entry.SetDecisionEntries(c, d.ID, api.EntryReclassified, ""); err != nil {
			return nil, err
		}
	}
	out.Decision = refOf(d)
	succ := ack.Decision
	out.Successor = &succ
	out.WaitsCreated, out.WaitsCreatedCount = ack.WaitsCreated, ack.WaitsCreatedCount
	out.EventSeq = seq
	out.Warnings = append(goesToAdded(to, added), weighsInAdded(to, weighs)...)
	fitReclassify(out)
	return out, nil
}

// decision.record

// recordTarget is what decision.record's phases share.
type recordTarget struct {
	sp      *space
	mems    []*member
	me      *member
	auth    authority
	sup     *row
	supEff  *answer
	kind    string
	changed []api.RaiseChange
	tickets []*ticket.Ref
	about   []*ticket.Ref
	probs   []*problem.Problem
	// unrelated is what the record leaves in force: unrelated_to, with
	// unrelated_to_all's decisions added (R198).
	unrelated []string
	// linked is the pictures_linked warning (R223.3).
	linked *problem.Violation
	// own is an agent's record of its own decision (record_own.go), nil for
	// a person's.
	own *ownRecord
}

func recordHandler() core.Write[api.DecisionRecordIn, recordTarget, api.DecisionRecordOut] {
	return core.Write[api.DecisionRecordIn, recordTarget, api.DecisionRecordOut]{
		Load: func(c *core.Cmd, in *api.DecisionRecordIn) (*recordTarget, error) {
			sp, err := loadSpace(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			mems, err := members(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			t := &recordTarget{sp: sp, mems: mems, kind: in.Body.Kind}
			for _, m := range mems {
				if m.ID == c.Actor.ID {
					t.me = m
				}
			}
			b := &in.Body
			f := recordFields(b)
			if _, _, ok := sp.Config.DecisionKindByName(b.Kind); !ok {
				p := problem.InvalidReference(fmt.Sprintf("%s has no decision kind %q.", c.WSKey, b.Kind), "Use one of the config's decision kinds.")
				p.Field = "kind"
				t.probs = append(t.probs, p)
			}
			if f.Supersedes != "" {
				if t.sup, err = refByKey(c.Ctx, c.Q, c.WS, c.WSKey, f.Supersedes); err != nil {
					return nil, err
				}
				switch {
				case t.sup == nil:
					t.probs = append(t.probs, invalidRef("fields.supersedes", fmt.Sprintf("%s is no decision of %s.", f.Supersedes, c.WSKey)))
				case t.sup.SupersededByID != "":
					t.probs = append(t.probs, conflictWith(c, t.sup, t.sup.SupersededByID, "is already superseded"))
				case t.sup.ReclassifiedToID != "":
					t.probs = append(t.probs, conflictWith(c, t.sup, t.sup.ReclassifiedToID, "is marked reclassified"))
				case t.sup.State != api.DecisionAnswered && t.sup.State != api.DecisionDefaulted:
					p := problem.InvalidReference(fmt.Sprintf("%s is %s: it has no answer to supersede.", f.Supersedes, t.sup.State), "Answer or withdraw it instead.")
					p.Field = "fields.supersedes"
					t.probs = append(t.probs, p)
				default:
					if t.supEff, err = answerByID(c.Ctx, c.Q, c.WS, t.sup.EffectiveAnswerID); err != nil {
						return nil, err
					}
					if humanBacked(t.sup, t.supEff) && t.kind != workflow.ReversalKind && !guardReversalKind.Off() {
						t.changed = append(t.changed, api.RaiseChange{Field: "kind", Sent: t.kind, Stored: workflow.ReversalKind, Why: "reversal"})
						t.kind = workflow.ReversalKind
					}
				}
			}
			for i, k := range f.UnrelatedTo {
				d, err := refByKey(c.Ctx, c.Q, c.WS, c.WSKey, k)
				if err != nil {
					return nil, err
				}
				if d == nil {
					t.probs = append(t.probs, invalidRef(fmt.Sprintf("fields.unrelated_to[%d]", i), fmt.Sprintf("%s is no decision of %s.", k, c.WSKey)))
				}
			}
			t.auth = effective(&sp.Config, t.kind, []string{anyHuman}, mems)
			for _, key := range f.Tickets {
				ws, _, ok := core.SplitTicketKey(key)
				if !ok || ws != c.WSKey {
					t.probs = append(t.probs, invalidRef("fields.tickets", fmt.Sprintf("%s is no ticket of %s.", key, c.WSKey)))
					continue
				}
				r, err := ticket.LoadRef(c, key)
				if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
					t.probs = append(t.probs, invalidRef("fields.tickets", fmt.Sprintf("%s is no ticket of %s.", key, c.WSKey)))
					continue
				}
				if err != nil {
					return nil, err
				}
				if r.Category == workflow.CategoryDone || r.Category == workflow.CategoryClosed {
					p := problem.TicketClosed(r.Stands() + ".")
					p.Field = "fields.tickets"
					t.probs = append(t.probs, p)
					continue
				}
				t.tickets = append(t.tickets, r)
			}
			if t.about, err = loadAbout(c, "fields.about", f.About, &t.probs); err != nil {
				return nil, err
			}
			if t.linked, err = linkPictures(c, decisionPictures(b.Options, f.Looks), keySet(t.tickets, t.about), &t.about); err != nil {
				return nil, err
			}
			checkLooks("fields.looks", f.Looks, b.Options, "options", &t.probs)
			var ids []string
			for _, r := range t.tickets {
				ids = append(ids, r.ID)
			}
			backed, err := inForceBackedOn(c.Ctx, c.Q, c.WS, ids)
			if err != nil {
				return nil, err
			}
			// Each is named, in supersedes or unrelated_to, as a raise's are
			// (appendix A6; R59): a key of another decision says nothing
			// about it.
			supID := ""
			if t.sup != nil {
				supID = t.sup.ID
			}
			// unrelated_to_all names every one but the superseded, as a
			// raise's does (R198).
			t.unrelated = f.UnrelatedTo
			if f.UnrelatedToAll {
				t.unrelated = withCovered(f.UnrelatedTo, backed, supID)
			}
			if keys := unnamedBacked(backed, supID, t.unrelated); len(keys) > 0 && !guardSupersedesRequired.Off() {
				p := problem.SupersedesOrUnrelatedRequired(fmt.Sprintf("The tickets named carry %s, answered by a human: say, for each, whether this record replaces it (supersedes) or not (unrelated_to).",
					strings.Join(keys, ", ")), keys)
				p.Field = "fields.supersedes"
				t.probs = append(t.probs, p)
			}
			return t, nil
		},
		// A floor operation: a human on the web, with the kind's authority
		// (appendix A6).
		Authorize: func(c *core.Cmd, in *api.DecisionRecordIn, t *recordTarget) error {
			if guardRecordFloor.Off() {
				return nil
			}
			if !t.auth.humanMay(t.me, false) {
				who := whoCanAnswer(c, t.auth, nil, t.mems)
				return c.Refuse(problem.HumanOnlyDecision(fmt.Sprintf("Recording a '%s' decision needs its authority: in %s only %s may.",
					t.kind, c.WSKey, rolesText(t.auth.Kind.Roles)), who))
			}
			return nil
		},
		Rules: func(c *core.Cmd, in *api.DecisionRecordIn, t *recordTarget, v *core.Violations) {
			b := &in.Body
			f := recordFields(b)
			for _, p := range t.probs {
				v.Add(p)
			}
			var extra []*problem.Problem
			if len(b.Options) == 1 {
				extra = append(extra, problem.Validation("options", "A recorded decision has no options, or 2 to 6."))
			}
			checkOptions(b.Options, nil, nil, &extra)
			if b.Answer.Option != "" {
				found := false
				for _, o := range b.Options {
					found = found || o.Key == b.Answer.Option
				}
				if !found {
					extra = append(extra, invalidOption("answer.option", b.Answer.Option))
				}
			}
			if workflow.Blank(b.Answer.Text) {
				extra = append(extra, problem.Validation("answer.text", "A recorded decision gives what was decided in answer.text."))
			}
			checkText("fields.context", f.Context, &extra)
			checkText("answer.text", b.Answer.Text, &extra)
			checkText("answer.comment", b.Answer.Comment, &extra)
			if err := checkEvidence(c, "fields.evidence", f.Evidence, &extra); err != nil {
				extra = append(extra, problem.Internal(err.Error()))
			}
			for _, p := range extra {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.DecisionRecordIn, t *recordTarget) (*api.DecisionRecordOut, error) {
			return recordApply(c, in, t)
		},
	}
}

func recordApply(c *core.Cmd, in *api.DecisionRecordIn, t *recordTarget) (*api.DecisionRecordOut, error) {
	b := &in.Body
	f := recordFields(b)
	var next int64
	if err := c.Q.QueryRowContext(c.Ctx, "UPDATE workspace SET next_decision_no = next_decision_no + 1 WHERE id = ? RETURNING next_decision_no",
		c.WS).Scan(&next); err != nil {
		return nil, err
	}
	opts := b.Options
	if opts == nil {
		opts = []api.DecisionOption{}
	}
	d := &row{ID: clock.NewID(IDPrefix), WS: c.WS, WSKey: c.WSKey, Number: next - 1, Kind: t.kind, Question: b.Question, Context: f.Context,
		Options: opts, Addressee: c.Actor.Handle, Urgency: api.UrgencyNormal, Evidence: nonNilRefs(f.Evidence), Looks: nonNilLooks(f.Looks),
		State:       api.DecisionAnswered,
		UnrelatedTo: nonNil(t.unrelated), Source: b.Source, Version: 1, CreatedAt: c.Now, UpdatedAt: c.Now,
		RaisedBy: c.Actor.ID, RaisedByKind: c.Actor.Kind, RaisedCredential: c.Actor.Cred, RaisedSession: c.Actor.SessionID,
		RaisedConnection: c.Actor.ConnectionID, UpdatedBy: c.Actor.ID}
	if t.sup != nil {
		d.SupersedesID, d.SupersedesVersion = t.sup.ID, t.sup.Version
	}
	kind := api.AnswerOther
	if b.Answer.Option != "" {
		kind = api.AnswerOption
	}
	a := newAnswer(c, t.sp, d, &api.DecisionAnswerFields{Kind: kind, Option: b.Answer.Option, Text: b.Answer.Text, Comment: b.Answer.Comment,
		Evidence: f.Evidence})
	a.Source = b.Source
	d.EffectiveAnswerID = a.ID
	if t.own != nil {
		t.own.put(c, d, a)
	}
	pl := recordedPayload{raisedPayload: raisedPayload{Key: d.Key(), Number: d.Number, Kind: d.Kind, Question: d.Question, Context: d.Context,
		Options: d.Options, Addressee: d.Addressee, Addressees: d.to(), Urgency: d.Urgency, Evidence: d.Evidence, UnrelatedTo: d.UnrelatedTo, UnrelatedToAll: f.UnrelatedToAll,
		Changed: t.changed, Source: d.Source, About: refKeys(t.about)}}
	if len(d.Looks) > 0 {
		pl.Looks = d.Looks
	}
	if t.sup != nil {
		pl.Supersedes, pl.SupersedesVersion, pl.SupersedesAnswer = t.sup.Key(), t.sup.Version, t.sup.EffectiveAnswerID
	}
	ap := payloadOf(d, a)
	ap.State, ap.Effective = api.DecisionAnswered, true
	ap.Ratification, ap.RatifiedBy, ap.RatificationDue = d.Ratification, d.RatifiedBy, d.RatificationDue
	if t.sup != nil {
		ap.Superseded = t.sup.Key()
	}
	pl.Answer = ap
	var ids []string
	for _, r := range t.tickets {
		pl.Blocks = append(pl.Blocks, r.Key)
		ids = append(ids, r.ID)
	}
	// Its entries go on its tickets and the tickets it is about alike.
	entryRefs := append([]*ticket.Ref(nil), t.tickets...)
	for _, r := range t.about {
		if !contains(ids, r.ID) {
			ids = append(ids, r.ID)
			if !guardDecisionAbout.Off() {
				entryRefs = append(entryRefs, r)
			}
		}
	}
	seq, err := emit(c, d, EventRecorded, 1, ids, pl)
	if err != nil {
		return nil, err
	}
	d.CreatedSeq, a.Seq = seq, seq
	d.SearchText = searchText(d, []*answer{a})
	if err := insertRow(c, d); err != nil {
		return nil, err
	}
	if err := insertAnswer(c, d, a); err != nil {
		return nil, err
	}
	if err := writeAbout(c, d, t.about); err != nil {
		return nil, err
	}
	if err := resolveDecision(c, d, storedOf(nil), true, true); err != nil {
		return nil, err
	}
	out := &api.DecisionRecordOut{Answer: a.ID, EntriesCreated: []api.EntryCreated{}, EventSeq: seq, RatifiedBy: d.RatifiedBy,
		StandsAt: d.RatificationDue}
	if t.sup != nil {
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET superseded_by_id = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ? AND superseded_by_id IS NULL AND reclassified_to_id IS NULL AND state IN ('answered', 'defaulted')`,
			d.ID, c.Now, c.Actor.ID, c.WS, t.sup.ID)
		if err := oneRow(res, err, t.sup.Key()); err != nil {
			return nil, err
		}
		supTickets, err := ticketsCarrying(c.Ctx, c.Q, c.WS, []string{t.sup.ID})
		if err != nil {
			return nil, err
		}
		var sids []string
		for _, x := range supTickets {
			sids = append(sids, x.id)
		}
		if _, err := emit(c, t.sup, EventSuperseded, t.sup.Version+1, sids, supersededPayload{Key: t.sup.Key(), By: d.Key()}); err != nil {
			return nil, err
		}
	}
	byTicket := map[string]string{}
	if !guardRecordEntries.Off() {
		fields := api.DecisionEntryFields{Decision: d.Key(), Answer: a.ID, Kind: d.Kind, AnswerKind: a.Kind, Option: a.Option, Comment: a.Comment,
			Reasoning: a.Reasoning, Images: a.Images, HumanBacked: a.HumanBacked, Own: d.ownEntry(), Text: a.Text}
		if t.sup != nil {
			fields.Supersedes = t.sup.Key()
		}
		for _, r := range entryRefs {
			id, err := entry.AppendDecision(c, r, fields)
			if err != nil {
				return nil, err
			}
			byTicket[r.ID] = id
			out.EntriesCreated = append(out.EntriesCreated, api.EntryCreated{Ticket: r.Key, Entry: id})
		}
	}
	if t.sup != nil {
		if err := entry.SetDecisionEntriesBy(c, t.sup.ID, api.EntrySuperseded, byTicket); err != nil {
			return nil, err
		}
	}
	out.Decision = refOf(d)
	out.Warnings = pictureWarnings(d.Options)
	fitRecord(out)
	out.Warnings = withWarning(out.Warnings, t.linked)
	bare, err := ticket.BareWarning(c, bareTexts(&f.Context, b.Options))
	if err != nil {
		return nil, err
	}
	out.Warnings = append(out.Warnings, bare...)
	return out, nil
}

// recordFields returns a record's further fields, empty when it sent none.
func recordFields(b *api.DecisionRecordBody) *api.DecisionRecordFields {
	if b.Fields == nil {
		return &api.DecisionRecordFields{}
	}
	return b.Fields
}
