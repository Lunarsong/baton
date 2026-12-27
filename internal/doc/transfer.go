package doc

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"baton/internal/api"
	"baton/internal/clock"
	"baton/internal/core"
	"baton/internal/mdref"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/ticket"
	"baton/internal/workflow"
)

// A document's import from a repository and its export (design-docs plan,
// section 2; appendix A2): doc.import and doc.export.
var (
	importDoc = importDocument()
	export    = exportDoc
)

// importT is doc.import's target: the config, the tickets it is about and
// the versions it brings.
type importT struct {
	cfg   *workflow.Config
	about map[string]named
	vers  []newVersion
	// pics are the pictures the request sends (pictures.go), and missing
	// the warnings for those it cites and lacks.
	pics    *pictures
	missing []problem.Violation
}

// importDocument is doc.import. The file comes in as version 1, or, with
// history, each commit's text as a version, oldest first, the last the
// file as it is now (BAT-D53, R201). Every version is split against the one
// before it, as a save is, and every string was linted at stage 4, each
// commit's text as history[i].text. Its ticket and links come from their
// events, as doc.create's do (R324), and each version is written by
// saveVersion, body_hash included (R333).
func importDocument() core.Write[api.DocImportIn, importT, api.DocAck] {
	return core.Write[api.DocImportIn, importT, api.DocAck]{
		Prepare: func(p *core.Pre, in *api.DocImportIn) (any, error) {
			return preparePictures(p, in)
		},
		Load: func(c *core.Cmd, in *api.DocImportIn) (*importT, error) {
			cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			about, err := tickets(c.Ctx, c.Q, c.WS, c.WSKey, in.Body.About)
			return &importT{cfg: cfg, about: about}, err
		},
		Rules: func(c *core.Cmd, in *api.DocImportIn, t *importT, v *core.Violations) {
			for i, k := range in.Body.About {
				if _, ok := t.about[k]; !ok {
					p := problem.New(problem.CodeDocInvalid, fmt.Sprintf("%s is not a ticket in %s.", k, c.WSKey), "Name a ticket or an arc of this workspace.")
					p.Field = fmt.Sprintf("about[%d]", i)
					v.Add(p)
				}
			}
			if rp := in.Body.RepoPath; rp != "" && repoPathLeaves(rp) {
				p := problem.New(problem.CodeDocInvalid, "The repository path "+rp+" leaves the repository, and version 1's note names it.",
					"Send the file's path from the repository's top, as git ls-files --full-name gives it: no .. segment, no leading /, no backslash or colon.")
				p.Field = "repo_path"
				v.Add(p)
			}
			t.pics, _ = c.Prepared.(*pictures)
			b, missing := rewritePictures(v, &in.Body, t.pics)
			t.vers, t.missing = importVersions(v, b), missing
		},
		Apply: func(c *core.Cmd, in *api.DocImportIn, t *importT) (*api.DocAck, error) {
			d, err := newDocument(c, t.cfg, newDoc{Title: in.Body.Title, About: in.Body.About, RepoPath: in.Body.RepoPath,
				RepoCommit: in.Body.RepoCommit}, t.about)
			if err != nil {
				return nil, err
			}
			if err := insertPictures(c, d, t.pics); err != nil {
				return nil, err
			}
			var prev *versionRow
			var ack *api.DocAck
			for _, nv := range t.vers {
				if ack, err = saveVersion(c, d, t.cfg, prev, nv); err != nil {
					return nil, err
				}
				d.Current = ack.Version
				prev = &versionRow{Number: ack.Version, Text: nv.Text, Sections: nv.Sections}
			}
			ack.Warnings = append(ack.Warnings, t.missing...)
			return ack, nil
		},
	}
}

// importVersions splits the versions an import brings, each against the
// one before, above every id an earlier one used, as doc.save and B3a's
// doc_section_ids split them. A refusal names the commit and its field.
func importVersions(v *core.Violations, b *api.DocImportBody) []newVersion {
	if len(b.History) == 0 {
		return []newVersion{{Text: b.Text, Sections: split(v, b.Text, nil, "", 0), Note: importNote(b), ImportCommit: b.RepoCommit}}
	}
	last := len(b.History) - 1
	if b.History[last].Text != b.Text {
		p := problem.New(problem.CodeDocInvalid,
			fmt.Sprintf("The text differs from the last commit's (history[%d], %s): with history, the last version is the file as it is now.", last, b.History[last].Commit),
			"Commit the file and import it again, or send history's last text as text.")
		p.Field = "text"
		v.Add(p)
	}
	var prev []Section
	prevText, used := "", 0
	out := make([]newVersion, 0, len(b.History))
	for i, h := range b.History {
		secs, bad := splitFrom(h.Text, prev, prevText, used)
		for _, x := range bad {
			p := problem.New(problem.CodeDocInvalid, fmt.Sprintf("Commit %s: %s", h.Commit, x.Detail), "Correct the commit's text, or import the history after it, and resend.")
			p.Field = fmt.Sprintf("history[%d].%s", i, x.Field)
			v.Add(p)
		}
		if len(bad) > 0 {
			continue
		}
		out = append(out, newVersion{Text: h.Text, Sections: secs, Note: commitNote(h), ImportCommit: h.Commit})
		prev, prevText, used = secs, h.Text, max(used, maxID(secs))
	}
	return out
}

// repoPathLeaves is whether a repository path leads out of the repository
// (R362): a `..` segment, a leading `/`, or a backslash or a colon, which
// mdref.LocalPath refuses too. git names a file from the repository's top
// with none of them.
func repoPathLeaves(p string) bool {
	if strings.HasPrefix(p, "/") || strings.ContainsAny(p, `\:`) {
		return true
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// importNote is version 1's note when the file comes in alone.
func importNote(b *api.DocImportBody) string {
	switch {
	case b.RepoPath != "" && b.RepoCommit != "":
		return fmt.Sprintf("Imported from a repository: %s at %s", b.RepoPath, b.RepoCommit)
	case b.RepoPath != "":
		return "Imported from a repository: " + b.RepoPath
	}
	return "Imported from a markdown file"
}

// commitNote is an imported commit's note: its author's handle as the
// repository names them, its date, the commit and its message (docs.html,
// view 3). The version's saved_by is the importer, an actor.
func commitNote(h api.DocImportCommit) string {
	day := time.UnixMilli(h.At).UTC().Format(time.DateOnly)
	return strings.TrimSpace(fmt.Sprintf("%s, %s, commit %s: %s", h.Handle, day, h.Commit, strings.TrimSpace(h.Message)))
}

// newDoc is what doc.create and doc.import make a document from: its
// title, the tickets it is about, and an import's repository path and
// commit.
type newDoc struct {
	Title                string
	About                []string
	RepoPath, RepoCommit string
}

// newDocument writes a new document's ticket, its about links and its
// row, for doc.create and doc.import alike (R337), every row outside the
// document's own tables from an event (R324): ticket.created, in
// ticket.create's payload, with no summary fields, then each about link's
// link.added (relates-to, as any ticket's; plan, section 3), then
// doc.created. aboutT holds each about key's ticket. An agent that makes
// a document is its agent (R201; plan, section 4). Its version 1 is the
// caller's to save.
func newDocument(c *core.Cmd, cfg *workflow.Config, b newDoc, aboutT map[string]named) (*docRow, error) {
	var next int64
	if err := c.Q.QueryRowContext(c.Ctx, "UPDATE workspace SET next_ticket_no = next_ticket_no + 1 WHERE id = ? RETURNING next_ticket_no",
		c.WS).Scan(&next); err != nil {
		return nil, err
	}
	d := &docRow{TicketID: clock.NewID(clock.TicketPrefix), Key: keyOf(c.WSKey, next-1), Title: b.Title}
	var agent any
	if c.Actor.Kind == "agent" {
		agent, d.Agent = c.Actor.ID, c.Actor.Handle
	}
	about := []string{}
	for _, k := range b.About {
		if !contains(about, k) {
			about = append(about, k)
		}
	}
	typ := cfg.DesignType()
	var priority string
	if len(cfg.Priorities) > 0 {
		priority = cfg.Priorities[len(cfg.Priorities)/2]
	}
	state := cfg.ForType(typ).Workflow.Initial
	seq, err := c.Emit(core.EventIn{Type: ticket.EventCreated, ObjectType: ticket.ObjectType, ObjectID: d.TicketID, VersionAfter: 1,
		TicketIDs: []string{d.TicketID}, Payload: map[string]any{"key": d.Key, "number": next - 1, "title": d.Title, "type": typ,
			"priority": priority, "state": state, "labels": []string{}, "assignees": []string{}, "fields": map[string]any{}}})
	if err != nil {
		return nil, err
	}
	by := c.Actor.ID
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO ticket (id, workspace_id, number, type, title, state, priority, fields,
		state_entered_at, updated_seq, state_entered_seq, parent_id, template_version_id, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, '{}', ?, ?, ?, NULL, NULL, 1, ?, ?, ?, ?)`,
		d.TicketID, c.WS, next-1, typ, d.Title, state, priority, c.Now, seq, seq, c.Now, by, c.Now, by); err != nil {
		return nil, err
	}
	if _, err := c.Q.ExecContext(c.Ctx, `INSERT INTO summary (workspace_id, ticket_id, version, created_at, created_by, updated_at, updated_by)
		VALUES (?, ?, 1, ?, ?, ?, ?)`, c.WS, d.TicketID, c.Now, by, c.Now, by); err != nil {
		return nil, err
	}
	// Its ticket's derived rows, as every ticket's create writes them.
	if err := ticket.CopyText(c, ticket.TextTicket, d.TicketID, ""); err != nil {
		return nil, err
	}
	if err := ticket.Index(c, d.TicketID); err != nil {
		return nil, err
	}
	for _, k := range about {
		if err := addLink(c, d, k, aboutT[k].ID); err != nil {
			return nil, err
		}
	}
	if _, err := c.Emit(core.EventIn{Type: "doc.created", ObjectType: objectType, ObjectID: d.TicketID, VersionAfter: 0,
		TicketIDs: []string{d.TicketID}, Payload: map[string]any{"doc": d.Key, "title": d.Title, "about": about, "agent": d.Agent}}); err != nil {
		return nil, err
	}
	var repoPath, repoCommit any
	if b.RepoPath != "" {
		repoPath = b.RepoPath
	}
	if b.RepoCommit != "" {
		repoCommit = b.RepoCommit
	}
	_, err = c.Q.ExecContext(c.Ctx, `INSERT INTO document (workspace_id, ticket_id, current_version, agent_actor_id, repo_path, repo_commit,
		version, created_at, created_by, updated_at, updated_by) VALUES (?, ?, 0, ?, ?, ?, 1, ?, ?, ?, ?)`,
		c.WS, d.TicketID, agent, repoPath, repoCommit, c.Now, by, c.Now, by)
	return d, err
}

// exportDoc is doc.export: the current version's text, plain markdown as
// stored (P2's A), and each picture it cites with a file name of its own.
func exportDoc(ctx context.Context, c *core.ReadCmd, in *api.DocExportIn) (*api.DocExportOut, error) {
	var out *api.DocExportOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		d, err := loadDoc(ctx, q, c.WS, c.WSKey, in.Doc)
		if err != nil {
			return err
		}
		v, err := loadVersion(ctx, q, d, d.Current)
		if err != nil {
			return err
		}
		out = &api.DocExportOut{Text: v.Text}
		taken := map[string]bool{}
		for _, id := range mdref.IDs(v.Text) {
			var name string
			var redacted bool
			err := q.QueryRowContext(ctx, "SELECT filename, redacted_seq IS NOT NULL FROM attachment WHERE workspace_id = ? AND id = ?",
				c.WS, id).Scan(&name, &redacted)
			if store.IsNoRows(err) {
				continue
			}
			if err != nil {
				return err
			}
			// A redacted attachment, its bytes or its name, is named
			// redacted, never by its original name (R340).
			if redacted || strings.HasPrefix(name, "redacted by ") {
				name = "redacted"
			}
			out.Pictures = append(out.Pictures, api.DocPicture{Name: fileName(name, taken), Attachment: id})
		}
		return nil
	})
	return out, err
}

// fileName is name, or name with -2, -3 and so on before its extension
// when an earlier picture took it.
func fileName(name string, taken map[string]bool) string {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	n := name
	for i := 2; taken[n]; i++ {
		n = stem + "-" + strconv.Itoa(i) + ext
	}
	taken[n] = true
	return n
}
