// @vitest-environment jsdom
// A proposed workspace's card (BAT-4): what approving makes, "(you)" for the
// person it names alone, the workspace it could be taken for, and, for a
// used key or an admin who can approve it no more, Approve off, why, and the
// reason ready in Deny; on its page as in a batch.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, expect, it, vi } from 'vitest'
import type { ProposalView } from '../../api/types'
import { proposalApproveProblem } from '../../lib/approvals'
import { firstProposalDraft } from './Flow'
import { newProposalDraft, ProposalCard, proposalProblem, type ProposalDraft } from './ProposalCard'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.UTC(2026, 10, 6, 10, 30)
const proposed = (x: Partial<ProposalView> = {}) =>
  ({
    key: 'PA-P1',
    operation: 'workspace.create',
    params: {},
    body: { key: 'PB', name: 'Project B', admin: 'lead' },
    body_hash: 'ab'.repeat(32),
    what: 'Create the workspace PB, Project B',
    reason: 'The port needs its own board.',
    state: 'pending',
    may_approve: true,
    workspace_facts: { key_in_use: false },
    proposed: { at: NOW - 60_000, by: { kind: 'agent', handle: 'coord-1' }, seq: 1 },
    expires_at: NOW + 3_600_000,
    version: 1,
    ...x,
  }) as unknown as ProposalView

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount(p: ProposalView, onDraft: (d: ProposalDraft) => void = () => undefined) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ProposalCard mode="batch" p={p} draft={newProposalDraft()} onDraft={onDraft} now={NOW} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const by = <T extends HTMLElement>(id: string) => host.querySelector<T>(`[data-testid="${id}"]`)
  return { by, approve: () => by<HTMLButtonElement>('choose-approve')!, deny: () => act(() => by<HTMLButtonElement>('choose-deny')!.click()) }
}

const used = { workspace_facts: { key_in_use: true } } as Partial<ProposalView>
const gone = { approver_gone: true, may_approve: undefined } as Partial<ProposalView>

it('says what approving makes, and "(you)" to the person it names alone', () => {
  const mine = mount(proposed())
  expect(mine.by('proposal-workspace')!.textContent).toBe('KeyPBIts tickets will be PB-1, PB-2 …NameProject BAdminlead (you)coord-1 is not a member of it')
  expect(mine.approve().disabled).toBe(false)
  expect(mine.by('proposal-looks-like')).toBeNull()
  const theirs = mount(proposed({ may_approve: undefined }))
  expect(theirs.by('proposal-workspace')!.textContent).not.toContain('(you)')
  expect(theirs.approve().disabled).toBe(true)
  expect(theirs.by('proposal-cannot-approve')!.textContent).toBe('Only lead can approve it, because coord-1 named them as the workspace’s admin. You can deny it.')
})

it('in a batch too, says who joins it, as what, and what it can do there, the powers a person weighs first and in full ink', () => {
  const join = (scopes: string[], x: Partial<ProposalView> = {}) => mount(proposed({ body: { key: 'PB', name: 'Project B', admin: 'lead', join: { roles: ['implementer'], scopes } } as never, ...x }))
  const plain = join(['read', 'write', 'propose'])
  expect(plain.by('proposal-joins')!.textContent).toBe('Joinscoord-1, as implementerIt can read, write and propose there, and is not an admin')
  expect(plain.by('proposal-joins-powers')).toBeNull()
  expect(plain.by('proposal-workspace')!.textContent).not.toContain('is not a member of it')
  const more = join(['read', 'write', 'propose', 'decide', 'provision'])
  expect(more.by('proposal-joins')!.textContent).toBe(
    'Joinscoord-1, as implementerIt can add connections and agents where an admin allows it and answer the decisions its roles cover there.It can also read, write and propose there, and is not an admin',
  )
  expect(more.by('proposal-joins-powers')!.className).toBe('')
  // Approve is off once that has changed, on this card as on its page.
  const changed = join(['read'], { workspace_facts: { key_in_use: false, join_changed: true } as never })
  expect(changed.approve().disabled).toBe(true)
  expect(changed.by('proposal-join-changed')!.textContent).toContain('coord-1’s connection has changed.')
})

it('names the workspace it could be taken for, by key or by name', () => {
  const like = (looks_like: object) => mount(proposed({ workspace_facts: { key_in_use: false, looks_like } as ProposalView['workspace_facts'] })).by('proposal-looks-like')!.textContent
  expect(like({ key: 'P8', name: 'Project 8' })).toContain('Looks like P8, Project 8.')
  expect(like({ key: 'PC', name: 'project b', same_name: true })).toContain('PC has this name too: project b.')
})

it.each([
  ['a used key', used, 'proposal-key-used', 'Another workspace has the key PB, so this can’t be approved.', 'The key PB is already used. Propose it again with another key.'],
  ['an admin gone', gone, 'proposal-cannot-approve', 'lead, whom it names as admin, no longer runs this server or has left PA, so no one can approve it.', 'lead no longer runs this server or has left PA. Propose it again, naming someone in PA who runs it.'],
])('%s: Approve is off, the card says why, and Deny has its reason ready', (_, x, where, why, reason) => {
  const p = proposed(x)
  const draft = vi.fn()
  const card = mount(p, draft)
  expect(card.approve().disabled).toBe(true)
  expect(card.by(where)!.textContent).toContain(why)
  expect(card.by('proposal-workspace')!.textContent).not.toContain('Its tickets will be')
  card.deny()
  expect(draft).toHaveBeenCalledWith({ choice: 'deny', reason })
  // Its page opens at Deny with the same reason, and an approval begun before says why it stops.
  expect(firstProposalDraft(p)).toEqual({ choice: 'deny', reason })
  expect(proposalProblem(p, newProposalDraft('approve'), NOW)).toContain(why)
  if (x === gone) expect(proposalApproveProblem(p)).toContain(why)
})
