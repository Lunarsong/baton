// Ruling R94: the addressee list, the warning when a request comes back to
// the asker, and the kinds an agent may answer, judged as the server's
// agentCould (internal/decision/authority.go) judges them.
import { describe, expect, it } from 'vitest'
import type { ConnectionRow, MemberView } from '../api/types'
import { addresseeOptions, agentMayAnswer, backToAsker, decideScope, defaultAddressee, kindsForAgent, roleAgentsMayAnswer, whyAgentMayNot } from './addressees'
import { SEED_KINDS } from './decisions'

const member = (handle: string, kind: 'human' | 'agent', roles: string[], access: MemberView['access'] = kind === 'agent' ? 'agent' : 'member'): MemberView => ({ handle, kind, roles, access, display_name: handle, version: 1 })

const members = [member('lead', 'human', ['owner'], 'admin'), member('rev', 'human', ['reviewer']), member('watcher', 'human', [], 'viewer'), member('coord-1', 'agent', ['coordinator']), member('impl-1', 'agent', ['implementer'])]

describe('addresseeOptions', () => {
  it('groups any human, people, agents (marked) and roles, with no default and never a viewer', () => {
    const o = addresseeOptions(members, { handle: 'rev' })
    expect(o[0]).toEqual({ value: '', label: 'Choose who answers…' })
    expect(o.slice(1).map((x) => [x.group, x.value, x.label])).toEqual([
      ['Anyone', 'any_human', 'Any human'],
      ['People', 'lead', 'lead'],
      ['Agents', 'coord-1', 'coord-1 (agent)'],
      ['Agents', 'impl-1', 'impl-1 (agent)'],
      ['Roles', 'role:coordinator', 'Role coordinator'],
      ['Roles', 'role:implementer', 'Role implementer'],
      ['Roles', 'role:owner', 'Role owner'],
      ['Roles', 'role:reviewer', 'Role reviewer'],
    ])
  })

  it('leaves the asker out of a question, and marks them when a decision offers them', () => {
    expect(addresseeOptions(members, { handle: 'lead' }).some((x) => x.value === 'lead')).toBe(false)
    expect(addresseeOptions(members, { handle: 'lead' }, { self: true }).find((x) => x.value === 'lead')?.label).toBe('lead (you)')
  })
})

describe('defaultAddressee (ui_question_default; R306, a question\'s addressee)', () => {
  const lead = { handle: 'lead' }
  it("is who works the ticket, the live claim's holder, ahead of the summary's agent and the one assignee", () => {
    expect(defaultAddressee({ holder: 'coord-1', assignees: ['rev'], summaryBy: { handle: 'impl-1', kind: 'agent' }, members, asker: lead })).toBe('coord-1')
    // A holder who cannot answer, or the asker, is passed over.
    expect(defaultAddressee({ holder: 'lead', assignees: ['rev'], members, asker: lead })).toBe('rev')
    expect(defaultAddressee({ holder: 'watcher', assignees: [], summaryBy: { handle: 'impl-1', kind: 'agent' }, members, asker: lead })).toBe('impl-1')
  })

  it('else the agent that last updated the summary, ahead of the one assignee', () => {
    expect(defaultAddressee({ assignees: ['rev'], summaryBy: { handle: 'impl-1', kind: 'agent' }, members, asker: lead })).toBe('impl-1')
    expect(defaultAddressee({ assignees: [], summaryBy: { handle: 'impl-1', kind: 'agent' }, members, asker: lead })).toBe('impl-1')
    expect(defaultAddressee({ assignees: ['impl-1', 'rev'], summaryBy: { handle: 'coord-1', kind: 'agent' }, members, asker: lead })).toBe('coord-1')
  })

  it("else the ticket's one assignee", () => {
    expect(defaultAddressee({ assignees: ['impl-1'], members, asker: lead })).toBe('impl-1')
    expect(defaultAddressee({ assignees: ['rev'], summaryBy: { handle: 'rev', kind: 'human' }, members, asker: lead })).toBe('rev')
  })

  it('never the asker, a person who edited the summary, a viewer or a stranger: then the asker chooses', () => {
    expect(defaultAddressee({ assignees: ['lead'], members, asker: lead })).toBe('')
    expect(defaultAddressee({ assignees: ['lead'], summaryBy: { handle: 'impl-1', kind: 'agent' }, members, asker: lead })).toBe('impl-1')
    expect(defaultAddressee({ assignees: [], summaryBy: { handle: 'rev', kind: 'human' }, members, asker: lead })).toBe('')
    expect(defaultAddressee({ assignees: ['watcher'], members, asker: lead })).toBe('')
    expect(defaultAddressee({ assignees: ['gone-1'], members, asker: lead })).toBe('')
  })
})

describe('backToAsker', () => {
  const lead = { handle: 'lead', roles: ['owner'], human: true }
  it('says when a request comes back to the asker', () => {
    expect(backToAsker('role:owner', lead)).toBe('This goes to you, as role owner: you could answer it yourself.')
    expect(backToAsker('lead', lead)).toBe('This goes to you: you would answer it yourself.')
    expect(backToAsker('any_human', lead)).toBe('Any human may answer it, you included.')
  })
  it('says nothing for someone else, or before a choice', () => {
    expect(backToAsker('coord-1', lead)).toBe('')
    expect(backToAsker('role:reviewer', lead)).toBe('')
    expect(backToAsker('', lead)).toBe('')
  })
})

describe('the kinds an agent may answer', () => {
  const kind = (n: string) => SEED_KINDS.find((k) => k.name === n)!
  it('follows the seed: technical for any agent, process for a coordinator, never a human-only kind', () => {
    expect(kindsForAgent(SEED_KINDS, { roles: ['coordinator'] }).may.map((k) => k.name)).toEqual(['process', 'technical'])
    expect(kindsForAgent(SEED_KINDS, { roles: ['implementer'] }).may.map((k) => k.name)).toEqual(['technical'])
    for (const n of ['reversal', 'product-direction', 'merge', 'scope']) expect(agentMayAnswer(kind(n), { roles: ['coordinator'] }), n).toBe(false)
  })
  it('names why a kind is not offered', () => {
    expect(whyAgentMayNot(kind('scope'))).toBe('scope is humans only')
    expect(whyAgentMayNot(kind('process'))).toBe('process needs an agent with role coordinator')
  })
  it('lets agents answer through a role only where one holds it, and never through role owner', () => {
    expect(roleAgentsMayAnswer(kind('process'), 'coordinator', members)).toBe(true)
    expect(roleAgentsMayAnswer(kind('process'), 'implementer', members)).toBe(false)
    expect(roleAgentsMayAnswer(kind('technical'), 'reviewer', members)).toBe(false)
    expect(roleAgentsMayAnswer({ name: 'x', answerable_by: ['any'] }, 'owner', [...members, member('own-bot', 'agent', ['owner'])])).toBe(false)
  })
})

describe('decideScope', () => {
  const connection = (agent: string, host: string, scopes: string[], extra: Partial<ConnectionRow> = {}): ConnectionRow => ({ agent, host_label: host, id: `c_${host}`, scopes, workspaces: ['PA'], responsible: 'lead', live_sessions: 0, version: 1, ...extra })
  it('finds a live connection in the workspace with decide', () => {
    expect(decideScope([connection('coord-1', 'box-a', ['read', 'decide'])], 'coord-1', 'PA', true)).toEqual({ holds: true, connections: ['box-a'], maybe: false })
  })
  it('says a connection whose workspace list was cut only may be in the workspace (review q-07)', () => {
    const cut = connection('coord-1', 'box-a', ['decide'], { workspaces: ['BASIC'], workspaces_count: 3 })
    expect(decideScope([cut], 'coord-1', 'PA', true)).toEqual({ holds: true, connections: ['box-a'], maybe: true })
  })
  it('does not count a revoked connection, another workspace or another agent', () => {
    const ms = [connection('coord-1', 'box-a', ['decide'], { revoked_at: 1 }), connection('coord-1', 'box-b', ['decide'], { workspaces: ['PB'] }), connection('impl-1', 'box-c', ['decide'])]
    expect(decideScope(ms, 'coord-1', 'PA', true)).toEqual({ holds: false, sure: true })
  })
  it('is unsure when the caller sees only the connections they answer for', () => {
    expect(decideScope([], 'coord-1', 'PA', false)).toEqual({ holds: false, sure: false })
  })
})
