import { useEffect, useRef, type KeyboardEvent, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import { Count } from './Count'
import s from './Tabs.module.css'

export interface Tab {
  id: string
  label: ReactNode
  /** A count after the label; "–" while it is not known yet (audit F01). */
  count?: number | string
  /** The count is of things waiting on the viewer: above zero, it takes the
   * accent's tint (Count's waiting tone; colour kept for meaning). A count
   * inside a page is never filled. */
  attention?: boolean
  /** The count is a warning (a full column) or a danger (one over its limit); its words say so too. */
  tone?: 'warning' | 'danger'
}

/**
 * A row of tabs on the blend's soft track (.tabs), the chosen tab lifted
 * onto the surface, with roving focus (arrow keys move, the selected tab is
 * the one Tab reaches). It scrolls sideways when it does not fit, as the
 * phone board's state strip does: an edge with more beyond it fades
 * (data-more-start, data-more-end), and the chosen tab is brought to the
 * middle, so a neighbour always shows on each side (round 2, R2-15).
 */
/**
 * A strip of tabs. variant segmented draws a second strip under a page's
 * own tabs as one bordered row, its chosen tab underlined (the Dashboard's
 * Decisions view, BAT-244), so two strips never read as one.
 */
export function Tabs({ tabs, value, onChange, label, className, variant }: { tabs: Tab[]; value: string; onChange: (id: string) => void; label: string; className?: string; variant?: 'segmented' }) {
  const ref = useRef<HTMLDivElement>(null)

  // Which edges have more beyond them.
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
  }, [tabs.length])

  // The chosen tab in the middle of a strip that scrolls; the page itself
  // never scrolls for it.
  useEffect(() => {
    const el = ref.current
    if (!el || el.scrollWidth <= el.clientWidth + 1) return
    const tab = el.querySelector<HTMLElement>('[role=tab][aria-selected=true]')
    if (!tab) return
    const box = el.getBoundingClientRect()
    const at = tab.getBoundingClientRect()
    el.scrollLeft += at.left - box.left - (box.width - at.width) / 2
  }, [value])

  function onKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    const i = tabs.findIndex((t) => t.id === value)
    let next = -1
    if (e.key === 'ArrowRight') next = Math.min(i + 1, tabs.length - 1)
    else if (e.key === 'ArrowLeft') next = Math.max(i - 1, 0)
    else if (e.key === 'Home') next = 0
    else if (e.key === 'End') next = tabs.length - 1
    if (next < 0) return
    e.preventDefault()
    onChange(tabs[next].id)
    ref.current?.querySelectorAll<HTMLButtonElement>('[role=tab]')[next]?.focus()
  }

  return (
    <div ref={ref} role="tablist" aria-label={label} className={cx(s.tabs, variant === 'segmented' && s.segmented, className)} onKeyDown={onKeyDown}>
      {tabs.map((t) => (
        <button
          key={t.id}
          type="button"
          role="tab"
          data-value={t.id}
          aria-selected={t.id === value}
          tabIndex={t.id === value ? 0 : -1}
          className={cx(s.tab, t.id === value && s.selected)}
          onClick={() => onChange(t.id)}
        >
          {t.label}
          {t.count !== undefined && <Count n={t.count} tone={t.tone ?? (t.attention && typeof t.count === 'number' && t.count > 0 ? 'waiting' : 'quiet')} />}
        </button>
      ))}
    </div>
  )
}
