package api

import (
	"baton/internal/problem"
	"baton/internal/registry"
)

// Decision requests (design 8; appendix A2, A6; slice 2b plan, section 2).
// Any actor raises a question with 2 to 6 options, a recommendation and a
// default; the tickets it blocks get decision waits. A human answers on a
// card, alone or in a batch; agents answer only what the effective
// authority allows. Answers are insert-only, and a human's words are
// stored and returned byte for byte. Every operation on /v1/decisions/{key}
// locks or reads the workspace of the key's prefix (ruling R40), and a
// caller outside it, or a malformed key, gets the 404 of an unknown
// decision. Decision writes are acknowledged in at most 512 bytes (ruling
// R44), whose lists give 5 keys and a count.

// The decision states (appendix E2).
const (
	DecisionOpen      = "open"
	DecisionDelegated = "delegated"
	DecisionAnswered  = "answered"
	DecisionDefaulted = "defaulted"
	DecisionWithdrawn = "withdrawn"
	DecisionMoot      = "moot"
)

// The ratification markers (appendix E2, A6).
const (
	RatificationPending    = "pending"
	RatificationRatified   = "ratified"
	RatificationOverridden = "overridden"
	RatificationStood      = "stood"
)

// The answer kinds (design 8). default is the deadline job's only.
const (
	AnswerOption   = "option"
	AnswerChange   = "change"
	AnswerOther    = "other"
	AnswerDelegate = "delegate"
	AnswerFinal    = "final"
	AnswerRatify   = "ratify"
	AnswerOverride = "override"
	AnswerDefault  = "default"
)

// The urgencies (slice 2b plan, ruling 7) and what happens at a deadline
// (design 8).
const (
	UrgencyLow    = "low"
	UrgencyNormal = "normal"
	UrgencyHigh   = "high"
	UrgencyUrgent = "urgent"

	OnDeadlineApplyDefault = "apply_default"
	OnDeadlineEscalate     = "escalate"
	OnDeadlineKeepWaiting  = "keep_waiting"
)

// The wait kind and states slice 2b writes (appendix E2, A5); 2c adds the
// other kinds.
const (
	WaitKindDecision = "decision"
	WaitOpen         = "open"
	WaitSatisfied    = "satisfied"
	WaitCancelled    = "cancelled"
)

// The decision entry states beyond 2a's: a decision entry is current,
// superseded (by a later decision), overridden or reclassified (slice 2b
// plan, section 3).
const (
	EntryOverridden   = "overridden"
	EntryReclassified = "reclassified"
)

// The limits of slice 2b (appendix C1; slice 2b plan, rulings 7 and R44 to
// R46).
const (
	// DecisionTextMax is the limit of an answer's text, comment and
	// reasoning and of a request's context: 4,096 bytes of UTF-8, counted
	// by the server (413 too_large).
	DecisionTextMax = 4096
	// DecisionReasonMax is the limit of a reason (a recommendation's, a
	// withdrawal's), in characters.
	DecisionReasonMax = 300
	// DecisionBlocksMax is the most tickets a request blocks.
	DecisionBlocksMax = 20
	// DecisionAckMax is a decision write's acknowledgement budget, in
	// bytes (ruling R44); its lists give DecisionAckListMax keys and a
	// count.
	DecisionAckMax     = 512
	DecisionAckListMax = 5
	// DecisionCardMax is decision.get?view=card's budget, in bytes.
	DecisionCardMax = 8192
	// DecisionRowMax and DecisionSearchRowMax are decision.list's row
	// budgets, in bytes, without and with q.
	DecisionRowMax       = 400
	DecisionSearchRowMax = 1024
	// DecisionBatchReplyMax is a batch reply's budget, in bytes.
	DecisionBatchReplyMax = 80 * 1024
	// DecisionTakeMs is how long decision.take marks a decision as being
	// answered: 15 minutes (ruling R46).
	DecisionTakeMs = 15 * 60 * 1000
)

// DecisionOption is one of a request's 2 to 6 options (appendix C1): its
// key, label, explanation and trade-off.
type DecisionOption struct {
	Key         string `json:"key" lint:"identifier" pattern:"^[A-Za-z0-9]{1,8}$" doc:"The option's key, unique in the request: at most 8 letters or digits" example:"A"`
	Label       string `json:"label" lint:"text" minLength:"1" maxLength:"80" doc:"At most 80 characters" example:"Discount first"`
	Explanation string `json:"explanation,omitempty" lint:"text" maxLength:"300" doc:"What the option means; at most 300 characters" example:"Code, then gift card."`
	TradeOff    string `json:"trade_off,omitempty" lint:"text" maxLength:"200" doc:"What it costs; at most 200 characters" example:"Matches the terms page"`
	// Look names one of the decision's looks that shows this option: a
	// visual choice's place in a mock-up (ruling 33).
	Look *OptionLook `json:"look,omitempty" doc:"The look that shows this option, and its place in it"`
	// Images are the option's pictures, shown inside its card under its
	// text, in this order (R132, R133; slice 4 plan, section 2), and the
	// rule that lets a person compare the options (R203).
	Images []DecisionImage `json:"images,omitempty" maxItems:"8" doc:"At most 8 pictures, shown inside the option's card in this order. They show this option alone; give every option the same views, and one with nothing new a picture of the current state"`
	// Truncated marks an option cut in a card (view=card): its explanation
	// to 150 characters.
	Truncated bool `json:"truncated,omitempty" doc:"Cut in a card; decision.get without view returns it whole"`
}

// DecisionOptionView is an option as a read shows it: as it was raised,
// and, in a card, how many of its pictures the card left out, so the strip
// shows them as "+n".
type DecisionOptionView struct {
	DecisionOption
	// ImagesOmitted counts the pictures a card cut: it carries at most the
	// first five, and fewer when its budget is spent (view=card).
	ImagesOmitted int `json:"images_omitted,omitempty" doc:"Pictures a card cut: decision.get without view returns them"`
}

// The looks of a decision (R127; slice 2c plan, ruling 33): what an asker
// links for a person to look at before answering, each a web address with
// its kind and label. A card keeps them before the evidence and counts
// any its budget cuts under looks_omitted; they stay once the decision is
// answered. Nothing is answered from a look.

// The look kinds.
const (
	LookDesign      = "design"
	LookPage        = "page"
	LookPullRequest = "pull_request"
)

// DecisionLooksMax is the most looks a decision has.
const DecisionLooksMax = 4

// DecisionLookWhyMax is the most characters of a look's why.
const DecisionLookWhyMax = 160

// DecisionLook is one look: its address, label and kind, why to look at it
// (R467), and a picture of it. An address with user information in it (https://name@host/) is
// refused (422 invalid_reference), so a label cannot pass off one place as
// another.
type DecisionLook struct {
	URL   string `json:"url" lint:"text" minLength:"1" maxLength:"1000" pattern:"^https?://[!-~]+$" doc:"http or https, at most 1,000 characters, with no user information" example:"https://design.example.org/checkout/v3"`
	Label string `json:"label" lint:"text" minLength:"1" maxLength:"80" doc:"At most 80 characters" example:"Checkout mock-up v3"`
	// Why is shown under the label, in full.
	Why  string `json:"why,omitempty" lint:"text" minLength:"1" maxLength:"160" doc:"Why look at it before answering: what it shows that helps the choice; at most 160 characters" example:"Shows where the discount code goes in each option"`
	Kind string `json:"kind" lint:"identifier" enum:"design,page,pull_request" doc:"design (a mock-up), page or pull_request" example:"design"`
	// Image is a picture of the look, shown on its tile in place of its
	// kind's icon (slice 4 plan, section 2; ruling 38).
	Image string `json:"image,omitempty" lint:"identifier" pattern:"^attachment:at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"A picture of it: attachment:at_…, an image on a ticket the decision blocks or is about" example:"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// The limits of a decision's pictures (R133; slice 4 plan, section 2 and
// rulings 17 to 19).
const (
	// DecisionOptionImagesMax is the most pictures on an option,
	// DecisionAnswerImagesMax on an answer, and DecisionContextImagesMax
	// in the context's markdown.
	DecisionOptionImagesMax  = 8
	DecisionAnswerImagesMax  = 4
	DecisionContextImagesMax = 8
	// DecisionCardImages are the pictures a card carries for each option,
	// the rest counted under images_omitted.
	DecisionCardImages = 5
	// DecisionCaptionMax is a caption's limit and DecisionAltMax an alt
	// text's, in characters.
	DecisionCaptionMax = 24
	DecisionAltMax     = 300
)

// DecisionImage is one picture on a decision: an image attachment of the
// workspace, on a ticket the decision blocks or is about (ruling 18),
// named attachment:at_…, with a caption naming the view and alt text.
// Without alt text a picture's is its caption with the option's label. A
// picture never answers anything (R53, R64).
type DecisionImage struct {
	Image   string `json:"image" lint:"identifier" pattern:"^attachment:at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"attachment:at_…: a PNG, JPEG, GIF or WebP on a ticket the decision blocks or is about" example:"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Caption string `json:"caption,omitempty" lint:"text" maxLength:"24" doc:"Names the view; at most 24 characters. Every option uses the same captions, in the same order" example:"On a desktop"`
	Alt     string `json:"alt,omitempty" lint:"text" maxLength:"300" doc:"Alt text; at most 300 characters; a card leaves it out"`
}

// OptionLook names the look that shows an option: its number among the
// decision's looks, from 1, and optionally a fragment of it, never an
// address (422 invalid_reference for a number naming no look).
type OptionLook struct {
	N        int    `json:"n" minimum:"1" maximum:"4" doc:"The look's number among the decision's looks, from 1" example:"1"`
	Fragment string `json:"fragment,omitempty" lint:"text" maxLength:"200" pattern:"^#[A-Za-z0-9._:/=&?-]{0,199}$" doc:"A place in the look: # and at most 199 more characters" example:"#steps"`
}

// DecisionRecommendation is the raiser's recommendation: an option and why.
type DecisionRecommendation struct {
	Option string `json:"option" lint:"identifier" pattern:"^[A-Za-z0-9]{1,8}$" doc:"The recommended option's key; never preselected on a card" example:"A"`
	Reason string `json:"reason,omitempty" lint:"text" maxLength:"300" doc:"Why; at most 300 characters" example:"Matches the terms; smallest change."`
}

// DecisionDefault is what happens if nobody answers by the deadline
// (design 8): apply_default applies the option, where the effective
// authority lets agents answer, and is stored as escalate otherwise;
// escalate re-addresses the request to the role's humans and the admins;
// keep_waiting changes nothing.
type DecisionDefault struct {
	Option     string `json:"option" lint:"identifier" pattern:"^[A-Za-z0-9]{1,8}$" doc:"The default option's key" example:"A"`
	Deadline   int64  `json:"deadline" minimum:"1" doc:"The deadline, in UTC milliseconds; at least the kind's min_deadline after the raise (422 deadline_too_soon)" example:"1791730800000"`
	OnDeadline string `json:"on_deadline" lint:"identifier" enum:"apply_default,escalate,keep_waiting" doc:"What happens at the deadline" example:"escalate"`
}

// DecisionRef names a decision in an acknowledgement.
type DecisionRef struct {
	Key   string `json:"key" example:"PA-D7"`
	Kind  string `json:"kind,omitempty" doc:"The kind stored, which may differ from the kind sent" example:"reversal"`
	State string `json:"state" enum:"open,delegated,answered,defaulted,withdrawn,moot"`
	// Version is the decision's version (appendix E3).
	Version      int64  `json:"version"`
	Ratification string `json:"ratification,omitempty" enum:"pending,ratified,overridden,stood" doc:"The ratification marker, when one is asked for"`
	RatifiedBy   string `json:"ratified_by,omitempty" doc:"Who ratifies it: a handle or role:<label>" example:"lead"`
	// SupersedesVersion is the superseded decision's version as at the
	// raise (appendix A6).
	SupersedesVersion int64 `json:"supersedes_version,omitempty" doc:"The superseded decision's version as at the raise"`
}

// WaitRef names a wait and its ticket in an acknowledgement.
type WaitRef struct {
	Ticket string `json:"ticket" example:"PA-42"`
	Wait   string `json:"wait" example:"w_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// EntryCreated names an entry an answer wrote, and its ticket.
type EntryCreated struct {
	Ticket string `json:"ticket" example:"PA-42"`
	Entry  string `json:"entry" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// AddresseesLive counts who could answer now (appendix A6): eligible
// humans, and live sessions holding the addressed role.
type AddresseesLive struct {
	Humans   int `json:"humans"`
	Sessions int `json:"sessions"`
}

// RaiseChange is a field the raise stored other than as sent: an agent's
// kind outside raise_rules taking agent_default_kind, a request
// superseding a human-backed decision stored as reversal, or apply_default
// stored as escalate where a default cannot apply (appendix A6).
type RaiseChange struct {
	Field  string `json:"field" enum:"kind,on_deadline"`
	Sent   string `json:"sent" example:"technical"`
	Stored string `json:"stored" example:"scope"`
	Why    string `json:"why" enum:"raise_rules,reversal,human_only" doc:"raise_rules, reversal (it supersedes a human-backed decision) or human_only (no default applies)"`
}

// decision.raise

// DecisionRaiseIn raises a decision request in a workspace. Agents must
// send an idempotency key (422 idempotency_key_required).
type DecisionRaiseIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body DecisionRaiseBody
}

// DecisionRaiseBody is the request (design 8): the question; 2 to 6
// options; the recommendation; the addressee and kind; and under fields
// the context, urgency, default with its deadline, evidence, the tickets
// it blocks, ratification and supersession. They travel as one fields
// object, as an entry's own fields do (ruling R41), so that a schema
// refusal of the whole body stays within its 1.5 KB envelope (appendix C2).
type DecisionRaiseBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the intent" example:"PA-42:decision:order"`
	// Kind selects the authority rule: one of the config's decision kinds
	// (422 invalid_reference otherwise). An agent's outside raise_rules
	// takes agent_default_kind, and a request superseding a human-backed
	// decision is stored as reversal, as the reply's changed says. The
	// kind's goes_to joins whom it asks (R407).
	Kind           string                 `json:"kind,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"The kind, selecting the authority rule; agent_default_kind when absent. Give each decision its kind: the kind's goes_to in the config (config.get, decision_kinds) adds the people and roles who decide it to whom it asks, and the warning goes_to_added names them; its weighs_in asks people and roles for a leaning, and weighs_in_added names them" example:"technical"`
	Question       string                 `json:"question" lint:"text" minLength:"1" maxLength:"300" doc:"One line under 300 characters, ending with \"?\"; the background and pictures go in fields.context" example:"With a discount code and a gift card, which applies first?"`
	Options        []DecisionOption       `json:"options" minItems:"2" maxItems:"6" doc:"2 to 6 options, keys unique"`
	Recommendation DecisionRecommendation `json:"recommendation" doc:"The raiser's recommendation"`
	// Addressee and Addressees name whom it asks (R406): each must be a
	// member (422 not_member); a human, any_human or role:owner among them
	// makes the request human-only whatever its kind. Addressee alone is a
	// list of one; beside Addressees it must be its first (400).
	Addressee  string               `json:"addressee,omitempty" lint:"identifier" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$" doc:"A member's handle, role:<label>, or any_human; the first of addressees when both are sent" example:"role:owner"`
	Addressees []string             `json:"addressees,omitempty" lint:"identifier" maxItems:"10" uniqueItems:"true" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$" doc:"Everyone it asks, at most 10, each a member's handle or role:<label>; the first answer settles it; any_human stands alone" example:"[\"lead\",\"role:designer\"]"`
	Fields     *DecisionRaiseFields `json:"fields,omitempty" doc:"The context, urgency, default, evidence, the tickets it blocks, ratification and supersession"`
}

// DecisionRaiseFields are a request's further fields.
type DecisionRaiseFields struct {
	// Context is at most 4,096 bytes of UTF-8 (413 too_large).
	Context  string           `json:"context,omitempty" lint:"text" maxLength:"4096" format:"markdown" doc:"Markdown; at most 4,096 bytes: the question's background, with its pictures"`
	Urgency  string           `json:"urgency,omitempty" lint:"identifier" enum:"low,normal,high,urgent" doc:"normal when absent"`
	Default  *DecisionDefault `json:"default,omitempty" doc:"The default and its deadline; without one the request waits"`
	Evidence []EvidenceRef    `json:"evidence,omitempty" maxItems:"10" doc:"At most 10 web addresses or entries"`
	// Blocks are the tickets it blocks, each getting a decision wait.
	Blocks               []string `json:"blocks,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"At most 20 ticket keys; each gets a decision wait" example:"[\"PA-42\"]"`
	RequiresRatification bool     `json:"requires_ratification,omitempty" doc:"The answer needs ratification by the kind's ratified_by"`
	// Supersedes names the decision this one replaces; UnrelatedTo the
	// answered human-backed decisions on its tickets it leaves in force
	// (422 supersedes_or_unrelated_required without one of them).
	Supersedes  string   `json:"supersedes,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"The decision this one replaces" example:"PA-D3"`
	UnrelatedTo []string `json:"unrelated_to,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"Decisions on its tickets it leaves in force" example:"[\"PA-D3\"]"`
	// UnrelatedToAll leaves in force every answered human-backed decision
	// in force on its tickets but the one supersedes names, without
	// listing them; the decision's unrelated_to then names each (R197).
	UnrelatedToAll bool `json:"unrelated_to_all,omitempty" doc:"Leaves in force every answered decision in force on its tickets but the one it supersedes; its unrelated_to then names each"`
	// About names the tickets the decision concerns, with no wait: its
	// answer is written on each (R105).
	About []string `json:"about,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"At most 20 tickets it concerns, with no wait; the answer is written on each" example:"[\"PA-7\"]"`
	// Looks are what to look at before answering (ruling 33).
	Looks []DecisionLook `json:"looks,omitempty" maxItems:"4" doc:"At most 4 things to look at before answering"`
	// Template raises it from a template's active version: its required
	// fields and sections are checked, and the version recorded (slice 4
	// plan, section 2).
	Template string `json:"template,omitempty" lint:"identifier" pattern:"^[a-z][a-z0-9-]{0,39}$" doc:"Raise it from this template's active version" example:"decision-request"`
}

// QuestionFix says where a decision's background goes (BAT-119): the fix
// of a question_cut warning, and of a decision.raise or decision.amend
// refused for a question over its 300 characters.
const QuestionFix = `Shorten the question to one line under 300 characters, ending with "?", and move the background into fields.context (Markdown, up to 4,096 bytes, with pictures), with an option's pictures in its images.`

// DecisionRaiseOut acknowledges the request (at most 512 bytes, and its
// warnings).
type DecisionRaiseOut struct {
	Decision DecisionRef `json:"decision"`
	// Changed lists what was stored other than as sent.
	Changed []RaiseChange `json:"changed,omitempty" doc:"What was stored other than as sent, and why"`
	// WaitsCreated lists at most 5; WaitsCreatedCount counts them all.
	WaitsCreated      []WaitRef      `json:"waits_created"`
	WaitsCreatedCount int            `json:"waits_created_count"`
	AddresseesLive    AddresseesLive `json:"addressees_live"`
	EventSeq          int64          `json:"event_seq"`
	// Warnings never refuse: pictures_missing and captions_out_of_order say
	// where the options' pictures do not line up (R203); pictures_linked
	// names the tickets its pictures live on that joined about (R223);
	// bare_attachment, for each field that names attachment ids bare, how to
	// show the picture (R228); question_cut, a question that looks cut short
	// (BAT-119); context_missing, an agent's decision with no context
	// (BAT-120); context_long, a context past 600 characters as read
	// (R466, R467); goes_to_added, whom the kind's goes_to added (R407);
	// pictures_not_in_options, a picture's file the text names and no
	// option shows (BAT-309).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: pictures_missing and captions_out_of_order say where the options' pictures do not line up; pictures_linked names the tickets its pictures live on that joined about; bare_attachment, one for each field that writes attachment ids bare, under that field (options by key, as options[B].explanation), says how to show the picture: in the context the line that cites it; in an option, whose text is plain, the entry for that option's images; an id that is no file of the workspace stays text, and a picture withdrawn or redacted cannot be shown; question_cut, on question, says it does not end with a question mark, or is at its 300 characters and ends mid-word, and that the background goes in fields.context; context_missing, on fields.context for an agent's raise with no context, says what the context holds: why it is asked and what each choice changes for the person deciding, in plain words, with the details in a doc or on the ticket; context_long, on fields.context for a raise, a person's or an agent's, whose context passes 600 characters as read (without Markdown's marks or its pictures), says to keep it to why it is asked and what each choice changes for the one deciding, in plain words, with the details in a document or the ticket; goes_to_added, on addressees, names whom the kind's goes_to added to whom it asks; weighs_in_added, on kind, names whom the kind's weighs_in asked to weigh in; pictures_not_in_options, on options for a raise, a person's or an agent's, with images in no option, whose question, context or options name the file of a picture on a ticket it blocks or is about, names the file and the decision.amend that shows it, with the entry for an option's images; a picture the decision cites, or one another warning names by its id, is left out"`
}

// decision.amend

// DecisionAmendIn amends a request, as its raiser, before its first
// answer.
type DecisionAmendIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionAmendBody
}

// DecisionAmendBody names only what changes, in the shape the raise
// takes. supersedes never changes, and the kind only becomes stricter (422
// field_immutable); blocks replaces the tickets blocked, adding and
// cancelling waits.
type DecisionAmendBody struct {
	IdempotencyKey  string                  `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64                  `json:"expected_version,omitempty" minimum:"1" doc:"The decision's version as last read; required (428 without it)" example:"1"`
	OverRedacted    bool                    `json:"over_redacted,omitempty" doc:"Says its writer has seen that a text it replaces was redacted, and that the new text holds none of the redacted words (409 text_redacted without it)"`
	Kind            string                  `json:"kind,omitempty" lint:"text" minLength:"1" maxLength:"40" doc:"A stricter kind only" example:"scope"`
	Question        *string                 `json:"question,omitempty" lint:"text" minLength:"1" maxLength:"300" doc:"Replaces the question: one line under 300 characters, ending with \"?\"; the background and pictures go in fields.context"`
	Options         []DecisionOption        `json:"options,omitempty" minItems:"2" maxItems:"6" doc:"Replaces the options"`
	Recommendation  *DecisionRecommendation `json:"recommendation,omitempty"`
	Addressee       string                  `json:"addressee,omitempty" lint:"identifier" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$" doc:"A member's handle, role:<label>, or any_human: a list of one; beside addressees, its first" example:"lead"`
	Addressees      []string                `json:"addressees,omitempty" lint:"identifier" maxItems:"10" uniqueItems:"true" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$" doc:"Replaces whom it asks, at most 10; it may narrow the list or add to it, never let agents answer a request only humans may" example:"[\"lead\",\"role:designer\"]"`
	Fields          *DecisionAmendFields    `json:"fields,omitempty" doc:"The further fields that change"`
}

// DecisionAmendFields are the further fields an amendment changes, each
// replacing the request's.
type DecisionAmendFields struct {
	Context  *string          `json:"context,omitempty" lint:"text" maxLength:"4096" format:"markdown" doc:"Markdown; at most 4,096 bytes: the question's background, with its pictures"`
	Urgency  string           `json:"urgency,omitempty" lint:"identifier" enum:"low,normal,high,urgent"`
	Default  *DecisionDefault `json:"default,omitempty"`
	Evidence *[]EvidenceRef   `json:"evidence,omitempty" maxItems:"10" doc:"Replaces the evidence"`
	// Blocks replaces the tickets blocked: a ticket added gets a wait, one
	// left out has its wait cancelled.
	Blocks               *[]string `json:"blocks,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Replaces the tickets blocked" example:"[\"PA-42\"]"`
	RequiresRatification *bool     `json:"requires_ratification,omitempty"`
	// Supersedes is immutable: sending another gets 422 field_immutable.
	Supersedes  string    `json:"supersedes,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"Immutable: only its current value is accepted" example:"PA-D3"`
	UnrelatedTo *[]string `json:"unrelated_to,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"Replaces the decisions it leaves in force" example:"[\"PA-D3\"]"`
	// UnrelatedToAll adds to the decisions it leaves in force every
	// answered human-backed decision in force on the tickets it will
	// block, but the one it supersedes (R197).
	UnrelatedToAll bool `json:"unrelated_to_all,omitempty" doc:"Adds every answered decision in force on the tickets it will block, but the one it supersedes, to unrelated_to"`
	// About and Looks replace the decision's, while it is open.
	About *[]string       `json:"about,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Replaces the tickets it concerns, while it is open" example:"[\"PA-7\"]"`
	Looks *[]DecisionLook `json:"looks,omitempty" maxItems:"4" doc:"Replaces the looks, and with options their look, while it is open"`
}

// DecisionAmendOut acknowledges the amendment (at most 512 bytes, and its
// warnings).
type DecisionAmendOut struct {
	Decision            DecisionRef `json:"decision"`
	WaitsCreated        []WaitRef   `json:"waits_created"`
	WaitsCreatedCount   int         `json:"waits_created_count"`
	WaitsCancelled      []WaitRef   `json:"waits_cancelled"`
	WaitsCancelledCount int         `json:"waits_cancelled_count"`
	EventSeq            int64       `json:"event_seq"`
	// Warnings never refuse, as decision.raise's (R223).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: pictures_missing and captions_out_of_order say where the options' pictures do not line up; pictures_linked names the tickets its pictures live on that joined about; bare_attachment, one for each field that writes attachment ids bare, under that field (options by key, as options[B].explanation), says how to show the picture: in the context the line that cites it; in an option, whose text is plain, the entry for that option's images; an id that is no file of the workspace stays text, and a picture withdrawn or redacted cannot be shown; question_cut, on question when the amendment changes it, as decision.raise's; context_missing, on fields.context when an agent's amendment leaves the context empty, as decision.raise's; context_long, on fields.context when the amendment leaves a context past 600 characters as read, as decision.raise's; goes_to_added, on addressees when the amendment changes the kind or whom it asks, names whom the kind's goes_to added; pictures_not_in_options, on options when the amendment leaves a picture's file named and shown in no option, as decision.raise's"`
}

// decision.withdraw

// DecisionWithdrawIn withdraws a request: its raiser, or a human it is
// addressed to, on the web.
type DecisionWithdrawIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionWithdrawBody
}

// DecisionWithdrawBody gives the version and the reason.
type DecisionWithdrawBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The decision's version as last read; required (428 without it)" example:"1"`
	Reason          string `json:"reason" lint:"text" minLength:"1" maxLength:"300" doc:"Why; at most 300 characters" example:"Settled in the review instead."`
}

// DecisionWithdrawOut acknowledges the withdrawal (at most 512 bytes).
// Restored names the decision a reclassification's successor put out of
// force, back in force.
type DecisionWithdrawOut struct {
	Decision            DecisionRef `json:"decision"`
	WaitsCancelled      []WaitRef   `json:"waits_cancelled"`
	WaitsCancelledCount int         `json:"waits_cancelled_count"`
	Restored            string      `json:"restored,omitempty" doc:"The decision back in force, for a reclassification's successor" example:"PA-D8"`
	EventSeq            int64       `json:"event_seq"`
}

// decision.reopen

// DecisionReopenIn reopens a moot decision: its raiser or a human
// (appendix A6; slice 2b plan, ruling 9).
type DecisionReopenIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionReopenBody
}

// DecisionReopenBody names the open tickets it blocks again, and a new
// deadline where the old one has passed.
type DecisionReopenBody struct {
	IdempotencyKey  string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64   `json:"expected_version,omitempty" minimum:"1" doc:"The decision's version as last read; required (428 without it)" example:"3"`
	Blocks          []string `json:"blocks" lint:"identifier" minItems:"1" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Open tickets it blocks again" example:"[\"PA-42\"]"`
	Deadline        int64    `json:"deadline,omitempty" minimum:"1" doc:"A new deadline, in UTC milliseconds, required when the old one has passed"`
	Reason          string   `json:"reason,omitempty" lint:"text" maxLength:"300" doc:"Why; at most 300 characters"`
}

// DecisionReopenOut acknowledges the reopening (at most 512 bytes).
type DecisionReopenOut struct {
	Decision          DecisionRef `json:"decision"`
	WaitsCreated      []WaitRef   `json:"waits_created"`
	WaitsCreatedCount int         `json:"waits_created_count"`
	EventSeq          int64       `json:"event_seq"`
}

// decision.answer

// DecisionAnswerFields are an answer (design 8): its kind; the option it
// picks; a change's or other's text; a comment on any; a final's reasoning
// and evidence; a delegate's delegate_to; and whether the answerer asks
// for ratification. A human's text, comment and reasoning are stored and
// returned byte for byte; if the lint refuses them, the human edits them,
// never the system. Each is at most 4,096 bytes of UTF-8 (413 too_large).
type DecisionAnswerFields struct {
	Kind      string        `json:"kind" lint:"identifier" enum:"option,change,other,delegate,final,ratify,override" doc:"option (agree picks the recommendation), change, other, delegate, final, ratify or override" example:"option"`
	Option    string        `json:"option,omitempty" lint:"identifier" pattern:"^[A-Za-z0-9]{1,8}$" doc:"The option picked: option, change, final, override; an override of a decision without options gives text instead" example:"A"`
	Text      string        `json:"text,omitempty" lint:"text" maxLength:"4096" doc:"change and other, and an override of a decision without options: the answer's words, stored byte for byte; at most 4,096 bytes"`
	Comment   string        `json:"comment,omitempty" lint:"text" maxLength:"4096" doc:"Any answer: a comment, stored byte for byte; at most 4,096 bytes"`
	Reasoning string        `json:"reasoning,omitempty" lint:"text" maxLength:"4096" doc:"final: the reasoning (422 reasoning_required without it); at most 4,096 bytes"`
	Evidence  []EvidenceRef `json:"evidence,omitempty" maxItems:"10" doc:"final: at least one; at most 10"`
	// DelegateTo is whom a delegate answer hands the choice to.
	DelegateTo           string `json:"delegate_to,omitempty" lint:"identifier" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" doc:"delegate: a member's handle or role:<label>" example:"role:reviewer"`
	RequestsRatification bool   `json:"requests_ratification,omitempty" doc:"The answerer asks for ratification"`
	// ClientHint is a device hint as the browser reports it, kept out of
	// attribution (appendix E2).
	ClientHint string `json:"client_hint,omitempty" lint:"text" maxLength:"200" doc:"A device hint, as reported by the browser; never attribution"`
	// Images are pictures with the comment, which stays plain text
	// (slice 4 plan, ruling 22): stored byte for byte with the answer and
	// copied into its decision entries.
	Images []DecisionImage `json:"images,omitempty" maxItems:"4" doc:"At most 4 pictures with the comment"`
}

// DecisionAnswerIn answers a decision. Every answer to a human-only
// request, and every ratify, override and delegate, needs a web session.
type DecisionAnswerIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionAnswerBody
}

// DecisionAnswerBody is the answer, with the decision's version as read.
type DecisionAnswerBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once" example:"PA-D7:answer"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The decision's version as last read; required (428 without it)" example:"1"`
	DecisionAnswerFields
}

// DecisionAnswerOut acknowledges the answer (at most 512 bytes): the
// decision as it now stands, the answer's id and who gave it, the tickets
// unblocked, the decisions it superseded and the answers it overrode, and
// the decision entries it wrote.
type DecisionAnswerOut struct {
	Decision            DecisionRef    `json:"decision"`
	Answer              string         `json:"answer" doc:"The answer's id" example:"da_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	AnsweredBy          *Actor         `json:"answered_by,omitempty" doc:"Who answered: handle, kind, host label and session"`
	Unblocked           []string       `json:"unblocked" doc:"At most 5 tickets the answer unblocked" example:"[\"PA-42\"]"`
	UnblockedCount      int            `json:"unblocked_count"`
	Superseded          []string       `json:"superseded,omitempty" doc:"The decision it superseded" example:"[\"PA-D3\"]"`
	Overridden          []string       `json:"overridden,omitempty" doc:"The answers it overrode"`
	EntriesCreated      []EntryCreated `json:"entries_created" doc:"At most 5 decision entries it wrote"`
	EntriesCreatedCount int            `json:"entries_created_count"`
	ResolvedDelegation  bool           `json:"resolved_delegation,omitempty" doc:"A delegate's final resolved the delegation"`
	EventSeq            int64          `json:"event_seq"`
}

// decision.answer_batch

// DecisionAnswerBatchIn answers up to 50 decisions (ruling R45), each item
// its own decision.answer command with its own idempotency key, the
// batch's key plus "#" and the item's index. A request refused as a whole
// (its credential, its CSRF token, its shape, 1 to 50 items, its key) gets
// its own status; otherwise it answers 200 with a result per item.
type DecisionAnswerBatchIn struct {
	Body DecisionAnswerBatchBody
}

// DecisionAnswerBatchBody is the batch's key and its items.
type DecisionAnswerBatchBody struct {
	IdempotencyKey string               `json:"idempotency_key" lint:"identifier" maxLength:"125" pattern:"^[A-Za-z0-9._:-]{1,125}$" doc:"Required: each item's own key is it, # and the item's index, so a retry never answers twice" example:"ui-b1"`
	Answers        []DecisionAnswerItem `json:"answers" minItems:"1" maxItems:"50" doc:"1 to 50 answers, run in order"`
}

// DecisionAnswerItem is one answer of a batch: the decision, its version
// as read, and the answer. A malformed or unknown key is that item's 404;
// one over 40 characters, longer than any key, refuses the batch whole, so
// a result never echoes more than a key's length.
type DecisionAnswerItem struct {
	Decision        string `json:"decision" lint:"text" minLength:"1" maxLength:"40" doc:"The decision key; a malformed or unknown one is that item's 404" example:"PA-D7"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The decision's version as last read; required (428 without it)" example:"1"`
	DecisionAnswerFields
}

// BatchItems makes each item a decision.answer input, in order
// (registry.BatchInput); core sets each one's idempotency key.
func (in *DecisionAnswerBatchIn) BatchItems() []registry.BatchItem {
	out := make([]registry.BatchItem, 0, len(in.Body.Answers))
	for _, a := range in.Body.Answers {
		out = append(out, registry.BatchItem{Key: a.Decision, In: &DecisionAnswerIn{Key: a.Decision,
			Body: DecisionAnswerBody{ExpectedVersion: a.ExpectedVersion, DecisionAnswerFields: a.DecisionAnswerFields}}})
	}
	return out
}

// DecisionAnswerBatchOut is the batch's reply: a result per item, in
// request order (registry.BatchReply).
type DecisionAnswerBatchOut struct {
	Results []DecisionAnswerBatchResult `json:"results"`
}

// DecisionAnswerBatchResult is one item's result: its index, its decision
// key, the status it would have answered alone, and its acknowledgement or
// its RFC 9457 problem (within 1.5 KB).
type DecisionAnswerBatchResult struct {
	Index   int                `json:"index"`
	Key     string             `json:"key" doc:"The decision key the item named" example:"PA-D7"`
	Status  int                `json:"status" doc:"The status the answer alone would have answered" example:"201"`
	Ack     *DecisionAnswerOut `json:"ack,omitempty" doc:"A success's acknowledgement"`
	Problem any                `json:"problem,omitempty" doc:"A refusal's problem document (ProblemDocument), within 1.5 KB"`
}

// decision.record

// DecisionRecordIn records a decision taken elsewhere, in the recorder's
// own name: a human on the web, with the kind's authority.
type DecisionRecordIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body DecisionRecordBody
}

// DecisionRecordBody is the decision as taken: its kind and question,
// optionally its options, the answer in the recorder's words, and where it
// was taken. What else it carries travels under fields, as a raise's
// further fields do, so a schema refusal of the whole body stays within
// its 1.5 KB envelope (appendix C2).
type DecisionRecordBody struct {
	IdempotencyKey string                `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Kind           string                `json:"kind" lint:"text" minLength:"1" maxLength:"40" doc:"The kind, whose authority the recorder needs" example:"scope"`
	Question       string                `json:"question" lint:"text" minLength:"1" maxLength:"300" doc:"At most 300 characters" example:"Which receipts list the discount first?"`
	Options        []DecisionOption      `json:"options,omitempty" maxItems:"6" doc:"None, or 2 to 6"`
	Answer         DecisionRecordAnswer  `json:"answer"`
	Source         string                `json:"source" lint:"text" minLength:"1" maxLength:"300" doc:"Where it was decided: a meeting, a message, a document; at most 300 characters" example:"Planning call, 2026-10-09"`
	Fields         *DecisionRecordFields `json:"fields,omitempty" doc:"The context, the tickets that record it, the tickets it concerns, supersession, evidence and looks"`
}

// DecisionRecordFields are a recorded decision's further fields: its
// context, the tickets whose entries record it, the tickets it concerns,
// the evidence and the looks. Supersedes names the decision it replaces;
// UnrelatedTo the answered human-backed decisions on its tickets it leaves
// in force (422 supersedes_or_unrelated_required unless each is named in
// one of them).
type DecisionRecordFields struct {
	Context     string   `json:"context,omitempty" lint:"text" maxLength:"4096" format:"markdown" doc:"Markdown; at most 4,096 bytes"`
	Tickets     []string `json:"tickets,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Tickets that get a decision entry" example:"[\"PA-42\"]"`
	Supersedes  string   `json:"supersedes,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"The decision this one replaces" example:"PA-D3"`
	UnrelatedTo []string `json:"unrelated_to,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"Decisions on its tickets it leaves in force" example:"[\"PA-D3\"]"`
	// UnrelatedToAll leaves in force every answered human-backed decision
	// in force on its tickets but the one supersedes names, as a raise's
	// does; the decision's unrelated_to then names each (R198).
	UnrelatedToAll bool          `json:"unrelated_to_all,omitempty" doc:"Leaves in force every answered decision in force on its tickets but the one it supersedes; its unrelated_to then names each"`
	Evidence       []EvidenceRef `json:"evidence,omitempty" maxItems:"10"`
	// About names the tickets the decision concerns, with no wait: its
	// answer is written on each, as on its tickets (R105).
	About []string `json:"about,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"At most 20 tickets it concerns, with no wait; the answer is written on each" example:"[\"PA-7\"]"`
	// Looks are what to look at (ruling 33).
	Looks []DecisionLook `json:"looks,omitempty" maxItems:"4" doc:"At most 4 things to look at"`
}

// DecisionRecordAnswer is a recorded decision's answer, in the recorder's
// words, byte for byte.
type DecisionRecordAnswer struct {
	Option  string `json:"option,omitempty" lint:"identifier" pattern:"^[A-Za-z0-9]{1,8}$" doc:"The option taken, when it has options" example:"A"`
	Text    string `json:"text" lint:"text" minLength:"1" maxLength:"4096" doc:"What was decided, stored byte for byte; at most 4,096 bytes" example:"Discount first; the receipt lists the discount above the gift card."`
	Comment string `json:"comment,omitempty" lint:"text" maxLength:"4096" doc:"A comment, stored byte for byte; at most 4,096 bytes"`
}

// DecisionRecordOut acknowledges the record (at most 512 bytes, and its
// warnings).
type DecisionRecordOut struct {
	Decision            DecisionRef    `json:"decision"`
	Answer              string         `json:"answer" doc:"The answer's id"`
	EntriesCreated      []EntryCreated `json:"entries_created"`
	EntriesCreatedCount int            `json:"entries_created_count"`
	EventSeq            int64          `json:"event_seq"`
	// RatifiedBy and StandsAt are of an agent's own record alone.
	RatifiedBy string `json:"ratified_by,omitempty" doc:"decision.record_own: who may confirm it, a handle or role:<label>" example:"lead"`
	StandsAt   int64  `json:"stands_at,omitempty" doc:"decision.record_own: when it stands if nobody confirms or changes it, UTC milliseconds; absent when its kind's ratification blocks, so it waits for a person" example:"1791806400000"`
	// Warnings never refuse, as decision.raise's (R223).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: pictures_missing and captions_out_of_order say where the options' pictures do not line up; pictures_linked names the tickets its pictures live on that joined about; bare_attachment, one for each field that writes attachment ids bare, under that field (options by key, as options[B].explanation), says how to show the picture: in the context the line that cites it; in an option, whose text is plain, the entry for that option's images; an id that is no file of the workspace stays text, and a picture withdrawn or redacted cannot be shown"`
}

// decision.record_own

// DecisionOwnRecord is what a list says of an agent's record of its own
// decision.
type DecisionOwnRecord struct {
	Source   string `json:"source" doc:"Where it can be seen; cut at 100 characters" example:"pull request 47"`
	StandsAt int64  `json:"stands_at,omitempty" doc:"When it stands if nobody confirms or changes it, UTC milliseconds; absent when it does not stand by itself and waits for a person: agents may no longer answer its kind, or the kind's ratification blocks, or did when it was recorded" example:"1791806400000"`
	// MayChange is the caller's: who may confirm a record may not always
	// change it.
	MayChange bool `json:"may_change,omitempty" doc:"The caller may change it, with decision.answer's override, which takes its kind's authority; who confirms it is ratified_by, and may be someone without it"`
}

// DecisionRecordOwnIn records a decision the calling agent made without
// asking: of a kind agents may answer, in its own name, for a person to
// confirm or change (BAT-185).
type DecisionRecordOwnIn struct {
	WS   string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Body DecisionRecordOwnBody
}

// DecisionRecordOwnBody is the decision in one sentence, why, where it can
// be seen, and the tickets it concerns. It names no decision to replace: an
// agent's record replaces nothing.
type DecisionRecordOwnBody struct {
	IdempotencyKey string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Kind           string   `json:"kind" lint:"text" minLength:"1" maxLength:"40" doc:"A kind agents may answer in the workspace" example:"technical"`
	Decided        string   `json:"decided" lint:"text" minLength:"1" maxLength:"300" doc:"What you decided, in one sentence a person can confirm; at most 300 characters. It is the decision's title and its answer, byte for byte" example:"Receipts older than two years open as PDF only"`
	Why            string   `json:"why" lint:"text" minLength:"1" maxLength:"4096" doc:"Why, and what it would take to change it; stored byte for byte, at most 4,096 bytes" example:"The old template is gone; the PDFs were kept."`
	Source         string   `json:"source" lint:"text" minLength:"1" maxLength:"300" doc:"Where it can be seen, such as the pull request; at most 300 characters" example:"pull request 47"`
	Tickets        []string `json:"tickets" lint:"identifier" minItems:"1" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The tickets or projects it concerns: it is written on each, and none waits" example:"[\"PA-9\"]"`
	UnrelatedTo    []string `json:"unrelated_to,omitempty" lint:"identifier" maxItems:"20" uniqueItems:"true" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"The decisions on its tickets that a person answered or is asked, or that you asked a person and withdrew, each of which this is not about" example:"[\"PA-D3\"]"`
	UnrelatedToAll bool     `json:"unrelated_to_all,omitempty" doc:"It is about none of the decisions on its tickets that unrelated_to would name; its unrelated_to then names each"`
}

// decision.reclassify

// DecisionReclassifyIn makes a decision's kind stricter: a human on the
// web, with the new kind's authority (appendix A6).
type DecisionReclassifyIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionReclassifyBody
}

// DecisionReclassifyBody names the stricter kind.
type DecisionReclassifyBody struct {
	IdempotencyKey  string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64 `json:"expected_version,omitempty" minimum:"1" doc:"The decision's version as last read; required (428 without it)" example:"2"`
	Kind            string `json:"kind" lint:"text" minLength:"1" maxLength:"40" doc:"A stricter kind" example:"product-direction"`
}

// DecisionReclassifyOut acknowledges the reclassification (at most 512
// bytes): for an answered decision, the successor raised in the caller's
// name, and the waits it put on the open tickets the old answer unblocked.
type DecisionReclassifyOut struct {
	Decision          DecisionRef  `json:"decision"`
	Successor         *DecisionRef `json:"successor,omitempty" doc:"The decision raised in the caller's name, for an answered one"`
	WaitsCreated      []WaitRef    `json:"waits_created"`
	WaitsCreatedCount int          `json:"waits_created_count"`
	EventSeq          int64        `json:"event_seq"`
	// Warnings never refuse: goes_to_added, as decision.raise's (R407).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: goes_to_added, on addressees, names whom the new kind's goes_to added to whom it asks (for an answered decision, to its successor), as decision.raise's"`
}

// decision.take

// DecisionTakeIn marks a decision as being answered by the caller for 15
// minutes: advisory, refusing nothing; humans are not bound by it.
type DecisionTakeIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionTakeBody
}

// DecisionTakeBody takes an idempotency key only.
type DecisionTakeBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
}

// DecisionTakeOut acknowledges the take. A caller who may not answer the
// decision is not recorded: taken_by names whoever has it, if anyone.
type DecisionTakeOut struct {
	Decision   string `json:"decision" example:"PA-D7"`
	TakenBy    string `json:"taken_by" doc:"Who is answering it, as \"rev-1 on box-c\": the caller, or, for a caller who may not answer it, whoever has it, if anyone" example:"rev-1 on box-c"`
	TakenUntil int64  `json:"taken_until" doc:"Until when, in UTC milliseconds"`
	EventSeq   int64  `json:"event_seq"`
}

// decision.share

// DecisionShareIn shares a decision (R406 part 4) with people and roles:
// to decide, each becoming one it asks, or to weigh in, each leaning
// toward an option with a line on why while whoever it asks decides.
type DecisionShareIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionShareBody
}

// DecisionShareBody names whom, at which level, and whether the sharer
// confirms the answer.
type DecisionShareBody struct {
	IdempotencyKey  string   `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	ExpectedVersion *int64   `json:"expected_version,omitempty" minimum:"1" doc:"The decision's version as last read; required (428 without it)" example:"1"`
	To              []string `json:"to" lint:"identifier" minItems:"1" maxItems:"10" uniqueItems:"true" pattern:"^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" doc:"People and roles to share it with: a person's handle or role:<label>" example:"[\"role:designer\"]"`
	Level           string   `json:"level" lint:"identifier" enum:"decide,weigh_in" doc:"decide: each may answer it, as one it asks, and must be someone who may answer its kind; weigh_in: each leans toward an option with a line on why, or toward Other in their own words (decision.lean), may not answer it (403 weigh_in_only) unless escalation lets them (an admin, once it has escalated), and whoever it asks decides" example:"weigh_in"`
	Confirm         bool     `json:"confirm,omitempty" doc:"With decide, a person's share only: the sharer ratifies the answer anyone else gives (they choose, I confirm), and its waits stay open until the sharer ratifies or overrides it"`
}

// DecisionShareOut acknowledges a share: whom it asks and who weighs in
// after it, and whom it added.
type DecisionShareOut struct {
	Decision   DecisionRef `json:"decision"`
	Addressees []string    `json:"addressees" doc:"Everyone it asks after the share" example:"[\"lead\",\"role:designer\"]"`
	WeighsIn   []string    `json:"weighs_in" doc:"Everyone asked to weigh in after the share" example:"[\"role:designer\"]"`
	Added      []string    `json:"added" doc:"Those the share added; one already asked at this level, or to decide, is left out" example:"[\"role:designer\"]"`
	EventSeq   int64       `json:"event_seq,omitempty" doc:"The share's event; absent when it added no one"`
}

// decision.lean

// DecisionLeanIn records the caller's leaning on a decision they are
// asked to weigh in on (R406 part 4): an option and a line on why, or
// Other, their own words (R422).
type DecisionLeanIn struct {
	Key  string `path:"key" lint:"text" doc:"The decision key" example:"PA-D7"`
	Body DecisionLeanBody
}

// DecisionLeanBody is the leaning: one per person, replaced until the
// decision is answered.
type DecisionLeanBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
	Option         string `json:"option,omitempty" lint:"identifier" pattern:"^[A-Za-z0-9]{1,8}$" doc:"The option the caller leans toward; or other, never both" example:"B"`
	Line           string `json:"line,omitempty" lint:"text" maxLength:"200" doc:"With option: why, in a line of at most 200 characters; the decider sees it with the caller's name" example:"A new shop sees what an order looks like."`
	Other          string `json:"other,omitempty" lint:"text" maxLength:"4096" doc:"Other: the caller's own words instead of an option, stored byte for byte, at most 4,096 bytes; with no option and no line" example:"Neither: show the shop's best seller, with a link to add it."`
}

// DecisionLeanOut acknowledges a leaning.
type DecisionLeanOut struct {
	Decision string `json:"decision" example:"PA-D7"`
	Option   string `json:"option,omitempty" doc:"The option the caller leans toward; absent for Other" example:"B"`
	Other    bool   `json:"other,omitempty" doc:"The caller leans toward Other, their own words"`
	Replaced string `json:"replaced,omitempty" doc:"The option the caller leaned toward before, when this replaces a leaning on an option" example:"A"`
	// ReplacedOther says the leaning replaced was Other's words.
	ReplacedOther bool `json:"replaced_other,omitempty" doc:"This replaces a leaning toward Other"`
	// Unchanged says the leaning equals the caller's current one (BAT-209):
	// nothing was written, so no event and no notice.
	Unchanged bool  `json:"unchanged,omitempty" doc:"The option, line and Other words equal the caller's current leaning: nothing recorded"`
	EventSeq  int64 `json:"event_seq"`
}

// DecisionShare is one share of a decision: with whom, at which level, by
// whom and when.
type DecisionShare struct {
	To      string `json:"to" doc:"A person's handle or role:<label>" example:"role:designer"`
	Level   string `json:"level" enum:"decide,weigh_in"`
	By      string `json:"by" doc:"Who shared it, by handle; for a kind's weighs_in, whoever raised it or changed its kind" example:"lead"`
	ByKind  bool   `json:"by_kind,omitempty" doc:"The kind's weighs_in asked it, at the raise or when an amendment or reclassification changed the kind"`
	Confirm bool   `json:"confirm,omitempty" doc:"The sharer ratifies the answer"`
	At      int64  `json:"at"`
}

// DecisionLeaning is one person's leaning: the option and the line on
// why, or Other's words (R422), and when.
type DecisionLeaning struct {
	By     string `json:"by" doc:"Who leans, by handle" example:"priya"`
	Option string `json:"option,omitempty" doc:"The option; absent for Other" example:"B"`
	Line   string `json:"line,omitempty" example:"A new shop sees what an order looks like."`
	Other  string `json:"other,omitempty" doc:"Other: the person's own words instead of an option, byte for byte; a card over its budget cuts them to 280 bytes" example:"Neither: show the shop's best seller, with a link to add it."`
	At     int64  `json:"at"`
}

// decision.get

// DecisionGetIn reads one decision: whole by default; view=card is the
// decision card, at most 8 KB, cut in a fixed order.
type DecisionGetIn struct {
	Key  string `path:"key" doc:"The decision key" example:"PA-D7"`
	View string `query:"view" enum:"card" doc:"card: at most 8 KB; never cut: the question, each option's key, label and trade-off, the recommendation, default, addressee, kind, state and version"`
}

// DecisionGetOut is the decision, whole or as a card.
type DecisionGetOut struct {
	Decision DecisionView `json:"decision"`
	// Omitted counts what a card cut, by part: context, evidence, blocks,
	// blocks_leaving, explanations, answers, addressees.
	Omitted   map[string]int `json:"omitted,omitempty" doc:"What a card cut, counted by part"`
	UsedBytes int            `json:"used_bytes,omitempty" doc:"A card's size in bytes"`
	AsOfSeq   int64          `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// DecisionView is one decision.
type DecisionView struct {
	Key            string                  `json:"key" example:"PA-D7"`
	Kind           string                  `json:"kind" example:"reversal"`
	State          string                  `json:"state" enum:"open,delegated,answered,defaulted,withdrawn,moot"`
	Version        int64                   `json:"version"`
	Question       string                  `json:"question"`
	Context        string                  `json:"context,omitempty" format:"markdown" doc:"Markdown; in a card cut to 600 characters, marked truncated"`
	Options        []DecisionOptionView    `json:"options"`
	Recommendation *DecisionRecommendation `json:"recommendation,omitempty"`
	Default        *DecisionDefault        `json:"default,omitempty"`
	// OnDeadlineSent is the action sent, when apply_default was stored as
	// escalate (appendix A6).
	OnDeadlineSent string `json:"on_deadline_sent,omitempty" doc:"The action sent, when it was stored as escalate"`
	Overdue        bool   `json:"overdue,omitempty" doc:"Its deadline has passed"`
	EscalatedAt    int64  `json:"escalated_at,omitempty" doc:"When it was escalated to the role's humans and the admins"`
	Addressee      string `json:"addressee" doc:"Whom it asks; the first of addressees" example:"role:owner"`
	// Addressees is everyone it asks (R406), addressee first; a card
	// leaves it out when it asks one, or cuts it to fit, counted.
	Addressees  []string `json:"addressees,omitempty" doc:"Everyone it asks, addressee first; a card leaves it out when it asks one, and cuts it last to fit, counted under omitted" example:"[\"lead\",\"role:designer\"]"`
	DelegatedTo string   `json:"delegated_to,omitempty" example:"role:reviewer"`
	// Shared and Leanings are R406 part 4's: whom it was shared with, and
	// the leanings of those asked to weigh in, closed by the answer.
	Shared   []DecisionShare   `json:"shared,omitempty" doc:"Whom it was shared with, to decide or to weigh in, by whom, oldest first; a card over its budget cuts them from the last, counted under omitted"`
	Leanings []DecisionLeaning `json:"leanings,omitempty" doc:"The leanings of those asked to weigh in, each an option with its line on why or Other's words, oldest first; they close when it is answered; a card over its budget cuts them from the last, after the shares, counted under omitted"`
	Urgency  string            `json:"urgency" enum:"low,normal,high,urgent"`
	// Looks come before the evidence; a card cuts them from the last when
	// its budget is spent, counting them under looks_omitted (ruling 33).
	Looks        []DecisionLook `json:"looks,omitempty" doc:"What to look at before answering; kept once it is answered"`
	LooksOmitted int            `json:"looks_omitted,omitempty" doc:"Looks a card cut: decision.get without view returns them"`
	Evidence     []EvidenceRef  `json:"evidence" doc:"In a card at most 3"`
	// HumanOnly says the effective authority admits no agent; WhoCan names
	// who may answer under it.
	HumanOnly            bool           `json:"human_only" doc:"Only humans may answer it (its effective authority)"`
	WhoCan               problem.WhoCan `json:"who_can" doc:"Who may answer it"`
	RequiresRatification bool           `json:"requires_ratification,omitempty"`
	Ratification         string         `json:"ratification,omitempty" enum:"pending,ratified,overridden,stood"`
	RatifiedBy           string         `json:"ratified_by,omitempty" example:"lead"`
	RatificationDue      int64          `json:"ratification_due,omitempty" doc:"When a non-blocking ratification stands, not ratified"`
	// Blocks are the open tickets it blocks, from its open decision waits.
	Blocks      []string `json:"blocks" doc:"Tickets its open waits block; in a card at most 5" example:"[\"PA-42\"]"`
	BlocksCount int      `json:"blocks_count"`
	// BlocksLeaving names, for each ticket in Blocks whose moves out of
	// its state wait on it, that state: the move it waits on is leaving
	// it.
	BlocksLeaving map[string]string `json:"blocks_leaving,omitempty" doc:"By ticket key, for each blocked ticket whose moves out of its state wait on it: that state. A card leaves it out before evidence and looks" example:"{\"PA-42\":\"ready\"}"`
	// About are the tickets it concerns, with no wait (R105).
	About []string `json:"about,omitempty" doc:"Tickets it concerns, with no wait" example:"[\"PA-7\"]"`
	// EffectiveAnswer is the answer in force; Answers every answer, oldest
	// first, insert-only.
	EffectiveAnswer *DecisionAnswerView  `json:"effective_answer,omitempty"`
	Answers         []DecisionAnswerView `json:"answers"`
	InForce         bool                 `json:"in_force" doc:"It has an effective answer and is neither superseded nor reclassified"`
	HumanBacked     bool                 `json:"human_backed,omitempty" doc:"Its effective answer was given, recorded, overridden or ratified by a human on the web"`
	Supersedes      string               `json:"supersedes,omitempty" example:"PA-D3"`
	// SupersedesVersion is the superseded decision's version as at the
	// raise.
	SupersedesVersion int64    `json:"supersedes_version,omitempty"`
	SupersededBy      string   `json:"superseded_by,omitempty"`
	ReclassifiedTo    string   `json:"reclassified_to,omitempty" doc:"The reclassification's successor; the answer is out of force"`
	UnrelatedTo       []string `json:"unrelated_to,omitempty"`
	TakenBy           string   `json:"taken_by,omitempty" doc:"Advisory: who is answering it"`
	TakenUntil        int64    `json:"taken_until,omitempty"`
	Source            string   `json:"source,omitempty" doc:"A recorded decision's source"`
	// OwnRecord is there while an agent's record of its own decision is
	// neither confirmed, changed nor stood (BAT-185).
	OwnRecord *DecisionOwnRecord `json:"own_record,omitempty" doc:"Of a decision an agent made without asking and recorded, until it is confirmed, changed or stands: where it can be seen, and when it stands"`
	// Raised is when it was raised, at which event, and by whom (I4).
	Raised    Changed `json:"raised"`
	Changed   Changed `json:"changed" doc:"The last change: when, its event and its actor"`
	Truncated bool    `json:"truncated,omitempty" doc:"A card cut something; decision.get without view returns it whole"`
	// Refs are the attachments its pictures and its context cite, as
	// attachment_ref records them: the web shows a picture only for an id
	// listed here (ruling 34). Then those of the workspace whose ids its
	// context or an option writes bare, which the web shows as chips
	// (R223.2).
	Refs []AttachmentInfo `json:"refs,omitempty" doc:"The attachments its pictures and context cite, then those whose ids its context or options write bare: their state, size and who attached them"`
}

// DecisionAnswerView is one answer, whole: its words byte for byte, its
// answerer's full identity as at the answer, and the addressee it
// answered for (ruling R49).
type DecisionAnswerView struct {
	ID        string        `json:"id" example:"da_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Kind      string        `json:"kind" enum:"option,change,other,delegate,final,ratify,override,default"`
	Option    string        `json:"option,omitempty" example:"A"`
	Text      string        `json:"text,omitempty" doc:"Byte for byte; in a card cut to 280 characters, marked truncated"`
	Comment   string        `json:"comment,omitempty" doc:"Byte for byte; in a card cut to 280 characters, marked truncated"`
	Reasoning string        `json:"reasoning,omitempty" doc:"Byte for byte"`
	Evidence  []EvidenceRef `json:"evidence,omitempty"`
	// Images are the pictures with its comment, shown under it.
	Images               []DecisionImage `json:"images,omitempty" doc:"Pictures with the comment, shown under it"`
	DelegateTo           string          `json:"delegate_to,omitempty" example:"role:reviewer"`
	RequestsRatification bool            `json:"requests_ratification,omitempty"`
	Overrides            string          `json:"overrides,omitempty" doc:"The answer it overrode"`
	HumanBacked          bool            `json:"human_backed,omitempty" doc:"Given by a human on the web"`
	ViaToken             bool            `json:"via_token,omitempty" doc:"Given from a personal token: shown \"via token\", never human-backed"`
	Coordinator          bool            `json:"coordinator,omitempty" doc:"A coordinator gave it for people, an answer kept for them that its workspace lets it give: show the coordinator chip"`
	Addressee            string          `json:"addressee,omitempty" doc:"Whom the decision was addressed to when answered" example:"lead"`
	Source               string          `json:"source,omitempty" doc:"A recorded decision's source"`
	ConfigVersion        int64           `json:"config_version" doc:"The config version the answer was judged under"`
	At                   int64           `json:"at" doc:"When, in UTC milliseconds"`
	Seq                  int64           `json:"seq" doc:"The event that recorded it"`
	By                   Actor           `json:"by" doc:"The answerer's full identity as at the answer; system for a default"`
	Client               string          `json:"client,omitempty" enum:"web,api,cli,mcp" doc:"The client it came through"`
	ClientHint           string          `json:"client_hint,omitempty" doc:"A device hint, as reported by the browser; never attribution"`
	Batch                string          `json:"batch,omitempty" doc:"The batch's idempotency key, for an answer sent in a batch"`
	Truncated            bool            `json:"truncated,omitempty"`
}

// decision.list

// DecisionListIn lists the decisions of the caller's workspaces: waiting
// on the caller, an actor or a role; filtered by workspace, urgency,
// kind and state; and with q, searched, archived ones included. 20 rows by
// default, at most 200, and at most 8 KB a page.
type DecisionListIn struct {
	WaitingOn string `query:"waiting_on" maxLength:"50" pattern:"^(me|actor:[a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$" doc:"me, actor:<handle> or role:<label>: what is asked of them to answer, finalise or ratify" example:"me"`
	Others    bool   `query:"others" doc:"With waiting_on: instead, what they may still answer that is asked of someone else, never counted (the Dashboard's quiet line; R406)"`
	// OwnRecords lists apart what agents recorded as their own: no ticket
	// waits on one, so none is among what waits on a person (BAT-185).
	OwnRecords bool   `query:"own_records" doc:"With waiting_on: instead, the decisions agents made without asking and recorded, which they may confirm or change; no ticket waits on them, so waiting_on alone leaves them out"`
	Workspace  string `query:"workspace" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only this workspace (project)" example:"PA"`
	Urgency    string `query:"urgency" enum:"low,normal,high,urgent" doc:"Only this urgency"`
	Kind       string `query:"kind" maxLength:"40" pattern:"^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$" doc:"Only this kind" example:"technical"`
	State      string `query:"state" enum:"open,delegated,answered,defaulted,withdrawn,moot" doc:"Only this state"`
	Ticket     string `query:"ticket" maxLength:"30" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"Only the decisions that wait on this ticket: an open decision wait on it, about it, or with a decision entry on it" example:"PA-42"`
	// Q searches what was decided and why: each term a substring of the
	// question, options, answers, comments and reasons, case-folded
	// (slice 2b plan, ruling 10).
	Q      string `query:"q" maxLength:"200" doc:"Search terms, each matched as a substring, case-folded; rows then carry the answer, why, the chain and the tickets" example:"gift card"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// DecisionListOut is one page.
type DecisionListOut struct {
	Decisions  []DecisionRow `json:"decisions"`
	NextCursor string        `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int           `json:"total" doc:"Decisions matching the filters"`
	// Tickets and Arcs say what the page's rows are about, in words
	// (R466, R469): each row's ticket once, and each arc they sit in.
	Tickets []DecisionTicket `json:"tickets,omitempty" doc:"Each ticket the page's rows name in ticket, once: its title and its project or effort"`
	Arcs    []ArcBrief       `json:"arcs,omitempty" doc:"Each project or effort the tickets name by arc, and each effort's parent, once: its title and steps"`
}

// DecisionTicket is a ticket a page of decisions is about: its key, its
// title, cut, and the project or effort it sits in.
type DecisionTicket struct {
	Key       string `json:"key" example:"PA-7"`
	Title     string `json:"title" doc:"Its title, cut to 80 characters, marked truncated" example:"Apply the discount code before the gift card"`
	Arc       string `json:"arc,omitempty" doc:"Its nearest arc, or itself when it is an arc, by key; arcs gives its title and steps" example:"PA-2"`
	Truncated bool   `json:"truncated,omitempty" doc:"The title was cut; ticket.get returns it whole"`
}

// DecisionRow is one decision in a list: at most 400 bytes, or 1 KB with q
// (a search row, which adds the answer cut at 280 characters, the comment
// and reason at 140, the chain and 5 tickets); decision.get returns it
// whole.
type DecisionRow struct {
	Key       string `json:"key" example:"PA-D7"`
	Workspace string `json:"workspace" example:"PA"`
	Kind      string `json:"kind" example:"technical"`
	State     string `json:"state" enum:"open,delegated,answered,defaulted,withdrawn,moot"`
	Urgency   string `json:"urgency" enum:"low,normal,high,urgent"`
	Version   int64  `json:"version"`
	Question  string `json:"question" doc:"Cut to fit, marked truncated"`
	// Redacted says a redaction took words out of it or of an answer to it,
	// which leaves its version as it was.
	Redacted bool `json:"redacted,omitempty" doc:"Words of it, or of an answer to it, were redacted, which leaves its version as it was: if you keep the decision from an earlier read, read it again"`
	// WaitingFor says what the queue's party is asked to do: answer,
	// finalise a delegation, ratify, or lean (asked their view only, R406
	// part 4), with SharedBy naming who asks it.
	WaitingFor  string   `json:"waiting_for,omitempty" enum:"answer,final,ratify,lean" doc:"With waiting_on: what is asked; lean: the caller's view only (for an agent, lean, don't answer: decision.lean with the option and a line on why, or with other and your own words; an answer is refused, 403 weigh_in_only), counted until they lean"`
	SharedBy    string   `json:"shared_by,omitempty" doc:"With waiting_for lean: who asks the caller's view, by handle" example:"lead"`
	Deadline    int64    `json:"deadline,omitempty" doc:"In UTC milliseconds"`
	OnDeadline  string   `json:"on_deadline,omitempty" enum:"apply_default,escalate,keep_waiting"`
	Overdue     bool     `json:"overdue,omitempty"`
	Blocks      []string `json:"blocks,omitempty" doc:"The first tickets it blocks" example:"[\"PA-42\"]"`
	BlocksCount int      `json:"blocks_count,omitempty"`
	// Ticket is what the decision is about, in words (R466, R469): the
	// first ticket it blocks, else the first it is about.
	Ticket     string   `json:"ticket,omitempty" doc:"The ticket it is about: the first it blocks, else the first it is about; the page's tickets give its title and its project or effort" example:"PA-7"`
	Addressee  string   `json:"addressee,omitempty" example:"role:owner"`
	Addressees []string `json:"addressees,omitempty" doc:"Everyone it asks, addressee first, when it asks more than one; cut to fit before the question, keeping the first and the one asked of the caller, and at the last that one alone, else the first" example:"[\"lead\",\"role:designer\"]"`
	// AddresseesOmitted counts those the row's fit cut from Addressees.
	AddresseesOmitted int    `json:"addressees_omitted,omitempty" doc:"How many more it asks than addressees lists, cut to fit; decision.get lists them all"`
	RaisedBy          string `json:"raised_by" doc:"The raiser's handle" example:"impl-1"`
	RaisedAt          int64  `json:"raised_at"`
	Ratification      string `json:"ratification,omitempty" enum:"pending,ratified,overridden,stood"`
	// OwnRecord marks a decision its raiser, an agent, made without asking
	// and recorded (decision.record_own).
	OwnRecord *DecisionOwnRecord `json:"own_record,omitempty" doc:"Of a decision an agent made without asking and recorded: where it can be seen, and when it stands"`
	// Asked says the caller raised it and addressed it to another named
	// person or agent, and it does not wait for the caller's ratification:
	// never counted as the caller's (ruling 30).
	Asked bool `json:"asked,omitempty" doc:"The caller asked it of someone else; never counted as the caller's"`
	// Looks counts its looks: "2 mock-ups" (ruling 33; R150).
	Looks int `json:"looks,omitempty" doc:"How many looks it has" example:"2"`
	// Pictures counts the pictures its options, looks and context hold, so
	// Decide's row says "2 mock-ups · 6 pictures" (slice 4 plan, section
	// 6).
	Pictures int `json:"pictures,omitempty" doc:"How many pictures its options, looks and context hold" example:"6"`
	// A search row's members (with q).
	Answer         *DecisionAnswerBrief `json:"answer,omitempty" doc:"With q: the effective answer, verbatim, cut at 280 characters"`
	Reason         string               `json:"reason,omitempty" doc:"With q: the recommendation's reason, cut at 140 characters"`
	Supersedes     string               `json:"supersedes,omitempty"`
	SupersededBy   string               `json:"superseded_by,omitempty"`
	ReclassifiedTo string               `json:"reclassified_to,omitempty"`
	Tickets        []string             `json:"tickets,omitempty" doc:"With q: at most 5 tickets it concerns"`
	Truncated      bool                 `json:"truncated,omitempty" doc:"Something was cut; decision.get returns it whole"`
}

// DecisionAnswerBrief is an answer in a list row or the current-state
// view: its kind and option, its words cut and marked, never reworded, and
// who and when.
type DecisionAnswerBrief struct {
	Kind      string `json:"kind" enum:"option,change,other,delegate,final,ratify,override,default"`
	Option    string `json:"option,omitempty" example:"A"`
	Label     string `json:"label,omitempty" doc:"The option's label" example:"Discount first"`
	Text      string `json:"text,omitempty" doc:"Verbatim, cut and marked"`
	Comment   string `json:"comment,omitempty" doc:"Verbatim, cut and marked"`
	By        Actor  `json:"by" doc:"The answerer: id, kind, connection and session"`
	At        int64  `json:"at"`
	ViaToken  bool   `json:"via_token,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
}

// The decisions block of the current-state view (appendix C1, C4; slice
// 2b plan, section 5), which the decision package gives the ticket package
// through ticket.DecisionSource.

// CurrentDecisions are a ticket's decisions in its current-state view:
// open requests blocking it first, then those in force, at most 3 with
// text, then up to 10 more as keys, and a count of superseded decisions.
// Never cut: 3,950 bytes at the write limits (appendix C1).
type CurrentDecisions struct {
	Decisions []DecisionBrief `json:"decisions" doc:"At most 3: open requests blocking the ticket, then those in force"`
	More      []string        `json:"more" doc:"Up to 10 more, as keys" example:"[\"PA-D9\"]"`
	MoreCount int             `json:"more_count" doc:"How many more there are beyond those listed"`
	// Superseded counts the decisions on the ticket a later one superseded.
	Superseded int `json:"superseded"`
}

// DecisionBrief is one decision in the current-state view: an open one's
// question, urgency and deadline, or one in force with its answer.
type DecisionBrief struct {
	Key       string `json:"key" example:"PA-D7"`
	Kind      string `json:"kind" example:"reversal"`
	State     string `json:"state" enum:"open,delegated,answered,defaulted,withdrawn,moot"`
	Question  string `json:"question" doc:"Cut to 160 characters, marked truncated"`
	Urgency   string `json:"urgency,omitempty" enum:"low,normal,high,urgent"`
	Deadline  int64  `json:"deadline,omitempty"`
	Addressee string `json:"addressee,omitempty" example:"role:owner"`
	// Addressees is everyone an open request asks, when it asks more than
	// one (R406): it carries no answer, so the list stays within the
	// block's measure.
	Addressees []string             `json:"addressees,omitempty" doc:"On an open request that asks more than one: everyone it asks, addressee first" example:"[\"lead\",\"role:designer\"]"`
	Answer     *DecisionAnswerBrief `json:"answer,omitempty" doc:"The answer in force: text and comment cut to 200 characters each, never reworded"`
	Supersedes string               `json:"supersedes,omitempty" example:"PA-D3"`
	// Source and Ratification are of an agent's own record alone (BAT-185).
	Source       string `json:"source,omitempty" doc:"On a decision an agent made without asking and recorded: where it can be seen, cut at 60 characters" example:"pull request 47"`
	Ratification string `json:"ratification,omitempty" enum:"pending" doc:"On such a decision: pending until a person confirms or changes it, or it stands"`
	Truncated    bool   `json:"truncated,omitempty"`
}

// DecisionEntryFields are a decision entry's own fields (slice 2b plan,
// section 3): the decision's key, the answer's id, the decision's kind,
// the answer's kind and option, its comment and reasoning byte for byte,
// the decision it superseded, whether it is human-backed, and whether it is
// of an agent's own record. The entry's
// body is the answer's text (Text), byte for byte; its author is the
// answerer, or the system for a default. Only answers write them (I13).
type DecisionEntryFields struct {
	Decision   string `json:"decision" doc:"The decision's key" example:"PA-D7"`
	Answer     string `json:"answer" doc:"The answer's id" example:"da_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Kind       string `json:"kind" doc:"The decision's kind" example:"reversal"`
	AnswerKind string `json:"answer_kind" enum:"option,change,other,delegate,final,ratify,override,default"`
	Option     string `json:"option,omitempty" example:"A"`
	Comment    string `json:"comment,omitempty" doc:"Byte for byte"`
	Reasoning  string `json:"reasoning,omitempty" doc:"Byte for byte"`
	// Images are the answer's pictures, copied byte for byte (I13).
	Images      []DecisionImage `json:"images,omitempty" doc:"The answer's pictures, byte for byte"`
	Supersedes  string          `json:"supersedes,omitempty" doc:"The decision it superseded" example:"PA-D3"`
	HumanBacked bool            `json:"human_backed,omitempty"`
	// Own is of an agent's own record (BAT-185), on each of its entries.
	Own bool `json:"own,omitempty" doc:"The decision is one an agent made without asking and recorded"`
	// Text is the entry's body, the answer's text, kept out of fields.
	Text string `json:"-"`
}

// decision.deadline (system only)

// DecisionDeadlineIn applies a decision's deadline: the deadline job's
// command, one per due decision (ruling R48), which re-checks "open, past
// its deadline, not escalated" under the lock. It has no route.
type DecisionDeadlineIn struct {
	Key string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$" doc:"The decision key" example:"PA-D7"`
}

// DecisionDeadlineOut says what the deadline did: defaulted, escalated, a
// ratification stood, or nothing, when a stale read or a second tick found
// it no longer due.
type DecisionDeadlineOut struct {
	Decision string `json:"decision" example:"PA-D7"`
	Applied  string `json:"applied" enum:"defaulted,escalated,stood,none"`
	EventSeq int64  `json:"event_seq,omitempty"`
}
