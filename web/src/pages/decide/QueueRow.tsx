// Decide's row (decide.html's .qrow; d16b A, R466, R469, R472): one
// decision in the queue or in a search's results, opening its page, or on
// a phone its card in place. The question with its urgency at the right;
// one line of what it is about, in words; who asked and when, with its
// pictures; and small at the bottom right, the deadline and the tickets
// that wait on it. No kind, workspace or options: the key says the
// workspace, and the page says the rest.
import type { ReactNode } from 'react'
import { Link } from 'react-router'
import type { DecisionRow } from '../../api/types'
import { Clock } from '../../icons'
import { cx } from '../../lib/cx'
import { cutText, deadlineText, isOverdue, leanWords } from '../../lib/decisions'
import { picturesText } from '../../lib/decisionPictures'
import { ago } from '../../lib/format'
import { lookWords } from '../../lib/looks'
import { AnswerQuote } from './Answer'
import { Badge } from '../../ui/Badge'
import { Key } from '../../ui/Key'
import { Level } from '../../ui/Level'
import { MetaLine } from '../../ui/MetaLine'
import { askedLine, waitsOn, type RowAbout } from './rowWords'
import s from './Decide.module.css'
import { ReaderWorkspaces } from '../../lib/keyRefs'

export function QueueRow({ r, now, index, focused, search, onRatifyTab, mark, whole, viewer, roles = [], about, inPlace, onFocus, fresh }: { r: DecisionRow; now: number; index: number; focused: boolean; search: boolean; onRatifyTab?: boolean; mark?: string; whole?: string; viewer: string; roles?: readonly string[]; about?: RowAbout; inPlace?: string; onFocus: () => void; fresh?: boolean }) {
  const overdue = isOverdue(r, now)
  // The cost of delay, only while it waits: a search's closed decision has none (F22).
  const waiting = !search || r.state === 'open' || r.state === 'delegated'
  const due = waiting ? deadlineText(r, now) : ''
  const waits = waiting ? waitsOn(r) : undefined
  const asked = askedLine(r, { handle: viewer, roles })
  // Something to look at before answering (R127; one count, R150), and its pictures (R155).
  const looks = [r.looks ? lookWords(r.looks) : '', picturesText(r.pictures)].filter(Boolean).join(' · ')
  return (
    <li className={s.row} data-testid="decide-row" data-key={r.key} data-row-index={index} data-overdue={overdue ? '' : undefined} data-fresh={fresh ? '' : undefined}>
      {/* The list's own query goes with the row, so the decision's Next and
          Back to Decide keep the tab and filters (round 3, R3-23); on a
          phone the row opens its card in place, at the top (R121b). */}
      <Link to={inPlace ?? `/d/${r.key}`} replace={!!inPlace} state={inPlace ? undefined : { from: window.location.search }} className={s.rowLink} onFocus={onFocus} aria-current={focused ? 'true' : undefined}>
        {/* The key, the question and, at the line's end, the urgency in the
            kit's one mark (decide.html's .qrow-top; round 1, R1-61). */}
        <span className={s.rowTop}>
          <Key>{r.key}</Key>
          <span className={cx(s.rowQuestion, s.queueQuestion)} data-testid="row-question">
            {whole ?? cutText(r.question, r.truncated)}
          </span>
          <span className={s.rowBadges}>
            {/* Waiting on the viewer is the accent's meaning (round 2, R2-50);
                on the Ratify tab "to ratify" would only repeat its name (R2-71). */}
            {r.waiting_for === 'final' && <Badge tone="accent">handed to you</Badge>}
            {r.waiting_for === 'ratify' && !onRatifyTab && <Badge tone="accent">to ratify</Badge>}
            {/* Asked only their view, as the Dashboard's row says it (R406 part 4). */}
            {r.waiting_for === 'lean' && (
              <Badge tone="accent" testid="row-lean">
                {leanWords(r)}
              </Badge>
            )}
            {search && <Badge>{r.state}</Badge>}
            {mark && <Badge tone="warning">{mark} since read</Badge>}
            <span className={s.badgeLevel}>
              <Level level={r.urgency} what="Urgency" />
            </span>
          </span>
        </span>
        {/* What it is about, in words (R469): the ticket, then its project
            or effort, muted; none when it names no ticket. */}
        {about && (
          <span className={s.rowAbout} data-testid="row-about">
            {about.title}
            {about.where && (
              <span className={s.rowAboutWhere} data-testid="row-about-where">
                {' '}
                · {about.where}
              </span>
            )}
          </span>
        )}
        {/* Who asked and when, then at the right, small, the deadline and
            what waits on it; on a phone the urgency leads the line. */}
        <span className={s.rowFoot}>
          <MetaLine testid="row-asked">
            <span className={s.metaLevel} data-only="phone" data-phone-only="">
              <Level level={r.urgency} what="Urgency" />
            </span>
            <span>
              <b className={s.rowAsker}>{asked.who}</b> asked{asked.whom && ` ${asked.whom}`}
            </span>
            {ago(r.raised_at, now)}
            {looks && <span data-testid="row-looks">{looks}</span>}
          </MetaLine>
          {(due || waits) && (
            <span className={s.rowWaits} data-testid="row-delay">
              {due && (
                <span className={overdue ? s.delayOverdue : undefined}>
                  {overdue && <Clock size={11} />}
                  {due}
                </span>
              )}
              {due && waits && ' · '}
              {waits && <span>{waitsWords(waits)}</span>}
            </span>
          )}
        </span>
        {search && (r.answer || r.reason || r.supersedes || r.superseded_by || r.reclassified_to) && (
          <span className={s.searchAnswer} data-testid="search-why">
            {/* The row is a link: a key in its words stays text. */}
            {r.answer && (
              <ReaderWorkspaces.Provider value={undefined}>
                <AnswerQuote a={r.answer} compact testid="search-answer" />
              </ReaderWorkspaces.Provider>
            )}
            {r.reason && (
              <span className={s.muted}>
                Why: {r.reason}
                <br />
              </span>
            )}
            <span className={s.muted}>
              {[r.supersedes && `supersedes ${r.supersedes}`, r.superseded_by && `superseded by ${r.superseded_by}`, r.reclassified_to && `kind changed to ${r.reclassified_to}`, (r.tickets ?? []).length > 0 && `tickets ${(r.tickets ?? []).join(', ')}`].filter(Boolean).join(' · ')}
            </span>
          </span>
        )}
      </Link>
    </li>
  )
}

/** "PA-7 waits on it", "PA-2 and PA-3 wait on it", "PA-2, PA-3 and 2 more wait on it", "3 tickets wait on it": each key in bold. */
function waitsWords({ keys, more }: { keys: string[]; more: number }): ReactNode {
  const n = keys.length + more
  const verb = n === 1 ? 'waits' : 'wait'
  if (keys.length === 0) return `${more} ${more === 1 ? 'ticket' : 'tickets'} ${verb} on it`
  const items: ReactNode[] = [...keys.map((k) => <b key={k}>{k}</b>), ...(more > 0 ? [`${more} more`] : [])]
  return (
    <>
      {items.map((it, i) => (
        <span key={i}>
          {i === 0 ? '' : i === items.length - 1 ? ' and ' : ', '}
          {it}
        </span>
      ))}{' '}
      {verb} on it
    </>
  )
}
