// Finished (BAT-249): its rows by day, the moves that send back and
// reopen, what Dismiss sends, its words, and that the Dashboard's count
// never takes Finished's rows.
import { describe, expect, it } from 'vitest'
import { outcome } from './approveSelected'
import { actLine, actUndo, backResultLine, dayGroups, dismissBody, filterOf, filterRows, finishedHref, finishedIntro, moreLine, pickedNote, planBack, reopenMove, rowHref, rowKey, sendBackMove, midSentence, type Move } from './finished'
import { breakdown, countText, partialCount } from './needs'

const NOW = new Date(2026, 11, 2, 15, 0).getTime()
const H = 3_600_000
const finished = (s: string) => s === 'done' || s === 'closed'

describe('Finished rows (BAT-249)', () => {
  it('groups the rows by day, newest first, in the order read', () => {
    const rows = [{ at: NOW - 2 * H }, { at: NOW - 3 * H }, { at: NOW - 26 * H }, { at: NOW - 30 * 24 * H }]
    expect(dayGroups(rows, NOW).map((g) => [g.day, g.rows.length])).toEqual([
      ['Today', 2],
      ['Yesterday', 1],
      ['2 Nov', 1],
    ])
  })

  it('sends back by the move its approval names, and reopens a done ticket, from next_transitions', () => {
    const next: Move[] = [
      { to: 'releasing', label: 'release', human_only: true },
      { to: 'done', label: 'merge', human_only: false },
      { to: 'closed', human_only: true },
      { to: 'in-review', label: 'send back', human_only: true, needs: ['reason'] },
    ]
    expect(sendBackMove(next, 'in-review')?.to).toBe('in-review')
    expect(sendBackMove(next, undefined)).toBeUndefined()
    expect(reopenMove([{ to: 'closed' }, { to: 'ready' }, { to: 'in-progress', label: 'reopen' }], finished)?.to).toBe('in-progress')
    expect(reopenMove([{ to: 'closed' }, { to: 'ready' }], finished)?.to).toBe('ready')
  })

  it('plans each row from its ticket as just read, and says why one is not moved', () => {
    const back: Move[] = [{ to: 'releasing', human_only: true }, { to: 'in-review', human_only: true }]
    const read = new Map([
      ['PA-1', { state: 'approved', version: 7, next: back, backTo: 'in-review' }],
      ['PA-2', { state: 'done', version: 9, next: [] }],
      ['PA-4', { state: 'approved', version: 3, next: [{ to: 'releasing', human_only: true }] }],
    ])
    const rows = [
      { ticket: 'PA-1', state: 'approved' },
      { ticket: 'PA-2', state: 'approved' },
      { ticket: 'PA-3', state: 'approved' },
      { ticket: 'PA-4', state: 'approved' },
    ]
    const p = planBack(rows, read)
    expect(p.planned).toEqual([{ key: 'PA-1', version: 7, to: 'in-review' }])
    expect(p.not.map((x) => x.line)).toEqual(['PA-2: It moved to done since this list was read.', 'PA-3: It could not be read.', 'PA-4: You may not send it back from here.'])
    // A state by its label (BAT-75).
    expect(planBack(rows, read, (t, st) => `${t}'s ${st}`).not[0]?.line).toBe("PA-2: It moved to PA-2's done since this list was read.")
    // A done row ticked with the rest: never moved by Send back, whatever its moves.
    const done = planBack([{ ticket: 'PA-1', state: 'approved', send_back: false }], read)
    expect(done).toEqual({ planned: [], not: [{ key: 'PA-1', line: 'PA-1: It cannot be sent back now; a done ticket offers Reopen.' }] })
  })

  it('says the result in plain words, never as an approval', () => {
    expect(backResultLine(3, 0)).toBe('Sent back 3.')
    expect(backResultLine(2, 1)).toBe('Sent back 2. 1 not sent back:')
    expect(outcome([{ index: 0, key: 'PA-1', status: 409, problem: { code: 'version_conflict' } }], 'send it back').not[0]?.line).toBe('PA-1: It changed since this list was read. Open it, then send it back again.')
    expect(outcome([{ index: 0, key: 'PA-1', status: 403, problem: { code: 'human_only' } }], 'send it back').not[0]?.line).toBe('PA-1: Only a person may send it back.')
    expect(outcome([{ index: 0, key: 'PA-1', status: 409, problem: { code: 'version_conflict' } }]).not[0]?.line).toBe('PA-1: It changed since this list was read. Open it, then approve it again.')
  })

  it('dismisses the rows chosen that the list still has, or all', () => {
    expect(dismissBody(false, new Set(['e1.3', 'e1.9', 'e1.1']), ['e1.1', 'e1.2', 'e1.3'])).toEqual({ ids: ['e1.1', 'e1.3'] })
    expect(dismissBody(true, new Set(), ['e1.1'])).toEqual({ all: true })
  })

  it('writes the intro and the footer', () => {
    expect(finishedIntro(37)).toBe('What agents finished for you: tickets an independent review approved, and what coordinators did in your place. Newest first; 37 since you last looked. Not counted.')
    expect(finishedIntro(undefined)).toMatch(/Newest first\. Not counted\.$/)
    expect(moreLine(27, 0)).toBe('27 more')
    expect(moreLine(0, 4)).toBe('4 past the newest ones listed; dismiss some to list them')
  })
})

describe('the Dashboard count leaves Finished out (BAT-249)', () => {
  const c = { total: 3, decide: 0, ratify: 0, approve: 3, answer: 0, unblock: 0, review: 0, check: 0, fyi: 0, requests: 0, finished: 37 }
  it('counts what waits, never Finished, and an unread Finished makes no "3+"', () => {
    expect(countText(c as never)).toBe('3')
    expect(partialCount({ ...c, unread: ['finished'] } as never)).toBe(false)
    expect(breakdown(c as never)).not.toMatch(/finish/i)
  })
})

describe("coordinators' acts in Finished (BAT-D54 C)", () => {
  const review = { by: 'review' as const }
  const drop = { by: 'coordinator' as const, act: 'dropped' as const, to: 'dropped', reason: 'no budget this quarter', undo: 'restore' as const, restore_to: 'shaping', ticket: 'PA-9' }
  it('says what happened and why, by the act, not by parsing what', () => {
    expect(actLine(review)).toBe('Approved by review')
    expect(actLine(drop)).toBe('Dropped: no budget this quarter')
    expect(actLine({ by: 'coordinator', act: 'wont_fix', to: 'wont-fix', reason: 'duplicate of PB-12' }, () => "Won't fix")).toBe("Moved to won't fix: duplicate of PB-12")
    expect(actLine({ by: 'coordinator', act: 'answered', reason: 'Option B' })).toBe('Answered: Option B')
    expect(actLine({ by: 'coordinator', act: 'wait_cancelled', reason: 'the vendor replied by mail' })).toBe('Cancelled a wait: the vendor replied by mail')
    expect(actLine({ by: 'coordinator', act: 'claim_broken' })).toBe('Broke the claim')
  })
  it('names the guard a move passed, and the move an approved proposal made (BAT-30)', () => {
    const label = (st: string) => ({ 'in-progress': 'In progress', 'wont-fix': "Won't fix" })[st] ?? st
    expect(actLine({ by: 'coordinator', act: 'moved', to: 'in-progress', passed: ['full_column'] }, label)).toBe('Moved to in progress past the full column')
    expect(actLine({ by: 'coordinator', act: 'moved', to: 'in-review', passed: ['full_column', 'open_waits', 'review'] })).toBe(
      'Moved to in-review past the full column, open waits and the review by someone else',
    )
    expect(actLine({ by: 'coordinator', act: 'proposal_approved', object: 'PA-P1', ticket: 'PA-9', to: 'wont-fix', reason: 'A duplicate.' }, label)).toBe(
      "Approved PA-P1, moving PA-9 to won't fix: A duplicate.",
    )
    expect(actLine({ by: 'coordinator', act: 'proposal_approved', object: 'PA-P2' })).toBe('Approved PA-P2')
    // One that moved no ticket says what it approved, and opens on its own page.
    const focus = { by: 'coordinator' as const, act: 'proposal_approved' as const, object: 'PA-P3', ticket: '', approved: "Set PA's focus: Now PA-3; Next none; paused none" }
    expect(actLine(focus)).toBe("Approved PA-P3: Set PA's focus: Now PA-3; Next none; paused none")
    expect(rowHref({ ...focus, read: 'proposal.get' })).toBe('/p/PA-P3')
    expect(rowHref({ object: 'PA-P1', ticket: 'PA-9', read: 'proposal.get' })).toBe('/t/PA-9')
  })
  it("offers the server's undo: Restore with restore_to, Reopen, Override, else Open", () => {
    expect(actUndo(drop)).toEqual({ kind: 'restore', to: 'shaping' })
    expect(actUndo({ undo: 'restore' })).toEqual({ kind: 'open' })
    expect(actUndo({ undo: 'reopen' })).toEqual({ kind: 'reopen' })
    expect(actUndo({ undo: 'override', object: 'PA-D7' })).toEqual({ kind: 'override' })
    expect(actUndo({ undo: 'ticket' })).toEqual({ kind: 'open' })
  })
  it('filters All, Approved by review, By coordinators; the URL names the filter', () => {
    const rows = [{ ...review, id: 'a' }, { ...drop, id: 'b' }]
    expect(filterRows(rows, 'all').map((r) => r.id)).toEqual(['a', 'b'])
    expect(filterRows(rows, 'review').map((r) => r.id)).toEqual(['a'])
    expect(filterRows(rows, 'coordinators').map((r) => r.id)).toEqual(['b'])
    expect(filterOf('coordinators')).toBe('coordinators')
    expect(filterOf('nonsense')).toBe('all')
    expect(finishedHref('coordinators')).toBe('/?view=finished&by=coordinators')
    expect(finishedHref('all', 'PA')).toBe('/?view=finished&ws=PA')
  })
  it('a decision row keys and links by the decision', () => {
    const d = { ticket: '', object: 'PA-D7', read: 'decision.get' as const }
    expect(rowKey(d)).toBe('PA-D7')
    expect(rowHref(d)).toBe('/d/PA-D7')
    expect(rowHref({ ticket: 'PA-9', read: 'ticket.get' })).toBe('/t/PA-9')
  })
  it('says Send back takes approved tickets only when acts are picked', () => {
    expect(pickedNote([review])).toBeUndefined()
    expect(pickedNote([review, drop, drop])).toBe('Send back moves approved tickets only: 1 of the 3 picked. A coordinator’s act has its own undo on its row.')
  })
})

describe('midSentence', () => {
  it('lowers a sentence-case label and keeps an acronym', () => {
    expect(midSentence("Won't fix")).toBe("won't fix")
    expect(midSentence('In progress')).toBe('in progress')
    expect(midSentence('QA review')).toBe('QA review')
    expect(midSentence('ready')).toBe('ready')
  })
})
