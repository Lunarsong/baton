// Package decision holds decision requests (design 8; appendix A2, A6;
// slice 2b plan): raising, amending, withdrawing and reopening them;
// answering them within the effective authority, alone or in a batch;
// recording and reclassifying them; the deadline job; and the decisions
// block of a ticket's current-state view. Answers are insert-only and a
// human's words are stored byte for byte.
//
// It imports internal/ticket, internal/entry and internal/wait, never the
// reverse: it opens and closes decision waits through wait.Add,
// wait.Satisfy and wait.Cancel; writes decision entries through
// entry.AppendDecision and entry.SetDecisionEntries; and its Module's
// Provide registers the DecisionSource through which the ticket package
// reads the decisions block. internal/app registers this module after
// wait's, and refuses to start without the source.
package decision

import (
	"time"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/registry"
	"baton/internal/ticket"
	"baton/internal/wait"
)

// Id prefixes (appendix E): a decision's d_, an answer's da_.
const (
	IDPrefix       = "d"
	AnswerIDPrefix = "da"
)

// DeadlineTick is how often the deadline job looks for due decisions: a
// server constant (ruling R46). Each due decision is then its own
// command, run as the system actor, which re-checks it under the lock
// (ruling R48).
const DeadlineTick = 5 * time.Second

// TakeFor is how long decision.take marks a decision as being answered
// (ruling R46).
const TakeFor = time.Duration(api.DecisionTakeMs) * time.Millisecond

// JobName is the deadline job's name, which a test world runs by name.
const JobName = "decision.deadline"

// Module returns the package's plug-in for internal/app. Its Provide
// registers the ticket package's decision source, the function that makes
// a decision moot when the last ticket it blocked closes, and how a
// decision wait names its decision and who owes it.
func Module() deps.Module {
	return deps.Module{
		Name: "decision",
		Provide: func(*deps.Deps) {
			ticket.UseDecisions(source{})
			registerMoot()
			wait.OwedFor(wait.KindDecision, owing)
		},
		Bind:  bind,
		Start: start,
		Jobs: func(d deps.Deps) []deps.Job {
			return []deps.Job{{Name: JobName, Every: DeadlineTick, Run: deadlineJob(d)}}
		},
		Checks: Checks(),
	}
}

func bind(r *registry.Registry, _ deps.Deps) {
	core.BindWrite(r, "decision.raise", raiseHandler())
	core.BindWrite(r, "decision.amend", amendHandler())
	core.BindWrite(r, "decision.withdraw", withdrawHandler())
	core.BindWrite(r, "decision.reopen", reopenHandler())
	core.BindWrite(r, "decision.answer", answerHandler())
	core.BindWrite(r, "decision.record", recordHandler())
	core.BindWrite(r, "decision.record_own", recordOwnHandler())
	core.BindWrite(r, "decision.reclassify", reclassifyHandler())
	core.BindWrite(r, "decision.take", takeHandler())
	core.BindWrite(r, "decision.share", shareHandler())
	core.BindWrite(r, "decision.lean", leanHandler())
	core.BindRead(r, "decision.get", getDecision)
	core.BindRead(r, "decision.list", listDecisions)
	if _, ok := r.Spec("decision.deadline"); ok {
		core.BindWrite(r, "decision.deadline", deadlineHandler())
	}
}

// registered keeps Provide from registering the moot function twice when
// a process builds more than one app (the tests).
var registered = make(chan struct{}, 1)

func registerMoot() {
	select {
	case registered <- struct{}{}:
		wait.OnCancelled(wait.KindDecision, moot)
	default:
	}
}
