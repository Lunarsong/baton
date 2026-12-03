import { describe, expect, it } from 'vitest'
import { accessChoices, accessFor } from './members'

describe('accessChoices (ui_access_by_kind)', () => {
  it("offers an agent only access agent, and a human every access but agent", () => {
    expect(accessChoices('agent')).toEqual(['agent'])
    expect(accessChoices('human')).toEqual(['admin', 'member', 'viewer'])
    expect(accessChoices(undefined)).toEqual(['admin', 'member', 'viewer', 'agent'])
  })
  it('moves the access to one the member can hold', () => {
    expect(accessFor('agent', 'member')).toBe('agent')
    expect(accessFor('human', 'agent')).toBe('admin')
    expect(accessFor('human', 'viewer')).toBe('viewer')
  })
})
