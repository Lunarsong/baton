import { memo, type DragEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import type { Board, Card } from '../../api/types'
import { ArcMark, ArrowLeftRight, Clock, Comment, Fork, Idle, Pause, Question, Shield, Strand, Unclaim, Unlock, Warning } from '../../icons'
import { claimBadges, heldChip, leaseFill, type ClaimBadgeKind } from '../../lib/claims'
import { HeldChip } from '../../ui/HeldChip'
import { cx } from '../../lib/cx'
import { actorShort, ago, agoShort } from '../../lib/format'
import { opensInPlace } from '../../lib/peek'
import { cardMark } from '../../lib/review'
import { Badge } from '../../ui/Badge'
import { Level } from '../../ui/Level'
import { StepsLine } from '../../ui/StepsLine'
import { Who, type WhoKind } from '../../ui/Who'
import s from './Board.module.css'
import { Key } from '../../ui/Key'

/** A project's or an effort's title and steps, as board.get's arcs give them. */
export type ArcBrief = NonNullable<Board['arcs']>[number]

/**
 * The board's briefs by key across its reads: each read's newest brief
 * over what was there, so a card still shown from an older read finds its
 * arc. A brief whose fields are unchanged keeps its object, and a read
 * that changes none returns the same map, so no card redraws for it.
 */
export function briefsByKey(prev: Readonly<Record<string, ArcBrief>>, list: readonly ArcBrief[] | null | undefined): Record<string, ArcBrief> {
  let out: Record<string, ArcBrief> | undefined
  for (const b of list ?? []) {
    const was = prev[b.key]
    if (was && was.title === b.title && was.parent === b.parent && was.steps === b.steps && was.steps_done === b.steps_done && !was.truncated === !b.truncated) continue
    out ??= { ...prev }
    out[b.key] = b
  }
  return out ?? (prev as Record<string, ArcBrief>)
}

export interface CardViewProps {
  card: Card
  now: number
  /** The column's state, in words, when it is a review state: a holder there holds it to release it (R482). */
  heldIn?: string
  /** Its state's display name, and that of the ready state it goes back to while it is quiet, for the quiet mark's words. */
  stateName?: string
  backTo?: string
  /** The viewer's handle. */
  me?: string
  /** Desktop: the card can be dragged to another column. */
  draggable: boolean
  dragging: boolean
  /** An update to this card waits behind the "n updates" control. */
  waiting: boolean
  /** The card appears in this many lanes (shown when more than one). */
  lanes?: number
  /** In Lanes: arc, where the lane names the arc and the card needs no arc line. */
  inArcLane?: boolean
  /** Its arc's brief from board.get's arcs: the line names the project or effort and its steps (R465). */
  arcBrief?: ArcBrief
  /** Phone: a Move button replaces dragging. */
  showMove: boolean
  /** Phone: the card's phone layout. */
  phone?: boolean
  /**
   * Where the card's For you chip goes, when the viewer owes it (board.get's
   * owed_by_me; ruling 18): the action's detail, never the action.
   */
  forYouHref?: string
  /**
   * In a finished column (done or closed): no priority, as board.html's
   * done column draws its cards, since the work there is over.
   */
  finished?: boolean
  /** Each member's kind, so an assignee that is an agent shows as one. */
  kinds?: Readonly<Record<string, WhoKind>>
  onDragStart: (key: string) => void
  onDragEnd: () => void
  onMove: (key: string) => void
  onFocusCard: (key: string) => void
  /**
   * Opens the ticket in place, over the board (the owner's report F2), on a
   * plain click or Enter; a click that asks for a new tab or window keeps
   * the link's own way, the ticket's full page.
   */
  onOpen: (key: string) => void
}

/**
 * A card: key, type, priority (none in a finished column), title, labels,
 * assignees and "changed 4 min ago by impl-1 on box-b", and "Summary
 * behind" with its icon when the summary has not reflected a change for 30
 * minutes (slice 2a plan, section 6). One mark says what it waits on
 * (board-2c.html; R110, ruling 18): For you · Approve (or Decide, Answer,
 * Unblock) when the viewer owes it, in the accent's tint with the action's
 * mark, a link to that action's detail; else one neutral badge naming its
 * first wait in words ("Waiting on rev-1"), with the held edge. The title
 * is the link the keyboard focuses; a click or Enter on it opens the ticket
 * in place over the board (the owner's report F2), and its address is the
 * full page.
 */
export const CardView = memo(function CardView(p: CardViewProps) {
  const c = p.card
  const assigned = (c.assignees ?? []).length > 0
  const badges = claimBadges(c, p.now, { state: p.stateName ?? '', backTo: p.backTo, me: p.me })
  // A parked card names what it waits on in its parked badge, so its wait
  // has no second badge (board-3.html).
  const parked = badges.some((b) => b.kind === 'parked')
  const mark = { ...cardMark(c), ...(parked ? { wait: undefined } : {}) }
  const idle = badges.filter((b) => b.kind === 'idle')
  const otherBadges = badges.filter((b) => b.kind !== 'idle')
  const held = c.holder ? heldChip(c.holder, c.assignees, p.now, p.heldIn) : undefined
  const age = (
    <span className={s.changed} title={`Changed ${ago(c.changed.at, p.now)} by ${actorShort(c.changed.by)}`} data-testid="card-age">
      <span aria-hidden="true">{agoShort(c.changed.at, p.now)}</span>
      <span className="sr-only">
        changed {ago(c.changed.at, p.now)} by {actorShort(c.changed.by)}
      </span>
    </span>
  )
  // Every card says its age in one place, at its foot's right, as
  // board.html draws it (the owner's report F3): every card has the foot,
  // its assignees or "No assignee", so the age never jumps between top and
  // bottom down a column (round 2, R2-73; round 3, R3-09).
  function dragStart(e: DragEvent) {
    e.dataTransfer.setData('text/plain', c.key)
    e.dataTransfer.effectAllowed = 'move'
    p.onDragStart(c.key)
  }
  return (
    <article
      className={cx(s.card, p.dragging && s.cardDragging, p.waiting && s.cardWaiting, !!mark.wait && !mark.forYou && s.cardHeld)}
      draggable={p.draggable}
      onDragStart={p.draggable ? dragStart : undefined}
      onDragEnd={p.draggable ? p.onDragEnd : undefined}
      data-key={c.key}
      data-testid="card"
      aria-label={`${c.key}: ${c.title}`}
    >
      <div className={s.cardTop}>
        <Key>{c.key}</Key>
        <span className={s.cardType}>{c.type}</span>
        {/* The priority's bars alone, its word in the title (round 1, R1-61). */}
        {!p.finished && (
          <span className={s.priority}>
            <Level level={c.priority} compact />
          </span>
        )}
        {/* On a phone, Move is a compact button in the card's top row, a
            44-pixel target that does not add a row of its own (audit F14),
            drawn as arrows both ways, never the arrow that means "open"
            (round 1, R1-80). */}
        {p.showMove && (
          <button type="button" className={s.moveIcon} onClick={() => p.onMove(c.key)} aria-label={`Move ${c.key}`} title="Move to another state" data-testid="card-move">
            <ArrowLeftRight size={16} />
          </button>
        )}
      </div>
      <Link
        to={`/t/${c.key}`}
        className={s.cardTitle}
        draggable={false}
        onFocus={() => p.onFocusCard(c.key)}
        onClick={(e) => {
          if (!opensInPlace(e)) return
          e.preventDefault()
          // The card's link takes focus, as Chromium gives it on a click and
          // WebKit does not, so the panel gives focus back to the card.
          e.currentTarget.focus({ preventScroll: true })
          p.onOpen(c.key)
        }}
        aria-haspopup="dialog"
        data-card-link={c.key}
      >
        <span className={s.cardTitleText}>
          {c.title}
          {c.truncated && !c.title_whole ? '…' : ''}
        </span>
      </Link>
      {/* Each label a small square, then its name (board.html's .lab). */}
      {(c.labels ?? []).length > 0 && (
        <div className={s.cardMeta}>
          {(c.labels ?? []).map((l) => (
            <span key={l} className={s.lab} data-testid="card-label">
              {l}
            </span>
          ))}
        </div>
      )}
      {/* Its nearest project or effort, unless its lane names it; a ticket
          with no arc has none. With its brief (R465; d17b C4), its key and
          title, then its type word leading its steps; else its key alone
          (arc-steps-compare.html's .arc-of). */}
      {c.arc && !p.inArcLane &&
        (p.arcBrief ? (
          <div className={s.cardArcBrief} data-testid="card-arc">
            <span className={s.cardArcName} title={`${p.arcBrief.key} ${p.arcBrief.title}`} data-testid="card-arc-name">
              <span className={s.cardArcKey}>{p.arcBrief.key}</span> {p.arcBrief.title}
              {p.arcBrief.truncated ? '…' : ''}
            </span>
            <StepsLine word={p.arcBrief.parent ? 'Effort' : 'Project'} steps={{ done: p.arcBrief.steps_done, total: p.arcBrief.steps }} size="small" className={s.cardArcSteps} testid="card-arc-steps" />
          </div>
        ) : (
          <span className={s.cardArc} title={`Project ${c.arc}`} data-testid="card-arc">
            <ArcMark size={13} aria-hidden="true" />
            <span className="sr-only">Project </span>
            {c.arc}
          </span>
        ))}
      {(c.holder || c.to_do || c.summary_behind || c.fields_missing || mark.forYou || mark.wait || c.paused || badges.length > 0) && (
        <div className={s.cardFlags}>
          {/* Held: the lease's ring and minutes, first in the row; the
              holder named only when it is not an assignee, the host, its
              responsible human and the lease in its title and accessible
              name (BAT-138; the owner's BAT-D81, option C). */}
          {held && c.holder && (
            <HeldChip text={held.text} fill={leaseFill(c.holder.expires_at, c.holder.lease_s, p.now)} low={held.low} label={held.title} testid="card-held" />
          )}
          {/* A paused arc's card says so in words, "finishing" while it is held. */}
          {c.paused && (
            <Badge title={c.holder ? 'Its project is paused: its holder finishes it' : 'Its project is paused: no one claims it until the pause ends'} testid="card-paused">
              <Pause size={12} />
              {c.holder ? 'Paused · finishing' : 'Paused'}
            </Badge>
          )}
          {mark.forYou &&
            (p.forYouHref ? (
              <Link to={p.forYouHref} className={s.forYou} title={forYouTitle(c)} data-testid="for-you" data-action={c.owed_by_me}>
                {FOR_YOU_ICON[c.owed_by_me ?? 'approve']}
                For you · {mark.forYou}
              </Link>
            ) : (
              <span className={s.forYou} data-testid="for-you" data-action={c.owed_by_me}>
                {FOR_YOU_ICON[c.owed_by_me ?? 'approve']}
                For you · {mark.forYou}
              </span>
            ))}
          {/* Approved, with something still to do before it is closed (BAT-187). */}
          {!!c.to_do && (
            <Badge tone="warning" title={`Approved, with ${c.to_do} open ${c.to_do === 1 ? 'item' : 'items'} to do before it is closed`} testid="card-to-do">
              {c.to_do} to do
            </Badge>
          )}
          {mark.wait && (
            <Badge title={waitTitle(c)}>
              <Pause size={12} />
              <span data-testid="card-waiting">{mark.wait}</span>
            </Badge>
          )}
          {/* Slice 3's claim badges, one word each, never one word for two
              things (R170): idle holder first, then the rest in
              board-3.html's order. Not moved is not on the card: the
              board's head says it in one line (BAT-163). */}
          {idle.map((b) => (
            <ClaimBadgeView key={b.kind} b={b} />
          ))}
          {otherBadges.map((b) => (
            <ClaimBadgeView key={b.kind} b={b} />
          ))}
          {c.fields_missing && (
            <Badge tone="warning" title="Fields its state requires are empty" testid="card-fields-missing">
              <Warning size={12} />
              Fields missing
            </Badge>
          )}
          {c.summary_behind && (
            <Badge tone="warning" title="A state change or a status, evidence or hand-off entry is 30 minutes newer than the summary">
              <Clock size={12} />
              Summary behind
            </Badge>
          )}
        </div>
      )}
      {/* The foot: each assignee's face and handle (an agent's face marks
          it), or "No assignee", and the age at the right. A holder that is
          not an assignee is named in the held chip, never here. */}
      <div className={s.cardFoot}>
        {assigned ? (
          <span className={s.assignees} title={`Assignees: ${(c.assignees ?? []).join(', ')}`} data-testid="card-assignees">
            <span className="sr-only">Assigned to </span>
            {(c.assignees ?? []).map((h) => (
              <Who key={h} handle={h} kind={p.kinds?.[h]} tag={false} tone="quiet" />
            ))}
          </span>
        ) : (
          <span className={s.unassigned}>No assignee</span>
        )}
        {age}
      </div>
      {(p.waiting || (p.lanes ?? 0) > 1) && (
        <div className={s.cardFoot}>
          {p.waiting && <Badge tone="warning">update waiting</Badge>}
          {(p.lanes ?? 0) > 1 && (
            <Badge title="This card is in more than one lane; columns count it once">
              <span data-testid="card-lanes">in {p.lanes} lanes</span>
            </Badge>
          )}
        </div>
      )}
    </article>
  )
})

const CLAIM_ICON: Record<ClaimBadgeKind, ReactNode> = {
  idle: <Idle size={12} />,
  unheld: <Unclaim size={12} />,
  quiet: <Unclaim size={12} />,
  handed_off: <ArrowLeftRight size={12} />,
  stranded: <Strand size={12} />,
  parked: <Pause size={12} />,
  stale: <Clock size={12} />,
  self_reviewed: <Shield size={12} />,
}

/** A claim badge: its mark and word, its meaning in its title. */
export function ClaimBadgeView({ b }: { b: ReturnType<typeof claimBadges>[number] }) {
  return (
    <Badge tone={b.tone === 'warning' ? 'warning' : 'neutral'} outline={b.tone === 'outline'} title={b.title} label={b.label} testid={`card-${b.kind.replace('_', '-')}`}>
      {CLAIM_ICON[b.kind]}
      {b.text}
    </Badge>
  )
}

/** The action's mark on a For you chip, as board-2c.html draws it. */
const FOR_YOU_ICON: Record<NonNullable<Card['owed_by_me']>, ReactNode> = {
  approve: <Shield size={12} />,
  decide: <Fork size={12} />,
  ratify: <Fork size={12} />,
  answer: <Question size={12} />,
  unblock: <Unlock size={12} />,
  lean: <Comment size={12} />,
}

/** What the chip opens, for its title. */
function forYouTitle(c: Card): string {
  switch (c.owed_by_me) {
    case 'approve':
      return 'It waits for your approval: opens its review step, which sends nothing'
    case 'lean':
      // A card cut to its size loses lean_on whole, so the lean may be on a decision or on the approval.
      if (c.lean_on) return 'You are asked your view on a decision it waits on: opens its card, where you lean'
      return c.truncated ? 'You are asked your view on it: opens the ticket, where you lean' : 'You are asked your view on its approval: opens the ticket, where you lean'
    case 'decide':
      return 'A decision it waits on waits for your answer: opens its card'
    case 'ratify':
      return 'An answer it waits on waits for your ratification: opens its card'
    case 'answer':
      return 'A question on it waits for your answer: opens the question and its reply'
    default:
      return 'It waits on you: opens what unblocks it'
  }
}

/** The neutral badge's title: what the card waits on, and who owes it. */
function waitTitle(c: Card): string {
  const w = c.wait
  if (!w) return ''
  switch (w.kind) {
    case 'approval':
      return 'It waits for approval by someone who may approve it'
    case 'ticket':
      return `It waits on ${w.target}, owed by its assignees`
    case 'role':
      return `It waits on role ${w.target}: any member who holds it can close the wait`
    case 'decision':
      return `It waits on the decision ${w.target}`
    case 'question':
      return 'It waits on an answer to a question'
    default:
      return `It waits on ${w.target}`
  }
}
