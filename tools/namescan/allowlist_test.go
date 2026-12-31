package namescan

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The places each user-text field of the API is stored (RT2-21; R117a),
// the copies of the names built from it
// included. A field is named "Struct.json" by its Go struct in internal/api
// and its JSON name, or "Struct.?name" for a path or query parameter. A
// place is one of:
//
//	row TABLE.COLUMN          a whole column
//	row TABLE.COLUMN PATH     a path inside a JSON column
//	event TYPE PATH           a path inside an event type's payload
//	actor PATH                a path inside an event's actor record
//	object_id TYPE            an event's object_id, for an object type
//	key row TABLE.COLUMN PATH a key inside a JSON column
//	key event TYPE PATH       a key inside an event type's payload
//
// A PATH is dotted, "[]" after a key for each element of an array under it,
// "*" for any one key, and a final "**" for everything below.
var textPlaces = map[string][]string{
	"AgentCreateBody.display_name": {"row actor.display_name", "event agent.created display_name", "row proposal.body display_name", "event proposal.created body.display_name"},
	"AgentCreateBody.handle":       {"row actor.handle", "event agent.created handle", "row proposal.body handle", "event proposal.created body.handle", "row idempotency.response_body agent.handle", "actor handle"},
	"AgentCreateBody.roles":        {"row membership.role_labels", "event member.added roles[]"},
	"AgentUpdateBody.display_name": {"row actor.display_name", "event agent.updated changes.display_name"},
	"AgentUpdateIn.?handle":        {"row idempotency.target handle", "event agent.updated handle"},
	"AuthLoginBody.handle":         {"row security_event.bucket"},
	"ConfigChangeBody.config": {"row workspace.config **", "event config.changed config.**", "event ticket.state_remapped from_label", "event ticket.state_remapped to_label", "row proposal.body config.**", "event proposal.created body.config.**",
		"key row workspace.config fields.*", "key row workspace.config columns.*", "key event config.changed config.fields.*", "key event config.changed config.columns.*"},
	"ConnectionAddBody.host_label":          {"row connection.host_label", "event connection.added host_label", "row proposal.body host_label", "event proposal.created body.host_label", "actor host_label"},
	"ConnectionAddBody.responsible":         {"row proposal.body responsible", "event proposal.created body.responsible", "actor responsible"},
	"ConnectionAddIn.?handle":               {"row idempotency.target handle", "row proposal.params handle", "event proposal.created params.handle"},
	"ConnectionConfirmIn.?handle":           {"row idempotency.target handle"},
	"ConnectionEnrollBody.host_label":       {"event connection.enrolled host_label"},
	"ConnectionReissueCodeIn.?handle":       {"row idempotency.target handle"},
	"ConnectionRevokeBody.reason":           {"row connection.revoke_reason", "event connection.revoked reason", "row proposal.body reason", "event proposal.created body.reason"},
	"ConnectionRevokeIn.?handle":            {"row idempotency.target handle", "row proposal.params handle", "event proposal.created params.handle"},
	"ConnectionUpdateIn.?handle":            {"row idempotency.target handle", "row proposal.params handle", "event proposal.created params.handle"},
	"ConnectionAddWorkspaceIn.?handle":      {"row idempotency.target handle"},
	"ConnectionUpdateItem.handle":           {"row idempotency.target handle"},
	"DecisionAmendBody.kind":                {"row decision.kind", "event decision.amended kind"},
	"DecisionAmendBody.question":            {"row decision.question", "row decision.search_text", "event decision.amended question"},
	"DecisionAmendFields.context":           {"row decision.context", "row decision.search_text", "event decision.amended context"},
	"DecisionAmendIn.?key":                  {"row idempotency.target key", "event decision.amended key"},
	"DecisionAnswerFields.client_hint":      {"row decision_answer.client_hint", "event decision.answered client_hint"},
	"DecisionAnswerFields.comment":          {"row decision_answer.comment", "event decision.answered comment", "row entry.fields comment", "event entry.appended fields.comment"},
	"DecisionAnswerFields.reasoning":        {"row decision_answer.reasoning", "event decision.answered reasoning", "row entry.fields reasoning", "event entry.appended fields.reasoning"},
	"DecisionAnswerFields.text":             {"row decision_answer.text", "event decision.answered text", "row entry.body", "event entry.appended body"},
	"DecisionAnswerIn.?key":                 {"row idempotency.target key", "event decision.answered key"},
	"DecisionAnswerItem.decision":           {"event decision.answered key", "row idempotency.response_body results[].key"},
	"DecisionOption.explanation":            {"row decision.options **", "event decision.raised options.**", "event decision.amended options.**"},
	"DecisionOption.label":                  {"row decision.options **", "event decision.raised options.**", "event decision.amended options.**"},
	"DecisionOption.trade_off":              {"row decision.options **", "event decision.raised options.**", "event decision.amended options.**"},
	"DecisionRaiseBody.kind":                {"row decision.kind", "event decision.raised kind"},
	"DecisionRaiseBody.question":            {"row decision.question", "row decision.search_text", "event decision.raised question"},
	"DecisionRaiseFields.context":           {"row decision.context", "row decision.search_text", "event decision.raised context"},
	"DecisionReclassifyBody.kind":           {"row decision.kind", "event decision.reclassified to", "event decision.raised kind"},
	"DecisionReclassifyIn.?key":             {"row idempotency.target key", "event decision.reclassified key"},
	"DecisionRecommendation.reason":         {"row decision.recommendation **", "event decision.raised recommendation.**", "event decision.amended recommendation.**"},
	"DecisionRecordAnswer.comment":          {"row decision_answer.comment", "event decision.recorded answer.comment", "row entry.fields comment", "event entry.appended fields.comment"},
	"DecisionRecordAnswer.text":             {"row decision_answer.text", "event decision.recorded answer.text", "row entry.body", "event entry.appended body"},
	"DecisionRecordFields.context":          {"row decision.context", "row decision.search_text", "event decision.recorded context"},
	"DecisionRecordBody.kind":               {"row decision.kind", "event decision.recorded kind"},
	"DecisionRecordBody.question":           {"row decision.question", "row decision.search_text", "event decision.recorded question"},
	"DecisionRecordBody.source":             {"row decision_answer.source", "event decision.recorded source", "event decision.recorded answer.source"},
	"DecisionReopenBody.reason":             {"event decision.reopened reason"},
	"DecisionReopenIn.?key":                 {"row idempotency.target key", "event decision.reopened key"},
	"DecisionShareIn.?key":                  {"row idempotency.target key", "event decision.shared key"},
	"DecisionShareBody.to":                  {"row decision.addressees []", "row decision.addressee", "row shared_with.party", "event decision.shared to[]", "event decision.shared addressees[]"},
	"DecisionLeanIn.?key":                   {"row idempotency.target key", "event decision.leaned key"},
	"DecisionLeanBody.option":               {"row leaning.option_key", "event decision.leaned option", "event decision.answered leanings[].option"},
	"DecisionLeanBody.line":                 {"row leaning.line", "event decision.leaned line", "event decision.answered leanings[].line"},
	"DecisionLeanBody.other":                {"row leaning.other", "event decision.leaned other", "event decision.answered leanings[].other"},
	"ApprovalShareIn.?key":                  {"row idempotency.target key", "event approval.shared ticket"},
	"ApprovalShareBody.to":                  {"row shared_with.party", "event approval.shared to[]", "event approval.shared owed_by[]"},
	"ApprovalLeanIn.?key":                   {"row idempotency.target key", "event approval.leaned ticket"},
	"ApprovalLeanBody.line":                 {"row leaning.line", "event approval.leaned line"},
	"DecisionTakeIn.?key":                   {"row idempotency.target key", "event decision.taken key"},
	"DecisionWithdrawBody.reason":           {"event decision.withdrawn reason"},
	"DecisionWithdrawIn.?key":               {"row idempotency.target key", "event decision.withdrawn key"},
	"EnrolmentApproveBody.responsible":      {"actor responsible"},
	"EnrolmentDenyBody.reason":              {"row enrolment_request.deny_reason", "event enrolment.denied reason"},
	"EnrolmentRequestBody.agent":            {"row enrolment_request.requested agent", "event enrolment.requested agent", "row actor.handle", "event agent.created handle"},
	"EnrolmentRequestBody.host_label":       {"row enrolment_request.host_label", "event enrolment.requested host_label", "row connection.host_label", "event connection.added host_label", "actor host_label"},
	"EnrolmentRequestBody.note":             {"row enrolment_request.requested note"},
	"EnrolmentWorkspace.role":               {"row enrolment_request.requested workspaces[].role", "row enrolment_request.granted workspaces[].role", "event enrolment.requested workspaces[].role", "event enrolment.approved workspaces[].role", "row membership.role_labels", "event member.added roles[]"},
	"EntryAppendBody.body":                  {"row entry.body", "event entry.appended body"},
	"EntryFields.addressee":                 {"row entry.addressee", "row entry.fields addressee", "event entry.appended fields.addressee"},
	"EntryFields.at":                        {"row entry.fields at", "event entry.appended fields.at"},
	"EntryFields.severity":                  {"row entry.fields severity", "event entry.appended fields.severity"},
	"EntrySetStateBody.reason":              {"row entry.reason", "event entry.state_set reason"},
	"EvidenceRef.url":                       {"row entry.evidence **", "event entry.appended evidence.**", "row summary.status_evidence **", "event summary.updated set.status_evidence[].url", "row decision.evidence **", "event decision.raised evidence.**", "row decision_answer.evidence **", "event decision.answered evidence.**", "row item.evidence **", "event item.added evidence.**", "event item.updated set.evidence.**", "event item.updated was.evidence.**"},
	"GrantCreateBody.agents":                {"event grant.created agents[]"},
	"GrantCreateBody.roles":                 {"row provisioning_grant.roles", "event grant.created roles[]"},
	"GrantRevokeBody.reason":                {"row provisioning_grant.revoke_reason", "event grant.revoked reason", "event grant.cascaded reason"},
	"HandoffFields.next":                    {"row entry.fields next[]", "event entry.appended fields.next[]"},
	"HandoffFields.stopped_at":              {"row entry.fields stopped_at", "event entry.appended fields.stopped_at"},
	"MeUpdateBody.display_name":             {"row actor.display_name", "event person.updated changes.display_name"},
	"MemberAddBody.handle":                  {"event member.added handle", "row idempotency.response_body member.handle", "row proposal.body handle", "event proposal.created body.handle"},
	"MemberAddBody.roles":                   {"row membership.role_labels", "event member.added roles[]", "row proposal.body roles[]", "event proposal.created body.roles[]"},
	"MemberRemoveBody.reason":               {"event member.removed reason", "row proposal.body reason", "event proposal.created body.reason"},
	"MemberRemoveIn.?handle":                {"row idempotency.target handle", "event member.removed handle", "row proposal.params handle", "event proposal.created params.handle"},
	"MemberUpdateBody.roles":                {"row membership.role_labels", "event member.updated roles[]", "event member.updated was.roles[]", "row proposal.body roles[]", "event proposal.created body.roles[]"},
	"MemberUpdateIn.?handle":                {"row idempotency.target handle", "event member.updated handle", "row proposal.params handle", "event proposal.created params.handle"},
	"PasswordLinkAcceptBody.display_name":   {"row actor.display_name"},
	"PersonCreateBody.display_name":         {"row actor.display_name", "event person.created display_name"},
	"PersonCreateBody.handle":               {"row actor.handle", "event person.created handle", "row idempotency.response_body person.handle", "actor handle"},
	"PersonResetLinkIn.?handle":             {"row idempotency.target handle"},
	"PersonUpdateBody.display_name":         {"row actor.display_name", "event person.updated changes.display_name"},
	"PersonUpdateIn.?handle":                {"row idempotency.target handle", "event person.updated handle"},
	"ProposalCreateBody.params":             {"row proposal.params handle", "row proposal.params ws", "row proposal.params key", "event proposal.created params.handle", "event proposal.created params.ws", "event proposal.created params.key"},
	"ProposalCreateBody.reason":             {"row proposal.reason", "event proposal.created reason"},
	"ProposalDenyBody.reason":               {"row proposal.decide_reason", "event proposal.denied reason"},
	"ProposalWithdrawBody.reason":           {"row proposal.decide_reason", "event proposal.withdrawn reason"},
	"ProvisionConnectionAddBody.host_label": {"row connection.host_label", "event connection.added host_label", "event grant.used host_label", "actor host_label"},
	"ProvisionMemberAddBody.agent":          {"row actor.handle", "event agent.created handle", "event member.added handle", "row idempotency.response_body member.handle"},
	"ProvisionMemberAddBody.roles":          {"row membership.role_labels", "event member.added roles[]", "event member.updated roles[]", "event grant.used roles_added[]"},
	"Resolution.url":                        {"row entry.resolution url", "event entry.state_set resolution.url"},
	"SessionStartBody.acting_roles":         {"row session.acting_roles **", "event session.started acting_roles.*", "actor role"},
	"SessionStartBody.harness":              {"row session.harness", "event session.started harness", "actor harness"},
	"SessionStartBody.harness_version":      {"row session.harness_version", "event session.started harness_version", "actor harness_version"},
	"SessionStartBody.host_label":           {"row session.reported_host_label", "event session.started host_label_reported", "actor host_label"},
	"SessionStartBody.model":                {"row session.model", "event session.started model", "actor model"},
	"SetupCompleteBody.display_name":        {"row actor.display_name", "event person.created display_name"},
	"SetupCompleteBody.handle":              {"row actor.handle", "event person.created handle", "event setup.completed handle", "actor handle"},
	"SetupCompleteBody.workspace_key":       {"row workspace.key", "event workspace.created key", "object_id workspace", "object_id config"},
	"SetupCompleteBody.workspace_name":      {"row workspace.name", "event workspace.created name"},
	"SummaryFields.goal":                    {"row summary.goal", "event summary.updated set.goal", "event ticket.created summary.goal", "row entry.body", "event entry.appended body"},
	"SummaryFields.next_step":               {"row summary.next_step", "event summary.updated set.next_step", "event ticket.created summary.next_step", "row entry.body", "event entry.appended body"},
	"SummaryFields.notes":                   {"row summary.notes", "event summary.updated set.notes", "event ticket.created summary.notes", "row entry.body", "event entry.appended body"},
	"SummaryFields.status":                  {"row summary.status", "event summary.updated set.status", "event ticket.created summary.status", "row entry.body", "event entry.appended body"},
	"TicketCreateBody.assignees":            {"event ticket.created assignees[].handle"},
	"TicketCreateBody.labels":               {"row ticket_label.label", "event ticket.created labels[]"},
	"TicketCreateBody.priority":             {"row ticket.priority", "event ticket.created priority"},
	"TicketCreateBody.title":                {"row ticket.title", "event ticket.created title", "row entry.body", "event entry.appended body"},
	"TicketCreateBody.type":                 {"row ticket.type", "event ticket.created type"},
	"TicketTransitionBody.reason":           {"event ticket.transitioned reason", "row proposal.body reason", "event proposal.created body.reason"},
	"TicketAsk.text":                        {"row item.text", "event item.added text", "row item.detail", "event item.added detail"},
	"TicketTransitionManyBody.reason":       {"event ticket.transitioned reason"},
	"TicketTransitionBody.to":               {"row ticket.state", "event ticket.transitioned to"},
	"TicketTransitionManyBody.to":           {"row ticket.state", "event ticket.transitioned to"},
	"TicketTransitionManyItem.key":          {"event ticket.transitioned key", "row idempotency.response_body results[].key"},
	"TicketTransitionBody.proposal":         {"event proposal.approved key"},
	"ArcMove.key":                           {"row proposal.body moves[].key", "event proposal.created body.moves[].key", "event ticket.transitioned key"},
	"ArcMove.reason":                        {"row proposal.body moves[].reason", "event proposal.created body.moves[].reason", "event ticket.transitioned reason"},
	"ArcMove.to":                            {"row proposal.body moves[].to", "event proposal.created body.moves[].to", "row ticket.state", "event ticket.transitioned to"},
	"ArcsMoveBody.proposal":                 {"event proposal.approved key"},
	"TicketUpdateBody.assignees":            {"event ticket.updated set.assignees[].handle", "event ticket.updated was.assignees[].handle"},
	"TicketUpdateBody.labels":               {"row ticket_label.label", "event ticket.updated set.labels[]", "event ticket.updated was.labels[]"},
	"TicketUpdateBody.priority":             {"row ticket.priority", "event ticket.updated set.priority", "event ticket.updated was.priority"},
	"TicketUpdateBody.title":                {"row ticket.title", "event ticket.updated set.title", "event ticket.updated was.title"},
	"TicketUpdateBody.type":                 {"row ticket.type", "event ticket.updated set.type", "event ticket.updated was.type"},
	"TokenCreateBody.label":                 {"row credential.label", "event credential.issued label", "row idempotency.response_body token.label"},
	"WorkPointer.branch":                    {"row entry.fields work.branch", "event entry.appended fields.work.branch"},
	"WorkPointer.head":                      {"row entry.fields work.head", "event entry.appended fields.work.head"},
	"WorkPointer.paths":                     {"row entry.fields work.paths[]", "event entry.appended fields.work.paths[]"},
	"WorkspaceCreateBody.admin":             {"event member.added handle"},
	"WorkspaceCreateBody.name":              {"row workspace.name", "event workspace.created name"},
	"WorkspaceGrantJoin.roles": {"row workspace_grant.join_roles", "event workspace_grant.created join_roles[]", "row membership.role_labels",
		"event member.added roles[]"},
	"ProvisionWorkspaceCreateBody.name": {"row workspace.name", "event workspace.created name", "event workspace_grant.used name"},
	"WorkspaceJoin.roles": {"row proposal.body join.roles[]", "event proposal.created body.join.roles[]", "row membership.role_labels",
		"event member.added roles[]", "event connection.updated roles.*[]"},

	// Slice 2c's text (slice 2c plan, section 2): waits, items and links,
	// a decision's looks, and the tickets a decision is about. The places
	// are where the slice's writers store each; R118 has the code that
	// writes them correct this map.
	"WaitAddBody.target": {"row wait.target", "event wait.added target", "event wait.added name", "event wait.satisfied target",
		"event wait.cancelled target", "event wait.closed target", "event wait.reopened target"},
	"WaitAddBody.reason":         {"row wait.reason", "event wait.added reason"},
	"WaitCondition.ref":          {"row wait.condition", "event wait.added condition.ref", "event wait.cancelled condition.ref"},
	"WaitCondition.event":        {"row wait.condition", "event wait.added condition.event", "event wait.cancelled condition.event"},
	"WaitCondition.status":       {"row wait.condition", "event wait.added condition.status", "event wait.cancelled condition.status"},
	"WaitCloseBody.reason":       {"event wait.closed reason"},
	"WaitWithdrawBody.reason":    {"row wait.cancel_reason", "event wait.cancelled reason"},
	"WaitCancelBody.reason":      {"row wait.cancel_reason", "event wait.cancelled reason"},
	"ItemAddBody.text":           {"row item.text", "event item.added text"},
	"ItemAddBody.done_when":      {"row item.done_when", "event item.added done_when"},
	"ItemAddBody.detail":         {"row item.detail", "event item.added detail"},
	"ItemUpdateFields.text":      {"row item.text", "event item.updated set.text", "event item.updated was.text", "row proposal.body fields.text", "event proposal.created body.fields.text"},
	"ItemUpdateFields.done_when": {"row item.done_when", "event item.updated set.done_when", "event item.updated was.done_when", "row proposal.body fields.done_when", "event proposal.created body.fields.done_when"},
	"ItemUpdateFields.detail":    {"row item.detail", "event item.updated set.detail", "event item.updated was.detail", "row proposal.body fields.detail", "event proposal.created body.fields.detail"},
	"ItemUpdateBody.reason":      {"row item.drop_reason", "event item.updated reason", "row proposal.body reason", "event proposal.created body.reason"},
	"ItemUpdateBody.proposal":    {"event proposal.approved key"},
	// Slice 2d: a hand-off written in one command is a handoff entry; its
	// move and settled items are stored as a move's and an update's are.
	"HandoffWriteBody.stopped_at": {"row entry.fields stopped_at", "event handoff.written stopped_at"},
	"HandoffWriteBody.next":       {"row entry.fields next[]", "event handoff.written next[]"},
	"HandoffWriteBody.body":       {"row entry.body", "event handoff.written body"},
	"HandoffMove.to":              {"row ticket.state", "event ticket.transitioned to"},
	"HandoffMove.reason":          {"event ticket.transitioned reason"},
	"ItemSettleEntry.reason":      {"row item.drop_reason", "event item.updated reason"},
	"ItemSettleEntry.ticket":      {"event item.added ticket"},
	"ConfigChangeBody.state_map": {"event config.changed state_map.**", "key event config.changed state_map.*", "row proposal.body state_map.**",
		"key row proposal.body state_map.*", "event proposal.created body.state_map.**", "key event proposal.created body.state_map.*"},
	"LinkAddBody.url":     {"row link.url", "event link.added url", "event link.removed url"},
	"LinkAddBody.reason":  {"row wait.reason", "event wait.added reason"},
	"DecisionLook.url":    {"row decision.looks **", "event decision.raised looks.**", "event decision.amended looks.**", "event decision.recorded looks.**"},
	"DecisionLook.label":  {"row decision.looks **", "event decision.raised looks.**", "event decision.amended looks.**", "event decision.recorded looks.**"},
	"DecisionLook.why":    {"row decision.looks **", "event decision.raised looks.**", "event decision.amended looks.**", "event decision.recorded looks.**"},
	"OptionLook.fragment": {"row decision.options **", "event decision.raised options.**", "event decision.amended options.**", "event decision.recorded options.**"},

	// Slice 4's text (slice 4 plan, section 2's Names): an attachment's
	// filename and metadata, a picture's caption and alt text, a lint
	// rule's and an allow entry's id and reason, a template's key, type,
	// fields and sections, a redaction's reason, which its marker carries,
	// and the template a ticket, entry or decision is made from. The places
	// are where the slice's writers store each; R118 has the code that
	// writes them correct this map.
	"AttachmentUploadBody.filename": {"row attachment.filename", "event attachment.uploaded filename", "event attachment.withdrawn filename"},
	"AttachmentUploadBody.meta":     {"row attachment.meta **", "key row attachment.meta *", "event attachment.uploaded meta.**", "key event attachment.uploaded meta.*"},
	"AttachmentUploadIn.?key":       {"row idempotency.target key", "event attachment.uploaded ticket"},
	"AttachmentWithdrawIn.?key":     {"row idempotency.target key", "event attachment.withdrawn ticket"},
	"DecisionImage.alt":             {"row decision.options **", "event decision.raised options.**", "event decision.amended options.**", "event decision.recorded options.**", "row decision_answer.images **", "event decision.answered images.**", "event decision.recorded answer.images.**", "row entry.fields images.**", "event entry.appended fields.images.**"},
	"DecisionImage.caption":         {"row decision.options **", "event decision.raised options.**", "event decision.amended options.**", "event decision.recorded options.**", "row decision_answer.images **", "event decision.answered images.**", "event decision.recorded answer.images.**", "row entry.fields images.**", "event entry.appended fields.images.**"},
	"DecisionRaiseFields.template":  {"event decision.raised template"},
	"EntryAppendBody.template":      {"event entry.appended template"},
	"TicketCreateBody.template":     {"event ticket.created template"},
	"LintAllowAddBody.proposal":     {"event lint_allow.added proposal", "event proposal.approved key"},
	"LintAllowAddBody.reason":       {"row lint_allow.reason", "event lint_allow.added reason", "row proposal.body reason", "event proposal.created body.reason"},
	"LintAllowAddBody.rule":         {"row lint_allow.rule", "event lint_allow.added rule", "row proposal.body rule", "event proposal.created body.rule"},
	"LintAllowAddIn.?ws":            {"row idempotency.target ws", "row proposal.params ws", "event proposal.created params.ws"},
	"LintAllowRemoveBody.reason":    {"event lint_allow.removed reason"},
	"LintAllowRemoveIn.?ws":         {"row idempotency.target ws"},
	"LintAllowUpdateBody.reason":    {"row lint_allow.reason", "event lint_allow.updated reason"},
	"LintAllowUpdateIn.?ws":         {"row idempotency.target ws"},
	"LintRuleAddBody.reason":        {"row lint_rule.reason", "event lint_rule.added reason"},
	"LintRuleAddBody.rule":          {"row lint_rule.rule", "event lint_rule.added rule"},
	"LintRuleAddIn.?ws":             {"row idempotency.target ws"},
	"LintRuleRemoveBody.reason":     {"event lint_rule.removed reason"},
	"LintRuleRemoveIn.?ws":          {"row idempotency.target ws"},
	"LintRuleUpdateBody.reason":     {"row lint_rule.reason", "event lint_rule.updated reason"},
	"LintRuleUpdateIn.?ws":          {"row idempotency.target ws"},
	"RedactionApplyBody.reason": {"row redaction.reason", "row redaction.marker", "event redaction.applied reason", "event redaction.applied marker",
		"row idempotency.response_body redaction.marker"},
	"RedactionApplyIn.?ws":      {"row idempotency.target ws"},
	"TemplateActivateIn.?key":   {"row idempotency.target key", "event template.activated key"},
	"TemplateActivateIn.?ws":    {"row idempotency.target ws"},
	"TemplateEditBody.proposal": {"event template.edited proposal", "event proposal.approved key"},
	"TemplateEditBody.target":   {"row template_version.target", "event template.edited target", "row proposal.body target", "event proposal.created body.target"},
	"TemplateEditIn.?key": {"row idempotency.target key", "row template.key", "row template_version.key", "event template.edited key",
		"row proposal.params key", "event proposal.created params.key", "row idempotency.response_body template.key"},
	"TemplateEditIn.?ws":         {"row idempotency.target ws", "row proposal.params ws", "event proposal.created params.ws"},
	"TemplateField.columns":      {"row template_version.fields **", "event template.edited fields.**", "row proposal.body fields.**", "event proposal.created body.fields.**"},
	"TemplateField.doc":          {"row template_version.fields **", "event template.edited fields.**", "row proposal.body fields.**", "event proposal.created body.fields.**"},
	"TemplateField.name":         {"row template_version.fields **", "event template.edited fields.**", "row proposal.body fields.**", "event proposal.created body.fields.**"},
	"TemplateField.values":       {"row template_version.fields **", "event template.edited fields.**", "row proposal.body fields.**", "event proposal.created body.fields.**"},
	"TemplateItem.done_when":     {"row template_version.fields **", "event template.edited fields.**", "row proposal.body fields.**", "event proposal.created body.fields.**", "row item.done_when", "event item.added done_when"},
	"TemplateItem.text":          {"row template_version.fields **", "event template.edited fields.**", "row proposal.body fields.**", "event proposal.created body.fields.**", "row item.text", "event item.added text"},
	"TemplateProposeBody.reason": {"row proposal.reason", "event proposal.created reason"},
	"TemplateProposeBody.target": {"row proposal.body target", "event proposal.created body.target"},
	"TemplateProposeIn.?key":     {"row idempotency.target key", "row proposal.params key", "event proposal.created params.key"},
	"TemplateProposeIn.?ws":      {"row idempotency.target ws", "event proposal.created key", "row idempotency.response_body proposal.key"},
	"TemplateRetireBody.reason":  {"row template.retire_reason", "event template.retired reason"},
	"TemplateRetireIn.?key":      {"row idempotency.target key", "event template.retired key"},
	"TemplateRetireIn.?ws":       {"row idempotency.target ws"},
	"TemplateSection.heading":    {"row template_version.sections **", "event template.edited sections.**", "row proposal.body sections.**", "event proposal.created body.sections.**"},
	"TemplateSection.hint":       {"row template_version.sections **", "event template.edited sections.**", "row proposal.body sections.**", "event proposal.created body.sections.**"},

	// Names chosen as identifiers: workspace keys and the keys built from
	// them, addressees and option keys (R117a).
	"AgentCreateBody.proposal":             {"event agent.created proposal", "event proposal.approved key"},
	"AgentCreateBody.workspace":            {"event agent.created made_for"},
	"WorkspaceCreateBody.proposal":         {"event workspace.created proposal", "event proposal.approved key"},
	"ConfigChangeBody.proposal":            {"event config.changed proposal", "event proposal.approved key"},
	"FocusChangeBody.proposal":             {"row focus.proposal", "event focus.changed proposal", "event proposal.approved key"},
	"FocusChangeIn.?ws":                    {"row idempotency.target ws", "object_id focus"},
	"ArcsMoveIn.?ws":                       {"row idempotency.target ws", "row proposal.params ws"},
	"FocusPlace.arc":                       {"row focus.body now[].arc", "row focus.body next[].arc", "event focus.changed changes[]", "event focus.changed body.now[].arc", "event focus.changed body.next[].arc"},
	"FocusPause.arc":                       {"row focus.body paused[].arc", "event focus.changed changes[]", "event focus.changed body.paused[].arc"},
	"FocusPause.except":                    {"row focus.body paused[].except[]", "event focus.changed changes[]", "event focus.changed body.paused[].except[]"},
	"FocusRelease.name":                    {"row focus.body release.name", "event focus.changed changes[]", "event focus.changed body.release.name"},
	"ConfigChangeIn.?ws":                   {"row idempotency.target ws", "row proposal.params ws", "event proposal.created params.ws", "row idempotency.response_body workspace"},
	"ConnectionAddBody.proposal":           {"event connection.added proposal", "event credential.issued proposal", "event proposal.approved key"},
	"ConnectionAddBody.workspaces":         {"event connection.added workspaces[]", "row proposal.body workspaces[]", "event proposal.created body.workspaces[]"},
	"ConnectionAddWorkspaceBody.workspace": {"event connection.updated workspaces[]", "event connection.updated added[]"},
	"ConnectionAddWorkspaceBody.roles": {"row membership.role_labels", "event member.added roles[]", "event member.updated roles[]",
		"event connection.updated roles.*[]"},
	"ConnectionRevokeBody.proposal":    {"event connection.revoked proposal", "event credential.revoked proposal", "event session.ended proposal", "event proposal.approved key"},
	"ConnectionUpdateBody.proposal":    {"event connection.updated proposal", "event session.ended proposal", "event proposal.approved key"},
	"DecisionAmendBody.addressee":      {"row decision.addressee", "event decision.amended addressee"},
	"DecisionAmendBody.addressees":     {"row decision.addressees []", "row decision.addressee", "event decision.amended addressees[]", "event decision.amended addressee"},
	"DecisionAmendFields.blocks":       {"event decision.amended blocks[]", "event wait.added ticket", "event wait.cancelled ticket", "row idempotency.response_body waits_created[].ticket", "row idempotency.response_body waits_cancelled[].ticket"},
	"DecisionAmendFields.unrelated_to": {"row decision.unrelated_to []", "event decision.amended unrelated_to[]"},
	"DecisionAnswerFields.delegate_to": {"row decision_answer.delegate_to", "row decision.delegated_to", "event decision.answered delegate_to"},
	"DecisionAnswerFields.option":      {"row decision_answer.option_key", "event decision.answered option", "row entry.fields option", "event entry.appended fields.option"},
	"DecisionDeadlineIn.?key":          {"event decision.defaulted key", "event decision.escalated key", "event ratification.stood key"},
	"DecisionDefault.option":           {"row decision.default_option", "event decision.raised default.option", "event decision.amended default.option", "event decision.defaulted option", "row decision_answer.option_key"},
	"DecisionOption.key":               {"row decision.options **", "event decision.raised options.**", "event decision.amended options.**", "event decision.recorded options.**"},
	"DecisionRaiseBody.addressee":      {"row decision.addressee", "event decision.raised addressee", "row decision_answer.addressee", "event decision.answered addressee"},
	"DecisionRaiseBody.addressees": {"row decision.addressees []", "row decision.addressee", "event decision.raised addressees[]", "event decision.raised addressee",
		"row decision_answer.addressee", "event decision.answered addressee"},
	"DecisionRaiseFields.blocks": {"event decision.raised blocks[]", "event wait.added ticket", "event wait.satisfied ticket", "event wait.cancelled ticket",
		"event decision.answered unblocked[]", "event decision.defaulted unblocked[]", "event decision.withdrawn cancelled[]", "event decision.moot tickets[]",
		"event decision.answered entries[].ticket", "event entry.appended ticket", "row idempotency.response_body waits_created[].ticket",
		"row idempotency.response_body unblocked[]", "row idempotency.response_body entries_created[].ticket"},
	"DecisionRaiseFields.supersedes":   {"event decision.raised supersedes", "event decision.superseded key", "event decision.answered superseded", "row idempotency.response_body superseded[]"},
	"DecisionRaiseFields.unrelated_to": {"row decision.unrelated_to []", "event decision.raised unrelated_to[]"},
	"DecisionRaiseIn.?ws": {"row idempotency.target ws", "event decision.raised key", "event decision.superseded by", "event decision.raised reclassifies",
		"event decision.reclassified reclassified_to", "event decision.withdrawn restored", "row decision.search_text", "row idempotency.response_body decision.key",
		"row idempotency.response_body successor.key", "row idempotency.response_body restored", "row entry.fields decision", "event entry.appended fields.decision"},
	"DecisionRecommendation.option":      {"row decision.recommendation **", "event decision.raised recommendation.**", "event decision.amended recommendation.**"},
	"DecisionRecordAnswer.option":        {"row decision_answer.option_key", "event decision.recorded answer.option"},
	"DecisionRecordFields.supersedes":    {"event decision.recorded supersedes", "event decision.superseded key", "event decision.recorded answer.superseded"},
	"DecisionRecordFields.tickets":       {"event decision.recorded answer.entries[].ticket", "event entry.appended ticket", "row idempotency.response_body entries_created[].ticket"},
	"DecisionRecordFields.unrelated_to":  {"row decision.unrelated_to []", "event decision.recorded unrelated_to[]"},
	"DecisionRecordOwnIn.?ws":            {"row idempotency.target ws", "event decision.recorded key", "event decision.recorded answer.key", "row decision.search_text", "row idempotency.response_body decision.key"},
	"DecisionRecordOwnBody.unrelated_to": {"row decision.unrelated_to []", "event decision.recorded unrelated_to[]"},
	"DecisionRecordOwnBody.tickets":      {"event decision.recorded about[]", "event entry.appended ticket"},
	"DecisionRecordOwnBody.kind":         {"row decision.kind", "event decision.recorded kind"},
	"DecisionRecordOwnBody.decided":      {"row decision.question", "row decision.search_text", "event decision.recorded question", "row decision_answer.text", "event decision.recorded answer.text", "row entry.body", "event entry.appended body"},
	"DecisionRecordOwnBody.why":          {"row decision_answer.reasoning", "event decision.recorded answer.reasoning"},
	"DecisionRecordOwnBody.source":       {"row decision_answer.source", "event decision.recorded source", "event decision.recorded answer.source"},
	"DecisionRecordIn.?ws":               {"row idempotency.target ws", "event decision.recorded key", "event decision.recorded answer.key", "row decision.search_text", "row idempotency.response_body decision.key"},
	"DecisionReopenBody.blocks":          {"event decision.reopened blocks[]", "event wait.added ticket", "row idempotency.response_body waits_created[].ticket"},
	"EnrolmentWorkspace.workspace": {"row enrolment_request.requested workspaces[].workspace", "row enrolment_request.granted workspaces[].workspace",
		"event enrolment.requested workspaces[].workspace", "event enrolment.approved workspaces[].workspace"},
	"EntryAppendIn.?key":                    {"row idempotency.target key", "event entry.appended ticket"},
	"HandoffWriteIn.?key":                   {"row idempotency.target key", "event handoff.written ticket"},
	"ItemSettleIn.?key":                     {"row idempotency.target key", "event item.updated ticket"},
	"ItemMakeTicketsIn.?key":                {"row idempotency.target key", "event ticket.created parent"},
	"EntrySetStateIn.?key":                  {"row idempotency.target key", "event entry.state_set ticket"},
	"GrantCreateBody.workspaces":            {"event grant.created workspaces[]"},
	"MemberAddBody.proposal":                {"event member.added proposal", "event proposal.approved key"},
	"MemberAddIn.?ws":                       {"row idempotency.target ws", "row proposal.params ws", "event proposal.created params.ws", "row idempotency.response_body member.workspace"},
	"WorkspaceArchiveIn.?ws":                {"row idempotency.target ws", "object_id workspace", "event workspace.archived key", "row idempotency.response_body workspace.key"},
	"WorkspaceRestoreIn.?ws":                {"row idempotency.target ws", "object_id workspace", "event workspace.restored key", "row idempotency.response_body workspace.key"},
	"MemberRemoveBody.proposal":             {"event member.removed proposal", "event proposal.approved key"},
	"MemberRemoveIn.?ws":                    {"row idempotency.target ws", "row proposal.params ws", "event proposal.created params.ws", "row idempotency.response_body member.workspace"},
	"MemberUpdateBody.proposal":             {"event member.updated proposal", "event proposal.approved key"},
	"MemberUpdateIn.?ws":                    {"row idempotency.target ws", "row proposal.params ws", "event proposal.created params.ws", "row idempotency.response_body member.workspace"},
	"ProposalCollectIn.?key":                {"row idempotency.target key", "event proposal.collected key"},
	"ProposalCreateIn.?ws":                  {"row idempotency.target ws", "event proposal.created key", "row idempotency.response_body proposal.key"},
	"ProposalDenyIn.?key":                   {"row idempotency.target key", "event proposal.denied key"},
	"ProposalWithdrawIn.?key":               {"row idempotency.target key", "event proposal.withdrawn key"},
	"ProvisionConnectionAddBody.workspaces": {"event connection.added workspaces[]"},
	"ProvisionMemberAddBody.workspace":      {"event grant.used workspace", "row idempotency.response_body member.workspace"},
	"SummaryUpdateIn.?key":                  {"row idempotency.target key", "event summary.updated key"},
	"TicketCreateIn.?ws":                    {"row idempotency.target ws", "event ticket.created key", "row idempotency.response_body ticket.key"},
	"TicketTransitionIn.?key":               {"row idempotency.target key", "event ticket.transitioned key"},
	"TicketUpdateIn.?key":                   {"row idempotency.target key", "event ticket.updated key"},
	"TokenCreateBody.workspaces":            {"event credential.issued workspaces[]", "row idempotency.response_body token.workspaces[]"},
	"WaitAddIn.?key":                        {"row idempotency.target key", "event wait.added ticket"},
	"WaitCloseIn.?key":                      {"row idempotency.target key", "event wait.closed ticket"},
	"WaitWithdrawIn.?key":                   {"row idempotency.target key", "event wait.cancelled ticket"},
	"WaitCancelIn.?key":                     {"row idempotency.target key", "event wait.cancelled ticket"},
	"ItemAddIn.?key":                        {"row idempotency.target key", "event item.added ticket"},
	"ItemAddBody.owner":                     {"row item.owner", "event item.added owner"},
	"ItemAddBody.source_decision":           {"event item.added source_decision"},
	"ItemUpdateIn.?key":                     {"row idempotency.target key", "event item.updated ticket"},
	"ItemUpdateFields.owner":                {"row item.owner", "event item.updated set.owner", "event item.updated was.owner"},
	"LinkAddIn.?key":                        {"row idempotency.target key", "event link.added ticket", "event wait.added ticket"},
	"LinkAddBody.target":                    {"event link.added target", "event wait.added name", "event ticket.updated set.parent"},
	"LinkRemoveIn.?key":                     {"row idempotency.target key", "event link.removed ticket", "event ticket.updated key"},
	"TicketCreateBody.parent":               {"event ticket.created parent"},
	"DecisionRaiseFields.about":             {"event decision.raised about[]", "event entry.appended ticket"},
	"DecisionAmendFields.about":             {"event decision.amended about[]"},
	"DecisionRecordFields.about":            {"event decision.recorded about[]", "event entry.appended ticket"},
	"ProvisionWorkspaceCreateBody.key": {"row workspace.key", "event workspace.created key", "object_id workspace", "object_id config",
		"event workspace_grant.used workspace", "row idempotency.response_body workspace.key"},
	"WorkspaceCreateBody.key": {"row workspace.key", "event workspace.created key", "object_id workspace", "object_id config",
		"key event session.started acting_roles.*", "event proposal.approved result_stream", "event proposal.approved object", "row idempotency.response_body workspace.key"},

	// JSON a person writes: a ticket's fields, keyed by the config's field
	// names, a table field's rows keyed by its column names; and a
	// proposal's body, whose user text is its operation's.
	"ProposalCreateBody.body": {"row proposal.body config.**", "key row proposal.body config.fields.*", "key row proposal.body config.columns.*",
		"row proposal.body reason", "row proposal.body handle", "row proposal.body display_name", "row proposal.body host_label",
		"row proposal.body responsible", "row proposal.body roles[]", "row proposal.body workspaces[]",
		"event proposal.created body.config.**", "key event proposal.created body.config.fields.*", "key event proposal.created body.config.columns.*",
		"event proposal.created body.reason", "event proposal.created body.handle", "event proposal.created body.workspaces[]"},
	"TicketCreateBody.fields": {"row ticket.fields **", "key row ticket.fields *", "key row ticket.fields *[].*",
		"event ticket.created fields.**", "key event ticket.created fields.*", "key event ticket.created fields.*[].*"},
	"TicketTransitionBody.fields": {"row ticket.fields **", "key row ticket.fields *", "key row ticket.fields *[].*",
		"event ticket.transitioned fields.**", "key event ticket.transitioned fields.*", "key event ticket.transitioned fields.*[].*",
		"event ticket.transitioned was.**", "key event ticket.transitioned was.*", "key event ticket.transitioned was.*[].*"},
	"HandoffMove.fields": {"row ticket.fields **", "key row ticket.fields *", "key row ticket.fields *[].*",
		"event ticket.transitioned fields.**", "key event ticket.transitioned fields.*", "key event ticket.transitioned fields.*[].*",
		"event ticket.transitioned was.**", "key event ticket.transitioned was.*", "key event ticket.transitioned was.*[].*"},
	"TicketUpdateBody.fields": {"row ticket.fields **", "key row ticket.fields *", "key row ticket.fields *[].*",
		"event ticket.updated set.fields.**", "key event ticket.updated set.fields.*", "key event ticket.updated set.fields.*[].*",
		"event ticket.updated was.fields.**", "key event ticket.updated was.fields.*", "key event ticket.updated was.fields.*[].*"},
	// Slice 3 (slice 3 plan, sections 2 and 3).
	"ClaimTakeIn.?key":         {"row idempotency.target key", "event claim.taken ticket", "event ticket.transitioned key"},
	"ClaimTakeBody.move_to":    {"row ticket.state", "event ticket.transitioned to"},
	"ClaimRenewBody.tickets":   {"event claim.renewed ticket", "row idempotency.response_body renewed[]", "row idempotency.response_body failed[].key"},
	"ClaimProgressIn.note":     {"row claim.progress_note", "event claim.renewed progress.note"},
	"ClaimReleaseIn.?key":      {"row idempotency.target key", "event claim.released ticket"},
	"ClaimTakeoverIn.?key":     {"row idempotency.target key", "event claim.taken_over ticket"},
	"ClaimTakeoverBody.reason": {"row claim.end_reason", "event claim.taken_over reason"},
	"ClaimBreakIn.?key":        {"row idempotency.target key", "event claim.broken ticket"},
	"ClaimReapIn.?key":         {"event claim.expired ticket", "event claim.revoked ticket"},
	"PickupSweepIn.?ws":        {"event pickup.passed ticket", "event pickup.told ticket"},
	"PickupTakeIn.?ws":         {"row idempotency.target ws", "event pickup.taken ticket"},
	"ClaimBreakBody.reason":    {"row claim.end_reason", "event claim.broken reason"},
	"ReviewSubmitIn.?key":      {"row idempotency.target key", "event review.submitted ticket", "event entry.appended ticket"},
	"ReviewSubmitBody.body":    {"row entry.body", "event entry.appended body"},
	"ReviewFinding.text":       {"row entry.fields findings[].text", "event entry.appended fields.findings[].text"},
	"ViewSaveIn.?ws":           {"row idempotency.target ws"},
	"ViewSaveBody.name":        {"row saved_view.name", "event view.saved name"},
	"ViewSaveBody.filter":      {"row saved_view.filter"},
	"ViewDeleteIn.?ws":         {"row idempotency.target ws"},
	// Design documents: a document is a ticket, so its key is built from
	// the workspace's; version 1 is saved as every version is; an import's
	// note names its repository path and each commit's author and message,
	// and the pictures its text cites are its attachments.
	"DocCreateIn.?ws": {"row idempotency.target ws", "event ticket.created key", "event doc.created doc", "event doc.saved doc",
		"event link.added ticket", "row idempotency.response_body doc"},
	"DocCreateBody.title": {"row ticket.title", "event ticket.created title", "event doc.created title"},
	"DocCreateBody.text":  {"row document_version.text", "row document_version.sections **", "row document_ref.name"},
	"DocCreateBody.about": {"event doc.created about[]", "event link.added target"},
	"DocImportIn.?ws": {"row idempotency.target ws", "event ticket.created key", "event doc.created doc", "event doc.saved doc",
		"event link.added ticket", "event attachment.uploaded ticket", "row idempotency.response_body doc"},
	"DocImportBody.title": {"row ticket.title", "event ticket.created title", "event doc.created title"},
	"DocImportBody.text": {"row document_version.text", "row document_version.sections **", "row document_ref.name",
		"row attachment.filename", "event attachment.uploaded filename"},
	"DocImportBody.about":      {"event doc.created about[]", "event link.added target"},
	"DocImportBody.repo_path":  {"row document.repo_path", "row document_version.note", "event doc.saved note"},
	"DocImportCommit.handle":   {"row document_version.note", "event doc.saved note"},
	"DocImportCommit.message":  {"row document_version.note", "event doc.saved note"},
	"DocImportCommit.text":     {"row document_version.text", "row document_version.sections **", "row document_ref.name"},
	"DocImportCommit.pictures": {"row attachment.filename", "event attachment.uploaded filename"},
	"DocSaveIn.?ws":            {"row idempotency.target ws", "event doc.saved doc", "row idempotency.response_body doc"},
	"DocSaveIn.?doc":           {"row idempotency.target doc", "event doc.saved doc", "row idempotency.response_body doc"},
	"DocSaveBody.text":         {"row document_version.text", "row document_version.sections **", "row document_ref.name"},
	"DocSaveBody.note":         {"row document_version.note", "event doc.saved note"},
	"DocSaveBody.proposal":     {"row document_version.proposal_id", "event proposal.approved key"},
	"DocProposeIn.?ws":         {"row idempotency.target ws", "row proposal.params ws", "event proposal.created params.ws", "event proposal.created key", "row idempotency.response_body proposal"},
	"DocProposeIn.?doc":        {"row idempotency.target doc", "row proposal.params doc", "event proposal.created params.doc"},
	"DocProposeBody.text":      {"row proposal.body text", "event proposal.created body.text"},
	"DocProposeBody.reason":    {"row proposal.reason", "event proposal.created reason"},
	"DocRestoreIn.?ws":         {"row idempotency.target ws", "event doc.saved doc", "row idempotency.response_body doc"},
	"DocRestoreIn.?doc":        {"row idempotency.target doc", "event doc.saved doc", "row idempotency.response_body doc"},
	"DocCommentIn.?ws":         {"row idempotency.target ws", "event doc.commented doc"},
	"DocCommentIn.?doc":        {"row idempotency.target doc", "event doc.commented doc"},
	"DocCommentBody.body":      {"row document_comment.body", "event doc.commented body", "event doc.commented mentions[]"},
	"DocCommentBody.quote":     {"row document_comment.quote", "event doc.commented quote"},
	"DocCommentStateIn.?ws":    {"row idempotency.target ws", "event doc.comment_resolved doc"},
	"DocCommentStateIn.?doc":   {"row idempotency.target doc", "event doc.comment_resolved doc"},
	"DocCommentReopenIn.?ws":   {"row idempotency.target ws", "event doc.comment_reopened doc"},
	"DocCommentReopenIn.?doc":  {"row idempotency.target doc", "event doc.comment_reopened doc"},
	"DocAskIn.?ws":             {"row idempotency.target ws", "event doc.update_asked doc"},
	"DocAskIn.?doc":            {"row idempotency.target doc", "event doc.update_asked doc"},
	"DocAskBody.note":          {"row document_ask.note", "event doc.update_asked note"},
	"DocStillRightIn.?ws":      {"row idempotency.target ws", "event doc.marked_still_right doc", "row idempotency.response_body doc"},
	"DocStillRightIn.?doc":     {"row idempotency.target doc", "event doc.marked_still_right doc", "row idempotency.response_body doc"},
	"DocAgentSetIn.?ws":        {"row idempotency.target ws", "event doc.agent_set doc", "row idempotency.response_body doc"},
	"DocAgentSetIn.?doc":       {"row idempotency.target doc", "event doc.agent_set doc", "row idempotency.response_body doc"},
	"FyiReadIn.?ws":            {"row idempotency.target ws", "row idempotency.response_body workspace"},
	// The find step's (find-step plan, sections 2, 3 and 5): a ticket's
	// signals in its column, its events and its signal rows, and, for a
	// report added to another ticket, in the note's fields; the check's
	// answers in ticket.created's similar and the pair judged distinct; a
	// dismissal; a report added; and a merge, whose of is named by its
	// event, the duplicates link, the waits it retargets, the waits and
	// questions it closes "merged into" it, the note and the reply.
	"Signals.paths": {"row ticket.signals paths[]", "row ticket_signal.value", "event ticket.created signals.paths[]",
		"event ticket.updated set.signals.paths[]", "event ticket.updated was.signals.paths[]"},
	"Signals.tests": {"row ticket.signals tests[]", "row ticket_signal.value", "event ticket.created signals.tests[]",
		"event ticket.updated set.signals.tests[]", "event ticket.updated was.signals.tests[]"},
	"SignalError.signature": {"row ticket.signals error.signature", "event ticket.created signals.error.signature", "event ticket.updated set.signals.error.signature",
		"event ticket.updated was.signals.error.signature"},
	"NotDuplicateOf.keys":           {"event ticket.created similar.named[]"},
	"NotDuplicateOf.because":        {"row similar_pair.because", "event ticket.created similar.because"},
	"TicketCreateBody.duplicate_of": {"event ticket.report_added to", "event entry.appended ticket", "row idempotency.response_body added_to"},
	"TicketCreateBody.relates_to":   {"event link.added target"},
	"SimilarDismissIn.?key":         {"row idempotency.target key", "event similar.dismissed ticket", "row idempotency.response_body ticket.key"},
	"SimilarDismissBody.other":      {"event similar.dismissed other", "row idempotency.response_body dismissed"},
	"SimilarDismissBody.reason":     {"row similar_pair.reason", "event similar.dismissed reason"},
	"TicketMarkDuplicateIn.?key": {"row idempotency.target key", "event ticket.merged key", "event ticket.transitioned key", "event link.added ticket",
		"row idempotency.response_body ticket.key"},
	"TicketMarkDuplicateBody.of": {"event ticket.merged of", "event link.added target", "row wait.target", "row wait.cancel_reason", "event wait.cancelled reason",
		"row entry.reason", "event entry.state_set reason", "event entry.appended ticket", "row idempotency.response_body of"},
	"TicketMarkDuplicateBody.reason": {"event ticket.merged reason", "event ticket.transitioned reason"},
}

// neverStored are the user-text fields no row or payload holds, each with
// why.
var neverStored = map[string]string{
	"ReviewSubmitOut.approves":            "an answer: what the review did under Approve by review, worked out from the ticket, never stored",
	"SessionAgentRules.approve_by_review": "an answer: a fixed paragraph of the server's, given while the setting is on, never stored",
	"ArcsMoveBody.skip":                   "an approval's unticked moves: left out of the proposal's hash and body, never stored",
	"ConnectionGetIn.?handle":             "a read: reads keep no record",
	"ItemCuesIn.?key":                     "a read: reads keep no record",
	"ViewListIn.?ws":                      "a read: reads keep no record",
	"FocusGetIn.?ws":                      "a read: reads keep no record",
	"FocusValidateIn.?ws":                 "a dry run: focus.validate keeps no record",
	"ServerRestartIn.?ws":                 "the server's own command, with no idempotency key: the workspace is the event's stream",
	"ServerStopIn.?ws":                    "the server's own command, with no idempotency key: the workspace is the event's stream",
	"ClockJumpIn.?ws":                     "the server's own command, with no idempotency key: the workspace is the event's stream",
	"ArcTypeUpgradeIn.?ws":                "the server's own command, with no idempotency key: the workspace is the event's stream",
	"DesignTypeUpgradeIn.?ws":             "the server's own command, with no idempotency key: the workspace is the event's stream",
	"DocPrefsBody.workspace":              "bookkeeping, with no event or idempotency key: the workspace names the membership whose comments setting it stores",
	"DocListIn.?ws":                       "a read: reads keep no record",
	"DocListIn.?arc":                      "a read: reads keep no record",
	"DocListIn.?q":                        "a read: reads keep no record",
	"DocReadIn.?ws":                       "a read: reads keep no record",
	"DocReadIn.?doc":                      "a read: reads keep no record",
	"DocHistoryIn.?ws":                    "a read: reads keep no record",
	"DocHistoryIn.?doc":                   "a read: reads keep no record",
	"DocApprovalIn.?ws":                   "a read: reads keep no record",
	"DocApprovalIn.?doc":                  "a read: reads keep no record",
	"DocApprovalIn.?proposal":             "a read: reads keep no record",
	"DocCommentsIn.?ws":                   "a read: reads keep no record",
	"DocCommentsIn.?doc":                  "a read: reads keep no record",
	"DocRefsIn.?ws":                       "a read: reads keep no record",
	"DocRefsIn.?name":                     "a read: reads keep no record",
	"DocStaleIn.?ws":                      "a read: reads keep no record",
	"DocExportIn.?ws":                     "a read: reads keep no record",
	"DocExportIn.?doc":                    "a read: reads keep no record",
	"GrantCreateBody.grantee":             "the grantee is stored as its id (provisioning_grant.grantee, grant.created's grantee)",
	"ProvisionConnectionAddBody.agent":    "the agent is stored as its id (connection.agent_id; connection.added's and grant.used's agent)",
	"DecisionAmendFields.supersedes":      "an amendment names the decision it already supersedes, which is checked and never stored again",
	"WaitAddBody.owed_to":                 "the actor a wait is owed to is stored as its id (wait.owed_to, wait.added's owed_to)",
	"SessionEndBody.reason":               "linted and dropped: an ended session records only its end reason's code",
	"SessionRevokeBody.reason":            "linted and dropped: a revoked session records only its end reason's code",
	"TokenRevokeBody.reason":              "linted and dropped: a revoked token records only its revoke reason's code",
	"Card.lean_on":                        "a read's answer: the decision key a card's viewer leans on, from their own Needs rows; reads keep no record",
	"TicketRow.lean_on":                   "a read's answer: the decision key a row's viewer leans on, from their own Needs rows; reads keep no record",
	"TicketSimilarIn.?ws":                 "a read: reads keep no record",
	"SimilarStatsIn.?ws":                  "a read: reads keep no record",
	"SimilarQuery.text":                   "ticket.similar's query: a read, whose body is never stored or logged (find-step plan, section 2)",
	"SimilarQuery.paths":                  "ticket.similar's query: a read, whose body is never stored or logged (find-step plan, section 2)",
	"SimilarQuery.error":                  "ticket.similar's query: a read, whose body is never stored or logged (find-step plan, section 2)",
	"SimilarQuery.tests":                  "ticket.similar's query: a read, whose body is never stored or logged (find-step plan, section 2)",
	"SimilarQuery.labels":                 "ticket.similar's query: a read, whose body is never stored or logged (find-step plan, section 2)",
	"SimilarQuery.for":                    "ticket.similar's query: a read, whose body is never stored or logged (find-step plan, section 2)",
	"SearchBody.ws":                       "a read: reads keep no record",
	"SearchBody.words":                    "search.query's words: a read, whose body is never stored or logged (BAT-296)",
	"AssigneeSuggestBody.text":            "assignee.suggest's query: a read, whose body is never stored or logged (BAT-225)",
	"AssigneeSuggestBody.paths":           "assignee.suggest's query: a read, whose body is never stored or logged (BAT-225)",
	"AssigneeSuggestBody.error":           "assignee.suggest's query: a read, whose body is never stored or logged (BAT-225)",
	"AssigneeSuggestBody.tests":           "assignee.suggest's query: a read, whose body is never stored or logged (BAT-225)",
	"AssigneeSuggestBody.labels":          "assignee.suggest's query: a read, whose body is never stored or logged (BAT-225)",
	"AssigneeSuggestBody.type":            "assignee.suggest's query: a read, whose body is never stored or logged (BAT-225)",
	"AssigneeSuggestBody.for":             "assignee.suggest's query: a read, whose body is never stored or logged (BAT-225)",
	"AssigneeSuggestBody.fields":          "assignee.suggest's draft: a read, whose body is never stored or logged; files_in judges it",
	"AssigneeSuggestBody.template":        "assignee.suggest's draft: a read, whose body is never stored or logged; files_in judges it",
	"AssigneeSuggestIn.?ws":               "a read: reads keep no record",
}

// chosenNames are the lint:"identifier" patterns of names a person or an
// agent chooses (R117a): a workspace key and the keys built from it, an
// addressee, a decision option's key, and a template's key or a lint
// rule's id (slice 4 plan, section 2's Names). Other identifiers (ids,
// idempotency keys, versions, codes and Baton's own enumerations) are not.
var chosenNames = map[string]string{
	`^[a-z][a-z0-9-]{0,39}$`:                 "a template's key or a lint rule's id",
	`^[A-Z][A-Z0-9]{1,9}$`:                   "a workspace key",
	`^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$`:  "a ticket key",
	`^[A-Z][A-Z0-9]{1,9}-D[1-9][0-9]{0,17}$`: "a decision key",
	`^[A-Z][A-Z0-9]{1,9}-P[1-9][0-9]{0,17}$`: "a proposal key",
	`^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|any_human)$`:     "an addressee",
	`^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39})$`:               "a delegate",
	`^([a-z0-9][a-z0-9._-]{0,39}|role:[A-Za-z0-9][A-Za-z0-9._-]{0,39}|ticket:holder)$`: "an item's owner",
	`^[A-Za-z0-9]{1,8}$`: "an option key",
}

// apiTextFields lists the user text of internal/api's inputs, by struct and
// JSON name ("?name" for a path or query parameter): every field tagged
// lint:"text" or lint:"json", and every lint:"identifier" field whose
// pattern is one of chosenNames.
func apiTextFields(t *testing.T) []string {
	t.Helper()
	root, err := RepoRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(root, "internal", "api", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var out []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				return true
			}
			for _, fld := range st.Fields.List {
				if fld.Tag == nil {
					continue
				}
				raw, err := strconv.Unquote(fld.Tag.Value)
				if err != nil {
					continue
				}
				tag := reflect.StructTag(raw)
				switch tag.Get("lint") {
				case "text", "json":
				case "identifier":
					if _, ok := chosenNames[tag.Get("pattern")]; !ok {
						continue
					}
				default:
					continue
				}
				name := strings.Split(tag.Get("json"), ",")[0]
				if name == "" || name == "-" {
					name = tag.Get("path")
					if name == "" {
						name = tag.Get("query")
					}
					name = "?" + name
				}
				out = append(out, ts.Name.Name+"."+name)
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

// placeAllowed reports whether the allowlist lets a string at the place
// hold either word, or, for a "key" place, the key ending its path.
func placeAllowed(place string) (bool, error) {
	if rest, ok := strings.CutPrefix(place, "key "); ok {
		return keyPlaceAllowed(rest)
	}
	if typ, ok := strings.CutPrefix(place, "object_id "); ok {
		return contains(ObjectIDText, typ), nil
	}
	parts := strings.SplitN(place, " ", 3)
	path := func(i int) []string {
		if len(parts) <= i {
			return nil
		}
		return segments(parts[i])
	}
	switch {
	case parts[0] == "row" && len(parts) >= 2:
		table, col, ok := strings.Cut(parts[1], ".")
		if !ok {
			return false, fmt.Errorf("no column in %q", place)
		}
		rules := Rows[table]
		if len(parts) == 2 {
			// The whole column: a text column, or every string of a JSON
			// one.
			if contains(rules.Whole, col) {
				return true, nil
			}
			places := rules.JSON[col]
			if len(places) == 1 && (places[0] == Party || places[0] == BucketWho) {
				return true, nil
			}
			return len(places) > 0 && subtreeAllowed([]string{"**"}, places), nil
		}
		places := rules.JSON[col]
		if len(places) == 1 && places[0] == Party {
			return true, nil
		}
		return subtreeAllowed(path(2), places), nil
	case parts[0] == "event" && len(parts) == 3:
		return subtreeAllowed(path(2), PayloadPlaces(parts[1])), nil
	case parts[0] == "actor" && len(parts) == 2:
		return subtreeAllowed(path(1), Rows["event"].JSON["actor"]), nil
	}
	return false, fmt.Errorf("not a place: %q", place)
}

// keyPlaceAllowed reports whether the allowlist makes the key ending a
// place's path user text: "row TABLE.COLUMN PATH" or "event TYPE PATH".
func keyPlaceAllowed(place string) (bool, error) {
	parts := strings.SplitN(place, " ", 3)
	if len(parts) != 3 {
		return false, fmt.Errorf("not a key place: %q", place)
	}
	var places []string
	switch parts[0] {
	case "row":
		table, col, ok := strings.Cut(parts[1], ".")
		if !ok {
			return false, fmt.Errorf("no column in %q", place)
		}
		places = Rows[table].JSON[col]
	case "event":
		places = PayloadPlaces(parts[1])
	default:
		return false, fmt.Errorf("not a key place: %q", place)
	}
	allow, deny, _ := compile(places)
	return keyAllowed(segments(parts[2]), allow, deny), nil
}

// subtreeAllowed reports whether places allow a string at path; a path
// ending in "**" must be allowed at any depth below it.
func subtreeAllowed(path []string, places []string) bool {
	allow, deny, nearest := compile(places)
	if n := len(path); n > 0 && path[n-1] == "**" {
		base := path[:n-1]
		for _, probe := range [][]string{{"x"}, {"x", "y"}, {"[]"}, {"x", "[]", "y"}} {
			if !allowed(append(append([]string(nil), base...), probe...), allow, deny, nearest) {
				return false
			}
		}
		return true
	}
	return allowed(path, allow, deny, nearest)
}

// TestAllowlistCoversTextFields keeps the residue scan's allowlist complete
// as features are added (RT2-21): every field
// tagged lint:"text" in internal/api is either mapped to each row or
// payload path it is stored in, every one of which the allowlist allows, or
// listed as never stored, with why. An entry for a field that no longer
// exists fails too.
func TestAllowlistCoversTextFields(t *testing.T) {
	fields := apiTextFields(t)
	if len(fields) < 100 {
		t.Fatalf("only %d text fields found in internal/api", len(fields))
	}
	exists := map[string]bool{}
	for _, f := range fields {
		exists[f] = true
		places, mapped := textPlaces[f]
		why, never := neverStored[f]
		switch {
		case mapped && never:
			t.Errorf("%s is both mapped and listed as never stored", f)
		case !mapped && !never:
			t.Errorf("%s: a text field neither mapped to where it is stored nor listed as never stored", f)
		case never && why == "":
			t.Errorf("%s: listed as never stored without why", f)
		case mapped && len(places) == 0:
			t.Errorf("%s: mapped to no place", f)
		}
		for _, p := range places {
			ok, err := placeAllowed(p)
			switch {
			case err != nil:
				t.Errorf("%s: %v", f, err)
			case !ok:
				t.Errorf("%s is stored at %q, which the allowlist does not name", f, p)
			}
		}
	}
	for _, m := range []map[string]bool{keysOf(textPlaces), keysOf(neverStored)} {
		for f := range m {
			if !exists[f] {
				t.Errorf("%s is listed, but no such text field exists in internal/api", f)
			}
		}
	}
	t.Logf("%d text fields: %d mapped, %d never stored", len(fields), len(textPlaces), len(neverStored))
}

func keysOf[V any](m map[string]V) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

// TestPlaceAllowedSeeded checks the place reader on places the allowlist
// does and does not name.
func TestPlaceAllowedSeeded(t *testing.T) {
	for place, want := range map[string]bool{
		"row ticket.title":           true,
		"row ticket.id":              false,
		"row membership.role_labels": true,
		"row proposal.params":        false,
		"row workspace.config **":    true,
		"row workspace.config workflow.transitions[].guards.no_open_waits[]": false,
		"row wait.owed_by":                           true,
		"row security_event.bucket":                  true,
		"row idempotency.response_body agent.handle": true,
		"row idempotency.response_body agent.kind":   false,
		"event ticket.created title":                 true,
		"event ticket.created key":                   true,
		"event ticket.transitioned pending_guards[]": false,
		"event agent.created proposal":               true,
		"event agent.created proposed_by":            false,
		"object_id workspace":                        true,
		"object_id ticket":                           false,
		"key row ticket.fields *":                    true,
		"key row ticket.fields *[].*":                true,
		"key row workspace.config fields.*":          true,
		"key row workspace.config fields.*.type":     false,
		"key row workspace.config workflow":          false,
		"key event session.started acting_roles.*":   true,
		"key event config.changed config.columns.*":  true,
		"key event ticket.created summary.goal":      false,
		"event config.changed config.**":             true,
		"event session.started acting_roles.*":       true,
		"actor handle":                               true,
		"actor kind":                                 false,
	} {
		got, err := placeAllowed(place)
		if err != nil || got != want {
			t.Errorf("placeAllowed(%q) = %v, %v; want %v", place, got, err, want)
		}
	}
	if _, err := placeAllowed("nowhere"); err == nil {
		t.Error("an unknown place form was read")
	}
}
