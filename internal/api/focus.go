package api

import "baton/internal/problem"

// The arcs step's operations and members (arcs plan, section 2): the
// focus, read, changed and validated; an approval's place; an arc's
// rollup and a child's arc block. Each operation is declared at the
// contract and answers 500 internal until its handler is built; each
// parameter it adds to an existing operation is refused until built
// (R173); each member it adds is absent until built, which is exact while
// no arc can be filed.

// FocusRelease is the release the focus is for: its name and date.
type FocusRelease struct {
	Name string `json:"name" lint:"text" minLength:"1" maxLength:"40" doc:"The release's name; at most 40 characters" example:"Release 1.4"`
	Date string `json:"date,omitempty" lint:"identifier" format:"date" pattern:"^[0-9]{4}-[0-9]{2}-[0-9]{2}$" doc:"The release's date" example:"2026-12-01"`
}

// FocusPlace is an arc's place in Now or Next. In Now it carries its at
// least, set on the arc only and 1 when it enters Now (BAT-D38), and its
// at most; in Next both are unset.
type FocusPlace struct {
	Arc     string `json:"arc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The arc's key" example:"PA-20"`
	AtLeast int    `json:"at_least,omitempty" minimum:"0" maximum:"20" doc:"In Now: the agents kept for it before rank decides the rest"`
	AtMost  int    `json:"at_most,omitempty" minimum:"0" maximum:"20" doc:"In Now: the most agents it takes; no cap when 0"`
}

// FocusPause is a paused arc and the smaller arcs inside it that keep
// running, each where its parent was in Now until the parent is back
// (BAT-D24, BAT-D35).
type FocusPause struct {
	Arc    string   `json:"arc" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The paused arc's key" example:"PA-30"`
	Except []string `json:"except,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Smaller arcs inside it that keep running; each counts among the focus's 50 arcs (focus_invalid, too_many_arcs)" example:"[\"PA-38\"]"`
}

// focus.get

// FocusGetIn reads a workspace's focus.
type FocusGetIn struct {
	WS string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// FocusGetOut is the focus as stored, with what is read beside it: the
// workspace's capacity (slice 3's limits.workspace, read-only here; R186)
// and each arc's agents. No focus set reads as version 0, everything
// loose work in Now. A page is at most 8 KB; the read counts are cut
// first, and a cut page says truncated.
type FocusGetOut struct {
	Workspace       string              `json:"workspace" example:"PA"`
	Version         int64               `json:"version" doc:"The focus's version; 0 while none is set"`
	Release         *FocusRelease       `json:"release,omitempty"`
	Capacity        int                 `json:"capacity" doc:"The workspace's capacity, its limits.workspace in config: the most claims held at once; 0 for none. Changed in config, never here"`
	NowMax          int                 `json:"now_max" doc:"How many arcs Now holds"`
	Now             []FocusNowRow       `json:"now" doc:"The arcs in Now, by rank"`
	LooseAt         int                 `json:"loose_at" doc:"The loose-work row's place among Now's rows, from 0"`
	Next            []FocusPlace        `json:"next" doc:"The arcs in Next, in order"`
	Paused          []FocusPausedRow    `json:"paused" doc:"The paused arcs"`
	PlacesFree      int                 `json:"places_free,omitempty" doc:"Capacity not taken by agents' claims now; a person's claim is shown, not counted"`
	MinimumsWaiting int                 `json:"minimums_waiting,omitempty" doc:"Places kept for arcs' at least that no claim holds yet"`
	ChangedAt       int64               `json:"changed_at,omitempty" doc:"When the focus last changed, in UTC milliseconds: the focus row's updated_at; absent while none is set"`
	ChangedBy       string              `json:"changed_by,omitempty" doc:"Who last changed it: the focus row's updated_by; absent while none is set" example:"lead"`
	History         []FocusVersion      `json:"history,omitempty" doc:"The focus's last three versions, newest first, from their focus.changed events; absent while none is set"`
	Truncated       bool                `json:"truncated,omitempty" doc:"Cut to fit 8 KB: the warnings from the last, then the history from the oldest"`
	Warnings        []problem.Violation `json:"warnings,omitempty" doc:"What other writes caused and nothing refuses: Now's minimums over a capacity an admin lowered (minimums_over_capacity), and per paused arc the exceptions a parent move took out of it, counted with the first five by key (exception_not_inside, field paused[i].except)"`
	WarningsMore    int                 `json:"warnings_more,omitempty" doc:"Warnings left out to fit"`
}

// FocusVersion is one of the focus's versions in focus.get's history
// (R257, arcs B2-G3).
type FocusVersion struct {
	Version  int64  `json:"version"`
	At       int64  `json:"at" doc:"When it was written, in UTC milliseconds"`
	By       string `json:"by" doc:"Who wrote it, by handle: the approver, when a proposal's approval wrote it" example:"lead"`
	Change   string `json:"change,omitempty" doc:"What it changed, in sentences of at most 120 bytes as the Arcs page's Focus versions read, cut with an ellipsis; absent when its event is redacted" example:"Release 1.4, due Fri 30 Oct. PA-10 to Now 1, PA-20 to Now 2. PA-30 paused, with Hold."`
	Proposal string `json:"proposal,omitempty" doc:"The focus proposal whose approval wrote it, by key; absent for a change made directly" example:"PA-P7"`
	Proposer string `json:"proposer,omitempty" doc:"Who proposed it, by handle; present with proposal" example:"coordinator"`
}

// FocusNowRow is an arc in Now with its agents.
type FocusNowRow struct {
	Arc     string `json:"arc" example:"PA-20"`
	AtLeast int    `json:"at_least" doc:"The agents kept for it before rank decides the rest"`
	AtMost  int    `json:"at_most,omitempty" doc:"The most agents it takes; no cap when absent"`
	Agents  int    `json:"agents,omitempty" doc:"Agents holding claims under it now"`
}

// FocusPausedRow is a paused arc, its exceptions, the rank in Now they
// run at, and who is finishing a step under it.
type FocusPausedRow struct {
	Arc       string   `json:"arc" example:"PA-30"`
	Except    []string `json:"except,omitempty" example:"[\"PA-38\"]"`
	At        int      `json:"at,omitempty" doc:"Its rank in Now when it was paused: its exceptions run there, before the arc now at that rank; absent when they run after Now's arcs" example:"2"`
	Finishing int      `json:"finishing,omitempty" doc:"Holders finishing their step under it, then handing off"`
	// Since when it is paused: the focus version that paused it, after
	// which every version kept it paused (R279's G23).
	PausedAt      int64  `json:"paused_at,omitempty" doc:"When the focus version that paused it was written, in UTC milliseconds; absent, with paused_version and paused_by, when that version is redacted or more than 1,000 versions back"`
	PausedVersion int64  `json:"paused_version,omitempty" doc:"The focus version that paused it, after which every version kept it paused"`
	PausedBy      string `json:"paused_by,omitempty" doc:"Who wrote that version, by handle: the approver, when a proposal's approval wrote it" example:"lead"`
}

// focus.change

// FocusChangeIn replaces a workspace's focus, whole.
type FocusChangeIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body FocusChangeBody
}

// ProposalKey and ProposalBody make focus.change proposable
// (registry.ProposalInput): an agent at the arcs permission's propose
// only level proposes a focus, for a person at edit or an agent at edit
// and approve to approve (arcs plan, section 2; R218). The body keeps
// expected_version, so a proposal is stale once the focus moves.
func (in *FocusChangeIn) ProposalKey() string { return in.Body.Proposal }

func (in *FocusChangeIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

// FocusChangeBody is the whole focus. At most 50 arcs are named in all,
// each paused arc's exceptions counted among them (422 focus_invalid,
// too_many_arcs), and a no-op records nothing.
type FocusChangeBody struct {
	IdempotencyKey  string        `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal        string        `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	ExpectedVersion *int64        `json:"expected_version,omitempty" minimum:"0" doc:"The focus's version as last read, 0 while none is set; required (428 without it)"`
	Release         *FocusRelease `json:"release,omitempty"`
	NowMax          int           `json:"now_max,omitempty" minimum:"0" maximum:"20" doc:"How many arcs Now holds; 3 when absent"`
	Now             []FocusPlace  `json:"now,omitempty" maxItems:"50" doc:"The arcs in Now, by rank"`
	LooseAt         int           `json:"loose_at,omitempty" minimum:"0" maximum:"50" doc:"The loose-work row's place among Now's rows, from 0"`
	Next            []FocusPlace  `json:"next,omitempty" maxItems:"50" doc:"The arcs in Next, in order"`
	Paused          []FocusPause  `json:"paused,omitempty" maxItems:"50" doc:"The paused arcs, each with its exceptions"`
}

// FocusChangeOut acknowledges the change.
type FocusChangeOut struct {
	Version   int64               `json:"version"`
	EventSeq  int64               `json:"event_seq,omitempty" doc:"Absent for a no-op"`
	Unchanged bool                `json:"unchanged,omitempty" doc:"The focus was already this: nothing recorded"`
	Warnings  []problem.Violation `json:"warnings,omitempty" doc:"What is allowed but worth a look: a closed arc still listed (arc_closed), an arc in Now with no ready work (arc_no_ready_work), capacity below the agents' claims held now (capacity_below_held), and what other writes caused that the change keeps (minimums_over_capacity; exception_not_inside, one per paused arc at field paused[i].except)"`
}

// arc_type.upgrade

// ArcTypeUpgradeIn is the first start's command in one workspace that
// migration 11102 marked: its tickets have the type arc and its config no
// arc_type (ruling 9; R260). SystemOnly, never routed.
type ArcTypeUpgradeIn struct {
	WS string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"AT"`
}

// ArcTypeUpgradeOut is the arc type the workspace's config got.
type ArcTypeUpgradeOut struct {
	ArcType       string `json:"arc_type,omitempty" doc:"The arc type set: the first of arc-2, arc-3 and so on that names none of the types; absent when the workspace had no mark or already an arc type" example:"arc-3"`
	ConfigVersion int64  `json:"config_version,omitempty" doc:"The config's version after it; absent when nothing changed"`
	EventSeq      int64  `json:"event_seq,omitempty" doc:"The config.changed event's seq; absent when nothing changed"`
}

// focus.validate

// FocusValidateIn checks a focus as focus.change would, without storing
// it.
type FocusValidateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body FocusChangeBody
}

// FocusValidateOut is the dry run: every problem, the changes keyed by
// arc, the effects and the warnings.
type FocusValidateOut struct {
	Version      int64               `json:"version" doc:"The stored focus's version: send it as expected_version to focus.change"`
	Valid        bool                `json:"valid" doc:"focus.change would accept the focus"`
	Violations   []problem.Violation `json:"violations" doc:"Every problem, as a focus_invalid refusal lists them"`
	Changes      []string            `json:"changes" doc:"The changes by arc key: at most 20, then changes_count" example:"[\"PA-30: now #2 to paused\"]"`
	ChangesCount int                 `json:"changes_count,omitempty" doc:"Changes past the first 20"`
	Effects      FocusEffects        `json:"effects"`
	Warnings     []problem.Violation `json:"warnings,omitempty"`
}

// FocusEffects are what the change would do, as counts. The ready lists'
// counts are given for a valid change, 0 included, and omitted for one
// with problems (R218); each counts work any agent may list, once, not
// per agent (R236).
type FocusEffects struct {
	HoldersTold     int  `json:"holders_told" doc:"Holders who would be told to finish their step and hand off: one per agent's session or person under each arc paused, not one per claim"`
	LeavingReady    *int `json:"leaving_ready,omitempty" doc:"Unheld tickets agents may list now and may not after the change, each counted once; omitted when the change has problems"`
	JoiningReady    *int `json:"joining_ready,omitempty" doc:"Unheld tickets agents may not list now and may after the change, each counted once; omitted when the change has problems"`
	MinimumsWaiting int  `json:"minimums_waiting" doc:"Places kept for arcs' at least that no claim would hold"`
	PlacesUsed      int  `json:"places_used" doc:"Capacity the arcs' at least would keep"`
}

// ArcRollup is an arc's children in brief (BAT-D16; CMA-G2): counts by
// state category, the blocked ones and who owes them, those added after
// the plan, made from a dropped step or made before its approval,
// whether it is going uphill, downhill or quiet, and when it or a child
// last changed (R410). At most 800 bytes, on
// the snapshot's cut side.
type ArcRollup struct {
	States             map[string]int    `json:"states" doc:"Its children's counts by state category"`
	Offered            int               `json:"offered,omitempty" doc:"Its children agents are offered: in a ready or active state, of no arc type, with no open wait and no active claim, as an agent's claim under an arc judges ready work; its direct children only, as states counts"`
	Blocked            []ArcBlockedChild `json:"blocked,omitempty" doc:"Blocked children, each with the decision it waits on or who owes its wait: at most 5, then blocked_count. In the order of the wait each shows: a decision that asks the caller by name or role; then another wait the caller owes that does, oldest first; then a decision any person may answer, for a person who may; then another wait any person may end; then a decision that waits on someone else; then the rest; by number at a tie"`
	BlockedCount       int               `json:"blocked_count,omitempty" doc:"Blocked children past the 5 listed"`
	AddedAfterPlan     int               `json:"added_after_plan,omitempty" doc:"Children created after the plan's first approval and made from none of its items"`
	OnDroppedStep      int               `json:"on_dropped_step,omitempty" doc:"Children made from a step the plan has since dropped (fields.from_item), whenever made; item.list with state=dropped names them on their steps (made_tickets), and each moves onto an open step with ticket.update"`
	MadeBeforeApproval int               `json:"made_before_approval,omitempty" doc:"Children created before the plan's first approval, flagged"`
	Hill               string            `json:"hill,omitempty" enum:"uphill,downhill" doc:"uphill while a child has an open question, a pending decision or a wait on a person; downhill once only building is left"`
	Quiet              bool              `json:"quiet,omitempty" doc:"Nothing changed on the arc or its children for 24 hours"`
	LastAt             int64             `json:"last_at,omitempty" doc:"When the newest event on the arc or a direct child was recorded, in UTC milliseconds: a move, an entry, a wait, a claim's event or an unblocking, as quiet reads them"`
}

// ArcBlockedChild is one blocked child and one of its waits, the caller's
// before anyone else's: a decision that asks them by name or role; else the
// oldest other wait they owe that does; else what any person may do, a
// decision first; else the open decision it waits on; else its oldest open
// wait. Of several decisions, an overdue one first, then the
// most urgent, then the oldest, and one answered that waits to be ratified
// last.
type ArcBlockedChild struct {
	Key      string `json:"key" example:"PA-41"`
	OwedBy   string `json:"owed_by" doc:"Who owes the wait it shows, cut to 40 characters: the oldest the caller owes, by needs.get's rules, even when someone else's decision, or one any person may answer, holds the ticket too, else, with no decision, the oldest; a handle, role:<label>, any_human or arcs_approvers (whom the question asks, for a question wait; who approves, for an approval wait: for an effort's plan or outcome the person who asked for the plan, or arcs_approvers when it waits on everyone who may approve it); the ticket's key when it waits on a ticket, which holds no person; empty when it waits on a decision" example:"role:reviewer"`
	Decision string `json:"decision,omitempty" doc:"The decision it waits on, by key, when that is the wait it shows: of several, one that is the caller's to answer first, by needs.get's rule for Decide (asked of them, of a role they hold, for an agent the role it acts in, or delegated to them; then, for a person, of any person); then an overdue one, then the most urgent, then the oldest; one answered that waits to be ratified comes last, unless the caller ratifies it, which counts as a wait they owe" example:"PA-D3"`
}

// SnapshotArc is a child's arc block in ticket.get and snapshot.get (arcs
// plan, sections 2 and 5; CMA-G1): the nearest arc's key and goal line,
// its no-gos, this ticket's done_when from the plan item it was made
// from, and the focus place of the work under the arc, each text cut to
// 120 bytes. At most 460 bytes: the goal, then the no-gos from the last
// line back, cut further to hold it, since the goal reads whole on the arc
// itself; the done-when and the place are never cut to hold it (R245). A
// cut text ends in "…". On the cut side, cut whole; the agent then reads
// the arc's own snapshot.
type SnapshotArc struct {
	Key      string `json:"key" example:"PA-20"`
	Goal     string `json:"goal,omitempty" doc:"The arc's goal, its first line, cut to 120 bytes, and cut first to hold the block within 460; a cut text ends in …" example:"Checkout totals are right for every discount"`
	NoGos    string `json:"no_gos,omitempty" doc:"The arc's no-gos, one line each, cut to 120 bytes, and from the last line back after the goal to hold the block"`
	DoneWhen string `json:"done_when,omitempty" doc:"The done-when of the plan item this ticket was made from, cut to 120 bytes; left out when it was made from none"`
	Place    string `json:"place,omitempty" doc:"The place of the work under the arc: the first arc the focus lists at or above it, at its place; Later, the arc's key, when it lists none; left out before any focus is set" example:"Now #1, PA-20"`
}
