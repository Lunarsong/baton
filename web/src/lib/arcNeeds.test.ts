import { describe, expect, it } from 'vitest'
import { arcApprovalHead, arcApprovalState, arcRowHref, focusReason, needsPlace, underArcWords, whenWords } from './arcNeeds'
import { dayDate } from './arcs'
import { clock } from './format'

/** A row's what, as needs.get words it; spread in, so no reader's type names it. */
const said = (what: string) => ({ what })
const row = { kind: 'approval' as const, state: 'plan-review', owed_by: 'arcs_approvers', what: 'Guest checkout', ticket: 'PA-40', object: undefined, workspace: 'PA' }

describe('arc rows on the Dashboard', () => {
  it('tells an arc approval by its owing party, never by its state’s name (R279, B-B3)', () => {
    expect(arcApprovalState(row)).toBe(true)
    // A ticket workflow's state named as the arc workflow's is not an arc's (B2-G6).
    expect(arcApprovalState({ ...row, owed_by: 'lead', asked_by: 'lead' })).toBe(true)
    expect(arcApprovalState({ ...row, owed_by: 'lead' })).toBe(false)
    expect(arcApprovalState({ ...row, owed_by: 'role:lead' })).toBe(false)
    expect(arcApprovalState({ ...row, owed_by: undefined })).toBe(false)
    expect(arcApprovalState({ ...row, kind: 'review' })).toBe(false)
  })

  it('tells a focus proposal by its operation and reads its reason from its field', () => {
    // Reviewer C's case (arcNeeds.ts:20-24): what's words neither make a focus proposal nor give its reason.
    expect(focusReason({ kind: 'proposal', operation: 'focus.change', reason: 'For the release’s uphill project', ...said('focus.change: For the rel…') })).toBe('For the release’s uphill project')
    expect(focusReason({ kind: 'proposal', operation: 'config.change', reason: 'x', ...said('focus.change: x') })).toBeUndefined()
    expect(focusReason({ kind: 'proposal', operation: 'focus.change', ...said('focus.change') })).toBe('')
    expect(focusReason({ kind: 'decision', operation: 'focus.change', reason: 'x', ...said('focus.change: x') })).toBeUndefined()
  })

  it('heads a plan and an outcome', () => {
    expect(arcApprovalHead('plan-review')).toBe('Plan for')
    expect(arcApprovalHead('checking')).toBe('Accept the outcome of')
  })

  it('opens an arc approval on the arc page and a focus proposal on its own page; any other row is not an arc row', () => {
    expect(arcRowHref(row, true)).toBe('/t/PA-40')
    expect(arcRowHref({ ...row, kind: 'proposal', operation: 'focus.change', reason: 'why', ticket: undefined, object: 'PA-P9' }, false)).toBe('/w/PA/arcs/focus?proposal=PA-P9')
    expect(arcRowHref(row, false)).toBeUndefined()
    expect(arcRowHref({ ...row, kind: 'proposal', operation: 'item.update', reason: 'why', ...said('focus.change: why'), object: 'PA-P2' }, false)).toBeUndefined()
  })

  it('says when by the clock today and by the day before', () => {
    const now = new Date(2026, 9, 19, 10, 40).getTime()
    const today = new Date(2026, 9, 19, 9, 55).getTime()
    const before = new Date(2026, 9, 17, 9, 12).getTime()
    expect(whenWords(today, now)).toBe(clock(today))
    expect(whenWords(before, now)).toBe(`${dayDate(before, now)}, ${clock(before)}`)
  })

  it('names the arc a decision holds a ticket in, and a question is on', () => {
    expect(underArcWords('decision', 'PA-22', 'Gift cards')).toEqual({ verb: 'holds', key: 'PA-22', rest: 'in Gift cards' })
    expect(underArcWords('question', 'PA-22', 'Gift cards')).toEqual({ verb: 'on', key: 'PA-22', rest: 'in Gift cards' })
    expect(underArcWords('approval', 'PA-22', 'Gift cards')).toBeUndefined()
  })
})

describe('an arc row’s place, carried to its page (plan-review-phone.html:188)', () => {
  it('reads the place a Dashboard link’s state carries, and nothing from any other state', () => {
    expect(needsPlace({ needs: { n: 1, of: 2, words: 'to approve' } })).toEqual({ n: 1, of: 2, words: 'to approve' })
    expect(needsPlace(null)).toBeUndefined()
    expect(needsPlace(undefined)).toBeUndefined()
    expect(needsPlace({ other: 1 })).toBeUndefined()
    expect(needsPlace({ needs: { n: 0, of: 2, words: 'to approve' } })).toBeUndefined()
    expect(needsPlace({ needs: { n: '1', of: 2, words: 'to approve' } })).toBeUndefined()
  })
})
