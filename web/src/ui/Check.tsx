import type { InputHTMLAttributes, ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './Check.module.css'

export interface CheckboxProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'children'> {
  /** The words the box is named by, beside it. */
  label: ReactNode
  /** A muted word after the label, such as "(agent)". */
  hint?: ReactNode
}

/**
 * A check box drawn in the palette (the blend's .check; look step plan,
 * section 11): the native input, drawn by theme.css's rule for every check
 * box (appearance: none, its edge in --border-strong and, checked, the
 * accent's fill), so it keeps its keyboard, its label and its form's
 * behaviour, and under forced colours the system's box returns. Its row is
 * 14 at 650, a 32-pixel target with a mouse and 44 on a phone or a touch
 * screen (R121c).
 */
export function Checkbox({ label, hint, className, ...rest }: CheckboxProps) {
  return (
    <label className={cx(s.check, className)}>
      <input type="checkbox" {...rest} />
      <span className={s.label}>
        {label}
        {hint && <span className={s.hint}> {hint}</span>}
      </span>
    </label>
  )
}

export interface SwitchProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type' | 'role' | 'children'> {
  /**
   * The words beside the track, which name the switch. Leave it out when
   * the setting is named and described elsewhere (aria-labelledby and
   * aria-describedby), as the account page's Keyboard section does.
   */
  label?: ReactNode
  /**
   * Draws the state in words beside the track, "On" or "Off" (the blend's
   * .sw-state), for the eye only: the role says it to a screen reader.
   */
  stateWord?: boolean
  /**
   * A change is sending: the switch ignores another and says so with
   * aria-disabled, staying focusable, so the keyboard's focus stays on it
   * (look step plan, section 2.4).
   */
  busy?: boolean
}

/**
 * A switch (the blend's .switch): the native check box drawn as a track
 * and its knob, with the role switch. Its state is its checked state; the
 * words beside it say what on means, and stateWord adds "On" or "Off".
 * Under forced colours the system's box returns.
 */
export function Switch({ label, stateWord, busy, className, onClick, onChange, ...rest }: SwitchProps) {
  return (
    <label className={cx(s.switch, className)}>
      <input
        type="checkbox"
        role="switch"
        className={s.track}
        aria-disabled={busy || undefined}
        {...rest}
        onClick={(e) => {
          // Busy: the click does not toggle the box.
          if (busy) e.preventDefault()
          else onClick?.(e)
        }}
        onChange={(e) => {
          // React still reports a change for a prevented click on a check
          // box: while busy, none is passed on, so no change is sent.
          if (!busy) onChange?.(e)
        }}
      />
      {stateWord && (
        <span className={s.state} aria-hidden="true">
          {rest.checked ? 'On' : 'Off'}
        </span>
      )}
      {label !== undefined && <span className={s.label}>{label}</span>}
    </label>
  )
}
