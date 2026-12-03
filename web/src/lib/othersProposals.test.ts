import { describe, expect, it } from 'vitest'
import { othersProposals } from './focusDraft'

// proposal.list holds the caller's own web focus proposals too (R262):
// Approve, the Dashboard and the Arcs banner list only those the caller may approve.
describe('othersProposals (never one\'s own proposal to approve)', () => {
  const rows = [
    { key: 'PA-P1', proposer: 'ria' },
    { key: 'PA-P2', proposer: 'plan-1' },
    { key: 'PA-P3', proposer: 'lead' },
  ]
  it('drops the viewer\'s own and keeps the rest', () => {
    expect(othersProposals(rows, 'ria').map((p) => p.key)).toEqual(['PA-P2', 'PA-P3'])
  })
  it('keeps every one while the viewer is unknown, and reads an empty list as none', () => {
    expect(othersProposals(rows, undefined)).toHaveLength(3)
    expect(othersProposals(null, 'ria')).toEqual([])
  })
})
