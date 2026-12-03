package decision

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// A kind's Goes to (R407, R406 part 3). A decision kind's goes_to names
// the people and roles who decide it besides whoever a request asks. A
// raise of the kind, an amendment that changes the kind or whom it asks,
// and a reclassification add them to whom the request asks, after its
// own, and the reply's goes_to_added warning names who was added. Whoever
// raises it, person or agent, gets them. An entry is skipped, never
// refused, when it is already asked, is the raiser, would pass the cap of
// 10, no longer names a person or a role held by a member who can write,
// may not answer the kind (addresseeMay, as raise judges an addressee), or
// would stop anyone already asked from answering, in person or as a
// holder of a role asked: a person makes the request human-only, so an
// agent's request to an agent that may answer it gets no person, nor does
// a request to a role whose agents may answer it, even when a person
// holding the role may answer too. A request to any_human, which asks
// every person, gets none.
//
// config.change, config.validate and a proposal of config.change refuse
// an entry that names no person and no role held in the workspace, or that
// may not answer its kind, in addresseeMayNot's words (GoesToProblems).

var (
	guardGoesToAdded = guard.Declare("goes_to_added",
		"a request of a kind with goes_to asks only whom it names")
	guardGoesToChecked = guard.Declare("goes_to_checked",
		"config.change keeps a goes_to entry that names no person or role of the workspace, or that may not answer its kind")
	guardWeighsInChecked = guard.Declare("weighs_in_checked",
		"config.change keeps a weighs_in entry that names no person or role of the workspace")
	guardWeighsInAdded = guard.Declare("weighs_in_added",
		"a request of a kind with weighs_in asks no one to weigh in")
	guardGoesToRoleAgents = guard.Declare("goes_to_role_agents",
		"a goes_to person joins a request to a role whose agents may answer it while a person holding the role may too, so the role's agents can no longer answer what they were asked")
)

// WarnGoesToAdded is the warning naming whom a kind's goes_to added.
const WarnGoesToAdded = "goes_to_added"

// maxAddressees is the most a request asks (decision.raise's addressees).
const maxAddressees = 10

// withGoesTo returns to with kind's goes_to entries added after it, as the
// package comment says, and the entries added.
func withGoesTo(cfg *workflow.Config, kind string, to []string, raisedBy string, mems []*member) ([]string, []string) {
	k, _, ok := cfg.DecisionKindByName(kind)
	if !ok || len(k.GoesTo) == 0 || slices.Contains(to, anyHuman) || guardGoesToAdded.Off() {
		return to, nil
	}
	raiser := ""
	for _, m := range mems {
		if m.ID == raisedBy {
			raiser = m.Handle
		}
	}
	var more []string
	for _, e := range k.GoesTo {
		if !slices.Contains(to, e) && !slices.Contains(more, e) && e != raiser && goesToFault(e, mems, "goes_to") == "" {
			more = append(more, e)
		}
	}
	if len(more) == 0 {
		return to, nil
	}
	// Each is judged in turn under the authority the request would have
	// with it added: it may answer, and everyone the list asks so far who
	// could answer still can (a person makes the request human-only, so
	// an agent asked, or holding a role asked, would stop answering).
	// Every addressee of the list
	// returned may then answer as raise judges them: goes_to never makes
	// a request refused.
	out := slices.Clone(to)
	cur := effective(cfg, kind, out, mems)
	var added []string
	for _, e := range more {
		if len(out) >= maxAddressees {
			break
		}
		next := append(slices.Clone(out), e)
		a := effective(cfg, kind, next, mems)
		if !addresseeMay(a, e, raisedBy, mems) || slices.ContainsFunc(out, func(x string) bool {
			return stopsAnswering(cur, a, x, raisedBy, mems)
		}) {
			continue
		}
		out, added, cur = next, append(added, e), a
	}
	return out, added
}

// stopsAnswering reports whether authority next would stop a member that
// addressee names, the member addressed or a holder of the role addressed,
// from answering as addressed where authority cur lets them: a person or
// an agent, so a role's agents count though its people still answer.
func stopsAnswering(cur, next authority, addressee, raisedBy string, mems []*member) bool {
	if guardGoesToRoleAgents.Off() {
		return answersAsAddressed(cur, addressee, raisedBy, mems) && !answersAsAddressed(next, addressee, raisedBy, mems)
	}
	label, isRole := strings.CutPrefix(addressee, rolePrefix)
	for _, m := range mems {
		if isRole && !m.holds(label) || !isRole && m.Handle != addressee {
			continue
		}
		could := func(a authority) bool { return a.humanMay(m, false) || agentCould(a, []string{addressee}, raisedBy, m) }
		if could(cur) && !could(next) {
			return true
		}
	}
	return false
}

// goesToFault says why entry, in a kind's field (goes_to or weighs_in),
// names no one a decision can go to: no person of the workspace who can
// write, or no role such a member holds; "" when it does.
func goesToFault(entry string, mems []*member, field string) string {
	if entry == anyHuman {
		if field == "weighs_in" {
			return "Weighs in names people and roles; any_human is not one."
		}
		return "Goes to names people and roles; any_human is not one."
	}
	if label, ok := strings.CutPrefix(entry, rolePrefix); ok {
		for _, m := range mems {
			if m.writes() && m.holds(label) {
				return ""
			}
		}
		return fmt.Sprintf("No member who can write holds the role %s.", label)
	}
	for _, m := range mems {
		if m.Handle != entry {
			continue
		}
		switch {
		case m.Kind != core.KindHuman:
			return fmt.Sprintf("%s is an agent: %s names people and roles.", entry, field)
		case !m.writes():
			return fmt.Sprintf("%s cannot answer: a viewer, or a disabled person, cannot write.", entry)
		}
		return ""
	}
	return fmt.Sprintf("%s is not a member of the workspace.", entry)
}

// goesToAdded is the goes_to_added warning naming whom kind's goes_to
// added, or nil.
func goesToAdded(kind string, added []string) []problem.Violation {
	if len(added) == 0 {
		return nil
	}
	return []problem.Violation{{Code: WarnGoesToAdded, Field: "addressees", Detail: fmt.Sprintf(
		"Added %s to whom it asks: a '%s' decision goes to them too (the kind's goes_to in the config).", core.AndList(added), kind)}}
}

// GoesToProblems is config.change's check of each kind's goes_to (R407):
// each entry names a person who can write or a role such a member holds,
// and may answer the kind under the authority of a request asking the
// whole list. Each problem names the entry, under
// decision_kinds[i].goes_to[j].
func GoesToProblems(ctx context.Context, q store.Queryer, ws int64, cfg workflow.Config) ([]problem.Violation, error) {
	if guardGoesToChecked.Off() || !slices.ContainsFunc(cfg.DecisionKinds, func(k workflow.DecisionKind) bool { return len(k.GoesTo)+len(k.WeighsIn) > 0 }) {
		return nil, nil
	}
	var wsKey string
	if err := q.QueryRowContext(ctx, "SELECT key FROM workspace WHERE id = ?", ws).Scan(&wsKey); err != nil {
		return nil, err
	}
	mems, err := members(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	var out []problem.Violation
	for i, k := range cfg.DecisionKinds {
		a := effective(&cfg, k.Name, k.GoesTo, mems)
		for j, e := range k.GoesTo {
			detail := goesToFault(e, mems, "goes_to")
			if detail == "" && !addresseeMay(a, e, "", mems) {
				detail = mayNotWords(a, e, wsKey)
			}
			if detail != "" {
				out = append(out, problem.Violation{Code: problem.CodeConfigInvalid, Field: fmt.Sprintf("decision_kinds[%d].goes_to[%d]", i, j),
					Detail: fmt.Sprintf("goes_to of '%s' names %s: %s", k.Name, e, detail)})
			}
		}
		// Those asked to weigh in lean, never answer: each names a person
		// who can write or a role such a member holds (R406 part 4).
		for j, e := range k.WeighsIn {
			if detail := goesToFault(e, mems, "weighs_in"); detail != "" && !guardWeighsInChecked.Off() {
				out = append(out, problem.Violation{Code: problem.CodeConfigInvalid, Field: fmt.Sprintf("decision_kinds[%d].weighs_in[%d]", i, j),
					Detail: fmt.Sprintf("weighs_in of '%s' names %s: %s", k.Name, e, detail)})
			}
		}
	}
	return out, nil
}

// WarnWeighsInAdded is the warning naming whom a kind's weighs_in asked.
const WarnWeighsInAdded = "weighs_in_added"

// withWeighsIn lists whom kind's weighs_in asks to weigh in on a request
// asking to (R407, R406 part 4): each entry naming a person who can write
// or a role such a member holds, once, but none it asks to decide and not
// the raiser.
func withWeighsIn(cfg *workflow.Config, kind string, to []string, raisedBy string, mems []*member) []string {
	k, _, ok := cfg.DecisionKindByName(kind)
	if !ok || guardWeighsInAdded.Off() {
		return nil
	}
	raiser := raiserHandle(mems, raisedBy)
	var out []string
	for _, e := range k.WeighsIn {
		if !slices.Contains(to, e) && !slices.Contains(out, e) && e != raiser && goesToFault(e, mems, "weighs_in") == "" {
			out = append(out, e)
		}
	}
	return out
}

// kindShares are the weigh-in shares a kind's weighs_in makes, as the
// command's event audience sees them before they are stored.
func kindShares(parties []string) []share {
	var out []share
	for _, e := range parties {
		out = append(out, share{Party: e, Level: levelWeighIn, ByKind: true})
	}
	return out
}

// unshared leaves out of parties those the decision is shared with
// already, at either level: a new kind's weighs_in asks only the others.
func (d *row) unshared(parties []string) []string {
	var out []string
	for _, e := range parties {
		if !slices.ContainsFunc(d.Shares, func(s share) bool { return s.Party == e }) {
			out = append(out, e)
		}
	}
	return out
}

// weighsInAdded is the weighs_in_added warning naming whom kind's
// weighs_in asked to weigh in, or nil.
func weighsInAdded(kind string, added []string) []problem.Violation {
	if len(added) == 0 {
		return nil
	}
	return []problem.Violation{{Code: WarnWeighsInAdded, Field: "kind", Detail: fmt.Sprintf(
		"Asked %s to weigh in: a '%s' decision asks their leaning (the kind's weighs_in in the config); whoever it asks decides.", core.AndList(added), kind)}}
}

// insertKindShares stores a raise's weigh-ins from its kind's weighs_in:
// shared by the raiser, by the kind, at the raise's event.
func insertKindShares(c *core.Cmd, d *row, parties []string, seq int64) error {
	for _, e := range parties {
		if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO shared_with (workspace_id, subject, subject_id, party, level, shared_by, by_kind, confirm,
			created_at, created_by, created_seq, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?, 1, 0, ?, ?, ?, ?, ?)`,
			c.WS, subjectDecision, d.ID, e, levelWeighIn, c.Actor.ID, c.Now, c.Actor.ID, seq, c.Now, c.Actor.ID); err != nil {
			return err
		}
	}
	return nil
}
