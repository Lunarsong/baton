package ticket

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/store"
	"baton/internal/workflow"
)

// The current-state view's budgets (appendix C1, C2; slice 2a plan,
// section 5).
const (
	// ViewBudget bounds ticket.get?view=current, the ticket included.
	ViewBudget = 16 * 1024
	// NeverCutBudget bounds the parts the view never cuts: the header and
	// summary, the last hand-off, the flags, the activity counts, the
	// decisions block and the waits block (appendix C1; R61's 14 KB, R150).
	NeverCutBudget = 14 * 1024
	// maxMissing is how many of the fields its state misses the view's
	// flags name; the rest are counted.
	maxMissing = 10
	// maxReviewUnheld is how many of the roles no able member holds the
	// view's flags name; the rest are counted.
	maxReviewUnheld = 3
)

// fieldsMissing lists the fields a ticket's state requires that are empty:
// ticket fields as "fields.<name>", summary fields as "summary.<name>". An
// upgraded ticket that reached ready before slice 2a has no goal: it is
// flagged, never blocked (ruling R31's wording).
func fieldsMissing(cfg *workflow.Config, tk *row, s *summary) []string {
	st, ok := cfg.StateByName(tk.State)
	if !ok {
		return nil
	}
	texts := s.texts()
	var out []string
	for _, name := range st.RequiredFields {
		switch {
		case workflow.IsSummaryField(name):
			if !workflow.SummaryFilled(texts, name) {
				out = append(out, name)
			}
		case !workflow.Filled(tk.Fields[name]):
			out = append(out, "fields."+name)
		}
	}
	// A state's sets (R208): when the ticket fills none, each field they
	// miss.
	if !guardViewOneOf.Off() {
		for _, v := range setViolations(cfg, st, tk.Fields, func(name string) bool { return contains(st.RequiredFields, name) }) {
			out = append(out, v.Field)
		}
	}
	return out
}

// currentView builds the view's parts: the summary (notes cut to
// ViewNotesChars, at most ViewEvidence evidence references, each address
// cut to ViewEvidenceChars), the flags, and the entries' parts from the
// entry source.
func currentView(ctx context.Context, q store.Queryer, ws int64, now int64, sp *space, tk *row, s *summary, a *core.Actor) (*api.CurrentView, error) {
	src := Entries()
	if src == nil {
		return nil, errNoEntrySource
	}
	ce, err := src.Current(ctx, q, ws, tk.ID, now)
	if err != nil {
		return nil, err
	}
	sv, err := summaryView(ctx, q, ws, s)
	if err != nil {
		return nil, err
	}
	cv := &api.CurrentView{Summary: sv, CurrentEntries: ce, Omitted: map[string]int{}}
	// The decisions block (slice 2b plan, section 5): never cut, from the
	// decision source, which app refuses to start without.
	dsrc := Decisions()
	if dsrc == nil {
		return nil, errNoDecisionSource
	}
	cd, err := dsrc.Current(ctx, q, ws, tk.ID, now)
	if err != nil {
		return nil, err
	}
	cv.Decisions = &cd
	// The waits block (slice 2c plan, section 5): never cut; then the
	// items and the links line, cut in C2's order.
	if err := blocks(ctx, q, ws, sp, tk, a, cv); err != nil {
		return nil, err
	}
	var cut bool
	cv.Summary.Notes, cut = cutRunes(sv.Notes, ViewNotesChars)
	if n := len(sv.StatusEvidence); n > ViewEvidence {
		cv.Summary.StatusEvidence = sv.StatusEvidence[:ViewEvidence]
		cv.Omitted["summary.status_evidence"] = n - ViewEvidence
		cut = true
	}
	ev := make([]api.EvidenceRef, len(cv.Summary.StatusEvidence))
	for i, r := range cv.Summary.StatusEvidence {
		ev[i] = r
		var c bool
		ev[i].URL, c = cutRunes(r.URL, ViewEvidenceChars)
		cut = cut || c
	}
	cv.Summary.StatusEvidence = ev
	cv.Summary.Truncated = cut
	if cv.Flags.SummaryBehind, err = behind(ctx, q, ws, tk, now); err != nil {
		return nil, err
	}
	missing := fieldsMissing(&sp.Config, tk, s)
	for i := range missing {
		missing[i] = cutName(missing[i])
	}
	if len(missing) > maxMissing {
		cv.Omitted["flags.fields_missing"] = len(missing) - maxMissing
		missing = missing[:maxMissing]
	}
	cv.Flags.FieldsMissing = missing
	flags, err := Behind(ctx, q, ws, &sp.Config, []string{tk.ID}, now)
	if err != nil {
		return nil, err
	}
	if f := flags[tk.ID]; f != nil {
		b := f.Behind
		cv.Flags.Behind = &b
	}
	unheld, err := reviewUnheld(ctx, q, ws, &sp.Config, tk, now)
	if err != nil {
		return nil, err
	}
	if len(unheld) > maxReviewUnheld {
		cv.Omitted["flags.review_unheld"] = len(unheld) - maxReviewUnheld
		unheld = unheld[:maxReviewUnheld]
	}
	cv.Flags.ReviewUnheld = unheld
	return cv, nil
}

// blocks fills the view's waits block, its items and its links line, from
// the wait, item and link sources. The items of the reader a come first
// (F4), when the item source can say whose they are.
func blocks(ctx context.Context, q store.Queryer, ws int64, sp *space, tk *row, a *core.Actor, cv *api.CurrentView) error {
	src := Waits()
	if src == nil {
		return errNoWaitSource
	}
	if wv, ok := src.(WaitsView); ok {
		cw, err := wv.Current(ctx, q, ws, tk.ID, forwardKinds(&sp.Config, tk.State))
		if err != nil {
			return err
		}
		cv.Waits = &cw
	}
	items := Items()
	if items == nil {
		return errNoItemSource
	}
	var ci api.CurrentItems
	var err error
	if mi, ok := items.(ItemsMine); ok && a != nil && !guardItemsMineFirst.Off() {
		mine, merr := MineOn(ctx, q, ws, a, tk.ID)
		if merr != nil {
			return merr
		}
		ci, err = mi.CurrentMine(ctx, q, ws, tk.ID, mine)
	} else {
		ci, err = items.Current(ctx, q, ws, tk.ID)
	}
	if err != nil {
		return err
	}
	cv.Items = &ci
	if links := Links(); links != nil {
		cl, err := links.Current(ctx, q, ws, tk.ID)
		if err != nil {
			return err
		}
		cv.Links = &cl
	}
	return nil
}

// forwardKinds are the wait kinds the ticket's next forward edge stops on:
// the no_open_waits of the first edge out of its state, in the config's
// order, that names some (P-31).
func forwardKinds(cfg *workflow.Config, state string) []string {
	for _, e := range cfg.Workflow.Transitions {
		if e.To != state && len(e.Guards.NoOpenWaits) > 0 && contains(e.From, state) {
			return e.Guards.NoOpenWaits
		}
	}
	return nil
}

// neverCut is the part of a view the budget never cuts, as its size is
// measured (appendix C1): the ticket's header with its auto_assigned
// (within AutoAssignedMax) and assign_request (within AssignRequestMax), the summary, the last hand-off, the flags, the
// activity counts, the decisions block and the waits block.
type neverCut struct {
	Key, Title, State, Type, Priority string
	Version                           int64
	AutoAssigned                      *api.AssignedView
	AssignRequest                     *api.AssignRequestView
	Summary                           api.SummaryView
	LastHandoff                       *api.HandoffBrief
	Flags                             api.TicketFlags
	Activity                          api.ActivityCounts
	Decisions                         *api.CurrentDecisions
	Waits                             *api.CurrentWaits
}

func neverCutOf(out *api.TicketGetOut) neverCut {
	t, c := &out.Ticket, out.Current
	return neverCut{Key: t.Key, Title: t.Title, State: t.State, Type: t.Type, Priority: t.Priority, Version: t.Version,
		AutoAssigned: t.AutoAssigned, AssignRequest: t.AssignRequest, Summary: c.Summary, LastHandoff: c.LastHandoff, Flags: c.Flags, Activity: c.Activity, Decisions: c.Decisions, Waits: c.Waits}
}

// NeverCutSize is the encoded size of a current-state view's never-cut
// parts (appendix C1), for the golden-size tests.
func NeverCutSize(out *api.TicketGetOut) int { return core.EncodedLen(neverCutOf(out)) }

// errNoDecisionSource answers a current-state view read when no decision
// source is registered: an internal error rather than a view without the
// decisions blocking the ticket (slice 2b plan, section 4).
var errNoDecisionSource = errors.New("ticket: no decision source is registered, so the current-state view cannot list the decisions blocking the ticket")

// fitView holds ticket.get?view=current within ViewBudget (slice 2a plan,
// section 5; appendix C1, C2). The never-cut parts stay whole unless they
// pass NeverCutBudget, which only text in a multi-byte script or full of
// characters JSON escapes can make them do: then C1's overflow rule cuts
// every text value in them so that its encoded length in bytes is at most
// the characters it may have. A hand-off reaches the view only through its
// bounded fields (ruling R35). The approval part goes first, whole and
// counted under omitted's approval, since wait.get reads it; then an arc's
// parts, each whole and counted under omitted's arc (R239, R240): the arc
// block, then the rollup, before any part here or any ref viewRefs
// lists. The rest
// is cut in C2's order, each part losing its last rows first and counting
// them under omitted: the latest evidence, the next transitions, the
// links, the items, the open questions, the open findings; then, last,
// the ticket's own fields, labels and assignees, which the view's header
// does not need and ticket.get without view returns.
func fitView(out *api.TicketGetOut) {
	c := out.Current
	// used_bytes is the response's own size, so it is worked out until
	// its digits settle.
	size := func() int {
		n := core.EncodedLen(out)
		for i := 0; i < 3 && c.UsedBytes != n; i++ {
			c.UsedBytes = n
			n = core.EncodedLen(out)
		}
		return n
	}
	fitCurrent(out, ViewBudget, size, nil)
}

// fitCurrent is the one cut of the current-state view and the hand-off
// snapshot (slice 2d plan, ruling 3): it cuts out's parts in C2's order
// until size, the size of the response the caller is sent in either
// shape, is within budget. Each of then runs after C2's lists and before
// the ticket's own fields, while the response is still over budget.
func fitCurrent(out *api.TicketGetOut, budget int, size func() int, then []func()) {
	c := out.Current
	if guardViewFit.Off() {
		size()
		return
	}
	if core.EncodedLen(neverCutOf(out)) > NeverCutBudget {
		overflowCut(out)
	}
	// ticket.get's approval part goes first, whole, counted under
	// omitted's approval: wait.get reads it.
	if c.Approval != nil && size() > budget {
		c.Approval = nil
		c.Omitted["approval"]++
	}
	cutArcParts(out, budget, size)
	count := func(part string, before, after int) {
		if before > after {
			c.Omitted[part] += before - after
		}
	}
	lists := []struct {
		part string
		cut  func() (int, int)
	}{
		{"latest_evidence", func() (int, int) {
			n := len(c.LatestEvidence)
			core.KeepFitting(&c.LatestEvidence, budget, size)
			return n, len(c.LatestEvidence)
		}},
		{"next_transitions", func() (int, int) {
			n := len(out.NextTransitions)
			core.KeepFitting(&out.NextTransitions, budget, size)
			return n, len(out.NextTransitions)
		}},
		{"links", func() (int, int) {
			if c.Links == nil {
				return 0, 0
			}
			n := len(c.Links.Links)
			core.KeepFitting(&c.Links.Links, budget, size)
			return n, len(c.Links.Links)
		}},
		{"items", func() (int, int) {
			if c.Items == nil {
				return 0, 0
			}
			n := len(c.Items.Items)
			core.KeepFitting(&c.Items.Items, budget, size)
			return n, len(c.Items.Items)
		}},
		{"open_questions", func() (int, int) {
			n := len(c.OpenQuestions)
			core.KeepFitting(&c.OpenQuestions, budget, size)
			return n, len(c.OpenQuestions)
		}},
		{"open_findings", func() (int, int) {
			n := len(c.OpenFindings)
			core.KeepFitting(&c.OpenFindings, budget, size)
			return n, len(c.OpenFindings)
		}},
	}
	for _, l := range lists {
		if size() <= budget {
			break
		}
		before, after := l.cut()
		count(l.part, before, after)
	}
	for _, step := range then {
		if size() <= budget {
			break
		}
		step()
	}
	// The ticket's own fields, the largest first, then its labels and
	// assignees.
	if size() > budget && len(out.Ticket.Fields) > 0 {
		names := make([]string, 0, len(out.Ticket.Fields))
		for k := range out.Ticket.Fields {
			names = append(names, k)
		}
		sort.Slice(names, func(i, j int) bool {
			a, b := core.EncodedLen(out.Ticket.Fields[names[i]]), core.EncodedLen(out.Ticket.Fields[names[j]])
			if a != b {
				return a > b
			}
			return names[i] < names[j]
		})
		for _, k := range names {
			if size() <= budget {
				break
			}
			delete(out.Ticket.Fields, k)
			c.Omitted["ticket.fields"]++
			out.Ticket.Truncated = true
		}
	}
	if size() > budget {
		n := len(out.Ticket.Labels) + len(out.Ticket.Assignees)
		out.Ticket.Labels, out.Ticket.Assignees = []string{}, []string{}
		// The assignees' responsible humans name the assignees, so they go
		// with them, counted in the assignees.
		out.AssigneeResponsible = nil
		c.Omitted["ticket.labels_assignees"] += n
		out.Ticket.Truncated = true
	}
	if len(c.Omitted) == 0 {
		c.Omitted = nil
	}
	size()
}

// cutArcParts cuts an arc's parts first, each whole, while size is over
// budget (arcs plan, section 5; R239, R240): the arc block, then the
// rollup, both counted under omitted's one key arc, the parts cut. The
// arc's own read has them. fitCurrent cuts them before C2's order, and
// cutRefs before the refs.
func cutArcParts(out *api.TicketGetOut, budget int, size func() int) {
	if guardViewFit.Off() {
		return
	}
	c := out.Current
	cut := func() {
		if c.Omitted == nil {
			c.Omitted = map[string]int{}
		}
		c.Omitted["arc"]++
	}
	if out.Arc != nil && size() > budget {
		out.Arc = nil
		cut()
	}
	if out.Rollup != nil && size() > budget {
		out.Rollup = nil
		cut()
	}
}

// overflowCut is C1's overflow rule on the never-cut parts: every text
// value is cut on a character boundary so that its encoded length in bytes
// is at most the characters it may have there (its cut in the view, or
// else its write limit), each object cut marked truncated. Nothing is
// reworded or dropped.
func overflowCut(out *api.TicketGetOut) {
	c := out.Current
	cut := func(s *string, n int) bool {
		v, did := cutBytes(*s, n)
		*s = v
		return did
	}
	t := &out.Ticket
	if cut(&t.Title, 200) {
		t.Truncated = true
	}
	s := &c.Summary
	for _, f := range []struct {
		v *string
		n int
	}{{&s.Goal, 300}, {&s.Status, 600}, {&s.NextStep, 300}, {&s.Notes, ViewNotesChars}} {
		if cut(f.v, f.n) {
			s.Truncated = true
		}
	}
	if s.Edited != nil {
		cutActor(&s.Edited.By)
	}
	ev := make([]api.EvidenceRef, len(s.StatusEvidence))
	for i, r := range s.StatusEvidence {
		ev[i] = r
		if cut(&ev[i].URL, ViewEvidenceChars) {
			s.Truncated = true
		}
	}
	s.StatusEvidence = ev
	if h := c.LastHandoff; h != nil {
		cut(&h.StoppedAt, 400)
		next := make([]string, len(h.Next))
		for i, x := range h.Next {
			next[i] = x
			cut(&next[i], 150)
		}
		h.Next = next
		if h.Work != nil {
			w := *h.Work
			cut(&w.Branch, 200)
			cut(&w.Head, 100)
			paths := make([]string, len(w.Paths))
			for i, p := range w.Paths {
				paths[i] = p
				cut(&paths[i], 200)
			}
			w.Paths = paths
			h.Work = &w
		}
		cutActor(&h.By)
	}
	// The decisions block: each question to 160 characters, an answer's
	// option label to 80, its text and comment to 200, and the names.
	if d := c.Decisions; d != nil {
		list := make([]api.DecisionBrief, len(d.Decisions))
		for i, x := range d.Decisions {
			if cut(&x.Question, 160) {
				x.Truncated = true
			}
			cut(&x.Addressee, 45)
			if x.Answer != nil {
				a := *x.Answer
				for _, f := range []struct {
					v *string
					n int
				}{{&a.Label, 80}, {&a.Text, 200}, {&a.Comment, 200}} {
					if cut(f.v, f.n) {
						a.Truncated = true
					}
				}
				cutActor(&a.By)
				x.Answer = &a
			}
			list[i] = x
		}
		dd := *d
		dd.Decisions = list
		c.Decisions = &dd
	}
	// The waits block: each target and reason to 40 characters, a
	// condition to 100 characters in all, and the names.
	if w := c.Waits; w != nil {
		list := make([]api.WaitBrief, len(w.Waits))
		for i, x := range w.Waits {
			if cut(&x.Target, api.WaitTargetCut) {
				x.Truncated = true
			}
			if cut(&x.Reason, api.WaitReasonCut) {
				x.Truncated = true
			}
			if x.Condition != nil {
				cond := *x.Condition
				for _, f := range []*string{&cond.Ref, &cond.Event, &cond.Status} {
					if cut(f, api.WaitConditionCut) {
						x.Truncated = true
					}
				}
				x.Condition = &cond
			}
			cut(&x.OwedBy, NameBytes+len("role:"))
			cut(&x.OwedTo, NameBytes)
			list[i] = x
		}
		ww := *w
		ww.Waits = list
		c.Waits = &ww
	}
}

// cutActor cuts an actor's names by C1's overflow rule.
func cutActor(a *api.Actor) {
	for _, s := range []*string{&a.Handle, &a.Role, &a.HostLabel} {
		*s, _ = cutBytes(*s, NameBytes)
	}
}

// autoAssigned is a ticket's auto_assigned: assign auto's record while
// nobody has cleared it and the assignees still match it (the pick alone
// for a sure pick, none otherwise), within AutoAssignedMax.
func autoAssigned(ctx context.Context, q store.Queryer, ws int64, sp *space, r *row) (*api.AssignedView, error) {
	var to, best, detail sql.NullString
	var raw string
	v := &api.AssignedView{}
	err := q.QueryRowContext(ctx, `SELECT r.to_actor_id, COALESCE(x.handle, ''), r.reason, r.detail, r.ticket_ids, r.n
		FROM ticket_auto_assign r LEFT JOIN actor x ON x.id = r.best_actor_id
		WHERE r.workspace_id = ? AND r.ticket_id = ? AND r.cleared_at IS NULL`, ws, r.ID).Scan(&to, &best, &v.Reason, &detail, &raw, &v.N)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.Best, v.Detail = best.String, detail.String
	switch {
	case to.Valid && (len(r.Assignees) != 1 || r.Assignees[0].ID != to.String):
		return nil, nil
	case !to.Valid && len(r.Assignees) > 0:
		return nil, nil
	case to.Valid:
		v.To, v.Sure = r.Assignees[0].Handle, true
	}
	var ids []string
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		return nil, fmt.Errorf("ticket_auto_assign %s: %w", r.ID, err)
	}
	for _, id := range ids {
		var n int64
		if err := q.QueryRowContext(ctx, "SELECT number FROM ticket WHERE workspace_id = ? AND id = ?", ws, id).Scan(&n); err != nil {
			return nil, err
		}
		v.Tickets = append(v.Tickets, fmt.Sprintf("%s-%d", sp.Key, n))
	}
	fitAutoAssigned(v)
	return v, nil
}

// fitAutoAssigned holds auto_assigned within AutoAssignedMax: its tickets
// go, the least similar first.
func fitAutoAssigned(v *api.AssignedView) {
	for len(v.Tickets) > 0 && core.EncodedLen(v) > api.AutoAssignedMax {
		v.Tickets = v.Tickets[:len(v.Tickets)-1]
	}
}
