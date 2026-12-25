// Ruling R95(a), revised: adding a powerful permission (decide, propose or
// provision) confirms once, at Save, in the dialog that changes it: each
// added power in plain words, then "Give these permissions" or Cancel. It
// is a state of that dialog, not a second dialog over it, so focus stays
// in one trap; it moves here when the confirmation opens.
import { useEffect, useId, useRef, type ReactNode } from 'react'
import { POWER_WORDS, powerName } from '../lib/approvals'
import { Button, type ButtonProps } from '../ui/Button'
import s from './PermissionConfirm.module.css'

export function PermissionConfirm({ who, powers, note }: { who: string; powers: string[]; note?: ReactNode }) {
  const ref = useRef<HTMLDivElement>(null)
  const id = useId()
  useEffect(() => ref.current?.focus(), [])
  return (
    <div ref={ref} tabIndex={-1} className={s.confirm} role="group" aria-labelledby={id} data-testid="permission-confirm">
      <p id={id} className={s.title}>
        Give {who} {powers.length === 1 ? 'this permission' : 'these permissions'}?
      </p>
      <ul className={s.list}>
        {powers.map((p) => (
          <li key={p} data-power={p}>
            <strong>{powerName(p)}</strong>: {POWER_WORDS[p]?.(who) ?? p}
          </li>
        ))}
      </ul>
      {note && <p className={s.note}>{note}</p>}
    </div>
  )
}

/** A tap this soon (ms) after the button came is the second of a double tap. */
const DOUBLE_TAP_MS = 500

/**
 * The button that gives them, drawn where the one that asked for them was: the
 * second press of a double click lands on it, before the person has read what
 * it gives, and does nothing. The browser counts a mouse's clicks itself
 * (detail). It counts each tap of a finger as a first one, so a tap is told by
 * its time alone.
 */
export function GiveButton({ onClick, ...rest }: ButtonProps) {
  const came = useRef(0)
  const soon = useRef(false)
  useEffect(() => void (came.current = performance.now()), [])
  return (
    <Button
      variant="primary"
      data-testid="permission-confirm-give"
      {...rest}
      onPointerDown={(e) => (soon.current = e.pointerType !== 'mouse' && e.timeStamp - came.current < DOUBLE_TAP_MS)}
      onClick={(e) => {
        if (e.detail > 1 || (e.detail > 0 && soon.current)) e.preventDefault()
        else onClick?.(e)
      }}
    />
  )
}
