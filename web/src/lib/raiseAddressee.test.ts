// Raise a decision's Addressed to (BAT-226): the grouped picker over
// Agents, People and Roles, the raiser included, then "Any human"; a
// viewer is left out.
import { describe, expect, it } from 'vitest'
import { members } from '../ui/picker/fixtures.test-util'
import { ANY_HUMAN, raiseAddressees } from './raiseAddressee'

describe('raiseAddressees', () => {
  it('lists Agents, People and Roles, each A to Z, the raiser among them, then Any human', () => {
    const to = raiseAddressees(members)
    expect(to.groups.map((g) => g.title)).toEqual(['Agents', 'People', 'Roles'])
    expect(to.groups.flatMap((g) => g.options.map((o) => o.value))).toEqual(['impl-1', 'impl-2', 'plan-1', 'rev-1', 'lead', 'sam', 'zed', 'role:coordinator', 'role:designer', 'role:implementer', 'role:owner', 'role:reviewer'])
    expect(to.extra).toEqual({ value: 'any_human', label: 'Any human' })
    expect(ANY_HUMAN).toBe('any_human')
  })
})
