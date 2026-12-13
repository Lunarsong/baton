// @vitest-environment jsdom
// Config's Coordinators card (D51 A, D52 A): 15 powers in six groups, 11 on
// as saved; a default-off power turned on shades its row, says its default
// and shows the amber line naming the agents and the powers; the member's
// view has no controls; the line, the changes and the diff's note.
import { act, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Config } from '../../api/types'
import { coordinatorChanges, coordinatorFloor, coordinatorsSummary, moveAddedWords, POWER_GROUPS, POWERS, withCoordinators } from '../../lib/coordinators'
import { withCard } from '../../lib/configCards'
import { changeCount } from '../ConfigCards'
import { CoordinatorsForm } from './CoordinatorsForm'

const members = [
  { handle: 'lead-coord', kind: 'agent', access: 'agent', roles: ['implementer'] },
  { handle: 'triage-2', kind: 'agent', access: 'agent', roles: ['coordinator'] },
  { handle: 'ops-admin', kind: 'agent', access: 'admin', roles: [] },
  { handle: 'pat', kind: 'human', access: 'member', roles: ['coordinator'] },
]
vi.mock('../../api/queries', async (orig) => ({ ...((await orig()) as Record<string, unknown>), useMembers: () => ({ data: { members } }) }))
vi.mock('../../components/Archived', () => ({ useReadOnlyWhy: () => 'Only an admin of PA may change them.', useArchivedHere: () => false }))
;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let cleanup: (() => void)[] = []
afterEach(() => {
  for (const c of cleanup) c()
  cleanup = []
})

const saved = { coordinators: { agents: ['lead-coord'], roles: ['coordinator'] } } as unknown as Config

function mount(ro: boolean) {
  let latest: Config = saved
  function Host() {
    const [draft, setDraft] = useState<Config>(saved)
    latest = draft
    return <CoordinatorsForm ws="PA" read={saved} draft={draft} setDraft={setDraft} ro={ro} violations={[]} />
  }
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() =>
    root.render(
      <MemoryRouter>
        <Host />
      </MemoryRouter>,
    ),
  )
  cleanup.push(() => {
    act(() => root.unmount())
    host.remove()
  })
  const row = (k: string) => host.querySelector<HTMLElement>(`[data-testid="coord-power-${k}"]`)!
  return { host, row, draft: () => latest }
}

describe('Coordinators card (D51 A)', () => {
  it('draws 15 powers in six groups, 11 on as saved, with the names, their holders and the Admin agents', () => {
    const m = mount(false)
    expect([...m.host.querySelectorAll('[data-testid="coord-group"] h3')].map((h) => h.textContent)).toEqual(['Moves kept for people', 'Answering', 'Passing guards', 'Unblocking', 'Role gates', 'Own work'])
    const rows = [...m.host.querySelectorAll<HTMLElement>('[data-testid^="coord-power-"]')]
    expect(rows).toHaveLength(15)
    expect(rows.filter((r) => r.dataset.on === 'true')).toHaveLength(11)
    expect(rows.filter((r) => r.dataset.on === 'false').map((r) => r.dataset.testid)).toEqual(['coord-power-cancel_wait', 'coord-power-close_external', 'coord-power-break_claim', 'coord-power-pass_roles'])
    expect(m.host.querySelectorAll('[role="switch"]')).toHaveLength(15)
    expect(m.host.querySelector('[data-testid="coord-roles-hint"]')?.textContent).toBe('Held now by triage-2. Only a person, or an agent with Admin, gives an agent this role, on Team.')
    expect(m.host.querySelector('[data-testid="coord-admins"]')?.textContent).toBe('Agents with Admin act as admins whatever this card says: ops-admin. Admin is given and taken away on Team ↗')
    expect(m.host.querySelector('[data-testid="coord-kept"] summary')?.textContent).toBe('Not switches: kept for a person (9)')
    expect(m.host.querySelector('[data-testid="cfg-floor"]')).toBeNull()
    // The foot links Finished's By coordinators, where each act is listed (BAT-D54 C).
    expect(m.host.querySelector('[data-testid="coord-done"] a')?.getAttribute('href')).toBe('/?view=finished&by=coordinators')
  })

  it('a default-off power turned on shades its row, says its default and shows the amber line naming the agents and powers', () => {
    const m = mount(false)
    act(() => m.row('cancel_wait').querySelector<HTMLElement>('[role="switch"]')!.click())
    act(() => m.row('close_external').querySelector<HTMLElement>('[role="switch"]')!.click())
    expect(m.draft().coordinators).toEqual({ agents: ['lead-coord'], roles: ['coordinator'], powers: { cancel_wait: true, close_external: true } })
    expect(m.row('cancel_wait').dataset.on).toBe('true')
    expect(m.row('cancel_wait').className).toMatch(/changed/)
    expect(m.row('cancel_wait').textContent).toContain('Cancel a wait someone asked for. Default: off.')
    expect(m.row('close').className).not.toMatch(/changed/)
    expect(m.host.querySelector('[data-testid="cfg-floor"]')?.textContent).toBe('lead-coord and triage-2 may now cancel a wait and close an external wait. Only people could before. Save asks first.')
    expect(changeCount('coordinators', saved, m.draft())).toBe(2)
    // Turned back off, it is no change, and the power is written absent again.
    act(() => m.row('cancel_wait').querySelector<HTMLElement>('[role="switch"]')!.click())
    expect(m.draft().coordinators?.powers).toEqual({ close_external: true })
    expect(m.host.querySelector('[data-testid="cfg-floor"]')?.textContent).toBe('lead-coord and triage-2 may now close an external wait. Only people could before. Save asks first.')
  })

  it('the member’s view reads each power and has no controls', () => {
    const m = mount(true)
    expect(m.host.querySelectorAll('input, select, textarea, button, [role="switch"]')).toHaveLength(0)
    expect(m.row('close').textContent).toContain('Close work: on')
    expect(m.row('pass_roles').textContent).toContain('Pass role gates: off')
    expect(m.host.textContent).toContain('Only an admin of PA may change them.')
    expect(m.host.querySelector('[data-testid="cfg-floor"]')).toBeNull()
  })

  it('says the card in one line, counts its changes and writes an empty setting absent', () => {
    expect(POWERS).toHaveLength(15)
    expect(POWER_GROUPS.map((g) => g.powers.length)).toEqual([4, 3, 3, 3, 1, 1])
    expect(coordinatorsSummary({} as Config)).toBe('Off: no coordinators named')
    expect(coordinatorsSummary(saved, members)).toBe('lead-coord, and role coordinator (2 agents); 11 of 15 powers on')
    expect(coordinatorsSummary(saved)).toBe('lead-coord, and role coordinator; 11 of 15 powers on')
    const none = withCoordinators(withCoordinators(saved, { agents: [] }), { roles: [] })
    expect('coordinators' in none).toBe(false)
    expect(coordinatorChanges(saved, none)).toBe(2)
    // Through the card's save: two changes, and the config sent has no coordinators key.
    expect(changeCount('coordinators', saved, none)).toBe(2)
    expect('coordinators' in withCard(saved, none, 'coordinators')).toBe(false)
    // A power saved off where its default is on: dropping the key turns it on, a change.
    const off = { coordinators: { agents: ['lead-coord'], powers: { close: false } } } as unknown as Config
    expect(coordinatorChanges(off, withCoordinators(off, { power: ['close', true] }))).toBe(1)
    expect(coordinatorFloor(off, withCoordinators(off, { power: ['close', true] }), members)).toBe('lead-coord may now close work. Only people could before. Save asks first.')
  })

  it('naming the first coordinators says who and how many powers are on', () => {
    const next = withCoordinators({} as Config, { agents: ['lead-coord'] })
    expect(coordinatorFloor({} as Config, next, members)).toBe('lead-coord may now act for people as coordinators, with 11 of 15 powers on. Only people could before. Save asks first.')
    expect(coordinatorFloor(saved, withCoordinators(saved, { roles: ['coordinator', 'night'] }), members)).toBe('agents acting as night may now act for people as coordinators. Only people could before. Save asks first.')
  })

  it('says a coordinator_move_added warning by the power’s label', () => {
    const detail = 'the new people-only move from "Review" to "Done" falls under the coordinator power close, off in this config: coordinators make it while that power is on'
    expect(moveAddedWords({ code: 'coordinator_move_added', field: 'moves.review->done', detail })).toBe('Coordinators may make this move while Close work is on; it is off.')
    expect(moveAddedWords({ code: 'coordinator_move_added', field: 'moves.review->done', detail: 'something else' })).toBe('something else')
  })
})
