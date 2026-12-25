import { describe, expect, it } from 'vitest'
import type { WaitBrief } from '../../api/types'
import { closedWords, moreWaitsWords, targetWords } from './WaitsBlock'

describe('closedWords (a wait that closed while its dialog was open)', () => {
  const viewer = { handle: 'impl-1', roles: [], kindOf: () => 'agent' as const }
  const added = { at: 1, seq: 1, by: { handle: 'impl-1', kind: 'agent' as const } }
  const closed = { at: 2, seq: 9, by: { handle: 'lead', kind: 'human' as const } }
  it('a question wait closed with its ticket says so, never answered (R209)', () => {
    const words = closedWords({ state: 'satisfied', added, closed, closed_why: 'its question closed with the ticket' }, viewer, 'withdraw')
    expect(words).toBe('This wait closed meanwhile: its question closed with the ticket, so there is nothing to withdraw.')
    expect(words).not.toMatch(/answered|lead/)
  })
  it('a wait its condition closed names who closed it', () => {
    expect(closedWords({ state: 'satisfied', added, closed }, viewer, 'cancel')).toBe('lead closed this wait meanwhile, so there is nothing to cancel.')
  })
})

type Hidden = Pick<WaitBrief, 'kind' | 'target' | 'owed_by'>

const lead = { handle: 'lead', roles: ['admin'], kindOf: (h: string) => (h.startsWith('impl') ? 'agent' : 'person') }
const w = (kind: Hidden['kind'], owed_by: string, target = 'x'): Hidden => ({ kind, owed_by, target })

describe('targetWords (what a wait waits on)', () => {
  it('an approval wait names its state by its label', () => {
    const viewer = { handle: 'lead', roles: [], stateName: (key: string) => ({ 'awaiting-approval': 'Awaiting approval' })[key] ?? key }
    expect(targetWords({ kind: 'approval', target: 'awaiting-approval' }, viewer)).toBe('to leave Awaiting approval')
  })
})

describe('moreWaitsWords (ticket-2c.html Waits count line; ruling R163, C-G3)', () => {
  it('names one hidden wait as the design page does', () => {
    expect(moreWaitsWords([w('question', 'lead')], lead, true)).toBe('1 more: a question, owed by you')
  })
  it('counts several of one kind owed by one party together', () => {
    expect(moreWaitsWords([w('question', 'lead'), w('question', 'lead')], lead, true)).toBe('2 more: 2 questions, owed by you')
  })
  it('names different ones in turn, in their rows’ order, each with who owes it', () => {
    expect(moreWaitsWords([w('actor', 'lead', 'lead'), w('role', 'role:reviewer', 'reviewer'), w('actor', 'lead', 'lead')], lead, true)).toBe(
      '3 more: 2 people, owed by you; a role, owed by role reviewer',
    )
  })
  it('words each kind as its row does: a decision is waiting on someone, an agent is an agent', () => {
    expect(moreWaitsWords([w('decision', 'pat'), w('actor', 'impl-1', 'impl-1'), w('external', 'lead')], lead, true)).toBe(
      '3 more: a decision, waiting on pat; an agent, owed by impl-1; an outside event, owed by you',
    )
  })
  it('an approval names who owes it as its row does', () => {
    expect(moreWaitsWords([w('approval', 'any_human')], lead, true)).toBe('1 more: an approval, owed by you')
    expect(moreWaitsWords([w('approval', 'any_human')], lead, false)).toBe('1 more: an approval, owed by any person')
    expect(moreWaitsWords([w('approval', 'role:lead')], lead, true, 'role lead or role admin')).toBe('1 more: an approval, owed by role lead or role admin')
  })
})
