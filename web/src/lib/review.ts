// Approving opens the work first (slice 2c plan, section 0; R64, ruling
// 27): every way to approve a ticket (a row on the Dashboard or Decide, the
// board's chip, a drop or a pick onto an approving edge, the ticket's call
// and a ?move= link) opens its review step, which sends nothing on open.
// Approval waits never join a batch. These are the rules the pages share;
// the floor itself holds on the server.
import type { Card, CurrentView, LinkBrief, Target, WaitBrief } from '../api/types'
import { UNREAD, viewerMoves, type Approval, type ApprovalMoves } from './approvalCall'
import { guard } from './guard'
import { decisionsHref } from './dashboard'

const openReviews = guard('ui_approve_detail', 'an Approve row or a ?move= link onto an approving edge sends the move at once, approving from a summary line')
const dropReviews = guard('ui_board_approve_detail', "a drop or a pick onto an edge that closes the viewer's approval wait sends the move, approving with no look at the work")
const noBatch = guard('ui_no_batch_approval', "Decide's Approve in a batch takes a ticket's approval wait with the requests, approving tickets unseen")
const oneMark = guard('ui_for_you', 'a card the viewer owes shows its wait badge beside the For you chip, or no chip at all')
const followsAddress = guard('ui_board_review_follows', "the board's review step stays on the ticket it opened with when ?review= names another or goes away, so its Next and Back do nothing")

/**
 * What a link, a row, a drop or a pick onto a move does: the review step,
 * the move picker, the move itself (never for an approval), or, while the
 * workflow that says whether it approves is unread, nothing until it is.
 */
export type OpenAction = { kind: 'review'; start: 'approve' | 'reject'; to: string } | { kind: 'pick' } | { kind: 'move'; to: string } | { kind: 'hold'; to: string }

/**
 * What ?move=<state> (or ?review, with no state) opens. A move onto one of
 * the approval's edges opens the review step for it, sending nothing; any
 * other state opens the move picker, which also sends nothing until a
 * choice. With no approval waiting on the viewer, nothing approves. One
 * who may not approve, sent to Approve, finds the review step with what
 * they may do.
 */
export function openAction(moves: ApprovalMoves | undefined, to: string | null): OpenAction {
  if (moves && (to === null || to === '' || to === moves.approve.to)) {
    if (openReviews.off()) return { kind: 'move', to: moves.approve.to }
    return { kind: 'review', start: 'approve', to: moves.approve.to }
  }
  const other = moves?.others.find((t) => t.to === to)
  if (moves && other) {
    if (openReviews.off()) return { kind: 'move', to: other.to }
    return { kind: 'review', start: 'reject', to: other.to }
  }
  return { kind: 'pick' }
}

/**
 * What a drop or a pick of a card onto a state does: onto an edge that
 * would close the viewer's approval wait (one of the approval's moves the
 * viewer may make), the review step opens instead of the move; any other
 * edge is sent. While the workflow is unread, whether the edge approves
 * cannot be told, so the move waits for it (fails closed), unless the
 * server's own target says the edge is not human-only: every approving
 * edge is.
 */
export function dropAction(moves: Approval, to: string, target?: Pick<Target, 'human_only'>): OpenAction {
  if (dropReviews.off()) return { kind: 'move', to }
  if (moves === UNREAD) return target && !target.human_only ? { kind: 'move', to } : { kind: 'hold', to }
  const edge = moves && viewerMoves(moves).find((t) => t.to === to)
  if (!moves || !edge) return { kind: 'move', to }
  return { kind: 'review', start: edge.to === moves.approve.to ? 'approve' : 'reject', to }
}

/** An item of Decide's Approve tab: a request or a proposal, whose card is its whole detail (R53), or a ticket's approval wait. */
export type ApproveKind = 'request' | 'proposal' | 'approval'

/** What Approve in a batch may take: requests and proposals, never a ticket's approval wait (ruling 27). */
export function batchable<T extends { kind: ApproveKind }>(items: readonly T[]): T[] {
  return noBatch.off() ? [...items] : items.filter((i) => i.kind !== 'approval')
}

/** The action a For you chip names, as its words say it. */
export const FOR_YOU: Record<NonNullable<Card['owed_by_me']>, string> = {
  decide: 'Decide',
  ratify: 'Ratify',
  approve: 'Approve',
  answer: 'Answer',
  unblock: 'Unblock',
  lean: 'Weigh in',
}

/** A card's one mark (R110; ruling 18): For you when the viewer owes it, else one neutral badge naming its first wait, else none. */
export type CardMark = { forYou?: string; wait?: string }

export function cardMark(c: Pick<Card, 'owed_by_me' | 'wait'>): CardMark {
  const words = c.wait ? waitWords(c.wait) : undefined
  if (c.owed_by_me) return oneMark.off() ? { forYou: FOR_YOU[c.owed_by_me], wait: words } : { forYou: FOR_YOU[c.owed_by_me] }
  return words ? { wait: words } : {}
}

/** A card's first wait in words: "Waiting on approval", "Waiting on PA-8", "Waiting on rev-1", "Waiting on role reviewer". */
export function waitWords(w: { kind: string; target: string; truncated?: boolean }): string {
  const target = `${w.target}${w.truncated ? '…' : ''}`
  switch (w.kind) {
    case 'approval':
      return 'Waiting on approval'
    case 'role':
      return `Waiting on role ${target}`
    case 'external':
      return target ? `Waiting on ${target}` : 'Waiting on an outside event'
    case 'question':
      return 'Waiting on an answer'
    default:
      return `Waiting on ${target}`
  }
}

/** The approval wait on a ticket, from its current view: since when, and who moved it there. */
export function approvalWait(cur: CurrentView | undefined): WaitBrief | undefined {
  return (cur?.waits?.waits ?? []).find((w) => w.kind === 'approval')
}

/**
 * Whom a move from the review step is addressed to besides the viewer, each
 * once: the ticket's assignees, to whom every event on it goes (A9), and
 * the one its approval wait was owed to, whom the wait's close addresses
 * (ruling 31).
 */
export function toldOf(assignees: readonly string[] | null | undefined, owedTo: string | undefined, me: string): string[] {
  return [...new Set([...(assignees ?? []), ...(owedTo ? [owedTo] : [])])].filter((h) => h !== '' && h !== me)
}

/** "impl-2 is told.", "impl-2 and rev-1 are told.", or nothing. */
export function toldLine(told: readonly string[] | undefined): string {
  if (!told?.length) return ''
  const names = told.length === 1 ? told[0] : `${told.slice(0, -1).join(', ')} and ${told[told.length - 1]}`
  return `${names} ${told.length === 1 ? 'is' : 'are'} told.`
}

/** The other waits that hold a ticket's moves, besides its approval: the review step's last section. */
export function heldBy(cur: CurrentView | undefined): { waits: WaitBrief[]; more: number } {
  const all = cur?.waits?.waits ?? []
  const waits = all.filter((w) => w.kind !== 'approval')
  const total = cur?.waits?.count ?? all.length
  const more = Math.max(0, total - all.length)
  return { waits, more }
}

/** A ticket's outside links, a pull request first (the review step's Links). */
export function linksPrFirst(links: readonly LinkBrief[] | null | undefined): LinkBrief[] {
  const out = (links ?? []).filter((l) => l.kind === 'external' && l.url)
  return out.sort((a, b) => Number(b.url_kind === 'pull_request') - Number(a.url_kind === 'pull_request'))
}

/** "2 days", "3 h", "40 min": how long an approval has waited. */
export function waitedFor(since: number, now: number): string {
  const min = Math.max(0, Math.floor((now - since) / 60_000))
  if (min < 60) return min <= 1 ? '1 min' : `${min} min`
  const h = Math.floor(min / 60)
  if (h < 24) return `${h} h`
  const d = Math.floor(h / 24)
  return d === 1 ? '1 day' : `${d} days`
}

/** The call's line and the step's first: "For 2 days; rev-1 moved it here." */
export function waitedLine(w: Pick<WaitBrief, 'since' | 'owed_to'> | undefined, now: number): string {
  if (!w) return ''
  return w.owed_to ? `For ${waitedFor(w.since, now)}; ${w.owed_to} moved it here.` : `For ${waitedFor(w.since, now)}.`
}

/** The list a review was opened from, which Next follows. */
export type ReviewFrom = 'needs' | 'decide' | 'board'

/** Where Back goes, and its words, for each list. */
export function backTo(from: ReviewFrom, ws?: string): { to: string; label: string } {
  switch (from) {
    case 'decide':
      return { to: decisionsHref(`?tab=approve${ws ? `&ws=${encodeURIComponent(ws)}` : ''}`), label: 'Back to Decisions' }
    case 'board':
      return { to: ws ? `/w/${ws}/board` : '/', label: 'Back to the board' }
    default:
      return { to: '/', label: 'Back to the Dashboard' }
  }
}

/**
 * What the board does with its review step when ?review= changes: opens
 * the step for the key it names; shows another ticket in the open step
 * (Next, or the browser's Back between two); closes it when the address no
 * longer names one (Back to the board, or the browser's Back); else
 * nothing. A step opened by m or a drop has no ?review= until Next names
 * one, so the address alone never closes it: its Back does.
 */
export type AddressReview = { kind: 'open'; key: string } | { kind: 'show'; key: string } | { kind: 'close' } | { kind: 'none' }

export function boardReview(before: string | null, now: string | null, open: string | undefined): AddressReview {
  if (now) {
    if (open === undefined) return { kind: 'open', key: now }
    return now !== open && !followsAddress.off() ? { kind: 'show', key: now } : { kind: 'none' }
  }
  return before && open !== undefined && !followsAddress.off() ? { kind: 'close' } : { kind: 'none' }
}

/** The address that opens a ticket's review step from a list. */
export function reviewHref(key: string, from: ReviewFrom, ws?: string): string {
  if (from === 'board') return `/w/${key.split('-')[0]}/board?review=${encodeURIComponent(key)}`
  return `/t/${key}?review&from=${from}${ws ? `&ws=${encodeURIComponent(ws)}` : ''}`
}

/**
 * Where a card's For you chip goes (ruling 18): the action's detail, never
 * the action. An approval's review step over the board; a decision's card;
 * the question with its reply; for Unblock, what unblocks it (the ticket it
 * waits on, where Assign… is, or the ticket's own waits). Asked only their
 * view (lean; R406 part 4), the viewer goes where the weigh-in card is, by
 * what the lean is on (lean_on): the decision's card, or the ticket for its
 * approval, never the review step, whose move they are refused.
 */
export function forYouHref(c: Pick<Card, 'key' | 'owed_by_me' | 'lean_on' | 'wait'>, ws: string): string | undefined {
  switch (c.owed_by_me) {
    case 'approve':
      return reviewHref(c.key, 'board', ws)
    case 'lean':
      return c.lean_on ? `/d/${c.lean_on}` : `/t/${c.key}`
    case 'decide':
    case 'ratify':
      return c.wait?.kind === 'decision' && c.wait.target && !c.wait.truncated ? `/d/${c.wait.target}` : `/t/${c.key}`
    case 'answer':
      return c.wait?.kind === 'question' && c.wait.target && !c.wait.truncated ? `/t/${c.key}?reply=${encodeURIComponent(c.wait.target)}` : `/t/${c.key}`
    case 'unblock':
      return c.wait?.kind === 'ticket' && c.wait.target && !c.wait.truncated ? `/t/${c.wait.target}` : `/t/${c.key}`
    default:
      return undefined
  }
}

/** The move's label, as the step's buttons say it: "Approve", "Reject"; a move with none names its state, by stateName. */
export function moveWord(t: Pick<Target, 'label' | 'to'>, stateName: (key: string) => string = (k) => k): string {
  return t.label ? `${t.label.charAt(0).toUpperCase()}${t.label.slice(1)}` : `Move to ${stateName(t.to)}`
}
