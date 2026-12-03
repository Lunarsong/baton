import { beforeEach, describe, expect, test } from 'vitest'
import { forgetPlaces, opensInPlace, peekSearch, recallPlace, rememberPlace } from './peek'

const click = { button: 0, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false }

describe('opensInPlace (ui_peek_plain_click; the owner\'s report F2)', () => {
  test('a plain click, and Enter on the focused link, open the ticket in place', () => {
    expect(opensInPlace(click)).toBe(true)
  })

  test('a click that asks for a new tab or window is the link\'s own: the full page', () => {
    expect(opensInPlace({ ...click, metaKey: true }), 'Cmd-click').toBe(false)
    expect(opensInPlace({ ...click, ctrlKey: true }), 'Ctrl-click').toBe(false)
    expect(opensInPlace({ ...click, shiftKey: true }), 'Shift-click').toBe(false)
    expect(opensInPlace({ ...click, altKey: true }), 'Alt-click').toBe(false)
    expect(opensInPlace({ ...click, button: 1 }), 'the middle button').toBe(false)
  })

  test('a click something already handled opens nothing', () => {
    expect(opensInPlace({ ...click, defaultPrevented: true })).toBe(false)
  })
})

describe('peekSearch', () => {
  test('sets and clears the ticket in place, keeping the other parameters', () => {
    expect(peekSearch('', 'PA-7')).toBe('?peek=PA-7')
    expect(peekSearch('?lanes=x', 'PA-7')).toBe('?lanes=x&peek=PA-7')
    expect(peekSearch('?peek=PA-7', 'PA-8')).toBe('?peek=PA-8')
    expect(peekSearch('?peek=PA-7&lanes=x', undefined)).toBe('?lanes=x')
    expect(peekSearch('?peek=PA-7', undefined)).toBe('')
  })
})

describe('the board\'s place, by history entry', () => {
  beforeEach(() => forgetPlaces())

  test('is recalled for its entry only', () => {
    rememberPlace('a1', { x: 560, y: 900, focus: 'PA-7' })
    rememberPlace('b2', { x: 0, y: 120, tab: 'ready' })
    expect(recallPlace('a1')).toEqual({ x: 560, y: 900, focus: 'PA-7' })
    expect(recallPlace('b2')).toEqual({ x: 0, y: 120, tab: 'ready' })
    expect(recallPlace('c3')).toBeUndefined()
  })

  test('keeps the newest 30 entries, and the latest place of each', () => {
    for (let i = 0; i < 35; i++) rememberPlace(`e${i}`, { x: i, y: i })
    rememberPlace('e10', { x: 1, y: 2 })
    expect(recallPlace('e0')).toBeUndefined()
    expect(recallPlace('e4')).toBeUndefined()
    expect(recallPlace('e5')).toEqual({ x: 5, y: 5 })
    expect(recallPlace('e10')).toEqual({ x: 1, y: 2 })
    expect(recallPlace('e34')).toEqual({ x: 34, y: 34 })
  })
})
