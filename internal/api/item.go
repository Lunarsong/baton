package api

import "baton/internal/problem"

// Items (design 2 and 7.5; appendix C1; slice 2c plan, section 2): a
// ticket's checklist, which its owner ticks. Each item may say what done
// means (done_when) and carry evidence for done; an agent's done without
// evidence is stored assumed and shown "done · no evidence" (F2). A ticket's
// close drops its open items, and its reopen restores them (F1). Every
// operation on one item is named under its ticket's key, as an entry's
// are; an item of another ticket gets the 404 of an unknown id.

// The item states.
const (
	ItemOpen    = "open"
	ItemDone    = "done"
	ItemDropped = "dropped"
)

// The limits of items (appendix C1; slice 2c plan, ruling 9).
const (
	// ItemTextMax is an item's text, done_when and drop reason, in
	// characters.
	ItemTextMax = 200
	// ItemsOpenMax is the most open items a ticket may have: one more is
	// 422 too_many_items.
	ItemsOpenMax = 50
	// ItemRowMax is an item.list row's budget, in bytes.
	ItemRowMax = 360
	// ItemViewRows are the items the current-state view lists before its
	// count.
	ItemViewRows = 5
	// ItemDetailMax is a step's detail: Markdown, at most 4,096 bytes of
	// UTF-8, counted by the server (413 too_large), as a decision's context.
	ItemDetailMax = 4096
)

// ItemAck names an item in an acknowledgement.
type ItemAck struct {
	ID      string `json:"id" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	State   string `json:"state" enum:"open,done,dropped"`
	Version int64  `json:"version"`
}

// item.add

// ItemAddIn adds an item to a ticket. Agents must send an idempotency key
// (422 idempotency_key_required).
type ItemAddIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ItemAddBody
}

// ItemAddBody is the item. An identical open item, compared after folding
// case and spaces, is returned, recording nothing; one whose words overlap
// an open item's by 0.8 or more is added, and the reply names it under
// similar.
type ItemAddBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the intent" example:"PA-7:item:migration"`
	Text           string `json:"text" lint:"text" minLength:"1" maxLength:"200" doc:"At most 200 characters. A step of a plan is an outcome a person outside the work understands, with no number of its own: the page numbers the steps, and technical notes (file names, flags, code and approach) go in the step's detail and the ticket made from the step" example:"Discount totals match the price list"`
	// Owner is who ticks it: a member's handle, role:<label> for any
	// holder of the role, or ticket:holder for whoever holds the ticket.
	Owner    string `json:"owner,omitempty" lint:"identifier" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|ticket:holder)$" doc:"A member's handle, role:<label>, or ticket:holder for whoever holds the ticket's live claim" example:"impl-1"`
	DoneWhen string `json:"done_when,omitempty" lint:"text" maxLength:"200" doc:"What done means, written as plainly as the text; at most 200 characters" example:"Every discount gives the total the price list shows"`
	// Confidence and Evidence follow I19: verified needs evidence (422
	// evidence_required).
	Confidence     string        `json:"confidence,omitempty" lint:"identifier" enum:"verified,inferred,assumed" doc:"The confidence of a done item; verified needs evidence"`
	Evidence       []EvidenceRef `json:"evidence,omitempty" maxItems:"10" doc:"At most 10 web addresses or entries"`
	SourceDecision string        `json:"source_decision,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"The decision it comes from" example:"PA-D7"`
	Position       int           `json:"position,omitempty" minimum:"1" maximum:"50" doc:"Its place among the open items, from 1; last when absent"`
	// Detail is a step's technical notes (BAT-143), which the step's
	// words leave out; no plain-step warning applies to it.
	Detail string `json:"detail,omitempty" lint:"text" maxLength:"4096" format:"markdown" doc:"Markdown; at most 4,096 bytes: a step's technical notes (file names, flags, code, approach), while its text stays a plain outcome; item.get returns it, and an item.list row says has_detail"`
}

// ItemAddOut acknowledges the item (at most 200 bytes, and its warnings).
type ItemAddOut struct {
	Item ItemAck `json:"item"`
	// Existing says an identical open item was returned, and nothing was
	// recorded.
	Existing bool `json:"existing,omitempty" doc:"An identical open item was returned; nothing was recorded"`
	// Similar names at most two open items whose words overlap this one's
	// by 0.8 or more; the item was added all the same.
	Similar []string `json:"similar,omitempty" doc:"At most 2 open items much like it" example:"[\"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y\"]"`
	// Hint is item_vague for an agent's item with no done_when whose text
	// starts "look into", "investigate", "clean up" or "improve" (F7): a
	// hint, never a refusal.
	Hint     string `json:"hint,omitempty" enum:"item_vague" doc:"item_vague: say what done means; the item was added all the same"`
	EventSeq int64  `json:"event_seq"`
	// Warnings never refuse (BAT-143): a step is written plainly.
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look, on text or done_when: item_numbered, when it starts with its own number or label (S1, Step 2, 1., (a), #1, Phase 1:), gives it without; item_code_words, when it is mostly code words, says to write the outcome and put the code words in the step's detail or the ticket made from the step; unknown_mention, on detail, names the @handles in it that name no member of the workspace, which stay text; on an arc's step: step_measure, on text, quotes a measurement (30 seconds, 4 digits) and says the number goes in a ticket made from the step; done_when_pull_request, on done_when, when it names a pull request (pull request, PR, merge request, an address with /pull/N), says a merged pull request is a ticket's finish line; outside_tracker, on text or done_when, quotes an issue in another tracker (an address with /issues/N, Jira's /browse/KEY-N or Linear's /issue/) and says to make the work a Baton ticket from the step. Where agent checks say refuse, an agent's done_when_pull_request and outside_tracker are refused 422 with that code"`
}

// item.update

// ItemUpdateIn changes an item: its owner (or a holder of its role) or a
// human (403 not_item_owner otherwise). Any change raises its touched_seq.
type ItemUpdateIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID   string `path:"id" lint:"identifier" pattern:"^i_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The item's id" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body ItemUpdateBody
}

// ItemUpdateBody names the item's version and only what changes: its
// state, with a drop's reason (422 required_fields_missing without one),
// and under fields what else changes. They travel as one fields object,
// as a decision amendment's do (ruling R41), so a schema refusal of the
// whole body stays within its 1.5 KB envelope (appendix C2).
type ItemUpdateBody struct {
	IdempotencyKey  string            `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64            `json:"expected_version,omitempty" minimum:"1" doc:"The item's version as last read; required (428 without it)" example:"1"`
	OverRedacted    bool              `json:"over_redacted,omitempty" doc:"Says its writer has seen that a text it replaces was redacted, and that the new text holds none of the redacted words (409 text_redacted without it)"`
	State           string            `json:"state,omitempty" lint:"identifier" enum:"open,done,dropped" doc:"open, done, or dropped with a reason"`
	Reason          string            `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Why it is dropped; at most 200 characters"`
	Fields          *ItemUpdateFields `json:"fields,omitempty" doc:"The text, owner, what done means, place, confidence, evidence and detail that change"`
	Proposal        string            `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
}

// ProposalKey and ProposalBody make item.update proposable
// (registry.ProposalInput): an agent that may not change an item proposes
// the change, for a person to approve (BAT-65).
func (in *ItemUpdateIn) ProposalKey() string { return in.Body.Proposal }

func (in *ItemUpdateIn) ProposalBody() any {
	b := in.Body
	// Whether it is saved over a redaction is the approver's own to say.
	b.Proposal, b.IdempotencyKey, b.OverRedacted = "", "", false
	return b
}

// ItemUpdateFields are what else an item update changes, each replacing
// the item's.
type ItemUpdateFields struct {
	Text       *string        `json:"text,omitempty" lint:"text" minLength:"1" maxLength:"200" doc:"Replaces the text"`
	Owner      *string        `json:"owner,omitempty" lint:"identifier" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|ticket:holder)$" doc:"Replaces the owner: a member's handle, role:<label> or ticket:holder" example:"rev-1"`
	DoneWhen   *string        `json:"done_when,omitempty" lint:"text" maxLength:"200" doc:"Replaces what done means; an empty string clears it"`
	Position   int            `json:"position,omitempty" minimum:"1" maximum:"50" doc:"Moves it among the open items"`
	Confidence string         `json:"confidence,omitempty" lint:"identifier" enum:"verified,inferred,assumed" doc:"The confidence of done; verified needs evidence"`
	Evidence   *[]EvidenceRef `json:"evidence,omitempty" maxItems:"10" doc:"Replaces the evidence"`
	Detail     *string        `json:"detail,omitempty" lint:"text" maxLength:"4096" format:"markdown" doc:"Replaces the step's detail: Markdown, at most 4,096 bytes; an empty string clears it"`
}

// ItemUpdateOut acknowledges the change (at most 200 bytes, and its
// warnings).
type ItemUpdateOut struct {
	Item     ItemAck `json:"item"`
	EventSeq int64   `json:"event_seq"`
	// Warnings never refuse, as item.add's (BAT-143).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look, on fields.text or fields.done_when when the change sets it: item_numbered and item_code_words, as item.add's; unknown_mention on fields.detail, as item.add's; item_has_tickets on state, when the change drops an arc's step that tickets still name in fields.from_item, or marks it done with such tickets open: it names them, five and a count, and says to move each onto an open step with ticket.update fields.from_item, which whoever may edit the arc's steps does for a held ticket too, without its claim; step_measure on an arc's step's fields.text, and done_when_pull_request and outside_tracker on its fields.text or fields.done_when, as item.add's, an agent's last two refused 422 where agent checks say refuse"`
}

// item.get

// ItemGetIn reads one item whole: the read a cut row names.
type ItemGetIn struct {
	Key string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID  string `path:"id" pattern:"^i_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The item's id" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// ItemGetOut is the item, whole.
type ItemGetOut struct {
	Item    ItemView `json:"item"`
	AsOfSeq int64    `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
	// Refs are the attachments its evidence cites (ruling 34).
	Refs []AttachmentInfo `json:"refs,omitempty" doc:"The attachments its evidence cites"`
}

// ItemView is one item, whole.
type ItemView struct {
	ID       string `json:"id" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket   string `json:"ticket" example:"PA-7"`
	Text     string `json:"text"`
	State    string `json:"state" enum:"open,done,dropped"`
	Owner    string `json:"owner,omitempty" doc:"A handle, role:<label> or ticket:holder" example:"impl-1"`
	DoneWhen string `json:"done_when,omitempty"`
	// Unverified marks an item done without evidence, or assumed: "done ·
	// no evidence" (F2).
	Unverified     bool          `json:"unverified,omitempty" doc:"Done without evidence, or assumed"`
	Confidence     string        `json:"confidence,omitempty" enum:"verified,inferred,assumed"`
	Evidence       []EvidenceRef `json:"evidence"`
	SourceDecision string        `json:"source_decision,omitempty" example:"PA-D7"`
	SourceItem     string        `json:"source_item,omitempty" doc:"The item item.settle moved this one from" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Position       int           `json:"position"`
	Detail         string        `json:"detail,omitempty" format:"markdown" doc:"A step's technical notes, whole"`
	DropReason     string        `json:"drop_reason,omitempty"`
	MadeTickets    []string      `json:"made_tickets,omitempty" doc:"An arc's step: the tickets still made from it (their fields.from_item names it), by key in number order, at most 5; made_count counts them all" example:"[\"PA-41\"]"`
	MadeCount      int           `json:"made_count,omitempty" doc:"An arc's step: how many tickets are still made from it"`
	TouchedSeq     int64         `json:"touched_seq" doc:"The event of its last change"`
	Added          Changed       `json:"added" doc:"When it was added, its event and who added it"`
	Closed         *Changed      `json:"closed,omitempty" doc:"When it was done or dropped, its event and by whom"`
	Version        int64         `json:"version"`
}

// item.list

// ItemListIn lists a ticket's items by position: open ones by default, so
// a plan's done and dropped steps need state=all.
type ItemListIn struct {
	Key   string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	State string `query:"state" enum:"open,done,dropped,all" default:"open" doc:"Only items in this state: open when not given, so done and dropped items are left out; all for every one, as a planner reading its whole plan needs"`
	// Owner narrows the list to one owner: me, actor:<handle>,
	// role:<label> or ticket:holder. me takes ticket:holder's items while
	// the caller holds the ticket.
	Owner  string `query:"owner" maxLength:"50" pattern:"^(me|actor:[a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|ticket:holder)$" doc:"me, actor:<handle>, role:<label> or ticket:holder; me includes ticket:holder's items while the caller holds the ticket" example:"me"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// ItemListOut is one page.
type ItemListOut struct {
	Items      []ItemRow `json:"items"`
	NextCursor string    `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int       `json:"total" doc:"Items matching the filters"`
	AsOfSeq    int64     `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// ItemRow is one item in a list: at most 360 bytes, its text and done_when
// cut to fit; item.get returns it whole.
type ItemRow struct {
	ID         string `json:"id" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Text       string `json:"text" doc:"Cut to fit, marked truncated"`
	State      string `json:"state" enum:"open,done,dropped"`
	Owner      string `json:"owner,omitempty" example:"impl-1"`
	DoneWhen   string `json:"done_when,omitempty" doc:"Cut to fit, marked truncated"`
	Unverified bool   `json:"unverified,omitempty" doc:"Done without evidence, or assumed"`
	Position   int    `json:"position"`
	Version    int64  `json:"version"`
	Truncated  bool   `json:"truncated,omitempty" doc:"Something was cut; item.get returns it whole"`
	HasDetail  bool   `json:"has_detail,omitempty" doc:"It has a detail, which item.get returns"`
	// The tickets made from an arc's step (R405).
	MadeTickets []string `json:"made_tickets,omitempty" doc:"An arc's step: the tickets still made from it, by key in number order, at most 3; made_count counts them all, and item.get names 5" example:"[\"PA-41\"]"`
	MadeCount   int      `json:"made_count,omitempty" doc:"An arc's step: how many tickets are still made from it"`
}

// The items block of the current-state view (appendix C1, C2; slice 2c
// plan, section 5), which the item package gives the ticket package
// through ticket.ItemSource; cut in C2's order, counted under omitted.

// CurrentItems are a ticket's open items in its current-state view, by
// position: at most five, and the count of them all.
type CurrentItems struct {
	Items []ItemBrief `json:"items" doc:"At most 5 open items, by position"`
	Count int         `json:"count" doc:"Open items in all"`
}

// ItemBrief is one open item in the current-state view: its text and
// done_when cut to fit; item.get returns it whole.
type ItemBrief struct {
	ID             string `json:"id" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Text           string `json:"text"`
	Owner          string `json:"owner,omitempty" example:"impl-1"`
	DoneWhen       string `json:"done_when,omitempty"`
	SourceDecision string `json:"source_decision,omitempty" example:"PA-D7"`
	Truncated      bool   `json:"truncated,omitempty"`
	// Why marks, in the holder's snapshot, an item someone else owns (F5),
	// as the owner's digest marks it held by the holder.
	Why string `json:"why,omitempty" doc:"In the holder's snapshot: owned by someone else, who settles it" example:"owned by rev-1"`
}

// ItemMakeTicketsIn makes a ticket from each open step of an arc that has
// none (R408): titled from its step, the arc its parent and
// fields.from_item the step. Agents must send an idempotency key.
type ItemMakeTicketsIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The arc's key" example:"PA-3"`
	Body ItemMakeTicketsBody
}

// ItemMakeTicketsBody names no step: the command reads, under the lock,
// which open steps have no ticket.
type ItemMakeTicketsBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the intent" example:"PA:PA-3:step-tickets"`
}

// ItemMakeTicketsOut names each ticket made, with its step. Warnings
// never refuse a person's tickets (R408).
type ItemMakeTicketsOut struct {
	Tickets  []StepTicket        `json:"tickets" doc:"Each ticket made, in the plan's order; empty when every open step already has one"`
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look, as ticket.create warns each ticket, its field under the ticket's place in tickets (tickets[1].title): outside_tracker when a step's text, a ticket's title, names an issue in another tracker; unknown_mention under a goal taken from a step. Where agent checks say refuse, an agent's outside_tracker refuses the command 422, naming the steps, and no ticket is made"`
	EventSeq int64               `json:"event_seq"`
}

// StepTicket is a ticket made from a step.
type StepTicket struct {
	Key     string `json:"key" example:"PA-14"`
	Version int64  `json:"version" example:"1"`
	Item    string `json:"item" doc:"The step it is made from, its fields.from_item" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}
