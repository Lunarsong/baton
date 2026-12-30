// What agents decided without the viewer (BAT-185; BAT-D131's option A), on
// the Ratify tab under what waits there: one card for each agent, "3
// decided without you, by impl-1", with a line for each decision, Confirm
// and Change… on each, and Confirm all in its head. Nothing here waits on
// the viewer: each stands by itself on its day, unless agents may no longer
// decide its kind, which its card and its line then say. A card of many
// opens at its head's Show.
//
// Confirm, Confirm all and a change are held for the undo window as every
// Send is, each saying so where it was pressed.
import { useCallback, useEffect, useRef, useState, useSyncExternalStore, type RefObject } from 'react'
import { Link } from 'react-router'
import { api, call } from '../../api/client'
import type { DecisionAnswerBatchResult, DecisionRow } from '../../api/types'
import { invalidate } from '../../api/useApi'
import { cx } from '../../lib/cx'
import { answerBody, BATCH_MAX, batchBody, cutText, draftProblem, newDraft, resultsByCard, type CardDraft } from '../../lib/decisions'
import { useDraft } from '../../lib/drafts'
import { plural } from '../../lib/format'
import { heldDraft, holdOf, keeps, liveHolds, sendHeld, tookDraft, undoHold, watchHolds } from '../../lib/heldSend'
import { changedSince, changeNote, notConfirmed, ownGroups, ownLine, ownWaits, ownWords, OWN_OPEN, type OwnGroup } from '../../lib/ownRecords'
import { failureText } from '../../lib/problem'
import { useShortcuts } from '../../lib/shortcuts'
import { newKey } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { TextArea } from '../../ui/TextField'
import { useToast } from '../../ui/Toast'
import { useUndoSend } from './SendBar'
import { afterAnswer, answerId, backTo, clientHint, problemDocOf, type KeptCard } from './useCard'
import s from './OwnRecords.module.css'

const allId = (agent: string) => `own:${agent}`
const secs = (ms: number) => Math.max(0, Math.ceil(ms / 1000))

/** Which of these decisions has a Send of its own on its way, as a string that changes with it. */
function useSending(keys: readonly string[]): ReadonlySet<string> {
  const sig = useSyncExternalStore(watchHolds, () => keys.filter((k) => ['waiting', 'sending', 'sent'].includes(holdOf(answerId(k))?.phase ?? '')).join(' '))
  return new Set(sig ? sig.split(' ') : [])
}

export interface OwnRecordsProps {
  rows: readonly DecisionRow[]
  /** How many there are, when more than were read. */
  total: number
  /** The index of its first line among the page's rows, for j and k. */
  start: number
  focus: number
  onFocus: (i: number) => void
  /** The keys of the lines on screen, in order. */
  shown: RefObject<string[]>
  after?: boolean
}

export function OwnRecords({ rows, total, start, focus, onFocus, shown, after }: OwnRecordsProps) {
  // A line whose change is being written stays, though the decision was settled meanwhile: its words are the person's.
  const [writing, setWriting] = useState<Record<string, DecisionRow>>({})
  const write = useCallback((r: DecisionRow, on: boolean) => {
    setWriting((w) => {
      if (on) return { ...w, [r.key]: r }
      const { [r.key]: _, ...rest } = w
      return rest
    })
  }, [])
  const here = new Set(rows.map((r) => r.key))
  const groups = ownGroups([...rows, ...Object.values(writing).filter((r) => !here.has(r.key))])
  const [open, setOpen] = useState<Record<string, boolean>>({})
  const isOpen = (g: OwnGroup) => open[g.agent] ?? g.rows.length <= OWN_OPEN
  const lines = groups.flatMap((g) => (isOpen(g) ? g.rows : g.rows.filter((r) => writing[r.key])).map((r) => r.key))
  shown.current = lines
  // u undoes the last one pressed here.
  const mine = (id: string) => groups.some((g) => id === allId(g.agent) || g.rows.some((r) => id === answerId(r.key)))
  useShortcuts((a) => a === 'undo' && undoHold([...liveHolds()].reverse().find((h) => h.phase === 'waiting' && mine(h.id))))
  // A line that goes with the focus in it hands it to the first card's head.
  const root = useRef<HTMLDivElement>(null)
  const within = useRef(false)
  useEffect(() => {
    if (within.current && document.activeElement === document.body) root.current?.querySelector<HTMLElement>('h2')?.focus({ preventScroll: true })
  })
  return (
    <div ref={root} className={cx(s.cards, after && s.after)} data-testid="own-records" onFocus={() => (within.current = true)} onBlur={(e) => e.relatedTarget && !root.current?.contains(e.relatedTarget) && (within.current = false)}>
      {groups.map((g) => (
        <Card key={g.agent} g={g} open={isOpen(g)} onOpen={(on) => setOpen((o) => ({ ...o, [g.agent]: on }))} writing={writing} onWrite={write} index={(k) => start + lines.indexOf(k)} focus={focus} onFocus={onFocus} />
      ))}
      {total > rows.length && (
        <p className={s.note} data-testid="own-more">
          Showing {rows.length} of {total}. The rest appear as you confirm these, or stand by themselves.
        </p>
      )}
    </div>
  )
}

function Card({ g, open, onOpen, writing, onWrite, index, focus, onFocus }: { g: OwnGroup; open: boolean; onOpen: (on: boolean) => void; writing: Readonly<Record<string, DecisionRow>>; onWrite: (r: DecisionRow, on: boolean) => void; index: (key: string) => number; focus: number; onFocus: (i: number) => void }) {
  const toast = useToast()
  const [failed, setFailed] = useState<Record<string, string>>({})
  const [error, setError] = useState('')
  const sending = useSending(g.rows.map((r) => r.key))
  // Confirm all leaves out a line that is on its way, or whose change is being written.
  const ready = g.rows.filter((r) => !sending.has(r.key) && !writing[r.key])
  const all = useUndoSend(allId(g.agent), {
    sent: (h) => {
      const keys = h.held.keys
      const not = notConfirmed(keys, h.reply as (DecisionAnswerBatchResult | undefined)[])
      setFailed(not)
      const n = keys.length - Object.keys(not).length
      if (n) toast(`Confirmed ${plural(n, 'decision')}.`, 'success')
    },
    refused: (h) => setError(failureText(h.error)),
  })
  const busy = all.waiting || all.busy
  const undoRef = useFocusOn(all.waiting)
  const confirmAll = () => {
    setError('')
    setFailed({})
    const parts: { keys: string[]; body: ReturnType<typeof batchBody> }[] = []
    for (let i = 0; i < ready.length; i += BATCH_MAX) {
      const part = ready.slice(i, i + BATCH_MAX)
      parts.push({ keys: part.map((r) => r.key), body: batchBody(part.map((r) => ({ decision: r.key, body: { ...answerBody(newDraft({}, 'ratify'), r.version), client_hint: clientHint() } })), newKey()) })
    }
    const keys = parts.flatMap((p) => p.keys)
    all.start(() => sendParts(parts), {
      what: `${plural(keys.length, 'confirmation')} of what ${g.agent} decided`,
      keys,
      // One request outlives a closed tab; several cannot, so closing it asks first.
      body: parts.length === 1 ? parts[0].body : undefined,
      says: (r: (DecisionAnswerBatchResult | undefined)[]) => {
        const not = Object.keys(notConfirmed(keys, r))
        return not.length ? { not: `Confirmed ${keys.length - not.length} of ${keys.length}. Not confirmed: ${not.join(', ')}.` } : undefined
      },
    })
  }
  const { waits, stands } = ownWords(g.rows)
  const lines = open ? g.rows : g.rows.filter((r) => writing[r.key])
  const id = `own-${g.agent}`
  return (
    <section className={s.card} aria-labelledby={id} data-testid="own-card" data-agent={g.agent}>
      <div className={s.head}>
        <div className={s.words}>
          <h2 id={id} className={s.title} tabIndex={-1}>
            {g.rows.length} decided without you, by {g.agent}
          </h2>
          <p className={s.sub} data-testid="own-words">
            {waits && <span className={s.waits}>{waits} </span>}
            {stands}
          </p>
        </div>
        <div className={s.acts}>
          {busy ? (
            <Held what={`Confirming ${all.waiting ? `${holdOf(allId(g.agent))?.held.keys.length ?? ''} ` : ''}`} waiting={all.waiting} msLeft={all.msLeft} undo={all.undo} undoRef={undoRef} of={`what ${g.agent} decided`} />
          ) : (
            <>
              {g.rows.length > OWN_OPEN && (
                <Button size="sm" variant="ghost" aria-expanded={open} onClick={() => onOpen(!open)} data-testid="own-show">
                  {open ? 'Hide' : `Show ${g.rows.length}`}
                  <span className="sr-only"> decided by {g.agent}</span>
                </Button>
              )}
              {ready.length > 1 && (
                <Button size="sm" onClick={confirmAll} data-testid="own-confirm-all">
                  Confirm all {ready.length}
                  <span className="sr-only"> decided by {g.agent}</span>
                </Button>
              )}
            </>
          )}
        </div>
      </div>
      {error && (
        <p className={s.failed} role="alert" data-testid="own-failed">
          {error}
        </p>
      )}
      {lines.length > 0 && (
        <ul className={s.list} aria-labelledby={id}>
          {lines.map((r) => (
            <Line key={r.key} r={r} locked={busy} failed={failed[r.key]} onWrite={onWrite} index={index(r.key)} focused={index(r.key) === focus} onFocus={onFocus} />
          ))}
        </ul>
      )}
    </section>
  )
}

/** Sends each part in turn. One that fails after another went says so for its own; the first's failure is the whole's. */
async function sendParts(parts: readonly { keys: string[]; body: ReturnType<typeof batchBody> }[]): Promise<(DecisionAnswerBatchResult | undefined)[]> {
  const out: (DecisionAnswerBatchResult | undefined)[] = []
  let stopped: DecisionAnswerBatchResult | undefined
  for (const p of parts) {
    if (stopped) {
      out.push(...p.keys.map(() => stopped))
      continue
    }
    try {
      const r = await sendHeld(() => call(() => api.POST('/v1/decisions/answers', { body: p.body, keepalive: keeps(p.body) })))
      const results = resultsByCard(r.results, p.keys.length)
      results.forEach((x, i) => x && x.status < 300 && afterAnswer(p.keys[i], x.ack))
      out.push(...results)
    } catch (e) {
      if (!out.length) throw e
      stopped = { index: 0, status: 0, problem: problemDocOf(e) } as unknown as DecisionAnswerBatchResult
      out.push(...p.keys.map(() => stopped))
    }
  }
  invalidate((k) => k.startsWith('decision.list:'))
  return out
}

/** Takes the focus as on turns true: Undo, where the pressed button was. */
function useFocusOn(on: boolean) {
  const ref = useRef<HTMLSpanElement>(null)
  const was = useRef(on)
  useEffect(() => {
    if (on && !was.current) ref.current?.querySelector('button')?.focus({ preventScroll: true })
    was.current = on
  }, [on])
  return ref
}

function Held({ what, waiting, msLeft, undo, undoRef, of }: { what: string; waiting: boolean; msLeft: number; undo: () => boolean; undoRef: RefObject<HTMLSpanElement | null>; of: string }) {
  return (
    <>
      <span className={s.held} data-testid="own-held" aria-busy="true">
        {waiting ? `${what.trim()} in ${secs(msLeft)} s` : `${what.trim()}…`}
      </span>
      {waiting && (
        <span ref={undoRef}>
          <Button size="sm" onClick={undo} aria-keyshortcuts="u" data-testid="own-undo">
            Undo<span className="sr-only">: {of}</span>
          </Button>
        </span>
      )}
    </>
  )
}

function Line({ r, locked, failed, onWrite, index, focused, onFocus }: { r: DecisionRow; locked: boolean; failed?: string; onWrite: (r: DecisionRow, on: boolean) => void; index: number; focused: boolean; onFocus: (i: number) => void }) {
  const toast = useToast()
  const id = answerId(r.key)
  // Words of a change that was undone or refused away from here come back.
  const [last] = useState(() => heldDraft<KeptCard>(id))
  const [draft, setDraft] = useState<CardDraft | undefined>(last?.kept.draft.mode === 'override' ? last.kept.draft : undefined)
  const [error, setError] = useState(last?.error ? failureText(last.error) : '')
  useEffect(() => tookDraft(id), [id])
  const writes = !!draft
  useEffect(() => {
    if (writes) onWrite(r, true)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [writes])
  const hold = useUndoSend(id, {
    sent: (h) => {
      const changed = (h.held.kept as KeptCard).draft.mode === 'override'
      setDraft(undefined)
      onWrite(r, false)
      toast(changed ? `Changed ${r.key}. ${r.raised_by} is told.` : `Confirmed ${r.key}.`, 'success')
    },
    refused: (h) => {
      const changed = (h.held.kept as KeptCard).draft.mode === 'override'
      const since = changedSince(problemDocOf(h.error).code, changed)
      if (since) invalidate((k) => k.startsWith('decision.list:'))
      // Read again, its line is gone or says what it is now; a change keeps its line, for its words.
      if (since && !changed) toast(`${r.key} is not confirmed: it changed since you read it.`, 'error')
      else setError(since || failureText(h.error))
    },
  })
  const busy = hold.waiting || hold.busy
  const undoRef = useFocusOn(hold.waiting)
  useDraft(!busy && !!draft?.text.trim())
  const boxRef = useRef<HTMLDivElement>(null)
  const send = (dr: CardDraft) => {
    setError('')
    const body = answerBody(dr, r.version)
    const key = newKey()
    const request = { ...body, idempotency_key: key, client_hint: clientHint() }
    const kept: KeptCard = { draft: dr, version: r.version, state: r.state, idem: { key, of: `${r.key} ${JSON.stringify(body)}` } }
    hold.start(
      () =>
        sendHeld(() => call(() => api.POST('/v1/decisions/{key}/answers', { params: { path: { key: r.key } }, body: request, keepalive: keeps(request) }))).then((ack) => {
          afterAnswer(r.key, ack)
          return ack
        }),
      { what: `${r.key}, ${dr.mode === 'override' ? 'your change' : 'confirmed'}`, keys: [r.key], body: request, back: backTo(r.key), kept },
    )
  }
  const problem = draft ? draftProblem(draft, []) : ''
  const change = () => {
    setDraft({ ...newDraft({}), mode: 'override' })
    requestAnimationFrame(() => boxRef.current?.querySelector('textarea')?.focus())
  }
  const cancel = () => {
    setDraft(undefined)
    setError('')
    onWrite(r, false)
  }
  const q = cutText(r.question, r.truncated)
  const said = error || failed
  return (
    <li className={s.item} data-testid="own-row" data-key={r.key} data-row-index={index} data-waits={ownWaits(r) ? '' : undefined}>
      <div className={s.line}>
        <div className={s.words}>
          <Link to={`/d/${r.key}`} state={{ from: window.location.search }} className={s.question} onFocus={() => onFocus(index)} aria-current={focused ? 'true' : undefined}>
            {q}
          </Link>
          <p className={s.sub} data-testid="own-line">
            {ownLine(r)}
          </p>
        </div>
        <div className={s.acts}>
          {busy ? (
            <Held what={draft ? 'Sending' : 'Confirming'} waiting={hold.waiting} msLeft={hold.msLeft} undo={hold.undo} undoRef={undoRef} of={q} />
          ) : (
            !draft && (
              <>
                {/* Only to who may: confirming takes less than changing. */}
                {r.own_record?.may_change && (
                  <Button size="sm" onClick={change} disabled={locked} data-testid="own-change">
                    Change…<span className="sr-only"> {q}</span>
                  </Button>
                )}
                <Button size="sm" onClick={() => send(newDraft({}, 'ratify'))} disabled={locked} data-testid="own-confirm">
                  Confirm<span className="sr-only"> {q}</span>
                </Button>
              </>
            )
          )}
        </div>
      </div>
      {draft && (
        <div className={s.change} data-testid="own-change-form">
          <div ref={boxRef}>
            <TextArea
              label="What you decide instead"
              value={draft.text}
              onChange={(e) => setDraft({ ...draft, text: e.target.value })}
              onKeyDown={(e) => {
                if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || problem || busy) return
                e.preventDefault()
                send(draft)
              }}
              disabled={busy}
              rows={2}
              spellCheck
              data-testid="own-change-text"
            />
          </div>
          <p className={s.note}>{changeNote(r)}</p>
          {!busy && (
            <div className={s.changeActs}>
              <Button size="sm" variant="ghost" onClick={cancel}>
                Cancel
              </Button>
              <Button size="sm" variant="primary" disabled={problem !== ''} onClick={() => send(draft)} data-testid="own-change-send">
                Send the change
              </Button>
            </div>
          )}
        </div>
      )}
      {said && (
        <p className={s.failed} role="alert" data-testid="own-failed">
          {said}
        </p>
      )}
    </li>
  )
}
