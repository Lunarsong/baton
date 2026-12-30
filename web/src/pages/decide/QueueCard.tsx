// A phone's open card on Decide (R121b; the blend's decision-phone.html):
// the tab's first decision whole, under the tabs, with its Send bar after
// it, across the screen. It is the decision page's card: the same purpose
// (an answer, a delegate's final, or a ratification with Override beside
// Ratify), the same marks from the feed, the same keys. Once sent it says
// what was done and offers the next step the page gives it; before then,
// the dashed row under it says where the next waiting work is.
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { decisionKeys, useConfig, useDecision } from '../../api/queries'
import type { FeedEvent } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { ProblemNotice } from '../../components/ProblemNotice'
import { decisionActions, draftSummary, draftUntouched, kindsOf, liveMark, newDraft, sendingWhat, wsOfDecision } from '../../lib/decisions'
import { ownDecision } from '../../lib/ownRecords'
import { actorShort } from '../../lib/format'
import { useShortcuts } from '../../lib/shortcuts'
import { useSession } from '../../session'
import { Button } from '../../ui/Button'
import { Skeleton } from '../../ui/Skeleton'
import { cardPurpose } from '../Decision'
import { DecisionCard } from './DecisionCard'
import { useDecisionFeed, useDelegates, useViewer } from './live'
import { SendBar } from './SendBar'
import { cardKey, keptMode, useSingleCard } from './useCard'
import s from './Decide.module.css'

export function QueueCard({ decisionKey: key, onRatifyTab, now, after, queueNext }: { decisionKey: string; onRatifyTab: boolean; now: number; after: ReactNode; queueNext?: ReactNode }) {
  const ws = wsOfDecision(key)
  const got = useDecision(key)
  const config = useConfig(ws)
  const kinds = kindsOf(config.data?.config)
  const viewer = useViewer(ws)
  const delegates = useDelegates(ws)
  const { me } = useSession()
  const [overriding, setOverriding] = useState(() => keptMode(key) === 'override')
  const [news, setNews] = useState('')
  const d = got.data?.decision
  const actions = d ? decisionActions(d, viewer, kinds) : undefined
  const purpose = cardPurpose(d, viewer.handle, viewer.roles, actions?.ratify ?? false)
  const cardFor = overriding ? 'answer' : purpose
  const card = useSingleCard(d, cardFor, () => setOverriding(false))

  const own = !!d && ownDecision(d)
  // Override puts the card into override mode, as on the decision's page.
  useEffect(() => {
    if (overriding && d && card.state.draft.mode !== 'override') card.setState({ draft: { ...newDraft(d), mode: 'override' } })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [overriding])

  // Another's change: a Send in its window stops and a draft is marked, to
  // be read again; with no draft the card is read again in place and the
  // news said quietly (round 1, R1-49).
  const onEvents = useCallback(
    (_: string, es: FeedEvent[]) => {
      const mine = es.filter((e) => e.object === key)
      if (mine.length === 0) return
      const marked = mine.find((e) => liveMark(e, key, me?.sessionId))
      const mark = marked ? liveMark(marked, key, me?.sessionId) : undefined
      if (mark && marked && !card.state.ack) {
        if (card.waiting || !draftUntouched(card.state.draft)) {
          if (card.waiting) card.undo()
          card.setState({ ...card.state, mark })
        } else {
          const who = actorShort(marked.actor)
          setNews(mark === 'answered' ? `${who} answered just now.` : mark === 'amended' ? `${who} changed it just now; this is the new version.` : 'It was closed just now.')
        }
      }
      void got.reload()
    },
    [key, me?.sessionId, card, got],
  )
  useDecisionFeed(ws ? [ws] : [], onEvents, got.data?.as_of_seq)

  const wantCard = !!d && !!actions && (overriding || (purpose === 'ratify' ? actions.ratify : purpose === 'final' ? true : actions.answer))
  const sent = card.state.ack !== undefined && card.state.outcome === undefined
  const showCard = wantCard || card.state.ack !== undefined || card.state.outcome !== undefined || card.state.mark !== undefined

  useShortcuts((a) => (d && showCard ? cardKey(a, card, d.options ?? [], cardFor, !!actions?.delegate) : false), showCard)

  if (got.error && !d) return <ProblemNotice error={got.error} title={`${key} could not be read.`} />
  if (!d || !actions) return <Skeleton kind="rows" rows={3} what={`Loading ${key}`} />

  // No longer the viewer's to answer, and nothing of theirs on it: one
  // quiet line, and the next step.
  if (!showCard)
    return (
      <div className={s.queueGone} data-testid="queue-card-gone" data-key={key}>
        <p className={s.newsLine} role="status">
          {news || `${key} no longer waits on you.`}
        </p>
        {after}
      </div>
    )

  const overrideButton = overriding ? (
    <Button variant="ghost" onClick={() => setOverriding(false)}>
      {own ? 'Cancel the change' : 'Cancel the override'}
    </Button>
  ) : actions.override ? (
    <Button onClick={() => setOverriding(true)} data-testid="action-override">
      {own ? 'Change…' : 'Override…'}
    </Button>
  ) : null

  return (
    <div className={s.queueCard} data-testid="queue-card" data-key={key} data-overdue={d.overdue ? '' : undefined} tabIndex={-1}>
      {news && !card.state.mark && (
        <p className={s.newsLine} role="status" data-testid="decision-news">
          {news}
        </p>
      )}
      <DecisionCard
        d={d}
        purpose={cardFor}
        state={card.state}
        onState={card.setState}
        actions={actions}
        delegates={delegates}
        locked={card.waiting || card.busy}
        now={now}
        level={2}
        alone
        kinds={kinds}
        // On the Ratify tab, "to ratify" would only repeat its name (R2-71).
        hideRatifyBadge={onRatifyTab}
        onReread={() => {
          invalidate(decisionKeys.of(key))
          void got.reload().then(() => card.clearResult())
        }}
        onSendKey={card.send}
        onOverride={() => setOverriding(true)}
        after={after}
      />
      {!sent && queueNext}
      {!sent && (
        <SendBar
          across
          summary={draftSummary(card.state.draft, d.options ?? [])}
          sending={sendingWhat(card.state.draft, d.options ?? [])}
          problem={card.problem}
          canSend={card.canSend}
          waiting={card.waiting}
          msLeft={card.msLeft}
          busy={card.busy}
          label={overriding ? (own ? 'Send the change' : 'Override') : purpose === 'ratify' ? (own ? 'Confirm' : 'Ratify') : 'Send'}
          secondary={purpose === 'ratify' ? overrideButton : undefined}
          onSend={card.send}
          onUndo={card.undo}
          onSendNow={card.sendNow}
        />
      )}
    </div>
  )
}
