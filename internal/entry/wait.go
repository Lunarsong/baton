package entry

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/wait"
)

// Question waits (appendix A5; slice 2c plan, section 2): a ticket waits on
// an open question that names its addressee, owed by that addressee, until
// an answer by the addressee closes the question, which satisfies its
// waits in the same command; a reply does not. Withdrawing or superseding
// the question cancels them. This package registers how a question wait's
// target is checked and who owes it, so the wait package never reads
// entries itself.

// The reasons a question's end cancels its waits with, and the reason a
// question closed with its ticket closes them with (R209), which the
// ticket's reopen opens again.
const (
	ReasonQuestionWithdrawn  = "question withdrawn"
	ReasonQuestionSuperseded = "question superseded"
	ReasonQuestionClosed     = "question closed with its ticket"
)

// registerQuestionWaits registers the question wait's target resolver and
// who owes it.
func registerQuestionWaits() {
	wait.TargetFor(wait.KindQuestion, questionTarget)
	wait.OwedFor(wait.KindQuestion, owingQuestion)
}

// questionTarget accepts an open question of the workspace that names its
// addressee, by its entry id (422 invalid_reference otherwise: "address the
// question first").
func questionTarget(c *core.Cmd, id string) (string, error) {
	e, err := scanMeta(c.Q.QueryRowContext(c.Ctx, "SELECT "+metaColumns+" FROM entry en WHERE en.workspace_id = ? AND en.id = ?", c.WS, id))
	if store.IsNoRows(err) {
		return "", problem.InvalidReference(fmt.Sprintf("%s is no entry of %s.", id, c.WSKey),
			"Name an open question by its entry id: entry.list (?type=question&state=open) lists them.")
	}
	if err != nil {
		return "", err
	}
	switch {
	case e.Type != api.EntryQuestion:
		return "", problem.InvalidReference(fmt.Sprintf("%s is %s entry; a question wait waits on a question.", id, core.Article(e.Type)),
			"Name an open question by its entry id.")
	case e.State != api.EntryOpen:
		return "", problem.InvalidReference(fmt.Sprintf("Question %s is %s already; only an open question can be waited on.", id, e.State),
			"Nothing to wait on: entry.get names how it closed.")
	case e.Addressee == "":
		return "", problem.InvalidReference(fmt.Sprintf("Question %s names no addressee, so who owes its answer may change.", id),
			"Address the question first: ask it again with fields.addressee, then wait on that one.")
	}
	return e.ID, nil
}

// owingQuestion names a question wait by its question's entry id, owed by
// the question's addressee.
func owingQuestion(ctx context.Context, q store.Queryer, ws int64, targets []string) (map[string]wait.Named, error) {
	out := map[string]wait.Named{}
	for _, id := range targets {
		var addr string
		err := q.QueryRowContext(ctx, "SELECT COALESCE(addressee, '') FROM entry WHERE workspace_id = ? AND id = ?", ws, id).Scan(&addr)
		if store.IsNoRows(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		by, err := wait.PartyOf(ctx, q, ws, addr)
		if err != nil {
			return nil, err
		}
		// Only a person answers a question to a person or to any human.
		human := addr == "any_human"
		if !human && !strings.HasPrefix(addr, "role:") {
			var kind string
			err := q.QueryRowContext(ctx, "SELECT kind FROM actor WHERE handle = ?", addr).Scan(&kind)
			if err != nil && !store.IsNoRows(err) {
				return nil, err
			}
			human = kind == core.KindHuman
		}
		out[id] = wait.Named{Name: id, By: by, HumanOnly: human}
	}
	return out, nil
}

// questionMoved closes a question's waits as the question closes: an
// answer satisfies them, by the event seq; a withdrawal or supersession
// cancels them.
func questionMoved(c *core.Cmd, questionID, to string, seq int64) error {
	if guardQuestionWait.Off() {
		return nil
	}
	switch to {
	case api.EntryAnswered:
		_, err := wait.SatisfyBy(c, wait.KindQuestion, questionID, seq)
		return err
	case api.EntryOpen:
		// An answered question taken back: the waits its answer
		// satisfied open again with it.
		_, err := wait.Reopen(c, wait.KindQuestion, questionID)
		return err
	case api.EntryWithdrawn:
		_, err := wait.Cancel(c, wait.KindQuestion, questionID, nil, ReasonQuestionWithdrawn)
		return err
	case api.EntrySuperseded:
		_, err := wait.Cancel(c, wait.KindQuestion, questionID, nil, ReasonQuestionSuperseded)
		return err
	}
	return nil
}

// appendAudience addresses an entry beyond its ticket's assignees (A9): a
// question to its addressee (an actor, a role or any_human), or, when it
// names no one, to the coordinators it goes to (unnamedAudience), an
// answer to the question's asker, a note that names the entry it replies to
// (fields.target) to that entry's writer, and a correction to whoever the
// entry it corrects was for (correctedAudience).
func appendAudience(c *core.Cmd, typ string, t *appendTarget) ([]string, error) {
	switch {
	case typ == api.EntryQuestion && t.fields.Addressee != "":
		return partyOf(c, t.fields.Addressee)
	case typ == api.EntryQuestion:
		return unnamedAudience(t.asks), nil
	case typ == api.EntryAnswer && t.target != nil && t.target.Type == api.EntryQuestion && t.target.AuthorID != "":
		return []string{core.AudienceActor + t.target.AuthorID}, nil
	case typ == api.EntryNote && !guardReplyAudience.Off():
		return t.repliesTo(c), nil
	case typ == api.EntryCorrection:
		return correctedAudience(c, t.target)
	}
	return nil, nil
}

var guardReopenedAudience = guard.Declare("reopened_audience",
	"a question open again tells the one it is asked of nothing: no wake, while its needs.get lists it")

// reopenedAudience is whom an entry open again is told to: for a question
// the one it is asked of, as when it was asked (appendAudience), but not
// the one who opens it again.
func reopenedAudience(c *core.Cmd, e *entry, pl *stateSetPayload) ([]string, error) {
	if e.Type != api.EntryQuestion || guardReopenedAudience.Off() {
		return nil, nil
	}
	if e.Addressee == "" {
		x := &openQuestion{ws: c.WS, id: e.ID, ticketID: e.TicketID, author: e.AuthorID, authorKind: e.AuthorKind, createdAt: e.CreatedAt}
		if err := unnamed(c.Ctx, c.Q, []*openQuestion{x}); err != nil {
			return nil, err
		}
		x.to = slices.DeleteFunc(x.to, func(r recipient) bool { return r.id == c.Actor.ID })
		pl.GoesTo = x.coordinators()
		return unnamedAudience(x), nil
	}
	to, err := partyOf(c, e.Addressee)
	if err != nil || slices.Contains(to, core.AudienceActor+c.Actor.ID) {
		return nil, err
	}
	return to, nil
}

// partyOf is an addressee as an audience names it: role:<label> and
// any_human as they are, a member's handle as actor:<id>.
func partyOf(c *core.Cmd, addr string) ([]string, error) {
	if addr == "any_human" || strings.HasPrefix(addr, "role:") {
		return []string{addr}, nil
	}
	var id string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT p.id FROM membership m JOIN actor p ON p.id = m.actor_id WHERE m.workspace_id = ? AND p.handle = ?`,
		c.WS, addr).Scan(&id)
	if store.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []string{core.AudienceActor + id}, nil
}
