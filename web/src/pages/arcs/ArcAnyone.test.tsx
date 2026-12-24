// @vitest-environment jsdom
// A decision asked of any person that holds a project's ticket (BAT-259):
// the page offers every person who may answer it its Answer, and says
// "anyone here" where one asked of them says "you"; a viewer-access member,
// who may answer none, is offered nothing.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { expect, it, vi } from 'vitest'
import { ArcDecisionCall } from './ArcActions'
import { ArcGoing } from './ArcPage'

const at = vi.hoisted(() => ({ access: 'member', addressee: 'any_human' }))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const decision = (key: string) => ({ key, kind: 'technical', state: 'open', question: 'Which code applies first?', addressee: at.addressee, who_can: {}, raised: { at: 0, by: { handle: 'impl-1', kind: 'agent' } } })
  const GET = (path: string, o?: { params?: { path?: { key?: string } } }) =>
    path === '/v1/decisions/{key}' ? Promise.resolve({ decision: decision(o!.params!.path!.key!) }) : path === '/v1/workspaces/{ws}/config' ? Promise.resolve({ config: {} }) : new Promise(() => {})
  return { ...real, call: (f: () => unknown) => f(), api: { GET, POST: () => new Promise(() => {}) } }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ access: at.access, roles: [] }), isAdmin: () => false }
  return { ...real, useSession: () => session }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

const NOW = Date.parse('2026-11-15T12:00:00')

it.each([
  ['any_human', 'member', 'PA-D1', 'anyone here', 'PA-2 waits on an answer from anyone here'],
  ['lead', 'member', 'PA-D2', 'you', 'PA-2 waits on your answer'],
  ['any_human', 'viewer', 'PA-D3', undefined, undefined],
])('offers a decision asked of %s to a %s in the page’s own words (ui_arc_any_decision)', async (addressee, access, key, badge, words) => {
  Object.assign(at, { addressee, access })
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  const p = { t: { key: 'PA-1', category: 'active', state: 'building', changed: { at: NOW } }, ws: 'PA', rollup: { hill: 'uphill', states: { active: 1 }, blocked: [{ key: 'PA-2', owed_by: '', decision: key }] }, me: 'lead', roles: [], now: NOW, stateLabel: (s: string) => s, phase: 'building' } as never as Parameters<typeof ArcGoing>[0]
  await act(async () => root.render(<MemoryRouter><ArcDecisionCall {...p} /><ArcGoing {...p} /></MemoryRouter>))
  await act(async () => new Promise((r) => setTimeout(r, 0)))
  expect(host.querySelector('[data-testid="arc-stuck"]')?.textContent?.trim()).toBe(`StuckPA-2 waits on ${key}${badge ? ` ${badge}` : ''}`)
  expect(host.querySelector('[data-testid="arc-answer"]')?.getAttribute('href')).toBe(badge && `/d/${key}`)
  const said = host.querySelector('[data-testid="arc-decision-words"]')?.textContent
  if (words) expect(said).toContain(words)
  else expect(said).toBeUndefined()
  act(() => root.unmount())
  host.remove()
})
