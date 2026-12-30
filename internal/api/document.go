package api

import "baton/internal/problem"

// Design documents (design-docs plan, section 2; appendix A2): a document
// is a ticket of the workspace's design type, read and written by these
// operations alone. Every path names the workspace, so every operation
// locks or reads the workspace named by {ws}; {doc} is the document's
// ticket key.

// Patterns of the design documents' ids, each with its format's name
// (R300; internal/httpapi's knownFormats).
const (
	// PatternSectionID is a section's hidden heading id, kept across a
	// rename and a move (P2's A).
	PatternSectionID = `^h[1-9][0-9]{0,5}$`
	// PatternSectionRef names a section by its number in the version
	// read, from 1, or by its id.
	PatternSectionRef = `^([1-9][0-9]?|h[1-9][0-9]{0,5})$`
	// PatternCommentID is a document comment's id.
	PatternCommentID = `^dc_[0-9A-HJKMNP-TV-Z]{26}$`
	// PatternAskID is a person's ask for an update's id.
	PatternAskID = `^da_[0-9A-HJKMNP-TV-Z]{26}$`
)

// DocAck acknowledges a document write: the document's key and current
// version, and the event's seq.
type DocAck struct {
	Doc      string `json:"doc" example:"PA-40"`
	Version  int64  `json:"version" doc:"The document's current version after the write"`
	EventSeq int64  `json:"event_seq"`
	// Warnings never refuse: the agent checks a workspace keeps (R330).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: ask_as_question, under the field whose text asks a person, says how to raise it as a question instead; changed_since, under through, names each change doc.still_right left marked because it came after the read"`
}

// doc.list

type DocListIn struct {
	WS     string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Arc    string `query:"arc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Only documents about this arc" example:"PA-30"`
	Author string `query:"author" lint:"identifier" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"Only documents this actor wrote a version of"`
	Needs  string `query:"needs" lint:"identifier" enum:"updating" doc:"updating: only documents with a section needing an update"`
	Q      string `query:"q" lint:"text" maxLength:"200" doc:"Words in a title or in the text, headings included"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next of the previous page"`
}

type DocRow struct {
	Key        string   `json:"key" example:"PA-40"`
	Title      string   `json:"title"`
	FirstLine  string   `json:"first_line,omitempty" doc:"The text's first line, cut to 120 characters"`
	Arcs       []string `json:"arcs,omitempty" doc:"The arcs it is about"`
	Author     string   `json:"author" doc:"Who made version 1"`
	ChangedAt  int64    `json:"changed_at" doc:"The last version's time"`
	Version    int64    `json:"version"`
	Comments   int      `json:"open_comments,omitempty" doc:"Open comment threads"`
	NeedUpdate int      `json:"sections_needing_update,omitempty" doc:"Sections needing an update"`
}

type DocListOut struct {
	Docs []DocRow `json:"docs" doc:"Newest change first, at most 16 KB a page"`
	Next string   `json:"next,omitempty" doc:"The next page's cursor; absent on the last page"`
}

// doc.read

type DocReadIn struct {
	WS      string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc     string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Section string `query:"section" lint:"identifier" pattern:"^([1-9][0-9]?|h[1-9][0-9]{0,5})$" doc:"A section's number or id: its text, open comments and names; without it, the head and the outline"`
	Version int64  `query:"version" minimum:"0" doc:"An older version to read; the current one when absent"`
}

type DocOutline struct {
	ID       string `json:"id" example:"h3"`
	Heading  string `json:"heading"`
	Level    int    `json:"level"`
	Comments int    `json:"open_comments,omitempty"`
	Stale    bool   `json:"needs_update,omitempty"`
}

type DocComment struct {
	ID         string `json:"id"`
	ReplyTo    string `json:"reply_to,omitempty"`
	Quote      string `json:"quote,omitempty"`
	Body       string `json:"body"`
	By         string `json:"by"`
	At         int64  `json:"at"`
	OnVersion  int64  `json:"on_version"`
	ResolvedBy string `json:"resolved_by,omitempty" doc:"A thread's first comment: who resolved the thread, while it is resolved"`
	ResolvedAt int64  `json:"resolved_at,omitempty" doc:"A thread's first comment: when the thread was resolved, while it is resolved"`
}

// DocChange is a name a section holds that changed after the section last
// saw it, and what changed, as doc.stale words it.
type DocChange struct {
	Kind   string `json:"kind" enum:"ticket,arc,decision,operation,state,file"`
	Name   string `json:"name"`
	Change string `json:"change" enum:"done,closed,reopened,sent_back,plan_approved,answered,answered_again,withdrawn,superseded,gone,changed" doc:"A ticket or arc done, closed or reopened; an arc sent back or its plan approved (out of review); a decision answered, answered again, withdrawn, superseded or reopened; a state or operation gone"`
	By     string `json:"by,omitempty" doc:"Who made the change, by handle; absent for an operation gone, which no event dates"`
	At     int64  `json:"at,omitempty" doc:"When the change was made; absent for an operation gone"`
	Seq    int64  `json:"seq,omitempty" doc:"The change's event, by sequence; absent for an operation gone"`
	// Answer and Replaced word a decision's answers as the design writes
	// them (R351): an answer's text, or else its option's label.
	Answer   string `json:"answer,omitempty" doc:"A decision answered or answered again: the answer given, its text or else its option's label, cut to 80 bytes"`
	Replaced string `json:"replaced,omitempty" doc:"A decision answered again: the answer it replaced, worded as answer is"`
}

// DocNeedsUpdating is a section's Needs updating, read with doc.stale's
// reading (R343).
type DocNeedsUpdating struct {
	Changed     []DocChange `json:"changed" doc:"What changed, 5 names at most"`
	ChangedMore int         `json:"changed_more,omitempty" doc:"The changed names left out"`
	Through     int64       `json:"through" doc:"The highest seq of the section's changes, those counted in changed_more too; doc.still_right sends it back"`
	Asked       string      `json:"asked,omitempty" doc:"The document's agent, whom Baton asked to update the section; absent when the document has none"`
	Proposal    string      `json:"proposal,omitempty" example:"PA-P14" doc:"The document's agent's edit that changes the section and waits for review, the latest when several do: its key"`
}

// DocLinked is a decision whose looks name the document or one of its
// sections by its address on this server (R316 I).
type DocLinked struct {
	Key      string `json:"key" example:"PA-D7"`
	Question string `json:"question" doc:"Cut to 80 bytes"`
	State    string `json:"state"`
	Section  string `json:"section,omitempty" example:"h3" doc:"The section the decision's look points to, by its address's #section, when the version read has that section"`
}

type DocName struct {
	Kind  string `json:"kind" enum:"ticket,arc,decision,operation,state,file"`
	Name  string `json:"name"`
	State string `json:"state,omitempty" doc:"Its state now, where it has one"`
}

type DocReadOut struct {
	Key     string `json:"key" example:"PA-40"`
	Title   string `json:"title"`
	Version int64  `json:"version"`
	SavedBy string `json:"saved_by" doc:"Who saved the version read: its author, the proposer of an approved edit"`
	SavedAt int64  `json:"saved_at" doc:"When the version read was saved"`
	Agent   string `json:"agent,omitempty" doc:"The document's agent"`
	// CommentLayout is the reader's choice from doc.prefs (BAT-D47).
	CommentLayout string            `json:"comment_layout,omitempty" enum:"beside,under" doc:"Where the reader chose to see comments with doc.prefs: beside each section, or under it, folded; absent when they never chose"`
	Arcs          []string          `json:"arcs,omitempty"`
	Tickets       []string          `json:"tickets,omitempty"`
	Decisions     []string          `json:"decisions,omitempty"`
	Titles        map[string]string `json:"titles,omitempty" doc:"Each arc's title above, by key, cut to 80 bytes"`
	States        map[string]string `json:"states,omitempty" doc:"About's states now, by key: each arc's, ticket's and decision's above that has one"`
	Linked        []DocLinked       `json:"linked,omitempty" doc:"Without section: the decisions whose looks name the document or a section of it, 10 at most"`
	Outline       []DocOutline      `json:"outline,omitempty" doc:"Without section: every section, at most 4 KB"`
	Section       *DocOutline       `json:"section,omitempty" doc:"With section: the section read"`
	Text          string            `json:"text,omitempty" doc:"With section: its markdown, always whole; its comments and names fill the rest of 24 KB"`
	NeedsUpdating *DocNeedsUpdating `json:"needs_updating,omitempty" doc:"With section, when it needs an update: what changed and whom Baton asked"`
	Comments      []DocComment      `json:"comments,omitempty" doc:"With section: its open threads' comments, 10 at most; a resolved thread's replies are not open"`
	Names         []DocName         `json:"names,omitempty"`
	NamesMore     int               `json:"names_more,omitempty" doc:"The names left out to fit: with section, its names past 24 KB; without, the head's linked decisions, arcs, tickets and decisions past the outline's 4 KB"`
	// SectionsMore and Fix end an outline that does not fit 4 KB even
	// bare (R333).
	SectionsMore int    `json:"sections_more,omitempty" doc:"Without section: the sections left out of an outline that does not fit 4 KB"`
	Fix          string `json:"fix,omitempty" doc:"With sections_more: read the rest by section"`
}

// doc.create

type DocCreateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body DocCreateBody
}

type DocCreateBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Title          string   `json:"title" lint:"text" minLength:"1" maxLength:"200" example:"Checkout redesign"`
	Text           string   `json:"text" lint:"text" maxLength:"262144" doc:"The markdown; at most 64 sections of 16 KB (422 doc_invalid)"`
	About          []string `json:"about,omitempty" lint:"identifier" maxItems:"20" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The arcs and tickets it is about, by key"`
}

// doc.save

type DocSaveIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Body DocSaveBody
}

// ProposalKey and ProposalBody make doc.save proposable
// (registry.ProposalInput): an agent proposes an edit with doc.propose, and
// a person with write on the web, or an agent's session the approval table
// admits, approves it by sending doc.save with proposal. A person's
// approval with their own edits (edited) hashes as edited alone, which the
// proposal hook takes for Edit before approving rather than for the body
// proposed (design-docs plan, ruling 10; R330).
func (in *DocSaveIn) ProposalKey() string { return in.Body.Proposal }

func (in *DocSaveIn) ProposalBody() any {
	b := in.Body
	if b.Edited {
		return docEditedBody{Edited: true}
	}
	// Whether it is saved over a redaction is the approver's own to say.
	b.Proposal, b.IdempotencyKey, b.OverRedacted = "", "", false
	return b
}

// docEditedBody is what an edited approval's hash covers.
type docEditedBody struct {
	Edited bool `json:"edited"`
}

type DocSaveBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal        string `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposed edit: the body must be the one proposed (422 proposal_mismatch), unless a person sends edited" example:"PA-P14"`
	Edited          bool   `json:"edited,omitempty" doc:"A person's approval with their own edits: the text need not be the one proposed, and it closes the proposal as approved with edits; an agent's approval is always exact (422 proposal_mismatch); only with proposal (400 validation_failed without)"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"0" doc:"The document's version as last read; required (428 without it)"`
	OverRedacted    bool   `json:"over_redacted,omitempty" doc:"Says its writer has seen that a text it replaces was redacted, and that the new text holds none of the redacted words (409 text_redacted without it)"`
	Text            string `json:"text" lint:"text" maxLength:"262144" doc:"The whole markdown of the next version"`
	Note            string `json:"note,omitempty" lint:"text" maxLength:"500" doc:"What changed; an approval without one takes the proposal's reason, which doc.propose checks"`
}

// doc.propose

type DocProposeIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Body DocProposeBody
}

type DocProposeBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once; required from agents"`
	Read           int64    `json:"read" minimum:"1" doc:"The version the edit was made from"`
	Sections       []string `json:"sections" lint:"identifier" minItems:"1" maxItems:"64" pattern:"^h[1-9][0-9]{0,5}$" example:"[\"h3\"]" doc:"The ids of the sections it changes"`
	Text           string   `json:"text" lint:"text" maxLength:"262144" doc:"The whole markdown as proposed"`
	Reason         string   `json:"reason" lint:"text" minLength:"1" maxLength:"1000" doc:"Why; it is checked"`
}

type DocProposeOut struct {
	Proposal string `json:"proposal" example:"PA-P14"`
	Version  int64  `json:"version" doc:"The proposal's version"`
	EventSeq int64  `json:"event_seq"`
	// Warnings never refuse: the agent checks a workspace keeps (R330).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: ask_as_question, on reason when it asks a person, says how to raise it as a question instead"`
}

// doc.restore

type DocRestoreIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Body DocRestoreBody
}

type DocRestoreBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"0" doc:"The document's version as last read; required (428 without it)"`
	Of              int64  `json:"of" minimum:"1" doc:"The version to restore"`
}

// doc.history

type DocHistoryIn struct {
	WS      string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc     string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	From    int64  `query:"from" minimum:"0" doc:"With to: the diff from this version"`
	To      int64  `query:"to" minimum:"0" doc:"With from: the diff to this version"`
	Section string `query:"section" lint:"identifier" pattern:"^h[1-9][0-9]{0,5}$" doc:"With from and to: one section's diff, by its id in either version" example:"h3"`
	Cursor  string `query:"cursor" maxLength:"512" doc:"The next of the previous page"`
}

type DocVersionRow struct {
	Number            int64  `json:"number"`
	By                string `json:"by"`
	At                int64  `json:"at"`
	ApprovedBy        string `json:"approved_by,omitempty"`
	ApproverSessionID string `json:"approver_session_id,omitempty"`
	Edited            bool   `json:"edited,omitempty" doc:"A person approved the proposal with their own edits, so the text is theirs as well as the proposer's"`
	AppliedOnto       int64  `json:"applied_onto,omitempty" doc:"The version the approved proposal was applied onto: the document was saved since the version the proposal was read from, in sections the proposal leaves alone"`
	Note              string `json:"note,omitempty"`
	Proposal          string `json:"proposal,omitempty"`
	RestoreOf         int64  `json:"restore_of,omitempty"`
	ImportCommit      string `json:"import_commit,omitempty" doc:"The repository commit an imported version was made from"`
}

type DocSectionChange struct {
	ID      string `json:"id"`
	Heading string `json:"heading"`
	Change  string `json:"change" enum:"added,removed,changed,moved,renamed"`
	Words   string `json:"words,omitempty" doc:"The change by word, marked"`
}

type DocHistoryOut struct {
	Versions     []DocVersionRow    `json:"versions,omitempty" doc:"Newest first"`
	Diff         []DocSectionChange `json:"diff,omitempty" doc:"With from and to: the diff by section and by word, cut at a section to fit 32 KB, but never below one section"`
	Truncated    bool               `json:"truncated,omitempty" doc:"The diff was cut at a section to fit 32 KB (it keeps at least one section, which may be larger); fix says how to read the rest"`
	SectionsMore int                `json:"sections_more,omitempty" doc:"With truncated: the sections of the diff left out"`
	Fix          string             `json:"fix,omitempty" doc:"With truncated: read the diff a section at a time"`
	Next         string             `json:"next,omitempty"`
}

// doc.approval

type DocApprovalIn struct {
	WS       string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc      string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Proposal string `path:"proposal" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"The proposed edit's key" example:"PA-P14"`
}

// DocBlock is a section that blocks approving a proposed edit: one the
// edit changes, adds next to or removes, which a version saved since the
// edit's changed (R354).
type DocBlock struct {
	ID         string `json:"id" example:"h3"`
	Heading    string `json:"heading" doc:"Its heading in the version that changed it, or before, where that version removed it"`
	Version    int64  `json:"version,omitempty" doc:"The latest version since the edit's that changed it; absent when no one version did, as for a move two saves made together"`
	SavedBy    string `json:"saved_by,omitempty" doc:"Who saved that version: its author, the proposer of an approved edit"`
	ApprovedBy string `json:"approved_by,omitempty" doc:"Who approved that version's proposed edit, as doc.history's row names them; absent for a version saved directly"`
}

// DocSavedSince is a version saved since a proposed edit's (R354), with
// its author and, for one saved by approving a proposal, its approver
// (R357).
type DocSavedSince struct {
	Version    int64    `json:"version"`
	SavedBy    string   `json:"saved_by" doc:"Who saved it: its author, the proposer of an approved edit"`
	ApprovedBy string   `json:"approved_by,omitempty" doc:"Who approved its proposed edit, as doc.history's row names them; absent for a version saved directly"`
	Sections   []string `json:"sections" doc:"The ids of the sections it changed against the version before it"`
}

// DocRefusal is what approving answers now when it is refused: the
// problem's code, detail and fix, word for word.
type DocRefusal struct {
	Code   string `json:"code" enum:"doc_changed,doc_invalid,version_conflict"`
	Detail string `json:"detail"`
	Fix    string `json:"fix"`
}

type DocApprovalOut struct {
	Proposal  string             `json:"proposal" example:"PA-P14"`
	Read      int64              `json:"read" doc:"The version the edit was read from"`
	Version   int64              `json:"version" doc:"The version approving applies the edit onto: the current one"`
	Text      string             `json:"text,omitempty" doc:"The markdown approving saves now, whole and never cut: at most 256 KB, as a version holds; absent when approving is refused"`
	Sections  []DocSectionChange `json:"sections" doc:"The sections approving changes in version, by id and heading, without words; when refused, those the edit changes in read; empty when the edit's own text does not split against read, as refused version_conflict, or doc_invalid with nothing saved since, answers"`
	Refused   *DocRefusal        `json:"refused,omitempty" doc:"What approving answers now when it is refused: doc_changed naming the sections blocked, doc_invalid when the text it would save does not split (as the edit applied onto version past 64 sections or 256 KB, its merged text over the limit), or version_conflict when the proposal's own text no longer splits against its version"`
	Blocked   []DocBlock         `json:"blocked,omitempty" doc:"With refused doc_changed: the sections it names, each with the version that changed it and who saved that"`
	Since     []DocSavedSince    `json:"since,omitempty" doc:"The versions saved since read, newest first, 10 at most"`
	SinceMore int                `json:"since_more,omitempty" doc:"The versions saved since read left out of since"`
}

// doc.comment, doc.comment.resolve and doc.comment.reopen

type DocCommentIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Body DocCommentBody
}

type DocCommentBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Section        string `json:"section" lint:"identifier" pattern:"^h[1-9][0-9]{0,5}$" doc:"The section's id (422 doc_section_unknown)" example:"h3"`
	Quote          string `json:"quote,omitempty" lint:"text" maxLength:"500" doc:"The words of the section it is about"`
	Text           string `json:"body" lint:"text" minLength:"1" maxLength:"4096" doc:"The comment; an agent's is checked, and an @handle reaches FYI"`
	ReplyTo        string `json:"reply_to,omitempty" lint:"identifier" pattern:"^dc_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The comment it answers, making a thread"`
}

type DocCommentOut struct {
	ID       string `json:"id"`
	EventSeq int64  `json:"event_seq"`
	// Warnings never refuse, as entry.append's (R329): an agent's comment
	// that asks a person is kept with ask_as_question unless the
	// workspace's agent_checks is refuse.
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: ask_as_question, on body, for an agent's comment that asks a person, gives the command that asks where people answer; unknown_mention names the body's @handles that name no member of the workspace, which stay text"`
}

type DocCommentStateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	ID   string `path:"id" lint:"identifier" pattern:"^dc_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The thread's first comment" example:"dc_01JC0000000000000000000000"`
	Body DocCommentStateBody
}

type DocCommentStateBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
}

// DocCommentReopenIn is doc.comment.reopen's input, its own type
// (TestInputTypesAreDistinct).
type DocCommentReopenIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	ID   string `path:"id" lint:"identifier" pattern:"^dc_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The thread's first comment" example:"dc_01JC0000000000000000000000"`
	Body DocCommentStateBody
}

// doc.comments

type DocCommentsIn struct {
	WS      string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc     string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	State   string `query:"state" lint:"identifier" enum:"open,resolved" doc:"Only open or only resolved threads; both when absent"`
	Section string `query:"section" lint:"identifier" pattern:"^h[1-9][0-9]{0,5}$" doc:"Only the threads on this section, by id" example:"h3"`
	Thread  string `query:"thread" lint:"identifier" pattern:"^dc_[0-9A-HJKMNP-TV-Z]{26}$" doc:"One thread, named by any of its comments; cursor then pages its replies" example:"dc_01JC0000000000000000000000"`
	Cursor  string `query:"cursor" maxLength:"512" doc:"The next of the previous page"`
}

// DocThread is a thread: its first comment, its section and its replies.
type DocThread struct {
	DocComment
	Section     string       `json:"section" example:"h3"`
	Replies     []DocComment `json:"replies,omitempty" doc:"Oldest first"`
	RepliesMore int          `json:"replies_more,omitempty" doc:"The replies left out to fit 24 KB: read them with thread and the next cursor"`
}

type DocCommentsOut struct {
	Threads []DocThread `json:"threads" doc:"Oldest first, each with its replies, at most 24 KB a page"`
	Next    string      `json:"next,omitempty" doc:"The next page's cursor; absent on the last page"`
}

// doc.refs and doc.stale

type DocRefsIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Kind string `query:"kind" lint:"identifier" enum:"ticket,arc,decision,operation,state,file" doc:"What is named"`
	Name string `query:"name" lint:"text" minLength:"1" maxLength:"200" doc:"Its key, operation, state or file path"`
}

type DocSectionRef struct {
	Doc     string `json:"doc"`
	Title   string `json:"title"`
	Section string `json:"section"`
	Heading string `json:"heading"`
}

type DocRefsOut struct {
	Sections []DocSectionRef `json:"sections,omitempty" doc:"The sections that name it, in each document's current version: 20 at most, within 3 KB"`
	More     int             `json:"sections_more,omitempty" doc:"The sections left out to fit"`
}

type DocStaleIn struct {
	WS string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

type DocStaleRow struct {
	DocSectionRef
	Changed []string `json:"changed" doc:"What changed that the section names"`
	AskedBy string   `json:"asked_by,omitempty" doc:"A person's ask; absent for Baton's"`
}

type DocStaleOut struct {
	Sections []DocStaleRow `json:"sections,omitempty" doc:"For an agent, the sections it is asked to update; for a person, every section needing an update: 20 at most, within 3 KB"`
	More     int           `json:"sections_more,omitempty" doc:"The sections left out to fit"`
}

// doc.ask and doc.agent.set

type DocAskIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Body DocAskBody
}

type DocAskBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Agent          string   `json:"agent" lint:"identifier" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The agent asked (403 not_an_agent)"`
	Sections       []string `json:"sections" lint:"identifier" minItems:"1" maxItems:"64" pattern:"^h[1-9][0-9]{0,5}$" example:"[\"h3\"]" doc:"The ids of the sections to update"`
	Note           string   `json:"note,omitempty" lint:"text" maxLength:"1000"`
}

type DocAskOut struct {
	ID       string `json:"id"`
	EventSeq int64  `json:"event_seq"`
}

// doc.still_right (R351)

type DocStillRightIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Body DocStillRightBody
}

type DocStillRightBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"0" doc:"The document's version as last read; required (428 without it)"`
	Section         string `json:"section" lint:"identifier" pattern:"^h[1-9][0-9]{0,5}$" example:"h3" doc:"The id of the section that needs updating, in the current version"`
	Through         int64  `json:"through" minimum:"0" doc:"needs_updating's through, as the section was read: the mark clears the changes at or below it"`
}

type DocAgentSetIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc  string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
	Body DocAgentSetBody
}

type DocAgentSetBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Agent          string `json:"agent,omitempty" lint:"identifier" pattern:"^[a-z0-9][a-z0-9._-]{0,39}$" doc:"The document's agent; absent for none (403 not_an_agent)"`
}

// doc.import and doc.export

type DocImportIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body DocImportBody
	// form is a multipart import's form past its body part, its pictures
	// unread: the write's Prepare phase streams each (docimport.go).
	form *multipartForm
}

type DocImportCommit struct {
	Commit  string `json:"commit" lint:"identifier" pattern:"^[0-9a-fA-F]{7,40}$" example:"9f45a08"`
	At      int64  `json:"at" minimum:"0"`
	Handle  string `json:"handle" lint:"text" maxLength:"100" doc:"The commit's author, as the repository names them"`
	Message string `json:"message" lint:"text" maxLength:"1000"`
	Text    string `json:"text" lint:"text" maxLength:"262144"`
	// Pictures name, for each picture this commit's text cites, the
	// content it had then, when the import sends more than one under that
	// path; "" names none, for a commit that does not hold it yet (R352).
	Pictures map[string]string `json:"pictures,omitempty" lint:"json" maxProperties:"100" doc:"The pictures the commit's text cites, by the path it cites, each the SHA-256 of the file as the commit holds it: which of the pictures sent under that path its version cites. A path the import sends once needs none; an empty string names none of the path's pictures, for a commit that does not hold it yet: its link stays as written, with picture_missing" example:"{\"images/flow.png\":\"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08\"}"`
}

type DocImportBody struct {
	IdempotencyKey string            `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Title          string            `json:"title" lint:"text" minLength:"1" maxLength:"200"`
	Text           string            `json:"text" lint:"text" maxLength:"262144" doc:"The file's markdown, version 1. Each picture it cites by a path relative to the file (![flow](images/flow.png)) and the request sends as a file part named by that path is stored as the document's attachment, and the link is rewritten to it in every version; a cited picture the request lacks keeps its link, with a picture_missing warning"`
	RepoPath       string            `json:"repo_path,omitempty" lint:"text" maxLength:"500" doc:"The file's path in its repository"`
	RepoCommit     string            `json:"repo_commit,omitempty" lint:"identifier" pattern:"^[0-9a-fA-F]{7,40}$"`
	About          []string          `json:"about,omitempty" lint:"identifier" maxItems:"20" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The arcs and tickets it is about, by key"`
	History        []DocImportCommit `json:"history,omitempty" maxItems:"200" doc:"Each commit's text, oldest first, as versions; each is linted (422 redaction_lint on history[i].text, which baton doc import names by commit and line)"`
}

type DocExportIn struct {
	WS  string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Doc string `path:"doc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The document's key" example:"PA-40"`
}

type DocPicture struct {
	Name       string `json:"name" doc:"Its file name in the export"`
	Attachment string `json:"attachment" doc:"The attachment it is read from"`
}

type DocExportOut struct {
	Text     string       `json:"text" doc:"The current version's plain markdown"`
	Pictures []DocPicture `json:"pictures,omitempty"`
}

// doc.prefs is bookkeeping (appendix E2), as read_marker.set is: a person's
// own choice, on their membership, with no event.

type DocPrefsIn struct {
	Body DocPrefsBody
}

type DocPrefsBody struct {
	Workspace string `json:"workspace" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Comments  string `json:"comments" lint:"identifier" enum:"beside,under" doc:"Where a document's comments show for the caller: beside each section, or under it, folded"`
}

type DocPrefsOut struct {
	Comments string `json:"comments"`
}

// design_type.upgrade

// DesignTypeUpgradeIn is the first start's command in one workspace that
// migration 11304 marked: its tickets have the type design and its config
// no design_type. SystemOnly, never routed.
type DesignTypeUpgradeIn struct {
	WS string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"AT"`
}

// DesignTypeUpgradeOut is the design type the workspace's config got.
type DesignTypeUpgradeOut struct {
	DesignType    string `json:"design_type,omitempty" doc:"The design type set: the first of design-2, design-3 and so on that names none of the types; absent when the workspace had no mark or already a design type" example:"design-2"`
	ConfigVersion int64  `json:"config_version,omitempty" doc:"The config's version after it; absent when nothing changed"`
	EventSeq      int64  `json:"event_seq,omitempty" doc:"The config.changed event's seq; absent when nothing changed"`
}
