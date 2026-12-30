import { useEffect, useId, useRef, useState, type MouseEvent, type ReactNode } from 'react'
import { flushSync } from 'react-dom'
import { Close } from '../icons'
import { cx } from '../lib/cx'
import { discardDrafts, DraftScope, hasDraft, useDraft, useShellAsks } from '../lib/drafts'
import { guard } from '../lib/guard'
import { Button } from './Button'
import s from './Dialog.module.css'

export interface DialogProps {
  title: ReactNode
  /**
   * A line above the title, outside the heading, so the dialog is named by
   * its title alone: the board's peek puts the ticket's key there, a link
   * to its full page (board-peek.html's .sheet-head).
   */
  kicker?: ReactNode
  onClose: () => void
  children: ReactNode
  /**
   * The footer's buttons. The one that closes without acting is "Cancel"
   * (marked data-dialog-cancel when the dialog can be dirty); a "Keep …"
   * label is for a confirmation that undoes nothing, such as "Discard your
   * text?" (round 1, R1-58).
   */
  footer?: ReactNode
  wide?: boolean
  /**
   * On a phone, fill the screen rather than rise from the bottom as a
   * sheet: for a form of several fields (the composer, the filters, a
   * token or grant form). A wide dialog fills it too.
   */
  fill?: boolean
  /**
   * A side panel (the owner's report F2): docked at the window's right edge,
   * the full height, the page beside it still in view; on a phone it fills
   * the screen as a full-height sheet. It opens on its title, as a page is
   * read from its top, so no button lights before the person moves; a
   * click on the page beside it closes it, as Esc and × do; and focus goes
   * back to its opener without scrolling the page under it.
   */
  side?: boolean
  /** The element to focus when the dialog opens (default: the first field or button). */
  initialFocus?: string
  /**
   * The dialog holds text the person typed, not sent and not being sent.
   * Esc, × and a footer button marked data-dialog-cancel then ask "Discard
   * your text?" before closing (finding r-19), so nothing typed is lost by
   * a stray key; and it holds a draft (lib/drafts), so a link, Back or a
   * reload asks first too.
   */
  dirty?: boolean
  /**
   * Where focus goes back to when the dialog closes, if focus was on the
   * page itself when it opened (round 1, R1-34): the control that opened it.
   * A dialog opened by its key from the page with none given returns to the
   * page's main region, so the next Tab continues in the page rather than
   * at "Skip to content" (round 3, R3-12; WCAG 2.4.3).
   */
  returnFocus?: () => HTMLElement | null | undefined
  /** data-testid on the dialog itself. */
  testid?: string
  /** A class on the dialog itself, for a sheet of its own width (the review step's). */
  className?: string
}

const pressedOpener = guard('ui_dialog_pressed_opener', 'a dialog a click opened, where the click focused nothing (WebKit), returns focus to the page, not to the control clicked')

// WebKit focuses no button a pointer presses, so focus is still on the page
// when the dialog the press opens mounts. The control pressed last is its
// opener then, until a key is pressed (R367, BAT-126).
const CONTROL = 'button, a[href], input, select, textarea, summary, [role="button"], [role="menuitem"], [role="tab"], [role="option"], [tabindex]:not([tabindex="-1"])'
let pressed: HTMLElement | null = null
if (typeof document !== 'undefined') {
  document.addEventListener('pointerdown', (e) => (pressed = e.target instanceof Element ? e.target.closest<HTMLElement>(CONTROL) : null), true)
  document.addEventListener('keydown', () => (pressed = null), true)
}

/**
 * A modal on the native <dialog> element: open while mounted, so callers
 * render it only when it should show. Esc (the native cancel) and the close
 * button call onClose, after asking when the dialog is dirty. On a phone it
 * rises from the bottom as a sheet, the page still in view above it, or
 * fills the screen (fill, wide).
 *
 * A body taller than the dialog is a focusable region named by the title,
 * so arrows scroll it on every engine once Tab reaches it (round 1, R1-40);
 * a dialog with no field opens on its title, which draws no ring, not on ×
 * or on the body, whose ring would light the whole dialog before the person
 * moved (round 3, R3-67).
 */
export function Dialog({ title, kicker, onClose, children, footer, wide, fill, side, initialFocus, dirty, returnFocus, testid, className }: DialogProps) {
  const ref = useRef<HTMLDialogElement>(null)
  const bodyRef = useRef<HTMLDivElement>(null)
  const titleId = useId()
  const promptId = useId()
  const closeRef = useRef(onClose)
  closeRef.current = onClose
  const dirtyRef = useRef(dirty)
  dirtyRef.current = dirty
  const returnRef = useRef(returnFocus)
  returnRef.current = returnFocus
  const [confirming, setConfirming] = useState(false)
  const [scrolls, setScrolls] = useState(false)
  // Where focus was when "Discard your text?" asked: Keep editing, or Esc,
  // puts it back there (round 3, R3-14).
  const askedFrom = useRef<HTMLElement | null>(null)
  const ask = useRef(() => {
    const a = document.activeElement
    // × itself is not where the person was working: back to the first field.
    askedFrom.current = a instanceof HTMLElement && ref.current?.contains(a) && !a.closest('.' + s.header) ? a : null
    setConfirming(true)
  }).current

  // Closing asks first while the dialog holds typed text.
  // An editor in it that holds a draft of its own (useDraft) counts too.
  const scope = useRef({}).current
  const holds = useRef(() => !!dirtyRef.current || hasDraft(scope)).current
  const requestClose = useRef(() => {
    if (holds()) ask()
    else closeRef.current()
  }).current

  // Its text is a draft, so a link, Back or a reload asks as well (BAT-314):
  // one ask at a time, the shell's in place of its own; and once its own
  // Discard was pressed, closing it asks no more, also where that goes Back.
  useDraft(!!dirty, scope)
  useShellAsks(() => flushSync(() => setConfirming(false)))
  const discard = () => {
    discardDrafts(scope)
    closeRef.current()
  }

  const sideRef = useRef(side)
  sideRef.current = side
  useEffect(() => {
    const d = ref.current
    if (!d) return
    const active = document.activeElement as HTMLElement | null
    // Focus on the page itself (its body or its main region) is no control
    // to go back to: the control a pointer pressed to open it is, else
    // returnFocus names it.
    const opener = active && active !== document.body && active.id !== 'main' ? active : pressed?.isConnected && !pressedOpener.off() ? pressed : null
    if (!d.open) d.showModal()
    const body = bodyRef.current
    // A side panel opens on its title unless told otherwise (report F2).
    const first =
      (initialFocus ? d.querySelector<HTMLElement>(initialFocus) : null) ??
      (sideRef.current ? null : d.querySelector<HTMLElement>('[data-autofocus], input:not([type=hidden]), textarea, select, [role=listbox] button, .' + s.body + ' button'))
    // A tall body with nothing to Tab to inside it (the shortcuts list) is
    // itself a stop, so the keyboard can scroll it; one with fields scrolls
    // as Tab reaches them.
    const overflows = !!body && body.scrollHeight > body.clientHeight + 1 && !body.querySelector('a[href], button, input, select, textarea, [tabindex]')
    setScrolls(overflows)
    if (overflows && body) body.tabIndex = 0
    if (first) first.focus()
    else d.querySelector<HTMLElement>('.' + s.title)?.focus()
    return () => {
      if (d.open) d.close()
      // Focus goes back where it was, as a native dialog does when it closes;
      // or, when it was on the page itself or that control is gone, to the
      // dialog's opener, else the page's main region (round 3, R3-12).
      const main = document.getElementById('main')
      const back = opener && document.contains(opener) ? opener : (returnRef.current?.() ?? main)
      // A side panel's page stayed where it was under it: focus goes back
      // without moving it, as a native dialog's own return does (report F2).
      back?.focus(sideRef.current ? { preventScroll: true } : undefined)
      // A control that is not drawn (the help button on a touch screen) takes no focus.
      if (document.activeElement === document.body || !document.activeElement) main?.focus()
    }
  }, [initialFocus])

  const wasConfirming = useRef(false)
  useEffect(() => {
    if (confirming) ref.current?.querySelector<HTMLElement>('[data-testid="dialog-keep-editing"]')?.focus()
    else if (wasConfirming.current) {
      // The ask went away and the dialog stayed: back to the field.
      const back = askedFrom.current && ref.current?.contains(askedFrom.current) ? askedFrom.current : ref.current?.querySelector<HTMLElement>('input:not([type=hidden]), textarea, select')
      back?.focus()
    }
    wasConfirming.current = confirming
  }, [confirming])

  // A footer button marked data-dialog-cancel closes through the same ask.
  const onFooterClick = (e: MouseEvent<HTMLElement>) => {
    const cancel = (e.target as Element).closest('[data-dialog-cancel]')
    if (!cancel || !holds()) return
    e.stopPropagation()
    e.preventDefault()
    ask()
  }

  // A side panel closes on a click on the page beside it: the dialog
  // element itself is hit only there (its backdrop). A press that began
  // inside, as a selection dragged out of it, does not close it.
  const downOnBackdrop = useRef(false)

  // Chrome closes a dialog itself at a second Esc with nothing pressed between
  // the two, which cannot be prevented. One that is still mounted has not been
  // closed by its page, and may have something to say: it opens again, the
  // focus where it was, or, "Discard your text?" gone, in the text.
  const escFrom = useRef<Element | null>(null)

  return (
    <dialog
      ref={ref}
      className={cx(s.dialog, wide && s.wide, (fill || wide) && s.fill, side && s.side, className)}
      aria-labelledby={titleId}
      data-testid={testid}
      // Enter held down is one press: what comes under the focus while it is held takes none of its repeats.
      onKeyDownCapture={(e) => e.repeat && e.key === 'Enter' && !(e.target instanceof HTMLTextAreaElement) && e.preventDefault()}
      onCancel={(e) => {
        e.preventDefault()
        escFrom.current = document.activeElement
        if (confirming) setConfirming(false)
        else requestClose()
      }}
      onClose={() => {
        if (!ref.current || ref.current.open) return
        ref.current.showModal()
        const back = escFrom.current?.isConnected ? escFrom.current : askedFrom.current
        if (back instanceof HTMLElement) back.focus()
      }}
      onPointerDown={side ? (e) => (downOnBackdrop.current = e.target === ref.current) : undefined}
      onClick={
        side
          ? (e) => {
              if (e.target === ref.current && downOnBackdrop.current && !confirming) requestClose()
              downOnBackdrop.current = false
            }
          : undefined
      }
    >
      <div className={s.inner}>
        {/* While the ask is up, only its two answers take Tab (R1-42, R3-14). */}
        <header className={s.header} inert={confirming}>
          {kicker ? (
            <div className={s.titles}>
              <div className={s.kicker}>{kicker}</div>
              <h2 id={titleId} className={s.title} tabIndex={-1}>
                {title}
              </h2>
            </div>
          ) : (
            <h2 id={titleId} className={s.title} tabIndex={-1}>
              {title}
            </h2>
          )}
          <button type="button" className={s.close} aria-label="Close" onClick={requestClose}>
            <Close size={14} />
          </button>
        </header>
        {/* While "Discard your text?" asks, the rest of the dialog is inert,
            so Tab moves only between its two answers (round 1, R1-42). */}
        <div
          ref={bodyRef}
          className={s.body}
          inert={confirming}
          tabIndex={scrolls ? 0 : undefined}
          role={scrolls ? 'region' : undefined}
          aria-labelledby={scrolls ? titleId : undefined}
        >
          <DraftScope.Provider value={scope}>{children}</DraftScope.Provider>
        </div>
        {confirming && (
          <div className={s.discard} role="alertdialog" aria-modal="true" aria-labelledby={promptId} data-testid="dialog-discard">
            <span id={promptId}>Discard your text?</span>
            <Button onClick={() => setConfirming(false)} data-testid="dialog-keep-editing">
              Keep editing
            </Button>
            <Button variant="danger" onClick={discard} data-testid="dialog-discard-confirm">
              Discard
            </Button>
          </div>
        )}
        {footer && (
          <footer className={s.footer} onClickCapture={onFooterClick} inert={confirming}>
            {footer}
          </footer>
        )}
      </div>
    </dialog>
  )
}

/**
 * Words beside a dialog's buttons: why its action cannot be pressed yet, or
 * what changed before it could be. It is drawn from the first, empty, so
 * that a screen reader says them once, when they come; the action
 * names it (aria-describedby). quiet: an alert says it already, so it is
 * only shown.
 */
export function FootNote({ id, text = '', quiet }: { id: string; text?: string; quiet?: boolean }) {
  const [said, setSaid] = useState('')
  useEffect(() => setSaid(quiet ? '' : text), [text, quiet])
  return (
    <p id={id} className={s.footNote} data-empty={text ? undefined : ''} data-testid="foot-note">
      <span role="status">{said}</span>
      {quiet && text}
    </p>
  )
}
