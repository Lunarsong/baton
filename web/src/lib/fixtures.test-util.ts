// Fixtures for the unit tests: a config shaped like the Basic seed (plan
// section 5), and cards and boards in Project A.
import type { Board, Card, Category, Config } from '../api/types'

const open = ['backlog', 'ready', 'in-progress', 'in-review', 'awaiting-approval', 'approved']

export const basic: Config = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', category: 'ready', required_fields: ['summary.goal'] },
      { name: 'in-progress', category: 'active' },
      { name: 'in-review', category: 'review', required_fields: ['head_revision', 'verification'] },
      { name: 'awaiting-approval', category: 'review', awaits_human: true },
      { name: 'approved', category: 'review' },
      { name: 'done', category: 'done', required_fields: ['merged_revision'] },
      { name: 'wont-fix', category: 'closed', required_fields: ['wont_fix_reason'] },
    ],
    transitions: [
      { from: ['backlog'], to: 'ready' },
      { from: ['ready'], to: 'in-progress', guards: { requires_claim: true, no_open_waits: ['decision', 'ticket', 'approval'] } },
      { from: ['in-progress'], to: 'in-review', guards: { requires_summary_edit: true } },
      { from: ['in-review'], to: 'in-progress' },
      { from: ['in-review'], to: 'awaiting-approval', guards: { review_by_other: true } },
      { from: ['awaiting-approval'], to: 'approved', label: 'approve', guards: { human_only: true } },
      { from: ['awaiting-approval'], to: 'in-review', label: 'reject', guards: { human_only: true } },
      { from: ['approved'], to: 'done' },
      { from: open, to: 'wont-fix', guards: { human_only: true } },
      { from: ['done', 'wont-fix'], to: 'ready', label: 'reopen', guards: { human_only: true, requires_reason: true } },
    ],
  },
  fields: {
    head_revision: { type: 'revision' },
    merged_revision: { type: 'revision' },
    verification: { type: 'table', columns: ['check', 'result', 'evidence'] },
    wont_fix_reason: { type: 'text', max: 200, writable_by: 'human' },
    environment: { type: 'enum', values: ['staging', 'production'] },
    pull_request: { type: 'url' },
  },
  types: ['task', 'bug'],
  priorities: ['urgent', 'high', 'normal', 'low'],
  labels: ['checkout', 'docs'],
  human_only_fields: ['priority'],
  columns: { 'in-progress': { wip: 6 } },
}

export function card(key: string, over: Partial<Card> = {}): Card {
  return {
    key,
    title: `Ticket ${key}`,
    type: 'task',
    priority: 'normal',
    version: 1,
    changed: { at: 0, seq: 1, by: { handle: 'lead', kind: 'human', credential: 'web_session' } },
    ...over,
  }
}

/** A board whose columns hold the given cards, by state. */
export function board(cols: Record<string, Card[]>, asOf = 10, configVersion = 1): Board {
  return {
    workspace: 'PA',
    config_version: configVersion,
    as_of_seq: asOf,
    columns: (basic.workflow.states ?? []).map((s) => ({
      state: s.name,
      category: s.category as Category,
      count: (cols[s.name] ?? []).length,
      wip: s.name === 'in-progress' ? 6 : undefined,
      cards: cols[s.name] ?? [],
    })),
  }
}
