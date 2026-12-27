// @vitest-environment jsdom
// Send back… or Accept outcome opened before the page has read who planned the
// project: its dialog says the planner, and their name once it is read, the
// reason typed meanwhile kept.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { beforeAll, beforeEach, expect, it, vi } from 'vitest'
import { ToastProvider } from '../../ui/Toast'
import { ArcCall } from './ArcActions'

const held = vi.hoisted(() => ({ come: (_: unknown) => {}, hold: undefined as unknown }))
vi.mock('../../api/client', async (orig) => {
  const GET = (path: string) => (path === '/v1/tickets/{key}/snapshot' ? held.hold : new Promise(() => {}))
  return { ...((await orig()) as object), call: (f: () => unknown) => f(), api: { GET, POST: () => new Promise(() => {}) } }
})
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ access: 'admin', arcs: 'edit', roles: [] }), isAdmin: () => true }
  return { ...((await orig()) as object), useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeEach(() => {
  held.hold = new Promise((r) => (held.come = r))
})
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})

const wf = {
  initial: 'idea',
  states: [
    { name: 'idea', category: 'backlog', label: 'Idea' },
    { name: 'shaping', category: 'active', label: 'Shaping' },
    { name: 'plan-review', category: 'review', label: 'Plan review', approvers: 'arcs' },
    { name: 'building', category: 'active', label: 'Building' },
    { name: 'checking', category: 'review', label: 'Checking', approvers: 'arcs' },
    { name: 'done', category: 'done', label: 'Done' },
  ],
  transitions: [
    { from: ['plan-review'], to: 'building' },
    { from: ['plan-review'], to: 'shaping', guards: { requires_reason: true } },
    { from: ['checking'], to: 'done' },
  ],
}

it('Send back… names the planner once the page has read who it is', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const p = { t: { key: 'PA-1', type: 'arc', state: 'plan-review', category: 'review', version: 3 }, ws: 'PA', wf, canWrite: true, onMove: () => {} } as unknown as Parameters<typeof ArcCall>[0]
  await act(async () => root.render(<MemoryRouter><ToastProvider><ArcCall {...p} /></ToastProvider></MemoryRouter>))
  await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="arc-send-back"]')!.click())
  const dialog = () => document.querySelector('[data-testid="arc-move-dialog"]')!
  expect(dialog().textContent).toContain('Send the plan back to the planner?')
  const reason = dialog().querySelector('textarea')!
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(reason, 'Split step 2.')
    reason.dispatchEvent(new Event('input', { bubbles: true }))
  })
  await act(async () => held.come({ claim: { last: { actor: 'plan-1', taken_at: 1 } } }))
  expect(dialog().textContent).toContain('Send the plan back to plan-1?')
  expect(dialog().textContent).toContain('PA-1 goes back to Shaping, with plan-1.')
  expect(dialog().querySelector('textarea')!.value).toBe('Split step 2.')
  act(() => root.unmount())
  host.remove()
})

it('Accept outcome names the planner once the page has read who it is', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const p = { t: { key: 'PA-2', type: 'arc', state: 'checking', category: 'review', version: 3 }, ws: 'PA', wf, canWrite: true, onMove: () => {} } as unknown as Parameters<typeof ArcCall>[0]
  await act(async () => root.render(<MemoryRouter><ToastProvider><ArcCall {...p} /></ToastProvider></MemoryRouter>))
  await act(async () => host.querySelector<HTMLButtonElement>('[data-testid="arc-approve"]')!.click())
  const dialog = () => document.querySelector('[data-testid="arc-move-dialog"]')!
  expect(dialog().textContent).toContain('The planner is free for other planner work.')
  await act(async () => held.come({ claim: { last: { actor: 'plan-1', taken_at: 1 } } }))
  expect(dialog().textContent).toContain('plan-1 is free for other planner work.')
  act(() => root.unmount())
  host.remove()
})
