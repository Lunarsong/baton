import { describe, expect, it } from 'vitest'
import type { ProblemDoc } from '../api/client'
import type { ConnectionRow } from '../api/types'
import { adminOnly, agentLine, extendable, halfAdded, joinWay, levelRefusal, listText, separateHost } from './addAgent'

describe('adminOnly and halfAdded (R278)', () => {
  it('tells anyone but the admin, before Add, that only an admin adds a member, naming the admins known', () => {
    expect(adminOnly({ agent: 'plan-9', wsName: 'Atlas', admins: [] })).toBe('Only an admin of Atlas adds a member there, and plan-9 has no connection you may give Atlas: ask an admin of Atlas to add plan-9.')
    expect(adminOnly({ agent: 'plan-9', wsName: 'Atlas', admins: ['ada'], host: 'box-w' })).toBe(
      'A separate connection needs plan-9 added as a member, and only an admin of Atlas adds a member there: leave the permissions as box-w holds them, or ask ada, Atlas’s admin, to add plan-9.',
    )
    expect(adminOnly({ agent: 'plan-9', wsName: 'Atlas', admins: ['ada', 'bo'] })).toContain('ask ada or bo, Atlas’s admins, to add plan-9.')
    // At most five are named, as a refusal names them.
    expect(adminOnly({ agent: 'plan-9', wsName: 'Atlas', admins: ['a', 'b', 'c', 'd', 'e', 'f'] })).toContain('ask a, b, c, d or e, Atlas’s admins, to add plan-9.')
  })
  it('says a cancelled half add left the agents members with no connection', () => {
    expect(halfAdded(['plan-10'], 'Beta')).toBe('plan-10 is now a member of Beta with no connection: its connection was not made. Remove it from Beta, or keep it for another try.')
    expect(halfAdded(['plan-10', 'plan-11'], 'Beta')).toBe('plan-10 and plan-11 are now members of Beta with no connection: their connections were not made. Remove them from Beta, or keep them for another try.')
  })
})

function conn(id: string, over: Partial<ConnectionRow> = {}): ConnectionRow {
  return { id, agent: 'coord-1', host_label: 'mac-2', workspaces: ['PA', 'PB'], scopes: ['read', 'write'], responsible: 'lead', live_sessions: 0, version: 1, enrolled_at: 1, ...over }
}

describe('joinWay', () => {
  it('extends the connection when the ticks are its permissions, in any order', () => {
    expect(joinWay(['read', 'write', 'decide', 'propose'], ['propose', 'read', 'decide', 'write'])).toBe('extend')
  })
  it('makes a separate connection when a permission is unticked or another ticked', () => {
    expect(joinWay(['read', 'write', 'decide', 'propose'], ['read', 'write', 'decide'])).toBe('separate')
    expect(joinWay(['read', 'write'], ['read', 'write', 'decide'])).toBe('separate')
    expect(joinWay(['read', 'write'], ['read', 'attach'])).toBe('separate')
  })
})

describe('extendable', () => {
  it('keeps the enrolled, unrevoked connections that do not hold the workspace yet', () => {
    const rows = [conn('a'), conn('b', { enrolled_at: undefined, code_expires_at: 9 }), conn('c', { revoked_at: 5 }), conn('d', { workspaces: ['PA', 'ATLAS'] })]
    expect(extendable(rows, 'ATLAS').map((c) => c.id)).toEqual(['a'])
  })
})

describe('the picker line', () => {
  it('names the workspaces and hosts, counting what was cut', () => {
    expect(agentLine({ workspaces: ['PA', 'PB'], hosts: ['mac-2'] })).toBe('in PA and PB · on mac-2')
    expect(agentLine({ workspaces: ['PA'], workspaces_count: 4, hosts: ['a', 'b'], hosts_count: 2 })).toBe('in PA and 3 more · on a and b')
    expect(agentLine({ workspaces: [], hosts: [] })).toBe('in no workspace you see · no connection you see')
  })
  it('lists three with commas', () => {
    expect(listText(['PA', 'PB', 'PC'])).toBe('PA, PB and PC')
    expect(listText([])).toBe('')
  })
  it("starts a separate connection's host label from the host and the workspace, within 40", () => {
    expect(separateHost('win-1', 'ATLAS')).toBe('win-1-atlas')
    expect(separateHost('h'.repeat(38), 'ATLAS')).toHaveLength(40)
  })
  it('words a refused extension at an arcs level, its fix naming the admins or, with none known, an admin (R274)', () => {
    const p: ProblemDoc = { type: 'about:blank', title: 'Forbidden', status: 403, code: 'access_required', detail: 'raw', fix: 'Use a web session.', retryable: false, who_can: { kind: 'human', actors: null } }
    const x = { agent: 'plan-1', host: 'box-p', scopes: ['read', 'arcs_propose'], wsName: 'Atlas' }
    const one = levelRefusal(p, { ...x, admins: ['ada'] })
    expect([one.status, one.code, one.who_can, one.detail, one.fix]).toEqual([
      403,
      'access_required',
      undefined,
      'Only an admin of Atlas gives a projects level there: plan-1’s connection on box-p holds projects · Propose only, which would apply in Atlas too.',
      'Ask ada, Atlas’s admin, to add plan-1.',
    ])
    expect(levelRefusal(p, { ...x, admins: ['ada', 'bo', 'cy'] }).fix).toBe('Ask ada, bo or cy, Atlas’s admins, to add plan-1.')
    expect(levelRefusal(p, { ...x, admins: [] }).fix).toBe('Ask an admin of Atlas to add plan-1.')
  })
})
