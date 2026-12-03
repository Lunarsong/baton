// A focus proposal's changes are worded as Change focus words them (R409):
// a done or dropped arc it takes out of a pause's exceptions is placed by
// Done or Dropped, listed inside its pause, then out of the focus, never
// running on or in Later, and the page's title says so.
import { describe, expect, it } from 'vitest'
import { draftOf, moveTo, proposalHead, setExcept, type ChangeRow } from '../../lib/focusDraft'
import { proposalItems } from './FocusProposal'

const NOW = Date.parse('2026-11-14T10:30:00')
const flat = (items: ChangeRow[][]) => items.map((rows) => rows.map((r) => `${r.sign} ${r.place} ${r.what}${r.note ? ` · ${r.note}` : ''}`).join(' / '))
const focus = { now_max: 3, loose_at: 1, now: [{ arc: 'PA-14', at_least: 0 }], next: [], paused: [] }
const byKey = new Map([
  ['PA-14', { category: 'active' }],
  ['PA-26', { category: 'backlog' }],
  ['PA-17', { category: 'closed' }],
])

describe('a focus proposal’s changes', () => {
  it('place a dropped exception it removes by Dropped, out of the focus, and an open one as before (R409)', () => {
    const before = moveTo(draftOf(focus), 'PA-14', 'paused', ['PA-26', 'PA-17'])
    const dropped = proposalItems(before, setExcept(before, 'PA-14', ['PA-26']), byKey, NOW)
    expect(flat(dropped)).toEqual(['- Dropped PA-17 · listed inside PA-14 / + Dropped PA-17 · out of the focus'])
    expect(proposalHead(dropped, (k) => (k === 'PA-17' ? 'Typo hints in the search box' : undefined))).toBe('Typo hints in the search box out of the focus')
    const open = moveTo(draftOf(focus), 'PA-14', 'paused', ['PA-26'])
    expect(flat(proposalItems(open, setExcept(open, 'PA-14', []), byKey, NOW))).toEqual(['- Runs on PA-26 · inside PA-14 / + Later PA-26'])
  })
})
