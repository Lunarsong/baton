package ticket

import (
	"fmt"

	"baton/internal/core"
	"baton/internal/problem"
)

// The agent-check warnings' bounds (R299, R307): a write gives at most
// AskWarningsMax agent-check warnings, answer_as_note first and then
// ask_as_question's (R306), and a reply's agent-check
// warnings come to at most AgentWarningsBudget bytes in all. A fix has no
// length limit of its own: its command holds the asking sentence as the
// warning gives it. The warnings are sent after the fitted reply, as
// bare_attachment is, and fitted only once the write is kept: a refusal
// counts every check that failed (AgentChecked).
const (
	AskWarningsMax      = 3
	AgentWarningsBudget = 1024
	// askQuoteMax is the asking sentence as the warning quotes it.
	askQuoteMax = 80
)

// FitAgentWarnings fits a reply's agent-check warnings: at most most of
// them, then those after the first left out from the last while they come
// to over AgentWarningsBudget bytes, the last kept saying how many more
// were found; then, only if the first alone is still over, its detail is
// cut to what is left.
func FitAgentWarnings(vs []problem.Violation, most int) []problem.Violation {
	if len(vs) == 0 {
		return vs
	}
	fit := func(n int) []problem.Violation {
		out := append([]problem.Violation(nil), vs[:n]...)
		if left := len(vs) - n; left > 0 {
			out[n-1].Detail += fmt.Sprintf(" %d more found there; they show once these are fixed.", left)
		}
		return out
	}
	n := min(len(vs), most)
	out := fit(n)
	for n > 1 && core.EncodedLen(out) > AgentWarningsBudget {
		n--
		out = fit(n)
	}
	for m := core.EncodedLen(out[0].Detail) - 2; m > 0 && core.EncodedLen(out) > AgentWarningsBudget; {
		m -= core.EncodedLen(out) - AgentWarningsBudget
		out[0].Detail = core.CutSent(out[0].Detail, m)
	}
	return out
}
