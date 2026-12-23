// Send with its undo window (design 9; appendix C5; ruling R47): Send holds
// the request for 10 seconds, saying "Sending in 8 s" over what it sends,
// with a rule over the bar that runs down as the window does (the blend's
// .sendbar), and u or Undo stops it. Send now, beside Undo, or Cmd or
// Ctrl+Enter pressed again, sends at once and skips the rest of the window
// (ruling R91). The bar sticks to the foot of the screen, so Send is always
// one tap away: docked as its card's foot (decision.html), or across a
// phone's screen after Decide's open card (decision-phone.html).
import { useCallback, useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { ApiError, toProblem } from '../../api/client'
import { Undo } from '../../icons'
import { PendingSend, sendingText, undoWindowMs } from '../../lib/decisions'
import { guard } from '../../lib/guard'
import { holding, keeps, thisSession } from '../../lib/heldSend'
import { saveModifier } from '../../lib/keys'
import { failureText } from '../../lib/problem'
import { useShortcuts } from '../../lib/shortcuts'
import { mayHaveStored } from '../../lib/useSubmit'
import { Button } from '../../ui/Button'
import { useToast } from '../../ui/Toast'
import s from './Decide.module.css'

const holdPageHide = guard('ui_hold_pagehide', 'a Send held when its tab closes is lost')
const holdLeave = guard('ui_hold_leave', 'a Send held when its page is left goes later, and nothing says so')

/** What a held Send sends, so that leaving its page sends it at once and says so (BAT-217). */
export interface Held {
  /** In words, for the toast once its page is left: "PA-D4, B: Guest checkout". */
  what: string
  /** The keys of what it is about, all that is said of it once the session is over: on the sign-in page, and in a toast there. */
  keys: readonly string[]
  /** The request's body: a page that goes can send only a small one. Without it none is sent then, and closing the tab asks first. */
  body?: unknown
  /**
   * The page holds a line with its Undo, so only leaving the page is a
   * leave, not its card going. Called when a Send whose card has gone is
   * refused, a toast saying why, so that its row comes back.
   */
  line?: () => void
}

interface Going {
  p: PendingSend
  held?: Held
  at: string
  /** Its page was left, or the person signs out. */
  left: boolean
  /** Its card has gone, the page and its line staying: nothing but a toast can say what became of it. */
  gone: boolean
  hide: () => void
  forget: () => void
  done?: Promise<unknown>
}

/** What a Send's own words say once its page is left: a string as news, not as a failure. */
export type Said = string | { not: string }

/**
 * One Send at a time, held for the undo window. A Send that says what it
 * holds goes at once when its page is left: in the app, where a toast then
 * says what became of it, or, with its body, as the page goes for good.
 * Closing the tab while one waits asks first when it cannot outlive its
 * page: an approval, or a body too large. One that says nothing runs from
 * the timer even if its page has gone. Sign-out sends either at once,
 * before the session ends; neither goes after it.
 */
export function useUndoSend() {
  const [pending, setPending] = useState<PendingSend | null>(null)
  const [now, setNow] = useState(() => Date.now())
  const ref = useRef<PendingSend | null>(null)
  // The Send waiting, or sent and not yet answered.
  const going = useRef<Going | null>(null)
  const toast = useToast()

  useEffect(() => {
    if (!pending) return
    const held = going.current?.held
    const t = setInterval(() => setNow(Date.now()), 200)
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault()
    }
    const asks = held?.body === undefined || !keeps(held.body)
    if (asks) window.addEventListener('beforeunload', warn)
    return () => {
      clearInterval(t)
      window.removeEventListener('beforeunload', warn)
    }
  }, [pending])

  const start = useCallback(
    (send: () => unknown, held?: Held) => {
      if (ref.current?.waiting) return
      const still = thisSession()
      // Once the session is over, by key alone: whoever signs in next may read it.
      const byKey = held?.keys.join(', ')
      const what = () => (still() ? held?.what : byKey)
      const p = new PendingSend(() => {
        ref.current = null
        setPending(null)
        window.removeEventListener('pagehide', g.hide)
        g.done = still() ? Promise.resolve(send()) : Promise.reject(new ApiError(toProblem(undefined, new Response(null, { status: 401 }))))
        const over = () => {
          g.forget()
          if (going.current === g) going.current = null
        }
        g.done.then(
          (said) => {
            over()
            if (!held || !(g.left || (g.gone && window.location.pathname !== g.at))) return
            const own = said as Said | undefined
            if (typeof own === 'string') toast(own, 'info')
            else if (own && typeof own === 'object' && 'not' in own) toast(own.not, 'error')
            else toast(`Sent: ${what()}.`, 'success')
          },
          (e: unknown) => {
            over()
            if (!held || !(g.left || g.gone)) return
            if (!g.left) held.line?.()
            toast(`${mayHaveStored(e) ? `${what()}:` : `Not sent: ${what()}.`} ${failureText(e)}`, 'error')
          },
        )
      }, undoWindowMs())
      const g: Going = {
        p,
        held,
        at: window.location.pathname,
        left: false,
        gone: false,
        // From the Send itself, not its card: the card may go before the page does.
        hide: () => {
          if (held?.body !== undefined && !holdPageHide.off()) p.sendNow()
        },
        forget: holding(() => {
          g.left = true
          p.sendNow()
          return g.done
        }, held?.keys),
      }
      window.addEventListener('pagehide', g.hide)
      going.current = g
      ref.current = p
      setNow(Date.now())
      setPending(p)
      p.start()
    },
    [toast],
  )

  const undo = useCallback((): boolean => {
    const p = ref.current
    if (!p?.undo()) return false
    if (going.current) {
      window.removeEventListener('pagehide', going.current.hide)
      going.current.forget()
    }
    ref.current = null
    going.current = null
    setPending(null)
    return true
  }, [])

  // Sends what waits at once (ruling R91): the send itself clears the state.
  const sendNow = useCallback((): boolean => !!ref.current?.sendNow(), [])

  /** What was sent, or waits, is left: it goes at once, and its outcome is a toast. */
  const leave = useCallback(() => {
    const g = going.current
    if (!g?.held || holdLeave.off()) return
    if (g.held.line && window.location.pathname === g.at) {
      g.gone = true
      return
    }
    g.left = true
    g.p.sendNow()
  }, [])
  useEffect(() => leave, [leave])

  return { waiting: !!pending, msLeft: pending ? pending.left(Math.max(now, Date.now())) : 0, start, undo, sendNow, leave }
}

export interface SendBarProps {
  /** What Send sends, in words. */
  summary: ReactNode
  /** Why Send is disabled, if it is. */
  problem?: string
  canSend: boolean
  waiting: boolean
  msLeft: number
  busy?: boolean
  label?: string
  /** The send button's tone: primary, or danger for a denial (ruling R92). */
  tone?: 'primary' | 'danger'
  onSend: () => void
  onUndo: () => void
  /** Sends what waits at once, skipping the rest of the window (ruling R91). */
  onSendNow?: () => void
  sticky?: boolean
  /** Batch mode's bar, under the cards rather than inside one. */
  standalone?: boolean
  /**
   * Docked under its card as the card's foot (decision.html's
   * .sendbar.docked): its own edge, the card's lower corners. Without
   * docked, standalone or across, the bar is the last part inside its card.
   */
  docked?: boolean
  /**
   * The bar of a phone's open card on Decide, after the card rather than
   * inside it: across the screen (decision-phone.html's .sendbar).
   */
  across?: boolean
  /**
   * While the window runs, what is being sent, on the bar's second line
   * under "Sending in 8 s" ("Code first, then gift card · with a comment").
   */
  sending?: ReactNode
  testid?: string
  /**
   * A secondary action left of Send (round 1, R1-26): Deny… beside
   * Approve, Don't deny beside Deny. The bar keeps one primary.
   */
  secondary?: ReactNode
  /**
   * On a phone, with a phone summary: the problem in short words, drawn in
   * its place where the sentence is longer than the bar's two lines; the
   * sentence stays for screen readers, and the card keeps it.
   */
  short?: string
  /**
   * What the problem line leads to, when it names something on the page
   * ("Tick 5 warnings first"): the line is then a quiet link-button that
   * goes there (round 3, R3-30).
   */
  onProblem?: () => void
  /**
   * On a phone, the bar as decision-phone.html's request card draws it:
   * one line of words, up to two lines beside the buttons. The problem when
   * there is one (or its short words), else this summary as a phone says
   * it: what is granted first, not what the page's h1 says (round 2,
   * R2-64).
   */
  phoneSummary?: ReactNode
  /**
   * On a phone, the buttons under the bar's two lines, as
   * design-docs-phone.html draws a proposed edit's bar (R350); the bars
   * decision-phone.html draws keep their words beside the buttons.
   */
  under?: boolean
}

// How many Send bars are shown: Cmd or Ctrl+Enter sends from a bar only
// when it is the one on the page, so a key never sends two things.
let shownBars = 0

export function SendBar(p: SendBarProps) {
  const mod = saveModifier()
  // The keys the bar advertises work wherever it is shown (finding r-22):
  // u undoes during the window, Cmd or Ctrl+Enter sends when Send is
  // allowed, and pressed again during the window sends at once (ruling
  // R91). A card that handles the key itself takes it first.
  useShortcuts((a) => {
    if (a !== 'undo' || !p.waiting) return false
    p.onUndo()
    return true
  })
  const send = useRef(p)
  send.current = p
  useEffect(() => {
    shownBars++
    const onKey = (e: KeyboardEvent) => {
      const q = send.current
      if (e.defaultPrevented || e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.altKey) return
      if (shownBars !== 1 || document.querySelector('dialog[open]')) return
      if (q.waiting) {
        if (!q.onSendNow) return
        e.preventDefault()
        q.onSendNow()
        return
      }
      if (!q.canSend || q.busy) return
      e.preventDefault()
      q.onSend()
    }
    window.addEventListener('keydown', onKey)
    return () => {
      shownBars--
      window.removeEventListener('keydown', onKey)
    }
  }, [])
  // Send gives way to Undo and Send now, and back: focus that was in the
  // bar follows, to Undo when the window starts (never Send now, so a
  // second Enter cannot skip the window), then back to Send (review q-10;
  // critique C-23), instead of falling to the page.
  const root = useRef<HTMLDivElement>(null)
  const focusIn = useRef(false)
  useEffect(() => {
    if (!focusIn.current) return
    const at = document.activeElement
    if (at && at !== document.body && root.current?.contains(at)) return
    if (at && at !== document.body) {
      focusIn.current = false
      return
    }
    root.current?.querySelector<HTMLButtonElement>(p.waiting ? '[data-testid="undo"]' : '[data-testid="send"]:not(:disabled)')?.focus()
  }, [p.waiting, p.busy])
  // A sticky bar tells the page its height, so the toasts rise above it
  // on a phone (round 1, R1-54).
  const sticky = p.sticky !== false
  useEffect(() => {
    const el = root.current
    if (!sticky || !el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => document.documentElement.style.setProperty('--sendbar-h', `${Math.round(el.getBoundingClientRect().height)}px`))
    ro.observe(el)
    return () => {
      ro.disconnect()
      document.documentElement.style.removeProperty('--sendbar-h')
    }
  }, [sticky])
  // The countdown is said once when it starts and once when it ends, never
  // second by second over the person deciding whether to undo (round 1,
  // R1-75; critique C-24).
  const [said, setSaid] = useState('')
  const wasWaiting = useRef(false)
  useEffect(() => {
    if (p.waiting && !wasWaiting.current) setSaid(`Sending in ${Math.max(1, Math.round(p.msLeft / 1000))} seconds. Press U to undo.`)
    else if (!p.waiting && wasWaiting.current) setSaid(p.busy ? 'Sending.' : 'Not sent.')
    wasWaiting.current = p.waiting
    // Only the window's start and end are said.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.waiting])
  return (
    <div
      ref={root}
      className={[s.sendBar, sticky && s.sticky, p.standalone ? s.standalone : p.across ? s.across : p.docked ? s.docked : s.cardFoot].filter(Boolean).join(' ')}
      data-sticky-bar={sticky ? '' : undefined}
      data-stacked={p.phoneSummary ? '' : undefined}
      data-under={p.under ? '' : undefined}
      data-testid={p.testid ?? 'send-bar'}
      data-state={p.waiting ? 'waiting' : p.busy ? 'sending' : 'idle'}
      onFocus={() => (focusIn.current = true)}
      onBlur={(e) => {
        // A button the bar swaps out takes focus with it, with no blur in
        // some engines and a blur from a node already leaving in others;
        // focus the user moves elsewhere leaves the bar for good.
        if (e.relatedTarget) {
          if (!root.current?.contains(e.relatedTarget as Node)) focusIn.current = false
          return
        }
        const from = e.target as Element
        queueMicrotask(() => {
          if (from.isConnected) focusIn.current = false
        })
      }}
    >
      <span className="sr-only" aria-live="polite" data-testid="send-said">
        {said}
      </span>
      {/* The window's rule: full when Send is pressed, empty when it sends.
          For the eye only; the countdown is said once (R1-75). */}
      {p.waiting && <span className={s.progress} aria-hidden="true" data-testid="send-progress" style={{ '--left': windowLeft(p.msLeft) } as CSSProperties} />}
      <div className={s.sendRow}>
        <div className={s.sendText}>
          {p.waiting ? (
            <span className={s.sendWords}>
              <strong className={s.sendingNow} data-testid="sending" aria-hidden="true">
                {sendingText(p.msLeft)}
              </strong>
              {p.sending && (
                <span className={s.sendingWhat} data-testid="sending-what">
                  {p.sending}
                </span>
              )}
            </span>
          ) : p.busy ? (
            <span>Sending…</span>
          ) : (
            <span className={s.sendWords} aria-live="polite">
              <span className={s.sendSummary} data-testid="send-summary">
                {p.summary}
              </span>
              {p.phoneSummary && (
                <span className={s.sendSummaryPhone} data-testid="send-summary-phone">
                  {p.phoneSummary}
                </span>
              )}
              {p.problem && (
                <span className={s.sendProblem} data-testid="send-problem">
                  {p.onProblem ? (
                    <Button variant="link" size="sm" className={s.problemLink} onClick={p.onProblem} data-testid="send-problem-go">
                      {p.problem}
                    </Button>
                  ) : (
                    p.problem
                  )}
                </span>
              )}
              {p.short && (
                <span className={s.sendShort} aria-hidden="true" data-testid="send-short">
                  {p.short}
                </span>
              )}
            </span>
          )}
        </div>
        {!p.waiting && p.secondary}
        {p.waiting ? (
          <span className={s.sendButtons}>
            <Button onClick={p.onUndo} icon={<Undo size={14} />} aria-keyshortcuts="u" data-testid="undo">
              Undo
            </Button>
            {p.onSendNow && (
              <Button variant={p.tone ?? 'primary'} onClick={p.onSendNow} aria-keyshortcuts={`${mod === '⌘' ? 'Meta' : 'Control'}+Enter`} title={`${mod}+Enter`} data-testid="send-now">
                Send now
              </Button>
            )}
          </span>
        ) : (
          <Button variant={p.tone ?? 'primary'} onClick={p.onSend} disabled={!p.canSend} busy={p.busy} aria-keyshortcuts={`${mod === '⌘' ? 'Meta' : 'Control'}+Enter`} data-testid="send" title={`${mod}+Enter`}>
            {p.label ?? 'Send'}
          </Button>
        )}
      </div>
    </div>
  )
}

/** The share of the undo window still to run, from 1 down to 0, for the bar's rule. */
export function windowLeft(msLeft: number, windowMs = undoWindowMs()): number {
  if (!(windowMs > 0)) return 0
  return Math.round(Math.min(1, Math.max(0, msLeft / windowMs)) * 1000) / 1000
}
