package api_test

import (
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"baton/internal/api"
	"baton/internal/problem"
	"baton/internal/registry"
)

// planOp is one row of plan section 2's operation tables: the route, who may
// call, and the events.
type planOp struct {
	method, path string
	creds        registry.Cred
	access       registry.Access
	events       []string
}

var (
	readCreds  = registry.ReadCreds
	writeCreds = registry.WriteCreds
)

// The operations of plan section 2, as its tables state them, slice 2a's
// (slice 2a plan, section 2), slice 2b's (slice 2b plan, section 2) and its
// follow-up's (follow-up plan, section 2).
// Slice 2a's entry.get and entry.set_state are named under their ticket's
// key, so that each locks or reads the workspace of the key's prefix: the
// plan's /v1/entries/{id} names no workspace that core can lock (a gap the
// slice 2a contract records). Slice 2b's operations on /v1/decisions/{key}
// lock or read the workspace of the decision key's prefix (ruling R40), and
// the follow-up's on /v1/proposals/{key} the proposal key's. Slice 2c's
// operations on one wait, item or link are named under their ticket's key
// for the same reason as 2a's entries: the plan's /v1/waits/{id},
// /v1/items/{id} and /v1/links/{id} name no workspace that core can lock
// (a gap the slice 2c contract records). Slice 4's operations on one
// attachment are named under their ticket's key for that reason too, and
// its redaction plan and apply under their workspace's: the plan's
// /v1/attachments/{id} and /v1/admin/redactions name none (gaps the slice
// 4 contract records).
var plan = map[string]planOp{
	"setup.complete":       {"POST", "/v1/setup", registry.Link, registry.Self, []string{"setup.completed", "person.created", "member.added", "workspace.created", "config.changed", "session.started"}},
	"auth.login":           {"POST", "/v1/auth/login", registry.None, registry.Public, []string{"session.started"}},
	"auth.logout":          {"POST", "/v1/auth/logout", registry.Web, registry.Self, []string{"session.ended"}},
	"auth.session":         {"GET", "/v1/auth/session", registry.Web, registry.Self, nil},
	"me.update":            {"PATCH", "/v1/me", registry.Web, registry.Self, []string{"person.updated"}},
	"me.password_change":   {"POST", "/v1/me/password", registry.Web, registry.Self, []string{"person.password_changed", "session.ended"}},
	"person.create":        {"POST", "/v1/people", registry.Web, registry.Operator, []string{"person.created", "credential.issued"}},
	"person.list":          {"GET", "/v1/people", registry.Web, registry.Admin, nil},
	"person.get":           {"GET", "/v1/people/{handle}", registry.Web, registry.Admin, nil},
	"person.update":        {"PATCH", "/v1/people/{handle}", registry.Web, registry.Operator, []string{"person.updated", "credential.revoked", "session.ended"}},
	"person.reset_link":    {"POST", "/v1/people/{handle}/reset-link", registry.Web, registry.Operator, []string{"credential.issued"}},
	"agent.create":         {"POST", "/v1/agents", registry.Web, registry.Admin, []string{"agent.created", "member.added", "proposal.approved"}},
	"agent.list":           {"GET", "/v1/agents", registry.Web, registry.Admin, nil},
	"agent.get":            {"GET", "/v1/agents/{handle}", registry.Web, registry.Admin, nil},
	"agent.update":         {"PATCH", "/v1/agents/{handle}", registry.Web, registry.Operator, []string{"agent.updated", "credential.revoked", "session.ended"}},
	"password.link_accept": {"POST", "/v1/password-links/accept", registry.Link, registry.Self, []string{"person.password_changed", "session.started"}},

	"workspace.create":  {"POST", "/v1/workspaces", registry.Web, registry.Operator, []string{"workspace.created", "config.changed", "member.added", "proposal.approved"}},
	"workspace.archive": {"POST", "/v1/workspaces/{ws}/archive", registry.Web, registry.Operator, []string{"workspace.archived", "session.ended", "claim.revoked", "claim.expired"}},
	"workspace.restore": {"POST", "/v1/workspaces/{ws}/restore", registry.Web, registry.Operator, []string{"workspace.restored"}},
	"workspace.list":    {"GET", "/v1/workspaces", readCreds, registry.Viewer, nil},
	"workspace.get":     {"GET", "/v1/workspaces/{ws}", readCreds, registry.Viewer, nil},
	"config.get":        {"GET", "/v1/workspaces/{ws}/config", readCreds, registry.Viewer, nil},
	"config.change":     {"PUT", "/v1/workspaces/{ws}/config", registry.Web, registry.Admin, []string{"config.changed", "proposal.approved"}},
	"config.validate":   {"POST", "/v1/workspaces/{ws}/config/validate", readCreds, registry.Viewer, nil},
	"member.list":       {"GET", "/v1/workspaces/{ws}/members", readCreds, registry.Viewer, nil},
	"member.get":        {"GET", "/v1/workspaces/{ws}/members/{handle}", readCreds, registry.Viewer, nil},
	"member.add":        {"POST", "/v1/workspaces/{ws}/members", registry.Web, registry.Admin, []string{"member.added", "proposal.approved"}},
	"member.update":     {"PATCH", "/v1/workspaces/{ws}/members/{handle}", registry.Web, registry.Admin, []string{"member.updated", "proposal.approved"}},
	"member.remove":     {"POST", "/v1/workspaces/{ws}/members/{handle}/remove", registry.Web, registry.Admin, []string{"member.removed", "proposal.approved", "config.changed"}},

	"connection.add":          {"POST", "/v1/agents/{handle}/connections", registry.Web, registry.Admin, []string{"connection.added", "credential.issued", "proposal.approved"}},
	"connection.list":         {"GET", "/v1/connections", registry.Web, registry.Self, nil},
	"connection.get":          {"GET", "/v1/agents/{handle}/connections/{id}", registry.Web, registry.Self, nil},
	"connection.reissue_code": {"POST", "/v1/agents/{handle}/connections/{id}/enrolment-code", registry.Web, registry.Admin, []string{"credential.revoked", "credential.issued"}},
	"connection.confirm":      {"POST", "/v1/agents/{handle}/connections/{id}/confirm", registry.Web, registry.Self, []string{"connection.confirmed"}},
	"connection.revoke":       {"POST", "/v1/agents/{handle}/connections/{id}/revoke", registry.Web, registry.Admin, []string{"connection.revoked", "credential.revoked", "session.ended", "proposal.approved"}},
	"connection.update":       {"PATCH", "/v1/agents/{handle}/connections/{id}", registry.Web, registry.Admin, []string{"connection.updated", "session.ended", "proposal.approved"}},
	"connection.add_workspace": {"POST", "/v1/agents/{handle}/connections/{id}/workspaces", registry.Web, registry.Admin,
		[]string{"connection.updated", "member.added", "member.updated"}},
	"connection.update_batch": {"POST", "/v1/connections/updates", registry.Web, registry.Admin, nil},
	"connection.enroll":       {"POST", "/v1/enroll", registry.Code | registry.Request, registry.Self, []string{"connection.enrolled", "credential.issued", "credential.revoked"}},
	"session.start":           {"POST", "/v1/sessions", registry.Connection | registry.Personal, registry.Self, []string{"session.started"}},
	"session.end":             {"POST", "/v1/sessions/{id}/end", registry.Session, registry.Self, []string{"session.ended"}},
	"session.list":            {"GET", "/v1/sessions", registry.Web | registry.Session, registry.Self, nil},
	"session.get":             {"GET", "/v1/sessions/{id}", registry.Web | registry.Session, registry.Self, nil},
	"session.revoke":          {"POST", "/v1/sessions/{id}/revoke", registry.Web, registry.Self, []string{"session.ended"}},
	"token.create":            {"POST", "/v1/me/tokens", registry.Web, registry.Self, []string{"credential.issued"}},
	"token.list":              {"GET", "/v1/me/tokens", registry.Web, registry.Self, nil},
	"token.get":               {"GET", "/v1/me/tokens/{id}", registry.Web, registry.Self, nil},
	"token.revoke":            {"POST", "/v1/tokens/{id}/revoke", registry.Web, registry.Self, []string{"credential.revoked", "session.ended"}},

	"ticket.create":     {"POST", "/v1/workspaces/{ws}/tickets", writeCreds, registry.Writer, []string{"ticket.created", "link.added", "ticket.report_added", "entry.appended"}},
	"ticket.get":        {"GET", "/v1/tickets/{key}", readCreds, registry.Viewer, nil},
	"ticket.list":       {"GET", "/v1/workspaces/{ws}/tickets", readCreds, registry.Viewer, nil},
	"ticket.update":     {"PATCH", "/v1/tickets/{key}", writeCreds, registry.Writer, []string{"ticket.updated"}},
	"ticket.transition": {"POST", "/v1/tickets/{key}/transition", writeCreds, registry.Writer, []string{"ticket.transitioned"}},
	"arcs.move":         {"POST", "/v1/workspaces/{ws}/arcs/moves", writeCreds, registry.Writer, []string{"ticket.transitioned"}},
	// The find step's (find-step plan, section 2).
	"ticket.similar":        {"POST", "/v1/workspaces/{ws}/similar", readCreds, registry.Viewer, nil},
	"search.query":          {"POST", "/v1/search", readCreds, registry.Viewer, nil},
	"assignee.suggest":      {"POST", "/v1/workspaces/{ws}/assignee/suggest", readCreds, registry.Viewer, nil},
	"similar.dismiss":       {"POST", "/v1/tickets/{key}/similar/dismiss", writeCreds, registry.Writer, []string{"similar.dismissed"}},
	"similar.stats":         {"GET", "/v1/workspaces/{ws}/similar/stats", readCreds, registry.Viewer, nil},
	"ticket.mark_duplicate": {"POST", "/v1/tickets/{key}/duplicate", writeCreds, registry.Writer, []string{"ticket.merged", "ticket.transitioned", "claim.released"}},
	"board.get":             {"GET", "/v1/workspaces/{ws}/board", readCreds, registry.Viewer, nil},
	"event.read":            {"GET", "/v1/workspaces/{ws}/events", readCreds, registry.Viewer, nil},

	"summary.get":     {"GET", "/v1/tickets/{key}/summary", readCreds, registry.Viewer, nil},
	"summary.update":  {"PATCH", "/v1/tickets/{key}/summary", writeCreds, registry.Writer, []string{"summary.updated"}},
	"entry.append":    {"POST", "/v1/tickets/{key}/entries", writeCreds, registry.Writer, []string{"entry.appended"}},
	"entry.list":      {"GET", "/v1/tickets/{key}/entries", readCreds, registry.Viewer, nil},
	"entry.get":       {"GET", "/v1/tickets/{key}/entries/{id}", readCreds, registry.Viewer, nil},
	"entry.set_state": {"POST", "/v1/tickets/{key}/entries/{id}/state", writeCreds, registry.Writer, []string{"entry.state_set"}},

	"decision.raise":         {"POST", "/v1/workspaces/{ws}/decisions", writeCreds, registry.Writer, []string{"decision.raised", "wait.added"}},
	"decision.amend":         {"PATCH", "/v1/decisions/{key}", writeCreds, registry.Writer, []string{"decision.amended", "wait.added", "wait.cancelled"}},
	"decision.withdraw":      {"POST", "/v1/decisions/{key}/withdraw", writeCreds, registry.Writer, []string{"decision.withdrawn", "wait.cancelled", "entry.state_set"}},
	"decision.reopen":        {"POST", "/v1/decisions/{key}/reopen", writeCreds, registry.Writer, []string{"decision.reopened", "wait.added"}},
	"decision.answer":        {"POST", "/v1/decisions/{key}/answers", writeCreds, registry.Writer, []string{"decision.answered", "decision.superseded", "decision.overridden", "wait.satisfied", "entry.appended", "entry.state_set"}},
	"decision.answer_batch":  {"POST", "/v1/decisions/answers", writeCreds, registry.Writer, nil},
	"ticket.transition_many": {"POST", "/v1/tickets/transitions", writeCreds, registry.Writer, nil},
	"decision.record":        {"POST", "/v1/workspaces/{ws}/decisions/record", registry.Web, registry.Writer, []string{"decision.recorded", "entry.appended"}},
	"decision.record_own":    {"POST", "/v1/workspaces/{ws}/decisions/record-own", writeCreds, registry.Writer, []string{"decision.recorded", "entry.appended"}},
	"decision.reclassify":    {"POST", "/v1/decisions/{key}/reclassify", registry.Web, registry.Writer, []string{"decision.reclassified", "decision.raised", "wait.added", "entry.state_set"}},
	"decision.take":          {"POST", "/v1/decisions/{key}/take", writeCreds, registry.Writer, []string{"decision.taken"}},
	"decision.share":         {"POST", "/v1/decisions/{key}/share", writeCreds, registry.Writer, []string{"decision.shared"}},
	"decision.lean":          {"POST", "/v1/decisions/{key}/lean", writeCreds, registry.Writer, []string{"decision.leaned"}},
	"approval.share":         {"POST", "/v1/tickets/{key}/approval/share", writeCreds, registry.Writer, []string{"approval.shared"}},
	"approval.lean":          {"POST", "/v1/tickets/{key}/approval/lean", writeCreds, registry.Writer, []string{"approval.leaned"}},
	"decision.get":           {"GET", "/v1/decisions/{key}", readCreds, registry.Viewer, nil},
	"decision.list":          {"GET", "/v1/decisions", readCreds, registry.Viewer, nil},

	"enrolment.request": {"POST", "/v1/enrolment-requests", registry.None, registry.Public, []string{"enrolment.requested"}},
	"enrolment.status":  {"GET", "/v1/enrolment-requests/self", registry.Request, registry.Self, nil},
	"enrolment.list":    {"GET", "/v1/enrolment-requests", registry.Web, registry.Self, nil},
	"enrolment.get":     {"GET", "/v1/enrolment-requests/{id}", registry.Web, registry.Self, nil},
	"enrolment.approve": {"POST", "/v1/enrolment-requests/{id}/approve", registry.Web, registry.Admin,
		[]string{"enrolment.approved", "agent.created", "member.added", "member.updated", "connection.added", "connection.updated"}},
	"enrolment.deny": {"POST", "/v1/enrolment-requests/{id}/deny", registry.Web, registry.Admin, []string{"enrolment.denied"}},

	"proposal.create":   {"POST", "/v1/workspaces/{ws}/proposals", registry.Web | registry.Session, registry.Writer, []string{"proposal.created"}},
	"proposal.list":     {"GET", "/v1/proposals", registry.Web | registry.Session, registry.Self, nil},
	"proposal.get":      {"GET", "/v1/proposals/{key}", registry.Web | registry.Session, registry.Viewer, nil},
	"proposal.withdraw": {"POST", "/v1/proposals/{key}/withdraw", registry.Web | registry.Session, registry.Writer, []string{"proposal.withdrawn"}},
	"proposal.deny":     {"POST", "/v1/proposals/{key}/deny", registry.Web | registry.Session, registry.Writer, []string{"proposal.denied"}},
	"proposal.collect":  {"POST", "/v1/proposals/{key}/collect", registry.Session, registry.Writer, []string{"credential.issued", "proposal.collected"}},

	"grant.create": {"POST", "/v1/grants", registry.Web, registry.Admin, []string{"grant.created"}},
	"grant.list":   {"GET", "/v1/grants", registry.Web | registry.Session, registry.Self, nil},
	"grant.get":    {"GET", "/v1/grants/{id}", registry.Web | registry.Session, registry.Self, nil},
	"grant.revoke": {"POST", "/v1/grants/{id}/revoke", registry.Web, registry.Admin,
		[]string{"grant.revoked", "grant.cascaded", "connection.revoked", "member.removed", "member.updated", "credential.revoked", "session.ended"}},
	"workspace_grant.create": {"POST", "/v1/workspace-grants", registry.Web, registry.Operator, []string{"workspace_grant.created"}},
	"workspace_grant.list":   {"GET", "/v1/workspace-grants", registry.Web | registry.Session, registry.Self, nil},
	"workspace_grant.end":    {"POST", "/v1/workspace-grants/{id}/end", registry.Web, registry.Operator, []string{"workspace_grant.ended"}},
	"provision.workspace_create": {"POST", "/v1/provision/workspaces", registry.AgentSession, registry.Writer,
		[]string{"workspace.created", "config.changed", "member.added", "connection.updated", "workspace_grant.used"}},
	"provision.connection_add": {"POST", "/v1/provision/connections", registry.AgentSession, registry.Writer, []string{"connection.added", "credential.issued", "grant.used"}},
	"provision.member_add":     {"POST", "/v1/provision/members", registry.AgentSession, registry.Writer, []string{"agent.created", "member.added", "grant.used"}},

	"wait.add":          {"POST", "/v1/tickets/{key}/waits", writeCreds, registry.Writer, []string{"wait.added"}},
	"wait.close":        {"POST", "/v1/tickets/{key}/waits/{id}/close", writeCreds, registry.Writer, []string{"wait.closed"}},
	"wait.withdraw":     {"POST", "/v1/tickets/{key}/waits/{id}/withdraw", writeCreds, registry.Writer, []string{"wait.cancelled"}},
	"wait.cancel":       {"POST", "/v1/tickets/{key}/waits/{id}/cancel", writeCreds, registry.Writer, []string{"wait.cancelled"}},
	"wait.get":          {"GET", "/v1/tickets/{key}/waits/{id}", readCreds, registry.Viewer, nil},
	"wait.list":         {"GET", "/v1/tickets/{key}/waits", readCreds, registry.Viewer, nil},
	"item.add":          {"POST", "/v1/tickets/{key}/items", writeCreds, registry.Writer, []string{"item.added"}},
	"item.update":       {"PATCH", "/v1/tickets/{key}/items/{id}", writeCreds, registry.Writer, []string{"item.updated"}},
	"item.get":          {"GET", "/v1/tickets/{key}/items/{id}", readCreds, registry.Viewer, nil},
	"item.list":         {"GET", "/v1/tickets/{key}/items", readCreds, registry.Viewer, nil},
	"link.add":          {"POST", "/v1/tickets/{key}/links", writeCreds, registry.Writer, []string{"link.added", "wait.added"}},
	"link.remove":       {"POST", "/v1/tickets/{key}/links/{id}/remove", writeCreds, registry.Writer, []string{"link.removed"}},
	"link.get":          {"GET", "/v1/tickets/{key}/links/{id}", readCreds, registry.Viewer, nil},
	"link.list":         {"GET", "/v1/tickets/{key}/links", readCreds, registry.Viewer, nil},
	"owed.list":         {"GET", "/v1/owed", readCreds, registry.Viewer, nil},
	"pickup.take":       {"POST", "/v1/workspaces/{ws}/pickup/take", writeCreds, registry.Writer, []string{"pickup.taken"}},
	"inbox.list":        {"GET", "/v1/inbox", readCreds, registry.Self, nil},
	"needs.get":         {"GET", "/v1/needs", readCreds, registry.Viewer, nil},
	"read_marker.set":   {"POST", "/v1/read-markers", registry.Web, registry.Self, nil},
	"finished.dismiss":  {"POST", "/v1/finished/dismiss", registry.Web, registry.Self, nil},
	"said_done.dismiss": {"POST", "/v1/said-done/dismiss", registry.Web, registry.Self, nil},
	"fyi.read":          {"POST", "/v1/workspaces/{ws}/fyi/read", registry.AgentSession, registry.Viewer, []string{"fyi.read"}},
	"event.list":        {"GET", "/v1/events", readCreds, registry.Viewer, nil},
	// An arc's pictures (BAT-148).
	"ticket.pictures": {"GET", "/v1/tickets/{key}/pictures", readCreds, registry.Viewer, nil},
	"progress.get":    {"GET", "/v1/workspaces/{ws}/progress", readCreds, registry.Viewer, nil},
	// Slice 4 (slice 4 plan, section 2).
	"attachment.upload":    {"POST", "/v1/tickets/{key}/attachments", writeCreds, registry.Writer, []string{"attachment.uploaded"}},
	"attachment.list":      {"GET", "/v1/tickets/{key}/attachments", readCreds, registry.Viewer, nil},
	"attachment.get":       {"GET", "/v1/tickets/{key}/attachments/{id}", readCreds, registry.Viewer, nil},
	"attachment.content":   {"GET", "/v1/tickets/{key}/attachments/{id}/content", readCreds, registry.Viewer, nil},
	"attachment.thumbnail": {"GET", "/v1/tickets/{key}/attachments/{id}/thumbnail", readCreds, registry.Viewer, nil},
	"attachment.withdraw":  {"POST", "/v1/tickets/{key}/attachments/{id}/withdraw", writeCreds, registry.Writer, []string{"attachment.withdrawn"}},
	// R400, R402: a page's 15-minute link, a read, for a person's web session.
	"attachment.page_link": {"POST", "/v1/tickets/{key}/attachments/{id}/page_link", registry.Web, registry.Viewer, nil},
	"admin.storage":        {"GET", "/v1/admin/storage", registry.Web, registry.Operator, nil},
	"workspace.storage":    {"GET", "/v1/workspaces/{ws}/storage", registry.Web, registry.Admin, nil},
	"lint.check":           {"POST", "/v1/lint/check", readCreds, registry.Viewer, nil},
	"lint.scan":            {"GET", "/v1/workspaces/{ws}/lint/scan", readCreds, registry.Viewer, nil},
	"lint_rule.list":       {"GET", "/v1/workspaces/{ws}/lint/rules", readCreds, registry.Viewer, nil},
	"lint_rule.get":        {"GET", "/v1/workspaces/{ws}/lint/rules/{id}", readCreds, registry.Viewer, nil},
	"lint_rule.add":        {"POST", "/v1/workspaces/{ws}/lint/rules", registry.Web, registry.Admin, []string{"lint_rule.added"}},
	"lint_rule.update":     {"PATCH", "/v1/workspaces/{ws}/lint/rules/{id}", registry.Web, registry.Admin, []string{"lint_rule.updated"}},
	"lint_rule.remove":     {"POST", "/v1/workspaces/{ws}/lint/rules/{id}/remove", registry.Web, registry.Admin, []string{"lint_rule.removed"}},
	"lint_allow.list":      {"GET", "/v1/workspaces/{ws}/lint/allow", readCreds, registry.Viewer, nil},
	"lint_allow.get":       {"GET", "/v1/workspaces/{ws}/lint/allow/{id}", readCreds, registry.Viewer, nil},
	"lint_allow.add":       {"POST", "/v1/workspaces/{ws}/lint/allow", registry.Web, registry.Admin, []string{"lint_allow.added", "proposal.approved"}},
	"lint_allow.update":    {"PATCH", "/v1/workspaces/{ws}/lint/allow/{id}", registry.Web, registry.Admin, []string{"lint_allow.updated"}},
	"lint_allow.remove":    {"POST", "/v1/workspaces/{ws}/lint/allow/{id}/remove", registry.Web, registry.Admin, []string{"lint_allow.removed"}},
	"redaction.plan":       {"POST", "/v1/workspaces/{ws}/redactions/plan", registry.Web, registry.Admin, nil},
	"redaction.apply":      {"POST", "/v1/workspaces/{ws}/redactions", registry.Web, registry.Admin, []string{"redaction.applied"}},
	"template.list":        {"GET", "/v1/workspaces/{ws}/templates", readCreds, registry.Viewer, nil},
	"template.get":         {"GET", "/v1/workspaces/{ws}/templates/{key}", readCreds, registry.Viewer, nil},
	"template.edit":        {"POST", "/v1/workspaces/{ws}/templates/{key}", registry.Web, registry.Writer, []string{"template.edited", "template.activated", "proposal.approved"}},
	"template.activate":    {"POST", "/v1/workspaces/{ws}/templates/{key}/activate", registry.Web, registry.Writer, []string{"template.activated"}},
	"template.retire":      {"POST", "/v1/workspaces/{ws}/templates/{key}/retire", registry.Web, registry.Writer, []string{"template.retired"}},
	"template.propose":     {"POST", "/v1/workspaces/{ws}/templates/{key}/versions", registry.Session, registry.Writer, []string{"proposal.created"}},
	// Slice 2d (slice 2d plan, section 2).
	"snapshot.get":  {"GET", "/v1/tickets/{key}/snapshot", readCreds, registry.Viewer, nil},
	"handoff.write": {"POST", "/v1/tickets/{key}/handoff", writeCreds, registry.Writer, []string{"handoff.written", "summary.updated", "ticket.transitioned"}},
	"item.settle":   {"POST", "/v1/tickets/{key}/items/settle", writeCreds, registry.Writer, []string{"item.updated", "item.added"}},
	// Hotfix batch 41b (R408).
	"item.make_tickets": {"POST", "/v1/tickets/{key}/items/tickets", writeCreds, registry.Writer, []string{"ticket.created", "wait.added"}},
	// Hotfix batch 6 (R209, BAT-29).
	"lint_mark.list": {"GET", "/v1/workspaces/{ws}/lint/marks", readCreds, registry.Viewer, nil},
	// Hotfix batch 19 (R297).
	"agent_check.counts": {"GET", "/v1/workspaces/{ws}/lint/agent-checks", readCreds, registry.Viewer, nil},
	"digest.get":         {"GET", "/v1/digest", registry.Session, registry.Viewer, nil},

	// Slice 3 (slice 3 plan, section 2).
	"claim.take":          {"POST", "/v1/tickets/{key}/claim", writeCreds, registry.Writer, []string{"claim.taken", "claim.expired", "claim.revoked", "ticket.transitioned"}},
	"claim.renew":         {"POST", "/v1/claims/renew", registry.Session, registry.Writer, []string{"claim.renewed"}},
	"claim.release":       {"POST", "/v1/tickets/{key}/claim/release", writeCreds, registry.Writer, []string{"claim.released"}},
	"claim.takeover":      {"POST", "/v1/tickets/{key}/claim/takeover", writeCreds, registry.Writer, []string{"claim.taken_over"}},
	"claim.break":         {"POST", "/v1/tickets/{key}/claim/break", writeCreds, registry.Writer, []string{"claim.broken", "wait.added"}},
	"review.submit":       {"POST", "/v1/tickets/{key}/reviews", writeCreds, registry.Writer, []string{"review.submitted", "entry.appended"}},
	"event.stream":        {"GET", "/v1/events/stream", readCreds, registry.Viewer, nil},
	"view.list":           {"GET", "/v1/workspaces/{ws}/views", registry.Web, registry.Viewer, nil},
	"view.save":           {"POST", "/v1/workspaces/{ws}/views", registry.Web, registry.Viewer, []string{"view.saved"}},
	"view.delete":         {"POST", "/v1/workspaces/{ws}/views/{id}/delete", registry.Web, registry.Viewer, []string{"view.deleted"}},
	"notification.list":   {"GET", "/v1/notifications", registry.Web, registry.Self, nil},
	"security_event.list": {"GET", "/v1/security-events", registry.Web, registry.Operator, nil},
	"me.signins":          {"GET", "/v1/me/signins", registry.Web, registry.Self, nil},
	"item.cues":           {"GET", "/v1/tickets/{key}/items/cues", readCreds, registry.Viewer, nil},

	// Arcs (arcs plan, section 2).
	"focus.get":      {"GET", "/v1/workspaces/{ws}/focus", readCreds, registry.Viewer, nil},
	"focus.change":   {"PUT", "/v1/workspaces/{ws}/focus", writeCreds, registry.Writer, []string{"focus.changed", "proposal.approved"}},
	"focus.validate": {"POST", "/v1/workspaces/{ws}/focus/validate", writeCreds, registry.Writer, nil},

	// Design documents (design-docs plan, section 2; appendix A2).
	"doc.list":            {"GET", "/v1/workspaces/{ws}/docs", readCreds, registry.Viewer, nil},
	"doc.read":            {"GET", "/v1/workspaces/{ws}/docs/{doc}", readCreds, registry.Viewer, nil},
	"doc.create":          {"POST", "/v1/workspaces/{ws}/docs", writeCreds, registry.Writer, []string{"ticket.created", "link.added", "doc.created", "doc.saved"}},
	"doc.save":            {"PUT", "/v1/workspaces/{ws}/docs/{doc}", writeCreds, registry.Writer, []string{"doc.saved", "proposal.approved"}},
	"doc.propose":         {"POST", "/v1/workspaces/{ws}/docs/{doc}/proposals", registry.Session, registry.Writer, []string{"proposal.created"}},
	"doc.restore":         {"POST", "/v1/workspaces/{ws}/docs/{doc}/restore", registry.Web, registry.Writer, []string{"doc.saved"}},
	"doc.history":         {"GET", "/v1/workspaces/{ws}/docs/{doc}/versions", readCreds, registry.Viewer, nil},
	"doc.approval":        {"GET", "/v1/workspaces/{ws}/docs/{doc}/proposals/{proposal}", registry.Web | registry.Session, registry.Viewer, nil},
	"doc.comment":         {"POST", "/v1/workspaces/{ws}/docs/{doc}/comments", writeCreds, registry.Writer, []string{"doc.commented"}},
	"doc.comment.resolve": {"POST", "/v1/workspaces/{ws}/docs/{doc}/comments/{id}/resolve", writeCreds, registry.Writer, []string{"doc.comment_resolved"}},
	"doc.comment.reopen":  {"POST", "/v1/workspaces/{ws}/docs/{doc}/comments/{id}/reopen", writeCreds, registry.Writer, []string{"doc.comment_reopened"}},
	"doc.comments":        {"GET", "/v1/workspaces/{ws}/docs/{doc}/comments", readCreds, registry.Viewer, nil},
	"doc.refs":            {"GET", "/v1/workspaces/{ws}/doc-refs", readCreds, registry.Viewer, nil},
	"doc.stale":           {"GET", "/v1/workspaces/{ws}/docs/stale", readCreds, registry.Viewer, nil},
	"doc.ask":             {"POST", "/v1/workspaces/{ws}/docs/{doc}/asks", registry.Web, registry.Writer, []string{"doc.update_asked"}},
	"doc.still_right":     {"POST", "/v1/workspaces/{ws}/docs/{doc}/still-right", registry.Web, registry.Writer, []string{"doc.marked_still_right"}},
	"doc.agent.set":       {"PUT", "/v1/workspaces/{ws}/docs/{doc}/agent", registry.Web, registry.Writer, []string{"doc.agent_set"}},
	"doc.import":          {"POST", "/v1/workspaces/{ws}/docs/import", writeCreds, registry.Writer, []string{"ticket.created", "link.added", "attachment.uploaded", "doc.created", "doc.saved"}},
	"doc.export":          {"GET", "/v1/workspaces/{ws}/docs/{doc}/export", readCreds, registry.Viewer, nil},
	"doc.prefs":           {"POST", "/v1/doc-prefs", registry.Web, registry.Self, nil},
}

// The write rules the plan's tables state: key (and required from agents),
// version, and the operations whose reply carries a secret shown once.
var (
	keyed = []string{"person.create", "agent.create", "workspace.create", "member.add", "connection.add", "ticket.create", "token.create",
		"entry.append", "decision.raise", "decision.amend", "decision.withdraw", "decision.reopen", "decision.answer",
		"decision.answer_batch", "connection.update_batch", "ticket.transition_many", "decision.record", "decision.record_own", "decision.reclassify", "decision.take",
		"enrolment.approve", "proposal.create", "provision.connection_add", "provision.member_add", "provision.workspace_create",
		"wait.add", "wait.close", "wait.withdraw", "wait.cancel", "item.add", "item.update", "link.add", "link.remove",
		"attachment.upload", "attachment.withdraw", "lint_rule.add", "lint_rule.update", "lint_rule.remove", "lint_allow.add",
		"lint_allow.update", "lint_allow.remove", "redaction.apply", "template.edit", "template.activate", "template.retire",
		"template.propose", "handoff.write", "item.settle", "item.make_tickets"}

	// keyRequired are the creates whose key agents must send (appendix A1):
	// the follow-up's proposal.create and provision operations say "key
	// required", and agents are who send them.
	keyRequired = []string{"ticket.create", "entry.append", "decision.raise", "proposal.create", "provision.connection_add", "provision.member_add", "provision.workspace_create",
		"wait.add", "item.add", "link.add", "attachment.upload", "template.propose",
		// Slice 2d's writes of several parts: a retry must not hand off,
		// settle or move twice.
		"handoff.write", "item.settle",
		// A ticket from each step with none: a retry replays, and the lock
		// makes each once whoever sends it (R408).
		"item.make_tickets",
		// The one write past the creates: it carries no version, so only
		// its key makes an agent's retry safe (2c's review round 1, S6).
		"wait.withdraw",
		// The find step's dismiss carries no version either (find-step
		// plan, section 2).
		"similar.dismiss"}

	// batches require a key from every caller: each item's derives from it
	// (ruling R45).
	batches = []string{"decision.answer_batch", "connection.update_batch", "ticket.transition_many"}

	// decide are the operations that need the decide scope, which write
	// does not imply (slice 2b plan, ruling 5).
	decide = []string{"decision.record_own", "decision.answer", "decision.answer_batch", "decision.take", "decision.lean", "approval.lean"}

	// propose and provision are the operations that need those scopes,
	// which no other scope implies (follow-up plan, ruling 9).
	propose   = []string{"proposal.create", "proposal.withdraw", "proposal.collect", "template.propose"}
	provision = []string{"provision.connection_add", "provision.member_add", "provision.workspace_create"}

	// attach are the operations that need the attach scope, which no other
	// scope implies (slice 4 plan, ruling 36).
	attach = []string{"attachment.upload", "attachment.withdraw"}

	// claimOps are the operations that need the claim scope, which write
	// implies at authorisation (R85c).
	claimOps = []string{"claim.take", "claim.renew", "claim.release", "claim.takeover"}

	// arcsScoped are the operations that need a level of the arcs
	// permission, which no other scope implies (arcs plan, ruling 6).
	arcsScoped = map[string]registry.Scope{"focus.change": registry.Arcs, "focus.validate": registry.ArcsPropose}

	// proposable are the operations an agent may propose and a human
	// approves by sending them with "proposal" (follow-up plan, section 4):
	// the admin operations, item.update (BAT-65), ticket.transition
	// (BAT-42) and focus.change (arcs plan, section 2).
	proposable = []string{"arcs.move", "agent.create", "workspace.create", "member.add", "member.update", "member.remove", "connection.add", "connection.update",
		"connection.revoke", "config.change", "template.edit", "lint_allow.add", "item.update", "ticket.transition", "focus.change",
		// doc.save (design-docs plan, section 2): an agent's edit is a
		// proposal, approved by sending doc.save with it.
		"doc.save"}

	// creates201 are the writes that answer 201 besides the .create and
	// .add operations: an appended entry (F5), a raised decision (F9), an
	// answer (F10) and a recorded decision.
	creates201 = []string{"entry.append", "decision.raise", "decision.answer", "decision.record", "decision.record_own", "enrolment.request", "proposal.collect",
		"attachment.upload", "redaction.apply", "template.propose", "doc.propose", "doc.comment", "doc.ask", "doc.import"}

	versioned = []string{"claim.take", "view.save", "view.delete", "ticket.update", "ticket.transition", "ticket.mark_duplicate", "config.change", "member.update", "member.remove",
		"person.update", "agent.update", "me.update", "connection.confirm", "summary.update", "entry.set_state",
		"decision.amend", "decision.withdraw", "decision.reopen", "decision.answer", "decision.reclassify", "decision.share",
		"enrolment.approve", "proposal.withdraw", "connection.update", "connection.add_workspace",
		"wait.close", "wait.cancel", "item.update", "link.remove",
		"lint_rule.update", "lint_rule.remove", "lint_allow.update", "lint_allow.remove", "template.activate", "template.retire",
		"focus.change", "doc.save", "doc.restore", "doc.still_right"}

	// noKey takes no idempotency key: its caller has no actor yet, or
	// its reply is a credential a replay could not return, or it carries a
	// password, or it reissues a secret by design.
	noKey = []string{"setup.complete", "auth.login", "auth.logout", "password.link_accept", "me.password_change",
		"person.reset_link", "connection.reissue_code", "connection.enroll", "session.start", "enrolment.request"}

	withSecret = map[string][]string{
		"person.create":            {"invitation_link"},
		"person.reset_link":        {"reset_link"},
		"connection.add":           {"enroll_command", "enrolment_code"},
		"connection.reissue_code":  {"enroll_command", "enrolment_code"},
		"connection.enroll":        {"connection_token"},
		"session.start":            {"session_token"},
		"token.create":             {"personal_token"},
		"enrolment.request":        {"request_code"},
		"proposal.collect":         {"enroll_command", "enrolment_code"},
		"provision.connection_add": {"enroll_command", "enrolment_code"},
	}
)

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// TestRegistryDeclarations checks that every section 2 operation is declared,
// and none other, with its route, credentials, access, scope, stream, key
// and version rules, errors and events (plan section 12, P1's acceptance).
func TestRegistryDeclarations(t *testing.T) {
	r := registry.New()
	api.Register(r)
	specs := r.Specs()
	if len(specs) != len(plan) {
		t.Errorf("%d operations declared; plan section 2 has %d", len(specs), len(plan))
	}
	seen := map[string]bool{}
	for _, s := range specs {
		seen[s.Name] = true
		p, ok := plan[s.Name]
		if !ok {
			t.Errorf("%s: declared, but not in plan section 2", s.Name)
			continue
		}
		bad := func(format string, args ...any) { t.Errorf("%s: "+format, append([]any{s.Name}, args...)...) }
		if s.Method != p.method || s.Path != p.path {
			bad("route %s %s, plan says %s %s", s.Method, s.Path, p.method, p.path)
		}
		if s.Creds != p.creds {
			bad("credentials %s, plan says %s", s.Creds, p.creds)
		}
		if s.Access != p.access {
			bad("access %s, plan says %s", s.Access, p.access)
		}
		if s.Summary == "" || strings.HasSuffix(s.Summary, ".") {
			bad("a summary is one line without a final full stop: %q", s.Summary)
		}
		// Scope: read and write for operations tokens reach, decide for
		// answering and taking decisions, none for the rest.
		tokens := registry.Session | registry.Connection | registry.Personal
		switch {
		case s.Creds&tokens == 0 && s.Scope != registry.NoScope:
			bad("scope %s, but no token reaches it", s.Scope)
		case contains(decide, s.Name) && s.Scope != registry.Decide:
			bad("scope %s, want decide (slice 2b plan, ruling 5)", s.Scope)
		case contains(propose, s.Name) && s.Scope != registry.Propose:
			bad("scope %s, want propose (follow-up plan, ruling 9)", s.Scope)
		case contains(provision, s.Name) && s.Scope != registry.Provision:
			bad("scope %s, want provision (follow-up plan, ruling 9)", s.Scope)
		case contains(attach, s.Name) && s.Scope != registry.Attach:
			bad("scope %s, want attach (slice 4 plan, ruling 36)", s.Scope)
		case contains(claimOps, s.Name) != (s.Scope == registry.Claim):
			bad("scope %s; the claim scope is claim.take's, .renew's, .release's and .takeover's alone (R85c)", s.Scope)
		case arcsScoped[s.Name] != 0 || s.Scope == registry.ArcsPropose || s.Scope == registry.Arcs || s.Scope == registry.ArcsApprove:
			if want := arcsScoped[s.Name]; s.Scope != want {
				bad("scope %s, want %s (arcs plan, ruling 6)", s.Scope, want)
			}
		case !contains(decide, s.Name) && !contains(propose, s.Name) && !contains(provision, s.Name) && !contains(attach, s.Name) && !contains(claimOps, s.Name) &&
			s.Creds&tokens != 0 &&
			s.IsWrite() && s.Creds.Has(registry.AgentSession) && s.Access == registry.Writer && s.Scope != registry.Write:
			bad("scope %s for a write tokens make", s.Scope)
		case s.Creds&tokens != 0 && !s.IsWrite() && s.Scope != registry.Read:
			bad("scope %s for a read", s.Scope)
		}
		// The human-only floor: every operation only a web session reaches.
		if s.Creds == registry.Web && !s.IsFloor() {
			bad("only a web session reaches it, but it is not marked floor")
		}
		if s.IsFloor() && s.Creds != registry.Web {
			bad("floor, but credentials %s", s.Creds)
		}
		// Events: the plan's, at least.
		for _, e := range p.events {
			if !contains(s.Events, e) {
				bad("does not declare event %s", e)
			}
		}
		if !s.IsWrite() && len(s.Events) > 0 {
			bad("a read declares events %v", s.Events)
		}
		// Errors: every code known, the 401s on every operation, and
		// access_required (some credential kind is always refused).
		if len(s.Errors) == 0 {
			bad("declares no errors")
		}
		for _, c := range s.Errors {
			if !problem.Known(c) {
				bad("error %q is not in internal/problem", c)
			}
		}
		for _, c := range []string{"unauthenticated", "token_revoked", "session_ended", "access_required"} {
			if !s.AllowsError(c) {
				bad("does not declare %s", c)
			}
		}
		if !sort.StringsAreSorted(s.Errors) {
			bad("errors are not sorted: %v", s.Errors)
		}
		// Streams: identity writes lock the instance; workspace, ticket and
		// decision paths lock their workspace (ruling R40); a batch locks
		// none of its own, each item its own.
		switch {
		case s.Name == "workspace.archive" || s.Name == "workspace.restore":
			// The instance stream records them, and archiving ends
			// sessions, so they lock the instance first and their Load the
			// workspace, with every workspace the ended sessions act in (R364).
			if s.Stream != registry.Instance {
				bad("stream %+v, want the instance", s.Stream)
			}
		case strings.HasPrefix(s.Path, "/v1/workspaces/{ws}"):
			if s.Stream != registry.Workspace("ws") {
				bad("stream %+v, want the workspace named by {ws}", s.Stream)
			}
		case strings.HasPrefix(s.Path, "/v1/tickets/{key}"):
			if s.Stream != registry.Ticket("key") {
				bad("stream %+v, want the workspace of the ticket {key}", s.Stream)
			}
		case strings.HasPrefix(s.Path, "/v1/decisions/{key}"):
			if s.Stream != registry.Decision("key") {
				bad("stream %+v, want the workspace of the decision {key}", s.Stream)
			}
		case s.Name == "proposal.collect":
			// It issues a credential, an instance event, so it locks the
			// instance first and its Load the proposal's workspace (A4).
			if s.Stream != registry.Instance {
				bad("stream %+v, want the instance", s.Stream)
			}
		case strings.HasPrefix(s.Path, "/v1/proposals/{key}"):
			if s.Stream != registry.Proposal("key") {
				bad("stream %+v, want the workspace of the proposal {key}", s.Stream)
			}
		case s.IsBatch():
			if s.Stream != (registry.Stream{}) {
				bad("stream %+v, want none: each item locks its own", s.Stream)
			}
		case s.IsWrite():
			if s.Stream != registry.Instance {
				bad("stream %+v, want the instance", s.Stream)
			}
		}
		if s.IsBatch() != contains(batches, s.Name) {
			bad("batch %q, plan says %v", s.Batch, contains(batches, s.Name))
		}
		if s.Proposable != contains(proposable, s.Name) {
			bad("proposable %v, plan says %v", s.Proposable, contains(proposable, s.Name))
		}
		// Write rules.
		if s.IsWrite() {
			switch {
			case contains(noKey, s.Name):
				if s.Key != registry.KeyNone {
					bad("takes a key, but it should not")
				}
			case contains(keyRequired, s.Name):
				if s.Key != registry.KeyRequiredForAgents {
					bad("key rule %v, want required from agents", s.Key)
				}
			case contains(batches, s.Name):
				if s.Key != registry.KeyRequired {
					bad("key rule %v, want required from every caller (ruling R45)", s.Key)
				}
			default:
				if s.Key != registry.KeyAccepted {
					bad("key rule %v, want accepted (every other write accepts one, design 4.4)", s.Key)
				}
			}
			if contains(keyed, s.Name) && s.Key == registry.KeyNone {
				bad("the plan marks it key")
			}
			if s.Versioned != contains(versioned, s.Name) {
				bad("versioned %v, plan says %v", s.Versioned, contains(versioned, s.Name))
			}
		}
		// Secrets shown once: marked, named at the top level, and reissued.
		var got []string
		for _, path := range registry.SecretPaths(reflect.TypeOf(s.Out)) {
			if len(path) != 1 {
				bad("secret field %v is not at the top level of the body", path)
			}
			got = append(got, path[len(path)-1])
		}
		sort.Strings(got)
		if want := withSecret[s.Name]; strings.Join(got, ",") != strings.Join(want, ",") {
			bad("secret fields %v, want %v", got, want)
		}
		if len(got) > 0 && s.Reissue == "" {
			bad("carries a secret but names no operation that reissues it")
		}
		// Creates answer 201: an appended entry is one (appendix F5), and so
		// are a raised or recorded decision and an answer (F9, F10); a
		// batch answers 200 with a result per item (ruling R45).
		creates := strings.HasSuffix(s.Name, ".create") || strings.HasSuffix(s.Name, ".add") || contains(creates201, s.Name)
		if s.IsWrite() && creates && s.SuccessStatus() != 201 {
			bad("a create answers %d", s.SuccessStatus())
		}
		if s.IsBatch() && s.SuccessStatus() != 200 {
			bad("a batch answers %d, want 200", s.SuccessStatus())
		}
	}
	for name := range plan {
		if !seen[name] {
			t.Errorf("%s: in plan section 2, but not declared", name)
		}
	}
}

// TestEveryWriteStringClassified checks that every string every write takes,
// nested ones and path parameters included, carries a lint class (appendix
// D2; plan section 12, P1's acceptance), and that each write whose strings
// the lint reads declares redaction_lint.
func TestEveryWriteStringClassified(t *testing.T) {
	for _, s := range api.Specs() {
		if !s.IsWrite() {
			continue
		}
		if u := registry.UnclassifiedStrings(reflect.TypeOf(s.In)); len(u) > 0 {
			t.Errorf("%s: unclassified strings %v", s.Name, u)
		}
		linted := false
		walkClasses(reflect.TypeOf(s.In), func(class string) {
			if class == registry.LintText || class == registry.LintIdentifier || class == registry.LintJSON {
				linted = true
			}
		})
		// A batch lints nothing itself: each item's command lints the
		// item, and its result carries the refusal (ruling R45).
		if linted && !s.IsBatch() && !s.AllowsError("redaction_lint") {
			t.Errorf("%s: its strings are linted, but it does not declare redaction_lint", s.Name)
		}
		if s.IsBatch() && s.AllowsError("redaction_lint") {
			t.Errorf("%s: a batch declares redaction_lint, which only its items return", s.Name)
		}
	}
}

// walkClasses calls fn with the lint class of every field of t, nested ones
// included.
func walkClasses(t reflect.Type, fn func(class string)) {
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		for _, f := range reflect.VisibleFields(t) {
			if c := f.Tag.Get(registry.LintTag); c != "" {
				fn(c)
				continue
			}
			walk(f.Type)
		}
	}
	walk(t)
}

// TestIdentifierFieldsHavePatterns checks that every field of class
// identifier states a pattern or an enum, so that validation enforces
// appendix D2's ^[A-Za-z0-9._:-]{1,128}$ shape before the lint runs.
func TestIdentifierFieldsHavePatterns(t *testing.T) {
	for _, s := range api.Specs() {
		eachField(reflect.TypeOf(s.In), func(f reflect.StructField) {
			if f.Tag.Get(registry.LintTag) != registry.LintIdentifier {
				return
			}
			if f.Tag.Get("pattern") == "" && f.Tag.Get("enum") == "" {
				t.Errorf("%s: identifier field %s has neither a pattern nor an enum", s.Name, f.Name)
			}
		})
	}
}

// TestPatternsMatchTags checks that every pattern tag is one of the shared
// patterns, each compiles, and each accepts its own examples.
func TestPatternsMatchTags(t *testing.T) {
	known := map[string]bool{}
	for _, p := range api.Patterns {
		if _, err := regexp.Compile(p); err != nil {
			t.Errorf("pattern %s: %v", p, err)
		}
		known[p] = true
	}
	for _, s := range api.Specs() {
		for _, typ := range []reflect.Type{reflect.TypeOf(s.In), reflect.TypeOf(s.Out)} {
			eachField(typ, func(f reflect.StructField) {
				p := f.Tag.Get("pattern")
				if p == "" {
					return
				}
				if !known[p] {
					t.Errorf("%s: field %s has pattern %s, which is not one of api.Patterns", s.Name, f.Name, p)
				}
				ex := f.Tag.Get("example")
				if ex == "" || strings.HasPrefix(ex, "[") {
					return
				}
				if !regexp.MustCompile(p).MatchString(ex) {
					t.Errorf("%s: field %s: example %q does not match %s", s.Name, f.Name, ex, p)
				}
			})
		}
	}
	for _, c := range []struct{ pattern, ok, bad string }{
		{api.PatternProposal, "PA-P7", "PA-D7"},
		{api.PatternProposal, "ABCDEFGHIJ-P999999999999999999", "PA-P07"},
		{api.PatternDecision, "PA-D7", "PA-P7"},
		{api.PatternTicket, "PA-7", "PA-P7"},
		{api.PatternUserCode, "WDJB-MJHT", "WDJB-MJHA"},
		{api.PatternUserCode, "wdjbmjht", "WDJB-MJH"},
		{api.PatternEnrolmentRequestID, "er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "er_01JA6Z3E4M7Q8R2S5T6V7W8X9I"},
		{api.PatternGrantID, "g_01JA6Z3E4M7Q8R2S5T6V7W8X9Y", "gr_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"},
		{api.PatternDecision, "PA-D7", "PA-7"},
		{api.PatternDecision, "ABCDEFGHIJ-D999999999999999999", "PA-D07"},
		{api.PatternTicket, "PA-7", "PA-D7"},
		{api.PatternBatchKey, strings.Repeat("k", 125), strings.Repeat("k", 126)},
		{api.PatternOptionKey, "B2", "B-2"},
		{api.PatternDelegate, "role:reviewer", "role:"},
		{api.PatternWaitingOn, "actor:rev-1", "rev-1"},
		{api.PatternWorkspace, "PA", "pa"},
		{api.PatternWorkspace, "BASIC", "ABCDEFGHIJK"},
		{api.PatternTicket, "PA-7", "PA-07"},
		{api.PatternHandle, "impl-1", "Impl-1"},
		{api.PatternLabel, "box-b", "box b"},
		{api.PatternKey, "PA:demo:checkout", "PA/demo"},
		{api.PatternSessionID, "s_01JA6Z3E4M7Q8R2S5T6V7W7K2F", "s_01JA6Z3E4M7Q8R2S5T6V7W7K2"},
	} {
		re := regexp.MustCompile(c.pattern)
		if !re.MatchString(c.ok) || re.MatchString(c.bad) {
			t.Errorf("%s: want %q to match and %q not to", c.pattern, c.ok, c.bad)
		}
	}
}

// eachField calls fn for every struct field reachable from t.
func eachField(t reflect.Type, fn func(f reflect.StructField)) {
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		for _, f := range reflect.VisibleFields(t) {
			if !f.IsExported() {
				continue
			}
			fn(f)
			walk(f.Type)
		}
	}
	walk(t)
}

// TestInputTypesAreDistinct checks that no two operations share an input
// type: internal/httpapi finds each operation's typed mount by it.
func TestInputTypesAreDistinct(t *testing.T) {
	by := map[reflect.Type]string{}
	for _, s := range api.Specs() {
		in := reflect.TypeOf(s.In)
		if other, dup := by[in]; dup {
			t.Errorf("%s and %s share the input type %s", s.Name, other, in)
		}
		by[in] = s.Name
	}
}

// TestBatchReplyShape: a batch's declared output, which the OpenAPI file
// and the UI's types describe, has exactly the members of the reply core
// writes (registry.BatchReply; ruling R45): results, each with index, key,
// status, and ack or problem. A reply core wrote reads into it whole.
func TestBatchReplyShape(t *testing.T) {
	members := func(t reflect.Type) []string {
		var out []string
		for _, f := range reflect.VisibleFields(t) {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			out = append(out, name)
		}
		sort.Strings(out)
		return out
	}
	pairs := [][2]reflect.Type{
		{reflect.TypeFor[api.DecisionAnswerBatchOut](), reflect.TypeFor[registry.BatchReply]()},
		{reflect.TypeFor[api.DecisionAnswerBatchResult](), reflect.TypeFor[registry.BatchResult]()},
		{reflect.TypeFor[api.TicketTransitionManyOut](), reflect.TypeFor[registry.BatchReply]()},
		{reflect.TypeFor[api.TicketTransitionManyResult](), reflect.TypeFor[registry.BatchResult]()},
		{reflect.TypeFor[api.ConnectionUpdateBatchOut](), reflect.TypeFor[registry.BatchReply]()},
		{reflect.TypeFor[api.ConnectionUpdateBatchResult](), reflect.TypeFor[registry.BatchResult]()},
	}
	described := map[reflect.Type]bool{}
	for _, p := range pairs {
		described[p[0]] = true
	}
	for _, p := range pairs {
		if a, b := members(p[0]), members(p[1]); strings.Join(a, ",") != strings.Join(b, ",") {
			t.Errorf("%s has members %v; registry's %s has %v", p[0], a, p[1], b)
		}
	}
	r := registry.New()
	api.Register(r)
	for _, s := range r.Specs() {
		if !s.IsBatch() {
			continue
		}
		if out := reflect.TypeOf(s.Out); !described[out] {
			t.Errorf("%s answers %T; describe it as registry.BatchReply's shape", s.Name, s.Out)
		}
		item, ok := r.Spec(s.Batch)
		if !ok {
			t.Fatalf("%s: no item operation %s", s.Name, s.Batch)
		}
		in := reflect.New(reflect.TypeOf(s.In)).Interface().(registry.BatchInput)
		for _, it := range in.BatchItems() {
			if reflect.TypeOf(it.In) != reflect.PointerTo(reflect.TypeOf(item.In)) {
				t.Errorf("%s's items are %T, want *%T", s.Name, it.In, item.In)
			}
		}
	}
	// An item of decision.answer_batch carries the answer as decision.answer
	// takes it, under the decision's key, and no idempotency key: core sets
	// each item's own.
	v := int64(3)
	b := &api.DecisionAnswerBatchIn{Body: api.DecisionAnswerBatchBody{IdempotencyKey: "ui-b1", Answers: []api.DecisionAnswerItem{
		{Decision: "PA-D11", ExpectedVersion: &v, DecisionAnswerFields: api.DecisionAnswerFields{Kind: "change", Option: "B",
			Text: "B, but only for new carts.\r\n", Comment: "Check the email receipt too."}},
	}}}
	items := b.BatchItems()
	got, ok := items[0].In.(*api.DecisionAnswerIn)
	if len(items) != 1 || !ok || items[0].Key != "PA-D11" || got.Key != "PA-D11" || got.Body.ExpectedVersion != &v ||
		got.Body.IdempotencyKey != "" || !reflect.DeepEqual(got.Body.DecisionAnswerFields, b.Body.Answers[0].DecisionAnswerFields) {
		t.Fatalf("items %+v", items)
	}
}

// TestSystemSpecs: the operations only the server's jobs run have no
// route, no credential kind and System access, and are not among the
// routed specs the CLI, the client and the OpenAPI file read (slice 2b
// plan, ruling 3).
func TestSystemSpecs(t *testing.T) {
	routed := map[string]bool{}
	for _, s := range api.Specs() {
		routed[s.Name] = true
		if s.SystemOnly {
			t.Errorf("%s: SystemOnly among the routed specs", s.Name)
		}
	}
	names := []string{}
	for _, s := range api.SystemSpecs() {
		names = append(names, s.Name)
		if !s.SystemOnly || s.Method != "" || s.Path != "" || s.Creds != 0 || s.Access != registry.System || routed[s.Name] {
			t.Errorf("%s: %+v", s.Name, s)
		}
		if !s.AllowsError(problem.CodeNotFound) {
			t.Errorf("%s: does not declare not_found, its refusal to every caller but the system", s.Name)
		}
	}
	if want := "server.restart,server.stop,clock.jump,arc_type.upgrade,design_type.upgrade,claim.reap,pickup.sweep,decision.deadline"; strings.Join(names, ",") != want {
		t.Errorf("system specs %v, want %s", names, want)
	}
}

// TestSessionEndersDeclareClaimEvents (I17, A4's Ended sessions): every
// operation that may end a session declares session.ended, and with it the
// claim.revoked and claim.expired that ending its claims records; no read
// declares them.
func TestSessionEndersDeclareClaimEvents(t *testing.T) {
	enders := []string{}
	for _, s := range append(api.Specs(), api.SystemSpecs()...) {
		if !contains(s.Events, "session.ended") {
			continue
		}
		enders = append(enders, s.Name)
		for _, e := range []string{"claim.revoked", "claim.expired"} {
			if !contains(s.Events, e) {
				t.Errorf("%s: may end a session, but does not declare %s", s.Name, e)
			}
		}
	}
	sort.Strings(enders)
	want := "agent.update,auth.logout,connection.revoke,connection.update,grant.revoke,me.password_change,password.link_accept," +
		"person.update,session.end,session.revoke,token.revoke,workspace.archive"
	if strings.Join(enders, ",") != want {
		t.Errorf("operations that end sessions %v, want %s", enders, want)
	}
}

// TestWaitClosersDeclareUnblocked (slice 3 plan, section 2's system
// commands; A4's parking): every operation that may close a wait declares
// the ticket.unblocked a parked ticket's last close records, and no other
// declares it.
func TestWaitClosersDeclareUnblocked(t *testing.T) {
	n := 0
	for _, s := range append(api.Specs(), api.SystemSpecs()...) {
		closes := contains(s.Events, "wait.satisfied") || contains(s.Events, "wait.cancelled") || contains(s.Events, "wait.closed")
		if closes != contains(s.Events, "ticket.unblocked") {
			t.Errorf("%s: closes a wait %v, declares ticket.unblocked %v", s.Name, closes, !closes)
		}
		if closes {
			n++
		}
	}
	if n < 15 {
		t.Errorf("%d operations close a wait, want at least 15", n)
	}
}

// TestActorEventsDeclared (R115a, ruling 1): every operation
// that may make or change an agent declares the agent.* event it records,
// and a person the person.* one, and no other operation declares either:
// agents are made by agent.create, enrolment.approve and
// provision.member_add, people by person.create and setup.complete;
// agent.update changes an agent, person.update and me.update a person; and
// me.password_change and password.link_accept change a person's password.
func TestActorEventsDeclared(t *testing.T) {
	want := map[string][]string{
		"agent.create": {"agent.created"}, "enrolment.approve": {"agent.created"}, "provision.member_add": {"agent.created"},
		"person.create": {"person.created"}, "setup.complete": {"person.created"},
		"agent.update": {"agent.updated"}, "person.update": {"person.updated"}, "me.update": {"person.updated"},
		"me.password_change": {"person.password_changed"}, "password.link_accept": {"person.password_changed"},
	}
	seen := map[string]bool{}
	for _, s := range append(api.Specs(), api.SystemSpecs()...) {
		seen[s.Name] = true
		for _, e := range want[s.Name] {
			if !contains(s.Events, e) {
				t.Errorf("%s does not declare %s", s.Name, e)
			}
		}
		for _, e := range s.Events {
			if (strings.HasPrefix(e, "agent.") || strings.HasPrefix(e, "person.")) && !contains(want[s.Name], e) {
				t.Errorf("%s declares %s, which only the operations that make or change that kind record", s.Name, e)
			}
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("%s is not declared", name)
		}
	}
}
