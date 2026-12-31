package namescan

// The residue scan's allowlist (R115a, ruling 14 as revised; R112d; R117a): the
// exact places where stored data holds user text, which may say anything
// (PS-03; the name rule). Every name a person or an agent chooses is user
// text wherever it is copied: handles and display names; workspace keys and
// the ticket, decision and proposal keys built from them; host labels; role
// and ticket labels; a workflow config's type, state, field, column and
// decision kind names; decision option keys; notes and reasons. A string at
// a listed place may hold a forbidden word, and so may a key at a place
// whose last segment is "*"; nothing else may. It is written in the stored
// names. Adding an entry needs the coordinator.
//
// A JSON place is a path below the column or the payload's root:
//   - segments are separated by dots; "[]" after a key means each element
//     of the array under it ("labels[]");
//   - "*" stands for any one key ("acting_roles.*"); as a place's last
//     segment it also makes that key user text (a workspace key keying
//     acting_roles, a field name keying a ticket's fields);
//   - a final "**" stands for the node and everything below it
//     ("config.**"), and "**" alone for every string in the value;
//   - "@name" allows any string whose nearest key, at any depth, is name
//     (array indexes do not count): R3's "strings under handle … at any
//     depth";
//   - a place starting with "!" is carved out of the others: no string
//     there is allowed (the wait kinds inside a config, C7, P21).

// Party is the special rule for a wait's target and parties: in a string
// "prefix:rest" the rest is a handle, a label or a key, which may say
// anything, and the prefix may not; a string with no colon is allowed whole.
const Party = "party"

// BucketWho is the special rule for a security event's bucket: of its
// "|"-separated fields (minute|who|address|code|rule), only the second, the
// who a caller typed, is user text.
const BucketWho = "bucket-who"

// RowRules are one table's places.
type RowRules struct {
	// Whole columns: user text, whatever they hold.
	Whole []string
	// JSON columns: the places inside each, or Party or BucketWho.
	JSON map[string][]string
}

// configText is a workspace config's user text: every string but the wait
// kinds, which are names (C7), and the field and column names that key its
// maps.
var configText = []string{"config.**", "config.fields.*", "config.columns.*", "!config.workflow.transitions[].guards.no_open_waits[]"}

// fieldsText is a ticket's fields under prefix: every string, the field
// names that key them, and a table field's column names.
func fieldsText(prefix string) []string {
	return []string{prefix + "**", prefix + "*", prefix + "*[].*"}
}

// signalsText is a ticket's signals under prefix: its paths, tests and
// error signature (find-step plan, section 3). The fingerprint and the
// commits are hex.
func signalsText(prefix string) []string {
	return []string{prefix + "paths[]", prefix + "tests[]", prefix + "error.signature"}
}

// answerText is the user text of an answer as decision.answered,
// decision.defaulted and decision.recorded's answer carry it: its pictures'
// captions and alt text among it (slice 4 plan, ruling 22).
func answerText(prefix string) []string {
	var out []string
	for _, p := range []string{"key", "text", "comment", "reasoning", "evidence.**", "addressee", "delegate_to", "option", "source", "batch",
		"client", "client_hint", "ratified_by", "unblocked[]", "superseded", "entries[].ticket", "images.**", "leanings[].by", "leanings[].option", "leanings[].line", "leanings[].other"} {
		out = append(out, prefix+p)
	}
	return out
}

// requestText is the user text of a decision request as decision.raised
// and decision.recorded carry it: an option's look and pictures sit in
// options, and the tickets it is about and its looks beside them (slice 2c
// plan, ruling 33; slice 4 plan, section 2), with the template it was
// raised from.
var requestText = []string{"key", "question", "context", "kind", "addressee", "addressees[]", "options.**", "recommendation.**", "evidence.**", "default.option",
	"blocks[]", "supersedes", "unrelated_to[]", "reclassifies", "source", "changed[].sent", "changed[].stored", "about[]", "looks.**", "template"}

// waitText is the user text of a wait's events (slice 2c plan, section 2):
// its ticket, its target and the name people call it by, either of which
// may be a handle, a role label, a state's name or a key, whom it is owed
// by and to, why, and an external wait's condition.
var waitText = []string{"ticket", "target", "name", "owed_by", "owed_to", "reason", "condition", "condition.**"}

// itemText is the user text of an item's events (slice 2c plan, section
// 2): its ticket, text, owner, what done means, a step's detail, evidence,
// a drop's reason and the decision it comes from, and in item.updated what
// was set and what it was.
var itemText = func() []string {
	fields := []string{"text", "owner", "done_when", "detail", "evidence.**", "source_decision", "drop_reason"}
	out := append([]string{"ticket", "reason"}, fields...)
	for _, f := range fields {
		out = append(out, "set."+f, "was."+f)
	}
	return out
}()

// bodyText is a proposal body's user text, as the proposal.body column and
// as proposal.created's $.body: an allow entry's rule and pattern, and a
// template version's type, fields and sections among it (slice 4 plan,
// section 2).
func bodyText(prefix string) []string {
	var out []string
	for _, p := range append(append([]string(nil), configText...), "reason", "display_name", "host_label", "handle", "agent", "responsible", "roles[]", "labels[]", "workspaces[]",
		"rule", "pattern", "target", "fields.**", "sections.**", "join.roles[]", "state_map.*", "state_map.**", "text", "moves[].key", "moves[].to", "moves[].reason") {
		if p[0] == '!' {
			out = append(out, "!"+prefix+p[1:])
		} else {
			out = append(out, prefix+p)
		}
	}
	return out
}

// Rows is the allowlist by table.
var Rows = map[string]RowRules{
	"actor":          {Whole: []string{"handle", "display_name"}},
	"connection":     {Whole: []string{"host_label", "revoke_reason"}},
	"credential":     {Whole: []string{"label"}},
	"session":        {Whole: []string{"client", "client_version", "model", "harness", "harness_version", "reported_host_label", "launched_by"}, JSON: map[string][]string{"acting_roles": {"**"}}},
	"security_event": {JSON: map[string][]string{"bucket": {BucketWho}}},
	"workspace":      {Whole: []string{"key", "name"}, JSON: map[string][]string{"config": {"**", "fields.*", "columns.*", "!workflow.transitions[].guards.no_open_waits[]"}}},
	"membership":     {JSON: map[string][]string{"role_labels": {"**"}}},
	"ticket":         {Whole: []string{"title", "type", "state", "priority"}, JSON: map[string][]string{"fields": fieldsText(""), "signals": signalsText("")}},
	"ticket_label":   {Whole: []string{"label"}},
	"summary":        {Whole: []string{"goal", "status", "next_step", "notes"}, JSON: map[string][]string{"status_evidence": {"**"}}},
	"entry":          {Whole: []string{"body", "reason", "evidence_key", "addressee", "imported_from"}, JSON: map[string][]string{"fields": {"**"}, "evidence": {"**"}, "resolution": {"**"}}},
	"decision": {Whole: []string{"question", "context", "kind", "addressee", "delegated_to", "default_option", "search_text", "source", "ratified_by", "taken_by"},
		JSON: map[string][]string{"options": {"**"}, "recommendation": {"**"}, "evidence": {"**"}, "looks": {"**"}, "unrelated_to": {"[]"}, "addressees": {"[]"}}},
	"decision_answer": {Whole: []string{"text", "comment", "reasoning", "option_key", "addressee", "delegate_to", "host_label", "client", "client_hint", "batch", "acting_role", "source"},
		JSON: map[string][]string{"evidence": {"**"}, "images": {"**"}}},
	"shared_with": {Whole: []string{"party"}},
	"leaning":     {Whole: []string{"option_key", "line", "other"}},
	"wait":        {Whole: []string{"reason", "cancel_reason", "condition"}, JSON: map[string][]string{"target": {Party}, "owed_by": {Party}, "owed_to": {Party}}},
	// Slice 2c's tables (slice 2c plan, section 2): an item's words and its
	// owner, a link's address, and an event's audience, whose party may be
	// a role's label.
	"item":           {Whole: []string{"text", "done_when", "detail", "drop_reason"}, JSON: map[string][]string{"evidence": {"**"}, "owner": {Party}}},
	"link":           {Whole: []string{"url"}},
	"event_audience": {JSON: map[string][]string{"party": {Party}}},
	// Slice 4's tables (slice 4 plan, section 2's Names): an attachment's
	// filename and metadata, its names and values; a lint rule's and an
	// allow entry's id, pattern and reason; a template's key, a version's
	// type, fields and sections; and a redaction's reason, its marker and
	// the keys its targets name.
	"attachment":       {Whole: []string{"filename"}, JSON: map[string][]string{"meta": {"**", "*"}}},
	"lint_rule":        {Whole: []string{"rule", "pattern", "reason"}},
	"lint_allow":       {Whole: []string{"rule", "pattern", "reason"}},
	"template":         {Whole: []string{"key", "retire_reason"}},
	"template_version": {Whole: []string{"key", "target"}, JSON: map[string][]string{"fields": {"**"}, "sections": {"**"}}},
	"redaction":        {Whole: []string{"reason", "marker"}, JSON: map[string][]string{"targets": {"[].id"}}},
	"enrolment_request": {Whole: []string{"host_label", "client_version", "deny_reason"}, JSON: map[string][]string{
		"requested": {"agent", "host_label", "responsible", "workspaces[].workspace", "workspaces[].role", "roles[]", "note"},
		"granted":   {"agent", "host_label", "responsible", "workspaces[].workspace", "workspaces[].role", "roles[]"}}},
	"proposal":           {Whole: []string{"reason", "decide_reason"}, JSON: map[string][]string{"params": {"handle", "ws", "key", "doc"}, "body": bodyText("")}},
	"workspace_grant":    {JSON: map[string][]string{"join_roles": {"**"}}},
	"provisioning_grant": {Whole: []string{"revoke_reason"}, JSON: map[string][]string{"roles": {"**"}}},
	"idempotency": {Whole: []string{"key"}, JSON: map[string][]string{"target": {"handle", "key", "ws", "doc"}, "response_body": {"doc", "proposal", "@handle", "@display_name", "@host_label", "@label", "@labels", "@title", "@name", "@ratified_by",
		"@responsible", "@agent", "@role", "@roles", "@acting_role", "@question", "@text", "@comment", "@body", "@goal", "@status", "@next_step", "@notes",
		"@key", "@workspace", "@workspaces", "@ticket", "@decision", "@unblocked", "@superseded", "@restored", "@taken_by",
		"@target", "@party", "@actors", "@owner", "@done_when", "@evidence", "@url", "@reason", "@parent", "@about", "@source_decision",
		"@marker", "@renewed", "@added_to", "@dismissed", "@of",
		"decision.kind", "successor.kind", "changed[].sent", "changed[].stored"}}},
	"event": {Whole: []string{"idempotency_key"}, JSON: map[string][]string{"actor": {"handle", "host_label", "role", "roles[]", "responsible", "launched_by", "client", "model", "harness", "harness_version"}}},
	// Slice 3's tables (slice 3 plan, section 3): a claim's role, its
	// progress note and work pointer, and why it ended; a saved view's
	// name and filter.
	"claim":      {Whole: []string{"acting_role", "progress_note", "work", "end_reason"}},
	"saved_view": {Whole: []string{"name", "filter"}},
	// The arcs table (arcs plan, section 3): the focus document's body,
	// with its release's name and the arcs' keys, and the
	// proposal it approved.
	"focus": {Whole: []string{"proposal"}, JSON: map[string][]string{"body": {"release.name", "now[].arc", "next[].arc", "paused[].arc", "paused[].except[]"}}},
	// Design documents' tables (migrations 11300 to 11303): a document's
	// repository path; a version's markdown, its sections' headings, its
	// note and the key of the proposal it approved; the names a section
	// cites; a comment's quote and words; and an update ask's note.
	"document":         {Whole: []string{"repo_path"}},
	"document_version": {Whole: []string{"text", "note", "proposal_id"}, JSON: map[string][]string{"sections": {"**"}}},
	"document_ref":     {Whole: []string{"name"}},
	"document_comment": {Whole: []string{"quote", "body"}},
	"document_ask":     {Whole: []string{"note"}},
	// The find step's derived tables (find-step plan, section 3): a
	// ticket's field-tagged terms, its signal rows' values (paths, tests
	// and labels among them), and why a pair was judged distinct or
	// dismissed.
	"ticket_profile": {Whole: []string{"terms"}},
	"ticket_signal":  {Whole: []string{"value"}},
	"similar_pair":   {Whole: []string{"because", "reason"}},
	// The folded copy of a ticket's texts (BAT-296).
	"search_text": {Whole: []string{"folded"}},
}

// ObjectIDText: an event's object_id is user text (a workspace key) for
// these object types.
var ObjectIDText = []string{"workspace", "config", "focus"}

// EveryPayload is user text in every event's payload: the proposal an
// approved command's events name, by its key.
var EveryPayload = []string{"proposal"}

// Payloads is the allowlist of event payloads, by event type.
var Payloads = map[string][]string{
	"config.changed":     append([]string{"state_map.*", "state_map.**", "remapped[].from", "remapped[].to"}, configText...),
	"workspace.created":  {"key", "name"},
	"workspace.updated":  {"key", "name"},
	"workspace.archived": {"key", "name"},
	"workspace.restored": {"key", "name"},
	"ticket.created": append(append([]string{"key", "title", "type", "priority", "state", "labels[]", "assignees[].handle", "summary.**", "parent", "template",
		"similar.named[]", "similar.because"}, fieldsText("fields.")...), signalsText("signals.")...),
	"ticket.updated": append(append(append(append([]string{"key", "set.title", "set.type", "set.labels[]", "set.priority", "set.assignees[].handle", "set.parent",
		"was.title", "was.type", "was.labels[]", "was.priority", "was.assignees[].handle", "was.parent"}, fieldsText("set.fields.")...), fieldsText("was.fields.")...),
		signalsText("set.signals.")...), signalsText("was.signals.")...),
	"ticket.transitioned":     append(append([]string{"key", "from", "to", "reason", "confirmed_wip.state"}, fieldsText("fields.")...), fieldsText("was.")...),
	"ticket.sent_back":        {"key"},
	"summary.updated":         {"key", "set.**"},
	"entry.appended":          {"ticket", "body", "fields.**", "evidence.**", "reason", "template"},
	"entry.state_set":         {"ticket", "reason", "resolution.**"},
	"decision.raised":         requestText,
	"decision.recorded":       append(append([]string(nil), requestText...), answerText("answer.")...),
	"decision.amended":        {"key", "question", "context", "kind", "addressee", "addressees[]", "options.**", "recommendation.**", "evidence.**", "default.option", "blocks[]", "unrelated_to[]", "about[]", "looks.**"},
	"decision.answered":       answerText(""),
	"decision.defaulted":      answerText(""),
	"decision.reclassified":   {"key", "from", "to", "reclassified_to"},
	"decision.reopened":       {"key", "blocks[]", "reason"},
	"decision.withdrawn":      {"key", "reason", "cancelled[]", "restored"},
	"decision.taken":          {"key", "taken_by"},
	"pickup.passed":           {"ticket", "agent", "person"},
	"pickup.told":             {"ticket", "agent", "person"},
	"pickup.taken":            {"ticket", "agent", "person"},
	"decision.shared":         {"key", "to[]", "level", "addressees[]"},
	"decision.leaned":         {"key", "option", "line", "other"},
	"approval.shared":         {"ticket", "state", "to[]", "owed_by[]"},
	"approval.leaned":         {"ticket", "line"},
	"decision.superseded":     {"key", "by"},
	"decision.overridden":     {"key"},
	"decision.escalated":      {"key"},
	"decision.moot":           {"key", "tickets[]"},
	"ratification.stood":      {"key"},
	"wait.added":              waitText,
	"wait.cancelled":          waitText,
	"wait.satisfied":          waitText,
	"wait.closed":             waitText,
	"wait.reopened":           waitText,
	"item.added":              itemText,
	"item.updated":            itemText,
	"handoff.written":         {"ticket", "stopped_at", "next[]", "work.**", "body"},
	"ticket.state_remapped":   {"key", "from", "from_label", "to", "to_label", "fields_missing[]"},
	"link.added":              {"ticket", "target", "url", "reason"},
	"link.removed":            {"ticket", "target", "url"},
	"enrolment.requested":     {"agent", "host_label", "client_version", "workspaces[].workspace", "workspaces[].role"},
	"enrolment.approved":      {"workspaces[].workspace", "workspaces[].role"},
	"enrolment.denied":        {"reason"},
	"connection.added":        {"host_label", "workspaces[]"},
	"connection.updated":      {"workspaces[]", "was.workspaces[]", "added[]", "roles.*[]"},
	"connection.enrolled":     {"host_label"},
	"connection.revoked":      {"reason", "workspaces_removed[]"},
	"grant.created":           {"roles[]", "agents[]", "workspaces[]"},
	"grant.revoked":           {"reason"},
	"grant.cascaded":          {"reason"},
	"workspace_grant.created": {"agent", "join_roles[]"},
	"workspace_grant.used":    {"workspace", "name"},
	"grant.used":              {"host_label", "roles_added[]", "workspace"},
	"member.added":            {"handle", "roles[]", "was.roles[]", "reason"},
	"member.updated":          {"handle", "roles[]", "was.roles[]", "roles_removed[]", "reason"},
	"member.removed":          {"handle", "roles[]", "was.roles[]", "reason"},
	"person.created":          {"handle", "display_name"},
	"agent.created":           {"handle", "display_name", "made_for"},
	"person.updated":          {"handle", "changes.display_name"},
	"agent.updated":           {"handle", "changes.display_name"},
	"person.password_changed": {"handle"},
	"setup.completed":         {"handle"},
	"proposal.created":        append([]string{"key", "reason", "params.handle", "params.ws", "params.key", "params.doc"}, bodyText("body.")...),
	"proposal.denied":         {"key", "reason"},
	"proposal.withdrawn":      {"key", "reason"},
	"proposal.approved":       {"key", "proposer", "result_stream", "object"},
	"proposal.collected":      {"key"},
	"session.started":         {"acting_roles.*", "client", "client_version", "model", "harness", "harness_version", "host_label_reported"},
	"credential.issued":       {"label", "workspaces[]"},
	// Slice 4's events (slice 4 plan, section 2's Names).
	"attachment.uploaded":  {"ticket", "filename", "meta.**", "meta.*"},
	"attachment.withdrawn": {"ticket", "filename"},
	"lint_rule.added":      {"rule", "reason"},
	"lint_rule.updated":    {"rule", "reason"},
	"lint_rule.removed":    {"rule", "reason"},
	"lint_allow.added":     {"rule", "reason"},
	"lint_allow.updated":   {"rule", "reason"},
	"lint_allow.removed":   {"rule", "reason"},
	"template.edited":      {"key", "target", "fields.**", "sections.**"},
	"template.activated":   {"key"},
	"template.retired":     {"key", "reason"},
	"redaction.applied":    {"reason", "marker", "targets[].id", "observers[]"},
	// Slice 3's events (slice 3 plan, section 2).
	"claim.taken":      {"ticket", "role"},
	"claim.renewed":    {"ticket", "progress.note", "progress.work"},
	"claim.released":   {"ticket"},
	"claim.expired":    {"ticket"},
	"claim.revoked":    {"ticket"},
	"claim.taken_over": {"ticket", "role", "reason"},
	"claim.broken":     {"ticket", "reason"},
	"review.submitted": {"ticket"},
	"view.saved":       {"name"},
	"view.deleted":     {"name"},
	// The arcs step's event (arcs plan, section 2; R204, R206): its
	// changes by arc key, which name the arcs and the release, or, for a
	// change of more than 20, the whole body, as the focus row's body.
	"focus.changed": {"changes[]", "body.release.name", "body.now[].arc", "body.next[].arc", "body.paused[].arc", "body.paused[].except[]"},
	// Design documents' events: the document's key, its title and the keys
	// it is about, its agent's handle, a version's note, a comment's quote,
	// words and the handles it mentions, the names a still-right mark
	// clears, and an update ask's note.
	"doc.created":            {"doc", "title", "about[]", "agent"},
	"doc.saved":              {"doc", "note"},
	"doc.commented":          {"doc", "quote", "body", "mentions[]"},
	"doc.comment_resolved":   {"doc"},
	"doc.comment_reopened":   {"doc"},
	"doc.agent_set":          {"doc", "agent"},
	"doc.marked_still_right": {"doc", "names[].name"},
	"doc.update_asked":       {"doc", "agent", "note"},
	// The find step's events (find-step plan, sections 2 and 5): the
	// ticket a report was added to, a dismissal's pair and reason, and a
	// merge's two tickets and reason, each named as its request names it.
	"ticket.report_added": {"to"},
	"similar.dismissed":   {"ticket", "other", "reason"},
	// The related open tickets a reply listed, by key (R447).
	"similar.related_shown": {"related_shown[]"},
	"ticket.merged":         {"key", "of", "reason"},
}
