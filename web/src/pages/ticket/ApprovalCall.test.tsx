// @vitest-environment jsdom
// The approval call for one asked to weigh in (R406 part 4): drawn as the
// weigh-in card though they may make no approving edge (moves undefined),
// and nothing for anyone else such; Cmd or Ctrl+Enter in the card sends the
// leaning.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, networkProblem } from '../../api/client'
import type { CurrentApproval, WaitBrief } from '../../api/types'
import type { ApprovalMoves } from '../../lib/approvalCall'
import { approvalMoves } from '../../lib/approvalCall'
import { basic } from '../../lib/fixtures.test-util'
import { configTargets } from '../../lib/workflow'
import { ApprovalCall, backWords, reviewWords } from './ApprovalCall'

const post = vi.fn(async (..._a: unknown[]) => ({ data: { ticket: 'PA-1', lean: 'approve' } }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, call: async (f: () => Promise<{ data: unknown }>) => (await f()).data, api: { POST: (...a: unknown[]) => post(...a), GET: async () => ({ data: {} }) } }
})
const keys: (string | null)[] = []
const wait = {
  wait: {
    id: 'w_1',
    owed_by: { party: 'role:owner', parties: ['role:owner'], actors: [] },
    shared: [{ to: 'dee', level: 'weigh_in', by: 'lead', at: 1 }],
    leanings: [],
  },
}
vi.mock('../../api/useApi', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return {
    ...real,
    useApi: (key: string | null) => {
      keys.push(key)
      return { data: key ? wait : undefined, reload: async () => {} }
    },
  }
})
vi.mock('../../api/queries', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  return { ...real, useMembers: () => ({ data: { members: [] } }) }
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
let root: Root | undefined
afterEach(() => {
  act(() => root?.unmount())
  document.body.innerHTML = ''
  post.mockClear()
  keys.length = 0
})

const brief = { id: 'w_1', kind: 'approval', target: 'awaiting-approval', state: 'open' } as unknown as WaitBrief

function mount(handle: string, moves?: ApprovalMoves, approval?: CurrentApproval, onChanged?: () => void) {
  const host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() => root!.render(<ApprovalCall moves={moves} wait={brief} approval={approval} now={0} onReview={() => {}} onChanged={onChanged} ticketKey="PA-1" viewer={{ handle, roles: ['designer'] }} />))
  return host
}
// An approving edge any person may make, so dee has a move.
const anyone = { state: 'awaiting-approval', approve: { to: 'approved' }, primary: { to: 'approved' }, others: [] } as unknown as ApprovalMoves

describe('ApprovalCall for one asked to weigh in', () => {
  it('is the weigh-in card for one asked to weigh in', () => {
    const host = mount('dee')
    expect(host.querySelector('[data-testid="approval-weigh"]')).not.toBeNull()
    expect(host.querySelector('[data-testid="approval-call"]')).toBeNull()
  })

  it('sends the leaning on Cmd+Enter in the weigh-in card', async () => {
    const host = mount('dee', anyone)
    act(() => (host.querySelector('[data-testid="approval-lean-approve"]') as HTMLButtonElement).click())
    const line = host.querySelector<HTMLTextAreaElement>('[data-testid="approval-lean-line"]')!
    await act(async () => void line.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, bubbles: true, cancelable: true })))
    expect(post).toHaveBeenCalledTimes(1)
    expect(post.mock.calls[0]![0]).toBe('/v1/tickets/{key}/approval/lean')
    expect((post.mock.calls[0]![1] as { body: { lean: string } }).body.lean).toBe('approve')
    expect(host.querySelector('[data-testid="approval-lean-state"]')!.textContent).toBe('You lean approve. lead sees it with your name; change it until it is answered.')
  })

  it('draws nothing for one neither owing it nor asked to weigh in', () => {
    const host = mount('omar')
    expect(host.innerHTML).toBe('')
  })
})

describe('ApprovalCall from the ticket view', () => {
  // The view's approval part, as ticket.get carries it: dee asked to weigh in.
  const part = { wait: 'w_1', owed_by: { party: 'role:owner', parties: ['role:owner'], actors: [] }, shared: [{ to: 'dee', level: 'weigh_in', by: 'lead', at: 1 }], leanings: [] } as unknown as CurrentApproval

  it('reads no wait.get when the ticket view carries the approval', () => {
    const host = mount('dee', undefined, part)
    expect(host.querySelector('[data-testid="approval-weigh"]')).not.toBeNull()
    expect(keys.filter(Boolean)).toEqual([])
  })

  it('reads the wait whole when the view carries another wait or none', () => {
    mount('dee', undefined, { ...part, wait: 'w_2' })
    expect(keys.filter(Boolean)).toContain('wait.get:PA-1:w_1')
  })

  it('reads the ticket again after a leaning', async () => {
    const changed = vi.fn()
    const host = mount('dee', undefined, part, changed)
    act(() => (host.querySelector('[data-testid="approval-lean-approve"]') as HTMLButtonElement).click())
    const line = host.querySelector<HTMLTextAreaElement>('[data-testid="approval-lean-line"]')!
    await act(async () => void line.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, bubbles: true, cancelable: true })))
    expect(post).toHaveBeenCalledTimes(1)
    expect(changed).toHaveBeenCalledTimes(1)
  })
})

describe('a weigh-in saved on an approval (BAT-209)', () => {
  const asked = (leanings: unknown[] = []) => ({ wait: 'w_1', owed_by: { party: 'role:owner', parties: ['role:owner'], actors: [] }, shared: [{ to: 'dee', level: 'weigh_in', by: 'lead', at: 1 }], leanings }) as unknown as CurrentApproval
  const saved = asked([{ by: 'dee', lean: 'approve', line: 'The totals match.', at: 2 }])
  const q = <T extends HTMLElement>(host: HTMLElement, id: string) => host.querySelector<T>(`[data-testid="approval-lean-${id}"]`)
  const press = (host: HTMLElement, id: string) => act(async () => q<HTMLButtonElement>(host, id)!.click())
  const write = (host: HTMLElement, text: string) =>
    act(() => {
      const el = q<HTMLTextAreaElement>(host, 'line')!
      Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(el, text)
      el.dispatchEvent(new Event('input', { bubbles: true }))
    })
  const sends = (host: HTMLElement) => !q<HTMLButtonElement>(host, 'send')!.disabled
  const says = (host: HTMLElement) => q(host, 'state')!.textContent
  const bodies = () => post.mock.calls.map((c) => (c[1] as { body: { lean: string; line?: string; idempotency_key: string } }).body)

  it('shows the saved leaning with its line and Change; Send waits until it differs', async () => {
    const host = mount('dee', undefined, saved)
    expect(says(host)).toBe('You lean approve. lead sees it with your name; change it until it is answered.')
    expect(q<HTMLTextAreaElement>(host, 'line')!.value).toBe('The totals match.')
    expect(q<HTMLTextAreaElement>(host, 'line')!.disabled).toBe(true)
    expect(q(host, 'approve')!.getAttribute('aria-pressed')).toBe('true')
    expect(sends(host)).toBe(false)
    await press(host, 'change')
    expect(q(host, 'change')).toBeNull()
    expect(sends(host)).toBe(false)
    write(host, 'The totals match, refunds too.')
    expect(says(host)).toBe('You lean approve. Your new reason isn’t sent yet; lead still sees the old one.')
    expect(sends(host)).toBe(true)
    write(host, 'The totals match.')
    expect(sends(host)).toBe(false)
  })

  it('once sent it is the saved one: Cmd+Enter again sends nothing', async () => {
    const host = mount('dee', undefined, asked())
    await press(host, 'send_back')
    write(host, 'The codes differ.')
    await press(host, 'send')
    const again = () => act(async () => void q(host, 'line')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, bubbles: true, cancelable: true })))
    await again()
    await again()
    expect(bodies().map((b) => [b.lean, b.line])).toEqual([['send_back', 'The codes differ.']])
    expect(says(host)).toBe('You lean send back. lead sees it with your name; change it until it is answered.')
    expect(q(host, 'change')).not.toBeNull()
    expect(sends(host)).toBe(false)
  })

  it('sent again after a lost reply it keeps its key', async () => {
    const host = mount('dee', undefined, asked())
    await press(host, 'approve')
    post.mockRejectedValueOnce(new ApiError(networkProblem(new Error('offline'))))
    await press(host, 'send')
    expect(sends(host)).toBe(true)
    await press(host, 'send')
    expect(bodies()).toHaveLength(2)
    expect(bodies()[1]).toEqual(bodies()[0])
  })

  it('says Already sent when the server had it already', async () => {
    const host = mount('dee', undefined, asked())
    await press(host, 'approve')
    post.mockResolvedValueOnce({ data: { unchanged: true } } as never)
    await press(host, 'send')
    expect(says(host)).toBe('Already sent: you lean approve. lead sees it with your name.')
  })
})

describe('ApprovalCall when Approve is open to agents (ui_approve_forward)', () => {
  const opened = structuredClone(basic)
  for (const e of opened.workflow.transitions ?? []) if (e.label === 'approve') e.guards = { ...(e.guards ?? {}), human_only: false }
  const targets = configTargets(opened, 'awaiting-approval')

  function draw(moves: ApprovalMoves | undefined, onReview: (rejectTo?: string) => void) {
    const host = document.createElement('div')
    document.body.append(host)
    root = createRoot(host)
    act(() => root!.render(<ApprovalCall moves={moves} wait={brief} now={0} onReview={onReview} ticketKey="PA-1" viewer={{ handle: 'lead', roles: ['owner'] }} />))
    return host
  }

  it('draws Review and approve as the one blue button, and Reject… beside it, which opens the review step on the move back', () => {
    const onReview = vi.fn()
    const host = draw(approvalMoves(opened, 'awaiting-approval', targets, { human: true, access: 'admin', roles: ['owner'] }), onReview)
    const review = host.querySelector<HTMLButtonElement>('[data-testid="approval-review"]')!
    expect(review.textContent).toBe('Review and approve')
    expect(review.dataset.variant).toBe('primary')
    expect(review.dataset.to).toBe('approved')
    const back = host.querySelector<HTMLButtonElement>('[data-testid="approval-send-back"]')!
    expect(back.textContent).toBe('Reject…')
    expect(back.dataset.variant).not.toBe('primary')
    expect(host.querySelectorAll('[data-variant="primary"]')).toHaveLength(1)
    act(() => back.click())
    expect(onReview).toHaveBeenLastCalledWith('in-review')
    act(() => review.click())
    expect(onReview).toHaveBeenLastCalledWith()
  })

  it('draws no blue button for one who may only send it back', () => {
    const roled = targets.map((t) => (t.to === 'approved' ? { ...t, roles: ['lead'] } : t))
    const host = draw(approvalMoves(opened, 'awaiting-approval', roled, { human: true, access: 'member', roles: ['owner'] }), () => {})
    expect(host.querySelector('[data-testid="approval-review"]')).toBeNull()
    expect(host.querySelectorAll('[data-variant="primary"]')).toHaveLength(0)
    expect(host.querySelector('[data-testid="approval-send-back"]')?.textContent).toBe('Reject…')
    expect(host.querySelector('[data-testid="approval-line"]')?.textContent).toContain('Approve is for role lead.')
  })

  it('names a move back with no label Send back…, and a primary named otherwise by its name', () => {
    expect(backWords({})).toBe('Send back…')
    expect(backWords({ label: 'reject' })).toBe('Reject…')
    expect(reviewWords({})).toBe('Review and approve')
    expect(reviewWords({ label: 'Approve' })).toBe('Review and approve')
    expect(reviewWords({ label: 'sign off' })).toBe('Review and sign off')
  })
})
