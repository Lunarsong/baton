// Every field the API calls markdown, with what edits it in the UI (slice
// 2b follow-up plan, ruling R52). The contract marks each in
// api/openapi.json with format: markdown. A field a form binds is edited
// with the one editor, ui/MarkdownEditor, which carries the key below as
// its apiField (data-api-field on the textarea); a field no form offers
// says why.
//
// markdownFields.test.ts reads the schema and fails when a markdown field
// of a request body is missing here, when this lists one the schema no
// longer has, or when a key is bound by anything but <MarkdownEditor>.
// e2e/41-editor-fields.spec.ts checks the same in the browser, from what
// each form actually sends.
//
// A key is "<operation> <body path>": the operation's id, then the field's
// path in its request body, as "decision.raise fields.context". A field
// a second form also binds names it under also.

export type MarkdownField = { site: string; also?: string[]; variant: 'block' | 'inline' } | { none: string }

export const MARKDOWN_FIELDS: Record<string, MarkdownField> = {
  // The summary, edited in place on the ticket.
  'summary.update goal': { site: 'src/pages/ticket/SummaryEditor.tsx', variant: 'inline' },
  'summary.update status': { site: 'src/pages/ticket/SummaryEditor.tsx', variant: 'inline' },
  'summary.update next_step': { site: 'src/pages/ticket/SummaryEditor.tsx', variant: 'inline' },
  'summary.update notes': { site: 'src/pages/ticket/SummaryEditor.tsx', variant: 'block' },
  // The same fields when a move asks for them (the missing-fields dialog).
  'ticket.transition summary.goal': { site: 'src/components/FieldInputs.tsx', variant: 'inline' },
  'ticket.transition summary.status': { site: 'src/components/FieldInputs.tsx', variant: 'inline' },
  'ticket.transition summary.next_step': { site: 'src/components/FieldInputs.tsx', variant: 'inline' },
  'ticket.transition summary.notes': { site: 'src/components/FieldInputs.tsx', variant: 'block' },
  // Creating a ticket takes its goal and description (the notes) with the
  // title (ruling R94, audit F05); status and next step are written on the
  // ticket once work starts.
  'assignee.suggest summary.goal': { none: "New ticket sends its draft summary to preview where the create would file it; the form's Goal and Description are edited as ticket.create's fields, and nothing edits this copy." },
  'assignee.suggest summary.status': { none: "New ticket sends its draft summary to preview where the create would file it; the form's Goal and Description are edited as ticket.create's fields, and nothing edits this copy." },
  'assignee.suggest summary.next_step': { none: "New ticket sends its draft summary to preview where the create would file it; the form's Goal and Description are edited as ticket.create's fields, and nothing edits this copy." },
  'assignee.suggest summary.notes': { none: "New ticket sends its draft summary to preview where the create would file it; the form's Goal and Description are edited as ticket.create's fields, and nothing edits this copy." },
  'ticket.create summary.goal': { site: 'src/pages/NewTicket.tsx', variant: 'inline' },
  'ticket.create summary.status': { none: 'The new-ticket form asks for a goal and a description only: the status is written on the ticket once work starts.' },
  'ticket.create summary.next_step': { none: 'The new-ticket form asks for a goal and a description only: the next step is written on the ticket once work starts.' },
  'ticket.create summary.notes': { site: 'src/pages/NewTicket.tsx', variant: 'block' },
  // Entries: every type's body, replies and corrections included; a
  // question asked from anywhere in the Ask dialog (R249).
  'entry.append body': { site: 'src/pages/ticket/Composer.tsx', also: ['src/components/AskDialog.tsx'], variant: 'block' },
  // A decision's context, when it is raised and amended.
  'decision.raise fields.context': { site: 'src/pages/RaiseDecision.tsx', variant: 'block' },
  'decision.amend fields.context': { site: 'src/pages/decide/DecisionDialogs.tsx', variant: 'block' },
  // A plan step's detail (BAT-143): the step's edit on the arc page; a planner adds it from the CLI and the API.
  'item.add detail': { none: 'No form adds a step with its detail: the planner sends item.add from the CLI and the API.' },
  'item.update fields.detail': { site: 'src/pages/ticket/AddDialogs.tsx', variant: 'block' },
  'decision.record fields.context': { none: 'No form records a decision yet: decision.record is sent from the CLI and the API.' },
  'handoff.write body': { none: 'No form writes a hand-off in one command yet: handoff.write is sent from the CLI and the API.' },
  'handoff.write summary.goal': { none: 'No form writes a hand-off in one command yet: handoff.write is sent from the CLI and the API.' },
  'handoff.write summary.status': { none: 'No form writes a hand-off in one command yet: handoff.write is sent from the CLI and the API.' },
  'handoff.write summary.next_step': { none: 'No form writes a hand-off in one command yet: handoff.write is sent from the CLI and the API.' },
  'handoff.write summary.notes': { none: 'No form writes a hand-off in one command yet: handoff.write is sent from the CLI and the API.' },
  // The workspace's agent rules (R297, R299): the Config page's Agent rules
  // panel edits them as plain text with a character count, not with the
  // one editor.
  // The workspace's agent rules, on the Config page (R297).
  'config.change config.agent_rules': { site: 'src/pages/ConfigCards.tsx', variant: 'block' },
  'config.validate config.agent_rules': { none: 'No form validates the agent rules alone: Config’s Agents and claims card sends config.change.' },
  'config.change config.arc_workflow.states[].description': { none: "No form edits a state's description yet: the config page edits the whole config as JSON." },
  'config.change config.workflow.states[].description': { none: "No form edits a state's description yet: the config page edits the whole config as JSON." },
  'config.validate config.arc_workflow.states[].description': { none: "No form edits a state's description yet: the config page edits the whole config as JSON." },
  'config.validate config.workflow.states[].description': { none: "No form edits a state's description yet: the config page edits the whole config as JSON." },
}
