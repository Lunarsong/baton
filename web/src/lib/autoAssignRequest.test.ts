// The coordinator for the unsure cases in the web (BAT-225 step 2): the
// ticket's line while the request is open, once someone is assigned, and
// when nobody was asked; the caption on the request's question; and New
// ticket's preview where the server would ask.
import { describe, expect, it } from 'vitest'
import type { Config, MemberView } from '../api/types'
import type { AssignedView } from '../ui/picker/types'
import { askedAutomatically, coordinatorHint, holderSessions, keepSeparators, newTicketLine, requestLine, requestLink, roleHolders, ticketLine, wouldAsk, type AssignRequest } from './autoAssign'

const member = (handle: string, roles: string[], more: Partial<MemberView> = {}): MemberView =>
  ({ handle, display_name: handle, kind: 'agent', access: 'agent', roles, version: 1, ...more }) as MemberView
const plan1 = member('plan-1', ['coordinator'])
const team = [member('lead', [], { kind: 'human', access: 'admin' }), plan1, member('impl-1', ['implementer']), member('vic', ['coordinator'], { kind: 'human', access: 'viewer' })]
const unsure: AssignedView = { sure: false, reason: 'not_sure', best: 'impl-1', n: 1, tickets: ['PA-3'] }
const open: AssignRequest = { entry: 'e_1', to: 'role:coordinator', state: 'open' }
const HOUR = 3_600_000
const now = 10 * HOUR
const base = { type: 'bug', holders: ['plan-1'], viewer: 'lead', creator: 'lead', admin: false, now, assignees: ['impl-1'] }

describe('roleHolders', () => {
  it('counts members who can write holding the role, as the server does: not a viewer, not disabled', () => {
    expect(roleHolders(team, 'role:coordinator').map((m) => m.handle)).toEqual(['plan-1'])
    expect(roleHolders(team, 'role:reviewer')).toEqual([])
    expect(roleHolders([...team, member('plan-0', ['coordinator'], { disabled: true })], 'role:coordinator').map((m) => m.handle)).toEqual(['plan-1'])
  })
})

describe('requestLine: the ticket line while the coordinator is asked', () => {
  it('names the best match, says it waits for the role, and names its holder', () => {
    const l = requestLine(open, unsure, base)
    expect(l.head + l.words).toBe('Not sure who fits (best match impl-1, 1 similar ticket) · Waiting for the coordinator to assign it · plan-1')
    expect(l.state).toBe('open')
  })
  it('says why for the other unsure reasons, and names the role from to', () => {
    const l = requestLine({ ...open, to: 'role:lead-dev' }, { sure: false, reason: 'no_history', n: 0 }, { ...base, holders: ['plan-1', 'plan-2'] })
    expect(l.head + l.words).toBe('Not sure who fits (no agent has worked on a ticket like this yet) · Waiting for the lead-dev to assign it · plan-1, plan-2')
  })
  it('with no holder found by name (roles cut), names nobody rather than an empty name', () => {
    expect(requestLine(open, unsure, { ...base, holders: [] }).words).toBe(' (best match impl-1, 1 similar ticket) · Waiting for the coordinator to assign it')
  })
  it('with its holders away, as the server says to every viewer: the holder assigns it when it next starts a session; an admin also reads when it was last used', () => {
    const away: AssignRequest = { ...open, holders_away: true }
    expect(requestLine(away, unsure, base).words).toBe(' (best match impl-1, 1 similar ticket) · Waiting for the coordinator to assign it · plan-1 assigns it when it next starts a session')
    expect(requestLine(away, unsure, { ...base, holders: ['plan-1', 'plan-2'] }).words).toMatch(/· the first of plan-1, plan-2 to start a session assigns it$/)
    const sessions = { 'plan-1': { live: false, lastUsed: now - 2 * HOUR } }
    expect(requestLine(away, unsure, { ...base, sessions, admin: true }).words).toMatch(/plan-1 assigns it when it next starts a session · last used 2 h ago$/)
    expect(requestLine(away, unsure, { ...base, sessions }).words).toMatch(/next starts a session$/)
  })
  it('says nothing of away where the server does not say it, whatever sessions an admin reads', () => {
    expect(requestLine(open, unsure, { ...base, sessions: {} }).words).toMatch(/to assign it · plan-1$/)
    expect(requestLine(open, unsure, { ...base, admin: true, sessions: { 'plan-1': { live: false, lastUsed: now - HOUR } } }).words).toMatch(/to assign it · plan-1$/)
  })
  it('once assigned: who and by whom while they are still on it; after a reassignment the line follows the ticket', () => {
    const w: AssignRequest = { ...open, state: 'withdrawn', reason: 'assigned to impl-1 by plan-1' }
    const at = (assignees: string[], r: AssignRequest = w) => {
      const l = requestLine(r, undefined, { ...base, assignees })
      return [l.state, l.head + l.words]
    }
    expect(at(['impl-1', 'rev-1'])).toEqual(['assigned', 'Assigned to impl-1 by plan-1'])
    expect(at(['impl-2'])).toEqual(['assigned', 'Assigned to impl-2 · first assigned to impl-1 by plan-1'])
    expect(at([])).toEqual(['other', 'Not assigned · first assigned to impl-1 by plan-1'])
    // A reason cut to its budget names nobody whole: the line follows the ticket.
    expect(at(['impl-1'], { ...w, reason: 'assigned to impl-1, im…' })).toEqual(['assigned', 'Assigned to impl-1 · first assigned to impl-1, im…'])
    // Answered first, then assigned: the request stays answered.
    expect(at(['impl-2'], { ...open, state: 'answered' })).toEqual(['assigned', 'Assigned to impl-2 · The coordinator answered'])
  })
  it('a human_only pick (an agent’s create) that asked a person: says why once, and not that the board is unsure', () => {
    const l = requestLine(open, { sure: false, reason: 'human_only', n: 0 }, { ...base, holders: ['lead'] })
    expect(l.head + l.words).toBe("Not assigned: an admin has made assignees a person's choice · Waiting for the coordinator to assign it · lead")
    // The bold head holds its colon, as step 1's "Not assigned:" does.
    expect(l.head).toBe('Not assigned:')
  })
  it('answered without an assignee, or closed: never Waiting', () => {
    expect(requestLine({ ...open, state: 'answered' }, unsure, { ...base, assignees: [] }).words).toBe(' (best match impl-1, 1 similar ticket) · The coordinator answered')
    expect(requestLine({ ...open, state: 'closed' }, unsure, { ...base, assignees: [] }).words).toBe(' (best match impl-1, 1 similar ticket) · The request to the coordinator was closed')
  })
  it('closed or superseded on an assigned ticket: its assignees now, as an answered one, not "Not sure who fits"', () => {
    for (const state of ['closed', 'superseded'] as const) {
      const l = requestLine({ ...open, state }, unsure, base)
      expect([l.state, l.head + l.words]).toEqual(['assigned', `Assigned to impl-1 · The request to the coordinator was ${state}`])
    }
  })
  it('links the answer where the stream holds it, else the request itself; nothing while open', () => {
    const w: AssignRequest = { ...open, state: 'withdrawn', reason: 'assigned to impl-1 by plan-1' }
    expect(requestLink(w, { state: 'assigned' }, 'e_9')).toEqual({ entry: 'e_9', label: 'its answer', aria: "the coordinator's answer" })
    expect(requestLink(w, { state: 'assigned' }, undefined)).toEqual({ entry: 'e_1', label: 'the request' })
    expect(requestLink(open, { state: 'open' }, undefined)).toBeUndefined()
    expect(requestLink({ to: 'role:coordinator', unasked: 'none' }, { state: 'other' }, undefined)).toBeUndefined()
  })
  it('keeps each separator from starting a line', () => {
    expect(keepSeparators('Not sure who fits · Waiting · plan-1')).toBe('Not sure who fits\u00a0· Waiting\u00a0· plan-1')
  })
})

describe('ticketLine with nobody asked: each unasked says why', () => {
  const o = { type: 'bug', inReady: true, ready: 'Ready' }
  const why = (unasked: AssignRequest['unasked'], more: Partial<Parameters<typeof ticketLine>[1]> = {}) => {
    const l = ticketLine(unsure, { ...o, request: { to: 'role:coordinator', unasked }, viewer: 'lead', creator: 'lead', ...more })
    return l.sure ? '' : l.words.slice(l.words.indexOf('Ready.') + 7)
  }
  it('none, no_holder, human_only and self', () => {
    expect(why('none')).toBe('Nobody was asked to assign it: this workspace asks nobody when the board is not sure.')
    expect(why('no_holder')).toBe('Nobody was asked to assign it: nobody here holds the coordinator role.')
    expect(why('human_only')).toBe("Nobody was asked to assign it: an admin has made assignees a person's choice, and only agents hold the coordinator role.")
    expect(why('self')).toBe('You hold the coordinator role, so nobody else was asked.')
    expect(why('self', { viewer: 'sam' })).toBe('lead holds the coordinator role, so nobody else was asked.')
  })
  it('a human_only pick with only agents holding the role: the admin’s choice is said once', () => {
    const l = ticketLine({ sure: false, reason: 'human_only', n: 0 }, { ...o, request: { to: 'role:coordinator', unasked: 'human_only' } })
    expect(l).toEqual({ sure: false, words: "Not assigned: an admin has made assignees a person's choice. Nobody was asked to assign it: only agents hold the coordinator role." })
  })
  it('adds nothing without a request', () => {
    expect(ticketLine(unsure, o)).toEqual({ sure: false, words: 'Not assigned: the board is not sure (best match impl-1, 1 similar ticket). Any agent whose role may start it can take it now it is in Ready.' })
  })
})

describe('coordinatorHint: an admin, where nobody holds the role', () => {
  it('shows for an admin when nobody was asked for want of a holder, and none holds it now', () => {
    expect(coordinatorHint({ to: 'role:coordinator', unasked: 'no_holder' }, { admin: true, members: team.filter((m) => m !== plan1) })).toBe(
      'Give an agent the coordinator role to have it decide when the board is not sure:',
    )
  })
  it('not for a member, not once someone holds the role, not for another unasked', () => {
    const req: AssignRequest = { to: 'role:coordinator', unasked: 'no_holder' }
    expect(coordinatorHint(req, { admin: false, members: [] })).toBeUndefined()
    expect(coordinatorHint(req, { admin: true, members: team })).toBeUndefined()
    expect(coordinatorHint({ unasked: 'none' }, { admin: true, members: [] })).toBeUndefined()
  })
})

describe('holderSessions', () => {
  it('reads live and last used from the holder’s connections; unknown with none listed', () => {
    const rows = [
      { agent: 'plan-1', live_sessions: 0, last_used_at: 5 },
      { agent: 'plan-1', live_sessions: 0, last_used_at: 9 },
      { agent: 'impl-1', live_sessions: 2 },
    ]
    expect(holderSessions(['plan-1', 'impl-1', 'rev-1'], rows)).toEqual({ 'plan-1': { live: false, lastUsed: 9 }, 'impl-1': { live: true } })
  })
})

describe('askedAutomatically: the caption on the request', () => {
  it('from the entry’s fields, or the ticket’s request naming the row', () => {
    expect(askedAutomatically('e_1', { assign_request: true }, undefined)).toBe(true)
    expect(askedAutomatically('e_1', undefined, 'e_1')).toBe(true)
    expect(askedAutomatically('e_2', {}, 'e_1')).toBe(false)
  })
})

describe('New ticket: the preview where the server would ask', () => {
  const cfg = { workflow: { states: [{ name: 'ready', category: 'ready' }] } } as unknown as Config
  const o = { type: 'bug', state: 'Ready', ready: 'Ready', filesIn: true }
  it('asks the role when the board is not sure and someone else holds it', () => {
    const ask = wouldAsk(unsure, { cfg, members: team, viewer: 'lead' })
    expect(ask).toEqual({ to: 'role:coordinator', holders: ['plan-1'] })
    expect(newTicketLine(unsure, { ...o, ask }).line).toBe('Automatic: nobody yet. The board is not sure (best match impl-1, 1 similar ticket). The coordinator, plan-1, will be asked to assign it.')
  })
  it('asks nobody for a sure pick, unsure_to none, no holder, only the viewer, or agents only under human_only_fields', () => {
    expect(wouldAsk({ sure: true, to: 'impl-2', reason: 'similar', n: 3 }, { cfg, members: team, viewer: 'lead' })).toBeUndefined()
    expect(wouldAsk(unsure, { cfg: { ...cfg, assign: { unsure_to: 'none' } } as Config, members: team, viewer: 'lead' })).toBeUndefined()
    expect(wouldAsk(unsure, { cfg, members: [team[0]], viewer: 'lead' })).toBeUndefined()
    expect(wouldAsk(unsure, { cfg, members: [member('lead', ['coordinator'], { kind: 'human', access: 'admin' })], viewer: 'lead' })).toBeUndefined()
    expect(wouldAsk(unsure, { cfg: { ...cfg, human_only_fields: ['assignees'] } as Config, members: team, viewer: 'lead' })).toBeUndefined()
    // As the server: a person co-holder is asked under human_only_fields; the viewer co-holding asks the others.
    expect(wouldAsk(unsure, { cfg: { ...cfg, human_only_fields: ['assignees'] } as Config, members: [...team, member('sam', ['coordinator'], { kind: 'human', access: 'member' })], viewer: 'lead' })).toEqual({ to: 'role:coordinator', holders: ['plan-1', 'sam'] })
    expect(wouldAsk(unsure, { cfg, members: [...team, member('lead', ['coordinator'], { kind: 'human', access: 'admin' })], viewer: 'lead' })).toEqual({ to: 'role:coordinator', holders: ['plan-1'] })
    // A disabled holder is no holder: nobody, or the creator alone.
    const off = member('plan-1', ['coordinator'], { disabled: true })
    expect(wouldAsk(unsure, { cfg, members: [team[0], off], viewer: 'lead' })).toBeUndefined()
    expect(wouldAsk(unsure, { cfg, members: [member('lead', ['coordinator'], { kind: 'human', access: 'admin' }), off], viewer: 'lead' })).toBeUndefined()
  })
  it('under human_only_fields only people count as holders who could set the assignee, and an agent creator never does', () => {
    const humanOnly = { ...cfg, human_only_fields: ['assignees'] } as Config
    const lead = member('lead', ['coordinator'], { kind: 'human', access: 'admin' })
    // A person whose other holders are agents asks nobody (self).
    expect(wouldAsk(unsure, { cfg: humanOnly, members: [lead, plan1], viewer: 'lead' })).toBeUndefined()
    expect(wouldAsk(unsure, { cfg, members: [lead, plan1], viewer: 'lead' })).toEqual({ to: 'role:coordinator', holders: ['plan-1'] })
    // An agent creator beside one person asks that person.
    expect(wouldAsk(unsure, { cfg: humanOnly, members: [lead, plan1], viewer: 'plan-1' })).toEqual({ to: 'role:coordinator', holders: ['lead'] })
    // An agent creator alone among agents: human_only, nobody.
    expect(wouldAsk(unsure, { cfg: humanOnly, members: [plan1, member('plan-2', ['coordinator'])], viewer: 'plan-1' })).toBeUndefined()
    // Without ask, the step 1 words.
    expect(newTicketLine(unsure, o).line).toMatch(/Any agent whose role may start it can take it once it is in Ready\.$/)
  })
})
