// Where the grouped picker opens (BAT-226): a popover under its field on a
// wide screen, a full-screen sheet with the field's name and Done on a
// phone. Both stay inside the page's own subtree, so a picker in a modal
// dialog is not left inert behind it. The popover is fixed to the window,
// so a dialog's scrolling body never clips it, and it opens above its
// field when the window's foot leaves more room there. It moves when the
// window scrolls or resizes, and when the field grows as chips wrap.
import { useEffect, useLayoutEffect, useState, type CSSProperties, type ReactNode, type RefObject } from 'react'
import { cx } from '../../lib/cx'
import s from './Picker.module.css'

const NARROW = '(max-width: 699px)'

const narrowNow = () => typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia(NARROW).matches

/** True on a phone's width, the kit's breakpoint, and again whenever the window crosses it. */
export function useNarrow(): boolean {
  const [narrow, setNarrow] = useState(narrowNow)
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia(NARROW)
    const on = () => setNarrow(mq.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])
  return narrow
}

export interface PickerPanelProps {
  narrow: boolean
  /** The sheet's heading: the field's name. */
  title: string
  /** The field the popover opens under. */
  anchor: RefObject<HTMLElement | null>
  panelRef: RefObject<HTMLDivElement | null>
  /** The sheet's Done. */
  onDone: () => void
  children: ReactNode
}

const POPOVER_W = 360
const ROOM = 280

/** The open picker's box: a popover under the anchor, or a sheet over the whole window. */
export function PickerPanel({ narrow, title, anchor, panelRef, onDone, children }: PickerPanelProps) {
  const [pos, setPos] = useState<CSSProperties>()
  useLayoutEffect(() => {
    if (narrow) {
      setPos(undefined)
      return
    }
    const place = () => {
      const a = anchor.current
      if (!a) return
      const r = a.getBoundingClientRect()
      const vw = window.innerWidth
      const vh = window.innerHeight
      const width = Math.min(POPOVER_W, vw - 16)
      const left = Math.max(8, Math.min(r.left, vw - width - 8))
      const below = vh - r.bottom - 12
      const above = r.top - 12
      setPos(below >= ROOM || below >= above ? { left, width, top: r.bottom + 4, maxHeight: below } : { left, width, bottom: vh - r.top + 4, maxHeight: above })
    }
    place()
    // The field grows as its chips wrap onto another line: the popover moves with it.
    const grows = typeof ResizeObserver === 'function' && anchor.current ? new ResizeObserver(place) : undefined
    if (grows && anchor.current) grows.observe(anchor.current)
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      grows?.disconnect()
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [narrow, anchor])

  return (
    <div ref={panelRef} className={cx(s.panel, narrow && s.sheet)} style={pos} data-testid="picker-panel" data-sheet={narrow || undefined}>
      {narrow && (
        <div className={s.sheetHead}>
          <span className={s.sheetTitle}>{title}</span>
          <button type="button" className={s.done} onClick={onDone} data-testid="picker-done">
            Done
          </button>
        </div>
      )}
      {children}
    </div>
  )
}
