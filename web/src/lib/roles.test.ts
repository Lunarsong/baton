// The roles a workspace already uses (BAT-180), for Team's role picker:
// members' labels and every role the config names, each with what it does.
import { describe, expect, it } from 'vitest'
import type { Config } from '../api/types'
import { lastPart, roleLine, rolesInUse } from './roles'

const cfg = {
  workflow: {
    initial: 'open',
    states: [{ name: 'merged', label: 'Merged in' }],
    transitions: [
      { from: ['review'], to: 'merged', guards: { allowed_roles: ['keeper'] } },
      { from: ['open'], to: 'review', guards: { allowed_roles: ['maker', 'keeper'] } },
    ],
  },
  arc_workflow: { initial: 'plan', states: [], transitions: [{ from: ['plan'], to: 'building', guards: { allowed_roles: ['planner'] } }] },
  decision_kinds: [{ name: 'reversal', answerable_by: ['human', 'role:steward'], roles: ['keeper'], ratified_by: 'role:elder' }],
  grants: { finding_decline: ['keeper'] },
  limits: { roles: { maker: 3 } },
  fields: {},
  labels: [],
  priorities: [],
  types: [],
} as unknown as Config

describe('rolesInUse', () => {
  it('lists members’ labels and the config’s roles, by name, each with what it does and who holds it', () => {
    const roles = rolesInUse(cfg, [
      { handle: 'ana', roles: ['maker', 'scribe'] },
      { handle: 'bo', roles: ['maker'] },
    ])
    expect(roles.map((r) => r.role)).toEqual(['coordinator', 'elder', 'keeper', 'maker', 'planner', 'scribe', 'steward'])
    const by = Object.fromEntries(roles.map((r) => [r.role, r]))
    expect(by.keeper!.does).toEqual(['may move to Merged in, review', 'answers reversal decisions', 'may decline a finding'])
    expect(by.maker!.does).toEqual(['may move to review', 'holds at most 3 claims at once'])
    expect(by.planner!.does).toEqual(['may move a project to building'])
    expect(by.steward!.does).toEqual(['answers reversal decisions'])
    expect(by.elder!.does).toEqual(['ratifies reversal decisions'])
    // grants.claim_takeover absent: coordinator, as the server reads it.
    expect(by.coordinator!.does).toEqual(['may take over a stalled claim'])
    expect(roleLine(by.maker!)).toBe('may move to review · holds at most 3 claims at once · held by ana and bo')
    expect(roleLine(by.scribe!)).toBe('held by ana')
    expect(roleLine(by.elder!)).toBe('ratifies reversal decisions · no member holds it yet')
  })
  it('without a config, the members’ labels alone', () => {
    expect(rolesInUse(undefined, [{ handle: 'ana', roles: ['b', 'a'] }]).map((r) => r.role)).toEqual(['a', 'b'])
  })
})

describe('lastPart', () => {
  it('splits the comma list at the part being typed', () => {
    expect(lastPart('maker, kee')).toEqual({ before: 'maker,', part: 'kee' })
    expect(lastPart('kee')).toEqual({ before: '', part: 'kee' })
    expect(lastPart('maker, ')).toEqual({ before: 'maker,', part: '' })
  })
})
