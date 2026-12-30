package decision

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

// waitingFor says what a decision asks of a party (slice 2b plan, section
// 2): "answer", "final" or "ratify"; "" when nothing. An agent's queue
// holds only what is addressed or delegated to it or its acting role,
// never what it raised itself; a human's holds what is addressed to
// it, to any_human or to a role it holds, a human-only request its
// authority covers, an escalated one it may answer, a delegation to it,
// and the ratifications it gives.
func waitingFor(cfg *workflow.Config, d *row, p *party, mems []*member) string {
	var me *member
	for _, m := range mems {
		if m.ID == p.actor {
			me = m
		}
	}
	names := func(party string) bool {
		if party == "" {
			return false
		}
		if label, ok := strings.CutPrefix(party, rolePrefix); ok {
			if p.role != "" {
				return p.role == label
			}
			if p.kind == core.KindAgent && p.acting != nil {
				return p.acting[d.WS] == label
			}
			return me != nil && me.holds(label)
		}
		return p.role == "" && party == p.handle
	}
	// namesAny reports whether any of those the request asks names p.
	namesAny := func() bool {
		for _, a := range each(d.to()) {
			if names(a) {
				return true
			}
		}
		return false
	}
	auth := effective(cfg, d.Kind, d.to(), mems)
	// Asked only to weigh in (R406 part 4): a leaning, counted until they
	// lean, and never an answer; an admin once it has escalated answers it,
	// as escalation lets them.
	human := p.kind == core.KindHuman
	if p.role == "" && d.pending() && weighInOnly(d, names, human && auth.humanMay(me, false), human && escalatedAdmin(d, me)) {
		if d.leaned(p.actor) || guardLeanRow.Off() {
			return ""
		}
		return "lean"
	}
	// Ratifications a human gives.
	if d.Ratification == api.RatificationPending && d.ReclassifiedToID == "" && d.SupersededByID == "" &&
		(p.role != "" || p.kind == core.KindHuman) && names(d.ratifier(mems)) {
		return "ratify"
	}
	switch d.State {
	case api.DecisionDelegated:
		if names(d.DelegatedTo) && !(p.kind == core.KindAgent && d.RaisedBy == p.actor) {
			return "final"
		}
		// Escalated past its deadline, the delegate silent: a human whose
		// authority covers it, the admins included, may take it back,
		// unless R50 refuses them (those it was asked of never are).
		if d.EscalatedAt > 0 && p.role == "" && p.kind == core.KindHuman && me != nil && auth.humanMay(me, true) &&
			!guardDelegatedEscalates.Off() && (namesAny() || !othersRefused(cfg, d, me, mems)) {
			return "answer"
		}
		return ""
	case api.DecisionOpen:
	default:
		return ""
	}
	if p.role != "" {
		if namesAny() {
			return "answer"
		}
		return ""
	}
	if p.kind == core.KindAgent {
		if d.RaisedBy == p.actor || auth.HumanOnly || !namesAny() {
			return ""
		}
		role := ""
		if p.acting != nil {
			role = p.acting[d.WS]
		} else if me != nil && len(me.Labels) > 0 {
			role = me.Labels[0]
		}
		if !auth.agentMay(role) && !(auth.AnyAgent) && !(me != nil && intersects(auth.AgentRoles, me.Labels)) {
			return ""
		}
		return "answer"
	}
	if me == nil || !auth.humanMay(me, d.EscalatedAt > 0) {
		return ""
	}
	// A human answers what is addressed to them, to any human, and, after
	// escalation, what their authority covers, unless R50 refuses them.
	if namesAny() || slices.Contains(d.to(), anyHuman) || d.EscalatedAt > 0 && !othersRefused(cfg, d, me, mems) {
		return "answer"
	}
	// What only humans may answer (no agent could answer it as addressed
	// included) is theirs too when it names no person or role who could
	// answer it. Asked of other people or roles, it is one they may still
	// answer, never counted (R406): "may", and nothing while the
	// workspace's others_may_answer is off.
	if !auth.HumanOnly && agentsCan(auth, d.to(), d.RaisedBy, mems) {
		return ""
	}
	person := false
	for _, a := range d.to() {
		person = person || addressedToPerson(a, mems)
	}
	if guardOwedAddressed.Off() || !person {
		return "answer"
	}
	if !cfg.OthersMayAnswerOn() {
		return ""
	}
	return "may"
}

// othersRefused is othersMay's refusal (R50) as the queue reads it: with
// others_may_answer off, a request asked of another person, alone or among
// several, is the admins' alone after escalation, so nobody else is shown
// one they would be refused on (R406).
func othersRefused(cfg *workflow.Config, d *row, me *member, mems []*member) bool {
	if cfg.OthersMayAnswerOn() || guardOthersMayAnswer.Off() || me.Access == "admin" {
		return false
	}
	for _, a := range d.to() {
		if addressedToHuman(a, mems) {
			return true
		}
	}
	return false
}

// guardOwedAddressed: R406's split of what a person is owed from what they
// may answer.
var guardRowRedacted = guard.Declare("decision_row_redacted",
	"a decision's row says nothing of a redaction of it or of its answer, so a page keeps the words it read whole")

var guardOwedAddressed = guard.Declare("owed_addressed",
	"a decision counts in the Dashboard's Decide for every person who may answer it, not only those it is addressed to, so one asked of lead counts for sam, and with others_may_answer off it is listed for those it refuses")

// asked reports whether a decision is one the party p asked of someone
// else (R2-24; slice 2c plan, ruling 30), by askedOfAnother, the one
// function needs.get's You asked and Decide read too: p raised it,
// addressed or delegated it to another named person or agent, and it is
// still pending, so it does not wait for p's ratification. It is never
// counted as p's, in needs.get or the owed lists; decision.list's
// waiting_on=me still lists it, saying so.
func asked(d *row, p *party) bool {
	if guardAsked.Off() || p == nil || p.actor == "" {
		return false
	}
	return askedOfAnother(d, p.actor, p.handle)
}

// ownSourceCut is what a list's row keeps of where an agent's record can
// be seen, in bytes.
const ownSourceCut = 100

// rowOf is a decision's list row, before it is fitted; with search, the
// answer in force, why, the chain and the tickets.
func rowOf(ctx context.Context, q store.Queryer, d *row, now int64, search bool) (api.DecisionRow, error) {
	r := api.DecisionRow{Key: d.Key(), Workspace: d.WSKey, Kind: d.Kind, State: d.State, Urgency: d.Urgency, Version: d.Version,
		Question: d.Question, Deadline: d.Deadline, OnDeadline: d.OnDeadline, Addressee: d.Addressee, RaisedAt: d.CreatedAt,
		Ratification: d.Ratification, Looks: len(d.Looks), Pictures: pictureCount(d)}
	if d.own() {
		r.OwnRecord = &api.DecisionOwnRecord{StandsAt: d.RatificationDue}
		r.OwnRecord.Source, _ = core.CutText(d.Source, ownSourceCut)
	}
	if to := d.to(); len(to) > 1 {
		r.Addressees = to // everyone it asks (R406)
	}
	r.Overdue = d.pending() && d.Deadline > 0 && d.Deadline <= now
	if err := q.QueryRowContext(ctx, `SELECT COALESCE((SELECT handle FROM actor WHERE id = ?), ''),
		CASE WHEN EXISTS (SELECT 1 FROM event WHERE workspace_id = ? AND object_id = ? AND redacted = 1) THEN 1 ELSE 0 END`,
		d.RaisedBy, d.WS, d.ID).Scan(&r.RaisedBy, &r.Redacted); err != nil {
		return r, err
	}
	if guardRowRedacted.Off() {
		r.Redacted = false
	}
	opens, err := wait.OpenOn(ctx, q, d.WS, wait.KindDecision, d.ID)
	if err != nil {
		return r, err
	}
	for _, w := range opens {
		r.Blocks = append(r.Blocks, w.TicketKey)
	}
	r.BlocksCount = len(r.Blocks)
	if !search {
		return r, nil
	}
	keys, err := keysOf(ctx, q, d.WS, d.WSKey, []string{d.SupersedesID, d.SupersededByID, d.ReclassifiedToID})
	if err != nil {
		return r, err
	}
	r.Supersedes, r.SupersededBy, r.ReclassifiedTo = keys[d.SupersedesID], keys[d.SupersededByID], keys[d.ReclassifiedToID]
	if d.Rec != nil {
		r.Reason, _ = core.CutRunes(d.Rec.Reason, searchReason)
	}
	if a, err := answerByID(ctx, q, d.WS, d.EffectiveAnswerID); err != nil {
		return r, err
	} else if a != nil {
		ah, err := handleOf(ctx, q, a.By)
		if err != nil {
			return r, err
		}
		b := briefOf(d, a, compact(actorOfAnswer(a, ah)))
		var c1, c2 bool
		b.Text, c1 = core.CutRunes(b.Text, searchAnswer)
		b.Comment, c2 = core.CutRunes(b.Comment, searchComment)
		b.Truncated = c1 || c2
		r.Answer = &b
	}
	// The tickets it concerns: those it blocks, then those carrying its
	// entries.
	tickets := append([]string(nil), r.Blocks...)
	carried, err := ticketsCarrying(ctx, q, d.WS, []string{d.ID})
	if err != nil {
		return r, err
	}
	for _, x := range carried {
		if !contains(tickets, x.key) {
			tickets = append(tickets, x.key)
		}
	}
	if len(tickets) > searchTickets {
		tickets = tickets[:searchTickets]
		r.Truncated = true
	}
	r.Tickets = tickets
	return r, nil
}

// KeepAddressees keeps of a row's list of whom a decision asks the first
// and part, the one asked of the caller, and says how many it left out
// (R406): a row's fit cuts the list before the question. With one, its
// last stage, it keeps part alone when the list holds it, else the first.
func KeepAddressees(list []string, part string, one bool) ([]string, int) {
	if len(list) < 2 {
		return list, 0
	}
	kept := []string{list[0]}
	if part != list[0] && slices.Contains(list, part) {
		kept = append(kept, part)
	}
	if one {
		kept = kept[len(kept)-1:]
	}
	return kept, len(list) - len(kept)
}

// fitRow fits a row to its budget: 400 bytes, or 1 KB with search. The
// fixed fields first, the ticket it is about among them, never cut (the
// about line's key, R469); then the list of whom it asks to the first and
// part, the caller's (counted), the names cut, the blocks to one and none
// (counted), a search row's tickets to one, the answer's words, the
// reason; last, when under 60 bytes are left for the question, the list
// to the caller's part alone, else the first (counted); the question
// takes the rest. decision.get returns it whole.
func fitRow(r *api.DecisionRow, search bool, part string) {
	budget := RowBudget
	if search {
		budget = SearchRowBudget
	}
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(r) > budget }
	if !over() {
		return
	}
	r.Truncated = true
	full := r.Question
	r.Question = ""
	cuts := []func(){
		func() {
			if r.OwnRecord != nil {
				o := *r.OwnRecord
				o.Source, _ = cutEncoded(o.Source, 40)
				r.OwnRecord = &o
			}
			var n int
			r.Addressees, n = KeepAddressees(r.Addressees, part, false)
			r.AddresseesOmitted += n
		},
		func() {
			cutName(&r.Kind)
			cutName(&r.Addressee)
			cutName(&r.RaisedBy)
			if r.Answer != nil {
				a := *r.Answer
				cutName(&a.By.Handle)
				cutName(&a.By.HostLabel)
				cutName(&a.By.Role)
				cutName(&a.Label)
				r.Answer = &a
			}
		},
		func() {
			if len(r.Blocks) > 1 {
				r.Blocks = r.Blocks[:1]
			}
			if len(r.Tickets) > 1 {
				r.Tickets = r.Tickets[:1]
			}
		},
		func() {
			if r.Answer != nil {
				a := *r.Answer
				a.Text, _ = cutEncoded(a.Text, searchAnswer)
				a.Comment, _ = cutEncoded(a.Comment, searchComment)
				a.Truncated = true
				r.Answer = &a
			}
			r.Reason, _ = cutEncoded(r.Reason, searchReason)
		},
		func() {
			if r.Answer != nil {
				a := *r.Answer
				a.Comment, _ = cutEncoded(a.Comment, 40)
				a.Text, _ = cutEncoded(a.Text, 120)
				a.By = api.Actor{Handle: a.By.Handle, Kind: a.By.Kind}
				r.Answer = &a
			}
			r.Reason, _ = cutEncoded(r.Reason, 40)
		},
		func() { r.Blocks, r.Tickets = nil, nil },
		func() { r.OnDeadline = "" },
	}
	for _, cut := range cuts {
		if !over() {
			break
		}
		cut()
	}
	// Last, two it asks that leave the question under 60 bytes are cut to
	// one: the caller's part, else the first (R406).
	if budget-size(r) < 60 {
		var n int
		r.Addressees, n = KeepAddressees(r.Addressees, part, true)
		r.AddresseesOmitted += n
	}
	room := budget - size(r)
	if room > 0 {
		r.Question, _ = core.CutText(full, room)
		for over() && r.Question != "" {
			room -= 8
			if room <= 0 {
				r.Question = ""
				break
			}
			r.Question, _ = core.CutText(full, room)
		}
	}
}

// pageAbout is what a page of decision.list's rows is about, in words
// (R466, R469, R472): the first ticket each decision is about, and each
// ticket the rows name with its title, its nearest arc and the briefs of
// those arcs, read a workspace at a time, never a row at a time.
type pageAbout struct {
	off     bool
	first   map[string]string // a decision's id to the first ticket it is about
	tickets map[string]api.DecisionTicket
	arcs    ticket.ArcIndex
}

// aboutGroup is a page's decisions of one workspace.
type aboutGroup struct {
	ws    int64
	wsKey string
	ds    []*row
	rows  []*api.DecisionRow
}

// aboutGroups groups ds, and with rows their rows, by workspace, in the
// order the page first names each.
func aboutGroups(ds []*row, rows []api.DecisionRow) []*aboutGroup {
	var out []*aboutGroup
	byWS := map[int64]*aboutGroup{}
	for i, d := range ds {
		g := byWS[d.WS]
		if g == nil {
			g = &aboutGroup{ws: d.WS, wsKey: d.WSKey}
			byWS[d.WS] = g
			out = append(out, g)
		}
		g.ds = append(g.ds, d)
		if i < len(rows) {
			g.rows = append(g.rows, &rows[i])
		}
	}
	return out
}

// readAbout reads the first ticket each of a page's decisions is about,
// by number, as decision.get's about lists them: one statement a
// workspace.
func readAbout(ctx context.Context, q store.Queryer, ds []*row) (*pageAbout, error) {
	a := &pageAbout{off: guardListAbout.Off(), first: map[string]string{}, tickets: map[string]api.DecisionTicket{}, arcs: ticket.ArcIndex{}}
	if a.off {
		return a, nil
	}
	for _, g := range aboutGroups(ds, nil) {
		args := []any{g.ws}
		for _, d := range g.ds {
			args = append(args, d.ID)
		}
		rows, err := q.QueryContext(ctx, `SELECT a.decision_id, t.number FROM decision_about a
			JOIN ticket t ON t.workspace_id = a.workspace_id AND t.id = a.ticket_id
			WHERE a.workspace_id = ? AND a.decision_id IN (`+placeholders(len(g.ds))+`) ORDER BY t.number`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			var n int64
			if err := rows.Scan(&id, &n); err != nil {
				rows.Close()
				return nil, err
			}
			if _, ok := a.first[id]; !ok {
				a.first[id] = g.wsKey + "-" + strconv.FormatInt(n, 10)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// name sets the ticket a decision's row is about: the first it blocks,
// else the first it is about; none for neither. It runs before the row's
// fit, which cuts the blocks.
func (a *pageAbout) name(r *api.DecisionRow, d *row) {
	switch {
	case a.off:
	case len(r.Blocks) > 0:
		r.Ticket = r.Blocks[0]
	default:
		r.Ticket = a.first[d.ID]
	}
}

// read reads the title and nearest arc of each ticket the rows name, and
// the briefs of those arcs and of each effort's parent: one title read and
// one ArcBriefs a workspace. rows are ds's, in order. A ticket of another
// workspace, or of none, is left out.
func (a *pageAbout) read(ctx context.Context, q store.Queryer, ds []*row, rows []api.DecisionRow) error {
	if a.off {
		return nil
	}
	for _, g := range aboutGroups(ds, rows) {
		var keys []string
		var numbers []any
		named := map[string]bool{}
		for _, r := range g.rows {
			ws, n, ok := core.SplitTicketKey(r.Ticket)
			if !ok || ws != g.wsKey || named[r.Ticket] {
				continue
			}
			named[r.Ticket] = true
			keys = append(keys, r.Ticket)
			numbers = append(numbers, n)
		}
		if len(keys) == 0 {
			continue
		}
		titles := map[string]string{}
		trows, err := q.QueryContext(ctx, `SELECT number, title FROM ticket WHERE workspace_id = ? AND number IN (`+
			placeholders(len(numbers))+`)`, append([]any{g.ws}, numbers...)...)
		if err != nil {
			return err
		}
		for trows.Next() {
			var n int64
			var title string
			if err := trows.Scan(&n, &title); err != nil {
				trows.Close()
				return err
			}
			titles[g.wsKey+"-"+strconv.FormatInt(n, 10)] = title
		}
		trows.Close()
		if err := trows.Err(); err != nil {
			return err
		}
		of, err := ticket.ArcBriefs(ctx, q, g.ws, keys)
		if err != nil {
			return err
		}
		a.arcs.Add(of)
		for _, k := range keys {
			title, ok := titles[k]
			if !ok {
				continue
			}
			t := api.DecisionTicket{Key: k, Arc: of.Of[k]}
			// Cut as an arc's brief cuts its title.
			t.Title, t.Truncated = core.CutRunes(title, api.ArcBriefTitleMax)
			a.tickets[k] = t
		}
	}
	return nil
}

// lists is the tickets rows name, each once in the order they first name
// it, and the briefs of those tickets' arcs, each once, then each effort's
// parent: what one page says about its own rows; nil for none.
func (a *pageAbout) lists(rows []api.DecisionRow) ([]api.DecisionTicket, []api.ArcBrief) {
	var tickets []api.DecisionTicket
	var arcs []string
	listed := map[string]bool{}
	for _, r := range rows {
		t, ok := a.tickets[r.Ticket]
		if !ok || listed[r.Ticket] {
			continue
		}
		listed[r.Ticket] = true
		tickets = append(tickets, t)
		if t.Arc != "" {
			arcs = append(arcs, t.Arc)
		}
	}
	return tickets, a.arcs.List(arcs)
}
