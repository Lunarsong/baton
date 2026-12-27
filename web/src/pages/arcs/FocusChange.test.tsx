// @vitest-environment jsdom
// Change focus's check (R459): Before you save's problems and its Worth a
// look read the server's arc as a project and its smaller arc as an
// effort, as people say them (R457).
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter, Route, Routes } from 'react-router'
import { expect, it, vi } from 'vitest'
import { draftOf } from '../../lib/focusDraft'
import { FocusChangePage } from './FocusChange'

const h = vi.hoisted(() => ({
  focus: { workspace: 'PA', version: 12, capacity: 6, places_free: 1, now_max: 3, loose_at: 2, now: [{ arc: 'PA-10', at_least: 1, agents: 1 }], next: [], paused: [] },
  checked: {
    version: 12,
    violations: [{ code: 'not_an_arc', detail: 'PA-9 is not an arc. Fix: name an arc, or take it out.' }, { code: 'too_many_in_now', field: 'now', count: 4, limit: 3, detail: 'Now holds 4 arcs; now_max is 3. Fix: move 1 to Next, or raise now_max.' }],
    warnings: [{ code: 'except_outside', detail: 'PA-31 is not inside PA-30. Fix: except only the smaller arcs inside the paused arc.' }],
  },
}))
vi.mock('../../api/client', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const never = () => new Promise(() => {})
  return { ...real, call: vi.fn(async (send: () => Promise<{ data?: unknown }>) => (await send()).data), api: { GET: never, POST: vi.fn(async () => ({ data: h.checked })) } }
})
vi.mock('./data', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const reload = async () => {}
  return { ...real, useArcsLevel: () => 'edit', useFocus: () => ({ data: h.focus, reload }), useArcs: () => ({ data: { arcs: [], labels: {} }, reload }) }
})
vi.mock('../../session', async (orig) => {
  const real = (await orig()) as Record<string, unknown>
  const session = { me: { person: { handle: 'lead', kind: 'human' } }, membership: () => ({ access: 'member', arcs: 'edit', roles: [] }), isAdmin: () => false }
  return { ...real, useSession: () => session, useMe: () => session.me }
})
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

it('says project where the check says arc, and effort where it says smaller arc', async () => {
  // A draft kept in this browser, PA-9 added to Now, so the page checks it.
  const draft = draftOf({ ...h.focus, now: [...h.focus.now, { arc: 'PA-9' }] } as Parameters<typeof draftOf>[0])
  localStorage.setItem('baton.focus-draft:PA', JSON.stringify({ version: 12, started: Date.now(), draft }))
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  await act(async () =>
    root.render(
      <MemoryRouter initialEntries={['/w/PA/arcs/focus']}>
        <Routes>
          <Route path="/w/:ws/arcs/focus" element={<FocusChangePage />} />
        </Routes>
      </MemoryRouter>,
    ),
  )
  // The check runs 400 ms after the last edit.
  await act(async () => new Promise((r) => setTimeout(r, 500)))
  const lines = (id: string) => [...host.querySelectorAll(`[data-testid="${id}"] li`)].map((li) => li.textContent)
  expect(lines('fc-problems')).toEqual(['PA-9 is not a project. Fix: name a project, or take it out.', 'Now would hold 4 projects; it takes at most 3. Take 1 out of Now, or raise “Projects in Now, at most” in Change focus.'])
  expect(lines('fc-warnings')).toEqual(['PA-31 is not inside PA-30. Fix: except only the efforts inside the paused project.'])
  // Now's head line, as the Projects page's.
  expect(host.textContent).toContain('Each project gets its at least first; rank decides the rest · 2 of at most 3 projects')
  act(() => root.unmount())
  host.remove()
  localStorage.clear()
})
