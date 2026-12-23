// A Send held in a Dashboard row (R471): the row leaves the list while the
// undo window runs, the Sent line counting down with Undo, which stops it
// before anything is sent and brings the row back open. Once the window is
// over the line says Sending until the server has stored it, then Sent. A
// decision's answer, a leaning on a decision and one on an approval all
// send through it.
import { useEffect, useRef } from 'react'
import { sentWords } from '../../lib/needsOpen'
import { rowSel, useInPlace } from './inPlace'

export interface HeldRow {
  id: string
  what: 'decision' | 'leaning'
  key: string
  /** What is sent, in words. */
  chose: string
  waiting: boolean
  msLeft: number
  undo: () => boolean
  /** What the last Send left, when it failed: the row comes back to say it. */
  failed: unknown
}

/** What a refused Send does: its line goes, and its row, if the list still has it, comes back open. */
export function useRowBack(id: string): () => void {
  const ip = useInPlace()
  return () => {
    ip?.drop(id)
    if (document.querySelector(rowSel(id))) ip?.back(id)
  }
}

/** Runs the row's Sent line; the function returned says it was stored. */
export function useHeldRow({ id, what, key, chose, waiting, msLeft, undo, failed }: HeldRow): () => void {
  const ip = useInPlace()
  const comeBack = useRowBack(id)
  const was = useRef({ waiting: false, undone: false, chose: '' })
  const leaving = !!ip?.leaving.has(id)
  // Undo in the window: nothing was sent, and the row comes back open.
  const stop = () => {
    if (!undo()) return
    was.current.undone = true
    ip?.say({ id, words: `Not sent: ${key} is back in the list.` })
    ip?.back(id)
  }
  const secs = Math.ceil(msLeft / 1000)
  useEffect(() => {
    const line = { id, words: sentWords({ what, key, chose, phase: 'waiting', secs }), undo: stop, undoWords: `stops it before it is sent; ${key} opens again` }
    if (waiting && !was.current.waiting) {
      was.current.undone = false
      was.current.chose = chose
      ip?.leave(id, line)
    } else if (waiting) ip?.say(line, true)
    else if (was.current.waiting && !was.current.undone) ip?.say({ id, words: sentWords({ what, key, chose, phase: 'sending' }) })
    was.current.waiting = waiting
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [waiting, secs])

  // Failed: the row comes back, its card saying what happened.
  useEffect(() => {
    if (!leaving || failed === undefined) return
    comeBack()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [failed])

  return () => ip?.say({ id, words: sentWords({ what, key, chose: was.current.chose, phase: 'sent' }) })
}
