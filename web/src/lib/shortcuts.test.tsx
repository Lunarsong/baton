// @vitest-environment jsdom
// The account's single-key shortcuts switch in the shortcut layer (R121c's
// R1-35; look step plan, sections 2.4 and 7): on by default; off, no single
// key acts, Enter still opens from the page, and a key with Cmd or Ctrl is
// left to the page that reads it. The help then lists only the keys that
// still work.
import { act } from 'react'
import { createRoot } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { worksWithSingleKeysOff } from '../components/HelpDialog'
import { keyMap, type Action } from './keys'
import { installShortcuts, setSingleKeys, singleKeysOn, useShortcuts } from './shortcuts'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

let stop: (() => void)[] = []
let heard: Action[] = []

function Page() {
  useShortcuts((a) => {
    heard.push(a)
    return true
  })
  return null
}

beforeEach(() => {
  heard = []
  const host = document.createElement('div')
  document.body.append(host)
  const root = createRoot(host)
  act(() => root.render(<Page />))
  const uninstall = installShortcuts(window)
  stop.push(() => {
    uninstall()
    act(() => root.unmount())
    host.remove()
  })
})

afterEach(() => {
  for (const s of stop) s()
  stop = []
  setSingleKeys(true)
})

/** Presses a key on the page's body; returns whether the layer took it. */
function press(key: string, mods: KeyboardEventInit = {}): boolean {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...mods })
  document.body.dispatchEvent(e)
  return e.defaultPrevented
}

describe('single-key shortcuts', () => {
  it('are on by default, and act', () => {
    expect(singleKeysOn()).toBe(true)
    expect(press('c')).toBe(true)
    expect(press('?')).toBe(true)
    expect(heard).toEqual(['create', 'help'])
  })

  it('mark <html> with the setting, for the hints that hide with it', () => {
    setSingleKeys(false)
    expect(document.documentElement.dataset.shortcuts).toBe('off')
    setSingleKeys(true)
    expect(document.documentElement.dataset.shortcuts).toBe('on')
  })
})

describe('single-key shortcuts turned off (ui_shortcuts_off)', () => {
  it('runs no single-key action', () => {
    setSingleKeys(false)
    for (const k of ['c', '?', 'j', 'm', '1', 'e']) expect(press(k)).toBe(false)
    press('g')
    press('b')
    expect(heard).toEqual([])
  })

  it('still opens from the page with Enter, and leaves a key with Cmd or Ctrl to the page that reads it', () => {
    setSingleKeys(false)
    expect(press('Enter')).toBe(true)
    expect(heard).toEqual(['open'])
    expect(press('Enter', { metaKey: true })).toBe(false)
    expect(press('Enter', { ctrlKey: true })).toBe(false)
  })

  it('act again once turned back on', () => {
    setSingleKeys(false)
    press('c')
    setSingleKeys(true)
    press('c')
    expect(heard).toEqual(['create'])
  })
})

describe('the shortcuts help with single keys off', () => {
  it('lists only Esc, Tab, Enter and the chords with Cmd or Ctrl', () => {
    const left = keyMap.filter((k) => worksWithSingleKeysOff(k.keys)).map((k) => `${k.where}: ${k.keys.join(' ')}`)
    expect(left).toEqual(['Anywhere: Mod+K', 'Anywhere: Esc', 'On the board: Enter', 'On a ticket: Mod+Enter', 'On a decision card: Tab', 'On a decision card: Mod+Enter'])
  })
})
