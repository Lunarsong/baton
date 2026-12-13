import { describe, expect, it } from 'vitest'
import { bandLine, bandTitle, dropOf, restoreDialog } from './restore'

const now = Date.UTC(2026, 11, 13, 12, 0)
const H = 3_600_000
const moves = [
  { at: now - 5 * H, actor: { handle: 'plan-1' }, data: { from: 'to-shape', to: 'shaping' } },
  { at: now - 2 * H, actor: { handle: 'lead-coord' }, data: { from: 'shaping', to: 'dropped', reason: ' no budget this quarter ', as_coordinator: true } },
]

describe('the dropped band (BAT-D56 B)', () => {
  it('says who dropped it, when and why, marking a coordinator', () => {
    expect(bandTitle(dropOf(moves, 'dropped'), 'Dropped', now)).toBe('Dropped 2 h ago by lead-coord (coordinator): no budget this quarter')
  })
  it('names a person with no mark', () => {
    const byLead = [{ at: now - 2 * H, actor: { handle: 'lead' }, data: { to: 'dropped', reason: 'no budget' } }]
    expect(bandTitle(dropOf(byLead, 'dropped'), 'Dropped', now)).toBe('Dropped 2 h ago by lead: no budget')
  })
  it('reads the last drop, and says only the state when none is read', () => {
    const twice = [...moves, { at: now - 3 * H, actor: { handle: 'x' }, data: { to: 'shaping' } }, { at: now - H, actor: { handle: 'lead' }, data: { to: 'dropped', reason: 'again' } }]
    expect(dropOf(twice, 'dropped')?.by).toBe('lead')
    expect(bandTitle(dropOf([], 'dropped'), 'Dropped', now)).toBe('Dropped')
  })
  it('says where Restore goes and what stays ended', () => {
    expect(bandLine('Shaping')).toBe('It was in Shaping. Restore puts it back there; its claims and waits stay ended.')
    expect(restoreDialog('PA-9', 'Shaping')).toEqual({
      title: 'Restore PA-9 to Shaping?',
      words: ['PA-9 goes back to Shaping, unclaimed. Claims and waits the drop ended stay ended.', 'Your reason is kept on the project.'],
      send: 'Restore',
    })
  })
})
