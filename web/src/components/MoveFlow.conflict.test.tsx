// @vitest-environment jsdom
// A move refused because the ticket changed, from a dialog that holds
// typed text (ui_move_conflict_kept, ui_move_conflict_state): the dialog
// stays with the text and says who changed the ticket. In the same state
// the next press sends the new version; in another nothing is sent. The
// page is told to read again, and that the dialog says the rest.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type ProblemDoc } from '../api/client'
import type { Config, Target } from '../api/types'
import { ToastProvider } from '../ui/Toast'
import { redactionHeard } from '../lib/redacted'
import { useMoveFlow, type MoveSubject } from './MoveFlow'

const post = vi.fn(async (..._a: unknown[]): Promise<{ data: unknown }> => ({ data: { event_seq: 9, ticket: { key: 'PA-7', version: 6 } } }))
const summary = vi.hoisted(() => ({ now: { version: 2, goal: '', status: 'Built.', next_step: 'Test it.' } }))
vi.mock('../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: vi.fn(async () => ({ data: {} })) } }
})
vi.mock('../api/queries', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useDecisionQueue: () => ({ data: undefined }),
  getSummary: async () => summary.now,
}))
vi.mock('../session', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  useSession: () => ({ me: { person: { handle: 'lead', kind: 'human' }, memberships: [] } }),
}))
// The review step's Approve, as it hands the ticket it read to the flow.
vi.mock('./ReviewSheet', () => ({
  ReviewSheet: (p: { onSend: (t: unknown, target: unknown, outcome: string) => void }) => (
    <dialog open>
      <button onClick={() => p.onSend({ key: 'PA-7', version: 4, state: 'done', title: 'T' }, { to: 'ready' }, 'approved')}>Approve</button>
    </dialog>
  ),
}))
vi.mock('../pages/ticket/Handoff', async (orig) => ({ ...((await orig()) as Record<string, unknown>), OthersInMove: () => null }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}

const config = {
  workflow: { states: [{ name: 'done', label: 'Done', category: 'done' }, { name: 'ready', label: 'Ready', category: 'ready' }, { name: 'dropped', label: 'Dropped', category: 'closed' }], transitions: [] },
} as unknown as Config
const problem = (code: string, more: Partial<ProblemDoc>) => new ApiError({ type: 'about:blank', title: 'Refused', status: 409, code, detail: 'Refused.', fix: 'Send it again.', retryable: false, ...more } as ProblemDoc)
const missing = (...paths: string[]) => problem('required_fields_missing', { status: 422, violations: paths.map((field) => ({ code: 'required_fields_missing', field })) as ProblemDoc['violations'] })
const by = (type: string) => [{ seq: 8, type, at: 1, actor: { handle: 'impl-1', kind: 'agent', host_label: 'box-b' } }] as unknown as ProblemDoc['events_since']
const changed = (state: string, version: number) => problem('version_conflict', { current: { key: 'PA-7', state, version }, events_since: by(state === 'done' ? 'ticket.updated' : 'ticket.transitioned') })
const refuse = (e: unknown) => post.mockImplementationOnce(async () => Promise.reject(e))
const body = (n: number) => (post.mock.calls[n] as unknown as [string, { body: Record<string, unknown> }])[1].body

let cleanup: (() => void)[] = []
beforeEach(() => {
  post.mockClear()
  summary.now = { version: 2, goal: '', status: 'Built.', next_step: 'Test it.' }
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

function mount() {
  const flow: { current?: ReturnType<typeof useMoveFlow> } = {}
  const onMoved = vi.fn()
  const onConflict = vi.fn()
  function Harness() {
    flow.current = useMoveFlow({ config, onMoved, onConflict })
    return <>{flow.current.ui}</>
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <Harness />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return { flow, onMoved, onConflict }
}

const at: MoveSubject = { key: 'PA-7', version: 4, from: 'done' }
const box = (name: RegExp) => [...document.querySelectorAll<HTMLTextAreaElement | HTMLInputElement>('dialog textarea, dialog input')].find((x) => name.test(x.labels?.[0]?.textContent ?? ''))!
const button = (name: RegExp) => [...document.querySelectorAll<HTMLButtonElement>('dialog button')].find((x) => name.test(x.textContent ?? ''))!
const item = (to: string) => document.querySelector<HTMLButtonElement>(`dialog [data-item="${to}"]`)!
const notice = () => document.querySelector('[data-testid="move-conflict"]')?.textContent
async function type(el: HTMLTextAreaElement | HTMLInputElement, value: string) {
  await act(async () => {
    Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')!.set!.call(el, value)
    el.dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const press = (b: HTMLButtonElement) => act(async () => b.click())

describe('a move refused because the ticket changed (ui_move_conflict_kept, ui_move_conflict_state)', () => {
  it('keeps the dialog and its text, and sends the new version only when pressed again', async () => {
    const { flow, onMoved, onConflict } = mount()
    refuse(missing('reason'))
    await act(async () => flow.current!.move(at, 'ready'))
    await type(box(/reason/i), 'Still wanted.')
    refuse(changed('done', 5))
    await press(button(/^Move to Ready/))
    expect(box(/reason/i).value).toBe('Still wanted.')
    expect(notice()).toContain('PA-7 changed since you loaded it: impl-1 on box-b edited it.')
    expect(onConflict).toHaveBeenCalledWith(expect.objectContaining({ key: 'PA-7' }), expect.objectContaining({ code: 'version_conflict' }), true)
    expect(document.querySelectorAll('[data-testid="toast"]')).toHaveLength(0)
    // The ticket as it is now opens in a new tab, so the text typed stays.
    const link = document.querySelector<HTMLAnchorElement>('[data-testid="move-conflict"] a')!
    expect([link.textContent, link.getAttribute('href'), link.target]).toEqual(['Open PA-7 in a new tab', '/t/PA-7', '_blank'])
    expect(post).toHaveBeenCalledTimes(2)
    await press(button(/^Move to Ready/))
    expect(post).toHaveBeenCalledTimes(3)
    expect(body(2)).toEqual({ expected_version: 5, to: 'ready', reason: 'Still wanted.' })
    expect(onMoved).toHaveBeenCalledOnce()
  })

  it('in another state, says which and sends nothing', async () => {
    const { flow, onMoved } = mount()
    refuse(missing('reason'))
    await act(async () => flow.current!.move(at, 'ready'))
    await type(box(/reason/i), 'Still wanted.')
    refuse(changed('dropped', 5))
    await press(button(/^Move to Ready/))
    expect(box(/reason/i).value).toBe('Still wanted.')
    expect(notice()).toContain('impl-1 on box-b moved it. It is in Dropped now, so this move was not made.')
    expect(button(/^Move to Ready/).disabled).toBe(true)
    // Enter in a field submits the form without the button.
    await act(async () => void document.querySelector('#move-fields')!.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true })))
    expect(post).toHaveBeenCalledTimes(2)
    expect(onMoved).not.toHaveBeenCalled()
  })

  it('keeps the text through a dialog that confirms past a guard', async () => {
    const { flow } = mount()
    refuse(missing('reason'))
    await act(async () => flow.current!.move(at, 'ready'))
    await type(box(/reason/i), 'Still wanted.')
    refuse(problem('wip_limit_reached', { wip: { state: 'ready', limit: 1, count: 1 } } as Partial<ProblemDoc>))
    await press(button(/^Move to Ready/))
    refuse(changed('done', 5))
    await press(button(/^Move anyway/))
    expect(notice()).toContain('impl-1 on box-b edited it.')
    await press(button(/^Move anyway/))
    expect(body(3)).toEqual({ expected_version: 5, to: 'ready', reason: 'Still wanted.', confirm_wip: true })
  })

  it('keeps the reason typed in the picker, and its moves only while the state stands', async () => {
    const { flow } = mount()
    await act(async () => flow.current!.pick(at, [{ to: 'ready' } as Target], undefined, 'Fixed by PA-3.'))
    refuse(changed('done', 5))
    await press(item('ready'))
    expect(box(/reason/i).value).toBe('Fixed by PA-3.')
    refuse(changed('dropped', 6))
    await press(item('ready'))
    expect(body(1)).toEqual({ expected_version: 5, to: 'ready', reason: 'Fixed by PA-3.' })
    expect(box(/reason/i).value).toBe('Fixed by PA-3.')
    expect(notice()).toContain('It is in Dropped now')
    expect(item('ready')).toBeNull()
  })

  it('a changed summary shows the fields as they read now, and the next press names its new version', async () => {
    const { flow } = mount()
    refuse(missing('summary.goal'))
    await act(async () => flow.current!.move(at, 'ready'))
    await type(box(/goal/i), 'It stops flickering.')
    refuse(problem('version_conflict', { current: { ticket: 'PA-7', version: 3, goal: 'It is gone.', status: '', next_step: '' }, events_since: by('summary.updated') }))
    await press(button(/^Move to Ready/))
    expect(box(/goal/i).value).toBe('It stops flickering.')
    expect(notice()).toContain('PA-7’s summary changed since you loaded it: impl-1 on box-b edited the summary.')
    expect(notice()).toContain('It is gone.')
    await press(button(/^Move to Ready/))
    expect(body(2)).toEqual({ expected_version: 4, to: 'ready', summary: { goal: 'It stops flickering.', expected_version: 3 } })
  })

  it('over a review step, goes back to the step to show the ticket as it is, and asks again with the text typed', async () => {
    const { flow, onConflict } = mount()
    await act(async () => flow.current!.review({ key: 'PA-7', from: 'needs' }))
    refuse(missing('reason'))
    await press(button(/^Approve/))
    await type(box(/reason/i), 'Still wanted.')
    refuse(changed('done', 5))
    await press(button(/^Move to Ready/))
    // Nothing approves a ticket the person was not shown: the step is where Approve is pressed again.
    expect(flow.current!.reviewing).toBe(true)
    expect(document.querySelector('#move-fields')).toBeNull()
    expect(onConflict).toHaveBeenCalledWith(expect.objectContaining({ key: 'PA-7' }), expect.objectContaining({ code: 'version_conflict' }), false)
    expect(post).toHaveBeenCalledTimes(2)
    refuse(missing('reason'))
    await press(button(/^Approve/))
    expect(box(/reason/i).value).toBe('Still wanted.')
    expect(notice()).toContain('impl-1 on box-b edited it.')
    await press(button(/^Move to Ready/))
    expect(body(3)).toMatchObject({ to: 'ready', reason: 'Still wanted.' })
  })

  it('over a review step, in another state, keeps the text to copy, sends nothing, and goes back to the step when closed', async () => {
    const { flow } = mount()
    await act(async () => flow.current!.review({ key: 'PA-7', from: 'needs' }))
    refuse(missing('reason'))
    await press(button(/^Approve/))
    await type(box(/reason/i), 'Still wanted.')
    refuse(changed('dropped', 5))
    await press(button(/^Move to Ready/))
    expect(box(/reason/i).value).toBe('Still wanted.')
    expect(button(/^Move to Ready/).disabled).toBe(true)
    await press(button(/^Cancel/))
    await press(button(/^Discard/))
    expect(flow.current!.reviewing).toBe(true)
  })

  it('with nothing typed, leaves the news to the page', async () => {
    const { flow, onConflict } = mount()
    refuse(changed('done', 5))
    await act(async () => flow.current!.move(at, 'ready'))
    expect(document.querySelector('dialog')).toBeNull()
    expect(onConflict).toHaveBeenCalledWith(expect.objectContaining({ key: 'PA-7' }), expect.anything(), false)
  })
})

describe('a move whose summary is redacted as its form is open (ui_move_form_redacted)', () => {
  const MARKER = 'redacted by lead, 30 Dec: a token'
  const told = () => document.querySelector('[data-testid="redacted-under"]')
  const refused = () => problem('text_redacted', { field: 'summary.status', detail: 'PA-7’s summary: status was redacted.' })

  it('a field nobody typed over reads as redacted, a typed one stays, and the move says its writer has seen it', async () => {
    const { flow, onMoved } = mount()
    refuse(problem('summary_edit_required', { status: 422 }))
    await act(async () => flow.current!.move(at, 'ready'))
    await type(box(/status/i), 'Built. Marblewren pays.')
    summary.now = { ...summary.now, status: MARKER, next_step: MARKER }
    await act(async () => redactionHeard(['r1']))
    expect(box(/next step/i).value).toBe(MARKER)
    expect(box(/status/i).value).toBe('Built. Marblewren pays.')
    expect(told()).not.toBeNull()
    await type(box(/status/i), 'Built. The desk pays.')
    await press(button(/^Move to Ready/))
    expect(body(1).summary).toEqual({ expected_version: 2, status: 'Built. The desk pays.', next_step: MARKER, over_redacted: true })
    expect(onMoved).toHaveBeenCalledOnce()
  })

  it('refused before the page heard of it, the form stays with what was typed and says so; the next press moves it', async () => {
    const { flow, onMoved } = mount()
    refuse(problem('summary_edit_required', { status: 422 }))
    await act(async () => flow.current!.move(at, 'ready'))
    await type(box(/status/i), 'Built and tried.')
    summary.now = { ...summary.now, status: MARKER }
    refuse(refused())
    await press(button(/^Move to Ready/))
    expect(body(1).summary).toEqual({ expected_version: 2, status: 'Built and tried.', next_step: 'Test it.' })
    expect(told()).not.toBeNull()
    expect(box(/status/i).value).toBe('Built and tried.')
    await press(button(/^Move to Ready/))
    expect(body(2).summary).toMatchObject({ status: 'Built and tried.', over_redacted: true })
    expect(onMoved).toHaveBeenCalledOnce()
  })

  it('from a dialog that confirms past a guard, the summary’s fields come back with what was typed', async () => {
    const { flow } = mount()
    refuse(missing('summary.goal'))
    await act(async () => flow.current!.move(at, 'ready'))
    await type(box(/goal/i), 'Marblewren pays once.')
    refuse(problem('wip_limit_reached', {}))
    await press(button(/^Move to Ready/))
    summary.now = { ...summary.now, goal: MARKER }
    refuse(refused())
    await press(button(/anyway/i))
    expect(box(/goal/i).value).toBe('Marblewren pays once.')
    expect(told()).not.toBeNull()
    await press(button(/^Move to Ready/))
    expect(body(3)).toMatchObject({ confirm_wip: true, summary: { goal: 'Marblewren pays once.', over_redacted: true } })
  })
})
