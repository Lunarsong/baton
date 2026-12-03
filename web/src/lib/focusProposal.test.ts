import { describe, expect, it } from 'vitest'
import { approvalRequest } from './approvals'
import { changeItems, draftOf, ownProposal, proposalHead, proposedFocus, staysAsItIs, type Draft } from './focusDraft'

const base: Draft = { release: { name: 'Spring release', date: '2026-11-16' }, now_max: 3, now: [{ arc: 'PA-10', at_least: 1, at_most: 0 }, { arc: 'PA-20', at_least: 1, at_most: 0 }], loose_at: 2, next: ['PA-50'], paused: [] }
const words = (r: { name: string }) => r.name
const titles: Record<string, string> = { 'PA-20': 'Gift cards at checkout', 'PA-50': 'Refunds' }

describe('the focus proposal', () => {
  it('heads a change of at least as focus-proposal.html does, and lists all else as staying', () => {
    const after: Draft = { ...base, now: [base.now[0], { arc: 'PA-20', at_least: 2, at_most: 0 }] }
    const items = changeItems(base, after, words)
    expect(proposalHead(items, (k) => titles[k])).toBe('At least 2 agents on Gift cards at checkout')
    expect(staysAsItIs(base, after)).toBe('The release, its date, the rank, Next, Paused, Later, the caps and Capacity stay as they are.')
  })

  it('heads a move by the arc and its place, and leaves out what it changes', () => {
    const after: Draft = { ...base, now: [...base.now, { arc: 'PA-50', at_least: 0, at_most: 0 }], next: [] }
    const items = changeItems(base, after, words)
    expect(proposalHead(items, (k) => titles[k])).toBe('Refunds to Now 4')
    expect(staysAsItIs(base, after)).toBe('The release, its date, Paused, Later and Capacity stay as they are.')
    expect(proposalHead([...items, ...items], () => undefined)).toBe('2 changes to the focus')
  })

  it('approves focus.change by its own route with the stored body', () => {
    const p = { key: 'PA-P9', operation: 'focus.change', params: { ws: 'PA' }, body: { expected_version: 4, now_max: 3 } }
    expect(approvalRequest(p, 'k1')).toEqual({ method: 'PUT', path: '/v1/workspaces/PA/focus', body: { expected_version: 4, now_max: 3, proposal: 'PA-P9', idempotency_key: 'k1' } })
  })

  it('reads a stored body as the whole focus: the lane it emptied is empty, never the focus’s as it is', () => {
    // The server stores the body without its empty lanes: next [] arrives absent.
    const stored = { expected_version: 3, release: base.release, loose_at: 2, now: [{ arc: 'PA-10', at_least: 1 }, { arc: 'PA-20', at_least: 1 }, { arc: 'PA-50', at_least: 2 }] }
    const after = draftOf(proposedFocus(stored))
    expect(after.next).toEqual([])
    expect(after.paused).toEqual([])
    expect(after.now_max).toBe(3)
    const items = changeItems(base, after, words)
    expect(items).toHaveLength(1)
    expect(proposalHead(items, (a) => titles[a])).toBe('Refunds to Now 4')
    expect(draftOf(proposedFocus({ expected_version: 3 })).release).toBeUndefined()
  })

  it('is the signed-in person’s own only when that person proposed it, never an agent of the same handle (R262)', () => {
    expect(ownProposal({ kind: 'human', handle: 'ria' }, 'ria')).toBe(true)
    expect(ownProposal({ kind: 'human', handle: 'lead' }, 'ria')).toBe(false)
    expect(ownProposal({ kind: 'agent', handle: 'ria' }, 'ria')).toBe(false)
    expect(ownProposal({ kind: 'human' }, undefined)).toBe(false)
    expect(ownProposal(undefined, 'ria')).toBe(false)
  })
})
