import { describe, expect, it } from 'vitest'
import type { MemberView } from '../api/types'
import { assigneeGroups, cardMatches, chosenCount, filterFrom, filtering, NO_ASSIGNEE, withFilter, type BoardFilter } from './boardFilter'
import { card } from './fixtures.test-util'

const none: BoardFilter = { q: '', type: [], priority: [], label: [], assignee: [], waiting: [] }
const discount = card('PA-12', { title: 'Apply discount codes at checkout', type: 'feature', priority: 'high', labels: ['checkout', 'discounts'], assignees: ['impl-1', 'lead'] })
const retry = card('PA-19', { title: 'Retry the payment call once on a timeout', type: 'bug', priority: 'urgent', labels: [], assignees: [] })

describe('cardMatches (ui_board_filter_terms; R121b)', () => {
  it('shows every card when nothing is typed or chosen', () => {
    expect(cardMatches(discount, none)).toBe(true)
    expect(filtering(none)).toBe(false)
  })
  it('shows a card that has every word typed, in its key, title, type, labels or assignees, in any case', () => {
    expect(cardMatches(discount, { ...none, q: 'DISCOUNT checkout' })).toBe(true)
    expect(cardMatches(discount, { ...none, q: 'pa-12' })).toBe(true)
    expect(cardMatches(discount, { ...none, q: 'impl-1 feature' })).toBe(true)
    expect(cardMatches(discount, { ...none, q: 'discount timeout' })).toBe(false)
    expect(cardMatches(retry, { ...none, q: 'discount timeout' })).toBe(false)
  })
})

describe('cardMatches, the choices under Filter (R121b)', () => {
  it('keeps a card with one of each kind chosen', () => {
    expect(cardMatches(discount, { ...none, label: ['discounts', 'gift-cards'] })).toBe(true)
    expect(cardMatches(discount, { ...none, label: ['gift-cards'] })).toBe(false)
    expect(cardMatches(discount, { ...none, type: ['feature'], priority: ['high', 'urgent'] })).toBe(true)
    expect(cardMatches(discount, { ...none, type: ['bug'], priority: ['high'] })).toBe(false)
  })
  it('finds a card with no assignee by its own choice', () => {
    expect(cardMatches(retry, { ...none, assignee: [NO_ASSIGNEE] })).toBe(true)
    expect(cardMatches(discount, { ...none, assignee: [NO_ASSIGNEE] })).toBe(false)
    expect(cardMatches(discount, { ...none, assignee: ['lead'] })).toBe(true)
  })
  it('round-trips through the address, keeping its other parameters', () => {
    const f: BoardFilter = { q: 'discount', type: ['feature'], priority: [], label: ['checkout', 'discounts'], assignee: [NO_ASSIGNEE], waiting: ['role:reviewer'] }
    const ps = withFilter(new URLSearchParams('peek=PA-12'), f)
    expect(ps.get('peek')).toBe('PA-12')
    expect(filterFrom(ps)).toEqual(f)
    expect(chosenCount(f)).toBe(5)
    expect(withFilter(ps, none).toString()).toBe('peek=PA-12')
  })
})

describe('cardMatches, Waiting on (slice 2c plan, section 6)', () => {
  it('keeps the cards with an open wait a chosen party owes, once the server has said which', () => {
    const f = { ...none, waiting: ['me'] }
    expect(cardMatches(discount, f, new Set(['PA-12']))).toBe(true)
    expect(cardMatches(retry, f, new Set(['PA-12']))).toBe(false)
    // Not read yet: nothing hidden for it.
    expect(cardMatches(retry, f)).toBe(true)
    expect(cardMatches(retry, none, new Set())).toBe(true)
  })
})

describe('assigneeGroups (BAT-226)', () => {
  it('lists Agents and People who can hold a ticket, each A to Z, no roles and no viewer, and keeps a chosen handle listed', () => {
    const members: MemberView[] = [
      { handle: 'rev-1', kind: 'agent', display_name: 'rev-1', roles: ['reviewer'], access: 'agent', version: 1 },
      { handle: 'lead', kind: 'human', display_name: 'Lead', roles: ['owner'], access: 'admin', version: 1 },
      { handle: 'impl-1', kind: 'agent', display_name: 'impl-1', roles: ['implementer'], access: 'agent', version: 1 },
      { handle: 'vic', kind: 'human', display_name: 'Vic', roles: [], access: 'viewer', version: 1 },
      { handle: 'ann', kind: 'human', display_name: 'Ann', roles: [], access: 'viewer', version: 1 },
    ]
    const groups = assigneeGroups(members, ['ann'])
    expect(groups.map((g) => g.title)).toEqual(['Agents', 'People'])
    expect(groups.flatMap((g) => g.options.map((o) => o.value))).toEqual(['impl-1', 'rev-1', 'ann', 'lead'])
  })
})
