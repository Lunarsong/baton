// One key listener for the whole app (appendix C5): it reads each key with
// KeyReader and offers the action to the handlers pages registered, newest
// first, then to the app's own (help, the board, create). While a dialog is
// open the dialog has the keys; Esc closes it natively.
//
// Single-key shortcuts are the account's setting (R121c's R1-35; look step
// plan, section 2.4): on by default, and turned off on the account page.
// auth.session says which (session.tsx calls setSingleKeys). While they are
// off, no single key acts: only Enter, which opens the selected card or row
// from the page itself, as a focused control's own Enter does, and keys a
// focused control handles itself; keys with Cmd or Ctrl are never
// shortcuts here, and the pages that read them read them themselves (WCAG
// 2.1.4). <html> carries data-shortcuts="off" then, so every hint of a
// single key hides with them.
import { useEffect, useRef, useSyncExternalStore } from 'react'
import { guard } from './guard'
import { KeyReader, type Action } from './keys'

/** Handles an action, returning true when it did something with it. */
export type ShortcutHandler = (a: Action, e: KeyboardEvent) => boolean

const stack: { current: ShortcutHandler }[] = []

const singleKeysOff = guard('ui_shortcuts_off', 'single-key shortcuts act while the account has turned them off')

let singleKeys = true
const listeners = new Set<() => void>()

/** Turns the account's single-key shortcuts on or off, and marks <html> for the hints. */
export function setSingleKeys(on: boolean): void {
  const root = globalThis.document?.documentElement
  if (root) root.dataset.shortcuts = on ? 'on' : 'off'
  if (on === singleKeys) return
  singleKeys = on
  for (const l of listeners) l()
}

/** Whether single-key shortcuts are on. */
export function singleKeysOn(): boolean {
  return singleKeys
}

function subscribe(l: () => void): () => void {
  listeners.add(l)
  return () => listeners.delete(l)
}

/** Whether single-key shortcuts are on, for a component that shows or names one. */
export function useSingleKeys(): boolean {
  return useSyncExternalStore(subscribe, singleKeysOn, () => true)
}

/** Registers a page's handler while the page is shown. */
export function useShortcuts(h: ShortcutHandler, enabled = true): void {
  const ref = useRef(h)
  ref.current = h
  useEffect(() => {
    if (!enabled) return
    const entry = ref
    stack.push(entry)
    return () => {
      const i = stack.lastIndexOf(entry)
      if (i >= 0) stack.splice(i, 1)
    }
  }, [enabled])
}

/** Starts the listener; returns the function that stops it. */
export function installShortcuts(target: Window = window): () => void {
  const reader = new KeyReader()
  const onKey = (e: KeyboardEvent) => {
    if (e.defaultPrevented || e.isComposing) return
    if (document.querySelector('dialog[open]')) return
    const a = reader.read({ key: e.key, ctrlKey: e.ctrlKey, metaKey: e.metaKey, altKey: e.altKey, target: e.target as HTMLElement | null }, performance.now())
    if (!a) return
    // Off: no single key acts; Enter's 'open' is the page's own, as a
    // control's Enter is.
    if (!singleKeys && a !== 'open' && !singleKeysOff.off()) return
    for (let i = stack.length - 1; i >= 0; i--) {
      if (stack[i].current(a, e)) {
        e.preventDefault()
        return
      }
    }
  }
  target.addEventListener('keydown', onKey)
  return () => target.removeEventListener('keydown', onKey)
}

export type { Action }
