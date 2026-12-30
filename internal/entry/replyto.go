package entry

import (
	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
)

// A reply (BAT-78): a note whose fields.target names the entry it replies
// to, any entry of its ticket. Whoever wrote that entry is told: the
// note's event is addressed to them, baton wait says "a reply to you", and
// needs.get lists it under FYI for ReplyDays (MentionRows). It moves
// nothing: an open question stays open, and a note that replies to another
// entry is no question's reply (repliesTo in needs.go).

var (
	guardReplyTarget = guard.Declare("reply_target",
		"a note replies to an entry its ticket does not have")
	guardReplyAudience = guard.Declare("reply_audience",
		"a reply is not addressed to whoever wrote the entry it replies to, so their wait does not wake")
	guardReplyQuiet = guard.Declare("reply_quiet",
		"an agent's reply to another's entry warns that it works on a ticket it does not hold, or that it leaves a question to it unanswered")
	guardFyiReplied = guard.Declare("fyi_replied",
		"needs.get lists no reply to an entry its reader wrote")
	guardReplyAimed = guard.Declare("asked_reply_aimed",
		"a note that replies to another entry shows as the reply to an open question on its ticket")
	guardLatestAimed = guard.Declare("latest_aimed",
		"a question's row offers its reader's own note that replies to another entry, to mark it answered with")
)

// repliesTo is the party a note replies to: whoever wrote the entry its
// target names, none for one's own entry or the server's.
func (t *appendTarget) repliesTo(c *core.Cmd) []string {
	x := t.target
	if t.fields.Target == "" || x == nil || x.AuthorID == "" || x.AuthorID == c.Actor.ID || x.AuthorKind == core.KindSystem {
		return nil
	}
	return []string{core.AudienceActor + x.AuthorID}
}

// answersTo reports whether an entry replies to its target: an answer to
// its question, or a note to any entry. A correction's target is what it
// corrects, and a finding's its review.
func (e *entry) answersTo() bool {
	return e.Target != "" && (e.Type == api.EntryNote || e.Type == api.EntryAnswer)
}
