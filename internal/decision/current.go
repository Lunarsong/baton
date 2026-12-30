package decision

import (
	"context"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var guardOwedByActs = guard.Declare("owed_by_acts",
	"a 409 blocked names as owing a decision wait the addressee's holders whether or not they may act, agents on a human-only request included, and the agent that already answered instead of the ratifier")

// The current-state view's decisions block (appendix C1, C4; slice 2b
// plan, section 5): open requests blocking the ticket first, then those in
// force with an entry on it, most recent first; at most CurrentWithText
// with text, then up to CurrentKeys more as keys and a count; and how many
// of the decisions on it a later one superseded. Never cut: 3,950 bytes at
// the write limits (appendix C1).
const (
	CurrentWithText  = 3
	CurrentKeys      = 10
	currentQuestion  = 160
	currentAnswerCut = 200
	currentSource    = 60 // where an agent's own record can be seen (BAT-185)
)

// source is the ticket package's way into the decisions.
type source struct{}

// Current reads a ticket's decisions block.
func (source) Current(ctx context.Context, q store.Queryer, ws int64, ticketID string, now int64) (api.CurrentDecisions, error) {
	out := api.CurrentDecisions{Decisions: []api.DecisionBrief{}, More: []string{}}
	// Open requests blocking it.
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT target FROM wait WHERE workspace_id = ? AND ticket_id = ? AND kind = 'decision'
		AND state = 'open'`, ws, ticketID)
	if err != nil {
		return out, err
	}
	var openIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		openIDs = append(openIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	// Decisions with an entry on it.
	rows, err = q.QueryContext(ctx, `SELECT DISTINCT decision_id FROM entry WHERE workspace_id = ? AND ticket_id = ? AND type = 'decision'
		AND decision_id IS NOT NULL`, ws, ticketID)
	if err != nil {
		return out, err
	}
	var entryIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		entryIDs = append(entryIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	var open, force []*row
	for _, id := range openIDs {
		d, err := byID(ctx, q, ws, id)
		if err != nil {
			return out, err
		}
		if d != nil {
			open = append(open, d)
		}
	}
	effAt := map[string]int64{}
	for _, id := range entryIDs {
		if contains(openIDs, id) {
			continue
		}
		d, err := byID(ctx, q, ws, id)
		if err != nil {
			return out, err
		}
		if d == nil {
			continue
		}
		switch {
		case inForce(d):
			force = append(force, d)
		case d.SupersededByID != "" || d.ReclassifiedToID != "":
			out.Superseded++
		}
	}
	sort.SliceStable(open, func(i, j int) bool {
		a, b := open[i], open[j]
		if (a.Deadline == 0) != (b.Deadline == 0) {
			return a.Deadline != 0
		}
		if a.Deadline != b.Deadline {
			return a.Deadline < b.Deadline
		}
		return a.Number < b.Number
	})
	answers := map[string]*answer{}
	var by []string
	for _, d := range force {
		a, err := answerByID(ctx, q, ws, d.EffectiveAnswerID)
		if err != nil {
			return out, err
		}
		if a != nil {
			answers[d.ID] = a
			effAt[d.ID] = a.Seq
			by = append(by, a.By)
		}
	}
	sort.SliceStable(force, func(i, j int) bool { return effAt[force[i].ID] > effAt[force[j].ID] })
	names, err := handles(ctx, q, by)
	if err != nil {
		return out, err
	}
	all := append(open, force...)
	supKeys := map[string]string{}
	var supIDs []string
	for _, d := range all {
		supIDs = append(supIDs, d.SupersedesID)
	}
	if len(all) > 0 {
		if supKeys, err = keysOf(ctx, q, ws, all[0].WSKey, supIDs); err != nil {
			return out, err
		}
	}
	for i, d := range all {
		if i >= CurrentWithText {
			if len(out.More) < CurrentKeys {
				out.More = append(out.More, d.Key())
			} else {
				out.MoreCount++
			}
			continue
		}
		b := api.DecisionBrief{Key: d.Key(), Kind: d.Kind, State: d.State, Supersedes: supKeys[d.SupersedesID]}
		var cut bool
		b.Question, cut = core.CutRunes(d.Question, currentQuestion)
		b.Truncated = cut
		if d.pending() {
			b.Urgency, b.Deadline, b.Addressee = d.Urgency, d.Deadline, d.Addressee
			if to := d.to(); len(to) > 1 {
				b.Addressees = to // everyone it asks (R406)
			}
		}
		if d.own() && !guardOwnBrief.Off() {
			b.Source, _ = core.CutRunes(d.Source, currentSource)
			if d.Ratification == api.RatificationPending {
				b.Ratification = d.Ratification
			}
		}
		if a := answers[d.ID]; a != nil {
			ab := briefOf(d, a, briefActor(a, names[a.By]))
			var c1, c2 bool
			ab.Text, c1 = core.CutRunes(ab.Text, currentAnswerCut)
			ab.Comment, c2 = core.CutRunes(ab.Comment, currentAnswerCut)
			ab.Truncated = c1 || c2
			b.Answer = &ab
		}
		out.Decisions = append(out.Decisions, b)
	}
	return out, nil
}

// briefActor is an answerer as a brief shows it: actor (handle), kind,
// connection (host label) and session (appendix C1).
func briefActor(a *answer, handle string) api.Actor {
	return api.Actor{Handle: handle, Kind: a.ByKind, Credential: a.Credential, HostLabel: a.HostLabel, Session: a.Session}
}

// moot makes each decision whose last open wait a move into a done or
// closed state cancelled moot, recording decision.moot (appendix A6). A
// decision whose waits a human cancelled never becomes moot.
func moot(c *core.Cmd, ws []wait.Wait, reason string) error {
	if reason != wait.ReasonTicketClosed {
		return nil
	}
	byTarget := map[string][]wait.Wait{}
	var order []string
	for _, w := range ws {
		if w.Kind != wait.KindDecision {
			continue
		}
		if _, ok := byTarget[w.Target]; !ok {
			order = append(order, w.Target)
		}
		byTarget[w.Target] = append(byTarget[w.Target], w)
	}
	for _, id := range order {
		d, err := byID(c.Ctx, c.Q, c.WS, id)
		if err != nil {
			return err
		}
		if d == nil || !d.pending() {
			continue
		}
		var left int
		if err := c.Q.QueryRowContext(c.Ctx, "SELECT COUNT(*) FROM wait WHERE workspace_id = ? AND kind = 'decision' AND target = ? AND state = 'open'",
			c.WS, id).Scan(&left); err != nil {
			return err
		}
		if left > 0 {
			continue
		}
		var tickets, keys []string
		for _, w := range byTarget[id] {
			tickets = append(tickets, w.TicketID)
			keys = append(keys, w.TicketKey)
		}
		version := d.Version + 1
		if _, err := emit(c, d, EventMoot, version, tickets, mootPayload{Key: d.Key(), Tickets: keys}); err != nil {
			return err
		}
		res, err := c.Q.ExecContext(c.Ctx, `UPDATE decision SET state = 'moot', version = ?, updated_at = ?, updated_by = ?
			WHERE workspace_id = ? AND id = ? AND version = ?`, version, c.Now, c.Actor.ID, c.WS, id, d.Version)
		if err := oneRow(res, err, d.Key()); err != nil {
			return err
		}
	}
	return nil
}

// owing names a decision wait's target by the decision's key, and who owes
// it (appendix A5): for an answer whose blocking ratification is pending,
// its ratifier; else the delegate of a delegated decision, or its
// addressee; with the actors now able to act, as the effective
// authority admits them, and the admins after escalation. Where none of
// the party may act (a role whose agents the kind does not admit), the
// humans who may answer are named instead.
func owing(ctx context.Context, q store.Queryer, ws int64, targets []string) (map[string]wait.Named, error) {
	out := map[string]wait.Named{}
	mems, err := members(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	sp, err := loadSpace(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	for _, id := range uniq(targets) {
		d, err := byID(ctx, q, ws, id)
		if err != nil {
			return nil, err
		}
		if d == nil {
			continue
		}
		by := owedBy(&sp.Config, d, mems)
		out[id] = wait.Named{Name: d.Key(), By: by, HumanOnly: effective(&sp.Config, d.Kind, d.to(), mems).HumanOnly}
	}
	return out, nil
}

// owedBy is who owes a decision wait now (owing).
func owedBy(cfg *workflow.Config, d *row, mems []*member) wait.OwedBy {
	auth := effective(cfg, d.Kind, d.to(), mems)
	escalated := d.EscalatedAt > 0
	parties := d.to() // everyone it asks; the wait names the first, and each (R406)
	ratifying := d.Ratification == api.RatificationPending && !d.pending() && d.ReclassifiedToID == "" && !guardOwedByActs.Off()
	switch {
	case ratifying:
		parties = []string{d.RatifiedBy}
	case d.State == api.DecisionDelegated && d.DelegatedTo != "":
		parties = []string{d.DelegatedTo}
	}
	by := wait.OwedBy{}
	if len(parties) > 0 {
		by.Party = parties[0]
	}
	if len(parties) > 1 {
		by.Parties = parties
	}
	add := func(h string) {
		if len(by.Actors) < core.MaxWhoCan && !contains(by.Actors, h) {
			by.Actors = append(by.Actors, h)
		}
	}
	// acts reports whether member m, of the party, may give what is owed.
	acts := func(m *member) bool {
		if guardOwedByActs.Off() {
			return true
		}
		switch {
		case ratifying:
			return m.Kind == core.KindHuman
		case d.State == api.DecisionDelegated:
			return !(d.RaisedByKind == core.KindAgent && m.ID == d.RaisedBy)
		case m.Kind == core.KindHuman:
			return auth.humanMay(m, escalated)
		}
		return agentCould(auth, d.to(), d.RaisedBy, m)
	}
	inParty := func(m *member) bool {
		for _, party := range parties {
			label, isRole := strings.CutPrefix(party, rolePrefix)
			if (party == anyHuman && m.Kind == core.KindHuman) || (isRole && m.holds(label)) || (!isRole && m.Handle == party) {
				return true
			}
		}
		return false
	}
	for _, m := range mems {
		if !m.writes() {
			continue
		}
		if inParty(m) && acts(m) {
			add(m.Handle)
		}
	}
	if len(by.Actors) == 0 && !ratifying && !guardOwedByActs.Off() {
		for _, m := range mems {
			if m.writes() && m.Kind == core.KindHuman && auth.humanMay(m, escalated) {
				add(m.Handle)
			}
		}
	}
	if escalated {
		for _, m := range mems {
			if m.Kind == core.KindHuman && m.writes() && m.Access == "admin" {
				add(m.Handle)
			}
		}
	}
	return by
}
