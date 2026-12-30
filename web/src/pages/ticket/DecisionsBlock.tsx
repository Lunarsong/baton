// The ticket's decisions as ticket.html's side panel draws them (the
// owner's report F3; appendix C4; slice 2b plan, section 6): a panel headed
// Decisions with how many it holds, tinted when one waits on the viewer, and
// "+ Ask" for a new decision that blocks the ticket. Open requests come
// first, each with its key, "Blocks this ticket", its urgency, the
// question, who answers and when it applies its default, and Answer, which
// opens the decision's card in place; then the decisions in force, each
// with its answer quoted as written and its comment under it, then who
// gave it and when. At most 3, then "+n · +n superseded" on one line. It
// reads nothing from the route, so the in-place ticket panel shows it too,
// its heading a level lower there (board-peek.html).
import { Fragment, useCallback, useId, useState, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useConfig, useDecisionCard, useDecisionList, useDecisionQueue } from '../../api/queries'
import type { CurrentDecisions, DecisionBrief, DecisionRow, FeedEvent } from '../../api/types'
import { ProblemNotice } from '../../components/ProblemNotice'
import { Fork, Pause, Plus } from '../../icons'
import { wsOfTicket } from '../../lib/current'
import { cx } from '../../lib/cx'
import { addresseeText, asksAnswer, blockMoreText, blockRows, deadlineText, decisionActions, draftSummary, kindsOf, liveMark, sendingWhat, wsOfDecision } from '../../lib/decisions'
import { actorLine, actorShort, ago, plural } from '../../lib/format'
import { useMedia } from '../../lib/hooks'
import { useShortcuts } from '../../lib/shortcuts'
import { Button, ButtonLink } from '../../ui/Button'
import { Dialog } from '../../ui/Dialog'
import { Badge } from '../../ui/Badge'
import { Panel } from '../../ui/Panel'
import { Spinner } from '../../ui/Spinner'
import { optionText, StateBadge } from '../decide/Answer'
import { DecisionCard } from '../decide/DecisionCard'
import { SendBar } from '../decide/SendBar'
import { cardKey, useSingleCard } from '../decide/useCard'
import { useDecisionFeed, useDelegates, useViewer } from '../decide/live'
import { useSession } from '../../session'
import s from './DecisionsBlock.module.css'
import { Key } from '../../ui/Key'
import { KeyText } from '../../components/KeyText'

export function DecisionsBlock({ ticket, block, now, canWrite, level = 2, none }: { ticket: string; block: CurrentDecisions | undefined; now: number; canWrite: boolean; level?: 2 | 3; none?: ReactNode }) {
  const ws = wsOfTicket(ticket)
  const id = useId()
  const { rows, more, moreKeys, superseded } = blockRows(block)
  const [open, setOpen] = useState<string>()
  const [showMore, setShowMore] = useState(false)
  const moreText = blockMoreText(more, superseded)
  // The decisions the viewer asked of someone else, as the server's rows
  // say (asked; ruling 30): they wait on that person.
  const queue = useDecisionQueue()
  const queued = queue.data?.decisions ?? []
  const askedKeys = new Set(queued.filter((x) => x.asked).map((x) => x.key))
  // One asked only the viewer's view (lean) is answered by others (R406 part 4).
  const mineKeys = new Set(queued.filter((x) => !x.asked && asksAnswer(x)).map((x) => x.key))
  // An agent's answer waiting for the viewer's ratification, from the same
  // queue: marked and ratified in place, as an open one is answered (round 3, R3-26).
  const ratifyKeys = new Set(queued.filter((x) => x.waiting_for === 'ratify').map((x) => x.key))
  // What happens at a deadline, when the queue knows it: the words Decide uses (round 3, R3-22).
  const onDeadline = new Map(queued.map((x) => [x.key, x.on_deadline]))
  // The open decisions that block the ticket: answering one leaves the rest (round 3, R3-03).
  const openKeys = rows.filter((r) => r.state === 'open' || r.state === 'delegated').map((r) => r.key)
  // The count is the accent only when one waits on the viewer (R110).
  const waitsOnMe = openKeys.some((k) => mineKeys.has(k)) || rows.some((r) => ratifyKeys.has(r.key))
  const [purpose, setPurpose] = useState<'answer' | 'ratify'>('answer')
  // Beside the summary the panel is the blend's 360 pixels, too narrow for a
  // card: there it opens in the kit's dialog, which names it; in one column
  // (a phone) it opens in place under its row (the owner's report F3).
  const beside = useMedia('(min-width: 1000px)')
  // Closing the card puts focus back on its row (round 3, R3-24).
  const close = (key: string) => {
    setOpen(undefined)
    requestAnimationFrame(() => document.querySelector<HTMLElement>(`[data-testid="block-decision"][data-key="${CSS.escape(key)}"] :is([data-testid="block-answer"], a)`)?.focus())
  }
  return (
    <Panel
      title="Decisions"
      icon={<Fork size={14} />}
      // How many the ticket holds, open and in force, as ticket.html counts
      // them; tinted when one waits on the viewer.
      count={rows.length + more}
      countOn={waitsOnMe}
      countTitle={`${plural(rows.length + more, 'decision', 'decisions')}, ${openKeys.length} open`}
      level={level}
      id={id}
      testid="block-decisions"
      data={{ block: 'decisions' }}
      action={
        canWrite && ws ? (
          // One verb, ask (round 1, R1-11, R1-32): a decision that blocks this ticket.
          <ButtonLink variant="ghost" size="sm" icon={<Plus size={14} />} to={`/w/${ws}/decide/new?blocks=${encodeURIComponent(ticket)}`} aria-label="Ask for a decision" title="Ask for a decision that blocks this ticket" data-testid="ask-decision">
            Ask
          </ButtonLink>
        ) : undefined
      }
    >
      {rows.length === 0 && <p className={s.none} data-testid="decisions-none">{none ?? 'No decisions yet.'}</p>}
      {rows.map((r) => (
        <Fragment key={r.key}>
          <DecisionLines
            r={r}
            now={now}
            canWrite={canWrite}
            asked={askedKeys.has(r.key)}
            toRatify={ratifyKeys.has(r.key)}
            onDeadline={onDeadline.get(r.key)}
            open={open === r.key}
            onAnswer={(why) => {
              setPurpose(why)
              setOpen(open === r.key ? undefined : r.key)
            }}
          />
          {/* The card opens right under its own row, which names it (round 2, R2-67). */}
          {open === r.key && !beside && <InPlaceCard key={open + purpose} decisionKey={open} purpose={purpose} ticket={ticket} still={openKeys.filter((k) => k !== open)} now={now} onClose={() => close(r.key)} />}
        </Fragment>
      ))}
      {/* The dialog sits after the rows, not in one: an answered row moves
          below the open ones when the block is read again, and a <dialog>
          moved in the page leaves the top layer, drawn in the page's flow
          with no backdrop and its result out of view. */}
      {open && beside && <InPlaceCard key={open + purpose} decisionKey={open} purpose={purpose} ticket={ticket} still={openKeys.filter((k) => k !== open)} now={now} asDialog onClose={() => close(open)} />}
      {moreText && (
        <div className={s.moreRow} data-testid="decisions-more">
          <button type="button" className={s.more} onClick={() => setShowMore(!showMore)} aria-expanded={showMore}>
            {moreText}
          </button>
          {showMore && moreKeys.length > 0 && (
            <span className={s.moreKeys}>
              {moreKeys.map((k, i) => (
                <span key={k}>
                  {i > 0 ? ', ' : ''}
                  <Link to={`/d/${k}`}>{k}</Link>
                </span>
              ))}
              {more > moreKeys.length ? ` and ${more - moreKeys.length} more` : ''}
            </span>
          )}
        </div>
      )}
    </Panel>
  )
}

function DecisionLines({
  r,
  now,
  canWrite,
  asked,
  toRatify,
  onDeadline,
  open,
  onAnswer,
}: {
  r: DecisionBrief
  now: number
  canWrite: boolean
  asked?: boolean
  toRatify?: boolean
  onDeadline?: DecisionRow['on_deadline']
  open: boolean
  onAnswer: (why: 'answer' | 'ratify') => void
}) {
  const waiting = r.state === 'open' || r.state === 'delegated'
  const a = r.answer
  const urgent = r.urgency === 'high' || r.urgency === 'urgent'
  return (
    <div className={s.decision} data-testid="block-decision" data-key={r.key} data-state={r.state}>
      <div className={s.top} data-testid="block-top">
        <Link to={`/d/${r.key}`} className={s.key} data-testid="block-key">
          <Key>{r.key}</Key>
        </Link>
        {waiting ? (
          <>
            <Badge tone="accent">
              <Pause size={12} />
              Blocks this ticket
            </Badge>
            {r.urgency && r.urgency !== 'normal' && <Badge tone={urgent ? 'warning' : 'neutral'}>{r.urgency}</Badge>}
          </>
        ) : (
          <StateBadge state={r.state} pending={r.ratification === 'pending'} own={!!r.source} />
        )}
      </div>
      {/* The question in at most 3 lines while it waits, 2 once answered,
          in the blend's 360-pixel side column; whole in its title, on its
          page and in the card Answer opens (the owner's report F3; C4's caps). */}
      <p className={cx(s.question, waiting ? s.clamp3 : s.clamp2)} data-testid="block-question" title={r.question}>
        <KeyText text={r.question} />
        {r.truncated && !a ? '…' : ''}
      </p>
      {waiting ? (
        <>
          <div className={s.meta}>
            {r.kind} · to {addresseeText(r.addressee)}
            {r.deadline ? ` · ${deadlineText({ deadline: r.deadline, on_deadline: onDeadline, state: r.state }, now)}` : ''}
          </div>
          {canWrite && (
            <div className={s.row}>
              {asked && !open ? (
                // Asked of someone else: it waits on them; answering it oneself
                // is a choice, as on the decision's page (round 2, R2-24).
                <>
                  <span className={s.faint}>waiting on {addresseeText(r.addressee ?? '')}</span>
                  <Button variant="link" size="sm" onClick={() => onAnswer('answer')} aria-expanded={false} data-testid="block-answer">
                    Answer it yourself…
                  </Button>
                </>
              ) : (
                <Button size="sm" onClick={() => onAnswer('answer')} aria-expanded={open} data-testid="block-answer">
                  {open ? 'Close' : 'Answer'}
                </Button>
              )}
            </div>
          )}
        </>
      ) : a ? (
        <>
          {/* The answer as given, the option chosen in bold, and its
              comment under it, each in at most 2 lines (C4), in one quote
              (.quote, .quote .c). */}
          {/* What an agent decided without asking is its title too: said once. */}
          {(a.text || a.option || a.comment) && !(r.source && a.text === r.question) && (
            <blockquote className={s.quote}>
              {(a.text || a.option) && (
                <p className={cx(s.answer, s.clamp2)} data-testid="block-quote">
                  {a.text ? a.text : <b>{optionText(a.option, undefined, a.label)}</b>}
                </p>
              )}
              {a.comment && (
                <p className={cx(s.comment, s.clamp2)} data-testid="block-comment">
                  {a.comment}
                </p>
              )}
            </blockquote>
          )}
          <div className={s.meta} data-testid="block-answer-line">
            {a.text && a.option ? `${optionText(a.option, undefined, a.label)} · ` : ''}
            <span title={actorLine(a.by)}>{actorShort(a.by)}</span>{r.source ? (a.by?.kind === 'agent' ? ` decided it without asking · ${r.source}` : ' changed it') : ''} · {ago(a.at, now)}
            {a.via_token ? ' · via token' : ''}
            {r.supersedes ? ` · supersedes ${r.supersedes}` : ''}
          </div>
          {/* Waiting for the viewer's ratification: said in the accent of what
              waits on them, and done in place (round 3, R3-26). */}
          {toRatify && (
            <div className={s.row} data-testid="block-to-ratify">
              <Badge tone="accent">to ratify</Badge>
              {canWrite && (
                <Button size="sm" onClick={() => onAnswer('ratify')} aria-expanded={open} data-testid="block-ratify">
                  {open ? 'Close' : 'Ratify'}
                </Button>
              )}
            </div>
          )}
        </>
      ) : (
        <div className={s.meta}>{r.state}</div>
      )}
    </div>
  )
}

/**
 * The ticket's decisions that wait on the viewer's answer: the viewer's
 * queue for the ticket on Decide (decision.list waiting_on=me and ticket=,
 * the one server set), less those the viewer asked and those waiting for a
 * ratification, as Decide's Decide tab counts them. The composer's lines,
 * its "N more" and a note's menu read it, so the count and Decide agree
 * (R209, BAT-48; item 5's rulings). It reads one page of
 * DECISIONS_WAITING_PAGE; cut says the queue holds more, so a count reads
 * "50+" rather than too few.
 */
export const DECISIONS_WAITING_PAGE = 50
export function useDecisionsWaitingOnMe(ticket: string | undefined): { rows: DecisionRow[]; cut: boolean } {
  const queue = useDecisionList(ticket ? { waiting_on: 'me', ticket, limit: DECISIONS_WAITING_PAGE } : null)
  // A lean row is answered from its weigh-in card, never in place (R406 part 4).
  return { rows: (queue.data?.decisions ?? []).filter((x) => !x.asked && x.waiting_for !== 'ratify' && asksAnswer(x)), cut: !!queue.data?.next_cursor }
}

/**
 * A decision's card, opened in place on the ticket, with its own Send.
 * comment starts its comment with words carried from the composer or a
 * note (R209, BAT-48); returnFocus is where focus goes when the dialog
 * closes, the decision's row by default.
 */
export function InPlaceCard({ decisionKey, purpose, ticket, still, now, asDialog, comment, returnFocus, onSent, onClose }: { decisionKey: string; purpose: 'answer' | 'ratify'; ticket: string; still: string[]; now: number; asDialog?: boolean; comment?: string; returnFocus?: () => HTMLElement | null; onSent?: (comment: string) => void; onClose: () => void }) {
  const ws = wsOfDecision(decisionKey)
  const got = useDecisionCard(decisionKey)
  const config = useConfig(ws)
  const kinds = kindsOf(config.data?.config)
  const viewer = useViewer(ws)
  const delegates = useDelegates(ws)
  const d = got.data?.decision
  const actions = d ? decisionActions(d, viewer, kinds) : undefined
  const card = useSingleCard(d, purpose, onSent && ((_, sent) => onSent(sent)), comment)
  useShortcuts((a) => (d ? cardKey(a, card, d.options ?? [], purpose, !!actions?.delegate) : false), !!d)
  // Another's change to the decision marks the card at once (appendix C5).
  const { me } = useSession()
  const onEvents = useCallback(
    (_: string, es: FeedEvent[]) => {
      const mark = es.map((e) => liveMark(e, decisionKey, me?.sessionId)).find(Boolean)
      if (mark && !card.state.ack) {
        card.setState({ ...card.state, mark })
        // Then stopped: words carried here join the draft as it is.
        if (card.waiting) card.undo()
      }
    },
    [decisionKey, me?.sessionId, card],
  )
  useDecisionFeed(ws ? [ws] : [], onEvents, got.data?.as_of_seq)
  const body = d && actions && (
    <div className={s.inPlace} data-testid="in-place-card" data-ticket={ticket} data-dialog={asDialog ? '' : undefined}>
      <DecisionCard
        d={d}
        purpose={purpose}
        state={card.state}
        onState={card.setState}
        actions={actions}
        delegates={delegates}
        locked={card.waiting || card.busy}
        omitted={got.data?.omitted}
        kinds={kinds}
        here={ticket}
        hereStill={still}
        underRow={!asDialog}
        hideRatifyBadge
        after={
          <Button size="sm" onClick={onClose} data-testid="in-place-close">
            Close
          </Button>
        }
        now={now}
        level={3}
        // Under the ticket's h1, with no question heading of its own (round 3,
        // R3-51); in the dialog, under its title, with the question.
        whyLevel={asDialog ? undefined : 2}
        onReread={() => {
          void got.reload().then(() => card.clearResult())
        }}
        onSendKey={card.send}
        onWhole={() => window.open(`/d/${d.key}`, '_self')}
        footer={
          <SendBar
            summary={draftSummary(card.state.draft, d.options ?? [])}
            sending={sendingWhat(card.state.draft, d.options ?? [])}
            problem={card.problem}
            canSend={card.canSend && (purpose === 'ratify' ? actions.ratify : actions.answer)}
            waiting={card.waiting}
            msLeft={card.msLeft}
            busy={card.busy}
            label={purpose === 'ratify' ? 'Ratify' : 'Send'}
            onSend={card.send}
            onUndo={card.undo}
            onSendNow={card.sendNow}
          />
        }
      />
      {!(purpose === 'ratify' ? actions.ratify : actions.answer) && !card.state.ack && <p className={s.faint}>Your authority does not cover this decision; the card shows it, and who can answer it is on its page.</p>}
    </div>
  )
  const content = got.error && !d ? <ProblemNotice error={got.error} /> : body || <Spinner size={14} label={`Loading ${decisionKey}`} />
  if (!asDialog) return content
  const dr = card.state.draft
  // Typed words are asked about before they are dropped, as every dialog does (finding r-19).
  const typed = !card.state.ack && !card.waiting && !!(dr.text || dr.comment || dr.reasoning || dr.evidence)
  return (
    <Dialog
      title={`${purpose === 'ratify' ? 'Ratify' : 'Answer'} ${decisionKey}`}
      wide
      onClose={onClose}
      dirty={typed}
      testid="in-place-dialog"
      // Closing puts focus back on its row (round 3, R3-24).
      returnFocus={returnFocus ?? (() => document.querySelector<HTMLElement>(`[data-testid="block-decision"][data-key="${CSS.escape(decisionKey)}"] :is([data-testid="block-answer"], a)`))}
    >
      {content}
    </Dialog>
  )
}
