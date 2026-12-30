// A decision's answer, opened in place from its key in any rendered text
// (appendix C4): the question, the state and the answer in force with its
// comment, verbatim, in a small panel by the key; Esc or a click elsewhere
// closes it, and its key opens the decision's page.
import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router'
import { getDecision } from '../api/queries'
import type { DecisionGet } from '../api/types'
import { STATE_WORDS } from '../lib/decisions'
import { useRedactions } from '../lib/redacted'
import { AnswerQuote } from '../pages/decide/Answer'
import { Spinner } from '../ui/Spinner'
import { KeyText } from './KeyText'
import { ProblemNotice } from './ProblemNotice'
import s from './DecisionPeek.module.css'
import { Key } from '../ui/Key'

export interface Peek {
  key: string
  /** The modal dialog the key is in, over which the peek is drawn: under it, it could be neither seen nor pressed. */
  over?: Element | null
  /** Where the key is on screen. */
  at: { left: number; top: number; bottom: number }
}

export function DecisionPeek({ peek, onClose }: { peek: Peek; onClose: () => void }) {
  const [got, setGot] = useState<DecisionGet>()
  const [error, setError] = useState<unknown>()
  const ref = useRef<HTMLDivElement>(null)
  const redactions = useRedactions()

  useEffect(() => {
    let live = true
    getDecision(peek.key, true).then(
      (r) => live && setGot(r),
      (e) => live && setError(e),
    )
    return () => {
      live = false
    }
  }, [peek.key, redactions])

  useEffect(() => {
    ref.current?.focus()
    // Escape closes the peek alone, not the dialog under it too.
    const key = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      // A dialog opened over the peek, as Search is, has its own.
      const at = e.target instanceof Element && e.target.closest('dialog[open]')
      if (at && at !== peek.over) return
      e.preventDefault()
      e.stopPropagation()
      onClose()
    }
    const down = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) onClose()
    }
    window.addEventListener('keydown', key, true)
    window.addEventListener('mousedown', down)
    return () => {
      window.removeEventListener('keydown', key, true)
      window.removeEventListener('mousedown', down)
    }
  }, [onClose, peek.over])

  // Below the key, kept on screen; above it when there is no room below.
  const width = Math.min(420, window.innerWidth - 16)
  const left = Math.max(8, Math.min(peek.at.left, window.innerWidth - width - 8))
  const below = window.innerHeight - peek.at.bottom > 260
  const pos = below ? { top: peek.at.bottom + 4 } : { bottom: window.innerHeight - peek.at.top + 4 }
  const d = got?.decision
  return createPortal(
    <div ref={ref} className={s.peek} role="dialog" aria-label={`Decision ${peek.key}`} tabIndex={-1} data-testid="decision-peek">
      <PeekPosition left={left} width={width} {...pos} />
      <div className={s.head}>
        <Link to={`/d/${peek.key}`} className={s.key}>
          <Key>{peek.key}</Key>
        </Link>
        {d && <span className={s.state}>{STATE_WORDS[d.state] ?? d.state}</span>}
        <button type="button" className={s.close} onClick={onClose} aria-label="Close">
          ×
        </button>
      </div>
      {error ? (
        <ProblemNotice error={error} />
      ) : !d ? (
        <Spinner size={14} label={`Loading ${peek.key}`} />
      ) : (
        <>
          <p className={s.question}><KeyText text={d.question} /></p>
          {d.effective_answer ? (
            <AnswerQuote a={d.effective_answer} options={d.options} compact testid="peek-answer" />
          ) : (
            <p className={s.muted}>No answer yet: it waits for {d.addressee.replace(/^role:/, 'role ')}.</p>
          )}
          {d.superseded_by && <p className={s.muted}>Superseded by {d.superseded_by}.</p>}
        </>
      )}
    </div>,
    peek.over ?? document.body,
  )
}

/**
 * The panel's place, set through the CSS object model: the page's content
 * security policy forbids style attributes, not styles a script sets.
 */
function PeekPosition({ left, width, top, bottom }: { left: number; width: number; top?: number; bottom?: number }) {
  const ref = useRef<HTMLSpanElement>(null)
  useEffect(() => {
    const el = ref.current?.parentElement
    if (!el) return
    el.style.left = `${left}px`
    el.style.width = `${width}px`
    el.style.top = top === undefined ? '' : `${top}px`
    el.style.bottom = bottom === undefined ? '' : `${bottom}px`
  }, [left, width, top, bottom])
  return <span ref={ref} hidden />
}
