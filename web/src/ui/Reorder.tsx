// Reorder: a row's place in an ordered list, without dragging (templates.md,
// The kit's two parts, to 2d's plan's spec; built here first, and 2d's
// workflow editor uses it). Each row carries Move up and Move down, small
// ghost icon buttons named in words ("Move Steps to reproduce up"); the
// row takes Alt+↑ and Alt+↓ (reorderKey); each move is announced through
// aria-live ("Steps to reproduce, 2 of 4"). The first row's Move up and the
// last row's Move down are disabled, not hidden, so each row keeps its
// shape. On a phone the buttons are 44 pixels.
//
// Props:
//
//   index     number               the row's place, from 0
//   count     number               the rows in the list
//   name      string               the row's name in words
//   onMove    (to: number) => void moves the row; the list keeps stable keys, so
//                                  focus stays on the moved row's button
//   announce  (text: string) => void from useAnnouncer, which renders the live region
import { useCallback, useState, type KeyboardEvent, type ReactNode } from 'react'
import { ChevronDown, ChevronUp } from '../icons'
import { Button } from './Button'
import s from './Reorder.module.css'

export interface ReorderProps {
  index: number
  count: number
  name: string
  onMove: (to: number) => void
  announce?: (text: string) => void
}

/** What a move says: "Steps to reproduce, 2 of 4". */
export function moveText(name: string, to: number, count: number): string {
  return `${name}, ${to + 1} of ${count}`
}

export function Reorder({ index, count, name, onMove, announce }: ReorderProps) {
  const move = (to: number) => {
    onMove(to)
    announce?.(moveText(name, to, count))
  }
  return (
    <span className={s.reorder} data-reorder="">
      <Button variant="ghost" size="sm" aria-label={`Move ${name} up`} title={`Move up (Alt+↑)`} disabled={index === 0} onClick={() => move(index - 1)}>
        <ChevronUp size={14} />
      </Button>
      <Button variant="ghost" size="sm" aria-label={`Move ${name} down`} title={`Move down (Alt+↓)`} disabled={index >= count - 1} onClick={() => move(index + 1)}>
        <ChevronDown size={14} />
      </Button>
    </span>
  )
}

/**
 * Alt+↑ and Alt+↓ on a row: moves it and returns true when the key was
 * one of them, so the row's handler stops there.
 */
export function reorderKey(e: KeyboardEvent, index: number, count: number, name: string, onMove: (to: number) => void, announce?: (t: string) => void): boolean {
  if (!e.altKey || e.metaKey || e.ctrlKey || (e.key !== 'ArrowUp' && e.key !== 'ArrowDown')) return false
  const to = e.key === 'ArrowUp' ? index - 1 : index + 1
  e.preventDefault()
  if (to < 0 || to >= count) return true
  onMove(to)
  announce?.(moveText(name, to, count))
  return true
}

/** A polite live region and the function that speaks through it. */
export function useAnnouncer(): [(text: string) => void, ReactNode] {
  const [text, setText] = useState('')
  const announce = useCallback((t: string) => {
    // The same words twice are still announced: clear, then say.
    setText('')
    queueMicrotask(() => setText(t))
  }, [])
  return [
    announce,
    <span key="live" className={s.live} aria-live="polite" data-testid="reorder-live">
      {text}
    </span>,
  ]
}
