import { describe, expect, it } from 'vitest'
import { checkHandle, checkNewPassword } from './password'

describe('checkNewPassword', () => {
  it('takes 12 to 256 characters, counted as characters', () => {
    expect(checkNewPassword('x'.repeat(11), 'x'.repeat(11)).password).toBe('At least 12 characters.')
    expect(checkNewPassword('é'.repeat(12), 'é'.repeat(12))).toEqual({})
    expect(checkNewPassword('x'.repeat(257), 'x'.repeat(257)).password).toBe('At most 256 characters.')
  })
  it('refuses the handle and a mismatch', () => {
    expect(checkNewPassword('lead-account', 'lead-account', 'lead-account').password).toBe('It must not be the handle.')
    expect(checkNewPassword('correct horse battery', 'correct horse batteyr').again).toBe('The two passwords differ.')
  })
})

describe('checkHandle', () => {
  it('takes the API pattern', () => {
    expect(checkHandle('impl-1')).toBe('')
    expect(checkHandle('Lead')).not.toBe('')
    expect(checkHandle('')).toBe('Required.')
  })
})
