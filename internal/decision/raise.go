package decision

import (
	"baton/internal/template"
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/canon"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var (
	guardRaiseRules = guard.Declare("raise_rules",
		"an agent may raise a kind agents answer that raise_rules does not list, so it weakens the request's authority")
	guardMinDeadline = guard.Declare("min_deadline",
		"a request's deadline may come before its kind's min_deadline")
	guardSupersedesRequired = guard.Declare("supersedes_required",
		"a request blocking a ticket that carries an answered human-backed decision needs neither supersedes nor unrelated_to")
	guardUnrelatedEach = guard.Declare("unrelated_each",
		"supersedes or unrelated_to naming any decision satisfies the rule, so a request may block a ticket carrying a human-backed decision without saying anything about that decision")
	guardReversalKind = guard.Declare("reversal_kind",
		"a request superseding a human-backed decision keeps the kind sent instead of becoming a reversal")
	guardWaitTicketClosed = guard.Declare("wait_ticket_closed",
		"stage 10 lets a request block a done or closed ticket, so ticket_closed is not reported with the other broken rules")
	guardWaitLimit = guard.Declare("wait_limit",
		"stage 10 lets a request block a ticket that holds 20 open waits, so too_many_waits is not reported with the other broken rules")
)

// blocked is a ticket a request blocks, with its open waits.
type blocked struct {
	ref  *ticket.Ref
	open int
}

// raiseTarget is what decision.raise's phases share.
type raiseTarget struct {
	sp      *space
	mems    []*member
	kind    string
	changed []api.RaiseChange
	to      []string // whom it asks (R406)
	goesTo  []string // whom the kind's goes_to added to it (R407)
	weighs  []string // whom the kind's weighs_in asks to weigh in (R407)
	auth    authority
	sup     *row
	supEff  *answer
	blocks  []blocked
	about   []*ticket.Ref
	// linked is the pictures_linked warning, when pictures' tickets
	// joined about (R223.3).
	linked *problem.Violation
	onDead string
	// probs are the rules Load found broken; Rules reports them at once.
	probs []*problem.Problem
	// tpl is the template version it is raised from (slice 4 plan,
	// section 2).
	tpl *template.Version
	// unrelated is the unrelated_to it stores: the one sent, with every
	// decision in force on its tickets when unrelatedAll (R197).
	unrelated    []string
	unrelatedAll bool
}

// resolveKind is the kind a request is stored with (appendix A6): the one
// sent, or agent_default_kind when none is; an agent's kind that agents
// answer and raise_rules does not list becomes agent_default_kind. It
// reports the change, and a kind the config lacks.
func resolveKind(cfg *workflow.Config, sent string, agent bool) (kind string, ch *api.RaiseChange, unknown bool) {
	rules := cfg.RaiseRuleSet()
	kind = sent
	if kind == "" {
		kind = rules.AgentDefaultKind
	}
	k, _, ok := cfg.DecisionKindByName(kind)
	if !ok {
		return kind, nil, true
	}
	if agent && !k.HumanOnly() && !contains(rules.AgentKinds, kind) && !guardRaiseRules.Off() {
		stored := rules.AgentDefaultKind
		if sent != "" {
			ch = &api.RaiseChange{Field: "kind", Sent: sent, Stored: stored, Why: "raise_rules"}
		}
		return stored, ch, false
	}
	return kind, nil, false
}

// The shape of whom a request asks (R406).
var (
	guardAddresseeFirst = guard.Declare("addressee_first",
		"a raise or amendment may send an addressee that is not the first of its addressees, and the list wins silently")
	guardAnyHumanAlone = guard.Declare("any_human_alone",
		"any_human may stand beside others in a request's addressees, though it already asks every person")
)

// addresseesOf reads whom a raise or an amendment asks (R406): its
// addressees, or its addressee alone as a list of one; nil when it names
// no one. Beside addressees, addressee must be the first (400), and
// any_human, which asks every person, stands alone (400).
func addresseesOf(addressee string, addressees []string, extra *[]*problem.Problem) []string {
	if len(addressees) == 0 {
		if addressee == "" {
			return nil
		}
		return []string{addressee}
	}
	if addressee != "" && addressee != addressees[0] && !guardAddresseeFirst.Off() {
		*extra = append(*extra, problem.Validation("addressee", fmt.Sprintf(
			"addressee %s is not the first of addressees (%s); send addressees alone, or addressee as its first.", addressee, addressees[0])))
	}
	if len(addressees) > 1 && slices.Contains(addressees, anyHuman) && !guardAnyHumanAlone.Off() {
		*extra = append(*extra, problem.Validation("addressees", "any_human asks every person, so it stands alone in addressees."))
	}
	return addressees
}

// addresseeField names the field a request's i-th addressee came from:
// addressee, or addressees[i] when n were sent as a list.
func addresseeField(field string, i, n int) string {
	if n == 0 {
		return field
	}
	return fmt.Sprintf("addressees[%d]", i)
}

// checkAddressee checks a request's addressee (as slice 2a's questions):
// a handle must name a member (422 not_member) who can write; a role must
// be held by a member who can write, and any_human needs a human one (422
// no_eligible_answerer).
func checkAddressee(c *core.Cmd, field, addr string, mems []*member) *problem.Problem {
	switch {
	case addr == anyHuman:
		for _, m := range mems {
			if m.Kind == core.KindHuman && m.writes() {
				return nil
			}
		}
		return noEligible(c, field, fmt.Sprintf("No human member of %s can answer a request to any_human.", c.WSKey))
	case strings.HasPrefix(addr, rolePrefix):
		label := strings.TrimPrefix(addr, rolePrefix)
		for _, m := range mems {
			if m.writes() && m.holds(label) {
				return nil
			}
		}
		return noEligible(c, field, fmt.Sprintf("No member of %s who can write holds the role %s.", c.WSKey, label))
	}
	for _, m := range mems {
		if m.Handle == addr {
			if !m.writes() {
				return noEligible(c, field, fmt.Sprintf("%s cannot answer in %s: a viewer, or a disabled actor, cannot write.", addr, c.WSKey))
			}
			return nil
		}
	}
	p := problem.New(problem.CodeNotMember, fmt.Sprintf("%s is not a member of %s, so it cannot be asked here.", addr, c.WSKey), "")
	p.Field = field
	return p
}

// noEligible is 422 no_eligible_answerer, whose who_can names the admins
// who can grant the role.
func noEligible(c *core.Cmd, field, detail string) *problem.Problem {
	who := c.WhoCan(core.WhoCanQuery{Workspace: c.WS, Kind: core.KindHuman, Access: []string{"admin"}})
	p := problem.New(problem.CodeNoEligibleAnswerer, detail, "Grant the role to a member who can answer; ask someone named in who_can.")
	p.Field, p.WhoCan = field, &who
	return p
}

// addresseeMayNot is 422 no_eligible_answerer for a request asked of a
// person who may not answer its kind, or of a role none of whose holders
// may (R406), so nobody would count it in Waiting on you until it escalated;
// nil when the addressee may. who_can names the people who may answer it;
// field names the addressee as the request sent it.
func addresseeMayNot(c *core.Cmd, field string, a authority, addressee, raisedBy string, mems []*member) *problem.Problem {
	if guardAddresseeMayAnswer.Off() || addresseeMay(a, addressee, raisedBy, mems) {
		return nil
	}
	can := whoCanAnswer(c, a, nil, mems)
	p := problem.New(problem.CodeNoEligibleAnswerer, mayNotWords(a, addressee, c.WSKey),
		"Address it to one of them, named in who_can, or choose another kind.")
	p.Field, p.WhoCan = field, &can
	return p
}

// mayNotWords says that addressee may not answer a request under a, and
// who may: addresseeMayNot's detail, and config.change's of a goes_to
// entry (R407).
func mayNotWords(a authority, addressee, wsKey string) string {
	whom := addressee + " may not"
	if label, ok := strings.CutPrefix(addressee, rolePrefix); ok {
		whom = "No one with role " + label + " may"
	}
	who := "humans"
	if len(a.Kind.Roles) > 0 {
		who = "humans with role " + strings.Join(a.Kind.Roles, " or ")
	}
	return fmt.Sprintf("%s answer a '%s' decision: in %s only %s may answer it.", whom, a.Kind.Name, wsKey, who)
}

// loadBlocks reads the tickets a request blocks, each a ticket of the
// command's workspace (422 invalid_reference otherwise), open (422
// ticket_closed) and with room for one more wait (422 too_many_waits).
func loadBlocks(c *core.Cmd, field string, keys []string, probs *[]*problem.Problem) ([]blocked, error) {
	var out []blocked
	var ids []string
	for _, key := range keys {
		ws, _, ok := core.SplitTicketKey(key)
		if !ok || ws != c.WSKey {
			*probs = append(*probs, invalidRef(field, fmt.Sprintf("%s is no ticket of %s; a request blocks tickets of its own workspace.", key, c.WSKey)))
			continue
		}
		ref, err := ticket.LoadRef(c, key)
		if p := problem.As(err); p != nil && p.Code == problem.CodeNotFound {
			*probs = append(*probs, invalidRef(field, fmt.Sprintf("%s is no ticket of %s.", key, c.WSKey)))
			continue
		}
		if err != nil {
			return nil, err
		}
		if (ref.Category == workflow.CategoryDone || ref.Category == workflow.CategoryClosed) && !guardWaitTicketClosed.Off() {
			p := problem.TicketClosed(ref.Stands() + ": a closed ticket waits on nothing.")
			p.Field, p.Fix = field, "A human can reopen the ticket; or leave it out of blocks."
			*probs = append(*probs, p)
			continue
		}
		out = append(out, blocked{ref: ref})
		ids = append(ids, ref.ID)
	}
	src := ticket.Waits()
	if src == nil {
		return nil, errors.New("decision: no wait source is registered")
	}
	counts, err := src.Counts(c.Ctx, c.Q, c.WS, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].open = counts[out[i].ref.ID].Open
		if out[i].open >= wait.MaxOpen && !guardWaitLimit.Off() {
			p := problem.TooManyWaits(fmt.Sprintf("%s already has %d open waits, the most a ticket may have.", out[i].ref.Key, out[i].open))
			p.Field, p.Fix = field, "Split the work under a parent ticket, or close a wait first."
			*probs = append(*probs, p)
		}
	}
	return out, nil
}

func invalidRef(field, detail string) *problem.Problem {
	p := problem.InvalidReference(detail, "Name a ticket or decision of this workspace.")
	p.Field = field
	return p
}

// inForceBackedOn lists the human-backed decisions in force that carry a
// current decision entry on any of the tickets named (appendix A6), as
// keys.
func inForceBackedOn(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) ([]*row, error) {
	if len(ticketIDs) == 0 {
		return nil, nil
	}
	args := []any{ws}
	for _, id := range ticketIDs {
		args = append(args, id)
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT decision_id FROM entry WHERE workspace_id = ? AND type = 'decision' AND state = 'current'
		AND decision_id IS NOT NULL AND ticket_id IN (`+placeholders(len(ticketIDs))+")", args...)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []*row
	for _, id := range ids {
		d, err := byID(ctx, q, ws, id)
		if err != nil || d == nil {
			return nil, err
		}
		if !inForce(d) {
			continue
		}
		eff, err := answerByID(ctx, q, ws, d.EffectiveAnswerID)
		if err != nil {
			return nil, err
		}
		if humanBacked(d, eff) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out, nil
}

// checkOptions reports an options list's own faults: keys used twice; a
// recommendation or default naming no option.
func checkOptions(opts []api.DecisionOption, rec *api.DecisionRecommendation, def *api.DecisionDefault, probs *[]*problem.Problem) {
	seen := map[string]bool{}
	for i, o := range opts {
		if seen[o.Key] {
			p := problem.Validation(fmt.Sprintf("options[%d].key", i), fmt.Sprintf("The option key %q is used twice; each option's key is unique.", o.Key))
			*probs = append(*probs, p)
		}
		seen[o.Key] = true
	}
	if rec != nil && rec.Option != "" && !seen[rec.Option] {
		*probs = append(*probs, invalidOption("recommendation.option", rec.Option))
	}
	if def != nil && !seen[def.Option] {
		*probs = append(*probs, invalidOption("fields.default.option", def.Option))
	}
}

func invalidOption(field, key string) *problem.Problem {
	p := problem.InvalidReference(fmt.Sprintf("%s names %q, which is none of the request's options.", field, key), "Name one of the options' keys.")
	p.Field = field
	return p
}

// checkText refuses a text over its limit in bytes (413 too_large): the
// schema counts characters; the limit is 4,096 bytes of UTF-8.
func checkText(field, s string, probs *[]*problem.Problem) {
	if len(s) > api.DecisionTextMax {
		p := problem.TooLarge(fmt.Sprintf("%s is %d bytes; it is at most %d bytes of UTF-8.", field, len(s), api.DecisionTextMax))
		p.Field = field
		p.Fix = "Shorten it, or attach the rest as evidence."
		*probs = append(*probs, p)
	}
}

// checkEvidence refuses evidence naming an entry no ticket of the
// workspace has (422 invalid_reference).
func checkEvidence(c *core.Cmd, field string, refs []api.EvidenceRef, probs *[]*problem.Problem) error {
	for i, r := range refs {
		if r.Entry == "" {
			continue
		}
		var n int
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM entry WHERE workspace_id = ? AND id = ?", c.WS, r.Entry).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			p := problem.InvalidReference(fmt.Sprintf("%s[%d] names %s, which is no entry of %s.", field, i, r.Entry, c.WSKey),
				"Name an entry of a ticket of this workspace.")
			p.Field = fmt.Sprintf("%s[%d].entry", field, i)
			*probs = append(*probs, p)
		}
	}
	return nil
}

// checkDeadline refuses a deadline before the kind's min_deadline after
// from (422 deadline_too_soon, giving the earliest allowed time).
func checkDeadline(kind workflow.DecisionKind, deadline, from int64, field string, probs *[]*problem.Problem) {
	earliest := from + kind.MinDeadline*1000
	if deadline < earliest && !guardMinDeadline.Off() {
		p := problem.DeadlineTooSoon(fmt.Sprintf("A '%s' decision's deadline is at least %s after it is raised; the earliest allowed is %s.",
			kind.Name, time.Duration(kind.MinDeadline)*time.Second, time.UnixMilli(earliest).UTC().Format(time.RFC3339)), earliest)
		p.Field = field
		p.Fix = fmt.Sprintf("Set the deadline no earlier than %d (UTC milliseconds).", earliest)
		*probs = append(*probs, p)
	}
}

// canDefault reports whether a default may apply to a request (appendix
// A6): its kind allows it, and an agent other than the raiser
// could answer it as addressed (agentsCan), so the effective authority
// lets agents answer and the addressee resolves to someone else.
func canDefault(a authority, addressees []string, raisedBy string, mems []*member) bool {
	if !a.Kind.AutoDefault || a.HumanOnly {
		return false
	}
	self := 0
	for _, addressee := range addressees {
		for _, m := range mems {
			if m.Handle == addressee && m.ID == raisedBy {
				self++
			}
		}
	}
	if self == len(addressees) {
		return false // it asks only its raiser
	}
	return agentsCan(a, addressees, raisedBy, mems)
}

func raiseHandler() core.Write[api.DecisionRaiseIn, raiseTarget, api.DecisionRaiseOut] {
	return core.Write[api.DecisionRaiseIn, raiseTarget, api.DecisionRaiseOut]{
		Load: func(c *core.Cmd, in *api.DecisionRaiseIn) (*raiseTarget, error) {
			sp, err := loadSpace(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			mems, err := members(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			t := &raiseTarget{sp: sp, mems: mems}
			b := &in.Body
			f := api.DecisionRaiseFields{}
			if b.Fields != nil {
				f = *b.Fields
			}
			cfg := &sp.Config
			kind, ch, unknown := resolveKind(cfg, b.Kind, c.Actor.Kind == core.KindAgent)
			if unknown {
				p := problem.InvalidReference(fmt.Sprintf("%s has no decision kind %q.", c.WSKey, kind),
					fmt.Sprintf("Use one of the kinds config.get (GET /v1/workspaces/%s/config) lists under decision_kinds.", c.WSKey))
				p.Field = "kind"
				t.probs = append(t.probs, p)
			}
			if ch != nil {
				t.changed = append(t.changed, *ch)
			}
			if f.Supersedes != "" {
				t.sup, err = refByKey(c.Ctx, c.Q, c.WS, c.WSKey, f.Supersedes)
				if err != nil {
					return nil, err
				}
				switch {
				case t.sup == nil:
					t.probs = append(t.probs, invalidRef("fields.supersedes", fmt.Sprintf("%s is no decision of %s.", f.Supersedes, c.WSKey)))
				case t.sup.ReclassifiedToID != "" || t.sup.SupersededByID != "":
					newer := t.sup.ReclassifiedToID
					what := "is marked reclassified"
					if newer == "" {
						newer, what = t.sup.SupersededByID, "is already superseded"
					}
					keys, err := keysOf(c.Ctx, c.Q, c.WS, c.WSKey, []string{newer})
					if err != nil {
						return nil, err
					}
					t.probs = append(t.probs, problem.SupersessionConflict(fmt.Sprintf("%s %s, by %s.", f.Supersedes, what, keys[newer]), keys[newer]))
				case t.sup.State != api.DecisionAnswered && t.sup.State != api.DecisionDefaulted:
					p := problem.InvalidReference(fmt.Sprintf("%s is %s: it has no answer for a later decision to supersede.", f.Supersedes, t.sup.State),
						"Answer, amend or withdraw it instead.")
					p.Field = "fields.supersedes"
					t.probs = append(t.probs, p)
				default:
					if t.supEff, err = answerByID(c.Ctx, c.Q, c.WS, t.sup.EffectiveAnswerID); err != nil {
						return nil, err
					}
					// Superseding a human-backed decision needs reversal
					// authority: the request is stored as a reversal,
					// whatever kind was sent (appendix A6, F9).
					if humanBacked(t.sup, t.supEff) && kind != workflow.ReversalKind && !guardReversalKind.Off() {
						sent := b.Kind
						if sent == "" {
							sent = kind
						}
						t.changed = append(t.changed, api.RaiseChange{Field: "kind", Sent: sent, Stored: workflow.ReversalKind, Why: "reversal"})
						kind = workflow.ReversalKind
					}
				}
			}
			t.kind = kind
			for i, k := range f.UnrelatedTo {
				d, err := refByKey(c.Ctx, c.Q, c.WS, c.WSKey, k)
				if err != nil {
					return nil, err
				}
				if d == nil {
					t.probs = append(t.probs, invalidRef(fmt.Sprintf("fields.unrelated_to[%d]", i), fmt.Sprintf("%s is no decision of %s.", k, c.WSKey)))
				}
			}
			// Whom it asks (R406): addressees, or addressee alone.
			t.to = addresseesOf(b.Addressee, b.Addressees, &t.probs)
			if t.to == nil {
				t.probs = append(t.probs, problem.Validation("addressee", "Name whom it asks: addressee, or addressees for several."))
			}
			for i, a := range t.to {
				if p := checkAddressee(c, addresseeField("addressee", i, len(b.Addressees)), a, mems); p != nil {
					t.probs = append(t.probs, p)
				}
			}
			if t.to != nil {
				// The kind's goes_to joins them (R407).
				t.to, t.goesTo = withGoesTo(cfg, kind, t.to, c.Actor.ID, mems)
				t.weighs = withWeighsIn(cfg, kind, t.to, c.Actor.ID, mems)
			}
			t.auth = effective(cfg, kind, t.to, mems)
			if t.blocks, err = loadBlocks(c, "fields.blocks", f.Blocks, &t.probs); err != nil {
				return nil, err
			}
			if t.about, err = loadAbout(c, "fields.about", f.About, &t.probs); err != nil {
				return nil, err
			}
			if t.linked, err = linkPictures(c, decisionPictures(b.Options, f.Looks), keySet(blocksKeys(t.blocks), t.about), &t.about); err != nil {
				return nil, err
			}
			checkLooks("fields.looks", f.Looks, b.Options, "options", &t.probs)
			if err := checkEvidence(c, "fields.evidence", f.Evidence, &t.probs); err != nil {
				return nil, err
			}
			if f.Template != "" {
				v, p, err := template.ForCreate(c.Ctx, c.Q, c.WS, c.WSKey, f.Template, api.TemplateDecision, "fields.template")
				if err != nil {
					return nil, err
				}
				if p != nil {
					t.probs = append(t.probs, p)
				} else if p := v.CheckCreate(nil, f.Context, "fields.context"); p != nil {
					t.probs = append(t.probs, p)
				}
				t.tpl = v
			}
			// A request blocking a ticket that carries an answered
			// human-backed decision says whether it replaces it (appendix
			// A6).
			var ids []string
			for _, x := range t.blocks {
				ids = append(ids, x.ref.ID)
			}
			backed, err := inForceBackedOn(c.Ctx, c.Q, c.WS, ids)
			if err != nil {
				return nil, err
			}
			// unrelated_to_all names every one but the superseded (R197).
			t.unrelated, t.unrelatedAll = f.UnrelatedTo, f.UnrelatedToAll
			if f.UnrelatedToAll {
				supID := ""
				if t.sup != nil {
					supID = t.sup.ID
				}
				t.unrelated = withCovered(f.UnrelatedTo, backed, supID)
			}
			// Each such decision is named, in supersedes or unrelated_to: a
			// key of another decision says nothing about it.
			var keys []string
			for _, d := range backed {
				named := (t.sup != nil && t.sup.ID == d.ID) || contains(t.unrelated, d.Key())
				if guardUnrelatedEach.Off() {
					named = f.Supersedes != "" || len(t.unrelated) > 0
				}
				if !named {
					keys = append(keys, d.Key())
				}
			}
			if len(keys) > 0 && !guardSupersedesRequired.Off() {
				p := problem.SupersedesOrUnrelatedRequired(fmt.Sprintf("The tickets it blocks carry %s, answered by a human: say, for each, whether this request replaces it (supersedes) or not (unrelated_to).",
					strings.Join(keys, ", ")), keys)
				p.Field = "fields.supersedes"
				t.probs = append(t.probs, p)
			}
			t.onDead = ""
			if f.Default != nil {
				t.onDead = f.Default.OnDeadline
			}
			return t, nil
		},
		Rules: func(c *core.Cmd, in *api.DecisionRaiseIn, t *raiseTarget, v *core.Violations) {
			b := &in.Body
			f := api.DecisionRaiseFields{}
			if b.Fields != nil {
				f = *b.Fields
			}
			for _, p := range t.probs {
				v.Add(p)
			}
			var extra []*problem.Problem
			checkOptions(b.Options, &b.Recommendation, f.Default, &extra)
			checkText("fields.context", f.Context, &extra)
			if t.auth.Known && f.Default != nil {
				checkDeadline(t.auth.Kind, f.Default.Deadline, c.Now, "fields.default.deadline", &extra)
			}
			// No member could answer it, under its effective authority.
			hasAddresseeFault := false
			for _, p := range t.probs {
				if strings.HasPrefix(p.Field, "addressee") {
					hasAddresseeFault = true
				}
			}
			if t.auth.Known && !hasAddresseeFault && !eligible(t.auth, t.to, c.Actor.ID, t.mems) {
				whole := "addressee" // the field sent
				if len(b.Addressees) > 0 {
					whole = "addressees"
				}
				extra = append(extra, noEligible(c, whole, fmt.Sprintf("No member of %s could answer a '%s' request to %s.",
					c.WSKey, t.kind, core.AndList(t.to))))
			} else if !hasAddresseeFault {
				// Each it asks may answer it (R406).
				for i, a := range t.to {
					if p := addresseeMayNot(c, addresseeField("addressee", i, len(b.Addressees)), t.auth, a, c.Actor.ID, t.mems); p != nil {
						extra = append(extra, p)
					}
				}
			}
			for _, p := range extra {
				v.Add(p)
			}
		},
		Apply: func(c *core.Cmd, in *api.DecisionRaiseIn, t *raiseTarget) (*api.DecisionRaiseOut, error) {
			b := &in.Body
			f := api.DecisionRaiseFields{}
			if b.Fields != nil {
				f = *b.Fields
			}
			urgency := f.Urgency
			if urgency == "" {
				urgency = api.UrgencyNormal
			}
			d := &row{ID: clock.NewID(IDPrefix), WS: c.WS, WSKey: c.WSKey, Kind: t.kind, Question: b.Question, Context: f.Context,
				Options: b.Options, Addressee: t.to[0], Addressees: t.to, Urgency: urgency, Evidence: nonNilRefs(f.Evidence), Looks: nonNilLooks(f.Looks),
				RequiresRatification: f.RequiresRatification, State: api.DecisionOpen, UnrelatedTo: nonNil(t.unrelated),
				Version: 1, CreatedAt: c.Now, UpdatedAt: c.Now}
			rec := b.Recommendation
			d.Rec = &rec
			if f.Default != nil {
				d.DefaultOption, d.Deadline, d.OnDeadline = f.Default.Option, f.Default.Deadline, f.Default.OnDeadline
				if d.OnDeadline == api.OnDeadlineApplyDefault && !canDefault(t.auth, t.to, c.Actor.ID, t.mems) {
					d.OnDeadline, d.OnDeadlineSent = api.OnDeadlineEscalate, api.OnDeadlineApplyDefault
					t.changed = append(t.changed, api.RaiseChange{Field: "on_deadline", Sent: api.OnDeadlineApplyDefault,
						Stored: api.OnDeadlineEscalate, Why: "human_only"})
				}
			}
			if t.sup != nil {
				d.SupersedesID, d.SupersedesVersion = t.sup.ID, t.sup.Version
			}
			d.Shares = kindShares(t.weighs) // the raise's audience
			out, err := raiseApply(c, d, t, blocksKeys(t.blocks), nil)
			if err != nil {
				return nil, err
			}
			if err := insertKindShares(c, d, t.weighs, out.EventSeq); err != nil {
				return nil, err
			}
			if err := resolveDecision(c, d, storedOf(nil), true, false); err != nil {
				return nil, err
			}
			out.Warnings = withWarning(out.Warnings, t.linked)
			// question_cut, context_missing, context_long and
			// pictures_not_in_options are sent whole after the budget, as
			// bare_attachment is.
			out.Warnings = append(out.Warnings, questionCut(b.Question)...)
			out.Warnings = append(out.Warnings, contextMissing(c, d.Context)...)
			out.Warnings = append(out.Warnings, contextLong(c, d.Context)...)
			out.Warnings = append(out.Warnings, goesToAdded(d.Kind, t.goesTo)...)
			out.Warnings = append(out.Warnings, weighsInAdded(d.Kind, t.weighs)...)
			bare, err := ticket.BareWarning(c, bareTexts(&f.Context, b.Options))
			if err != nil {
				return nil, err
			}
			out.Warnings = append(out.Warnings, bare...)
			missing, err := picturesNotInDecision(c, d)
			if err != nil {
				return nil, err
			}
			if missing, err = ticket.AgentChecked(c, missing, refObjectDecision, d.ID, ""); err != nil {
				return nil, err
			}
			out.Warnings = append(out.Warnings, missing...)
			unshown, err := picturesNotInOptions(c, d, out.Warnings)
			if err != nil {
				return nil, err
			}
			out.Warnings = append(out.Warnings, unshown...)
			return out, nil
		},
	}
}

// withWarning adds w, when there is one, to a reply's warnings.
func withWarning(list []problem.Violation, w *problem.Violation) []problem.Violation {
	if w == nil {
		return list
	}
	return append(list, *w)
}

// bareTexts are the texts a decision write sends that may name attachment
// ids bare (R223.2): its context, in markdown, and each option's label,
// explanation and trade-off, in plain text, named by the option's key
// (R228).
func bareTexts(context *string, opts []api.DecisionOption) []ticket.BareText {
	var out []ticket.BareText
	if context != nil {
		out = append(out, ticket.BareText{Field: "fields.context", Text: *context})
	}
	for _, o := range opts {
		at := "options[" + o.Key + "]."
		out = append(out, ticket.BareText{Field: at + "label", Text: o.Label, Option: o.Key},
			ticket.BareText{Field: at + "explanation", Text: o.Explanation, Option: o.Key},
			ticket.BareText{Field: at + "trade_off", Text: o.TradeOff, Option: o.Key})
	}
	return out
}

func blocksKeys(bs []blocked) []*ticket.Ref {
	out := make([]*ticket.Ref, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.ref)
	}
	return out
}

// raiseApply records a new decision d in command c: its number, the
// decision.raised event (with reclassifies, for a reclassification's
// successor), its row and a wait on each ticket it blocks; and answers
// the raise's acknowledgement.
func raiseApply(c *core.Cmd, d *row, t *raiseTarget, refs []*ticket.Ref, reclassifies *row) (*api.DecisionRaiseOut, error) {
	var next int64
	if err := c.Q.QueryRowContext(c.Ctx, "UPDATE workspace SET next_decision_no = next_decision_no + 1 WHERE id = ? RETURNING next_decision_no",
		c.WS).Scan(&next); err != nil {
		return nil, err
	}
	d.Number = next - 1
	d.RaisedBy, d.RaisedByKind, d.RaisedCredential = c.Actor.ID, c.Actor.Kind, c.Actor.Cred
	d.RaisedSession, d.RaisedConnection, d.UpdatedBy = c.Actor.SessionID, c.Actor.ConnectionID, c.Actor.ID
	pl := raisedPayload{Key: d.Key(), Number: d.Number, Kind: d.Kind, Question: d.Question, Context: d.Context, Options: d.Options,
		Recommendation: d.Rec, Addressee: d.Addressee, Addressees: d.to(), Urgency: d.Urgency, Evidence: d.Evidence,
		RequiresRatification: d.RequiresRatification, UnrelatedTo: d.UnrelatedTo, UnrelatedToAll: t.unrelatedAll, Changed: t.changed, OnDeadlineSent: d.OnDeadlineSent,
		About: refKeys(t.about), Ref: template.RefOf(t.tpl), WeighsIn: d.weighsIn()}
	if len(d.Looks) > 0 {
		pl.Looks = d.Looks
	}
	if d.OnDeadline != "" {
		pl.Default = &api.DecisionDefault{Option: d.DefaultOption, Deadline: d.Deadline, OnDeadline: d.OnDeadline}
	}
	if t.sup != nil {
		pl.Supersedes, pl.SupersedesVersion, pl.SupersedesAnswer = t.sup.Key(), t.sup.Version, t.sup.EffectiveAnswerID
	}
	if reclassifies != nil {
		pl.Reclassifies = reclassifies.Key()
	}
	var ticketIDs []string
	for _, r := range refs {
		pl.Blocks = append(pl.Blocks, r.Key)
		ticketIDs = append(ticketIDs, r.ID)
	}
	seq, err := emit(c, d, EventRaised, 1, ticketIDs, pl)
	if err != nil {
		return nil, err
	}
	d.CreatedSeq = seq
	d.SearchText = searchText(d, nil)
	if err := insertRow(c, d); err != nil {
		return nil, err
	}
	if err := writeAbout(c, d, t.about); err != nil {
		return nil, err
	}
	out := &api.DecisionRaiseOut{Decision: api.DecisionRef{Key: d.Key(), Kind: d.Kind, State: d.State, Version: d.Version,
		SupersedesVersion: d.SupersedesVersion}, Changed: t.changed, WaitsCreated: []api.WaitRef{}, EventSeq: seq}
	for _, r := range refs {
		w, err := wait.Add(c, r, wait.KindDecision, d.ID, nil)
		if err != nil {
			return nil, err
		}
		out.WaitsCreated = append(out.WaitsCreated, api.WaitRef{Ticket: r.Key, Wait: w.ID})
	}
	out.WaitsCreatedCount = len(out.WaitsCreated)
	out.Warnings = pictureWarnings(d.Options)
	whole := agentWhole(c, &out.Warnings)
	if out.AddresseesLive, err = addresseesLive(c.Ctx, c.Q, c.WS, c.Now, t.auth, d.to(), d.RaisedBy, t.mems); err != nil {
		return nil, err
	}
	fitRaise(out)
	out.Warnings = append(out.Warnings, whole...)
	return out, nil
}

// insertRow inserts a new decision row.
func insertRow(c *core.Cmd, d *row) error {
	opts, err := canon.Marshal(optionValues(d.Options))
	if err != nil {
		return fmt.Errorf("decision options: %w", err)
	}
	var rec any
	if d.Rec != nil {
		rec = string(canon.MustMarshal(recValue(d.Rec)))
	}
	ev := string(canon.MustMarshal(evidenceValues(d.Evidence)))
	unrelated := string(canon.MustMarshal(stringValues(d.UnrelatedTo)))
	looks := string(canon.MustMarshal(lookValues(d.Looks)))
	_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO decision (id, workspace_id, number, kind, question, context, options, recommendation,
		default_option, deadline, on_deadline, on_deadline_sent, addressee, urgency, evidence, requires_ratification, state, ratification,
		ratified_by, effective_answer_id, supersedes_id, supersedes_version, unrelated_to, source, raised_by, raised_by_kind,
		raised_credential, raised_session_id, raised_connection_id, created_seq, search_text, version, created_at, created_by,
		updated_at, updated_by, looks, addressees, ratification_due)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.WS, d.Number, d.Kind, d.Question, d.Context, string(opts), rec, nullable(d.DefaultOption), nullableInt(d.Deadline),
		nullable(d.OnDeadline), nullable(d.OnDeadlineSent), d.Addressee, d.Urgency, ev, boolInt(d.RequiresRatification), d.State,
		nullable(d.Ratification), nullable(d.RatifiedBy), nullable(d.EffectiveAnswerID), nullable(d.SupersedesID),
		nullableInt(d.SupersedesVersion), unrelated, nullable(d.Source), d.RaisedBy, d.RaisedByKind, d.RaisedCredential,
		d.RaisedSession, d.RaisedConnection, d.CreatedSeq, d.SearchText, d.Version, d.CreatedAt, d.RaisedBy, d.UpdatedAt, d.UpdatedBy, looks,
		string(canon.MustMarshal(stringValues(d.to()))), nullableInt(d.RatificationDue))
	return err
}

// optionValues, recValue, evidenceValues and stringValues are a request's
// lists as plain JSON values, for the stored columns.
func optionValues(opts []api.DecisionOption) []any {
	out := []any{}
	for _, o := range opts {
		m := map[string]any{"key": o.Key, "label": o.Label}
		if o.Explanation != "" {
			m["explanation"] = o.Explanation
		}
		if o.TradeOff != "" {
			m["trade_off"] = o.TradeOff
		}
		if o.Look != nil {
			look := map[string]any{"n": o.Look.N}
			if o.Look.Fragment != "" {
				look["fragment"] = o.Look.Fragment
			}
			m["look"] = look
		}
		if len(o.Images) > 0 {
			m["images"] = imageValues(o.Images)
		}
		out = append(out, m)
	}
	return out
}

func recValue(r *api.DecisionRecommendation) map[string]any {
	m := map[string]any{"option": r.Option}
	if r.Reason != "" {
		m["reason"] = r.Reason
	}
	return m
}

func evidenceValues(refs []api.EvidenceRef) []any {
	out := []any{}
	for _, r := range refs {
		m := map[string]any{}
		if r.URL != "" {
			m["url"] = r.URL
		}
		if r.URLKind != "" {
			m["url_kind"] = r.URLKind
		}
		if r.Entry != "" {
			m["entry"] = r.Entry
		}
		if r.Attachment != "" {
			m["attachment"] = r.Attachment
		}
		out = append(out, m)
	}
	return out
}

func stringValues(list []string) []any {
	out := []any{}
	for _, s := range list {
		out = append(out, s)
	}
	return out
}

func nonNilRefs(r []api.EvidenceRef) []api.EvidenceRef {
	if r == nil {
		return []api.EvidenceRef{}
	}
	return r
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// searchText is the case-folded text search reads (slice 2b plan, ruling
// 10): the key, kind, question, context, options, the recommendation's
// reason, the source, and every answer's words.
func searchText(d *row, answers []*answer) string {
	var b strings.Builder
	add := func(s string) {
		if s != "" {
			b.WriteString(s)
			b.WriteByte('\n')
		}
	}
	add(d.Key())
	add(d.Kind)
	add(d.Question)
	add(d.Context)
	for _, o := range d.Options {
		add(o.Label)
		add(o.Explanation)
		add(o.TradeOff)
	}
	if d.Rec != nil {
		add(d.Rec.Reason)
	}
	add(d.Source)
	for _, a := range answers {
		add(a.Text)
		add(a.Comment)
		add(a.Reasoning)
	}
	return fold(b.String())
}

// fold case-folds a text for search: the same function folds the stored
// text and the terms, so both engines compare the same bytes.
func fold(s string) string { return strings.ToLower(s) }
