package api

// Slice 3's operations (slice 3 plan, section 2): claims and their leases,
// reviews, the event stream, saved views, notifications, the security
// list and item cues. Each is declared at the contract and answers 500
// internal until its handler is built.

import "baton/internal/problem"

// Holder is a ticket's live claim's holder, as the claim package's fixed
// interfaces pass it (slice 3 plan, section 10): the claim, the session,
// actor and connection holding it, the role it acts in, when its lease
// runs out, and whether a person holds it.
type Holder struct {
	ClaimID, Session, Actor, Connection, Role string
	ExpiresAt                                 int64
	Human                                     bool
}

// claim.take

// ClaimTakeIn claims a ticket for the caller's session.
type ClaimTakeIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ClaimTakeBody
}

// ClaimTakeBody is the lease's length and an optional move made in the
// same command (F2).
type ClaimTakeBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	TTLS            int    `json:"ttl_s,omitempty" minimum:"60" maximum:"7200" doc:"The lease in seconds, from 60 to 7,200; the workspace's lease when absent"`
	MoveTo          string `json:"move_to,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"A state to move the ticket to under the new claim" example:"in-progress"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The ticket's version: with move_to, the version the move is made from (an agent must send it); alone, the claim is taken only while the ticket is at it"`
}

// ClaimOut is a claim command's small acknowledgement, within
// ClaimAckBudget (R200, CM3-G4): the claim's id, version and expiry, the
// event that recorded it and the ticket's version; a takeover adds only
// the previous claim's id. The claims themselves are read with
// ticket.get or snapshot.get.
type ClaimOut struct {
	Claim     string `json:"claim" doc:"The claim's id" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Version   int64  `json:"version" doc:"The claim's version"`
	ExpiresAt int64  `json:"expires_at,omitempty" doc:"When its lease runs out; absent once it has ended"`
	EventSeq  int64  `json:"event_seq,omitempty"`
	Ticket    int64  `json:"ticket_version,omitempty" doc:"The ticket's version after the command: a claim that moves the ticket, or makes the claimer the assignee of a ticket with none, raises it"`
	Previous  string `json:"previous,omitempty" doc:"The id of the claim a takeover ended" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Z"`
	Unchanged bool   `json:"unchanged,omitempty" doc:"A re-claim by its holder: nothing recorded"`
	MovedTo   string `json:"moved_to,omitempty" doc:"The state the workspace's claim_moves took the ticket to on a claim, or release_moves_back on a release" example:"in-progress"`
	// Warnings are claim.take's, outside ClaimAckBudget as every reply's
	// warnings are (R382, R384).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: claimed_unmoved, on move_to, when an agent claims a ticket in a backlog or ready state without move_to, names the move_to into the active state its workflow moves it to from there, with the ticket's version"`
}

// The budgets of slice 3's small replies (R200): a claim command's
// acknowledgement and review.submit's (CM3-G4, CM3-G8), and one frame of
// event.stream, measured at 50 workspaces with the whole cursor map on
// its id: line (CM3-G7).
const (
	ClaimAckBudget    = 200
	StreamFrameBudget = 2560
)

// claim.renew

// ClaimRenewIn renews the session's claims on tickets, with optional
// progress. A plain renewal records nothing.
type ClaimRenewIn struct {
	Body ClaimRenewBody
}

// ClaimRenewBody names the tickets and the progress.
type ClaimRenewBody struct {
	IdempotencyKey string           `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Tickets        []string         `json:"tickets" lint:"identifier" minItems:"1" maxItems:"20" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket keys" example:"[\"PA-7\"]"`
	Progress       *ClaimProgressIn `json:"progress,omitempty"`
}

// ClaimProgressIn is a renewal's progress: a note, the work pointer and a
// quiet time.
type ClaimProgressIn struct {
	Note       string       `json:"note,omitempty" lint:"text" maxLength:"200" doc:"At most 200 characters" example:"F3 fix written; CI started"`
	Work       *WorkPointer `json:"work,omitempty" doc:"Where the work is; at most 200 bytes in all"`
	QuietUntil int64        `json:"quiet_until,omitempty" doc:"No progress is due before this time; at most 8 hours ahead"`
}

// ClaimRenewOut lists the renewed keys with their one expiry, and at most 4
// failures, then a count.
type ClaimRenewOut struct {
	Renewed     []string       `json:"renewed"`
	ExpiresAt   int64          `json:"expires_at,omitempty"`
	Failed      []ClaimFailure `json:"failed,omitempty"`
	FailedCount int            `json:"failed_count,omitempty"`
}

// ClaimFailure is one ticket a renewal could not renew.
type ClaimFailure struct {
	Key  string `json:"key"`
	Code string `json:"code" enum:"not_holder,claim_lost,claim_expired,idle"`
}

// claim.release

// ClaimReleaseIn releases the caller's claim on a ticket.
type ClaimReleaseIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ClaimReleaseBody
}

// ClaimReleaseBody may park the ticket on its open wait.
type ClaimReleaseBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Park           bool   `json:"park,omitempty" doc:"Park the ticket: it needs an open wait, and is ready again when its last wait closes"`
}

// claim.takeover and claim.break

// ClaimTakeoverIn takes over another session's claim.
type ClaimTakeoverIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ClaimTakeoverBody
}

// ClaimTakeoverBody names the claim read, why, and how.
type ClaimTakeoverBody struct {
	IdempotencyKey       string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedClaimID      string `json:"expected_claim_id" lint:"identifier" pattern:"^c_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The claim read" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	ExpectedClaimVersion int64  `json:"expected_claim_version" minimum:"1"`
	Reason               string `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters"`
	Force                bool   `json:"force,omitempty" doc:"Take it while its holder still renews"`
	Resume               bool   `json:"resume,omitempty" doc:"The same actor's next session resumes its own claim"`
	TTLS                 int    `json:"ttl_s,omitempty" minimum:"60" maximum:"7200" doc:"The new claim's lease in seconds; the workspace's lease when absent"`
}

// ClaimBreakIn ends another session's claim without taking it.
type ClaimBreakIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ClaimBreakBody
}

// ClaimBreakBody names the claim read and why, and may add a wait in the
// same command (the Break dialog's optional wait).
type ClaimBreakBody struct {
	IdempotencyKey       string       `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedClaimID      string       `json:"expected_claim_id" lint:"identifier" pattern:"^c_[0-9A-HJKMNP-TV-Z]{26}$" example:"c_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	ExpectedClaimVersion int64        `json:"expected_claim_version" minimum:"1"`
	Reason               string       `json:"reason" lint:"text" minLength:"1" maxLength:"200"`
	Wait                 *WaitAddBody `json:"wait,omitempty" doc:"A wait added in the same command"`
}

// ClaimReapIn is the reaper's command, one per dead claim it found (R48),
// which re-judges the claim under the lock. It has no route.
type ClaimReapIn struct {
	Key   string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Claim string `json:"claim" lint:"identifier" pattern:"^c_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The claim found dead, or one that lapsed on a ticket whose quiet hours are over"`
}

// ClaimReapOut says how the claim ended: expired or revoked, or nothing
// when it was renewed or another command ended it first; and the ready
// state its ticket went back to, with it or once its quiet hours were over.
type ClaimReapOut struct {
	Ended   string `json:"ended,omitempty" enum:"expired,revoked"`
	MovedTo string `json:"moved_to,omitempty"`
}

// review.submit

// ReviewSubmitIn records a review of a ticket.
type ReviewSubmitIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body ReviewSubmitBody
}

// ReviewSubmitBody is the verdict, its body and up to 20 numbered findings.
type ReviewSubmitBody struct {
	IdempotencyKey string          `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$"`
	Verdict        string          `json:"verdict" lint:"identifier" enum:"READY,NOT-READY"`
	Body           string          `json:"body,omitempty" lint:"text" maxLength:"16384"`
	Findings       []ReviewFinding `json:"findings,omitempty" maxItems:"20"`
}

// ReviewFinding is one numbered finding.
type ReviewFinding struct {
	Text     string `json:"text" lint:"text" minLength:"1" maxLength:"2000"`
	Severity string `json:"severity,omitempty" lint:"identifier" enum:"blocker,major,minor"`
}

// ReviewSubmitOut names the review entry and counts its findings, within
// ClaimAckBudget (R200, CM3-G8); the findings' ids are read with the entry.
type ReviewSubmitOut struct {
	Entry         string `json:"entry" doc:"The review entry's id"`
	FindingsCount int    `json:"findings_count,omitempty" doc:"How many findings it recorded"`
	EventSeq      int64  `json:"event_seq"`
	Approves      string `json:"approves,omitempty" lint:"text" maxLength:"40" doc:"Where Approve by review is on and the ticket waits on an approval: now when this review approved it, else no: and why (out_of_scope, stale, not_independent, reviewer_role, not_ready, blocker_open or waits_open). Absent while the setting is off"`
	// Warnings never refuse: the review and its findings are kept.
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: unknown_mention, on body or on a finding's findings[N].text, names the @handles that text writes that name no member of the workspace, which stay text"`
}

// event.stream

// EventStreamIn is event.list's read as a stream (ruling 15).
type EventStreamIn struct {
	EventListIn
	LastEventID string `header:"Last-Event-ID" lint:"identifier" maxLength:"1950" pattern:"^[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?(,[A-Z][A-Z0-9]{1,9}:[0-9]{1,18}(-[0-9a-f]{8})?){0,49}$" doc:"The cursor map to resume after"`
}

// view.list, view.save, view.delete

// ViewListIn lists a workspace's saved views the caller may use.
type ViewListIn struct {
	WS string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// View is one saved view.
type View struct {
	ID      string         `json:"id" example:"v_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Owner   string         `json:"owner"`
	Name    string         `json:"name"`
	Filter  map[string]any `json:"filter" doc:"The filters, changed_since, the lanes and the sort"`
	Shared  bool           `json:"shared,omitempty"`
	Version int64          `json:"version"`
}

// ViewListOut is the caller's views, then those shared.
type ViewListOut struct {
	Views []View `json:"views"`
}

// ViewSaveIn saves a view, new without an id.
type ViewSaveIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body ViewSaveBody
}

// ViewSaveBody is the view and, for a change, its id and version.
type ViewSaveBody struct {
	IdempotencyKey  string         `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ID              string         `json:"id,omitempty" lint:"identifier" pattern:"^v_[0-9A-HJKMNP-TV-Z]{26}$" example:"v_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	ExpectedVersion *int64         `json:"expected_version,omitempty" minimum:"1"`
	Name            string         `json:"name" lint:"text" minLength:"1" maxLength:"80"`
	Filter          map[string]any `json:"filter" lint:"json" doc:"At most 1 KB"`
	Shared          bool           `json:"shared,omitempty" doc:"Shared with the workspace; admins only"`
}

// ViewDeleteIn deletes a view.
type ViewDeleteIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	ID   string `path:"id" lint:"identifier" pattern:"^v_[0-9A-HJKMNP-TV-Z]{26}$" example:"v_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body ViewDeleteBody
}

// ViewDeleteBody names the version read.
type ViewDeleteBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version" nullable:"false" minimum:"1"`
}

// ViewDeleteOut confirms the delete.
type ViewDeleteOut struct {
	Deleted string `json:"deleted"`
}

// notification.list

// NotificationListIn reads the person's notifications.
type NotificationListIn struct{}

// Notification is one row of C5's immediate set.
type Notification struct {
	ID     string `json:"id"`
	Kind   string `json:"kind" enum:"claim_taken_over,claim_broken,sign_in_failed,answer_overridden,escalated,item_due,arc_paused,arc_sent_back,agent_not_listening,pickup_passed,pickup_told,coordinator_acted"`
	Text   string `json:"text"`
	Ticket string `json:"ticket,omitempty"`
	At     int64  `json:"at"`
	New    bool   `json:"new,omitempty"`
	// Seq is an event row's sequence number in its workspace, which
	// opening the row marks read to; a due request and a sign-in row have
	// none.
	Seq int64 `json:"seq,omitempty" doc:"An event row's sequence number in its workspace: opening it marks read to here; none on a due request or a sign-in row"`
	// Actor is who did it, by handle, when someone did.
	Actor string `json:"actor,omitempty" doc:"Who did it, by handle: who took over, broke or overrode" example:"ops"`
	// Forced says a claim ended by force: a takeover while its holder still
	// renewed (R233).
	Forced bool `json:"forced,omitempty" doc:"On claim_taken_over: the takeover was forced, while the holder still renewed"`
	// Coordinator is the coordinator chip: a coordinator did it for people
	// (design section 3).
	Coordinator bool `json:"coordinator,omitempty" doc:"A coordinator did it for people, an act kept for them that its workspace lets it do: show the coordinator chip"`
}

// NotificationListOut is the list, newest first, with how many are new.
type NotificationListOut struct {
	Notifications []Notification `json:"notifications"`
	New           int            `json:"new"`
	// AsOf is, by workspace key, the newest sequence number of the rows
	// listed, events and due requests: Mark all read marks each workspace
	// to here, never to its head, so a row that came after the list stays
	// new.
	AsOf map[string]int64 `json:"as_of,omitempty" doc:"By workspace key, the newest sequence number of the rows listed: Mark all read marks each workspace to here, never to its head"`
}

// security_event.list

// SecurityEventListIn pages the security-event stream.
type SecurityEventListIn struct {
	After int64 `query:"after" minimum:"0" doc:"The previous page's next_after"`
	Limit int   `query:"limit" minimum:"1" maximum:"200" default:"50"`
}

// SecurityEvent is one bucket of the stream: a code's refusals in a
// minute, by one credential or handle, from one address.
type SecurityEvent struct {
	Minute     int64  `json:"minute"`
	Code       string `json:"code"`
	Rule       string `json:"rule,omitempty"`
	Address    string `json:"address,omitempty"`
	Credential string `json:"credential,omitempty"`
	Actor      string `json:"actor,omitempty"`
	// Operation and Object say what was refused and on what, so a row
	// reads "Tried to move PB-7".
	Operation string `json:"operation,omitempty" doc:"The operation refused" example:"ticket.transition"`
	Object    string `json:"object,omitempty" doc:"What it was refused on: a ticket's or decision's key, or a workspace's" example:"PB-7"`
	Count     int    `json:"count"`
}

// SecurityEventListOut is one page.
type SecurityEventListOut struct {
	Events    []SecurityEvent `json:"events"`
	NextAfter int64           `json:"next_after,omitempty"`
}

// me.signins

// MeSigninsIn pages the caller's own sign-in activity.
type MeSigninsIn struct {
	After int64 `query:"after" minimum:"0" doc:"The previous page's next_after"`
}

// SignIn is one row of an account's sign-in activity: a sign-in, or the
// sign-ins refused from one address in one minute, with how many.
type SignIn struct {
	At      int64  `json:"at" doc:"The row's last time, in UTC milliseconds"`
	Minute  int64  `json:"minute"`
	Address string `json:"address,omitempty"`
	Client  string `json:"client" doc:"web: every sign-in with a password, a setup, invitation or reset link is the web's"`
	Result  string `json:"result" enum:"signed_in,failed,throttled" doc:"failed: the handle or password was wrong; throttled: refused by the sign-in back-off before the password was checked"`
	Count   int    `json:"count"`
	New     bool   `json:"new,omitempty" doc:"A refused sign-in from an address the account had not signed in from in the 90 days before it"`
}

// MeSigninsOut is one page, newest first: 50 rows of the last 90 days.
type MeSigninsOut struct {
	Signins   []SignIn `json:"signins"`
	NextAfter int64    `json:"next_after,omitempty"`
}

// item.cues

// ItemCuesIn reads a ticket's item cues (F6).
type ItemCuesIn struct {
	Key string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
}

// ItemCue is one line design 14's extractor found, and where: its line in
// the source's text and, when an open item of the ticket says the same,
// that item.
type ItemCue struct {
	Text   string `json:"text"`
	Source string `json:"source" enum:"summary,handoff,note"`
	Ref    string `json:"ref,omitempty"`
	Line   int    `json:"line" minimum:"1" doc:"The cue's 1-based line in its source: the summary's notes, the note's body, or the hand-off's body with its next steps after it, one a line" example:"2"`
	Item   string `json:"item,omitempty" doc:"The open item of the ticket that says the same, when one does" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// ItemCuesOut lists the cues.
type ItemCuesOut struct {
	Cues []ItemCue `json:"cues"`
}
