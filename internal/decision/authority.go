package decision

import (
	"context"
	"fmt"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The authority guards (slice 2b plan, sections 4 and 7). Each is
// switched off only in a guardtest build, where the test guardcases.txt
// names must then fail.
var (
	guardEffectiveAuthority = guard.Declare("effective_authority",
		"an agent's answer is judged by whether its kind's rule admits agents, ignoring that the request is human-only")
	guardAddresseeHumanOnly = guard.Declare("addressee_human_only",
		"a request addressed to a human, any_human or role owner keeps its kind's rule, so agents may answer it")
	guardSelfAnswer = guard.Declare("self_answer",
		"a session of the agent that raised a request may answer it")
	guardNotAddressee = guard.Declare("not_addressee",
		"an agent may answer a request addressed to another actor or role")
	guardRatifyFloor = guard.Declare("ratify_floor",
		"ratify needs neither a web session nor the kind's ratified_by: an agent or anyone may ratify")
	guardTokenNotBacked = guard.Declare("token_not_backed",
		"a human's answer from a token is recorded human-backed, as a web session's is")
	guardRecordFloor = guard.Declare("record_floor",
		"decision.record passes without the kind's authority: any member records a decision of any kind")
	guardEscalateAdmins = guard.Declare("escalate_admins",
		"after escalation an admin without the kind's role still may not answer")
	guardAgentsCan = guard.Declare("agents_can",
		"a request no agent can answer as addressed (its role's agents not admitted, or only the raiser holding it) is taken as one agents may answer: its default applies and who_can names agents")
	guardFinalNotDelegated = guard.Declare("final_not_delegated",
		"an agent's final to a decision never delegated is refused as addressed to no one (not_addressee naming nobody), not by the decision's state")
	guardOthersMayAnswer = guard.Declare("others_may_answer",
		"with others_may_answer false, a human still answers a request addressed to another human, as if the setting were on")
	guardAddresseesHumanOnly = guard.Declare("addressees_human_only",
		"a request asking several keeps its kind's rule unless its first addressee is a person, so an agent addressed beside a person may answer it")
	guardAddressedEach = guard.Declare("addressed_each",
		"only a request's first addressee is asked it: the others asked neither count it on the Dashboard nor answer it as addressed")
	guardAddresseeMayAnswer = guard.Declare("addressee_may_answer",
		"a request may be raised to, amended to ask, or reclassified while it asks a person or a role none of whose holders may answer its kind, so nobody counts it on the Dashboard until it escalates")
)

// to is everyone a request asks (R406): its addressees, or its addressee
// alone.
func (d *row) to() []string {
	if len(d.Addressees) > 0 {
		return d.Addressees
	}
	if d.Addressee == "" {
		return nil
	}
	return []string{d.Addressee}
}

// each is the addressees a rule reads as asked: every one.
func each(to []string) []string {
	if len(to) > 1 && guardAddressedEach.Off() {
		return to[:1] // the guard case: the first alone
	}
	return to
}

// authority is a request's effective authority (appendix A6): its kind's
// rule, made human-only by an addressee that is a human, any_human or role
// owner. Every answer, default and token rule reads it, never the kind
// alone.
type authority struct {
	Kind workflow.DecisionKind
	// Known is false when the config no longer names the kind: the
	// request is then human-only, open to any human member.
	Known bool
	// HumanOnly says no agent may answer.
	HumanOnly bool
	// AnyAgent admits any agent addressed or holding the addressed role;
	// AgentRoles admits agents acting in these roles.
	AnyAgent   bool
	AgentRoles []string
}

// humanAddressee reports whether an addressee makes a request human-only:
// a human member's handle, any_human or role owner (appendix A6).
func humanAddressee(addressee string, mems []*member) bool {
	switch {
	case addressee == anyHuman, addressee == rolePrefix+"owner":
		return true
	case strings.HasPrefix(addressee, rolePrefix):
		return false
	}
	for _, m := range mems {
		if m.Handle == addressee {
			return m.Kind == core.KindHuman
		}
	}
	return false
}

// humanAmong reports whether any of a request's addressees makes it
// human-only (R406): one person among several is enough.
func humanAmong(addressees []string, mems []*member) bool {
	for i, a := range addressees {
		if i > 0 && guardAddresseesHumanOnly.Off() {
			break // the guard case: the first alone
		}
		if humanAddressee(a, mems) {
			return true
		}
	}
	return false
}

// effective returns a request's effective authority under cfg, asking
// addressees.
func effective(cfg *workflow.Config, kind string, addressees []string, mems []*member) authority {
	k, _, ok := cfg.DecisionKindByName(kind)
	a := authority{Kind: k, Known: ok, HumanOnly: true}
	if !ok {
		a.Kind = workflow.DecisionKind{Name: kind, AnswerableBy: []string{workflow.AnswerableHuman}}
		return a
	}
	kindHumanOnly := k.HumanOnly()
	if guardEffectiveAuthority.Off() {
		// The guard case: the kind's rule alone, as if no addressee
		// tightened it, and agents admitted whatever it says.
		a.HumanOnly = false
		a.AnyAgent = true
		return a
	}
	a.HumanOnly = kindHumanOnly || (humanAmong(addressees, mems) && !guardAddresseeHumanOnly.Off())
	for _, x := range k.AnswerableBy {
		switch {
		case x == workflow.AnswerableAny:
			a.AnyAgent = true
		case strings.HasPrefix(x, workflow.AnswerableRolePrefix):
			a.AgentRoles = append(a.AgentRoles, strings.TrimPrefix(x, workflow.AnswerableRolePrefix))
		}
	}
	return a
}

// agentMay reports whether an agent acting in role may answer under the
// authority at all (before whether it is addressed).
func (a authority) agentMay(role string) bool {
	if a.HumanOnly {
		return false
	}
	return a.AnyAgent || contains(a.AgentRoles, role)
}

// humanMay reports whether a human member may answer under the authority:
// one holding a role the kind names, any human member when it names none,
// and after escalation the workspace's admins too (appendix A6).
func (a authority) humanMay(m *member, escalated bool) bool {
	if m == nil || m.Kind != core.KindHuman || !m.writes() {
		return false
	}
	if len(a.Kind.Roles) == 0 {
		return true
	}
	for _, r := range a.Kind.Roles {
		if m.holds(r) {
			return true
		}
	}
	return escalated && m.Access == "admin" && !guardEscalateAdmins.Off()
}

// orderOf is a kind's place in the strictest-first order (appendix A6): a
// human-only kind is stricter than any kind agents may answer; otherwise
// the kind listed earlier is stricter. -1 for a kind the config lacks.
func stricter(cfg *workflow.Config, a, b string) bool {
	ka, ia, oka := cfg.DecisionKindByName(a)
	kb, ib, okb := cfg.DecisionKindByName(b)
	if !oka || !okb {
		return false
	}
	ha, hb := ka.HumanOnly(), kb.HumanOnly()
	if ha != hb {
		return ha
	}
	return ia < ib
}

// judge is what an operation knows when it judges who may act on a
// decision: the command, the workspace and its members, the decision and
// its effective authority, and the caller.
type judge struct {
	c    *core.Cmd
	sp   *space
	d    *row
	mems []*member
	auth authority
	me   *member
}

func newJudge(c *core.Cmd, sp *space, d *row) (*judge, error) {
	mems, err := members(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	if err := withShares(c.Ctx, c.Q, c.WS, d); err != nil {
		return nil, err
	}
	j := &judge{c: c, sp: sp, d: d, mems: mems}
	for _, m := range mems {
		if m.ID == c.Actor.ID {
			j.me = m
		}
	}
	j.auth = effective(&sp.Config, d.Kind, d.to(), mems)
	return j, nil
}

func (j *judge) human() bool { return j.c.Actor.Kind == core.KindHuman }

func (j *judge) web() bool { return j.c.Actor.Cred == core.CredWebSession && j.human() }

func (j *judge) agent() bool { return j.c.Actor.Kind == core.KindAgent }

// role is the caller's acting role in the workspace (an agent's).
func (j *judge) role() string { return j.c.Actor.Roles[j.c.WS] }

// holds reports whether the caller acts with role: an agent's acting
// role, a human's labels.
func (j *judge) holds(role string) bool {
	if j.agent() {
		return j.role() == role
	}
	return j.me != nil && j.me.holds(role)
}

// names reports whether a party (a handle, role:<label>) names the caller.
func (j *judge) names(party string) bool {
	if label, ok := strings.CutPrefix(party, rolePrefix); ok {
		return j.holds(label)
	}
	return party != "" && party == j.c.Actor.Handle
}

// addressed reports whether the request is addressed to the caller, or to
// a role the caller acts in, among everyone it asks.
func (j *judge) addressed() bool { return j.namedIn(j.d.to()) != "" }

// namedIn is the first of parties that names the caller, or "".
func (j *judge) namedIn(parties []string) string {
	for _, p := range each(parties) {
		if j.names(p) {
			return p
		}
	}
	return ""
}

// raisedByMe reports whether the caller is the agent that raised the
// request (appendix A6: self_answer binds agents only).
func (j *judge) raisedByMe() bool {
	return j.agent() && j.d.RaisedBy == j.c.Actor.ID
}

// whoCan names who may answer under the effective authority: the humans
// in a web session with the kind's roles; and, where agents may answer,
// the addressee.
func (j *judge) whoCan() problem.WhoCan {
	return whoCanAnswer(j.c, j.auth, j.d, j.mems)
}

func whoCanAnswer(c *core.Cmd, a authority, d *row, mems []*member) problem.WhoCan {
	q := core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Credential: core.CredWebSession, Access: []string{"admin", "member"},
		Roles: a.Kind.Roles}
	who := c.WhoCan(q)
	if d != nil && d.EscalatedAt > 0 && len(a.Kind.Roles) > 0 {
		admins := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Access: []string{"admin"}})
		for _, p := range admins.Actors {
			if !contains(who.Actors, p) && len(who.Actors) < core.MaxWhoCan {
				who.Actors = append(who.Actors, p)
			}
		}
		who.Access = []string{"admin", "member"}
	}
	addAgents(&who, a, d, mems)
	return who
}

// addAgents adds to who_can the agents who may answer as addressed (A6):
// an agent addressee the kind admits, by handle, or the addressed role
// when the kind admits agents in it. Where no agent could answer, who_can
// names humans only.
func addAgents(who *problem.WhoCan, a authority, d *row, mems []*member) {
	if a.HumanOnly {
		return
	}
	if guardAgentsCan.Off() {
		// The guard case: every agent role the kind names, and the
		// addressees, whether or not an agent could answer as addressed.
		who.Kind, who.Credential = "", ""
		for _, r := range a.AgentRoles {
			if !contains(who.Roles, r) {
				who.Roles = append(who.Roles, r)
			}
		}
		if d != nil {
			addParties(who, d.to())
		}
		return
	}
	if d == nil || !agentsCan(a, d.to(), d.RaisedBy, mems) {
		return
	}
	who.Kind, who.Credential = "", ""
	addParties(who, d.to())
}

// addParties adds each addressee to who_can: a role by its label, anyone
// else by handle; any_human names no one.
func addParties(who *problem.WhoCan, to []string) {
	for _, p := range to {
		if label, ok := strings.CutPrefix(p, rolePrefix); ok {
			if !contains(who.Roles, label) {
				who.Roles = append(who.Roles, label)
			}
			continue
		}
		if p != anyHuman && p != "" && !contains(who.Actors, p) && len(who.Actors) < core.MaxWhoCan {
			who.Actors = append(who.Actors, p)
		}
	}
}

// humanOnlyDecision is 403 human_only_decision: outside the caller's
// effective authority (appendix A6, F11), recorded in the security-event
// stream.
func (j *judge) humanOnlyDecision(detail string) error {
	who := j.whoCan()
	if detail == "" {
		detail = j.authorityText()
	}
	return j.c.Refuse(problem.HumanOnlyDecision(detail, who))
}

// authorityText says who may answer the decision: "PA-D7 is a 'reversal'
// decision; in PA only humans with role owner may answer it.", or, where
// the addressee made it human-only, "PA-D3 is a 'technical' decision
// addressed to lead, so in PA only humans may answer it."
func (j *judge) authorityText() string {
	key, k := j.d.Key(), j.auth.Kind
	who := "humans"
	if len(k.Roles) > 0 {
		who = "humans with role " + strings.Join(k.Roles, " or ")
	}
	if j.auth.HumanOnly {
		if !k.HumanOnly() {
			return fmt.Sprintf("%s is a '%s' decision addressed to %s, so in %s only %s may answer it.", key, k.Name, core.AndList(j.d.to()), j.c.WSKey, who)
		}
		return fmt.Sprintf("%s is a '%s' decision; in %s only %s may answer it.", key, k.Name, j.c.WSKey, who)
	}
	agents := "agents addressed or acting in the addressed role"
	if !j.auth.AnyAgent {
		agents = "agents acting as " + strings.Join(j.auth.AgentRoles, " or ")
	}
	if len(k.Roles) == 0 {
		who = "human members"
	}
	return fmt.Sprintf("%s is a '%s' decision; in %s %s and %s may answer it.", key, k.Name, j.c.WSKey, who, agents)
}

// humanOnly is 403 human_only: a human's answer from a token where a web
// session is needed (appendix A3), recorded in the security-event stream.
func (j *judge) humanOnly(what string) error {
	who := j.c.WhoCan(core.WhoCanQuery{Workspace: j.c.WS, Kind: core.KindHuman, Credential: core.CredWebSession,
		Access: []string{"admin", "member"}, Roles: j.auth.Kind.Roles})
	return j.c.Refuse(problem.HumanOnly(fmt.Sprintf("%s needs a web session; %s.", what, j.c.Actor.Describe()), who))
}

// checkHumanAnswer is the check every human answer passes: a web session
// where the request is human-only, or answers_need_web is on (the
// default); then the kind's roles, or an admin after escalation.
func (j *judge) checkHumanAnswer(what string, needWeb bool) error {
	if !j.web() && (needWeb || j.auth.HumanOnly || j.sp.Config.AnswersNeedWebOn()) {
		return j.humanOnly(what)
	}
	if !j.auth.humanMay(j.me, j.d.EscalatedAt > 0) {
		return j.humanOnlyDecision("")
	}
	return nil
}

// checkPlain judges a plain answer (option, change, other), or a final
// (delegate true): a human within the effective authority, or an agent the
// authority admits, addressed (or the delegate), and not the raiser's
// actor. The order is the plan's: human_only_decision, self_answer,
// not_addressee.
func (j *judge) checkPlain(final bool) error {
	key := j.d.Key()
	if j.human() {
		if final && !j.names(j.d.DelegatedTo) && j.d.State == api.DecisionDelegated {
			// A human with authority takes a delegated decision back with a
			// plain answer; a final is the delegate's.
			if j.auth.humanMay(j.me, j.d.EscalatedAt > 0) {
				return problem.TransitionNotAllowed(fmt.Sprintf("%s is delegated to %s; a final is the delegate's. Answer it directly to take it back.",
					key, j.d.DelegatedTo), j.d.State, api.AnswerFinal, []string{api.AnswerOption, api.AnswerChange, api.AnswerOther})
			}
		}
		if final && j.names(j.d.DelegatedTo) {
			if !j.web() && (j.auth.HumanOnly || j.sp.Config.AnswersNeedWebOn()) {
				return j.humanOnly("Answering " + key)
			}
			return nil
		}
		if err := j.checkHumanAnswer("Answering "+key, false); err != nil {
			return err
		}
		if final {
			return nil // a final to a decision never delegated is refused by its state
		}
		return j.othersMayNot()
	}
	if !j.agent() {
		return j.humanOnlyDecision("")
	}
	if final && (j.d.DelegatedTo != "" || guardFinalNotDelegated.Off()) {
		// The delegate or its role (appendix A6), never the raiser's
		// actor, even through its own role. A final to a decision
		// never delegated is judged as a plain answer here, and refused by
		// its state (stage 9 or 10), not as addressed to no one.
		if j.raisedByMe() && !guardSelfAnswer.Off() {
			return j.selfAnswer()
		}
		if !j.names(j.d.DelegatedTo) && !guardNotAddressee.Off() {
			return j.notAddressee([]string{j.d.DelegatedTo})
		}
		return nil
	}
	// A coordinator answers under decisions what the authority keeps for
	// people or for others (coordinatorMay), never a decision it raised.
	coord := j.coordinatorMay()
	if !j.auth.agentMay(j.role()) && !coord {
		return j.humanOnlyDecision("")
	}
	if j.raisedByMe() && (!coord && !guardSelfAnswer.Off() || coord && !guardCoordSelfAnswer.Off()) {
		return j.selfAnswer()
	}
	if !j.addressed() && !guardNotAddressee.Off() && !coord {
		return j.notAddressee(j.d.to())
	}
	if !j.auth.agentMay(j.role()) || !j.addressed() {
		j.coordinatorActs()
	}
	return nil
}

// mayAnswer reports, refusing nothing and recording nothing, whether the
// caller may answer the decision as it stands with a plain answer or a
// final: a human the effective authority admits, from a web session where
// one is needed, or the delegate; an agent addressed, or the delegate,
// that the authority admits and that is not the raiser.
func (j *judge) mayAnswer() bool {
	d := j.d
	if !d.pending() || j.weighInOnly() {
		return false
	}
	if j.human() {
		if !j.web() && (j.auth.HumanOnly || j.sp.Config.AnswersNeedWebOn()) {
			return false
		}
		if d.State == api.DecisionDelegated && j.names(d.DelegatedTo) {
			return true
		}
		return j.auth.humanMay(j.me, d.EscalatedAt > 0) && j.othersMay()
	}
	if !j.agent() || j.raisedByMe() {
		return false
	}
	if d.State == api.DecisionDelegated {
		return j.names(d.DelegatedTo)
	}
	return j.auth.agentMay(j.role()) && j.addressed() || j.coordinatorMay()
}

// othersMay reports whether ruling R50 lets the caller, a human, answer
// the request: always while the workspace's others_may_answer is on (the
// default). With it off, a request addressed to a human is answered by
// those it asks alone (the human, and the holders of a role beside them),
// or after escalation by an admin. A request addressed only to roles, to
// any human or to agents is unaffected; so are a delegate's final, ratify
// and override, which never ask this.
func (j *judge) othersMay() bool {
	to := j.d.to()
	if j.sp.Config.OthersMayAnswerOn() || guardOthersMayAnswer.Off() || j.addressed() {
		return true
	}
	human := false
	for _, a := range to {
		human = human || addressedToHuman(a, j.mems)
	}
	if !human {
		return true
	}
	return j.d.EscalatedAt > 0 && j.me != nil && j.me.Access == "admin"
}

// othersMayNot is 403 not_addressee where othersMay says no, naming
// everyone it asks, recorded in the security-event stream.
func (j *judge) othersMayNot() error {
	if j.othersMay() {
		return nil
	}
	return j.notAddressee(j.d.to())
}

// addressedToHuman reports whether an addressee names one human member, by
// handle: not a role, any_human, or an agent.
func addressedToHuman(addressee string, mems []*member) bool {
	if addressee == "" || addressee == anyHuman || strings.HasPrefix(addressee, rolePrefix) {
		return false
	}
	for _, m := range mems {
		if m.Handle == addressee {
			return m.Kind == core.KindHuman
		}
	}
	return false
}

// addressedToPerson reports whether an addressee names someone who is a
// person (R406): a human member by handle, or a role a human member holds.
// Asked of an agent, any human or a role only agents hold, a decision only
// a person may answer is every such person's.
func addressedToPerson(addressee string, mems []*member) bool {
	label, ok := strings.CutPrefix(addressee, rolePrefix)
	if !ok {
		return addressedToHuman(addressee, mems)
	}
	for _, m := range mems {
		if m.Kind == core.KindHuman && m.holds(label) {
			return true
		}
	}
	return false
}

// addresseeMay reports whether someone a request is asked of may answer it
// under its authority (R406): the person addressed, or a holder of the
// role addressed, as a person the kind admits or an agent that could
// answer it as addressed. An addressee naming no person (any_human, an
// agent, a role only agents hold) is every such person's, so it may.
func addresseeMay(a authority, addressee, raisedBy string, mems []*member) bool {
	return !addressedToPerson(addressee, mems) || answersAsAddressed(a, addressee, raisedBy, mems)
}

// answersAsAddressed reports whether someone an addressee names may answer
// a request under its authority: the member addressed, or a holder of the
// role addressed, as a person the kind admits or an agent that could
// answer it as addressed (R407: a kind's goes_to keeps them answering).
func answersAsAddressed(a authority, addressee, raisedBy string, mems []*member) bool {
	label, isRole := strings.CutPrefix(addressee, rolePrefix)
	for _, m := range mems {
		if isRole && !m.holds(label) || !isRole && m.Handle != addressee {
			continue
		}
		if a.humanMay(m, false) || agentCould(a, []string{addressee}, raisedBy, m) {
			return true
		}
	}
	return false
}

// selfAnswer is 403 self_answer, recorded in the security-event stream.
func (j *judge) selfAnswer() error {
	who := j.whoCan()
	p := problem.SelfAnswer(fmt.Sprintf("%s raised %s; no session of the agent that raised a request answers it.",
		j.c.Actor.Handle, j.d.Key()), who)
	if j.d.State == api.DecisionOpen && j.auth.agentMay(j.role()) {
		p.Fix += " If it was yours to decide, withdraw it and record what you decided with decision.record_own."
	}
	return j.c.Refuse(p)
}

// notAddressee is 403 not_addressee, naming the parties addressed (or the
// delegate), recorded in the security-event stream.
func (j *judge) notAddressee(parties []string) error {
	who := problem.WhoCan{Actors: []string{}}
	var isNot []string
	for _, party := range parties {
		// Who the caller is not, in words that are true of a web human too
		// (finding r-23): the addressee, or someone acting in its role.
		if r, ok := strings.CutPrefix(party, rolePrefix); ok {
			who.Roles = append(who.Roles, r)
			for _, h := range j.holders(r, 5) {
				if !contains(who.Actors, h) {
					who.Actors = append(who.Actors, h)
				}
			}
			isNot = append(isNot, "acting as "+r)
			continue
		}
		if party != "" && party != anyHuman && !contains(who.Actors, party) {
			who.Actors = append(who.Actors, party)
		}
		isNot = append(isNot, party)
	}
	what := "addressed to " + core.AndList(parties)
	if j.d.State == api.DecisionDelegated {
		what = "delegated to " + core.AndList(parties)
	}
	return j.c.Refuse(problem.NotAddressee(fmt.Sprintf("%s is %s; %s is not %s.", j.d.Key(), what, j.c.Actor.Handle, strings.Join(isNot, " or ")), who))
}

// holders lists up to n members holding role who can write.
func (j *judge) holders(role string, n int) []string {
	out := []string{}
	for _, m := range j.mems {
		if len(out) == n {
			break
		}
		if m.writes() && m.holds(role) {
			out = append(out, m.Handle)
		}
	}
	return out
}

// eligible reports whether any member could answer a request under its
// effective authority, other than the agent that raised it: a human
// the kind admits, or an agent addressed or holding the addressed role
// that the kind admits (appendix A6: no_eligible_answerer).
func eligible(a authority, addressees []string, raisedBy string, mems []*member) bool {
	for _, m := range mems {
		if m.writes() && m.Kind == core.KindHuman && a.humanMay(m, false) {
			return true
		}
		if agentCould(a, addressees, raisedBy, m) {
			return true
		}
	}
	return false
}

// agentsCan reports whether an agent could answer a request as addressed
// under its effective authority (appendix A6): one other than the agent
// that raised it, who can write, and is the addressee with a role the
// kind admits, or holds the addressed role when the kind admits agents in
// it. Where none could, only humans answer it: no default applies (A6:
// "only where agents may answer, only when the addressee resolved to
// someone other than the raiser"), and it shows as human-only.
func agentsCan(a authority, addressees []string, raisedBy string, mems []*member) bool {
	if a.HumanOnly {
		return false
	}
	if guardAgentsCan.Off() {
		return true
	}
	for _, m := range mems {
		if agentCould(a, addressees, raisedBy, m) {
			return true
		}
	}
	return false
}

// agentCould reports whether member m is an agent that could answer a
// request as addressed, by any of its addressees, under the authority.
func agentCould(a authority, addressees []string, raisedBy string, m *member) bool {
	if a.HumanOnly || m.Kind != core.KindAgent || !m.writes() || m.ID == raisedBy {
		return false
	}
	for _, addressee := range each(addressees) {
		if label, isRole := strings.CutPrefix(addressee, rolePrefix); isRole {
			if m.holds(label) && (a.AnyAgent || contains(a.AgentRoles, label)) {
				return true
			}
		} else if addressee == m.Handle && (a.AnyAgent || intersects(a.AgentRoles, m.Labels)) {
			return true
		}
	}
	return false
}

func intersects(a, b []string) bool {
	for _, x := range a {
		if contains(b, x) {
			return true
		}
	}
	return false
}

// addresseesLive counts who could answer now (appendix A6): the eligible
// humans, and live agent sessions addressed or holding the addressed role
// that the authority admits.
func addresseesLive(ctx context.Context, q store.Queryer, ws, now int64, a authority, addressees []string, raisedBy string, mems []*member) (api.AddresseesLive, error) {
	var out api.AddresseesLive
	agents := map[string]*member{}
	for _, m := range mems {
		if !m.writes() {
			continue
		}
		if m.Kind == core.KindHuman && a.humanMay(m, false) {
			out.Humans++
		}
		if m.Kind == core.KindAgent && !a.HumanOnly && m.ID != raisedBy {
			agents[m.ID] = m
		}
	}
	if len(agents) == 0 {
		return out, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT actor_id, acting_roles FROM session WHERE ended_at IS NULL AND expires_at > ? AND kind = 'agent_run'`, now)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid, acting string
		if err := rows.Scan(&pid, &acting); err != nil {
			return out, err
		}
		m := agents[pid]
		if m == nil {
			continue
		}
		role := actingRole(acting, ws)
		if !a.AnyAgent && !contains(a.AgentRoles, role) {
			continue
		}
		for _, addressee := range addressees {
			if label, isRole := strings.CutPrefix(addressee, rolePrefix); isRole && role == label || !isRole && addressee == m.Handle {
				out.Sessions++
				break
			}
		}
	}
	return out, rows.Err()
}
