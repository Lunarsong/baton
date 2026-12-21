// @vitest-environment jsdom
// The ticket's Approved by review banner (BAT-249): it names the reviewer
// and links the review, names no setter, and offers Send back only while
// the reader may send it back; Send back asks for a reason and moves the
// ticket by its send-back move, the one its approval names, not a people-only one forward.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Config } from '../../api/types'
import { ApprovedByReview, scopeWords } from './ApprovedByReview'

const post = vi.fn(async () => ({ data: {} }))
vi.mock('../../api/client', async (orig) => ({
  ...(await orig<typeof import('../../api/client')>()),
  api: { POST: (...a: unknown[]) => post(...(a as [])) },
  call: async (f: () => Promise<{ data: unknown }>) => (await f()).data,
}))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.setAttribute('open', '')
}
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.removeAttribute('open')
}

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
  post.mockClear()
})

const cfg = {
  approve_by_review: { on: true, types: ['task', 'bug'], priorities: ['normal', 'low'] },
  workflow: { states: [{ name: 'in-review', category: 'review' }, { name: 'approved', category: 'review' }, { name: 'done', category: 'done' }] },
} as unknown as Config
const approval = { by: 'review' as const, at: 1, review: 'e_01M8T2KQ', reviewer: { handle: 'rev-2', kind: 'agent' as const }, send_back: true, send_back_to: 'in-review' }

function mount(sendBack: boolean, onDone = vi.fn(), to: string | undefined = 'in-review') {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const targets = [
    { to: 'done', label: 'merge', needs: [] },
    { to: 'releasing', label: 'release', human_only: true, needs: [] },
    { to: 'in-review', label: 'send back', human_only: true, needs: ['reason'] },
  ]
  act(() => root.render(<ApprovedByReview ticket="PA-47" title="Round foreign balances" version={9} approval={{ ...approval, send_back: sendBack, send_back_to: to || undefined }} targets={targets} cfg={cfg} ws="PA" onDone={onDone} />))
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  return host
}

describe('Approved by review (BAT-249)', () => {
  it('names the reviewer and the review, the setting and its scope, and no setter', () => {
    const host = mount(true)
    expect(host.querySelector('p')?.textContent).toBe('Approved by rev-2’s review e_01M8T2KQ')
    expect(host.querySelector('[data-testid="approved-review-link"]')?.getAttribute('href')).toBe('#entry-e_01M8T2KQ')
    expect(host.textContent).toContain('rev-2 held no claim on this ticket. Approve by review is on in PA for task and bug tickets at normal and low priority. You can send it back until it is done.')
    expect(host.textContent).not.toMatch(/set by/)
  })

  it('offers Send back only while the reader may send it back', () => {
    expect(mount(false).querySelector('[data-testid="approved-send-back"]')).toBeNull()
  })

  it('Send back asks for a reason, then moves the ticket by its send-back move at the version read', async () => {
    const onDone = vi.fn()
    const host = mount(true, onDone)
    await act(async () => host.querySelector<HTMLElement>('[data-testid="approved-send-back"]')!.click())
    const input = document.querySelector<HTMLInputElement>('[data-testid="back-reason"]')!
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, 'Rounding drops a cent.')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => document.querySelector<HTMLElement>('[data-testid="back-confirm-go"]')!.click())
    expect(post).toHaveBeenCalledTimes(1)
    const [path, opts] = post.mock.calls[0] as unknown as [string, { params: { path: { key: string } }; body: Record<string, unknown> }]
    expect(path).toBe('/v1/tickets/{key}/transition')
    expect(opts.params.path.key).toBe('PA-47')
    expect(opts.body).toMatchObject({ to: 'in-review', expected_version: 9, reason: 'Rounding drops a cent.' })
    expect(onDone).toHaveBeenCalled()
  })

  it('sends nothing when the approval names no state to go back to', async () => {
    const before = post.mock.calls.length
    const host = mount(true, undefined, '')
    await act(async () => host.querySelector<HTMLElement>('[data-testid="approved-send-back"]')!.click())
    const input = document.querySelector<HTMLInputElement>('[data-testid="back-reason"]')!
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(input, 'Rounding drops a cent.')
      input.dispatchEvent(new Event('input', { bubbles: true }))
    })
    await act(async () => document.querySelector<HTMLElement>('[data-testid="back-confirm-go"]')!.click())
    expect(post).toHaveBeenCalledTimes(before)
    expect(document.querySelector('dialog')?.textContent).toContain('This ticket offers you no move back to review now.')
  })

  it('says the scope in words', () => {
    expect(scopeWords(undefined)).toBe('at normal and low priority')
    expect(scopeWords({ on: true })).toBe('')
    expect(scopeWords({ on: true, types: ['task'], priorities: ['low'] })).toBe('for task tickets at low priority')
  })
})
