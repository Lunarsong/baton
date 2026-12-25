// @vitest-environment jsdom
// The find step's the Dashboard rows (find-step plan, section 9): an agent's
// merge or unmerge is a Check row with Undo…, which reads the ticket and
// then unmerges a merge (a reason, as any unmerge takes) or merges an
// unmerged ticket again into the row's target; and a ticket an agent filed
// as distinct from the person's is an FYI row that opens the ticket filed.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CheckRow, Config } from '../../api/types'
import { mergedWay, notDuplicateWords } from '../../lib/findRows'
import { groupWords } from '../../lib/needs'
import { ToastProvider } from '../../ui/Toast'
import { CheckRowView } from './rows'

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

// Basic's workflow (internal/workflow/basic.go): done is reached only from
// approved, and wont-fix, a closed state, from every open one.
const OPEN = ['backlog', 'ready', 'in-progress', 'in-review', 'awaiting-approval', 'approved']
const basic = {
  workflow: {
    initial: 'backlog',
    states: [
      { name: 'backlog', category: 'backlog' },
      { name: 'ready', category: 'ready', required_fields: ['summary.goal'] },
      { name: 'in-progress', category: 'active' },
      { name: 'in-review', category: 'review' },
      { name: 'awaiting-approval', category: 'review' },
      { name: 'approved', category: 'review' },
      { name: 'done', category: 'done' },
      { name: 'wont-fix', category: 'closed', required_fields: ['wont_fix_reason'] },
      { name: 'duplicate', category: 'closed' },
    ],
    transitions: [
      { from: ['backlog'], to: 'ready' },
      { from: ['ready'], to: 'in-progress' },
      { from: ['in-progress'], to: 'in-review' },
      { from: ['in-review'], to: 'in-progress' },
      { from: ['in-review'], to: 'awaiting-approval' },
      { from: ['awaiting-approval'], to: 'approved', human_only: true },
      { from: ['awaiting-approval'], to: 'in-review', human_only: true },
      { from: ['approved'], to: 'done' },
      { from: OPEN, to: 'wont-fix', human_only: true },
      { from: ['done', 'wont-fix'], to: 'ready', human_only: true, requires_reason: true },
      { from: ['duplicate'], to: 'ready', requires_reason: true },
    ],
  },
} as unknown as Config
// The config useConfig returns.
let cfgNow: Config = cfg

let ticket: Record<string, unknown> = { key: 'PA-12', state: 'duplicate', version: 4 }
let next: unknown[] | undefined
const WHY = 'It writes the last row the export dropped.'
// A find line's tickets, as needs.get with its group lists them.
let members: CheckRow[] = []
const section = vi.fn(async (..._a: unknown[]) => ({ checks: members }))
const get = vi.fn(async (path: string, ..._a: unknown[]): Promise<{ data: unknown }> => {
  if (path === '/v1/tickets/{key}') return { data: { ticket, next_transitions: next } }
  if (path === '/v1/decisions') return { data: { decisions: [] } }
  // The fixed ticket's link.added events: the fixed-by link's carries its reason.
  if (path === '/v1/workspaces/{ws}/events')
    return {
      data: {
        events: [
          { seq: 30, type: 'link.added', object: 'l_00', data: { ticket: 'PA-12', kind: 'relates-to', target: 'PA-3' } },
          { seq: 31, type: 'link.added', object: 'l_01', data: { ticket: 'PA-12', kind: 'fixed-by', target: 'PA-7', reason: WHY } },
        ],
        next_after: 31,
      },
    }
  throw new Error(`unexpected GET ${path}`)
})
const post = vi.fn(async (path: string, ..._a: unknown[]): Promise<{ data: unknown }> => {
  if (path.endsWith('/duplicate')) return { data: { ticket: { key: 'PA-12', version: 7 }, of: 'PA-7', event_seq: 50 } }
  return { data: { event_seq: 51 } }
})
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
    api: { GET: (p: string, ...a: unknown[]) => get(p, ...a), POST: (p: string, ...a: unknown[]) => post(p, ...a) },
  }
})
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useConfig: () => ({ data: { config: cfgNow } }), needsSection: (...a: unknown[]) => section(...a) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: ['admin'], name: 'Project A' }), isAdmin: () => true }
  return { ...real, useSession: () => session }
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
  get.mockClear()
  post.mockClear()
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  document.body.innerHTML = ''
})

const now = 1000 + 2 * 3600_000
const merged: CheckRow = { id: 'e1.40', at: 1000, source: 'merged', workspace: 'PA', ticket: 'PA-12', target: 'PA-7', actor: 'impl-1', code: 'merged', what: 'impl-1 merged PA-12 into PA-7', read: 'ticket.get' }
const unmerged: CheckRow = { ...merged, id: 'e1.41', code: 'unmerged', what: 'impl-1 unmerged PA-12 from PA-7' }
const fixed: CheckRow = { id: 'e1.43', at: 1000, source: 'fixed_by', workspace: 'PA', ticket: 'PA-12', target: 'PA-7', object: 'l_01', what: 'PA-7 is done and may have fixed PA-12', read: 'ticket.get' }
const distinct: CheckRow = { id: 'e1.42', at: 1000, source: 'not_duplicate', workspace: 'PA', ticket: 'PA-12', object: 'PA-15', actor: 'impl-2', what: 'Another endpoint: the export, not the import', read: 'ticket.get' }

function mount(r: CheckRow, onChanged?: (said?: string) => void) {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <ul>
            <CheckRowView r={r} now={now} onChanged={onChanged} />
          </ul>
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => act(() => root.unmount()))
  return host
}

const flush = () => act(async () => {})
const byId = (id: string) => document.querySelector<HTMLElement>(`[data-testid="${id}"]`)
function type(el: HTMLTextAreaElement | HTMLInputElement, v: string) {
  const set = Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')!.set!
  act(() => {
    set.call(el, v)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

describe('mergedWay', () => {
  it('reads a merge or an unmerge from the row’s code, never its words', () => {
    expect(mergedWay(merged)).toBe('merge')
    expect(mergedWay(unmerged)).toBe('unmerge')
    expect(mergedWay({ ...merged, code: 'unmerged' })).toBe('unmerge')
    expect(mergedWay({ ...unmerged, code: 'merged' })).toBe('merge')
    // A line of one agent's merges and unmerges carries no code: no way.
    expect(mergedWay({ ...merged, code: undefined })).toBeUndefined()
    expect(mergedWay(distinct)).toBeUndefined()
  })
})

describe('notDuplicateWords', () => {
  it('names the agent, the ticket filed and the person’s ticket', () => {
    expect(notDuplicateWords(distinct)).toBe('impl-2 filed it as distinct from your PA-12')
  })
})

describe('a merged Check row', () => {
  it('reads what the agent did, opens the duplicate, and offers Undo…', () => {
    const host = mount(merged)
    const row = host.querySelector('[data-source="merged"]')!
    expect(row.textContent).toContain('PA-12')
    expect(row.textContent).toContain('impl-1 merged PA-12 into PA-7')
    expect(row.querySelector('a')!.getAttribute('href')).toBe('/t/PA-12')
    expect(byId('needs-merged-undo')!.textContent).toBe('Undo…')
  })

  it('undoes a merge with an unmerge, its reason asked, at the version read', async () => {
    ticket = { key: 'PA-12', state: 'duplicate', version: 4 }
    mount(merged)
    act(() => byId('needs-merged-undo')!.click())
    await flush()
    expect(get).toHaveBeenCalledWith('/v1/tickets/{key}', { params: { path: { key: 'PA-12' } } })
    const dialog = byId('unmerge-dialog')!
    expect(dialog.textContent).toContain('Unmerge PA-12')
    expect(byId('unmerge-dialog-send')!.hasAttribute('disabled')).toBe(true)
    type(byId('unmerge-dialog-reason') as HTMLTextAreaElement, 'impl-1 was wrong: these differ.')
    act(() => byId('unmerge-dialog-send')!.click())
    await flush()
    expect(post).toHaveBeenCalledTimes(1)
    const [path, opts] = post.mock.calls[0]! as [string, { params: unknown; body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/transition')
    expect(opts.params).toEqual({ path: { key: 'PA-12' } })
    expect(opts.body).toMatchObject({ to: 'ready', reason: 'impl-1 was wrong: these differ.', expected_version: 4 })
    expect(document.body.textContent).toContain('PA-12 is unmerged from PA-7.')
  })

  it('undoes an unmerge by merging the ticket into the row’s target again', async () => {
    ticket = { key: 'PA-12', state: 'ready', version: 6 }
    mount(unmerged)
    act(() => byId('needs-merged-undo')!.click())
    await flush()
    expect(byId('merge')!.textContent).toContain('Mark PA-12 as a duplicate')
    expect((byId('merge-of') as HTMLSelectElement).value).toBe('PA-7')
    act(() => byId('merge-send')!.click())
    await flush()
    const [path, opts] = post.mock.calls[0]! as [string, { params: unknown; body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/duplicate')
    expect(opts.params).toEqual({ path: { key: 'PA-12' } })
    expect(opts.body).toMatchObject({ of: 'PA-7', expected_version: 6 })
  })

  it('says so, and opens nothing, when the ticket has moved since', async () => {
    ticket = { key: 'PA-12', state: 'ready', version: 5 }
    mount(merged)
    act(() => byId('needs-merged-undo')!.click())
    await flush()
    expect(byId('unmerge-dialog')).toBeNull()
    expect(byId('needs-merged-moved')!.textContent).toBe('PA-12 is not merged now: it is in Ready.')
    ticket = { key: 'PA-12', state: 'duplicate', version: 7 }
    document.body.innerHTML = ''
    mount(unmerged)
    act(() => byId('needs-merged-undo')!.click())
    await flush()
    expect(byId('merge')).toBeNull()
    expect(byId('needs-merged-moved')!.textContent).toBe('PA-12 is merged again already.')
    expect(post).not.toHaveBeenCalled()
  })
})

describe('a not_duplicate FYI row', () => {
  it('opens the ticket filed, names the person’s ticket, and quotes why', () => {
    const host = mount(distinct)
    const row = host.querySelector('[data-source="not_duplicate"]')!
    expect(row.querySelector('a')!.getAttribute('href')).toBe('/t/PA-15')
    expect(row.textContent).toContain('PA-15')
    expect(row.textContent).toContain('impl-2 filed it as distinct from your PA-12')
    expect(row.textContent).toContain('“Another endpoint: the export, not the import”')
  })
})

// Undo… reads the ticket first: one merged elsewhere since names where it
// is now, and opens nothing (3b's self-attack 2).
describe('Undo… on a ticket merged elsewhere since', () => {
  it('names the ticket it is merged into now, for a merge and an unmerge alike', async () => {
    ticket = { key: 'PA-12', state: 'duplicate', version: 9, duplicate_of: 'PA-9' }
    mount(merged)
    act(() => byId('needs-merged-undo')!.click())
    await flush()
    expect(byId('unmerge-dialog')).toBeNull()
    expect(byId('needs-merged-moved')!.textContent).toBe('PA-12 is merged into PA-9 now.')
    document.body.innerHTML = ''
    mount(unmerged)
    act(() => byId('needs-merged-undo')!.click())
    await flush()
    expect(byId('merge')).toBeNull()
    expect(byId('needs-merged-moved')!.textContent).toBe('PA-12 is merged into PA-9 now.')
    expect(post).not.toHaveBeenCalled()
  })
})

// A ticket a done fixer may have fixed (find-step plan, sections 6 and 9;
// 2b's words): Close… opens the usual move dialog with its reason set to
// "Fixed by PA-7"; Not fixed removes the link, the row's object.
describe('a fixed_by Check row', () => {
  it('reads that the fixer is done, opens the fixed ticket, and offers Close… and Not fixed', () => {
    const host = mount(fixed)
    const row = host.querySelector('[data-source="fixed_by"]')!
    expect(row.textContent).toContain('PA-12')
    expect(row.textContent).toContain('PA-7 is done and may have fixed PA-12')
    expect(row.querySelector('a')!.getAttribute('href')).toBe('/t/PA-12')
    expect(byId('needs-fixed-close')!.textContent).toBe('Close…')
    expect(byId('needs-fixed-not')!.textContent).toBe('Not fixed')
  })

  it('Not fixed removes the fixed-by link: the row’s ticket and object, at version 1, with no read; the toast alone says so', async () => {
    const changed = vi.fn()
    mount(fixed, changed)
    act(() => byId('needs-fixed-not')!.click())
    await flush()
    expect(get).not.toHaveBeenCalledWith('/v1/tickets/{key}', expect.anything())
    expect(post).toHaveBeenCalledTimes(1)
    const [path, opts] = post.mock.calls[0]! as [string, { params: unknown; body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/links/{id}/remove')
    expect(opts.params).toEqual({ path: { key: 'PA-12', id: 'l_01' } })
    expect(opts.body).toMatchObject({ expected_version: 1 })
    expect(typeof opts.body.idempotency_key).toBe('string')
    expect(document.body.textContent).toContain('PA-12 is not linked as fixed by PA-7 now.')
    expect(changed.mock.calls).toEqual([[]])
  })

  it('Not fixed says so in a note with Undo, which adds the fixed-by link back with its reason', async () => {
    mount(fixed)
    act(() => byId('needs-fixed-not')!.click())
    await flush()
    const undo = byId('toast-undo')!
    expect(undo.parentElement!.textContent).toContain('PA-12 is not linked as fixed by PA-7 now.')
    act(() => undo.click())
    await flush()
    const [, read] = get.mock.calls.find((c) => c[0] === '/v1/workspaces/{ws}/events')! as [string, { params: { path: unknown; query: Record<string, unknown> } }]
    expect(read.params.path).toEqual({ ws: 'PA' })
    expect(read.params.query).toMatchObject({ ticket: 'PA-12', types: ['link.added'], full: true, wait: 0 })
    expect(post).toHaveBeenCalledTimes(2)
    const [path, opts] = post.mock.calls[1]! as [string, { params: unknown; body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/links')
    expect(opts.params).toEqual({ path: { key: 'PA-12' } })
    expect(opts.body).toMatchObject({ kind: 'fixed-by', target: 'PA-7', reason: WHY })
    expect(typeof opts.body.idempotency_key).toBe('string')
    expect(document.body.textContent).toContain('PA-12 is linked as fixed by PA-7 again.')
  })

  it('Close… reads the ticket and opens the move dialog, its reason “Fixed by PA-7”, sent with the move', async () => {
    ticket = { key: 'PA-12', state: 'ready', version: 3, title: 'Export drops the last row' }
    next = [{ to: 'done' }]
    mount(fixed)
    act(() => byId('needs-fixed-close')!.click())
    await flush()
    expect(get).toHaveBeenCalledWith('/v1/tickets/{key}', { params: { path: { key: 'PA-12' } } })
    expect(document.querySelector('dialog')!.textContent).toContain('Move PA-12')
    const reason = byId('move-reason') as HTMLTextAreaElement
    expect(reason.value).toBe('Fixed by PA-7')
    // The move into done has the focus, and no line says none leads there.
    expect(document.activeElement?.getAttribute('data-item')).toBe('done')
    expect(byId('move-note')).toBeNull()
    type(reason, 'Fixed by PA-7: the export keeps every row.')
    act(() => document.querySelector<HTMLElement>('[data-item="done"]')!.click())
    await flush()
    expect(post).toHaveBeenCalledTimes(1)
    const [path, opts] = post.mock.calls[0]! as [string, { params: unknown; body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/transition')
    expect(opts.params).toEqual({ path: { key: 'PA-12' } })
    expect(opts.body).toMatchObject({ to: 'done', expected_version: 3, reason: 'Fixed by PA-7: the export keeps every row.' })
    next = undefined
  })

  it('Close… before the workflow is read says nothing of done, and focuses no move', async () => {
    cfgNow = undefined as unknown as Config
    ticket = { key: 'PA-12', state: 'ready', version: 3, title: 'Export drops the last row' }
    next = [{ to: 'done' }]
    mount(fixed)
    act(() => byId('needs-fixed-close')!.click())
    await flush()
    expect(document.querySelector('dialog')!.textContent).toContain('Move PA-12')
    expect(byId('move-note')).toBeNull()
    expect(document.activeElement?.closest('[data-item]')).toBeNull()
    cfgNow = cfg
    next = undefined
  })

  it('Close… in Basic, where no move from backlog leads to done, focuses no move and says so; the reason goes with the move picked', async () => {
    cfgNow = basic
    ticket = { key: 'PA-12', state: 'backlog', version: 3, title: 'Export drops the last row' }
    next = [{ to: 'ready' }, { to: 'wont-fix', human_only: true }]
    mount(fixed)
    act(() => byId('needs-fixed-close')!.click())
    await flush()
    expect(byId('move-note')!.textContent).toBe('No move from backlog leads to done here; pick one, or move it on first.')
    // Neither ready nor wont-fix, a closed state, has the focus: the reason does.
    expect(document.activeElement?.closest('[data-item]')).toBeNull()
    expect(document.activeElement).toBe(byId('move-reason'))
    act(() => document.querySelector<HTMLElement>('[data-item="ready"]')!.click())
    await flush()
    expect(post).toHaveBeenCalledTimes(1)
    const [path, opts] = post.mock.calls[0]! as [string, { body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/transition')
    expect(opts.body).toMatchObject({ to: 'ready', expected_version: 3, reason: 'Fixed by PA-7' })
    cfgNow = cfg
    next = undefined
  })
})

// The find step's lines (needs/group.go): one agent's merges and unmerges,
// and the tickets one done fixer may have fixed, in the server's words. A
// merged line has no code; Show lists its rows, each with its own action.
describe('a find step’s Check line', () => {
  it('reads one agent’s merges and unmerges in the line’s words, and Show lists each with its own Undo…', async () => {
    members = [merged, { ...unmerged, id: 'e1.44', ticket: 'PA-13', what: 'impl-1 unmerged PA-13 from PA-7' }]
    const line: CheckRow = { id: 'e1.44', at: 1000, source: 'merged', workspace: 'PA', actor: 'impl-1', group: 'g1.merged.a_1', count: 2, tickets: ['PA-12', 'PA-13'], what: 'impl-1 merged 1 ticket and unmerged 1' }
    expect(groupWords(line)?.title).toBe('impl-1 merged 1 ticket and unmerged 1')
    const host = mount(line)
    expect(host.querySelector('[data-testid="needs-check-row"]')!.textContent).toContain('impl-1 merged 1 ticket and unmerged 1')
    expect(byId('needs-merged-undo')).toBeNull()
    act(() => byId('needs-group-show')!.click())
    await flush()
    expect(section).toHaveBeenCalledWith(expect.objectContaining({ section: 'check', group: 'g1.merged.a_1' }))
    const rows = [...document.querySelectorAll('[data-testid="needs-group-ticket"]')]
    expect(rows.map((x) => x.getAttribute('data-key'))).toEqual(['PA-12', 'PA-13'])
    expect(rows[0].textContent).toContain('impl-1 merged PA-12 into PA-7')
    expect(rows[1].textContent).toContain('impl-1 unmerged PA-13 from PA-7')
    expect(rows.map((x) => !!x.querySelector('[data-testid="needs-merged-undo"]'))).toEqual([true, true])
  })

  it('reads the tickets a done fixer may have fixed, and Show lists each with Close… and Not fixed', async () => {
    members = ['PA-12', 'PA-13', 'PA-14'].map((k, i) => ({ ...fixed, id: `e1.4${5 + i}`, ticket: k, object: `l_0${i + 1}`, what: `PA-7 is done and may have fixed ${k}` }))
    const line: CheckRow = { id: 'e1.47', at: 1000, source: 'fixed_by', workspace: 'PA', target: 'PA-7', group: 'g1.fixed_by.t_7', count: 3, tickets: ['PA-12', 'PA-13', 'PA-14'], what: 'PA-7 is done and may have fixed 3 tickets' }
    expect(groupWords(line)?.title).toBe('PA-7 is done and may have fixed 3 tickets')
    const host = mount(line)
    expect(host.querySelector('[data-testid="needs-check-row"]')!.textContent).toContain('PA-7 is done and may have fixed 3 tickets')
    act(() => byId('needs-group-show')!.click())
    await flush()
    const rows = [...document.querySelectorAll('[data-testid="needs-group-ticket"]')]
    expect(rows.map((x) => x.getAttribute('data-key'))).toEqual(['PA-12', 'PA-13', 'PA-14'])
    expect(rows.map((x) => [!!x.querySelector('[data-testid="needs-fixed-close"]'), !!x.querySelector('[data-testid="needs-fixed-not"]')])).toEqual([
      [true, true],
      [true, true],
      [true, true],
    ])
    act(() => rows[1].querySelector<HTMLElement>('[data-testid="needs-fixed-not"]')!.click())
    await flush()
    const [, opts] = post.mock.calls[0]! as [string, { params: unknown; body: Record<string, unknown> }]
    expect(opts.params).toEqual({ path: { key: 'PA-13', id: 'l_02' } })
  })
})
