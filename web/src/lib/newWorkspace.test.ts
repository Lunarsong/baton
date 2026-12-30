import { describe, expect, it } from 'vitest'
import type { ProposalView } from '../api/types'
import spec from '../../../api/openapi.json'
import { joinCan, joinPowers, newWorkspace, workspaceDenial, workspaceStop } from './newWorkspace'

const p = (body: object, facts: ProposalView['workspace_facts'] = { key_in_use: false }) =>
  ({ key: 'PA-P1', operation: 'workspace.create', body: { key: 'PORT', name: 'The port', admin: 'lead', ...body }, proposed: { by: { handle: 'coord-1' } }, workspace_facts: facts }) as unknown as ProposalView

describe('a proposed workspace its proposer joins', () => {
  it('names who joins, as what', () => {
    expect(newWorkspace(p({}))?.join).toBeUndefined()
    expect(newWorkspace(p({ join: { roles: ['implementer', 'reviewer'], scopes: ['read'] } }))?.join).toEqual({ agent: 'coord-1', roles: 'implementer and reviewer', scopes: ['read'] })
  })
  it('says everything its connection may do there', () => {
    expect(joinCan(['read', 'write', 'propose'])).toBe('It can read, write and propose there, and is not an admin')
    expect(joinCan(['propose', 'write', 'read'])).toBe('It can read, write and propose there, and is not an admin')
    // An arcs level holds those before it, and write holds claim.
    const all = ['read', 'write', 'claim', 'decide', 'propose', 'provision', 'attach', 'arcs_propose', 'arcs', 'arcs_approve']
    expect(joinCan(all)).toBe('It can also read, write, attach files and propose there, and is not an admin')
    expect(joinCan([])).toBe('It is not an admin')
  })
  it('says first, and apart, what a person weighs', () => {
    expect(joinPowers(['read', 'write', 'claim', 'propose', 'attach'])).toBe('')
    expect(joinPowers(['read', 'write', 'claim', 'decide', 'propose', 'provision', 'attach', 'arcs_propose', 'arcs', 'arcs_approve'])).toBe(
      'It can add connections and agents where an admin allows it, change the focus without asking, approve plans, accept outcomes and answer the decisions its roles cover there.',
    )
    // One this page has no words for is named before all.
    expect(joinPowers(['read', 'new_one', 'decide'])).toBe('It can use the permission new_one and answer the decisions its roles cover there.')
  })
  it('has words of its own for each permission the API lists', () => {
    const scopes = (spec as unknown as { components: { schemas: Record<string, { properties: { scopes: { items: { enum: string[] } } } }> } }).components.schemas.WorkspaceJoin!.properties.scopes.items.enum
    expect(scopes.length).toBeGreaterThan(8)
    for (const s of scopes) {
      expect(joinPowers([s])).not.toContain('use the permission')
      expect(joinPowers([s]) || joinCan([s])).toMatch(/^It can (?!there)/)
    }
  })
  it('can’t be approved once that connection has changed, and its denial says so', () => {
    const changed = p({ join: { roles: ['implementer'], scopes: ['read'] } }, { key_in_use: false, join_changed: true })
    expect(workspaceStop(changed)).toBe('The connection coord-1 would join over has changed or ended since, so what this says it can do there is no longer true, and this can’t be approved. Deny it, and coord-1 can propose it again.')
    expect(workspaceDenial(changed)).toBe('Your connection has changed or ended since you proposed this. Propose it again.')
    // A used key is said first: proposing the same again would not help.
    expect(workspaceStop(p({}, { key_in_use: true, join_changed: true }))).toContain('has the key PORT')
  })
})
