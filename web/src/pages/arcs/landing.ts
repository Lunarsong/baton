// Where focus lands after an arc call's action (R367, BAT-127): on the
// call's result, the arc's current step in its steps strip, which says
// where the arc is now. It is there after every call (Shape this, Drop,
// Approve plan, Accept outcome, Send back, Reopen), where the call's
// control is gone. The call asks before it sends, naming the state it moves
// to; the strip lands it when it draws that state, whichever reload draws
// it first, the call's own or the live feed's. It lands only where the
// person has not moved focus meanwhile (R372), and the strip says where the
// arc moved.
import { useCallback, useEffect, useState, type RefObject } from 'react'
import { guard } from '../../lib/guard'

/**
 * What the steps strip's live region says when focus lands. Each saying
 * clears the words, then says them a moment later, so two landings in a row
 * on the same state are both said (R372).
 */
export function useSaid(): [string, (words: string) => void] {
  const [said, setSaid] = useState('')
  const say = useCallback((words: string) => {
    setSaid('')
    setTimeout(() => setSaid(words), 100)
  }, [])
  return [said, say]
}

const lands = guard('ui_arc_call_lands', "after an arc call's action, focus is left where the call's control was, on the page")
const keeps = guard('ui_arc_landing_free', "after an arc call's action, focus is taken to the arc's step from wherever the person moved it")

/**
 * Whether focus is still the call's to move: on the page itself (its body
 * or its main region, where focus goes when the redraw removes the control
 * it was on), or inside the arc's call. Anywhere else the person moved it
 * while the arc redrew, and it stays there (R372).
 */
function free(): boolean {
  const a = document.activeElement
  if (!a || a === document.body || a === document.documentElement || a.id === 'main' || !a.isConnected || keeps.off()) return true
  return !!a.closest('[data-arc-call]')
}

let wanted: { key: string; state: string } | undefined

/** Asks for focus on the arc's current step once the arc reads state. */
export function landOnStep(key: string, state: string): void {
  wanted = lands.off() ? undefined : { key, state }
}

/** Drops the ask for key: its move was refused, or its page closed. */
export function dropLanding(key: string): void {
  if (wanted?.key === key) wanted = undefined
}

/** Whether focus should land on key's current step, now that it reads state. */
export function wantsLanding(key: string, state: string): boolean {
  return wanted?.key === key && wanted.state === state
}

/**
 * Lands focus on el for key at state, once: at once, or, while a dialog is
 * still open (the feed drew the move before the call's dialog closed),
 * when it closes, after it has given focus back. Where the person has moved
 * focus meanwhile, the ask is dropped and focus stays. landed runs when
 * focus lands, for the strip to say where the arc moved. Returns the cleanup.
 */
export function landWhenFree(key: string, state: string, el: () => HTMLElement | null, landed?: () => void): (() => void) | undefined {
  if (!wantsLanding(key, state)) return undefined
  const land = () => {
    if (!wantsLanding(key, state)) return
    wanted = undefined
    const to = el()
    if (!to || !free()) return
    to.focus()
    landed?.()
  }
  const open = document.querySelector('dialog[open]')
  if (!open) {
    land()
    return undefined
  }
  open.addEventListener('close', land, { once: true })
  return () => open.removeEventListener('close', land)
}

/**
 * The landing of a call whose move the page's move flow sends (BAT-283): the
 * call asks as it is pressed and sets asked, which the page clears once the
 * move is made. busy is while the flow sends or has a dialog open; once it is
 * done with no move made, the ask is dropped.
 */
export function useFlowLanding(key: string, asked: RefObject<boolean>, busy: boolean): void {
  useEffect(() => {
    if (busy || !asked.current) return
    asked.current = false
    dropLanding(key)
  }, [key, asked, busy])
}
