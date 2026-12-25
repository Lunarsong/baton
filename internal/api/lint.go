package api

// The lint's own operations (appendix D1 to D4; slice 4 plan, section 2):
// a dry run over text, a scan of what is stored, and a workspace's rules
// and allow-list. A workspace's rules add to Baton's defaults, which never
// change; an allow entry lets a pattern pass one rule, never token-baton.
// A confidential rule's pattern never reaches a token: a token's refusal
// names its rule id alone. Rules and allow entries are changed on the web,
// by admins, one command per rule; an agent proposes an allow entry for a
// human to approve.

// The limits of the lint's reads (appendix C2; slice 4 plan, section 5).
const (
	// LintCheckMax is lint.check's answer, and a lint refusal's, in bytes;
	// LintMatchesMax the matches either lists before counts per rule.
	LintCheckMax   = 1536
	LintMatchesMax = 20
	// LintRowMax is a rule, allow-entry or scan-hit row's budget, in
	// bytes.
	LintRowMax = 360
	// LintScanTextMax is the most decoded text lint.scan reads from
	// attachments in one call (ruling 37).
	LintScanTextMax = 64 << 20
)

// The lint's rule kinds: a literal, or an RE2 regular expression.
const (
	LintLiteral = "literal"
	LintRE2     = "re2"
)

// LintMatch is one place the lint matched: the field (or file, member and
// line), the offsets in characters, the rule's id, the match as the rule
// shows it (masked for a token rule), and the fix.
type LintMatch struct {
	Field string `json:"field" example:"body"`
	Line  int    `json:"line,omitempty" doc:"In a file: its line, from 1"`
	Start int    `json:"start" doc:"Offset in characters (Unicode code points)"`
	End   int    `json:"end"`
	Rule  string `json:"rule" example:"home-path"`
	Match string `json:"match,omitempty" doc:"The match as the rule shows it: masked for a token rule; never for a confidential rule a token meets"`
	Fix   string `json:"fix,omitempty" doc:"The rewrite the rule suggests" example:"~/"`
}

// lint.check

// LintCheckIn checks fields or text as a write would, storing nothing: a
// dry run, which `baton lint file FILE` posts.
type LintCheckIn struct {
	Body LintCheckBody
}

// LintCheckBody is what to check: fields by name, or one text, optionally
// with a workspace's rules beside Baton's defaults.
type LintCheckBody struct {
	Workspace string           `json:"workspace,omitempty" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Also apply this workspace's rules, as a member of it" example:"PA"`
	Fields    []LintCheckField `json:"fields,omitempty" maxItems:"50" doc:"At most 50 fields, each linted as its class says"`
	Text      string           `json:"text,omitempty" maxLength:"262144" doc:"One text, linted with line numbers; at most 262,144 characters"`
}

// LintCheckField is one field to check, as a write would send it.
type LintCheckField struct {
	Name  string `json:"name" minLength:"1" maxLength:"200" example:"body"`
	Value string `json:"value" maxLength:"65536"`
	Class string `json:"class,omitempty" enum:"text,identifier,json" default:"text" doc:"How a write would lint it: text by default"`
}

// LintCheckOut is the result: at most 20 matches with their lines, the
// counts per rule, and what to run for a file (at most 1.5 KB).
type LintCheckOut struct {
	Clean   bool           `json:"clean" doc:"Nothing matched"`
	Matches []LintMatch    `json:"matches"`
	Counts  map[string]int `json:"counts,omitempty" doc:"Matches per rule id"`
	Omitted int            `json:"omitted,omitempty" doc:"Matches past the 20 listed"`
	Ruleset int            `json:"ruleset,omitempty" doc:"The workspace's ruleset version applied"`
	Fix     string         `json:"fix,omitempty" doc:"What to do: rewrite each match, or run baton lint file FILE" example:"Rewrite each match; for a file, run baton lint file FILE."`
}

// lint.scan

// LintScanIn lists what is stored under an older ruleset that the current
// one matches (ruling 37): rows, events or attachments, one scope a call.
type LintScanIn struct {
	WS    string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Scope string `query:"scope" enum:"rows,events,attachments" default:"rows" doc:"rows, events or attachments; attachments reads at most 64 MB of decoded text a call"`
	After string `query:"after" maxLength:"512" doc:"The next of the previous call"`
	Limit int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many hits; a page also stops at 8 KB"`
}

// LintScanOut is one page of hits: never the matched text.
type LintScanOut struct {
	Hits    []LintScanHit `json:"hits"`
	Next    string        `json:"next,omitempty" doc:"Absent once the scope is read to its end"`
	Ruleset int           `json:"ruleset" doc:"The workspace's ruleset version the scan applied"`
	AsOfSeq int64         `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// LintScanHit is one match in stored text: the object and field, the
// ticket or decision it is on, or the attachment and its line, an archive
// member and its line, or a picture's metadata field; the offsets and the
// rule id, never the text.
type LintScanHit struct {
	Object   string `json:"object" example:"entry"`
	ID       string `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket   string `json:"ticket,omitempty" doc:"The ticket the text is on, or a decision's key for a decision's or an answer's text, or a proposal's key for a proposal's; absent for a template version's" example:"PA-7"`
	Field    string `json:"field,omitempty" example:"body"`
	Seq      int64  `json:"seq,omitempty" doc:"An event's sequence number, for scope events"`
	Member   string `json:"member,omitempty" doc:"An archive's member" example:"logs/run-3.txt"`
	Metadata string `json:"metadata,omitempty" doc:"A picture's metadata field" example:"PNG tEXt Comment"`
	Line     int    `json:"line,omitempty"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	Rule     string `json:"rule" example:"home-path"`
	Ruleset  int    `json:"ruleset" doc:"The ruleset it was written under"`
}

// lint_rule.* and lint_allow.*

// LintRuleView is a lint rule: one of Baton's own, read-only and built
// in, or a workspace's own. A confidential rule's pattern is shown only to a web
// session. In lint_rule.list a row is at most 360 bytes: added names its
// actor by handle alone, and a pattern or reason that does not fit is cut,
// marked truncated; lint_rule.get returns the rule whole.
type LintRuleView struct {
	ID           string   `json:"id" example:"lr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Rule         string   `json:"rule" doc:"The rule's id, as refusals name it" example:"internal-host"`
	Default      bool     `json:"default,omitempty" doc:"One of Baton's default text rules, read-only"`
	Builtin      bool     `json:"builtin,omitempty" doc:"One of Baton's own rules, read-only: the default text rules and the two picture rules (image-location, image-embedded) an upload's metadata meets; its reason says what it refuses"`
	Kind         string   `json:"kind" enum:"literal,re2"`
	Pattern      string   `json:"pattern,omitempty" doc:"Absent for a confidential rule read with a token"`
	PatternHash  string   `json:"pattern_hash,omitempty" doc:"The pattern's SHA-256, its first 12 hexadecimal digits"`
	Confidential bool     `json:"confidential,omitempty" doc:"Its pattern and matches never reach a token"`
	Reason       string   `json:"reason,omitempty"`
	State        string   `json:"state" enum:"active,removed"`
	Added        *Changed `json:"added,omitempty" doc:"In a list row, its actor by handle alone"`
	Version      int64    `json:"version"`
	Truncated    bool     `json:"truncated,omitempty" doc:"Its pattern or reason was cut to fit the row; lint_rule.get returns it whole"`
}

// LintAllowView is an allow entry: a pattern one rule lets pass. In
// lint_allow.list a row is at most 360 bytes, as a rule's is;
// lint_allow.get returns the entry whole.
type LintAllowView struct {
	ID          string   `json:"id" example:"la_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Rule        string   `json:"rule" doc:"The rule it lets the pattern pass" example:"home-path"`
	Kind        string   `json:"kind" enum:"literal,re2"`
	Pattern     string   `json:"pattern"`
	PatternHash string   `json:"pattern_hash,omitempty"`
	Reason      string   `json:"reason"`
	State       string   `json:"state" enum:"active,removed"`
	Added       *Changed `json:"added,omitempty" doc:"In a list row, its actor by handle alone"`
	Version     int64    `json:"version"`
	Truncated   bool     `json:"truncated,omitempty" doc:"Its pattern or reason was cut to fit the row; lint_allow.get returns it whole"`
	// NoEffect: its rule is a secret rule, which no allow entry covers
	// (R209, BAT-55). The entry stays stored.
	NoEffect bool `json:"no_effect,omitempty" doc:"It covers nothing: its rule is a secret rule, and secrets never pass"`
}

// LintMarkListIn lists the paths a workspace's entries mark on a host
// (R209, BAT-29), newest first.
type LintMarkListIn struct {
	WS     string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Cursor string `query:"cursor" maxLength:"32" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many entries; a page also stops at 8 KB, keeping at least one, and then carries next_cursor"`
}

// LintMarkView is one entry's marked paths: the entry, its ticket, who
// wrote it and when, and each path as stored.
type LintMarkView struct {
	Entry   string     `json:"entry" example:"en_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Type    string     `json:"type" doc:"The entry's type" example:"note"`
	Ticket  string     `json:"ticket" example:"PA-7"`
	Written Changed    `json:"written" doc:"When and by whom, its actor by handle alone"`
	Marks   []HostMark `json:"marks"`
}

// LintMarkListOut is one page of the workspace's marked paths, newest
// first.
type LintMarkListOut struct {
	Marks      []LintMarkView `json:"marks"`
	NextCursor string         `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	AsOfSeq    int64          `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// AgentCheckCountsIn reads a workspace's agent-check counts (R297): per
// agent, over the last 7 days.
type AgentCheckCountsIn struct {
	WS string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// AgentCheckPlace is one write an agent check warned on, by where it is:
// an entry, a summary, a step, a title or a plan on a ticket, or a
// decision; or one the find check refused (R414).
type AgentCheckPlace struct {
	Code     string `json:"code" enum:"ask_as_question,choices_as_question,answer_as_note,pictures_not_in_decision,step_measure,done_when_pull_request,plan_long,steps_alike,steps_without_tickets,ticket_without_step,outside_tracker,possible_duplicate"`
	Object   string `json:"object" enum:"entry,summary,decision,item,ticket,plan,refusal" doc:"Where: an entry or the summary on a ticket, a decision, an arc's step (item), a ticket's title or, for possible_duplicate, the ticket filed and, for ticket_without_step, the ticket on no step (ticket), an arc's plan on its move into plan review (plan), or a filing the find check refused (refusal), which keeps no entry, step or decision"`
	Ticket   string `json:"ticket,omitempty" doc:"The ticket's key, for an entry, a summary, a title, a ticket filed or one on no step; the arc's, for a step or a plan; for a refusal, the top candidate it was refused for" example:"PA-7"`
	Entry    string `json:"entry,omitempty" doc:"The entry's id" example:"en_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Item     string `json:"item,omitempty" doc:"The step's id" example:"it_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Decision string `json:"decision,omitempty" doc:"The decision's key" example:"PA-D3"`
	At       int64  `json:"at" doc:"When it was written (UTC milliseconds)"`
}

// AgentCheckCount is one agent's agent-check warnings over the window.
type AgentCheckCount struct {
	Agent    string `json:"agent" doc:"The agent's handle" example:"impl-1"`
	Asks     int    `json:"asks" doc:"ask_as_question: asks left in a note, a hand-off or a summary; choices_as_question: questions that offer a person choices, which a decision asks"`
	Pictures int    `json:"pictures" doc:"pictures_not_in_decision: decisions sent without their pictures"`
	Answers  int    `json:"answers" doc:"answer_as_note: notes left where a person's question is open"`
	Plans    int    `json:"plans" doc:"step_measure, done_when_pull_request, plan_long, steps_alike and steps_without_tickets: arc steps and plans written as tasks, not outcomes; ticket_without_step: tickets made or put under an arc on no step of its plan"`
	Trackers int    `json:"trackers" doc:"outside_tracker: steps and titles naming an issue in another tracker"`
	// Duplicates counts the find check's warnings and refusals, which
	// record a row whatever agent_checks says (R414).
	Duplicates int               `json:"duplicates" doc:"possible_duplicate: near-duplicate tickets warned and refused"`
	Places     []AgentCheckPlace `json:"places" doc:"Its warned writes, newest first, at most 10 of each code: fewer, the newest of each, when the reply would pass 8 KB"`
}

// AgentCheckCountsOut is a workspace's agent-check counts, per agent, over
// the last 7 days.
type AgentCheckCountsOut struct {
	Since  int64             `json:"since" doc:"The window's start, 7 days before the read (UTC milliseconds)"`
	Agents []AgentCheckCount `json:"agents" doc:"Each agent warned in the window, most warnings first, then by handle"`
	Cut    int               `json:"cut,omitempty" doc:"How many agents were left out to keep the reply within 8 KB, once each agent kept one place of each code"`
}

// LintRuleAck names a rule or an allow entry in an acknowledgement.
type LintRuleAck struct {
	ID          string `json:"id" example:"lr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	PatternHash string `json:"pattern_hash" doc:"The pattern's SHA-256, its first 12 hexadecimal digits"`
	State       string `json:"state" enum:"active,removed"`
	Ruleset     int    `json:"ruleset" doc:"The workspace's ruleset version it made"`
	Version     int64  `json:"version"`
}

// LintRuleListIn lists a workspace's lint rules: Baton's own (its default
// text rules, then its picture rules), then the workspace's by rule id,
// paged.
type LintRuleListIn struct {
	WS     string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	State  string `query:"state" enum:"active,removed,all" default:"active" doc:"Active ones by default"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// LintRuleListOut is one page of the workspace's rules, and its ruleset
// version.
type LintRuleListOut struct {
	Rules      []LintRuleView `json:"rules"`
	NextCursor string         `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int            `json:"total" doc:"The rules matching the filter, Baton's own among them"`
	Ruleset    int            `json:"ruleset" doc:"The workspace's ruleset version"`
	AsOfSeq    int64          `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// LintRuleGetIn reads one rule whole: a workspace's own by its id, or one
// of Baton's own by its rule id.
type LintRuleGetIn struct {
	WS string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	ID string `path:"id" pattern:"^(lr_[0-9A-HJKMNP-TV-Z]{26}|[a-z][a-z0-9-]{0,39})$" doc:"The rule's id, or one of Baton's own rules by its rule id" example:"lr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// LintRuleGetOut is the rule whole; a confidential rule's pattern only to
// a web session.
type LintRuleGetOut struct {
	Rule    LintRuleView `json:"rule"`
	Ruleset int          `json:"ruleset" doc:"The workspace's ruleset version"`
	AsOfSeq int64        `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// LintRuleAddIn adds a rule to a workspace's ruleset.
type LintRuleAddIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body LintRuleAddBody
}

// LintRuleAddBody is the rule. Its pattern is exempt from the lint by
// type, since it names what the lint refuses (appendix E5).
type LintRuleAddBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Rule           string `json:"rule" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The rule's id, as refusals name it: lower-case letters, digits and -, at most 40" example:"internal-host"`
	Kind           string `json:"kind" lint:"identifier" enum:"literal,re2" doc:"literal, or re2 for an RE2 regular expression" example:"literal"`
	Pattern        string `json:"pattern" lint:"secret" minLength:"1" maxLength:"500" doc:"What the rule refuses; at most 500 characters (422 lint_pattern_invalid for an expression that does not compile)" example:"internal.example.org"`
	Confidential   bool   `json:"confidential,omitempty" doc:"Its pattern and matches never reach a token"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters" example:"Internal host names stay out of tickets."`
}

// LintRuleAddOut acknowledges the rule (at most 200 bytes).
type LintRuleAddOut struct {
	Rule     LintRuleAck `json:"rule"`
	EventSeq int64       `json:"event_seq"`
}

// LintRuleUpdateIn changes a workspace's rule.
type LintRuleUpdateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	ID   string `path:"id" lint:"identifier" pattern:"^lr_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The rule's id" example:"lr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body LintRuleUpdateBody
}

// LintRuleUpdateBody names the rule's version and what changes.
type LintRuleUpdateBody struct {
	IdempotencyKey  string  `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64  `json:"expected_version,omitempty" minimum:"1" doc:"The rule's version as last read; required (428 without it)" example:"1"`
	Kind            string  `json:"kind,omitempty" lint:"identifier" enum:"literal,re2"`
	Pattern         *string `json:"pattern,omitempty" lint:"secret" minLength:"1" maxLength:"500"`
	Confidential    *bool   `json:"confidential,omitempty"`
	Reason          string  `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters"`
}

// LintRuleUpdateOut acknowledges the change (at most 200 bytes).
type LintRuleUpdateOut struct {
	Rule     LintRuleAck `json:"rule"`
	EventSeq int64       `json:"event_seq"`
}

// LintRuleRemoveIn removes a workspace's rule: marked removed, never
// deleted.
type LintRuleRemoveIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	ID   string `path:"id" lint:"identifier" pattern:"^lr_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The rule's id" example:"lr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body LintRuleRemoveBody
}

// LintRuleRemoveBody names the rule's version and why.
type LintRuleRemoveBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The rule's version as last read; required (428 without it)" example:"1"`
	Reason          string `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters"`
}

// LintRuleRemoveOut acknowledges the removal (at most 200 bytes).
type LintRuleRemoveOut struct {
	Rule     LintRuleAck `json:"rule"`
	EventSeq int64       `json:"event_seq"`
}

// LintAllowListIn lists a workspace's allow entries by rule id, paged.
type LintAllowListIn struct {
	WS     string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	State  string `query:"state" enum:"active,removed,all" default:"active" doc:"Active ones by default"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// LintAllowListOut is one page of the workspace's allow entries, and its
// ruleset version.
type LintAllowListOut struct {
	Allow      []LintAllowView `json:"allow"`
	NextCursor string          `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int             `json:"total" doc:"The allow entries matching the filter"`
	Ruleset    int             `json:"ruleset" doc:"The workspace's ruleset version"`
	AsOfSeq    int64           `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// LintAllowGetIn reads one allow entry whole.
type LintAllowGetIn struct {
	WS string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	ID string `path:"id" pattern:"^la_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The entry's id" example:"la_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// LintAllowGetOut is the allow entry whole.
type LintAllowGetOut struct {
	Allow   LintAllowView `json:"allow"`
	Ruleset int           `json:"ruleset" doc:"The workspace's ruleset version"`
	AsOfSeq int64         `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// LintAllowAddIn adds an allow entry; an agent may propose it, for a
// human to approve.
type LintAllowAddIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body LintAllowAddBody
}

// LintAllowAddBody is the entry: the rule it lets the pattern pass, never
// token-baton. Its pattern is exempt from the lint by type, since it names
// what the rule would refuse (appendix E5).
type LintAllowAddBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal       string `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	Rule           string `json:"rule" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The rule it lets the pattern pass; never token-baton" example:"home-path"`
	Kind           string `json:"kind" lint:"identifier" enum:"literal,re2" doc:"literal, or re2 for an RE2 regular expression" example:"literal"`
	Pattern        string `json:"pattern" lint:"secret" minLength:"1" maxLength:"500" doc:"What passes the rule; at most 500 characters (422 lint_pattern_invalid for an expression that does not compile)" example:"/home/app/"`
	Reason         string `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters" example:"The container's own home, the same on every host."`
}

// ProposalKey and ProposalBody make lint_allow.add proposable
// (registry.ProposalInput).
func (in *LintAllowAddIn) ProposalKey() string { return in.Body.Proposal }

func (in *LintAllowAddIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

// LintAllowAddOut acknowledges the entry (at most 200 bytes).
type LintAllowAddOut struct {
	Allow    LintRuleAck `json:"allow"`
	EventSeq int64       `json:"event_seq"`
}

// LintAllowUpdateIn changes an allow entry.
type LintAllowUpdateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	ID   string `path:"id" lint:"identifier" pattern:"^la_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The entry's id" example:"la_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body LintAllowUpdateBody
}

// LintAllowUpdateBody names the entry's version and what changes.
type LintAllowUpdateBody struct {
	IdempotencyKey  string  `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64  `json:"expected_version,omitempty" minimum:"1" doc:"The entry's version as last read; required (428 without it)" example:"1"`
	Kind            string  `json:"kind,omitempty" lint:"identifier" enum:"literal,re2"`
	Pattern         *string `json:"pattern,omitempty" lint:"secret" minLength:"1" maxLength:"500"`
	Reason          string  `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters"`
}

// LintAllowUpdateOut acknowledges the change (at most 200 bytes).
type LintAllowUpdateOut struct {
	Allow    LintRuleAck `json:"allow"`
	EventSeq int64       `json:"event_seq"`
}

// LintAllowRemoveIn removes an allow entry: marked removed, never deleted.
type LintAllowRemoveIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	ID   string `path:"id" lint:"identifier" pattern:"^la_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The entry's id" example:"la_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body LintAllowRemoveBody
}

// LintAllowRemoveBody names the entry's version and why.
type LintAllowRemoveBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The entry's version as last read; required (428 without it)" example:"1"`
	Reason          string `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why; at most 200 characters"`
}

// LintAllowRemoveOut acknowledges the removal (at most 200 bytes).
type LintAllowRemoveOut struct {
	Allow    LintRuleAck `json:"allow"`
	EventSeq int64       `json:"event_seq"`
}
