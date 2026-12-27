package redact

import (
	"baton/internal/textstore"
)

// The places Baton keeps text a redaction reaches (slice 4 plan, section 4;
// appendix D6), registered by this package for every package that stores
// them, so one list is held to the schema (TestRedactionCoverage): each
// object a redaction targets, its table, the column and the JSON paths in
// it that hold text. A JSON column's paths name its strings: [] steps into
// a list, ** reaches every string below. The events that carry a field's
// text are the object's own whose payloads hold it; the copies are found
// by the object (an answer's decision entries).
var columns = []textstore.Column{
	{Object: "ticket", Table: "ticket", Column: "title"},
	{Object: "ticket", Table: "ticket", Column: "fields", Paths: []string{"**"}},
	{Object: "ticket", Table: "ticket", Column: "signals", Paths: []string{"**"}},
	// A pair judged distinct or dismissed (find-step plan, section 3).
	{Object: "similar_pair", Table: "similar_pair", Column: "because"},
	{Object: "similar_pair", Table: "similar_pair", Column: "reason"},
	{Object: "summary", Table: "summary", Column: "goal"},
	{Object: "summary", Table: "summary", Column: "status"},
	{Object: "summary", Table: "summary", Column: "status_evidence", Paths: []string{"**"}},
	{Object: "summary", Table: "summary", Column: "next_step"},
	{Object: "summary", Table: "summary", Column: "notes"},
	{Object: "entry", Table: "entry", Column: "body"},
	{Object: "entry", Table: "entry", Column: "fields", Paths: []string{"**"}},
	{Object: "entry", Table: "entry", Column: "evidence", Paths: []string{"**"}},
	{Object: "entry", Table: "entry", Column: "reason"},
	{Object: "entry", Table: "entry", Column: "resolution", Paths: []string{"**"}},
	{Object: "decision", Table: "decision", Column: "question"},
	{Object: "decision", Table: "decision", Column: "context"},
	{Object: "decision", Table: "decision", Column: "options",
		Paths: []string{"[].label", "[].explanation", "[].trade_off", "[].images[].caption", "[].images[].alt"}},
	{Object: "decision", Table: "decision", Column: "recommendation", Paths: []string{"reason"}},
	{Object: "decision", Table: "decision", Column: "evidence", Paths: []string{"**"}},
	{Object: "decision", Table: "decision", Column: "looks", Paths: []string{"[].url", "[].label", "[].why"}},
	{Object: "decision", Table: "decision", Column: "source"},
	{Object: "decision_answer", Table: "decision_answer", Column: "text", Copies: answerCopies},
	{Object: "decision_answer", Table: "decision_answer", Column: "comment", Copies: answerCopies},
	{Object: "decision_answer", Table: "decision_answer", Column: "reasoning", Copies: answerCopies},
	{Object: "decision_answer", Table: "decision_answer", Column: "images", Paths: []string{"[].caption", "[].alt"}, Copies: answerCopies},
	{Object: "decision_answer", Table: "decision_answer", Column: "evidence", Paths: []string{"**"}},
	{Object: "decision_answer", Table: "decision_answer", Column: "source"},
	{Object: "decision_answer", Table: "decision_answer", Column: "client_hint"},
	{Object: "leaning", Table: "leaning", Column: "line"},
	{Object: "leaning", Table: "leaning", Column: "other"},
	{Object: "item", Table: "item", Column: "text"},
	{Object: "item", Table: "item", Column: "done_when"},
	{Object: "item", Table: "item", Column: "detail"},
	{Object: "item", Table: "item", Column: "drop_reason"},
	{Object: "item", Table: "item", Column: "evidence", Paths: []string{"**"}},
	{Object: "link", Table: "link", Column: "url"},
	{Object: "wait", Table: "wait", Column: "condition"},
	{Object: "wait", Table: "wait", Column: "reason"},
	{Object: "wait", Table: "wait", Column: "cancel_reason"},
	{Object: "attachment", Table: "attachment", Column: "filename"},
	{Object: "attachment", Table: "attachment", Column: "meta", Paths: []string{"**", "*"}},
	{Object: "attachment", Table: "attachment", Column: "linted_inside"},
	{Object: "attachment", Table: "attachment", Column: "title"},
	{Object: "template_version", Table: "template_version", Column: "fields", Paths: []string{"[].doc", "[].items[].text", "[].items[].done_when"}},
	{Object: "template_version", Table: "template_version", Column: "sections", Paths: []string{"[].heading", "[].hint"}},
	{Object: "proposal", Table: "proposal", Column: "reason"},
	{Object: "proposal", Table: "proposal", Column: "body", Paths: []string{"**"}},
	{Object: "proposal", Table: "proposal", Column: "decide_reason"},
	{Object: "proposal", Table: "proposal", Column: "outcome", Paths: []string{"[].detail"}},
	// The values no operation changes (R167): a retired template's reason,
	// a removed rule's or allow entry's rule, pattern and reason.
	{Object: "template", Table: "template", Column: "retire_reason"},
	{Object: "lint_rule", Table: "lint_rule", Column: "rule"},
	{Object: "lint_rule", Table: "lint_rule", Column: "pattern"},
	{Object: "lint_rule", Table: "lint_rule", Column: "reason"},
	{Object: "lint_allow", Table: "lint_allow", Column: "rule"},
	{Object: "lint_allow", Table: "lint_allow", Column: "pattern"},
	{Object: "lint_allow", Table: "lint_allow", Column: "reason"},
	{Object: "claim", Table: "claim", Column: "progress_note"},
	{Object: "claim", Table: "claim", Column: "work"},
	{Object: "claim", Table: "claim", Column: "end_reason"},
	{Object: "saved_view", Table: "saved_view", Column: "name"},
	{Object: "saved_view", Table: "saved_view", Column: "filter", Paths: []string{"**"}},
	// Design documents (design-docs plan, section 3; R320): a version's
	// text, its sections' headings and its note, a comment's quote and
	// body, an ask's note.
	{Object: "document_version", Table: "document_version", Column: "text"},
	{Object: "document_version", Table: "document_version", Column: "sections", Paths: []string{"[].heading"}},
	{Object: "document_version", Table: "document_version", Column: "note"},
	{Object: "document_comment", Table: "document_comment", Column: "quote"},
	{Object: "document_comment", Table: "document_comment", Column: "body"},
	{Object: "document_ask", Table: "document_ask", Column: "note"},
}

// heldState is the state from which no operation changes an object's
// text, and only its rows in that state are places a redaction reaches: a
// template once retired, a rule or allow entry once removed. An active
// rule's or entry's pattern and reason change through its update, and its
// rule through its removal, so an event of it waits for that (edit_first).
var heldState = map[string]string{"template": "retired", "lint_rule": "removed", "lint_allow": "removed"}

// onlyHeld is the SQL condition, after AND, that keeps an object's rows to
// those a redaction reaches: "" for an object whose every row is one.
func onlyHeld(object string) string {
	if s := heldState[object]; s != "" {
		return " AND state = '" + s + "'"
	}
	return ""
}

// derived are the columns that keep a case-folded copy of registered text
// for search: a redaction replaces the folded text there too.
var derived = map[string][]string{"decision": {"search_text"}}

// Exempt are the text columns no redaction reaches, by table.column or
// table.*, each with why (TestRedactionCoverage).
var Exempt = map[string]string{
	"actor.*":                    "identity: handles and names are linted at enrolment and sit in hashed actor columns (risk table)",
	"connection.*":               "identity and access, of the instance",
	"credential.*":               "identity and access, of the instance",
	"credential_use.*":           "bookkeeping of a credential's last use",
	"enrolment_request.*":        "identity and access, of the instance",
	"membership.*":               "access: handles and role labels",
	"provisioning_grant.*":       "access, of the instance",
	"session.*":                  "identity: a session's reported client",
	"session_seen.*":             "bookkeeping",
	"security_event.*":           "the security stream: rule ids and addresses, never text",
	"instance.*":                 "the instance's hashes and versions",
	"read_marker.*":              "bookkeeping of what a person has read",
	"finished_read.*":            "bookkeeping of the Finished rows a person dismissed",
	"said_done_read.*":           "bookkeeping of the said-done rows a person answered Not done",
	"entry_mention.*":            "ids: an entry and a member it mentions, never text",
	"agent_check.*":              "an agent check kept: the agent's id, the warning's code and the object by id, never text",
	"session_seq.*":              "bookkeeping of what a session's digest delivered",
	"event.*":                    "events are reached by the event pass: a carrying payload becomes the marker whole",
	"event_audience.*":           "who an event is for",
	"idempotency.*":              "stored responses are reached by the response pass, emptied as ruling 9 has it",
	"workspace.*":                "the workspace's key, name and config, an admin's settings",
	"ticket_label.*":             "labels the config declares",
	"ticket_assignee.*":          "assignees by id",
	"pickup.*":                   "pick-up records: the item, its agent and person by id, times, and the sweep's own note, never text a member wrote",
	"pickup_start.*":             "when pick-up began in a workspace",
	"ticket_auto_assign.*":       "automatic assignment's pick: actors, tickets and the question by id, reason and detail codes and counts, never text",
	"decision_about.*":           "ids",
	"attachment_ref.*":           "derived: what text cites, rebuilt from it",
	"ticket_profile.*":           "derived: a ticket's terms, rebuilt when a ticket, summary, entry or link that sourced them is redacted",
	"ticket_signal.*":            "derived: a ticket's signal rows, rebuilt when a ticket, entry or link that sourced them is redacted",
	"search_text.*":              "derived: the folded copy of a ticket's texts, made anew when one of them is redacted",
	"search_fill.*":              "ids: the tickets whose folded copy is still to be made",
	"similar_pair.judged":        "distinct or dismissed",
	"similar_pair.id":            "ids",
	"similar_pair.ticket_a_id":   "ids",
	"similar_pair.ticket_b_id":   "ids",
	"similar_pair.actor_id":      "ids",
	"wait.moved_from":            "the id of the ticket a merge moved the wait from",
	"wait.retargeted_from":       "the id of the ticket a wait waited on before a merge of that ticket retargeted it",
	"item.moved_from":            "the id of the ticket a merge moved the item from",
	"blob.*":                     "a file's hash, type and store keys; a file's redaction deletes its bytes",
	"blob_job.*":                 "bookkeeping jobs",
	"lint_rule.*":                "a workspace's rules: kinds, hashes and states; an active rule's text changes through lint_rule.update and lint_rule.remove",
	"lint_allow.*":               "a workspace's allow entries: kinds, hashes and states; an active entry's text changes through lint_allow.update and lint_allow.remove",
	"lint_ruleset.*":             "hashes",
	"template.*":                 "a template's key, kind and state, an editor's settings",
	"focus.body":                 "the focus's arc keys, counts and release name, settings at the arcs permission's edit level",
	"redaction.*":                "the redaction's own record: targets by id, the marker and why, never the text",
	"claim.idle_stop":            "which idle clock stopped a claim's renewals: no_progress or no_change, never text",
	"decision.search_text":       "derived: the case-folded copy the decision's redaction rewrites",
	"document_ref.*":             "derived: the names a document's current version cites, rebuilt from its text on each save",
	"document_comment_mention.*": "ids: a document comment and a member it mentions, never text",
	"summary_mention.*":          "ids: a ticket's summary by version and field, a member it mentions and its writer, never text",
	"item_mention.*":             "ids: a step by version, a member its detail mentions and its writer, never text",
	"shared_with.*":              "a share: its subject by id, the party (a handle or role:<label>), the level and the sharer's id, never text",
	"document.repo_path":         "the repository path a document was imported from, linted as text in doc.import's request",
	"document.repo_commit":       "the commit a document was imported from, a hash",
}

// exemptColumn lists the id, key, kind, state and reference columns of the
// registered tables, which hold no text a person writes.
var exemptColumn = map[string]bool{}

func init() {
	for _, c := range []string{
		"ticket.id", "ticket.type", "ticket.state", "ticket.priority", "ticket.created_by", "ticket.updated_by", "ticket.parent_id",
		"ticket.template_version_id",
		"summary.ticket_id", "summary.status_confidence", "summary.edited_by", "summary.created_by", "summary.updated_by",
		"entry.id", "entry.ticket_id", "entry.type", "entry.confidence", "entry.evidence_key", "entry.addressee", "entry.target_entry_id",
		"entry.state", "entry.superseded_by", "entry.author_id", "entry.author_kind", "entry.author_session_id", "entry.author_connection_id",
		"entry.closed_by", "entry.decision_answer_id", "entry.template_version_id", "entry.imported_from", "entry.created_by",
		"entry.updated_by", "entry.decision_id",
		"decision.id", "decision.kind", "decision.default_option", "decision.on_deadline", "decision.on_deadline_sent", "decision.addressee", "decision.addressees",
		"decision.urgency", "decision.state", "decision.ratification", "decision.ratified_by", "decision.effective_answer_id",
		"decision.supersedes_id", "decision.superseded_by_id", "decision.reclassified_to_id", "decision.unrelated_to", "decision.delegated_to",
		"decision.raised_by", "decision.raised_by_kind", "decision.raised_credential", "decision.raised_session_id",
		"decision.raised_connection_id", "decision.taken_by", "decision.created_by", "decision.updated_by",
		"decision_answer.id", "decision_answer.decision_id", "decision_answer.kind", "decision_answer.option_key", "decision_answer.delegate_to",
		"decision_answer.overrides_answer_id", "decision_answer.addressee", "decision_answer.answered_by", "decision_answer.answered_by_kind",
		"decision_answer.credential", "decision_answer.credential_id", "decision_answer.session_id", "decision_answer.connection_id",
		"decision_answer.host_label", "decision_answer.acting_role", "decision_answer.client", "decision_answer.batch",
		"decision_answer.created_by", "decision_answer.updated_by",
		"leaning.id", "leaning.subject", "leaning.subject_id", "leaning.actor_id", "leaning.option_key", "leaning.created_by", "leaning.updated_by",
		"item.id", "item.ticket_id", "item.state", "item.owner", "item.confidence", "item.source_decision_id", "item.source_entry_id", "item.source_item",
		"item.closed_by", "item.created_by", "item.updated_by",
		"link.id", "link.ticket_id", "link.kind", "link.target_ticket_id", "link.url_kind", "link.live_status", "link.removed_by",
		"link.created_by", "link.updated_by",
		"wait.id", "wait.ticket_id", "wait.kind", "wait.target", "wait.owed_by", "wait.owed_to", "wait.state", "wait.closed_by",
		"wait.parked_by", "wait.created_by", "wait.updated_by",
		"attachment.id", "attachment.ticket_id", "attachment.entry_id", "attachment.blob_sha256", "attachment.media_type", "attachment.kind",
		"attachment.redacted_by", "attachment.withdrawn_by", "attachment.created_by", "attachment.updated_by",
		"template_version.id", "template_version.template_id", "template_version.key", "template_version.target_kind",
		"template_version.target", "template_version.body_hash", "template_version.proposal_id", "template_version.created_by",
		"template_version.updated_by",
		"proposal.id", "proposal.operation", "proposal.params", "proposal.body_hash", "proposal.state", "proposal.proposed_by",
		"proposal.proposed_by_kind", "proposal.proposed_credential", "proposal.proposed_session_id", "proposal.proposed_connection_id",
		"proposal.decided_by", "proposal.created_by", "proposal.updated_by", "proposal.move_from", "proposal.move_roles",
		"claim.id", "claim.ticket_id", "claim.session_id", "claim.actor_id", "claim.connection_id", "claim.acting_role", "claim.state",
		"claim.ended_by", "claim.replaces", "claim.created_by", "claim.updated_by",
		"saved_view.id", "saved_view.owner", "saved_view.created_by", "saved_view.updated_by",
		"focus.created_by", "focus.updated_by", "focus.proposal", "membership.arcs",
		"document.ticket_id", "document.agent_actor_id", "document.created_by", "document.updated_by",
		"document_version.created_by", "document_version.updated_by", "document_comment.created_by", "document_comment.updated_by",
		"document_ask.created_by", "document_ask.updated_by",
		"document_version.id", "document_version.ticket_id", "document_version.body_hash", "document_version.saved_by",
		"document_version.approved_by", "document_version.approver_session_id", "document_version.proposal_id",
		"document_version.import_commit",
		"document_comment.id", "document_comment.ticket_id", "document_comment.section_id", "document_comment.reply_to",
		"document_comment.actor_id", "document_comment.resolved_by",
		"document_ask.id", "document_ask.ticket_id", "document_ask.section_ids", "document_ask.agent_actor_id", "document_ask.asked_by",
	} {
		exemptColumn[c] = true
	}
}

// Classified reports whether table.column is registered, derived or
// exempt, and why when exempt.
func Classified(table, column string) (registered bool, why string) {
	for _, c := range textstore.Columns() {
		if c.Table == table && c.Column == column {
			return true, ""
		}
	}
	if w, ok := Exempt[table+"."+column]; ok {
		return false, w
	}
	if w, ok := Exempt[table+".*"]; ok {
		return false, w
	}
	if exemptColumn[table+"."+column] {
		return false, "an id, key, kind, state or reference"
	}
	return false, ""
}
