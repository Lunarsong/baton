package doc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// Sections needing an update and the asks for one (design-docs plan,
// sections 2 and 3): doc.refs, doc.stale and doc.ask; closeAsks, which a
// proposal, or an agent's own save, runs for the asks it answers; Baton's ask of a document's agent,
// computed on read with no row and no event; and the docs line the notice
// and the digest carry (R316 G).
var (
	refs  = readRefs
	stale = readStale
	ask   = askUpdate()
)

var (
	guardRefsMarkSections = guard.Declare("doc_refs_marks_sections",
		"a changed name marks every section of its document as needing an update, not only the sections that name it")
	guardAgentAsk = guard.Declare("doc_agent_ask",
		"Baton never asks a document's agent to update the sections of its documents that need it")
)

// The hooks core.go and proposed.go read: needs updating for the outline,
// the list and needs=updating, and the asks a proposal, or an agent's own
// save, closes (R330, R334).
func init() {
	StaleSections = staleSections
	CloseAsks = closeAsks
}

const (
	staleBudget = 3 << 10
	staleRows   = 20
	// DocsLineBudget is the docs line's budget in bytes (appendix A3).
	DocsLineBudget = 80
	outlineFix     = "The outline was cut to fit 4 KB: read each section left out with doc.read and section, its number."
)

// closeAsks closes the open asks of the agent that proposes or saves that
// name any of the sections it changes, at its command's last event.
func closeAsks(c *core.Cmd, ticketID string, sectionIDs []string) error {
	return closeAsksOf(c, ticketID, c.Actor.ID, sectionIDs)
}

// closeAsksOf closes the open asks of agentID, or of every agent when it
// is "", that name any of sectionIDs, at the command's last event.
func closeAsksOf(c *core.Cmd, ticketID, agentID string, sectionIDs []string) error {
	query, args := `SELECT id, section_ids FROM document_ask WHERE ticket_id = ? AND closed_seq IS NULL`, []any{ticketID}
	if agentID != "" {
		query, args = query+" AND agent_actor_id = ?", append(args, agentID)
	}
	rows, err := c.Q.QueryContext(c.Ctx, query, args...)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id, raw string
		var secs []string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		if err := json.Unmarshal([]byte(raw), &secs); err != nil {
			rows.Close()
			return fmt.Errorf("ask %s: sections: %w", id, err)
		}
		if slices.ContainsFunc(secs, func(s string) bool { return slices.Contains(sectionIDs, s) }) {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := c.Q.ExecContext(c.Ctx, `UPDATE document_ask SET closed_seq = (SELECT MAX(seq) FROM event WHERE workspace_id = ?),
			version = version + 1, updated_at = ?, updated_by = ? WHERE id = ?`, c.WS, c.Now, c.Actor.ID, id); err != nil {
			return err
		}
	}
	return nil
}

// The reference hook (design-docs plan, section 4; R33): when each named
// thing last changed, by event sequence, which internal/app wires. The
// server never starts without it (guard doc_ref_hook).
var (
	refMu      sync.Mutex
	refChanges func(c *core.Cmd, refs []Ref) (map[Ref]int64, error)
)

// UseRefChanges sets the reference hook.
func UseRefChanges(last func(c *core.Cmd, refs []Ref) (map[Ref]int64, error)) {
	refMu.Lock()
	defer refMu.Unlock()
	refChanges = last
}

// RefChanges is the reference hook, nil while none is set.
func RefChanges() func(c *core.Cmd, refs []Ref) (map[Ref]int64, error) {
	refMu.Lock()
	defer refMu.Unlock()
	return refChanges
}

// changedNames is each current section's names that changed after the
// section last saw them, by ticket id and section id. It asks the
// reference hook once, for every distinct name (SectionID empty), with a
// Cmd holding the read's context, queryer and workspace: appendix A5's hook
// takes a Cmd, and a read has none. seqs, when not nil, gets the hook's
// answer, which changes words.
func changedNames(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string, seqs map[Ref]int64) (map[string]map[string][]Ref, error) {
	if len(ticketIDs) == 0 {
		return nil, nil
	}
	hook := RefChanges()
	if hook == nil {
		return nil, problem.Internal("doc has no reference hook, so it cannot tell which sections need an update.")
	}
	type row struct {
		ticket string
		ref    Ref
		seen   int64
	}
	var all []row
	names := map[Ref]bool{}
	rs, err := q.QueryContext(ctx, `SELECT ticket_id, section_id, kind, name, seen_seq FROM document_ref
		WHERE workspace_id = ? AND ticket_id IN (`+marks(len(ticketIDs))+`)`, append([]any{ws}, anys(ticketIDs)...)...)
	if err != nil {
		return nil, err
	}
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.ticket, &r.ref.SectionID, &r.ref.Kind, &r.ref.Name, &r.seen); err != nil {
			rs.Close()
			return nil, err
		}
		all = append(all, r)
		names[Ref{Kind: r.ref.Kind, Name: r.ref.Name}] = true
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, nil
	}
	list := make([]Ref, 0, len(names))
	for r := range names {
		list = append(list, r)
	}
	last, err := hook(&core.Cmd{Ctx: ctx, Q: q, WS: ws}, list)
	if err != nil {
		return nil, err
	}
	if seqs != nil {
		maps.Copy(seqs, last)
	}
	out := map[string]map[string][]Ref{}
	for _, r := range all {
		if last[Ref{Kind: r.ref.Kind, Name: r.ref.Name}] <= r.seen {
			continue
		}
		if out[r.ticket] == nil {
			out[r.ticket] = map[string][]Ref{}
		}
		out[r.ticket][r.ref.SectionID] = append(out[r.ticket][r.ref.SectionID], r.ref)
	}
	if guardRefsMarkSections.Off() {
		for _, r := range all {
			if len(out[r.ticket]) > 0 && out[r.ticket][r.ref.SectionID] == nil {
				out[r.ticket][r.ref.SectionID] = []Ref{}
			}
		}
	}
	return out, nil
}

// staleSections is StaleSections: each document's sections needing an
// update, by ticket id.
func staleSections(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) (map[string]map[string]bool, error) {
	changed, err := changedNames(ctx, q, ws, ticketIDs, nil)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]bool, len(changed))
	for t, secs := range changed {
		out[t] = make(map[string]bool, len(secs))
		for s := range secs {
			out[t][s] = true
		}
	}
	return out, nil
}

// spot is one section in a list of them: its document's ticket, the
// section, what changed and who asked, "" for Baton; seqs is the
// reference hook's answer, shared by a list's spots.
type spot struct {
	ticket, section string
	changed         []Ref
	askedBy         string
	seqs            map[Ref]int64
}

// asked is what doc.stale lists in ws: for an agent, the sections Baton
// asks it to update in the documents it is the agent of, and those a
// person's open ask names (the person's ask listed where both are); for a
// person, every section needing an update.
func asked(ctx context.Context, q store.Queryer, ws int64, actorID string, agent bool) ([]spot, error) {
	query, args := "SELECT ticket_id FROM document WHERE workspace_id = ?", []any{ws}
	if agent {
		query, args = query+" AND agent_actor_id = ?", append(args, actorID)
	}
	ids, err := strs(ctx, q, query, args...)
	if err != nil {
		return nil, err
	}
	if agent && guardAgentAsk.Off() {
		ids = nil
	}
	by := map[[2]string]string{}
	tickets := slices.Clone(ids)
	if agent {
		rs, err := q.QueryContext(ctx, `SELECT a.ticket_id, a.section_ids, h.handle FROM document_ask a JOIN actor h ON h.id = a.asked_by
			WHERE a.workspace_id = ? AND a.agent_actor_id = ? AND a.closed_seq IS NULL ORDER BY a.created_seq`, ws, actorID)
		if err != nil {
			return nil, err
		}
		for rs.Next() {
			var t, raw, who string
			var secs []string
			if err := rs.Scan(&t, &raw, &who); err != nil {
				rs.Close()
				return nil, err
			}
			if err := json.Unmarshal([]byte(raw), &secs); err != nil {
				rs.Close()
				return nil, err
			}
			for _, s := range secs {
				if _, ok := by[[2]string{t, s}]; !ok {
					by[[2]string{t, s}] = who
				}
			}
			if !slices.Contains(tickets, t) {
				tickets = append(tickets, t)
			}
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return nil, err
		}
	}
	seqs := map[Ref]int64{}
	changed, err := changedNames(ctx, q, ws, tickets, seqs)
	if err != nil {
		return nil, err
	}
	var covered map[[2]string]int64
	if agent && len(changed) > 0 {
		if covered, err = answered(ctx, q, ws, actorID, ""); err != nil {
			return nil, err
		}
	}
	var out []spot
	for _, t := range ids {
		for s, refs := range changed[t] {
			if _, ok := by[[2]string{t, s}]; !ok && covered[[2]string{t, s}] == 0 {
				out = append(out, spot{ticket: t, section: s, changed: refs, seqs: seqs})
			}
		}
	}
	for k, who := range by {
		out = append(out, spot{ticket: k[0], section: k[1], changed: changed[k[0]][k[1]], askedBy: who, seqs: seqs})
	}
	return out, nil
}

// answered is the sections of ws's documents that actorID's pending
// proposals change, by ticket id and section id, as doc.propose's diff
// names them (R336): the agent has answered, and while a person decides,
// Baton does not ask it for them. Each section maps to the number of the
// latest proposal that changes it, which a section's Needs updating names.
// A proposal past its expiry reads expired, as internal/proposal reads it,
// at the engine's time (R339). With ticketID, it reads that document's
// proposals alone: another document's are not diffed.
func answered(ctx context.Context, q store.Queryer, ws int64, actorID, ticketID string) (map[[2]string]int64, error) {
	now, err := nowOf(ctx)
	if err != nil {
		return nil, err
	}
	rs, err := q.QueryContext(ctx, `SELECT params, body, number FROM proposal WHERE workspace_id = ? AND operation = 'doc.save' AND state = ?
		AND proposed_by = ? AND expires_at > ? ORDER BY number`, ws, proposal.StatePending, actorID, now)
	if err != nil {
		return nil, err
	}
	type row struct {
		params, body string
		number       int64
	}
	var pending []row
	for rs.Next() {
		var p row
		if err := rs.Scan(&p.params, &p.body, &p.number); err != nil {
			rs.Close()
			return nil, err
		}
		pending = append(pending, p)
	}
	rs.Close()
	if err := rs.Err(); err != nil {
		return nil, err
	}
	out := map[[2]string]int64{}
	for _, p := range pending {
		var params struct {
			Doc string `json:"doc"`
			WS  string `json:"ws"`
		}
		var body struct {
			Read *int64 `json:"expected_version"`
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(p.params), &params) != nil || json.Unmarshal([]byte(p.body), &body) != nil || body.Read == nil {
			continue
		}
		d, err := loadDoc(ctx, q, ws, params.WS, params.Doc)
		var pr *problem.Problem
		if errors.As(err, &pr) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if ticketID != "" && d.TicketID != ticketID {
			continue
		}
		read, err := loadVersion(ctx, q, d, *body.Read)
		if errors.As(err, &pr) {
			continue
		}
		if err != nil {
			return nil, err
		}
		secs, bad := Split(body.Text, read.Sections, read.Text)
		if len(bad) > 0 {
			continue
		}
		ids, err := changedIDs(read.Text, body.Text, read.Sections, secs)
		if err != nil {
			continue
		}
		for _, s := range ids {
			out[[2]string{d.TicketID, s}] = p.number
		}
	}
	return out, nil
}

// Gone is the seq the reference hook gives a name that is gone with no
// event to date it: an operation the registry no longer has.
const Gone = math.MaxInt64

// unresolved is the operations among refs that are gone when their
// version is saved (R336): a name that never resolved, such as a typo in a
// family that exists, stays out of the names, so it never reads as
// changed. The store keeps a state only when the workflows have it, too.
func unresolved(c *core.Cmd, refs []Ref) (map[Ref]bool, error) {
	hook := RefChanges()
	var ops []Ref
	for _, r := range refs {
		if r.Kind == "operation" {
			ops = append(ops, Ref{Kind: r.Kind, Name: r.Name})
		}
	}
	if hook == nil || len(ops) == 0 {
		return nil, nil
	}
	last, err := hook(c, ops)
	if err != nil {
		return nil, err
	}
	out := map[Ref]bool{}
	for _, r := range refs {
		if r.Kind == "operation" && last[Ref{Kind: r.Kind, Name: r.Name}] == Gone {
			out[r] = true
		}
	}
	return out, nil
}

// described is a document as a list of spots names it: key, title and its
// current version's sections.
type described struct {
	key, title string
	number     int64
	sections   []Section
}

// describe reads the documents of spots, and orders the spots by document
// number and section order, leaving out a section the current version no
// longer has.
func describe(ctx context.Context, q store.Queryer, wsKey string, spots []spot) ([]spot, map[string]described, error) {
	docs := map[string]described{}
	for _, s := range spots {
		if _, ok := docs[s.ticket]; ok {
			continue
		}
		var d described
		var raw string
		if err := q.QueryRowContext(ctx, `SELECT t.number, t.title, v.sections FROM document d JOIN ticket t ON t.id = d.ticket_id
			JOIN document_version v ON v.ticket_id = d.ticket_id AND v.number = d.current_version WHERE d.ticket_id = ?`, s.ticket).
			Scan(&d.number, &d.title, &raw); err != nil {
			return nil, nil, err
		}
		secs, err := decodeSections(raw)
		if err != nil {
			return nil, nil, err
		}
		d.key, d.sections = keyOf(wsKey, d.number), secs
		docs[s.ticket] = d
	}
	at := func(s spot) int {
		return slices.IndexFunc(docs[s.ticket].sections, func(x Section) bool { return x.ID == s.section })
	}
	kept := spots[:0:0]
	for _, s := range spots {
		if at(s) >= 0 {
			kept = append(kept, s)
		}
	}
	slices.SortFunc(kept, func(a, b spot) int {
		if da, db := docs[a.ticket].number, docs[b.ticket].number; da != db {
			return cmp64(da, db)
		}
		return at(a) - at(b)
	})
	return kept, docs, nil
}

// say is what changed about a name, as doc.stale says it: change is its
// word from changes.
func say(r Ref, change string) string {
	words := strings.ReplaceAll(change, "_", " ")
	if r.Kind == "state" || r.Kind == "operation" {
		return r.Kind + " " + r.Name + " " + words
	}
	return r.Name + " " + words
}

// answerEvents are the events that answer a decision, as internal/check's
// AnswerEvents (doc may not import check).
var answerEvents = map[string]bool{"decision.answered": true, "decision.recorded": true, "decision.defaulted": true}

// changes is what changed about each of refs, by kind and name, as
// doc.stale and doc.read's Needs updating word it (R343): a state, and an
// operation the hook gives Gone, is gone; a ticket's, an arc's or a
// decision's word is read from the event at the seq the reference hook gave
// it in seqs, so both reads say what the one reading found. The same event
// gives who made each change and when, an operation gone having none, and
// a decision's answers are worded from its answers (R351): the one given,
// and for an answer given again, the one before it, which it replaced.
func changes(ctx context.Context, q store.Queryer, ws int64, seqs map[Ref]int64, refs []Ref) (map[Ref]api.DocChange, error) {
	out := map[Ref]api.DocChange{}
	bySeq := map[int64][]Ref{}
	for _, r := range refs {
		k := Ref{Kind: r.Kind, Name: r.Name}
		if _, ok := out[k]; ok {
			continue
		}
		seq := seqs[k]
		ch := api.DocChange{Kind: r.Kind, Name: r.Name, Change: "changed"}
		if r.Kind == "state" || r.Kind == "operation" || seq == Gone {
			ch.Change = "gone"
		}
		if seq != Gone {
			ch.Seq = seq
			bySeq[seq] = append(bySeq[seq], k)
		}
		out[k] = ch
	}
	if len(bySeq) == 0 {
		return out, nil
	}
	cfg, err := loadConfig(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	args := []any{ws}
	for s := range bySeq {
		args = append(args, s)
	}
	rows, err := q.QueryContext(ctx, `SELECT e.seq, e.type, e.payload, e.object_id, COALESCE(t.type, ''), e.at, COALESCE(a.handle, '') FROM event e
		LEFT JOIN ticket t ON t.workspace_id = e.workspace_id AND t.id = e.object_id
		LEFT JOIN actor a ON a.id = e.actor_id
		WHERE e.workspace_id = ? AND e.seq IN (`+marks(len(args)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	answered := map[string]int64{}
	for rows.Next() {
		var seq, at int64
		var typ, payload, object, ticketType, by string
		if err := rows.Scan(&seq, &typ, &payload, &object, &ticketType, &at, &by); err != nil {
			rows.Close()
			return nil, err
		}
		word := strings.TrimPrefix(typ, "decision.")
		switch {
		case typ == "ticket.sent_back":
			word = "sent_back"
		case typ == "ticket.transitioned":
			word = moved(cfg.ForType(ticketType), payload)
		case answerEvents[typ]:
			word, answered[object] = "answered", seq
		case typ != "decision.withdrawn" && typ != "decision.superseded" && typ != "decision.reopened":
			word = "changed"
		}
		for _, k := range bySeq[seq] {
			ch := out[k]
			if ch.Change != "gone" {
				ch.Change = word
			}
			ch.By, ch.At = by, at
			out[k] = ch
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(answered) == 0 {
		return out, err
	}
	// Answered again: the decision had an answer before the one that
	// changed it.
	ids := make([]string, 0, len(answered))
	for id := range answered {
		ids = append(ids, id)
	}
	first, err := q.QueryContext(ctx, `SELECT object_id, MIN(seq) FROM event WHERE workspace_id = ?
		AND type || '' IN ('decision.answered', 'decision.recorded', 'decision.defaulted') AND object_id IN (`+marks(len(ids))+`) GROUP BY object_id`,
		append([]any{ws}, anys(ids)...)...)
	if err != nil {
		return nil, err
	}
	for first.Next() {
		var id string
		var seq int64
		if err := first.Scan(&id, &seq); err != nil {
			first.Close()
			return nil, err
		}
		if seq < answered[id] {
			for _, k := range bySeq[answered[id]] {
				ch := out[k]
				ch.Change = "answered_again"
				out[k] = ch
			}
		}
	}
	first.Close()
	if err := first.Err(); err != nil {
		return nil, err
	}
	// The answers, oldest first: the one at the change is the answer
	// given, and the last before it is the one an answer given again
	// replaced.
	given, err := q.QueryContext(ctx, `SELECT x.decision_id, x.seq, COALESCE(x.option_key, ''), COALESCE(x.text, ''), d.options
		FROM decision_answer x JOIN decision d ON d.workspace_id = x.workspace_id AND d.id = x.decision_id
		WHERE x.workspace_id = ? AND x.decision_id IN (`+marks(len(ids))+`) ORDER BY x.seq`, append([]any{ws}, anys(ids)...)...)
	if err != nil {
		return nil, err
	}
	defer given.Close()
	for given.Next() {
		var id, option, text, options string
		var seq int64
		if err := given.Scan(&id, &seq, &option, &text, &options); err != nil {
			return nil, err
		}
		if seq > answered[id] {
			continue
		}
		words := answerWords(option, text, options)
		for _, k := range bySeq[answered[id]] {
			ch := out[k]
			if seq == answered[id] {
				ch.Answer = words
			} else if ch.Change == "answered_again" {
				ch.Replaced = words
			}
			out[k] = ch
		}
	}
	return out, given.Err()
}

// answerWords is a decision's answer as Needs updating words it (R351):
// its text, or else its option's label, or else its option's key, cut to
// 80 bytes.
func answerWords(option, text, options string) string {
	if text != "" {
		return cut(text, 80)
	}
	var opts []struct{ Key, Label string }
	if json.Unmarshal([]byte(options), &opts) == nil {
		for _, o := range opts {
			if o.Key == option && o.Label != "" {
				return cut(o.Label, 80)
			}
		}
	}
	return option
}

// moved words a ticket's move, as wf's states class it: into done or
// closed, out of them, or an arc's out of review (its plan approved).
func moved(wf *workflow.Config, payload string) string {
	var m struct{ From, To string }
	if json.Unmarshal([]byte(payload), &m) != nil {
		return "changed"
	}
	from, _ := wf.StateByName(m.From)
	to, _ := wf.StateByName(m.To)
	switch {
	case to.Category == workflow.CategoryDone:
		return "done"
	case to.Category == workflow.CategoryClosed:
		return "closed"
	case from.Category == workflow.CategoryDone || from.Category == workflow.CategoryClosed:
		return "reopened"
	case from.Category == workflow.CategoryReview:
		return "plan_approved"
	}
	return "changed"
}

// needsUpdating is a section's Needs updating as doc.read gives it: its
// changed names from changedNames, worded by changes, 5 at most, and the
// document's agent, whom Baton asks, as asked does, with the agent's edit
// that changes the section and waits for review, as answered reads it.
func needsUpdating(ctx context.Context, q store.Queryer, ws int64, wsKey string, d *docRow, section string) (*api.DocNeedsUpdating, error) {
	seqs := map[Ref]int64{}
	changed, err := changedNames(ctx, q, ws, []string{d.TicketID}, seqs)
	if err != nil {
		return nil, err
	}
	refs := changed[d.TicketID][section]
	words, err := changes(ctx, q, ws, seqs, refs)
	if err != nil {
		return nil, err
	}
	// through is the highest seq of every change, those left out too, so
	// Mark as still right clears what the read saw and no more (R356).
	nu := &api.DocNeedsUpdating{Changed: []api.DocChange{}}
	for _, r := range refs {
		ch := words[Ref{Kind: r.Kind, Name: r.Name}]
		nu.Changed = append(nu.Changed, ch)
		nu.Through = max(nu.Through, ch.Seq)
	}
	slices.SortFunc(nu.Changed, func(a, b api.DocChange) int { return strings.Compare(a.Name+" "+a.Kind, b.Name+" "+b.Kind) })
	if n := len(nu.Changed); n > 5 {
		nu.Changed, nu.ChangedMore = nu.Changed[:5], n-5
	}
	if d.AgentID != "" && !guardAgentAsk.Off() {
		nu.Asked = d.Agent
	}
	if d.AgentID != "" {
		waiting, err := answered(ctx, q, ws, d.AgentID, d.TicketID)
		if err != nil {
			return nil, err
		}
		if n := waiting[[2]string{d.TicketID, section}]; n > 0 {
			nu.Proposal = wsKey + "-P" + strconv.FormatInt(n, 10)
		}
	}
	return nu, nil
}

// sectionRef is a spot as a reply lists it, its title and heading cut to
// 80 bytes.
func sectionRef(d described, id string) api.DocSectionRef {
	r := api.DocSectionRef{Doc: d.key, Title: cut(d.title, 80), Section: id}
	for _, s := range d.sections {
		if s.ID == id {
			r.Heading = cut(s.Heading, 80)
		}
	}
	return r
}

// readStale is doc.stale: 20 sections at most within 3 KB, the rest
// counted, each with at most 5 changed names (appendix A3).
func readStale(ctx context.Context, c *core.ReadCmd, in *api.DocStaleIn) (*api.DocStaleOut, error) {
	out := &api.DocStaleOut{}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		spots, err := asked(ctx, q, c.WS, c.Actor.ID, c.Actor.Kind == core.KindAgent)
		if err != nil {
			return err
		}
		spots, docs, err := describe(ctx, q, c.WSKey, spots)
		if err != nil {
			return err
		}
		var all []Ref
		var seqs map[Ref]int64
		for _, s := range spots {
			all, seqs = append(all, s.changed...), s.seqs
		}
		words, err := changes(ctx, q, c.WS, seqs, all)
		if err != nil {
			return err
		}
		for i, s := range spots {
			row := api.DocStaleRow{DocSectionRef: sectionRef(docs[s.ticket], s.section), Changed: []string{}, AskedBy: s.askedBy}
			for _, r := range s.changed {
				row.Changed = append(row.Changed, say(r, words[Ref{Kind: r.Kind, Name: r.Name}].Change))
			}
			slices.Sort(row.Changed)
			if n := len(row.Changed); n > 5 {
				row.Changed = append(row.Changed[:5], fmt.Sprintf("%d more", n-5))
			}
			if i == staleRows || (i > 0 && size(out)+size(row)+40 > staleBudget) {
				out.More = len(spots) - i
				break
			}
			out.Sections = append(out.Sections, row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// readRefs is doc.refs: the sections naming a thing in each document's
// current version, 20 at most within 3 KB, the rest counted. A key is a
// key: kind ticket or arc finds both.
func readRefs(ctx context.Context, c *core.ReadCmd, in *api.DocRefsIn) (*api.DocRefsOut, error) {
	kinds := []any{in.Kind}
	if in.Kind == "ticket" || in.Kind == "arc" {
		kinds = []any{"ticket", "arc"}
	}
	out := &api.DocRefsOut{}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		rs, err := q.QueryContext(ctx, `SELECT DISTINCT ticket_id, section_id FROM document_ref
			WHERE workspace_id = ? AND name = ? AND kind IN (`+marks(len(kinds))+`)`, append([]any{c.WS, in.Name}, kinds...)...)
		if err != nil {
			return err
		}
		var spots []spot
		for rs.Next() {
			var s spot
			if err := rs.Scan(&s.ticket, &s.section); err != nil {
				rs.Close()
				return err
			}
			spots = append(spots, s)
		}
		rs.Close()
		if err := rs.Err(); err != nil {
			return err
		}
		spots, docs, err := describe(ctx, q, c.WSKey, spots)
		if err != nil {
			return err
		}
		for i, s := range spots {
			row := sectionRef(docs[s.ticket], s.section)
			if i == staleRows || (i > 0 && size(out)+size(row)+40 > staleBudget) {
				out.More = len(spots) - i
				break
			}
			out.Sections = append(out.Sections, row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// askT is doc.ask's target: the document, its current version and the
// agent asked.
type askT struct {
	d     *docRow
	cur   *versionRow
	agent string
}

// askUpdate is doc.ask: a person on the web asks an agent member of the
// workspace to update sections of the current version, with a note.
func askUpdate() core.Write[api.DocAskIn, askT, api.DocAskOut] {
	return core.Write[api.DocAskIn, askT, api.DocAskOut]{
		Load: func(c *core.Cmd, in *api.DocAskIn) (*askT, error) {
			d, err := loadDoc(c.Ctx, c.Q, c.WS, c.WSKey, in.Doc)
			if err != nil {
				return nil, err
			}
			c.SetTarget(objectType, d.TicketID, in.Doc)
			cur, err := loadVersion(c.Ctx, c.Q, d, d.Current)
			if err != nil {
				return nil, err
			}
			var id, kind string
			err = c.Q.QueryRowContext(c.Ctx, `SELECT a.id, a.kind FROM membership m JOIN actor a ON a.id = m.actor_id
				WHERE m.workspace_id = ? AND a.handle = ?`, c.WS, in.Body.Agent).Scan(&id, &kind)
			if err != nil && !store.IsNoRows(err) {
				return nil, err
			}
			if err != nil || kind != core.KindAgent {
				p := problem.New(problem.CodeNotAnAgent, fmt.Sprintf("%s is not an agent of %s.", in.Body.Agent, c.WSKey),
					"Ask an agent member of the workspace, such as the document's agent.")
				p.WhoCan = &problem.WhoCan{Kind: core.KindAgent, Actors: []string{}}
				return nil, p
			}
			return &askT{d: d, cur: cur, agent: id}, nil
		},
		Rules: func(c *core.Cmd, in *api.DocAskIn, t *askT, v *core.Violations) {
			for _, s := range in.Body.Sections {
				if !slices.ContainsFunc(t.cur.Sections, func(x Section) bool { return x.ID == s }) {
					p := problem.New(problem.CodeDocSectionUnknown, fmt.Sprintf("%s version %d has no section %s.", in.Doc, t.d.Current, s),
						"Name a section id from doc.read's outline.")
					p.Field = "sections"
					v.Add(p)
				}
			}
		},
		Apply: func(c *core.Cmd, in *api.DocAskIn, t *askT) (*api.DocAskOut, error) {
			id := clock.NewID("da")
			secs := slices.Compact(slices.Sorted(slices.Values(in.Body.Sections)))
			raw, err := json.Marshal(secs)
			if err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: "doc.update_asked", ObjectType: objectType, ObjectID: t.d.TicketID,
				VersionAfter: t.d.Current, TicketIDs: []string{t.d.TicketID},
				Payload: map[string]any{"doc": in.Doc, "ask": id, "agent": in.Body.Agent, "sections": secs, "note": in.Body.Note}})
			if err != nil {
				return nil, err
			}
			// doc.update_asked names the ticket, so it is the ticket's last event.
			if err := ticket.Touch(c, t.d.TicketID, seq, false); err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO document_ask (id, workspace_id, ticket_id, section_ids, agent_actor_id,
				asked_by, note, created_seq, version, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`, id, c.WS, t.d.TicketID, string(raw), t.agent, c.Actor.ID,
				nullable(in.Body.Note), seq, c.Now, c.Actor.ID, c.Now, c.Actor.ID); err != nil {
				return nil, err
			}
			return &api.DocAskOut{ID: id, EventSeq: seq}, nil
		},
	}
}

// DocsLine is the docs line the digest and the notice carry for actorID
// (appendix A3): how many sections it is asked to update, Baton's asks
// and people's, in the workspaces of wss it is a member of (every one when
// wss is nil), in at most 80 bytes; "" when none.
func DocsLine(ctx context.Context, q store.Queryer, actorID string, wss []int64) (string, error) {
	spaces, _, err := docsSpaces(ctx, q, actorID, wss)
	if err != nil || len(spaces) == 0 {
		return "", err
	}
	return docsLineIn(ctx, q, actorID, spaces)
}

// DocsLines keeps each actor's docs line for the notice, which every reply
// carries (R339). A kept line serves until a workspace the actor is a
// member of records an event, its workspaces change, or the first of its
// pending proposals expires, which records no event. app makes one for
// each server, so no line outlives its store.
type DocsLines struct {
	mu   sync.Mutex
	kept map[string]keptLine
}

// keptLine is a docs line, the newest events of the workspaces it was read
// in, and when it lapses (0 for never).
type keptLine struct {
	heads string
	until int64
	line  string
}

// Line is actorID's docs line in every workspace it is a member of, as
// DocsLine reads it: one query for an actor that is no document's agent
// and holds no open ask, two for a kept line.
func (l *DocsLines) Line(ctx context.Context, q store.Queryer, actorID string) (string, error) {
	spaces, heads, err := docsSpaces(ctx, q, actorID, nil)
	if err != nil || len(spaces) == 0 {
		return "", err
	}
	now, err := nowOf(ctx)
	if err != nil {
		return "", err
	}
	l.mu.Lock()
	k, ok := l.kept[actorID]
	l.mu.Unlock()
	if ok && k.heads == heads && (k.until == 0 || now < k.until) {
		return k.line, nil
	}
	line, err := docsLineIn(ctx, q, actorID, spaces)
	if err != nil {
		return "", err
	}
	var until int64
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(MIN(expires_at), 0) FROM proposal WHERE operation = 'doc.save' AND state = ?
		AND proposed_by = ? AND expires_at > ?`, proposal.StatePending, actorID, now).Scan(&until); err != nil {
		return "", err
	}
	l.mu.Lock()
	if l.kept == nil {
		l.kept = map[string]keptLine{}
	}
	l.kept[actorID] = keptLine{heads: heads, until: until, line: line}
	l.mu.Unlock()
	return line, nil
}

// memberSpace is a workspace an actor is a member of.
type memberSpace struct {
	id  int64
	key string
}

// docsSpaces is the live workspaces of wss actorID is a member of (every
// one when wss is nil), with their newest events as the key a kept line is
// compared by: an archived one leaves the docs line (R364). An actor that is no document's agent and holds no open ask
// has none: one query on the agent indexes, before any other (R336).
func docsSpaces(ctx context.Context, q store.Queryer, actorID string, wss []int64) ([]memberSpace, string, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 WHERE EXISTS (SELECT 1 FROM document WHERE agent_actor_id = ?)
		OR EXISTS (SELECT 1 FROM document_ask WHERE agent_actor_id = ? AND closed_seq IS NULL)`, actorID, actorID).Scan(&one)
	if store.IsNoRows(err) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	rs, err := q.QueryContext(ctx, `SELECT w.id, w.key, COALESCE((SELECT MAX(e.seq) FROM event e WHERE e.workspace_id = w.id), 0)
		FROM membership m JOIN workspace w ON w.id = m.workspace_id WHERE m.actor_id = ? AND `+core.LiveWorkspace("w")+` ORDER BY w.key`, actorID)
	if err != nil {
		return nil, "", err
	}
	var spaces []memberSpace
	var heads strings.Builder
	for rs.Next() {
		var s memberSpace
		var head int64
		if err := rs.Scan(&s.id, &s.key, &head); err != nil {
			rs.Close()
			return nil, "", err
		}
		if wss == nil || slices.Contains(wss, s.id) {
			spaces = append(spaces, s)
			fmt.Fprintf(&heads, "%d:%d,", s.id, head)
		}
	}
	rs.Close()
	return spaces, heads.String(), rs.Err()
}

// nowOf is the engine's time from a command's or a read's context, or one
// core.WithClock made (R339). Any other context is refused, as claim.Live
// refuses it, so a proposal past its expiry never reads pending.
func nowOf(ctx context.Context) (int64, error) {
	if now, ok := core.NowOf(ctx); ok {
		return now, nil
	}
	return 0, problem.Internal("doc reads a proposal's expiry at the engine's time, and its context carries no clock: " +
		"call it with a command's or a read's context, or wrap the context with core.WithClock.")
}

// docsLineIn is actorID's docs line in spaces.
func docsLineIn(ctx context.Context, q store.Queryer, actorID string, spaces []memberSpace) (string, error) {
	n, keys := 0, []string{}
	for _, s := range spaces {
		spots, err := asked(ctx, q, s.id, actorID, true)
		if err != nil {
			return "", err
		}
		if len(spots) > 0 {
			n += len(spots)
			keys = append(keys, s.key)
		}
	}
	if n == 0 {
		return "", nil
	}
	noun := "sections"
	if n == 1 {
		noun = "section"
	}
	line := fmt.Sprintf("docs: Baton asks you to update %d %s in %s (doc.stale)", n, noun, strings.Join(keys, ", "))
	if len(line) > DocsLineBudget {
		line = fmt.Sprintf("docs: Baton asks you to update %d %s in %d workspaces (doc.stale)", n, noun, len(keys))
	}
	return line, nil
}

// fitOutlineMore fits the outline to budget once fitOutline has cut its
// headings to their floor (R333): it drops the head's arc titles, then
// About's states, then linked, its decision names and its other names,
// counting them in names_more, then each section's comment count, then its
// needs-updating flag; then it ends at a section, with sections_more and a
// fix to read the rest by section.
func fitOutlineMore(out *api.DocReadOut, budget int) {
	steps := []func(){
		func() { out.Titles = nil },
		func() { out.States = nil },
		func() { out.NamesMore += len(out.Linked); out.Linked = nil },
		func() { out.NamesMore += len(out.Decisions); out.Decisions = nil },
		func() { out.NamesMore += len(out.Tickets) + len(out.Arcs); out.Tickets, out.Arcs = nil, nil },
		func() {
			for i := range out.Outline {
				out.Outline[i].Comments = 0
			}
		},
		func() {
			for i := range out.Outline {
				out.Outline[i].Stale = false
			}
		},
	}
	for _, step := range steps {
		if size(out) <= budget {
			return
		}
		step()
	}
	if size(out) <= budget {
		return
	}
	all := len(out.Outline)
	out.Fix = outlineFix
	for len(out.Outline) > 1 {
		out.Outline = out.Outline[:len(out.Outline)-1]
		if out.SectionsMore = all - len(out.Outline); size(out) <= budget {
			return
		}
	}
}

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func anys(s []string) []any {
	out := make([]any, len(s))
	for i, v := range s {
		out[i] = v
	}
	return out
}

func strs(ctx context.Context, q store.Queryer, query string, args ...any) ([]string, error) {
	rs, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var s string
		if err := rs.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rs.Err()
}

func cmp64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
