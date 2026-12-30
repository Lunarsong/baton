// Package needs holds what waits on a party (design 7.5 and 10; appendix
// C5; slice 2c plan, sections 0, 2 and 10): owed.list, needs.get and the
// one count, read from every source package's needs.go, and the owed
// source that board.get and ticket.list read, so the three never disagree;
// and read_marker.set, which moves the caller's read markers.
//
// It imports internal/ticket and the sources it reads (entry, wait,
// decision, item, secevent, identity and proposal), never the reverse: its
// Module's Provide registers the OwedSource with the ticket package.
// internal/app registers this module after item's and link's, and refuses
// to start without the source.
//
// Each source gives every row it holds for a party; this package merges
// them, leaves out an enrolment request or a proposal whose time is up,
// marks what is overdue, sorts them by owed.list's key (when each falls
// due, the overdue first and those with no due time last; then since when;
// then the workspace's key and the row's own names, which only break ties),
// filters, pages and fits each row to its 420 bytes.
package needs

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/decision"
	"baton/internal/deps"
	"baton/internal/entry"
	"baton/internal/guard"
	"baton/internal/identity"
	"baton/internal/item"
	"baton/internal/problem"
	"baton/internal/proposal"
	"baton/internal/registry"
	"baton/internal/secevent"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/wait"
	"baton/internal/workflow"
)

var (
	guardNeedsFit = guard.Declare("needs_fit",
		"owed.list's and needs.get's rows are sent whole, past their 420 bytes, and needs.get past its 16 KB")
	guardOwedLists = guard.Declare("owed_lists",
		"owed.list's dir=to lists what the party owes, as dir=by does, not what is owed to it")
	guardOwedItems = guard.Declare("owed_items",
		"a party's items are a row each, counted each, not one row per ticket counted once")
	guardRequestsExpire = guard.Declare("owed_requests_expire",
		"an enrolment request or a proposal whose time is up still waits on a person, and is counted")
	guardNeedsRedactions = guard.Declare("needs_redactions",
		"the counts read says nothing of the redactions applied, so an open page with no feed goes on showing the words until it is loaded again")
)

// Module returns the package's plug-in for internal/app. Its Provide
// registers the ticket package's owed source; its Bind binds owed.list,
// needs.get, read_marker.set and notification.list.
func Module() deps.Module {
	return deps.Module{Name: "needs", Provide: func(*deps.Deps) { ticket.UseOwed(source{}) },
		Bind: func(r *registry.Registry, _ deps.Deps) {
			core.BindRead(r, "owed.list", owedList)
			core.BindRead(r, "needs.get", needsGet)
			core.BindRead(r, "read_marker.set", setMarker)
			core.BindRead(r, "finished.dismiss", dismissFinished)
			core.BindRead(r, "said_done.dismiss", dismissSaidDone)
			core.BindWrite(r, "fyi.read", fyiRead)
			core.BindRead(r, "notification.list", notificationList)
		}}
}

// owedSources are the sources of every owed row, in the order their rows
// are merged.
var owedSources = []func(context.Context, store.Queryer, api.Party, api.OwedDir, api.OwedCursor, int) ([]api.OwedRow, error){
	decision.Owed, identity.Owed, proposal.Owed, wait.Owed, entry.Owed, item.Owed, secevent.Owed,
}

// quietSources are those whose rows a person may still answer or approve
// though they are asked of someone else (R406): Decide's and Approve's
// quiet line, which needs.get alone reads (dir may), never counted.
var quietSources = []func(context.Context, store.Queryer, api.Party, api.OwedDir, api.OwedCursor, int) ([]api.OwedRow, error){
	decision.Owed, proposal.Owed, wait.Owed,
}

// quietRows gathers the quiet line's rows for person p, as at now: a
// proposal whose time is up is left out.
func quietRows(ctx context.Context, q store.Queryer, p api.Party, now int64) ([]api.OwedRow, error) {
	var out []api.OwedRow
	if !p.Human {
		return out, nil
	}
	for _, src := range quietSources {
		rows, err := src(ctx, q, p, api.OwedDirMay, api.OwedCursor{}, 0)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			if r.Kind == "proposal" && r.DueAt > 0 && r.DueAt <= now && !guardRequestsExpire.Off() {
				continue
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// withOthers sets Decide's and Approve's quiet line from the quiet rows:
// how many, and whom they are asked of, most first, at most four: a
// fourth tells the Dashboard to say "and others" after three.
func withOthers(sections []api.NeedsSection, quiet []api.OwedRow) {
	for i := range sections {
		s := &sections[i]
		if s.Section != api.SectionDecide && s.Section != api.SectionApprove {
			continue
		}
		n := map[string]int{}
		var of []string
		for _, r := range quiet {
			if r.Section != s.Section {
				continue
			}
			s.Others++
			// A decision asking several is asked of each (R406).
			whom := r.Addressees
			if len(whom) == 0 && r.OwedBy != "" {
				whom = []string{r.OwedBy}
			}
			for _, w := range whom {
				if n[w] == 0 {
					of = append(of, w)
				}
				n[w]++
			}
		}
		sort.SliceStable(of, func(a, b int) bool { return n[of[a]] > n[of[b]] })
		if len(of) > 4 {
			of = of[:4]
		}
		s.OthersOf = of
	}
}

// space is one workspace a read covers: its id, key and committed head.
type space struct {
	id       int64
	key      string
	head     int64
	headHash string
}

// scopeOf lists the workspaces actor a may read now (design 2.2:
// membership, and a token's workspace list), by key.
func scopeOf(ctx context.Context, q store.Queryer, a *core.Actor) ([]space, error) {
	if a == nil || a.ID == "" {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT w.id, w.key, w.event_seq, w.head_hash FROM membership m JOIN workspace w ON w.id = m.workspace_id
		WHERE m.actor_id = ? AND `+core.LiveWorkspace("w")+` ORDER BY w.key`, a.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []space
	for rows.Next() {
		var s space
		if err := rows.Scan(&s.id, &s.key, &s.head, &s.headHash); err != nil {
			return nil, err
		}
		if a.Workspaces == nil || containsID(a.Workspaces, s.id) {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// redactionsIn is how many redactions have been applied in the workspaces
// given, a number that grows with each one, and the newest one's id.
func redactionsIn(ctx context.Context, q store.Queryer, spaces []space) (n int64, last string, err error) {
	if len(spaces) == 0 || guardNeedsRedactions.Off() {
		return 0, "", nil
	}
	ids := make([]any, len(spaces))
	for i, s := range spaces {
		ids[i] = s.id
	}
	err = q.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(id), '') FROM redaction WHERE workspace_id IN (?`+strings.Repeat(", ?", len(ids)-1)+`)`, ids...).Scan(&n, &last)
	return n, last, err
}

func containsID(list []int64, id int64) bool {
	for _, x := range list {
		if x == id {
			return true
		}
	}
	return false
}

// agentSession is the session agent a is read as, and "" for a person, who
// is one asker however often they are signed in.
func agentSession(a *core.Actor) string {
	if a.Kind != core.KindAgent {
		return ""
	}
	return a.SessionID
}

// partyOf is the caller as an owed party, over the workspaces given.
func partyOf(a *core.Actor, spaces []space) api.Party {
	p := api.Party{Kind: "actor", Actor: a.ID, Handle: a.Handle, Human: a.Kind == core.KindHuman, Acting: entry.ActingRoles(a), Session: agentSession(a)}
	for _, s := range spaces {
		p.Workspaces = append(p.Workspaces, s.id)
	}
	return p
}

// Question is an open question that waits on an actor (entry.Waiting).
type Question = entry.Waiting

// Questions is workspace ws's open questions that wait on actor a, oldest
// first, as its needs.get's Answer lists them: those to its handle and to
// the role its session acts in, each once, and those to any_human it answers for
// people (entry.WaitingOn). The digest's owed part lists them (BAT-228,
// BAT-53).
func Questions(ctx context.Context, q store.Queryer, ws int64, a *core.Actor, cfg *workflow.Config) ([]Question, error) {
	return entry.WaitingOn(ctx, q, ws, a, cfg)
}

// owedRows gathers every source's rows for party p in direction dir, as at
// now: an enrolment request or proposal whose time is up is left out, and
// every other row past its due time is marked overdue. A party's items are
// one row per ticket.
func owedRows(ctx context.Context, q store.Queryer, p api.Party, dir api.OwedDir, now int64) ([]api.OwedRow, error) {
	var all []api.OwedRow
	for _, src := range owedSources {
		rows, err := src(ctx, q, p, dir, api.OwedCursor{}, 0)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
	}
	out := all[:0]
	for _, r := range all {
		timed := r.Kind == "enrolment_request" || r.Kind == "proposal"
		if timed && r.DueAt > 0 && r.DueAt <= now && !guardRequestsExpire.Off() {
			continue
		}
		r.Overdue = r.DueAt > 0 && r.DueAt <= now
		if r.Kind == "items" && r.Count > 1 && guardOwedItems.Off() {
			for range r.Count {
				one := r
				one.Count = 1
				out = append(out, one)
			}
			continue
		}
		out = append(out, r)
	}
	sortRows(out)
	return out, nil
}

// sortRows orders rows by owed.list's key.
func sortRows(rows []api.OwedRow) {
	sort.SliceStable(rows, func(i, j int) bool { return less(keyOf(rows[i]), keyOf(rows[j])) })
}

// withLeans is a section's first rows, then every weigh-in in the rest (a
// lean row, asked only the viewer's view): a weigh-in never waits behind
// Show more (R427).
func withLeans(first, rest []api.OwedRow) []api.OwedRow {
	out := slices.Clone(first)
	for _, r := range rest {
		if r.Lean {
			out = append(out, r)
		}
	}
	return out
}

// rowKey is owed.list's keyset (slice 2c plan, section 2): the due time,
// with none last; since; the workspace's key; then the row's own names,
// which only break ties. Run orders section=asked's runs ahead of the key
// (askedKey); every other list leaves it 0.
type rowKey struct {
	Run   int    `json:"r,omitempty"`
	Due   int64  `json:"d"`
	Since int64  `json:"s"`
	WS    string `json:"w"`
	Tie   string `json:"t"`
}

func keyOf(r api.OwedRow) rowKey {
	due := r.DueAt
	if due <= 0 {
		due = 1<<62 - 1
	}
	waitID := ""
	if len(r.Waits) > 0 {
		waitID = r.Waits[0]
	}
	return rowKey{Due: due, Since: r.Since, WS: r.Workspace, Tie: r.Section + "/" + r.Kind + "/" + r.Ticket + "/" + r.Object + "/" + waitID}
}

// askedKey is a You asked row's key (R254): its run, answered questions,
// then open ones, then decisions, as askedRows lists them, and the key
// within the run, so a section=asked page never skips or repeats a row.
func askedKey(r api.OwedRow) rowKey {
	k := keyOf(r)
	switch {
	case guardAskedCursor.Off():
	case r.Kind != "question":
		k.Run = 3
	case r.State == api.EntryAnswered:
		k.Run = 1
	default:
		k.Run = 2
	}
	return k
}

func less(a, b rowKey) bool {
	switch {
	case a.Run != b.Run:
		return a.Run < b.Run
	case a.Due != b.Due:
		return a.Due < b.Due
	case a.Since != b.Since:
		return a.Since < b.Since
	case a.WS != b.WS:
		return a.WS < b.WS
	}
	return a.Tie < b.Tie
}

// encodeCursor and decodeCursor carry a page's last key as next_cursor.
func encodeCursor(k rowKey) string {
	b, _ := json.Marshal(k)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s string) (*rowKey, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	var k rowKey
	if err != nil || json.Unmarshal(b, &k) != nil || k.Tie == "" {
		return nil, problem.Validation("cursor", "cursor is not one this list gave: send the previous page's next_cursor, or none for the first page.")
	}
	return &k, nil
}

// filterRows keeps the rows of section (when set), of the workspace (when
// set) and of the urgency (when set).
func filterRows(rows []api.OwedRow, section, workspace, urgency string) []api.OwedRow {
	var out []api.OwedRow
	for _, r := range rows {
		if section != "" && r.Section != section || workspace != "" && r.Workspace != workspace || urgency != "" && r.Urgency != urgency {
			continue
		}
		out = append(out, r)
	}
	return out
}

// pageRows returns the rows after the cursor, at most limit and within
// budget bytes as the page encodes them (keeping at least one), and the
// cursor of the last one when more follow. The rows are in key's order.
func pageRows(rows []api.OwedRow, key func(api.OwedRow) rowKey, after *rowKey, limit int, size func([]api.OwedRow, string) int, budget int) ([]api.OwedRow, string) {
	start := 0
	if after != nil {
		for start < len(rows) && !less(*after, key(rows[start])) {
			start++
		}
	}
	rows = rows[start:]
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	next := func(k int, more bool) string {
		if k == 0 || !more {
			return ""
		}
		return encodeCursor(key(rows[k-1]))
	}
	n := core.FitPage(len(rows), budget, func(k int) int { return size(rows[:k], next(k, true)) })
	return rows[:n], next(n, more || n < len(rows))
}

// RowBudget is an owed row's budget (slice 2c plan, section 5).
const RowBudget = api.OwedRowMax

// fitRow fits an owed row to its 420 bytes (slice 2c plan, section 5;
// BAT-214): its fixed fields first, then what waits in words takes the
// rest, cut and marked truncated. Over the budget, the row first leaves
// out its ticket's type (and state, on a row that waits in none of its
// own; R465), then its arc, each whole, while its words are whole. When
// the fixed fields still leave what waits too little room they are cut in
// turn: a decision's list of whom it asks to the first and the caller's
// part (R406), a newest entry's words to 40 bytes, the names to 20, the
// waits to the first, whom it is owed to, the newest entry's words to 12,
// the names to 12, the waits, the newest entry's words, who asked, a
// decision's kind and an approval's state, which are never cut in part,
// and a decision's list of whom it asks to one: the caller's part, else
// the first (R406). Last come the title and the cost line: the title to
// 80 bytes, the cost line to 40, the title to 40, the cost line, the
// title. An approval's owing party and a proposal's operation are never
// cut; a proposal's reason is cut as a question's newest entry is. The
// read the row names returns it whole.
func fitRow(r *api.OwedRow) {
	if guardNeedsFit.Off() || core.EncodedLen(r) <= RowBudget {
		return
	}
	r.Truncated = true
	// Its ticket's type, and the ticket's state on a row that waits in
	// none of its own, then its arc, each whole, before any of its words
	// (R465; BAT-214).
	r.TicketType = ""
	if r.Kind != "approval" && r.Kind != "review" && r.Kind != "question" {
		r.State = ""
	}
	if core.EncodedLen(r) <= RowBudget {
		return
	}
	if r.Arc = ""; core.EncodedLen(r) <= RowBudget {
		return
	}
	full := r.What
	r.What = ""
	// The caller's part, before names cuts it.
	part := r.OwedBy
	names := func(n int) {
		r.By, _ = core.CutText(r.By, n)
		if r.Kind != "approval" {
			r.OwedBy, _ = core.CutText(r.OwedBy, n)
		}
		r.OwedTo, _ = core.CutText(r.OwedTo, n)
	}
	// Room for some of what waits: a row keeps at least this many bytes
	// of it before its fixed fields are cut further, or 24 beside a focus
	// proposal's reason, which the UI draws in its place; another
	// proposal's words say what approving it does.
	keep := 60
	if r.Reason != "" && r.Operation == "focus.change" {
		keep = 24
	}
	// A question row's newest entry by the one asked keeps its id, which
	// Mark answered names, whatever its words lose; a proposal's reason
	// is cut with it; a You asked answer keeps who answered and when,
	// which Accept sends.
	latest := func(n int) {
		if r.Latest != nil {
			r.Latest.Text, _ = core.CutText(r.Latest.Text, n)
		}
		r.Reason, _ = core.CutText(r.Reason, n)
		if r.Answer != nil {
			r.Answer.Text, _ = core.CutText(r.Answer.Text, n)
		}
	}
	for _, cut := range []func(){
		func() {
			// A decision asking several keeps the first it asks and the
			// caller's part, and counts the rest (R406).
			var n int
			r.Addressees, n = decision.KeepAddressees(r.Addressees, part, false)
			r.AddresseesOmitted += n
		},
		func() { latest(40) },
		func() { names(20) },
		func() {
			if len(r.Waits) > 1 {
				r.Waits = r.Waits[:1]
			}
		},
		func() { r.OwedTo = "" },
		func() { latest(12) },
		func() { names(12) },
		func() { r.Waits = nil },
		func() { r.MayTake = nil },
		func() {
			if r.Latest != nil {
				r.Latest.Text = ""
			}
			r.Reason = ""
			if r.Answer != nil {
				r.Answer.Text = ""
			}
		},
		func() { r.By = "" },
		func() {
			// A You asked question's state says which acts it offers.
			r.DecisionKind = ""
			if r.Kind != "question" {
				r.State = ""
			}
		},
		func() {
			// Then a decision asking several keeps one it asks: the
			// caller's part, else the first (R406).
			var n int
			r.Addressees, n = decision.KeepAddressees(r.Addressees, part, true)
			r.AddresseesOmitted += n
		},
		// Last the title and the cost line, which say what the row is
		// and what it holds up (BAT-214).
		func() { r.Title, _ = core.CutText(r.Title, 80) },
		func() { r.Cost, _ = core.CutText(r.Cost, 40) },
		func() { r.Title, _ = core.CutText(r.Title, 40) },
		func() { r.Cost = "" },
		func() { r.Title = "" },
	} {
		if core.EncodedLen(r)+keep <= RowBudget {
			break
		}
		cut()
	}
	room := RowBudget - core.EncodedLen(r)
	for room > 0 {
		r.What, _ = core.CutText(full, room)
		if core.EncodedLen(r) <= RowBudget {
			return
		}
		room -= 8
	}
	r.What = ""
}

// fitAsked fits a You asked row (R250). A question row has 640 bytes of
// its own. The fields that say nothing to the asker are left out: by, the
// caller; the waits and the cost line, which no act of the asker's takes.
// The question's words keep up to 120 bytes and the answer's up to 160,
// cut and marked truncated, so the row shows without a second read. When
// the fixed fields are long enough to pass the budget even so, whom it
// was asked of and who answered are cut to 20 bytes, then the question's
// words take what room is left, then the answer's. A decision row keeps
// fitRow's 420.
func fitAsked(r *api.OwedRow) {
	if guardNeedsFit.Off() {
		return
	}
	if r.Kind != "question" || guardAskedFit.Off() {
		fitRow(r)
		return
	}
	r.By, r.Waits, r.Cost = "", nil, ""
	var cut bool
	if r.What, cut = core.CutText(r.What, api.AskedQuestionMax); cut {
		r.Truncated = true
	}
	answer := ""
	if r.Answer != nil {
		a := *r.Answer
		r.Answer = &a
		if r.Answer.Text, cut = core.CutText(r.Answer.Text, api.AskedAnswerMax); cut {
			r.Truncated = true
		}
		answer = r.Answer.Text
	}
	if core.EncodedLen(r) <= api.AskedRowMax {
		return
	}
	r.Truncated = true
	r.OwedBy, _ = core.CutText(r.OwedBy, 20)
	if r.Answer != nil {
		r.Answer.By, _ = core.CutText(r.Answer.By, 20)
	}
	question := r.What
	for room := api.AskedQuestionMax; core.EncodedLen(r) > api.AskedRowMax && room > 0; room -= 8 {
		r.What, _ = core.CutText(question, room)
	}
	for room := api.AskedAnswerMax; core.EncodedLen(r) > api.AskedRowMax && room > 0 && r.Answer != nil; room -= 8 {
		r.Answer.Text, _ = core.CutText(answer, room)
	}
}

// fitCheck fits a Check or FYI row to its 420 bytes, as fitRow does
// (BAT-214): over the budget, the row first leaves out its ticket's type
// and, on a row whose state is not its own situation's, that state, then
// its arc, each whole, while its words are whole (R465). Then, while the
// rest leaves less than 60 bytes for what happened, or 24 beside what an
// answer chose or a reason, which the UI draws in its place, a satisfied
// wait's target, what an answer chose and a takeover's reason are cut to
// 40 bytes, then 12; a takeover's progress time and its reason go; a
// step's mention's ticket title goes, then its step words are cut to 40
// and 12; and last a reply's or a mention's ticket title is cut to 40,
// then 12. What happened takes the rest.
func fitCheck(r *api.CheckRow) {
	if guardNeedsFit.Off() || core.EncodedLen(r) <= RowBudget {
		return
	}
	// A person's steps_without_tickets row says nothing in words: the web
	// says them from its count (R408). Its ticket is the arc, so its type,
	// then its arc's key, which say it again, go first, whole, and the row
	// is not cut (R465). Only then its title, too long for the row, is cut,
	// to the room the rest leaves. A person's tickets_closed row is fitted so
	// too: its words end in who moves the arc and into which state.
	arcs := r.Source == api.CheckStepsWithoutTickets && r.What == "" || r.Source == api.CheckTicketsClosed && r.Title != ""
	if arcs {
		for _, drop := range []*string{&r.TicketType, &r.Arc} {
			if *drop = ""; core.EncodedLen(r) <= RowBudget {
				return
			}
		}
	}
	r.Truncated = true
	if arcs {
		title := r.Title
		for room := len(title) - (core.EncodedLen(r) - RowBudget); core.EncodedLen(r) > RowBudget && room > 0; room -= 8 {
			r.Title, _ = core.CutText(title, room)
		}
		if core.EncodedLen(r) <= RowBudget {
			return
		}
	}
	// Its ticket's type and, on a row whose state is not its own
	// situation's, that state, then its arc, each whole, go before any of
	// its words (R465; BAT-214).
	r.TicketType = ""
	switch r.Source {
	case api.CheckClaimStranded, api.CheckStale, api.CheckBehind, api.CheckStepsWithoutTickets, api.CheckTicketsClosed:
	default:
		r.State = ""
	}
	if core.EncodedLen(r) <= RowBudget {
		return
	}
	if r.Arc = ""; core.EncodedLen(r) <= RowBudget {
		return
	}
	full := r.What
	r.What = ""
	reserve := 60
	if r.Answer != "" || r.Reason != "" {
		reserve = 24
	}
	// A group's line keeps its first tickets' keys, as many as leave what
	// happened its room, none at the write limits (R403); needs.get's
	// group lists them all.
	for len(r.Tickets) > 0 && core.EncodedLen(r)+reserve > RowBudget {
		r.Tickets = r.Tickets[:len(r.Tickets)-1]
	}
	for _, n := range []int{40, 12} {
		if core.EncodedLen(r)+reserve <= RowBudget {
			break
		}
		r.Target, _ = core.CutText(r.Target, n)
		r.Answer, _ = core.CutText(r.Answer, n)
		r.Reason, _ = core.CutText(r.Reason, n)
	}
	// A forced takeover's row at the write limits then leaves out when the
	// agent last reported progress, then the reason.
	if core.EncodedLen(r)+reserve > RowBudget {
		r.ProgressAt = 0
	}
	if core.EncodedLen(r)+reserve > RowBudget {
		r.Reason = ""
	}
	// A step's mention's row then leaves out its ticket's title, and only
	// then cuts the step's words to 40 bytes, then 12: the step's words name
	// where it was said (R393). An agent's row, with its link and a long
	// title, needs this.
	if r.Step != "" && core.EncodedLen(r)+reserve > RowBudget {
		r.Title = ""
	}
	for _, n := range []int{40, 12} {
		if core.EncodedLen(r)+reserve <= RowBudget {
			break
		}
		r.Step, _ = core.CutText(r.Step, n)
	}
	// Last, a reply's or a mention's ticket title (BAT-214).
	for _, n := range []int{40, 12} {
		if core.EncodedLen(r)+reserve <= RowBudget {
			break
		}
		r.Title, _ = core.CutText(r.Title, n)
	}
	room := RowBudget - core.EncodedLen(r)
	for room > 0 {
		r.What, _ = core.CutText(full, room)
		if core.EncodedLen(r) <= RowBudget {
			return
		}
		room -= 8
	}
	r.What = ""
}

// encodedPage measures a page as the API sends it.
func encodedPage(v any) int {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return 1 << 30
	}
	return b.Len()
}

// handleKey is a party filter's handle or label.
func handleKey(party string) (kind, name string) {
	switch {
	case party == "" || party == "me":
		return "me", ""
	case strings.HasPrefix(party, "actor:"):
		return "actor", strings.TrimPrefix(party, "actor:")
	case strings.HasPrefix(party, "role:"):
		return "role", strings.TrimPrefix(party, "role:")
	}
	return "", party
}

// errorf wraps a source's error with what read it.
func errorf(what string, err error) error {
	if err == nil || problem.As(err) != nil {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}
