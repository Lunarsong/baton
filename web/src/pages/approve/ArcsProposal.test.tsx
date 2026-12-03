// @vitest-environment jsdom
// An arcs.move proposal on its card (BAT-231): each project's move with a
// tick, all ticked; unticking one puts it in the draft's skip, which
// Approve sends; every box stays enabled, and a draft with none ticked
// cannot be approved, the Send bar saying why. Once approved, the rows and
// the outcome say which moves were made, left out or refused.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { ProposalView } from '../../api/types'
import { newProposalDraft, ProposalCard, proposalProblem, type ProposalDraft } from './ProposalCard'
import { arcsApproveLine, arcsOutcomeLine, arcsWithReply } from './ArcsProposal'
import { ProposalOutcome } from './Flow'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.UTC(2026, 10, 20, 10, 30)

const p: ProposalView = {
  key: 'PA-P4',
  operation: 'arcs.move',
  what: 'Move 2 projects: PA-4 to To shape, PA-5 to To shape',
  params: { ws: 'PA' },
  body: { moves: [{ key: 'PA-4', to: 'to-shape', expected_version: 1 }, { key: 'PA-5', to: 'to-shape', expected_version: 1 }] },
  arcs: [
    { key: 'PA-4', title: 'Checkout redesign', from: 'Idea', to: 'To shape' },
    { key: 'PA-5', title: 'Seats for four', from: 'Idea', to: 'To shape' },
  ],
  body_hash: 'ab'.repeat(32),
  reason: 'Both are ready to shape.',
  state: 'pending',
  proposed: { at: NOW - 60_000, by: { kind: 'agent', id: 'a_01JA6Z3E4M7Q8R2S5T6V7W8X9Y', handle: 'coord-1' }, seq: 40 },
  expires_at: NOW + 3 * 86_400_000,
  version: 1,
} as ProposalView

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(draft: ProposalDraft) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const drafts: ProposalDraft[] = []
  act(() =>
    root.render(
      <MemoryRouter>
        <ProposalCard p={p} draft={draft} onDraft={(d) => drafts.push(d)} now={NOW} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { host, drafts }
}

describe('a projects move proposal card', () => {
  it('lists each move with a tick, all ticked, and unticking one skips it', () => {
    const { host, drafts } = mount(newProposalDraft('approve'))
    const rows = host.querySelectorAll('[data-testid="arcs-move"]')
    expect([...rows].map((r) => r.textContent)).toEqual(['PA-4 Checkout redesign Idea → To shape', 'PA-5 Seats for four Idea → To shape'])
    const ticks = host.querySelectorAll<HTMLInputElement>('[data-testid="arcs-move-tick"]')
    expect([...ticks].map((t) => t.checked)).toEqual([true, true])
    expect(host.querySelector('[data-testid="proposal-fields"]')).toBeNull()
    act(() => ticks[1].click())
    expect(drafts.at(-1)).toMatchObject({ choice: 'approve', skip: ['PA-5'] })
  })

  it('keeps the last ticked move enabled, and a draft with none ticked is not approvable, in words', () => {
    const { host, drafts } = mount({ ...newProposalDraft('approve'), skip: ['PA-5'] })
    const ticks = host.querySelectorAll<HTMLInputElement>('[data-testid="arcs-move-tick"]')
    expect([...ticks].map((t) => [t.checked, t.disabled])).toEqual([[true, false], [false, false]])
    act(() => ticks[0].click())
    expect(drafts.at(-1)).toMatchObject({ skip: ['PA-5', 'PA-4'] })
    expect(host.querySelector('[data-testid="arcs-proposal"] h2, [data-testid="arcs-proposal"] h3')?.textContent).toBe('The moves · 1 of 2 ticked')
    expect(proposalProblem(p, { ...newProposalDraft('approve'), skip: ['PA-4', 'PA-5'] }, NOW)).toBe('Tick at least one move, or deny it.')
    expect(proposalProblem(p, { ...newProposalDraft('approve'), skip: ['PA-5'] }, NOW)).toBe('')
  })

  it('names on the Approve bar only the moves still ticked, and the proposal as proposed while none is unticked', () => {
    expect(arcsApproveLine(p, ['PA-5'])).toBe('Move 1 of 2 projects: PA-4 to To shape')
    expect(arcsApproveLine(p, [])).toBeUndefined()
    expect(arcsApproveLine(p, ['PA-4', 'PA-5'])).toBe('Move 0 of 2 projects')
    expect(arcsApproveLine({ ...p, operation: 'ticket.transition' }, ['PA-5'])).toBeUndefined()
  })

  it('once approved, says which moves were made, left out and refused, on the rows and in the outcome', () => {
    const arcs: ProposalView['arcs'] = [
      { key: 'PA-4', title: 'Checkout redesign', from: 'Idea', to: 'To shape', outcome: 'made' },
      { key: 'PA-5', title: 'Seats for four', from: 'Idea', to: 'To shape', outcome: 'skipped' },
      { key: 'PA-6', title: 'Gift cards', from: 'Idea', to: 'To shape', outcome: 'refused', code: 'version_conflict', detail: 'PA-6 has changed since version 1.' },
    ]
    const done = { ...p, state: 'approved', arcs } as ProposalView
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    act(() => root.render(<MemoryRouter><ProposalCard p={done} draft={newProposalDraft('approve')} onDraft={() => {}} now={NOW} result={<ProposalOutcome p={done} now={NOW} />} /></MemoryRouter>))
    cleanup.push(() => { act(() => root.unmount()); host.remove() })
    const rows = [...host.querySelectorAll('[data-testid="arcs-move"]')].map((r) => r.textContent)
    expect(rows).toEqual([
      'PA-4 Checkout redesign Idea → To shape: moved',
      'PA-5 Seats for four Left in Idea: unticked, so not moved to To shape',
      'PA-6 Gift cards Not moved to To shape: PA-6 has changed since version 1.',
    ])
    expect(host.querySelector('[data-testid="proposal-approved"]')?.textContent).toContain(
      'Approved: 1 of 3 projects moved to To shape; PA-5 left in Idea (unticked); PA-6 not moved: PA-6 has changed since version 1.',
    )
  })

  it("reads a batch approval's reply as the moves' outcomes", () => {
    const reply = { moved: [{ key: 'PA-4', state: 'to-shape', version: 2 }], refused: [{ key: 'PA-5', code: 'version_conflict', detail: 'PA-5 has changed since version 1.' }], event_seq: 9 }
    const arcs = arcsWithReply(p.arcs!, reply)
    expect(arcs.map((a) => a.outcome)).toEqual(['made', 'refused'])
    expect(arcsOutcomeLine(arcs)).toBe('1 of 2 projects moved to To shape; PA-5 not moved: PA-5 has changed since version 1.')
    expect(arcsOutcomeLine(p.arcs)).toBeUndefined()
  })
})
