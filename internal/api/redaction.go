package api

// Redaction (design 12; appendix D6; slice 4 plan, section 4 and rulings
// 9 and 10): an admin, on the web, replaces stored text or a file with a
// marker everywhere Baton keeps it, decision answers and the entries
// copied from them included, with the hash chain still verifying. The
// plan, a read, lists every place each target is kept, other occurrences
// of the same text, and what each registered observer reports; the apply,
// with the plan's as_of_seq, does it in one command and records
// redaction.applied. A file's redaction removes its bytes and thumbnails
// and makes its filename and metadata the marker; text citing it keeps its
// words and shows "Redacted" in the picture's place.

// The limits of redaction (slice 4 plan, sections 4 and 5).
const (
	// RedactionTargetsMax is the most targets one redaction takes.
	RedactionTargetsMax = 50
	// RedactionPlanMax is redaction.plan's answer and RedactionAckMax the
	// apply's, in bytes; RedactionPlacesMax the places, and
	// RedactionObserversMax the observer lines, either lists before
	// counts.
	RedactionPlanMax      = 8 << 10
	RedactionAckMax       = 1 << 10
	RedactionPlacesMax    = 20
	RedactionObserversMax = 5
	// RedactionRulesMax is the most lint rules, and the most allow entries,
	// redaction.plan and redaction.apply name.
	RedactionRulesMax = 5
	// RedactionMarkerMax is the most bytes a marker takes: no response
	// grows by more when text becomes one.
	RedactionMarkerMax = 120
	// RedactionOccurrenceMin is the shortest text the plan looks for
	// elsewhere, in characters.
	RedactionOccurrenceMin = 16
)

// RedactionTarget is one thing to redact: a stored object's field, or a
// span of it (from lint.scan's offsets), or an attachment's file.
type RedactionTarget struct {
	Object string `json:"object" lint:"identifier" enum:"ticket,summary,entry,decision,decision_answer,leaning,item,link,wait,attachment,template_version,proposal,template,lint_rule,lint_allow,claim,saved_view,document_version,document_comment,document_ask" doc:"The kind of object: a template once retired, a lint rule or allow entry once removed; a document's title is its ticket's; a leaning's line, a decision's or an approval's, or a decision leaning's other (its own words)" example:"entry"`
	ID     string `json:"id" lint:"identifier" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Its id or key" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Field is the field to redact; for an attachment, content (its bytes,
	// filename and metadata), filename, meta or linted_inside.
	Field string `json:"field" lint:"identifier" pattern:"^[a-z_][a-z0-9_]{0,39}(\\[[0-9]{1,3}\\])?(\\.[a-z_][a-z0-9_]{0,39}(\\[[0-9]{1,3}\\])?){0,7}$" doc:"The field, such as body, comment or options[1].images[2].caption; an attachment's content, filename, meta or linted_inside" example:"body"`
	// Span is a part of the field, in characters from lint.scan's
	// offsets; the field whole without it.
	Span []int `json:"span,omitempty" minItems:"2" maxItems:"2" doc:"Start and end, in characters; the whole field without it"`
	// EarlierOnly leaves the field's text now as it is: only the events
	// holding its earlier values that the apply's events tick change
	// (R160's B1-Q1).
	EarlierOnly bool `json:"earlier_only,omitempty" doc:"Leave the field's text now as it is and redact only its earlier values, the events ticked in events; not for an attachment"`
}

// RedactionPlace is one place a target is kept: a row's column, an event's
// payload, a copy, a stored response, or a file.
type RedactionPlace struct {
	Kind   string `json:"kind" enum:"row,event,copy,response,file,thumbnail" doc:"Where it is kept" example:"event"`
	Object string `json:"object" example:"decision_answer"`
	ID     string `json:"id,omitempty"`
	Ticket string `json:"ticket,omitempty" example:"PA-7"`
	Field  string `json:"field,omitempty" example:"comment"`
	Seq    int64  `json:"seq,omitempty" doc:"An event's sequence number"`
}

// RedactionOccurrence is other text that holds 16 or more characters of a
// target's, or an item made of a target entry, which the plan offers to add: a row's field, which the apply
// takes as a target, or an event's payload (seq), which it takes in events.
// An event whose object's row still holds the words names that row's
// fields in needs: the apply takes the event only with each of them among
// the targets, so no event becomes the marker while its row keeps the
// text. An event of an object no redaction changes (a lint rule, an allow
// entry, the workspace's config, a member, a template's reason for
// retiring) whose current value still holds the words names it in
// edit_first: the apply refuses the event until the object is edited, and
// then takes it, its earlier values made the marker.
type RedactionOccurrence struct {
	Object string `json:"object" doc:"The object, or for an event's payload the event's object" example:"entry"`
	ID     string `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket string `json:"ticket,omitempty" doc:"The ticket, decision or proposal it is on" example:"PA-7"`
	Field  string `json:"field" doc:"The field, or the place in an event's payload" example:"body"`
	Span   []int  `json:"span" doc:"Start and end, in characters"`
	Seq    int64  `json:"seq,omitempty" doc:"An event's sequence number, for text in an event's payload: send it in the apply's events"`
	// Rule tells what a place of the lint is, which its id doesn't.
	Rule string `json:"rule,omitempty" doc:"For a place of a lint rule, its name; for one of an allow entry, or of an agent's request for one (object proposal), the rule it lets its text pass" example:"email"`
	// Open says that what it is on is still to be decided.
	Open bool `json:"open,omitempty" doc:"For an agent's request (object proposal): it still waits to be decided, and once its body is redacted it can only be denied"`
	// Needs are, for an event, its object's fields that still hold the
	// words: targets the apply requires beside the event.
	Needs []RedactionTarget `json:"needs,omitempty" doc:"For an event whose object's row still holds the words: the targets to send with it"`
	// EditFirst are, for an event of an object no redaction changes, its
	// fields whose current value still holds the words.
	EditFirst []RedactionHold `json:"edit_first,omitempty" doc:"For an event of an object no redaction changes whose current value still holds the words: edit it first; the apply refuses the event until then"`
}

// RedactionHold is a field of an object no redaction changes whose current
// value holds an event's words, named as its own operations name it.
type RedactionHold struct {
	Object string `json:"object" enum:"lint_rule,lint_allow,config,member" doc:"The kind of object: a lint rule or allow entry while active" example:"lint_rule"`
	ID     string `json:"id" doc:"Its id, the workspace's key or a member's handle" example:"lr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Field  string `json:"field" enum:"rule,pattern,reason,config,handle,roles" doc:"The field that holds the words" example:"reason"`
}

// RedactionEarlier is an event of a target's object whose payload holds an
// earlier value of the target's field: other text at the field's place,
// such as a title before an edit (R160). The admin ticks it, and the apply
// takes its seq in events and makes its payload the marker.
type RedactionEarlier struct {
	Target    int    `json:"target" doc:"The target's index in targets"`
	Seq       int64  `json:"seq" doc:"The event's sequence number, to send in the apply's events"`
	Type      string `json:"type" example:"ticket.created"`
	At        int64  `json:"at" doc:"When, in UTC milliseconds"`
	Place     string `json:"place" doc:"The field's place in the event's payload" example:"title"`
	Excerpt   string `json:"excerpt" doc:"The earlier value's start, at most 80 bytes as sent, so the admin can tell it"`
	Truncated bool   `json:"truncated,omitempty" doc:"The excerpt is cut"`
}

// RedactionCounts count what a redaction changes, by kind.
type RedactionCounts struct {
	Rows      int `json:"rows"`
	Events    int `json:"events"`
	Copies    int `json:"copies" doc:"Decision entries copied from an answer"`
	Responses int `json:"responses" doc:"Stored idempotency responses emptied"`
	Files     int `json:"files" doc:"Files whose bytes and thumbnails are deleted"`
	Pictures  int `json:"pictures" doc:"Decision pictures that show Redacted in place"`
}

// redaction.plan

// RedactionPlanIn previews a redaction in a workspace, storing nothing: a
// read sent with a body.
type RedactionPlanIn struct {
	WS   string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body RedactionPlanBody
}

// RedactionPlanBody names the targets.
type RedactionPlanBody struct {
	Targets []RedactionTarget `json:"targets" minItems:"1" maxItems:"50" doc:"1 to 50 targets"`
}

// RedactionPlanOut is the plan (at most 8 KB): 20 places and 5 observer
// lines, then counts; the other occurrences to add; the events holding a
// target's earlier values, to tick; and the sequence number the apply
// sends.
type RedactionPlanOut struct {
	Places      []RedactionPlace      `json:"places" doc:"At most 20 places, then counts"`
	Counts      RedactionCounts       `json:"counts"`
	Occurrences []RedactionOccurrence `json:"occurrences" doc:"At most 20 other places: first the items made of a target entry, then the removed lint rules and allow entries, and the agents' requests for an allow entry, decided or not, whose pattern holds words of a target's text, then those holding 16 or more of the same characters"`
	// OccurrencesCount counts them all.
	OccurrencesCount int `json:"occurrences_count"`
	// Observers are what each registered observer reports it would do
	// (redact.Observe).
	Observers []string `json:"observers" doc:"At most 5 lines, from what keeps copies outside Baton"`
	// Earlier are the events holding a target's earlier values, which the
	// admin ticks to redact too (R160).
	Earlier      []RedactionEarlier `json:"earlier" doc:"At most 20 events holding an earlier value of a target's field, to tick"`
	EarlierCount int                `json:"earlier_count" doc:"Every such event"`
	// LintRules and LintAllow are named, never quoted, as in RedactionAck.
	LintRules      []string         `json:"lint_rules,omitempty" doc:"The ids of active lint rules, at most 5, whose own pattern holds words of a target's text as it is now: a redaction leaves them as they are" example:"partner-name"`
	LintRulesCount int              `json:"lint_rules_count,omitempty" doc:"How many were found; absent for none"`
	LintAllow      []RedactionAllow `json:"lint_allow,omitempty" doc:"The active allow entries, at most 5, whose own pattern holds such words: a redaction leaves them as they are"`
	LintAllowCount int              `json:"lint_allow_count,omitempty" doc:"How many were found; absent for none"`
	AsOfSeq        int64            `json:"as_of_seq" doc:"Send it with the apply: events after it are checked again"`
	OldText        RedactionOldText `json:"old_text" doc:"What becomes of the old text in the database's own files after an apply"`
}

// RedactionAllow names an allow entry that holds redacted words: by its id
// and the rule it lets its text pass, never by that text.
type RedactionAllow struct {
	ID   string `json:"id" example:"la_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Rule string `json:"rule" doc:"The rule it lets its text pass" example:"email"`
}

// The states of RedactionOldText.
const (
	OldTextSoon    = "soon"
	OldTextByHand  = "by_hand"
	OldTextNoSpace = "no_space"
	OldTextFailing = "failing"
	OldTextServer  = "server"
)

// RedactionOldText says what becomes of the text a redaction took out, in
// the database's own files, where a deleted text otherwise stays until
// another takes its place. It is never said to be gone before it is: a
// redaction counts in not_cleared until then, and again once an edit of a
// lint rule leaves a pattern there that may have held its words.
type RedactionOldText struct {
	State      string `json:"state" enum:"soon,by_hand,no_space,failing,server" doc:"soon: Baton clears its database file, usually within a minute, and a save meanwhile waits a moment; by_hand: the file is so large that saves would wait too long, so it stays there until the person who runs the server stops it and runs the command that admin.storage gives; no_space: it is cleared once the disk has room for that, and admin.storage says how much; failing: clearing it has failed since failing_since, and Baton goes on trying, after an hour or so at the longest, or the person who runs the server clears it as with by_hand; server: on PostgreSQL, whose files and log (pg_wal) keep the text for a time that Baton neither shortens nor knows"`
	NotCleared *int   `json:"not_cleared,omitempty" doc:"The workspace's redactions whose old text may still be in the database's files; absent on PostgreSQL, where Baton cannot tell"`
	RuleEdits  int    `json:"rule_edits,omitempty" doc:"How many of not_cleared were cleared before, and count again since the pattern of a lint rule or allow entry was edited: the old pattern, which may have held redacted words, is still in the files; absent for none"`
	// FailingSince is absent with every other state.
	FailingSince int64 `json:"failing_since,omitempty" doc:"With failing: since when no clear has succeeded, in UTC milliseconds"`
}

// redaction.apply

// RedactionApplyIn applies a redaction in a workspace, as one of its admins
// on the web.
type RedactionApplyIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body RedactionApplyBody
}

// RedactionApplyBody names the targets, why, and the plan's as_of_seq.
type RedactionApplyBody struct {
	IdempotencyKey string            `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Targets        []RedactionTarget `json:"targets" minItems:"1" maxItems:"50" doc:"1 to 50 targets (422 redaction_too_large past them)"`
	Reason         string            `json:"reason" lint:"text" minLength:"1" maxLength:"200" doc:"Why: at most 200 characters, which the marker carries cut to keep it within 120 bytes" example:"token in screenshot"`
	AsOfSeq        int64             `json:"as_of_seq" minimum:"0" doc:"The plan's as_of_seq"`
	// Events are the events the admin ticked: each one the plan lists
	// under earlier, or among the occurrences with a seq.
	Events []int64 `json:"events,omitempty" maxItems:"200" doc:"Events to make the marker too, each listed by the plan under earlier or as an occurrence (422 invalid_reference otherwise)"`
}

// RedactionApplyOut acknowledges the redaction (at most 1 KB): its id,
// the marker, what it changed, and what the observers report.
type RedactionApplyOut struct {
	Redaction RedactionAck `json:"redaction"`
	EventSeq  int64        `json:"event_seq"`
}

// RedactionAck is a redaction, in its acknowledgement.
type RedactionAck struct {
	ID        string          `json:"id" example:"rd_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Marker    string          `json:"marker" doc:"What now stands in each place" example:"redacted by lead, 12 Oct: token in screenshot"`
	Counts    RedactionCounts `json:"counts"`
	Observers []string        `json:"observers,omitempty" doc:"At most 5 lines, from what keeps copies outside Baton"`
	// OldText counts this redaction too: nothing is cleared before the answer.
	OldText RedactionOldText `json:"old_text" doc:"What becomes of the old text in the database's own files: this redaction is not cleared yet"`
	// LintRules are named, never quoted: a pattern may be confidential.
	LintRules      []string `json:"lint_rules,omitempty" doc:"The ids of active lint rules, at most 5, whose own pattern holds words this redaction took out, so the database keeps them there. Change such a rule's pattern to be rid of them: the old one then leaves the database's files as a redaction's text does, and its events keep only its pattern_hash, which can confirm a guess. A removed rule keeps its pattern" example:"partner-name"`
	LintRulesCount int      `json:"lint_rules_count,omitempty" doc:"How many were found; absent for none. Looking for them in very long texts stops after a second"`
	// LintAllow are named as LintRules are; the lint_allow reads show their text.
	LintAllow      []RedactionAllow `json:"lint_allow,omitempty" doc:"The active allow entries, at most 5, whose own pattern holds words this redaction took out, so members still read them in lint_allow.list. Change such an entry's pattern to be rid of them, as a lint rule's; a removed entry keeps its pattern"`
	LintAllowCount int              `json:"lint_allow_count,omitempty" doc:"How many were found, within the same second; absent for none"`
}
