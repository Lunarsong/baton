package doc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"baton/internal/api"
	"baton/internal/core"
	"baton/internal/guard"
	"baton/internal/problem"
	"baton/internal/store"
	"baton/internal/workflow"
)

// A document and its versions (design-docs plan, section 2; appendix A2):
// doc.list, doc.read, doc.history, doc.create, a person's doc.save and
// doc.restore. doc.save with proposal is approve's (proposed.go), and an
// agent's without one saveByAgent's (agentsave.go).
var (
	list    = listDocs
	read    = readDoc
	history = readHistory
	create  = createDoc()
	save    = saveDoc()
	restore = restoreDoc()
)

var (
	guardVersionsChain = guard.Declare("doc_versions_chain",
		"a restore points the document back at the version named, saving no new version")
	guardHumanSave = guard.Declare("doc_human_save",
		"an agent's doc.save without a proposal saves the next version directly")
)

// Budgets (appendix A3).
const (
	outlineBudget = 4 << 10
	sectionBudget = 24 << 10
	listBudget    = 16 << 10
	diffBudget    = 32 << 10
	pageRows      = 50
	sectionTalk   = 10
)

// StaleSections, once the package that computes Needs updating sets it
// (stale.go), is each document's sections needing an update, by ticket id.
// While it is nil, needs=updating refuses as not built, and the outline's
// and the list's flags are absent: not built, never false.
var StaleSections func(ctx context.Context, q store.Queryer, ws int64, ticketIDs []string) (map[string]map[string]bool, error)

// docAck is a write's acknowledgement in compact form, a conflict's current.
type docAck struct {
	Doc     string `json:"doc"`
	Version int64  `json:"version"`
}

// target is a document as a write loads it under the lock.
type target struct {
	d    *docRow
	cfg  *workflow.Config
	cur  *versionRow
	used int
	secs []Section
	of   *versionRow
}

func loadTarget(c *core.Cmd, key string) (*target, error) {
	d, err := loadDoc(c.Ctx, c.Q, c.WS, c.WSKey, key)
	if err != nil {
		return nil, err
	}
	c.SetTarget(objectType, d.TicketID, key)
	t := &target{d: d}
	if t.cfg, err = loadConfig(c.Ctx, c.Q, c.WS); err != nil {
		return nil, err
	}
	if t.cur, err = loadVersion(c.Ctx, c.Q, d, d.Current); err != nil {
		return nil, err
	}
	t.used, err = usedIDs(c.Ctx, c.Q, d.TicketID)
	return t, err
}

// split reports the text's violations as doc_invalid and returns its
// sections, keeping prev's ids (prev are prevText's sections).
func split(v *core.Violations, text string, prev []Section, prevText string, used int) []Section {
	secs, bad := splitFrom(text, prev, prevText, used)
	for _, b := range bad {
		p := problem.New(problem.CodeDocInvalid, b.Detail, "Correct the text and resend.")
		p.Field = b.Field
		v.Add(p)
	}
	return secs
}

// createT is doc.create's target: the config and the tickets it is about.
type createT struct {
	cfg   *workflow.Config
	about map[string]named
	secs  []Section
}

func createDoc() core.Write[api.DocCreateIn, createT, api.DocAck] {
	return core.Write[api.DocCreateIn, createT, api.DocAck]{
		Load: func(c *core.Cmd, in *api.DocCreateIn) (*createT, error) {
			cfg, err := loadConfig(c.Ctx, c.Q, c.WS)
			if err != nil {
				return nil, err
			}
			about, err := tickets(c.Ctx, c.Q, c.WS, c.WSKey, in.Body.About)
			return &createT{cfg: cfg, about: about}, err
		},
		Rules: func(c *core.Cmd, in *api.DocCreateIn, t *createT, v *core.Violations) {
			t.secs = split(v, in.Body.Text, nil, "", 0)
			for i, k := range in.Body.About {
				if _, ok := t.about[k]; !ok {
					p := problem.New(problem.CodeDocInvalid, fmt.Sprintf("%s is not a ticket in %s.", k, c.WSKey), "Name a ticket or an arc of this workspace.")
					p.Field = fmt.Sprintf("about[%d]", i)
					v.Add(p)
				}
			}
		},
		// Version 1 is its creator's, with no approval, and an agent that
		// creates a document is its agent (R201).
		Apply: func(c *core.Cmd, in *api.DocCreateIn, t *createT) (*api.DocAck, error) {
			d, err := newDocument(c, t.cfg, newDoc{Title: in.Body.Title, About: in.Body.About}, t.about)
			if err != nil {
				return nil, err
			}
			return saveVersion(c, d, t.cfg, nil, newVersion{Text: in.Body.Text, Sections: t.secs})
		},
	}
}

func saveDoc() core.Write[api.DocSaveIn, target, api.DocAck] {
	return core.Write[api.DocSaveIn, target, api.DocAck]{
		Load: func(c *core.Cmd, in *api.DocSaveIn) (*target, error) {
			// edited is a person's approval with their own edits (R334).
			if in.Body.Edited && in.Body.Proposal == "" {
				return nil, problem.Validation("edited", "edited goes with a proposal: it approves a proposed edit with your own edits. Name the proposal, or save without edited.")
			}
			return loadTarget(c, in.Doc)
		},
		// A person saves on the web; an agent proposes (R201, appendix A6),
		// or saves where the workspace lets agents (BAT-D118; agentSaves).
		// An approval's checks are the approval table's and approve's.
		Authorize: func(c *core.Cmd, in *api.DocSaveIn, t *target) error {
			if in.Body.Proposal != "" || guardHumanSave.Off() {
				return nil
			}
			if agentSaves(c.Actor, t.cfg) {
				return nil
			}
			return c.RequireHumanOr("Saving "+in.Doc+" without a proposal", proposeInstead(c, in.Doc))
		},
		// An approval's version is the proposal's: doc_changed is approve's.
		Version: func(c *core.Cmd, in *api.DocSaveIn, t *target) error {
			if in.Body.Proposal != "" {
				return nil
			}
			if err := c.CheckVersion(in.Body.ExpectedVersion, t.d.Current, docAck{in.Doc, t.d.Current}); err != nil {
				return err
			}
			return checkRedacted(c, in, t.cur, in.Body.Text)
		},
		Rules: func(c *core.Cmd, in *api.DocSaveIn, t *target, v *core.Violations) {
			t.secs = split(v, in.Body.Text, t.cur.Sections, t.cur.Text, t.used)
		},
		Apply: func(c *core.Cmd, in *api.DocSaveIn, t *target) (*api.DocAck, error) {
			if in.Body.Proposal != "" {
				return approve(c, in)
			}
			if c.Actor.Kind == core.KindAgent {
				return saveByAgent(c, in, t)
			}
			return saveVersion(c, t.d, t.cfg, t.cur, newVersion{Text: in.Body.Text, Sections: t.secs, Note: in.Body.Note})
		},
	}
}

// checkRedacted refuses text_redacted a save of text made from version v
// once a redaction replaced v's text, unless it says over_redacted. The
// version's own hash is the record: a document's events carry no text.
func checkRedacted(c *core.Cmd, in *api.DocSaveIn, v *versionRow, text string) error {
	return c.CheckRedacted(core.Rewrites{What: fmt.Sprintf("%s version %d", in.Doc, v.Number), Over: in.Body.OverRedacted, Event: "doc.saved",
		Record: func(string) (bool, error) { return v.Redacted, nil }, Texts: []core.Rewrite{{Field: "text", Old: v.Text, New: text}}})
}

func restoreDoc() core.Write[api.DocRestoreIn, target, api.DocAck] {
	return core.Write[api.DocRestoreIn, target, api.DocAck]{
		Load: func(c *core.Cmd, in *api.DocRestoreIn) (*target, error) {
			t, err := loadTarget(c, in.Doc)
			if err != nil {
				return nil, err
			}
			t.of, err = loadVersion(c.Ctx, c.Q, t.d, in.Body.Of)
			return t, err
		},
		Version: func(c *core.Cmd, in *api.DocRestoreIn, t *target) error {
			return c.CheckVersion(in.Body.ExpectedVersion, t.d.Current, docAck{in.Doc, t.d.Current})
		},
		// The next version equals the one named, its sections' ids
		// included, as a restore by who made it; no version is removed.
		Apply: func(c *core.Cmd, in *api.DocRestoreIn, t *target) (*api.DocAck, error) {
			if guardVersionsChain.Off() {
				_, err := c.Q.ExecContext(c.Ctx, "UPDATE document SET current_version = ? WHERE ticket_id = ?", t.of.Number, t.d.TicketID)
				return &api.DocAck{Doc: in.Doc, Version: t.of.Number}, err
			}
			return saveVersion(c, t.d, t.cfg, t.cur, newVersion{Text: t.of.Text, Sections: t.of.Sections, RestoreOf: t.of.Number})
		},
	}
}

// openComments counts each section's open threads.
func openComments(ctx context.Context, q store.Queryer, ticketID string) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT section_id, COUNT(*) FROM document_comment
		WHERE ticket_id = ? AND reply_to IS NULL AND resolved_seq IS NULL GROUP BY section_id`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// about is what a document is about: its relates-to links' arcs and
// tickets, by key.
func about(ctx context.Context, q store.Queryer, wsKey, ticketID, arcType string) (arcs, tix []string, err error) {
	rows, err := q.QueryContext(ctx, `SELECT lt.number, lt.type FROM link l JOIN ticket lt ON lt.id = l.target_ticket_id
		WHERE l.ticket_id = ? AND l.kind = 'relates-to' AND l.removed_at IS NULL ORDER BY lt.number`, ticketID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var typ string
		if err := rows.Scan(&n, &typ); err != nil {
			return nil, nil, err
		}
		if typ == arcType {
			arcs = append(arcs, keyOf(wsKey, n))
		} else {
			tix = append(tix, keyOf(wsKey, n))
		}
	}
	return arcs, tix, rows.Err()
}

// aboutStates is each About key's state now, by key: an arc's and a
// ticket's as a section's names read them, and a decision's. It sets the
// head's arc titles, as the design's About draws an arc (doc.html).
func aboutStates(ctx context.Context, q store.Queryer, ws int64, wsKey string, out *api.DocReadOut) (map[string]string, error) {
	found, err := tickets(ctx, q, ws, wsKey, append(slices.Clone(out.Arcs), out.Tickets...))
	if err != nil {
		return nil, err
	}
	states := map[string]string{}
	for k, t := range found {
		states[k] = t.State
	}
	for _, k := range out.Arcs {
		if t, ok := found[k]; ok {
			if out.Titles == nil {
				out.Titles = map[string]string{}
			}
			out.Titles[k] = cut(t.Title, 80)
		}
	}
	var nums []any
	for _, k := range out.Decisions {
		if n, err := strconv.ParseInt(strings.TrimPrefix(k, wsKey+"-D"), 10, 64); err == nil && strings.HasPrefix(k, wsKey+"-D") {
			nums = append(nums, n)
		}
	}
	if len(nums) > 0 {
		rows, err := q.QueryContext(ctx, "SELECT number, state FROM decision WHERE workspace_id = ? AND number IN ("+marks(len(nums))+")",
			append([]any{ws}, nums...)...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var n int64
			var state string
			if err := rows.Scan(&n, &state); err != nil {
				return nil, err
			}
			states[wsKey+"-D"+strconv.FormatInt(n, 10)] = state
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if len(states) == 0 {
		return nil, nil
	}
	return states, nil
}

// linkedMax is the most decisions the head's linked lists.
const linkedMax = 10

// linked is the decisions of ws whose looks name the document key or a
// section of it by its address on this server (R316 I): a look whose path
// is /w/{ws}/docs/{key}, with any host, which a read cannot know. LIKE
// finds the candidates, with no index, and the path decides. A decision's
// first look naming the document names its section by the address's
// #section, kept when secs, the version read's, has it (R351).
func linked(ctx context.Context, q store.Queryer, ws int64, wsKey, key string, secs []Section) ([]api.DocLinked, error) {
	path := "/w/" + wsKey + "/docs/" + key
	rows, err := q.QueryContext(ctx, "SELECT number, question, state, looks FROM decision WHERE workspace_id = ? AND looks LIKE ? ORDER BY number",
		ws, "%"+path+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []api.DocLinked
	for len(out) < linkedMax && rows.Next() {
		var n int64
		var question, state, raw string
		if err := rows.Scan(&n, &question, &state, &raw); err != nil {
			return nil, err
		}
		var looks []struct {
			URL string `json:"url"`
		}
		if json.Unmarshal([]byte(raw), &looks) != nil {
			continue
		}
		for _, l := range looks {
			if u, err := url.Parse(l.URL); err == nil && u.Path == path {
				row := api.DocLinked{Key: wsKey + "-D" + strconv.FormatInt(n, 10), Question: cut(question, 80), State: state}
				if slices.ContainsFunc(secs, func(s Section) bool { return s.ID == u.Fragment }) {
					row.Section = u.Fragment
				}
				out = append(out, row)
				break
			}
		}
	}
	return out, rows.Err()
}

func size(v any) int {
	b, _ := json.Marshal(v)
	return len(b)
}

func readDoc(ctx context.Context, c *core.ReadCmd, in *api.DocReadIn) (*api.DocReadOut, error) {
	var out *api.DocReadOut
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		d, err := loadDoc(ctx, q, c.WS, c.WSKey, in.Doc)
		if err != nil {
			return err
		}
		n := d.Current
		if in.Version > 0 {
			n = in.Version
		}
		v, err := loadVersion(ctx, q, d, n)
		if err != nil {
			return err
		}
		cfg, err := loadConfig(ctx, q, c.WS)
		if err != nil {
			return err
		}
		out = &api.DocReadOut{Key: d.Key, Title: d.Title, Version: n, SavedBy: v.By, SavedAt: v.At, Agent: d.Agent}
		if out.CommentLayout, err = commentLayout(ctx, q, c.WS, c.Actor.ID); err != nil {
			return err
		}
		if out.Arcs, out.Tickets, err = about(ctx, q, c.WSKey, d.TicketID, cfg.ArcType()); err != nil {
			return err
		}
		refs, bad := Names(v.Text, v.Sections)
		if len(bad) > 0 {
			return fmt.Errorf("%s version %d: names: %v", d.Key, n, bad)
		}
		for _, r := range refs {
			if r.Kind == "decision" && len(out.Decisions) < 20 && !contains(out.Decisions, r.Name) {
				out.Decisions = append(out.Decisions, r.Name)
			}
		}
		counts, err := openComments(ctx, q, d.TicketID)
		if err != nil {
			return err
		}
		var stale map[string]bool
		if StaleSections != nil && n == d.Current {
			m, err := StaleSections(ctx, q, c.WS, []string{d.TicketID})
			if err != nil {
				return err
			}
			stale = m[d.TicketID]
		}
		if out.States, err = aboutStates(ctx, q, c.WS, c.WSKey, out); err != nil {
			return err
		}
		row := func(s Section) api.DocOutline {
			return api.DocOutline{ID: s.ID, Heading: s.Heading, Level: s.Level, Comments: counts[s.ID], Stale: stale[s.ID]}
		}
		if in.Section == "" {
			if out.Linked, err = linked(ctx, q, c.WS, c.WSKey, d.Key, v.Sections); err != nil {
				return err
			}
			for _, s := range v.Sections {
				out.Outline = append(out.Outline, row(s))
			}
			fitOutline(out)
			fitOutlineMore(out, outlineBudget)
			return nil
		}
		var sec *Section
		for i, s := range v.Sections {
			if s.ID == in.Section || strconv.Itoa(i+1) == in.Section {
				sec = &v.Sections[i]
			}
		}
		if sec == nil {
			return problem.NotFound(fmt.Sprintf("Section %s of %s version %d", in.Section, d.Key, n))
		}
		o := row(*sec)
		out.Section, out.Text = &o, v.Text[sec.Start:sec.End]
		if o.Stale {
			if out.NeedsUpdating, err = needsUpdating(ctx, q, c.WS, c.WSKey, d, sec.ID); err != nil {
				return err
			}
		}
		return sectionParts(ctx, q, c.WS, c.WSKey, cfg, d, *sec, refs, out)
	})
	return out, err
}

// fitOutline cuts the outline's headings, all to one length, until the
// head and outline fit 4 KB (appendix A3): 8 characters at a time to 8,
// then one at a time to the ellipsis alone, which 64 sections with their
// comment counts under a long title and 20 arcs need (R326).
func fitOutline(out *api.DocReadOut) {
	full := make([]string, len(out.Outline))
	for i, o := range out.Outline {
		full[i] = o.Heading
	}
	step := 8
	for n := 120; size(out) > outlineBudget && n >= 1; n -= step {
		if n <= 8 {
			step = 1
		}
		for i := range out.Outline {
			if r := []rune(full[i]); len(r) > n {
				out.Outline[i].Heading = string(r[:n-1]) + "…"
			}
		}
	}
}

// sectionParts adds a section's open comments, 10 at most, and its names
// with their states, each while the answer fits 24 KB (appendix A3), and
// counts the names left out in names_more. The section's text is never cut
// (R326): the budget is spent on what comes with it, and JSON escaping can
// carry the answer past 24 KB.
func sectionParts(ctx context.Context, q store.Queryer, ws int64, wsKey string, cfg *workflow.Config, d *docRow, sec Section,
	refs []Ref, out *api.DocReadOut) error {
	total := size(out) + len(`,"names_more":64000`)
	// A thread's state is its first comment's: a resolved thread's replies
	// are not open (R343).
	talk, err := commentRows(ctx, q, `dc.ticket_id = ? AND dc.section_id = ? AND COALESCE(root.resolved_seq, dc.resolved_seq) IS NULL
		ORDER BY dc.created_seq LIMIT ?`, d.TicketID, sec.ID, sectionTalk)
	if err != nil {
		return err
	}
	for _, cm := range talk {
		if total += size(cm.DocComment) + 16; total > sectionBudget {
			break
		}
		out.Comments = append(out.Comments, cm.DocComment)
	}
	var mine []Ref
	for _, r := range refs {
		if r.SectionID == sec.ID {
			mine = append(mine, r)
		}
	}
	mine, states, err := classify(ctx, q, ws, wsKey, cfg, mine)
	if err != nil {
		return err
	}
	for _, r := range mine {
		nm := api.DocName{Kind: r.Kind, Name: r.Name, State: states[r.Name]}
		if total += size(nm) + 12; total > sectionBudget {
			break
		}
		out.Names = append(out.Names, nm)
	}
	out.NamesMore = len(mine) - len(out.Names)
	return nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// firstLine is a text's first line under its first heading, cut to 120
// characters.
func firstLine(text string) string {
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l != "" && !headingLine.MatchString(l) {
			if r := []rune(l); len(r) > 120 {
				return string(r[:120])
			}
			return l
		}
	}
	return ""
}

// containing is the condition that a column's text holds q, in capitals or
// not, with its arguments. SQLite's LOWER changes only A to Z, and so does
// PostgreSQL's in the C collation, so each other letter of q is first changed
// in the text, from every form it has (Σ and ς for σ, ẞ for ß, İ for i), to
// the one small letter q is read with.
func containing(column, q string) (string, []any) {
	expr, args, done := column, []any{}, map[rune]bool{}
	q = strings.Map(func(r rune) rune {
		small := unicode.ToLower(unicode.ToUpper(r))
		for form := r; r > unicode.MaxASCII && !done[form]; form = unicode.SimpleFold(form) {
			done[form] = true
			if form != small {
				expr, args = "REPLACE("+expr+", ?, ?)", append(args, string(form), string(small))
			}
		}
		return small
	}, q)
	escape := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "LOWER(" + expr + `) LIKE ? ESCAPE '\'`, append(args, "%"+escape.Replace(q)+"%")
}

// listDocs is doc.list: newest change first, 50 rows or 16 KB a page.
func listDocs(ctx context.Context, c *core.ReadCmd, in *api.DocListIn) (*api.DocListOut, error) {
	if in.Needs == "updating" && StaleSections == nil {
		return nil, notBuilt("doc.list's needs=updating")
	}
	where, args := []string{"d.workspace_id = ?"}, []any{c.WS}
	if in.Cursor != "" {
		seq, id, ok := strings.Cut(in.Cursor, ".")
		n, err := strconv.ParseInt(seq, 10, 64)
		if !ok || err != nil {
			return nil, problem.Validation("cursor", "The cursor is not one doc.list gave.")
		}
		where, args = append(where, "(v.created_seq < ? OR (v.created_seq = ? AND t.id < ?))"), append(args, n, n, id)
	}
	if in.Author != "" {
		where = append(where, `EXISTS (SELECT 1 FROM document_version x JOIN actor xa ON xa.id = x.saved_by
			WHERE x.ticket_id = d.ticket_id AND xa.handle = ?)`)
		args = append(args, in.Author)
	}
	if in.Arc != "" {
		n, _ := keyNumber(c.WSKey, in.Arc)
		where = append(where, `EXISTS (SELECT 1 FROM link l JOIN ticket lt ON lt.id = l.target_ticket_id
			WHERE l.ticket_id = d.ticket_id AND l.kind = 'relates-to' AND l.removed_at IS NULL AND lt.number = ?)`)
		args = append(args, n)
	}
	if in.Q != "" {
		title, titleArgs := containing("t.title", in.Q)
		text, textArgs := containing("v.text", in.Q)
		where, args = append(where, "("+title+" OR "+text+")"), append(append(args, titleArgs...), textArgs...)
	}
	out := &api.DocListOut{Docs: []api.DocRow{}}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		cfg, err := loadConfig(ctx, q, c.WS)
		if err != nil {
			return err
		}
		rows, err := q.QueryContext(ctx, `SELECT t.id, t.number, t.title, d.current_version, SUBSTR(v.text, 1, 2000), v.created_at, v.created_seq,
			a.handle, (SELECT COUNT(*) FROM document_comment dc WHERE dc.ticket_id = d.ticket_id AND dc.reply_to IS NULL AND dc.resolved_seq IS NULL)
			FROM document d JOIN ticket t ON t.id = d.ticket_id
			JOIN document_version v ON v.ticket_id = d.ticket_id AND v.number = d.current_version
			JOIN document_version v1 ON v1.ticket_id = d.ticket_id AND v1.number = 1
			JOIN actor a ON a.id = v1.saved_by
			WHERE `+strings.Join(where, " AND ")+` ORDER BY v.created_seq DESC, t.id DESC LIMIT ?`, append(args, pageRows+1)...)
		if err != nil {
			return err
		}
		var ids, cursors []string
		total := size(out) + 600
		for rows.Next() {
			var r api.DocRow
			var id, text string
			var n, seq int64
			if err := rows.Scan(&id, &n, &r.Title, &r.Version, &text, &r.ChangedAt, &seq, &r.Author, &r.Comments); err != nil {
				rows.Close()
				return err
			}
			r.Key, r.FirstLine = keyOf(c.WSKey, n), firstLine(text)
			out.Docs, ids, cursors = append(out.Docs, r), append(ids, id), append(cursors, fmt.Sprintf("%d.%s", seq, id))
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		var stale map[string]map[string]bool
		if StaleSections != nil && len(ids) > 0 {
			if stale, err = StaleSections(ctx, q, c.WS, ids); err != nil {
				return err
			}
		}
		// A row is measured with its arcs (R326) and its needs-updating
		// count (R333): the page ends before the row that would carry it
		// past 16 KB, or past pageRows. needs=updating keeps the rows with
		// a count, and the cursor is the last row examined, kept or not.
		all := out.Docs
		out.Docs = []api.DocRow{}
		for i := range all {
			r := all[i]
			if r.NeedUpdate = len(stale[ids[i]]); in.Needs == "updating" && r.NeedUpdate == 0 {
				continue
			}
			if r.Arcs, _, err = about(ctx, q, c.WSKey, ids[i], cfg.ArcType()); err != nil {
				return err
			}
			if len(out.Docs) > 0 && (len(out.Docs) == pageRows || total+size(r)+40 > listBudget) {
				out.Next = cursors[i-1]
				return nil
			}
			total += size(r) + 1
			out.Docs = append(out.Docs, r)
		}
		if len(all) > pageRows {
			out.Next = cursors[len(all)-1]
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// diffFix is a cut diff's fix (R326).
const diffFix = "The diff was cut to fit 32 KB: read the rest a section at a time, doc.history with from, to and section, an id from either version's outline."

// readHistory is doc.history: the versions, newest first, 50 a page; with
// from and to, the diff of the two by section and by word, cut at a
// section to fit 32 KB (R326), or with section, that section's alone.
func readHistory(ctx context.Context, c *core.ReadCmd, in *api.DocHistoryIn) (*api.DocHistoryOut, error) {
	if (in.From > 0) != (in.To > 0) {
		return nil, problem.Validation("to", "from and to come together: the diff of two versions.")
	}
	if in.Section != "" && in.From == 0 {
		return nil, problem.Validation("section", "section comes with from and to: one section's diff.")
	}
	before := int64(-1)
	if in.Cursor != "" {
		n, err := strconv.ParseInt(in.Cursor, 10, 64)
		if err != nil || n < 1 {
			return nil, problem.Validation("cursor", "The cursor is not one doc.history gave.")
		}
		before = n
	}
	out := &api.DocHistoryOut{}
	err := c.Read(ctx, func(ctx context.Context, q store.Queryer) error {
		d, err := loadDoc(ctx, q, c.WS, c.WSKey, in.Doc)
		if err != nil {
			return err
		}
		if in.From > 0 {
			a, err := loadVersion(ctx, q, d, in.From)
			if err != nil {
				return err
			}
			b, err := loadVersion(ctx, q, d, in.To)
			if err != nil {
				return err
			}
			ch, bad := Diff(a.Text, b.Text, a.Sections, b.Sections)
			if len(bad) > 0 {
				return fmt.Errorf("%s: diff %d to %d: %v", d.Key, in.From, in.To, bad)
			}
			if in.Section != "" {
				if !containsID(a.Sections, in.Section) && !containsID(b.Sections, in.Section) {
					return problem.NotFound(fmt.Sprintf("Section %s of %s versions %d and %d", in.Section, d.Key, in.From, in.To))
				}
				var one []SectionChange
				for _, x := range ch {
					if x.SectionID == in.Section {
						one = append(one, x)
					}
				}
				ch = one
			}
			total := size(api.DocHistoryOut{Truncated: true, SectionsMore: MaxSections * 2, Fix: diffFix})
			for i, x := range ch {
				row := api.DocSectionChange{ID: x.SectionID, Heading: x.Heading, Change: x.Change, Words: x.Words}
				if total += size(row) + 1; total > diffBudget && i > 0 {
					out.Truncated, out.SectionsMore, out.Fix = true, len(ch)-i, diffFix
					break
				}
				out.Diff = append(out.Diff, row)
			}
			return nil
		}
		if before < 0 {
			before = d.Current + 1
		}
		rows, err := q.QueryContext(ctx, `SELECT v.number, s.handle, v.created_at, COALESCE(ap.handle, ''), COALESCE(v.approver_session_id, ''),
			v.edited = 1, COALESCE(v.applied_onto, 0), COALESCE(v.note, ''), COALESCE(v.proposal_id, ''), COALESCE(v.restore_of, 0), COALESCE(v.import_commit, '')
			FROM document_version v JOIN actor s ON s.id = v.saved_by LEFT JOIN actor ap ON ap.id = v.approved_by
			WHERE v.ticket_id = ? AND v.number < ? ORDER BY v.number DESC LIMIT ?`, d.TicketID, before, pageRows+1)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r api.DocVersionRow
			if err := rows.Scan(&r.Number, &r.By, &r.At, &r.ApprovedBy, &r.ApproverSessionID, &r.Edited, &r.AppliedOnto, &r.Note, &r.Proposal, &r.RestoreOf, &r.ImportCommit); err != nil {
				return err
			}
			if len(out.Versions) == pageRows {
				out.Next = strconv.FormatInt(out.Versions[pageRows-1].Number, 10)
				break
			}
			out.Versions = append(out.Versions, r)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
