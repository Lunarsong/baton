// @vitest-environment jsdom
// Merge and unmerge on the ticket page (R425 option B): MergeDialog offers
// the Similar rows' tickets (or another by key, or a Check row's target),
// says what moves and sends ticket.mark_duplicate at the version read; its
// refusals read in words, duplicate_state_missing with Config for an admin.
// A duplicate's banner says which ticket it went into, who merged it and
// when, and what is there now, with Unmerge…: a move from duplicate to an
// open state with a reason. An unmerge out of order is refused, naming the
// ticket to unmerge first (R437).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type ProblemDoc } from '../../api/client'
import type { Config, FeedEvent } from '../../api/types'
import type { ShownRow } from '../../lib/similar'
import { ToastProvider } from '../../ui/Toast'
import { DuplicateBanner, MergeDialog, mergeable, mergedEvent, unmergeTo } from './Merge'

let refuse: ProblemDoc | undefined
const post = vi.fn(async (path: string, ..._a: unknown[]): Promise<{ data: unknown }> => {
  if (refuse) throw new ApiError(refuse)
  if (path.endsWith('/duplicate')) return { data: { ticket: { key: 'PA-5', version: 4 }, of: 'PA-4', event_seq: 50 } }
  return { data: { event_seq: 51 } }
})
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (p: string, ...a: unknown[]) => post(p, ...a) } }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
beforeEach(() => {
  post.mockClear()
  refuse = undefined
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  document.body.innerHTML = ''
})

const rows = [
  { key: 'PA-4', title: 'Checkout flow: wrong total', state: 'in-progress', kind: 'ticket', score: 88, band: 'strong' },
  { key: 'DOC-2', title: 'Checkout totals design', state: 'open', kind: 'design', score: 50, band: 'possible' },
  { key: 'PA-3', title: 'Gift card balance', state: 'ready', kind: 'ticket', score: 47, band: 'possible' },
] as unknown as ShownRow[]

const cfg = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', label: 'Ready', category: 'ready' },
      { name: 'done', category: 'done' },
      { name: 'duplicate', category: 'closed' },
    ],
    transitions: [
      { from: ['backlog'], to: 'ready' },
      { from: ['duplicate'], to: 'ready', requires_reason: true },
      { from: ['ready'], to: 'done' },
    ],
  },
} as unknown as Config

function mount(node: React.ReactNode) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>{node}</ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => act(() => root.unmount()))
  return host
}

const pause = (ms = 10) => act(() => new Promise((r) => setTimeout(r, ms)))
const q = <T extends Element = HTMLElement>(id: string) => document.querySelector<T>(`[data-testid="${id}"]`)!
function type(el: HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement, value: string) {
  const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : el instanceof HTMLSelectElement ? HTMLSelectElement.prototype : HTMLInputElement.prototype
  act(() => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }))
  })
}
const body = (i = 0) => (post.mock.calls[i]![1] as { body: Record<string, unknown> }).body

describe('MergeDialog', () => {
  it('offers the Similar rows’ tickets, never a design document, says what moves, and sends ticket.mark_duplicate at the version read', async () => {
    const done = vi.fn()
    mount(<MergeDialog ticket="PA-5" version={3} ws="PA" rows={rows} onDone={done} onClose={() => {}} />)
    const of = q<HTMLSelectElement>('merge-of')
    expect([...of.options].map((o) => o.value)).toEqual(['PA-4', 'PA-3', '_other'])
    expect(of.value).toBe('PA-4')
    expect(q('merge-what').textContent).toContain('PA-5’s waits, items, decisions and children move to PA-4')
    type(q<HTMLTextAreaElement>('merge-reason'), 'Same failing test.')
    act(() => q('merge-send').click())
    await pause()
    expect(post.mock.calls[0]![0]).toBe('/v1/tickets/{key}/duplicate')
    expect(body()).toMatchObject({ of: 'PA-4', expected_version: 3, reason: 'Same failing test.' })
    expect(done).toHaveBeenCalled()
    expect(document.body.textContent).toContain('PA-5 is merged into PA-4.')
  })

  it('takes another ticket by key, and a Check row’s target as the ticket it goes into', async () => {
    mount(<MergeDialog ticket="PA-5" version={3} ws="PA" rows={rows} onDone={() => {}} onClose={() => {}} />)
    type(q<HTMLSelectElement>('merge-of'), '_other')
    type(q<HTMLInputElement>('merge-other'), 'pa-5')
    act(() => q('merge-send').click())
    await pause()
    expect(post).not.toHaveBeenCalled()
    expect(q('merge').textContent).toContain('A ticket cannot be a duplicate of itself.')
    type(q<HTMLInputElement>('merge-other'), 'pa-9')
    act(() => q('merge-send').click())
    await pause()
    expect(body()).toMatchObject({ of: 'PA-9' })
    for (const c of cleanup) c()
    cleanup = []
    post.mockClear()
    mount(<MergeDialog ticket="PA-5" version={7} ws="PA" of="PA-12" onDone={() => {}} onClose={() => {}} />)
    expect(q<HTMLSelectElement>('merge-of').value).toBe('PA-12')
    act(() => q('merge-send').click())
    await pause()
    expect(body()).toMatchObject({ of: 'PA-12', expected_version: 7 })
  })

  // Every refusal ticket.mark_duplicate lists (and a stale version), one
  // sentence each, naming the tickets; never the API's own words.
  it.each([
    ['invalid_reference', 'PA-5 can’t go into PA-4: PA has no such ticket, or PA-4 sits under PA-5. Pick another open ticket.'],
    ['duplicate_of_closed', 'PA-4 is done or closed, so nothing is merged into it. Pick an open ticket, or reopen PA-4 first.'],
    ['merge_kind', 'PA-5 or PA-4 is a project or a design document, and those are never merged. Link the two with “relates to” instead.'],
    ['dependency_cycle', 'Merging PA-5 into PA-4 would close a loop of waits or links back to PA-4. Pick another ticket, or first remove the wait or link that closes it.'],
    ['too_many_waits', 'The merge would give PA-4 more open waits than a ticket may have. Close some of them first, or pick another ticket.'],
    ['too_many_items', 'The merge would give PA-4 more open items than a ticket may have. Close or drop some of them first, or pick another ticket.'],
    ['too_many_links', 'The merge would give PA-4 more links than a ticket may have. Remove some of them first, or pick another ticket.'],
    ['ticket_closed', 'PA-5 is done or closed already, and only an open ticket is merged.'],
    ['merge_not_allowed', 'Agents may not merge tickets in PA, so PA-5 stays as it is. A person merges it here.'],
    ['open_question_to_person', 'PA-5 has an open question for a person, which a merge would close, so an agent may not merge it. A person merges it here.'],
    ['claim_required', 'Merging PA-5 needs your claim on it. Claim it first, then merge it.'],
    ['not_holder', 'Another session holds the claim on PA-5, so it stays as it is. Merge it once the claim is released.'],
    ['claim_lost', 'Your claim on PA-5 was taken over, so it stays as it is. Read the ticket again before you merge it.'],
    ['claim_expired', 'Your claim on PA-5 ran out, so it stays as it is. Claim it again, then merge it.'],
    ['version_conflict', 'PA-5 changed since you loaded it. Reload the page, then merge it again.'],
  ])('reads %s in plain words, naming the tickets', async (code, words) => {
    refuse = { code, detail: 'of names PA-4, the API’s own words.', fix: 'The API’s own fix.', status: 422 } as ProblemDoc
    mount(<MergeDialog ticket="PA-5" version={3} ws="PA" rows={rows} onDone={() => {}} onClose={() => {}} />)
    act(() => q('merge-send').click())
    await pause()
    const alert = document.querySelector(`[data-code="${code}"]`)!
    expect(alert.textContent).toContain(words)
    expect(alert.textContent).not.toContain('the API’s own words')
    expect(alert.textContent).not.toContain('The API’s own fix.')
  })

  it('names the refused ticket nowhere as where things go, and keeps the refusal’s words on it when another is picked', async () => {
    refuse = { code: 'duplicate_of_closed', detail: 'API words.', status: 422 } as ProblemDoc
    mount(<MergeDialog ticket="PA-5" version={3} ws="PA" rows={rows} onDone={() => {}} onClose={() => {}} />)
    expect(q('merge-what').textContent).toContain('children move to PA-4')
    act(() => q('merge-send').click())
    await pause()
    expect(q('merge-what').textContent).not.toContain('PA-4')
    expect(q('merge-what').textContent).toContain('children move to the other ticket')
    type(q<HTMLSelectElement>('merge-of'), 'PA-3')
    expect(q('merge-what').textContent).toContain('children move to PA-3')
    expect(document.querySelector('[data-code="duplicate_of_closed"]')!.textContent).toContain('PA-4 is done or closed')
  })

  it('reads duplicate_state_missing in words, with Config for an admin and whom to ask for anyone else', async () => {
    refuse = { code: 'duplicate_state_missing', detail: "This workspace's workflow has no duplicate state.", fix: 'the prepared config.change adds both.', status: 422 } as ProblemDoc
    mount(<MergeDialog ticket="PA-5" version={3} ws="PA" rows={rows} admin onDone={() => {}} onClose={() => {}} />)
    act(() => q('merge-send').click())
    await pause()
    let alert = document.querySelector('[data-code="duplicate_state_missing"]')!
    expect(alert.textContent).toContain('PA’s workflow has no duplicate state, so PA-5 cannot be merged.'.replace('’', "'"))
    expect(alert.textContent).not.toContain('config.change')
    expect(alert.querySelector('a')?.getAttribute('href')).toBe('/w/PA/admin/config#workflow')
    for (const c of cleanup) c()
    cleanup = []
    mount(<MergeDialog ticket="PA-5" version={3} ws="PA" rows={rows} onDone={() => {}} onClose={() => {}} />)
    act(() => q('merge-send').click())
    await pause()
    alert = document.querySelector('[data-code="duplicate_state_missing"]')!
    expect(alert.textContent).toContain('Ask an admin of PA')
    expect(alert.querySelector('a')).toBeNull()
  })
})

const merged = { seq: 50, type: 'ticket.merged', object: 'PA-5', object_type: 'ticket', at: 1_000_000, actor: { handle: 'impl-1', kind: 'agent' }, data: { key: 'PA-5', of: 'PA-4' } } as unknown as FeedEvent

describe('DuplicateBanner', () => {
  it('says which ticket it went into, who merged it and when, and what is there now', () => {
    const host = mount(<DuplicateBanner ticket="PA-5" of="PA-4" version={4} events={[merged]} now={1_000_000 + 30_000} cfg={cfg} canWrite onDone={() => {}} />)
    const banner = host.querySelector('[data-testid="duplicate-banner"]')!
    expect(banner.textContent).toBe('PA-5 is a duplicate of PA-4: merged by impl-1 just now. Its waits, items and links are on PA-4 now.Unmerge…')
    expect(banner.querySelector('a')?.getAttribute('href')).toBe('/t/PA-4')
  })

  it('has no Unmerge… for a viewer, nor where the workflow has no move out of duplicate', () => {
    let host = mount(<DuplicateBanner ticket="PA-5" of="PA-4" version={4} events={[]} now={0} cfg={cfg} canWrite={false} onDone={() => {}} />)
    expect(host.querySelector('[data-testid="unmerge"]')).toBeNull()
    expect(host.textContent).toContain('PA-5 is a duplicate of PA-4. Its waits')
    const closedOnly = { workflow: { ...cfg.workflow, transitions: [{ from: ['duplicate'], to: 'done' }] } } as unknown as Config
    host = mount(<DuplicateBanner ticket="PA-5" of="PA-4" version={4} events={[]} now={0} cfg={closedOnly} canWrite onDone={() => {}} />)
    expect(host.querySelector('[data-testid="unmerge"]')).toBeNull()
  })

  it('Unmerge… asks why, then moves the duplicate to ready with the reason at the version read', async () => {
    const done = vi.fn()
    mount(<DuplicateBanner ticket="PA-5" of="PA-4" version={4} events={[merged]} now={1_000_000} cfg={cfg} canWrite onDone={done} />)
    act(() => q('unmerge').click())
    // The state by its label, as the workflow names it to people.
    expect(q('unmerge-dialog').textContent).toContain('PA-5 moves to Ready.')
    expect(q<HTMLButtonElement>('unmerge-dialog-send').disabled).toBe(true)
    type(q<HTMLTextAreaElement>('unmerge-dialog-reason'), 'Different gift card path.')
    act(() => q('unmerge-dialog-send').click())
    await pause()
    expect(post.mock.calls[0]![0]).toBe('/v1/tickets/{key}/transition')
    expect(body()).toMatchObject({ to: 'ready', reason: 'Different gift card path.', expected_version: 4 })
    expect(done).toHaveBeenCalled()
  })

  it('reads an unmerge out of order in words, naming the ticket to unmerge first (R437)', async () => {
    refuse = {
      code: 'merged_since',
      status: 409,
      detail: 'PA-5 went into PA-4, which has since been merged into PA-3: unmerges go in the reverse order of the merges, so PA-5 stays a duplicate.',
      fix: 'Unmerge PA-4 first (move it from duplicate to ready, with a reason), then unmerge PA-5.',
    } as ProblemDoc
    mount(<DuplicateBanner ticket="PA-5" of="PA-4" version={4} events={[merged]} now={1_000_000} cfg={cfg} canWrite onDone={() => {}} />)
    act(() => q('unmerge').click())
    type(q<HTMLTextAreaElement>('unmerge-dialog-reason'), 'Different path.')
    act(() => q('unmerge-dialog-send').click())
    await pause()
    const alert = document.querySelector('[data-code="merged_since"]')!
    expect(alert.textContent).toContain('which has since been merged into PA-3')
    expect(alert.textContent).toContain('Unmerge PA-4 first')
  })
})

describe('the merge’s helpers', () => {
  it('merges an open ticket, never a done or closed one, an arc or a design document (R414)', () => {
    expect(mergeable({ type: 'task', category: 'backlog' }, cfg)).toBe(true)
    expect(mergeable({ type: 'task', category: 'done' }, cfg)).toBe(false)
    expect(mergeable({ type: 'task', category: 'closed' }, cfg)).toBe(false)
    expect(mergeable({ type: 'design', category: 'backlog' }, cfg)).toBe(false)
    expect(mergeable({ type: 'arc', category: 'backlog' }, cfg)).toBe(false)
    expect(mergeable({ type: 'spec', category: 'backlog' }, { ...cfg, design_type: 'spec' } as Config)).toBe(false)
  })

  it('unmerges into ready, or the open state an edge out of duplicate names', () => {
    expect(unmergeTo(cfg)).toBe('ready')
    const triage = { workflow: { ...cfg.workflow, states: [...(cfg.workflow.states ?? []), { name: 'triage', category: 'backlog' }], transitions: [{ from: ['duplicate'], to: 'triage' }] } } as unknown as Config
    expect(unmergeTo(triage)).toBe('triage')
    expect(unmergeTo(undefined)).toBeUndefined()
  })

  it('finds the latest merge of the ticket in its history', () => {
    const again = { ...merged, seq: 60, at: 2_000_000, actor: { handle: 'lead', kind: 'human' } } as unknown as FeedEvent
    const other = { ...merged, seq: 70, object: 'PA-6' } as unknown as FeedEvent
    expect(mergedEvent([merged, again, other], 'PA-5')?.seq).toBe(60)
    expect(mergedEvent([other], 'PA-5')).toBeUndefined()
  })
})
