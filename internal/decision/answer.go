package decision

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var (
	guardAnswerClosesWaits = guard.Declare("answer_closes_waits",
		"an effective answer leaves its decision's waits open, so the tickets it blocked stay blocked")
	guardRoleFirstWins = guard.Declare("role_first_wins",
		"a plain answer to a decision already answered is judged as a version conflict, or applied, instead of decision_closed")
	guardReasoningRequired = guard.Declare("reasoning_required",
		"a delegate's final needs neither reasoning nor evidence")
	guardDelegable = guard.Declare("delegable",
		"delegate is accepted on a kind that cannot be delegated")
	guardOverrideEntries = guard.Declare("override_entries",
		"an override leaves the overridden answer's decision entries current beside the new ones")
	guardSupersedeOnce = guard.Declare("supersede_once",
		"an answer supersedes a decision another answer already superseded, without the conditional update's check")
	guardChainEntries = guard.Declare("chain_entries",
		"an answer writes its decision entry only on the tickets that waited on it, not on those carrying an earlier decision of its chain")
	guardConfigVersion = guard.Declare("config_version",
		"an answer is judged under the config as it was when the request was raised, not as it is at the answer")
	guardSelfAnswerDelegated = guard.Declare("self_answer_delegated",
		"the agent that raised a request, acting in the role it is delegated to, is told to send a final (transition_not_allowed) instead of being refused self_answer")
	guardDelegateNotRaiser = guard.Declare("delegate_not_raiser",
		"a decision may be delegated to the agent that raised it, whose final is then refused self_answer, so nobody can finish it")
	guardStrayFields = guard.Declare("stray_fields",
		"a ratify or a delegate stores an option, words or reasoning it does not use, listed among the answers as if it chose something")
	guardBatchItemFit = guard.Declare("batch_item_fit",
		"a batch item's version_conflict carries its current whole, outside the 1.5 KB each item's problem may take, so 50 of them overrun the batch's 80 KB")
	guardAuthorityBeforeClosed = guard.Declare("authority_before_closed",
		"a plain answer to a closed decision skips the authority, so a caller without it is quoted the answer in force (decision_closed) and its attempt misses the security-event stream")
)

// AnswerIDPrefix and IDPrefix are in decision.go.

// answerTarget is what decision.answer's phases share.
type answerTarget struct {
	sp    *space
	d     *row
	j     *judge
	eff   *answer
	opens []wait.Wait
	sup   *row
	// supAnswer is the superseded decision's effective answer as the raise
	// recorded it.
	supAnswer string
	probs     []*problem.Problem
}

// loadAnswerTarget reads what an answer needs, under the lock.
func loadAnswerTarget(c *core.Cmd, key string) (*answerTarget, error) {
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	if guardConfigVersion.Off() {
		// The guard case: the config as at the raise's event.
		if old, err := configAtRaise(c, key); err == nil && old != nil {
			sp.Config = *old
		}
	}
	d, err := byKey(c.Ctx, c.Q, c.WS, key)
	if err != nil {
		return nil, err
	}
	c.SetTarget(ObjectType, d.ID, d.Key())
	t := &answerTarget{sp: sp, d: d}
	if t.eff, err = answerByID(c.Ctx, c.Q, c.WS, d.EffectiveAnswerID); err != nil {
		return nil, err
	}
	if t.j, err = newJudge(c, sp, d); err != nil {
		return nil, err
	}
	if t.opens, err = wait.OpenOn(c.Ctx, c.Q, c.WS, wait.KindDecision, d.ID); err != nil {
		return nil, err
	}
	if d.SupersedesID != "" {
		if t.sup, err = byID(c.Ctx, c.Q, c.WS, d.SupersedesID); err != nil {
			return nil, err
		}
		var raw string
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT payload FROM event WHERE workspace_id = ? AND seq = ?", c.WS, d.CreatedSeq).Scan(&raw); err != nil {
			return nil, err
		}
		var pl raisedPayload
		_ = json.Unmarshal([]byte(raw), &pl)
		t.supAnswer = pl.SupersedesAnswer
	}
	return t, nil
}

// configAtRaise reads the config a workspace had when a decision was
// raised: the guard case of config_version only.
func configAtRaise(c *core.Cmd, key string) (*workflow.Config, error) {
	d, err := byKey(c.Ctx, c.Q, c.WS, key)
	if err != nil {
		return nil, err
	}
	var raw string
	err = c.Q.QueryRowContext(c.Ctx, `SELECT payload FROM event WHERE workspace_id = ? AND type = 'config.changed' AND seq < ?
		ORDER BY seq DESC LIMIT 1`, c.WS, d.CreatedSeq).Scan(&raw)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pl struct {
		Config workflow.Config `json:"config"`
	}
	if err := json.Unmarshal([]byte(raw), &pl); err != nil {
		return nil, err
	}
	return &pl.Config, nil
}

// plainKind reports whether an answer kind is a plain answer: option,
// change, other or final (appendix A6), which a closed decision answers
// with decision_closed.
func plainKind(k string) bool {
	switch k {
	case api.AnswerOption, api.AnswerChange, api.AnswerOther, api.AnswerFinal:
		return true
	}
	return false
}

// notAllowed is 422 transition_not_allowed for an answer the decision's
// state does not take.
func notAllowed(detail, fix string) *problem.Problem {
	return problem.New(problem.CodeTransitionNotAllowed, detail, fix)
}

func answerHandler() core.Write[api.DecisionAnswerIn, answerTarget, api.DecisionAnswerOut] {
	return core.Write[api.DecisionAnswerIn, answerTarget, api.DecisionAnswerOut]{
		Load: func(c *core.Cmd, in *api.DecisionAnswerIn) (*answerTarget, error) {
			return loadAnswerTarget(c, in.Key)
		},
		// Stage 7: the effective authority, per answer kind (slice 2b plan,
		// section 4). decision.answer is not a floor operation: the floor
		// applies per kind.
		Authorize: func(c *core.Cmd, in *api.DecisionAnswerIn, t *answerTarget) error {
			return authorizeAnswer(c, &in.Body.DecisionAnswerFields, t)
		},
		// Stage 9: a plain answer to a closed decision is decision_closed,
		// quoting the answer in force, whatever version it sent (appendix
		// A6: a losing racer learns in one round trip); otherwise the
		// version.
		Version: func(c *core.Cmd, in *api.DecisionAnswerIn, t *answerTarget) error {
			b := &in.Body
			if plainKind(b.Kind) && t.d.closed() && !guardRoleFirstWins.Off() {
				return closedRefusal(c, t)
			}
			err := c.CheckVersion(b.ExpectedVersion, t.d.Version, compactDecision(t.d))
			if c.Batch != nil {
				return fitBatchConflict(err, t.d)
			}
			return err
		},
		Rules: func(c *core.Cmd, in *api.DecisionAnswerIn, t *answerTarget, v *core.Violations) {
			answerRules(c, &in.Body.DecisionAnswerFields, t, v)
		},
		Apply: func(c *core.Cmd, in *api.DecisionAnswerIn, t *answerTarget) (*api.DecisionAnswerOut, error) {
			return answerApply(c, &in.Body.DecisionAnswerFields, t)
		},
	}
}

// authorizeAnswer is stage 7 of an answer. It judges a plain answer to a
// closed decision too: authority precedes the version stage, whose
// decision_closed quotes the answer in force (design 1.1), so only a
// caller who could have answered learns it lost the race (appendix A6).
func authorizeAnswer(c *core.Cmd, b *api.DecisionAnswerFields, t *answerTarget) error {
	d, j := t.d, t.j
	key := d.Key()
	// Asked only to weigh in, they lean, and whoever it asks decides (R406
	// part 4); a ratification is its ratifier's, judged below.
	if b.Kind != api.AnswerRatify && d.pending() && j.weighInOnly() {
		return j.weighInRefusal()
	}
	switch b.Kind {
	case api.AnswerOption, api.AnswerChange, api.AnswerOther:
		if d.closed() && guardAuthorityBeforeClosed.Off() {
			return nil
		}
		// The delegate is told to send a final; the agent that raised
		// it, even as the delegate, is refused by the authority first.
		if j.agent() && d.State == api.DecisionDelegated && j.names(d.DelegatedTo) && (!j.raisedByMe() || guardSelfAnswerDelegated.Off()) {
			return notAllowed(fmt.Sprintf("%s is delegated to %s; the delegate answers it with a final, with reasoning and evidence.", key, d.DelegatedTo),
				"Resend with kind final, reasoning and evidence.")
		}
		if err := j.checkPlain(false); err != nil {
			return err
		}
		if j.agent() && d.State == api.DecisionDelegated {
			return notAllowed(fmt.Sprintf("%s is delegated to %s; the delegate answers it with a final.", key, d.DelegatedTo),
				"Send kind final if this session is the delegate; otherwise leave it.")
		}
	case api.AnswerFinal:
		if d.closed() && guardAuthorityBeforeClosed.Off() {
			return nil
		}
		if err := j.checkPlain(true); err != nil {
			return err
		}
	case api.AnswerDelegate:
		if j.agent() {
			return j.humanOnlyDecision(fmt.Sprintf("Delegating %s is a human's answer; %s.", key, c.Actor.Describe()))
		}
		if err := j.checkHumanAnswer("Delegating "+key, true); err != nil {
			return err
		}
		// Delegating answers the request: with others_may_answer off, only
		// the human addressed delegates it (ruling R50).
		if err := j.othersMayNot(); err != nil {
			return err
		}
	case api.AnswerOverride:
		if j.agent() {
			return j.humanOnlyDecision(fmt.Sprintf("Overriding %s's answer is a human's answer; %s.", key, c.Actor.Describe()))
		}
		if err := j.checkHumanAnswer("Overriding "+key, true); err != nil {
			return err
		}
	case api.AnswerRatify:
		if guardRatifyFloor.Off() {
			return nil
		}
		by := d.ratifier(j.mems)
		who := ratifierWhoCan(c, j, by)
		if j.agent() {
			return c.Refuse(problem.HumanOnlyDecision(fmt.Sprintf("Ratifying %s is a human's answer; %s.", key, c.Actor.Describe()), who))
		}
		if !j.web() {
			return c.Refuse(problem.HumanOnly(fmt.Sprintf("Ratifying %s needs a web session; %s.", key, c.Actor.Describe()), who))
		}
		if by != "" && !j.names(by) {
			return c.Refuse(problem.HumanOnlyDecision(fmt.Sprintf("%s's answer is ratified by %s; %s is not.", key, by, c.Actor.Handle), who))
		}
	}
	// An answer that would supersede a human-backed decision needs
	// reversal authority, checked again at the answer (appendix A6).
	if effectiveKind(b.Kind) && d.pending() && t.sup != nil && d.Kind != workflow.ReversalKind {
		supEff, err := answerByID(c.Ctx, c.Q, c.WS, t.sup.EffectiveAnswerID)
		if err != nil {
			return err
		}
		if humanBacked(t.sup, supEff) && !guardReversalKind.Off() {
			rj := *j
			rj.auth = effective(&t.sp.Config, workflow.ReversalKind, d.to(), j.mems)
			if j.agent() || !rj.auth.humanMay(j.me, false) || !j.web() {
				return rj.humanOnlyDecision(fmt.Sprintf("%s supersedes %s, which a human answered: answering it is a 'reversal', which in %s only %s may answer.",
					key, t.sup.Key(), c.WSKey, rolesText(rj.auth.Kind.Roles)))
			}
		}
	}
	return nil
}

func rolesText(roles []string) string {
	if len(roles) == 0 {
		return "humans"
	}
	return "humans with role " + strings.Join(roles, " or ")
}

// effectiveKind reports whether an answer kind sets the effective answer.
func effectiveKind(k string) bool {
	switch k {
	case api.AnswerOption, api.AnswerChange, api.AnswerOther, api.AnswerFinal, api.AnswerOverride, api.AnswerDefault:
		return true
	}
	return false
}

// ratifierWhoCan names who ratifies: the ratified_by handle, or the humans
// holding its role.
func ratifierWhoCan(c *core.Cmd, j *judge, by string) problem.WhoCan {
	who := problem.WhoCan{Kind: core.KindHuman, Credential: core.CredWebSession, Actors: []string{}}
	switch {
	case strings.HasPrefix(by, rolePrefix):
		r := strings.TrimPrefix(by, rolePrefix)
		who.Roles = []string{r}
		for _, m := range j.mems {
			if m.Kind == core.KindHuman && m.writes() && m.holds(r) && len(who.Actors) < core.MaxWhoCan {
				who.Actors = append(who.Actors, m.Handle)
			}
		}
	case by != "":
		who.Actors = []string{by}
	}
	return who
}

// closedRefusal is 409 decision_closed, quoting the answer in force
// verbatim, cut and marked only to fit the 1.5 KB envelope (slice 2b plan,
// section 5).
func closedRefusal(c *core.Cmd, t *answerTarget) error {
	d := t.d
	detail := fmt.Sprintf("%s is %s.", d.Key(), d.State)
	var quote *api.DecisionAnswerBrief
	if t.eff != nil {
		detail = fmt.Sprintf("%s is already %s.", d.Key(), d.State)
		h, err := handleOf(c.Ctx, c.Q, t.eff.By)
		if err != nil {
			return err
		}
		b := briefOf(d, t.eff, compact(actorOfAnswer(t.eff, h)))
		quote = &b
	}
	build := func() *problem.Problem {
		p := problem.DecisionClosed(detail, nil)
		if quote != nil {
			p = p.With("answer", *quote)
		}
		p.Fix = "Nothing to do; the decision is answered."
		if d.State == api.DecisionWithdrawn || d.State == api.DecisionMoot {
			p.Fix = "Nothing to do; the decision is " + d.State + "."
		}
		return p
	}
	p := build()
	if quote != nil && !guardDecisionFit.Off() {
		for n := 2000; core.RefusalSize(p) > core.RefusalBudget && n > 40; n -= 100 {
			q := *quote
			var c1, c2 bool
			q.Text, c1 = core.CutText(quote.Text, n)
			q.Comment, c2 = core.CutText(quote.Comment, n)
			q.Truncated = quote.Truncated || c1 || c2
			cutName(&q.By.Handle)
			cutName(&q.By.HostLabel)
			cutName(&q.Label)
			quote = &q
			p = build()
		}
	}
	return p
}

// compactDecision is a decision's compact form, a version conflict's
// current (appendix F20): its version, question and option labels.
// Truncated marks a form cut to fit a batch item (fitBatchConflict);
// decision.get returns it whole.
type compactForm struct {
	Key       string          `json:"key"`
	Version   int64           `json:"version"`
	State     string          `json:"state"`
	Question  string          `json:"question"`
	Options   []compactOption `json:"options"`
	Truncated bool            `json:"truncated,omitempty"`
}

type compactOption struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

func compactDecision(d *row) compactForm {
	out := compactForm{Key: d.Key(), Version: d.Version, State: d.State, Question: d.Question, Options: []compactOption{}}
	for _, o := range d.Options {
		out.Options = append(out.Options, compactOption{Key: o.Key, Label: o.Label})
	}
	return out
}

// fitBatchConflict fits a batch item's version_conflict within the 1.5 KB
// each item's problem may take, its current included, so that 50 of them
// fit the batch's 80 KB at the write limits (slice 2b plan, section 5;
// ruling R45). A single refusal's current lies outside its envelope (C2);
// a batch item's cannot. It cuts current's question and option labels on
// a character boundary, never rewording them, shorter each round, and
// marks current truncated, keeping its key and version so the caller can
// read it whole; then, if need be, the events since, counting those it
// leaves out.
func fitBatchConflict(err error, d *row) error {
	p := problem.As(err)
	if p == nil || p.Code != problem.CodeVersionConflict || guardBatchItemFit.Off() {
		return err
	}
	whole := func() int { return core.EncodedLen(p) }
	if whole() <= core.RefusalBudget {
		return p
	}
	full := compactDecision(d)
	for _, n := range [][2]int{{600, 160}, {400, 100}, {300, 60}, {200, 40}, {120, 24}, {60, 12}, {0, 0}} {
		cf := full
		var cut bool
		cf.Question, cut = cutBytes(full.Question, n[0])
		cf.Options = make([]compactOption, len(full.Options))
		for i, o := range full.Options {
			var c bool
			o.Label, c = cutBytes(o.Label, n[1])
			cf.Options[i], cut = o, cut || c
		}
		cf.Truncated = cut
		p.Current = cf
		if whole() <= core.RefusalBudget {
			return p
		}
	}
	listed := len(p.EventsSince)
	for len(p.EventsSince) > 0 && whole() > core.RefusalBudget {
		p.EventsSince = p.EventsSince[:len(p.EventsSince)-1]
	}
	if n := listed - len(p.EventsSince); n > 0 {
		var before map[string]int
		if raw, ok := p.Extra["omitted"].(map[string]int); ok {
			before = raw
		}
		p = p.With("omitted", map[string]int{"events_since": before["events_since"] + n})
	}
	return p
}

// cutBytes cuts s on a character boundary to at most n bytes as JSON
// encodes it, and reports whether it cut.
func cutBytes(s string, n int) (string, bool) {
	if core.EncodedLen(s)-2 <= n {
		return s, false
	}
	used := 0
	for i, r := range s {
		w := core.EncodedLen(string(r)) - 2
		if used+w > n {
			return s[:i], true
		}
		used += w
	}
	return s, false
}

// answerRules is stage 10 of an answer: every broken rule at once.
func answerRules(c *core.Cmd, b *api.DecisionAnswerFields, t *answerTarget, v *core.Violations) {
	d := t.d
	key := d.Key()
	add := func(p *problem.Problem) { v.Add(p) }
	needOption := func() {
		switch {
		case b.Option == "":
			add(problem.Validation("option", fmt.Sprintf("%s answer names the option it picks.", core.CapitalArticle(b.Kind))))
		case d.option(b.Option) == nil:
			add(invalidOption("option", b.Option))
		}
	}
	var probs []*problem.Problem
	checkText("text", b.Text, &probs)
	checkText("comment", b.Comment, &probs)
	checkText("reasoning", b.Reasoning, &probs)
	if err := checkEvidence(c, "evidence", b.Evidence, &probs); err != nil {
		add(problem.Internal(err.Error()))
	}
	for _, p := range probs {
		add(p)
	}
	switch b.Kind {
	case api.AnswerOption:
		needOption()
	case api.AnswerChange:
		needOption()
		if workflow.Blank(b.Text) {
			add(problem.Validation("text", "A change answer gives its words in text: the option, and how it changes."))
		}
	case api.AnswerOther:
		if workflow.Blank(b.Text) {
			add(problem.Validation("text", "An other answer gives its words in text."))
		}
	case api.AnswerFinal:
		needOption()
		if d.State == api.DecisionOpen {
			add(notAllowed(fmt.Sprintf("%s is not delegated; a final answers a delegated decision.", key), "Answer it with option, change or other."))
		}
		var missing []string
		if workflow.Blank(b.Reasoning) {
			missing = append(missing, "reasoning")
		}
		if len(b.Evidence) == 0 {
			missing = append(missing, "evidence")
		}
		if len(missing) > 0 && !guardReasoningRequired.Off() {
			p := problem.ReasoningRequired("A delegate's final answer needs reasoning and at least one evidence reference.", missing)
			p.Fix = "Resend with 'reasoning' and 'evidence' (an entry, attachment or URL)."
			add(p)
		}
	case api.AnswerDelegate:
		strayFields(b, add)
		switch {
		case d.State != api.DecisionOpen:
			add(notAllowed(fmt.Sprintf("%s is %s; only an open decision is delegated.", key, d.State), "Nothing to delegate."))
		case !t.j.auth.Kind.Delegable && !guardDelegable.Off():
			p := problem.NotDelegable(fmt.Sprintf("%s is a '%s' decision, which cannot be delegated.", key, d.Kind))
			p.Fix = "Answer it directly."
			add(p)
		}
		if b.DelegateTo == "" {
			add(problem.Validation("delegate_to", "A delegate answer names whom it delegates to: a member's handle or role:<label>."))
		} else if p := checkAddressee(c, "delegate_to", b.DelegateTo, t.j.mems); p != nil {
			add(p)
		} else if d.RaisedByKind == core.KindAgent && !delegateOtherThanRaiser(b.DelegateTo, d.RaisedBy, t.j.mems) && !guardDelegateNotRaiser.Off() {
			// No session of the agent that raised a request answers
			// it, so it cannot be the delegate either (A6).
			add(noEligible(c, "delegate_to", fmt.Sprintf("%s raised %s; no session of the agent that raised a request answers it, so %s leaves no one to send the final.",
				raiserHandle(t.j.mems, d.RaisedBy), key, b.DelegateTo)))
		}
	case api.AnswerRatify:
		strayFields(b, add)
		switch {
		case d.ReclassifiedToID != "":
			add(conflictWith(c, d, d.ReclassifiedToID, "is marked reclassified, so its answer is out of force and takes no ratification"))
		case d.Ratification != api.RatificationPending:
			add(notAllowed(fmt.Sprintf("%s has no ratification pending.", key), "Nothing to ratify."))
		}
	case api.AnswerOverride:
		// A recorded decision may have no options: the answer that replaces
		// its own is then in words.
		if len(d.Options) > 0 || b.Option != "" || guardOverrideWords.Off() {
			needOption()
		} else if workflow.Blank(b.Text) {
			add(problem.Validation("text", fmt.Sprintf("%s has no options: an override of it gives your answer in text.", key)))
		}
		switch {
		case d.State != api.DecisionAnswered && d.State != api.DecisionDefaulted:
			add(notAllowed(fmt.Sprintf("%s is %s; an override replaces an answer in force.", key, d.State), "Answer it instead."))
		case d.SupersededByID != "":
			add(conflictWith(c, d, d.SupersededByID, "is superseded"))
		case d.ReclassifiedToID != "":
			add(conflictWith(c, d, d.ReclassifiedToID, "is marked reclassified"))
		case humanBacked(d, t.eff):
			add(notAllowed(fmt.Sprintf("%s's answer is human-backed: only a later reversal supersedes it.", key),
				"Raise a later decision that supersedes it; it is stored as a reversal."))
		}
	}
	// The supersession this answer would make, checked as stage 10 sees
	// it; Apply's conditional update makes it under the lock (appendix A6).
	if effectiveKind(b.Kind) && b.Kind != api.AnswerOverride && d.pending() && t.sup != nil && !guardSupersedeOnce.Off() {
		switch {
		case t.sup.SupersededByID != "" && t.sup.SupersededByID != d.ID:
			add(conflictWith(c, t.sup, t.sup.SupersededByID, "is already superseded"))
		case t.sup.ReclassifiedToID != "" && t.sup.ReclassifiedToID != d.ID:
			add(conflictWith(c, t.sup, t.sup.ReclassifiedToID, "is marked reclassified"))
		case t.sup.EffectiveAnswerID != t.supAnswer:
			p := problem.SupersessionConflict(fmt.Sprintf("%s's answer changed since %s was raised to supersede it.", t.sup.Key(), key), t.sup.Key())
			p.Fix = fmt.Sprintf("Read %s's answer, then amend %s or raise a new request.", t.sup.Key(), key)
			add(p)
		}
	}
}

// delegateOtherThanRaiser reports whether a delegate names someone other
// than the agent that raised it who can write: a member's handle, or a
// role another member holds.
func delegateOtherThanRaiser(to, raisedBy string, mems []*member) bool {
	label, isRole := strings.CutPrefix(to, rolePrefix)
	for _, m := range mems {
		if m.ID == raisedBy || !m.writes() {
			continue
		}
		if (isRole && m.holds(label)) || (!isRole && m.Handle == to) {
			return true
		}
	}
	return false
}

// raiserHandle is the handle of the member whose actor id is id.
func raiserHandle(mems []*member, id string) string {
	for _, m := range mems {
		if m.ID == id {
			return m.Handle
		}
	}
	return "its raiser"
}

// strayFields refuses an option, words or reasoning on a ratify or a
// delegate, which choose nothing: stored, they would read as an answer
// that changed nothing. A comment is kept.
func strayFields(b *api.DecisionAnswerFields, add func(*problem.Problem)) {
	if guardStrayFields.Off() {
		return
	}
	for _, f := range []struct{ name, value string }{{"option", b.Option}, {"text", b.Text}, {"reasoning", b.Reasoning}} {
		if f.value != "" {
			add(problem.Validation(f.name, fmt.Sprintf("%s answer chooses nothing, so it takes no %s; say why in comment.", core.CapitalArticle(b.Kind), f.name)))
		}
	}
}

// conflictWith is 409 supersession_conflict naming the newer decision.
func conflictWith(c *core.Cmd, d *row, newerID, what string) *problem.Problem {
	keys, err := keysOf(c.Ctx, c.Q, c.WS, c.WSKey, []string{newerID})
	if err != nil {
		return problem.Internal(err.Error())
	}
	newer := keys[newerID]
	return problem.SupersessionConflict(fmt.Sprintf("%s %s, by %s.", d.Key(), what, newer), newer)
}

// answerApply records the answer and its effects, in one command.
func answerApply(c *core.Cmd, b *api.DecisionAnswerFields, t *answerTarget) (*api.DecisionAnswerOut, error) {
	d := t.d
	a := newAnswer(c, t.sp, d, b)
	// Of several asked, the one the answerer answered for: the first that
	// names them, else the first (R49, R406).
	if p := t.j.namedIn(d.to()); p != "" {
		a.Addressee = p
	}
	switch b.Kind {
	case api.AnswerDelegate:
		return delegateApply(c, t, a)
	case api.AnswerRatify:
		return ratifyApply(c, t, a)
	}
	s, err := settle(c, t, a, settleOpts{})
	if err != nil {
		return nil, err
	}
	out := &api.DecisionAnswerOut{Decision: refOf(d), Answer: a.ID, Unblocked: s.unblocked, Superseded: s.superseded,
		Overridden: s.overridden, EntriesCreated: s.entries, EventSeq: s.seq, ResolvedDelegation: b.Kind == api.AnswerFinal}
	by := ackActor(a, c.Actor.Handle)
	out.AnsweredBy = &by
	if out.Unblocked == nil {
		out.Unblocked = []string{}
	}
	if out.EntriesCreated == nil {
		out.EntriesCreated = []api.EntryCreated{}
	}
	fitAnswer(out)
	return out, nil
}

// newAnswer is the answer a command records: its words byte for byte, the
// answerer's full identity as at the answer (I4), the addressee it
// answered for (ruling R49), whether it is human-backed, and the config
// version it was judged under.
func newAnswer(c *core.Cmd, sp *space, d *row, b *api.DecisionAnswerFields) *answer {
	ac := c.Actor
	a := &answer{ID: clock.NewID(AnswerIDPrefix), DecisionID: d.ID, Kind: b.Kind, Option: b.Option, Text: b.Text, Comment: b.Comment,
		Reasoning: b.Reasoning, Evidence: nonNilRefs(b.Evidence), Images: b.Images, DelegateTo: b.DelegateTo, RequestsRatification: b.RequestsRatification,
		ConfigVersion: sp.ConfigVersion, Addressee: d.Addressee, By: ac.ID, ByKind: ac.Kind, Credential: ac.Cred,
		CredentialID: ac.CredentialID, Session: ac.SessionID, Connection: ac.ConnectionID, HostLabel: ac.HostLabel,
		ActingRole: ac.Roles[c.WS], Client: clientOf(ac), ClientHint: b.ClientHint, At: c.Now}
	a.HumanBacked = ac.Kind == core.KindHuman && (ac.Cred == core.CredWebSession || guardTokenNotBacked.Off())
	if c.Batch != nil {
		a.Batch = c.Batch.Key
	}
	if b.Kind == api.AnswerOverride && d.EffectiveAnswerID != "" {
		a.Overrides = d.EffectiveAnswerID
	}
	return a
}

// clientOf is the client an answer came through: web for a web session,
// else cli or mcp as the client reported, else api (appendix E2).
func clientOf(a *core.Actor) string {
	switch {
	case a.IsSystem():
		return ""
	case a.Cred == core.CredWebSession:
		return "web"
	case a.Client == "cli" || a.Client == "mcp":
		return a.Client
	}
	return "api"
}

// insertAnswer inserts an answer row, insert-only from then on (I13),
// after its event, then resolves its pictures and the attachments its
// evidence names (slice 4 plan, ruling 22).
func insertAnswer(c *core.Cmd, d *row, a *answer) error {
	ev := string(canon.MustMarshal(evidenceValues(a.Evidence)))
	images := string(canon.MustMarshal(imageValues(a.Images)))
	_, err := c.Q.ExecContext(c.Ctx, `INSERT INTO decision_answer (id, workspace_id, decision_id, seq, kind, option_key, text, comment,
		reasoning, evidence, delegate_to, overrides_answer_id, requests_ratification, human_backed, config_version, addressee, source,
		answered_by, answered_by_kind, credential, credential_id, session_id, connection_id, host_label, acting_role, client, client_hint,
		batch, at, images, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
		a.ID, c.WS, a.DecisionID, a.Seq, a.Kind, nullable(a.Option), nullable(a.Text), nullable(a.Comment), nullable(a.Reasoning), ev,
		nullable(a.DelegateTo), nullable(a.Overrides), boolInt(a.RequestsRatification), boolInt(a.HumanBacked), a.ConfigVersion,
		nullable(a.Addressee), nullable(a.Source), a.By, a.ByKind, a.Credential, a.CredentialID, a.Session, a.Connection, a.HostLabel,
		a.ActingRole, a.Client, nullable(a.ClientHint), nullable(a.Batch), a.At, images, c.Now, c.Actor.ID, c.Now, c.Actor.ID)
	if err != nil {
		return err
	}
	field := ""
	if c.Batch != nil {
		field = fmt.Sprintf("items[%d].", c.Batch.Index)
	}
	return resolveAnswer(c, d, a.ID, a.Images, a.Evidence, field)
}

// payloadOf is an answer as its event carries it.
func payloadOf(d *row, a *answer) answerPayload {
	return answerPayload{Key: d.Key(), Answer: a.ID, Kind: a.Kind, Option: a.Option, Text: a.Text, Comment: a.Comment,
		Reasoning: a.Reasoning, Evidence: a.Evidence, Images: a.Images, DelegateTo: a.DelegateTo, RequestsRatification: a.RequestsRatification,
		HumanBacked: a.HumanBacked, ViaToken: a.viaToken(), ConfigVersion: a.ConfigVersion, Addressee: a.Addressee, Source: a.Source,
		Client: a.Client, ClientHint: a.ClientHint, Batch: a.Batch, Unblocked: []string{}}
}

// ackActor is the answerer as an acknowledgement names it (appendix F18):
// handle, kind, host label and session.
func ackActor(a *answer, handle string) api.Actor {
	return api.Actor{Handle: handle, Kind: a.ByKind, HostLabel: a.HostLabel, Session: a.Session}
}

// actorOfAnswer is an answer's answerer as the API shows it, from its own
// columns: the identity as at the answer (I4).
func actorOfAnswer(a *answer, handle string) api.Actor {
	return api.Actor{ID: a.By, Handle: handle, Kind: a.ByKind, Credential: a.Credential, CredentialID: a.CredentialID, Connection: a.Connection,
		HostLabel: a.HostLabel, Session: a.Session, Role: a.ActingRole, Client: a.Client}
}

// settleOpts change how settle records an effective answer: the deadline
// job's default.
type settleOpts struct {
	// event is the event type (decision.answered when empty).
	event string
	// payload adds to the answer's payload.
	deadline, appliedAt int64
}

// settled is what settle did.
type settled struct {
	seq        int64
	unblocked  []string
	superseded []string
	overridden []string
	entries    []api.EntryCreated
}

// settle records an effective answer a to decision d and its effects in
// one command (slice 2b plan, section 2): the insert-only answer row; the
// effective answer; A6's conditional supersession; satisfied waits
// closed; a decision entry on every ticket that waited on it or carries an
// entry of its chain, older ones collapsed (superseded, overridden); and
// ratification pending when asked.
func settle(c *core.Cmd, t *answerTarget, a *answer, o settleOpts) (*settled, error) {
	d := t.d
	wasPending := d.pending()
	k, _, _ := t.sp.Config.DecisionKindByName(d.Kind)
	prev := t.eff
	s := &settled{}

	// Ratification (appendix A6): asked by the asker, the answerer or the
	// kind, for an answer no human gave on the web; it blocks only if the
	// kind says so.
	ratification, ratifiedBy, due := d.Ratification, d.RatifiedBy, d.RatificationDue
	needs := !a.HumanBacked && k.Ratification != "" && k.Ratification != workflow.RatificationNone &&
		(k.Ratification == workflow.RatificationRequired || d.RequiresRatification || a.RequestsRatification)
	// A share with confirm (R406 part 4): its sharer ratifies the answer
	// anyone else gives, a person's too, and it blocks until they do.
	conf := d.confirmer()
	byConfirm := conf != nil && a.Kind != api.AnswerOverride && a.By != conf.By && !guardConfirmRatifies.Off()
	needs = needs || byConfirm
	if a.Kind == api.AnswerOverride && ratification == api.RatificationPending {
		ratification, due = api.RatificationOverridden, 0
	}
	blocksOnRatify := false
	if needs {
		ratification = api.RatificationPending
		var err error
		if byConfirm {
			ratifiedBy, blocksOnRatify, due = conf.ByHandle, true, 0
		} else if ratifiedBy, err = ratifierOf(c, k, d); err != nil {
			return nil, err
		}
		switch {
		case byConfirm:
		case k.RatificationBlocks:
			blocksOnRatify, due = true, 0
		default:
			due = c.Now + k.StandsAfter()*1000
		}
	} else if a.Kind != api.AnswerOverride {
		ratification, ratifiedBy, due = "", "", 0
	}

	// The tickets it unblocks: those waiting on it now, unless a pending
	// ratification of a kind that says so keeps them waiting.
	satisfy := !blocksOnRatify && !guardAnswerClosesWaits.Off()
	var ticketIDs []string
	entryTickets := []string{}
	seen := map[string]bool{}
	keyOfTicket := map[string]string{}
	for _, w := range t.opens {
		keyOfTicket[w.TicketID] = w.TicketKey
		if satisfy {
			s.unblocked = append(s.unblocked, w.TicketKey)
		}
		if !seen[w.TicketID] {
			seen[w.TicketID] = true
			entryTickets = append(entryTickets, w.TicketID)
		}
		ticketIDs = append(ticketIDs, w.TicketID)
	}
	// And those carrying an entry of an earlier decision in its chain, or,
	// for an override, of the answer it overrides (appendix A6).
	var chainIDs []string
	if t.sup != nil && !guardChainEntries.Off() {
		chain, err := chainOf(c.Ctx, c.Q, c.WS, t.sup)
		if err != nil {
			return nil, err
		}
		for _, x := range chain {
			chainIDs = append(chainIDs, x.ID)
		}
	}
	if a.Kind == api.AnswerOverride {
		chainIDs = append(chainIDs, d.ID)
	}
	if len(chainIDs) > 0 {
		carried, err := ticketsCarrying(c.Ctx, c.Q, c.WS, chainIDs)
		if err != nil {
			return nil, err
		}
		for _, x := range carried {
			keyOfTicket[x.id] = x.key
			if !seen[x.id] {
				seen[x.id] = true
				entryTickets = append(entryTickets, x.id)
				ticketIDs = append(ticketIDs, x.id)
			}
		}
	}
	// And the tickets it is about, with no wait (R105): the answer is
	// written on each as on those it blocks, and their assignees are told.
	about, err := aboutOf(c.Ctx, c.Q, c.WS, d.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range about {
		keyOfTicket[x.id] = x.key
		if !seen[x.id] {
			seen[x.id] = true
			ticketIDs = append(ticketIDs, x.id)
			if !guardDecisionAbout.Off() {
				entryTickets = append(entryTickets, x.id)
			}
		}
	}
	if t.sup != nil && wasPending {
		s.superseded = []string{t.sup.Key()}
	}
	if a.Kind == api.AnswerOverride && prev != nil {
		s.overridden = []string{prev.ID}
	}

	// The answer's event, then its row: the event's sequence is the
	// answer's.
	state := api.DecisionAnswered
	if a.Kind == api.AnswerDefault {
		state = api.DecisionDefaulted
	}
	pl := payloadOf(d, a)
	pl.State, pl.Ratification, pl.RatifiedBy, pl.RatificationDue, pl.Effective = state, ratification, ratifiedBy, due, true
	if wasPending {
		pl.Leanings = leaningsView(d) // closed by the answer (R406 part 4)
	}
	pl.Unblocked = nonNil(s.unblocked)
	if len(s.superseded) > 0 {
		pl.Superseded = s.superseded[0]
	}
	pl.Overridden = s.overridden
	pl.Deadline, pl.AppliedAt = o.deadline, o.appliedAt
	typ := EventAnswered
	if o.event != "" {
		typ = o.event
	}
	version := d.Version + 1
	seq, err := emit(c, d, typ, version, ticketIDs, pl)
	if err != nil {
		return nil, err
	}
	s.seq, a.Seq = seq, seq
	if err := insertAnswer(c, d, a); err != nil {
		return nil, err
	}
	answers, err := answersOf(c.Ctx, c.Q, c.WS, d.ID)
	if err != nil {
		return nil, err
	}
	d.SearchText = searchText(d, answers)
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET state = ?, effective_answer_id = ?, ratification = ?, ratified_by = ?,
		ratification_due = ?, search_text = ?, version = ?, updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
		state, a.ID, nullable(ratification), nullable(ratifiedBy), nullableInt(due), d.SearchText, version, c.Now, c.Actor.ID,
		c.WS, d.ID, d.Version)
	if err := oneRow(res, err, d.Key()); err != nil {
		return nil, err
	}
	d.State, d.EffectiveAnswerID, d.Ratification, d.RatifiedBy, d.RatificationDue, d.Version = state, a.ID, ratification, ratifiedBy, due, version

	// An override: the event naming what it overrode.
	if a.Kind == api.AnswerOverride && prev != nil {
		if _, err := emit(c, d, EventOverridden, version, ticketIDs, overriddenPayload{Key: d.Key(), Overridden: s.overridden, By: a.ID}); err != nil {
			return nil, err
		}
	}

	// Supersession (appendix A6): the conditional update must change one
	// row; only one answer supersedes a decision.
	if t.sup != nil && wasPending {
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET superseded_by_id = ?, version = version + 1, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ? AND superseded_by_id IS NULL AND (reclassified_to_id IS NULL OR reclassified_to_id = ?)
			AND state IN ('answered', 'defaulted')`, d.ID, c.Now, c.Actor.ID, c.WS, t.sup.ID, d.ID)
		if err != nil {
			return nil, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if n != 1 {
			if guardSupersedeOnce.Off() {
				return nil, fmt.Errorf("%s: superseding %s changed %d rows", d.Key(), t.sup.Key(), n)
			}
			return nil, conflictWith(c, t.sup, t.sup.SupersededByID, "is already superseded")
		}
		supTickets, err := ticketsCarrying(c.Ctx, c.Q, c.WS, []string{t.sup.ID})
		if err != nil {
			return nil, err
		}
		var ids []string
		for _, x := range supTickets {
			ids = append(ids, x.id)
		}
		if _, err := emit(c, t.sup, EventSuperseded, t.sup.Version+1, ids, supersededPayload{Key: t.sup.Key(), By: d.Key()}); err != nil {
			return nil, err
		}
		t.sup.SupersededByID = d.ID
		t.sup.Version++
	}

	// The waits it satisfies.
	if satisfy {
		if _, err := wait.Satisfy(c, wait.KindDecision, d.ID); err != nil {
			return nil, err
		}
	}

	// A decision entry on each ticket concerned, byte for byte (I13).
	byTicket := map[string]string{}
	fields := api.DecisionEntryFields{Decision: d.Key(), Answer: a.ID, Kind: d.Kind, AnswerKind: a.Kind, Option: a.Option,
		Comment: a.Comment, Reasoning: a.Reasoning, Images: a.Images, HumanBacked: a.HumanBacked, Own: d.ownEntry(), Text: a.Text}
	if t.sup != nil {
		fields.Supersedes = t.sup.Key()
	}
	refs, err := refsOf(c, entryTickets, keyOfTicket)
	if err != nil {
		return nil, err
	}
	for _, r := range refs {
		id, err := entry.AppendDecision(c, r, fields)
		if err != nil {
			return nil, err
		}
		byTicket[r.ID] = id
		s.entries = append(s.entries, api.EntryCreated{Ticket: r.Key, Entry: id})
	}
	// Older entries collapse, naming the newer entry on their ticket.
	if a.Kind == api.AnswerOverride && prev != nil && !guardOverrideEntries.Off() {
		if err := entry.SetAnswerEntriesBy(c, prev.ID, api.EntryOverridden, byTicket); err != nil {
			return nil, err
		}
	}
	if t.sup != nil && wasPending {
		if err := entry.SetDecisionEntriesBy(c, t.sup.ID, api.EntrySuperseded, byTicket); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// ratifierOf is who ratifies an answer (appendix A6): the kind's
// ratified_by; else the asker's responsible human, and a human asker
// their own.
func ratifierOf(c *core.Cmd, k workflow.DecisionKind, d *row) (string, error) {
	if k.RatifiedBy != "" {
		return k.RatifiedBy, nil
	}
	if d.RaisedByKind == core.KindHuman {
		return handleOf(c.Ctx, c.Q, d.RaisedBy)
	}
	a, err := eventActor(c.Ctx, c.Q, c.WS, d.CreatedSeq)
	if err != nil {
		return "", err
	}
	if a.Responsible != "" {
		return a.Responsible, nil
	}
	return rolePrefix + "owner", nil
}

// chainOf lists a decision and the earlier decisions it supersedes, in
// turn, newest first.
func chainOf(ctx context.Context, q store.Queryer, ws int64, d *row) ([]*row, error) {
	out := []*row{d}
	seen := map[string]bool{d.ID: true}
	for cur := d; cur.SupersedesID != "" && len(out) < 100; {
		next, err := byID(ctx, q, ws, cur.SupersedesID)
		if err != nil {
			return nil, err
		}
		if next == nil || seen[next.ID] {
			break
		}
		seen[next.ID] = true
		out = append(out, next)
		cur = next
	}
	return out, nil
}

type ticketKey struct{ id, key string }

// ticketsCarrying lists the tickets carrying a decision entry of any of
// the decisions named, by number.
func ticketsCarrying(ctx context.Context, q store.Queryer, ws int64, decisionIDs []string) ([]ticketKey, error) {
	if len(decisionIDs) == 0 {
		return nil, nil
	}
	args := []any{ws}
	for _, id := range decisionIDs {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT t.id, t.number, w.key FROM entry en
		JOIN ticket t ON t.workspace_id = en.workspace_id AND t.id = en.ticket_id JOIN workspace w ON w.id = t.workspace_id
		WHERE en.workspace_id = ? AND en.type = 'decision' AND en.decision_id IN (`+placeholders(len(decisionIDs))+`) ORDER BY t.number`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ticketKey
	for rows.Next() {
		var id, wsKey string
		var n int64
		if err := rows.Scan(&id, &n, &wsKey); err != nil {
			return nil, err
		}
		out = append(out, ticketKey{id: id, key: fmt.Sprintf("%s-%d", wsKey, n)})
	}
	return out, rows.Err()
}

// refsOf reads the refs of the tickets named, in order.
func refsOf(c *core.Cmd, ids []string, keys map[string]string) ([]*ticket.Ref, error) {
	var out []*ticket.Ref
	for _, id := range ids {
		key := keys[id]
		if key == "" {
			continue
		}
		r, err := ticket.LoadRef(c, key)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// delegateApply records a delegation: the decision delegated to a member
// or a role, whose final then answers it.
func delegateApply(c *core.Cmd, t *answerTarget, a *answer) (*api.DecisionAnswerOut, error) {
	d := t.d
	version := d.Version + 1
	pl := payloadOf(d, a)
	pl.State = api.DecisionDelegated
	var ids []string
	for _, w := range t.opens {
		ids = append(ids, w.TicketID)
	}
	seq, err := emit(c, d, EventAnswered, version, ids, pl)
	if err != nil {
		return nil, err
	}
	a.Seq = seq
	if err := insertAnswer(c, d, a); err != nil {
		return nil, err
	}
	answers, err := answersOf(c.Ctx, c.Q, c.WS, d.ID)
	if err != nil {
		return nil, err
	}
	d.SearchText = searchText(d, answers)
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET state = 'delegated', delegated_to = ?, search_text = ?, version = ?,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
		a.DelegateTo, d.SearchText, version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
	if err := oneRow(res, err, d.Key()); err != nil {
		return nil, err
	}
	d.State, d.DelegatedTo, d.Version = api.DecisionDelegated, a.DelegateTo, version
	by := ackActor(a, c.Actor.Handle)
	out := &api.DecisionAnswerOut{Decision: refOf(d), Answer: a.ID, AnsweredBy: &by, Unblocked: []string{},
		EntriesCreated: []api.EntryCreated{}, EventSeq: seq}
	fitAnswer(out)
	return out, nil
}

// ratifyApply records a human's ratification: the decision becomes
// human-backed; a ratification that kept its waits open closes them.
func ratifyApply(c *core.Cmd, t *answerTarget, a *answer) (*api.DecisionAnswerOut, error) {
	d := t.d
	version := d.Version + 1
	pl := payloadOf(d, a)
	pl.State, pl.Ratification, pl.RatifiedBy = d.State, api.RatificationRatified, d.RatifiedBy
	var ids []string
	for _, w := range t.opens {
		ids = append(ids, w.TicketID)
		pl.Unblocked = append(pl.Unblocked, w.TicketKey)
	}
	seq, err := emit(c, d, EventAnswered, version, ids, pl)
	if err != nil {
		return nil, err
	}
	a.Seq = seq
	if err := insertAnswer(c, d, a); err != nil {
		return nil, err
	}
	answers, err := answersOf(c.Ctx, c.Q, c.WS, d.ID)
	if err != nil {
		return nil, err
	}
	d.SearchText = searchText(d, answers)
	res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET ratification = 'ratified', ratification_due = NULL, search_text = ?, version = ?,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ? AND version = ?`,
		d.SearchText, version, c.Now, c.Actor.ID, c.WS, d.ID, d.Version)
	if err := oneRow(res, err, d.Key()); err != nil {
		return nil, err
	}
	d.Ratification, d.RatificationDue, d.Version = api.RatificationRatified, 0, version
	if len(t.opens) > 0 {
		if _, err := wait.Satisfy(c, wait.KindDecision, d.ID); err != nil {
			return nil, err
		}
	}
	by := ackActor(a, c.Actor.Handle)
	out := &api.DecisionAnswerOut{Decision: refOf(d), Answer: a.ID, AnsweredBy: &by, Unblocked: nonNil(pl.Unblocked),
		EntriesCreated: []api.EntryCreated{}, EventSeq: seq}
	fitAnswer(out)
	return out, nil
}

// refOf is a decision as an acknowledgement names it.
func refOf(d *row) api.DecisionRef {
	return api.DecisionRef{Key: d.Key(), Kind: d.Kind, State: d.State, Version: d.Version, Ratification: d.Ratification,
		RatifiedBy: d.RatifiedBy, SupersedesVersion: d.SupersedesVersion}
}

// briefOf is an answer in a row, a refusal or the current-state view: its
// words verbatim (a caller cuts them), the option's label, who and when.
func briefOf(d *row, a *answer, by api.Actor) api.DecisionAnswerBrief {
	b := api.DecisionAnswerBrief{Kind: a.Kind, Option: a.Option, Text: a.Text, Comment: a.Comment, By: by, At: a.At, ViaToken: a.viaToken()}
	if o := d.option(a.Option); o != nil {
		b.Label = o.Label
	}
	return b
}
