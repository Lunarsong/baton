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

// decision.record_own (BAT-185): an agent records a decision it made
// without asking. Four limits hold it. Its kind is one the workspace lets
// agents answer, by the kind alone. It always waits for a person to
// confirm or change it, whatever the kind's ratification says, holds
// nothing up, and stands after the kind's days unless the kind's
// ratification blocks. It names where it can be seen and the tickets it
// concerns. And it is the recording agent's, never a person's: it replaces
// no decision, and names each one on its tickets that a person answered, is
// asked, or was asked by the agent before it withdrew the question, as one
// it is not about.

var (
	guardOwnKind = guard.Declare("record_own_kind",
		"an agent records its own decision of a kind only people may answer")
	guardOwnPending = guard.Declare("record_own_pending",
		"an agent's record of its own decision waits for no one to confirm it, so no person finds it")
	guardOwnUnrelated = guard.Declare("record_own_unrelated",
		"an agent records its own decision on a ticket whose decision a person answered or is asked, without saying that it is not about it")
	guardOwnKindShut = guard.Declare("record_own_kind_shut",
		"an agent's record stands by itself though its kind is no longer open to agents")
	guardOwnKindBlocks = guard.Declare("record_own_kind_blocks",
		"an agent's record stands by itself though answers of its kind count only once a person has ratified them")
	guardOwnRatifierGone = guard.Declare("record_own_ratifier_gone",
		"an agent's record waits under Ratify for a person who has left, so nobody sees it before it stands")
	guardOverrideWords = guard.Declare("override_words",
		"a decision recorded without options can't be overridden: an override names an option, and it has none")
	guardOwnListed = guard.Declare("record_own_listed",
		"agents' records fill the page of what waits on a person, and a question asked of them is not on it")
	guardOwnHumanOnly = guard.Declare("record_own_human_only",
		"an agent's record of a kind open to agents is said to be for humans only, since the agent it is addressed to made it")
	guardOwnMayChange = guard.Declare("record_own_may_change",
		"a person who may confirm an agent's record, and not change it, is told that they may change it")
	guardOwnViewer = guard.Declare("record_own_viewer",
		"a viewer who holds the role that ratifies is shown answers and agents' records to ratify, and is refused")
	guardOwnBrief = guard.Declare("record_own_brief",
		"a ticket's decisions say that an agent's record is answered, and not that nobody has confirmed it")
	guardOwnEntry = guard.Declare("record_own_entry",
		"a ticket's entries of an agent's record say that a question was answered, not that the agent decided without asking")
	guardOwnDigest = guard.Declare("record_own_digest",
		"an agent's digest lists what it recorded itself as an answer to its requests")
	guardOwnQuiet = guard.Declare("record_own_quiet",
		"each decision an agent recorded is a row of its own in what waits on a person, counted, and another once it stands")
)

// own reports whether an agent recorded the decision as its own. Only the
// two record operations write a source, and decision.record is a person's.
func (d *row) own() bool { return d.Source != "" && d.RaisedByKind == core.KindAgent }

// ownEntry is own, for the decision's entries on its tickets.
func (d *row) ownEntry() bool { return d.own() && !guardOwnEntry.Off() }

// ownSourceCut is what a row or a card keeps of where an agent's record
// can be seen, in bytes.
const ownSourceCut = 100

// ownRecordOf is what is said to a caller of an agent's record under cfg:
// where it can be seen, when it stands by itself, if it does, and whether
// the caller may change it.
func (d *row) ownRecordOf(cfg *workflow.Config, a *core.Actor, mems []*member) *api.DecisionOwnRecord {
	o := &api.DecisionOwnRecord{MayChange: d.mayChange(cfg, a, mems)}
	o.Source, _ = core.CutText(d.Source, ownSourceCut)
	if standsAlone(cfg, d.Kind) {
		o.StandsAt = d.RatificationDue
	}
	return o
}

// mayChange reports whether an override of the agent's record by a is let
// through while the record waits: checkHumanAnswer's rule for an override,
// the kind's authority from a web session. Who confirms it is another
// matter (ratifier), and may be someone the kind doesn't name.
func (d *row) mayChange(cfg *workflow.Config, a *core.Actor, mems []*member) bool {
	if d.Ratification != api.RatificationPending || !inForce(d) {
		return false
	}
	if guardOwnMayChange.Off() {
		return true
	}
	if a.Kind != core.KindHuman || a.Cred != core.CredWebSession {
		return false
	}
	for _, m := range mems {
		if m.ID == a.ID {
			return effective(cfg, d.Kind, d.to(), mems).humanMay(m, d.EscalatedAt > 0)
		}
	}
	return false
}

// ownRecord is what an agent's record adds to a recorded decision: why,
// and the confirmation it waits for.
type ownRecord struct {
	why, ratifiedBy string
	due             int64
}

// put sets them on the decision and its answer, before their event.
func (o *ownRecord) put(_ *core.Cmd, d *row, a *answer) {
	a.Reasoning = o.why
	if !guardOwnPending.Off() {
		d.Ratification, d.RatifiedBy, d.RatificationDue = api.RatificationPending, o.ratifiedBy, o.due
	}
}

// standsAlone reports whether an agent's record of kind stands by itself
// under cfg: any agent may answer the kind, and it is not one whose answers
// count only once a person has ratified them.
func standsAlone(cfg *workflow.Config, kind string) bool {
	a := effective(cfg, kind, nil, nil)
	return (!a.HumanOnly || guardOwnKindShut.Off()) && (!a.Kind.RatificationBlocks || guardOwnKindBlocks.Off())
}

// standingAlone leaves out the agents' records that do not stand by
// themselves: they wait for a person, and are not read as due on every
// tick, each taking the lock to apply nothing.
func standingAlone(ctx context.Context, q store.Queryer, list []candidate) ([]candidate, error) {
	cfgs := map[int64]*workflow.Config{}
	out := list[:0]
	for _, c := range list {
		if c.own {
			if cfgs[c.ws] == nil {
				sp, err := loadSpace(ctx, q, c.ws)
				if err != nil {
					return nil, err
				}
				cfgs[c.ws] = &sp.Config
			}
			if !standsAlone(cfgs[c.ws], c.kind) {
				continue
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// personHere reports whether a party, a handle or role:<label>, is or is
// held by a person who can write in the workspace.
func personHere(party string, mems []*member) bool {
	label, role := strings.CutPrefix(party, rolePrefix)
	for _, m := range mems {
		if m.Kind == core.KindHuman && m.writes() && (role && m.holds(label) || !role && m.Handle == party) {
			return true
		}
	}
	return false
}

// ratifier is who ratifies the decision's answer now. An agent's record
// whose ratifier has left the workspace, or can no longer write there, is
// the owners' to confirm.
func (d *row) ratifier(mems []*member) string {
	if !d.own() || personHere(d.RatifiedBy, mems) || guardOwnRatifierGone.Off() {
		return d.RatifiedBy
	}
	return rolePrefix + "owner"
}

// personsPendingOn lists the open decisions about the tickets, or that
// they wait on, which are a person's to settle: only people may answer
// them, a person raised them, or a person delegated them. So is what the
// caller asked a person there and withdrew: withdrawing leaves it unanswered,
// not the caller's to decide.
func personsPendingOn(c *core.Cmd, cfg *workflow.Config, mems []*member, ticketIDs []string) ([]*row, error) {
	if len(ticketIDs) == 0 {
		return nil, nil
	}
	in := placeholders(len(ticketIDs))
	args := []any{c.WS, c.Actor.ID, c.WS}
	for _, id := range ticketIDs {
		args = append(args, id)
	}
	args = append(args, c.WS)
	for _, id := range ticketIDs {
		args = append(args, id)
	}
	list, err := rowsIn(c.Ctx, c.Q, c.WS, `d.workspace_id = ? AND (d.state IN ('open', 'delegated') OR d.state = 'withdrawn' AND d.raised_by = ?) AND (
		d.id IN (SELECT da.decision_id FROM decision_about da WHERE da.workspace_id = ? AND da.ticket_id IN (`+in+`))
		OR d.id IN (SELECT w2.target FROM wait w2 WHERE w2.workspace_id = ? AND w2.kind = 'decision' AND (w2.state = 'open' OR d.state = 'withdrawn') AND w2.ticket_id IN (`+in+`)))`, args...)
	if err != nil {
		return nil, err
	}
	var out []*row
	for _, d := range list {
		if d.RaisedByKind == core.KindHuman || d.State == api.DecisionDelegated || effective(cfg, d.Kind, d.to(), mems).HumanOnly {
			out = append(out, d)
		}
	}
	return out, nil
}

// agentKinds names the kinds an agent acting in role may answer under cfg.
func agentKinds(cfg *workflow.Config, role string) []string {
	var out []string
	for _, k := range cfg.DecisionKindList() {
		if effective(cfg, k.Name, nil, nil).agentMay(role) {
			out = append(out, k.Name)
		}
	}
	return out
}

func recordOwnHandler() core.Write[api.DecisionRecordOwnIn, recordTarget, api.DecisionRecordOut] {
	return core.Write[api.DecisionRecordOwnIn, recordTarget, api.DecisionRecordOut]{
		Load: func(c *core.Cmd, in *api.DecisionRecordOwnIn) (*recordTarget, error) {
			sp, err := loadSpace(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			mems, err := members(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			b := &in.Body
			t := &recordTarget{sp: sp, mems: mems, kind: b.Kind, unrelated: b.UnrelatedTo}
			// The kind alone, asking no one; a coordinator's power to answer
			// for people opens no kind here.
			t.auth = effective(&sp.Config, b.Kind, nil, mems)
			k := t.auth.Kind
			t.own = &ownRecord{why: b.Why, ratifiedBy: rolePrefix + "owner"}
			if standsAlone(&sp.Config, b.Kind) {
				t.own.due = c.Now + k.StandsAfter()*1000
			}
			for _, party := range []string{k.RatifiedBy, c.Actor.Responsible} {
				if party != "" && personHere(party, mems) {
					t.own.ratifiedBy = party
					break
				}
			}
			if t.about, err = loadAbout(c, "tickets", b.Tickets, &t.probs); err != nil {
				return nil, err
			}
			for i, key := range b.UnrelatedTo {
				d, err := refByKey(c.Ctx, c.Q, c.WS, c.WSKey, key)
				if err != nil {
					return nil, err
				}
				if d == nil {
					t.probs = append(t.probs, invalidRef(fmt.Sprintf("unrelated_to[%d]", i), fmt.Sprintf("%s is no decision of %s.", key, c.WSKey)))
				}
			}
			var ids []string
			for _, r := range t.about {
				ids = append(ids, r.ID)
			}
			theirs, err := inForceBackedOn(c.Ctx, c.Q, c.WS, ids)
			if err != nil {
				return nil, err
			}
			pending, err := personsPendingOn(c, &sp.Config, mems, ids)
			if err != nil {
				return nil, err
			}
			theirs = append(theirs, pending...)
			if b.UnrelatedToAll {
				t.unrelated = withCovered(b.UnrelatedTo, theirs, "")
			}
			if keys := unnamedBacked(theirs, "", t.unrelated); len(keys) > 0 && !guardOwnUnrelated.Off() {
				p := problem.SupersedesOrUnrelatedRequired(fmt.Sprintf("Its tickets carry %s, which a person answered, is asked, or was asked by a request withdrawn since. An agent's record replaces none of them.",
					strings.Join(keys, ", ")), keys)
				p.Field = "unrelated_to"
				p.Fix = "If yours is about one of them, record nothing: that is the person's, so ask with decision.raise. If not, resend with each in unrelated_to."
				t.probs = append(t.probs, p)
			}
			return t, nil
		},
		// Agents alone, of a kind that the agent's acting role may answer. A
		// person records with decision.record.
		Authorize: func(c *core.Cmd, in *api.DecisionRecordOwnIn, t *recordTarget) error {
			if c.Actor.Kind != core.KindAgent {
				return notAllowed("decision.record_own records what an agent decided by itself; "+c.Actor.Describe()+".",
					"Record a person's decision with decision.record, on the web.")
			}
			role := c.Actor.Roles[c.WS]
			if !t.auth.Known || t.auth.agentMay(role) || guardOwnKind.Off() {
				return nil // a kind the config lacks is refused by the rules
			}
			who := "people"
			if !t.auth.HumanOnly {
				who = "people, and agents acting as " + strings.Join(t.auth.AgentRoles, " or ") + ","
			}
			p := problem.HumanOnlyDecision(fmt.Sprintf("Only %s decide '%s' in %s, so %s may not record one it made.", who, t.kind, c.WSKey, c.Actor.Handle),
				whoCanAnswer(c, t.auth, nil, t.mems))
			p.Fix = "Ask with decision.raise. " + openKindsText(&t.sp.Config, c.WSKey, role)
			return c.Refuse(p)
		},
		Rules: func(c *core.Cmd, in *api.DecisionRecordOwnIn, t *recordTarget, v *core.Violations) {
			b := &in.Body
			extra := t.probs
			if !t.auth.Known {
				p := problem.InvalidReference(fmt.Sprintf("%s has no decision kind %q.", c.WSKey, t.kind), openKindsText(&t.sp.Config, c.WSKey, c.Actor.Roles[c.WS]))
				p.Field = "kind"
				extra = append(extra, p)
			}
			for _, x := range []struct{ field, text string }{{"decided", b.Decided}, {"why", b.Why}, {"source", b.Source}} {
				if workflow.Blank(x.text) {
					extra = append(extra, problem.Validation(x.field, "An agent's record says what it decided, why, and where it can be seen."))
				}
				checkText(x.field, x.text, &extra)
			}
			for _, p := range extra {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.DecisionRecordOwnIn, t *recordTarget) (*api.DecisionRecordOut, error) {
			b := &in.Body
			return recordApply(c, &api.DecisionRecordIn{WS: in.WS, Body: api.DecisionRecordBody{Kind: b.Kind, Question: b.Decided, Source: b.Source,
				Answer: api.DecisionRecordAnswer{Text: b.Decided}, Fields: &api.DecisionRecordFields{UnrelatedToAll: b.UnrelatedToAll}}}, t)
		},
	}
}

// openKindsText says which kinds an agent acting in role may record, or,
// where none is open, what an admin can do.
func openKindsText(cfg *workflow.Config, ws, role string) string {
	if kinds := agentKinds(cfg, role); len(kinds) > 0 {
		return fmt.Sprintf("Of its own decisions an agent here may record: %s.", strings.Join(kinds, ", "))
	}
	agents := "agents"
	for _, k := range cfg.DecisionKindList() {
		if !k.HumanOnly() && role != "" {
			agents = "agents acting as " + role // others may
		}
	}
	return fmt.Sprintf("No kind of decision is open to %s in %s: an admin opens one in the workspace's settings, by who may answer it.", agents, ws)
}
