// @vitest-environment jsdom
// How it is going's Quiet badge on the arc page (R410): it counts its days
// from the rollup's last_at, the newest change on the arc or a direct child,
// so it says how long nothing changed on the arc or its tickets.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { expect, it, vi } from 'vitest'
import { ArcGoing } from './ArcPage'

// The page's other reads never arrive: the test draws what the props give.
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const never = () => new Promise(() => {})
  return { ...real, call: never, api: { GET: never, POST: never } }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ roles: [] }), isAdmin: () => false }
  return { ...real, useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const DAY = 86_400_000
const NOW = Date.parse('2026-11-15T12:00:00')

it('says Quiet and the days since the arc or one of its tickets last changed, from last_at', async () => {
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const going = (lastAt: number | undefined) => (
    <MemoryRouter>
      <ArcGoing t={{ key: 'PA-5', category: 'active', state: 'building', changed: { at: NOW - 6 * DAY } } as never} ws="PA" rollup={{ quiet: true, last_at: lastAt, hill: 'downhill', states: { 'in-progress': 1 } } as never} me="lead" roles={[]} now={NOW} stateLabel={(s) => s} phase="building" />
    </MemoryRouter>
  )
  const quiet = () => host.querySelector('[data-testid="arc-quiet"]')?.textContent?.trim()
  await act(async () => root.render(going(NOW - 3 * DAY - 60_000)))
  expect(quiet()).toBe('Quiet 3 days')
  await act(async () => root.render(going(NOW - DAY - 60_000)))
  expect(quiet()).toBe('Quiet 1 day')
  await act(async () => root.render(going(NOW - 5 * 3_600_000)))
  expect(quiet()).toBe('Quiet')
  act(() => root.unmount())
  host.remove()
})
