package needs

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/ticket"
)

// The scripts the budgets hold in (slice 2c plan, section 5): Latin, a
// three-byte script, quote-heavy text, and a character JSON escapes in six
// bytes.
var scripts = map[string]string{"latin": "a", "three-byte": "語", "quotes": `"`, "escaped": "\u0001"}

func text(unit string, n int) string { return strings.Repeat(unit, n) }

// The write limits a row's parts reach (appendix C1): a workspace key of
// 10, a ticket number of 18 digits, an id of 28, a handle or label of 40.
const (
	limWS     = "ABCDEFGHIJ"
	limTicket = limWS + "-999999999999999999"
	limTime   = 9999999999999
)

func limID(prefix string, i int) string {
	return fmt.Sprintf("%s_01JA6Z3E4M7Q8R2S5T6V7W7K%02d", prefix, i)
}

func limWaits() []string {
	var out []string
	for i := range 5 {
		out = append(out, limID("w", i))
	}
	return out
}

// kindRows are each kind of owed row as its source writes it, every field
// at its write limit, with what waits in words in unit.
func kindRows(unit string) map[string]api.OwedRow {
	role := "role:" + text("r", 40)
	rows := map[string]api.OwedRow{
		"decision": {Section: api.SectionDecide, Kind: "decision", Workspace: limWS, Object: limWS + "-D999999999999999999", Ticket: limTicket,
			Waits: limWaits(), What: text(unit, 300), Cost: "blocks " + limTicket + " and 19 more", OwedBy: role, By: text("b", 40),
			Since: limTime, DueAt: limTime, Overdue: true, Urgency: api.UrgencyUrgent, Looks: 4, DecisionKind: text(unit, 40), Read: "decision.get"},
		"ratification": {Section: api.SectionRatify, Kind: "ratification", Workspace: limWS, Object: limWS + "-D999999999999999999",
			Ticket: limTicket, Waits: limWaits(), What: text(unit, 300), Cost: "blocks " + limTicket + " and 19 more", OwedBy: role,
			By: text("b", 40), Since: limTime, DueAt: limTime, Overdue: true, Urgency: api.UrgencyUrgent, DecisionKind: text(unit, 40),
			Read: "decision.get"},
		"approval": {Section: api.SectionApprove, Kind: "approval", Workspace: limWS, Ticket: limTicket, Waits: []string{limID("w", 0)},
			What: text(unit, 200), By: text("b", 40), OwedBy: core.AudienceArcsApprovers, State: text(unit, 40), Since: limTime,
			Read: "ticket.get"},
		"approval_asked": {Section: api.SectionApprove, Kind: "approval", Workspace: limWS, Ticket: limTicket, Waits: []string{limID("w", 0)},
			What: text(unit, 200), By: text("b", 40), OwedBy: text("o", 40), AskedBy: text("a", 40), For: "person", State: text(unit, 40),
			Since: limTime, Read: "ticket.get"},
		"enrolment_request": {Section: api.SectionApprove, Kind: "enrolment_request", Workspace: limWS, Object: limID("er", 0),
			What: text(unit, 300), Since: limTime, DueAt: limTime, Overdue: true, Read: "enrolment.get"},
		"proposal": {Section: api.SectionApprove, Kind: "proposal", Workspace: limWS, Object: limWS + "-P999999999999999999",
			What: "connection.update: " + text(unit, 300), By: text("b", 40), Since: limTime, DueAt: limTime, Overdue: true,
			Operation: "connection.update", Reason: text(unit, 300), Read: "proposal.get"},
		"question": {Section: api.SectionAnswer, Kind: "question", Workspace: limWS, Ticket: limTicket, Object: limID("e", 0),
			Waits: limWaits(), What: text(unit, 300), Cost: "blocks " + limTicket + " and 19 more", By: text("b", 40), OwedBy: role,
			Since: limTime, Latest: latestAtLimit(unit), Read: "entry.get"},
		"ticket wait": {Section: api.SectionUnblock, Kind: "ticket", Workspace: limWS, Ticket: limTicket, Waits: []string{limID("w", 0)},
			What: text(unit, 300), Cost: "blocks " + limTicket, By: text("b", 40), OwedTo: text("o", 40), Since: limTime, DueAt: limTime,
			Overdue: true, Read: "wait.get"},
		"items": {Section: api.SectionUnblock, Kind: "items", Workspace: limWS, Ticket: limTicket, Count: 50, What: text(unit, 300),
			Title: text(unit, 200), Since: limTime, Read: "item.list"},
		"owed to": {Section: api.SectionUnblock, Kind: "external", Workspace: limWS, Ticket: limTicket, Waits: []string{limID("w", 0)},
			What: text(unit, 300), Cost: "blocks " + limTicket, By: text("b", 40), OwedTo: text("o", 40), OwedBy: role, Since: limTime,
			DueAt: limTime, Overdue: true, Read: "wait.get"},
		"review": {Section: api.SectionReview, Kind: "review", Workspace: limWS, Ticket: limTicket, What: text(unit, 200), State: text(unit, 40),
			By: text("b", 40), OwedBy: role, Cost: "blocks " + limTicket + " and 999999 more", Since: limTime, DueAt: limTime, Overdue: true,
			Read: "ticket.get"},
	}
	// R465, R472: a row names its arc, and a row whose subject is a ticket
	// that ticket's type and state, each at its write limit.
	for k, r := range rows {
		if r.Ticket != "" || r.Kind == "decision" || r.Kind == "ratification" {
			r.Arc = limTicket
		}
		if owedTicketKinds[r.Kind] {
			r.TicketType = text("t", 40)
			if r.State == "" {
				r.State = text("s", 40)
			}
		}
		rows[k] = r
	}
	return rows
}

// arcsAtLimits gives each of out's rows an effort of its own, in a project
// of its own, each brief at its write limits: the most the read's arcs
// list holds (R465).
func arcsAtLimits(out *api.NeedsGetOut, unit string) ticket.ArcIndex {
	x := ticket.ArcIndex{}
	n := 0
	next := func() string {
		n++
		effort, project := fmt.Sprintf("%s-%018d", limWS, 2*n), fmt.Sprintf("%s-%018d", limWS, 2*n+1)
		title, cut := core.CutRunes(text(unit, 200), api.ArcBriefTitleMax)
		x[effort] = api.ArcBrief{Key: effort, Title: title, Parent: project, Steps: 9999, StepsDone: 9999, Truncated: cut}
		x[project] = api.ArcBrief{Key: project, Title: title, Steps: 9999, StepsDone: 9999, Truncated: cut}
		return effort
	}
	if out.Start != nil {
		out.Start.Row.Arc = next()
	}
	for i := range out.Sections {
		s := &out.Sections[i]
		for j := range s.Rows {
			s.Rows[j].Arc = next()
		}
		for j := range s.Asked {
			s.Asked[j].Arc = next()
		}
		for j := range s.Checks {
			s.Checks[j].Arc = next()
		}
	}
	return x
}

// latestAtLimit is a question row's newest entry by the one asked as the
// entry source writes it: its words cut to 80 characters.
func latestAtLimit(unit string) *api.OwedLatest {
	s, _ := core.CutText(text(unit, 200), 80)
	return &api.OwedLatest{Entry: limID("e", 1), Type: "evidence", At: limTime, Text: s}
}

// fullRow is the largest row any source writes: the decision's.
func fullRow(unit string) api.OwedRow { return kindRows(unit)["decision"] }

// checkRows are each source's Check or FYI row, every field at its write
// limit, with what happened in words in unit.
func checkKinds(unit string) map[string]api.CheckRow {
	rows := map[string]api.CheckRow{
		"agent_answer": {ID: "e999999999999999999.999999999999999999", At: limTime, Source: "agent_answer", Workspace: limWS,
			Object: limWS + "-D999999999999999999", Actor: text("a", 40), Option: text("A", 8), Answer: checkAnswerAtLimit(unit),
			What: text(unit, 300), Read: "decision.get", Truncated: true},
		"connection_mismatch": {ID: "s2026-10-27." + limID("a", 0) + ".connection_mismatch", At: limTime, Source: "connection_mismatch",
			Actor: text("a", 40), Code: "connection_mismatch", Count: 99999, What: text(unit, 300)},
		"wait_satisfied": {ID: "e999999999999999999.999999999999999999", At: limTime, Source: "wait_satisfied", Workspace: limWS,
			Ticket: limTicket, Object: limID("w", 0), Target: text(unit, 40), What: text(unit, 200), Read: "wait.get"},
		// R393's step mention, as a person's FYI sends it: the title, the
		// step's words and the line at their write cuts.
		"step_mention": {ID: "e999999999999999999.999999999999999999", At: limTime, Source: api.CheckMention, Workspace: limWS,
			Ticket: limTicket, Object: limID("i", 0), Actor: text("a", 40), EntryType: "step", Read: "item.get", Truncated: true,
			Title: cut(text(unit, 200), 80), Step: cut(text(unit, 200), stepWordsMax), What: cut(text(unit, 300), docMentionText)},
		"grant_used": {ID: "e0.999999999999999999", At: limTime, Source: "grant_used", Workspace: limWS, Object: limID("g", 0),
			Actor: text("a", 40), What: text(unit, 60), Read: "grant.get"},
		"pickup_refused": {ID: "s" + limID("se", 0), At: limTime, Source: "pickup_refused", Object: limID("er", 0), Code: "connection_mismatch",
			Count: 99999, What: text(unit, 100), Read: "enrolment.get"},
		// R226's claim rows: a takeover's reason at its 200 characters.
		"claim_forced": {ID: "e999999999999999999.999999999999999999", At: limTime, Source: api.CheckClaimForced, Workspace: limWS,
			Ticket: limTicket, Actor: text("a", 40), By: text("a", 40), Reason: text(unit, 200), ProgressAt: limTime,
			What: text(unit, 300), Read: "ticket.get"},
		"claim_stranded": {ID: "e999999999999999999.999999999999999999", At: limTime, Source: api.CheckClaimStranded, Workspace: limWS,
			Ticket: limTicket, Actor: text("a", 40), State: text("s", 40), Code: "connection_revoked", What: text(unit, 300), Read: "ticket.get"},
		"claim_stopped": {ID: "k" + limID("c", 0), At: limTime, Source: api.CheckClaimStopped, Workspace: limWS, Ticket: limTicket,
			Actor: text("a", 40), Code: "no_change", What: text(unit, 300), Read: "ticket.get"},
		"stale": {ID: "t999999999999999999.999999999999999999.9999999999999", At: limTime, Source: api.CheckStale, Workspace: limWS,
			Ticket: limTicket, Actor: text("a", 40), State: text("s", 40), What: text(unit, 300), Read: "ticket.get"},
		// R403's group line: 40 tickets of one agent and situation, its id
		// at its longest.
		"behind_group": {ID: "e999999999999999999.999999999999999999", At: limTime, Source: api.CheckBehind, Workspace: limWS,
			Actor: text("a", 40), Code: "items_settled_unmoved", Count: 40, Group: "g999999999999999999.items_settled_unmoved." + limID("a", 0),
			Tickets: slices.Repeat([]string{limTicket}, 40), StaleAt: limTime, What: text(unit, 300)},
	}
	// R465: a row on a ticket names its arc, and one whose subject is a
	// ticket that ticket's type and state, each at its write limit.
	for k, r := range rows {
		if r.Ticket != "" {
			r.Arc = limTicket
		}
		if checkTicketSources[r.Source] && r.Ticket != "" {
			r.TicketType = text("t", 40)
			if r.State == "" {
				r.State = text("s", 40)
			}
		}
		rows[k] = r
	}
	return rows
}

// checkAnswerAtLimit is what a Check row keeps of an option's label at
// its limit, 80 characters, as the decision source cuts it.
func checkAnswerAtLimit(unit string) string {
	s, _ := core.CutText(text(unit, 80), 60)
	return s
}

// TestFitStepWords (R393): an agent's step mention, with its link and a
// long title, is over the row's budget; it leaves out its ticket's title
// before it cuts the step's words.
func TestFitStepWords(t *testing.T) {
	item := "i_01M73YAPJ744NH320RM14FWKJT"
	r := api.CheckRow{ID: "e1.12", At: 1791536400000, Source: api.CheckMention, Workspace: "PA", Ticket: "PA-26", Object: item,
		Title: "Receipts by email: the wording, the sender and the reply-to address for refunds", EntryType: "step", Step: "The receipt reads well", Link: "/t/PA-26#step-" + item, Actor: "lead",
		What: "@pat, the wording is yours. @build-agent, send it once it is approved.", Read: "item.get"}
	if n := core.EncodedLen(&r); n <= RowBudget {
		t.Fatalf("the row is %d bytes; want it over %d, so that it is fitted", n, RowBudget)
	}
	fitCheck(&r)
	if n := core.EncodedLen(&r); n > RowBudget || r.Title != "" || r.Step != "The receipt reads well" || !strings.HasPrefix(r.What, "@pat, the wording is yours. @build-agent") {
		t.Fatalf("the step's mention fitted to %d bytes: title %q, step %q, what %q; want the title out and the step's words whole", n, r.Title, r.Step, r.What)
	}
}

// replyRow is an FYI reply row as a person's page sends it (BAT-214): a
// note on a task in an effort, with the task's type and state.
func replyRow() api.CheckRow {
	return api.CheckRow{ID: "e2.36", At: 1795091301307, Source: api.CheckReply, Workspace: "PA", Ticket: "PA-6",
		Object: "e_01M7SWF0XV979Q9H1A8W2WF9QE", Arc: "PA-1", TicketType: "task", Title: "Apply the discount code before the gift card",
		EntryType: "note", Actor: "impl-1", State: "in-progress",
		What: "The terms page and the shop’s FAQ disagree on which comes off first, so the fix waits on lead.", Read: "entry.get"}
}

// TestFitReplyWhole (BAT-214): an FYI reply row, with its ticket's type,
// state and arc, fits its budget whole: its title and its words uncut.
func TestFitReplyWhole(t *testing.T) {
	r, whole := replyRow(), replyRow()
	fitCheck(&r)
	if r.Truncated || r.Title != whole.Title || r.What != whole.What || r.TicketType == "" || r.State == "" || r.Arc == "" {
		t.Fatalf("the reply row of %d bytes fitted to title %q, what %q, type %q, state %q, arc %q, truncated %v; want it whole",
			core.EncodedLen(&whole), r.Title, r.What, r.TicketType, r.State, r.Arc, r.Truncated)
	}
}

// TestFitTypeFirst (BAT-214): a row over its budget leaves out its
// ticket's type and state, then its arc, each whole, before any of its
// words are cut; its title and a decision's cost go last.
func TestFitTypeFirst(t *testing.T) {
	t.Run("reply", func(t *testing.T) {
		r := replyRow()
		r.Title, r.TicketType, r.Arc = text("a", 80), text("t", 40), limTicket
		whole := r
		if n := core.EncodedLen(&r); n <= RowBudget {
			t.Fatalf("the row is %d bytes; want it over %d, so that it is fitted", n, RowBudget)
		}
		fitCheck(&r)
		if n := core.EncodedLen(&r); n > RowBudget || r.Title != whole.Title || r.What != whole.What || r.TicketType != "" || r.Arc != "" {
			t.Fatalf("the reply row of %d bytes fitted to %d: title %q, what %q, type %q, state %q, arc %q; want the type, state and arc out, the title and what whole",
				core.EncodedLen(&whole), n, r.Title, r.What, r.TicketType, r.State, r.Arc)
		}
	})
	t.Run("decision", func(t *testing.T) {
		r := api.OwedRow{Section: api.SectionDecide, Kind: "decision", Workspace: "PA", Object: "PA-D5", Ticket: "PA-5", Waits: limWaits(),
			What: "Apply the discount code before the gift card, or after it? The terms page and the shop’s FAQ disagree.",
			Cost: "blocks PA-5", OwedBy: "role:" + text("r", 40), By: text("b", 40), Since: limTime, DueAt: limTime, Urgency: api.UrgencyHigh,
			DecisionKind: "process", Arc: limTicket, TicketType: text("t", 40), State: text("s", 40), Read: "decision.get"}
		whole := r
		if n := core.EncodedLen(&r); n <= RowBudget {
			t.Fatalf("the row is %d bytes; want it over %d, so that it is fitted", n, RowBudget)
		}
		fitRow(&r)
		if n := core.EncodedLen(&r); n > RowBudget || r.Cost != whole.Cost || r.TicketType != "" || r.State != "" || r.Arc != "" || r.DecisionKind == "" {
			t.Fatalf("the decision row of %d bytes fitted to %d: cost %q, kind %q, type %q, state %q, arc %q, what %q; want the type, state and arc out, the cost and kind kept",
				core.EncodedLen(&whole), n, r.Cost, r.DecisionKind, r.TicketType, r.State, r.Arc, r.What)
		}
	})
}

// cut is s cut to n bytes, as a source cuts it at write.
func cut(s string, n int) string {
	s, _ = core.CutText(s, n)
	return s
}

// fullCheck is the largest Check row any source writes.
func fullCheck(unit string) api.CheckRow { return checkKinds(unit)["agent_answer"] }

// TestNeedsGoldenSizes (slice 2c plan, sections 5 and 7): at the write
// limits, in each script, an owed row and a Check row fit 420 bytes,
// keeping some of what waits in words; needs.get with every section full,
// You asked full and ten workspaces' heads fits 16 KB; and the counts read
// fits 1 KB. Guard needs_fit.
func TestNeedsGoldenSizes(t *testing.T) {
	for name, unit := range scripts {
		t.Run(name, func(t *testing.T) {
			for kind, r := range kindRows(unit) {
				fitRow(&r)
				if n := core.EncodedLen(&r); n > RowBudget || !r.Truncated || len(r.What) < 20 && name == "latin" {
					t.Fatalf("a %s row at the limits: %d bytes, truncated %v, what %q", kind, n, r.Truncated, r.What)
				}
				// A question's newest entry by the one asked keeps its id,
				// which Mark answered names (replies-needs.html B).
				if kind == "question" && (r.Latest == nil || r.Latest.Entry != limID("e", 1)) {
					t.Fatalf("a question row at the limits lost its newest entry: %+v", r.Latest)
				}
				// The fields the UI draws: in Latin an approval keeps its
				// state whole and an items row some of its title; a
				// decision's kind, never cut in part, is whole or left out.
				if name == "latin" && ((kind == "approval" || kind == "review") && len(r.State) != 40 || kind == "items" && r.Title == "") ||
					r.DecisionKind != "" && r.DecisionKind != text(unit, 40) {
					t.Fatalf("a %s row at the limits cut what the UI draws: %+v", kind, r)
				}
				// The fields the UI reads meaning from (R279, B-B3): an arc's
				// approval row keeps its owing party whole, and a proposal row
				// its operation whole and, in Latin, some of its reason.
				if kind == "approval" && r.OwedBy != core.AudienceArcsApprovers ||
					kind == "approval_asked" && (len(r.OwedBy) != 40 || len(r.AskedBy) != 40) ||
					kind == "proposal" && (r.Operation != "connection.update" || name == "latin" && len(r.Reason) < 20) {
					t.Fatalf("a %s row at the limits cut what the UI reads: owed_by %q, operation %q, reason %q", kind, r.OwedBy, r.Operation, r.Reason)
				}
				t.Logf("a %s row at the limits: %d bytes; kind %d, state %d, title %d and what %d bytes kept", kind, core.EncodedLen(&r),
					len(r.DecisionKind), len(r.State), len(r.Title), len(r.What))
			}
			for kind, c := range checkKinds(unit) {
				fitCheck(&c)
				if n := core.EncodedLen(&c); n > RowBudget || len(c.What) < 20 && name == "latin" || kind == "wait_satisfied" && c.Target == "" && name == "latin" {
					t.Fatalf("a %s row at the limits: %d bytes, target %q, what %q", kind, n, c.Target, c.What)
				}
				// A step's mention keeps some of the step's words, which the UI names the step by (R393).
				if kind == "step_mention" && (c.Step == "" || name == "latin" && len(c.Step) < 12) {
					t.Fatalf("a %s row at the limits cut the step's words: step %q, title %q, what %q", kind, c.Step, c.Title, c.What)
				}
				if kind == "step_mention" {
					t.Logf("a %s row at the limits: %d bytes; title %d, step %d and what %d bytes kept", kind, core.EncodedLen(&c), len(c.Title), len(c.Step), len(c.What))
				}
				// What an answer chose, which the UI draws, keeps its option and some of its label (2c's review round 1, S4).
				if kind == "agent_answer" && (c.Option == "" || name == "latin" && len(c.Answer) < 20) {
					t.Fatalf("a %s row at the limits cut what was chosen: option %q, answer %q", kind, c.Option, c.Answer)
				}
				// A forced takeover keeps who took over from whom and on what, which the UI words its title from, and in Latin some of why.
				if kind == "claim_forced" && (c.By == "" || c.Actor == "" || c.Ticket == "" || name == "latin" && c.Reason == "") {
					t.Fatalf("a %s row at the limits cut what the UI draws: %+v", kind, c)
				}
				// A group's line keeps its id whole, which acknowledges it, and its count.
				if kind == "behind_group" && (len(c.Group) != 70 || c.Count != 40) {
					t.Fatalf("a %s row at the limits cut what the UI acts on: %+v", kind, c)
				}
				if kind == "wait_satisfied" || kind == "agent_answer" || kind == "claim_forced" || kind == "behind_group" {
					t.Logf("a %s row at the limits: %d bytes; target %d, answer %d, reason %d and what %d bytes kept", kind, core.EncodedLen(&c),
						len(c.Target), len(c.Answer), len(c.Reason), len(c.What))
				}
			}
			out := &api.NeedsGetOut{Counts: api.NeedsCounts{Total: 999999, Decide: 999999, Ratify: 999999, Approve: 999999, Answer: 999999,
				Unblock: 999999, Review: 999999, Check: 999999, FYI: 999999, Asked: 999999, Requests: 999999}, Heads: map[string]int64{},
				HeadsMore: 99}
			for i := range api.NeedsWorkspacesMax {
				out.Heads[fmt.Sprintf("ABCDEFGH%02d", i)] = 999999999999999999
			}
			counts := *out
			counts.Heads, counts.HeadsMore, counts.Redactions = nil, 0, 999999999
			counts.Unread = []string{api.SectionReview, api.SectionAsked, api.SectionCheck, api.SectionFYI, api.SectionFinished}
			if n := encodedPage(&counts); n > api.NeedsCountsMax {
				t.Fatalf("the counts read is %d bytes, over %d", n, api.NeedsCountsMax)
			}
			// Answer's You asked: five questions at the limits, each at its own 640 bytes (R250, R270).
			atLimits(out, unit, api.NeedsRows)
			out.AnswerWith = api.AnswerWith("object")
			// Start here (R464): a row that holds up work, with the
			// ticket it blocks and the agent waiting at their limits.
			out.Start = &api.NeedsStart{Why: startHolds, Holds: limTicket, Waiting: text("w", 40), Row: fitted([]api.OwedRow{fullRow(unit)})[0]}
			arcs := arcsAtLimits(out, unit)
			listArcs(out, arcs)
			before := encodedPage(out)
			fitNeeds(out, arcs)
			n := encodedPage(out)
			if n > api.NeedsMax {
				t.Fatalf("needs.get at the limits is %d bytes, over %d", n, api.NeedsMax)
			}
			kept, asked := 0, 0
			for _, s := range out.Sections {
				kept += len(s.Rows) + len(s.Checks)
				asked += len(s.Asked)
			}
			// Each row kept, and Start here's, keeps its arc and its arc's
			// project in the list.
			if len(out.Arcs) != 2*(kept+asked+1) || out.Start == nil {
				t.Fatalf("needs.get at the limits lists %d arcs for %d rows and Start here; want two a row", len(out.Arcs), kept+asked)
			}
			t.Logf("needs.get at the limits: %d bytes before the fit, %d after, %d rows and %d of You asked's 10 kept, %d arcs, the first's title %d bytes",
				before, n, kept, asked, len(out.Arcs), len(out.Arcs[0].Title))
		})
	}
}

// atLimits gives out every section at its write limits: five rows in each
// action section and Check, ten in FYI, and You asked's five decisions
// under Decide and five questions under Answer, the first answered of them
// answered and the rest open.
func atLimits(out *api.NeedsGetOut, unit string, answered int) {
	rows := func(n int) []api.OwedRow {
		var out []api.OwedRow
		for range n {
			out = append(out, fullRow(unit))
		}
		return fitted(out)
	}
	checks := func(n int) []api.CheckRow {
		var out []api.CheckRow
		for range n {
			out = append(out, fullCheck(unit))
		}
		return fittedChecks(out)
	}
	for _, s := range actionSections {
		sec := api.NeedsSection{Section: s, Count: 999999, Rows: rows(api.NeedsRows), More: 999994}
		if s == api.SectionDecide {
			sec.Asked = rows(api.NeedsRows)
		}
		if s == api.SectionAnswer {
			for i := range api.NeedsRows {
				r := askedAtLimit(unit)
				if i >= answered {
					r.State, r.Answer = api.EntryOpen, nil
				}
				sec.Asked = append(sec.Asked, r)
			}
			sec.Asked = fittedAsked(sec.Asked)
		}
		out.Sections = append(out.Sections, sec)
	}
	out.Sections = append(out.Sections,
		api.NeedsSection{Section: api.SectionCheck, Count: 999999, Checks: checks(api.NeedsRows), Elsewhere: 99999, More: 999994},
		api.NeedsSection{Section: api.SectionFYI, Count: 999999, Checks: checks(api.NeedsFYIRows), More: 999989})
}

// fitTally is what needs.get shows: FYI's rows, You asked's uncounted and
// answered rows, and the rows that count in Check and the action sections.
type fitTally struct{ fyi, uncounted, answered, counted int }

func tallyFit(out *api.NeedsGetOut) fitTally {
	var n fitTally
	for _, s := range out.Sections {
		if s.Section == api.SectionFYI {
			n.fyi += len(s.Checks)
		} else {
			n.counted += len(s.Rows) + len(s.Checks)
		}
		for _, r := range s.Asked {
			if r.Kind == "question" && r.State == api.EntryAnswered {
				n.answered++
			} else {
				n.uncounted++
			}
		}
	}
	return n
}

// TestNeedsFitOrder: when needs.get passes its 16 KB, the fit cuts rows
// that count last. FYI goes first, down to one row; then You asked's
// uncounted rows, its decisions and open questions; only then Check's, the
// action sections' and You asked's answered questions, which count until
// the asker acts and keep one row like Answer's. In each script, with You
// asked's five questions answered, some answered or none: at the limits,
// where FYI and one or two decisions go; with fewer rows, where FYI alone
// goes; and with ten rows in each action section, more than needs.get
// shows, where rows that count go too. Guard fit_counted.
func TestNeedsFitOrder(t *testing.T) {
	for name, unit := range scripts {
		for _, answered := range []int{api.NeedsRows, 2, 0} {
			for _, shape := range []string{"limits", "fewer", "more"} {
				t.Run(fmt.Sprintf("%s/%d answered/%s", name, answered, shape), func(t *testing.T) {
					out := &api.NeedsGetOut{}
					atLimits(out, unit, answered)
					for i := range out.Sections {
						s := &out.Sections[i]
						switch {
						case shape == "fewer" && (s.Section == api.SectionRatify || s.Section == api.SectionApprove || s.Section == api.SectionUnblock ||
							s.Section == api.SectionReview):
							// Review (R226) is a seventh action section at its
							// limits; at 420 bytes a row, four sections of one
							// row leave FYI alone to go.
							s.Rows = s.Rows[:1]
						case shape == "more" && len(s.Rows) > 0:
							s.Rows = append(s.Rows, s.Rows...)
						}
					}
					was, size := tallyFit(out), encodedPage(out)
					sec := func(name string) api.NeedsSection {
						for _, s := range out.Sections {
							if s.Section == name {
								return s
							}
						}
						t.Fatalf("the page has no section %s", name)
						return api.NeedsSection{}
					}
					reviewMore := sec(api.SectionReview).More
					fitNeeds(out, nil)
					got := tallyFit(out)
					// R293: Review's rows are cut after Check's, down to its one.
					if n := len(sec(api.SectionCheck).Checks); sec(api.SectionReview).More > reviewMore && n > 1 {
						t.Fatalf("the fit cut Review's rows with Check's %d rows still shown", n)
					}
					if n := encodedPage(out); n > api.NeedsMax {
						t.Fatalf("needs.get is %d bytes after the fit, over %d", n, api.NeedsMax)
					}
					if got.uncounted < was.uncounted && got.fyi > 1 {
						t.Fatalf("the fit cut You asked's uncounted rows with FYI's %d rows still shown: %+v, was %+v", got.fyi, got, was)
					}
					if (got.answered < was.answered || got.counted < was.counted) && (got.fyi > 1 || got.uncounted > 0) {
						t.Fatalf("the fit cut a row that counts before FYI's and You asked's uncounted rows: %+v, was %+v", got, was)
					}
					if was.answered > 0 && got.answered == 0 {
						t.Fatalf("the fit cut every answered question: %+v, was %+v", got, was)
					}
					if shape == "fewer" && (got.fyi == was.fyi || got.fyi < 2 || got.uncounted != was.uncounted) ||
						shape == "more" && got.counted == was.counted {
						t.Fatalf("with %s rows the fit showed %+v of %+v", shape, got, was)
					}
					t.Logf("%d bytes before the fit, %d after; shown %+v of %+v", size, encodedPage(out), got, was)
				})
			}
		}
	}
}

// askedAtLimit is a You asked question row as entry.Asked writes it, every
// field at its write limit: answered, on a question ticket, naming its
// answer's entry, its answer's words cut to 160 bytes.
func askedAtLimit(unit string) api.OwedRow {
	r := kindRows(unit)["question"]
	r.Latest, r.State, r.QuestionTicket = nil, api.EntryAnswered, true
	a, _ := core.CutText(text(unit, 400), api.AskedAnswerMax)
	r.Answer = &api.OwedAnswer{By: text("b", 40), At: limTime, Entry: limID("e", 1), Text: a}
	return r
}

// TestAskedRowFit (R250): at the write limits, in each script, a You asked
// question row fits its own 640 bytes without by, which is the caller; the
// question keeps up to 120 bytes of its words and the answer up to 160, so
// the web shows the row without reading more; whom it asked, the state, the
// question ticket, who answered when, and the answer's entry its link opens
// (R270) stay whole. Guard asked_fit.
func TestAskedRowFit(t *testing.T) {
	for name, unit := range scripts {
		t.Run(name, func(t *testing.T) {
			r := askedAtLimit(unit)
			fitAsked(&r)
			n := core.EncodedLen(&r)
			if n > api.AskedRowMax || r.By != "" || r.Waits != nil || r.Cost != "" || !r.Truncated {
				t.Fatalf("a You asked row at the limits: %d bytes, by %q, waits %v, cost %q, truncated %v", n, r.By, r.Waits, r.Cost, r.Truncated)
			}
			if r.State != api.EntryAnswered || !r.QuestionTicket || !strings.HasPrefix(r.OwedBy, "role:rrrr") || r.Answer == nil ||
				!strings.HasPrefix(r.Answer.By, "bbbb") || r.Answer.At != limTime || r.Answer.Entry != limID("e", 1) || r.Object != limID("e", 0) || r.Ticket != limTicket {
				t.Fatalf("a You asked row at the limits cut what the UI draws or Accept sends: %+v %+v", r, r.Answer)
			}
			// The answer keeps its 160 bytes; the question what room is left, some of it.
			q, a := core.EncodedLen(r.What)-2, core.EncodedLen(r.Answer.Text)-2
			if q > api.AskedQuestionMax || a > api.AskedAnswerMax || q < 40 || a < api.AskedAnswerMax-8 {
				t.Fatalf("a You asked row at the limits keeps %d bytes of the question and %d of the answer", q, a)
			}
			t.Logf("a You asked row at the limits: %d bytes; question %d, answer %d bytes; to %q, answered by %q", n, q, a, r.OwedBy, r.Answer.By)
			// A row of everyday sizes keeps both whole at their caps, and its names.
			r = askedAtLimit(unit)
			r.Waits, r.Cost, r.OwedBy, r.By, r.Ticket, r.Workspace, r.Answer.By, r.Arc = nil, "", "impl-2", "lead", "PA-62", "PA", "impl-2", "PA-61"
			fitAsked(&r)
			if q, a := core.EncodedLen(r.What)-2, core.EncodedLen(r.Answer.Text)-2; q < api.AskedQuestionMax-8 || a < api.AskedAnswerMax-8 ||
				r.OwedBy != "impl-2" || r.Answer.By != "impl-2" || r.By != "" {
				t.Fatalf("an everyday You asked row keeps %d bytes of the question and %d of the answer: %+v", q, a, r)
			}
		})
	}
}

// TestLostRowFits (BAT-239): a lost ticket's Check row at the longest key
// and state names is cut to its budget, and its command never is.
func TestLostRowFits(t *testing.T) {
	l := api.LostTicket{Ticket: "ABCDEFGHIJ-999999", State: strings.Repeat("s", 40), Since: 1798761540000, ReturnedAt: 1798761540000,
		MoveTo: strings.Repeat("m", 40), Version: 1234}
	move := l.Take() + ", " + api.GiveUp
	r := api.CheckRow{ID: "kc_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", At: l.Since, Source: api.NewsClaimLost, Workspace: "ABCDEFGHIJ", Ticket: l.Ticket, State: l.State,
		Code: l.Code(), What: l.Words(), Move: move, Read: "ticket.get", New: true}
	fitCheck(&r)
	if n := core.EncodedLen(&r); n > RowBudget || r.Move != move || !strings.HasPrefix(r.What, "you lost it: back in ") {
		t.Errorf("%d bytes of %d: %+v", n, RowBudget, r)
	}
}
