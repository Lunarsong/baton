package workflow

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"baton/internal/problem"
)

// The mover kinds the evaluator distinguishes (Mover.Kind): the same words as
// an actor's kind. The system actor (first-start seeding) is neither.
const (
	KindHuman = "human"
	KindAgent = "agent"
)

// Ticket is what the evaluator needs of a ticket.
type Ticket struct {
	Key    string
	State  string
	Type   string
	Fields map[string]any
	// Summary holds the ticket's summary fields by name, for required
	// "summary.*" fields: goal, status, next_step and notes as their text,
	// status_confidence as its tag, status_evidence non-empty when the
	// status has evidence (slice 2a plan, section 4).
	Summary map[string]string
}

// Move is a requested transition.
type Move struct {
	To     string
	Fields map[string]any
	Reason string
	// ConfirmOpenWaits is a human's recorded confirmation to move past
	// open waits.
	ConfirmOpenWaits bool
	// ConfirmWIP is a human's recorded confirmation to move into a column
	// at its WIP limit (design 4.2).
	ConfirmWIP bool
	// ConfirmReview is a human's recorded confirmation to move along an
	// edge that requires review_by_other with no qualifying review: the
	// ticket is then self-reviewed (slice 3 plan, ruling 5).
	ConfirmReview bool
	// Summary holds the summary fields the move's own summary edit
	// changes, by name, laid over the ticket's for required "summary.*"
	// fields.
	Summary map[string]string
}

// Mover is who asks for the move.
type Mover struct {
	Handle string
	// Kind is "human" or "agent".
	Kind string
	// Web is true for a human's web session, the only credential that
	// passes a human-only guard.
	Web bool
	// Roles are the labels the mover acts with: all of a human's labels in
	// the workspace, or an agent session's acting role.
	Roles []string
	// Passes are the guards a coordinator may confirm past, by power key
	// (pass_waits, pass_wip, pass_review), as a human in a web session
	// does; the move records each pass as a person's (BAT-D41).
	Passes []string
}

// passes says the mover confirms past the guard power opens: a human in a
// web session, or a coordinator with the power on.
func (m Mover) passes(power string) bool {
	return (m.Web && m.Kind == KindHuman) || slices.Contains(m.Passes, power)
}

// Facts is what the tables hold beyond the ticket: the ticket package fills
// them from its entries and summary (slice 2a) and from the tickets in each
// state; waits, items and claims arrive in later slices. Tests use made-up
// facts.
type Facts struct {
	OpenWaits []Wait
	// OpenFindings counts open findings by severity.
	OpenFindings map[string]int
	// OpenItems counts open items; UnverifiedItems the done items without
	// evidence, or assumed, which no_open.items "unverified" counts too
	// (F2).
	OpenItems       int
	UnverifiedItems int
	// AskedItems counts, of an approved ticket not closed yet
	// (StaysApproved), the open items added, asked for or worked on as it was
	// approved or since: what its approver still wants. They stop its move to
	// done whatever the edge's no_open says (BAT-187).
	AskedItems    int
	OpenQuestions int
	// HoldsClaim is whether the mover's session holds the ticket's live
	// claim.
	HoldsClaim bool
	// EditsSummary and WritesHandoff describe the call itself: EditsSummary
	// is a summary edit that changes something, since an edit of nothing
	// records nothing (slice 2a plan, section 11).
	EditsSummary  bool
	WritesHandoff bool
	// SummaryEdited is whether the summary was edited since the ticket
	// entered its state, which requires_summary_edit accepts as well as an
	// edit in the call (slice 2a plan, ruling 2).
	SummaryEdited bool
	// HandoffSince is whether a current hand-off entry is newer than the
	// ticket's entry into its state, which requires_handoff needs (slice
	// 2a plan, ruling 3).
	HandoffSince bool
	// UnsettledItems counts the mover's own open items on the ticket not
	// touched since the later of its entry into its state and its newest
	// substantive change before this command, which settle_items refuses
	// (slice 2d, F3).
	UnsettledItems int
	// ReviewedByOther is whether a qualifying review verdict exists: a
	// READY review entry since the ticket entered its state, by an actor
	// that held no claim on it since it last entered an active state.
	ReviewedByOther bool
	// ReviewedBySession is the same by a session that held no claim
	// then, which review_by_other "session" counts (R305).
	ReviewedBySession bool
	// InState counts the workspace's tickets in each state, for a column's
	// WIP limit, which counts tickets moving in (design 4.2; ruling R34).
	InState map[string]int
}

// Wait is one open wait on the ticket.
type Wait struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	// OwedBy names the role and actors that owe the next step.
	OwedBy any   `json:"owed_by,omitempty"`
	Since  int64 `json:"since"`
}

// Target is one move allowed from a state, as a transition_not_allowed
// refusal and next_transitions list it.
// Roles are the edge's allowed_roles: the mover needs one of them, as
// stage 7 checks, so an agent is not told a target needs nothing and then
// refused with role_not_held.
type Target struct {
	To        string   `json:"to"`
	Label     string   `json:"label,omitempty"`
	HumanOnly bool     `json:"human_only,omitempty"`
	Roles     []string `json:"roles,omitempty"`
	// Needs is what the move needs before it goes through for the caller:
	// empty means it does (BAT-109).
	Needs []string `json:"needs" doc:"What the move needs for the caller; empty means it goes through: fields.<name> (a required field), a summary section's name, summary (a summary edit), handoff, items (your open items settled), reason, claim (your session's live claim) or review (a READY review by someone else, or by another session where the move allows it)"`
	// NeedsOneOf are the target's required_one_of sets, as "fields.x",
	// when the ticket fills none of them: the move needs every field of
	// one set (R208).
	NeedsOneOf [][]string `json:"needs_one_of,omitempty" doc:"When the ticket fills none of the target's required_one_of sets, the sets as fields.<name>: the move needs every field of one"`
	Pending    []string   `json:"pending,omitempty"`
}

// Result is the evaluator's verdict on a move.
type Result struct {
	// Edge is the transition the move follows, nil when there is none.
	Edge *Transition
	// HumanOnly and AllowedRoles are the edge's authority guards, checked
	// at stage 7 before the version.
	HumanOnly    bool
	AllowedRoles []string
	// Code is the first violation's code ("" when the move may proceed),
	// in the order transition_not_allowed, required_fields_missing,
	// blocked; Violations lists every broken rule of stage 10.
	Code       string
	Violations []problem.Violation
	// Blocked lists the open waits that stop the move.
	Blocked []Wait
	// Pending lists the guards that passed only because the data they need
	// arrives in a later slice, the pending ledger, which is empty; the
	// transition's event records it as [].
	Pending []string
	// Allowed lists the moves allowed from the ticket's state.
	Allowed []Target

	// Key, From and To name the move: the ticket's key, its state and the
	// state asked for.
	Key, From, To string
	// HumanRule says what is human-only about the edge, as stage 7's 403
	// words it ("Moving PA-7 to wont-fix"); "" when the edge is not.
	HumanRule string
	// Missing lists what the move must also send, as its body names it:
	// "fields.head_revision", "reason".
	Missing []string
	// OneOf are the target's required_one_of sets when the move fills none
	// of them (R208); their missing fields are violations naming the sets.
	OneOf [][]string
	// Confirmed lists the open waits a human in a web session confirmed
	// past; the transition's event records them.
	Confirmed []Wait
	// Open counts what a no_open guard found still open:
	// "findings.<severity>", "items" and "questions".
	Open map[string]int
	// WIP is the column limit the move would break: the target's limit and
	// how many tickets are in it now (ruling R34); nil when none.
	WIP *ColumnWIP
	// ConfirmedWIP is the column limit a human in a web session confirmed
	// past (design 4.2); the transition's event records it.
	ConfirmedWIP *ColumnWIP
	// SelfReviewed is a human in a web session confirming past
	// review_by_other; the transition's event records it, and the ticket
	// is badged self-reviewed.
	SelfReviewed bool
}

// ColumnWIP is a column's WIP limit a move into it would break.
type ColumnWIP struct {
	State string `json:"state"`
	Limit int    `json:"limit"`
	Count int    `json:"count"`
}

// OK reports whether the move may proceed.
func (r Result) OK() bool { return r.Code == "" }

// The pending ledger's names (slice 3 plan, section 4): the guards that
// passed, and were recorded in pending_guards, while the data they need
// was not yet judged. Every one is real now: the claim, the lease, the
// review by another actor, the WIP limits that count claims (judged at
// claim.take), the summary, summary-edit and hand-off guards, a column's
// WIP limit, no_open items and no_open_waits of every kind, and the
// approval wait of a state that awaits a human. The names stay, since
// earlier events record them. TestPendingGuardsSlice3 pins PendingGuards.
const (
	PendingRequiresClaim = "requires_claim"
	PendingReviewByOther = "review_by_other"
	PendingWIP           = "wip"
	// PendingLease is recorded on summary.updated when an agent edits an
	// active ticket's summary: the lease that guards it arrives in slice 3
	// (slice 2a plan, ruling 1).
	PendingLease = "lease"
)

// PendingGuards lists the pending ledger: empty, so a move and a summary
// edit record pending_guards as [].
var PendingGuards = []string{}

// SummaryPrefix starts a required field that names a summary field
// ("summary.goal") rather than a ticket field.
const SummaryPrefix = "summary."

// IsSummaryField reports whether a required field names a summary field.
func IsSummaryField(name string) bool { return strings.HasPrefix(name, SummaryPrefix) }

// SummaryRequired reports whether a state's required summary fields are
// checked (guard summary_required), for a create into an initial state
// that requires one.
func SummaryRequired() bool { return !guardSummaryRequired.Off() }

// SummaryFilled reports whether a summary field, as Ticket.Summary holds it,
// is filled: not Blank.
func SummaryFilled(summary map[string]string, name string) bool {
	return !Blank(summary[strings.TrimPrefix(name, SummaryPrefix)])
}

// SummaryType describes a summary field as a refusal names its type.
func SummaryType(name string) string {
	switch strings.TrimPrefix(name, SummaryPrefix) {
	case "goal", "next_step":
		return "markdown: at most 300 characters"
	case "status":
		return "markdown: at most 600 characters"
	case "status_confidence":
		return "confidence: verified, inferred or assumed"
	case "status_evidence":
		return "evidence: web addresses or entries"
	}
	return "markdown: at most 2,000 characters"
}

// Evaluate judges a move (plan section 5; slice 2a plan, section 4). It
// finds the edge, reports the edge's authority guards for stage 7
// (HumanOnly, AllowedRoles), and reports every rule of stage 10 the move
// breaks at once: the target state's required ticket and summary fields, a
// reason the edge requires, an agent's summary edit or hand-off, open waits
// (which a human in a web session may confirm past, on the record), open
// findings, items and questions, and a full column. Guards whose data
// arrives in a later slice pass and are listed in Pending. A move along no
// edge is reported alone, with the moves allowed from the ticket's state.
//
// Evaluate is pure: the ticket package fills Facts from its tables (the
// entries, the summary, the tickets in each state); waits and items have
// no rows until 2c, so no_open_waits and no_open items are vacuous there;
// the unit tests use made-up facts.
func Evaluate(cfg Config, t Ticket, m Move, who Mover, f Facts) Result {
	r := Result{Key: t.Key, From: t.State, To: m.To, Allowed: Next(cfg, t, who, f), Pending: []string{}}
	edge := cfg.Edge(t.State, m.To)
	if edge == nil && guardEdgeExists.Off() {
		if _, ok := cfg.StateByName(m.To); ok {
			edge = &Transition{From: []string{t.State}, To: m.To}
		}
	}
	if edge == nil {
		r.Code = problem.CodeTransitionNotAllowed
		r.Violations = []problem.Violation{{Code: problem.CodeTransitionNotAllowed, Field: "to", Detail: notAllowedDetail(cfg, t, m)}}
		return r
	}
	r.Edge = edge
	target, _ := cfg.StateByName(edge.To)

	// Stage 7's guards: ticket checks them, with who_can, before the
	// version.
	if edge.Guards.HumanOnly {
		r.HumanOnly = true
		r.HumanRule = "Moving " + t.Key + " to " + edge.To
	}
	if len(edge.Guards.AllowedRoles) > 0 {
		r.AllowedRoles = append([]string(nil), edge.Guards.AllowedRoles...)
	}

	// Stage 10: every broken rule, at once.
	if !guardRequiredFields.Off() {
		fields := overlay(t.Fields, m.Fields)
		for _, name := range target.RequiredFields {
			if IsSummaryField(name) || Filled(fields[name]) {
				continue
			}
			r.Missing = append(r.Missing, "fields."+name)
			r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeRequiredFieldsMissing,
				Field: "fields." + name, Type: TypeText(cfg.Fields[name])})
		}
	}
	// Required field sets (R208): when the ticket, with the move's fields
	// laid over it, fills none of the target's sets, each field missing
	// from them is a violation whose detail names the sets and whose one_of
	// holds each set's missing fields.
	if len(target.RequiredOneOf) > 0 && !guardRequiredOneOf.Off() {
		fields := overlay(t.Fields, m.Fields)
		filled := func(name string) bool { return Filled(fields[name]) }
		if !OneOfMet(target.RequiredOneOf, filled) {
			r.OneOf = target.RequiredOneOf
			detail := edge.To + " needs " + OneOfText(target.RequiredOneOf)
			sets := OneOfMissing(target.RequiredOneOf, filled)
			for _, set := range target.RequiredOneOf {
				for _, name := range set {
					if filled(name) || contains(r.Missing, "fields."+name) {
						continue
					}
					r.Missing = append(r.Missing, "fields."+name)
					r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeRequiredFieldsMissing,
						Field: "fields." + name, Type: TypeText(cfg.Fields[name]), Detail: detail, OneOf: sets})
				}
			}
		}
	}
	// Required summary fields, real for every mover (slice 2a plan,
	// section 4): the ticket's summary with the move's own edit laid over
	// it.
	if !guardSummaryRequired.Off() {
		sum := overlayText(t.Summary, m.Summary)
		for _, name := range target.RequiredFields {
			if !IsSummaryField(name) || SummaryFilled(sum, name) {
				continue
			}
			r.Missing = append(r.Missing, name)
			r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeRequiredFieldsMissing,
				Field: name, Type: SummaryType(name)})
		}
	}
	if edge.Guards.RequiresReason && !guardRequiresReason.Off() && Blank(m.Reason) {
		r.Missing = append(r.Missing, "reason")
		r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeRequiredFieldsMissing,
			Field: "reason", Type: ReasonType})
	}
	// requires_summary_edit and requires_handoff bind agents only (design
	// 4.1, 7; rulings 2 and 3): an edit in the call or since the ticket
	// entered its state; a current hand-off newer than that.
	agent := who.Kind == KindAgent
	// The details name states by their labels (BAT-128).
	fromL, toL := cfg.StateLabel(t.State), cfg.StateLabel(edge.To)
	if edge.Guards.RequiresSummaryEdit && agent && !f.EditsSummary && !f.SummaryEdited && !guardRequiresSummaryEdit.Off() {
		r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeSummaryEditRequired, Field: "summary",
			Detail: fmt.Sprintf("Leaving %s for %s needs a summary edit since %s entered %s; send one with the move.", fromL, toL, t.Key, fromL)})
	}
	if edge.Guards.RequiresHandoff && agent && !f.WritesHandoff && !f.HandoffSince && !guardRequiresHandoff.Off() {
		r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeHandoffRequired, Field: "handoff",
			Detail: fmt.Sprintf("Leaving %s for %s needs a hand-off written since %s entered %s.", fromL, toL, t.Key, fromL)})
	}
	// requires_claim and the lease (I15; slice 3 plan, section 2): an agent
	// moving along an edge that requires the claim, or into or out of an
	// active state, holds its session's live claim. Stage 8 has already
	// refused another session's claim and the caller's own ended one.
	if agent && !f.HoldsClaim && !guardRequiresClaim.Off() {
		from, _ := cfg.StateByName(t.State)
		if edge.Guards.RequiresClaim || from.Category == CategoryActive || target.Category == CategoryActive {
			r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeClaimRequired, Field: "claim",
				Detail: fmt.Sprintf("Moving %s to %s needs your session's claim on it.", t.Key, toL)})
		}
	}
	if edge.Guards.SettleItems && agent && f.UnsettledItems > 0 && !guardSettleItems.Off() {
		r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeItemsUnsettled, Field: "items",
			Detail: fmt.Sprintf("Leaving %s for %s needs your %s settled first.", fromL, toL,
				count(f.UnsettledItems, "open item", "open items"))})
	}
	if waits := blockingWaits(cfg, t, edge, f); len(waits) > 0 && !guardNoOpenWaits.Off() {
		if m.ConfirmOpenWaits && who.passes(PowerPassWaits) {
			r.Confirmed = waits
		} else {
			r.Blocked = waits
			r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeBlocked, Field: "waits",
				Detail: fmt.Sprintf("%s has %s that %s the move to %s.", t.Key, count(len(waits), "open wait", "open waits"),
					plural(len(waits), "stops", "stop"), toL)})
		}
	}
	if open := openThings(edge, f, target.Category == CategoryDone); len(open) > 0 {
		r.Open = open
		r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeBlocked, Field: "no_open",
			Detail: fmt.Sprintf("%s has %s that %s the move to %s.", t.Key, describeOpen(open),
				plural(total(open), "stops", "stop"), toL)})
	}
	// review_by_other binds every mover (slice 3 plan, ruling 5): a READY
	// review by an actor that held no claim since the ticket last entered
	// an active state, unless a human in a web session confirms past it,
	// on the record.
	if kind := edge.Guards.ReviewKind(); kind != "" && !f.Reviewed(kind) && !guardReviewByOther.Off() {
		if m.ConfirmReview && who.passes(PowerPassReview) {
			r.SelfReviewed = true
		} else {
			by := "someone who has not held " + t.Key
			if kind == ReviewBySession {
				by = "a session that has not held " + t.Key
			}
			r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeReviewRequired, Field: "review",
				Detail: fmt.Sprintf("Moving %s to %s needs a READY review from %s since its work began.", t.Key, toL, by)})
		}
	}
	// A column's WIP limit counts tickets moving in (design 4.2; ruling
	// R34): a move into a full column is refused, unless a human in a web
	// session confirms past it, on the record.
	if lim := cfg.Columns[edge.To].WIP; lim > 0 && edge.To != t.State && f.InState[edge.To] >= lim && !guardColumnWIP.Off() {
		wip := &ColumnWIP{State: edge.To, Limit: lim, Count: f.InState[edge.To]}
		if m.ConfirmWIP && who.passes(PowerPassWIP) {
			r.ConfirmedWIP = wip
		} else {
			r.WIP = wip
			r.Violations = append(r.Violations, problem.Violation{Code: problem.CodeWIPLimitReached, Field: "wip",
				Detail: fmt.Sprintf("%s holds %s, its WIP limit; %s cannot move in.", toL, count(f.InState[edge.To], "ticket", "tickets"), t.Key)})
		}
	}
	r.Pending = slices.Clone(PendingGuards)
	r.Code = firstCode(r.Violations)
	return r
}

// Next lists the moves allowed from the ticket's state, in config order:
// each target, whether it is human-only, what the move must send (the
// target's required ticket and summary fields the ticket has not filled; a
// summary edit or a hand-off an agent still owes, as "summary" and
// "handoff"; and a reason where the edge requires one) and which of its
// guards would pass as pending for this mover. ticket.get shows it as
// next_transitions.
func Next(cfg Config, t Ticket, who Mover, f Facts) []Target {
	out := []Target{}
	seen := map[string]bool{}
	for i := range cfg.Workflow.Transitions {
		e := &cfg.Workflow.Transitions[i]
		if seen[e.To] || !contains(e.From, t.State) {
			continue
		}
		seen[e.To] = true
		target, _ := cfg.StateByName(e.To)
		tg := Target{To: e.To, Label: e.Label, HumanOnly: e.Guards.HumanOnly, Roles: e.Guards.AllowedRoles, Needs: []string{}}
		if guardTargetRoles.Off() {
			tg.Roles = nil
		}
		if !guardRequiredFields.Off() {
			for _, name := range target.RequiredFields {
				if !IsSummaryField(name) && !Filled(t.Fields[name]) {
					tg.Needs = append(tg.Needs, "fields."+name)
				}
			}
		}
		filled := func(name string) bool { return Filled(t.Fields[name]) }
		if len(target.RequiredOneOf) > 0 && !guardRequiredOneOf.Off() && !OneOfMet(target.RequiredOneOf, filled) {
			tg.NeedsOneOf = OneOfMissing(target.RequiredOneOf, filled)
		}
		if !guardSummaryRequired.Off() {
			for _, name := range target.RequiredFields {
				if IsSummaryField(name) && !SummaryFilled(t.Summary, name) {
					tg.Needs = append(tg.Needs, name)
				}
			}
		}
		agent := who.Kind == KindAgent
		// The claim, as Evaluate's requires_claim refuses without it
		// (BAT-109): an agent's session holds the live claim to move along
		// an edge that requires it, or into or out of an active state.
		if agent && !f.HoldsClaim && !guardRequiresClaim.Off() {
			from, _ := cfg.StateByName(t.State)
			if e.Guards.RequiresClaim || from.Category == CategoryActive || target.Category == CategoryActive {
				tg.Needs = append(tg.Needs, "claim")
			}
		}
		if e.Guards.RequiresSummaryEdit && agent && !f.SummaryEdited && !guardRequiresSummaryEdit.Off() {
			tg.Needs = append(tg.Needs, "summary")
		}
		if e.Guards.RequiresHandoff && agent && !f.HandoffSince && !guardRequiresHandoff.Off() {
			tg.Needs = append(tg.Needs, "handoff")
		}
		if e.Guards.SettleItems && agent && f.UnsettledItems > 0 && !guardSettleItems.Off() {
			tg.Needs = append(tg.Needs, "items")
		}
		if e.Guards.RequiresReason && !guardRequiresReason.Off() {
			tg.Needs = append(tg.Needs, "reason")
		}
		if kind := e.Guards.ReviewKind(); kind != "" && !f.Reviewed(kind) && !guardReviewByOther.Off() {
			tg.Needs = append(tg.Needs, "review")
		}
		out = append(out, tg)
	}
	return out
}

// Reviewed reports whether a review of the kind review_by_other counts
// exists: by another session for ReviewBySession, by another actor else.
func (f Facts) Reviewed(kind string) bool {
	if kind == ReviewBySession {
		return f.ReviewedBySession
	}
	return f.ReviewedByOther
}

// Edge returns the transition that allows a move from one state to
// another, or nil. The first such edge in config order wins; validation
// refuses a config that defines a move twice.
func (c *Config) Edge(from, to string) *Transition {
	for i := range c.Workflow.Transitions {
		e := &c.Workflow.Transitions[i]
		if e.To == to && contains(e.From, from) {
			return e
		}
	}
	return nil
}

// IsOpen reports whether a state is open: its category is neither done nor
// closed. An unknown state is not open.
func (c *Config) IsOpen(state string) bool {
	s, ok := c.StateByName(state)
	return ok && s.Category != CategoryDone && s.Category != CategoryClosed
}

// blockingWaits returns the open waits of the kinds the edge's
// no_open_waits names. A wait the move itself satisfies does not count: an
// approval wait closes with the move out of the state that opened it
// (appendix A5).
func blockingWaits(cfg Config, t Ticket, e *Transition, f Facts) []Wait {
	if len(e.Guards.NoOpenWaits) == 0 {
		return nil
	}
	from, _ := cfg.StateByName(t.State)
	var out []Wait
	for _, w := range f.OpenWaits {
		if !contains(e.Guards.NoOpenWaits, w.Kind) || (w.Kind != "decision" && w.Kind != "approval" && guardNoOpenWaitsKinds.Off()) {
			continue
		}
		if w.Kind == "approval" && from.OpensApproval() && e.To != t.State {
			continue
		}
		out = append(out, w)
	}
	return out
}

// openThings counts what the edge's no_open guard finds still open, and, on
// a move to done, what an approver asked for that is (Facts.AskedItems).
func openThings(e *Transition, f Facts, done bool) map[string]int {
	open := map[string]int{}
	if done && f.AskedItems > 0 && !guardAskedItems.Off() {
		open["items"] = f.AskedItems
	}
	n := e.Guards.NoOpen
	if n == nil {
		return open
	}
	if !guardNoOpenFindings.Off() {
		for _, sev := range n.Findings {
			if c := f.OpenFindings[sev]; c > 0 {
				open["findings."+sev] = c
			}
		}
	}
	if on, unverified := n.ItemsRule(); on && !guardNoOpen.Off() {
		if f.OpenItems > 0 {
			open["items"] = f.OpenItems
		}
		// A done item without evidence, or assumed, counts as open where
		// the edge says "unverified" (F2).
		if unverified && f.UnverifiedItems > 0 && !guardItemsUnverified.Off() {
			open[OpenItemsUnverified] = f.UnverifiedItems
		}
	}
	if n.Questions && f.OpenQuestions > 0 && !guardNoOpenQuestions.Off() {
		open["questions"] = f.OpenQuestions
	}
	return open
}

// OpenItemsUnverified is the key no_open's count of done items without
// evidence, or assumed, has in Result.Open (F2).
const OpenItemsUnverified = "items.unverified"

// describeOpen says what is open, then what is done without evidence:
// "1 item and 2 questions open", "1 item done without evidence".
func describeOpen(open map[string]int) string {
	keys := make([]string, 0, len(open))
	for k := range open {
		if k != OpenItemsUnverified {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		n := open[k]
		switch {
		case strings.HasPrefix(k, "findings."):
			sev := strings.TrimPrefix(k, "findings.")
			parts = append(parts, count(n, sev+" finding", sev+" findings"))
		case k == "items":
			parts = append(parts, count(n, "item", "items"))
		default:
			parts = append(parts, count(n, "question", "questions"))
		}
	}
	what := ""
	if len(parts) > 0 {
		what = strings.Join(parts, " and ") + " open"
	}
	if n := open[OpenItemsUnverified]; n > 0 {
		if what != "" {
			what += ", and "
		}
		what += count(n, "item", "items") + " done without evidence"
	}
	return what
}

func total(open map[string]int) int {
	n := 0
	for _, c := range open {
		n += c
	}
	return n
}

// violationRank orders stage 10's codes: the result's code is the first
// violation's in this order (plan section 5; slice 2a plan, section 4).
// items_unsettled ranks with the refusals the mover can fix, before what
// is outside its reach (R183): first the open waits and things, then the
// READY review another actor owes, which comes once its blocking findings
// are closed, then a full column.
var violationRank = map[string]int{
	problem.CodeTransitionNotAllowed:  0,
	problem.CodeRequiredFieldsMissing: 1,
	problem.CodeSummaryEditRequired:   2,
	problem.CodeHandoffRequired:       3,
	problem.CodeClaimRequired:         4,
	problem.CodeItemsUnsettled:        5,
	problem.CodeBlocked:               6,
	problem.CodeReviewRequired:        7,
	problem.CodeWIPLimitReached:       8,
}

// ViolationRank is a stage-10 code's place in that order; a code it does
// not list comes last.
func ViolationRank(code string) int {
	if r, ok := violationRank[code]; ok {
		return r
	}
	return len(violationRank)
}

func firstCode(vs []problem.Violation) string {
	code, best := "", len(violationRank)+1
	for _, v := range vs {
		r, ok := violationRank[v.Code]
		if !ok {
			r = len(violationRank)
		}
		if r < best {
			code, best = v.Code, r
		}
	}
	return code
}

// notAllowedDetail names the states by their labels (BAT-128); a target
// the workflow does not hold is named as sent, with the names it does. One
// sent by its label is answered with the state's name, unless two have it.
func notAllowedDetail(cfg Config, t Ticket, m Move) string {
	if _, ok := cfg.StateByName(m.To); !ok {
		return fmt.Sprintf("%s cannot move from %s to %s: the workflow has no state %q%s", t.Key, cfg.StateLabel(t.State), m.To, m.To, meantState(m.To, cfg.Workflow.States))
	}
	if t.State == m.To {
		return fmt.Sprintf("%s is in %s already.", t.Key, cfg.StateLabel(m.To))
	}
	return fmt.Sprintf("%s cannot move from %s to %s.", t.Key, cfg.StateLabel(t.State), cfg.StateLabel(m.To))
}

// meantState ends the sentence that none of states has name: with the state it
// is the label of, unless two have it, or the closest name.
func meantState(name string, states []State) string {
	var names, labelled []string
	for _, s := range states {
		names = append(names, s.Name)
		if strings.EqualFold(s.Label, name) && !slices.Contains(labelled, s.Name) {
			labelled = append(labelled, s.Name)
		}
	}
	hint := ""
	switch len(labelled) {
	case 0:
		hint = didYouMean(name, names)
	case 1:
		hint = fmt.Sprintf("; did you mean %q?", labelled[0])
	}
	if hint == "" {
		return "."
	}
	return hint
}

// statesNamed is how many states NoSuchState names.
const statesNamed = 30

// NoSuchState says that no ticket, arc or document of the workspace can be in
// a state of this name, and which there are; "" when one can.
func (c *Config) NoSuchState(name string) string {
	var states []State
	var names []string
	for _, typ := range append([]string{""}, c.OffBoardTypes()...) {
		for _, s := range c.ForType(typ).Workflow.States {
			if s.Name == name {
				return ""
			}
			states = append(states, s)
			if !slices.Contains(names, s.Name) {
				names = append(names, s.Name)
			}
		}
	}
	hint, more := meantState(name, states), ""
	if n := len(names) - statesNamed; n > 0 {
		names, more = names[:statesNamed], fmt.Sprintf(" and %d more", n)
	}
	return fmt.Sprintf("The workspace has no state %q%s Its states: %s%s.", name, hint, strings.Join(names, ", "), more)
}

// overlayText is overlay for summary fields.
func overlayText(base, over map[string]string) map[string]string {
	out := make(map[string]string, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

// overlay returns base with over's entries on top: the ticket's fields as
// the move would leave them.
func overlay(base, over map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
