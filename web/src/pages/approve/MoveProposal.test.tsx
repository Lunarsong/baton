// @vitest-environment jsdom
// A move's proposal on its card (BAT-42, R244, R246): the move in words,
// the ticket by its key and title, the move's fields in words; and, after
// an approval refused for a confirm, the confirm the move dialog offers,
// ticked into the draft that Approve sends.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { ProposalView } from '../../api/types'
import type { MoveConfirm } from '../../lib/approvals'
import { newProposalDraft, ProposalCard, type ProposalDraft } from './ProposalCard'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.UTC(2026, 10, 5, 10, 30)

const p: ProposalView = {
  key: 'PA-P9',
  operation: 'ticket.transition',
  what: "Move PA-19 from backlog to Won't fix",
  title: 'Login fails on Safari',
  params: { key: 'PA-19' },
  body: { to: 'wont-fix', expected_version: 3, fields: { wont_fix_reason: 'Duplicate of PA-12' } },
  body_hash: 'ab'.repeat(32),
  reason: 'Same crash as PA-12, fixed there.',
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

function mount(asks?: MoveConfirm[]) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const drafts: ProposalDraft[] = []
  act(() =>
    root.render(
      <MemoryRouter>
        <ProposalCard p={p} draft={newProposalDraft()} onDraft={(d) => drafts.push(d)} now={NOW} asks={asks} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { host, drafts }
}

describe('a move proposal card', () => {
  it('says the move, the ticket by key and title, and its fields in words', () => {
    const { host } = mount()
    expect(host.querySelector('[data-testid="proposal-what"]')?.textContent).toBe("Move PA-19 from backlog to Won't fix")
    expect(host.querySelector('[data-testid="proposal-reason"]')?.textContent).toContain('Same crash as PA-12')
    const move = host.querySelector('[data-testid="move-proposal"]')!
    expect(host.querySelector('[data-testid="move-ticket"]')?.textContent).toBe('PA-19 Login fails on Safari')
    expect(host.querySelector('[data-testid="move-ticket"] a')?.getAttribute('href')).toBe('/t/PA-19')
    expect(move.textContent).toContain('Won’t fix reason')
    expect(move.textContent).toContain('Duplicate of PA-12')
    expect(host.querySelector('[data-testid="proposal-fields"]')).toBeNull()
    expect(host.querySelector('[data-testid="proposal-confirm"]')).toBeNull()
  })

  it('offers the confirm a refused approval asks for, and ticking it approves with it', () => {
    const { host, drafts } = mount(['confirm_wip'])
    const box = host.querySelector<HTMLInputElement>('[data-testid="proposal-confirm"]')!
    expect(box.closest('label')?.textContent).toBe('Move anyway, past the WIP limit (recorded as yours)')
    act(() => box.click())
    expect(drafts.at(-1)).toMatchObject({ choice: 'approve', confirms: ['confirm_wip'] })
  })
})
