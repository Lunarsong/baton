// @vitest-environment jsdom
// R457 (BAT-211): the Projects page's Focus versions read the server's
// change lines with project for arc ("Now holds 3 arcs." from
// focus.get's history), and keep the keys as they are.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { expect, it, vi } from 'vitest'
import type { Focus } from '../../lib/arcs'
import { FocusVersions } from '../Arcs'

vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as object), useMembers: () => ({ data: undefined }), useConnections: () => ({ data: undefined }) }))

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

it('says Now holds 3 projects where the server says 3 arcs', () => {
  const now = Date.parse('2026-11-18T10:00:00')
  const focus = { version: 2, history: [{ version: 2, change: 'Now holds 3 arcs. PA-1 to Now 1, as its plan is approved.', by: 'lead', at: now - 60_000 }] } as unknown as Focus
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <FocusVersions ws="PA" focus={focus} now={now} />
      </MemoryRouter>,
    ),
  )
  expect(host.querySelector('[data-testid="arcs-version"] span')?.textContent).toBe('Now holds 3 projects. PA-1 to Now 1, as its plan is approved.')
  act(() => root.unmount())
  host.remove()
})
