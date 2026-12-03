// One card's Send (the decision's page, and the card a ticket opens in
// place): the draft, Send held for the undo window, the answer, and what
// became of it. A batch runs many cards through Decide's own Send.
import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, call, type ProblemDoc } from '../../api/client'
import { decisionKeys, keys as queryKeys } from '../../api/queries'
import type { DecisionAnswerOut, DecisionView } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { answerBody, draftProblem, draftUntouched, newDraft, outcomeOf, pickOption, sendBlocked, setMode, type CardMode, type Purpose } from '../../lib/decisions'
import { pickIndex, type Action } from '../../lib/keys'
import { newKey } from '../../lib/useSubmit'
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

export interface SingleCard {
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
 * stored answer and the comment it was sent with.
 */
export function useSingleCard(d: DecisionView | undefined, purpose: Purpose, onSent?: (ack: DecisionAnswerOut, comment: string) => void, comment = ''): SingleCard {
  const [state, setState] = useState<CardState>(() => ({ draft: { ...newDraft(d ?? {}, purpose), comment } }))
  const [busy, setBusy] = useState(false)
  const undoSend = useUndoSend()
  const idem = useRef<string | undefined>(undefined)
  const keyRef = useRef(d?.key)
  const onSentRef = useRef(onSent)
  onSentRef.current = onSent

  // Another decision, or another purpose: a fresh draft.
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
    setState({ draft: { ...newDraft(d ?? {}, purpose), comment } })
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
    const k = (idem.current ??= newKey())
    undoSend.start(() => {
      setBusy(true)
      call(() => api.POST('/v1/decisions/{key}/answers', { params: { path: { key } }, body: { ...body, idempotency_key: k, client_hint: clientHint() } }))
        .then((ack) => {
          idem.current = undefined
          setState((s) => ({ ...s, ack, ackAt: Date.now(), outcome: undefined, sent }))
          afterAnswer(key, ack)
          onSentRef.current?.(ack, sent.comment)
        })
        .catch((e) => {
          const p = problemDocOf(e)
          // Only a failure that may have stored the answer keeps the key, so
          // sending again replays it rather than answering twice.
          if (p.code !== 'network' && p.code !== 'outcome_unknown') idem.current = undefined
          setState((s) => ({ ...s, outcome: outcomeOf(p), sent, ack: undefined }))
        })
        .finally(() => setBusy(false))
    })
  }, [d, canSend, state.draft, undoSend])

  return {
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
