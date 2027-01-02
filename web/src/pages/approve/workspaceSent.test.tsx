// @vitest-environment jsdom
// After the Send of a proposed workspace's approval (BAT-4). Approved, it is
// said to be made at once, whatever becomes of the reads that offer to add
// its proposer, and a read that failed says so and is tried again. Refused
// together with others, its card reads its proposal again, so that a key
// taken since says so with Approve off, as on the proposal's own page; so does
// the card of any proposal whose words were redacted since it was read.
import { act, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api, ApiError } from '../../api/client'
import { clearCache } from '../../api/useApi'
import type { ProposalView } from '../../api/types'
import { sessionOver } from '../../lib/heldSend'
import { ToastProvider } from '../../ui/Toast'
import { ApproveTab } from '../decide/ApproveTab'
import { WorkspaceMade } from './WorkspaceProposal'

const down = () => new ApiError({ type: 'about:blank', title: 'x', status: 503, code: 'internal', detail: 'The server did not answer.', fix: 'Try again.', retryable: true })
const session = vi.hoisted(() => {
  const s = {
    me: { person: { handle: 'lead', kind: 'human' } },
    in: false,
    /** What asking the session again does now; refresh itself never changes, as the real one. */
    reads: async (): Promise<void> => {},
    refresh: () => s.reads(),
    membership: (ws?: string) => (s.in && ws === 'PB' ? { workspace: 'PB', access: 'admin', roles: ['owner'] } : undefined),
    isAdmin: () => true,
  }
  return s
})
vi.mock('../../session', async (orig) => ({ ...((await orig()) as object), useSession: () => session, useMe: () => session.me }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })

const proposal = (x: Partial<ProposalView> = {}) =>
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
    proposed: { at: 1, by: { kind: 'agent', handle: 'coord-1' }, seq: 1 },
    expires_at: 9e15,
    version: 1,
    ...x,
  }) as unknown as ProposalView

const ok = (data: unknown) => ({ data, response: new Response() })
let members: () => Promise<unknown>
/** What a read of each proposal gives now. */
let reads: Record<string, ProposalView>
let post: () => Promise<unknown>
let done = () => {}
beforeEach(() => {
  vi.useFakeTimers()
  clearCache()
  session.in = false
  session.reads = async () => void (session.in = true)
  members = async () => ok({ members: [{ handle: 'lead' }] })
  vi.spyOn(api, 'GET').mockImplementation((async (path: string, o: { params: { path: { key: string } } }) => {
    if (path === '/v1/proposals/{key}') return ok({ proposal: reads[o.params.path.key] })
    return path === '/v1/workspaces/{ws}/members' ? members() : new Promise(() => {})
  }) as never)
  vi.spyOn(api, 'POST').mockImplementation((() => post()) as never)
})
afterEach(() => {
  done()
  sessionOver()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

async function mount(page: () => ReactNode) {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  done = () => (act(() => root.unmount()), el.remove())
  const pass = (ms: number) => act(async () => void (await vi.advanceTimersByTimeAsync(ms)))
  // Drawn again, a new element each time, as the session's own change would.
  const draw = async () => (act(() => root.render(<MemoryRouter><ToastProvider>{page()}</ToastProvider></MemoryRouter>)), await pass(0))
  await draw()
  const all = (id: string, of: ParentNode = el) => [...of.querySelectorAll<HTMLElement>(`[data-testid="${id}"]`)]
  return { all, pass, draw, one: (id: string) => all(id)[0], click: (x: HTMLElement | undefined) => act(async () => x!.click()) }
}

const made = () => <WorkspaceMade p={proposal({ state: 'approved' })} />

it('says it is made before anything more is read, then offers to add its proposer', async () => {
  let reply = () => {}
  session.reads = () => new Promise<void>((r) => (reply = () => ((session.in = true), r())))
  const m = await mount(made)
  expect(m.one('workspace-made')?.textContent).toBe('PB is made.')
  await act(async () => reply())
  await m.draw()
  await m.pass(0)
  expect(m.one('workspace-made')?.textContent).toContain('PB is made. coord-1 isn’t in it.')
  expect(m.one('workspace-add-agent')?.textContent).toBe('Add coord-1 to PB…')
})

it.each([
  ['the session', () => (session.reads = async () => Promise.reject(down())), () => (session.reads = async () => void (session.in = true))],
  ['the members', () => (members = async () => Promise.reject(down())), () => (members = async () => ok({ members: [{ handle: 'lead' }] }))],
])('says it is made when %s can’t be read, and Try again brings the offer', async (_, fail, mend) => {
  fail()
  const m = await mount(made)
  await m.draw()
  await m.pass(0)
  expect(m.one('workspace-made')?.textContent).toBe('PB is made.')
  expect(m.one('workspace-add-agent')).toBeUndefined()
  expect(m.one('error-state')?.textContent).toContain('Could not check whether coord-1 is in PB.')
  mend()
  await m.click(m.one('try-again'))
  await m.draw()
  await m.pass(0)
  expect(m.one('error-state')).toBeUndefined()
  expect(m.one('workspace-add-agent')?.textContent).toBe('Add coord-1 to PB…')
})

const refusal = (status: number, code: string, detail: string) => new ApiError({ type: 'about:blank', title: 'x', status, code: code as never, detail, fix: 'Read it again.', retryable: false })
it.each([
  ['an approval refused for a key taken since', 'choose-approve', {}, { workspace_facts: { key_in_use: true } }, refusal(400, 'validation_failed', 'The workspace key PB is already used.'), 'PB is already used.'],
  ['an approval refused for its proposer’s connection changed since', 'choose-approve', {}, { workspace_facts: { key_in_use: false, join_changed: true } }, refusal(409, 'request_closed', 'It can no longer be approved.'), 'coord-1’s connection has changed.'],
  // A used key's denial has its reason ready.
  ['a denial refused for one withdrawn since', 'choose-deny', { workspace_facts: { key_in_use: true } }, { state: 'withdrawn', may_approve: undefined }, refusal(409, 'request_closed', 'PA-P1 was withdrawn.'), 'withdrawn'],
])('together, %s: its card is read again and says so with no Approve, and the others can still be sent', async (_, answer, was, now, error, says) => {
  reads = { 'PA-P1': proposal(was as Partial<ProposalView>), 'PA-P2': proposal({ key: 'PA-P2', body: { key: 'PC', name: 'Project C', admin: 'lead' } as never, what: 'Create the workspace PC, Project C' }) }
  post = async () => {
    reads['PA-P1'] = proposal(now as Partial<ProposalView>)
    throw error
  }
  const items = [{ kind: 'proposal', id: 'PA-P1' }, { kind: 'proposal', id: 'PA-P2' }]
  const m = await mount(() => <ApproveTab {...({ queue: { items: [] }, source: { loading: false } } as object as Parameters<typeof ApproveTab>[0])} now={2} batch={items as never} onBatchDone={() => {}} />)
  const [first, second] = m.all('proposal-card')
  const approve = (card: HTMLElement) => m.all('choose-approve', card)[0] as HTMLButtonElement | undefined
  await m.click(m.all(answer, first)[0])
  await m.click(m.one('send'))
  await m.pass(10_000)
  expect(first.textContent).toContain('Refused; nothing changed.')
  expect(['proposal-key-used', 'proposal-join-changed'].flatMap((id) => m.all(id, first)).map((x) => x.textContent).join() + first.dataset.state).toContain(says)
  expect(approve(first)?.disabled ?? true).toBe(true)
  // Its answer, which can't be sent again, holds up no other card's.
  await m.click(approve(second))
  expect((m.one('send') as HTMLButtonElement).disabled).toBe(false)
})

it('together, a refusal takes no choice made on another card, and what was done is not sent again', async () => {
  const at = (n: number) => `PA-P${n}`
  reads = Object.fromEntries([1, 2, 3, 4].map((n) => [at(n), proposal({ key: at(n), body: { key: `W${n}`, name: `Shop ${n}`, admin: 'lead' } as never })]))
  const sent: string[] = []
  // The first two go: the first's key was taken since, the second is made.
  vi.mocked(api.POST).mockImplementation((async (_: string, o: { params?: { path?: { key?: string } }; body: { proposal?: string; reason?: string } }) => {
    const key = o.body.proposal ?? o.params!.path!.key!
    sent.push(o.body.reason ? `${key} denied: ${o.body.reason}` : `${key} approved`)
    if (key !== at(1)) return ok({})
    reads[key] = proposal({ ...reads[key], workspace_facts: { key_in_use: true } })
    throw refusal(400, 'validation_failed', 'The workspace key W1 is already used.')
  }) as never)
  // The refused card is read again after both; that read is held until the others have been chosen on.
  let land = () => {}
  const held = new Promise<void>((r) => (land = r))
  const get = vi.mocked(api.GET).getMockImplementation() as unknown as (path: string, o: unknown) => Promise<unknown>
  const items = [1, 2, 3, 4].map((n) => ({ kind: 'proposal', id: at(n) }))
  const m = await mount(() => <ApproveTab {...({ queue: { items: [] }, source: { loading: false } } as object as Parameters<typeof ApproveTab>[0])} now={2} batch={items as never} onBatchDone={() => {}} />)
  const card = (n: number) => m.all('proposal-card')[n - 1]
  const press = (n: number, id: string) => m.click(m.all(id, card(n))[0])
  vi.mocked(api.GET).mockImplementation((async (path: string, o: unknown) => (sent.length === 2 && (await held), get(path, o))) as never)
  await press(1, 'choose-approve')
  await press(2, 'choose-approve')
  await m.click(m.one('send'))
  await m.pass(10_000)
  expect(sent).toEqual(['PA-P1 approved', 'PA-P2 approved'])
  expect(m.all('proposal-key-used', card(1))).toHaveLength(0)
  await press(3, 'choose-approve')
  await press(4, 'choose-deny')
  const why = m.all('deny-reason', card(4))[0] as HTMLTextAreaElement
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(why, 'Not now.')
    why.dispatchEvent(new Event('input', { bubbles: true }))
  })
  await act(async () => land())
  await m.pass(0)
  expect(m.all('proposal-key-used', card(1))).toHaveLength(1)
  await m.click(m.one('send'))
  await m.pass(10_000)
  expect(sent.slice(2)).toEqual(['PA-P3 approved', 'PA-P4 denied: Not now.'])
})

it('together, an approval refused as its words were redacted meanwhile shows them no longer, and is not sent with the others again', async () => {
  const ask = { operation: 'lint_allow.add', params: { ws: 'PA' }, what: 'Allow a text past email', workspace_facts: undefined } as Partial<ProposalView>
  const text = (pattern: string) => proposal({ ...ask, body: { kind: 'literal', pattern, reason: 'A customer', rule: 'email' } as never })
  reads = { 'PA-P1': text('rosa.quill@customer.example'), 'PA-P2': proposal({ key: 'PA-P2' }) }
  post = async () => {
    reads['PA-P1'] = text('redacted by lead, 2 Jan: an address')
    return { error: refusal(422, 'proposal_mismatch', 'PA-P1’s text was redacted after it was proposed, so it can no longer be approved.').problem, response: new Response(null, { status: 422 }) }
  }
  const items = [{ kind: 'proposal', id: 'PA-P1' }, { kind: 'proposal', id: 'PA-P2' }]
  const m = await mount(() => <ApproveTab {...({ queue: { items: [] }, source: { loading: false } } as object as Parameters<typeof ApproveTab>[0])} now={2} batch={items as never} onBatchDone={() => {}} />)
  const [first] = m.all('proposal-card')
  expect(first.textContent).toContain('rosa.quill')
  await m.click(m.all('choose-approve', first)[0])
  await m.click(m.one('send'))
  await m.pass(10_000)
  expect(first.textContent).toContain('it can no longer be approved')
  expect(first.textContent).not.toContain('rosa.quill')
  expect(first.textContent).toContain('redacted by lead')
  expect((m.one('send') as HTMLButtonElement).disabled).toBe(true)
})
