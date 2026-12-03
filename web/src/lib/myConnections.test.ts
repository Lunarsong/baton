// The account page's groups of the connections a person answers for
// (R129's account-page defect): a revoked connection is never listed under
// Confirmed, and one confirmed then revoked shows as revoked.
import { describe, expect, it } from 'vitest'
import type { ConnectionRow } from '../api/types'
import { myConnectionGroups } from './myConnections'

function connection(id: string, over: Partial<ConnectionRow> = {}): ConnectionRow {
  return { id, agent: 'impl-1', host_label: id, responsible: 'lead', live_sessions: 0, scopes: ['read', 'write'], workspaces: ['PA'], version: 1, ...over }
}

const groupsOf = (list: ConnectionRow[]) => myConnectionGroups(list).map((g) => [g.id, g.rows.map((r) => r.id)])

describe('myConnectionGroups (ui_my_connections_grouped)', () => {
  it('puts each live connection in its group, in the page order', () => {
    const list = [
      connection('box-a', { enrolled_at: 1, responsible_confirmed_at: 2 }),
      connection('box-b', { enrolled_at: 1 }),
      connection('box-c'),
    ]
    expect(groupsOf(list)).toEqual([
      ['confirm', ['box-b']],
      ['enrol', ['box-c']],
      ['confirmed', ['box-a']],
    ])
  })

  it('lists a revoked connection that was never confirmed under Revoked, never under Confirmed', () => {
    const list = [connection('box-a', { enrolled_at: 1, responsible_confirmed_at: 2 }), connection('box-r', { enrolled_at: 1, revoked_at: 3 })]
    expect(groupsOf(list)).toEqual([
      ['confirmed', ['box-a']],
      ['revoked', ['box-r']],
    ])
  })

  it('lists a connection confirmed and then revoked under Revoked', () => {
    expect(groupsOf([connection('box-x', { enrolled_at: 1, responsible_confirmed_at: 2, revoked_at: 3 })])).toEqual([['revoked', ['box-x']]])
  })

  it('leaves out a group with none, and has none for no connections', () => {
    expect(groupsOf([])).toEqual([])
    expect(myConnectionGroups([connection('box-c')]).map((g) => g.title)).toEqual(['Not enrolled yet'])
  })
})
