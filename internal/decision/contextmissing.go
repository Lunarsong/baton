package decision

import (
	"strings"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// A decision with no context (BAT-120). An agent's decision.raise, and an
// agent's decision.amend that leaves the context empty, answer with a
// context_missing warning on fields.context whose detail says what the
// context holds. It never refuses: like question_cut it comes after the
// fitted reply, whole, and never passes through ticket.AgentChecked, whose
// refuse setting would make it a 422 and whose counts are the agent checks
// that setting refuses. A person's write is not warned.

var guardContextMissing = guard.Declare("decision_context_missing",
	"an agent's decision raised, or amended, with an empty context carries no context_missing warning")

// WarnContextMissing is the warning of an agent's decision with no context.
const WarnContextMissing = "context_missing"

// ContextFix is context_missing's fix: the writing rule (R466, R467).
const ContextFix = "Fill fields.context (Markdown, about 600 characters as read): " + ContextRule + "."

// contextMissing is the context_missing warning of an agent's decision
// whose context, as stored, is ctx, or nil.
func contextMissing(c *core.Cmd, ctx string) []problem.Violation {
	if guardContextMissing.Off() || c.Actor == nil || c.Actor.Kind != core.KindAgent || strings.TrimSpace(ctx) != "" {
		return nil
	}
	return []problem.Violation{{Code: WarnContextMissing, Field: "fields.context", Detail: "The context is empty. " + ContextFix}}
}
