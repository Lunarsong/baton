package decision

import (
	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
)

// The budgets of slice 2b (slice 2b plan, section 5; rulings R44 and 7).
const (
	// AckBudget bounds every decision write's acknowledgement (ruling
	// R44); its lists give AckList keys and a count.
	AckBudget = api.DecisionAckMax
	AckList   = api.DecisionAckListMax
	// NameBytes is what an acknowledgement or a row cuts a name to once it
	// must: a handle, a host label, a role.
	NameBytes = core.NameBytes
)

var guardDecisionFit = guard.Declare("decision_fit",
	"decision acknowledgements, rows, cards and refusals are sent whole, whatever their size")

func size(v any) int { return core.EncodedLen(v) }

// cutName cuts a name to NameBytes once a budget calls for it.
func cutName(s *string) { *s, _ = core.CutText(*s, NameBytes) }

// capList keeps at most n entries of a list, returning how many there
// were.
func capList[T any](list *[]T, n int) int {
	all := len(*list)
	if all > n {
		*list = (*list)[:n]
	}
	return all
}

// shrink drops a list's last entries while the value is over budget.
func shrink[T any](list *[]T, over func() bool) {
	for over() && len(*list) > 0 {
		*list = (*list)[:len(*list)-1]
	}
}

func cutRef(r *api.DecisionRef) {
	cutName(&r.Kind)
	cutName(&r.RatifiedBy)
}

// fitRaise fits a raise's acknowledgement to AckBudget: the waits it
// created to AckList, counted; then fewer while over budget; then the
// changed kinds' names.
func fitRaise(out *api.DecisionRaiseOut) {
	out.WaitsCreatedCount = capList(&out.WaitsCreated, AckList)
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(out) > AckBudget }
	shrink(&out.WaitsCreated, over)
	if over() {
		cutRef(&out.Decision)
		for i := range out.Changed {
			cutName(&out.Changed[i].Sent)
			cutName(&out.Changed[i].Stored)
		}
	}
	fitWarnings(&out.Warnings, over)
}

// fitWarnings fits a write's picture warnings last: each one's detail
// left out, from the last, then the warnings, while over budget; a
// warning's code and field still say what does not line up.
func fitWarnings(ws *[]problem.Violation, over func() bool) {
	for i := len(*ws) - 1; i >= 0 && over(); i-- {
		(*ws)[i].Detail = ""
	}
	shrink(ws, over)
}

// fitAmend fits an amendment's acknowledgement.
func fitAmend(out *api.DecisionAmendOut) {
	out.WaitsCreatedCount = capList(&out.WaitsCreated, AckList)
	out.WaitsCancelledCount = capList(&out.WaitsCancelled, AckList)
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(out) > AckBudget }
	for over() && (len(out.WaitsCreated) > 0 || len(out.WaitsCancelled) > 0) {
		if len(out.WaitsCreated) >= len(out.WaitsCancelled) {
			out.WaitsCreated = out.WaitsCreated[:len(out.WaitsCreated)-1]
		} else {
			out.WaitsCancelled = out.WaitsCancelled[:len(out.WaitsCancelled)-1]
		}
	}
	if over() {
		cutRef(&out.Decision)
	}
	fitWarnings(&out.Warnings, over)
}

// fitWithdraw fits a withdrawal's acknowledgement.
func fitWithdraw(out *api.DecisionWithdrawOut) {
	out.WaitsCancelledCount = capList(&out.WaitsCancelled, AckList)
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(out) > AckBudget }
	shrink(&out.WaitsCancelled, over)
	if over() {
		cutRef(&out.Decision)
	}
}

// fitReopen fits a reopening's acknowledgement.
func fitReopen(out *api.DecisionReopenOut) {
	out.WaitsCreatedCount = capList(&out.WaitsCreated, AckList)
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(out) > AckBudget }
	shrink(&out.WaitsCreated, over)
	if over() {
		cutRef(&out.Decision)
	}
}

// fitAnswer fits an answer's acknowledgement: its lists to AckList,
// counted; then, while over budget, fewer entries, fewer tickets, the
// answerer's names cut, and last the answerer left out (the answer's id
// names it, and decision.get shows it whole).
func fitAnswer(out *api.DecisionAnswerOut) {
	out.UnblockedCount = capList(&out.Unblocked, AckList)
	out.EntriesCreatedCount = capList(&out.EntriesCreated, AckList)
	if len(out.Overridden) > AckList {
		out.Overridden = out.Overridden[:AckList]
	}
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(out) > AckBudget }
	shrink(&out.EntriesCreated, over)
	shrink(&out.Unblocked, over)
	if over() && out.AnsweredBy != nil {
		a := *out.AnsweredBy
		cutName(&a.Handle)
		cutName(&a.HostLabel)
		cutName(&a.Role)
		out.AnsweredBy = &a
	}
	if over() {
		cutRef(&out.Decision)
	}
	shrink(&out.Overridden, over)
	if over() {
		out.AnsweredBy = nil
	}
}

// fitRecord fits a record's acknowledgement.
func fitRecord(out *api.DecisionRecordOut) {
	out.EntriesCreatedCount = capList(&out.EntriesCreated, AckList)
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(out) > AckBudget }
	shrink(&out.EntriesCreated, over)
	if over() {
		cutRef(&out.Decision)
	}
	fitWarnings(&out.Warnings, over)
}

// fitReclassify fits a reclassification's acknowledgement.
func fitReclassify(out *api.DecisionReclassifyOut) {
	out.WaitsCreatedCount = capList(&out.WaitsCreated, AckList)
	if guardDecisionFit.Off() {
		return
	}
	over := func() bool { return size(out) > AckBudget }
	shrink(&out.WaitsCreated, over)
	if over() {
		cutRef(&out.Decision)
		if out.Successor != nil {
			s := *out.Successor
			cutRef(&s)
			out.Successor = &s
		}
	}
}
