import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { cx } from '../lib/cx'
import { focusLeft } from '../lib/focusLeft'
import { Button, type ButtonVariant } from './Button'
import s from './Popover.module.css'

export interface PopoverProps {
  /** The button's name: its words, or, with no text, its accessible name. */
  label: string
  /** The button's words (default: the label); null draws the icon alone. */
  text?: ReactNode | null
  /** The button's name for a screen reader when its words do not say what it opens; it keeps the words in it. */
  name?: string
  icon?: ReactNode
  variant?: ButtonVariant
  size?: 'sm' | 'md'
  /** Which edge of the button the panel lines up with. */
  align?: 'start' | 'end'
  /**
   * The panel is fixed to the window under its button, as a Tip is, so a box
   * around it that clips (a lane or a list with rounded corners, a row that
   * scrolls sideways) never cuts it (BAT-192); it opens above the button when
   * the window's foot leaves no room under it, so a menu near the foot opens
   * whole in the window (BAT-193). It is placed again as the page scrolls,
   * the window resizes, what the panel holds changes its size (a list read
   * once it opens) or the page's layout moves its button (a row coming in
   * above it). A page that anchors the panel elsewhere leaves it off. Not for a
   * menu inside a box with a transform, a filter, layout or paint
   * containment, or (in some browsers) a container type: that box, not the
   * window, may hold the panel, and it would stand away from its button.
   */
  fixed?: boolean
  /** Something is set inside (filters chosen): the button shows it as pressed. */
  on?: boolean
  title?: string
  className?: string
  /** The box holding the button and its panel (a page may anchor the panel elsewhere). */
  boxClassName?: string
  panelClassName?: string
  testid?: string
  /** The panel's contents; close() shuts it and gives focus back to the button. */
  children: (close: () => void) => ReactNode
}

/**
 * A button that opens a small panel under it, as the account menu does: a
 * disclosure, not a dialog, so the page stays live beside it. A click
 * elsewhere closes it, and so does focus leaving it, so it never covers
 * what focus lands on (WCAG 2.4.11). Esc closes it while focus is in it or
 * on its button, and gives focus back to the button. The board's Filter and
 * a finished column's "…" use it. Its panel stays inside the window, 8
 * pixels from each edge (BAT-179): one that would cross an edge shifts back,
 * also when what loads beside its button moves it while it is open.
 */
export function Popover({ label, text, name, icon, variant = 'secondary', size = 'md', align = 'end', fixed, on, title, className, boxClassName, panelClassName, testid, children }: PopoverProps) {
  const [open, setOpen] = useState(false)
  const box = useRef<HTMLSpanElement>(null)
  const id = useId()
  const panel = useRef<HTMLDivElement>(null)
  const button = () => box.current?.querySelector<HTMLButtonElement>(':scope > button')

  // Shift the open panel back inside the window, measured as drawn, and again as the window resizes or the panel moves.
  // A fixed panel is placed from its button: under it, or above it at the window's foot, and again as the page scrolls or the panel's size changes.
  useLayoutEffect(() => {
    const el = panel.current
    if (!open || !el) return
    const place = () => {
      el.style.translate = ''
      if (fixed) {
        const b = box.current?.getBoundingClientRect()
        if (!b) return
        el.style.left = '0px'
        el.style.top = '0px'
        const { width, height } = el.getBoundingClientRect()
        if (!width) return
        const left = align === 'start' ? b.left : b.right - width
        el.style.left = `${Math.round(left + panelShift({ left, right: left + width }, document.documentElement.clientWidth))}px`
        el.style.top = `${panelTop(b, height, document.documentElement.clientHeight)}px`
        return
      }
      const r = el.getBoundingClientRect()
      if (!r.width) return
      const dx = panelShift(r, document.documentElement.clientWidth)
      if (dx) el.style.translate = `${dx}px 0`
    }
    place()
    window.addEventListener('resize', place)
    if (fixed) window.addEventListener('scroll', place, true)
    const sized = fixed && typeof ResizeObserver === 'function' ? new ResizeObserver(() => place()) : undefined
    sized?.observe(el)
    // The page's layout may move an open panel's button (a row coming in above it, a link beside it) or what the panel
    // holds may widen it: one read a frame while open, and a new place only when the box moved. A fixed panel is read
    // from its button; any other moves with it, so its own sides are read, which scrolling up and down leaves as they are.
    let frame = 0
    const stands = () => (fixed ? edges(box.current) : sides(el))
    let at = stands()
    const follow = () => {
      if (stands() !== at) {
        place()
        at = stands()
      }
      frame = requestAnimationFrame(follow)
    }
    frame = requestAnimationFrame(follow)
    return () => {
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
      sized?.disconnect()
      cancelAnimationFrame(frame)
    }
  }, [open, fixed, align])

  useEffect(() => {
    if (!open) return
    const el = box.current
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || !el?.contains(document.activeElement)) return
      e.preventDefault()
      setOpen(false)
      button()?.focus()
    }
    const onDown = (e: PointerEvent) => {
      if (!el?.contains(e.target as Node)) setOpen(false)
    }
    const onFocusOut = (e: FocusEvent) => {
      if (focusLeft(el, e.relatedTarget)) setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    window.addEventListener('pointerdown', onDown)
    el?.addEventListener('focusout', onFocusOut)
    return () => {
      window.removeEventListener('keydown', onKey)
      window.removeEventListener('pointerdown', onDown)
      el?.removeEventListener('focusout', onFocusOut)
    }
  }, [open])

  const close = () => {
    setOpen(false)
    button()?.focus()
  }
  const words = text === undefined ? label : text
  return (
    <span ref={box} className={cx(s.box, boxClassName)}>
      <Button
        variant={variant}
        size={size}
        icon={icon}
        className={cx(words === null && s.iconOnly, className)}
        aria-label={name ?? (words === null ? label : undefined)}
        aria-expanded={open}
        aria-controls={id}
        data-on={on ? '' : undefined}
        title={title}
        onClick={() => setOpen((o) => !o)}
        data-testid={testid}
      >
        {words}
      </Button>
      <div ref={panel} id={id} role="group" aria-label={label} className={cx(s.panel, align === 'start' && s.start, fixed && s.fixed, panelClassName)} hidden={!open} data-testid={testid ? `${testid}-panel` : undefined}>
        {open && children(close)}
      </div>
    </span>
  )
}

/** Where a box stands in the window, as one string to compare frame to frame; empty for none. */
function edges(el: Element | null): string {
  const r = el?.getBoundingClientRect()
  return r ? `${r.left} ${r.top} ${r.right} ${r.bottom}` : ''
}

/** Where a box's sides stand in the window, as edges gives a whole box. */
function sides(el: Element): string {
  const r = el.getBoundingClientRect()
  return `${r.left} ${r.right}`
}

/** The least room kept between a popover's panel and the window's edge, in pixels. */
export const PANEL_EDGE = 8

/** How far a panel drawn at r moves sideways to stand PANEL_EDGE inside a window width wide; its left edge wins when it is wider than the window. */
export function panelShift(r: Pick<DOMRect, 'left' | 'right'>, width: number): number {
  if (r.left < PANEL_EDGE) return Math.round(PANEL_EDGE - r.left)
  if (r.right > width - PANEL_EDGE) return Math.round(Math.max(PANEL_EDGE - r.left, width - PANEL_EDGE - r.right))
  return 0
}

/**
 * Where a fixed panel height tall stands, in window pixels, for a button
 * drawn at b in a window height tall: 6 under the button; above it when
 * the window's foot leaves no room under it and there is room above; else
 * on whichever side has more room, kept PANEL_EDGE inside the window.
 */
export function panelTop(b: Pick<DOMRect, 'top' | 'bottom'>, height: number, window: number): number {
  const under = b.bottom + 6
  const above = b.top - 6 - height
  if (under + height <= window - PANEL_EDGE) return Math.round(under)
  if (above >= PANEL_EDGE) return Math.round(above)
  const roomUnder = window - PANEL_EDGE - under
  const roomAbove = b.top - 6 - PANEL_EDGE
  return Math.round(roomUnder >= roomAbove ? Math.max(PANEL_EDGE, Math.min(under, window - PANEL_EDGE - height)) : PANEL_EDGE)
}

/** One row of a popover's menu: an action, its words and an optional icon. */
export function PopoverItem({ children, icon, onClick, testid }: { children: ReactNode; icon?: ReactNode; onClick: () => void; testid?: string }) {
  return (
    <button type="button" className={s.item} onClick={onClick} data-testid={testid}>
      {icon}
      {children}
    </button>
  )
}
