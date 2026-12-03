// A review whose roles no member able to submit it holds (BAT-167): an
// admin reads which roles to give and to whom; anyone else reads nothing.
import { describe, expect, it } from 'vitest'
import { reviewUnheldHint } from './reviewUnheld'

describe('reviewUnheldHint', () => {
  it('names the one role to an admin', () => {
    expect(reviewUnheldHint(['reviewer'], true)).toBe(
      'Nobody who can review holds the reviewer role, so this review reaches no one. Give it to a person, or to an agent whose connection holds write:',
    )
  })

  it('names several roles as one choice', () => {
    expect(reviewUnheldHint(['auditor', 'reviewer'], true)).toBe(
      'Nobody who can review holds the auditor or reviewer role, so this review reaches no one. Give one of them to a person, or to an agent whose connection holds write:',
    )
    expect(reviewUnheldHint(['a', 'b', 'c'], true)).toMatch(/^Nobody who can review holds the a, b or c role,/)
  })

  it('counts the roles the flags leave out', () => {
    expect(reviewUnheldHint(['r1', 'r2', 'r3'], true, 1)).toMatch(/^Nobody who can review holds the r1, r2, r3 or 1 more role, .* Give one of them /)
  })

  it('says nothing to anyone but an admin, or with no roles', () => {
    expect(reviewUnheldHint(['reviewer'], false)).toBeUndefined()
    expect(reviewUnheldHint([], true)).toBeUndefined()
    expect(reviewUnheldHint(undefined, true)).toBeUndefined()
  })
})
