import { describe, expect, it } from 'vitest'
import type { Membership } from '../api/types'
import { keyHint, keyTypedError, landing } from './Setup'

const m = (workspace: string) => ({ workspace }) as Membership

describe('setup names the first workspace (R364)', () => {
  it('lands on the board of the workspace the operator named, not the first listed', () => {
    expect(landing([m('PA'), m('STU')], 'STU')).toBe('/w/STU/board')
    expect(landing([m('BASIC'), m('STU')], 'STU')).toBe('/w/STU/board')
  })
  it('falls back to the first workspace, then to the Dashboard', () => {
    expect(landing([m('PA')], 'STU')).toBe('/w/PA/board')
    expect(landing([], 'STU')).toBe('/')
    expect(landing(undefined, 'STU')).toBe('/')
  })
  it('names a key that breaks the rule as it is typed, and leaves a short one for the send', () => {
    expect(keyTypedError('')).toBe('')
    expect(keyTypedError('S')).toBe('')
    expect(keyTypedError('STU1')).toBe('')
    expect(keyTypedError('1S')).toBe('Letters and digits only, starting with a letter.')
    expect(keyTypedError('S-1')).toBe('Letters and digits only, starting with a letter.')
  })
  it('shows the rules and the ticket keys the key makes', () => {
    expect(keyHint('')).toBe('2 to 10 capital letters or digits, starting with a letter. It prefixes ticket keys, as PA does in PA-7.')
    expect(keyHint('STU')).toBe('2 to 10 capital letters or digits, starting with a letter. Its tickets read STU-1, STU-2.')
  })
})
