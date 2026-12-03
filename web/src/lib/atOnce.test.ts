// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest'
import { showAtOnce, stillnessOf, type Stillness } from './atOnce'

const quiet: Stillness = { empty: false, hidden: false, pointer: false, focus: false, busy: false }

describe('showAtOnce (ui_news_at_once)', () => {
  it('shows new rows at once when the list shows no rows, whatever the pointer and focus do', () => {
    expect(showAtOnce({ ...quiet, empty: true, pointer: true, focus: true, busy: true })).toBe(true)
  })

  it('shows new rows at once when the tab was hidden since the last read', () => {
    expect(showAtOnce({ ...quiet, hidden: true, pointer: true, focus: true })).toBe(true)
  })

  it('shows new rows at once when neither the pointer nor the focus is in the list and nothing is in flight', () => {
    expect(showAtOnce(quiet)).toBe(true)
  })
})

describe('showAtOnce holds new rows', () => {
  it('while the pointer is over the list, the focus is in it, or a row’s action is in flight', () => {
    expect(showAtOnce({ ...quiet, pointer: true })).toBe(false)
    expect(showAtOnce({ ...quiet, focus: true })).toBe(false)
    expect(showAtOnce({ ...quiet, busy: true })).toBe(false)
  })
})

describe('stillnessOf', () => {
  afterEach(() => document.body.replaceChildren())

  const list = () => {
    const ul = document.createElement('ul')
    ul.innerHTML = '<li><button type="button">Close</button></li>'
    const outside = document.createElement('button')
    document.body.append(ul, outside)
    return { ul, button: ul.querySelector('button')!, outside }
  }

  it('sees the focus in the list, and not outside it', () => {
    const { ul, button, outside } = list()
    button.focus()
    expect(stillnessOf([ul]).focus).toBe(true)
    outside.focus()
    expect(stillnessOf([ul]).focus).toBe(false)
  })

  it('sees a row’s busy button, and an open dialog, as an action in flight', () => {
    const { ul, button } = list()
    expect(stillnessOf([ul]).busy).toBe(false)
    button.setAttribute('aria-busy', 'true')
    expect(stillnessOf([ul]).busy).toBe(true)
    button.removeAttribute('aria-busy')
    const dialog = document.createElement('div')
    dialog.setAttribute('aria-modal', 'true')
    document.body.append(dialog)
    expect(stillnessOf([ul]).busy).toBe(true)
  })

  it('sees a dialog marked aria-modal only while it is open: the leave guard’s, drawn closed on every page, holds nothing', () => {
    const { ul } = list()
    const guard = document.createElement('dialog')
    guard.setAttribute('aria-modal', 'true')
    document.body.append(guard)
    expect(stillnessOf([ul]).busy).toBe(false)
    guard.setAttribute('open', '')
    expect(stillnessOf([ul]).busy).toBe(true)
  })

  it('reads every element the list is drawn in, and none when none is drawn', () => {
    const { ul } = list()
    const card = document.createElement('div')
    card.innerHTML = '<textarea></textarea>'
    document.body.append(card)
    card.querySelector('textarea')!.focus()
    expect(stillnessOf([ul, card]).focus).toBe(true)
    expect(stillnessOf([null])).toEqual({ pointer: false, focus: false, busy: false })
  })
})
