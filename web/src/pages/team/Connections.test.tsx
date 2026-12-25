// @vitest-environment jsdom
// R181: Reissue code and Edit permissions are offered only where the server
// allows them, an operator or an admin of every workspace the connection
// lists (mayChange). An admin of one of its two workspaces sees neither.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import type { ConnectionRow } from '../../api/types'
import { mayChange } from '../../lib/grid'
import { ConnectionItem, listeningText, type ConnectionViewer } from './Connections'

describe('a live session reads as listening or not, and for how long', () => {
  const now = Date.UTC(2026, 10, 19, 14, 30)
  const min = 60_000
  it('reads listening within two minutes of its last long-poll', () => {
    expect(listeningText({ started_at: now - 60 * min, listened_at: now - 90_000 }, now)).toEqual({ text: 'listening', on: true })
  })
  it('reads how long since its last long-poll past that', () => {
    expect(listeningText({ started_at: now - 60 * min, listened_at: now - 25 * min }, now)).toEqual({ text: 'not listening for 25 min', on: false })
  })
  it('counts from its start when it never listened, in hours past two', () => {
    expect(listeningText({ started_at: now - 7 * min }, now).text).toBe('not listening for 7 min')
    expect(listeningText({ started_at: now - 185 * min }, now).text).toBe('not listening for 3 h')
  })
  it('reads starting, not as a lapse, while a session that never listened is younger than two minutes', () => {
    expect(listeningText({ started_at: now - 70_000 }, now)).toEqual({ text: 'starting', on: false, starting: true })
    expect(listeningText({ started_at: now - 2 * min }, now).text).toBe('not listening for 2 min')
  })
})

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

// A connection waiting for enrolment, in PA and PB.
const waiting: ConnectionRow = {
  id: 'c_1', agent: 'impl-1', host_label: 'box-a', workspaces: ['PA', 'PB'], scopes: ['read', 'write'], responsible: 'lead',
  code_expires_at: Date.now() + 3_600_000, live_sessions: 0, version: 1,
}

function buttons(admin: string[], operator = false) {
  const isAdmin = (ws: string) => admin.includes(ws)
  const viewer: ConnectionViewer = {
    manages: (c) => operator || (c.workspaces ?? []).some(isAdmin),
    changes: (c) => mayChange(c, { operator, isAdmin }),
    mine: () => true,
    me: 'someone',
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <ConnectionItem m={waiting} now={Date.now()} viewer={viewer} reissue={{ busy: false, run: async () => {} }} give={{ ask: () => {}, done: async () => {}, reread: async () => {} }} onRevoke={() => {}} onRescope={() => {}} onRevokeSession={() => {}} />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  // Edit permissions and Disconnect are under Details.
  act(() => [...host.querySelectorAll('button')].find((b) => b.textContent === 'Details')!.click())
  return [...host.querySelectorAll('button')].map((b) => b.textContent ?? '')
}

describe('a connection row offers a change where the server allows it (R181; ui_change_every_workspace)', () => {
  it('offers neither Reissue code nor Edit permissions to an admin of one of its two workspaces', () => {
    const got = buttons(['PA'])
    expect(got.some((t) => t.startsWith('Reissue code'))).toBe(false)
    expect(got.some((t) => t.startsWith('Edit permissions'))).toBe(false)
    expect(got.some((t) => t.startsWith('Disconnect'))).toBe(true)
  })
  it('offers both to an admin of every workspace it lists, and to an operator', () => {
    for (const got of [buttons(['PA', 'PB']), buttons([], true)]) {
      expect(got.some((t) => t.startsWith('Reissue code'))).toBe(true)
      expect(got.some((t) => t.startsWith('Edit permissions'))).toBe(true)
    }
  })
})
