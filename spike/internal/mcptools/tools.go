// Package mcptools declares the MCP tools appendix A2 exposes, grouped into
// the A11 profiles, so the spike can measure each profile's tools/list size.
//
// Each tool's input is a Go struct. Its JSON Schema is inferred the way the
// official MCP Go SDK infers it (github.com/google/jsonschema-go: properties
// from json tags, descriptions from jsonschema tags, omitempty fields
// optional, no additional properties), then the write limits of appendix C1,
// patterns and enums are applied from a "baton" tag, as the operation
// registry would apply its validation rules. Schemas leave out values only a
// web session may use (A11): the ratify, override and delegate answer kinds,
// and human-only fields such as priority after creation.
//
// The inputs follow the appendix's operations and examples (A2, A4 to A9,
// F1 to F22); where the appendix leaves a shape open, the spike chose a
// plausible one. The descriptions are what an agent would need, kept short.
package mcptools

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// ---- Shared shapes ----

type EvidenceRef struct {
	Entry      string `json:"entry,omitempty" jsonschema:"An entry id."`
	Attachment string `json:"attachment,omitempty" jsonschema:"An attachment id."`
	URL        string `json:"url,omitempty" baton:"max=2000"`
	URLKind    string `json:"url_kind,omitempty" baton:"enum=pull_request|commit|branch|build|ci_run|other"`
}

type Work struct {
	Branch string   `json:"branch,omitempty" baton:"max=200"`
	Head   string   `json:"head,omitempty" baton:"pattern=revision"`
	Paths  []string `json:"paths,omitempty" jsonschema:"Repository-relative paths." baton:"maxItems=10,itemMax=200"`
}

type Party struct {
	Principal string `json:"principal,omitempty" jsonschema:"A principal's handle." baton:"max=40"`
	Role      string `json:"role,omitempty" baton:"max=40"`
	AnyHuman  bool   `json:"any_human,omitempty"`
}

type SummaryEdit struct {
	ExpectedVersion  int64         `json:"expected_version" baton:"min=1"`
	Goal             string        `json:"goal,omitempty" baton:"max=300"`
	Status           string        `json:"status,omitempty" baton:"max=600"`
	StatusConfidence string        `json:"status_confidence,omitempty" jsonschema:"verified needs status_evidence." baton:"enum=verified|inferred|assumed"`
	StatusEvidence   []EvidenceRef `json:"status_evidence,omitempty" baton:"maxItems=3"`
	NextStep         string        `json:"next_step,omitempty" baton:"max=300"`
	Notes            string        `json:"notes,omitempty" baton:"max=2000"`
}

type Transition struct {
	ExpectedVersion int64          `json:"expected_version" jsonschema:"The ticket's version." baton:"min=1"`
	To              string         `json:"to" jsonschema:"The target workflow state." baton:"max=40"`
	Fields          map[string]any `json:"fields,omitempty" jsonschema:"Template fields the target state requires."`
}

type Handoff struct {
	StoppedAt string   `json:"stopped_at" baton:"max=400"`
	Next      []string `json:"next" baton:"minItems=1,maxItems=4,itemMax=150"`
	Work      Work     `json:"work"`
}

type Option struct {
	Key         string `json:"key" baton:"max=8"`
	Label       string `json:"label" baton:"max=80"`
	Explanation string `json:"explanation" baton:"max=300"`
	TradeOff    string `json:"trade_off" baton:"max=200"`
}

type Recommendation struct {
	Option string `json:"option" baton:"max=8"`
	Reason string `json:"reason" baton:"max=300"`
}

type DecisionDefault struct {
	Option     string `json:"option" baton:"max=8"`
	Deadline   string `json:"deadline" jsonschema:"RFC 3339 server time; at least the kind's min_deadline ahead." baton:"format=date-time"`
	OnDeadline string `json:"on_deadline" baton:"enum=apply_default|escalate|keep_waiting"`
}

type Page struct {
	Cursor string `json:"cursor,omitempty" baton:"max=200"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Rows per page; default 20." baton:"min=1,max=200"`
}

// ---- Reading (every profile) ----

type DigestGet struct {
	Since string `json:"since,omitempty" jsonschema:"Per-workspace sequence map such as PA:1088,PB:70; default: where this principal's last session stopped." baton:"max=400"`
}
type SearchQuery struct {
	Workspace string `json:"workspace" baton:"pattern=ws"`
	Q         string `json:"q" baton:"max=200"`
	Page
}
type LintCheck struct {
	Workspace string `json:"workspace" baton:"pattern=ws"`
	Text      string `json:"text" jsonschema:"Text to check; nothing is stored." baton:"max=65536"`
	FieldType string `json:"field_type,omitempty" baton:"enum=text|identifier|url|path"`
}
type TicketList struct {
	Workspace       string   `json:"workspace" baton:"pattern=ws"`
	State           string   `json:"state,omitempty" baton:"max=40"`
	Label           string   `json:"label,omitempty" baton:"max=40"`
	ClaimedBy       string   `json:"claimed_by,omitempty" jsonschema:"me, or a principal's handle." baton:"max=40"`
	ReadyFor        string   `json:"ready_for,omitempty" baton:"enum=me"`
	BlockedOn       string   `json:"blocked_on,omitempty" baton:"enum=human|agent|external"`
	ChangedSinceSeq int64    `json:"changed_since_seq,omitempty" baton:"min=0"`
	Fields          []string `json:"fields,omitempty" jsonschema:"Columns to return." baton:"maxItems=20,itemMax=40"`
	Page
}
type TicketGet struct {
	Ticket   string `json:"ticket" baton:"pattern=ticket"`
	View     string `json:"view,omitempty" jsonschema:"current returns the snapshot document." baton:"enum=current|full"`
	MaxChars int    `json:"max_chars,omitempty" baton:"min=100,max=65536"`
}
type SnapshotGet struct {
	Ticket string `json:"ticket" baton:"pattern=ticket"`
	Budget int    `json:"budget,omitempty" jsonschema:"Bytes; default 16384." baton:"min=12288,max=65536"`
}
type SummaryGet struct {
	Ticket string `json:"ticket" baton:"pattern=ticket"`
}
type EntryList struct {
	Ticket     string `json:"ticket" baton:"pattern=ticket"`
	Type       string `json:"type,omitempty" baton:"enum=note|status|question|answer|decision|evidence|finding|correction|handoff"`
	State      string `json:"state,omitempty" baton:"enum=current|open|answered|resolved|declined|withdrawn|superseded|all"`
	AuthorKind string `json:"author_kind,omitempty" baton:"enum=human|agent"`
	Confidence string `json:"confidence,omitempty" baton:"enum=verified|inferred|assumed"`
	Page
}
type OwedList struct {
	Dir       string `json:"dir" jsonschema:"by: owed by the party; to: owed to it." baton:"enum=by|to"`
	Party     string `json:"party" jsonschema:"me, principal:<handle> or role:<label>." baton:"max=60"`
	Workspace string `json:"workspace,omitempty" baton:"pattern=ws"`
	Page
}
type DecisionList struct {
	WaitingOn string `json:"waiting_on,omitempty" jsonschema:"me, principal:<handle> or role:<label>." baton:"max=60"`
	Q         string `json:"q,omitempty" baton:"max=200"`
	Urgency   string `json:"urgency,omitempty" baton:"enum=low|normal|high"`
	Workspace string `json:"workspace,omitempty" baton:"pattern=ws"`
	Kind      string `json:"kind,omitempty" baton:"max=40"`
	Page
}
type DecisionGet struct {
	Decision string `json:"decision" baton:"pattern=decision"`
}
type EventRead struct {
	After       string   `json:"after" jsonschema:"Cursor map such as PA:1131,PB:77." baton:"max=400"`
	Wait        int      `json:"wait,omitempty" jsonschema:"Seconds to long-poll." baton:"min=0,max=600"`
	Limit       int      `json:"limit,omitempty" baton:"min=1,max=500"`
	Until       string   `json:"until,omitempty" jsonschema:"match returns at the first matching event." baton:"enum=match"`
	Types       []string `json:"types,omitempty" jsonschema:"Event types or prefixes such as decision.*." baton:"maxItems=20,itemMax=40"`
	Ticket      string   `json:"ticket,omitempty" baton:"pattern=ticket"`
	AddressedTo string   `json:"addressed_to,omitempty" baton:"enum=me"`
	Full        bool     `json:"full,omitempty" jsonschema:"Return payloads, not compact events."`
}
type AttachmentGet struct {
	Attachment string `json:"attachment" baton:"pattern=id"`
	MaxChars   int    `json:"max_chars,omitempty" jsonschema:"Return text content, cut to this length." baton:"min=1,max=65536"`
}
type TemplateList struct {
	Workspace string `json:"workspace" baton:"pattern=ws"`
	Target    string `json:"target,omitempty" baton:"max=40"`
}

// ---- Asking and recording (every profile) ----

type EntryAppend struct {
	Ticket         string         `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string         `json:"idempotency_key" baton:"pattern=key"`
	Type           string         `json:"type" jsonschema:"decision is reserved; hand-offs use handoff_write." baton:"enum=note|status|question|answer|evidence|finding|correction"`
	Body           string         `json:"body" baton:"max=16384"`
	Confidence     string         `json:"confidence,omitempty" jsonschema:"verified needs evidence." baton:"enum=verified|inferred|assumed"`
	Evidence       []EvidenceRef  `json:"evidence,omitempty" baton:"maxItems=10"`
	EvidenceKey    string         `json:"evidence_key,omitempty" jsonschema:"Newer evidence with the same key supersedes older." baton:"pattern=key"`
	Addressee      *Party         `json:"addressee,omitempty" jsonschema:"For a question."`
	TargetEntry    string         `json:"target_entry,omitempty" jsonschema:"The entry an answer or correction refers to." baton:"pattern=id"`
	Severity       string         `json:"severity,omitempty" jsonschema:"For a finding." baton:"enum=blocker|major|minor|nit"`
	Fields         map[string]any `json:"fields,omitempty" jsonschema:"Template fields of the entry type."`
}
type ItemAdd struct {
	Ticket         string        `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string        `json:"idempotency_key" baton:"pattern=key"`
	Text           string        `json:"text" baton:"max=200"`
	Owner          string        `json:"owner,omitempty" jsonschema:"A handle, role:<label> or holder." baton:"max=60"`
	Confidence     string        `json:"confidence,omitempty" baton:"enum=verified|inferred|assumed"`
	Evidence       []EvidenceRef `json:"evidence,omitempty" baton:"maxItems=10"`
}
type ExternalCondition struct {
	Ref    string `json:"ref" jsonschema:"A revision, branch or run reference." baton:"max=200"`
	Event  string `json:"event" baton:"max=60"`
	Status string `json:"status" baton:"max=40"`
}
type WaitAdd struct {
	Ticket         string             `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string             `json:"idempotency_key" baton:"pattern=key"`
	Kind           string             `json:"kind" baton:"enum=ticket|decision|question|principal|role|external"`
	Target         string             `json:"target,omitempty" jsonschema:"A ticket or decision key, an entry id, a handle or a role." baton:"max=60"`
	Condition      *ExternalCondition `json:"condition,omitempty" jsonschema:"For an external wait."`
	Reason         string             `json:"reason" baton:"max=200"`
	OwedBy         string             `json:"owed_by,omitempty" baton:"max=60"`
	DueAt          string             `json:"due_at,omitempty" baton:"format=date-time"`
}
type LinkAdd struct {
	Ticket         string `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string `json:"idempotency_key" baton:"pattern=key"`
	Kind           string `json:"kind" jsonschema:"blocks and blocked-by become ticket waits." baton:"enum=duplicates|relates-to|supersedes|blocks|blocked-by|external"`
	TargetTicket   string `json:"target_ticket,omitempty" baton:"pattern=ticket"`
	URL            string `json:"url,omitempty" baton:"max=2000"`
	URLKind        string `json:"url_kind,omitempty" baton:"enum=pull_request|commit|branch|build|ci_run"`
}
type AttachmentUpload struct {
	Ticket         string            `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string            `json:"idempotency_key" baton:"pattern=key"`
	Path           string            `json:"path" jsonschema:"Relative to the bridge's start directory; only the base name is sent." baton:"max=400"`
	Entry          string            `json:"entry,omitempty" baton:"pattern=id"`
	Meta           map[string]string `json:"meta,omitempty" jsonschema:"Build revision, environment, reproduction parameters."`
}
type DecisionRaise struct {
	Workspace            string           `json:"workspace" baton:"pattern=ws"`
	IdempotencyKey       string           `json:"idempotency_key" baton:"pattern=key"`
	Kind                 string           `json:"kind,omitempty" jsonschema:"Agents may raise technical or process; others become scope." baton:"enum=reversal|product-direction|merge|scope|process|technical"`
	Question             string           `json:"question" baton:"max=300"`
	Context              string           `json:"context,omitempty" baton:"max=4096"`
	Options              []Option         `json:"options" baton:"minItems=2,maxItems=6"`
	Recommendation       *Recommendation  `json:"recommendation,omitempty"`
	Default              *DecisionDefault `json:"default,omitempty"`
	Addressee            Party            `json:"addressee"`
	Urgency              string           `json:"urgency,omitempty" baton:"enum=low|normal|high"`
	Evidence             []EvidenceRef    `json:"evidence,omitempty" baton:"maxItems=10"`
	Blocks               []string         `json:"blocks,omitempty" jsonschema:"Tickets that wait on the answer." baton:"maxItems=20,itemPattern=ticket"`
	RequiresRatification bool             `json:"requires_ratification,omitempty"`
	Supersedes           string           `json:"supersedes,omitempty" baton:"pattern=decision"`
	UnrelatedTo          []string         `json:"unrelated_to,omitempty" baton:"maxItems=10,itemPattern=decision"`
}
type DecisionAmend struct {
	Decision        string           `json:"decision" baton:"pattern=decision"`
	ExpectedVersion int64            `json:"expected_version" baton:"min=1"`
	IdempotencyKey  string           `json:"idempotency_key,omitempty" baton:"pattern=key"`
	Kind            string           `json:"kind,omitempty" jsonschema:"Only a stricter kind." baton:"enum=reversal|product-direction|merge|scope|process|technical"`
	Question        string           `json:"question,omitempty" baton:"max=300"`
	Context         string           `json:"context,omitempty" baton:"max=4096"`
	Options         []Option         `json:"options,omitempty" baton:"minItems=2,maxItems=6"`
	Recommendation  *Recommendation  `json:"recommendation,omitempty"`
	Default         *DecisionDefault `json:"default,omitempty"`
	Addressee       *Party           `json:"addressee,omitempty"`
	Blocks          []string         `json:"blocks,omitempty" baton:"maxItems=20,itemPattern=ticket"`
}
type DecisionWithdraw struct {
	Decision        string `json:"decision" baton:"pattern=decision"`
	ExpectedVersion int64  `json:"expected_version" baton:"min=1"`
	Reason          string `json:"reason" baton:"max=200"`
	IdempotencyKey  string `json:"idempotency_key,omitempty" baton:"pattern=key"`
}
type DecisionTake struct {
	Decision string `json:"decision" baton:"pattern=decision"`
}
type DecisionAnswer struct {
	Decision             string        `json:"decision" baton:"pattern=decision"`
	ExpectedVersion      int64         `json:"expected_version" baton:"min=1"`
	IdempotencyKey       string        `json:"idempotency_key" baton:"pattern=key"`
	Kind                 string        `json:"kind" jsonschema:"final is a delegate's answer and needs reasoning and evidence." baton:"enum=option|change|other|final"`
	Option               string        `json:"option,omitempty" baton:"max=8"`
	Text                 string        `json:"text,omitempty" baton:"max=4096"`
	Comment              string        `json:"comment,omitempty" baton:"max=4096"`
	Reasoning            string        `json:"reasoning,omitempty" baton:"max=4096"`
	Evidence             []EvidenceRef `json:"evidence,omitempty" baton:"maxItems=10"`
	RequestsRatification bool          `json:"requests_ratification,omitempty"`
}

// ---- Implementer ----

type TicketCreate struct {
	Workspace      string         `json:"workspace" baton:"pattern=ws"`
	IdempotencyKey string         `json:"idempotency_key" baton:"pattern=key"`
	Type           string         `json:"type,omitempty" baton:"max=40"`
	Title          string         `json:"title" baton:"max=200"`
	Template       string         `json:"template,omitempty" baton:"max=40"`
	Fields         map[string]any `json:"fields,omitempty"`
	Labels         []string       `json:"labels,omitempty" baton:"maxItems=20,itemMax=40"`
	Parent         string         `json:"parent,omitempty" baton:"pattern=ticket"`
	Assignees      []string       `json:"assignees,omitempty" baton:"maxItems=10,itemMax=40"`
	Priority       string         `json:"priority,omitempty" jsonschema:"Only at creation; later changes are human-only." baton:"enum=low|normal|high|urgent"`
	Summary        *struct {
		Goal     string `json:"goal,omitempty" baton:"max=300"`
		Status   string `json:"status,omitempty" baton:"max=600"`
		NextStep string `json:"next_step,omitempty" baton:"max=300"`
	} `json:"summary,omitempty"`
}
type TicketUpdate struct {
	Ticket          string         `json:"ticket" baton:"pattern=ticket"`
	ExpectedVersion int64          `json:"expected_version" baton:"min=1"`
	IdempotencyKey  string         `json:"idempotency_key,omitempty" baton:"pattern=key"`
	Title           string         `json:"title,omitempty" baton:"max=200"`
	Type            string         `json:"type,omitempty" baton:"max=40"`
	Parent          string         `json:"parent,omitempty" baton:"pattern=ticket"`
	Fields          map[string]any `json:"fields,omitempty" jsonschema:"Needs the live claim on a claimed or active ticket."`
	Labels          []string       `json:"labels,omitempty" baton:"maxItems=20,itemMax=40"`
	Assignees       []string       `json:"assignees,omitempty" baton:"maxItems=10,itemMax=40"`
}
type TicketTransition struct {
	Ticket          string         `json:"ticket" baton:"pattern=ticket"`
	ExpectedVersion int64          `json:"expected_version" baton:"min=1"`
	To              string         `json:"to" baton:"max=40"`
	Fields          map[string]any `json:"fields,omitempty"`
	Summary         *SummaryEdit   `json:"summary,omitempty" jsonschema:"Required when leaving an active state."`
	IdempotencyKey  string         `json:"idempotency_key,omitempty" baton:"pattern=key"`
}
type SummaryUpdate struct {
	Ticket         string `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string `json:"idempotency_key,omitempty" baton:"pattern=key"`
	SummaryEdit
}
type ClaimTake struct {
	Ticket          string `json:"ticket" baton:"pattern=ticket"`
	TTLs            int    `json:"ttl_s,omitempty" jsonschema:"Lease; default 900." baton:"min=60,max=7200"`
	MoveTo          string `json:"move_to,omitempty" jsonschema:"Move the ticket into this state; needs expected_version." baton:"max=40"`
	ExpectedVersion int64  `json:"expected_version,omitempty" jsonschema:"The ticket's version, with move_to." baton:"min=1"`
}
type ClaimRenew struct {
	Tickets  []string `json:"tickets,omitempty" jsonschema:"Default: every claim of this session." baton:"maxItems=50,itemPattern=ticket"`
	Progress *struct {
		Note       string `json:"note,omitempty" baton:"max=200"`
		Work       *Work  `json:"work,omitempty"`
		QuietUntil string `json:"quiet_until,omitempty" jsonschema:"Declares a long step; at most 8 hours ahead." baton:"format=date-time"`
	} `json:"progress,omitempty" jsonschema:"Recorded; raises the claim version."`
}
type ClaimRelease struct {
	Ticket         string `json:"ticket" baton:"pattern=ticket"`
	Park           bool   `json:"park,omitempty" jsonschema:"Keep the state while a wait is open."`
	IdempotencyKey string `json:"idempotency_key,omitempty" baton:"pattern=key"`
}
type ClaimTakeover struct {
	Ticket               string `json:"ticket" baton:"pattern=ticket"`
	ExpectedClaimID      string `json:"expected_claim_id" baton:"pattern=id"`
	ExpectedClaimVersion int64  `json:"expected_claim_version" baton:"min=1"`
	Reason               string `json:"reason" baton:"max=200"`
	Force                bool   `json:"force,omitempty" jsonschema:"Take over a healthy holder; flagged to the responsible human."`
	Resume               bool   `json:"resume,omitempty" jsonschema:"Resume this machine's own claim after a reconnect."`
	TTLs                 int    `json:"ttl_s,omitempty" baton:"min=60,max=7200"`
}
type HandoffWrite struct {
	Ticket         string       `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string       `json:"idempotency_key" baton:"pattern=key"`
	Handoff        Handoff      `json:"handoff"`
	Summary        *SummaryEdit `json:"summary,omitempty"`
	Transition     *Transition  `json:"transition,omitempty"`
	Release        bool         `json:"release,omitempty" jsonschema:"false keeps the claim: a checkpoint."`
	Park           bool         `json:"park,omitempty" jsonschema:"Release while a wait stays open."`
}
type ItemUpdate struct {
	Item            string        `json:"item" baton:"pattern=id"`
	ExpectedVersion int64         `json:"expected_version" baton:"min=1"`
	State           string        `json:"state,omitempty" baton:"enum=open|done|dropped"`
	Text            string        `json:"text,omitempty" baton:"max=200"`
	Owner           string        `json:"owner,omitempty" baton:"max=60"`
	Confidence      string        `json:"confidence,omitempty" baton:"enum=verified|inferred|assumed"`
	Evidence        []EvidenceRef `json:"evidence,omitempty" baton:"maxItems=10"`
	DropReason      string        `json:"drop_reason,omitempty" baton:"max=200"`
}
type WaitClose struct {
	Wait            string `json:"wait" baton:"pattern=id"`
	ExpectedVersion int64  `json:"expected_version" baton:"min=1"`
	Resolution      string `json:"resolution,omitempty" baton:"max=200"`
	IdempotencyKey  string `json:"idempotency_key,omitempty" baton:"pattern=key"`
}
type LinkRemove struct {
	Link            string `json:"link" baton:"pattern=id"`
	ExpectedVersion int64  `json:"expected_version" baton:"min=1"`
}
type EntrySetState struct {
	Entry           string       `json:"entry" baton:"pattern=id"`
	ExpectedVersion int64        `json:"expected_version" baton:"min=1"`
	Action          string       `json:"action" baton:"enum=resolve|decline|withdraw|supersede"`
	Reason          string       `json:"reason,omitempty" jsonschema:"Required to decline." baton:"max=200"`
	Resolution      *EvidenceRef `json:"resolution,omitempty" jsonschema:"The change that resolves a finding."`
}

// ---- Reviewer ----

type Finding struct {
	Severity string        `json:"severity" baton:"enum=blocker|major|minor|nit"`
	Text     string        `json:"text" baton:"max=2000"`
	At       string        `json:"at,omitempty" jsonschema:"A repository-relative location such as dir/file.go:88." baton:"max=200"`
	Evidence []EvidenceRef `json:"evidence,omitempty" baton:"maxItems=5"`
}
type ReviewSubmit struct {
	Ticket         string    `json:"ticket" baton:"pattern=ticket"`
	IdempotencyKey string    `json:"idempotency_key" baton:"pattern=key"`
	Verdict        string    `json:"verdict" baton:"enum=READY|NOT-READY"`
	Body           string    `json:"body,omitempty" baton:"max=16384"`
	Findings       []Finding `json:"findings,omitempty" baton:"maxItems=50"`
}
type DecisionAnswerBatch struct {
	Answers []DecisionAnswer `json:"answers" baton:"minItems=1,maxItems=20"`
}

// ---- Coordinator ----

type TemplateField struct {
	Name       string `json:"name" baton:"max=40"`
	Type       string `json:"type" baton:"enum=string|text|enum|number|url|revision|table|checklist"`
	Required   bool   `json:"required,omitempty"`
	WritableBy string `json:"writable_by,omitempty" baton:"enum=any|human"`
}
type TemplatePropose struct {
	Workspace      string          `json:"workspace" baton:"pattern=ws"`
	Key            string          `json:"key" baton:"max=40"`
	IdempotencyKey string          `json:"idempotency_key" baton:"pattern=key"`
	Target         string          `json:"target" jsonschema:"A ticket type or entry type." baton:"max=40"`
	Fields         []TemplateField `json:"fields" baton:"maxItems=40"`
	Sections       []string        `json:"sections,omitempty" baton:"maxItems=20,itemMax=80"`
}
type LintScan struct {
	Workspace string `json:"workspace" baton:"pattern=ws"`
	Page
}

// ---- All ----

type ImportApply struct {
	Workspace    string `json:"workspace" baton:"pattern=ws"`
	SourceSystem string `json:"source_system" baton:"max=40"`
	SourceID     string `json:"source_id" baton:"pattern=key"`
	Ticket       struct {
		Type   string         `json:"type,omitempty" baton:"max=40"`
		Title  string         `json:"title" baton:"max=200"`
		State  string         `json:"state" baton:"max=40"`
		Labels []string       `json:"labels,omitempty" baton:"maxItems=20,itemMax=40"`
		Fields map[string]any `json:"fields,omitempty"`
		Goal   string         `json:"goal,omitempty" baton:"max=300"`
	} `json:"ticket"`
	Entries []struct {
		Type   string `json:"type" baton:"enum=note|status|question|evidence|finding"`
		Body   string `json:"body" baton:"max=16384"`
		Author string `json:"author,omitempty" baton:"max=40"`
		At     string `json:"at,omitempty" baton:"format=date-time"`
	} `json:"entries,omitempty" baton:"maxItems=500"`
	Items []string `json:"items,omitempty" baton:"maxItems=50,itemMax=200"`
	Waits []struct {
		Kind   string `json:"kind" baton:"enum=ticket|question|principal|role|external"`
		Target string `json:"target,omitempty" baton:"max=60"`
		Reason string `json:"reason" baton:"max=200"`
	} `json:"waits,omitempty" baton:"maxItems=20"`
}

// ---- The registry's tool list ----

// Tool is one MCP tool: its name, description and input type.
type Tool struct {
	Name        string
	Description string
	Input       reflect.Type
}

func t[T any](name, desc string) Tool { return Tool{name, desc, reflect.TypeFor[T]()} }

// All lists every tool A2 exposes, in the appendix's order.
var All = []Tool{
	t[DigestGet]("digest_get", "Session-start digest: my principal's claims, lost claims, decisions waiting on me, answers to my requests, owed counts and ready work."),
	t[SearchQuery]("search_query", "Search tickets, entries and decisions in a workspace; answers are cut at 280 characters."),
	t[LintCheck]("lint_check", "Dry-run the redaction lint on text; stores nothing."),
	t[LintScan]("lint_scan", "List stored fields that match a lint rule added since they were written (object, field, offsets, rule; never the text)."),
	t[TicketList]("ticket_list", "List tickets, paged, with filters such as ready_for=me and changed_since_seq."),
	t[TicketGet]("ticket_get", "Get a ticket; view=current returns the snapshot document."),
	t[TicketCreate]("ticket_create", "Create a ticket. Agents must send an idempotency_key naming the intent."),
	t[TicketUpdate]("ticket_update", "Update a ticket's fields at expected_version; refuses values that break the state's required fields."),
	t[TicketTransition]("ticket_transition", "Move a ticket along a workflow edge at expected_version; every broken rule is reported at once."),
	t[SummaryGet]("summary_get", "Get a ticket's living summary: goal, status, next step, notes."),
	t[SummaryUpdate]("summary_update", "Edit the living summary at expected_version; needs the live claim on a claimed or active ticket."),
	t[ClaimTake]("claim_take", "Claim a ticket for this session. 409 claim_held if another live session holds it; WIP limits apply."),
	t[ClaimRenew]("claim_renew", "Heartbeat: renew this session's claims; a progress note is recorded. Holder only."),
	t[ClaimTakeover]("claim_takeover", "Take over a claim at expected_claim_id and expected_claim_version, with a reason; only from an unhealthy holder unless forced."),
	t[ClaimRelease]("claim_release", "Release this session's claim; from an active state use handoff_write instead."),
	t[SnapshotGet]("snapshot_get", "The hand-off snapshot: summary, claims and progress, last hand-off, waits, decisions in force, open items; within the budget."),
	t[HandoffWrite]("handoff_write", "Write a hand-off (stopped at, next, work), optionally with a summary edit and a transition; release or checkpoint."),
	t[EntryAppend]("entry_append", "Append a typed entry to a ticket: note, status, question, answer, evidence, finding or correction."),
	t[EntryList]("entry_list", "List a ticket's entries, one line each, current ones by default."),
	t[EntrySetState]("entry_set_state", "Resolve, decline, withdraw or supersede an entry at expected_version; never a decision entry."),
	t[ReviewSubmit]("review_submit", "Submit a review verdict with numbered findings, atomically."),
	t[ItemAdd]("item_add", "Add an open item to a ticket's checklist."),
	t[ItemUpdate]("item_update", "Tick, drop or edit an item at expected_version; its owner, the holder or a human."),
	t[WaitAdd]("wait_add", "Record what a ticket waits on and who owes the next step; at most 20 open per ticket."),
	t[WaitClose]("wait_close", "Close a principal, role or external wait at expected_version, as a party to it."),
	t[OwedList]("owed_list", "What is owed by or to a party: waits, requests and items across tickets."),
	t[LinkAdd]("link_add", "Link a ticket to a ticket or a URL; blocks and blocked-by become ticket waits."),
	t[LinkRemove]("link_remove", "Remove a link at expected_version."),
	t[DecisionRaise]("decision_raise", "Raise a decision request: question, 2 to 6 options, recommendation, default, addressee; blocks the named tickets."),
	t[DecisionAmend]("decision_amend", "Amend your open request before its first answer at expected_version; a kind may only become stricter."),
	t[DecisionWithdraw]("decision_withdraw", "Withdraw your request with a reason; cancels its waits."),
	t[DecisionGet]("decision_get", "Get a decision with its answers verbatim."),
	t[DecisionList]("decision_list", "List decisions: waiting on me, by query, urgency, workspace or kind."),
	t[DecisionTake]("decision_take", "Mark a decision as being answered by this session for 15 minutes; advisory."),
	t[DecisionAnswer]("decision_answer", "Answer a decision addressed or delegated to you at expected_version, within its authority."),
	t[DecisionAnswerBatch]("decision_answer_batch", "Answer several decisions; each item is its own command with its own result."),
	t[EventRead]("event_read", "Read the event feed after a cursor; long-polls up to wait seconds; gap-free."),
	t[AttachmentUpload]("attachment_upload", "Upload a file under the start directory to a ticket or entry; checked and linted locally first."),
	t[AttachmentGet]("attachment_get", "Get an attachment's metadata and thumbnail address, or its text with max_chars."),
	t[TemplateList]("template_list", "List a workspace's active templates."),
	t[TemplatePropose]("template_propose", "Propose a new template version for a human to activate."),
	t[ImportApply]("import_apply", "Apply one source issue (ticket, entries, items, waits) as one command; skips a source id already imported."),
}

// EveryProfile lists the tools every profile has (A11).
var EveryProfile = []string{"digest_get", "search_query", "lint_check", "ticket_list", "ticket_get", "snapshot_get", "summary_get",
	"entry_list", "owed_list", "decision_list", "decision_get", "event_read", "attachment_get", "template_list",
	"entry_append", "item_add", "wait_add", "link_add", "attachment_upload", "decision_raise", "decision_amend",
	"decision_withdraw", "decision_take", "decision_answer"}

var implementerAdds = []string{"ticket_create", "ticket_update", "ticket_transition", "summary_update", "claim_take", "claim_renew",
	"claim_release", "claim_takeover", "handoff_write", "item_update", "wait_close", "link_remove", "entry_set_state"}

var reviewerAdds = []string{"review_submit", "entry_set_state", "ticket_transition", "item_update", "decision_answer_batch"}

// Profiles maps each A11 profile to its tool names, in registry order.
var Profiles = map[string][]string{}

// ProfileNames lists the profiles in the order A11 gives them.
var ProfileNames = []string{"implementer", "reviewer", "coordinator", "all"}

func init() {
	set := func(groups ...[]string) []string {
		in := map[string]bool{}
		for _, g := range groups {
			for _, n := range g {
				in[n] = true
			}
		}
		var out []string
		for _, tool := range All {
			if in[tool.Name] {
				out = append(out, tool.Name)
				delete(in, tool.Name)
			}
		}
		if len(in) > 0 {
			panic(fmt.Sprintf("mcptools: unknown tools %v", in))
		}
		return out
	}
	Profiles["implementer"] = set(EveryProfile, implementerAdds)
	Profiles["reviewer"] = set(EveryProfile, reviewerAdds)
	Profiles["coordinator"] = set(EveryProfile, implementerAdds, reviewerAdds, []string{"template_propose", "lint_scan"})
	var all []string
	for _, tool := range All {
		all = append(all, tool.Name)
	}
	Profiles["all"] = set(all)
}

// ByName returns a tool by name.
func ByName(name string) Tool {
	for _, tool := range All {
		if tool.Name == name {
			return tool
		}
	}
	panic("mcptools: no tool " + name)
}

var patterns = map[string]string{
	"key":      `^[A-Za-z0-9._:-]{1,128}$`,
	"ws":       `^[A-Z][A-Z0-9]{1,9}$`,
	"ticket":   `^[A-Z][A-Z0-9]{1,9}-[0-9]+$`,
	"decision": `^[A-Z][A-Z0-9]{1,9}-D[0-9]+$`,
	"id":       `^[a-z]{1,4}_[0-9A-Za-z]{2,40}$`,
	"revision": `^[0-9a-f]{7,40}$`,
}

// Variant selects what a schema carries, to show what each part costs.
type Variant struct {
	Descriptions bool // property descriptions (and, in the tool list, tool descriptions)
	Constraints  bool // the C1 limits, patterns and enums
}

// Full is the schema the registry would publish.
var Full = Variant{Descriptions: true, Constraints: true}

// Schema infers a tool's input schema as the SDK does and applies the
// registry's constraints, as the variant asks.
func Schema(tool Tool, v Variant) (*jsonschema.Schema, error) {
	s, err := jsonschema.ForType(tool.Input, &jsonschema.ForOptions{})
	if err != nil {
		return nil, err
	}
	if v.Constraints {
		if err := constrain(s, tool.Input); err != nil {
			return nil, fmt.Errorf("%s: %w", tool.Name, err)
		}
	}
	if !v.Descriptions {
		dropDescriptions(s)
	}
	return s, nil
}

func dropDescriptions(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	s.Description = ""
	for _, p := range s.Properties {
		dropDescriptions(p)
	}
	dropDescriptions(s.Items)
}

// constrain walks a struct type alongside its schema and applies each
// field's baton tag.
func constrain(s *jsonschema.Schema, t reflect.Type) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Slice:
		if s.Items != nil {
			return constrain(s.Items, t.Elem())
		}
		return nil
	case reflect.Struct:
	default:
		return nil
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous {
			if err := constrain(s, f.Type); err != nil {
				return err
			}
			continue
		}
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		p := s.Properties[name]
		if p == nil {
			continue
		}
		if err := apply(p, f.Tag.Get("baton")); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := constrain(p, f.Type); err != nil {
			return err
		}
	}
	return nil
}

func apply(p *jsonschema.Schema, tag string) error {
	if tag == "" {
		return nil
	}
	isInt := p.Type == "integer"
	for _, kv := range strings.Split(tag, ",") {
		k, v, _ := strings.Cut(kv, "=")
		n, _ := strconv.Atoi(v)
		f := float64(n)
		switch k {
		case "max":
			if isInt {
				p.Maximum = &f
			} else {
				p.MaxLength = &n
			}
		case "min":
			if isInt {
				p.Minimum = &f
			} else {
				p.MinLength = &n
			}
		case "maxItems":
			p.MaxItems = &n
		case "minItems":
			p.MinItems = &n
		case "itemMax":
			p.Items.MaxLength = &n
		case "itemPattern":
			p.Items.Pattern = patterns[v]
		case "enum":
			p.Enum = nil
			for _, e := range strings.Split(v, "|") {
				p.Enum = append(p.Enum, e)
			}
		case "pattern":
			pat, ok := patterns[v]
			if !ok {
				return fmt.Errorf("unknown pattern %q", v)
			}
			p.Pattern = pat
			if v == "key" {
				m := 128
				p.MaxLength = &m
			}
		case "format":
			p.Format = v
		default:
			return fmt.Errorf("unknown constraint %q", k)
		}
	}
	return nil
}
