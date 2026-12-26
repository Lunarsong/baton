package api

import "baton/internal/problem"

// The find step's types (find-step plan, sections 2 to 6): a ticket's
// signals, ticket.similar's query and rows, similar.dismiss, similar.stats,
// ticket.mark_duplicate, and the related_open rows hand-offs, links and
// moves list.

// Signals are a ticket's structural evidence: repository-relative paths, an
// error's signature and fingerprint, test names and commits. They need no
// claim (R413.5).
type Signals struct {
	Paths   []string     `json:"paths,omitempty" lint:"text" maxItems:"20" uniqueItems:"true" minLength:"1" maxLength:"200" doc:"Repository-relative paths, at most 20 of 200 characters" example:"[\"checkout/totals.go\"]"`
	Error   *SignalError `json:"error,omitempty" doc:"An error's signature and fingerprint, computed on the client: baton similar --error-file F, or --error-file on baton call, so a raw trace never leaves the client"`
	Tests   []string     `json:"tests,omitempty" lint:"text" maxItems:"10" uniqueItems:"true" minLength:"1" maxLength:"200" doc:"Top-level test names, at most 10 of 200 characters" example:"[\"TestCheckoutTotals\"]"`
	Commits []string     `json:"commits,omitempty" lint:"identifier" maxItems:"10" uniqueItems:"true" pattern:"^[0-9a-f]{7,40}$" doc:"Commits, 7 to 40 lower-case hex characters, at most 10" example:"[\"4e1f0a2\"]"`
}

// SignalError is an error's signature and its fingerprint.
type SignalError struct {
	Signature   string `json:"signature,omitempty" lint:"text" maxLength:"500" doc:"The error type and message with numbers, ids, quoted strings, URLs and paths replaced, and the top 3 in-app frames by function and file base name; one holding a local path is refused" example:"AssertionError: total <n> != <n> | applyGiftCard totals.go"`
	Fingerprint string `json:"fingerprint,omitempty" lint:"identifier" pattern:"^[0-9a-f]{16}$" doc:"16 hex characters of the signature's SHA-256" example:"9f2c41d0a7b3e811"`
}

// SignalCounts are how many paths, tests and commits a ticket's signals
// hold: ticket.get's view=current lists at most 3 of the paths.
type SignalCounts struct {
	Paths   int `json:"paths" doc:"The paths its signals hold"`
	Tests   int `json:"tests" doc:"The tests its signals hold"`
	Commits int `json:"commits" doc:"The commits its signals hold"`
}

// NotDuplicateOf names tickets the new one is distinct from, with why.
type NotDuplicateOf struct {
	Keys    []string `json:"keys" lint:"identifier" minItems:"1" maxItems:"10" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The tickets it is distinct from" example:"[\"PA-42\"]"`
	Because string   `json:"because,omitempty" lint:"text" maxLength:"200" doc:"Why it differs; required when a named key is a strong candidate. The named tickets' assignees see it" example:"Same test, but the gift card is applied before the discount here."`
}

// The values of SimilarRow.Kind.
const (
	SimilarKindTicket = "ticket"
	SimilarKindArc    = "arc"
	SimilarKindDesign = "design"
)

// SimilarQuery is what ticket.similar ranks against: text, signals, or an
// existing ticket. Its body is never stored or logged.
type SimilarQuery struct {
	Text    string   `json:"text,omitempty" lint:"text" maxLength:"4096" doc:"Free text, such as a draft title and description; at most 4 KB"`
	Paths   []string `json:"paths,omitempty" lint:"text" maxItems:"20" minLength:"1" maxLength:"200" doc:"Repository-relative paths"`
	Error   string   `json:"error,omitempty" lint:"text" maxLength:"500" doc:"An error signature or its fingerprint, from baton similar --error-file"`
	Tests   []string `json:"tests,omitempty" lint:"text" maxItems:"10" minLength:"1" maxLength:"200" doc:"Top-level test names"`
	Commits []string `json:"commits,omitempty" lint:"identifier" maxItems:"10" pattern:"^[0-9a-f]{7,40}$" doc:"Commits, 7 to 40 hex characters"`
	Labels  []string `json:"labels,omitempty" lint:"text" maxItems:"20" minLength:"1" maxLength:"40" doc:"Labels the config declares"`
	For     string   `json:"for,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Rank against this ticket's own title, summary and signals" example:"PA-7"`
	State   string   `json:"state,omitempty" lint:"identifier" enum:"open,all" doc:"open (when absent) or all" example:"open"`
	Limit   int      `json:"limit,omitempty" minimum:"1" maximum:"20" doc:"Rows to return: 10 when absent, at most 20" example:"10"`
}

// TicketSimilarIn is ticket.similar's request.
type TicketSimilarIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body SimilarQuery
}

// SimilarRow is one ranked ticket.
type SimilarRow struct {
	Key      string   `json:"key" example:"PA-42"`
	Title    string   `json:"title" doc:"Cut to fit the row's budget" example:"Checkout flow: wrong total when a discount code and a gift card are combined"`
	State    string   `json:"state" example:"in-progress"`
	Type     string   `json:"type" example:"bug"`
	Kind     string   `json:"kind" enum:"ticket,arc,design" doc:"ticket, arc or design: arcs and design documents are shown, never the check's candidates nor merge targets" example:"ticket"`
	Score    int      `json:"score" minimum:"0" maximum:"100" doc:"0 to 100: strong at the workspace's strong threshold (70 by default), possible at its possible one (40)" example:"91"`
	Why      []string `json:"why,omitempty" maxItems:"3" doc:"Up to 3 reasons, such as same error fingerprint or path checkout/totals.go" example:"[\"same error fingerprint\"]"`
	ClosedAs string   `json:"closed_as,omitempty" doc:"For a ticket in a done or closed state: its state's category" example:"done"`
	Judged   string   `json:"judged,omitempty" doc:"How the pair was judged before, and by whom: distinct or dismissed" example:"distinct, impl-2"`
}

// TicketSimilarOut is ticket.similar's ranking.
type TicketSimilarOut struct {
	Rows    []SimilarRow `json:"rows" doc:"Ranked, most similar first, each within 360 bytes"`
	AsOfSeq int64        `json:"as_of_seq" doc:"The workspace's sequence the ranking is exact at"`
}

// similar.dismiss

// SimilarDismissIn stops suggesting a pair.
type SimilarDismissIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body SimilarDismissBody
}

// SimilarDismissBody names the other ticket of the pair.
type SimilarDismissBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the intent"`
	Other          string `json:"other" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket no longer to suggest with this one" example:"PA-12"`
	Reason         string `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Why they are not related; at most 200 characters"`
}

// SimilarDismissOut acknowledges the dismissal (at most 200 bytes).
type SimilarDismissOut struct {
	Ticket    TicketRef `json:"ticket"`
	Dismissed string    `json:"dismissed" doc:"The other ticket of the pair" example:"PA-12"`
	EventSeq  int64     `json:"event_seq"`
}

// similar.stats

// SimilarStatsIn reads the find step's counts; whoever reads them
// computes the rates (R418).
type SimilarStatsIn struct {
	WS    string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Since int64  `query:"since" minimum:"0" doc:"The window's start (UTC milliseconds); at most 26 weeks before now, which is also the default"`
}

// SimilarWeek is one week's counts for one kind of creator, from which
// every rate of the design's section 7 is computed.
type SimilarWeek struct {
	Week             int64  `json:"week" doc:"The week's start (UTC milliseconds)"`
	Creator          string `json:"creator" enum:"agent,person" doc:"agent or person: who filed"`
	Created          int    `json:"created" doc:"Tickets filed"`
	ReportsAdded     int    `json:"reports_added" doc:"Reports added to an existing ticket instead of filing"`
	Merged           int    `json:"merged" doc:"Tickets merged as duplicates"`
	MergedShown      int    `json:"merged_shown" doc:"Of those merged, the ones whose canonical ticket was shown at filing"`
	Refused          int    `json:"refused" doc:"possible_duplicate refusals"`
	RefusedAbandoned int    `json:"refused_abandoned" doc:"Refusals never followed by a resend under their idempotency key"`
	Warned           int    `json:"warned" doc:"possible_duplicate warnings"`
	Distinct         int    `json:"distinct" doc:"Creates passed by not_duplicate_of"`
	FalseBlocks      int    `json:"false_blocks" doc:"Of those, the ones whose named key was neither linked nor merged with them within 30 days"`
	RelatedShown     int    `json:"related_shown" doc:"related_open rows shown"`
	RelatedAnswered  int    `json:"related_answered" doc:"Of those, the ones linked or dismissed within 7 days"`
	RelatedMissed    int    `json:"related_missed" doc:"Open tickets later linked, or closed within 7 days sharing a structural signal, that related_open never listed"`
	MergeHoursMedian int    `json:"merge_hours_median" doc:"Median hours from a duplicate's creation to its merge"`
}

// SimilarStatsOut is the window's weeks (at most 8 KB).
type SimilarStatsOut struct {
	Since int64         `json:"since" doc:"The window's start (UTC milliseconds)"`
	Weeks []SimilarWeek `json:"weeks" doc:"Each week and creator kind with any count, oldest first; at most 26 weeks"`
	// WindowCut says the oldest weeks were left out to fit 8 KB (R432).
	WindowCut bool `json:"window_cut,omitempty" doc:"The oldest weeks were left out to fit the reply's 8 KB; since is the first week kept"`
}

// ticket.mark_duplicate

// TicketMarkDuplicateIn merges a ticket into another.
type TicketMarkDuplicateIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The duplicate" example:"PA-15"`
	Body TicketMarkDuplicateBody
}

// TicketMarkDuplicateBody names the canonical ticket.
type TicketMarkDuplicateBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The duplicate's version as last read; required (428 without it)" example:"3"`
	Of              string `json:"of" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The open ticket it duplicates, in the same workspace, neither it nor a descendant; never an arc or a design document" example:"PA-42"`
	Reason          string `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Why it is a duplicate; at most 200 characters"`
}

// TicketMarkDuplicateOut acknowledges the merge with counts (at most 240
// bytes, three-digit counts included): of is named by the key the caller
// sent, not a reference (R421).
type TicketMarkDuplicateOut struct {
	Ticket    TicketRef `json:"ticket" doc:"The duplicate, now in the duplicate state"`
	Of        string    `json:"of" doc:"The canonical ticket, by the key the caller sent" example:"PA-42"`
	Waits     int       `json:"waits,omitempty" doc:"Waits retargeted, moved or dropped"`
	Questions int       `json:"questions,omitempty" doc:"Open questions closed, listed in the note on the canonical ticket"`
	Items     int       `json:"items,omitempty" doc:"Open items moved"`
	Children  int       `json:"children,omitempty" doc:"Children re-parented"`
	EventSeq  int64     `json:"event_seq"`
	// Warnings never refuse: the merge is made (BAT-287).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: wait_loop, as ticket.transition's, when a wait the merge moved closes the loop"`
}

// related_open

// RelatedRow is one open ticket the work may also resolve.
type RelatedRow struct {
	Key   string `json:"key" example:"PA-12"`
	Title string `json:"title" doc:"At most 48 bytes" example:"Gift card total wrong on the receipt"`
	Why   string `json:"why" doc:"At most 32 bytes" example:"path checkout/totals.go"`
}

// RelatedOpen lists the open tickets a hand-off, a pull-request or commit
// link, or a move into review, done or closed may also resolve: at most 3
// rows, the rest counted, in 512 bytes.
type RelatedOpen struct {
	Rows []RelatedRow `json:"rows" doc:"At most 3, most related first"`
	More int          `json:"more,omitempty" doc:"Further related tickets not listed"`
	Call string       `json:"call,omitempty" doc:"The call that lists them all" example:"ticket.similar for: PA-7"`
}

// RelatedOpenRows is how many rows a reply's related_open lists.
const RelatedOpenRows = 3

// RelatedOpenOf is the reply member for ranked related rows: the first 3,
// the rest counted, with the call that lists them all; nil for none.
func RelatedOpenOf(key string, rows []RelatedRow) *RelatedOpen {
	if len(rows) == 0 {
		return nil
	}
	out := &RelatedOpen{Rows: rows}
	if len(rows) > RelatedOpenRows {
		out.Rows, out.More = rows[:RelatedOpenRows], len(rows)-RelatedOpenRows
		out.Call = "ticket.similar for: " + key
	}
	return out
}

// The sources of signal rows and related_open that core's commands pass
// the finder.
const (
	SignalFromEntry = "entry"
	SignalFromLink  = "link"
	SignalFromMove  = "move"
)

// SignalSource names what a command wrote that may carry signals or list
// related tickets: an entry (a hand-off's work, a finding's at), a link (a
// pull request or commit), or a move into review, done or closed, by id.
type SignalSource struct {
	Kind string
	ID   string
}
