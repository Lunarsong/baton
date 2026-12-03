// The picker's groups from the members (BAT-226): Agents with their role,
// People with name and handle, Roles with who holds them, each A to Z by
// handle (roles by label).
import { describe, expect, it } from 'vitest'
import { memberGroups } from './groups'
import { members } from './fixtures.test-util'

const writers = (x: { access: string }) => x.access !== 'viewer'

describe('memberGroups', () => {
  it('draws Agents, People and Roles in that order, each A to Z by handle', () => {
    const g = memberGroups(members, { canHold: writers })
    expect(g.map((x) => [x.kind, x.title])).toEqual([
      ['agents', 'Agents'],
      ['people', 'People'],
      ['roles', 'Roles'],
    ])
    expect(g[0]!.options.map((o) => [o.value, o.label, o.detail])).toEqual([
      ['impl-1', 'impl-1', 'implementer'],
      ['impl-2', 'impl-2', 'implementer'],
      ['plan-1', 'plan-1', 'coordinator'],
      ['rev-1', 'rev-1', 'reviewer'],
    ])
    // By handle, not by name: Aaron Zed (zed) comes last.
    expect(g[1]!.options.map((o) => [o.value, o.label, o.detail])).toEqual([
      ['lead', 'Lead', 'lead'],
      ['sam', 'Sam Rivera', 'sam'],
      ['zed', 'Aaron Zed', 'zed'],
    ])
    expect(g[2]!.options.map((o) => [o.value, o.label, o.detail])).toEqual([
      ['role:coordinator', 'coordinator', '1 agent'],
      ['role:designer', 'designer', '2 people'],
      ['role:implementer', 'implementer', '2 agents'],
      ['role:owner', 'owner', '1 person'],
      ['role:reviewer', 'reviewer', '1 agent'],
    ])
  })

  it('takes the kinds a host asks for, and leaves out who may not hold the choice unless chosen now', () => {
    const g = memberGroups(members, { kinds: ['agents', 'people'], canHold: writers })
    expect(g.map((x) => x.kind)).toEqual(['agents', 'people'])
    expect(g[1]!.options.map((o) => o.value)).not.toContain('vic')
    const kept = memberGroups(members, { kinds: ['agents', 'people'], canHold: writers, keep: ['vic'] })
    expect(kept[1]!.options.map((o) => o.value)).toEqual(['lead', 'sam', 'vic', 'zed'])
  })

  it('counts a role held by agents and people in both words, and leaves out an empty group', () => {
    const mixed = members.map((x) => (x.handle === 'sam' ? { ...x, roles: ['reviewer'] } : x))
    const g = memberGroups(mixed, { canHold: writers })
    expect(g[2]!.options.find((o) => o.value === 'role:reviewer')?.detail).toBe('1 agent, 1 person')
    const agentsOnly = memberGroups(
      members.filter((x) => x.kind === 'agent'),
      { kinds: ['agents', 'people'] },
    )
    expect(agentsOnly.map((x) => x.kind)).toEqual(['agents'])
    const plain = memberGroups(members.map((x) => (x.handle === 'sam' ? { ...x, display_name: 'sam' } : x)), { kinds: ['people'] })
    expect(plain[0]!.options.find((o) => o.value === 'sam')).toEqual({ value: 'sam', label: 'sam', detail: undefined })
  })
})
