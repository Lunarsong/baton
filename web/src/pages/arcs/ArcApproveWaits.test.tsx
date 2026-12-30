// @vitest-environment jsdom
// Approve on a project's plan waits until the plan, its tickets and its place
// are read, since its dialog says what approving does in words fixed as it
// opens; the page says why meanwhile, and offers a failed read again (BAT-275).
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { clearCache, invalidate } from '../../api/useApi'
import { ToastProvider } from '../../ui/Toast'
import { ArcCall } from './ArcActions'
import { arcKeys } from './data'

type Read = { come: (v: unknown) => void; fail: (e: unknown) => void }
const reads = vi.hoisted(() => ({ of: new Map<string, { come: (v: unknown) => void; fail: (e: unknown) => void }[]>(), sent: [] as { path: string; body?: { place?: string } }[], refusal: undefined as unknown }))
vi.mock('../../api/client', async (orig) => {
  const GET = (path: string, o?: { params?: { query?: { parent?: string } } }) =>
    new Promise((come, fail) => {
      const k = o?.params?.query?.parent ? 'tickets under' : path
      reads.of.set(k, [...(reads.of.get(k) ?? []), { come, fail }])
    })
  return { ...((await orig()) as object), call: (f: () => unknown) => f(), api: { GET, POST: (path: string, o: { body?: { place?: string } }) => (reads.sent.push({ path, body: o.body }), reads.refusal ? Promise.reject(reads.refusal) : new Promise(() => {})) } }
})
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ access: 'admin', arcs: 'edit', roles: [] }), isAdmin: () => true }
  return { ...((await orig()) as object), useSession: () => session }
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

const wf = {
  initial: 'idea',
  states: [
    { name: 'idea', category: 'backlog', label: 'Idea' },
    { name: 'shaping', category: 'active', label: 'Shaping' },
    { name: 'plan-review', category: 'review', label: 'Plan review', approvers: 'arcs' },
    { name: 'building', category: 'active', label: 'Building' },
  ],
  transitions: [
    { from: ['plan-review'], to: 'building' },
    { from: ['plan-review'], to: 'shaping', guards: { requires_reason: true } },
  ],
}
const ITEMS = '/v1/tickets/{key}/items'
const FOCUS = '/v1/workspaces/{ws}/focus'
const last = (k: string): Read => {
  const l = reads.of.get(k)
  if (!l) throw new Error(`no read of ${k}; there were ${[...reads.of.keys()].join(', ')}`)
  return l[l.length - 1]!
}
const step = { id: 'i1', ticket: 'PA-1', kind: 'step', text: 'The expiry date shows', state: 'open', version: 1, position: 1 }

let host: HTMLElement
let root: Root
const FOCUSED = { version: 0, now: [], next: [], paused: [], now_max: 3 }
const show = (canWrite: boolean) => {
  const p = { t: { key: 'PA-1', type: 'arc', state: 'plan-review', category: 'review', version: 3 }, ws: 'PA', wf, canWrite, onMove: () => {} } as unknown as Parameters<typeof ArcCall>[0]
  return act(async () => root.render(<MemoryRouter><ToastProvider><ArcCall {...p} /></ToastProvider></MemoryRouter>))
}
beforeEach(() => {
  reads.of.clear()
  reads.sent = []
  reads.refusal = undefined
  clearCache()
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
})
const approve = () => host.querySelector<HTMLButtonElement>('[data-testid="arc-approve"]')!
const press = (el: HTMLElement) => act(async () => el.click())
const dialog = () => document.querySelector('[data-testid="arc-move-dialog"]')
const come = (k: string, v: unknown) => act(async () => last(k).come(v))

it('Approve waits for the plan, its tickets and its place, and says so; then its dialog says what is made', async () => {
  await show(true)
  expect(host.querySelector('h2')!.textContent).toBe('Waiting for your approval')
  expect(host.textContent).not.toContain('No ticket exists yet')
  expect(host.querySelector('[data-testid="arc-make-tick"]')).toBeNull()
  for (const [k, v] of [[ITEMS, { items: [step] }], [FOCUS, FOCUSED], ['tickets under', { tickets: [] }]] as const) {
    await press(approve())
    expect(dialog(), `before ${k} is read`).toBeNull()
    expect(document.getElementById(approve().getAttribute('aria-describedby')!)!.textContent).toBe('Reading the plan. You can approve it once it is here.')
    await come(k, v)
  }
  expect(host.querySelector('h2')!.textContent).toBe('Waiting for your approval: 1 step, no ticket yet')
  expect(approve().getAttribute('aria-describedby')).toBeNull()
  await press(approve())
  expect(dialog()!.textContent).toContain('A ticket is made from step 1, titled from the step, under PA-1.')
})

it('sends the place its dialog says, whatever becomes of Now while it is open', async () => {
  await show(true)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await come(FOCUS, { ...FOCUSED, version: 4, now: [{ arc: 'PA-7' }] })
  await press(host.querySelector<HTMLElement>('[data-testid="arc-make-tick"]')!)
  await press(approve())
  expect(dialog()!.textContent).toContain('It goes into Now')
  await act(async () => invalidate(arcKeys.focus('PA')))
  await come(FOCUS, { ...FOCUSED, version: 5, now: [{ arc: 'PA-7' }, { arc: 'PA-8' }, { arc: 'PA-9' }] })
  expect(dialog()!.textContent).toContain('It goes into Now')
  await press(dialog()!.querySelector<HTMLElement>('[data-testid="arc-move-confirm"]')!)
  expect(reads.sent.at(-1)).toMatchObject({ path: '/v1/tickets/{key}/transition', body: { place: 'now:2' } })
})

it('sends nothing once somebody has placed the project while it is open, and says so', async () => {
  await show(true)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await come(FOCUS, { ...FOCUSED, version: 4, now: [{ arc: 'PA-7' }] })
  await press(approve())
  const confirm = () => dialog()!.querySelector<HTMLElement>('[data-testid="arc-move-confirm"]')!
  await act(async () => invalidate(arcKeys.focus('PA')))
  await come(FOCUS, { ...FOCUSED, version: 5, now: [{ arc: 'PA-7' }, { arc: 'PA-1' }] })
  expect(dialog()!.textContent).toContain('PA-1’s place changed while this was open. Cancel, then approve again to see where it goes now.')
  await press(confirm())
  expect(reads.sent).toEqual([])
  await press([...dialog()!.querySelectorAll('button')].find((b) => b.textContent === 'Cancel')!)
  await press(approve())
  expect(dialog()!.textContent).not.toContain('place changed')
  expect(dialog()!.textContent).toContain('It stays in Now')
  await press(confirm())
  expect(reads.sent.at(-1)!.body?.place).toBeUndefined()
})

it('says that its place changed beside an answer that did not come too, and Approve plan names it as why it waits', async () => {
  await show(true)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await come(FOCUS, { ...FOCUSED, version: 4, now: [{ arc: 'PA-7' }] })
  await press(host.querySelector<HTMLElement>('[data-testid="arc-make-tick"]')!)
  await press(approve())
  reads.refusal = new Error('The answer was lost')
  const confirm = dialog()!.querySelector<HTMLElement>('[data-testid="arc-move-confirm"]')!
  confirm.focus()
  await press(confirm)
  expect([confirm.getAttribute('aria-disabled'), confirm.getAttribute('aria-describedby')]).toEqual([null, null])
  await come(FOCUS, { ...FOCUSED, version: 5, now: [{ arc: 'PA-7' }, { arc: 'PA-1' }] })
  expect([confirm.getAttribute('aria-disabled'), document.activeElement]).toEqual(['true', confirm])
  expect(document.getElementById(confirm.getAttribute('aria-describedby')!)?.textContent).toContain('PA-1’s place changed while this was open.')
})

it('a place picked before somebody put the project there is no pick any more: approving leaves it at the rank they gave it', async () => {
  await show(true)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await come(FOCUS, { ...FOCUSED, version: 4, next: [{ arc: 'PA-7' }] })
  await press(host.querySelector<HTMLElement>('[data-testid="arc-make-tick"]')!)
  await press(host.querySelector<HTMLElement>('[data-testid="arc-what-approving"]')!)
  await press(host.querySelector<HTMLElement>('[data-place="next"]')!)
  await act(async () => invalidate(arcKeys.focus('PA')))
  await come(FOCUS, { ...FOCUSED, version: 5, next: [{ arc: 'PA-1' }, { arc: 'PA-7' }] })
  await press(approve())
  expect(dialog()!.textContent).toContain('It stays in Next.')
  await press(dialog()!.querySelector<HTMLElement>('[data-testid="arc-move-confirm"]')!)
  expect(reads.sent.map((x) => x.body?.place)).toEqual([undefined])
})

it('refused since Now filled while it was open, says so in a person’s words; approved again, it goes into Next', async () => {
  await show(true)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await come(FOCUS, { ...FOCUSED, version: 4, now: [{ arc: 'PA-7' }] })
  await press(host.querySelector<HTMLElement>('[data-testid="arc-make-tick"]')!)
  await press(approve())
  const violations = [{ code: 'too_many_in_now', field: 'now', count: 4, limit: 3, detail: 'Now holds 4 arcs; now_max is 3. Fix: move 1 to Next, or raise now_max.' }]
  reads.refusal = new ApiError({ type: 'about:blank', title: 'Focus invalid', status: 422, code: 'focus_invalid', detail: 'Placing PA-1 at now #2 leaves the focus with 1 problem.', fix: 'Make room with focus.change, or send the move with another place.', violations, retryable: false })
  await press(dialog()!.querySelector<HTMLElement>('[data-testid="arc-move-confirm"]')!)
  expect(dialog()!.textContent).toContain('PA-1 did not move: Now filled while this was open. Cancel, then approve again to see where it goes now.')
  expect(dialog()!.textContent).not.toMatch(/focus\.change|now_max/)
  // The refusal has the page read the focus again, whether or not its live feed runs.
  await come(FOCUS, { ...FOCUSED, version: 5, now: [{ arc: 'PA-7' }, { arc: 'PA-8' }, { arc: 'PA-9' }] })
  await press([...dialog()!.querySelectorAll('button')].find((b) => b.textContent === 'Cancel')!)
  await press(approve())
  expect(dialog()!.textContent).toContain('It goes into Next')
  await press(dialog()!.querySelector<HTMLElement>('[data-testid="arc-move-confirm"]')!)
  expect(reads.sent.map((x) => x.body?.place)).toEqual(['now:2', 'next'])
})

it('its dialog names the planner once the page has read who it is', async () => {
  await show(true)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await come(FOCUS, FOCUSED)
  await press(host.querySelector<HTMLElement>('[data-testid="arc-make-tick"]')!)
  await press(approve())
  expect(dialog()!.textContent).toContain('No ticket is under PA-1 yet: the planner opens one for each piece of a step.')
  await come('/v1/tickets/{key}/snapshot', { claim: { last: { actor: 'plan-1', taken_at: 1 } } })
  expect(dialog()!.textContent).toContain('No ticket is under PA-1 yet: plan-1 opens one for each piece of a step.')
})

it('a plan that could not be read is offered again, and Send back… is there all the while', async () => {
  await show(true)
  await act(async () => last(ITEMS).fail(new Error('busy')))
  expect(host.textContent).toContain('The plan could not be read, so it cannot be approved yet.')
  await press(approve())
  expect(dialog()).toBeNull()
  host.querySelector<HTMLButtonElement>('[data-testid="try-again"]')!.focus()
  await press(host.querySelector<HTMLButtonElement>('[data-testid="try-again"]')!)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await come(FOCUS, FOCUSED)
  expect(host.querySelector('[data-testid="try-again"]')).toBeNull()
  // The focus the button had goes on to the head, which says what waits; it is not dropped to the page.
  expect(document.activeElement).toBe(host.querySelector('h2'))
  await press(approve())
  expect(dialog()).not.toBeNull()
})

it('one who may not approve is not told that no ticket exists before the tickets are read', async () => {
  await show(false)
  await come(ITEMS, { items: [step] })
  await come(FOCUS, FOCUSED)
  expect(host.textContent).not.toContain('No ticket exists yet')
  await come('tickets under', { tickets: [] })
  expect(host.textContent).toContain('No ticket exists yet')
})

it('waits for its place, but a place that could not be read does not hold the approval', async () => {
  await show(true)
  await come(ITEMS, { items: [step] })
  await come('tickets under', { tickets: [] })
  await press(approve())
  expect(dialog()).toBeNull()
  await act(async () => last(FOCUS).fail(new Error('busy')))
  await press(approve())
  expect(dialog()).not.toBeNull()
})
