// The quick-action button (D68; R214, R241): one round floating button on
// every page, desktop and phone, opening New ticket and Ask, drawn as the
// app's popover menu (the blend's .popover and .menu-item). It is the one
// way to Ask from a page; the c and q keys stay. It sits at the window's foot
// beside the page's cards (BAT-76, R269): where the space right of the cards
// fits it with 16 pixels on each side, its left edge stands 16 pixels right
// of theirs, so it never covers them; where the space is narrower (the
// board, a phone, a window just wider than the content) it keeps 16 pixels
// from the window's edge. It never covers a page's own sticky bar:
// pinned at the window's foot, a bar lifts the button (and the toasts above
// it) clear of it. On a phone a decision's Send bar there hides the button
// instead, since lifted it would cover the card's context and options; it
// comes back when the bar goes. The page leaves room under its last row
// (Layout's main), and on a phone the button sits above the home indicator.

import { useEffect } from 'react'
import { Plus, Question } from '../icons'
import { Key } from '../ui/Key'
import { Popover, PopoverItem } from '../ui/Popover'
import s from './QuickActions.module.css'

/** The bars a page pins at the window's foot: a Send bar, a long form's actions, Team's bar, the workflow editor's. */
export const FOOT_BARS = '[data-sticky-bar],[data-sticky-actions],[data-toast-lift],[data-foot-bar]'

/** A Send bar, a decision's or an approval's, and an arc's call pinned on a phone: at the window's foot on a phone, they hide the button (data-quick-under-send). */
export const SEND_BARS = '[data-sticky-bar]'

/**
 * How far the button rises to clear the bars at the window's foot (foot:
 * the window's height): a bar pinned there, or one in the page's flow that
 * reaches into the button's band, the foot's QUICK_SIZE + QUICK_MARGIN
 * pixels, as a sticky bar does at the page's end (BAT-179).
 */
export function liftOver(bars: readonly Pick<DOMRect, 'top' | 'bottom' | 'height'>[], foot: number): number {
  let lift = 0
  for (const r of bars) if (r.height > 0 && r.top < foot && r.bottom > foot - QUICK_SIZE - QUICK_MARGIN) lift = Math.max(lift, Math.round(foot - r.top))
  return lift
}

/** The page's frame, the column its content keeps to: Page's, the ticket's. A frame that fills the window (the board's) has none. */
export const PAGE_FRAME = '#main [data-page-frame]'

/** The right edge of the page's cards: the frame's, less its gutter (R265). */
export function cardsEdge(frame: Element): number {
  return frame.getBoundingClientRect().right - (parseFloat(getComputedStyle(frame).paddingRight) || 0)
}

/** The button's width and the room kept on each side of it, in pixels (QuickActions.module.css: .button; --space-4). */
export const QUICK_SIZE = 56
export const QUICK_MARGIN = 16

/**
 * How far the button's right edge stands in from the window's (R269). The gap
 * is the window's width (less a scrollbar) less the cards' right edge, 0 with
 * no frame. Where it fits the button and 16 pixels on each side (88), the
 * button's left edge sits 16 pixels right of the cards'; elsewhere the button
 * keeps 16 pixels from the window's edge.
 */
export function quickRight(edge: number | undefined, width: number): number {
  const gap = edge === undefined ? 0 : width - edge
  return gap >= QUICK_SIZE + 2 * QUICK_MARGIN ? gap - QUICK_MARGIN - QUICK_SIZE : QUICK_MARGIN
}

/** onNew and onAsk: Layout's, which ask for a workspace first when the page names none and none was used (R248). */
export function QuickActions({ onNew, onAsk }: { onNew: () => void; onAsk: () => void }) {
  // --quick-lift: the height of the bars pinned at the foot; --quick-right:
  // how far the button stands in from the window's right edge. Both
  // are read again as the page scrolls, resizes or changes, and as the
  // page's frame or the document changes size with no node added or
  // removed (a ResizeObserver, where the browser has one: jsdom has none).
  useEffect(() => {
    const root = document.documentElement
    let frame = 0
    let watched: Element | null = null
    const ro = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(() => measure())
    const measure = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(() => {
        const bars = [...document.querySelectorAll(FOOT_BARS)]
        root.style.setProperty('--quick-lift', `${liftOver(bars.map((el) => el.getBoundingClientRect()), window.innerHeight)}px`)
        // A Send bar the button would rise over: QuickActions.module.css hides the button under it on a phone.
        const sends = bars.filter((el) => el.matches(SEND_BARS)).map((el) => el.getBoundingClientRect())
        root.toggleAttribute('data-quick-under-send', liftOver(sends, window.innerHeight) > 0)
        const pageFrame = document.querySelector(PAGE_FRAME)
        root.style.setProperty('--quick-right', `${quickRight(pageFrame ? cardsEdge(pageFrame) : undefined, root.clientWidth)}px`)
        if (ro && pageFrame !== watched) {
          if (watched) ro.unobserve(watched)
          if (pageFrame) ro.observe(pageFrame)
          watched = pageFrame
        }
      })
    }
    ro?.observe(root)
    measure()
    const mo = new MutationObserver(measure)
    mo.observe(document.body, { childList: true, subtree: true })
    window.addEventListener('scroll', measure, { passive: true })
    window.addEventListener('resize', measure)
    return () => {
      cancelAnimationFrame(frame)
      ro?.disconnect()
      mo.disconnect()
      window.removeEventListener('scroll', measure)
      window.removeEventListener('resize', measure)
      root.style.removeProperty('--quick-lift')
      root.style.removeProperty('--quick-right')
      root.removeAttribute('data-quick-under-send')
    }
  }, [])

  return (
    <div className={s.quick} data-quick-actions="">
      <Popover label="Quick actions" text={null} icon={<Plus size={22} />} variant="primary" className={s.button} panelClassName={s.panel} testid="quick-actions">
        {(close) => (
          <>
            <PopoverItem
              icon={<Plus size={16} />}
              onClick={() => {
                close()
                onNew()
              }}
              testid="quick-new"
            >
              <span className={s.words}>New ticket</span>
              <Key>c</Key>
            </PopoverItem>
            <PopoverItem
              icon={<Question size={16} />}
              onClick={() => {
                close()
                onAsk()
              }}
              testid="quick-ask"
            >
              <span className={s.words}>Ask a question</span>
              <Key>q</Key>
            </PopoverItem>
          </>
        )}
      </Popover>
    </div>
  )
}
