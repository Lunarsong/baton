import { useEffect, useRef, type ButtonHTMLAttributes, type MouseEvent, type ReactNode } from 'react'
import { Link, type LinkProps } from 'react-router'
import { Check } from '../icons'
import { cx } from '../lib/cx'
import { useSingleKeys } from '../lib/shortcuts'
import s from './Button.module.css'
import { Spinner } from './Spinner'

/**
 * primary, the one solid fill in a view; secondary, the quiet default;
 * danger, red words; ghost, no frame; link, an action drawn as a quiet
 * link with no frame and no underline (outside running text), a 44-pixel
 * target on a phone that does not make its line taller.
 *
 * Which quiet look an action takes (round 3, R3-39; no accent without a
 * meaning, R110 as R122 keeps it):
 * - variant="link" is for going somewhere: a ButtonLink ("Type a code from
 *   a device", "+ Decision", a decision's Answer);
 * - variant="ghost" is for an action in place (an answer mode, "Add a
 *   comment", "Change key", "Remove");
 * - an optional part of a form opens with the kit's Disclosure ("Confidence
 *   and evidence (optional)", "Replaces an earlier decision (optional)").
 *
 * A destructive action has one look per place (round 2, R2-12):
 * - in a repeated row or card (a table's Remove or Disable, a token's or
 *   grant's or connection's Revoke): variant="ghost" with
 *   data-tone="danger", muted until pointed at or focused, so no column of
 *   red runs down a list. Where a page's mock-up draws a row's action red,
 *   it takes variant="danger" there: Lint's Remove (lint.html) and Team's
 *   Revoke session (team.html);
 * - a single item's own page action (a decision's Withdraw) and a dialog's
 *   own confirm button (Revoke, Withdraw, Move anyway): variant="danger",
 *   red words on the quiet button.
 */
export type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost' | 'link'

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant
  /**
   * md is 36 pixels tall (--control-h), sm 32 (--control-h-sm); both are
   * 44 on a phone or a touch screen (R121c).
   */
  size?: 'sm' | 'md'
  /**
   * Shows a spinner while a request runs. The button stays focusable
   * (aria-disabled, and clicks are ignored), so a keyboard user's focus is
   * not dropped to the page when it goes busy and comes back (round 1,
   * R1-34; WCAG 2.4.3).
   */
  busy?: boolean
  /**
   * It cannot be pressed yet, for a reason said beside it (aria-describedby
   * names it): it keeps its size and the focus, as when busy, with no
   * spinner, and looks as a disabled one.
   */
  blocked?: boolean
  icon?: ReactNode
  /**
   * A ghost or link button in a column of text: its words start on the
   * text's edge, its padding taken back by a negative margin, the target
   * unchanged (round 2, R2-68).
   */
  flush?: boolean
  /**
   * The button's own key, drawn as a small cap after its words, as the
   * blend's ticket header draws Edit's E and Move's M. It is for the eye
   * only (aria-keyshortcuts says it to a screen reader), and is hidden on a
   * touch screen, which has no keys, and while the account's single-key
   * shortcuts are off.
   */
  keyHint?: string
}

/**
 * A button. One that toggles (aria-pressed) shows its pressed state the
 * kit's way (audit F40): the accent's tint and edge and a check mark, so the
 * chosen mode reads as clearly as a chosen option. A toggle marked
 * data-tone="danger" (Deny) fills in the danger tone when pressed, while
 * staying a secondary button.
 */
export function Button({ variant = 'secondary', size = 'md', busy, blocked, icon, flush, keyHint, children, className, type = 'button', disabled, onClick, ...rest }: ButtonProps) {
  const pressed = rest['aria-pressed'] === true || rest['aria-pressed'] === 'true'
  // While the account's single-key shortcuts are off, a single key is not
  // said to a screen reader either; a chord with Cmd or Ctrl still is.
  const singleKeys = useSingleKeys()
  const shortcut = rest['aria-keyshortcuts']
  const keyshortcuts = !singleKeys && shortcut && !/\b(Meta|Control)\+/.test(shortcut) ? undefined : shortcut
  // A press that began while it was blocked, or that it was blocked during, was
  // aimed at what it said then: let go later, it does nothing. A key's (Space
  // acts when let go) is told from a pointer's by its click, which has no detail.
  const press = useRef<{ key: boolean; early: boolean }>(undefined)
  const begin = (key: boolean) => (press.current = { key, early: !!blocked })
  useEffect(() => {
    if (blocked && press.current) press.current.early = true
  }, [blocked])
  return (
    <button
      type={type}
      className={cx(s.button, s[variant], size === 'sm' && s.sm, flush && s.flush, className)}
      disabled={disabled}
      aria-disabled={busy || blocked || undefined}
      aria-busy={busy || undefined}
      data-blocked={blocked || undefined}
      data-variant={variant}
      {...rest}
      aria-keyshortcuts={keyshortcuts}
      onPointerDownCapture={() => begin(false)}
      onKeyDownCapture={(e) => !e.repeat && begin(true)}
      onClick={(e: MouseEvent<HTMLButtonElement>) => {
        // Busy or blocked: a click, or Enter on a submit button, does nothing.
        const was = press.current
        press.current = undefined
        if (busy || blocked || (was?.early && was.key === !e.detail)) e.preventDefault()
        else onClick?.(e)
      }}
    >
      {busy ? <Spinner size={12} label="" /> : (icon ?? (pressed ? <Check size={14} /> : null))}
      {children}
      {keyHint && <KeyHint k={keyHint} />}
    </button>
  )
}

export interface ButtonLinkProps extends Omit<LinkProps, 'className'> {
  variant?: ButtonVariant
  size?: 'sm' | 'md'
  icon?: ReactNode
  className?: string
  /** The link's own key, as ButtonProps.keyHint draws it (the board's New ticket and its C). */
  keyHint?: string
}

/** A button's own key, for the eye (ButtonProps.keyHint). */
function KeyHint({ k }: { k: string }) {
  return (
    <span className={s.keyHint} aria-hidden="true">
      {k}
    </span>
  )
}

/** A link that goes somewhere, drawn as a button: one look for an action that navigates (critique C-38). */
export function ButtonLink({ variant = 'secondary', size = 'md', icon, keyHint, children, className, ...rest }: ButtonLinkProps) {
  // A single key is not said to a screen reader while the account's
  // single-key shortcuts are off, as on a button.
  const singleKeys = useSingleKeys()
  const shortcut = rest['aria-keyshortcuts']
  const keyshortcuts = !singleKeys && shortcut && !/\b(Meta|Control)\+/.test(shortcut) ? undefined : shortcut
  return (
    <Link className={cx(s.button, s[variant], size === 'sm' && s.sm, s.anchor, className)} data-variant={variant} {...rest} aria-keyshortcuts={keyshortcuts}>
      {icon}
      {children}
      {keyHint && <KeyHint k={keyHint} />}
    </Link>
  )
}
