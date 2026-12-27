// @vitest-environment jsdom
// 2d.md, "How changes are counted": one edit to a rule several moves share
// is one change, its moves beneath it, in the editor's review and in the
// review of a proposal alike; on a phone both show four rows, then "N more
// changes", which shows the rest.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import type { Change, Config, ConfigValidateOut } from '../../api/types'
import { stateLabel } from '../../lib/workflow'
import { ReviewSheet } from './dialogs'
import { ProposalReview } from './ProposalReview'

const cfg = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', label: 'Backlog', category: 'backlog' },
      { name: 'ready', label: 'Ready', category: 'ready' },
      { name: 'in-progress', label: 'Doing', category: 'active' },
      { name: 'done', label: 'Done', category: 'done' },
      { name: 'wont-fix', label: 'Won’t fix', category: 'closed' },
    ],
    transitions: [{ from: ['backlog', 'in-progress', 'ready'], to: 'wont-fix' }],
  },
} as unknown as Config
const shared: Change = { path: 'moves.backlog->wont-fix.guards.human_only', before: '', after: 'true', moves: ['backlog->wont-fix', 'in-progress->wont-fix', 'ready->wont-fix'] }
const changes: Change[] = [
  { path: 'states.ready.label', before: 'To do', after: 'Ready' },
  shared,
  { path: 'moves.done->ready.guards.requires_reason', before: '', after: 'true' },
  { path: 'moves.in-progress->done', before: '', after: 'in-progress->done' },
  { path: 'moves.ready->done', before: '', after: 'ready->done', with: [{ name: 'guards.human_only', value: 'true' }] },
]
const check = { valid: true, problems: 0, config_version: 7, workspace: 'PA', violations: [], changes, changes_more: 2, effects: [], warnings: [{ code: 'coordinator_move_added', field: 'moves.ready->done', detail: 'the new people-only move from "Ready" to "Done" falls under the coordinator power other_moves, on in this config' }] } as unknown as ConfigValidateOut

vi.mock('../../api/client', async (orig) => ({ ...((await orig()) as object), call: async (f: () => Promise<unknown>) => f(), api: { POST: async () => check } }))
vi.mock('../approve/requests', () => ({
  getProposal: async () => ({ proposal: { key: 'PA-P1', operation: 'config.change', state: 'pending', what: 'Change the config of PA', reason: 'A person closes tickets.', proposed: { at: 1, by: { handle: 'coord-1', kind: 'agent' } }, body: { config: cfg, expected_version: 7 } } }),
}))
vi.mock('../approve/Flow', () => ({
  firstProposalDraft: () => ({ choice: 'approve', reason: '' }),
  ProposalOutcome: () => null,
  useProposalSend: () => ({ state: 'pending', cannotApprove: false, undo: { waiting: false, msLeft: 0 }, busy: false }),
}))
vi.mock('../approve/ApprovalWhy', () => ({ ApprovalWhy: () => null }))
vi.mock('../approve/ProposalCard', () => ({ newProposalDraft: { choice: '', reason: '' }, ProposalFacts: () => null }))
vi.mock('./Map', () => ({ WorkflowMap: () => null }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const matchMedia = window.matchMedia
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  window.matchMedia = matchMedia
  document.body.innerHTML = ''
})

const nothing = () => undefined
const reviews = {
  'the editor’s review': (phone: boolean) => (
    <ReviewSheet wsLabel="Project A" version={7} label={(k) => stateLabel(cfg, k)} changes={changes} changesMore={2} effects={[]} violations={[]} warnings={check.warnings ?? []} phone={phone} confirm busy={false} onSave={nothing} onClose={nothing} />
  ),
  'a proposal’s review': () => <ProposalReview ws="PA" wsLabel="Project A" pkey="PA-P1" base={{ cfg, version: 7 }} counts={{}} onActed={nothing} onCopy={nothing} />,
}

async function draw(which: keyof typeof reviews, phone: boolean) {
  window.matchMedia = ((q: string) => ({ matches: phone && q.includes('max-width: 699px'), media: q, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(<MemoryRouter>{reviews[which](phone)}</MemoryRouter>))
  cleanup.push(() => act(() => root.unmount()))
  const list = document.querySelector<HTMLUListElement>('[data-testid="wf-changes"]')!
  return {
    heading: [...document.querySelectorAll('h3')].find((h) => h.textContent?.startsWith('Changes'))?.textContent,
    rows: () => [...list.querySelectorAll(':scope > li')].map((li) => li.textContent),
    more: () => list.querySelector<HTMLButtonElement>('[data-testid="wf-changes-more"]'),
    warnings: () => document.querySelector('[data-testid="wf-warnings"]')?.textContent ?? '',
  }
}

describe.each(Object.keys(reviews) as (keyof typeof reviews)[])('%s', (which) => {
  it('lists an edit to a shared rule once, with its moves, and counts it once', async () => {
    const d = await draw(which, false)
    expect(d.heading).toBe('Changes · 7')
    expect(d.rows()).toHaveLength(6)
    expect(d.rows()[1]).toBe('~Changed: 3 moves that share a rule: adds “Human only”On Backlog → Won’t fix, Doing → Won’t fix and Ready → Won’t fix')
    expect(d.rows()[2]).toBe('~Changed: Done → Ready: adds “A reason, given with the move”')
    expect(d.rows()[5]).toBe('and 2 more changes')
    expect(d.more()).toBeNull()
    expect(d.warnings()).toBe('')
  })

  it('folds past four rows on a phone, and “3 more changes” shows the rest', async () => {
    const d = await draw(which, true)
    expect(d.heading).toBe('Changes · 7')
    expect(d.rows()).toHaveLength(5)
    expect(d.more()!.textContent).toBe('3 more changes, 1 of them a new move')
    // The warning of a move that is folded away is still said.
    expect(d.warnings()).not.toBe('')
    act(() => d.more()!.click())
    expect(d.rows()).toHaveLength(6)
    expect(d.rows()[4]).toContain('Allows Ready → Done')
  })
})
