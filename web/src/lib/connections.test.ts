import { describe, expect, it } from 'vitest'
import type { ConnectionRow } from '../api/types'
import { foldedWords, givenWords, maySlots, shelve, withScope } from './connections'

const now = Date.UTC(2026, 11, 25, 12)
const HOUR = 3_600_000
const at = (id: string, o: Partial<ConnectionRow> = {}): ConnectionRow => ({
  id, agent: 'impl-1', host_label: 'box-a', workspaces: ['PA'], scopes: ['read', 'write'], responsible: 'lead',
  enrolled_at: now - 900 * HOUR, responsible_confirmed_at: now - 900 * HOUR, live_sessions: 0, version: 1, ...o,
})
const live = (id: string, started: number, o: Partial<ConnectionRow> = {}) => at(id, { live_sessions: 1, latest_session: { id: `s_${id}`, started_at: started }, last_used_at: now, ...o })
const ids = (ms: ConnectionRow[]) => ms.map((m) => m.id).join()
const shelf = (...ms: ConnectionRow[]) => { const { front, folded } = shelve(ms); return `${ids(front)}|${ids(folded)}` }

describe('which connections are in sight (ui_connection_in_use_first, ui_connection_waiting_out)', () => {
  it('puts the one in use first, wherever the server lists it, and folds the rest, the last used first', () => {
    expect(shelf(at('old', { last_used_at: now - 800 * HOUR }), at('idle', { last_used_at: now - 3 * HOUR }), live('live', now - HOUR))).toBe('live|idle,old')
  })
  it('keeps two in use in sight, the newest session first, whichever was heard from last', () => {
    expect(shelf(live('a', now - 5 * HOUR, { last_used_at: now }), live('b', now - HOUR, { last_used_at: now - HOUR }))).toBe('b,a|')
  })
  it('with none in use leads with the one last used', () => {
    expect(shelf(at('old', { last_used_at: now - 800 * HOUR }), at('idle', { last_used_at: now - 3 * HOUR }))).toBe('idle|old')
  })
  it('never folds one that waits for its code or its confirmation', () => {
    expect(shelf(at('code', { enrolled_at: undefined, responsible_confirmed_at: undefined }), at('unsure', { responsible_confirmed_at: undefined }), at('idle'), live('live', now))).toBe('live,code,unsure|idle')
  })
  it('folds a disconnected one, unless the agent has no other', () => {
    const gone = at('gone', { revoked_at: now, last_used_at: now, enrolled_at: undefined })
    expect(shelf(gone, at('idle', { last_used_at: now - 3 * HOUR }))).toBe('idle|gone')
    expect(shelf(gone)).toBe('gone|')
  })
})

describe('the folded line', () => {
  it('says how many, where, and when the last of them was used', () => {
    expect(foldedWords([at('a', { last_used_at: now - 3 * HOUR }), at('b', { last_used_at: now - 800 * HOUR })], now)).toEqual({ what: '2 more on box-a, not in use', when: 'last used 3 h ago' })
    expect(foldedWords([at('a'), at('b', { host_label: 'box-b' })], now)).toEqual({ what: '2 more on box-a and box-b, not in use', when: '' })
    expect(foldedWords([at('a'), at('b', { host_label: 'box-b' }), at('c', { host_label: 'box-c' })], now).what).toBe('3 more on 3 hosts, not in use')
    expect(foldedWords([at('a', { revoked_at: now })], now).what).toBe('1 more on box-a, disconnected')
    // An agent with one connection folds none.
    expect(foldedWords([], now).when).toBe('')
  })
})

describe('what it may do (ui_connection_session_held)', () => {
  const said = (...a: Parameters<typeof maySlots>) => maySlots(...a).map((x) => `${x.held ? '+' : '-'}${x.scope}`).join(' ')
  it('lists every permission in one order, held or not', () => {
    expect(said({ scopes: ['write', 'read'] })).toBe('+read +write -attach -decide -propose -provision')
    expect(said({ scopes: ['read', 'decide'] })).toBe('+read -write -attach +decide -propose -provision')
  })
  it('names what else it holds after them, the projects level last and never as one to give', () => {
    expect(said({ scopes: ['arcs', 'claim', 'read'] })).toBe('+read -write -attach -decide -propose -provision +claim +arcs')
    expect(maySlots({ scopes: ['arcs'] }).at(-1)).toEqual({ scope: 'arcs', words: 'projects · Edit', held: true })
  })
  it('holds only what every live session holds', () => {
    expect(said({ scopes: ['read', 'write', 'attach'] }, [{}, { session_scopes: ['read', 'write'] }])).toBe('+read +write -attach -decide -propose -provision')
  })
})

describe('one permission given', () => {
  it('sends the whole set, claim and the projects level kept, and confirms only a stronger one', () => {
    const { scopes, confirm } = withScope({ scopes: ['claim', 'read', 'arcs_propose', 'decide'] }, 'attach')
    expect([...scopes].sort()).toEqual(['arcs_propose', 'attach', 'claim', 'decide', 'read'])
    expect(confirm).toBeUndefined()
    expect(withScope({ scopes: ['read'] }, 'propose').confirm).toEqual(['propose'])
  })
  it('says when it can be used: now in a session, else when it next connects', () => {
    expect(givenWords(live('a', now), 'attach')).toBe('impl-1 can use attach on box-a now; Baton tells it with its next reply.')
    expect(givenWords(at('a'), 'attach')).toBe('impl-1 can use attach on box-a when it next connects.')
  })
})
