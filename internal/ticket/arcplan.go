package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// Arc plans' checks (R408 part 1, BAT-188). Where a plan is written, an
// arc's step that carries a measurement, a Done when that names a pull
// request and a step or ticket title that names an issue in another
// tracker are warned; when the arc moves into plan review, a plan of more
// than PlanStepsMost steps, open steps whose Done whens start alike and
// open steps with no ticket are warned. A warning keeps the write. Where
// the workspace's agent checks say refuse, an agent's
// done_when_pull_request and outside_tracker are refused (AgentRefused).
// An agent that makes or puts a ticket under an arc whose plan has open
// steps, on none of them, is told the open steps (withoutStep).

var (
	guardStepChecks = guard.Declare("arc_step_checks",
		"item.add and item.update give no step_measure, done_when_pull_request or outside_tracker warning on an arc's step, and ticket.create and ticket.update no outside_tracker on a title")
	guardPlanChecks = guard.Declare("arc_plan_checks",
		"an arc's move into plan review gives no plan_long, steps_alike or steps_without_tickets warning")
	guardStepRefuse = guard.Declare("arc_step_refuse",
		"an agent's done_when_pull_request and outside_tracker are kept with a warning where the agent checks say refuse")
	guardWithoutStep = guard.Declare("ticket_without_step",
		"an agent's ticket.create or link.add that leaves a ticket under an arc whose plan has open steps, on none of them, gives no ticket_without_step warning")
)

const (
	// WarnStepMeasure is the warning of an arc's step whose text carries
	// a number: a measurement belongs to a ticket made from the step.
	WarnStepMeasure = "step_measure"
	// WarnPlanLong is the warning of a plan of more than PlanStepsMost
	// steps, on its move into plan review.
	WarnPlanLong = "plan_long"
	// WarnStepsAlike is the warning of StepsAlikeMin or more open steps
	// whose Done whens start with the same StepsAlikeWords words or more.
	WarnStepsAlike = "steps_alike"
	// WarnStepsWithoutTickets is the warning of open steps no ticket is
	// made from, on the plan's move into plan review.
	WarnStepsWithoutTickets = "steps_without_tickets"
	// WarnTicketWithoutStep is the warning of a ticket an agent makes or
	// puts under an arc whose plan has open steps, on none of them.
	WarnTicketWithoutStep = "ticket_without_step"

	// PlanStepsMost is the most steps a plan has before plan_long.
	PlanStepsMost = 8
	// StepsAlikeMin and StepsAlikeWords measure steps_alike: this many
	// open steps whose Done whens start with this many words the same,
	// compared in lower case without punctuation.
	StepsAlikeMin   = 3
	StepsAlikeWords = 4
	// stepsNamedMost is how many step places a warning names.
	stepsNamedMost = 5
	// stepWordsMost and stepWordsBytes cut a step's words in
	// ticket_without_step: characters, then bytes as sent, which hold the
	// warning to 1 KB whatever the words' alphabet.
	stepWordsMost  = 60
	stepWordsBytes = 64
)

// pullRequest matches a pull or merge request named in words or by its
// address: "pull request", PR or PRs as a word, "merge request",
// …/pull/12 or …/merge_requests/12.
var pullRequest = regexp.MustCompile(`(?i:\bpull[ -]?requests?\b|\bmerge[ -]requests?\b)|\bPRs?\b|/pull/\d+|/merge_requests/\d+`)

// outsideIssue matches an issue's address in another tracker: …/issues/12
// (and GitLab's …/-/issues/12), Jira's …/browse/KEY-12 and Linear's
// linear.app/…/issue/…. A pull request's address is not one.
var outsideIssue = regexp.MustCompile(`\S*(?:/issues/\d+|/browse/[A-Z][A-Z0-9]+-\d+|linear\.app/\S*/issue/)\S*`)

// unitStop are the words after a number that are not its unit.
var unitStop = map[string]bool{"or": true, "and": true, "to": true, "of": true, "in": true, "on": true, "at": true, "by": true, "for": true, "from": true, "with": true}

// measurement is the first number in text, a word's start, with the word
// after it when that is its unit ("30 seconds", "10 a minute", "3.5%
// lower"); a digit inside a word (S3, iOS18) is no measurement.
func measurement(text string) (string, bool) {
	words := strings.Fields(text)
	for i, w := range words {
		w = strings.TrimLeft(w, "($£€~≈<>+-")
		if w == "" || !unicode.IsDigit([]rune(w)[0]) {
			continue
		}
		out := []string{w}
		if i+1 < len(words) && !unitStop[strings.ToLower(words[i+1])] {
			out = append(out, words[i+1])
			if n := strings.ToLower(words[i+1]); (n == "a" || n == "an" || n == "per" || n == "each") && i+2 < len(words) {
				out = append(out, words[i+2])
			}
		}
		return strings.TrimRight(strings.Join(out, " "), ".,;:!?)"), true
	}
	return "", false
}

// StepWarnings are the warnings of an arc's step as written, under its
// fields' names: step_measure on its text (given without its own number
// or label), done_when_pull_request on its Done when, and outside_tracker
// on either. A field not set is "" and gives none.
func StepWarnings(textField, text, doneField, doneWhen string) []problem.Violation {
	if guardStepChecks.Off() {
		return nil
	}
	var out []problem.Violation
	if m, ok := measurement(text); ok {
		out = append(out, problem.Violation{Code: WarnStepMeasure, Field: textField,
			Detail: fmt.Sprintf("%q is a measurement. A step is an outcome; the number goes in a ticket made from it.", m)})
	}
	if pullRequest.MatchString(doneWhen) {
		out = append(out, problem.Violation{Code: problem.CodeDoneWhenPullRequest, Field: doneField,
			Detail: "Done when names a pull request: a merged pull request is a ticket's finish line. Say what a person outside the work can tell is done."})
	}
	for _, f := range [][2]string{{textField, text}, {doneField, doneWhen}} {
		if m := outsideIssue.FindString(f[1]); m != "" {
			out = append(out, problem.Violation{Code: problem.CodeOutsideTracker, Field: f[0],
				Detail: fmt.Sprintf("%q is an issue outside Baton. Make the work a Baton ticket from its step; where the issue is context, give its address in the step's detail. A pull request's address goes on the ticket as evidence (url_kind pull_request).", m)})
		}
	}
	return out
}

// TitleWarnings are the warnings of a ticket's title as written, under
// field: outside_tracker when it names an issue in another tracker.
func TitleWarnings(field, title string) []problem.Violation {
	if guardStepChecks.Off() {
		return nil
	}
	if m := outsideIssue.FindString(title); m != "" {
		return []problem.Violation{{Code: problem.CodeOutsideTracker, Field: field,
			Detail: fmt.Sprintf("%q is an issue outside Baton. The ticket is the work's record: say the work in its title, and where the issue is context, give its address in the summary. A pull request's address goes on it as evidence (url_kind pull_request).", m)}}
	}
	return nil
}

// IsArc says ref is of its workspace's arc type.
func IsArc(c *core.Cmd, ref *Ref) (bool, error) {
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return false, err
	}
	return ref.Type == sp.forType("").ArcType(), nil
}

// refusable are the codes an agent's write is refused for where the agent
// checks say refuse; the rest of an arc's checks only warn.
var refusable = map[string]bool{problem.CodeDoneWhenPullRequest: true, problem.CodeOutsideTracker: true}

// AgentRefused refuses an agent's write whose warnings vs hold
// done_when_pull_request or outside_tracker, where the workspace's agent
// checks say refuse: 422 with each such warning as a violation, fitted to
// the refusal envelope, nothing stored. It records nothing for the Lint
// page; a person's write, and every write where the checks say warn, keep
// their warnings (nil).
func AgentRefused(c *core.Cmd, vs []problem.Violation) error {
	if c.Actor.Kind != core.KindAgent || guardStepRefuse.Off() {
		return nil
	}
	var found []problem.Violation
	for _, v := range vs {
		if refusable[v.Code] {
			found = append(found, v)
		}
	}
	if len(found) == 0 {
		return nil
	}
	refuse, err := AgentChecksRefuse(c)
	if err != nil || !refuse {
		return err
	}
	p := problem.New(found[0].Code, fmt.Sprintf("This workspace refuses an agent's write the agent checks find (agent_checks: refuse): %d found; nothing was stored.", len(found)), "")
	p.Violations = found
	return fitAgentRefusal(p)
}

// IntoPlanReview says to, in an arc's workflow cfg, is plan review: a
// state the arcs approvers approve whose approving move leads on to work,
// not to done (Checking's leads to Done).
func IntoPlanReview(cfg *workflow.Config, to string) bool {
	if st, ok := cfg.StateByName(to); !ok || st.Approvers != workflow.ApproversArcs {
		return false
	}
	for _, e := range cfg.ApprovingEdges(to) {
		if st, ok := cfg.StateByName(e.To); ok && st.Category != workflow.CategoryDone {
			return true
		}
	}
	return false
}

// stepOrder orders an arc's steps as item.list does, so that a step's
// place counted in it is the page's: where steps share a position, the one
// touched last is first.
const stepOrder = "position, touched_seq DESC, id"

// planStep is one live step of a plan: its id, its place among the live
// steps by position (as the arc page numbers them), and whether it is
// open.
type planStep struct {
	id, doneWhen string
	place        int
	open         bool
}

// PlanWarnings are the warnings of arc ref's plan on its move into plan
// review: plan_long, steps_alike and steps_without_tickets.
func PlanWarnings(ctx context.Context, q store.Queryer, ws int64, wsKey string, ref *Ref) ([]problem.Violation, error) {
	if guardPlanChecks.Off() {
		return nil, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT id, COALESCE(done_when, ''), state FROM item WHERE ticket_id = ? AND state <> 'dropped' ORDER BY "+stepOrder, ref.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var steps []planStep
	for rows.Next() {
		var s planStep
		var state string
		if err := rows.Scan(&s.id, &s.doneWhen, &state); err != nil {
			return nil, err
		}
		s.place, s.open = len(steps)+1, state == "open"
		steps = append(steps, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []problem.Violation
	if len(steps) > PlanStepsMost {
		out = append(out, problem.Violation{Code: WarnPlanLong,
			Detail: fmt.Sprintf("%d steps; a plan is about 3 to %d outcome steps. Group them into outcomes, or split the work into arcs.", len(steps), PlanStepsMost)})
	}
	var open []planStep
	var ids []string
	for _, s := range steps {
		if s.open {
			open = append(open, s)
			ids = append(ids, s.id)
		}
	}
	if n, start := stepsAlike(open); n > 0 {
		out = append(out, problem.Violation{Code: WarnStepsAlike,
			Detail: fmt.Sprintf("%d open steps' Done whens start %q (%d or more steps whose Done whens start with the same %d or more words): each is likely a ticket under a step.", n, start+"…", StepsAlikeMin, StepsAlikeWords)})
	}
	made, err := StepTickets(ctx, q, ws, wsKey, ref, ids)
	if err != nil {
		return nil, err
	}
	var none []string
	for _, s := range open {
		if len(made[s.id]) == 0 {
			none = append(none, strconv.Itoa(s.place))
		}
	}
	if len(none) > 0 {
		out = append(out, problem.Violation{Code: WarnStepsWithoutTickets,
			Detail: fmt.Sprintf("%s no ticket (%s). Open one per piece: baton step ticket %s <step> --title \"…\", or ticket.create with %s as parent and fields.from_item the step.", stepCount(len(none)), places(none), ref.Key, ref.Key)})
	}
	return out, nil
}

// WithoutStep is withoutStep for a command that has put child, now at
// version, under a parent: link.add's child-of and parent-of. A child
// closed without being done, as a duplicate is, is no work for a step.
func WithoutStep(c *core.Cmd, child *Ref, version int64) ([]problem.Violation, error) {
	if c.Actor.Kind != core.KindAgent || child.Category == workflow.CategoryClosed {
		return nil, nil
	}
	sp, err := loadSpace(c.Ctx, c.Q, c.WS)
	if err != nil {
		return nil, err
	}
	return withoutStep(c, &sp.Config, child, version, true)
}

// withoutStep warns an agent that ticket t, at version and as it is
// stored, is on no step of the plan of the nearest arc above it, and
// records the warning for the Lint page (AgentWarned). It gives none to a
// person, for an arc, where no arc is above t, the arc is done or closed
// or its plan has no open step, and where t, or a ticket between it and
// the arc, names a live step of the plan in fields.from_item, as the plan
// then shows the work. The warning names the open steps, stepsNamedMost
// and a count, each by its place as the arc page numbers it (rowArcs), its
// words and its id, and the call that puts t on one. Where t was linked
// and its lease refuses the agent that call, it says who can make it, as
// stepLease judges. The read is one statement, however far above the arc
// is; UNION takes a ticket once, so a damaged link that cycles ends it.
func withoutStep(c *core.Cmd, cfg *workflow.Config, t *Ref, version int64, linked bool) ([]problem.Violation, error) {
	arcType := cfg.ArcType()
	if c.Actor.Kind != core.KindAgent || t.Type == arcType || guardWithoutStep.Off() {
		return nil, nil
	}
	p, err := planAbove(c, arcType, t.ID)
	if err != nil || len(p.open) == 0 || p.on() {
		return nil, err
	}
	if s, ok := cfg.ForType(arcType).StateByName(p.state); ok && closedCategory(s.Category) {
		return nil, nil
	}
	named := p.open[:min(len(p.open), stepsNamedMost):min(len(p.open), stepsNamedMost)]
	steps, fits, leave := "Its open steps, by place in the plan: ", "one of them", "If no step fits, leave it."
	if len(p.open) == 1 {
		steps, fits, leave = "Its one open step is step ", "that step", "If it does not fit, leave it."
	}
	if more := len(p.open) - len(named); more > 0 {
		named = append(named, fmt.Sprintf("%d more, which item.list (GET /v1/tickets/%s/items) lists", more, p.arc))
	}
	put := fmt.Sprintf("put it there with ticket.update (PATCH /v1/tickets/%s): expected_version %d and", t.Key, version)
	if linked {
		if err := requireRef(c, t, WriteFields); problem.As(err) != nil {
			put = fmt.Sprintf("its holder, %s's or the step's owner can put it there with ticket.update (PATCH /v1/tickets/%s):", p.arc, t.Key)
		} else if err != nil {
			return nil, err
		}
	}
	out := []problem.Violation{{Code: WarnTicketWithoutStep, Field: "fields." + FieldFromItem,
		Detail: fmt.Sprintf("%s is on no step of %s's plan, so the plan does not show this work. %s%s. If it is work on %s, %s fields.from_item the step's id. %s",
			t.Key, p.arc, steps, core.AndList(named), fits, put, leave)}}
	return out, AgentWarned(c, out, "ticket", t.ID, t.ID)
}

// abovePlan is the plan of the nearest arc above a ticket: the arc's key
// and state, its live steps' ids, its open steps in words (place, words
// and id), and what the ticket and those between it and the arc name in
// fields.from_item.
type abovePlan struct {
	arc, state string
	live       map[string]bool
	open       []string
	names      []string
}

// on reports whether the ticket, or one between it and the arc, names a
// live step of the plan.
func (p abovePlan) on() bool {
	return slices.ContainsFunc(p.names, func(id string) bool { return p.live[id] })
}

// planAbove reads the abovePlan of the ticket with id, which is no arc, in
// one statement: a row for each ticket up to the arc, and one for each of
// the arc's live steps, in the order the arc page numbers them.
func planAbove(c *core.Cmd, arcType, id string) (abovePlan, error) {
	p := abovePlan{live: map[string]bool{}}
	rows, err := c.Q.QueryContext(c.Ctx, `WITH RECURSIVE up (above, number, type, state, parent_id, fields) AS (
			SELECT id, number, type, state, parent_id, fields FROM ticket WHERE workspace_id = ? AND id = ?
			UNION SELECT t.id, t.number, t.type, t.state, t.parent_id, t.fields FROM up JOIN ticket t ON t.workspace_id = ? AND t.id = up.parent_id WHERE up.type <> ?)
		SELECT up.number, up.state, CASE WHEN up.type = ? THEN '' ELSE up.fields END, COALESCE(i.id, ''), COALESCE(i.text, ''), COALESCE(i.state, '')
		FROM up LEFT JOIN item i ON up.type = ? AND i.workspace_id = ? AND i.ticket_id = up.above AND i.state <> 'dropped'
		ORDER BY `+stepOrder,
		c.WS, id, c.WS, arcType, arcType, arcType, c.WS)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var number int64
		var state, fields, item, text, itemState string
		if err := rows.Scan(&number, &state, &fields, &item, &text, &itemState); err != nil {
			return p, err
		}
		if item == "" {
			var f map[string]any
			if json.Unmarshal([]byte(fields), &f) == nil {
				if from, _ := f[FieldFromItem].(string); from != "" {
					p.names = append(p.names, from)
				}
			}
			continue
		}
		p.arc, p.state, p.live[item] = c.WSKey+"-"+strconv.FormatInt(number, 10), state, true
		if itemState == "open" {
			words, _ := core.CutWords(strings.Join(strings.Fields(text), " "), stepWordsMost)
			p.open = append(p.open, fmt.Sprintf("%d “%s” (%s)", len(p.live), core.CutSent(words, stepWordsBytes), item))
		}
	}
	return p, rows.Err()
}

// stepCount is "1 step has" or "N steps have".
func stepCount(n int) string {
	if n == 1 {
		return "1 step has"
	}
	return strconv.Itoa(n) + " steps have"
}

// places names at most stepsNamedMost step places and counts the rest:
// "step 3", "steps 1, 2 and 4", "steps 1, 2, 3, 4, 5 and 7 more".
func places(ps []string) string {
	word := "steps "
	if len(ps) == 1 {
		word = "step "
	}
	if len(ps) > stepsNamedMost {
		return word + strings.Join(ps[:stepsNamedMost], ", ") + fmt.Sprintf(" and %d more", len(ps)-stepsNamedMost)
	}
	if len(ps) == 1 {
		return word + ps[0]
	}
	return word + strings.Join(ps[:len(ps)-1], ", ") + " and " + ps[len(ps)-1]
}

// stepsAlike is the largest group of open steps whose Done whens start
// with the same StepsAlikeWords words or more, at least StepsAlikeMin of
// them, and the words they share as the first one writes them; 0 when no
// group is that large.
func stepsAlike(open []planStep) (int, string) {
	norm := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '’' })
	}
	groups := map[string][]planStep{}
	var order []string
	for _, s := range open {
		w := norm(s.doneWhen)
		if len(w) < StepsAlikeWords {
			continue
		}
		k := strings.Join(w[:StepsAlikeWords], " ")
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], s)
	}
	best := ""
	for _, k := range order {
		if len(groups[k]) > len(groups[best]) {
			best = k
		}
	}
	g := groups[best]
	if len(g) < StepsAlikeMin {
		return 0, ""
	}
	// The words every one shares, as the first writes them.
	first := strings.Fields(g[0].doneWhen)
	shared := StepsAlikeWords
	for shared < len(norm(g[0].doneWhen)) {
		w := norm(g[0].doneWhen)[shared]
		all := true
		for _, s := range g[1:] {
			o := norm(s.doneWhen)
			if len(o) <= shared || o[shared] != w {
				all = false
				break
			}
		}
		if !all {
			break
		}
		shared++
	}
	if shared > len(first) {
		shared = len(first)
	}
	return len(g), strings.Join(first[:shared], " ")
}
