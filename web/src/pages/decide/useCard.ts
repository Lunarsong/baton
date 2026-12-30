// One card's Send (the decision's page, and the card a ticket opens in
// place): the draft, Send held for the undo window, the answer, and what
// became of it. A batch runs many cards through Decide's own Send.
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, call, type ProblemDoc } from '../../api/client'
import { decisionKeys, keys as queryKeys } from '../../api/queries'
import type { DecisionAnswerOut, DecisionView } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { answerBody, draftProblem, draftUntouched, newDraft, outcomeOf, pickOption, sendBlocked, sendingWhat, setMode, type CardDraft, type CardMode, type Purpose } from '../../lib/decisions'
import { useDraft } from '../../lib/drafts'
import { pickIndex, type Action } from '../../lib/keys'
import { heldDraft, holdOf, keeps, sendHeld, tookDraft, type Hold } from '../../lib/heldSend'
import { useIdemKey } from '../../lib/useSubmit'
import type { CardState } from './DecisionCard'
import { useUndoSend } from './SendBar'

/** The problem document behind any failure. */
export function problemDocOf(e: unknown): ProblemDoc {
  if (e instanceof ApiError) return e.problem
  return { type: 'about:blank', title: 'Error', status: 0, code: 'network', detail: e instanceof Error ? e.message : String(e), fix: 'Try again.', retryable: true }
}

/** After an answer: the decision, the queue's count, and the tickets it touched are read again. */
export function afterAnswer(key: string, ack?: DecisionAnswerOut) {
  invalidate(decisionKeys.of(key))
  invalidate((k) => k.startsWith('decision.list:'))
  for (const t of [...(ack?.unblocked ?? []), ...(ack?.entries_created ?? []).map((e) => e.ticket)]) invalidate(queryKeys.ticket(t))
}

/** A decision's card as its Send left it: what the card that opens next takes up. */
export interface KeptCard {
  draft: CardDraft
  /** The version answered, and its state then. */
  version: number
  state: string
  /** The key it went under, and what it sent. */
  idem?: { key: string; of: string }
}

/** The ids a decision's held answer and held leaning go by. */
export const answerId = (key: string) => `decision:${key}`
export const leaningId = (key: string) => `leaning:${key}`
export const backTo = (key: string) => ({ to: `/${/-D\d+$/.test(key) ? 'd' : 't'}/${key}`, words: `Open ${key}` })
const keptOf = (key: string) => heldDraft<KeptCard>(answerId(key)) ?? heldDraft<KeptCard>(leaningId(key))

/** How the decision stands against what was answered, when it has moved since: as a change marks an open card. */
export function movedMark(d: DecisionView, k: Pick<KeptCard, 'version' | 'state'>): CardState['mark'] {
  if (d.version === k.version) return undefined
  return d.state === k.state ? 'amended' : d.state === 'answered' ? 'answered' : 'closed'
}

/** Whether a word goes on where text a ends and text b begins. */
const midWord = (a: string, b: string) => /[\p{L}\p{N}]$/u.test(a) && /^[\p{L}\p{N}]/u.test(b)

/** Whether a draft has the words carried to its card, or none were; not where they are only part of a longer word, as "no" is of "now". */
function sentWith(dr: CardDraft, comment: string): boolean {
  const words = comment.trim()
  const around = dr.comment.split(words)
  return !words || around.slice(1).some((after, i) => !/[\p{L}\p{N}]$/u.test(around[i]) && !/^[\p{L}\p{N}]/u.test(after))
}

/** A draft with the words carried to its card under its own, or in their place where they go on from them, not where only a word does, as "Good" from "Go". */
function joined(dr: CardDraft, comment: string): CardDraft {
  const goesOn = comment.startsWith(dr.comment) && !midWord(dr.comment, comment.slice(dr.comment.length))
  return { ...dr, comment: goesOn ? comment : `${dr.comment}\n\n${comment}` }
}
/** Whether an answer or a leaning of the decision counts still. */
const counts = (key: string) => !!holdOf(answerId(key)) || !!holdOf(leaningId(key))
/** Whether the card opens on a Send that counts still and has none of the words carried to it: they join its draft once it is undone. */
function carriedApart(d: DecisionView | undefined, comment: string): boolean {
  const k = d && keptOf(d.key)
  return !!k && !sentWith(k.kept.draft, comment) && counts(d.key)
}

/** The card as it opens: the words of a Send that still counts, or that was undone or refused away from it; else a fresh draft. */
function opening(d: DecisionView | undefined, purpose: Purpose, comment: string): CardState {
  const k = d && keptOf(d.key)
  if (!d || !k) return { draft: { ...newDraft(d ?? {}, purpose), comment } }
  // Words carried here join those, unless their Send counts still: it goes as it was pressed.
  const kept = k.kept.draft
  const draft = !sentWith(kept, comment) && !counts(d.key) ? joined(kept, comment) : kept
  return { draft, resumed: true, mark: movedMark(d, k.kept), outcome: k.error === undefined ? undefined : outcomeOf(problemDocOf(k.error)) }
}

/** The mode of the draft a card will take up, so that its page opens it the way it was: an override, an answer to one's own question. */
export const keptMode = (key: string) => keptOf(key)?.kept.draft.mode

export interface SingleCard {
  /** The card's text is sent, being sent, or as it was saved: it is no draft (a leaning's card). */
  rest: (on: boolean) => void
  state: CardState
  setState: (s: CardState) => void
  waiting: boolean
  busy: boolean
  msLeft: number
  canSend: boolean
  problem: string
  /** Send, or, while the window runs, send at once (ruling R91: Cmd or Ctrl+Enter pressed again). */
  send: () => void
  undo: () => boolean
  /** Sends at once what waits in the window (ruling R91's Send now). */
  sendNow: () => boolean
  /** Clears what the last Send left (after reading the decision again), keeping the draft. */
  clearResult: () => void
}

/**
 * One decision's card. comment starts its draft's comment: words carried
 * from the ticket's composer or a note (R209, BAT-48). onSent hears the
 * stored answer and the comment it was sent with. onHeld hears each Send as
 * it is held: a Dashboard row's, whose page has the line with its Undo.
 */
export function useSingleCard(d: DecisionView | undefined, purpose: Purpose, onSent?: (ack: DecisionAnswerOut, comment: string) => void, comment = '', onHeld?: (h: Hold) => void): SingleCard {
  const [state, setState] = useState<CardState>(() => opening(d, purpose, comment))
  // Another decision: its own card, before anything of it is drawn.
  const [at, setAt] = useState(d?.key)
  const [apart, setApart] = useState(() => carriedApart(d, comment))
  if (at !== d?.key) {
    setAt(d?.key)
    setApart(carriedApart(d, comment))
    setState(opening(d, purpose, comment))
  }
  const idem = useIdemKey()
  const pressed = useRef<Hold>(undefined)
  // The Send it opened on did not go: the words carried here join its draft.
  const join = () => {
    if (!apart) return
    setApart(false)
    setState((s) => ({ ...s, draft: joined(s.draft, comment) }))
  }
  const undoSend = useUndoSend(
    d && answerId(d.key),
    {
      sent: (h) => {
        idem.settle()
        const kept = h.held.kept as KeptCard
        const ack = h.reply as DecisionAnswerOut
        setState((s) => ({ ...s, ack, ackAt: Date.now(), outcome: undefined, sent: kept.draft }))
        // The card it was pressed on tells its host itself, shown or not.
        // Words carried to it since were not in what was sent.
        if (h !== pressed.current) onSentRef.current?.(ack, sentWith(kept.draft, comment) ? kept.draft.comment : '')
      },
      refused: (h) => {
        const kept = h.held.kept as KeptCard
        // Only a failure that may have stored the answer keeps the key, so
        // sending again replays it rather than answering twice.
        idem.settle(h.error)
        idem.resume(kept.idem, h.error)
        setState((s) => ({ ...s, outcome: outcomeOf(problemDocOf(h.error)), sent: kept.draft, ack: undefined }))
        join()
      },
      undone: () => join(),
    },
    !onHeld,
  )
  const busy = undoSend.busy
  // Words typed and not sent are kept: a link in the question or the context,
  // as a key's, asks before it leaves them.
  const { text, comment: said, reasoning, evidence } = state.draft
  // A leaning holds none while it is sent, or as it was saved: its card says so (rest).
  const [resting, setResting] = useState(false)
  useDraft(!resting && !undoSend.waiting && !busy && !state.ack && !!(text || said || reasoning || evidence).trim())
  const keyRef = useRef(d?.key)
  const onSentRef = useRef(onSent)
  onSentRef.current = onSent

  // The card has the words now: they are its own to keep or lose.
  useEffect(() => {
    if (!d) return
    const last = heldDraft<KeptCard>(answerId(d.key))
    if (last?.error !== undefined) idem.resume(last.kept.idem, last.error)
    tookDraft(answerId(d.key))
    tookDraft(leaningId(d.key))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [d?.key])
  // Back while its Send counts, and the decision has moved: it is stopped,
  // as it would answer what the person has not read, and the draft marked.
  useEffect(() => {
    const k = d && undoSend.waiting ? heldDraft<KeptCard>(answerId(d.key)) : undefined
    const mark = k && movedMark(d!, k.kept)
    if (!mark || !undoSend.undo()) return
    setState((s) => ({ ...s, mark }))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [d?.version, undoSend.waiting])

  // The same decision for another purpose (an agent's answer now waits for
  // the viewer's ratification): a draft with nothing chosen or typed takes
  // the new purpose's (round 1, R1-49).
  const purposeRef = useRef(purpose)
  useEffect(() => {
    if (keyRef.current === d?.key) {
      if (purposeRef.current !== purpose) {
        purposeRef.current = purpose
        setState((s) => (s.ack === undefined && s.outcome === undefined && draftUntouched(s.draft) ? { draft: newDraft(d ?? {}, purpose) } : s))
      }
      return
    }
    keyRef.current = d?.key
    purposeRef.current = purpose
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [d?.key, purpose])

  const sentAlready = state.ack !== undefined && state.outcome === undefined
  const problem = d ? draftProblem(state.draft, d.options ?? [], purpose) : 'Loading.'
  const canSend = !!d && !undoSend.waiting && !busy && problem === '' && !sendBlocked(state) && !sentAlready

  const send = useCallback(() => {
    if (undoSend.waiting) {
      undoSend.sendNow()
      return
    }
    if (!d || !canSend) return
    const key = d.key
    const sent = state.draft
    const body = answerBody(sent, d.version)
    const of = `${key} ${JSON.stringify(body)}`
    const request = { ...body, idempotency_key: idem.get(of), client_hint: clientHint() }
    const chose = sendingWhat(sent, d.options ?? [])
    const kept: KeptCard = { draft: sent, version: d.version, state: d.state, idem: { key: request.idempotency_key, of } }
    const h = undoSend.start(
      () =>
        sendHeld(() => call(() => api.POST('/v1/decisions/{key}/answers', { params: { path: { key } }, body: request, keepalive: keeps(request) }))).then((ack) => {
          afterAnswer(key, ack)
          // The page may show another decision by now.
          // It hears the comment only with the words carried here in it: taken out by hand, they were not sent.
          if (keyRef.current === key) onSentRef.current?.(ack, sentWith(sent, comment) ? sent.comment : '')
          return ack
        }),
      { what: `${key}, ${chose}`, keys: [key], body: request, back: backTo(key), kept, line: { what: 'decision', key, chose } },
    )
    pressed.current = h
    if (h) onHeld?.(h)
  }, [d, canSend, state.draft, undoSend, idem, onHeld, comment])

  return {
    rest: setResting,
    state,
    setState,
    waiting: undoSend.waiting,
    busy,
    msLeft: undoSend.msLeft,
    canSend,
    problem,
    send,
    undo: undoSend.undo,
    sendNow: undoSend.sendNow,
    clearResult: () => setState((s) => ({ draft: s.draft })),
  }
}

/** The browser's own hint, never attribution: "phone" or "desktop". */
export function clientHint(): string {
  return typeof window !== 'undefined' && window.matchMedia?.('(max-width: 699px)').matches ? 'web:phone' : 'web:desktop'
}

/**
 * A card's keys (appendix C5): 1 to 6 choose, c Change…, o Other…, d
 * Delegate…, u undoes. A weigh-in's card has Other… alone, so there c and
 * d do nothing (R427). Returns whether the key did something.
 */
export function cardKey(a: Action, c: { state: CardState; setState: (s: CardState) => void; waiting: boolean; undo: () => boolean }, options: { key: string }[], purpose: Purpose, delegable: boolean, weighIn = false): boolean {
  if (a === 'undo') return c.undo()
  if (c.waiting) return false
  const dr = c.state.draft
  const i = pickIndex(a)
  if (i >= 0) {
    const o = options[i]
    if (!o || purpose === 'ratify') return false
    c.setState({ ...c.state, draft: pickOption(dr, o.key, purpose === 'final' ? 'final' : 'answer'), focus: undefined })
    return true
  }
  if (purpose !== 'answer') return false
  const mode: CardMode | undefined = a === 'other' ? 'other' : weighIn ? undefined : a === 'create' ? 'change' : a === 'delegate' && delegable ? 'delegate' : undefined
  if (!mode) return false
  c.setState({ ...c.state, draft: setMode(dr, mode), focus: mode === 'delegate' ? 'delegate' : 'text' })
  return true
}
