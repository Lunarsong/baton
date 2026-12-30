import { afterEach, describe, expect, it, vi } from 'vitest'
import { isTypingTarget, KeyReader, pickIndex, searchChord, step } from './keys'

describe('KeyReader (ui_shortcuts_suspended)', () => {
  it('maps the key map', () => {
    const r = new KeyReader()
    const keys = ['?', 'j', 'k', 'h', 'l', 'Enter', 'm', 'c', 'e', 'a', 'x', 'r', '.'].map((key) => r.read({ key }, 0))
    expect(keys).toEqual(['help', 'down', 'up', 'left', 'right', 'open', 'move', 'create', 'edit', 'add', 'expand', 'reply', 'menu'])
  })
  it('reads g then b as the board, within 1.5 s', () => {
    const r = new KeyReader()
    expect(r.read({ key: 'g' }, 0)).toBeNull()
    expect(r.read({ key: 'b' }, 1000)).toBe('board')
    expect(r.read({ key: 'g' }, 2000)).toBeNull()
    expect(r.read({ key: 'b' }, 4000)).toBeNull()
  })
  it('suspends shortcuts while a text field has focus', () => {
    const r = new KeyReader()
    expect(r.read({ key: 'c', target: { tagName: 'INPUT', type: 'text' } }, 0)).toBeNull()
    expect(r.read({ key: 'j', target: { tagName: 'TEXTAREA' } }, 0)).toBeNull()
    expect(r.read({ key: 'e', target: { tagName: 'TEXTAREA' } }, 0)).toBeNull()
    expect(r.read({ key: 'a', target: { tagName: 'INPUT', type: 'url' } }, 0)).toBeNull()
    expect(r.read({ key: 'm', target: { tagName: 'DIV', isContentEditable: true } }, 0)).toBeNull()
    expect(r.read({ key: 'j', target: { tagName: 'BUTTON' } }, 0)).toBe('down')
  })
  it("suspends a decision card's keys while the comment box has focus", () => {
    const r = new KeyReader()
    for (const key of ['1', '6', 'c', 'o', 'd', 'u']) expect(r.read({ key, target: { tagName: 'TEXTAREA' } }, 0)).toBeNull()
    expect(r.read({ key: '2', target: { tagName: 'BUTTON' } }, 0)).toBe('pick2')
  })
  it('leaves keys with modifiers to the browser', () => {
    expect(new KeyReader().read({ key: 'c', metaKey: true }, 0)).toBeNull()
  })
  it('tells text fields from other inputs', () => {
    expect(isTypingTarget({ tagName: 'INPUT', type: 'checkbox' })).toBe(false)
    expect(isTypingTarget({ tagName: 'INPUT', type: 'password' })).toBe(true)
    expect(isTypingTarget({ tagName: 'SELECT' })).toBe(true)
    expect(isTypingTarget(null)).toBe(false)
  })
})

describe('Enter on a link or button (ui_enter_native)', () => {
  const el = (tagName: string, attrs: Record<string, string> = {}) => ({ tagName, getAttribute: (n: string) => attrs[n] ?? null })
  it('leaves Enter to a focused link, button, disclosure or control', () => {
    const r = new KeyReader()
    expect(r.read({ key: 'Enter', target: el('A', { href: '/team?ws=PA' }) }, 0)).toBeNull()
    expect(r.read({ key: 'Enter', target: el('BUTTON') }, 0)).toBeNull()
    expect(r.read({ key: 'Enter', target: el('SUMMARY') }, 0)).toBeNull()
    expect(r.read({ key: 'Enter', target: el('INPUT', { type: 'checkbox' }) }, 0)).toBeNull()
    expect(r.read({ key: 'Enter', target: el('DIV', { role: 'tab' }) }, 0)).toBeNull()
  })
  it('opens the selected card from the page itself', () => {
    const r = new KeyReader()
    expect(r.read({ key: 'Enter', target: el('BODY') }, 0)).toBe('open')
    expect(r.read({ key: 'Enter', target: el('MAIN') }, 0)).toBe('open')
    expect(r.read({ key: 'Enter', target: el('DIV', { role: 'region' }) }, 0)).toBe('open')
    expect(r.read({ key: 'Enter', target: el('A') }, 0)).toBe('open')
  })
})

describe("a decision card's keys", () => {
  it('maps 1 to 6, o, d and u, and g then d to Decide', () => {
    const r = new KeyReader()
    const keys = ['1', '2', '3', '4', '5', '6', 'o', 'd', 'u', '7'].map((key) => r.read({ key }, 0))
    expect(keys).toEqual(['pick1', 'pick2', 'pick3', 'pick4', 'pick5', 'pick6', 'other', 'delegate', 'undo', null])
    expect(keys.map((a) => (a ? pickIndex(a) : -1))).toEqual([0, 1, 2, 3, 4, 5, -1, -1, -1, -1])
    expect(r.read({ key: 'g' }, 0)).toBeNull()
    expect(r.read({ key: 'd' }, 500)).toBe('decide')
  })
})

describe('step', () => {
  const grid = [['a', 'b', 'c'], [], ['d'], ['e', 'f']]
  it('starts on the first card', () => {
    expect(step(grid, null, 'down')).toEqual({ col: 0, row: 0 })
  })
  it('moves within a column and stops at its ends', () => {
    expect(step(grid, { col: 0, row: 0 }, 'down')).toEqual({ col: 0, row: 1 })
    expect(step(grid, { col: 0, row: 2 }, 'down')).toEqual({ col: 0, row: 2 })
    expect(step(grid, { col: 0, row: 0 }, 'up')).toEqual({ col: 0, row: 0 })
  })
  it('skips empty columns and keeps the row where it can', () => {
    expect(step(grid, { col: 0, row: 2 }, 'right')).toEqual({ col: 2, row: 0 })
    expect(step(grid, { col: 2, row: 0 }, 'right')).toEqual({ col: 3, row: 0 })
    expect(step(grid, { col: 3, row: 1 }, 'left')).toEqual({ col: 2, row: 0 })
    expect(step(grid, { col: 3, row: 1 }, 'right')).toEqual({ col: 3, row: 1 })
  })
  it('finds nothing on an empty board', () => {
    expect(step([[], []], null, 'down')).toBeNull()
  })
})

describe('Search’s keys (BAT-296)', () => {
  afterEach(() => vi.unstubAllGlobals())
  const on = (platform: string) => vi.stubGlobal('navigator', { platform, userAgent: '' })

  it('/ opens it, but not from a text field', () => {
    expect(new KeyReader().read({ key: '/' }, 0)).toBe('search')
    expect(new KeyReader().read({ key: '/', target: { tagName: 'TEXTAREA' } }, 0)).toBeNull()
  })

  it('is Cmd+K on a Mac, where Ctrl+K stays the text field’s, and Ctrl+K elsewhere', () => {
    const presses = [{ metaKey: true }, { ctrlKey: true }, { metaKey: true, ctrlKey: true }, { ctrlKey: true, shiftKey: true }, {}].map((m) => ({ key: 'k', ...m }))
    on('MacIntel')
    expect(presses.map(searchChord)).toEqual([true, false, false, false, false])
    on('Win32')
    expect(presses.map(searchChord)).toEqual([false, true, false, false, false])
    // A layout of other letters says its own; one that has K elsewhere keeps it there. A browser's autofill sends a press with no key.
    expect([{ key: 'л', code: 'KeyK', ctrlKey: true }, { key: 't', code: 'KeyK', ctrlKey: true }, {} as { key: string }].map(searchChord)).toEqual([true, false, false])
  })
})
