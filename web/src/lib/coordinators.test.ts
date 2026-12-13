import { describe, expect, it } from 'vitest'
import type { MemberView } from '../api/types'
import { mayTakeLine, namedCoordinator, teamMarks } from './coordinators'

const member = (access: MemberView['access'], roles: string[] = []) => ({ access, roles }) as unknown as MemberView

describe('the coordinator mark on Team (BAT-D55 A)', () => {
  const set = { agents: ['lead-coord'], roles: ['planner'] }
  it('names an agent by handle or by a role it acts with', () => {
    expect(namedCoordinator(set, 'lead-coord', [])).toBe(true)
    expect(namedCoordinator(set, 'impl-1', ['planner'])).toBe(true)
    expect(namedCoordinator(set, 'impl-1', ['builder'])).toBe(false)
    expect(namedCoordinator(undefined, 'lead-coord', [])).toBe(false)
  })
  it('marks a named agent, and an agent holding Admin amber', () => {
    const settings = (ws: string) => (ws === 'PA' ? set : undefined)
    expect(teamMarks({ kind: 'agent', handle: 'lead-coord', memberships: [{ ws: 'PA', member: member('agent') }] }, settings)).toEqual({ coordinator: true, admin: false })
    expect(teamMarks({ kind: 'agent', handle: 'lead-coord', memberships: [{ ws: 'PB', member: member('agent') }] }, settings)).toEqual({ coordinator: false, admin: false })
    expect(teamMarks({ kind: 'agent', handle: 'ops-admin', memberships: [{ ws: 'PB', member: member('admin') }] }, settings)).toEqual({ coordinator: false, admin: true })
  })
  it('never marks a person', () => {
    expect(teamMarks({ kind: 'human', handle: 'lead-coord', memberships: [{ ws: 'PA', member: member('admin') }] }, () => set)).toEqual({ coordinator: false, admin: false })
  })
})

describe('the may-take line on Decide and Approve rows (BAT-D55 A)', () => {
  // The server names who may take the row (needs.get's may_take, ruling 3):
  // the line only words it.
  it('names the coordinators the server names, and the act', () => {
    expect(mayTakeLine({ kind: 'decision', may_take: ['lead-coord'] })).toBe('lead-coord may answer this too')
    expect(mayTakeLine({ kind: 'approval', may_take: ['lead-coord'] })).toBe('lead-coord may approve this too')
    expect(mayTakeLine({ kind: 'proposal', may_take: ['lead-coord', 'proc-coord'] })).toBe('lead-coord or proc-coord may approve this too')
    expect(mayTakeLine({ kind: 'decision', may_take: ['a', 'b', 'c'] })).toBe('a or 2 other coordinators may answer this too')
  })
  it('draws none where the server names none, or on another kind of row', () => {
    expect(mayTakeLine({ kind: 'decision' })).toBeUndefined()
    expect(mayTakeLine({ kind: 'decision', may_take: [] })).toBeUndefined()
    expect(mayTakeLine({ kind: 'decision', may_take: null })).toBeUndefined()
    expect(mayTakeLine({ kind: 'question', may_take: ['lead-coord'] })).toBeUndefined()
  })
})
