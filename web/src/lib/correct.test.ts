import { describe, expect, it } from 'vitest'
import { SEED_KINDS } from './decisions'
import { CORRECT_MS, correctLeftWords, correctMinutesLeft, correction, holdsReversal } from './correct'

describe('correctMinutesLeft (ui_correct_window; slice 2c plan, section 2)', () => {
  it('offers Correct my answer for an hour by the answer’s time, and not after', () => {
    const at = 1_000_000_000
    expect(correctMinutesLeft(at, at + 2 * 60_000)).toBe(58)
    expect(correctMinutesLeft(at, at + CORRECT_MS - 1)).toBe(1)
    expect(correctMinutesLeft(at, at + CORRECT_MS)).toBe(0)
    expect(correctMinutesLeft(at, at + CORRECT_MS + 60_000)).toBe(0)
    expect(correctMinutesLeft(undefined, at)).toBe(0)
    // A page clock read up to 30 s before the answer still says the hour.
    expect(correctMinutesLeft(at, at - 25_000)).toBe(60)
    expect(correctLeftWords(58)).toBe('For 58 more minutes.')
    expect(correctLeftWords(1)).toBe('For 1 more minute.')
  })
})

describe('correction (A6, P-30)', () => {
  it('goes to the person who holds reversal authority, with no ticket blocked', () => {
    expect(holdsReversal(SEED_KINDS, ['owner'])).toBe(true)
    const c = correction({ key: 'PA-D8', handle: 'lead', roles: ['owner'], kinds: SEED_KINDS, blocked: ['PA-21'] })
    expect(c.to).toBe('lead')
    expect(c.words).toBe('You would answer the correction yourself.')
    expect(c.href).toBe('/w/PA/decide/new?supersedes=PA-D8&to=lead&kind=reversal')
  })
  it('goes to role owner otherwise, blocking again what the old decision blocked', () => {
    expect(holdsReversal(SEED_KINDS, ['reviewer'])).toBe(false)
    const c = correction({ key: 'PA-D8', handle: 'pat', roles: ['reviewer'], kinds: SEED_KINDS, blocked: ['PA-21', 'PA-22'] })
    expect(c.to).toBe('role:owner')
    expect(c.words).toBe('Role owner would answer the correction.')
    expect(new URL(c.href, 'http://x').searchParams.get('blocks')).toBe('PA-21,PA-22')
  })
})
