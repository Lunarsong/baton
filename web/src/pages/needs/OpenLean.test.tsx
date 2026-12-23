// @vitest-environment jsdom
// An approval that asks only the viewer's view, open in its Dashboard row
// (BAT-230; R471): the leaning waits out the undo window with its row off
// the list, as one on a decision does. Undo sends nothing and brings the row
// back with what was typed; the line says Sending, then Sent once stored; a
// refused one brings the row back saying why.
import { act, useRef } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OwedRow } from '../../api/types'
import { api } from '../../api/client'
import { needsKeys } from '../../api/queries'
import * as useApiModule from '../../api/useApi'
import { undoWindowMs } from '../../lib/decisions'
import { sessionOver } from '../../lib/heldSend'
import { owedId } from '../../lib/needs'
import { ToastProvider } from '../../ui/Toast'
import { ApprovalCall } from '../ticket/ApprovalCall'
import { InPlaceContext, SentLineView, useInPlaceHost } from './inPlace'
import { OwedRowView } from './rows'

vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const approval = { wait: 'w_1', owed_by: { party: 'role:owner', parties: ['role:owner'], actors: [] }, shared: [{ to: 'ines', level: 'weigh_in', by: 'lead', at: 1 }], leanings: [] }
  const read = { data: { ticket: { key: 'PA-1', title: 'Gift card codes', state: 'awaiting-approval', version: 3 }, current: { summary: { version: 1, goal: 'Codes at checkout.' }, waits: { count: 1, waits: [{ id: 'w_1', kind: 'approval', target: 'awaiting-approval', state: 'open' }] }, approval } }, reload: async () => {} }
  return { ...real, useDecision: () => ({}), useConfig: () => ({ data: undefined }), useTicket: () => read, useMembers: () => ({}) }
})
vi.mock('../../api/useApi', async (orig) => ({ ...((await orig()) as object) }))
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'ines', kind: 'human' } }, membership: () => ({ access: 'member', roles: ['designer'] }), isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => ({ person: { handle: 'ines' } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
let cleanup: (() => void)[] = []
beforeEach(() => {
  vi.spyOn(api, 'GET').mockReturnValue(new Promise(() => {}) as never)
  vi.useFakeTimers()
})
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  sessionOver()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

const rows = [{ kind: 'approval', section: 'approve', workspace: 'PA', object: 'PA-1', ticket: 'PA-1', title: 'Gift card codes', what: 'Approve', since: 1, by: 'lead', lean: true } as unknown as OwedRow]

function Host() {
  const list = useRef<HTMLDivElement>(null)
  const ip = useInPlaceHost(list)
  return (
    <>
      <SentLineView line={ip.line} said={ip.said} />
      <div ref={list}>
        <InPlaceContext.Provider value={ip.ctx}>
          <ul>
            {rows.map((r) => (
              <OwedRowView key={owedId(r)} r={r} now={0} kindOf={() => 'human'} onChanged={() => {}} />
            ))}
          </ul>
        </InPlaceContext.Provider>
      </div>
    </>
  )
}

function mount(): HTMLElement {
  const el = document.createElement('div')
  document.body.appendChild(el)
  const root = createRoot(el)
  act(() =>
    root.render(
      <MemoryRouter>
        <ToastProvider>
          <Host />
        </ToastProvider>
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    el.remove()
  })
  return el
}

const q = (el: HTMLElement, id: string) => el.querySelector<HTMLElement>(`[data-testid="${id}"]`)
const press = (el: HTMLElement, id: string) => act(async () => q(el, id)!.click())
const write = (el: HTMLElement, text: string) => {
  const line = q(el, 'approval-lean-line') as HTMLTextAreaElement
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(line, text)
    line.dispatchEvent(new Event('input', { bubbles: true }))
  })
}
const said = (el: HTMLElement) => q(el, 'needs-sent')?.textContent

describe('a leaning on an approval, sent from its row', () => {
  /** The row open, send back chosen with a line, Send pressed. */
  async function sent() {
    const el = mount()
    await press(el, 'needs-row-link')
    await press(el, 'approval-lean-send_back')
    write(el, 'The codes differ.')
    await press(el, 'approval-lean-send')
    return el
  }
  const row = (el: HTMLElement) => el.querySelector<HTMLElement>('li[data-ticket="PA-1"]')!

  it('waits out the window with Undo, which sends nothing and brings the row back with its words', async () => {
    const post = vi.spyOn(api, 'POST')
    const el = await sent()
    expect(said(el)).toContain('Sending your leaning on PA-1 in 10 s: send back. It left the list.')
    expect(row(el).hidden).toBe(true)
    await press(el, 'needs-sent-undo')
    expect(said(el)).toBe('Not sent: PA-1 is back in the list.')
    expect(row(el).hidden).toBe(false)
    expect((q(el, 'approval-lean-line') as HTMLTextAreaElement).value).toBe('The codes differ.')
    await act(async () => void vi.advanceTimersByTime(undoWindowMs() + 1000))
    expect(post).not.toHaveBeenCalled()
  })

  it('says Sending until the server has it, then Sent', async () => {
    let answer: (r: unknown) => void = () => {}
    const post = vi.spyOn(api, 'POST').mockReturnValue(new Promise((r) => (answer = r)) as never)
    const el = await sent()
    await act(async () => void vi.advanceTimersByTime(undoWindowMs()))
    expect(post).toHaveBeenCalledTimes(1)
    expect(post.mock.calls[0][1]).toMatchObject({ body: { lean: 'send_back', line: 'The codes differ.' } })
    expect(said(el)).toBe('Sending your leaning on PA-1 now: send back. It left the list.')
    await act(async () => {
      answer({ data: { lean: 'send_back' }, response: new Response() })
      await vi.advanceTimersByTimeAsync(0)
    })
    expect(said(el)).toBe('Sent: your leaning on PA-1, send back. It left the list.')
  })

  it('on the ticket’s own page while it counts, it is held there with its words and its Undo, not twice', async () => {
    const post = vi.spyOn(api, 'POST').mockReturnValue(new Promise(() => {}) as never)
    await sent()
    for (const c of cleanup) c()
    cleanup = []
    const el = document.createElement('div')
    document.body.append(el)
    const root = createRoot(el)
    cleanup.push(() => (act(() => root.unmount()), el.remove()))
    const wait = { id: 'w1', since: 1, by: 'lead', owed_by: { party: 'role:owner' }, shared: [{ to: 'ines', level: 'weigh_in', by: 'lead' }], leanings: [] }
    await act(async () => root.render(<MemoryRouter><ToastProvider><ApprovalCall ticketKey="PA-1" wait={{ id: 'w1' } as never} approval={{ ...wait, wait: 'w1' } as never} viewer={{ handle: 'ines', roles: [] }} now={2} onReview={() => {}} /></ToastProvider></MemoryRouter>))
    expect(q(el, 'approval-lean-state')!.textContent).toBe('Sending in 10 s')
    expect((q(el, 'approval-lean-line') as HTMLTextAreaElement).value).toBe('The codes differ.')
    expect(q(el, 'held-line')).toBeNull()
    await act(async () => q(el, 'undo')!.click())
    expect((q(el, 'approval-lean-send') as HTMLButtonElement).disabled).toBe(false)
    await act(async () => void vi.advanceTimersByTime(30_000))
    expect(post).not.toHaveBeenCalled()
  })

  it('sent once its page is gone, the Dashboard and the ticket are still read again', async () => {
    vi.spyOn(api, 'POST').mockResolvedValue({ data: { lean: 'send_back' }, response: new Response() } as never)
    const el = await sent()
    const again = vi.spyOn(useApiModule, 'invalidate')
    for (const c of cleanup) c()
    cleanup = []
    expect(el.isConnected).toBe(false)
    again.mockClear()
    await act(async () => void (await vi.advanceTimersByTimeAsync(undoWindowMs())))
    expect(again).toHaveBeenCalledWith(needsKeys.all)
  })

  it('refused, its row comes back saying why, the words kept', async () => {
    vi.spyOn(api, 'POST').mockResolvedValue({ error: { status: 409, code: 'conflict', title: 'Conflict', detail: 'PA-1 moved on.', fix: 'Read it again.' }, response: new Response(null, { status: 409 }) } as never)
    const el = await sent()
    await act(async () => void vi.advanceTimersByTime(undoWindowMs()))
    expect(row(el).hidden).toBe(false)
    expect(row(el).textContent).toContain('PA-1 moved on.')
    expect((q(el, 'approval-lean-line') as HTMLTextAreaElement).value).toBe('The codes differ.')
  })

  it('typed and not sent, it is kept as its row closes, and is no draft once emptied', async () => {
    const el = mount()
    await press(el, 'needs-row-link')
    write(el, 'The codes differ.')
    await press(el, 'needs-row-link')
    expect(row(el).dataset.open).toBeUndefined()
    await press(el, 'needs-row-link')
    expect((q(el, 'approval-lean-line') as HTMLTextAreaElement).value).toBe('The codes differ.')
    write(el, '')
    await press(el, 'needs-row-link')
    expect(q(el, 'needs-open-item')).toBeNull()
  })
})
