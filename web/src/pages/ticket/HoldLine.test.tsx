// @vitest-environment jsdom
// The claim line of a quiet ticket (BAT-D121): its state by its name, a
// project's from the projects' workflow, and nothing of it once its hours
// are over and it stays, but on a project's page, while a person is asked to
// look at it (BAT-281).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ToastProvider } from '../../ui/Toast'
import { HoldLine, type HoldLineProps } from './HoldLine'

const NOW = new Date(2026, 11, 25, 14, 6).getTime()
const HOUR = 3_600_000
vi.mock('../../api/client', async (orig) => ({
  ...((await orig()) as Record<string, unknown>),
  call: read,
}))
const read = vi.hoisted(() => vi.fn())
read.mockImplementation(async () => ({ claim: { quiet: { since: NOW - 60_000, until: NOW - 60_000 + 4 * HOUR, actor: 'planner-1', asks: 'lead' }, last: { actor: 'planner-1', state: 'expired', ended_at: NOW - 60_000 } } }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let host: HTMLDivElement
beforeEach(() => (host = document.body.appendChild(document.createElement('div'))))
afterEach(() => host.remove())

it.each([
  ['its state by its name', 'PA-7', NOW, 'Quiet since 14:05: planner-1’s claim ran out, and it stays in Being shaped; you are asked to look at it at 18:05.'],
  ['nothing of it once its hours are over', 'PA-8', NOW + 5 * HOUR, 'Active, waiting on nothing. planner-1’s lease ran out 5 h ago.'],
  ['on its page that nobody has worked on it since', 'PA-10', NOW + 5 * HOUR, 'Quiet since 14:05: planner-1’s claim ran out, and nobody has worked on it since; you are asked to look at it.', true],
])('a quiet project’s line says %s', async (_, key, now, words, project = false) => {
  const t = { key, state: 'shaping', category: 'active', assignees: [], state_entered_at: NOW - HOUR } as unknown as HoldLineProps['t']
  const p = { t, me: 'lead', project, canWrite: false, members: [], roles: [], now, stateName: (k: string) => (k === 'shaping' ? 'Being shaped' : k), onHandoff: () => {} } as unknown as HoldLineProps
  await act(async () => createRoot(host).render(<ToastProvider><HoldLine {...p} /></ToastProvider>))
  expect(host.querySelector('[data-testid="hold-unheld-meta"]')?.textContent).toBe(words)
})

it('reads a quiet ticket’s claim again at each change of the ticket, which no claim’s event tells', async () => {
  const root = createRoot(host)
  const at = (seq: number) => {
    const t = { key: 'PA-9', state: 'shaping', category: 'active', assignees: [], state_entered_at: NOW - HOUR, changed: { seq } } as unknown as HoldLineProps['t']
    const p = { t, me: 'lead', canWrite: false, members: [], roles: [], now: NOW, stateName: (k: string) => k, onHandoff: () => {} } as unknown as HoldLineProps
    return act(async () => root.render(<ToastProvider><HoldLine {...p} /></ToastProvider>))
  }
  await at(1)
  read.mockClear()
  await at(1)
  expect(read).not.toHaveBeenCalled()
  await at(2)
  expect(read).toHaveBeenCalledTimes(1)
})
