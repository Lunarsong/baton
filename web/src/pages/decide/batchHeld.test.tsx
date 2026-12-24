// @vitest-environment jsdom
// A batch whose page is left while its Send counts (BAT-217): one line with
// the toasts for all of it, one Undo. The batch opened again while it counts
// is held there, its answers on their cards; undone, it opens with them; a
// Send that went says what became of it.
import { act, useState, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { DecisionRow, DecisionView } from '../../api/types'
import { api } from '../../api/client'
import { decisionActions } from '../../lib/decisions'
import { sessionOver } from '../../lib/heldSend'
import { ToastProvider } from '../../ui/Toast'
import { Batch } from '../Decide'
import { ApproveTab } from './ApproveTab'
import { DecisionCard } from './DecisionCard'
import { useSingleCard } from './useCard'

vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), useConfig: () => ({ data: undefined }), useMembers: () => ({}) }))
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'ines', kind: 'human' } }, membership: () => ({ access: 'admin', roles: ['owner'] }), isAdmin: () => true }
  return { ...((await orig()) as object), useSession: () => session, useMe: () => session.me }
})
vi.mock('../../api/upload', async (orig) => ({ ...((await orig()) as object), uploadAttachment: async () => ({ attachment: { id: '01J8PICTURE0000000000000A' } }) }))
const h = vi.hoisted(() => ({ denied: [] as string[] }))
vi.mock('../approve/requests', async (orig) => ({
  ...((await orig()) as object),
  getProposal: async (key: string) => ({ proposal: { key, operation: 'config.change', what: 'Change the config', state: 'pending', expires_at: 9e15, version: 1, body_hash: 'abcdef0123456789', proposed: { by: { handle: 'impl-1', kind: 'agent' }, at: 1 } } }),
  denyProposal: async (key: string) => void h.denied.push(key),
  getRequest: async (id: string) => ({ id, state: 'pending', agent: 'coord-1', new_agent: true, agent_exists: false, agent_connections: [], host_label: 'box-k', label_in_use: false, install_id: '01JA6Z3E4M7Q8R2S5T6V7W8X9Y', address_seen: false, client_address: '198.51.100.7', client_version: '1.0.3', workspaces: [{ workspace: 'PA', role: 'coordinator' }], scopes: ['read'], requested_at: 1, expires_at: 9e15, version: 1 }),
  denyRequest: () => Promise.reject(new Error('It closed meanwhile.')),
}))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
const decisionOf = (key: string) => ({ key, workspace: 'PA', version: 4, state: 'open', kind: 'product', question: `Which for ${key}?`, options: [{ key: 'A', label: 'Code first' }, { key: 'B', label: 'Gift card first' }], raised: { by: { handle: 'impl-1', kind: 'agent' }, at: 1 }, addressee: 'ines', about: ['PA-7'], answers: [], leanings: [] }) as unknown as DecisionView
let done = () => {}
beforeEach(() => {
  vi.useFakeTimers()
  vi.spyOn(api, 'GET').mockImplementation((async (path: string, o: { params?: { path?: { key?: string } } }) => {
    const key = o?.params?.path?.key ?? ''
    if (!path.startsWith('/v1/decisions/{key}')) return new Promise(() => {})
    return { data: { decision: decisionOf(key) }, response: new Response() }
  }) as never)
})
afterEach(() => {
  done()
  sessionOver()
  h.denied = []
  vi.useRealTimers()
  vi.restoreAllMocks()
})
function mount() {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  done = () => (act(() => root.unmount()), el.remove())
  const all = (id: string) => [...el.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)]
  const draw = (page: ReactNode) => act(async () => (root.render(<MemoryRouter><ToastProvider>{page}</ToastProvider></MemoryRouter>), await vi.advanceTimersByTimeAsync(0)))
  const click = (x: HTMLElement | null | undefined) => act(async () => x!.click())
  return { el, all, draw, click, words: () => all('held-words').map((x) => x.textContent), pass: (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms))) }
}
const rows = ['PA-D1', 'PA-D2'].map((key) => ({ key, workspace: 'PA', state: 'open', question: `Which for ${key}?`, kind: 'product' }) as unknown as DecisionRow)
const decisions = <Batch rows={rows} marks={{}} now={0} onDone={() => {}} />
const approvals = <ApproveTab {...({ queue: { items: [] }, source: { loading: false } } as object as Parameters<typeof ApproveTab>[0])} now={1} batch={[{ kind: 'proposal', id: 'PA-P1' }, { kind: 'proposal', id: 'PA-P2' }] as never} onBatchDone={() => {}} />

it('a batch of answers counts on as one, is held there when opened again, and goes once', async () => {
  const post = vi.spyOn(api, 'POST').mockResolvedValue({ data: { results: [] }, response: new Response() } as never)
  const m = mount()
  await m.draw(decisions)
  for (const c of m.all('decision-card')) await m.click(c.querySelector<HTMLElement>('[data-testid="option"][data-option="B"]'))
  await m.click(m.all('send')[0])
  await m.draw(null)
  expect(m.words()).toEqual(['Sending 2 answers, in 10 s.'])
  await m.pass(4_000)
  await m.draw(decisions)
  expect(m.words()).toEqual([])
  expect(m.all('batch-send-bar')[0].dataset.state).toBe('waiting')
  await m.draw(null)
  await m.pass(6_000)
  expect(post).toHaveBeenCalledTimes(1)
  expect((post.mock.calls[0] as never as [string, { body: { answers?: unknown[]; items?: unknown[] } }])[0]).toBe('/v1/decisions/answers')
  expect(m.all('toast')).toHaveLength(1)
})

it.each([
  ['all of it', 200, 'Sent: 2 answers.', 'Sent: PA-D1, PA-D2.'],
  ['part of it', 409, '1 sent, 1 already answered. Not sent: PA-D2.', '1 sent, 1 already answered. Not sent: PA-D2.'],
])('a batch of answers left while it counts says, %s gone, what became of it; past the session, by keys alone', async (_, status, says, after) => {
  vi.spyOn(api, 'POST').mockResolvedValue({ data: { results: [{ index: 0, status: 200 }, { index: 1, status, ...(status === 409 ? { problem: { code: 'decision_closed' } } : {}) }] }, response: new Response() } as never)
  const m = mount()
  await m.draw(decisions)
  for (const c of m.all('decision-card')) await m.click(c.querySelector<HTMLElement>('[data-testid="option"][data-option="B"]'))
  await m.click(m.all('send')[0])
  await m.draw(null)
  await m.pass(10_000)
  expect(m.all('toast').at(-1)!.textContent).toBe(says)
  act(() => sessionOver())
  expect(m.all('toast').at(-1)!.textContent).toBe(after)
})

it('undone with the toasts, the batch opens with its answers, ready to send', async () => {
  const post = vi.spyOn(api, 'POST')
  const m = mount()
  await m.draw(decisions)
  await m.click(m.all('decision-card')[0].querySelector<HTMLElement>('[data-testid="option"][data-option="B"]'))
  await m.click(m.all('send')[0])
  await m.draw(null)
  await m.click(m.all('held-undo')[0])
  expect(m.all('toast')[0].textContent).toBe('Not sent: 1 answer. It is kept as you left it. Open the answer')
  await m.draw(decisions)
  expect(m.all('batch-send-bar')[0].dataset.state).toBe('idle')
  expect((m.all('send')[0] as HTMLButtonElement).disabled).toBe(false)
  expect(m.all('send-summary')[0].textContent).toContain('1 answer ready to send')
  await m.pass(15_000)
  expect(post).not.toHaveBeenCalled()
})

it('a batch of approvals counts on, its reasons back when undone, and closing the tab asks first', async () => {
  const m = mount()
  await m.draw(approvals)
  const card = m.all('proposal-card')[0]
  await m.click([...card.querySelectorAll<HTMLElement>('button, input')].find((x) => /deny/i.test(x.textContent || x.getAttribute('value') || '')))
  const why = card.querySelector<HTMLTextAreaElement>('textarea')!
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(why, 'Not now.')
    why.dispatchEvent(new Event('input', { bubbles: true }))
  })
  await m.click(m.all('send')[0])
  await m.draw(null)
  expect(m.words()).toEqual(['Sending your answers to 1 approval, in 10 s.'])
  const e = new Event('beforeunload', { cancelable: true })
  window.dispatchEvent(e)
  expect(e.defaultPrevented).toBe(true)
  await m.click(m.all('held-undo')[0])
  await m.draw(approvals)
  expect(m.all('proposal-card')[0].querySelector<HTMLTextAreaElement>('textarea')!.value).toBe('Not now.')
  await m.click(m.all('send')[0])
  await m.draw(null)
  await m.pass(10_000)
  expect(h.denied).toEqual(['PA-P1'])
  expect(m.all('toast').at(-1)!.textContent).toBe('Sent: your answers to 1 approval.')
})

it('a device’s denial refused in a batch is told by the device’s name, but not past the session', async () => {
  const m = mount()
  await m.draw(<ApproveTab {...({ queue: { items: [] }, source: { loading: false } } as object as Parameters<typeof ApproveTab>[0])} now={1} batch={[{ kind: 'request', id: 'er_1' }] as never} onBatchDone={() => {}} />)
  await m.click([...m.el.querySelectorAll<HTMLElement>('button, input')].find((x) => /deny/i.test(x.textContent || x.getAttribute('value') || '')))
  const why = m.el.querySelector<HTMLTextAreaElement>('textarea')!
  act(() => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(why, 'Not one of ours.')
    why.dispatchEvent(new Event('input', { bubbles: true }))
  })
  await m.click(m.all('send')[0])
  await m.draw(null)
  await m.pass(10_000)
  expect(m.all('toast').at(-1)!.textContent).toBe('0 of 1 went. Not approved or denied: box-k.')
  act(() => sessionOver())
  expect(m.all('toast').at(-1)!.textContent).toBe('0 of 1 went. Not approved or denied: a connection request.')
})

/** One decision's own card, as its page draws it. */
function One() {
  const [d] = useState(() => decisionOf('PA-D1'))
  const card = useSingleCard(d, 'answer')
  return (
    <>
      <DecisionCard d={d} purpose="answer" state={card.state} onState={card.setState} actions={decisionActions(d, { handle: 'ines', human: true, roles: ['owner'] } as never, [])} delegates={[]} kinds={[]} locked={card.waiting || card.busy} now={0} onReread={() => {}} />
      <button type="button" data-testid="send" onClick={card.send} />
    </>
  )
}
it.each([
  ['a decision’s own card', <One key="one" />],
  ['a batch', <Batch key="batch" rows={[rows[0]]} marks={{}} now={0} onDone={() => {}} />],
])('%s: the pictures of a held answer are not withdrawn, and are back with its words after Undo', async (_, page) => {
  const post = vi.spyOn(api, 'POST').mockResolvedValue({ data: { results: [] }, response: new Response() } as never)
  const m = mount()
  await m.draw(page)
  await m.click(m.all('decision-card')[0].querySelector<HTMLElement>('[data-testid="option"][data-option="B"]'))
  if (!m.all('comment').length) await m.click(m.all('add-comment')[0])
  const paste = Object.assign(new Event('paste', { bubbles: true, cancelable: true }), { clipboardData: { files: [new File(['x'], 'a.png', { type: 'image/png' })] } })
  await act(async () => void m.all('comment')[0].dispatchEvent(paste))
  await m.pass(10)
  expect(m.all('answer-picture')).toHaveLength(1)
  await m.click(m.all('send')[0])
  await m.draw(null)
  await m.click(m.all('held-undo')[0])
  expect(post).not.toHaveBeenCalled()
  await m.draw(page)
  expect(m.all('answer-picture')).toHaveLength(1)
  await m.click(m.all('send')[0])
  await m.draw(null)
  await m.pass(10_000)
  expect(post).toHaveBeenCalledTimes(1)
  expect(JSON.stringify(post.mock.calls[0])).toContain('"images":[{"image":"attachment:01J8PICTURE0000000000000A"}]')
  // Kept alive past a page that goes, a batch's too.
  expect(post.mock.calls[0][1]).toMatchObject({ keepalive: true })
})

it('undone, and a decision of the batch changed meanwhile: its card is marked, and no answer goes to what was not read', async () => {
  const m = mount()
  await m.draw(decisions)
  for (const c of m.all('decision-card')) await m.click(c.querySelector<HTMLElement>('[data-testid="option"][data-option="B"]'))
  await m.click(m.all('send')[0])
  await m.draw(null)
  await m.click(m.all('held-undo')[0])
  vi.mocked(api.GET).mockImplementation((async (_: string, o: { params: { path: { key: string } } }) => ({ data: { decision: { ...decisionOf(o.params.path.key), version: o.params.path.key === 'PA-D1' ? 5 : 4 } }, response: new Response() })) as never)
  await m.draw(decisions)
  await m.pass(10)
  expect(m.all('send-summary')[0].textContent).toContain('1 answer ready to send')
})
