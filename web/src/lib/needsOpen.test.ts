// The Dashboard's rows open in place (R471; bat9 ask 1 B): which rows open
// there, which row opens after Send, where K and J go, and the Sent
// line's words, which say only what Undo can do.
import { describe, expect, it } from 'vitest'
import type { OwedRow } from '../api/types'
import { nextAfter, openKind, placeOf, sentWords, stepIn, undoneWords } from './needsOpen'

const row = (o: Partial<OwedRow>): OwedRow => ({ kind: 'decision', section: 'decide', what: 'x', since: 1, workspace: 'PA', ...o }) as OwedRow

describe('openKind', () => {
  it('opens a decision, a ratification, a question and a ticket in place', () => {
    expect(openKind(row({ kind: 'decision', object: 'PA-D1' }))).toBe('decision')
    expect(openKind(row({ kind: 'ratification', section: 'ratify', object: 'PA-D1' }))).toBe('decision')
    expect(openKind(row({ kind: 'question', section: 'answer', ticket: 'PA-11', object: 'e_1' }))).toBe('question')
    expect(openKind(row({ kind: 'approval', section: 'approve', ticket: 'PA-8', owed_by: 'lead' }))).toBe('ticket')
    expect(openKind(row({ kind: 'review', section: 'review', ticket: 'PA-8' }))).toBe('ticket')
    expect(openKind(row({ kind: 'ticket', section: 'unblock', ticket: 'PA-8' }))).toBe('ticket')
  })
  it('leaves a project’s plan, a focus change, a request and a proposal to their pages', () => {
    expect(openKind(row({ kind: 'approval', section: 'approve', ticket: 'PA-8', owed_by: 'arcs_approvers' }))).toBeUndefined()
    expect(openKind(row({ kind: 'proposal', object: 'p_1', operation: 'focus.change', reason: '' }))).toBeUndefined()
    expect(openKind(row({ kind: 'enrolment_request', object: 'r_1' }))).toBeUndefined()
    expect(openKind(row({ kind: 'proposal', object: 'p_2' }))).toBeUndefined()
    expect(openKind(row({ kind: 'decision' }))).toBeUndefined()
  })
})

describe('the next row and K and J', () => {
  const order = ['a', 'b', 'c']
  it('opens the row after the sent one, else the one before, never one leaving', () => {
    expect(nextAfter(order, 'a', new Set(['a']))).toBe('b')
    expect(nextAfter(order, 'a', new Set(['a', 'b']))).toBe('c')
    expect(nextAfter(order, 'c', new Set(['c']))).toBe('b')
    expect(nextAfter(['a'], 'a', new Set(['a']))).toBeUndefined()
  })
  it('steps down and up from the row, from the first or last with none, and stops at the ends', () => {
    expect(stepIn(order, 'a', 1)).toBe('b')
    expect(stepIn(order, 'b', -1)).toBe('a')
    expect(stepIn(order, undefined, 1)).toBe('a')
    expect(stepIn(order, undefined, -1)).toBe('c')
    expect(stepIn(order, 'c', 1)).toBeUndefined()
    expect(stepIn(order, 'a', -1)).toBeUndefined()
  })
  it('counts the row’s place among the rows that open in place', () => {
    expect(placeOf(order, 'b')).toEqual({ n: 2, of: 3 })
    expect(placeOf(order, 'z')).toBeUndefined()
  })
})

describe('the Sent line', () => {
  it('says Sending while the window runs, Sent once stored', () => {
    expect(sentWords({ what: 'decision', key: 'PA-D1', chose: 'A: The code first', phase: 'waiting', secs: 8 })).toBe('Sending PA-D1 in 8 s: A: The code first. It left the list.')
    expect(sentWords({ what: 'decision', key: 'PA-D1', chose: 'A: The code first', phase: 'sending' })).toBe('Sending PA-D1 now: A: The code first. It left the list.')
    expect(sentWords({ what: 'decision', key: 'PA-D1', chose: 'A: The code first', phase: 'sent' })).toBe('Sent: PA-D1, A: The code first. It left the list.')
    expect(sentWords({ what: 'leaning', key: 'PA-D1', chose: 'B', phase: 'waiting', secs: 3 })).toBe('Sending your leaning on PA-D1 in 3 s: B. It left the list.')
  })
  it('a question’s answer is stored at once; Undo takes the question back to open and says the answer stays', () => {
    expect(sentWords({ what: 'answer', key: 'PA-11', asker: 'plan-1', phase: 'sent' })).toBe('Sent: your answer to plan-1’s question on PA-11. It left the list.')
    expect(undoneWords({ key: 'PA-11', asker: 'plan-1' })).toBe('plan-1’s question on PA-11 is open again; your answer stays on PA-11.')
  })
})
