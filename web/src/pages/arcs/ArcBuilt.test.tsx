// @vitest-environment jsdom
// The call of a project whose every ticket is closed while it is being built
// (BAT-283): who has which button, one press sends the move, and one who may
// not make it reads who can.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import { ToastProvider } from '../../ui/Toast'
import { ArcCall } from './ArcActions'

const who = vi.hoisted(() => ({ access: 'member', arcs: 'none', roles: [] as string[] }))
vi.mock('../../api/client', async (orig) => {
  const never = () => new Promise(() => {})
  return { ...((await orig()) as object), call: (f: () => unknown) => f(), api: { GET: never, POST: never } }
})
vi.mock('../../session', async (orig) => {
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => who, isAdmin: () => false }
  return { ...((await orig()) as object), useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute('open', '')
  }
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute('open')
  }
})
afterEach(() => document.body.replaceChildren())

const wf = {
  initial: 'idea',
  states: [
    { name: 'idea', category: 'backlog', label: 'Idea' },
    { name: 'shaping', category: 'active', label: 'Shaping' },
    { name: 'plan-review', category: 'review', label: 'Plan review', approvers: 'arcs' },
    { name: 'building', category: 'active', label: 'Building' },
    { name: 'checking', category: 'review', label: 'Checking', approvers: 'arcs' },
  ],
  transitions: [
    { from: ['building'], to: 'checking' },
    { from: ['building'], to: 'shaping', guards: { human_only: true, requires_reason: true } },
  ],
}
const checking = { to: 'checking', label: 'Checking', done: false, edit: false, roles: [] as string[] }

async function draw(as: typeof who, canWrite = true, move = checking, holder?: string) {
  Object.assign(who, as)
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const send = vi.fn()
  const p = { t: { key: 'PA-1', type: 'arc', state: 'building', category: 'active', version: 3 }, ws: 'PA', wf, canWrite, onMove: () => {}, built: { move, send, busy: false, holder } } as unknown as Parameters<typeof ArcCall>[0]
  await act(async () => root.render(<MemoryRouter><ToastProvider><ArcCall {...p} /></ToastProvider></MemoryRouter>))
  const at = (id: string) => host.querySelector<HTMLElement>(`[data-testid="${id}"]`)
  return { send, at, buttons: () => [...host.querySelectorAll('button')].map((b) => b.textContent!.trim()), line: () => at('arc-call-line')!.textContent }
}

it('one at the edit level may send it back or move it on, and one press sends the move', async () => {
  const c = await draw({ access: 'member', arcs: 'edit', roles: [] })
  expect(c.at('arc-call')!.querySelector('h2')!.textContent).toBe('Every ticket is closed')
  expect(c.buttons()).toEqual(['Send back to shaping…', 'Move to Checking'])
  expect(c.line()).toBe('Move it to Checking, where its outcome is accepted or sent back.')
  await act(async () => c.at('arc-built-move')!.click())
  expect(c.send).toHaveBeenCalledTimes(1)
  expect(document.querySelector('[data-testid="arc-move-dialog"]')).toBeNull()
  await act(async () => c.at('arc-send-back')!.click())
  expect(document.querySelector('[data-testid="arc-move-dialog"]')!.textContent).toContain('Send PA-1 back to shaping?')
  expect(c.send).toHaveBeenCalledTimes(1)
})

it('while someone else holds it, says whose claim the move ends, to one who may make it', async () => {
  let c = await draw({ access: 'member', arcs: 'edit', roles: [] }, true, checking, 'plan-1')
  expect(c.buttons()).toEqual(['Send back to shaping…', 'Move to Checking'])
  expect(c.line()).toBe('Move it to Checking, where its outcome is accepted or sent back. This ends plan-1’s claim.')
  for (const [holder, access] of [['plan-1', 'viewer'], ['lead', 'member']] as const) {
    c = await draw({ access, arcs: 'none', roles: [] }, access === 'member', checking, holder)
    expect(c.line(), `${holder} holds it`).not.toContain('claim')
  }
})

it('one who may write, below the edit level, moves it on and is offered no way back', async () => {
  const c = await draw({ access: 'member', arcs: 'none', roles: [] })
  expect(c.buttons()).toEqual(['Move to Checking'])
  expect(c.line()).toBe('Move it to Checking, where its outcome is accepted or sent back.')
})

it('one who may not make the move reads who can, with no button for it', async () => {
  let c = await draw({ access: 'viewer', arcs: 'none', roles: [] }, false)
  expect(c.buttons()).toEqual([])
  expect(c.line()).toBe('Anyone who can write here moves it to Checking, where its outcome is accepted or sent back.')
  c = await draw({ access: 'member', arcs: 'propose', roles: [] }, true, { ...checking, edit: true })
  expect(c.buttons()).toEqual([])
  expect(c.line()).toMatch(/^A person at the projects permission’s edit level moves it to Checking/)
  c = await draw({ access: 'member', arcs: 'edit', roles: ['design'] }, true, { ...checking, roles: ['release'] })
  expect(c.buttons()).toEqual(['Send back to shaping…'])
  c = await draw({ access: 'member', arcs: 'none', roles: ['release'] }, true, { ...checking, roles: ['release'] })
  expect(c.buttons()).toEqual(['Move to Checking'])
})
