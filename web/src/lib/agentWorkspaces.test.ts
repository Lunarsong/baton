// An agent that may make workspaces (BAT-4), in words: what is left, why it
// is over, and what changed when the form is refused.
import { describe, expect, it } from 'vitest'
import type { WorkspaceGrantConnection, WorkspaceGrantRow } from '../api/types'
import { changedSince, endOf, keysProblem, mayMake, named, rolesProblem, whyOver } from './agentWorkspaces'

const NOW = new Date(2026, 11, 30, 12).getTime()
const DAY = 86_400_000
const g = (p: Partial<WorkspaceGrantRow>): WorkspaceGrantRow =>
  ({ id: 'wg_1', agent: 'coord-1', host_label: 'box-k', connection: 'c_1', giver: 'lead', state: 'live', used_count: 0, max_count: 3, created_at: NOW - DAY, expires_at: NOW + 6 * DAY, version: 1, ...p }) as WorkspaceGrantRow
const c = (scopes: string[], p: Partial<WorkspaceGrantConnection> = {}): WorkspaceGrantConnection => ({ id: 'c_1', agent: 'coord-1', host_label: 'box-k', scopes, ...p })

describe('an agent that may make workspaces', () => {
  it('says what is left, and once over what it made', () => {
    expect([g({}), g({ max_count: 1 }), g({ used_count: 1 }), g({ state: 'used_up', used_count: 3 }), g({ state: 'ended', max_count: 1 })].map(mayMake)).toEqual([
      'may make 3 workspaces',
      'may make 1 workspace',
      'may make 2 more of 3',
      'made 3 of 3 workspaces',
      'made 0 of 1 workspace',
    ])
  })

  it('says why it is over, by whom and since when, for each end the server knows', () => {
    const over = (p: Partial<WorkspaceGrantRow>, me = 'lead') => whyOver(g({ state: 'ended', ended_at: NOW - DAY, ...p }), me, NOW).replaceAll('\u00a0', ' ')
    expect(whyOver(g({}), 'lead', NOW)).toBe('')
    expect(over({ state: 'used_up', ended_at: undefined })).toBe('Over: it made all it was allowed')
    expect(over({ state: 'expired', ended_at: undefined, expires_at: NOW - DAY })).toBe('Over since 29 Dec 12:00, its last day')
    expect(over({ end_reason: 'ended', ended_by: 'lead' })).toBe('You stopped it on 29 Dec')
    expect(over({ end_reason: 'ended', ended_by: 'lead' }, 'pat')).toBe('lead stopped it on 29 Dec')
    expect(over({ end_reason: 'giver', ended_by: 'pat' }, 'pat')).toBe('Over since 29 Dec: lead, who allowed it, no longer runs this server')
    // Nobody wrote this end: the server found it so, and gives no time.
    expect(over({ end_reason: 'agent', ended_at: undefined })).toBe('Over: coord-1 is disabled')
    // Its connection revoked whole, or by one workspace's admin for theirs alone: the words are true of both.
    expect(over({ end_reason: 'connection_revoked', ended_by: 'pat' })).toBe('Over since 29 Dec: pat took away access it had on box-k')
    expect(over({ end_reason: 'connection_revoked', ended_by: 'lead' })).toBe('Over since 29 Dec: you took away access it had on box-k')
    expect(over({ end_reason: 'connection_revoked', ended_at: undefined })).toBe('Over: access it had on box-k was taken away')
    expect(over({ end_reason: 'connection_replaced' })).toBe('Over since 29 Dec: coord-1 was set up again on box-k')
  })

  it('ends with its connection, if that is sooner', () => {
    expect(endOf(NOW, 7)).toEqual({ at: NOW + 7 * DAY, cut: false })
    expect(endOf(NOW, 7, c([], { expires_at: NOW + 8 * DAY }))).toEqual({ at: NOW + 7 * DAY, cut: false })
    expect(endOf(NOW, 7, c([], { expires_at: NOW + 3 * DAY }))).toEqual({ at: NOW + 3 * DAY, cut: true })
  })

  it('tells two connections of one name apart', () => {
    expect(named([c([]), c([], { id: 'c_00007K2F' }), c([], { id: 'c_3', host_label: 'box-m' })]).map((x) => x.name)).toEqual(['coord-1 on box-k (c_1)', 'coord-1 on box-k (7K2F)', 'coord-1 on box-m'])
  })

  it('says what changed since the form was read, in words', () => {
    const was = c(['read', 'claim', 'provision'])
    const said = (now?: WorkspaceGrantConnection) => changedSince('coord-1 on box-k', was, now)
    expect(said(c(['read', 'write', 'decide', 'provision']))).toBe(
      'What coord-1 on box-k can do has changed since you opened this: it can now answer the decisions its roles cover and write. Read it below, then press Allow again.',
    )
    expect(said(c(['read', 'provision', 'arcs']))).toContain('it can now change the focus without asking and propose changes to the focus, and it can no longer claim tickets.')
    expect(said(c(['read', 'claim', 'provision'], { grant: 'wg_2' }))).toContain('has been allowed to make workspaces since you opened this. Stop that first')
    expect(said()).toContain('can’t be chosen any more')
    // Nothing the page can name: the server's own words are shown.
    expect(said(c(['provision', 'claim', 'read']))).toBeUndefined()
  })

  it('refuses roles and keys the server would', () => {
    expect(['implementer, reviewer', 'a.b-c_1'].map(rolesProblem)).toEqual(['', ''])
    expect(rolesProblem(' , ')).toMatch(/^Write a role/)
    expect(rolesProblem('a,b,c,d,e,f')).toBe('At most 5 roles.')
    expect(rolesProblem('two words')).toMatch(/^“two words” can’t be a role/)
    expect(['', 'X', 'XA1'].map(keysProblem)).toEqual(['', '', ''])
    expect([keysProblem('1X'), keysProblem('X-')]).not.toContain('')
  })
})
