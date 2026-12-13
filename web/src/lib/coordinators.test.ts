import { describe, expect, it } from 'vitest'
import type { MemberView } from '../api/types'
import { namedCoordinator, teamMarks } from './coordinators'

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
