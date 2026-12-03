package ticket

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"baton/internal/core"
	"baton/internal/problem"
	"baton/internal/workflow"
)

// RefusalBudget is a refusal envelope's budget in bytes (appendix C2): 1.5
// KB, excluding current, which a version conflict carries in the object's
// compact form.
const RefusalBudget = 1536

// The cuts a refusal over its budget takes, in bytes as encoded.
const (
	violationCut = 160
	detailCut    = 400
)

// rules collects what stage 10 finds broken, so that a ticket write reports
// every broken rule at once in one refusal within RefusalBudget.
type rules struct {
	list []*problem.Problem
	// small is the fix_call body sent instead of the caller's own when the
	// refusal is over its budget: only what the fix needs, without the
	// rest of the caller's request echoed back.
	small any
	// ws is the workspace's key.
	ws string
	// rest names the operation that lists every missing required field,
	// for a refusal that leaves some out (slice 1 ruling R14): ticket.get,
	// whose next_transitions names every field a move still needs; or
	// config.get, whose required_fields are every field a state requires.
	rest string
	// moves names the operation that lists every move allowed, for a
	// refusal that leaves some of its allowed targets out: ticket.get's
	// next_transitions.
	moves string
}

func (r *rules) add(ps ...*problem.Problem) {
	for _, p := range ps {
		if p != nil {
			r.list = append(r.list, p)
		}
	}
}

// report merges what was found into one refusal, fits it to RefusalBudget
// and adds it to v. Merging follows core.Violations: the top-level code is
// the first in the order transition_not_allowed, required_fields_missing,
// blocked, then the order found; violations lists every broken rule; a
// missing edge is reported alone. The other refusals' extra members (an
// open wait list under a missing field) and the first fix_call are kept.
func (r *rules) report(v *core.Violations) {
	if len(r.list) == 0 {
		return
	}
	v.Add(fitRefusal(merge(r.list), r.small, r))
}

// where names the operations that list every violation a refusal left
// out, one for each kind among them (slice 1 ruling R14; finding
// budgets-04): rest for the missing required fields; member.list, which
// lists every member, for assignees who are not members; and config.get,
// which lists every field, type, priority and label the config defines,
// with each field's type and values, for the rest.
func (r *rules) where(left []problem.Violation) string {
	var missing, assignees, other bool
	for _, v := range left {
		switch {
		case v.Code == problem.CodeRequiredFieldsMissing:
			missing = true
		case v.Field == "assignees" && !guardAssigneePointer.Off():
			assignees = true
		default:
			other = true
		}
	}
	var parts []string
	if missing && r.rest != "" {
		parts = append(parts, r.rest)
	}
	if assignees {
		parts = append(parts, fmt.Sprintf("member.list (GET /v1/workspaces/%s/members) lists every member, and only members may be assigned.", r.ws))
	}
	if other || missing && r.rest == "" {
		parts = append(parts, fmt.Sprintf("config.get (GET /v1/workspaces/%s/config) lists every field, type, priority and label the config defines.", r.ws))
	}
	return strings.Join(parts, " ")
}

// onlyMissing reports whether every violation is a missing required
// field, which a fix_call's body fills.
func onlyMissing(vs []problem.Violation) bool {
	for _, v := range vs {
		if v.Code != problem.CodeRequiredFieldsMissing {
			return false
		}
	}
	return true
}

// rank orders the codes a ticket refusal merges: transition_not_allowed,
// required_fields_missing, summary_edit_required, handoff_required,
// items_unsettled, blocked, wip_limit_reached (slice 2a plan, section 4;
// R183), then the rest.
func rank(code string) int { return workflow.ViolationRank(code) }

func merge(list []*problem.Problem) *problem.Problem {
	first := 0
	for i, p := range list {
		if rank(p.Code) < rank(list[first].Code) {
			first = i
		}
	}
	top := *list[first]
	if top.Code == problem.CodeTransitionNotAllowed {
		return &top
	}
	var all []problem.Violation
	for _, p := range list {
		if len(p.Violations) > 0 {
			all = append(all, p.Violations...)
		} else {
			all = append(all, problem.Violation{Code: p.Code, Field: p.Field, Detail: p.Detail})
		}
	}
	top.Violations = all
	for i, p := range list {
		if i == first {
			continue
		}
		if top.FixCall == nil && p.FixCall != nil {
			top.FixCall = p.FixCall
		}
		for k, x := range p.Extra {
			mine, ok := top.Extra[k]
			if !ok {
				top = *top.With(k, x)
				continue
			}
			// Each refusal's counts of what it left out stay counted: a
			// full column's tickets beside unsettled items (R245).
			a, aok := mine.(map[string]int)
			b, bok := x.(map[string]int)
			if k == "omitted" && aok && bok {
				sum := map[string]int{}
				for name, n := range a {
					sum[name] += n
				}
				for name, n := range b {
					sum[name] += n
				}
				top = *top.With(k, sum)
			}
		}
	}
	return &top
}

// refusalSize is a refusal's size as sent, less its current member.
func refusalSize(p *problem.Problem) int {
	q := *p
	q.Current = nil
	b, err := json.Marshal(&q)
	if err != nil {
		return 1 << 30
	}
	return len(b)
}

// fitRefusal cuts a refusal over RefusalBudget, in this order, until it
// fits: the fix_call's body becomes small (only what the fix needs); each
// violation's detail and type is cut to violationCut bytes; the longest of
// the violations, the events since a stale version, the allowed targets and
// the open waits loses its last entry, repeatedly, each list keeping at
// least one and counting what it lost under "omitted"; every name the
// refusal echoes (a field, a state, a wait's target) is cut by C1's
// overflow rule to NameBytes; the detail is cut to detailCut bytes; the
// fix_call keeps only its method and path; last, who_can loses roles and
// actors, keeping one, counted under omitted.who_can. Once the
// fix_call's body is gone, the violations it had crowded out are put back,
// in order, while they fit, so the refusal still names as many of the
// broken rules as the budget holds (appendix B: every broken rule at
// once). When violations
// are left out, the fix says how many are listed and where the rest are:
// the fix_call's body when it is kept and names them, otherwise the
// operations r.where(left) names, which list them all; when allowed
// targets are left out, it names r.moves, which lists every one (slice 1
// ruling R14). r is nil for a refusal that names no operation.
// Sizes are as sent: a problem document escapes <, > and & too. Every cut
// text ends in "…".
func fitRefusal(p *problem.Problem, small any, r *rules) *problem.Problem {
	if guardRefusalFit.Off() || refusalSize(p) <= RefusalBudget {
		return p
	}
	q := *p
	p = &q
	if p.FixCall != nil && small != nil {
		fc := *p.FixCall
		fc.Body = small
		p.FixCall = &fc
	}
	if refusalSize(p) <= RefusalBudget {
		return p
	}
	p.Violations = append([]problem.Violation(nil), p.Violations...)
	for i := range p.Violations {
		p.Violations[i].Detail = cutSent(p.Violations[i].Detail, violationCut)
		p.Violations[i].Type = cutSent(p.Violations[i].Type, violationCut)
	}
	all, baseFix := p.Violations, p.Fix
	omitted := map[string]int{}
	if prior, ok := p.Extra["omitted"].(map[string]int); ok {
		// Counts an earlier fit made (core's events since) stay counted.
		for k, n := range prior {
			omitted[k] = n
		}
	}
	allowed := 0
	if list, ok := p.Extra["allowed"].([]workflow.Target); ok {
		allowed = len(list)
	}
	note := func() {
		fix := baseFix
		if omitted["violations"] > 0 && !guardFitKeepsViolations.Off() {
			left := all[len(p.Violations):]
			rest := ""
			switch {
			case guardFitNamesRest.Off():
				if p.Code == problem.CodeRequiredFieldsMissing {
					rest = "config.get names every required field of the state and its type."
					if p.FixCall != nil && p.FixCall.Body != nil {
						rest = "the fix_call's body names them all."
					}
				}
			case p.FixCall != nil && p.FixCall.Body != nil && onlyMissing(left):
				rest = "the fix_call's body names them all."
			case r != nil:
				rest = r.where(left)
			}
			if rest != "" {
				fix += fmt.Sprintf(" violations lists %d of the %d; %s", len(p.Violations), len(all), rest)
			}
		}
		if n := omitted["allowed"]; n > 0 && r != nil && r.moves != "" && !guardFitNamesRest.Off() {
			fix += fmt.Sprintf(" allowed lists %d of the %d; %s", allowed-n, allowed, r.moves)
		}
		p.Fix = fix
	}
	for refusalSize(p) > RefusalBudget && dropOne(p, omitted) {
		p.Extra = withOmitted(p.Extra, omitted)
		note()
	}
	namesCut := false
	if refusalSize(p) > RefusalBudget {
		cutNames(p)
		namesCut = true
	}
	if refusalSize(p) > RefusalBudget {
		p.Detail = cutSent(p.Detail, detailCut)
	}
	if refusalSize(p) > RefusalBudget && p.FixCall != nil {
		p.FixCall = &problem.FixCall{Method: p.FixCall.Method, Path: p.FixCall.Path}
		note()
		// Put back the violations the body crowded out, while they fit.
		for omitted["violations"] > 0 && !guardFitKeepsViolations.Off() {
			v := all[len(p.Violations)]
			if namesCut {
				v.Field = cutName(v.Field)
			}
			p.Violations = append(p.Violations, v)
			omitted["violations"]--
			if omitted["violations"] == 0 {
				delete(omitted, "violations")
			}
			p.Extra = withOmitted(p.Extra, omitted)
			note()
			if refusalSize(p) > RefusalBudget {
				p.Violations = p.Violations[:len(p.Violations)-1]
				omitted["violations"]++
				p.Extra = withOmitted(p.Extra, omitted)
				note()
				break
			}
		}
		if len(omitted) == 0 {
			extra := withOmitted(p.Extra, omitted)
			delete(extra, "omitted")
			p.Extra = extra
		}
	}
	// Last, who_can: its roles and actors, from the end of the longer
	// list, keeping one, the rest counted under omitted.who_can (the
	// review of slice 2a: a blocked refusal names every role a grant
	// names, and every question's role). entry.get names who may make
	// each move of an entry whole.
	if refusalSize(p) > RefusalBudget && p.WhoCan != nil && !guardFitWhoCan.Off() {
		w := *p.WhoCan
		w.Roles = append([]string(nil), w.Roles...)
		w.Actors = append([]string(nil), w.Actors...)
		p.WhoCan = &w
		for refusalSize(p) > RefusalBudget && len(w.Roles)+len(w.Actors) > 1 {
			if len(w.Roles) >= len(w.Actors) {
				w.Roles = w.Roles[:len(w.Roles)-1]
			} else {
				w.Actors = w.Actors[:len(w.Actors)-1]
			}
			omitted["who_can"]++
			p.Extra = withOmitted(p.Extra, omitted)
		}
	}
	return p
}

// cutNames cuts every name a refusal echoes to NameBytes as sent: each
// violation's field (after its "fields." prefix), the move's from and to,
// each allowed target's state, label, needs and pending guards, and each
// open wait's kind and target.
func cutNames(p *problem.Problem) {
	name := cutName
	names := func(list []string) []string {
		out := make([]string, len(list))
		for i, s := range list {
			out[i] = name(s)
		}
		return out
	}
	for i := range p.Violations {
		p.Violations[i].Field = name(p.Violations[i].Field)
	}
	extra := make(map[string]any, len(p.Extra))
	for k, v := range p.Extra {
		switch x := v.(type) {
		case string:
			if k == "from" || k == "to" {
				v = name(x)
			}
		case []workflow.Target:
			out := make([]workflow.Target, len(x))
			for i, tg := range x {
				out[i] = workflow.Target{To: name(tg.To), Label: name(tg.Label), HumanOnly: tg.HumanOnly, Roles: names(tg.Roles), Needs: names(tg.Needs)}
				if tg.Roles == nil {
					out[i].Roles = nil
				}
				if tg.Pending != nil {
					out[i].Pending = names(tg.Pending)
				}
			}
			v = out
		case []workflow.Wait:
			out := make([]workflow.Wait, len(x))
			for i, w := range x {
				out[i] = w
				out[i].Kind, out[i].Target = name(w.Kind), name(w.Target)
			}
			v = out
		case []openRef:
			out := make([]openRef, len(x))
			for i, o := range x {
				out[i] = o
				out[i].Severity, out[i].Addressee, out[i].Author = name(o.Severity), name(o.Addressee), name(o.Author)
			}
			v = out
		}
		extra[k] = v
	}
	p.Extra = extra
}

// cutName cuts a name a refusal echoes to NameBytes as sent, keeping a
// "fields." or "summary." prefix whole.
func cutName(s string) string {
	prefix := ""
	if strings.HasPrefix(s, "fields.") || strings.HasPrefix(s, workflow.SummaryPrefix) {
		i := strings.IndexByte(s, '.')
		prefix, s = s[:i+1], s[i+1:]
	}
	return prefix + cutSent(s, NameBytes)
}

// sentLen is a string's size in a problem document, quotes included:
// encoding/json escapes <, > and & there.
func sentLen(s string) int {
	b, err := json.Marshal(s)
	if err != nil {
		return 1 << 30
	}
	return len(b)
}

// cutSent cuts s on a character boundary so that its size as sent in a
// problem document, less the quotes, is at most n bytes, ending it in "…"
// when it cuts.
func cutSent(s string, n int) string {
	if sentLen(s)-2 <= n {
		return s
	}
	n -= len("…")
	used := 0
	for i, r := range s {
		w := sentLen(string(r)) - 2
		if used+w > n {
			return s[:i] + "…"
		}
		used += w
	}
	return s
}

// withOmitted returns extra with "omitted" set to a copy of the counts.
func withOmitted(extra map[string]any, omitted map[string]int) map[string]any {
	out := make(map[string]any, len(extra)+1)
	for k, v := range extra {
		out[k] = v
	}
	counts := make(map[string]int, len(omitted))
	for k, n := range omitted {
		counts[k] = n
	}
	out["omitted"] = counts
	return out
}

// dropOne removes the last entry of the longest list a refusal carries
// (violations, a version conflict's events since, the allowed targets, the
// open waits, or a full column's tickets) that has more than one, and
// counts it; false when none has.
func dropOne(p *problem.Problem, omitted map[string]int) bool {
	type list struct {
		name string
		n    int
		drop func()
	}
	var lists []list
	if n := len(p.Violations); n > 1 {
		lists = append(lists, list{"violations", n, func() { p.Violations = p.Violations[:n-1] }})
	}
	if n := len(p.EventsSince); n > 1 {
		lists = append(lists, list{"events_since", n, func() { p.EventsSince = p.EventsSince[:n-1] }})
	}
	for _, name := range []string{"allowed", "waits", "findings", "questions", "tickets"} {
		switch x := p.Extra[name].(type) {
		case []string:
			if n := len(x); n > 1 {
				lists = append(lists, list{name, n, func() { p.Extra = withList(p.Extra, name, x[:n-1]) }})
			}
		case []openRef:
			if n := len(x); n > 1 {
				lists = append(lists, list{name, n, func() { p.Extra = withList(p.Extra, name, x[:n-1]) }})
			}
		case []workflow.Target:
			if n := len(x); n > 1 {
				lists = append(lists, list{name, n, func() { p.Extra = withList(p.Extra, name, x[:n-1]) }})
			}
		case []workflow.Wait:
			if n := len(x); n > 1 {
				lists = append(lists, list{name, n, func() { p.Extra = withList(p.Extra, name, x[:n-1]) }})
			}
		}
	}
	if len(lists) == 0 {
		return false
	}
	longest := lists[0]
	for _, l := range lists[1:] {
		if l.n > longest.n {
			longest = l
		}
	}
	longest.drop()
	omitted[longest.name]++
	return true
}

func withList(extra map[string]any, name string, v any) map[string]any {
	out := make(map[string]any, len(extra))
	for k, x := range extra {
		out[k] = x
	}
	out[name] = v
	return out
}

// countText is "1 field", "3 fields".
func countText(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// checkVersion is stage 9 for a ticket write: core's version check, with a
// version conflict fitted to RefusalBudget. Its events_since lists up to 10
// events, each naming its actor, which at the write limits (40-character
// handles, host labels and roles) is about 3.5 KB; the newest are left out
// first, and "omitted" counts them. The feed holds every one.
func checkVersion(c *core.Cmd, expected *int64, r *row) error {
	err := c.CheckVersion(expected, r.Version, compactRow(c.WSKey, r))
	var p *problem.Problem
	if errors.As(err, &p) && p.Code == problem.CodeVersionConflict {
		return fitRefusal(p, nil, nil)
	}
	return err
}

// CheckRefVersion is checkVersion for a write that names a ticket's
// version without changing the ticket (claim.take's expected_version
// without move_to).
func CheckRefVersion(c *core.Cmd, expected *int64, key string) error {
	r, err := loadByKey(c.Ctx, c.Q, c.WS, key)
	if err != nil {
		return err
	}
	return checkVersion(c, expected, r)
}
