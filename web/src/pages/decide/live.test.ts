// Whom a decision may be handed to (BAT-226): Delegate's Hand to lists
// Agents, People and Roles, each A to Z, as the grouped picker draws them;
// a viewer is left out, and a role counts only those who can write.
import { describe, expect, it } from 'vitest'
import { members } from '../../ui/picker/fixtures.test-util'
import { delegateGroups } from './live'

describe('delegateGroups', () => {
  it('lists Agents, People and Roles, each A to Z, and no viewer', () => {
    const groups = delegateGroups(members)
    expect(groups.map((g) => g.title)).toEqual(['Agents', 'People', 'Roles'])
    expect(groups.flatMap((g) => g.options.map((o) => o.value))).toEqual(['impl-1', 'impl-2', 'plan-1', 'rev-1', 'lead', 'sam', 'zed', 'role:coordinator', 'role:designer', 'role:implementer', 'role:owner', 'role:reviewer'])
  })
})
