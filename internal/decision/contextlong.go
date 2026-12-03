package decision

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
)

// A long context (R466, R467). A decision.raise, and a decision.amend that
// leaves the context, whose context passes ContextLongMax characters as
// read (without Markdown's marks or its pictures' references) answers with
// a context_long warning on fields.context, a person's write as well as an
// agent's. Its detail says to keep the context to why it is asked and what
// each choice changes for the one deciding, in plain words, with the
// details in a document or the ticket. It never refuses: like question_cut
// it comes after the fitted reply, whole.

var (
	guardContextLong = guard.Declare("decision_context_long",
		"a decision whose context passes 600 characters as read carries no context_long warning")
	guardContextLongAsRead = guard.Declare("decision_context_long_as_read",
		"context_long counts Markdown's marks and the pictures' references as characters read")
)

// WarnContextLong is the warning of a decision whose context is long.
const WarnContextLong = "context_long"

// ContextLongMax is how many characters of context, as read, a decision
// holds before context_long.
const ContextLongMax = 600

// ContextRule is the writing rule for a decision's context (R466, R467),
// which context_missing's fix and context_long's detail both give.
const ContextRule = "why it is asked and what each choice changes for the person deciding, in plain words, with no private labels " +
	"(step numbers, review names) unless you say what they are; put the details in a doc or on the ticket, and link it " +
	"(Writing the context, in Baton's README)"

// ContextLongDetail is context_long's detail for a context of n
// characters as read.
func ContextLongDetail(n int) string {
	return fmt.Sprintf("The context is %s characters as read; a person takes in about %d at a glance. Keep it to %s. "+
		"It was kept as written; decision.amend changes it.", thousands(n), ContextLongMax, ContextRule)
}

// thousands writes n, below a million, with a comma before its thousands.
func thousands(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	return fmt.Sprintf("%d,%03d", n/1000, n%1000)
}

// contextLong is the context_long warning of a decision whose context, as
// stored, is ctx, or nil.
func contextLong(c *core.Cmd, ctx string) []problem.Violation {
	if guardContextLong.Off() {
		return nil
	}
	n := mdref.ReadLength(ctx)
	if guardContextLongAsRead.Off() {
		n = utf8.RuneCountInString(ctx)
	}
	if n <= ContextLongMax {
		return nil
	}
	return []problem.Violation{{Code: WarnContextLong, Field: "fields.context", Detail: ContextLongDetail(n)}}
}
