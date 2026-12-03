// Search spans every group at once (BAT-226): it matches the handle, the
// name and the role, and a group with no match hides.
import { describe, expect, it } from 'vitest'
import { memberGroups } from './groups'
import { filterGroups, matches } from './search'
import { members } from './fixtures.test-util'

const groups = memberGroups(members, { canHold: (x) => x.access !== 'viewer' })
const shown = (q: string) => filterGroups(groups, q).map((g) => [g.kind, g.options.map((o) => o.value)])

describe('filterGroups', () => {
  it('matches handles, names and roles in every group, and hides a group with no match', () => {
    expect(shown('impl')).toEqual([
      ['agents', ['impl-1', 'impl-2']],
      ['roles', ['role:implementer']],
    ])
    expect(shown('rivera')).toEqual([['people', ['sam']]])
    expect(shown('coord')).toEqual([
      ['agents', ['plan-1']],
      ['roles', ['role:coordinator']],
    ])
  })

  it('ignores case and the spaces around the words, and shows everything for no words', () => {
    expect(shown('  SAM ')).toEqual([['people', ['sam']]])
    expect(filterGroups(groups, '')).toEqual(groups)
    expect(filterGroups(groups, 'nobody here')).toEqual([])
  })

  it('matches a role by its value as well as its label', () => {
    expect(matches({ value: 'role:owner', label: 'owner', detail: '1 person' }, 'role:own')).toBe(true)
    expect(matches({ value: 'lead', label: 'Lead', detail: 'lead' }, 'owner')).toBe(false)
  })
})
