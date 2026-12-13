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
  it('names the coordinator and the act', () => {
    expect(mayTakeLine({ agents: ['lead-coord'] }, 'decision', 'impl-1')).toBe('lead-coord may answer this too')
    expect(mayTakeLine({ agents: ['lead-coord'] }, 'approval')).toBe('lead-coord may approve this too')
    expect(mayTakeLine({ agents: ['lead-coord'], roles: ['planner'] }, 'decision')).toBe('lead-coord or a planner coordinator may answer this too')
    expect(mayTakeLine({ agents: ['a', 'b', 'c'] }, 'decision')).toBe('a or 2 other coordinators may answer this too')
  })
  it('draws none with no coordinator named, the power off, the asker alone, or another kind of row', () => {
    expect(mayTakeLine(undefined, 'decision')).toBeUndefined()
    expect(mayTakeLine({ agents: [] }, 'decision')).toBeUndefined()
    expect(mayTakeLine({ agents: ['lead-coord'], powers: { decisions: false } }, 'decision')).toBeUndefined()
    expect(mayTakeLine({ agents: ['lead-coord'], powers: { review_moves: false } }, 'approval')).toBeUndefined()
    expect(mayTakeLine({ agents: ['lead-coord'], powers: { review_moves: false } }, 'decision')).toBe('lead-coord may answer this too')
    expect(mayTakeLine({ agents: ['lead-coord'] }, 'decision', 'lead-coord')).toBeUndefined()
    expect(mayTakeLine({ agents: ['lead-coord'] }, 'question')).toBeUndefined()
  })
})
