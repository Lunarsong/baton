import { useEffect, useRef, type KeyboardEvent, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import s from './Chips.module.css'

export interface Chip {
  id: string
  label: ReactNode
  /** A count after the label; "–" while it is not known yet (audit F01). */
  count?: number | string
}

/**
 * One choice among a few filters, as chips (ruling R102's Everyone,
 * People, Agents and Pending), as the blend's .chips draws them: a radio
 * group with roving focus, the arrow keys moving the choice, a check mark
 * on the one chosen so colour is never the only sign, and 44-pixel chips
 * on a phone or a touch screen. On a phone the
 * chips keep one row, which scrolls sideways when it does not fit, the
 * edge with more beyond it fading, as the kit's tabs do, so no chip wraps
 * alone onto a row of its own (round 3, R3-58).
 */
export function Chips({ chips, value, onChange, label, className, testid }: { chips: Chip[]; value: string; onChange: (id: string) => void; label: string; className?: string; testid?: string }) {
  const ref = useRef<HTMLDivElement>(null)

  // Which edges have more beyond them (the phone's one row).
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const mark = () => {
      const more = el.scrollWidth > el.clientWidth + 1
      el.toggleAttribute('data-more-start', more && el.scrollLeft > 1)
      el.toggleAttribute('data-more-end', more && el.scrollLeft + el.clientWidth < el.scrollWidth - 1)
    }
    mark()
    el.addEventListener('scroll', mark, { passive: true })
    window.addEventListener('resize', mark)
    return () => {
      el.removeEventListener('scroll', mark)
      window.removeEventListener('resize', mark)
    }
  }, [chips.length])

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const i = chips.findIndex((c) => c.id === value)
    const n = chips.length
    const next = e.key === 'ArrowRight' || e.key === 'ArrowDown' ? (i + 1) % n : e.key === 'ArrowLeft' || e.key === 'ArrowUp' ? (i - 1 + n) % n : e.key === 'Home' ? 0 : e.key === 'End' ? n - 1 : -1
    if (next < 0) return
    e.preventDefault()
    onChange(chips[next].id)
    ref.current?.querySelectorAll<HTMLButtonElement>('[role=radio]')[next]?.focus()
  }

  return (
    <div ref={ref} role="radiogroup" aria-label={label} className={cx(s.chips, className)} onKeyDown={onKeyDown} data-testid={testid}>
      {chips.map((c) => {
        const on = c.id === value
        return (
          <button key={c.id} type="button" role="radio" aria-checked={on} tabIndex={on ? 0 : -1} className={cx(s.chip, on && s.on)} onClick={() => onChange(c.id)} data-chip={c.id}>
            {/* The chosen chip's check is drawn by its style, for the eye; aria-checked says it to a screen reader. */}
            {c.label}
            {c.count !== undefined && (
              <span className={s.count}>
                <span className="sr-only">: </span>
                {c.count}
              </span>
            )}
          </button>
        )
      })}
    </div>
  )
}
