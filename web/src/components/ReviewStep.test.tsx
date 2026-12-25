// @vitest-environment jsdom
// The review step after Approve (R212 items 1 and 2): one read of the
// Approve list per Approve, the list's order read when the step opens so
// Next is the approval after the reviewed ticket (slice-2c-plan.md:302),
// and the next ticket's read started as soon as the move is made. The step
// runs through the real session and client, against a fetch that answers
// as the server does.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'

const server = vi.hoisted(() => {
  const state: {
    seen: { method: string; url: string }[]
    approvals: string[]
    holding: boolean
    held: (() => void)[]
  } = { seen: [], approvals: [], holding: false, held: [] }
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': status < 400 ? 'application/json' : 'application/problem+json' } })
  const answer = (path: string): Response => {
    if (path === '/v1/auth/session') return json({ csrf_token: 'csrf', memberships: [], person: { handle: 'lead', display_name: 'Lead', version: 1 }, session: { id: 's_1' } })
    if (path === '/v1/needs') {
      const rows = state.approvals.map((k) => ({ kind: 'approval', ticket: k, what: `Title of ${k}`, workspace: 'PA' }))
      return json({ sections: [{ section: 'approve', count: rows.length, more: 0, rows }] })
    }
    const t = /^\/v1\/tickets\/([A-Z]+-\d+)$/.exec(path)
    if (t) return json({ ticket: { key: t[1], title: `Title of ${t[1]}`, state: 'review' }, next_transitions: [] })
    return json({ type: 'about:blank', title: 'Not found', status: 404, code: 'not_found', detail: path, fix: '', retryable: false }, 404)
  }
  // The client is made when its module loads, with the fetch there then.
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const r = input instanceof Request ? input : new Request(String(input), init)
    const u = new URL(r.url)
    state.seen.push({ method: r.method, url: u.pathname + u.search })
    if (state.holding && u.pathname === '/v1/needs') return new Promise<Response>((resolve) => state.held.push(() => resolve(answer(u.pathname))))
    return answer(u.pathname)
  }) as typeof fetch
  return state
})

import { clearCache } from '../api/useApi'
import { SessionProvider, useSession } from '../session'
import { ToastProvider } from '../ui/Toast'
import { doneWords, owedName, useReviewParts, type ReviewDone, type ReviewOpen } from './ReviewStep'

describe('doneWords', () => {
  it('says where the move took the ticket by the state’s label (BAT-75)', () => {
    const label = (st: string) => ({ approved: 'Approved', 'in-review': 'In review' })[st] ?? st
    expect(doneWords('PA-7', { outcome: 'approved', to: 'approved', label: 'approve' }, label)).toBe('Approved · PA-7 moved to Approved.')
    expect(doneWords('PA-7', { outcome: 'rejected', to: 'in-review', label: 'reject' }, label)).toBe('Rejected · PA-7 moved back to In review, with your reason.')
  })
})

describe('owedName', () => {
  const cur = (state: string, addressees?: string[]) => ({ decisions: { decisions: [{ key: 'PA-D7', state, addressees }] } }) as unknown as Parameters<typeof owedName>[1]
  const w = { kind: 'decision' as const, target: 'PA-D7', owed_by: 'lead' }

  it('names each an open decision asks, from the view’s brief (R406)', () => {
    expect(owedName(w, cur('open', ['lead', 'role:designer', 'any_human']))).toBe('lead, role designer and any person')
  })
  it('keeps the wait’s party otherwise', () => {
    expect(owedName(w, cur('open', ['lead']))).toBe('lead')
    expect(owedName(w, cur('answered', ['lead', 'role:designer']))).toBe('lead')
    expect(owedName(w, { decisions: { decisions: null } } as unknown as Parameters<typeof owedName>[1])).toBe('lead')
    expect(owedName({ kind: 'role', target: 'PA-D7', owed_by: 'role:reviewer' }, cur('open', ['lead', 'role:designer']))).toBe('role reviewer')
  })
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const open: ReviewOpen = { key: 'PA-2', from: 'needs' }
const approved: ReviewDone = { outcome: 'approved', to: 'done', label: 'Approve' }

function Step({ done }: { done?: ReviewDone }) {
  const p = useReviewParts({ open, busy: false, done, onSend: () => {}, onClose: () => {} })
  return <div>{p.body}</div>
}

function Gate({ done }: { done?: ReviewDone }) {
  const { status } = useSession()
  return status === 'in' ? <Step done={done} /> : null
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup.reverse()) c()
  cleanup = []
  server.seen = []
  server.holding = false
  server.held = []
  clearCache()
  document.body.innerHTML = ''
})

/** Lets the stubbed requests answer and React render. */
async function settle() {
  for (let i = 0; i < 6; i++) await act(async () => await new Promise((r) => setTimeout(r, 0)))
}

function tree(done?: ReviewDone) {
  return (
    <MemoryRouter initialEntries={['/t/PA-2?review&from=needs']}>
      <ToastProvider>
        <SessionProvider>
          <Gate done={done} />
        </SessionProvider>
      </ToastProvider>
    </MemoryRouter>
  )
}

/** The step open on PA-2 with PA-1, PA-2 and PA-3 to approve, in that order. */
async function openStep(): Promise<{ host: HTMLElement; root: Root }> {
  server.approvals = ['PA-1', 'PA-2', 'PA-3']
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () => root.render(tree()))
  await settle()
  cleanup.push(() => act(() => root.unmount()))
  return { host, root }
}

/** Approve is made: PA-2 leaves the list, and the step shows its done body. */
async function approve(root: Root, left: string[]): Promise<number> {
  const mark = server.seen.length
  server.approvals = left
  await act(async () => root.render(tree(approved)))
  return mark
}

const approveReads = (from: number) => server.seen.slice(from).filter((r) => r.method === 'GET' && r.url.startsWith('/v1/needs?') && r.url.includes('section=approve'))
const ticketReads = (from: number, key: string) => server.seen.slice(from).filter((r) => r.method === 'GET' && r.url.startsWith(`/v1/tickets/${key}?`))

describe('the review step after Approve (R212 items 1 and 2)', () => {
  it('reads the Approve list once per Approve', async () => {
    const { root } = await openStep()
    const mark = await approve(root, ['PA-1', 'PA-3'])
    await settle()
    expect(approveReads(mark)).toHaveLength(1)
  })

  it('offers as Next the approval after the reviewed ticket, in the order the list had when the step opened', async () => {
    const { host, root } = await openStep()
    await approve(root, ['PA-1', 'PA-3'])
    await settle()
    const next = host.querySelector<HTMLAnchorElement>('[data-testid="review-next"]')
    expect(next?.textContent).toContain('Next: PA-3')
    expect(next?.textContent).toContain('1 more to approve')
  })

  it('starts the next ticket’s read as soon as the move is made, before the list read ends or Next is pressed', async () => {
    const { host, root } = await openStep()
    server.holding = true
    const mark = await approve(root, ['PA-1', 'PA-3'])
    await settle()
    // The list read after the move is still waiting: no Next is drawn yet.
    expect(server.held.length).toBeGreaterThan(0)
    expect(host.querySelector('[data-testid="review-next"]')).toBeNull()
    expect(ticketReads(mark, 'PA-3')).toHaveLength(1)
    server.holding = false
    for (const h of server.held) h()
    await settle()
    expect(host.querySelector('[data-testid="review-next"]')?.textContent).toContain('PA-3')
    // The guess was right: the ticket is not read again.
    expect(ticketReads(mark, 'PA-3')).toHaveLength(1)
  })

  it('reads the true next ticket too when the list read after the move differs from the guess', async () => {
    const { host, root } = await openStep()
    // PA-9 arrived after the step opened: Next is PA-9, not the guessed PA-3.
    const mark = await approve(root, ['PA-1', 'PA-9', 'PA-3'])
    await settle()
    expect(host.querySelector('[data-testid="review-next"]')?.textContent).toContain('PA-9')
    expect(ticketReads(mark, 'PA-3')).toHaveLength(1)
    expect(ticketReads(mark, 'PA-9')).toHaveLength(1)
  })
})
