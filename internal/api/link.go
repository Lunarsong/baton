package api

import "baton/internal/problem"

// Typed links and parents (design 2; appendix E2; slice 2c plan, section
// 2): duplicates, relates-to, supersedes and fixed-by between tickets of
// a workspace, and external links to a web address. blocks and blocked-by
// are no links: each adds a ticket wait (design 2). child-of and parent-of
// are no links either: each sets a ticket's parent, which link.remove
// clears through the link id "parent". A link is drawn from the obsolete
// ticket to the canonical one, relates-to is stored once, and a removed
// link is marked removed, never deleted. Every operation on one link is
// named under its ticket's key, as an entry's are; a link of another
// ticket gets the 404 of an unknown id.

// The link kinds; the two that add a ticket wait instead; and the two that
// set a ticket's parent instead (ruling R149).
const (
	LinkDuplicates = "duplicates"
	LinkRelatesTo  = "relates-to"
	LinkSupersedes = "supersedes"
	LinkExternal   = "external"
	LinkBlocks     = "blocks"
	LinkBlockedBy  = "blocked-by"
	LinkChildOf    = "child-of"
	LinkParentOf   = "parent-of"
	// LinkFixedBy is drawn from the fixed ticket to the work that fixed
	// it, in I21's relation with duplicates and supersedes.
	LinkFixedBy = "fixed-by"
)

// LinkParent is the link id link.remove takes to clear a ticket's parent,
// which no link row holds.
const LinkParent = "parent"

// The limits of links (slice 2c plan, ruling 14).
const (
	// LinksLiveMax is the most live links a ticket may have: one more is
	// 422 too_many_links.
	LinksLiveMax = 50
	// LinkRowMax is a link.list row's budget, in bytes.
	LinkRowMax = 360
	// LinkViewRows are the links the current-state view lists before its
	// count.
	LinkViewRows = 5
)

// LinkAck names a link in an acknowledgement.
type LinkAck struct {
	ID      string `json:"id" example:"l_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Removed bool   `json:"removed,omitempty"`
	Version int64  `json:"version"`
}

// link.add

// LinkAddIn links a ticket to another ticket of its workspace, or to a web
// address. Agents must send an idempotency key (422
// idempotency_key_required).
type LinkAddIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body LinkAddBody
}

// LinkAddBody is the link: its kind and its other end, a ticket or a web
// address. A self-reference is refused, and a link or parent that would
// close a cycle of supersedes and duplicates, or of parents, gets 422
// dependency_cycle.
type LinkAddBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the intent" example:"PA-7:link:pr-88"`
	// Kind is blocks or blocked-by too, which add a ticket wait (on the
	// target, or on this ticket) and no link; and child-of or parent-of,
	// which set this ticket's parent, or the target's, and no link.
	Kind string `json:"kind" lint:"identifier" enum:"duplicates,relates-to,supersedes,fixed-by,external,blocks,blocked-by,child-of,parent-of" doc:"duplicates, relates-to, supersedes, fixed-by (from the fixed ticket to the work that fixed it; an agent gives a reason) or external; blocks and blocked-by add a ticket wait instead; child-of and parent-of set a parent instead" example:"relates-to"`
	// Target is the other ticket, for every kind but external.
	Target  string `json:"target,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"A ticket of the workspace, for every kind but external" example:"PA-9"`
	URL     string `json:"url,omitempty" lint:"text" maxLength:"1000" pattern:"^https?://[!-~]+$" doc:"An external link's address: http or https, at most 1,000 characters" example:"https://git.example.org/acme/shop/pull/88"`
	URLKind string `json:"url_kind,omitempty" lint:"identifier" enum:"pull_request,commit,branch,build,ci_run" doc:"What the address is: pull_request, commit, branch, build or ci_run"`
	// Reason is the ticket wait's, for blocks and blocked-by, and a
	// fixed-by link's, which an agent must give.
	Reason string `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"For blocks and blocked-by: the wait's reason; for fixed-by: why the work fixed the ticket, required from agents; at most 200 characters"`
}

// LinkAddOut acknowledges the link, for blocks and blocked-by the ticket
// wait it added, or for child-of and parent-of the ticket whose parent it
// set (at most 200 bytes).
type LinkAddOut struct {
	Link *LinkAck `json:"link,omitempty" doc:"The link; absent for blocks, blocked-by, child-of and parent-of"`
	Wait *WaitAck `json:"wait,omitempty" doc:"For blocks and blocked-by: the ticket wait added"`
	// Child is the ticket whose parent child-of or parent-of set, at its
	// new version.
	Child *TicketRef `json:"child,omitempty" doc:"For child-of and parent-of: the ticket whose parent was set, at its new version"`
	// Existing says the same live link, an identical open wait, or the
	// parent already set, was returned, and nothing was recorded;
	// relates-to added from its other end returns the stored one.
	Existing bool  `json:"existing,omitempty" doc:"The same link, wait or parent was returned; nothing was recorded"`
	EventSeq int64 `json:"event_seq"`
	// RelatedOpen lists, for a pull request or commit link, the open
	// tickets the work may also resolve (find-step plan, section 6).
	RelatedOpen *RelatedOpen `json:"related_open,omitempty" doc:"For an external link of url_kind pull_request or commit: open tickets this work may also resolve, at most 3 and a count"`
	// Warnings never refuse: the parent is set.
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: ticket_without_step on fields.from_item, as ticket.create's, when an agent's child-of or parent-of leaves the child under an arc whose plan has open steps, on none of them (one closed without being done is not warned); its ticket.update names the child and its new version, or, where the child's claim refuses the agent that call, says who can make it; wait_loop, as ticket.transition's, when a child-of or parent-of closes the loop through another ticket (a parent the child, or a ticket in it, waits on is refused)"`
}

// link.remove

// LinkRemoveIn marks a link removed, or with the id "parent" clears the
// ticket's parent. A blocks has no link to remove: undo it with
// wait.withdraw or wait.cancel.
type LinkRemoveIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID   string `path:"id" lint:"identifier" pattern:"^(l_[0-9A-HJKMNP-TV-Z]{26}|parent)$" doc:"The link's id, or parent to clear the ticket's parent" example:"l_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body LinkRemoveBody
}

// LinkRemoveBody gives the link's version, or, clearing a parent, the
// ticket's.
type LinkRemoveBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The link's version as last read, or the ticket's to clear its parent; required (428 without it)" example:"1"`
}

// LinkRemoveOut acknowledges the removal, or the cleared parent (at most
// 200 bytes).
type LinkRemoveOut struct {
	Link     *LinkAck   `json:"link,omitempty" doc:"The link removed; absent when a parent was cleared"`
	Child    *TicketRef `json:"child,omitempty" doc:"With the id parent: the ticket whose parent was cleared, at its new version"`
	EventSeq int64      `json:"event_seq"`
}

// link.get

// LinkGetIn reads one link whole: the read a cut row names.
type LinkGetIn struct {
	Key string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID  string `path:"id" pattern:"^l_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The link's id" example:"l_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// LinkGetOut is the link, whole.
type LinkGetOut struct {
	Link    LinkView `json:"link"`
	AsOfSeq int64    `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// LinkView is one link, whole, as read from the ticket named: Reverse
// says the link was drawn from its other end ("duplicated by PA-9").
type LinkView struct {
	ID      string `json:"id" example:"l_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket  string `json:"ticket" doc:"The ticket it was drawn from" example:"PA-7"`
	Kind    string `json:"kind" enum:"duplicates,relates-to,supersedes,fixed-by,external"`
	Target  string `json:"target,omitempty" doc:"The other ticket" example:"PA-9"`
	Reverse bool   `json:"reverse,omitempty" doc:"Read from its other end: duplicated by, superseded by"`
	URL     string `json:"url,omitempty"`
	URLKind string `json:"url_kind,omitempty" enum:"pull_request,commit,branch,build,ci_run"`
	// LiveStatus is an external link's live status, which inbound events
	// set (appendix A12).
	LiveStatus string   `json:"live_status,omitempty" doc:"An external link's live status, from inbound events" example:"checks passing"`
	Added      Changed  `json:"added" doc:"When it was added, its event and who added it"`
	Removed    *Changed `json:"removed,omitempty" doc:"When it was removed, its event and by whom"`
	Version    int64    `json:"version"`
}

// link.list

// LinkListIn lists a ticket's links from both ends, by kind: live ones by
// default.
type LinkListIn struct {
	Key    string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	State  string `query:"state" enum:"live,removed,all" default:"live" doc:"Only live or removed links; all for every one"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// LinkListOut is one page, with the ticket's parent and children.
type LinkListOut struct {
	Links      []LinkRow `json:"links"`
	Parent     string    `json:"parent,omitempty" doc:"The ticket's parent" example:"PA-3"`
	Children   int       `json:"children" doc:"How many tickets name it as their parent"`
	NextCursor string    `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int       `json:"total" doc:"Links matching the filters"`
	AsOfSeq    int64     `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// LinkRow is one link in a list, as read from the ticket named: at most 360
// bytes, its address cut to fit; link.get returns it whole.
type LinkRow struct {
	ID         string `json:"id" example:"l_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Kind       string `json:"kind" enum:"duplicates,relates-to,supersedes,fixed-by,external"`
	Ticket     string `json:"ticket,omitempty" doc:"The ticket at its other end" example:"PA-9"`
	Reverse    bool   `json:"reverse,omitempty" doc:"Read from its other end: duplicated by, superseded by"`
	URL        string `json:"url,omitempty" doc:"Cut to fit, marked truncated"`
	URLKind    string `json:"url_kind,omitempty" enum:"pull_request,commit,branch,build,ci_run"`
	LiveStatus string `json:"live_status,omitempty"`
	Removed    bool   `json:"removed,omitempty"`
	Version    int64  `json:"version"`
	Truncated  bool   `json:"truncated,omitempty" doc:"Something was cut; link.get returns it whole"`
}

// The links line of the current-state view (appendix C4; slice 2c plan,
// section 5): the parent, the count of children, what the ticket blocks
// (from the ticket waits on it) and its links, five and the count, cut in
// C2's order and counted under omitted.

// CurrentLinks are a ticket's parent, children and links in its
// current-state view.
type CurrentLinks struct {
	Parent   string `json:"parent,omitempty" example:"PA-3"`
	Children int    `json:"children"`
	// Blocks are the tickets whose open ticket waits name this one: "blocks
	// PA-50".
	Blocks      []string    `json:"blocks,omitempty" doc:"Tickets waiting on this one" example:"[\"PA-50\"]"`
	BlocksCount int         `json:"blocks_count,omitempty"`
	Links       []LinkBrief `json:"links" doc:"At most 5 live links"`
	Count       int         `json:"count" doc:"Live links in all"`
}

// LinkBrief is one link in the current-state view: its address cut to fit;
// link.get returns it whole.
type LinkBrief struct {
	ID        string `json:"id" example:"l_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Kind      string `json:"kind" enum:"duplicates,relates-to,supersedes,fixed-by,external"`
	Ticket    string `json:"ticket,omitempty" example:"PA-9"`
	Reverse   bool   `json:"reverse,omitempty"`
	URL       string `json:"url,omitempty"`
	URLKind   string `json:"url_kind,omitempty" enum:"pull_request,commit,branch,build,ci_run"`
	Truncated bool   `json:"truncated,omitempty"`
}
