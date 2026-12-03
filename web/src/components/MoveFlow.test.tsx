// Round 3, R3-19 and R3-20: the move picker says a target column is full
// before it is picked when the page draws the counts (the board), and the
// limit itself when it does not (the ticket page); the server's pending
// "wip" guard, the per-person limits, is not the column's limit.
import { describe, expect, it } from 'vitest'
import type { Config, Target } from '../api/types'
import { owedWords, targetItem } from './MoveFlow'

describe('owedWords', () => {
  it('names each a decision wait asks (R406)', () => {
    expect(owedWords({ party: 'lead', parties: ['lead', 'role:designer'] }, 'ines')).toBe('lead and role designer')
    expect(owedWords({ party: 'ines', parties: ['ines', 'role:designer', 'any_human'] }, 'ines')).toBe('you, role designer and any person')
  })
  it('keeps the party and its actors for a wait on one', () => {
    expect(owedWords({ party: 'role:reviewer', actors: ['rev-1', 'ines'], parties: ['role:reviewer'] }, 'ines')).toBe('role reviewer: rev-1, you')
    expect(owedWords({ party: 'lead' }, 'lead')).toBe('you')
  })
})

const config = { columns: { ready: { wip: 3 } } } as unknown as Config
const ready = { to: 'ready' } as Target

describe('targetItem', () => {
  it('says a full or over-full column from the board’s counts', () => {
    expect(targetItem(config, 'backlog', ready, { ready: 3 }).detail).toBe('ready is full (3 of 3): moving asks first')
    expect(targetItem(config, 'backlog', ready, { ready: 4 }).detail).toBe('ready is over its limit (4 of 3): moving asks first')
    expect(targetItem(config, 'backlog', ready, { ready: 1 }).detail).toBe('WIP limit 3, 1 there now')
  })
  it('says the limit without counts, for every target with one', () => {
    expect(targetItem(config, 'backlog', ready).detail).toBe('WIP limit 3, checked when you move')
    expect(targetItem(config, 'backlog', { ...ready, pending: ['wip'] } as Target).detail).toBe('WIP limit 3, checked when you move')
  })
  it('keeps the other pending guards, not the per-person limits', () => {
    expect(targetItem(config, 'backlog', { to: 'done', pending: ['wip', 'requires_handoff'] } as Target).detail).toBe('checked when you move: a hand-off')
    expect(targetItem(config, 'backlog', { to: 'done' } as Target).detail).toBeUndefined()
  })
})
