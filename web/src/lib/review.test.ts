import { describe, expect, it } from 'vitest'
import type { Target } from '../api/types'
import { UNREAD, type ApprovalMoves } from './approvalCall'
import { backTo, batchable, boardReview, cardMark, dropAction, forYouHref, linksPrFirst, openAction, reviewHref, toldLine, toldOf, waitedLine, waitWords } from './review'

const approve: Target = { to: 'approved', label: 'approve', human_only: true, needs: [] }
const reject: Target = { to: 'in-review', label: 'reject', human_only: true, needs: [] }
const moves: ApprovalMoves = { state: 'awaiting-approval', approve, primary: approve, others: [reject] }
// One who may reject but not approve (review round 1, S1).
const rejectOnly: ApprovalMoves = { state: 'awaiting-approval', approve, others: [reject] }

describe('openAction (ui_approve_detail; ruling 27, R64)', () => {
  it('opens the review step for ?review and a ?move= onto an approving edge, sending nothing', () => {
    expect(openAction(moves, null)).toEqual({ kind: 'review', start: 'approve', to: 'approved' })
    expect(openAction(moves, 'approved')).toEqual({ kind: 'review', start: 'approve', to: 'approved' })
    expect(openAction(moves, 'in-review')).toEqual({ kind: 'review', start: 'reject', to: 'in-review' })
  })
  it('opens the review step for ?review and Approve’s ?move= for one who may only reject: it shows what they may do', () => {
    expect(openAction(rejectOnly, null)).toEqual({ kind: 'review', start: 'approve', to: 'approved' })
    expect(openAction(rejectOnly, 'approved')).toEqual({ kind: 'review', start: 'approve', to: 'approved' })
    expect(openAction(rejectOnly, 'in-review')).toEqual({ kind: 'review', start: 'reject', to: 'in-review' })
  })
  it('opens the move picker for any other state, and never moves', () => {
    expect(openAction(moves, 'wont-fix')).toEqual({ kind: 'pick' })
    expect(openAction(undefined, 'approved')).toEqual({ kind: 'pick' })
  })
})

describe('dropAction (ui_board_approve_detail; ruling 27)', () => {
  it('opens the review step for a drop or a pick onto an approving edge', () => {
    expect(dropAction(moves, 'approved')).toEqual({ kind: 'review', start: 'approve', to: 'approved' })
    expect(dropAction(moves, 'in-review')).toEqual({ kind: 'review', start: 'reject', to: 'in-review' })
  })
  it('sends any other edge, or any edge when no approval waits on the viewer', () => {
    expect(dropAction(moves, 'wont-fix')).toEqual({ kind: 'move', to: 'wont-fix' })
    expect(dropAction(undefined, 'approved')).toEqual({ kind: 'move', to: 'approved' })
  })
  it('opens the review step for the edges the viewer may make, and sends Approve for one who may not, so the server refuses it', () => {
    expect(dropAction(rejectOnly, 'in-review')).toEqual({ kind: 'review', start: 'reject', to: 'in-review' })
    expect(dropAction(rejectOnly, 'approved')).toEqual({ kind: 'move', to: 'approved' })
  })
  it('holds a drop or a pick until the workflow is read, unless the server’s target is not human-only (review round 2, B1)', () => {
    // A drop names no target; a pick names the server's, with human_only.
    expect(dropAction(UNREAD, 'approved')).toEqual({ kind: 'hold', to: 'approved' })
    expect(dropAction(UNREAD, 'approved', approve)).toEqual({ kind: 'hold', to: 'approved' })
    expect(dropAction(UNREAD, 'wont-fix', { human_only: true })).toEqual({ kind: 'hold', to: 'wont-fix' })
    // Every approving edge is human-only, so any other is sent.
    expect(dropAction(UNREAD, 'in-progress', {})).toEqual({ kind: 'move', to: 'in-progress' })
    expect(dropAction(UNREAD, 'in-progress', { human_only: false })).toEqual({ kind: 'move', to: 'in-progress' })
  })
})

describe('boardReview (ui_board_review_follows; review round 3, B1)', () => {
  it('opens the step for the key the address names, when none is open', () => {
    expect(boardReview(null, 'PA-7', undefined)).toEqual({ kind: 'open', key: 'PA-7' })
    expect(boardReview('PA-7', 'PA-7', 'PA-7')).toEqual({ kind: 'none' })
  })
  it('shows the next ticket in the open step when Next names it, from the chip or from m', () => {
    expect(boardReview('PA-7', 'PA-6', 'PA-7')).toEqual({ kind: 'show', key: 'PA-6' })
    // Opened by m, the address named none until Next.
    expect(boardReview(null, 'PA-6', 'PA-8')).toEqual({ kind: 'show', key: 'PA-6' })
  })
  it('closes the open step when the address no longer names one, and leaves a step opened by m alone', () => {
    expect(boardReview('PA-7', null, 'PA-7')).toEqual({ kind: 'close' })
    expect(boardReview('PA-7', null, undefined)).toEqual({ kind: 'none' })
    expect(boardReview(null, null, 'PA-8')).toEqual({ kind: 'none' })
  })
})

describe('batchable (ui_no_batch_approval; ruling 27)', () => {
  it('takes requests and proposals into a batch, never a ticket’s approval wait', () => {
    const items = [
      { kind: 'request' as const, id: 'er_1' },
      { kind: 'approval' as const, id: 'PA-9' },
      { kind: 'proposal' as const, id: 'PA-P2' },
    ]
    expect(batchable(items).map((i) => i.id)).toEqual(['er_1', 'PA-P2'])
  })
})

describe('cardMark (ui_for_you; ruling 18, R110)', () => {
  it('gives a card the viewer owes For you and no other wait mark', () => {
    expect(cardMark({ owed_by_me: 'approve', wait: { kind: 'approval', target: 'awaiting-approval' } })).toEqual({ forYou: 'Approve' })
    expect(cardMark({ owed_by_me: 'unblock', wait: { kind: 'ticket', target: 'PA-8' } })).toEqual({ forYou: 'Unblock' })
  })
  it('gives any other card with a wait one neutral badge in words, and a card with none no mark', () => {
    expect(cardMark({ wait: { kind: 'actor', target: 'rev-1' } })).toEqual({ wait: 'Waiting on rev-1' })
    expect(cardMark({})).toEqual({})
  })
})

describe('the review step’s words', () => {
  it('names each wait in words', () => {
    expect(waitWords({ kind: 'approval', target: 'awaiting-approval' })).toBe('Waiting on approval')
    expect(waitWords({ kind: 'role', target: 'reviewer' })).toBe('Waiting on role reviewer')
    expect(waitWords({ kind: 'ticket', target: 'PA-12' })).toBe('Waiting on PA-12')
    expect(waitWords({ kind: 'decision', target: 'PA-D7' })).toBe('Waiting on PA-D7')
  })
  it('says how long and who moved it there', () => {
    const now = 10 * 24 * 3600_000
    expect(waitedLine({ since: now - 2 * 24 * 3600_000, owed_to: 'rev-1' }, now)).toBe('For 2 days; rev-1 moved it here.')
    expect(waitedLine({ since: now - 3 * 3600_000 }, now)).toBe('For 3 h.')
  })
  it('says who the move is addressed to: the assignees and the one who moved it there, not the viewer (review round 2, N4)', () => {
    expect(toldLine(toldOf(['impl-2', 'lead'], 'rev-1', 'lead'))).toBe('impl-2 and rev-1 are told.')
    expect(toldLine(toldOf(['impl-2'], 'impl-2', 'lead'))).toBe('impl-2 is told.')
    expect(toldLine(toldOf(['a', 'b'], 'c', 'lead'))).toBe('a, b and c are told.')
    expect(toldLine(toldOf(null, 'lead', 'lead'))).toBe('')
  })
  it('lists a pull request first', () => {
    const l = (id: string, url_kind?: 'pull_request' | 'build') => ({ id, kind: 'external' as const, url: `https://example.org/${id}`, url_kind })
    expect(linksPrFirst([l('b', 'build'), l('p', 'pull_request')]).map((x) => x.id)).toEqual(['p', 'b'])
  })
  it('goes back to the list it came from, and opens the next from it', () => {
    expect(backTo('needs')).toEqual({ to: '/', label: 'Back to the Dashboard' })
    expect(backTo('decide', 'PB')).toEqual({ to: '/?view=decisions&tab=approve&ws=PB', label: 'Back to Decisions' })
    expect(reviewHref('PB-4', 'needs')).toBe('/t/PB-4?review&from=needs')
    expect(reviewHref('PA-9', 'board', 'PA')).toBe('/w/PA/board?review=PA-9')
  })
})

describe('the For you chip (ruling 18; R406 part 4)', () => {
  it('opens an approval one owes on its review step, and one asked only to weigh in on at its ticket, where the weigh-in card is (review 38d, F1)', () => {
    const wait = { kind: 'approval' as const, target: 'approval', truncated: false }
    expect(forYouHref({ key: 'PA-9', owed_by_me: 'approve', wait }, 'PA')).toBe('/w/PA/board?review=PA-9')
    expect(forYouHref({ key: 'PA-9', owed_by_me: 'lean', wait }, 'PA')).toBe('/t/PA-9')
    expect(cardMark({ owed_by_me: 'lean', wait })).toEqual({ forYou: 'Weigh in' })
  })
  it('opens a lean by what it is on, lean_on, never by the card’s first wait: a decision at its card, the approval at the ticket', () => {
    const decision = { kind: 'decision' as const, target: 'PA-D2', truncated: false }
    const approval = { kind: 'approval' as const, target: 'approval', truncated: false }
    expect(forYouHref({ key: 'PA-9', owed_by_me: 'lean', lean_on: 'PA-D3', wait: approval }, 'PA')).toBe('/d/PA-D3')
    expect(forYouHref({ key: 'PA-9', owed_by_me: 'lean', lean_on: 'PA-D3', wait: decision }, 'PA')).toBe('/d/PA-D3')
    expect(forYouHref({ key: 'PA-9', owed_by_me: 'lean', wait: decision }, 'PA')).toBe('/t/PA-9')
  })
})
