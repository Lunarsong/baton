// @vitest-environment jsdom
// A request's page that was open before its text was redacted (BAT-329): it
// reads the request again and turns to Deny, the answer that is left, but
// not under an approval on its way.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { createMemoryRouter, RouterProvider } from 'react-router'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { api } from '../../api/client'
import { redactionHeard } from '../../lib/redacted'
import { ToastProvider } from '../../ui/Toast'
import { ProposalPage } from '../Proposal'

vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ access: 'admin', roles: [] }), isAdmin: () => true }
  return { ...((await orig()) as object), useSession: () => session, useMe: () => session.me }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })

const ONLY = 'Its text was redacted after it was proposed, so it can only be denied.'
const asked = {
  key: 'PA-P3', operation: 'lint_allow.add', params: { ws: 'PA' }, what: 'Allow a text past the lint rule email', body: { rule: 'email', kind: 'literal', pattern: 'rosa.quill@customer.example', reason: 'Receipts' },
  body_hash: 'ab', reason: 'The notes name it.', state: 'pending', may_approve: true, proposed: { at: 1, by: { handle: 'coord-1', kind: 'agent' } }, expires_at: 9e15, version: 1,
}
const redacted = { ...asked, redacted: true, body: { ...asked.body, pattern: 'redacted by lead, 2 Jan: an address' } }
let now: object = asked
let close = () => {}
beforeEach(async () => {
  vi.useFakeTimers()
  now = asked
  vi.spyOn(api, 'GET').mockImplementation((async (path: string) => (path === '/v1/proposals/{key}' ? { data: { proposal: now }, response: new Response() } : new Promise(() => {}))) as never)
  const host = document.body.appendChild(document.createElement('div'))
  const root = createRoot(host)
  const router = createMemoryRouter([{ path: '/p/:key', element: <ProposalPage /> }], { initialEntries: ['/p/PA-P3'] })
  await act(async () => root.render(<ToastProvider><RouterProvider router={router} /></ToastProvider>))
  await act(async () => {})
  close = () => {
    act(() => root.unmount())
    host.remove()
  }
})
afterEach(() => {
  close()
  vi.useRealTimers()
  vi.restoreAllMocks()
})
const q = (id: string) => document.querySelector(`[data-testid="${id}"]`)
const button = (name: string) => [...q('proposal-send-bar')!.querySelectorAll('button')].find((b) => b.textContent === name)
const heard = async (id: string) => {
  now = redacted
  await act(async () => redactionHeard([id]))
  await act(async () => {})
}

it("turns to Deny as its page hears of the redaction, and moves nobody's cursor", async () => {
  expect(button('Approve')).toBeDefined()
  await heard('r1')
  expect(q('proposal-cannot-approve')?.textContent).toBe(ONLY)
  expect(document.body.textContent).not.toContain('quill')
  expect([button('Approve'), button('Don’t deny')]).toEqual([undefined, undefined])
  expect(button('Deny')).toBeDefined()
  expect(q('deny-reason')).not.toBeNull()
  expect(document.activeElement).toBe(document.body)
})

it('leaves an approval on its way as it is, and turns to Deny once that is undone', async () => {
  await act(async () => button('Approve')!.click())
  expect(button('Undo')).toBeDefined()
  await heard('r2')
  expect(q('deny-reason')).toBeNull()
  await act(async () => button('Undo')!.click())
  await act(async () => {})
  expect(q('deny-reason')).not.toBeNull()
  expect(button('Approve')).toBeUndefined()
})
