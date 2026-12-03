// Focus after a row menu's dialog has sent (R161's Cancel…, Withdraw…,
// Remove and Drop…; review round 3, S4; WCAG 2.4.3). The dialog closes and
// gives focus back to the row's "…", and the row leaves its block when the
// block is read again, after it: focus then falls to the page's body. When
// the row goes, focus left nowhere goes to the next row's "…", else the
// previous row's, else the block's own way in (its Add, or the links line's
// Link), else the title of the panel or the page around the block. A row
// that went while its dialog was still open is the dialog's own return.
import { useLayoutEffect, useRef, type RefObject } from 'react'
import { guard } from '../../lib/guard'

const toNext = guard('ui_undo_focus', 'a row taken out of its block by Cancel…, Withdraw…, Remove or Drop… leaves focus on the page, not on the next row')

/** Where a block's parts are, by selector. */
export interface UndoParts {
  /** Each row's "…", in the block's order. */
  menu: string
  /** The row with this id. */
  row: (id: string) => string
  /** The block's own way in when no row is left: its Add, or the line's Link. */
  add?: string
  /** The dialog's testid, while it is open. */
  dialog: string
}

/** The row a dialog acts on: its id, where its "…" stood, and the panel or page around the block. */
export interface UndoPlace {
  id: string
  index: number
  around: HTMLElement | null
}

/**
 * Where focus goes once the row is gone: the "…" now at its place (the next
 * row's), else the one before, else the block's Add, else the title of the
 * panel or page around it, else that panel or page.
 */
export function undoTarget(block: HTMLElement | null, parts: UndoParts, at: UndoPlace): HTMLElement | null {
  if (toNext.off()) return null
  const scope = block?.isConnected ? block : null
  const menus = scope ? [...scope.querySelectorAll<HTMLElement>(parts.menu)].filter((m) => !m.closest(parts.row(at.id))) : []
  const add = scope && parts.add ? scope.querySelector<HTMLElement>(parts.add) : null
  const title = at.around?.isConnected ? at.around.querySelector<HTMLElement>('h1[tabindex], h2[tabindex]') : null
  return menus[at.index] ?? menus[at.index - 1] ?? add ?? title ?? (at.around?.isConnected ? at.around : null)
}

/** Whether focus is nowhere: on the page's body or main region, or on a control no longer drawn. */
function lost(a: Element | null): boolean {
  return !a || a === document.body || a.id === 'main' || !a.isConnected
}

/**
 * The block's side of it: opening() as a row's menu opens its dialog,
 * sent() when the dialog has done its work, and returnFocus for the
 * dialog. signal changes when the block's rows are read again.
 */
export function useUndoFocus(block: RefObject<HTMLElement | null>, parts: UndoParts, signal: unknown) {
  const at = useRef<UndoPlace & { sent: boolean }>(undefined)
  const partsRef = useRef(parts)
  partsRef.current = parts
  useLayoutEffect(() => {
    const a = at.current
    if (!a?.sent) return
    const p = partsRef.current
    const b = block.current
    // The row is still drawn: the block has not been read again yet.
    if (b?.isConnected && b.querySelector(p.row(a.id))) return
    const f = document.activeElement
    // Its dialog is still open: its return does it.
    if (f?.closest(`[data-testid="${p.dialog}"]`)) return
    a.sent = false
    if (lost(f)) undoTarget(b, p, a)?.focus()
    // Once for each read of the block's rows.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [signal])
  return {
    /** A row's menu opens its dialog: where the row's "…" stands among the block's. */
    opening: (id: string) => {
      const b = block.current
      const p = partsRef.current
      const menus = b ? [...b.querySelectorAll<HTMLElement>(p.menu)] : []
      const index = Math.max(0, menus.findIndex((m) => !!m.closest(p.row(id))))
      at.current = { id, index, around: b?.closest<HTMLElement>('dialog') ?? document.getElementById('main'), sent: false }
    },
    /** The dialog has done its work: once the row goes, focus it left nowhere goes on. */
    sent: () => {
      if (at.current) at.current.sent = true
    },
    /** The dialog's return when what opened it is gone. */
    returnFocus: () => (at.current ? undoTarget(block.current, partsRef.current, at.current) : null),
  }
}
