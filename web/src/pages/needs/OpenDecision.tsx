// A decision open in its the Dashboard row (R471): the decision page's own card,
// read whole (so a long Other leaning seeds whole, never the card view's
// 280 bytes), with its keys and its Send bar as they are on the page. A
// weigh-in's card leans, with its leaning bar. Send holds the answer for
// the undo window, as the page does, and the row leaves the list while it
// runs: the Sent line's Undo (or u) stops it there, before anything is
// sent, and the row comes back open. A leaning waits out the same window
// here, so its Undo stops it too. Once the window is over the line says
// Sending until the server has stored it, then Sent. A send that fails
// brings the row back with the card saying what happened. A Send bar shows
// only while its row is open, so Cmd or Ctrl+Enter is the open card's. A
// row closed with a draft in its card keeps the card, hidden, until it
// opens again.
import { useEffect, useRef } from 'react'
import { decisionKeys, useConfig, useDecision } from '../../api/queries'
import { invalidate } from '../../api/useApi'
import { decisionActions, draftSummary, kindsOf, newDraft, sendingWhat, wsOfDecision, type CardDraft } from '../../lib/decisions'
import { useNow } from '../../lib/hooks'
import { sentWords } from '../../lib/needsOpen'
import { useShortcuts } from '../../lib/shortcuts'
import { decisionWeighIn, leanBody } from '../../lib/share'
import { Skeleton } from '../../ui/Skeleton'
import { ProblemNotice } from '../../components/ProblemNotice'
import { cardPurpose } from '../Decision'
import { DecisionCard, LeanBar, useLeaning } from '../decide/DecisionCard'
import { useDelegates, useViewer } from '../decide/live'
import { SendBar, useUndoSend } from '../decide/SendBar'
import { cardKey, useSingleCard } from '../decide/useCard'
import { useDrafted, useInPlace, useOpenReady } from './inPlace'

export function OpenDecision({ id, decisionKey: key }: { id: string; decisionKey: string }) {
  const ip = useInPlace()
  const ws = wsOfDecision(key)
  const got = useDecision(key)
  const config = useConfig(ws)
  const kinds = kindsOf(config.data?.config)
  const viewer = useViewer(ws)
  const delegates = useDelegates(ws)
  const now = useNow(15_000)
  const d = got.data?.decision
  const actions = d ? decisionActions(d, viewer, kinds) : undefined
  const purpose = cardPurpose(d, viewer.handle, viewer.roles, actions?.ratify ?? false)
  const weighIn = d ? decisionWeighIn(d, viewer) : undefined
  const was = useRef({ waiting: false, undone: false, chose: '' })
  // Stored: the line says Sent from the send itself, so it is said even
  // when the list has dropped the row by then.
  const stored = useRef(() => {})
  stored.current = () => ip?.say({ id, words: sentWords({ what: weighIn ? 'leaning' : 'decision', key, chose: was.current.chose, phase: 'sent' }) })
  const card = useSingleCard(d, purpose, () => stored.current(), '', true)
  const reread = async () => {
    invalidate(decisionKeys.of(key))
    await got.reload()
    card.clearResult()
  }
  // useLeaning reads the decision again only once the server has the leaning.
  const leaned = async () => {
    stored.current()
    await reread()
  }
  const lean = useLeaning(d, card, viewer.handle, weighIn?.by ?? '', leaned, !!weighIn)
  const hold = useUndoSend()
  const isOpen = ip?.open === id
  const leaving = !!ip?.leaving.has(id)
  useOpenReady(!!d && !!actions)
  useShortcuts((a) => (d && isOpen ? cardKey(a, card, d.options ?? [], purpose, !!actions?.delegate, !!weighIn) : false), isOpen && !!d)
  // A draft: a leaning not yet sent, or an answer chosen or typed beyond
  // how the card opens.
  const fresh = d ? newDraft(d, purpose) : undefined
  const dr = card.state.draft
  const typed = !!fresh && card.state.ack === undefined && (weighIn ? lean.canSend : (Object.keys(fresh) as (keyof CardDraft)[]).some((k) => dr[k] !== fresh[k]) || !!dr.images?.length)
  useDrafted(id, typed)

  // The window runs: the row leaves with the Sent line, counting down.
  const waiting = card.waiting || hold.waiting
  const msLeft = card.waiting ? card.msLeft : hold.msLeft
  const chose = d ? sendingWhat(card.state.draft, d.options ?? []) : ''
  const what = weighIn ? 'leaning' : 'decision'
  const undo = weighIn ? hold.undo : card.undo
  // Undo in the window: nothing was sent, and the row comes back open.
  const stop = () => {
    if (!undo()) return
    was.current.undone = true
    ip?.say({ id, words: `Not sent: ${key} is back in the list.` })
    ip?.back(id)
  }
  useEffect(() => {
    const secs = Math.ceil(msLeft / 1000)
    const line = { id, words: sentWords({ what, key, chose, phase: 'waiting', secs }), undo: stop, undoWords: `stops it before it is sent; ${key} opens again` }
    if (waiting && !was.current.waiting) {
      was.current.undone = false
      was.current.chose = chose
      ip?.leave(id, line)
    } else if (waiting) ip?.say(line, true)
    else if (was.current.waiting && !was.current.undone) ip?.say({ id, words: sentWords({ what, key, chose, phase: 'sending' }) })
    was.current.waiting = waiting
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [waiting, Math.ceil(msLeft / 1000)])

  // Failed: the row comes back, its card saying what happened.
  useEffect(() => {
    if (!leaving || (card.state.outcome === undefined && lean.error === undefined)) return
    ip?.drop(id)
    ip?.back(id)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [card.state.outcome, lean.error])

  if (got.error && !d) return <ProblemNotice error={got.error} />
  if (!d || !actions) return <Skeleton what={`Loading ${key}`} kind="rows" rows={3} />
  // A leaning the hook would not send (the saved one, or none) never starts the window.
  const held = {
    ...lean,
    send: async () => {
      if (!lean.canSend) return
      hold.start(
        async () => {
          const failed = await lean.send()
          if (failed) throw failed
        },
        { what: `your leaning on ${key}, ${chose}`, body: leanBody(dr), line: true },
      )
    },
  }
  const cardSent = card.state.ack !== undefined && card.state.outcome === undefined
  return (
    <div data-testid="needs-open-decision" data-key={key}>
      <DecisionCard
        d={d}
        purpose={purpose}
        state={card.state}
        onState={card.setState}
        actions={actions}
        delegates={delegates}
        locked={card.waiting || card.busy || hold.waiting || (!!weighIn && (lean.locked || lean.busy))}
        now={now}
        level={3}
        docked={!cardSent && !weighIn}
        kinds={kinds}
        onReread={() => void reread()}
        weighIn={weighIn ? { by: weighIn.by, onSend: () => void held.send() } : undefined}
        onSendKey={card.send}
      />
      {weighIn && <LeanBar lean={held} />}
      {!weighIn && !cardSent && isOpen && (
        <SendBar
          docked
          summary={draftSummary(card.state.draft, d.options ?? [])}
          sending={sendingWhat(card.state.draft, d.options ?? [])}
          problem={card.problem}
          canSend={card.canSend}
          waiting={card.waiting}
          msLeft={card.msLeft}
          busy={card.busy}
          label={purpose === 'ratify' ? 'Ratify' : 'Send'}
          onSend={card.send}
          onUndo={card.undo}
          onSendNow={card.sendNow}
        />
      )}
    </div>
  )
}
