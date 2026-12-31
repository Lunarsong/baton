// The hint beside an arc's state (R410): at most one. "N changed since you
// looked" when the viewer's marker has changes past it; else "Changed <time>
// ago" when the arc or a child changed in the last 24 hours; else none, and
// Quiet says the rest. Last change counts the arc's tickets. The tip lists
// each changed key with its state, "waits on you" for one owed by the viewer.
import { describe, expect, it } from 'vitest'
import { arcHint, lastChangeAt, recentWords, sinceWords } from './arcs'

const NOW = Date.parse('2026-11-15T12:00:00')
const H = 3_600_000
const since = (count: number, keys: string[] = []) => ({ count, keys, since_seq: 40, since_at: 1 })

describe('arcHint', () => {
  it('says what changed since the viewer looked before when it last moved', () => {
    expect(arcHint(since(3, ['PA-9', 'PA-8', 'PA-6']), NOW - 2 * H, NOW)).toEqual({ kind: 'changed', count: 3, keys: ['PA-9', 'PA-8', 'PA-6'] })
  })
  it('says when it changed, within 24 hours, when nothing changed since the look or there was no look', () => {
    expect(arcHint(since(0), NOW - 2 * H, NOW)).toEqual({ kind: 'recent', at: NOW - 2 * H })
    expect(arcHint(undefined, NOW - 23 * H, NOW)).toEqual({ kind: 'recent', at: NOW - 23 * H })
  })
  it('gives no hint for an arc quiet for a day or more, nor one with no last_at, so Quiet speaks', () => {
    expect(arcHint(since(0), NOW - 24 * H, NOW)).toBeUndefined()
    expect(arcHint(undefined, undefined, NOW)).toBeUndefined()
  })
  it('still says what changed since a look days ago, though nothing moved today', () => {
    expect(arcHint(since(1, ['PA-6']), NOW - 50 * H, NOW)).toEqual({ kind: 'changed', count: 1, keys: ['PA-6'] })
  })
})

describe('the hint in words', () => {
  it('says Changed and how long ago', () => {
    expect(recentWords(NOW - 2 * H, NOW)).toBe('Changed 2 h ago')
    expect(recentWords(NOW - 10_000, NOW)).toBe('Changed just now')
  })
  it('lists each key with its state, waits on you for the viewer’s, and a key with no state read alone', () => {
    const states: Record<string, string> = { 'PA-6': 'Done', 'PA-8': 'In progress', 'PA-9': 'Ready' }
    expect(sinceWords(['PA-6', 'PA-8', 'PA-9', 'PA-11'], (k) => states[k], (k) => k === 'PA-8')).toEqual([
      { key: 'PA-6', words: 'done' },
      { key: 'PA-8', words: 'waits on you' },
      { key: 'PA-9', words: 'ready' },
      { key: 'PA-11', words: '' },
    ])
  })
})

describe('lastChangeAt', () => {
  it('counts the arc’s tickets: the later of its own change and last_at', () => {
    expect(lastChangeAt(NOW - 5 * H, { last_at: NOW - 60_000 })).toBe(NOW - 60_000)
    expect(lastChangeAt(NOW - 60_000, { last_at: NOW - 5 * H })).toBe(NOW - 60_000)
    expect(lastChangeAt(NOW - 5 * H, undefined)).toBe(NOW - 5 * H)
    expect(lastChangeAt(undefined, undefined)).toBeUndefined()
  })
})
