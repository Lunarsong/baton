// The Sends that count on after their page was left (BAT-217, the owner's
// choice in BAT-D119), in the toasts' place on every page: "Sending PA-D3,
// B: A new gift card, in 8 s", with Undo, for the ten seconds that were
// already running; then a toast says Sent, or Not sent with why and a way
// back. One that a card or the Dashboard's line shows is not drawn here.
// Unlike a toast, a line stays until its Send goes, on a phone too, each
// with its own Undo; closing it hides it, and the Send still goes.
import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { Link } from 'react-router'
import { Check, Close } from '../icons'
import { cx } from '../lib/cx'
import { draftWaits, hideHold, loneHolds, onUntold, sentAtSignOut, undoHold, watchHolds, type Hold } from '../lib/heldSend'
import { failureText } from '../lib/problem'
import { useShortcuts, useSingleKeys } from '../lib/shortcuts'
import { mayHaveStored } from '../lib/useSubmit'
import { Button } from './Button'
import type { Show, ToastTone } from './Toast'
import s from './Toast.module.css'

/** What a Send sends, in words; by its keys alone once its session is over, as whoever signs in next may read it. */
const whatOf = (h: Hold) => (h.still() ? h.held.what : h.held.keys.join(', '))
const secsOf = (h: Hold) => Math.max(1, Math.ceil(h.pending.left() / 1000))

/** How a Send ended, in the toast's words. */
function endWords(h: Hold): { words: string; tone: ToastTone } {
  const what = whatOf(h)
  if (h.phase === 'undone') return { words: `Not sent: ${what}.${h.still() ? ' It is kept as you left it.' : ''}`, tone: 'info' }
  if (h.phase === 'refused') return { words: `${mayHaveStored(h.error) ? `${what}:` : `Not sent: ${what}.`} ${failureText(h.error)}`, tone: 'error' }
  const own = h.held.says?.(h.reply as never)
  if (own === undefined) return { words: `Sent: ${what}.`, tone: 'success' }
  return typeof own === 'string' ? { words: own, tone: 'info' } : { words: own.not, tone: 'error' }
}

export function HeldLines({ toast }: { toast: Show }) {
  const lines = useSyncExternalStore(watchHolds, loneHolds)
  const keys = useSingleKeys()
  useEffect(
    () =>
      onUntold((h, focus) => {
        const { words, tone } = endWords(h)
        // Plain good news is not taken to the sign-in page; whatever did not go is said there.
        if (tone === 'success' && sentAtSignOut(h)) return
        // One with a way back stays while its words wait there.
        if (h.phase !== 'sent' && h.held.back && draftWaits(h)) toast(<NotSent h={h} back={h.held.back} focus={focus} />, tone, () => draftWaits(h))
        else toast(words, tone)
      }),
    [toast],
  )
  // Said once, as it comes here, never second by second (WCAG 2.2.1: Undo stops it).
  const [said, setSaid] = useState('')
  const told = useRef(new Set<number>())
  useEffect(() => {
    const fresh = lines.filter((h) => h.phase === 'waiting' && !told.current.has(h.n))
    if (!fresh.length) return void (lines.length || setSaid(''))
    for (const h of fresh) told.current.add(h.n)
    setSaid(fresh.map((h) => `Sending ${whatOf(h)}, in ${secsOf(h)} seconds.${keys ? ' Press U to undo.' : ' Undo is at the end of the page.'}`).join(' '))
  }, [lines, keys])
  // The page's own Undo has the key first; then the newest here.
  useShortcuts((a) => a === 'undo' && undoHold([...loneHolds()].reverse().find((h) => h.pending.waiting), { focus: false }))
  return (
    <>
      <span className="sr-only" role="status" data-testid="held-said">
        {said}
      </span>
      {lines.length > 0 && (
        <div className={s.stack}>
          {lines.map((h) => (
            <Line key={h.n} h={h} />
          ))}
        </div>
      )}
    </>
  )
}

function Line({ h }: { h: Hold }) {
  const el = useRef<HTMLDivElement>(null)
  const [, tick] = useState(0)
  const waiting = h.phase === 'waiting'
  useEffect(() => {
    if (!waiting) return
    const t = setInterval(() => tick((n) => n + 1), 200)
    return () => clearInterval(t)
  }, [waiting])
  const what = whatOf(h)
  return (
    <div ref={el} className={cx(s.toast, s.success)} role="group" aria-label={`Sending ${what}`} data-testid="held-line" data-id={h.id}>
      <Check />
      <div className={s.text} aria-hidden="true" data-testid="held-words">
        {waiting ? <>Sending {what}, <span className={s.whole}>in {secsOf(h)} s.</span></> : `Sending ${what} now.`}
      </div>
      {waiting && (
        <Button variant="link" className={s.undo} aria-keyshortcuts="u" onClick={() => undoHold(h, { focus: !!el.current?.contains(document.activeElement) })} data-testid="held-undo">
          Undo<span className="sr-only">: stops it before it is sent</span>
        </Button>
      )}
      <button type="button" className={s.close} aria-label="Hide; it is still sent" title="Hide; it is still sent" onClick={() => hideHold(h)} data-testid="held-hide">
        <Close size={14} />
      </button>
    </div>
  )
}

/** What was not sent, with its way back while its words wait there; by its keys alone once its session is over. */
function NotSent({ h, back, focus }: { h: Hold; back: { to: string; words: string }; focus: boolean }) {
  const waits = useSyncExternalStore(watchHolds, () => draftWaits(h))
  // Read again as the session ends, its words taken up or not.
  useSyncExternalStore(watchHolds, h.still)
  return <>{endWords(h).words}{waits && <> <Back {...back} id={h.id} focus={focus} /></>}</>
}

/** The way back to what was not sent, saying which (heldBack), for a page that opens on it. It takes the focus the pressed Undo had. */
function Back({ id, to, words, focus }: { id: string; to: string; words: string; focus: boolean }) {
  const el = useRef<HTMLAnchorElement>(null)
  useEffect(() => {
    if (focus) el.current?.focus()
  }, [focus])
  return (
    <Link ref={el} to={to} state={{ heldBack: id }} className={s.back} data-testid="held-back">
      {words}
    </Link>
  )
}
