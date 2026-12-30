// Check rows say what a decision's answer or default chose, and who chose
// it, as needs.html draws them (2c's review round 1, S4).
import { describe, expect, it } from 'vitest'
import { chosenWords, focusArcKeys, focusHead, unnamedWords } from './rows'

describe('a focus proposal’s head (Dashboard and the Arcs banner)', () => {
  it('names a dropped exception the proposal removes out of the focus, never to Later, and reads its arc for that (R409)', () => {
    const focus = { now_max: 3, loose_at: 1, now: [{ arc: 'PA-20', at_least: 0 }], next: [], paused: [{ arc: 'PA-14', except: ['PA-17'] }] }
    const body = { expected_version: 4, now_max: 3, loose_at: 1, now: [{ arc: 'PA-20', at_least: 0 }], next: [], paused: [{ arc: 'PA-14', except: [] }] }
    const keys = focusArcKeys(focus, body)
    expect(keys).toContain('PA-17')
    const arcs = new Map([
      ['PA-17', { title: 'Typo hints in the search box', category: 'closed' }],
      ['PA-14', { title: 'Search that forgives typos', category: 'active' }],
    ])
    expect(focusHead(focus, body, keys, arcs, Date.parse('2026-11-14T10:30:00'))).toEqual({ text: 'PA-17 Typo hints in the search box out of the focus', arc: 'PA-17' })
  })
})

describe('chosenWords', () => {
  it('says the default taken, or who answered for the viewer, with the option and its label', () => {
    expect(chosenWords({ source: 'default_applied', option: 'B', answer: 'Round per line' })).toBe('Took its default: B, Round per line')
    expect(chosenWords({ source: 'agent_answer', actor: 'impl-1', option: 'A', answer: 'Keep the old coupon table for 30 days' })).toBe(
      'impl-1 answered for you: A, Keep the old coupon table for 30 days',
    )
    expect(chosenWords({ source: 'answered_for_you', actor: 'pat', answer: 'Ship it on Monday' })).toBe('pat answered for you: Ship it on Monday')
  })
  it('leaves a row with nothing chosen to its own words', () => {
    expect(chosenWords({ source: 'agent_answer', actor: 'impl-1' })).toBeUndefined()
    expect(chosenWords({ source: 'moot', option: 'A' })).toBeUndefined()
  })
})

describe('a question that names no one', () => {
  it('says why it is the reader’s, and that they are assigned only when they are (BAT-310)', () => {
    expect(unnamedWords('assigned')).toBe('naming no one; you are assigned')
    expect(unnamedWords('mentioned')).toBe('mentioning you')
    expect(unnamedWords('responsible')).toBe('naming no one; you are responsible for it')
    expect(unnamedWords('any_human')).toBe('naming no one')
  })
})
