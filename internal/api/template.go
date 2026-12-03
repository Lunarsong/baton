package api

// Templates (design 5; appendix E2 and E7; slice 4 plan, section 2 and
// rulings 11, 12 and 29): versioned forms for tickets, entries and
// decisions, with typed fields and markdown sections. A template is a key
// with an active version; versions are insert-only. Baton's seeds are
// version 0 of each. Human members edit, activate and retire templates on
// the web (admins only where the config says so); an agent proposes a
// version, for a human to approve. A ticket, entry or decision created
// from a template has its required fields and sections checked and the
// version recorded; a ticket from a template with a checklist field gets
// its items, each with what done means (F7).

// The limits of templates (appendix C1 and C2; slice 4 plan, section 5;
// R157). template.get returns a version whole, never cut, so a version's
// own limits hold it within TemplateGetMax in every script: each value's
// limit below, and TemplateBodyMax over the whole.
const (
	// TemplateFieldsMax and TemplateSectionsMax are the most fields and
	// sections a version has; TemplateGetMax is template.get's answer, in
	// bytes; TemplateRowMax a list row's.
	TemplateFieldsMax   = 12
	TemplateSectionsMax = 8
	TemplateGetMax      = 16 << 10
	TemplateRowMax      = 360
	// TemplateValuesMax is the most values an enum field lists, and
	// TemplateColumnsMax the most columns a table field names, as the
	// config's tables do.
	TemplateValuesMax  = 16
	TemplateColumnsMax = 20
	// TemplateDocMax, TemplateHintMax and TemplateHeadingMax are a field's
	// doc, a section's hint and its heading, in characters.
	TemplateDocMax     = 120
	TemplateHintMax    = 240
	TemplateHeadingMax = 80
	// TemplateChecklistMax is the most items a checklist field seeds;
	// TemplateItemTextMax and TemplateDoneWhenMax an item's text and what
	// done means, in characters.
	TemplateChecklistMax = 10
	TemplateItemTextMax  = 120
	TemplateDoneWhenMax  = 160
	// TemplateBodyMax is the most bytes a version's fields and sections
	// take as template.get sends them, each doc, item text, done_when,
	// heading and hint counted at a redaction marker's size at least, so a
	// redacted version fits too (422 template_invalid past it). With
	// template.get's other members at their limits, 1,355 bytes, the
	// answer stays within TemplateGetMax.
	TemplateBodyMax = 14 << 10
)

// The kinds of object a template makes.
const (
	TemplateTicket   = "ticket"
	TemplateEntry    = "entry"
	TemplateDecision = "decision"
)

// The field types a template adds to the config's (ruling 11).
const (
	FieldNumber    = "number"
	FieldChecklist = "checklist"
)

// TemplateField is one of a version's typed fields: the config's field
// shape (text, revision, table, enum or url), plus number and checklist,
// required and immutable. A field named as a config field must match it.
type TemplateField struct {
	Name       string         `json:"name" lint:"text" minLength:"1" maxLength:"40" doc:"The field's name; one named as a config field must match it" example:"environment"`
	Type       string         `json:"type" lint:"identifier" enum:"text,revision,table,enum,url,reference,number,checklist" doc:"text, revision, table, enum, url, reference, number or checklist" example:"text"`
	Max        int            `json:"max,omitempty" minimum:"1" maximum:"16384" doc:"A text field's limit, in characters"`
	Columns    []string       `json:"columns,omitempty" lint:"text" maxItems:"20" minLength:"1" maxLength:"40" doc:"A table's columns: at most 20, only on a table"`
	Values     []string       `json:"values,omitempty" lint:"text" maxItems:"16" minLength:"1" maxLength:"40" doc:"An enum's values: at most 16, only on an enum"`
	WritableBy string         `json:"writable_by,omitempty" lint:"identifier" enum:"human" doc:"human makes the field human-only (appendix E4)"`
	Required   bool           `json:"required,omitempty" doc:"A create from the template without it is refused (422 required_fields_missing)"`
	Immutable  bool           `json:"immutable,omitempty" doc:"Once set it never changes (422 field_immutable)"`
	Doc        string         `json:"doc,omitempty" lint:"text" maxLength:"120" doc:"What to write; at most 120 characters"`
	Items      []TemplateItem `json:"items,omitempty" maxItems:"10" doc:"A checklist's items, at most 10, which a ticket from the template gets"`
}

// TemplateItem is one item a checklist field seeds: its text and what done
// means (F7).
type TemplateItem struct {
	Text     string `json:"text" lint:"text" minLength:"1" maxLength:"120" doc:"At most 120 characters" example:"Reproduce on the checkout page"`
	DoneWhen string `json:"done_when,omitempty" lint:"text" maxLength:"160" doc:"What done means; at most 160 characters" example:"A failing test names the cause"`
}

// TemplateSection is one of a version's markdown sections: a ## heading
// in a ticket's notes or an entry's or decision's body. A required one is
// non-blank.
type TemplateSection struct {
	Heading  string `json:"heading" lint:"text" minLength:"1" maxLength:"80" doc:"The ## heading, without its marks; at most 80 characters" example:"Steps to reproduce"`
	Required bool   `json:"required,omitempty" doc:"A create from the template with it blank is refused (422 required_fields_missing, section: paths)"`
	Hint     string `json:"hint,omitempty" lint:"text" maxLength:"240" doc:"What to write under it; at most 240 characters"`
}

// TemplateRow is one template in a list: at most 360 bytes.
type TemplateRow struct {
	Key           string `json:"key" example:"bug-report"`
	TargetKind    string `json:"target_kind" enum:"ticket,entry,decision"`
	Target        string `json:"target,omitempty" doc:"The ticket or entry type it makes" example:"bug"`
	ActiveVersion int    `json:"active_version" doc:"0 for a seed not yet edited"`
	Latest        int    `json:"latest" doc:"Its newest version"`
	State         string `json:"state" enum:"active,retired"`
	Seed          bool   `json:"seed,omitempty" doc:"One of Baton's seeds"`
	Fields        int    `json:"fields" doc:"How many fields its active version has"`
	Sections      int    `json:"sections" doc:"How many sections its active version has"`
	Proposed      int    `json:"proposed,omitempty" doc:"Versions proposed and waiting"`
	// Changed is its last change, its template's newest event: when and
	// by whom.
	Changed   *Changed `json:"changed,omitempty" doc:"Its last change, when and by whom; absent for a seed nobody has changed"`
	Truncated bool     `json:"truncated,omitempty"`
}

// TemplateView is one version of a template, whole: at most 16 KB, which
// TemplateBodyMax holds.
type TemplateView struct {
	ID            string            `json:"id,omitempty" doc:"The version's id, which a redaction names; absent for a seed" example:"tv_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Key           string            `json:"key" example:"bug-report"`
	Version       int               `json:"version" doc:"0 for a seed"`
	ActiveVersion int               `json:"active_version"`
	State         string            `json:"state" enum:"active,retired,proposed,superseded" doc:"This version's state: active, retired, proposed or superseded"`
	TargetKind    string            `json:"target_kind" enum:"ticket,entry,decision"`
	Target        string            `json:"target,omitempty" example:"bug"`
	Fields        []TemplateField   `json:"fields"`
	Sections      []TemplateSection `json:"sections"`
	BodyHash      string            `json:"body_hash" doc:"The SHA-256 of its fields and sections as written"`
	Proposal      string            `json:"proposal,omitempty" doc:"The proposal it came from" example:"PA-P7"`
	Created       *Changed          `json:"created,omitempty" doc:"Absent for a seed"`
	Activated     *Changed          `json:"activated,omitempty"`
	Versions      int               `json:"versions" doc:"How many versions the template has"`
	Seed          bool              `json:"seed,omitempty" doc:"Version 0, one of Baton's seeds"`
	// RowVersion is the template's own version, which template.activate
	// and template.retire send as expected_version.
	RowVersion int64 `json:"row_version" doc:"The template's own version, which activate and retire send as expected_version"`
}

// TemplateAck names a template version in an acknowledgement.
type TemplateAck struct {
	Key           string `json:"key" example:"bug-report"`
	Version       int    `json:"version"`
	ActiveVersion int    `json:"active_version"`
	State         string `json:"state" enum:"active,retired"`
	RowVersion    int64  `json:"row_version" doc:"The template's own version, which activate and retire send as expected_version"`
}

// template.list

// TemplateListIn lists a workspace's templates, its seeds included.
type TemplateListIn struct {
	WS         string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	TargetKind string `query:"target_kind" enum:"ticket,entry,decision" doc:"Only templates for this kind"`
	State      string `query:"state" enum:"active,retired,all" default:"active" doc:"Active ones by default"`
	Cursor     string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit      int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB"`
}

// TemplateListOut is one page.
type TemplateListOut struct {
	Templates  []TemplateRow `json:"templates"`
	NextCursor string        `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int           `json:"total"`
	AsOfSeq    int64         `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// template.get

// TemplateGetIn reads a template's active version, or the one named.
type TemplateGetIn struct {
	WS      string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Key     string `path:"key" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The template's key" example:"bug-report"`
	Version string `query:"version" pattern:"^(0|[1-9][0-9]{0,8})$" doc:"This version, 0 for a seed's; the active one when absent" example:"2"`
}

// TemplateGetOut is the version, whole.
type TemplateGetOut struct {
	Template TemplateView `json:"template"`
	AsOfSeq  int64        `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// template.edit

// TemplateEditIn writes a template's next version, or a new template's
// first; with activate, it becomes the active one. An agent may propose
// it (template.propose), for a human to approve.
type TemplateEditIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Key  string `path:"key" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The template's key: lower-case letters, digits and -, at most 40" example:"bug-report"`
	Body TemplateEditBody
}

// TemplateEditBody is the version: what it makes, its fields and its
// sections.
type TemplateEditBody struct {
	IdempotencyKey string            `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Proposal       string            `json:"proposal,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$" doc:"Approves this proposal: the body must be the one proposed (422 proposal_mismatch)" example:"PA-P7"`
	TargetKind     string            `json:"target_kind" lint:"identifier" enum:"ticket,entry,decision" doc:"What it makes: a ticket, an entry or a decision" example:"ticket"`
	Target         string            `json:"target,omitempty" lint:"text" maxLength:"40" doc:"The ticket or entry type it makes, one of the config's" example:"bug"`
	Fields         []TemplateField   `json:"fields" maxItems:"12" doc:"At most 12 fields"`
	Sections       []TemplateSection `json:"sections" maxItems:"8" doc:"At most 8 sections; the fields and sections take at most 14 KB as template.get sends them (422 template_invalid)"`
	Activate       bool              `json:"activate,omitempty" doc:"Make it the active version"`
}

// TemplateEditOut acknowledges the version (at most 200 bytes).
type TemplateEditOut struct {
	Template TemplateAck `json:"template"`
	EventSeq int64       `json:"event_seq"`
}

// ProposalKey and ProposalBody make template.edit proposable
// (registry.ProposalInput).
func (in *TemplateEditIn) ProposalKey() string { return in.Body.Proposal }

func (in *TemplateEditIn) ProposalBody() any {
	b := in.Body
	b.Proposal, b.IdempotencyKey = "", ""
	return b
}

// template.activate and template.retire

// TemplateActivateIn makes a version the active one.
type TemplateActivateIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Key  string `path:"key" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The template's key" example:"bug-report"`
	Body TemplateActivateBody
}

// TemplateActivateBody names the template's version as read and the
// version to activate.
type TemplateActivateBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The template's version as last read; required (428 without it)" example:"1"`
	Version         int    `json:"version" minimum:"0" doc:"The version to make active" example:"2"`
}

// TemplateActivateOut acknowledges it (at most 200 bytes).
type TemplateActivateOut struct {
	Template TemplateAck `json:"template"`
	EventSeq int64       `json:"event_seq"`
}

// TemplateRetireIn retires a template: nothing more is created from it,
// and what was keeps its recorded version.
type TemplateRetireIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Key  string `path:"key" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The template's key" example:"bug-report"`
	Body TemplateRetireBody
}

// TemplateRetireBody names the template's version as read and why.
type TemplateRetireBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The template's version as last read; required (428 without it)" example:"1"`
	Reason          string `json:"reason,omitempty" lint:"text" maxLength:"200" doc:"Why; at most 200 characters"`
}

// TemplateRetireOut acknowledges it (at most 200 bytes).
type TemplateRetireOut struct {
	Template TemplateAck `json:"template"`
	EventSeq int64       `json:"event_seq"`
}

// template.propose

// TemplateProposeIn proposes a template's next version, as
// proposal.create of template.edit: one queue and one approval path
// (appendix A2).
type TemplateProposeIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Key  string `path:"key" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"The template's key" example:"bug-report"`
	Body TemplateProposeBody
}

// TemplateProposeBody is the version proposed, as template.edit takes it,
// and why. It answers as proposal.create does.
type TemplateProposeBody struct {
	IdempotencyKey string            `json:"idempotency_key" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required: a stable key naming the template and the intent" example:"PA:template:bug-report-v2"`
	TargetKind     string            `json:"target_kind" lint:"identifier" enum:"ticket,entry,decision" doc:"What it makes: a ticket, an entry or a decision" example:"ticket"`
	Target         string            `json:"target,omitempty" lint:"text" maxLength:"40" doc:"The ticket or entry type it makes" example:"bug"`
	Fields         []TemplateField   `json:"fields" maxItems:"12" doc:"At most 12 fields"`
	Sections       []TemplateSection `json:"sections" maxItems:"8" doc:"At most 8 sections; the fields and sections take at most 14 KB as template.get sends them (422 template_invalid)"`
	Activate       bool              `json:"activate,omitempty" doc:"Make it the active version once approved"`
	Reason         string            `json:"reason" lint:"text" minLength:"1" maxLength:"300" doc:"Why, for the human who approves it; at most 300 characters"`
}
