import { useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import { useMenuClosing } from '../lib/useMenuClosing'
import { panelShift } from './Popover'
import s from './Tip.module.css'

export interface TipProps {
  /** What the tip says, drawn only while it shows. */
  tip: ReactNode
  /** The words the tip explains. */
  children: ReactNode
  /**
   * On a phone, the 44-pixel target reaches down from the words, not up and
   * down: for words that wrap onto the line under another tip's words, so
   * the two targets do not overlap.
   */
  below?: boolean
  className?: string
  testid?: string
}

/**
 * Words with a tip under them, as a button: hovering or focus shows it, and
 * a tap or a click keeps it open, for a phone, where nothing hovers, until a
 * press elsewhere, focus leaving or Esc (as a popover closes). The tip stays
 * inside the window, 8 pixels from each edge (panelShift). On a phone the
 * button is a 44-pixel target that takes no more room in its line.
 */
export function Tip({ tip, children, below, className, testid }: TipProps) {
  const [hover, setHover] = useState(false)
  const [held, setHeld] = useState(false)
  const box = useRef<HTMLSpanElement>(null)
  const panel = useRef<HTMLSpanElement>(null)
  const id = useId()
  const shown = hover || held
  useMenuClosing(held, () => setHeld(false), box, () => box.current?.querySelector<HTMLElement>(':scope > button'))

  // Fixed under the words, so a lane's or a table's clipped edge never cuts
  // it, and placed again as the page scrolls or the window resizes.
  useLayoutEffect(() => {
    const el = panel.current
    if (!shown || !el) return
    const place = () => {
      const b = box.current?.getBoundingClientRect()
      if (!b) return
      el.style.top = `${Math.round(b.bottom + 6)}px`
      el.style.left = `${Math.round(b.left)}px`
      const r = el.getBoundingClientRect()
      if (!r.width) return
      el.style.left = `${Math.round(b.left + panelShift(r, document.documentElement.clientWidth))}px`
    }
    place()
    window.addEventListener('scroll', place, true)
    window.addEventListener('resize', place)
    return () => {
      window.removeEventListener('scroll', place, true)
      window.removeEventListener('resize', place)
    }
  }, [shown])

  const panelEl = shown && (
    <span ref={panel} id={id} role="tooltip" className={s.tip} data-testid={testid ? `${testid}-tip` : undefined}>
      {tip}
    </span>
  )
  // A second tap (or click) on open words closes the tip, though the pointer and focus stay on them.
  const toggle = () => {
    if (held) setHover(false)
    setHeld(!held)
  }
  return (
    <span ref={box} className={cx(s.box, below && s.below)} data-open={shown ? '' : undefined} onMouseEnter={() => setHover(true)} onMouseLeave={() => setHover(false)}>
      <button type="button" className={s.button} aria-expanded={held} aria-describedby={shown ? id : undefined} onClick={toggle} onFocus={() => setHover(true)} onBlur={() => setHover(false)} onKeyDown={(e) => e.key === 'Escape' && setHover(false)} data-testid={testid}>
        <span className={cx(s.words, className)}>{children}</span>
      </button>
      {panelEl}
    </span>
  )
}
