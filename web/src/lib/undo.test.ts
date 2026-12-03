import { describe, expect, it } from 'vitest'
import type { LinkBrief, LinkRow } from '../api/types'
import { hasWaitMenu, lineTicketLinks, linkRemovals, linkVerb, reasonReady, waitChoices } from './undo'

// The links line on a duplicate leaves out the duplicates link its banner
// states already (R453); every other ticket link stays.
describe('lineTicketLinks', () => {
  it('leaves out the duplicates link to the ticket the banner names, and keeps the rest', () => {
    const links = [
      { id: 'l1', kind: 'duplicates', ticket: 'PA-4' },
      { id: 'l2', kind: 'relates-to', ticket: 'PA-9' },
      { id: 'l3', kind: 'duplicates', ticket: 'PA-6', reverse: true },
      { id: 'l4', kind: 'external', url: 'https://example.org/pull/1' },
    ] as unknown as LinkBrief[]
    expect(lineTicketLinks(links, 'PA-4').map((l) => l.id)).toEqual(['l2', 'l3'])
    expect(lineTicketLinks(links).map((l) => l.id)).toEqual(['l1', 'l2', 'l3'])
    expect(lineTicketLinks(undefined)).toEqual([])
  })
})

// A fixed-by link from either end, in the links line's pattern (find-step
// plan, section 6): the fixed ticket reads "fixed by PA-7", the fixer
// "fixes PA-12"; Remove… names it the same way.
describe('linkVerb: fixed-by', () => {
  it('reads from the fixed ticket and from its fixer', () => {
    const fixedBy = { kind: 'fixed-by' } as unknown as LinkRow
    expect(linkVerb(fixedBy)).toBe('fixed by')
    expect(linkVerb({ ...fixedBy, reverse: true })).toBe('fixes')
  })
  it('names the link in Remove…', () => {
    const row = { id: 'l_1', kind: 'fixed-by', ticket: 'PA-7', version: 1 } as unknown as LinkRow
    expect(linkRemovals('PA-12', undefined, [row]).map((x) => [x.label, x.subject])).toEqual([['Fixed by PA-7', 'PA-12 fixed by PA-7']])
    expect(linkRemovals('PA-7', undefined, [{ ...row, ticket: 'PA-12', reverse: true }]).map((x) => [x.label, x.subject])).toEqual([['Fixes PA-12', 'PA-7 fixes PA-12']])
  })
})

describe('waitChoices (ui_wait_no_cancel_approval; R161, P-06)', () => {
  it('offers nothing on an approval wait, which only the move out of its state closes', () => {
    expect(waitChoices('approval', undefined, 'lead', true)).toEqual([])
    expect(hasWaitMenu('approval', true)).toBe(false)
  })
  it('offers Cancel… on every other kind, a decision’s among them', () => {
    for (const k of ['decision', 'ticket', 'question', 'actor', 'role', 'external'] as const) expect(waitChoices(k, 'impl-1', 'lead', true)).toEqual(['cancel'])
    expect(hasWaitMenu('ticket', true)).toBe(true)
  })
  it('offers nothing to one who may not write', () => {
    expect(waitChoices('ticket', 'lead', 'lead', false)).toEqual([])
    expect(hasWaitMenu('ticket', false)).toBe(false)
  })
})

describe('waitChoices (ui_wait_withdraw_adder; R161, wait.withdraw)', () => {
  it('offers Withdraw… on a wait the viewer added by hand, and Cancel… on one someone else added', () => {
    expect(waitChoices('role', 'lead', 'lead', true)).toEqual(['withdraw'])
    expect(waitChoices('ticket', 'lead', 'lead', true)).toEqual(['withdraw'])
    expect(waitChoices('role', 'impl-1', 'lead', true)).toEqual(['cancel'])
  })
  it('never offers Withdraw… on a kind no one adds by hand, or before the adder is read', () => {
    expect(waitChoices('decision', 'lead', 'lead', true)).toEqual(['cancel'])
    expect(waitChoices('ticket', undefined, 'lead', true)).toEqual(['cancel'])
  })
})

describe('reasonReady (ui_undo_reason; R161)', () => {
  it('waits for words, and takes at most 200 characters', () => {
    expect(reasonReady('')).toBe(false)
    expect(reasonReady('   \n ')).toBe(false)
    expect(reasonReady('Added on the wrong ticket.')).toBe(true)
    expect(reasonReady('é'.repeat(200))).toBe(true)
    expect(reasonReady('é'.repeat(201))).toBe(false)
  })
})

describe('linkRemovals (R161, P-26)', () => {
  const row = (l: Partial<LinkRow> & Pick<LinkRow, 'id' | 'kind'>): LinkRow => ({ version: 1, ...l })
  it('lists the parent first, then each live link to a ticket from this end, then each page', () => {
    const got = linkRemovals('PA-12', { key: 'PA-3', version: 7 }, [
      row({ id: 'l_page', kind: 'external', url: 'https://git.example.org/shop/pulls/52', url_kind: 'pull_request', version: 2 }),
      row({ id: 'l_rel', kind: 'relates-to', ticket: 'PA-14', version: 3 }),
      row({ id: 'l_dup', kind: 'duplicates', ticket: 'PA-9', reverse: true }),
      row({ id: 'l_gone', kind: 'relates-to', ticket: 'PA-15', removed: true }),
    ])
    expect(got.map((r) => [r.id, r.label, r.version])).toEqual([
      ['parent', 'The parent, PA-3', 7],
      ['l_rel', 'Relates to PA-14', 3],
      ['l_dup', 'Duplicated by PA-9', 1],
      ['l_page', 'The pull request', 2],
    ])
    expect(got[1]).toMatchObject({ title: 'Remove the link to PA-14?', subject: 'PA-12 relates to PA-14' })
    expect(got[0]).toMatchObject({ title: 'Remove the parent, PA-3?', subject: 'PA-12 is a child of PA-3' })
  })
  it('lists nothing for a ticket with no parent and no link', () => {
    expect(linkRemovals('PA-12', undefined, [])).toEqual([])
  })
})
