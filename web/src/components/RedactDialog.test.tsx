// @vitest-environment jsdom
// Redact… (slice 4 plan, sections 4 and 6; D6): the plan's places by count,
// never the text; the button waits for a reason and the typed word; a text
// changed after the plan was read is refused, nothing redacted, and the plan
// can be read again.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { occurrenceName, placeLines, RedactDialog } from './RedactDialog'

const plan = {
  as_of_seq: 30,
  counts: { rows: 1, events: 3, copies: 0, files: 0, pictures: 0, responses: 1 },
  places: [
    { kind: 'row', object: 'entry', id: 'e_1', ticket: 'PA-9', field: 'body' },
    { kind: 'event', object: 'entry', id: 'e_1', ticket: 'PA-9', seq: 12 },
  ],
  occurrences: [] as { object: string; id: string; ticket?: string; field: string; span: number[]; seq?: number; needs?: { object: string; id: string; field: string }[]; edit_first?: { object: string; id: string; field: string }[] }[],
  occurrences_count: 0,
  observers: [],
  earlier: [] as { target: number; seq: number; type: string; at: number; place: string; excerpt: string }[],
  earlier_count: 0,
}
const calls: string[] = []
const bodies: unknown[] = []
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => {
      const r = await send()
      return r.data
    }),
    api: {
      POST: vi.fn(async (path: string, init?: { body?: unknown }) => {
        calls.push(path)
        bodies.push(init?.body)
        if (path.endsWith('/plan')) return { data: plan }
        throw new (real.ApiError as typeof ApiError)({ type: 'x', title: 'Conflict', status: 409, code: 'version_conflict', detail: 'It changed.', fix: 'Read it again.', retryable: false })
      }),
    },
  }
})
vi.mock('../session', () => ({ useMe: () => ({ person: { handle: 'lead' } }) }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function type(el: HTMLInputElement, v: string) {
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, v)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}

describe('placeLines', () => {
  it('counts each kind of place in words, never the text', () => {
    const lines = placeLines(plan.places as never, plan.counts)
    expect(lines.map((l) => `${l.n} ${l.what}`)).toEqual(['1 place it is kept', '3 events', '1 stored reply to a retried request, emptied'])
  })
})

describe('held places in words (R167-G3)', () => {
  it('names a removed rule’s pattern and a retired template’s reason, not the API’s names', () => {
    const lines = placeLines(
      [
        { kind: 'row', object: 'lint_rule', id: 'lr_1', field: 'pattern' },
        { kind: 'row', object: 'template', id: 'tp_1', field: 'retire_reason' },
        { kind: 'row', object: 'lint_allow', id: 'la_1', field: 'reason' },
      ] as never,
      { rows: 3, events: 0, copies: 0, files: 0, pictures: 0, responses: 0 },
    )
    expect(lines[0].where).toBe('the removed lint rule’s pattern; the retired template’s reason; the removed allow entry’s reason')
    expect(occurrenceName({ object: 'lint_rule', field: 'pattern' })).toBe('the removed lint rule’s pattern')
    expect(occurrenceName({ object: 'template', field: 'retire_reason', seq: 4 })).toBe('an event of the retired template’s reason')
    // An active rule's event names its object; its hold says what to edit first.
    expect(occurrenceName({ object: 'lint_rule', field: 'reason', seq: 7, edit_first: [{}] })).toBe('an event of its lint rule, reason')
    expect(occurrenceName({ object: 'entry', field: 'body' })).toBe('entry body')
  })
})

describe('RedactDialog', () => {
  it('waits for a reason and the word, and says when the text changed after the plan', async () => {
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'entry', id: 'e_1', field: 'body' }]} subject="PA-9’s note" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const go = () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!
    expect(document.querySelector('[data-testid="redact-places"]')!.textContent).toContain('3events')
    expect(go().disabled).toBe(true)
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'build host name')
    expect(go().disabled).toBe(true)
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    expect(go().disabled).toBe(false)
    await act(async () => go().click())
    expect(document.querySelector('[data-testid="redact-conflict"]')!.textContent).toContain('Nothing was redacted')
    expect([...document.querySelectorAll('button')].some((b) => b.textContent === 'Read the plan again')).toBe(true)
    expect(calls).toEqual(['/v1/workspaces/{ws}/redactions/plan', '/v1/workspaces/{ws}/redactions'])
  })
})

describe('RedactDialog, earlier values', () => {
  it('lists what a field held before, and sends the ticked events and an event occurrence in events, a row occurrence as a target', async () => {
    plan.earlier = [{ target: 0, seq: 4, type: 'ticket.created', at: 1_790_000_000_000, place: 'title', excerpt: 'Deploy notes for the old host' }]
    plan.earlier_count = 1
    plan.occurrences = [
      { object: 'ticket', id: 't_2', ticket: 'PA-2', field: 'was.title', span: [0, 20], seq: 9 },
      { object: 'entry', id: 'e_3', ticket: 'PA-2', field: 'body', span: [4, 24] },
    ]
    plan.occurrences_count = 2
    calls.length = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const rows = document.querySelector('[data-testid="redact-earlier"]')!
    expect(rows.textContent).toContain('ticket.created')
    expect(rows.textContent).toContain('its title: “Deploy notes for the old host”')
    for (const box of document.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:not([data-testid="redact-only-earlier"])')) await act(async () => box.click())
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    const go = document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!
    expect(go.textContent).toBe('Redact 4 places')
    await act(async () => go.click())
    const sent = bodies[bodies.length - 1] as { targets: { id: string }[]; events?: number[] }
    expect(sent.targets.map((t) => t.id)).toEqual(['PA-1', 'e_3'])
    expect([...(sent.events ?? [])].sort()).toEqual([4, 9])
  })
})

describe('RedactDialog, an event whose row still holds the words', () => {
  it('sends the row’s fields its needs name with the ticked event, once each (R162)', async () => {
    plan.earlier = []
    plan.earlier_count = 0
    plan.occurrences = [
      { object: 'ticket', id: 't_2', ticket: 'PA-2', field: 'title', span: [7, 27] },
      { object: 'ticket', id: 't_2', ticket: 'PA-2', field: 'title', span: [7, 27], seq: 9, needs: [{ object: 'ticket', id: 't_2', field: 'title' }] },
      { object: 'proposal', id: 'pr_1', ticket: 'PA-P1', field: 'reason', span: [0, 20], seq: 11, needs: [{ object: 'proposal', id: 'pr_1', field: 'reason' }] },
    ]
    plan.occurrences_count = 3
    calls.length = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const boxes = [...document.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:not([data-testid="redact-only-earlier"])')]
    expect(boxes[2].parentElement!.textContent).toContain('with its proposal’s reason, which still holds the words')
    for (const box of boxes) await act(async () => box.click())
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    const sent = bodies[bodies.length - 1] as { targets: { object: string; id: string; field: string }[]; events?: number[] }
    expect(sent.targets).toEqual([
      { object: 'ticket', id: 'PA-1', field: 'title' },
      { object: 'ticket', id: 't_2', field: 'title' },
      { object: 'proposal', id: 'pr_1', field: 'reason' },
    ])
    expect(sent.events).toEqual([9, 11])
  })

  it('keeps an event of an object no redaction changes off while the object holds the words, naming it to edit first (R165)', async () => {
    plan.earlier = []
    plan.earlier_count = 0
    plan.occurrences = [
      { object: 'lint_rule', id: 'lr_1', field: 'reason', span: [6, 35], seq: 7, edit_first: [{ object: 'lint_rule', id: 'lr_1', field: 'reason' }] },
      { object: 'member', id: 'a_2', field: 'roles[1]', span: [0, 29], seq: 8 },
    ]
    plan.occurrences_count = 2
    calls.length = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const boxes = [...document.querySelectorAll<HTMLInputElement>('input[type="checkbox"]:not([data-testid="redact-only-earlier"])')]
    expect(boxes[0].disabled).toBe(true)
    expect(boxes[0].parentElement!.textContent).toContain('lint rule lr_1’s reason still holds the words, which no redaction changes: edit or remove it first')
    expect(boxes[1].disabled).toBe(false)
    for (const box of boxes) await act(async () => box.click())
    expect(boxes[0].checked).toBe(false)
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    await act(async () => document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!.click())
    const sent = bodies[bodies.length - 1] as { targets: { object: string; id: string; field: string }[]; events?: number[] }
    expect(sent.targets).toEqual([{ object: 'ticket', id: 'PA-1', field: 'title' }])
    expect(sent.events).toEqual([8])
  })
})

describe('RedactDialog, only the earlier values', () => {
  it('leaves the text now as it is: its target goes with earlier_only, and only the ticked event counts', async () => {
    plan.earlier = [{ target: 0, seq: 4, type: 'ticket.created', at: 1_790_000_000_000, place: 'title', excerpt: 'Deploy notes for the old host' }]
    plan.earlier_count = 1
    plan.occurrences = []
    plan.occurrences_count = 0
    bodies.length = 0
    const host = document.createElement('div')
    document.body.append(host)
    const root = createRoot(host)
    await act(async () => root.render(<RedactDialog ws="PA" targets={[{ object: 'ticket', id: 'PA-1', field: 'title' }]} subject="PA-1’s title" onClose={() => {}} />))
    cleanup.push(() => {
      act(() => root.unmount())
      host.remove()
    })
    const only = document.querySelector<HTMLInputElement>('[data-testid="redact-only-earlier"]')!
    await act(async () => only.click())
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-reason"]')!, 'an old host')
    type(document.querySelector<HTMLInputElement>('[data-testid="redact-confirm"]')!, 'redact')
    const go = document.querySelector<HTMLButtonElement>('[data-testid="redact-apply"]')!
    // Nothing ticked yet: nothing would change.
    expect(go.disabled).toBe(true)
    await act(async () => document.querySelector<HTMLInputElement>('[data-testid="redact-earlier"] input[type="checkbox"]')!.click())
    expect(go.disabled).toBe(false)
    expect(go.textContent).toBe('Redact 1 place')
    await act(async () => go.click())
    const sent = bodies[bodies.length - 1] as { targets: { id: string; earlier_only?: boolean }[]; events?: number[] }
    expect(sent.targets).toEqual([{ object: 'ticket', id: 'PA-1', field: 'title', earlier_only: true }])
    expect(sent.events).toEqual([4])
  })
})
