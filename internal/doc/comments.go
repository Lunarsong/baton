package doc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
)

// Comments, the document's agent and a person's comments view (design-docs
// plan, sections 2 and 4; appendix A2; BAT-D47): doc.comment, its resolve
// and reopen, doc.agent.set and doc.prefs. A comment sits on a section of
// the current version, with a quote of its words; reply_to makes a thread,
// and a thread is resolved and reopened by its first comment. An agent's
// comment is checked for ask_as_question as an entry is (R316 E), and an
// @handle naming a member of the workspace reaches that member's FYI
// (R316 F): the comment records it and its event is addressed to them.

var (
	guardCommentAgentCheck = guard.Declare("doc_comment_agent_check",
		"an agent's document comment that asks a person is kept unchecked: no agent_check row, and agent_checks: refuse does not refuse it")
	guardMention = guard.Declare("doc_mention",
		"a document comment's @handle reaches no FYI: the mention is not recorded and the comment's event is not addressed to the member")
)

// commentObject is the object type of a comment's events: a redaction of
// a comment finds the events that carry its body by its id.
const commentObject = "document_comment"

var (
	comment  = commentDoc()
	resolve  = threadState(true, func(in *api.DocCommentStateIn) api.DocCommentStateIn { return *in })
	reopen   = threadState(false, func(in *api.DocCommentReopenIn) api.DocCommentStateIn { return api.DocCommentStateIn(*in) })
	agentSet = setAgent()
)

// commentT is a comment's document and section as the write loads them,
// and for a reply its thread's first comment: resolved, at its version.
type commentT struct {
	d        *docRow
	cur      *versionRow
	section  string
	replyTo  string
	resolved bool
	version  int64
}

// loadComment loads the document named by key, under the lock.
func loadComment(c *core.Cmd, key string) (*commentT, error) {
	d, err := loadDoc(c.Ctx, c.Q, c.WS, c.WSKey, key)
	if err != nil {
		return nil, err
	}
	c.SetTarget(objectType, d.TicketID, key)
	cur, err := loadVersion(c.Ctx, c.Q, d, d.Current)
	return &commentT{d: d, cur: cur}, err
}

func commentDoc() core.Write[api.DocCommentIn, commentT, api.DocCommentOut] {
	return core.Write[api.DocCommentIn, commentT, api.DocCommentOut]{
		Load: func(c *core.Cmd, in *api.DocCommentIn) (*commentT, error) {
			t, err := loadComment(c, in.Doc)
			if err != nil || in.Body.ReplyTo == "" {
				return t, err
			}
			// A reply joins its thread: the thread's first comment, on
			// that comment's section.
			var parent, section string
			err = c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(reply_to, ''), section_id FROM document_comment
				WHERE workspace_id = ? AND ticket_id = ? AND id = ?`, c.WS, t.d.TicketID, in.Body.ReplyTo).Scan(&parent, &section)
			if store.IsNoRows(err) {
				return nil, problem.NotFound(fmt.Sprintf("Comment %s on %s", in.Body.ReplyTo, in.Doc))
			}
			if err != nil {
				return nil, err
			}
			t.replyTo, t.section = in.Body.ReplyTo, section
			if parent != "" {
				t.replyTo = parent
			}
			err = c.Q.QueryRowContext(c.Ctx, `SELECT resolved_seq IS NOT NULL, version FROM document_comment
				WHERE workspace_id = ? AND id = ?`, c.WS, t.replyTo).Scan(&t.resolved, &t.version)
			return t, err
		},
		Rules: func(c *core.Cmd, in *api.DocCommentIn, t *commentT, v *core.Violations) {
			if t.section != "" && t.section != in.Body.Section {
				v.Add(problem.Validation("section", fmt.Sprintf("%s's thread is on section %s, not %s: a reply is on its thread's section.",
					in.Body.ReplyTo, t.section, in.Body.Section)))
				return
			}
			for _, s := range t.cur.Sections {
				if s.ID == in.Body.Section {
					return
				}
			}
			p := problem.New(problem.CodeDocSectionUnknown, fmt.Sprintf("%s version %d has no section %s.", in.Doc, t.d.Current, in.Body.Section), "")
			p.Field = "section"
			v.Add(p)
		},
		Apply: func(c *core.Cmd, in *api.DocCommentIn, t *commentT) (*api.DocCommentOut, error) {
			id := clock.NewID("dc")
			// An agent's comment is checked as an entry is (R316 E): kept
			// with its ask_as_question recorded in agent_check against the
			// document's ticket and in the answer's warnings (R329), or
			// refused where agent_checks is refuse.
			var warnings []problem.Violation
			if c.Actor.Kind == core.KindAgent && !guardCommentAgentCheck.Off() {
				vs, err := ticket.AskWarning(c, t.d.TicketID, t.d.Key, []ticket.BareText{{Field: "body", Text: in.Body.Text, Plain: true}}, "")
				if err != nil {
					return nil, err
				}
				if warnings, err = ticket.AgentChecked(c, vs, "doc_comment", id, t.d.TicketID); err != nil {
					return nil, err
				}
			}
			ids, handles, unknown, err := mentioned(c, in.Body.Text)
			if err != nil {
				return nil, err
			}
			warnings = append(warnings, ticket.UnknownMentionWarning(c.WSKey, "body", "comment", unknown)...)
			var aud []string
			for _, a := range ids {
				aud = append(aud, core.AudienceActor+a)
			}
			var reply, quote any
			if t.replyTo != "" {
				reply = t.replyTo
			}
			if in.Body.Quote != "" {
				quote = in.Body.Quote
			}
			seq, err := c.Emit(core.EventIn{Type: "doc.commented", ObjectType: commentObject, ObjectID: id, VersionAfter: 1,
				TicketIDs: []string{t.d.TicketID}, Audience: aud,
				Payload: map[string]any{"doc": t.d.Key, "id": id, "section": in.Body.Section, "reply_to": t.replyTo,
					"quote": in.Body.Quote, "body": in.Body.Text, "mentions": handles}})
			if err != nil {
				return nil, err
			}
			by := c.Actor.ID
			if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO document_comment (id, workspace_id, ticket_id, section_id, reply_to, on_version,
				quote, body, actor_id, created_seq, version, created_at, created_by, updated_at, updated_by)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, ?)`,
				id, c.WS, t.d.TicketID, in.Body.Section, reply, t.d.Current, quote, in.Body.Text, by, seq, c.Now, by, c.Now, by); err != nil {
				return nil, err
			}
			for _, a := range ids {
				if _, err := c.Q.ExecContext(c.Ctx, "INSERT INTO document_comment_mention (workspace_id, comment_id, actor_id) VALUES (?, ?, ?)",
					c.WS, id, a); err != nil {
					return nil, err
				}
			}
			last := seq
			if t.resolved {
				// A reply to a resolved thread reopens it (R329), so a
				// person sees the reply as open.
				if last, err = setThread(c, t.d, t.replyTo, t.version, false); err != nil {
					return nil, err
				}
			}
			return &api.DocCommentOut{ID: id, EventSeq: seq, Warnings: warnings}, ticket.Touch(c, t.d.TicketID, last, false)
		},
	}
}

// mentioned is a comment's mentions (R316 F): the members of the workspace
// its @handles name, by id and handle, the author left out. A comment is
// plain text (R390), so a handle between backticks names a member too, as
// the web links it. A handle that names no member stays text.
func mentioned(c *core.Cmd, body string) (ids, handles, unknown []string, err error) {
	names := mdref.PlainMentions(body)
	if len(names) == 0 || guardMention.Off() {
		return nil, nil, nil, nil
	}
	args := []any{c.WS}
	for _, h := range names {
		args = append(args, h)
	}
	rows, err := c.Q.QueryContext(c.Ctx, `SELECT p.handle, p.id FROM membership m JOIN actor p ON p.id = m.actor_id
		WHERE m.workspace_id = ? AND p.handle IN (?`+strings.Repeat(", ?", len(names)-1)+`)`, args...)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	byHandle := map[string]string{}
	for rows.Next() {
		var h, id string
		if err := rows.Scan(&h, &id); err != nil {
			return nil, nil, nil, err
		}
		byHandle[h] = id
	}
	for _, h := range names {
		id, ok := byHandle[h]
		switch {
		case !ok:
			unknown = append(unknown, h)
		case id != c.Actor.ID:
			ids, handles = append(ids, id), append(handles, h)
		}
	}
	return ids, handles, unknown, rows.Err()
}

// threadState is doc.comment.resolve (resolved true) and
// doc.comment.reopen: a thread, named by its first comment, is resolved
// or reopened, and doing either twice is request_closed.
func threadState[I any](resolved bool, of func(*I) api.DocCommentStateIn) core.Write[I, commentT, api.DocCommentOut] {
	word := "open"
	if resolved {
		word = "resolved"
	}
	return core.Write[I, commentT, api.DocCommentOut]{
		Load: func(c *core.Cmd, raw *I) (*commentT, error) {
			in := of(raw)
			d, err := loadDoc(c.Ctx, c.Q, c.WS, c.WSKey, in.Doc)
			if err != nil {
				return nil, err
			}
			c.SetTarget(commentObject, in.ID, in.ID)
			return &commentT{d: d}, nil
		},
		Apply: func(c *core.Cmd, raw *I, t *commentT) (*api.DocCommentOut, error) {
			in := of(raw)
			var version int64
			var done bool
			err := c.Q.QueryRowContext(c.Ctx, `SELECT version, resolved_seq IS NOT NULL FROM document_comment
				WHERE workspace_id = ? AND ticket_id = ? AND id = ? AND reply_to IS NULL`, c.WS, t.d.TicketID, in.ID).Scan(&version, &done)
			if store.IsNoRows(err) {
				return nil, problem.NotFound(fmt.Sprintf("Comment thread %s on %s", in.ID, in.Doc))
			}
			if err != nil {
				return nil, err
			}
			if done == resolved {
				return nil, problem.RequestClosed(fmt.Sprintf("The thread %s on %s is %s already.", in.ID, in.Doc, word), word)
			}
			seq, err := setThread(c, t.d, in.ID, version, resolved)
			if err != nil {
				return nil, err
			}
			return &api.DocCommentOut{ID: in.ID, EventSeq: seq}, ticket.Touch(c, t.d.TicketID, seq, false)
		},
	}
}

// setThread resolves or reopens the thread whose first comment is id, at
// its version: doc.comment_resolved or doc.comment_reopened, and the row.
func setThread(c *core.Cmd, d *docRow, id string, version int64, resolved bool) (int64, error) {
	evType := "doc.comment_reopened"
	if resolved {
		evType = "doc.comment_resolved"
	}
	seq, err := c.Emit(core.EventIn{Type: evType, ObjectType: commentObject, ObjectID: id, VersionAfter: version + 1,
		TicketIDs: []string{d.TicketID}, Payload: map[string]any{"doc": d.Key, "id": id}})
	if err != nil {
		return 0, err
	}
	var at, by any
	if resolved {
		at, by = seq, c.Actor.ID
	}
	_, err = c.Q.ExecContext(c.Ctx, `UPDATE document_comment SET resolved_seq = ?, resolved_by = ?, version = version + 1,
		updated_at = ?, updated_by = ? WHERE workspace_id = ? AND id = ?`, at, by, c.Now, c.Actor.ID, c.WS, id)
	return seq, err
}

// setAgent is doc.agent.set: a person on the web names the document's
// agent, an agent member of the workspace, or none (appendix A2).
func setAgent() core.Write[api.DocAgentSetIn, commentT, api.DocAck] {
	return core.Write[api.DocAgentSetIn, commentT, api.DocAck]{
		Load: func(c *core.Cmd, in *api.DocAgentSetIn) (*commentT, error) { return loadComment(c, in.Doc) },
		Apply: func(c *core.Cmd, in *api.DocAgentSetIn, t *commentT) (*api.DocAck, error) {
			var agent any
			if h := in.Body.Agent; h != "" {
				var id, kind string
				err := c.Q.QueryRowContext(c.Ctx, `SELECT a.id, a.kind FROM membership m JOIN actor a ON a.id = m.actor_id
					WHERE m.workspace_id = ? AND a.handle = ?`, c.WS, h).Scan(&id, &kind)
				if err != nil && !store.IsNoRows(err) {
					return nil, err
				}
				if err != nil || kind != core.KindAgent {
					p := problem.New(problem.CodeNotAnAgent, fmt.Sprintf("%s is not an agent of %s.", h, c.WSKey), "")
					p.WhoCan = &problem.WhoCan{Kind: core.KindAgent, Actors: []string{}}
					return nil, p
				}
				agent = id
			}
			if id, _ := agent.(string); id == t.d.AgentID {
				// Naming the agent it has records nothing (R329): the same
				// answer, at the event that named it.
				var seq int64
				err := c.Q.QueryRowContext(c.Ctx, `SELECT COALESCE(MAX(seq), 0) FROM event WHERE workspace_id = ? AND object_type = ?
					AND object_id = ? AND type || '' IN ('doc.created', 'doc.agent_set')`, c.WS, objectType, t.d.TicketID).Scan(&seq)
				return &api.DocAck{Doc: t.d.Key, Version: t.d.Current, EventSeq: seq}, err
			}
			var version int64
			if err := c.Q.QueryRowContext(c.Ctx, "SELECT version FROM document WHERE workspace_id = ? AND ticket_id = ?", c.WS, t.d.TicketID).
				Scan(&version); err != nil {
				return nil, err
			}
			seq, err := c.Emit(core.EventIn{Type: "doc.agent_set", ObjectType: objectType, ObjectID: t.d.TicketID, VersionAfter: version + 1,
				TicketIDs: []string{t.d.TicketID}, Payload: map[string]any{"doc": t.d.Key, "agent": in.Body.Agent}})
			if err != nil {
				return nil, err
			}
			if _, err := c.Q.ExecContext(c.Ctx, `UPDATE document SET agent_actor_id = ?, version = version + 1, updated_at = ?, updated_by = ?
				WHERE workspace_id = ? AND ticket_id = ?`, agent, c.Now, c.Actor.ID, c.WS, t.d.TicketID); err != nil {
				return nil, err
			}
			return &api.DocAck{Doc: t.d.Key, Version: t.d.Current, EventSeq: seq}, ticket.Touch(c, t.d.TicketID, seq, false)
		},
	}
}

// prefs is doc.prefs: where the signed-in person reads a document's
// comments in a workspace, kept on their membership (beside each section,
// or under; empty until they choose), which doc.read's head carries.
// Bookkeeping, written outside a command with no event (R320), as
// read_marker.set is.
func prefs(ctx context.Context, c *core.ReadCmd, in *api.DocPrefsIn) (*api.DocPrefsOut, error) {
	value := in.Body.Comments
	ctx = context.WithoutCancel(ctx)
	st := c.Engine().Store()
	release, _, err := st.AcquireWriterWithin(ctx, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := st.W.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE membership SET doc_comments = ?
		WHERE actor_id = ? AND workspace_id = (SELECT id FROM workspace WHERE key = ?)`, value, c.Actor.ID, in.Body.Workspace)
	if err == nil {
		var n int64
		if n, err = res.RowsAffected(); err == nil && n == 0 {
			err = problem.Validation("workspace", fmt.Sprintf("You are not a member of %s: name a workspace you are in.", in.Body.Workspace))
		}
	}
	// It is set as the workspace is read (R364): in an archived one, by an
	// operator only; anyone else gets 409 workspace_archived.
	if err == nil && !c.Actor.ReadsArchived() {
		var ws int64
		if err = tx.QueryRowContext(ctx, "SELECT id FROM workspace WHERE key = ?", in.Body.Workspace).Scan(&ws); err == nil {
			err = core.RefuseArchived(ctx, tx, ws, in.Body.Workspace)
		}
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &api.DocPrefsOut{Comments: in.Body.Comments}, nil
}
