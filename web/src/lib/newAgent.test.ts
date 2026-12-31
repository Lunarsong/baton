// What an admin who makes an agent reads, before and when it is refused (BAT-322).
import { describe, expect, it } from 'vitest'
import { ApiError, type ProblemDoc } from '../api/client'
import { madeAgentWords, newNameHint, proposalRefused, refusedWords, requestRefused, runners } from './newAgent'

const now = new Date(2026, 11, 31, 12).getTime()
const x = { name: 'rev-l3', ws: 'PA', wsName: 'Project A', operator: false, now }
const refusal = (code: string, more: object = {}) => ({ type: '', title: '', status: 400, code, detail: 'The server’s words.', fix: '', retryable: false, ...more }) as ProblemDoc
const name = (more: object = {}) => refusal('validation_failed', { field: 'handle', ...more })

describe('a new agent for a workspace', () => {
  it('says what a new name does, who answers for it and who sees it', () => {
    expect(newNameHint('PA', ['lead'])).toBe('A new name makes a new agent, for PA only. You answer for it, and lead sees that you made it.')
    expect(newNameHint('PA', ['lead', 'ops'])).toContain('and lead and ops see that you made it.')
    expect(newNameHint('PA', [])).toContain('and the person who runs this server sees that you made it.')
    expect(runners([{ handle: 'lead', operator: true }, { handle: 'gone', operator: true, disabled: true }, { handle: 'pat', operator: false }])).toEqual(['lead'])
  })
  it('refuses a name in one sentence that says what to do next, under the name', () => {
    expect(refusedWords(name({ like: 'rev-13' }), x)).toEqual({ at: 'name', name: 'rev-l3', text: 'rev-l3 reads like rev-13: choose a different name.' })
    // One the reader may not see is not named, only that there is one.
    expect(refusedWords(name(), x)).toEqual({ at: 'name', name: 'rev-l3', text: 'A name that reads like rev-l3 is in use on this server: choose a different one.' })
    expect(refusedWords(name({ taken: true }), x)).toEqual({ at: 'name', name: 'rev-l3', taken: true, text: 'rev-l3 is in use on this server: choose a different name, or add it if it is the agent you mean.' })
  })
  it('asks an operator, who may make it anyway', () => {
    expect(refusedWords(refusal('confirmation_required', { needed: ['like_handle'], like: 'rev-13' }), { ...x, operator: true })).toEqual({
      at: 'name',
      name: 'rev-l3',
      like: 'rev-13',
      text: 'rev-l3 reads like rev-13: choose a different name, or make it anyway.',
    })
    // The confirmation of a connection's powers is not this one.
    expect(refusedWords(refusal('confirmation_required', { needed: ['decide'] }), x)).toBeUndefined()
  })
  it('says from when the month’s limit lets the next one be made, and who can make it now, whatever the name', () => {
    const full = refusal('access_required', { limit: 10, next_at: new Date(2027, 0, 12, 16, 5).getTime(), who_can: { actors: ['lead'] } })
    expect(refusedWords(full, x)).toEqual({ at: 'name', text: 'PA’s admins have made 10 new agents in 30 days, the most they may: make the next one from 12\u00a0Jan\u00a02027, or ask lead to make it now.' })
    expect(refusedWords({ ...full, who_can: undefined }, x)!.text).toContain('or ask the person who runs this server to make it now.')
  })
  it('says who made which agent, for which workspace, by its key to one who does not see it', () => {
    const r = { by: 'pat', object: 'rev-13', what: 'pat made the agent rev-13 for PA; to undo it, disable the account' }
    expect([madeAgentWords(r, 'Project A'), madeAgentWords(r)]).toEqual(['pat made the agent rev-13 for Project A', 'pat made the agent rev-13 for PA'])
  })
  it('says of a proposed agent’s name what it reads like, and what to do', () => {
    const like = new ApiError(refusal('confirmation_required', { like: 'rev-13' }))
    const words = 'rev-l3 reads like rev-13: people may take one for the other. Deny it, or tick “Make it anyway” and approve it again.'
    expect(proposalRefused({ operation: 'agent.create', body: { handle: 'rev-l3' } }, like)).toBe(words)
    const as = [proposalRefused({ operation: 'connection.add', body: {} }, like), proposalRefused({ operation: 'agent.create', body: {} }, new ApiError(refusal('request_closed')))]
    expect(as).toEqual([undefined, undefined])
  })
  it('says of a request’s card what changed while it was open: it is read again, or is another’s to approve', () => {
    const of = { new_agent: true, workspaces: [{ workspace: 'PA', role: 'reviewer' }] }
    const says = (p: ProblemDoc) => requestRefused(of, new ApiError(p))
    const again = 'Something changed while this card was open. It was read again, and says what you can do now.'
    const changed = [refusal('agent_exists'), refusal('validation_failed', { field: 'agent', like: 'rev-13' }), refusal('access_required', { next_at: now }), refusal('confirmation_required', { like: 'rev-13' })]
    expect(changed.map(says)).toEqual([again, again, again, again])
    expect([refusal('access_required', { who_can: { actors: ['lead'] } }), refusal('not_found')].map(says)).toEqual(['You don’t look after PA now, or it is archived: ask lead to approve it.', 'You don’t look after PA now, or it is archived: ask the person who runs this server to approve it.'])
    // A refusal that names nobody: whom the page read before.
    expect(requestRefused(of, new ApiError(refusal('not_found')), ['ops'])).toContain('ask ops to approve it.')
    // What did not change with the card is shown as it comes.
    expect([refusal('validation_failed', { field: 'scopes' }), refusal('confirmation_required'), refusal('internal')].map(says)).toEqual([undefined, undefined, undefined])
    expect(requestRefused({ ...of, new_agent: false }, new ApiError(changed[0]))).toBeUndefined()
  })
  it('tells one who lost the role whom to ask, and an operator to restore an archived workspace', () => {
    expect(refusedWords(refusal('access_required', { who_can: { actors: ['lead', 'ops'] } }), x)).toEqual({ at: 'form', text: 'You don’t look after Project A now, or it is archived: ask lead or ops to add rev-l3.' })
    expect(refusedWords(refusal('access_required'), { ...x, runs: ['lead'] })!.text).toContain('ask lead to add rev-l3.')
    expect(refusedWords(refusal('access_required'), { ...x, operator: true })).toBeUndefined()
    expect(refusedWords(refusal('workspace_archived'), { ...x, operator: true })!.text).toBe('Project A is archived: restore it first.')
  })
})
