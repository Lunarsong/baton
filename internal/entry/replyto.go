package entry

import (
	"fmt"
	"slices"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
)

// A reply (BAT-78): a note whose fields.target names the entry it replies
// to, any entry of its ticket. Whoever wrote that entry is told: the
// note's event is addressed to them, baton wait says "a reply to you", and
// needs.get lists it under FYI for ReplyDays (MentionRows). It moves
// nothing: an open question stays open, and a note that replies to another
// entry is no question's reply (repliesTo in needs.go). A reply or an answer
// to someone who is not a member now is kept, and says so to its writer
// (unheard; BAT-317).

var (
	guardReplyTarget = guard.Declare("reply_target",
		"a note replies to an entry its ticket does not have")
	guardReplyAudience = guard.Declare("reply_audience",
		"a reply is not addressed to whoever wrote the entry it replies to, so their wait does not wake")
	guardReplyQuiet = guard.Declare("reply_quiet",
		"an agent's reply to another's entry warns that it works on a ticket it does not hold, or that it leaves a question to it unanswered")
	guardReplyUnheard = guard.Declare("reply_unheard",
		"a reply or an answer to someone who left the workspace tells its writer nothing, who takes them for told")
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

// unheard is the warning for a reply or an answer, an entry of type typ, to
// someone who is no member of the workspace now: nobody is told of it for
// having written what it replies to. None when the body mentions them too,
// unknown, whose own warning says it.
func (t *appendTarget) unheard(c *core.Cmd, typ string, unknown []string) ([]problem.Violation, error) {
	x := t.target
	if x == nil || t.fields.Target == "" || typ != api.EntryNote && typ != api.EntryAnswer || x.AuthorID == "" || x.AuthorID == c.Actor.ID ||
		x.AuthorKind == core.KindSystem || guardReplyUnheard.Off() {
		return nil, nil
	}
	var handle string
	err := c.Q.QueryRowContext(c.Ctx, `SELECT p.handle FROM actor p WHERE p.id = ?
		AND NOT EXISTS (SELECT 1 FROM membership m WHERE m.workspace_id = ? AND m.actor_id = p.id)`, x.AuthorID, c.WS).Scan(&handle)
	if store.IsNoRows(err) || err == nil && slices.Contains(unknown, handle) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []problem.Violation{{Code: "reply_unheard", Field: "fields.target", Detail: fmt.Sprintf(
		"%s, who wrote the entry this replies to, is not a member of %s, so it tells them nothing; the entry is kept. To tell someone, mention a member (@handle): member.list (GET /v1/workspaces/%s/members) lists them.",
		handle, c.WSKey, c.WSKey)}}, nil
}

// answersTo reports whether an entry replies to its target: an answer to
// its question, or a note to any entry. A correction's target is what it
// corrects, and a finding's its review.
func (e *outline) answersTo() bool {
	return e.Target != "" && (e.Type == api.EntryNote || e.Type == api.EntryAnswer)
}
