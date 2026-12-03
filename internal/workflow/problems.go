package workflow

import (
	"fmt"
	"strings"

	"baton/internal/problem"
)

// Problems returns the refusals of stage 10 for a move the result does not
// allow, one per broken rule, in the shapes plan section 5 gives; nil when
// the move may proceed. They are reported at once under the first one's
// code, in the order transition_not_allowed, required_fields_missing,
// summary_edit_required, handoff_required, blocked, wip_limit_reached. The
// ticket package builds its own refusals from the result, with who_can and
// the lists it reads; this is the evaluator's plain form.
//
// version is the ticket's version, for the fix_call that corrects every
// missing field and the reason in one resend.
func (r Result) Problems(cfg Config, version int64) []*problem.Problem {
	if r.OK() {
		return nil
	}
	if r.Code == problem.CodeTransitionNotAllowed {
		p := problem.New(problem.CodeTransitionNotAllowed, r.Violations[0].Detail,
			fmt.Sprintf("Move %s to one of the allowed states.", r.Key))
		p = p.With("from", r.From).With("to", r.To).With("allowed", r.Allowed)
		return []*problem.Problem{p}
	}
	var out []*problem.Problem
	var missing []problem.Violation
	for _, v := range r.Violations {
		if v.Code == problem.CodeRequiredFieldsMissing {
			missing = append(missing, v)
		}
	}
	if len(missing) > 0 {
		plain, oneOf := SplitOneOf(missing)
		needs, fix := needsText(missing), resendText(len(missing))
		if len(oneOf) > 0 {
			needs, fix = OneOfText(r.OneOf), "Resend once with "+OneOfForms(cfg, r.OneOf, missing)+"."
			if len(plain) > 0 {
				// The fields listed keep the ordinary wording; the sets
				// follow it.
				needs = needsText(plain) + "; and " + needs
				fix = strings.TrimSuffix(resendText(len(plain)), ".") + "; and with " + OneOfForms(cfg, r.OneOf, missing) + "."
			}
		}
		p := problem.New(problem.CodeRequiredFieldsMissing, fmt.Sprintf("Moving %s to %s needs %s.", r.Key, r.To, needs), fix)
		p.Violations = missing
		body := map[string]any{"expected_version": version, "to": r.To}
		fields, sum := map[string]any{}, map[string]any{}
		for _, v := range append(plain, NearestOneOf(r.OneOf, missing, oneOf)...) {
			switch {
			case v.Field == "reason":
				body["reason"] = "…"
			case IsSummaryField(v.Field):
				sum[strings.TrimPrefix(v.Field, SummaryPrefix)] = "…"
			default:
				name := strings.TrimPrefix(v.Field, "fields.")
				fields[name] = Placeholder(cfg.Fields[name])
			}
		}
		if len(fields) > 0 {
			body["fields"] = fields
		}
		if len(sum) > 0 {
			body["summary"] = sum
		}
		p.FixCall = &problem.FixCall{Method: "POST", Path: "/v1/tickets/" + r.Key + "/transition", Body: body}
		out = append(out, p)
	}
	for _, v := range r.Violations {
		switch v.Code {
		case problem.CodeSummaryEditRequired, problem.CodeHandoffRequired:
			out = append(out, problem.New(v.Code, v.Detail, ""))
			continue
		case problem.CodeWIPLimitReached:
			out = append(out, problem.New(v.Code, v.Detail, "").With("wip", r.WIP))
			continue
		case problem.CodeBlocked:
		default:
			continue
		}
		switch v.Field {
		case "waits":
			out = append(out, problem.Blocked(v.Detail, r.Blocked))
		default:
			p := problem.New(problem.CodeBlocked, v.Detail,
				"Resolve or close what is still open, then resend; nothing was changed.")
			out = append(out, p.With("open", r.Open))
		}
	}
	return out
}

// needsText says what a move is missing: "2 fields", "a reason", "1 field
// and a reason".
func needsText(missing []problem.Violation) string {
	fields, reason := 0, false
	for _, v := range missing {
		if v.Field == "reason" {
			reason = true
		} else {
			fields++
		}
	}
	switch {
	case fields == 0:
		return "a reason"
	case !reason:
		return count(fields, "field", "fields")
	}
	return count(fields, "field", "fields") + " and a reason"
}

func resendText(n int) string {
	switch n {
	case 1:
		return "Resend once with it."
	case 2:
		return "Resend once with both."
	}
	return fmt.Sprintf("Resend once with all %d.", n)
}
