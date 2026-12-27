// @vitest-environment jsdom
// Approving an agent's proposal says what making the change oneself says
// (BAT-294): the answer's unknown_mention, focus_full and wait_loop words, in
// the toasts a move shows them in; in a batch, on the card of the proposal
// they are about, or with its key in the toasts once the batch's page is left.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../../api/client'
import type { ProposalView } from '../../api/types'
import { sendAllHeld, sessionOver } from '../../lib/heldSend'
import { ToastProvider } from '../../ui/Toast'
import { ApproveTab } from '../decide/ApproveTab'
import { useProposalSend } from './Flow'
import { newProposalDraft } from './ProposalCard'

vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), useConfig: () => ({ data: undefined }), useMembers: () => ({}) }))
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'ines', kind: 'human' } }, membership: () => ({ access: 'admin', roles: ['owner'] }), isAdmin: () => true }
  return { ...((await orig()) as object), useSession: () => session, useMe: () => session.me }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })

const loop = 'PA-1 is a project, finished only when PA-3 is, and PA-3 waits on PA-1: they wait on each other for ever. Cancel PA-3’s wait on PA-1 to end this'
const full = 'The focus is full, so PA-1 is not placed; place it by hand.'
const ghost = '@ghost is not a member here, so nobody was told.'
const warnings = [
  { code: 'unknown_mention', field: 'summary.goal', detail: '@ghost names no member of PA' },
  { code: 'focus_full', field: 'focus', detail: full },
  { code: 'plan_long', field: 'items', detail: 'The plan has 9 live steps.' },
  { code: 'wait_loop', field: 'waits', detail: `${loop}: baton call wait.cancel key=PA-3 id=w_1 --body '{"expected_version":1}'.` },
]
const proposal = (key: string) =>
  ({ key, operation: 'ticket.transition', params: { key: 'PA-1' }, what: 'Move PA-1 to Idea', body: { to: 'idea', expected_version: 3 }, reason: 'It is wanted again.', state: 'pending', may_approve: true, expires_at: 9e15, version: 1, body_hash: 'abcdef0123456789', proposed: { by: { handle: 'impl-1', kind: 'agent' }, at: 1 } }) as unknown as ProposalView

let answer = async (): Promise<unknown> => ({ data: { event_seq: 7, ticket: { key: 'PA-1', version: 4 }, warnings }, response: new Response() })
const plain = answer
let done = () => {}
beforeEach(() => {
  vi.useFakeTimers()
  answer = plain
  vi.spyOn(api, 'GET').mockImplementation((async (path: string, o: { params: { path: { key: string } } }) =>
    path === '/v1/proposals/{key}' ? { data: { proposal: proposal(o.params.path.key) }, response: new Response() } : new Promise(() => {})) as never)
  vi.spyOn(api, 'POST').mockImplementation((() => answer()) as never)
})
afterEach(() => {
  done()
  sessionOver()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

function mount() {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  done = () => (act(() => root.unmount()), el.remove())
  const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))
  const all = (id: string) => [...el.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)]
  return {
    all,
    pass,
    draw: async (page: ReactNode) => (act(() => root.render(<MemoryRouter><ToastProvider>{page}</ToastProvider></MemoryRouter>)), await pass(0)),
    click: (x: HTMLElement | null | undefined) => act(async () => x!.click()),
    /** Each toast's words. */
    told: () => all('toast').map((t) => t.querySelector('div')?.textContent),
  }
}

let send = () => {}
function One() {
  send = useProposalSend({ p: proposal('PA-P1'), setP: () => {}, draft: newProposalDraft('approve'), onActed: () => {}, now: 1 }).send
  return null
}

it('says what the change’s own page does, the loop until it is closed', async () => {
  const m = mount()
  await m.draw(<One />)
  act(() => send())
  await m.pass(9_000)
  expect(m.told()).toEqual([])
  await m.pass(1_000)
  expect(m.told()).toEqual([ghost, full, `${loop}.`])
  await m.pass(60_000)
  expect(m.told()).toEqual([`${loop}.`])
})

/** Holds the answer back: the function returned gives it, once the session is over. */
function late(): () => Promise<void> {
  let reply = () => {}
  answer = () => new Promise((r) => (reply = () => void plain().then(r)))
  return () => act(async () => (sessionOver(), reply(), void (await vi.advanceTimersByTimeAsync(0))))
}

it('says it on whatever page its person is by then, and past the session its key alone', async () => {
  const m = mount()
  await m.draw(<One />)
  act(() => send())
  await m.draw(null)
  await m.pass(10_000)
  const said = [ghost, full, `${loop}.`]
  expect(m.told()).toEqual([...said, 'Sent: your approval of PA-P1.'])
  // A phone shows the newest toast alone: they stay past the one that says Sent.
  await m.pass(60_000)
  expect(m.told()).toEqual(said)
  for (const x of m.all('toast')) await m.click(x.querySelector('button'))
  const reply = late()
  await m.draw(<One />)
  act(() => send())
  await m.pass(10_000)
  await reply()
  expect(m.told()).toEqual(['Sent: PA-P1.'])
})

const batch = <ApproveTab {...({ queue: { items: [] }, source: { loading: false } } as object as Parameters<typeof ApproveTab>[0])} now={1} batch={[{ kind: 'proposal', id: 'PA-P1' }, { kind: 'proposal', id: 'PA-P2' }] as never} onBatchDone={() => {}} />
/** Approve on the first n cards, then Send. */
async function approveFirst(m: ReturnType<typeof mount>, n = 1) {
  await m.draw(batch)
  for (const card of m.all('proposal-card').slice(0, n)) await m.click([...card.querySelectorAll<HTMLElement>('button, input')].find((x) => /^approve/i.test(x.textContent || x.getAttribute('value') || '')))
  await m.click(m.all('send')[0])
}

it('in a batch says it on the proposal’s own card', async () => {
  const m = mount()
  await approveFirst(m)
  await m.pass(10_000)
  expect(m.all('batch-item-ok').map((x) => x.textContent)).toEqual(['Approved: Move PA-1 to Idea.'])
  // Each a warning of its own, not the end of the good news.
  expect(m.all('batch-item-warning').map((x) => [x.dataset.tone, x.textContent])).toEqual([ghost, full, `${loop}.`].map((x) => ['warning', x]))
  expect(m.told()).toEqual([])
})

it('a batch whose page is left says it with the toasts, naming the proposal, until each is closed', async () => {
  const m = mount()
  await approveFirst(m)
  await m.draw(null)
  await m.pass(10_000)
  const said = [`PA-P1: ${ghost}`, `PA-P1: ${full}`, `PA-P1: ${loop}.`]
  expect(m.told()).toEqual([...said, 'Sent: your answers to 1 approval.'])
  await m.pass(60_000)
  expect(m.told()).toEqual(said)
})

it('a batch whose page is left between two answers says both, once', async () => {
  const m = mount()
  let second = () => {}
  let n = 0
  answer = () => (n++ ? new Promise((r) => (second = () => void plain().then(r))) : plain())
  await approveFirst(m, 2)
  await m.pass(10_000)
  expect(n).toBe(2)
  await m.draw(null)
  await act(async () => (second(), void (await vi.advanceTimersByTimeAsync(0))))
  const of = (key: string) => [`${key}: ${ghost}`, `${key}: ${full}`, `${key}: ${loop}.`]
  expect(m.told()).toEqual([...of('PA-P1'), ...of('PA-P2'), 'Sent: your answers to 2 approvals.'])
})

it('a batch answered past the session says its keys alone', async () => {
  const m = mount()
  const reply = late()
  await approveFirst(m)
  await m.draw(null)
  await m.pass(10_000)
  await reply()
  expect(m.told()).toEqual(['Sent: PA-P1.'])
})

it('a batch sent as its person signs out says none of it', async () => {
  const m = mount()
  await approveFirst(m)
  await m.draw(null)
  await act(async () => void (await sendAllHeld()))
  expect(vi.mocked(api.POST)).toHaveBeenCalledOnce()
  expect(m.told()).toEqual([])
})
