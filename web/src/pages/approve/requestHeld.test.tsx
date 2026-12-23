// @vitest-environment jsdom
// A connection request answered, and its page left while the answer counts
// (BAT-217): undone from another page, the request's page opens with the
// code typed from the device, the answer and its reason, as they were.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { expect, it, vi } from 'vitest'
import type { EnrolmentRequestView } from '../../api/types'
import { sessionOver } from '../../lib/heldSend'
import { ToastProvider } from '../../ui/Toast'
import { ApprovePage } from '../Approve'

vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), useConfig: () => ({}), useMembers: () => ({}) }))
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human', operator: true }, memberships: [] }, isAdmin: () => true, membership: () => ({ access: 'admin', roles: ['owner'] }) }
  return { ...((await orig()) as object), useSession: () => session, useMe: () => session.me }
})
const h = vi.hoisted(() => ({ sent: 0 }))
const v = {
  id: 'er_01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  state: 'pending',
  agent: 'coord-1',
  new_agent: true,
  agent_exists: false,
  agent_connections: [],
  host_label: 'box-k',
  label_in_use: false,
  install_id: '01JA6Z3E4M7Q8R2S5T6V7W8X9Y',
  client_address: '198.51.100.7',
  address_seen: false,
  client_version: '1.0.3',
  workspaces: [{ workspace: 'PA', role: 'coordinator' }],
  scopes: ['read', 'write'],
  requested_at: 1,
  expires_at: 9e15,
  version: 1,
} as unknown as EnrolmentRequestView
vi.mock('./requests', async (orig) => ({ ...((await orig()) as object), getRequest: async () => v, denyRequest: async () => void h.sent++ }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
Element.prototype.scrollIntoView = () => {}
vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })

it('undone from another page, its page has the code, the choice and the reason again', async () => {
  const el = document.createElement('div')
  document.body.append(el)
  const root = createRoot(el)
  const draw = (here: boolean) => act(async () => root.render(<MemoryRouter initialEntries={[`/approve/${v.id}`]}><ToastProvider>{here && <Routes><Route path="/approve/:id" element={<ApprovePage />} /></Routes>}</ToastProvider></MemoryRouter>))
  const q = <T extends HTMLElement>(id: string) => el.querySelector<T>(`[data-testid="${id}"]`)
  const type = (x: HTMLElement | null, words: string) =>
    act(async () => {
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(x), 'value')!.set!.call(x, words)
      x!.dispatchEvent(new Event('input', { bubbles: true }))
    })
  const button = (words: RegExp) => [...el.querySelectorAll<HTMLElement>('button, input[type="radio"]')].find((x) => words.test(x.textContent || x.getAttribute('value') || ''))
  await draw(true)
  await type(q('card-code'), 'WDJB-MJHT')
  await act(async () => button(/^deny/i)!.click())
  await type(el.querySelector('textarea'), 'Not one of ours.')
  await act(async () => q('send')!.click())
  await draw(false)
  expect(q('held-words')!.textContent).toBe('Sending your denial of box-k’s connection request, in 10 s.')
  await act(async () => q('held-undo')!.click())
  expect(q('held-back')!.getAttribute('href')).toBe(`/approve/${v.id}`)
  await draw(true)
  expect(el.querySelector('textarea')!.value).toBe('Not one of ours.')
  await act(async () => button(/don.t deny/i)!.click())
  expect(q<HTMLInputElement>('card-code')!.value).toBe('WDJB-MJHT')
  expect(h.sent).toBe(0)
  act(() => root.unmount())
  sessionOver()
})
