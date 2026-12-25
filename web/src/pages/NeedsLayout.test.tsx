// @vitest-environment jsdom
// The Dashboard's layout (R464, R469; d15c): Start here above the rows when the
// read sends a start, its row drawn once; by kind, today's sections in
// today's order, the empty kinds as one line in the quiet tail after them,
// then FYI; "Group by: kind · project" saved through me.update; by project,
// each project's rows under its name, "Not in a project" last.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CheckRow, NeedsGet, OwedRow } from '../api/types'
import { api } from '../api/client'
import { ToastProvider } from '../ui/Toast'
import { NeedsPage } from './Needs'

let read: NeedsGet
// A later read, as the feed brings one.
let push: (r: NeedsGet) => void = () => {}
let saved = 'kind'
const refresh = vi.fn(async () => {})
vi.mock('../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const { useEffect, useState } = await import('react')
  // The read arrives after the page's first effects, as a fetched one does.
  const useNeeds = () => {
    const [data, setData] = useState<NeedsGet>()
    push = setData
    useEffect(() => setData(read), [])
    return { data }
  }
  return { ...real, useNeeds, useNeedsSection: () => ({}), useConfig: () => ({}), useTicket: () => ({}), useMembers: () => ({}), useTeamMembers: () => ({}) }
})
vi.mock('../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useSession: () => ({ me: { person: { handle: 'lead', kind: 'human', version: 3, needs_group: saved }, memberships: [] }, membership: () => undefined, isAdmin: () => false, refresh }) }
})
// A decision's card that is one Send: it leaves the list, with Undo.
vi.mock('./needs/OpenDecision', async () => {
  const { useInPlace } = await import('./needs/inPlace')
  const OpenDecision = ({ id }: { id: string }) => {
    const ip = useInPlace()!
    return <button data-testid="hold" onClick={() => ip.leave(id, { id, words: 'Sending', undo: () => ip.back(id) })} />
  }
  return { OpenDecision }
})
vi.mock('../lib/listFeed', () => ({ ListFeed: class { run = () => new Promise(() => {}); stop = () => {} } }))
vi.mock('../lib/feed', async (orig) => ({ ...((await orig()) as object), watchNetwork: () => () => {}, stopOnPageHide: () => () => {} }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}
let cleanup: (() => void)[] = []
beforeEach(() => {
  saved = 'kind'
  vi.stubGlobal('fetch', () => new Promise(() => {}))
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

const owed = (o: Partial<OwedRow>) => ({ workspace: 'PA', what: 'Should it?', since: 0, for: 'lead', ...o }) as unknown as OwedRow
const D1 = owed({ section: 'decide', kind: 'decision', object: 'PA-D1', ticket: 'PA-6', arc: 'PA-1', urgency: 'high' })
const D2 = owed({ section: 'decide', kind: 'decision', object: 'PA-D2', ticket: 'PA-5', arc: 'PA-1' })
const q11 = owed({ section: 'answer', kind: 'question', object: 'e1', ticket: 'PA-11', arc: 'PA-8' })
const q12 = owed({ section: 'answer', kind: 'question', object: 'e2', ticket: 'PA-12' })
const fyi = { id: 'f1', source: 'reply', at: 0, workspace: 'PA', ticket: 'PA-6', arc: 'PA-1', ticket_type: 'task', state: 'in-progress', what: 'A reply.' } as CheckRow
function world(start = true): NeedsGet {
  return {
    counts: { total: 4, fyi: 1, asked: 0, check: 0 } as NeedsGet['counts'],
    arcs: [
      { key: 'PA-1', title: 'Gift cards', steps: 7, steps_done: 0 },
      { key: 'PA-8', title: 'Receipts', steps: 8, steps_done: 2 },
    ],
    start: start ? { why: 'urgency', holds: 'PA-6', waiting: 'impl-1', row: D1 } : undefined,
    sections: [
      { section: 'decide', count: 2, more: 0, rows: [D1, D2] },
      { section: 'ratify', count: 0, more: 0, rows: [] },
      { section: 'approve', count: 0, more: 0, rows: [] },
      { section: 'answer', count: 2, more: 0, rows: [q12, q11] },
      { section: 'unblock', count: 0, more: 0, rows: [] },
      { section: 'review', count: 0, more: 0, rows: [] },
      { section: 'check', count: 0, more: 0, checks: [] },
      { section: 'fyi', count: 1, more: 0, checks: [fyi] },
    ],
  }
}

async function draw(): Promise<HTMLElement> {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  await act(async () => root.render(<MemoryRouter><ToastProvider><NeedsPage /></ToastProvider></MemoryRouter>))
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}
const all = (el: HTMLElement, sel: string) => [...el.querySelectorAll<HTMLElement>(sel)]
const tid = (id: string) => `[data-testid="${id}"]`
/** me.update stored: the session's next read holds the grouping sent. */
const saves = (async (_path: string, o: { body: { needs_group: string } }) => {
  saved = o.body.needs_group
  return { data: {}, response: new Response('{}') }
}) as never

describe('a read that drops a row while its move dialog holds typed text', () => {
  it('keeps the row and the text until the dialog closes, then shows the read', async () => {
    const said = { id: 'e1.60', at: 0, source: 'behind', workspace: 'PA', ticket: 'PA-12', actor: 'impl-1', code: 'done_unmoved', state: 'in-progress', what: 'Said done.' } as CheckRow
    const w = world(false)
    read = { ...w, sections: w.sections!.map((x) => (x.section === 'check' ? { ...x, count: 1, checks: [said] } : x)) }
    vi.spyOn(api, 'GET').mockResolvedValue({ data: { ticket: { key: 'PA-12', state: 'in-progress', version: 5, title: 'Refunds' }, next_transitions: [{ to: 'ready' }] }, response: new Response('{}') } as never)
    vi.spyOn(api, 'POST').mockResolvedValue({ error: { type: 'about:blank', title: 'Refused', status: 422, code: 'required_fields_missing', detail: 'Refused.', violations: [{ code: 'required_fields_missing', field: 'reason' }] }, response: new Response('{}', { status: 422 }) } as never)
    const el = await draw()
    await act(async () => el.querySelector<HTMLElement>(tid('needs-said-done-move'))!.click())
    await act(async () => el.querySelector<HTMLElement>('dialog [data-item="ready"]')!.click())
    const box = el.querySelector<HTMLTextAreaElement>('#move-fields textarea, #move-fields input')!
    await act(async () => {
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(box), 'value')!.set!.call(box, 'It is ready.')
      box.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => push(world(false)))
    expect(box.isConnected).toBe(true)
    expect(box.value).toBe('It is ready.')
    const press = (words: string) => act(async () => [...el.querySelectorAll<HTMLElement>('dialog button')].find((b) => b.textContent === words)!.click())
    await press('Cancel')
    await press('Discard')
    expect(el.querySelector(tid('needs-said-done-move'))).toBeNull()
  })
})

describe('Dashboard, by kind', () => {
  it('draws Start here above the sections, says why, and draws its row once', async () => {
    read = world()
    const el = await draw()
    const card = el.querySelector(tid('needs-start'))!
    expect(card.querySelector(tid('needs-start-go'))?.textContent).toBe('Decide PA-D1')
    expect(card.querySelector(tid('needs-start-why'))?.textContent).toBe('high urgency · blocks PA-6 · impl-1 waits on it')
    expect(card.compareDocumentPosition(el.querySelector(`${tid('needs-section')}[data-section="decide"]`)!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    expect(all(el, `${tid('needs-row')}[data-object="PA-D1"]`)).toHaveLength(0)
    expect(el.querySelector(`${tid('needs-section')}[data-section="decide"]`)?.getAttribute('data-count')).toBe('1')
  })
  it('with nothing of the viewer’s, says so, and keeps the line of what waits on someone else (BAT-245)', async () => {
    const w = world(false)
    const empty = { ...w, counts: { total: 0, fyi: 0, asked: 0, check: 0 } as NeedsGet['counts'], sections: w.sections!.map((sec) => ({ ...sec, count: 0, rows: [], checks: [] })) }
    read = { ...empty, sections: empty.sections.map((sec) => (sec.section === 'approve' ? { ...sec, others: 1, others_of: ['sam'] } : sec)) } as NeedsGet
    const el = await draw()
    expect(el.querySelector(tid('needs-quiet'))?.textContent).toContain('1 waits on sam.')
    expect(el.querySelector(tid('needs-nothing'))).not.toBeNull()
    await act(async () => push(empty as NeedsGet))
    expect(el.querySelector(tid('needs-quiet'))).toBeNull()
    expect(el.querySelector(tid('needs-nothing'))).not.toBeNull()
  })
  it('has no Start here when nothing stands out', async () => {
    read = world(false)
    const el = await draw()
    expect(el.querySelector(tid('needs-start'))).toBeNull()
    expect(all(el, `${tid('needs-row')}[data-object="PA-D1"]`)).toHaveLength(1)
  })
  it("an approval as Start here says Open and its key, opens what it approves, and its section, holding only it, is not drawn", async () => {
    const plan = owed({ section: 'approve', kind: 'approval', owed_by: 'arcs_approvers', ticket: 'PA-8', arc: 'PA-8', state: 'plan-review', what: 'Receipts', overdue: true })
    const w = world(false)
    read = { ...w, start: { why: 'overdue', row: plan }, sections: w.sections!.map((x) => (x.section === 'approve' ? { ...x, count: 1, rows: [plan] } : x)) }
    const el = await draw()
    const go = el.querySelector(`${tid('needs-start')} ${tid('needs-start-go')}`)
    expect(go?.textContent).toBe('Open PA-8')
    expect(go?.getAttribute('href')).toBe('/t/PA-8')
    expect(el.querySelector(tid('needs-start-why'))?.textContent).toBe('overdue')
    expect(all(el, `[data-ticket="PA-8"]`).map((r) => r.getAttribute('data-testid'))).toEqual(['needs-start-row'])
    expect(el.querySelector(`${tid('needs-section')}[data-section="approve"]`)).toBeNull()
  })
  it.each(['kind', 'project'])('a held row, by %s, is in no count, and what holds only it is hidden, still mounted, until Undo', async (by) => {
    read = world()
    saved = by
    const el = await draw()
    const row = el.querySelector<HTMLElement>('li[data-object="PA-D2"]')!
    const holds = row.closest('section')!
    const count = () => [holds.dataset.count, holds.hidden, holds.querySelector('h2')!.getAttribute('aria-label')?.split(', ')[1]]
    expect(count()).toEqual(['1', false, '1'])
    await act(async () => row.querySelector<HTMLElement>(tid('needs-row-link'))!.click())
    await act(async () => row.querySelector<HTMLElement>(tid('hold'))!.click())
    expect(count()).toEqual(['0', true, '0'])
    expect(holds.contains(row)).toBe(true)
    expect(el.querySelector(`${tid('dash-tabs')} [role="tab"]`)!.textContent).toBe('Waiting on you3')
    await act(async () => el.querySelector<HTMLElement>(tid('needs-sent-undo'))!.click())
    expect(count()).toEqual(['1', false, '1'])
  })

  it('keeps the sections with rows in order, then the empty kinds as one line in the quiet tail, then FYI', async () => {
    read = world()
    const el = await draw()
    const order = all(el, `${tid('needs-section')}, ${tid('needs-tail')}`).map((x) => x.getAttribute('data-section') ?? 'tail')
    expect(order).toEqual(['decide', 'answer', 'tail', 'fyi'])
    expect(el.querySelector(tid('needs-empty-kinds'))?.textContent).toBe('Not waiting on you. Nothing to ratify, approve, unblock, review or check; news since you last looked:')
    expect(el.querySelector(tid('needs-row-project'))?.textContent).toBe('Gift cards')
  })
  it('keeps an open row where it is, open, while the read changes Start here; Start here changes once it closes (R175, R471)', async () => {
    read = world()
    const el = await draw()
    const decide = () => el.querySelector(`${tid('needs-section')}[data-section="decide"]`)
    const row = el.querySelector<HTMLElement>(`${tid('needs-row')}[data-object="PA-D2"]`)!
    await act(async () => row.querySelector<HTMLElement>(tid('needs-row-link'))!.click())
    expect(row.querySelector(tid('needs-open-item'))).not.toBeNull()
    // PA-D1 is answered: the next read starts with PA-D2.
    const next = world()
    next.start = { why: 'holds', holds: 'PA-5', row: D2 }
    next.sections = next.sections!.map((x) => (x.section === 'decide' ? { ...x, count: 1, rows: [D2] } : x))
    await act(async () => push(next))
    expect(row.isConnected).toBe(true)
    expect(row.querySelector(tid('needs-open-item'))).not.toBeNull()
    expect(decide()?.getAttribute('data-count')).toBe('1')
    expect(el.querySelector(`${tid('needs-start-row')}[data-object="PA-D2"]`)).toBeNull()
    await act(async () => row.querySelector<HTMLElement>(tid('needs-open-close'))!.click())
    expect(el.querySelector(tid('needs-start-row'))?.getAttribute('data-object')).toBe('PA-D2')
    expect(all(el, `${tid('needs-row')}[data-object="PA-D2"]`)).toHaveLength(0)
  })
})

describe('Group by', () => {
  it('saves project through me.update and groups the rows by project, Not in a project last', async () => {
    read = world()
    const patch = vi.spyOn(api, 'PATCH').mockImplementation(saves)
    const el = await draw()
    const project = all(el, `${tid('needs-group')} [role="radio"]`).find((b) => b.textContent?.includes('Project'))!
    await act(async () => project.click())
    expect(patch).toHaveBeenCalledWith('/v1/me', { body: { expected_version: 3, needs_group: 'project' } })
    expect(refresh).toHaveBeenCalled()
    const groups = all(el, tid('needs-project'))
    expect(groups.map((g) => g.querySelector('h2')?.textContent)).toEqual(['Gift cards', 'Receipts', 'Not in a project'])
    expect(groups.map((g) => g.getAttribute('data-count'))).toEqual(['1', '1', '1'])
    expect(groups[0].querySelector(tid('needs-row-kind'))?.textContent).toBe('Decide')
    expect(el.querySelector(tid('needs-start'))).not.toBeNull()
    expect(el.querySelector(tid('needs-empty-kinds'))?.textContent).toContain('news since you last looked:')
  })
  it('a refused save says so and reads the session again, so the saved grouping shows and the next save has its version', async () => {
    read = world()
    refresh.mockClear()
    vi.spyOn(api, 'PATCH').mockRejectedValue(new Error('version_conflict'))
    const el = await draw()
    const project = all(el, `${tid('needs-group')} [role="radio"]`).find((b) => b.textContent?.includes('Project'))!
    await act(async () => project.click())
    expect(document.body.textContent).toContain('The grouping could not be saved, so the saved one shows.')
    expect(refresh).toHaveBeenCalled()
    expect(el.querySelector(`${tid('needs-section')}[data-section="decide"]`)).not.toBeNull()
  })
  it('once a save is read back the tab follows the saved grouping, so one chosen on another device shows', async () => {
    read = world()
    vi.spyOn(api, 'PATCH').mockImplementation(saves)
    const el = await draw()
    const project = all(el, `${tid('needs-group')} [role="radio"]`).find((b) => b.textContent?.includes('Project'))!
    await act(async () => project.click())
    expect(all(el, tid('needs-project'))).toHaveLength(3)
    saved = 'kind'
    await act(async () => push(world()))
    expect(all(el, tid('needs-project'))).toHaveLength(0)
    expect(el.querySelector(`${tid('needs-section')}[data-section="decide"]`)).not.toBeNull()
  })
  it("reads the person's saved grouping", async () => {
    read = world()
    saved = 'project'
    const el = await draw()
    expect(all(el, tid('needs-project'))).toHaveLength(3)
    expect(el.querySelector(`${tid('needs-section')}[data-section="decide"]`)).toBeNull()
  })
})
